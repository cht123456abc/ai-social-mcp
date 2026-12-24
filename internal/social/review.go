package social

import (
	"context"
	"encoding/json"
)

// Review reads the original account and attaches a receipt to the recorded task.
func (s *Service) CheckTask(ctx context.Context, q Task) Result {
	old := s.TaskStatus(q.ID)
	if old.Source == "smart-browser" || q.Verify == nil || old.Submission != "unknown" {
		return old
	}
	p := s.platform(old.Platform)
	if p.Review == nil || p.Identify == nil {
		return old
	}
	// A task may predate evidence collection, or have stopped before the
	// editor acknowledged anything. A later list match cannot fill this gap.
	proof, _ := old.Data["review_digest"].(string)
	bound := len(proof) == 64 && old.Data["sent_at"] != nil
	lookupOnly := p.AllowUnboundMatch && len(q.Verify) > 0 && old.Data["review_digest"] == nil && old.Data["sent_at"] == nil
	if old.Account == "" || (!bound && !lookupOnly) {
		old.Advice = "原任务缺少提交关联证据，无法自动复核。先在原账号管理页核对。若有独立故障线索，可继续只读诊断。"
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
	if !bound {
		old.Data = map[string]any{"started_at": old.Data["started_at"], "matched_receipt": ref}
		old.Advice = "原账号有唯一匹配作品。原任务缺少提交摘要，保留未知状态，勿重发。"
		return old
	}
	done := Verified(old.Account, ref)
	done.ID, done.Platform, done.Action, done.Source, done.AdapterVersion = old.ID, old.Platform, old.Action, old.Source, Version
	path, _ := old.Data["pending_path"].(string)
	repairPath(&done, path)
	raw, _ := json.Marshal(done)
	original, _ := json.Marshal(old)
	_, err := s.store.Exec("UPDATE tasks SET review=? WHERE id=? AND result=? AND review IS NULL", raw, old.ID, original)
	if err != nil {
		return old
	}
	return s.TaskStatus(old.ID)
}
