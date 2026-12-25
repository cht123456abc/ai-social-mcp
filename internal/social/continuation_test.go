package social

import (
	"context"
	"net/url"
	"testing"
	"time"

	"github.com/go-rod/rod"
)

func TestBrowserContinuationJournal(t *testing.T) {
	l, err := openLedger(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	s := &Service{store: l}
	g := &grant{id: "task", scope: Scope{Action: "demo.remove", Platform: "example", Account: "owner"}}
	old := g.pending()
	if !l.createTask(old) {
		t.Fatal("create")
	}
	g.prior = &old
	if !l.advanceReview(old, g.pending(), true) || l.advanceReview(old, g.pending(), true) || l.status(old.ID).Stage != "resumed" {
		t.Fatal("double claim")
	}
	g.work.Submitted = true
	if !s.saveBrowser(g, g.pending()) || s.saveBrowser(g, g.pending()) || l.status(old.ID).Stage != "submit_attempted" {
		t.Fatal("double dispatch")
	}
	done := Verified("owner", "proof")
	done.ID = g.id
	if !s.saveBrowser(g, done) || s.saveBrowser(g, done) || l.status(old.ID).Submission != "verified" || l.complete(old) {
		t.Fatal("terminal")
	}
}

type scopedController struct{ controller }

func (scopedController) DataRoot() string         { return "" }
func (scopedController) KeepEditor(time.Duration) {}

func TestScopedContinuation(t *testing.T) {
	const page = "https://manager.example/items"
	const slot = "demo"
	const business = "item.remove"
	p := Platform{Name: slot, Home: "https://example.org/", ReadPages: []string{page}, WritePage: page,
		PagePolicy: func(string, Authorization) PageCheck {
			return func(context.Context, *rod.Page, string) Result { return Success() }
		},
		PageRequest: func(*url.URL, string, bool) bool { return false }}
	s, err := New(":memory:", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err = s.Install([]Platform{p}); err != nil {
		t.Fatal(err)
	}
	id := Digest([]string{"browser", slot, business, "same"})
	a := &Authorization{Confirm: true, Account: "owner", Values: []string{"item"}, ResumeTask: id}
	req := BrowserArgs{URL: page, Platform: slot, Business: business, Key: "same", Authorize: a}
	original := &grant{id: id, scope: Scope{Platform: slot, Action: business, Account: a.Account}}
	original.work.CheckPage = p.PagePolicy(business, *a)
	original.work.Values = []string{"item"}
	r := original.pending()
	if !s.store.createTask(r) {
		t.Fatal("create")
	}
	reject := func() {
		t.Helper()
		if g, _ := s.begin(t.Context(), scopedController{}, req); g != nil {
			t.Fatal("unsafe continuation")
		}
	}
	a.Values = []string{"changed"}
	reject()
	a.Values = []string{"item"}
	a.Account = "other"
	reject()
	a.Account = "owner"
	req.URL = page + "?copy"
	reject()
	req.URL = page
	if g, _ := s.begin(t.Context(), scopedController{}, req); g == nil || g.work.Document != page {
		t.Fatal("expected scoped grant")
	}
	s.forget(slot)
	r.Stage = "submit_attempted"
	if !s.store.complete(r) {
		t.Fatal("store")
	}
	reject()
}
