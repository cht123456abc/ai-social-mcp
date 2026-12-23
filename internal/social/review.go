package social

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
)

// Keep the same key namespace as reserveIntent, including across aliases.
func taskKey(name, account, action, key string) string {
	return Digest([]string{name, account, action, key})
}

func (s *Service) lookup(q Task) Result {
	if q.ID != "" && q.Platform == "" && q.Account == "" && q.Action == "" && q.Key == "" {
		return s.TaskStatus(q.ID)
	}
	name, alias, has := strings.Cut(q.Platform, ":")
	if q.ID != "" || !ValidName(name) || has && (!ValidName(alias) || alias == "default") || !Valid(q.Account, 128) || !validBusiness(q.Action) || !Valid(q.Key, 128) {
		return Fail("invalid_input", "ledger", "传 task_id 或完整的 platform、account、action、key。")
	}
	var id string
	err := s.store.QueryRow("SELECT task_id FROM task_keys WHERE key=?", taskKey(name, q.Account, q.Action, q.Key)).Scan(&id)
	if err != nil && err != sql.ErrNoRows {
		return dbFailure()
	}
	r := s.TaskStatus(id)
	if r.ID != "" && (r.Platform != q.Platform || r.Account != q.Account || r.Action != q.Action) {
		return s.TaskStatus("")
	}
	return r
}

// Review reads the original account and attaches a receipt to the recorded task.
func (s *Service) CheckTask(ctx context.Context, q Task) Result {
	old := s.lookup(q)
	if q.Verify == nil || old.Submission != "unknown" {
		return old
	}
	p := s.platform(old.Platform)
	if p.Review == nil || p.Identify == nil {
		return old
	}
	// A task may predate evidence collection, or have stopped before the
	// editor acknowledged anything. A later list match cannot fill this gap.
	proof, _ := old.Data["review_digest"].(string)
	if old.Account == "" || len(proof) != 64 || old.Data["sent_at"] == nil {
		old.Advice = "原任务缺少提交关联证据，无法自动复核。先在原账号管理页核对，禁止重发。若有独立故障线索，可继续只读诊断。"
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
	return s.TaskStatus(old.ID)
}
