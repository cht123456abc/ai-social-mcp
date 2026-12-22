package xiaohongshu

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/social"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/launcher"
	"github.com/go-rod/rod/lib/proto"
)

const creatorHomeHTML = `<!doctype html><meta charset=utf-8><div class="user-info"><img class="user_avatar" src="data:image/gif;base64,R0lGODlhAQABAIAAAAAAAP///ywAAAAAAQABAAACAUwAOw==">测试</div>
        <div class="personal"><div class="base"><div class="text"><div class="others description-text"><div>小红书账号：fixture-red</div></div></div></div></div>`

// No web server, no HTTP client and no passthrough. Chrome's Fetch domain
// fulfills every document and XHR before DNS. An unreachable proxy and failed
// host resolution keep Chrome offline independently of the interception layer.
type creatorSite struct {
	mu                   sync.Mutex
	home, editor, search string
	stats                map[string]map[string]json.RawMessage
	replies              map[string]json.RawMessage
	hits                 map[string]int
	posts                []map[string]any
	blocked              []string
}

func loadCreatorSite(t *testing.T) *creatorSite {
	t.Helper()
	read := func(path string) string {
		b, e := os.ReadFile("testdata/" + path)
		if e != nil {
			t.Fatal(e)
		}
		return string(b)
	}
	home, e := os.ReadFile("testdata/xhs.html")
	if e != nil {
		t.Fatal(e)
	}
	f := &creatorSite{home: string(home), editor: read("creator.html"), search: read("search.html"), replies: map[string]json.RawMessage{}, hits: map[string]int{}}
	if err := json.Unmarshal([]byte(read("analytics.json")), &f.stats); err != nil {
		t.Fatal(err)
	}
	for _, group := range f.stats {
		for path, data := range group {
			f.replies[path] = data
		}
	}
	return f
}
func (f *creatorSite) serve(h *rod.Hijack) {
	f.mu.Lock()
	defer f.mu.Unlock()
	u := h.Request.URL()
	path := u.Path
	reject := func() { f.blocked = append(f.blocked, path); h.Response.Fail(proto.NetworkErrorReasonBlockedByClient) }
	if h.Request.Method() != "GET" || u.Scheme != "https" {
		reject()
		return
	}
	h.Response.SetHeader("Cache-Control", "no-store", "Content-Security-Policy", "default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; img-src data:; connect-src 'self'; form-action 'none'; base-uri 'none'")
	html := func(s string) { h.Response.SetHeader("Content-Type", "text/html; charset=utf-8").SetBody(s) }
	if path == "/favicon.ico" {
		h.Response.Payload().ResponseCode = 204
		return
	}
	if u.Hostname() == "www.xiaohongshu.com" {
		switch path {
		case "/explore":
			doc := f.home
			if len(f.posts) > 0 {
				posts, _ := json.Marshal(f.posts)
				doc += "<script>window.__INITIAL_STATE__.user.notes.value[0].unshift(..." + string(posts) + ")</script>"
			}
			html(doc)
		case "/search_result":
			html(f.search)
		default:
			reject()
		}
		return
	}
	if u.Hostname() != "creator.xiaohongshu.com" {
		reject()
		return
	}
	if group, ok := f.stats[path]; ok {
		if path == "/statistics/note-detail" && u.Query().Get("noteId") != "n1" {
			reject()
			return
		}
		var paths []string
		for p := range group {
			paths = append(paths, p)
		}
		encoded, _ := json.Marshal(paths)
		html("<!doctype html><body>本地数据页<script>Promise.all(" + string(encoded) + ".map(p=>fetch(p).then(r=>r.json())))</script>")
		return
	}
	if body, ok := f.replies[path]; ok {
		f.hits[path]++
		h.Response.SetHeader("Content-Type", "application/json").SetBody(`{"success":true,"data":` + string(body) + "}")
		return
	}
	switch path {
	case "/publish/publish":
		html(f.editor)
	case "/_fixture/confirm":
		q := u.Query()
		kind := q.Get("kind")
		if (kind != "normal" && kind != "video") || q.Get("title") != "样例"+kind || q.Get("body") != "离线正文" || q.Get("file") != map[string]string{"normal": "sample.png", "video": "sample.mp4"}[kind] {
			reject()
			return
		}
		f.posts = append(f.posts, map[string]any{"id": "created-" + kind, "modelType": "note", "noteCard": map[string]any{"displayTitle": q.Get("title"), "type": kind, "user": map[string]string{"userId": fixtureAccount}}})
		h.Response.SetHeader("Content-Type", "application/json").SetBody(map[string]string{"noteId": "created-" + kind})
	default:
		reject()
	}
}
func TestRodOfflineCreator(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(t.Context(), 210*time.Second)
	defer cancel()
	root := t.TempDir()
	site := loadCreatorSite(t)
	d := newRodSession(root, os.Getenv("AI_SOCIAL_CHROME"), true)
	profile := filepath.Join(root, "chrome")
	if err := os.Mkdir(profile, 0700); err != nil {
		t.Fatal(err)
	}
	l := launcher.New().Context(ctx).Bin(d.Chrome).Headless(true).Leakless(false).UserDataDir(profile).
		Set("remote-debugging-port", "0").Set("disable-extensions").Set("disable-component-update").Set("host-resolver-rules", "MAP * ~NOTFOUND").Set("proxy-server", "http://127.0.0.1:1").Env("HOME="+profile, "TMPDIR="+profile, "PATH=/usr/bin:/bin")
	endpoint, e := l.Launch()
	if e != nil {
		t.Fatal(e)
	}
	b := rod.New().ControlURL(endpoint).Context(ctx)
	if e = b.Connect(); e != nil {
		l.Kill()
		t.Fatal(e)
	}
	defer func() {
		if b.Timeout(2*time.Second).Close() != nil {
			l.Kill()
		}
		l.Cleanup()
	}()
	p, e := b.Page(proto.TargetCreateTarget{})
	if e != nil {
		t.Fatal(e)
	}
	// Intercept the auxiliary creator identity tabs before they can navigate.
	watch := b.EachEvent(func(e *proto.TargetAttachedToTarget) {
		if !e.WaitingForDebugger {
			return
		}
		enable := proto.FetchEnable{}
		if _, err := b.Call(ctx, string(e.SessionID), enable.ProtoReq(), enable); err != nil {
			return
		}
		resume := proto.RuntimeRunIfWaitingForDebugger{}
		_, _ = b.Call(ctx, string(e.SessionID), resume.ProtoReq(), resume)
	}, func(e *proto.FetchRequestPaused, session proto.TargetSessionID) {
		if e.FrameID == p.FrameID || session == p.SessionID {
			return
		}
		var response proto.Request = proto.FetchFailRequest{RequestID: e.RequestID, ErrorReason: proto.NetworkErrorReasonBlockedByClient}
		if e.Request.URL == "https://creator.xiaohongshu.com/new/home" {
			response = proto.FetchFulfillRequest{RequestID: e.RequestID, ResponseCode: 200, Body: []byte(creatorHomeHTML), ResponseHeaders: []*proto.FetchHeaderEntry{{Name: "Content-Type", Value: "text/html; charset=utf-8"}}}
		}
		_, _ = b.Call(ctx, string(session), response.ProtoReq(), response)
	})
	go watch()
	if err := (proto.TargetSetAutoAttach{AutoAttach: true, WaitForDebuggerOnStart: true, Flatten: true, Filter: proto.TargetTargetFilter{{Type: "page"}, {Exclude: true}}}).Call(b); err != nil {
		t.Fatal(err)
	}
	router := p.HijackRequests()
	if e = router.Add("*", "", site.serve); e != nil {
		t.Fatal(e)
	}
	go router.Run()
	defer router.Stop()
	t.Run("private_guard", func(t *testing.T) {
		remove, err := p.EvalOnNewDocument(privateGuard)
		if err != nil {
			t.Fatal(err)
		}
		defer remove()
		p.MustNavigate(creatorPublishURL).MustWaitLoad()
		if err := requirePrivateGuard(p); err != nil {
			t.Fatal(err)
		}
		ok := p.MustEval(`() => {
		  const b=document.querySelector("button"), c=document.querySelector(".d-select-content")
		  let clicks=0
		  b.disabled=false
		  b.onclick=()=>clicks++
		  for (const label of ["公开可见","仅互关好友可见","","仅自己可见 公开可见"]) {
		    c.innerText=label
		    b.click()
		  }
		  c.innerText="仅自己可见"
		  const dup=c.cloneNode(true)
		  c.after(dup)
		  b.click()
		  dup.remove()
		  if (clicks!==0) return false
		  b.click(); b.click()
		  return clicks===1
		}`).Bool()
		if !ok {
			t.Fatal("private submit guard failed")
		}
	})
	t.Run("publish_guards", func(t *testing.T) { testPublishGuards(t, p) })
	t.Run("TestPublishEmptyBaseline", func(t *testing.T) {
		for _, tc := range []struct {
			state string
			allow bool
		}{
			{"", true},
			{"u.notesLoaded=false", false},
			{"u.isFetchingNotes.value[0]=true", false},
			{"u.notesLoading=true", false},
			{"u.userPageData.value.userId='someone-else'", false},
			{"u.userInfo.value.red_id='someone-else'", false},
			{"u.notes.value[0]=[feed];feed.noteCard.user.user_id='someone-else'", false},
		} {
			p.MustNavigate(home + "explore").MustWaitLoad()
			p.MustEval("()=>{const u=window.__INITIAL_STATE__.user;u.notes.value[0]=[];u.hasMore=false;u.notesLoaded=true;" + tc.state + "}")
			before, check := publishProfile(ctx, p, fixtureAccount)
			if (check.Code == "") != tc.allow || len(before.Notes) != 0 {
				t.Errorf("baseline %q: %s, %d notes", tc.state, check.Code, len(before.Notes))
			}
		}
	})
	d.Page = p
	d.Chrome = "/invalid/offline-only"
	s := actionService(t, d)
	invoke := func(t *testing.T, c social.Command) social.Result {
		t.Helper()
		c.Platform = "xiaohongshu"
		c.Account = fixtureAccount
		c.Confirm = true
		c.Key = c.Op
		r := s.Invoke(ctx, c)
		if r.Code != "" || r.Source != "xhs-rod" || r.Action != c.Op {
			t.Fatalf("%s state=%s code=%s stage=%s", c.Op, r.State, r.Code, r.Stage)
		}
		raw, _ := json.Marshal(r)
		if strings.Contains(string(raw), "fixture-reference-only") {
			t.Fatal("page reference escaped")
		}
		return r
	}
	t.Run("search_feeds", func(t *testing.T) {
		r := invoke(t, social.Command{Op: "search_feeds", Keyword: "离线检索", Filters: social.Filters{NoteType: "视频"}})
		if len(r.Items) != 1 || r.Items[0].ID != "search-video" || r.Items[0].Title != "离线检索视频" {
			t.Fatal(r.Items)
		}
	})
	t.Run("fresh_identity", func(t *testing.T) {
		site.mu.Lock()
		home := site.home
		site.home = strings.ReplaceAll(home, fixtureAccount, "other-user")
		site.mu.Unlock()
		defer func() { site.mu.Lock(); site.home = home; site.mu.Unlock() }()
		d.remember("n:", "previous", "fixture-reference-only")
		c := social.Command{Scope: social.Scope{Platform: "xiaohongshu", Account: fixtureAccount}, Op: "get_creator_stats", Days: 7}
		r := s.Invoke(ctx, c)
		if r.Code != "account_mismatch" || r.Submission != "not_sent" || len(d.tokens) != 0 {
			t.Fatalf("account change not handled: %s", r.Code)
		}
		site.mu.Lock()
		defer site.mu.Unlock()
		if len(site.hits) != 0 {
			t.Fatal("analytics opened for a different account")
		}
	})
	t.Run("guest_after_login", func(t *testing.T) {
		site.mu.Lock()
		home := site.home
		site.home = `<!doctype html><div class="login-container"></div>`
		site.mu.Unlock()
		defer func() { site.mu.Lock(); site.home = home; site.mu.Unlock() }()
		r := invoke(t, social.Command{Op: social.Inspect})
		if r.Account != "" || r.Data["logged_in"] != false || d.owner != "" {
			t.Fatal("previous identity survived logout")
		}
	})
	t.Run("delayed_login", func(t *testing.T) {
		site.mu.Lock()
		home := site.home
		site.home = `<!doctype html><body><script>
          setTimeout(() => {
            document.body.innerHTML='<div class="main-container"><div class="user"><div class="link-wrapper"><div class="channel"></div></div></div></div>'
            window.__INITIAL_STATE__={user:{userInfo:{value:{userId:"test-xhs"}}}}
          },100)</script>`
		site.mu.Unlock()
		defer func() { site.mu.Lock(); site.home = home; site.mu.Unlock() }()
		r := invoke(t, social.Command{Op: "check_login_status"})
		if r.Account != fixtureAccount || r.Data["logged_in"] != true {
			t.Fatal("delayed login was missed")
		}
	})
	wantResponses, wantReceipts := 0, 0
	t.Run("get_creator_stats", func(t *testing.T) {
		wantResponses += 5
		r := invoke(t, social.Command{Op: "get_creator_stats"})
		if r.Data["days"] != 7 {
			t.Fatal("expected default seven-day period", r.Data)
		}
		raw, _ := json.Marshal(r.Data)
		var got struct {
			Overview map[string]int
			Sources  map[string]int
			Notes    []struct {
				ID string `json:"note_id"`
			}
			Fans map[string]int
		}
		if json.Unmarshal(raw, &got) != nil || got.Overview["曝光"] != 934 || got.Sources["搜索"] != 12 || len(got.Notes) != 1 || got.Notes[0].ID != "n1" || got.Fans["总粉丝数"] != 31 {
			t.Fatal(string(raw))
		}
	})
	t.Run("get_note_stats", func(t *testing.T) {
		wantResponses += 3
		r := invoke(t, social.Command{Op: "get_note_stats", Feed: "n1"})
		raw, _ := json.Marshal(r.Data["stats"])
		var got struct {
			Core     map[string]float64
			Audience struct {
				Empty bool `json:"no_data"`
			}
		}
		if json.Unmarshal(raw, &got) != nil || r.Data["note_id"] != "n1" || got.Core["曝光"] != -1 || got.Core["观看"] != 37 || !got.Audience.Empty {
			t.Fatal(string(raw))
		}
	})
	dir := filepath.Join(root, "media")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	for _, spec := range []struct{ op, kind, file string }{{"publish_content", "normal", "sample.png"}, {"publish_with_video", "video", "sample.mp4"}} {
		t.Run(spec.op, func(t *testing.T) {
			wantReceipts++
			path := filepath.Join(dir, spec.file)
			if err := os.WriteFile(path, []byte("offline-only:"+spec.kind), 0600); err != nil {
				t.Fatal(err)
			}
			c := social.Command{Op: spec.op, Media: social.Video{Title: "样例" + spec.kind, Content: "离线正文"}}
			if spec.kind == "video" {
				c.Media.Video = path
			} else {
				c.Images = []string{path}
				c.Visibility = "仅自己可见"
			}
			r := invoke(t, c)
			if r.Receipt != "created-"+spec.kind || r.Submission != "verified" || r.ID == "" || s.TaskStatus(r.ID).Receipt != r.Receipt {
				t.Fatal(r)
			}
			if spec.kind == "video" {
				c.Visibility = "公开可见"
				c.Platform = "xiaohongshu"
				c.Account = fixtureAccount
				c.Confirm = true
				c.Key = "alternate"
				if dup := s.Invoke(ctx, c); !dup.Reused || dup.ID != r.ID {
					t.Fatal("public alias bypassed reservation", dup)
				}
			}
			if dup := invoke(t, c); !dup.Reused || dup.ID != r.ID {
				t.Fatal("duplicate")
			}
		})
	}
	site.mu.Lock()
	defer site.mu.Unlock()
	if len(site.blocked) > 0 {
		t.Errorf("unexpected requests blocked: %v", site.blocked)
	}
	if len(site.hits) != wantResponses || len(site.posts) != wantReceipts {
		t.Fatalf("incomplete browser coverage: %d responses and %d receipts", len(site.hits), len(site.posts))
	}
	t.Logf("local stats responses=%d, local form receipts=%d", len(site.hits), len(site.posts))
}
