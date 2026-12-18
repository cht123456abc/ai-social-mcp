package sites_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/browser"
	"github.com/cht123456abc/ai-social-mcp/internal/creator"
	sitespkg "github.com/cht123456abc/ai-social-mcp/internal/sites"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
	specpkg "github.com/cht123456abc/ai-social-mcp/sites"
)

var sharedPool *browser.TestPool

func TestMain(m *testing.M) {
	pool, err := browser.StartTestPool(os.Getenv("AI_SOCIAL_CHROME"))
	if err == nil {
		sharedPool = pool
	}
	code := m.Run()
	if sharedPool != nil {
		sharedPool.Close()
	}
	os.Exit(code)
}

func TestBuiltinSpecsValidAndCompile(t *testing.T) {
	t.Parallel()
	specs := specpkg.BuiltinSpecs()
	if len(specs) < 4 {
		t.Fatalf("expected at least 4 declarative built-in specs, got %d", len(specs))
	}
	for _, s := range specs {
		if err := specpkg.Validate(s); err != nil {
			t.Fatalf("spec %s failed validate: %v", s.Platform, err)
		}
		site, err := sitespkg.Compile(s)
		if err != nil {
			t.Fatalf("spec %s failed compile: %v", s.Platform, err)
		}
		if site.Platform != s.Platform || site.Identity == "" || site.Read == "" {
			t.Fatalf("compiled site %s incomplete: %+v", s.Platform, site)
		}
	}
}

