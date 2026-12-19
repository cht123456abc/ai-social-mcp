package browser

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/proto"
)

func TestConnectHome(t *testing.T) {
	for raw, want := range map[string]bool{"https://www.demo.example/feed": true, "https://demo.example/": true, "http://demo.example": false, "https://demo.example.evil": false, "https://idp.example": false} {
		u, _ := url.Parse(raw)
		if sameHome(u, "https://demo.example/") != want {
			t.Error(raw)
		}
	}
	for _, bad := range []string{"https://localhost", "https://169.254.169.254", "https://127.1", "https://0x7f.0x1", "https://[::1]", "https://demo.local", "http://demo.example", "file:///tmp", "https://u:p@demo.example", "https://demo.example:8443/", "https://demo.example/?token=secret", "https://demo.example/#data", "https://demo.example/profile", "https://a..b"} {
		if _, ok := ConnectHome(bad); ok {
			t.Error(bad)
		}
	}
	if h, ok := ConnectHome("https://DEMO.example:443"); !ok || h != "https://demo.example/" {
		t.Fatal(h)
	}
}

func TestGuideReadRetry(t *testing.T) {
	for _, tc := range []struct {
		failure             string
		recoverAt, attempts int
		want                string
	}{
		{"guide_read_failed", 3, 3, ""}, {"site_unavailable", 0, 3, "site_unavailable"},
		{"guide_unavailable", 0, 3, "guide_unavailable"}, {"guide_navigated", 0, 1, "guide_navigated"},
	} {
		calls := 0
		choice, problem := readGuide(t.Context(), func(ctx context.Context) (string, string) {
			calls++
			if calls == tc.recoverAt {
				return "done", ""
			}
			return "", tc.failure
		})
		if problem != tc.want || calls != tc.attempts || (problem == "" && choice != "done") {
			t.Fatal(tc, calls, choice, problem)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, problem := readGuide(ctx, nil); problem != "call_cancelled" {
		t.Fatal(problem)
	}
}

func clickGuide(t *testing.T, ctx context.Context, cancel context.CancelFunc, p, panel *rod.Page, home, step, id string) string {
	t.Helper()
	done := make(chan error, 1)
	go func() {
		click := func(state, id string) error {
			b, err := panel.Timeout(4 * time.Second).Element("body[data-step=" + state + "] #" + id)
			if err != nil {
				return err
			}
			return b.Click("left", 1)
		}
		err := click(step, id)
		if err == nil && id == "need" {
			err = click("login", "done")
		}
		if err != nil {
			cancel()
		}
		done <- err
	}()
	method := confirmLogin(ctx, p, panel, home, step)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	return method
}

func TestConnectBrowser(t *testing.T) {
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, `<!doctype html><body><script>
   document.body.innerHTML=localStorage.demo==='yes'?'<nav><a href="/logout">Sign out</a></nav>':localStorage.demo==='unclear'?'Public page':'<input type="password">'
  </script></body>`)
	}))
	defer site.Close()
	for _, tc := range []struct {
		mode, want string
		prompts    int
	}{{"auto", "", 1}, {"yes", "", 1}, {"no", "login_required", 1}, {"cancel", "cancelled", 1}, {"closed", "guide_unavailable", 1}, {"unclear", "unconfirmed", 2}, {"manual", "", 2}} {
		t.Run(tc.mode, func(t *testing.T) {
			d := NewCDPDriver("example", t.TempDir(), os.Getenv("AI_SOCIAL_CHROME"))
			ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
			defer cancel()
			calls := 0
			var pids []int

			result := d.connect(ctx, site.URL+"/", false, false, func(ctx context.Context, p, panel *rod.Page, home, step string) string {
				verify := step == "review"
				calls++
				a, err := (proto.BrowserGetWindowForTarget{TargetID: p.TargetID}).Call(p)
				if err != nil {
					t.Fatal(err)
				}
				b, err := (proto.BrowserGetWindowForTarget{TargetID: panel.TargetID}).Call(panel)
				if err != nil || a.WindowID == b.WindowID {
					t.Fatalf("expected separate guide window: %v", err)
				}
				clock, err := panel.Eval(`()=>document.querySelector("time").textContent`)
				if err != nil || !strings.HasPrefix(clock.Value.Str(), "剩余 0:") {
					t.Fatalf("clock %v: %v", clock, err)
				}
				pids = append(pids, d.launcher.PID())
				if tc.mode == "closed" {
					if err := panel.Close(); err != nil {
						t.Fatal(err)
					}
					return confirmLogin(ctx, p, panel, home, step)
				}
				if tc.mode == "auto" {
					if _, err := p.Eval(`()=>{localStorage.demo="yes";setTimeout(()=>location.reload(),600)}`); err != nil {
						t.Fatal(err)
					}
					return confirmLogin(ctx, p, panel, home, step)
				}
				if !verify {
					value := tc.mode
					if value == "manual" {
						value = "unclear"
					}
					if _, err := p.Eval(`value=>localStorage.demo=value`, value); err != nil {
						t.Fatal(err)
					}
				}
				id := "done"
				if tc.mode == "cancel" || (verify && tc.mode == "unclear") {
					id = "cancel"
				}
				return clickGuide(t, ctx, cancel, p, panel, home, step, id)
			})
			if result.Code != tc.want || calls != tc.prompts || d.Browser != nil {
				t.Fatalf("calls=%d result=%+v", calls, result)
			}
			if (tc.mode == "auto" || tc.mode == "yes") && result.Data["verification"] != "logout_control" {
				t.Error(result)
			}
			if tc.mode == "auto" && result.Data["login_method"] != "auto" {
				t.Fatal(result)
			}
			if tc.mode == "manual" && (result.Data["verification"] != "user_confirmed" || result.Data["login_method"] != "manual") {
				t.Error(result)
			}
			for _, pid := range pids {
				if processAlive(pid) {
					t.Errorf("Chrome still running")
				}
			}
			if result.Data["wait_ms"] != result.Data["login_wait_ms"].(int64)+result.Data["review_wait_ms"].(int64) || result.Data["login_wait_ms"].(int64) <= 0 {
				t.Fatal(result.Data)
			}
			if calls == 2 && result.Data["review_wait_ms"].(int64) <= 0 {
				t.Fatal(result.Data)
			}
			if tc.mode == "closed" && result.Stage != "login" {
				t.Fatal(result)
			}
			if tc.mode != "cancel" && tc.mode != "closed" && result.Data["verify_ms"].(int64) <= 0 {
				t.Fatal(result.Data)
			}
			t.Log(result.Data)
			if tc.mode == "yes" {
				reused := d.connect(ctx, site.URL+"/", true, true, func(context.Context, *rod.Page, *rod.Page, string, string) string {
					t.Error("unexpected prompt for existing login")
					return "cancelled"
				})
				if reused.Data["silent"] != true || reused.Data["verification"] != "logout_control" || reused.Data["wait_ms"] != int64(0) || d.Browser != nil {
					t.Fatal(reused)
				}
			}
		})
	}
}

