package social

import (
	"context"
	"encoding/json"
	"github.com/cht123456abc/ai-social-mcp/internal/testutil"
	"github.com/go-rod/rod"
	"path/filepath"
	"testing"
	"time"
)

type reviewOnly struct {
	page  *rod.Page
	reads int
}

func (d *reviewOnly) Acquire(time.Duration)              {}
func (d *reviewOnly) Release()                           {}
func (d *reviewOnly) CapabilityPage() (*rod.Page, error) { return d.page, nil }
func (d *reviewOnly) Close()                             {}
func (d *reviewOnly) Source() string                     { return "demo-rod" }
func (d *reviewOnly) Review(_ context.Context, _ View, _ Result, q map[string]any) string {
	d.reads++
	if q["title"] == "matching" {
		return "post-1"
	}
	return ""
}

func TestReviewPreservesReservation(t *testing.T) {
	d := &reviewOnly{page: testutil.NewRodTarget(t.Context(), "https://demo.example/").Page}
	s, e := New(filepath.Join(t.TempDir(), "tasks.sqlite"), map[string]Session{"demo": d})
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	if err := s.Install([]Platform{{Name: "demo", Home: "https://demo.example/", Identify: func(context.Context, *rod.Page) Result { return DataResult("user", nil) }, Review: d.Review}}); err != nil {
		t.Fatal(err)
	}
	id := Digest("intent")
	old := Uncertain(id)
	old.Platform = "demo"
	old.Source = d.Source()
	old.Action = "sample.write"
	alias := Digest("other spelling")
	if _, won := s.store.reserveIntent(Fingerprint{ID: id, Key: "intent", Equivalent: []string{alias}}, old); !won {
		t.Fatal("reserve")
	}
	q := Task{ID: id}
	if s.CheckTask(t.Context(), q).Submission != "unknown" || d.reads != 0 {
		t.Fatal("lookup opened browser")
	}
	q.Verify = map[string]any{"title": "wrong"}
	if s.CheckTask(t.Context(), q).Submission != "unknown" {
		t.Fatal("unverified task changed")
	}
	q.Verify["title"] = "matching"
	if got := s.CheckTask(t.Context(), q); got.Receipt != "post-1" || got.Submission != "verified" {
		t.Fatal(got)
	}
	if got := s.TaskStatus(id); got.Receipt != "post-1" {
		t.Fatal(got)
	}
	if got, won := s.store.reserveIntent(Fingerprint{ID: alias, Key: "another-key"}, Uncertain(alias)); won || !got.Reused || got.ID != id || got.Receipt != "post-1" {
		t.Fatal("lost review via alias", got)
	}
	var raw []byte
	var original Result
	if e = s.store.QueryRow("SELECT result FROM tasks JOIN pending_guards ON task_id=id WHERE id=?", id).Scan(&raw); e != nil || json.Unmarshal(raw, &original) != nil || original.Submission != "unknown" {
		t.Fatal("lost history or guard", e)
	}
	if got, won := s.store.reserveIntent(Fingerprint{ID: id, Key: "new-key"}, old); won || !got.Reused || got.Receipt != "post-1" {
		t.Fatal(got)
	}
}