func TestLocalSiteSecurityGuards(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	// 1. Reject unknown fields (prevents smuggling arbitrary JS fields)
	badJSON := `{"platform":"demo","origin":"https://demo.example.com","home":"/","list":"/posts","allowed_domains":["demo.example.com"],"evil_js":"alert(1)","identity":{"id_sources":[{"type":"url_regex","regex":"(.*)"}]},"posts":{"item_selector":"article","id":[{"type":"attr","attr":"id"}],"title":[{"type":"text","selector":"h2"}]}}`
	badPath := filepath.Join(dir, "demo.json")
	if err := os.WriteFile(badPath, []byte(badJSON), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := sitespkg.LoadLocalFile(badPath, social.IsBuiltinPlatform); err == nil {
		t.Fatal("expected unknown field to be rejected")
	}

	// 2. Reject overriding built-in platform
	collide := specpkg.Spec{
		Platform:       "reddit",
		Origin:         "https://evil.example.com",
		Home:           "/",
		List:           "/posts",
		AllowedDomains: []string{"evil.example.com"},
		Identity:       specpkg.IdentitySpec{IDSources: []specpkg.ValueSource{{Type: "url_regex", Regex: "(.*)"}}},
		Posts:          specpkg.PostsSpec{ItemSelector: "article", ID: []specpkg.ValueSource{{Type: "attr", Attr: "id"}}, Title: []specpkg.ValueSource{{Type: "text", Selector: "h2"}}},
	}
	raw, _ := json.Marshal(collide)
	colPath := filepath.Join(dir, "reddit.json")
	if err := os.WriteFile(colPath, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := sitespkg.LoadLocalFile(colPath, social.IsBuiltinPlatform); err == nil {
		t.Fatal("expected built-in override to be rejected")
	}

	// 3. Reject non-HTTPS origin
	httpSpec := collide
	httpSpec.Platform = "demohttp"
	httpSpec.Origin = "http://demo.example.com"
	raw, _ = json.Marshal(httpSpec)
	httpPath := filepath.Join(dir, "demohttp.json")
	if err := os.WriteFile(httpPath, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := sitespkg.LoadLocalFile(httpPath, social.IsBuiltinPlatform); err == nil {
		t.Fatal("expected http origin to be rejected")
	}
}

func TestHotLoadDeclarativeSiteWithoutRestart(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		switch r.URL.Path {
		case "/":
			fmt.Fprint(w, `<!doctype html><html><body>
<header data-user="hot_user_42"><span class="nick">Hot User</span></header>
<a class="inbox" aria-label="2 unread"></a>
</body></html>`)
		case "/u/hot_user_42/posts":
			fmt.Fprint(w, `<!doctype html><html><body>
<main>
  <article class="post-card" data-id="p100">
    <h2>Hot Solidified Post</h2>
    <time datetime="2026-12-18T10:00:00Z"></time>
    <span class="likes">99</span>
  </article>
</main>
</body></html>`)
		}
	}))
	defer srv.Close()

	root := t.TempDir()
	sitesDir := filepath.Join(root, "sites")
	if err := os.MkdirAll(sitesDir, 0700); err != nil {
		t.Fatal(err)
	}

	s, err := social.New(filepath.Join(root, "tasks.sqlite"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	// Dynamic hot-loader that compiles any new <root>/sites/<slug>.json on the fly
	s.SetDynamicLoader(func(platform string, current social.Driver) (social.Driver, bool) {
		specPath := filepath.Join(sitesDir, platform+".json")
		ls, err := sitespkg.LoadLocalFile(specPath, social.IsBuiltinPlatform)
		if err != nil {
			return nil, false
		}
		site, err := sitespkg.Compile(ls.Spec)
		if err != nil {
			return nil, false
		}
		site.Origin = srv.URL
		site.LoginOrigin = srv.URL
		d := creator.New(site, root, os.Getenv("AI_SOCIAL_CHROME"), false)
		sharedPool.Attach(d.Session)
		social.RegisterLocalPlatform(sitespkg.MetaFromSpec(ls.Spec))
		return d, true
	})

	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()

	// Before spec exists -> invalid_input/offline
	before := s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: "hotdemo"}, Op: social.Inspect})
	if before.Code == "" {
		t.Fatalf("expected error before hot site exists, got %+v", before)
	}

	// Drop a single declarative JSON file while Service is already running!
	spec := specpkg.Spec{
		Platform:       "hotdemo",
		DisplayName:    "HotDemo",
		Origin:         "https://hotdemo.example.com",
		Home:           "/",
		List:           "/u/{handle}/posts",
		AllowedDomains: []string{"hotdemo.example.com"},
		Identity: specpkg.IdentitySpec{
			IDSources:       []specpkg.ValueSource{{Type: "attr", Selector: "header", Attr: "data-user"}},
			NicknameSources: []specpkg.ValueSource{{Type: "text", Selector: "header .nick"}},
		},
		Notice: &specpkg.NoticeSpec{
			ContainerSelector: "a.inbox",
			CheckAria:         true,
		},
		Posts: specpkg.PostsSpec{
			ContainerSelector: "main",
			ItemSelector:      "article.post-card",
			ID:                []specpkg.ValueSource{{Type: "attr", Attr: "data-id"}},
			Title:             []specpkg.ValueSource{{Type: "text", Selector: "h2"}},
			Published:         []specpkg.ValueSource{{Type: "attr", Selector: "time", Attr: "datetime"}},
			Metrics:           []specpkg.MetricSpec{{Name: "likes", Selector: ".likes"}},
		},
	}
	raw, _ := json.MarshalIndent(spec, "", "  ")
	if err := os.WriteFile(filepath.Join(sitesDir, "hotdemo.json"), raw, 0600); err != nil {
		t.Fatal(err)
	}

	// Next call immediately hot-loads the site without restarting Service!
	ins := s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: "hotdemo"}, Op: social.Inspect})
	if ins.Code != "" || ins.Account == "" || ins.Data["handle"] != "hot_user_42" || ins.Data["nickname"] != "Hot User" || ins.Data["writes_enabled"] != false {
		t.Fatalf("unexpected hot-loaded inspect: %+v", ins)
	}
	lst := s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: "hotdemo", Account: ins.Account}, Op: "list_feeds"})
	if lst.Code != "" || len(lst.Items) != 1 || lst.Items[0].ID != "p100" || lst.Items[0].Title != "Hot Solidified Post" {
		t.Fatalf("unexpected hot-loaded list: %+v", lst)
	}
	stats := s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: "hotdemo", Account: ins.Account}, Op: "get_note_stats", Feed: "p100"})
	metrics, _ := stats.Data["metrics"].(map[string]string)
	if stats.Code != "" || metrics["likes"] != "99" {
		t.Fatalf("unexpected hot-loaded stats: %+v", stats)
	}
	unread := s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: "hotdemo", Account: ins.Account}, Op: "get_unread_count"})
	if unread.Code != "" || unread.Data["has_indicator"] != true {
		t.Fatalf("unexpected hot-loaded unread: %+v", unread)
	}
	// Domain allowlist automatically active for hot-loaded site!
	if err := browser.ValidateSmartURL("hotdemo", "https://hotdemo.example.com/feed", false); err != nil {
		t.Fatalf("expected hotdemo official domain allowed: %v", err)
	}
	if err := browser.ValidateSmartURL("hotdemo", "https://evil.example.com/", false); err == nil {
		t.Fatal("expected hotdemo to block non-allowlisted domain")
	}
}

