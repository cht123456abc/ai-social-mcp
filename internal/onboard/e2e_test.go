package onboard

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/browser"
	specpkg "github.com/cht123456abc/ai-social-mcp/sites"
	"github.com/go-rod/rod/lib/proto"
)

func TestCloseWarmChromeClosesWithoutPanic(t *testing.T) {
	dir := t.TempDir()
	chrome := os.Getenv("AI_SOCIAL_CHROME")

	sess := browser.New(dir, "warm-close-profile", chrome)
	info, err := sess.StartCDP(false, 2*time.Minute)
	if err != nil {
		t.Fatalf("start chrome: %v", err)
	}
	if !isWarmWSAlive(info.WSURL) {
		t.Fatalf("expected warm ws %s alive", info.WSURL)
	}

	// Must not panic with nil pointer dereference, and must actually shut down Chrome.
	closeWarmChrome(info.WSURL, info.PID)

	if isWarmWSAlive(info.WSURL) {
		sess.Close()
		t.Fatalf("warm chrome %s still alive after closeWarmChrome", info.WSURL)
	}
	// Closing an already-closed endpoint must remain a safe no-op.
	closeWarmChrome(info.WSURL, info.PID)

	// Re-opening the same profile immediately must succeed without SingletonLock conflict.
	sess2 := browser.New(dir, "warm-close-profile", chrome)
	defer sess2.Close()
	info2, err := sess2.StartCDP(false, 30*time.Second)
	if err != nil {
		t.Fatalf("re-start same profile after closeWarmChrome failed (SingletonLock leak?): %v", err)
	}
	// Alive warm Chrome past ExpiresAt must still be returned by loadWarmState (never orphaned).
	sitesDir := filepath.Join(dir, "sites")
	_ = os.MkdirAll(sitesDir, 0700)
	expired := warmState{Platform: "expdemo", WSURL: info2.WSURL, PID: info2.PID, ExpiresAt: time.Now().Add(-5 * time.Second)}
	rawExp, _ := json.Marshal(expired)
	_ = os.WriteFile(warmFilePath(dir, "expdemo"), rawExp, 0600)
	if got := loadWarmState(dir, "expdemo"); got.WSURL != info2.WSURL {
		t.Fatalf("expected alive warm Chrome past ExpiresAt to be reused, got %+v", got)
	}
}

func TestPromoteGoEnvStandaloneWithoutEnvSh(t *testing.T) {
	t.Parallel()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	repoRoot := filepath.Clean(filepath.Join(wd, "..", ".."))
	if !fileExists(filepath.Join(repoRoot, ".local", "go", "bin", "go")) {
		t.Skip("no isolated .local/go toolchain in this checkout")
	}

	env := goEnv(repoRoot)
	want := map[string]string{
		"GOCACHE":  filepath.Join(repoRoot, ".local", "cache"),
		"TMPDIR":   filepath.Join(repoRoot, ".local", "tmp"),
		"GOTMPDIR": filepath.Join(repoRoot, ".local", "tmp"),
		"GOENV":    "off",
	}
	got := map[string]string{}
	for _, kv := range env {
		if k, v, ok := strings.Cut(kv, "="); ok {
			got[k] = v
		}
	}
	for k, w := range want {
		if got[k] != w {
			t.Fatalf("goEnv[%s] = %q, want %q", k, got[k], w)
		}
	}

	// Verify mergeEnv replaces a macOS-style /var/folders TMPDIR so TestSmartBrowserOfflineWorkflow passes
	// even when the caller did NOT source env.sh first.
	polluted := mergeEnv(os.Environ(), []string{"TMPDIR=/var/folders/zz/fake_symlink_tmp"})
	merged := mergeEnv(polluted, env)
	tmpCount := 0
	for _, kv := range merged {
		if strings.HasPrefix(kv, "TMPDIR=") {
			tmpCount++
			if kv != "TMPDIR="+want["TMPDIR"] {
				t.Fatalf("unexpected TMPDIR after mergeEnv: %q", kv)
			}
		}
	}
	if tmpCount != 1 {
		t.Fatalf("expected exactly 1 TMPDIR entry after mergeEnv, got %d", tmpCount)
	}

	cmd := exec.Command(resolveGoBin(repoRoot), "test", "-count=1", "-run", "TestSmartBrowserOfflineWorkflow", "./internal/browser")
	cmd.Dir = repoRoot
	cmd.Env = merged
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("standalone goEnv failed TestSmartBrowserOfflineWorkflow:\n%s\nerr=%v", string(out), err)
	}
}

