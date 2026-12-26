package social

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/testutil"
	"github.com/go-rod/rod"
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

func TestReviewPreservesOriginalResult(t *testing.T) {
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
	old.Account = "user"
	if !s.store.createTask(old) {
		t.Fatal("create task")
	}
	q := Task{ID: id}
	if s.CheckTask(t.Context(), q).Submission != "unknown" || d.reads != 0 {
		t.Fatal("lookup opened browser")
	}
	q.Verify = map[string]any{"title": "matching"}
	if got := s.CheckTask(t.Context(), q); got.Submission != "unknown" || d.reads != 0 {
		t.Fatal("review without editor evidence", got)
	}
	old.Data = map[string]any{"pending_path": "upload.fill.submit", "review_digest": Digest("post-1"), "sent_at": "2026-12-23T00:00:00Z"}
	if !s.store.complete(old) {
		t.Fatal("checkpoint")
	}
	q.Verify = map[string]any{"title": "wrong"}
	if s.CheckTask(t.Context(), q).Submission != "unknown" {
		t.Fatal("unverified task changed")
	}
	q.Verify["title"] = "matching"
	if got := s.CheckTask(t.Context(), q); got.Receipt != "post-1" || got.Submission != "verified" {
		t.Fatal(got)
	}
	if got := s.TaskStatus(id); got.Receipt != "post-1" || got.Next != "deliver_then_repair" || got.Data["repair_path"] == nil {
		t.Fatal(got)
	}
	var raw []byte
	var original Result
	if e = s.store.QueryRow("SELECT result FROM tasks WHERE id=?", id).Scan(&raw); e != nil || json.Unmarshal(raw, &original) != nil || original.Submission != "unknown" {
		t.Fatal("lost original outcome", e)
	}
}

func TestReceiptCheckpoint(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tasks.sqlite")
	s, err := New(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	d := &reviewOnly{page: testutil.NewRodTarget(t.Context(), "https://demo.example/").Page}
	if err = s.Install([]Platform{{Name: "demo", Home: "https://demo.example/", Review: d.Review}}); err != nil {
		t.Fatal(err)
	}
	scope := Scope{Platform: "demo", Account: "owner", Action: "demo.write"}
	plan := Intent{Execute: func(ctx context.Context, submit Submit) Result {
		Observe(ctx, "premature")
		if err := submit(func() error { return nil }); err != nil {
			t.Fatal(err)
		}
		Observe(ctx, "original")
		if err := submit(func() error { t.Error("second click"); return nil }); err == nil {
			t.Error("second submit accepted")
		}
		Observe(ctx, "replacement")
		panic("lost response")
	}}
	r := s.executeIntent(t.Context(), d.Source(), scope, plan, func(bool) bool { return true })
	s.Close()
	s, err = New(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	got := s.TaskStatus(r.ID)
	if got.Stage != "accepted" || got.Submission != "unknown" || got.Data["review_digest"] != Digest("original") || got.Data["sent_at"] == nil {
		t.Fatal(got)
	}
}

func TestPreflightHasNoSubmitGrant(t *testing.T) {
	s, err := New(filepath.Join(t.TempDir(), "tasks.sqlite"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	scope := Scope{Platform: "demo", Account: "owner", Action: "demo.write"}
	for _, tc := range []struct {
		result          Result
		onOrigin, ready bool
	}{
		{DataResult("owner", map[string]any{"ready": true}), true, true},
		{DataResult("owner", map[string]any{"ready": true}), false, false},
		{Verified("owner", "unexpected"), true, false},
	} {
		plan := Intent{PreflightOnly: true, Execute: func(_ context.Context, submit Submit) Result {
			if submit != nil {
				t.Fatal("preflight received a submit grant")
			}
			return tc.result
		}}
		r := s.executeIntent(t.Context(), "fixture", scope, plan, func(bool) bool { return tc.onOrigin })
		if (r.State == "ok") != tc.ready || r.Submission != "not_sent" || r.ID != "" || r.Receipt != "" {
			t.Fatal(r)
		}
	}
	var count int
	if err := s.store.QueryRow("SELECT count(*) FROM tasks").Scan(&count); err != nil || count != 0 {
		t.Fatal("unexpected preflight task", count, err)
	}
}

func TestUnboundMatchNeverBecomesTaskReceipt(t *testing.T) {
	d := &reviewOnly{page: testutil.NewRodTarget(t.Context(), "https://demo.example/").Page}
	s, err := New(filepath.Join(t.TempDir(), "tasks.sqlite"), map[string]Session{"demo": d})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	account := "other"
	if err = s.Install([]Platform{{Name: "demo", Home: "https://demo.example/", Identify: func(context.Context, *rod.Page) Result { return DataResult(account, nil) }, Review: d.Review, AllowUnboundMatch: true}}); err != nil {
		t.Fatal(err)
	}
	old := Uncertain("unbound")
	old.Platform, old.Source, old.Action, old.Account = "demo", d.Source(), "demo.write", "owner"
	old.Data = map[string]any{"started_at": "2026-01-01T01:02:03Z"}
	if !s.store.createTask(old) {
		t.Fatal("create task")
	}
	q := Task{ID: old.ID, Verify: map[string]any{"title": "matching"}}
	if got := s.CheckTask(t.Context(), q); got.Data["matched_receipt"] != nil || d.reads != 0 {
		t.Fatal("wrong owner", got)
	}
	account = "owner"
	got := s.CheckTask(t.Context(), q)
	if got.Submission != "unknown" || got.Receipt != "" || got.Data["matched_receipt"] != "post-1" || d.reads != 1 {
		t.Fatal(got)
	}
	if stored := s.TaskStatus(old.ID); stored.Submission != "unknown" || stored.Data["matched_receipt"] != nil {
		t.Fatal("changed original", stored)
	}
}

func TestSubmitSingleAttempt(t *testing.T) {
	for _, mode := range []string{"success", "error", "panic"} {
		t.Run(mode, func(t *testing.T) {
			s, err := New(":memory:", nil)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			var clicks atomic.Int32
			plan := Intent{Execute: func(ctx context.Context, submit Submit) Result {
				var group sync.WaitGroup
				for range 12 {
					group.Go(func() {
						defer func() {
							if r := recover(); r != nil && mode != "panic" {
								t.Errorf("unexpected panic: %v", r)
							}
						}()
						_ = submit(func() error {
							clicks.Add(1)
							switch mode {
							case "error":
								return errors.New("transport")
							case "panic":
								panic("lost response")
							}
							return nil
						})
					})
				}
				group.Wait()
				return Verified("owner", "id")
			}}
			r := s.executeIntent(t.Context(), "test", Scope{Platform: "demo", Account: "owner", Action: "item.create"}, plan, func(bool) bool { return true })
			if clicks.Load() != 1 || (r.Submission == "verified") != (mode == "success") || mode != "success" && r.Submission != "unknown" {
				t.Fatalf("clicks %d, result %v", clicks.Load(), r.Submission)
			}
		})
	}
}