func TestSiteGenRenderAndReplace(t *testing.T) {
	t.Parallel()
	specs := specpkg.BuiltinSpecs()
	table := sitespkg.RenderZHPlatformTable(specs)
	for _, want := range []string{"小红书", "B站", "X", "YouTube", "Reddit", "新平台（热固化 / 探索态）"} {
		if !strings.Contains(table, want) {
			t.Fatalf("table missing %q:\n%s", want, table)
		}
	}
	doc := sitespkg.RenderSiteDoc(specs[len(specs)-1])
	if !strings.Contains(doc, "## 能力范围") || !strings.Contains(doc, "默认严格只读") {
		t.Fatalf("unexpected doc:\n%s", doc)
	}
	replaced, ok := sitespkg.ReplaceBetweenMarkers("A <!-- S -->old<!-- E --> B", "<!-- S -->", "<!-- E -->", "new")
	if !ok || replaced != "A <!-- S -->new<!-- E --> B" {
		t.Fatalf("unexpected inline replace: ok=%v got=%q", ok, replaced)
	}
}

func TestMinimalSpecDefaultsAndNoMetricsGating(t *testing.T) {
	t.Parallel()
	minimal := specpkg.Spec{
		Platform: "tinydemo",
		Origin:   "https://www.tinydemo.example",
		List:     "/posts",
		Identity: specpkg.IdentitySpec{
			IDSources: []specpkg.ValueSource{{Type: "attr", Selector: "header", Attr: "data-user"}},
		},
		Posts: specpkg.PostsSpec{
			ItemSelector: "article",
			ID:           []specpkg.ValueSource{{Type: "attr", Attr: "data-id"}},
			Title:        []specpkg.ValueSource{{Type: "text", Selector: "h2"}},
		},
	}
	if err := specpkg.Validate(minimal); err != nil {
		t.Fatalf("minimal spec should pass Validate via WithDefaults: %v", err)
	}
	eff := minimal.WithDefaults()
	if eff.Home != "/" || len(eff.AllowedDomains) != 1 || eff.AllowedDomains[0] != "tinydemo.example" {
		t.Fatalf("unexpected defaults: home=%q domains=%v", eff.Home, eff.AllowedDomains)
	}
	if eff.Identity.VerifyIframeSelector == "" || len(eff.Identity.VerifyPaths) == 0 || !strings.Contains(eff.Identity.VerifyPaths[0], "recover") {
		t.Fatalf("expected universal recover/captcha verify defaults: %+v", eff.Identity)
	}
	site, err := sitespkg.Compile(minimal)
	if err != nil {
		t.Fatalf("compile minimal: %v", err)
	}
	if !site.NoMetrics {
		t.Fatal("expected NoMetrics=true when spec declares no metrics")
	}
	meta := sitespkg.MetaFromSpec(minimal)
	if meta.VerifyHome != "https://www.tinydemo.example/" || len(meta.AllowedDomains) != 1 {
		t.Fatalf("MetaFromSpec did not apply defaults: %+v", meta)
	}
}