func TestCaptureVerifyPathsRejectsRecoverAnd2FA(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(w, `<!doctype html><html><body><div>Continue on %s</div></body></html>`, r.URL.Path)
	}))
	defer srv.Close()

	pool, err := browser.StartTestPool(os.Getenv("AI_SOCIAL_CHROME"))
	if err != nil {
		t.Fatalf("start pool: %v", err)
	}
	defer pool.Close()

	sess := browser.New(t.TempDir(), "verify-path-test", os.Getenv("AI_SOCIAL_CHROME"))
	pool.Attach(sess)
	if err := sess.Start(); err != nil {
		t.Fatal(err)
	}
	defer sess.Close()

	for _, path := range []string{"/recover/initiate/", "/checkpoint/", "/two_step_verification/check"} {
		if err := sess.Page.Timeout(8 * time.Second).Navigate(srv.URL + path); err != nil {
			t.Fatal(err)
		}
		snap, err := evalCapturePhase(sess.Page, "login", srv.URL, "/", "")
		if err != nil {
			t.Fatalf("eval %s: %v", path, err)
		}
		if snap["has_verify"] != true || snap["logged_in"] != false {
			t.Fatalf("path %s should be detected as verify (not logged_in): %+v", path, snap)
		}
	}
}

func TestCaptureMultiTabLoginDetection(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if r.URL.Path == "/login" {
			fmt.Fprint(w, `<!doctype html><html><body><form action="/login"><button name="login">Log in</button></form></body></html>`)
			return
		}
		fmt.Fprint(w, `<!doctype html><html><body><header data-user="tab_user_1">Home</header></body></html>`)
	}))
	defer srv.Close()

	sess := browser.New(t.TempDir(), "multitab-profile", os.Getenv("AI_SOCIAL_CHROME"))
	if _, err := sess.StartCDP(false, 2*time.Minute); err != nil {
		t.Fatal(err)
	}
	defer sess.Close()

	// Tab 1 stays stuck on /login while Tab 2 completes login on /.
	if err := sess.Page.Timeout(8 * time.Second).Navigate(srv.URL + "/login"); err != nil {
		t.Fatal(err)
	}
	tab2, err := sess.Browser.Page(proto.TargetCreateTarget{URL: "about:blank"})
	if err != nil {
		t.Fatal(err)
	}
	if err := tab2.Timeout(8 * time.Second).Navigate(srv.URL + "/"); err != nil {
		t.Fatal(err)
	}

	found, snap, ok := findLoggedInPage(sess, sess.Page, srv.URL, "/", "")
	if !ok || found != tab2 || snap["logged_in"] != true {
		t.Fatalf("expected findLoggedInPage to adopt logged-in tab2: ok=%v same=%v snap=%+v", ok, found == tab2, snap)
	}
}

