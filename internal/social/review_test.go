package social

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"
)

type reviewOnly struct {
	Session
	reads int
}

func (d *reviewOnly) Close()         {}
func (d *reviewOnly) Source() string { return "douyin-rod" }
func (d *reviewOnly) Review(_ context.Context, _ string, q PublicationReview) string {
	d.reads++
	if q.Title == "matching" {
		return "post-1"
	}
	return ""
}

func TestReviewPreservesReservation(t *testing.T) {
	d := &reviewOnly{}
	s, e := New(filepath.Join(t.TempDir(), "tasks.sqlite"), map[string]Session{"douyin": d})
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	id := Digest("intent")
	old := Uncertain(id)
	old.Platform = "douyin"
	old.Source = d.Source()
	old.Action = "publish_with_video"
	alias := Digest("other spelling")
	if _, won := s.store.reserveIntent(id, "intent", "guard", old, []string{alias}); !won {
		t.Fatal("reserve")
	}
	q := Task{ID: id}
	if s.CheckTask(t.Context(), q).Submission != "unknown" || d.reads != 0 {
		t.Fatal("lookup opened browser")
	}
	q.Verify = &PublicationReview{Title: "wrong"}
	if s.CheckTask(t.Context(), q).Submission != "unknown" {
		t.Fatal("unverified task changed")
	}
	q.Verify.Title = "matching"
	if got := s.CheckTask(t.Context(), q); got.Receipt != "post-1" || got.Submission != "verified" {
		t.Fatal(got)
	}
	if got := s.TaskStatus(id); got.Receipt != "post-1" {
		t.Fatal(got)
	}
	if got, won := s.store.reserveOperation(alias, "another-key", "another-guard", Uncertain(alias)); won || !got.Reused || got.ID != id || got.Receipt != "post-1" {
		t.Fatal("lost review via alias", got)
	}
	var raw []byte
	var original Result
	if e = s.store.QueryRow("SELECT result FROM tasks JOIN pending_guards ON task_id=id WHERE id=?", id).Scan(&raw); e != nil || json.Unmarshal(raw, &original) != nil || original.Submission != "unknown" {
		t.Fatal("lost history or guard", e)
	}
	if got, won := s.store.reserveOperation(id, "new-key", "guard", old); won || !got.Reused || got.Receipt != "post-1" {
		t.Fatal(got)
	}
}

func TestParsePublishedTimeAndTZ(t *testing.T) {
	t.Setenv("AI_SOCIAL_TZ", "UTC")
	if got, err := ParsePublishedTime("2026-12-18 10:15", nil); err != nil || !got.Equal(time.Date(2026, 12, 18, 10, 15, 0, 0, time.UTC)) {
		t.Fatalf("UTC parse failed: %v %v", got, err)
	}
	// Explicit RFC3339 offset overrides AI_SOCIAL_TZ.
	if got, err := ParsePublishedTime("2026-12-18T18:15:00+08:00", nil); err != nil || !got.Equal(time.Date(2026, 12, 18, 10, 15, 0, 0, time.UTC)) {
		t.Fatalf("RFC3339 parse failed: %v %v", got, err)
	}
	// Fixed numeric offset spec works without tzdata.
	t.Setenv("AI_SOCIAL_TZ", "+09:00")
	if got, err := ParsePublishedTime("2026/12/18 19:15:30", nil); err != nil || !got.Equal(time.Date(2026, 12, 18, 10, 15, 30, 0, time.UTC)) {
		t.Fatalf("offset parse failed: %v %v", got, err)
	}
	// English dashboard format works as well.
	if got, err := ParsePublishedTime("Dec 18, 2026 7:15 PM", nil); err != nil || !got.Equal(time.Date(2026, 12, 18, 10, 15, 0, 0, time.UTC)) {
		t.Fatalf("english format parse failed: %v %v", got, err)
	}
	// Unset AI_SOCIAL_TZ falls back to CST (+08:00).
	t.Setenv("AI_SOCIAL_TZ", "")
	if got, err := ParsePublishedTime("2026年12月18日 18:15", nil); err != nil || !got.Equal(time.Date(2026, 12, 18, 10, 15, 0, 0, time.UTC)) {
		t.Fatalf("default CST parse failed: %v %v", got, err)
	}

	// Verify CheckTask accepts ISO/RFC3339 timestamps inside the verification window.
	d := &reviewOnly{}
	s, err := New(filepath.Join(t.TempDir(), "tasks.sqlite"), map[string]Session{"douyin": d})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	id := Digest("iso-review-intent")
	old := Uncertain(id)
	old.Platform = "douyin"
	old.Source = d.Source()
	old.Action = "publish_with_video"
	old.Data = map[string]any{"started_at": "2026-12-18T10:00:00Z"}
	if _, won := s.store.reserveOperation(id, "iso-key", "iso-guard", old); !won {
		t.Fatal("reserve")
	}
	got := s.CheckTask(t.Context(), Task{
		ID: id,
		Verify: &PublicationReview{
			Title:     "matching",
			Published: "2026-12-18T18:05:00+08:00",
		},
	})
	if got.Submission != "verified" || got.Receipt != "post-1" {
		t.Fatalf("expected RFC3339 verification to succeed, got %+v", got)
	}
}
