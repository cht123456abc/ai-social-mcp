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
	ID, Key, Action string
	OtherKeys       []string
	Equivalent      []string
}

type Intent struct {
	Target      string
	Parameters  any
	Fingerprint func(slot string) Fingerprint
	Execute     func(context.Context, Submit) Result
	Cleanup     func()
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

func (s *Service) executeIntent(ctx context.Context, source string, scope Scope, plan Intent, pageOK func(bool) bool) (out Result) {
	var f Fingerprint
	if plan.Fingerprint != nil {
		f = plan.Fingerprint(scope.Platform)
		slots, err := s.siblingSlots(scope.Platform)
		if err != nil {
			return dbFailure()
		}
		for slot := range slots {
			alt := plan.Fingerprint(slot)
			f.Equivalent = append(f.Equivalent, alt.ID)
			f.Equivalent = append(f.Equivalent, alt.Equivalent...)
			f.OtherKeys = append(f.OtherKeys, alt.Key)
			f.OtherKeys = append(f.OtherKeys, alt.OtherKeys...)
		}
		if len(f.ID) != 64 || len(f.Key) != 64 || f.Action == "" {
			return PageError()
		}
	} else {
		payload, err := json.Marshal(plan.Parameters)
		if err != nil || string(payload) == "null" || !Valid(plan.Target, 512) {
			return Fail("invalid_input", "preflight", "缺少已核实的目标或规范化参数。")
		}
		f.Key = Digest([]string{"capability", s.platform(scope.Platform).Name, scope.Account, scope.Action, scope.Key})
		f.ID = Digest([]string{"capability", s.platform(scope.Platform).Name, scope.Account, scope.Action, plan.Target, string(payload)})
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
	var sent time.Time
	submit := func(click func() error) error {
		mu.Lock()
		defer mu.Unlock()
		if closed || attempted || click == nil || ctx.Err() != nil || !pageOK(true) {
			return errors.New("submission unavailable")
		}
		attempted = true
		sent = time.Now().UTC()
		if err := click(); err != nil {
			return err
		}
		delivered = true
		return nil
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
	// Only a successful click can leave a private proof for later review.
	if hash, ok := r.Data["review_digest"].(string); ok && len(hash) == 64 && delivered && pending.Data != nil && r.Submission == "unknown" {
		pending.Data["review_digest"], pending.Data["sent_at"] = hash, sent.Format(time.RFC3339)
		raw, _ := json.Marshal(pending)
		if _, err := s.store.Exec("UPDATE tasks SET result=? WHERE id=? AND EXISTS(SELECT 1 FROM pending_guards WHERE task_id=?)", raw, f.ID, f.ID); err != nil {
			return pending
		}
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
