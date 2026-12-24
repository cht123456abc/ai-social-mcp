package browser

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"time"

	"strings"
	"testing"

	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

func TestValidateSmartURL(t *testing.T) {
	domains := "demo.example"
	if err := validateSmartURL(domains, "https://demo.example/explore", false); err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{"http://demo.example/", "https://other.demo.example", "https://demo.example.evil.com", "https://user:pass@demo.example/", "https://demo.example:8443/", "file:///tmp/file", "javascript:alert(1)", "https://127.0.0.1/", "https://localhost", "https://[::1]/", "https://printer.local", "https://", ""} {
		if validateSmartURL(domains, raw, false) == nil {
			t.Error(raw)
		}
	}
}

func TestSmartBrowserOfflineWorkflow(t *testing.T) {
	var writes atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			writes.Add(1)
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if r.URL.Path == "/frame" {
			fmt.Fprint(w, "<body>FrameAction</body>")
			return
		}
		fmt.Fprint(w, `<!doctype html><title>Smart Test</title><body>Creator Studio<input type=password value="secret-password"><button onclick="document.title='sent'">Save</button><iframe src="/frame"></iframe><script>fetch("/submit",{method:"POST",body:"test"});navigator.sendBeacon("/publish","test")</script></body>`)
	}))
	defer srv.Close()
	s := New(t.TempDir(), "smart-test", os.Getenv("AI_SOCIAL_CHROME"))
	s.AllowLoopbackSmartURL = true
	defer s.Close()
	run := func(action string) social.Result {
		return s.RunBrowser(t.Context(), social.BrowserArgs{Action: action, URL: srv.URL + "?token=sample-secret", Text: "FrameAction", WaitMS: 2000})
	}
	if r := run("snapshot"); r.Code != "invalid_input" {
		t.Fatal(r)
	}
	if r := run("open"); r.Code != "" || r.Data["title"] != "Smart Test" || s.Page == s.SmartPage {
		t.Fatal(r)
	}
	if writes.Load() != 0 {
		t.Error("writes escaped", writes.Load())
	}
	if r := run("act"); r.Code != "unsupported" {
		t.Fatal(r)
	}
	if r := run("wait"); r.Data["matched"] != true || strings.Contains(fmt.Sprint(r.Data["url"]), "sample-secret") {
		t.Fatal(r)
	}
	if r := run("snapshot"); r.Data["title"] != "Smart Test" || strings.Contains(fmt.Sprint(r.Data), "secret-password") {
		t.Fatal("invalid snapshot", r.Code)
	}
	if r := run("screenshot"); r.Data["image"] == nil || strings.Contains(fmt.Sprint(r.Data["url"]), "sample-secret") {
		t.Fatal(r.Code)
	}
	login := s.RunBrowser(t.Context(), social.BrowserArgs{Action: "open", URL: srv.URL + "/login.html"})
	if !strings.Contains(login.Advice, "live=true") || !strings.Contains(run("snapshot").Advice, "live=true") || writes.Load() != 0 {
		t.Fatal("read-only login page is not conclusive", login.Advice)
	}
	if r := run("close"); r.Data["closed"] != true || s.SmartPage != nil || !s.leaseUntil.IsZero() || s.TTL > time.Minute {
		t.Fatal(r)
	}
}

func TestSmartOperations(t *testing.T) {
	var writes atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			writes.Add(1)
		}
		fmt.Fprint(w, `<body><button role=tab onclick="document.title='tab';fetch('/',{method:'POST'})">Tab</button>
<input type=search oninput="document.title=this.value" onkeydown="document.title=event.key">
<select onchange="document.title=this.value"><option>one</option><option>two</option></select>
<button onclick="document.title='bad'">Publish</button><input type=file><input type=password></body>`)
	}))
	defer srv.Close()
	s := New(t.TempDir(), "operations", os.Getenv("AI_SOCIAL_CHROME"))
	s.AllowLoopbackSmartURL = true
	defer s.Close()
	r := s.RunBrowser(t.Context(), social.BrowserArgs{Action: "open", URL: srv.URL})
	ref := func(index int) string {
		if r.Code != "" {
			t.Fatal(r)
		}
		item := r.Data["elements"].([]any)[index].(map[string]any)
		value, _ := item["ref"].(string)
		return value
	}
	act := func(target, op, text string) social.Result {
		return s.RunBrowser(t.Context(), social.BrowserArgs{Action: "act", Ref: target, Op: op, Text: text})
	}
	if ref(4) != "" || ref(5) != "" || act(ref(3), "click", "").Code == "" || act(ref(1), "press", "Enter").Code == "" || act(ref(1), "upload", "other").Code == "" {
		t.Fatal("unprotected action")
	}
	for _, tc := range []struct {
		idx             int
		op, text, title string
	}{{0, "click", "", "tab"}, {1, "type", "find", "find"}, {1, "press", "ArrowDown", "ArrowDown"}, {2, "select", "two", "two"}, {3, "scroll", "", "two"}} {
		old := ref(tc.idx)
		r = act(old, tc.op, tc.text)
		if r.Data["title"] != tc.title || act(old, tc.op, tc.text).Code == "" {
			t.Fatal(tc, r)
		}
	}
	old := ref(0)
	s.SmartPage.MustEval(`()=>{const el=document.querySelector('button');el.replaceWith(el.cloneNode(true))}`)
	if act(old, "click", "").Code == "" || writes.Load() != 0 {
		t.Fatal("replaced node or network write")
	}
}
