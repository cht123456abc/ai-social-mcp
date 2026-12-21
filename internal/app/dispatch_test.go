package app

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

type probe struct {
	social.Session
	name          string
	before, after social.Result
	calls         atomic.Int32
	panicBefore   bool
}

func (p *probe) Source() string { return p.name }
func (p *probe) Prepare(ctx context.Context, c social.Command) social.Result {
	r := p.Session.(social.Preparer).Prepare(ctx, c)
	if p.panicBefore {
		panic("page invalid")
	}
	if p.before.Code != "" {
		return p.before
	}
	return r
}
func (p *probe) Perform(ctx context.Context, c social.Command) social.Result {
	p.calls.Add(1)
	if p.after.Code != "" {
		return p.after
	}
	return social.LegacyOperations(p.Session)[c.Op](ctx, c)
}
func (p *probe) Legacy() social.Legacy {
	entries := social.LegacyOperations(p.Session)
	for op := range entries {
		entries[op] = p.Perform
	}
	return entries
}
func backend(name string) *probe { return &probe{Session: newFixture(), name: name} }
func newTestService(t *testing.T, d social.Session) (*social.Service, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test.sqlite")
	s, err := social.New(path, map[string]social.Session{"xiaohongshu": d})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s, path
}
func actionService(t *testing.T, d social.Session) *social.Service {
	s, _ := newTestService(t, d)
	return s
}
func input() social.Video {
	return social.Video{Platform: "xiaohongshu", Account: fixtureAccount, Video: sampleVideo, Title: "视频", Content: "离线", Tags: []string{"样例"}, Key: "k"}
}
func testDB(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func commentCommand() social.Command {
	return social.Command{Op: "post_comment_to_feed", Scope: social.Scope{Platform: "xiaohongshu", Account: fixtureAccount, Confirm: true, Key: "k"}, Feed: "n1", Interaction: social.Interaction{Text: "不应写入日志的文字"}}
}
func TestDriverPolicy(t *testing.T) {
	rod := backend("xhs-rod")
	s := actionService(t, rod)
	c := commentCommand()
	if r := s.Invoke(t.Context(), c); r.Source != "xhs-rod" || r.State != "verified" {
		t.Fatal(r)
	}
	if r := s.Invoke(t.Context(), c); !r.Reused || rod.calls.Load() != 1 {
		t.Fatal("duplicate submission", r)
	}
	for _, test := range []struct{ code, next string }{{"permission", "user"}, {"login_required", "user"}, {"verification", "user"}, {"page_changed", "stop"}, {"timeout", "stop"}} {
		rod.before = social.Fail(test.code, "preflight", "")
		c.Key = test.code
		c.Text = test.code
		r := s.Invoke(t.Context(), c)
		if r.Code != test.code || r.Next != test.next || rod.calls.Load() != 1 {
			t.Fatal(r)
		}
	}
	rod.before = social.Result{}
	rod.panicBefore = true
	if r := s.Invoke(t.Context(), c); r.Code != "page_changed" || r.Next != "stop" {
		t.Fatal(r)
	}
	session := rod.Session.(interface {
		TryLock() bool
		Unlock()
	})
	if !session.TryLock() {
		t.Fatal("preflight panic leaked session lease")
	}
	session.Unlock()
}
func TestDriverUnknown(t *testing.T) {
	a := backend("xhs-rod")
	a.after = social.Fail("page_changed", "submit", "")
	s, path := newTestService(t, a)
	c := commentCommand()
	r := s.Invoke(t.Context(), c)
	if r.Next != "verify_first" || r.Submission != "unknown" || r.ID == "" || a.calls.Load() != 1 {
		t.Fatal(r)
	}

	c.Key = "new"
	if r2 := s.Invoke(t.Context(), c); !r2.Reused || r2.ID != r.ID || r2.Next != "verify_first" || a.calls.Load() != 1 {
		t.Fatal(r2)
	}
	var raw []byte
	if err := testDB(t, path).QueryRow("SELECT result FROM tasks WHERE id=?", r.ID).Scan(&raw); err != nil || strings.Contains(string(raw), c.Text) {
		t.Fatal("ledger not sanitized")
	}
}
func TestConcurrentDedup(t *testing.T) {
	a := backend("xhs-rod")
	s := actionService(t, a)
	c := commentCommand()
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			r := s.Invoke(t.Context(), c)
			if r.State != "verified" {
				t.Error(r)
			}
		})
	}
	wg.Wait()
	if a.calls.Load() != 1 {
		t.Fatal(a.calls.Load())
	}
	c.Text = "changed"
	if r := s.Invoke(t.Context(), c); r.Code != "key_conflict" {
		t.Fatal(r)
	}
}
func TestDiagnosticRetention(t *testing.T) {
	s, path := newTestService(t, newFixture())
	c := commentCommand()
	for i := range 260 {
		c.Key = string(rune('一' + i))
		c.Text = c.Key
		if r := s.Invoke(t.Context(), c); r.State != "verified" {
			t.Fatal(r)
		}
	}
	var n int
	if e := testDB(t, path).QueryRow("SELECT count(*) FROM diagnostics").Scan(&n); e != nil || n != 256 {
		t.Fatal(n, e)
	}
}
func TestUnknownToggleCannotChangeKey(t *testing.T) {
	a := backend("xhs-rod")
	s := actionService(t, a)
	c := commentCommand()
	c.Op = "like_feed"
	c.Text = ""
	a.after = social.PageError()
	r := s.Invoke(t.Context(), c)
	c.Key = "new-key"
	if retry := s.Invoke(t.Context(), c); retry.ID != r.ID || retry.Next != "verify_first" || a.calls.Load() != 1 {
		t.Fatal(r, retry)
	}
}
func TestNativeRestrictions(t *testing.T) {
	s := actionService(t, newFixture())
	c := social.Command{Scope: social.Scope{Platform: "xiaohongshu", Account: fixtureAccount, Confirm: true, Key: "v"}, Op: "publish_with_video", Media: input()}
	for _, bad := range []string{"https://example.invalid/file", "/tmp/video", ""} {
		c.Media.Video = bad
		if r := s.Invoke(t.Context(), c); r.Submission != "not_sent" || r.Code == "" {
			t.Fatal(r)
		}
	}
	c.Media = input()
	c.Visibility = "不存在的可见范围"
	if r := s.Invoke(t.Context(), c); r.Code != "invalid_input" {
		t.Fatal(r)
	}
}

