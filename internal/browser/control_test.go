package browser

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/cht123456abc/ai-social-mcp/internal/social"
	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/proto"
	"github.com/ysmood/gson"
)

// The fixture has no platform driver, known control IDs, or scripted fallback.
// The test client discovers controls from successive live snapshots.
func TestIndependentBrowser(t *testing.T) {
	var posts atomic.Int32
	const account = "owner-test"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		switch r.URL.Path {
		case "/entry":
			fmt.Fprintf(w, `<header>owner-test</header><main></main><script>
const root=document.querySelector('main').attachShadow({mode:'open'})
root.innerHTML='<button>Compose</button>'
const compose=root.querySelector('button')
compose.onclick=()=>{
 if(%d && compose.innerText==='Compose'){compose.innerText='Advance';return}
 root.innerHTML='<textarea placeholder="message"></textarea><input hidden type="file"><select><option>Public</option><option>Only me</option></select><button>Review</button>'
 root.querySelector('button').onclick=async()=>{
  const file=root.querySelector('input').files[0]
  if(!file || await file.text()!=='frozen' || root.querySelector('textarea').value!=='approved' || root.querySelector('select').value!=='Only me')return
  root.innerHTML='<form><button type="submit">Finish</button></form>'
  root.querySelector('button').onclick=async(event)=>{
    event.preventDefault()
    const reply=await fetch('/send',{method:'POST'})
    document.body.insertAdjacentHTML('beforeend','<p>'+await reply.text()+'</p>')
  }
 }
}
</script>`, posts.Load()%2)
		case "/send":
			if r.Method == "POST" {
				fmt.Fprintf(w, "receipt-%d", posts.Add(1))
			}
		case "/history":
			fmt.Fprintf(w, "<header>owner-test</header><article>receipt-%d</article>", posts.Load())
		case "/wrong":
			fmt.Fprintf(w, "<header>other</header><article>receipt-%d</article>", posts.Load())
		}
	}))
	defer srv.Close()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	d := NewProfile("unlisted", root, os.Getenv("AI_SOCIAL_CHROME"))
	d.Host = strings.TrimPrefix(srv.URL, "http://")
	d.AllowLoopbackSmartURL = true
	const slot = "unlisted:work"
	db := filepath.Join(root, "tasks.sqlite")
	s, err := social.New(db, map[string]social.Session{slot: d})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if s != nil {
			_ = s.Close()
		}
	})
	ctx := t.Context()
	path := filepath.Join(root, "asset.txt")
	begin := social.BrowserArgs{Platform: slot, Action: "begin", Business: "media.create", Key: "first", URL: srv.URL + "/entry", Authorize: &social.Authorization{Account: account, Confirm: true, Files: []string{path}, Values: []string{"approved", "Only me"}}}
	if s.RunBrowser(ctx, begin).Code != "permission" {
		t.Fatal("writes disabled")
	}
	d.AllowWrites = true
	begin.Authorize.Confirm = false
	if s.RunBrowser(ctx, begin).Code != "confirmation_required" {
		t.Fatal("no authorization")
	}
	begin.Authorize.Confirm = true
	for i := 1; i <= 3; i++ {
		if err = os.WriteFile(path, []byte("frozen"), 0600); err != nil {
			t.Fatal(err)
		}
		begin.Key = fmt.Sprint(i)
		r := s.RunBrowser(ctx, begin)
		if r.Code != "" {
			t.Fatal("begin", r)
		}
		if err = os.WriteFile(path, []byte("modified"), 0600); err != nil {
			t.Fatal(err)
		}
		grant := r.Data["grant"].(string)
		cmd := func(action, op, ref, text string) social.BrowserArgs {
			return social.BrowserArgs{Platform: slot, Grant: grant, Action: action, Op: op, Ref: ref, Text: text}
		}
		find := func(name string) string {
			t.Helper()
			for _, raw := range r.Data["elements"].([]any) {
				el := raw.(map[string]any)
				if el["text"] == name || el["type"] == name || el["placeholder"] == name || el["tag"] == name {
					return el["ref"].(string)
				}
			}
			t.Fatal("not found", name, r)
			return ""
		}
		step := func(op, name, text string) {
			t.Helper()
			req := cmd("act", op, find(name), text)
			r = s.RunBrowser(ctx, req)
			if r.Code != "" || r.Submission != "in_progress" {
				t.Fatal(op, r)
			}
			if old := s.RunBrowser(ctx, req); old.Code == "" {
				t.Fatal("reused control")
			}
		}
		if s.RunBrowser(ctx, social.BrowserArgs{Platform: slot, Grant: grant, Action: "open", URL: "https://elsewhere.invalid/"}).Code != "permission" {
			t.Fatal("cross origin")
		}
		step("click", "Compose", "")
		if strings.Contains(r.Data["text"].(string), "Advance") {
			step("click", "Advance", "")
		}
		if s.RunBrowser(ctx, cmd("act", "select", find("select"), "Public")).Code == "" {
			t.Fatal("changed audience")
		}
		if s.RunBrowser(ctx, cmd("act", "type", find("message"), "different")).Code == "" || s.RunBrowser(ctx, cmd("act", "upload", find("file"), path)).Code == "" {
			t.Fatal("replaced text or file")
		}
		if i%2 == 0 {
			step("select", "select", "Only me")
		}
		step("type", "message", "approved")
		step("upload", "file", "1")
		if i%2 != 0 {
			step("select", "select", "Only me")
		}
		step("click", "Review", "")
		if got := s.RunBrowser(ctx, cmd("act", "click", find("Finish"), "")); got.Code == "" || posts.Load() != int32(i-1) {
			t.Fatal("form submitted during preparation", got)
		}
		final := cmd("submit", "click", find("Finish"), "")
		r = s.RunBrowser(ctx, final)
		if r.Submission != "unknown" || r.ID == "" || posts.Load() != int32(i) || s.RunBrowser(ctx, final).Submission != "unknown" {
			t.Fatal("commit", r, posts.Load())
		}
		verify := cmd("verify", "", "", fmt.Sprintf("receipt-%d", i))
		verify.URL = srv.URL + "/entry#again"
		if s.RunBrowser(ctx, verify).Submission != "unknown" {
			t.Fatal("same document")
		}
		verify.URL = srv.URL + "/wrong"
		if s.RunBrowser(ctx, verify).Submission != "unknown" {
			t.Fatal("wrong account")
		}
		verify.URL = srv.URL + "/history"
		wrong := verify
		wrong.Text = account
		if s.RunBrowser(ctx, wrong).Submission != "unknown" {
			t.Fatal("account echoed as receipt")
		}
		done := s.RunBrowser(ctx, verify)
		if done.Submission != "verified" || done.ID != r.ID || done.Data["repair_path"] == nil || (done.Data["evolution"] != nil) != (i == 3) {
			t.Fatal("verify", done)
		}
		if replay := s.RunBrowser(ctx, begin); replay.ID != done.ID || posts.Load() != int32(i) {
			t.Fatal("duplicate", replay)
		}
		if strings.Contains(fmt.Sprint(done.Data), "approved") {
			t.Fatal("text leaked")
		}
	}
	// Losing the process after input must never create a second submission.
	begin.Key = "interrupted"
	task := s.RunBrowser(ctx, begin)
	if task.Code != "" {
		t.Fatal(task)
	}
	first := task.Data["elements"].([]any)[0].(map[string]any)
	op := social.BrowserArgs{Platform: slot, Grant: task.Data["grant"].(string), Action: "act", Op: "click", Ref: first["ref"].(string)}
	interrupted := s.RunBrowser(ctx, op)
	if interrupted.Submission != "in_progress" || interrupted.ID == "" {
		t.Fatal(interrupted)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s = nil
	next, err := social.New(db, map[string]social.Session{slot: d})
	if err != nil {
		t.Fatal(err)
	}
	defer next.Close()
	if replay := next.RunBrowser(ctx, begin); replay.ID != interrupted.ID || replay.Submission != "unknown" || posts.Load() != 3 {
		t.Fatal(replay)
	}
	if next.RunBrowser(ctx, op).Code == "" {
		t.Fatal("stale grant after restart")
	}
	paths, _ := filepath.Glob(filepath.Join(root, "upload-*"))
	if len(paths) != 0 {
		t.Fatal("snapshot leaked")
	}
}

