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

	"github.com/cht123456abc/ai-social-mcp/internal/browser"
	"github.com/cht123456abc/ai-social-mcp/internal/publication"
	"github.com/cht123456abc/ai-social-mcp/internal/social"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/launcher"
	"github.com/go-rod/rod/lib/proto"
)

const creatorHomeHTML = `<!doctype html><meta charset=utf-8><div class="user-info"><img class="user_avatar" src="data:image/gif;base64,R0lGODlhAQABAIAAAAAAAP///ywAAAAAAQABAAACAUwAOw==">测试</div>
        <div class="personal"><div class="base"><div class="text"><div class="others description-text"><div id="account">小红书账号：</div></div></div></div></div>
        <script>setTimeout(() => { document.querySelector('#account').textContent += 'fixture-red' }, 500)</script>`

// No web server, no HTTP client and no passthrough. Chrome's Fetch domain
// fulfills every document and XHR before DNS. An unreachable proxy and failed
// host resolution keep Chrome offline independently of the interception layer.
type creatorSite struct {
	mu                    sync.Mutex
	home, editor, manager string
	posts                 []map[string]any
	blocked               []string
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

	return &creatorSite{home: string(home), editor: read("creator.html")}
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
		case "/", "/explore":
			doc := f.home
			if len(f.posts) > 0 && f.manager == "" {
				posts, _ := json.Marshal(f.posts)
				doc += "<script>window.__INITIAL_STATE__.user.notes.value[0].unshift(..." + string(posts) + ")</script>"
			}
			html(doc)
		default:
			reject()
		}
		return
	}
	if u.Hostname() != "creator.xiaohongshu.com" {
		reject()
		return
	}
	switch path {
	case "/new/note-manager":
		if len(f.posts) == 0 {
			html(creatorHomeHTML + `<div class="empty">暂无笔记</div>`)
		} else {
			html(creatorHomeHTML + strings.ReplaceAll(f.manager, "PUBLISHED", time.Now().Format("2006-01-02 15:04")))
		}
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
	d := fixtureSession(root, os.Getenv("AI_SOCIAL_CHROME"), true)
	profile := filepath.Join(root, "chrome")
	if err := os.Mkdir(profile, 0700); err != nil {
		t.Fatal(err)
	}
	l := launcher.New().Context(ctx).Bin(d.Chrome).Headless(true).Leakless(false).UserDataDir(profile).
		Set("remote-debugging-port", "0").Set("disable-extensions").Set("disable-component-update").Set("host-resolver-rules", "MAP * ~NOTFOUND").Set("proxy-server", "http://127.0.0.1:1").Env("HOME="+profile, "TMPDIR="+profile, "PATH=/usr/bin:/bin")
	endpoint, e := browser.Launch(l)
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
		if e.Request.URL == home+"explore" {
			site.mu.Lock()
			response = proto.FetchFulfillRequest{RequestID: e.RequestID, ResponseCode: 200, Body: []byte(site.home), ResponseHeaders: []*proto.FetchHeaderEntry{{Name: "Content-Type", Value: "text/html; charset=utf-8"}}}
			site.mu.Unlock()
		}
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
		ok := p.MustEval(`tabURL => {
		  history.replaceState(null, '', tabURL)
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
		  return clicks===2
		}`, creatorTabSwitchURL).Bool()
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
	run := func(t *testing.T, in social.RunArgs) social.Result {
		t.Helper()
		r := s.Run(ctx, in)
		if r.Code != "" || r.Source != "xiaohongshu-browser" || r.Action != "post.publish" {
			t.Fatalf("post.publish state=%s code=%s stage=%s", r.State, r.Code, r.Stage)
		}
		return r
	}
	t.Run("fresh_identity", func(t *testing.T) {
		site.mu.Lock()
		home := site.home
		site.home = strings.ReplaceAll(home, fixtureAccount, "other-user")
		site.mu.Unlock()
		defer func() { site.mu.Lock(); site.home = home; site.mu.Unlock() }()

		in := publishRequest(map[string]any{"title": "错号", "images": []any{"fixture.png"}})
		r := s.Run(ctx, in)
		if r.Code != "account_mismatch" || r.Submission != "not_sent" || r.ID != "" {
			t.Fatalf("account change not handled: %+v", r)
		}
		site.mu.Lock()
		defer site.mu.Unlock()
		if len(site.posts) != 0 {
			t.Fatal("submission reached the editor for a different account")
		}
	})
	t.Run("guest_after_login", func(t *testing.T) {
		site.mu.Lock()
		home := site.home
		site.home = `<!doctype html><div class="login-container"></div>`
		site.mu.Unlock()
		defer func() { site.mu.Lock(); site.home = home; site.mu.Unlock() }()
		r := s.InspectAccount(ctx, "xiaohongshu")
		if r.Account != "" || r.Code != "login_required" {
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
		r := s.InspectAccount(ctx, "xiaohongshu")
		if r.Account != fixtureAccount || r.Code != "" {
			t.Fatal("delayed login was missed")
		}
	})
	dir := filepath.Join(root, "media")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	t.Run("smart_upload", func(t *testing.T) {
		site.mu.Lock()
		editor := site.editor
		site.editor = strings.ReplaceAll(editor, `class="creator-tab"`, `class="new-tab" role="tab"`)
		site.editor = strings.ReplaceAll(site.editor, ".creator-tab", ".new-tab")
		site.editor = strings.ReplaceAll(site.editor, "el.classList.toggle('active',i===(video?1:0))", "el.setAttribute('aria-selected',String(i===(video?1:0)))")
		site.mu.Unlock()
		defer func() { site.mu.Lock(); site.editor = editor; site.posts = nil; site.mu.Unlock() }()
		path := filepath.Join(dir, "sample.mp4")
		if err := os.WriteFile(path, []byte("offline-only:video"), 0600); err != nil {
			t.Fatal(err)
		}
		r := s.Run(ctx, publishRequest(map[string]any{"title": "样例video", "content": "离线正文", "video": path}))
		if r.Next != "act" || r.Data["op"] != "upload" || r.Submission != "not_sent" {
			t.Fatal(r)
		}
		if err := os.WriteFile(path, []byte("changed"), 0600); err != nil {
			t.Fatal(err)
		}
		act := social.BrowserArgs{Platform: "xiaohongshu", Action: "act", Op: "upload", Ref: r.Data["ref"].(string)}
		got := s.RunBrowser(ctx, act)
		if got.Next != "deliver_then_repair" || got.Receipt != "created-video" || s.RunBrowser(ctx, act).Code != "invalid_input" {
			t.Fatal(got)
		}
		site.mu.Lock()
		defer site.mu.Unlock()
		if len(site.posts) != 1 {
			t.Fatal("unexpected submit count", len(site.posts))
		}
	})
	setManager := func(row string) {
		site.mu.Lock()
		defer site.mu.Unlock()
		site.manager = row
		if row != "" {
			site.manager += `<div class="note-card" data-impression='{"noteTarget":{"value":{"noteId":"older"}}}'><div class="note-card__title">旧作品</div><div class="note-card__row--tags-placeholder"></div></div>`
		}
	}
	const privateRow = `<div class="note-card" data-impression='{"noteTarget":{"value":{"noteId":"created-normal"}}}'><span class="note-card__title">样例normal</span><span class="permission_msg">仅自己可见</span><p>PUBLISHED</p></div>`
	for _, spec := range []struct{ kind, file string }{{"normal", "sample.png"}, {"video", "sample.mp4"}} {
		t.Run(spec.kind, func(t *testing.T) {
			path := filepath.Join(dir, spec.file)
			if err := os.WriteFile(path, []byte("offline-only:"+spec.kind), 0600); err != nil {
				t.Fatal(err)
			}
			args := map[string]any{"title": "样例" + spec.kind, "content": "离线正文"}
			if spec.kind == "video" {
				args["video"] = path
			} else {
				args["images"], args["visibility"] = []any{path}, "仅自己可见"
			}
			in := publishRequest(args)
			var r social.Result
			if spec.kind == "normal" {
				// Private publication must work without the main profile's note list.
				site.mu.Lock()
				previous := site.home
				site.home += `<script>window.__INITIAL_STATE__.user.notesLoading=true</script>`
				site.mu.Unlock()
				defer func() { site.mu.Lock(); site.home = previous; site.mu.Unlock() }()
				setManager(strings.Replace(privateRow, "</div>", `<span class="status">审核中</span></div>`, 1))
				r = s.Run(ctx, in)
				if r.Submission != "unknown" || r.Stage != "processing" || r.Data["review_digest"] == nil {
					t.Fatalf("expected linked pending task: %+v", r)
				}
				q := social.Task{ID: r.ID, Verify: map[string]any{}}
				for _, row := range []string{
					strings.Replace(privateRow, "仅自己可见", "公开可见", 1),
					strings.Replace(privateRow, "仅自己可见", "", 1),
					strings.Replace(privateRow, "</div>", `<span class="note-card__tag">未通过</span></div>`, 1),
					strings.Replace(privateRow, "样例normal", "另一个标题", 1),
					strings.Replace(privateRow, "created-normal", "other", 1),
					privateRow + privateRow,
					privateRow + `<div class="user-info">另一账号</div>`,
				} {
					setManager(row)
					if got := s.CheckTask(ctx, q); got.Submission != "unknown" {
						t.Fatal("conflicting evidence", got)
					}
				}
				setManager(privateRow)
				r = s.CheckTask(ctx, q)
				setManager("")
			} else {
				r = run(t, in)
			}
			if r.Receipt != "created-"+spec.kind || r.Submission != "verified" || r.ID == "" || s.CheckTask(ctx, social.Task{ID: r.ID}).Receipt != r.Receipt {
				t.Fatal(r)
			}
		})
	}
	site.mu.Lock()
	defer site.mu.Unlock()
	if len(site.blocked) > 0 {
		t.Errorf("unexpected requests blocked: %v", site.blocked)
	}
	if len(site.posts) != 2 {
		t.Fatalf("simulated submits=%d, want 2", len(site.posts))
	}
}

func TestNewManagedID(t *testing.T) {
	start := time.Date(2026, 1, 2, 3, 4, 59, 0, time.Local)
	end := start.Add(2 * time.Second)
	in := publication.Post{Title: "笔记", Visibility: "仅自己可见"}
	row := managedNote{ID: "new", Title: in.Title, Visibility: in.Visibility, Published: "2026-01-02 03:05"}
	rows := map[string]managedNote{row.ID: row}
	if newManagedID(nil, rows, in, start, end) != row.ID || newManagedID(rows, rows, in, start, end) != "" {
		t.Fatal("expected only a new note across the minute boundary")
	}
	for _, change := range []func(*managedNote){
		func(n *managedNote) { n.Published = "2026-01-02 03:03" },
		func(n *managedNote) { n.Published = "" },
		func(n *managedNote) { n.Visibility = "公开可见" },
		func(n *managedNote) { n.Title = "其他" },
	} {
		other := row
		change(&other)
		if newManagedID(nil, map[string]managedNote{other.ID: other}, in, start, end) != "" {
			t.Fatal("accepted mismatched note", other)
		}
	}
	row.ID = "second"
	rows[row.ID] = row
	if newManagedID(nil, rows, in, start, end) != "" {
		t.Fatal("accepted ambiguous notes")
	}
}
