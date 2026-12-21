package social

import (
	"context"
	"encoding/json"
)

// Intent is prepared under the account lease, before any irreversible action.
// Target and normalized platform fields are hashed, never stored in the ledger.
// Execute checks the page again and returns a verified platform receipt.
type Intent struct {
	Target     string
	Parameters any
	Execute    func(context.Context, Submit) (string, error)
}

// Submit must enclose the actual irreversible operation, exactly once.
type Submit func(func() error) error

// Write declares a new content-addressed operation without changing v2's
// command model. Existing media posts keep their historical Publication keys.
func Write[T any](action, summary string, validate func(T) error, prepare func(context.Context, View, T) (Intent, Result)) Capability {
	if prepare == nil {
		return Capability{}
	}
	c := Read(action, summary, Self, validate, func(ctx context.Context, v View, in T) Result {
		plan, r := prepare(ctx, v, in)
		if r.Code != "" && r.Submission == "not_sent" {
			return r
		}
		if r.State != "ok" || r.Code != "" || r.Submission != "not_sent" {
			return PageError()
		}
		return v.commit(plan)
	})
	c.write = true
	return c
}

func (s *Service) executeIntent(ctx context.Context, source string, scope Scope, plan Intent, onSite func() bool) Result {
	payload, err := json.Marshal(plan.Parameters)
	if err != nil || string(payload) == "null" || !Valid(plan.Target, 512) || plan.Execute == nil {
		return Fail("invalid_input", "preflight", "缺少已核实的目标、规范化参数或提交实现。")
	}
	if ctx.Err() != nil {
		return Fail("cancelled", "preflight", "意图登记前已取消。")
	}
	key := Digest([]string{"capability", scope.Platform, scope.Account, scope.Action, scope.Key})
	id := Digest([]string{"capability", scope.Platform, scope.Account, scope.Action, plan.Target, string(payload)})
	pending := guidance(Uncertain(id))
	pending.Platform, pending.Source, pending.Action, pending.AdapterVersion = scope.Platform, source, scope.Action, Version
	c := Command{Scope: scope, Op: scope.Action}
	return s.commit(ctx, c, pending, key, id, nil, true, func(ctx context.Context, c Command) Result {
		receipt, err := plan.Execute(ctx, func(click func() error) error {
			if !onSite() {
				return context.Canceled
			}
			return c.Submit(ctx, click)
		})
		if err != nil || !onSite() {
			return Uncertain(id)
		}
		return Receipt(c, receipt, "verified")
	})
}