// A registered write that fails before submission must not need a fallback
// callback, selector, or even an editor described by the driver.
func TestGenericHandoff(t *testing.T) {
	const home = "https://demo.example/"
	root := t.TempDir()
	d := NewProfile("demo", root, os.Getenv("AI_SOCIAL_CHROME"))
	d.AllowWrites = true
	s, err := social.New(filepath.Join(root, "ledger"), map[string]social.Session{"demo": d})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := t.Context()
	if err := d.Start(); err != nil {
		t.Fatal(err)
	}
	router := d.Browser.Context(ctx).HijackRequests()
	if err := router.Add("*", "", func(h *rod.Hijack) {
		u := h.Request.URL()
		if u.Host != "demo.example" {
			h.Response.Fail(proto.NetworkErrorReasonBlockedByClient)
			return
		}
		html := "<header>owner</header>"
		switch u.Path {
		case "/items":
			html = "<main>Items</main>"
		case "/editor":
			html += `<button onclick="this.outerHTML='<p>record-317</p>'">Finish</button>`
		case "/history":
			html += "<p>record-317</p>"
		}
		h.Response.SetHeader("Content-Type", "text/html; charset=utf-8").SetBody(html)
	}); err != nil {
		t.Fatal(err)
	}
	go router.Run()
	cap := social.Write("record.create", "demo", func(struct{}) error { return nil }, func(ctx context.Context, v social.View, _ struct{}) (social.Intent, social.Result) {
		return social.Intent{Execute: func(context.Context, social.Submit) social.Result {
			v.Page.MustNavigate(home + "editor").MustWaitLoad()
			return social.Fail("page_changed", "editor", "form missing")
		}}, social.Success()
	})
	var changed atomic.Bool
	identify := func(ctx context.Context, p *rod.Page) social.Result {
		p.MustNavigate(home).MustWaitLoad()
		if changed.Load() {
			return social.DataResult("other", nil)
		}
		return social.DataResult("owner", nil)
	}
	if err := s.Install([]social.Platform{{Name: "demo", Home: home, Identify: identify, Capabilities: []social.Capability{cap}}}); err != nil {
		t.Fatal(err)
	}
	// An independent same-origin task must verify the account returned by
	// inspect, even when the management page displays no account or stale text.
	begin := social.BrowserArgs{Platform: "demo", Action: "begin", Business: "record.remove", Key: "test-item", URL: home + "editor", Authorize: &social.Authorization{Account: "owner", Confirm: true}}
	changed.Store(true)
	if got := s.RunBrowser(ctx, begin); got.Code != "account_mismatch" {
		t.Fatal("accepted stale account label", got)
	}
	changed.Store(false)
	begin.URL = home + "items"
	opened := s.RunBrowser(ctx, begin)
	if opened.Code != "" {
		t.Fatal(opened)
	}
	lease := opened.Data["grant"].(string)
	changed.Store(true)
	if got := s.RunBrowser(ctx, social.BrowserArgs{Platform: "demo", Grant: lease, Action: "open", URL: home + "editor"}); got.Code != "account_mismatch" {
		t.Fatal("switch after begin", got)
	}
	s.RunBrowser(ctx, social.BrowserArgs{Platform: "demo", Grant: lease, Action: "close"})
	changed.Store(false)
	r := s.Run(ctx, social.RunArgs{Scope: social.Scope{Platform: "demo", Account: "owner", Action: "record.create", Confirm: true}})
	if r.Next != "act" || r.Submission != "not_sent" {
		t.Fatal(r)
	}
	req := social.BrowserArgs{Platform: "demo", Action: "snapshot", Grant: r.Data["grant"].(string)}
	snap := s.RunBrowser(ctx, req)
	if snap.Code != "" {
		t.Fatal(snap)
	}
	for _, row := range snap.Data["elements"].([]any) {
		el := row.(map[string]any)
		if el["text"] == "Finish" {
			req.Ref = el["ref"].(string)
		}
	}
	req.Action = "submit"
	req.Op = "click"
	changed.Store(true)
	if res := s.RunBrowser(ctx, req); res.Code != "account_mismatch" || res.ID != "" {
		t.Fatal(res)
	}
	changed.Store(false)
	pending := s.RunBrowser(ctx, req)
	if pending.Submission != "unknown" || s.TaskStatus(pending.ID).Submission != "unknown" {
		t.Fatal(pending)
	}
	done := s.RunBrowser(ctx, social.BrowserArgs{Platform: "demo", Grant: req.Grant, Action: "verify", Text: "record-317", URL: home + "history"})
	if done.Submission != "verified" || done.Next != "deliver_then_repair" || done.ID != pending.ID || fmt.Sprint(done.Data["repair_path"]) != "[snapshot submit.click.button verified]" {
		t.Fatal(done)
	}
	if again := s.RunBrowser(ctx, req); again.Code == "" {
		t.Fatal("grant still valid")
	}
}

