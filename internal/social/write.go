package social

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"
)

// Fingerprint preserves durable IDs for operations with an existing ledger format.
type Fingerprint struct {
	ID, Key, OtherKey, Action string
	Equivalent                []string
}

type Intent struct {
	Target      string
	Parameters  any
	Fingerprint *Fingerprint
	Execute     func(context.Context, Submit) Result
	Cleanup     func()
}
type Submit func(func() error) error

func Write[T any](action, summary string, validate func(T) error, prepare func(context.Context, View, T) (Intent, Result)) Capability {
	if prepare == nil {
		return Capability{}
	}
	c := Read(action, summary, Self, validate, func(ctx context.Context, v View, in T) Result {
		plan, r := prepare(ctx, v, in)
		if plan.Cleanup != nil {
			defer plan.Cleanup()
		}
		if r.Code != "" && r.Submission == "not_sent" {
			return r
		}
		if r.State != "ok" || r.Code != "" || r.Submission != "not_sent" || plan.Execute == nil {
			return PageError()
		}
		return v.commit(plan)
	})
	c.write = true
	return c
}

func (s *Service) executeIntent(ctx context.Context, source string, scope Scope, plan Intent, pageOK func(bool) bool) (out Result) {
	var f Fingerprint
	if plan.Fingerprint != nil {
		f = *plan.Fingerprint
		if len(f.ID) != 64 || len(f.Key) != 64 || f.Action == "" {
			return PageError()
		}
	} else {
		payload, err := json.Marshal(plan.Parameters)
		if err != nil || string(payload) == "null" || !Valid(plan.Target, 512) {
			return Fail("invalid_input", "preflight", "缺少已核实的目标或规范化参数。")
		}
		f.Key = Digest([]string{"capability", scope.Platform, scope.Account, scope.Action, scope.Key})
		f.ID = Digest([]string{"capability", scope.Platform, scope.Account, scope.Action, plan.Target, string(payload)})
		f.Action = scope.Action
	}
	if ctx.Err() != nil {
		return Fail("cancelled", "preflight", "意图登记前已取消。")
	}
	pending := guidance(Uncertain(f.ID))
	pending.Platform, pending.Source, pending.Action, pending.AdapterVersion = scope.Platform, source, f.Action, Version
	if s.platform(scope.Platform).Review != nil {
		pending.Data = map[string]any{"started_at": time.Now().UTC().Format(time.RFC3339)}
	}
	defer func() {
		if recover() != nil {
			out = pending
		}
	}()
	if old, won := s.store.reserveIntent(f, pending); !won {
		return old
	}
	// A grant expires even on panic. A failed click may already have reached the site.
	var mu sync.Mutex
	var attempted, delivered, closed bool
	submit := func(click func() error) error {
		mu.Lock()
		defer mu.Unlock()
		if closed || attempted || click == nil || ctx.Err() != nil || !pageOK(true) {
			return errors.New("submission unavailable")
		}
		// Record the grant boundary for later read-only review.
		if pending.Data != nil {
			pending.Data["sent_at"] = time.Now().UTC().Format(time.RFC3339)
			raw, _ := json.Marshal(pending)
			res, err := s.store.Exec("UPDATE tasks SET result=? WHERE id=? AND EXISTS(SELECT 1 FROM pending_guards WHERE task_id=?)", raw, f.ID, f.ID)
			if err != nil {
				return err
			}
			if n, err := res.RowsAffected(); err != nil || n != 1 {
				return errors.New("missing reservation")
			}
			if ctx.Err() != nil || !pageOK(true) {
				return errors.New("submission unavailable")
			}
		}
		attempted = true
		err := click()
		delivered = err == nil
		return err
	}
	var r Result
	func() {
		defer func() { mu.Lock(); closed = true; mu.Unlock() }()
		r = plan.Execute(ctx, submit)
	}()
	if !attempted && r.Submission == "not_sent" && r.Code != "" {
		if !s.store.releaseReservation(f.ID) {
			return pending
		}
		r.ID = ""
		return r
	}
	if r.Code == "verification" {
		pending.Code = "verification"
		pending.Advice, pending.Data = r.Advice, r.Data
		return pending
	}
	if !delivered || ctx.Err() != nil || r.Code != "" || r.State != "verified" || r.Submission != "verified" || !Valid(r.Receipt, 128) || r.Account != scope.Account || !pageOK(false) {
		return pending
	}
	done := Verified(scope.Account, r.Receipt)
	done.ID, done.Platform, done.Action, done.Source, done.AdapterVersion = f.ID, scope.Platform, f.Action, source, Version
	if !s.store.complete(done) {
		return pending
	}
	return done
}
