package social

import (
	"context"
	"encoding/json"
	"time"
)

// PublicationReview is optional. Ordinary task lookups never open Chrome.
type PublicationReview struct {
	Title      string `json:"title"`
	Content    string `json:"content,omitempty"`
	Video      string `json:"video"`
	Visibility string `json:"visibility"`
	Published  string `json:"published" jsonschema:"Exact local minute from post detail"`
}

type publicationReader interface {
	Review(context.Context, string, PublicationReview) string
}

// CheckTask has no publish path. A matching observation supplements the original
// uncertainty without deleting the reservation, guard or historical result.
func (s *Service) CheckTask(ctx context.Context, q Task) (out Result) {
	old := s.TaskStatus(q.ID)
	if q.Verify == nil || old.Submission != "unknown" || old.Action != "publish_with_video" {
		return old
	}
	// Earlier ledgers lack a start time. New receipts also reject older
	// same-title posts and observations outside the verification window.
	if start, ok := old.Data["started_at"].(string); ok {
		at, e := ParsePublishedTime(q.Verify.Published, nil)
		issued, err := time.Parse(time.RFC3339, start)
		if e != nil || err != nil || at.Before(issued.Truncate(time.Minute)) || at.After(issued.Add(25*time.Minute)) {
			return old
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 70*time.Second)
	defer cancel()
	d := s.sessions[old.Platform]
	reader, ok := d.(publicationReader)
	if !ok || old.Source != d.Source() {
		return old
	}
	defer func() {
		if recover() != nil {
			out = old
		}
	}()
	ref := reader.Review(ctx, old.ID, *q.Verify)
	if !Valid(ref, 128) || ctx.Err() != nil {
		return old
	}
	done := Result{ID: old.ID, Platform: old.Platform, Action: old.Action, Source: old.Source, AdapterVersion: Version, State: "verified", Submission: "verified", Receipt: ref}
	raw, _ := json.Marshal(done)
	original, _ := json.Marshal(old)
	_, err := s.store.Exec("INSERT OR IGNORE INTO task_reviews(task_id,result) SELECT id,? FROM tasks WHERE id=? AND result=?", raw, old.ID, original)
	if err != nil {
		return old
	}
	return s.TaskStatus(q.ID)
}
