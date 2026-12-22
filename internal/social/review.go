package social

import (
	"context"
	"encoding/json"
)

// Review reads the original account and attaches a receipt to the recorded task.
func (s *Service) CheckTask(ctx context.Context, q Task) Result {
	old := s.TaskStatus(q.ID)
	if q.Verify == nil || old.Submission != "unknown" {
		return old
	}
	p := s.platform(old.Platform)
	if p.Review == nil || p.Identify == nil {
		return old
	}
	d := s.session(old.Platform)
	if d == nil || d.Source() != old.Source {
		return old
	}
	var ref string
	r := s.withPage(ctx, p, Capability{access: Self}, Scope{Platform: old.Platform, Account: old.Account, Action: "review"}, func(ctx context.Context, v View) Result {
		ref = p.Review(ctx, v, old, q.Verify)
		return DataResult(v.Account, nil)
	})
	if r.Code != "" || !Valid(ref, 128) || ctx.Err() != nil {
		return old
	}
	done := Verified(old.Account, ref)
	done.ID, done.Platform, done.Action, done.Source, done.AdapterVersion = old.ID, old.Platform, old.Action, old.Source, Version
	raw, _ := json.Marshal(done)
	original, _ := json.Marshal(old)
	_, err := s.store.Exec("UPDATE tasks SET review=? WHERE id=? AND result=? AND review IS NULL", raw, old.ID, original)
	if err != nil {
		return old
	}
	return s.TaskStatus(q.ID)
}
