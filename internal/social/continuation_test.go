package social

import (
	"context"
	"net/url"
	"path/filepath"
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
	action := managedAction(business, page)
	action.Resume = "only during preparation"
	action.AllowResume = true
	p := Platform{Name: slot, Home: "https://example.org/", ReadPages: []string{page}, BrowserActions: []BrowserAction{action}}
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
	original.work.AllowResume = true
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

func TestProtectedEntryCannotDowngrade(t *testing.T) {
	const page = "https://studio.example/items"
	for _, alias := range []string{page + "?other", page + "/", "https://studio.example:443/items", "https://studio.example./items", "https://studio.example/other/../items", "https://studio.example/%69tems"} {
		if !overlapsWritePage(page, alias, nil) || !overlapsWritePage(page, "https://studio.example/other", []string{alias}) {
			t.Errorf("unprotected alias %s", alias)
		}
	}
}

func TestMultipleManagedActions(t *testing.T) {
	const page = "https://studio.example/items"
	const second = "https://studio.example/review"
	p := Platform{Name: "demo", Home: "https://studio.example/", ReadPages: []string{page, second}}
	for _, tc := range []struct{ name, entry string }{{"item.remove", page}, {"item.archive", page}, {"item.review", second}} {
		p.BrowserActions = append(p.BrowserActions, managedAction(tc.name, tc.entry))
	}
	s, err := New(":memory:", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err = s.Install([]Platform{p}); err != nil {
		t.Fatal(err)
	}
	if s.Discover("demo", "").Data["write_page"] != nil {
		t.Fatal("ambiguous write_page")
	}
	for _, a := range p.BrowserActions {
		if s.Discover("demo", a.Business).Data["url"] != a.URL {
			t.Fatal(a.Business)
		}
		in := BrowserArgs{Platform: "demo", Business: a.Business, URL: a.URL, Key: "demo", Authorize: &Authorization{Account: "owner", Confirm: true, Values: []string{"target"}}}
		g, _ := s.begin(t.Context(), scopedController{}, in)
		if g == nil || g.work.Document != a.URL || g.work.CheckPage == nil {
			t.Fatal("missing managed scope", a.Business)
		}
		s.forget("demo")
		in.URL = "https://studio.example/elsewhere"
		if g, _ = s.begin(t.Context(), scopedController{}, in); g != nil {
			t.Fatal("wrong entry")
		}
	}
}

func TestResumeRequiresProof(t *testing.T) {
	const page = "https://studio.example/items"
	p := Platform{Name: "demo", Home: "https://studio.example/", ReadPages: []string{page}, BrowserActions: []BrowserAction{managedAction("item.remove", page)}}
	s, err := New(":memory:", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err = s.Install([]Platform{p}); err != nil {
		t.Fatal(err)
	}
	a := &Authorization{Account: "owner", Confirm: true, Values: []string{"item"}}
	req := BrowserArgs{Platform: "demo", Business: "item.remove", URL: page, Key: "test", Authorize: a}
	g, _ := s.begin(t.Context(), scopedController{}, req)
	if g == nil {
		t.Fatal("missing grant")
	}
	if !s.store.createTask(g.pending()) {
		t.Fatal("journal")
	}
	s.forget("demo")
	a.ResumeTask = g.id
	if next, _ := s.begin(t.Context(), scopedController{}, req); next != nil {
		t.Fatal("resume without explicit policy")
	}
}

func managedAction(name, page string) BrowserAction {
	return BrowserAction{Business: name, URL: page, Summary: "manage", Verify: "inventory", Values: []string{"id"},
		PagePolicy: func(string, Authorization) PageCheck {
			return func(context.Context, *rod.Page, string) Result { return Success() }
		}, PageRequest: func(*url.URL, string, bool) bool { return false }}
}

func TestProtectedScopeAndRecoveryRace(t *testing.T) {
	const page = "https://studio.example/items"
	a := managedAction("item.remove", page)
	a.Resume, a.AllowResume = "only before submit", true
	p := Platform{Name: "demo", Home: "https://studio.example/", ReadPages: []string{page}, BrowserActions: []BrowserAction{a}}
	file := filepath.Join(t.TempDir(), "tasks.sqlite")
	open := func() *Service {
		s, err := New(file, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { s.Close() })
		if err = s.Install([]Platform{p}); err != nil {
			t.Fatal(err)
		}
		return s
	}
	s := open()
	auth := &Authorization{Account: "owner", Confirm: true, Values: []string{"item"}}
	req := BrowserArgs{Platform: "demo", Business: "item.remove", URL: page, Key: "key", Authorize: auth}
	reject := func(in BrowserArgs) {
		t.Helper()
		if g, _ := s.begin(t.Context(), scopedController{}, in); g != nil {
			t.Fatal("unexpected grant", in.Business, in.URL)
		}
	}
	copyReq := req
	copyReq.Backend = &Backend{}
	reject(copyReq)
	copyReq.Business = "item.edit"
	reject(copyReq)
	copyReq.URL = p.Home
	copyReq.Backend.Pages = []string{page + "?variant"}
	reject(copyReq)
	copyReq.Backend = &Backend{Prepare: []string{page}}
	reject(copyReq)
	copyReq.Backend = &Backend{}
	backend, _ := s.begin(t.Context(), scopedController{}, copyReq)
	if backend == nil || !backend.work.ProtectedPage(page+"?fetch") {
		t.Fatal("backend fetch not protected")
	}
	s.forget("demo")
	copyReq.Backend = nil
	generic, _ := s.begin(t.Context(), scopedController{}, copyReq)
	if generic == nil || !generic.work.ProtectedPage(page+"/") || generic.work.ProtectedPage(p.Home) {
		t.Fatal("later generic navigation not restricted")
	}
	s.forget("demo")
	g, _ := s.begin(t.Context(), scopedController{}, req)
	if g == nil || !g.work.RequireRequest || g.work.AllowForm {
		t.Fatal("unexpected scope")
	}
	old := g.pending()
	auth.ResumeTask = g.id
	if !s.store.createTask(old) {
		t.Fatal("journal")
	}
	s.forget("demo")
	req.Key = "wrong"
	reject(req)
	req.Key = "key"
	delete(old.Data, "target_digest")
	if !s.store.complete(old) {
		t.Fatal("clear digest")
	}
	reject(req)
	old = g.pending()
	if !s.store.complete(old) {
		t.Fatal("restore legacy evidence")
	}
	peers := []*Service{open(), open()}
	claims := make([]*grant, len(peers))
	for i, peer := range peers {
		claims[i], _ = peer.begin(t.Context(), scopedController{}, req)
		if claims[i] == nil {
			t.Fatal("reopen interrupted legacy preparation")
		}
	}
	winners := make(chan int, 2)
	for i, peer := range peers {
		go func() {
			if peer.store.advanceReview(old, claims[i].pending(), true) {
				winners <- i
			} else {
				winners <- -1
			}
		}()
	}
	i, j := <-winners, <-winners
	if (i < 0) == (j < 0) {
		t.Fatal("concurrent resume", i, j)
	}
	winner := max(i, j)
	for _, index := range []int{1 - winner, winner} {
		claim := claims[index]
		claim.work.Submitted = true
		if peers[index].saveBrowser(claim, claim.pending()) != (index == winner) {
			t.Fatal("lease lost or stale claim submitted")
		}
	}
	reject(req)
}

type proofController struct {
	scopedController
	result Result
	calls  int
}

func (*proofController) Acquire(time.Duration) {}
func (*proofController) Release()              {}
func (*proofController) Close()                {}
func (*proofController) WritesEnabled() bool   { return true }
func (d *proofController) Control(_ context.Context, _ *BrowserWork, _ BrowserArgs, _ func(string) bool) Result {
	d.calls++
	return d.result
}

func TestGrantExpiryAndConflictingProof(t *testing.T) {
	s, err := New(":memory:", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	d := &proofController{}
	s.sessions.Store("demo", d)
	g := &grant{id: "test", scope: Scope{Platform: "demo", Account: "owner", Action: "item.edit"}, started: true}
	g.work.Submitted = true
	if !s.store.createTask(g.pending()) {
		t.Fatal("journal")
	}
	s.installGrant(d, g)
	in := BrowserArgs{Platform: "demo", Action: "verify", Grant: g.token}
	for _, proof := range []Result{Verified("other", "receipt"), {Receipt: "receipt", Account: "owner"}} {
		d.result = proof
		if r := s.interact(t.Context(), in); r.Submission != "unknown" || s.TaskStatus(g.id).Submission != "unknown" {
			t.Fatalf("conflicting proof accepted: %+v", r)
		}
	}
	g.until = time.Now().Add(-time.Second)
	d.result = Verified("owner", "receipt")
	if r := s.interact(t.Context(), in); r.Code == "" || d.calls != 2 {
		t.Fatal("expired grant", r, d.calls)
	}
}

type dispatchController struct{ proofController }

func (d *dispatchController) Control(_ context.Context, _ *BrowserWork, _ BrowserArgs, before func(string) bool) Result {
	if !before("act.click") {
		return PageError()
	}
	d.calls++
	return Success()
}
func TestReplacedGrantCannotPrepare(t *testing.T) {
	s, err := New(":memory:", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	d := &dispatchController{}
	s.sessions.Store("demo", d)
	g := &grant{id: "test", scope: Scope{Platform: "demo", Account: "owner", Action: "item.edit"}}
	g.work.AllowResume = true
	s.installGrant(d, g)
	in := BrowserArgs{Platform: "demo", Action: "act", Op: "click", Ref: "ref", Grant: g.token}
	for range 2 {
		if r := s.interact(t.Context(), in); r.Code != "" {
			t.Fatal(r)
		}
	}
	old := g.pending()
	replacement := g.pending()
	replacement.Stage = "resumed"
	replacement.Data["lease_digest"] = Digest("other")
	if !s.store.advanceReview(old, replacement, true) {
		t.Fatal("claim")
	}
	if r := s.interact(t.Context(), in); d.calls != 2 || r.Submission != "unknown" {
		t.Fatal("stale grant", d.calls, r)
	}
	if _, ok := s.grants.Load("demo"); ok {
		t.Fatal("still active")
	}
}