func TestHandoffUploadStorage(t *testing.T) {
	var uploads atomic.Int32
	storage := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "PUT, POST, DELETE")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		if r.Method == "OPTIONS" {
			return
		}
		body, _ := io.ReadAll(r.Body)
		if r.Method != "PUT" || string(body) != "video" {
			t.Errorf("unexpected write %s", r.Method)
		}
		uploads.Add(1)
	}))
	defer storage.Close()
	editor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `<!doctype html><header>owner</header><input type=file onchange="window.done=send('PUT',this.files[0])">
 <script>async function send(method,body){try{return (await fetch(%q,{method,body})).ok}catch{return false}}</script>`, storage.URL+"/spectrum/fixture")
	}))
	defer editor.Close()
	root := t.TempDir()
	file := filepath.Join(root, "sample.mp4")
	if err := os.WriteFile(file, []byte("video"), 0600); err != nil {
		t.Fatal(err)
	}
	d := NewProfile("test", root, os.Getenv("AI_SOCIAL_CHROME"))
	defer d.Close()
	p, err := d.CapabilityPage()
	if err != nil {
		t.Fatal(err)
	}
	p.MustNavigate(editor.URL).MustWaitLoad()
	work := &social.BrowserWork{Account: "owner", Home: editor.URL + "/", SubmitOrigin: editor.URL + "/", UploadOrigins: []string{storage.URL + "/"}, Files: []string{file}}
	step := func(c social.BrowserArgs) social.Result {
		r := d.Control(t.Context(), work, c, func(string) bool { return true })
		if r.Code != "" {
			t.Fatal(r)
		}
		return r
	}
	r := step(social.BrowserArgs{Action: "snapshot"})
	if allowed(work, storage.URL) || p.MustEval(`()=>send('POST','early')`).Bool() {
		t.Fatal("storage enabled before selection or for navigation")
	}
	ref := r.Data["elements"].([]any)[0].(map[string]any)["ref"].(string)
	step(social.BrowserArgs{Action: "act", Op: "upload", Ref: ref, Text: "1"})
	if !p.MustEval(`()=>window.done`).Bool() || uploads.Load() != 1 {
		t.Fatal("upload blocked")
	}
	if p.MustEval(`()=>send('DELETE')`).Bool() {
		t.Fatal("unexpected delete")
	}
}