func TestOnboardE2E_FivePlatformArchetypes(t *testing.T) {
	chrome := os.Getenv("AI_SOCIAL_CHROME")

	t.Run("Archetype1_ObfuscatedSPA_LazyHydrate_AriaMetrics_WarmReuse", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			switch r.URL.Path {
			case "/":
				http.SetCookie(w, &http.Cookie{Name: "c_user", Value: "987654321", Path: "/"})
				fmt.Fprint(w, `<!doctype html><html><body>
<div role="button" aria-label="通知"><span>2</span></div>
<nav><a href="/profile.php?id=987654321">Secret Real Name</a></nav>
</body></html>`)
			case "/profile.php":
				fmt.Fprint(w, `<!doctype html><html><body>
<div role="main" id="feed">
  <div role="article" class="x1a2b3c4"><span>Loading skeleton comment without link</span></div>
</div>
<script>
setTimeout(() => {
  const card = document.createElement('div');
  card.setAttribute('role', 'article');
  card.className = 'x9z8y7w6';
  card.innerHTML = '' +
    '<a href="/permalink.php?story_fbid=pfbid0SecretPostABC123&id=987654321&__cft__[0]=TRACKING_SECRET">2026-12-18</a>' +
    '<div data-ad-preview="message">My Private Post Body Text</div>' +
    '<time datetime="2026-12-18T12:00:00Z"></time>' +
    '<div role="button" aria-label="查看心情：12">赞</div>' +
    '<div role="button" aria-label="5 条评论">评论</div>' +
    '<div role="button" aria-label="2 次分享">分享</div>';
  document.getElementById('feed').appendChild(card);
}, 350);
</script>
</body></html>`)
			}
		}))
		defer srv.Close()

		dataDir := t.TempDir()
		t.Cleanup(func() {
			if st := loadWarmState(dataDir, "mockfb"); st.WSURL != "" {
				closeWarmChrome(st.WSURL, st.PID)
				clearWarmWS(dataDir, "mockfb")
			}
		})
		rep, err := runCaptureOpts(captureOptions{
			Platform:          "mockfb",
			HomeURL:           srv.URL + "/",
			Headed:            false,
			LoginTimeout:      0,
			Settle:            150 * time.Millisecond,
			KeepWarm:          60 * time.Second,
			dataDirOverride:   dataDir,
			chromePath:        chrome,
			allowLoopbackHTTP: true,
			suppressStdout:    true,
		})
		if err != nil {
			t.Fatalf("capture failed: %v", err)
		}
		repJSON, _ := json.Marshal(rep)
		for _, secret := range []string{"987654321", "Secret Real Name", "pfbid0SecretPostABC123", "TRACKING_SECRET", "My Private Post Body Text"} {
			if strings.Contains(string(repJSON), secret) {
				t.Fatalf("PII %q leaked in capture report: %s", secret, repJSON)
			}
		}
		if !rep.WarmKept {
			t.Fatalf("expected warm chrome kept")
		}
		warmWS := loadWarmWS(dataDir, "mockfb")
		if warmWS == "" {
			t.Fatal("expected alive warm WS file after capture")
		}
		if rep.DraftDryRun == nil || !rep.DraftDryRun.Valid || rep.DraftDryRun.IdentityState != "ok" || !rep.DraftDryRun.HasID || !rep.DraftDryRun.PostsOK || rep.DraftDryRun.PostsCount != 1 {
			t.Fatalf("expected draft dry-run to succeed on first pass: %+v\nreport=%s", rep.DraftDryRun, repJSON)
		}
		if rep.DraftDryRun.SamplePost == nil || len(rep.DraftDryRun.SamplePost.MetricKeys) < 2 {
			t.Fatalf("expected auto-synthesized aria metrics in dry-run: %+v", rep.DraftDryRun.SamplePost)
		}

		// Promote the concise draft directly to final_spec without adding boilerplate!
		rawDraft, err := os.ReadFile(rep.DraftSpec)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(rep.FinalSpec, rawDraft, 0600); err != nil {
			t.Fatal(err)
		}

		// Verify reusing warm Chrome, then ensure warm Chrome is cleanly terminated with zero panic/leak!
		if err := runHotVerifyOpts(hotVerifyOptions{
			Platform:           "mockfb",
			SpecPath:           rep.FinalSpec,
			dataDirOverride:    dataDir,
			chromePath:         chrome,
			originOverride:     srv.URL,
			allowLoopbackSmart: true,
		}); err != nil {
			t.Fatalf("hot verify failed: %v", err)
		}
		deadline := time.Now().Add(4 * time.Second)
		for time.Now().Before(deadline) && isWarmWSAlive(warmWS) {
			time.Sleep(100 * time.Millisecond)
		}
		if isWarmWSAlive(warmWS) {
			t.Fatalf("warm chrome %s leaked after verify", warmWS)
		}
	})

	t.Run("Archetype2_ShadowDOM_WebComponents", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			switch r.URL.Path {
			case "/":
				fmt.Fprint(w, `<!doctype html><html><body>
<shreddit-app user-logged-in="true" logged-in-username="shadow_creator">
  <dynamic-badge data-id="inbox-badge" initial-count="4"></dynamic-badge>
  <a href="/user/shadow_creator/submitted/">Posts</a>
</shreddit-app>
<script>
const b = document.querySelector('dynamic-badge');
const sr = b.attachShadow({mode: 'open'});
sr.innerHTML = '<span>4</span>';
b.count = 4;
</script>
</body></html>`)
			case "/user/shadow_creator/submitted/":
				fmt.Fprint(w, `<!doctype html><html><body><main>
<mock-post-card data-id="sp_1" style="display:block;height:80px">
  <h3>Shadow Component Post</h3>
  <time datetime="2026-12-18T08:00:00Z"></time>
  <button aria-label="15 likes">15</button>
</mock-post-card>
<mock-post-card data-id="sp_2" style="display:block;height:80px">
  <h3>Second Shadow Post</h3>
  <time datetime="2026-12-17T08:00:00Z"></time>
  <button aria-label="3 likes">3</button>
</mock-post-card>
</main></body></html>`)
			}
		}))
		defer srv.Close()

		dataDir := t.TempDir()
		t.Cleanup(func() {
			if st := loadWarmState(dataDir, "mockshadow"); st.WSURL != "" {
				closeWarmChrome(st.WSURL, st.PID)
				clearWarmWS(dataDir, "mockshadow")
			}
		})
		rep, err := runCaptureOpts(captureOptions{
			Platform:          "mockshadow",
			HomeURL:           srv.URL + "/",
			Headed:            false,
			Settle:            150 * time.Millisecond,
			KeepWarm:          30 * time.Second,
			dataDirOverride:   dataDir,
			chromePath:        chrome,
			allowLoopbackHTTP: true,
			suppressStdout:    true,
		})
		if err != nil {
			t.Fatalf("capture failed: %v", err)
		}
		if rep.DraftDryRun == nil || rep.DraftDryRun.IdentityState != "ok" || rep.DraftDryRun.PostsCount != 2 || !rep.DraftDryRun.NoticeIndicator {
			t.Fatalf("unexpected shadow dry-run: %+v", rep.DraftDryRun)
		}
		rawDraft, _ := os.ReadFile(rep.DraftSpec)
		_ = os.WriteFile(rep.FinalSpec, rawDraft, 0600)
		if err := runHotVerifyOpts(hotVerifyOptions{
			Platform:           "mockshadow",
			SpecPath:           rep.FinalSpec,
			dataDirOverride:    dataDir,
			chromePath:         chrome,
			originOverride:     srv.URL,
			allowLoopbackSmart: true,
		}); err != nil {
			t.Fatalf("hot verify shadow failed: %v", err)
		}
	})

	t.Run("Archetype3_HttpOnlyCookie_DOMIdentity", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			http.SetCookie(w, &http.Cookie{Name: "secret_sid", Value: "tok_999", Path: "/", HttpOnly: true})
			switch r.URL.Path {
			case "/":
				fmt.Fprint(w, `<!doctype html><html><body>
<header data-uid="sso_user_7"><h1>SSO Creator</h1></header>
<a href="/u/sso_user_7/posts">My Posts</a>
</body></html>`)
			case "/u/sso_user_7/posts":
				fmt.Fprint(w, `<!doctype html><html><body><main>
<article data-id="sso_p1"><h2>HttpOnly Session Post</h2><time datetime="2026-12-18"></time></article>
</main></body></html>`)
			}
		}))
		defer srv.Close()

		dataDir := t.TempDir()
		t.Cleanup(func() {
			if st := loadWarmState(dataDir, "mocksso"); st.WSURL != "" {
				closeWarmChrome(st.WSURL, st.PID)
				clearWarmWS(dataDir, "mocksso")
			}
		})
		rep, err := runCaptureOpts(captureOptions{
			Platform:          "mocksso",
			HomeURL:           srv.URL + "/",
			Headed:            false,
			Settle:            150 * time.Millisecond,
			KeepWarm:          30 * time.Second,
			dataDirOverride:   dataDir,
			chromePath:        chrome,
			allowLoopbackHTTP: true,
			suppressStdout:    true,
		})
		if err != nil {
			t.Fatalf("capture failed: %v", err)
		}
		// Must expose HttpOnly cookie name separately (never value!) so agent avoids putting it in cookie_name
		rawHome, _ := json.Marshal(rep.Home)
		if !strings.Contains(string(rawHome), `"httponly_cookie_names":["secret_sid"]`) || strings.Contains(string(rawHome), "tok_999") {
			t.Fatalf("expected sanitized httponly_cookie_names: %s", rawHome)
		}
		if rep.DraftDryRun == nil || rep.DraftDryRun.IdentityState != "ok" || rep.DraftDryRun.PostsCount != 1 {
			t.Fatalf("unexpected sso dry-run: %+v", rep.DraftDryRun)
		}
		rawDraft, _ := os.ReadFile(rep.DraftSpec)
		_ = os.WriteFile(rep.FinalSpec, rawDraft, 0600)
		if err := runHotVerifyOpts(hotVerifyOptions{
			Platform:           "mocksso",
			SpecPath:           rep.FinalSpec,
			dataDirOverride:    dataDir,
			chromePath:         chrome,
			originOverride:     srv.URL,
			allowLoopbackSmart: true,
		}); err != nil {
			t.Fatalf("hot verify sso failed: %v", err)
		}
	})

	t.Run("Archetype4_PureJSONAPIFeed", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/api/v1/my_posts":
				w.Header().Set("Content-Type", "application/json")
				fmt.Fprint(w, `{"code":0,"data":{"items":[{"id":"ap_1","title":"API Driven Post","created_at":"2026-12-18","stats":{"likes":77,"comments":5}}]}}`)
			case "/":
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				fmt.Fprint(w, `<!doctype html><html><body><div data-user="api_creator">API Creator</div></body></html>`)
			case "/feed":
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				fmt.Fprint(w, `<!doctype html><html><body><div id="virtual-canvas"></div></body></html>`)
			}
		}))
		defer srv.Close()

		dataDir := t.TempDir()
		sitesDir := filepath.Join(dataDir, "sites")
		_ = os.MkdirAll(sitesDir, 0700)
		// Ultra-concise 22-line spec using posts.api + engine defaults!
		spec := specpkg.Spec{
			Platform: "mockapi",
			Origin:   "https://mockapi.example.com",
			List:     "/feed",
			Identity: specpkg.IdentitySpec{
				IDSources: []specpkg.ValueSource{{Type: "attr", Selector: "[data-user]", Attr: "data-user"}},
			},
			Posts: specpkg.PostsSpec{
				API: &specpkg.PostsAPISpec{
					APIURL:        "/api/v1/my_posts",
					ItemsPath:     "data.items",
					IDPath:        "id",
					TitlePath:     "title",
					PublishedPath: "created_at",
					MetricPaths:   map[string]string{"likes": "stats.likes", "comments": "stats.comments"},
				},
			},
		}
		raw, _ := json.MarshalIndent(spec, "", "  ")
		specPath := filepath.Join(sitesDir, "mockapi.json")
		_ = os.WriteFile(specPath, raw, 0600)

		if err := runHotVerifyOpts(hotVerifyOptions{
			Platform:           "mockapi",
			SpecPath:           specPath,
			dataDirOverride:    dataDir,
			chromePath:         chrome,
			originOverride:     srv.URL,
			allowLoopbackSmart: true,
		}); err != nil {
			t.Fatalf("hot verify posts.api failed: %v", err)
		}
	})

	t.Run("Archetype5_NoMetricsAndEmptyAccount", func(t *testing.T) {
		for _, empty := range []bool{false, true} {
			name := "with_post"
			if empty {
				name = "empty_account"
			}
			t.Run(name, func(t *testing.T) {
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("Content-Type", "text/html; charset=utf-8")
					switch r.URL.Path {
					case "/":
						fmt.Fprint(w, `<!doctype html><html><body><div data-user="blog_author">Blog Author</div></body></html>`)
					case "/articles":
						if empty {
							fmt.Fprint(w, `<!doctype html><html><body><main><div class="empty-state">No posts yet</div></main></body></html>`)
							return
						}
						fmt.Fprint(w, `<!doctype html><html><body><main><article data-id="art_1"><h2>Essay Without Metrics</h2><time datetime="2026-12-18"></time></article></main></body></html>`)
					}
				}))
				defer srv.Close()

				dataDir := t.TempDir()
				sitesDir := filepath.Join(dataDir, "sites")
				_ = os.MkdirAll(sitesDir, 0700)
				// Ultra-minimal 18-line spec: omits home, allowed_domains, metrics, notice, verify_*, empty_*, docs!
				spec := specpkg.Spec{
					Platform: "mockblog",
					Origin:   "https://mockblog.example.com",
					List:     "/articles",
					Identity: specpkg.IdentitySpec{
						IDSources: []specpkg.ValueSource{{Type: "attr", Selector: "[data-user]", Attr: "data-user"}},
					},
					Posts: specpkg.PostsSpec{
						ItemSelector: "article",
						ID:           []specpkg.ValueSource{{Type: "attr", Attr: "data-id"}},
						Title:        []specpkg.ValueSource{{Type: "text", Selector: "h2"}},
						Published:    []specpkg.ValueSource{{Type: "attr", Selector: "time", Attr: "datetime"}},
					},
				}
				raw, _ := json.MarshalIndent(spec, "", "  ")
				specPath := filepath.Join(sitesDir, "mockblog.json")
				_ = os.WriteFile(specPath, raw, 0600)

				if err := runHotVerifyOpts(hotVerifyOptions{
					Platform:           "mockblog",
					SpecPath:           specPath,
					dataDirOverride:    dataDir,
					chromePath:         chrome,
					originOverride:     srv.URL,
					allowLoopbackSmart: true,
				}); err != nil {
					t.Fatalf("hot verify %s failed: %v", name, err)
				}
			})
		}
	})
}
