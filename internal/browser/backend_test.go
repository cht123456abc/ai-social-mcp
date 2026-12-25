package browser

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/cht123456abc/ai-social-mcp/internal/social"
	"github.com/go-rod/rod/lib/proto"
	"github.com/ysmood/gson"
)

func TestBackendScope(t *testing.T) {
	d := Session{Host: "www.store.co.uk"}
	const page = "https://studio.store.co.uk/queue"
	if !d.backendURL(page) {
		t.Fatal("sibling console")
	}
	for _, bad := range []string{"https://store.co.uk.evil.com/", "https://other.co.uk/", "https://localhost/", "https://127.0.0.1/", "https://admin.store.co.uk:9443/", "https://u@admin.store.co.uk/", page + "/../other", page + "#logout", page + "/login", page + "%2Flogin", "http://studio.store.co.uk/list"} {
		if d.backendURL(bad) {
			t.Error(bad)
		}
	}
	d.Host = "one.github.io"
	if d.backendURL("https://two.github.io/manage") {
		t.Fatal("cross tenant")
	}
	d.Host = "www.store.co.uk"
	b := &social.Backend{Pages: []string{page + "/step"}, CheckURL: "https://www.store.co.uk/list", Prepare: []string{"https://api.store.co.uk/validate"}, SubmitOrigin: "https://api.store.co.uk/"}
	c := social.BrowserArgs{Action: "open", URL: page, Backend: b, Authorize: &social.Authorization{Confirm: true}}
	w := &social.BrowserWork{}
	if !d.bindBackend(w, c) || !allowed(w, page) || !allowed(w, page+"/step") || allowed(w, page+"/other") || allowed(w, b.CheckURL) || allowed(w, b.SubmitOrigin) {
		t.Fatal("document scope")
	}
	b.Pages[0] = page + "/other"
	b.Prepare[0] = "https://api.store.co.uk/other"
	if allowed(w, b.Pages[0]) {
		t.Fatal("caller mutated grant")
	}
	req := func(method, raw string) bool {
		return pageMutation(w, &proto.FetchRequestPaused{ResourceType: proto.NetworkResourceTypeXHR, Request: &proto.NetworkRequest{Method: method, URL: raw, Headers: proto.NetworkHeaders{"Origin": gson.New("https://studio.store.co.uk")}}})
	}
	if req("POST", "https://api.store.co.uk/validate") {
		t.Fatal("allowed before first input")
	}
	w.PrepareActive.Store(true)
	if !req("POST", "https://api.store.co.uk/validate") || req("POST", b.Prepare[0]) || req("POST", "https://api.store.co.uk/validate?foo") || req("POST", "https://api.store.co.uk/save") {
		t.Fatal("preparation escaped")
	}
	w.FinalActive.Store(true)
	if req("POST", "https://other.store.co.uk/save") || !req("PATCH", "https://api.store.co.uk/save") || req("POST", "https://api.store.co.uk/save") {
		t.Fatal("commit escaped")
	}
	for _, bad := range []*social.Backend{{CheckURL: page + "?copy"}, {Pages: []string{"https://other.store.co.uk/"}}, {Prepare: []string{"https://bad.example/validate"}}, {SubmitOrigin: "https://other.co.uk/"}, {Record: "n1", Before: "test"}} {
		c.Backend = bad
		if d.bindBackend(&social.BrowserWork{}, c) {
			t.Fatal("bad scope", bad)
		}
	}
}