func TestUploadRequestScope(t *testing.T) {
	const editor = "https://editor.example"
	const store = "https://media.example/"
	work := &social.BrowserWork{SubmitOrigin: editor + "/", UploadOrigins: []string{store}}
	work.UploadActive.Store(true)
	for _, tc := range []struct {
		origin, url, method string
		document, allow     bool
	}{
		{editor, store + "object", "POST", false, true},
		{editor, store + "object", "PUT", true, false},
		{editor, "https://media.example.invalid/object", "PUT", false, false},
		{editor, "http://media.example/object", "PUT", false, false},
		{"https://other.example", store, "POST", false, false},
		{"", store, "POST", false, false},
	} {
		e := &proto.FetchRequestPaused{Request: &proto.NetworkRequest{URL: tc.url, Method: tc.method, Headers: proto.NetworkHeaders{"Origin": gson.New(tc.origin)}}}
		if tc.document {
			e.ResourceType = proto.NetworkResourceTypeDocument
		}
		if uploadRequest(work, e) != tc.allow {
			t.Errorf("unexpected access for %+v", tc)
		}
	}
}

func TestSmartDocumentHover(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<!doctype html><style>.row {width:150px;margin:50px;cursor:pointer}
 .row span{display:none;cursor:default}.row:hover span{display:block}.row i{cursor:pointer;display:block;position:relative}
 svg{display:block;width:100%;height:24px}</style><header>owner</header>
 <div class="row">sample<span><i><svg></svg></i></span></div>
 <script>document.querySelector('svg').addEventListener('click',()=>document.querySelector('header').textContent='clicked')</script>`)
	}))
	defer srv.Close()
	d := NewProfile("test", t.TempDir(), os.Getenv("AI_SOCIAL_CHROME"))
	defer d.Close()
	work := &social.BrowserWork{Home: "https://example.org/", PageScope: social.PageScope{Document: srv.URL + "/manager"}, SubmitOrigin: srv.URL + "/", Account: "owner"}
	for _, other := range []string{work.Home, work.SubmitOrigin, work.Document + "?draft", work.Document + "/other"} {
		if allowed(work, other) {
			t.Fatal("grant expanded", other)
		}
	}
	step := func(c social.BrowserArgs) social.Result {
		r := d.Control(t.Context(), work, c, func(string) bool { return true })
		if r.Code != "" {
			t.Fatal(r)
		}
		return r
	}
	r := step(social.BrowserArgs{Action: "open", URL: work.Document})
	get := func(i int) string {
		els := r.Data["elements"].([]any)
		if len(els) <= i {
			t.Fatal("missing hover control", els)
		}
		return els[i].(map[string]any)["ref"].(string)
	}
	r = step(social.BrowserArgs{Action: "act", Op: "hover", Ref: get(0)})
	r = step(social.BrowserArgs{Action: "act", Op: "click", Ref: get(1)})
	if !strings.Contains(r.Data["text"].(string), "clicked") {
		t.Fatal("nested icon did not receive click")
	}
}

func TestDocumentMutationScope(t *testing.T) {
	w := &social.BrowserWork{SubmitOrigin: "https://app.example/", PageScope: social.PageScope{Document: "https://app.example/manage", PageRequest: func(u *url.URL, method string, final bool) bool {
		return final && u.Host == "api.example" && u.Path == "/remove" && method == "POST"
	}}}
	r := &proto.NetworkRequest{URL: "https://api.example/remove", Method: "OPTIONS", Headers: proto.NetworkHeaders{"Origin": gson.New("https://app.example"), "Access-Control-Request-Method": gson.New("POST")}}
	e := &proto.FetchRequestPaused{Request: r}
	if pageMutation(w, e) {
		t.Fatal("premature")
	}
	w.FinalActive.Store(true)
	e.ResourceType = proto.NetworkResourceTypeDocument
	if pageMutation(w, e) {
		t.Fatal("document")
	}
	e.ResourceType = proto.NetworkResourceTypeXHR
	if !pageMutation(w, e) {
		t.Fatal("preflight")
	}
	r.Method = "POST"
	r.Headers["Origin"] = gson.New("https://other.example")
	if pageMutation(w, e) {
		t.Fatal("origin")
	}
	r.Headers["Origin"] = gson.New("https://app.example")
	if !pageMutation(w, e) || pageMutation(w, e) {
		t.Fatal("must allow exactly one mutation")
	}
}