func TestDeleteGuard(t *testing.T) {
	d := backend("xhs-rod")
	s := actionService(t, d)
	c := social.Command{Op: "delete_post", Scope: social.Scope{Platform: "xiaohongshu", Account: fixtureAccount, Confirm: true, Key: "one"}, Feed: "n1"}
	if r := s.Invoke(t.Context(), c); r.Code != "invalid_input" {
		t.Fatal(r)
	}
	c.Patch = &social.Edit{Title: "样例图文"}
	c.Feed = "n2"
	if r := s.Invoke(t.Context(), c); r.Code != "permission" {
		t.Fatal(r)
	}
	c.Feed = "n1"
	if r := s.Invoke(t.Context(), c); r.Submission != "not_sent" || r.Code != "target_mismatch" {
		t.Fatal(r)
	}
	c.Key = "two"
	c.Patch.Title = "样例视频"
	d.after = social.Uncertain("")
	r := s.Invoke(t.Context(), c)
	if r.Submission != "unknown" || r.ID == "" {
		t.Fatal(r)
	}
	c.Key = "three"
	c.Patch.Title = "改名"
	if got := s.Invoke(t.Context(), c); got.ID != r.ID || !got.Reused || d.calls.Load() != 2 {
		t.Fatal(got)
	}
}

func TestPublishPreflightNotSentReleasesReservation(t *testing.T) {
	d := backend("douyin-rod")
	d.after = social.Fail("timeout", "publish_preflight", "发布前在 configure 阶段未就绪，尚未点击发布。")
	d.after.Data = map[string]any{"phase": "configure", "reason": "uploading"}
	s := actionService(t, d)

	c := social.Command{
		Scope: social.Scope{Platform: "xiaohongshu", Account: fixtureAccount, Confirm: true, Key: "pub-1"},
		Op:    "publish_with_video",
		Media: input(),
	}
	r := s.Invoke(t.Context(), c)
	if r.Code != "timeout" || r.Stage != "publish_preflight" || r.Submission != "not_sent" || r.Next != "stop" || r.ID != "" {
		t.Fatalf("expected not_sent publish_preflight failure, got %+v", r)
	}
	if r.Data["phase"] != "configure" || r.Data["reason"] != "uploading" {
		t.Fatalf("expected diagnostic data preserved, got %+v", r.Data)
	}

	// Clearing the preflight condition allows retrying the exact same video and key.
	d.after = social.Result{}
	r2 := s.Invoke(t.Context(), c)
	if r2.Submission != "verified" || r2.Reused || r2.Receipt == "" {
		t.Fatalf("expected clean retry after not_sent preflight, got %+v", r2)
	}
}

func TestBusinessSuggestion(t *testing.T) {
	s, path := newTestService(t, newFixture())
	c := social.Command{Scope: social.Scope{Platform: "xiaohongshu"}, Op: "browser_close"}
	closeTab := func(name string) social.Result {
		c.Browser.Business = name
		return s.Invoke(t.Context(), c)
	}
	if got := closeTab("private user input"); got.Code != "invalid_input" {
		t.Fatal(got)
	}
	for _, name := range []string{"", "channel_analytics", "list_feeds", "list_comments", "list_comments"} {
		if got := closeTab(name); got.Code != "" || got.Data["evolution"] != nil {
			t.Fatal(got)
		}
	}
	if got := closeTab("list_comments"); got.Data["evolution"] == nil {
		t.Fatal(got)
	}
	if got := s.DeclineSuggestion(c.Platform, "list_comments"); got.Code != "" {
		t.Fatal(got)
	}
	if got := closeTab("list_comments"); got.Data["evolution"] != nil {
		t.Fatal(got)
	}
	var completed, prompted, declined int
	err := testDB(t, path).QueryRow("SELECT count(*),count(prompted),count(declined) FROM browser_usage").Scan(&completed, &prompted, &declined)
	if err != nil || completed != 4 || prompted != 1 || declined != 1 {
		t.Fatalf("got %d completions, %d prompts, %d declines: %v", completed, prompted, declined, err)
	}
}