// Neither fixture supplies a Platform, Identify, PagePolicy or scripted driver.
// The client uses only labels and record keys returned by social_browser.
func TestDriverlessBackends(t *testing.T) {
	for _, kind := range []string{"archive", "delete"} {
		t.Run(kind, func(t *testing.T) {
			var commits, unexpected atomic.Int32
			var stale atomic.Bool
			stale.Store(true)
			api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Access-Control-Allow-Origin", r.Header.Get("Origin"))
				w.Header().Set("Access-Control-Allow-Methods", "POST, PATCH")
				if r.Method == "OPTIONS" {
					return
				}
				if r.Method == "PATCH" && r.URL.Path == "/apply" {
					commits.Add(1)
				} else {
					unexpected.Add(1)
				}
			}))
			defer api.Close()
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "GET" {
					unexpected.Add(1)
					return
				}
				w.Header().Set("Content-Type", "text/html")
				w.Header().Set("Cache-Control", "no-store")
				fmt.Fprint(w, "<header>fixture-owner</header>")
				if r.URL.Path == "/home" {
					fmt.Fprint(w, "<a href='/console'>Workspace</a>")
					return
				}
				changed := commits.Load() > 0 && (r.URL.Path != "/reports" || !stale.Load())
				if kind == "archive" {
					status := "Draft"
					if changed {
						status = "Archived"
					}
					fmt.Fprintf(w, "<table><tr data-id='a1'><td>%s</td></tr></table>", status)
				} else {
					fmt.Fprint(w, "<article><a href='/detail/other'>Keep</a><button>Wrong row</button></article>")
					if !changed {
						fmt.Fprint(w, "<article><a href='/detail/test'>Draft</a></article>")
					}
				}
				fmt.Fprintf(w, `<button onclick="document.querySelector('section').hidden=false">Options</button>
 <section hidden><button onclick="fetch('%s/apply',{method:'PATCH'})">%s</button></section>
 <script>fetch('/unapproved?code=private',{method:'POST'}).catch(()=>{})</script>`, api.URL, kind)
			}))
			defer server.Close()
			root := t.TempDir()
			d := NewProfile(kind, root, os.Getenv("AI_SOCIAL_CHROME"))
			d.Host = strings.TrimPrefix(server.URL, "http://")
			d.AllowLoopbackSmartURL = true
			d.AllowWrites = true
			s, err := social.New(filepath.Join(root, "tasks.sqlite"), map[string]social.Session{kind: d})
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			run := func(c social.BrowserArgs) social.Result { c.Platform = kind; return s.RunBrowser(t.Context(), c) }
			read := run(social.BrowserArgs{Action: "open", URL: server.URL + "/home"})
			if read.Code != "" {
				t.Fatal(read)
			}
			link := read.Data["elements"].([]any)[0].(map[string]any)["href"].(string)
			entry := server.URL + link
			r := run(social.BrowserArgs{Action: "open", URL: entry, Backend: &social.Backend{}})
			if r.Code != "" || r.Data["records"] == nil {
				t.Fatal("records", r)
			}
			if got := fmt.Sprint(r.Data["blocked"]); !strings.Contains(got, "/unapproved") || strings.Contains(got, "private") {
				t.Fatal("blocked hint", got)
			}
			for _, raw := range r.Data["elements"].([]any) {
				el := raw.(map[string]any)
				if el["text"] == "Options" {
					if hover := run(social.BrowserArgs{Action: "act", Op: "hover", Ref: el["ref"].(string)}); hover.Code != "" {
						t.Fatal(hover)
					}
				}
			}
			record := ""
			for _, row := range r.Data["records"].([]any) {
				item := row.(map[string]any)
				if item["label"] == "Draft" {
					record = item["id"].(string)
				}
			}
			if record == "" {
				t.Fatal(r)
			}
			run(social.BrowserArgs{Action: "close"})
			b := &social.Backend{Record: record, Before: "Draft", CheckURL: server.URL + "/reports", SubmitOrigin: api.URL + "/"}
			if kind == "archive" {
				b.After = "Archived"
			}
			start := social.BrowserArgs{Action: "begin", URL: entry, Backend: b, Business: "record." + kind, Key: "unique", Authorize: &social.Authorization{Account: "wrong", Confirm: true}}
			if run(start).Code == "" {
				t.Fatal("wrong owner")
			}
			start.Authorize.Account = "fixture-owner"
			r = run(start)
			if r.Code != "" {
				t.Fatal(r)
			}
			for _, raw := range r.Data["elements"].([]any) {
				el := raw.(map[string]any)
				if el["text"] == "Wrong row" && el["ref"] != nil {
					t.Fatal("other record is actionable")
				}
			}
			grant := r.Data["grant"].(string)
			outside := run(social.BrowserArgs{Action: "open", URL: server.URL + "/other", Grant: grant})
			if outside.Code != "permission" {
				t.Fatal("outside", outside)
			}
			step := func(action, name string) social.BrowserArgs {
				for _, raw := range r.Data["elements"].([]any) {
					el := raw.(map[string]any)
					if el["text"] == name {
						return social.BrowserArgs{Grant: grant, Action: action, Op: "click", Ref: el["ref"].(string)}
					}
				}
				t.Fatal("missing control", name, r)
				return social.BrowserArgs{}
			}
			r = run(step("act", "Options"))
			if r.Code != "" {
				t.Fatal("prepare", r)
			}
			final := step("submit", kind)
			r = run(final)
			if r.Submission != "unknown" || commits.Load() != 1 || unexpected.Load() != 0 {
				t.Fatal("dispatch", r, commits.Load(), unexpected.Load())
			}
			check := social.BrowserArgs{Action: "verify", Grant: grant}
			if run(final).Submission != "unknown" || run(check).Submission != "unknown" {
				t.Fatal("replay or false success")
			}
			stale.Store(false)
			done := run(check)
			if done.Submission != "verified" || done.ID != r.ID || run(start).ID != r.ID || commits.Load() != 1 || unexpected.Load() != 0 {
				t.Fatal("verify", done, commits.Load(), unexpected.Load())
			}
		})
	}
}