// An inconclusive site can be confirmed on a fresh launch only if the
// profile predates the call. A new login must survive a second launch.
func TestConnectExisting(t *testing.T) {
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "<body>Account</body>")
	}))
	defer site.Close()
	for _, mode := range []string{"existing", "need", "recent", "gate", "new"} {
		t.Run(mode, func(t *testing.T) {
			d := NewCDPDriver("example", t.TempDir(), os.Getenv("AI_SOCIAL_CHROME"))
			ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
			defer cancel()
			if mode != "new" {
				if err := d.Start(); err != nil {
					t.Fatal(err)
				}
				d.Stop()
			}
			var prompts []string
			r := d.connect(ctx, site.URL+"/", false, mode == "existing", func(ctx context.Context, p, panel *rod.Page, home, step string) string {
				prompts = append(prompts, step)
				id := "done"
				if mode == "new" {
					id = "cancel"
				}
				if step == "existing" {
					switch mode {
					case "recent":
						id = "recent"
					case "need":
						id = "need"
					}
				}
				method := clickGuide(t, ctx, cancel, p, panel, home, step, id)
				// A late login gate between the click and the final read must win.
				if mode == "gate" {
					if err := p.SetDocumentContent("<body><input type=password></body>"); err != nil {
						t.Fatal(err)
					}
				}
				return method
			})
			wantSteps, wantCode := "existing", ""
			switch mode {
			case "new":
				wantSteps, wantCode = "login", "cancelled"
			case "gate":
				wantCode = "login_required"
			case "need", "recent":
				wantSteps = "existing,review"
			}
			if strings.Join(prompts, ",") != wantSteps || r.Code != wantCode || d.Browser != nil {
				t.Fatal(prompts, r)
			}
			if wantCode == "" {
				want := "manual"
				if mode == "existing" {
					want = "existing"
				}
				if r.Data["login_method"] != want || r.Data["verification"] != "user_confirmed" || (r.Data["review_wait_ms"] == int64(0)) != (mode == "existing") {
					t.Fatal(r)
				}
			}
		})
	}
}

