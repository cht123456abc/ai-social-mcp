package social

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"
)

type Intent struct {
	Target     string
	Parameters any
	Execute    func(context.Context, Submit) Result
	Cleanup    func()
}

// IntentID identifies one normalized write across browser profiles of the same account.
func IntentID(platform, account, action string, plan Intent) string {
	payload, err := json.Marshal(plan.Parameters)
	if err != nil || string(payload) == "null" || !Valid(plan.Target, 512) {
		return ""
	}
	name, _, _ := strings.Cut(platform, ":")
	return Digest([]string{name, account, action, plan.Target, string(payload)})
}

type Submit func(click func() error) error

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

type receiptKey struct{}

// Observe records only a digest of the editor evidence before navigating away.
// The observer belongs to one active, successfully clicked intent.
func Observe(ctx context.Context, evidence any) {
	if record, ok := ctx.Value(receiptKey{}).(func(string)); ok {
		if hash := Digest(evidence); evidence != nil && hash != "" {
			record(hash)
		}
	}
}

func (s *Service) executeIntent(ctx context.Context, source string, scope Scope, plan Intent, pageOK func(bool) bool) (out Result) {
	name := s.platform(scope.Platform).Name
	id := IntentID(name, scope.Account, scope.Action, plan)
	if id == "" {
		return Fail("invalid_input", "preflight", "缺少已核实的目标或规范化参数。")
	}
	key := taskKey(name, scope.Account, scope.Action, scope.Key)
	if ctx.Err() != nil {
		return Fail("cancelled", "preflight", "意图登记前已取消。")
	}
	pending := guidance(Uncertain(id))
	pending.Platform, pending.Source, pending.Action, pending.AdapterVersion = scope.Platform, source, scope.Action, Version
	pending.Account = scope.Account
	pending.Stage = "prepared"
	if s.platform(scope.Platform).Review != nil {
		pending.Data = map[string]any{"started_at": time.Now().UTC().Format(time.RFC3339)}
	}
	defer func() {
		if recover() != nil {
			out = pending
		}
	}()
	if old, won := s.store.reserveIntent(id, key, pending); !won {
		return old
	}
	// A grant expires even on panic. A failed click may already have reached the site.
	var mu sync.Mutex
	var attempted, delivered, closed bool
	var sent time.Time
	submit := func(click func() error) error {
		mu.Lock()
		defer mu.Unlock()
		if closed || attempted || click == nil || ctx.Err() != nil || !pageOK(true) {
			return errors.New("submission unavailable")
		}
		pending.Stage = "submit_attempted"
		if !s.store.complete(pending) || ctx.Err() != nil || !pageOK(true) {
			return errors.New("cannot journal submit")
		}
		attempted = true
		sent = time.Now().UTC()
		if err := click(); err != nil {
			return err
		}
		delivered = true
		pending.Stage = "click_confirmed"
		_ = s.store.complete(pending)
		return nil
	}
	if pending.Data != nil {
		ctx = context.WithValue(ctx, receiptKey{}, func(hash string) {
			mu.Lock()
			defer mu.Unlock()
			if closed || !delivered || pending.Data["review_digest"] != nil {
				return
			}
			pending.Stage = "accepted"
			pending.Data["review_digest"], pending.Data["sent_at"] = hash, sent.Format(time.RFC3339)
			_ = s.store.complete(pending)
		})
	}
	var r Result
	func() {
		defer func() { mu.Lock(); closed = true; mu.Unlock() }()
		r = plan.Execute(ctx, submit)
	}()
	if !attempted && r.Submission == "not_sent" && r.Code != "" {
		if !s.store.releaseReservation(id) {
			return pending
		}
		r.ID = ""
		return r
	}
	if delivered && r.Submission == "unknown" && r.Stage != "receipt" && ValidName(r.Stage) {
		pending.Stage = r.Stage
		_ = s.store.complete(pending)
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
	done.ID, done.Platform, done.Action, done.Source, done.AdapterVersion = id, scope.Platform, scope.Action, source, Version
	if !s.store.complete(done) {
		return pending
	}
	return done
}