func TestConnectPrivateNavigation(t *testing.T) {
	const nav = `<a href="/@example"><svg aria-label="个人主页"></svg></a>
 <a href="/activity"><svg><title>Activity</title></svg></a><button aria-label="创建"><svg></svg></button>`
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(w, `<body><nav></nav><script>setTimeout(()=>document.querySelector('nav').innerHTML=%q,660)</script>`, nav)
	}))
	defer site.Close()
	home := site.URL + "/"
	d := NewCDPDriver("demo", t.TempDir(), os.Getenv("AI_SOCIAL_CHROME"))
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
	defer cancel()
	result := d.connect(ctx, home, false, false, func(context.Context, *rod.Page, *rod.Page, string, string) string { return "unexpected_prompt" })
	if result.Data["verification"] != "account_navigation" || result.Data["wait_ms"] != int64(0) {
		t.Fatal(result)
	}
	if err := d.Start(); err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	p := d.Page.Context(ctx)
	if err := p.Navigate(home); err != nil {
		t.Fatal(err)
	}
	if err := p.WaitLoad(); err != nil {
		t.Fatal(err)
	}
	const icons = `<a href="/demo/"><img alt="个人资料" width="20" height="20"></a><button><svg aria-label="Direct messages"></svg></button><button><svg aria-label="新帖子"></svg></button>`
	if err := p.SetDocumentContent("<body><nav>" + icons + "</nav>"); err != nil {
		t.Fatal(err)
	}
	if code := loginEvidence(p, home); code != "account_navigation" {
		t.Fatal(code)
	}
	for _, markup := range []string{
		icons + `<button>登录</button>`, `<article>` + icons + `</article>`,
		strings.Replace(icons, "/demo/", "https://example.org/demo/", 1),
		strings.Replace(icons, "新帖子", "", 1),
		nav + `<a href="/login">Log in</a>`, nav + `<input type=password>`,
		strings.Replace(nav, "/@example", "/profile", 1),
		strings.Replace(nav, "/@example", "https://other.example/@example", 1),
		strings.Replace(nav, "创建", "", 1), `<a href="/@example">Profile</a>`,
		`<div style="display:none">` + nav + `</div>`,
	} {
		if err := p.SetDocumentContent("<body><nav>" + markup + "</nav>"); err != nil {
			t.Fatal(err)
		}
		if code := loginEvidence(p, home); automaticLogin(code) {
			t.Errorf("false positive %s on %s", code, markup)
		}
	}
}

// Sanitized controls from a sidebar with no nav element or visible logout.
// A saved registration only permits a check, never an unconditional success.
func TestConnectRegistered(t *testing.T) {
	const sidebar = `<a href="/messages/">消息</a><a href="/activity">动态</a><a href="/@demo">主页</a><div role="button" aria-label="新建串文">+</div>`
	var visits atomic.Int32
	var signedOut atomic.Bool
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		visits.Add(1)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, sidebar)
		if signedOut.Load() {
			fmt.Fprint(w, `<button>登录</button>`)
		}
	}))
	defer site.Close()
	d := NewCDPDriver("example", t.TempDir(), os.Getenv("AI_SOCIAL_CHROME"))
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
	defer cancel()
	prompts := 0
	confirm := func(context.Context, *rod.Page, *rod.Page, string, string) string { prompts++; return "cancelled" }
	r := d.connect(ctx, site.URL+"/", false, true, confirm)
	if r.Data["silent"] != true || r.Data["verification"] != "account_navigation" || r.Data["wait_ms"] != int64(0) || visits.Load() != 1 || prompts != 0 || d.Browser != nil {
		t.Fatal(r, visits.Load(), prompts)
	}
	signedOut.Store(true)
	r = d.connect(ctx, site.URL+"/", false, true, confirm)
	if r.Code != "cancelled" || r.Data["login"] != nil || prompts != 1 || d.Browser != nil {
		t.Fatal(r, prompts)
	}
}
