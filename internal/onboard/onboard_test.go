package onboard

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/browser"
	specpkg "github.com/cht123456abc/ai-social-mcp/sites"
)

func TestCaptureJSShadowDOMAndRepeatingCards(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		switch r.URL.Path {
		case "/":
			fmt.Fprint(w, `<!doctype html><html><body>
<shreddit-app user-logged-in="true" logged-in-username="SecretUser_99">
  <a id="notifications-inbox-button" href="/notifications" aria-label="3 unread notifications">Inbox</a>
  <dynamic-badge data-id="notification-count-element" initial-count="3"></dynamic-badge>
  <a href="/user/SecretUser_99/submitted/">My Posts</a>
</shreddit-app>
<div class="grecaptcha-badge" style="width:256px;height:60px"></div>
<script>
const b = document.querySelector('dynamic-badge');
const sr = b.attachShadow({mode: 'open'});
sr.innerHTML = '<span>3</span>';
b.count = 3;
</script>
</body></html>`)
		case "/user/SecretUser_99/submitted/":
			fmt.Fprint(w, `<!doctype html><html><body>
<main id="main-content">
  <custom-feed-card id="post_98765" post-title="My Secret Post Title" score="42" style="display:block;height:80px">
    <a href="/user/SecretUser_99/comments/abc123/secret/">Link</a>
    <time datetime="2026-12-18T12:00:00Z"></time>
  </custom-feed-card>
  <custom-feed-card id="post_98766" post-title="Second Post" score="10" style="display:block;height:80px">
    <a href="/user/SecretUser_99/comments/def456/second/">Link</a>
  </custom-feed-card>
</main>
</body></html>`)
		}
	}))
	defer srv.Close()

	pool, err := browser.StartTestPool(os.Getenv("AI_SOCIAL_CHROME"))
	if err != nil {
		t.Fatalf("start pool: %v", err)
	}
	defer pool.Close()

	sess := browser.New(t.TempDir(), "cap-test", os.Getenv("AI_SOCIAL_CHROME"))
	pool.Attach(sess)
	if err := sess.Start(); err != nil {
		t.Fatalf("start session: %v", err)
	}
	defer sess.Close()

	if err := sess.Page.Timeout(10 * time.Second).Navigate(srv.URL + "/"); err != nil {
		t.Fatal(err)
	}
	home, err := evalCapturePhase(sess.Page, "home", srv.URL, "/", "")
	if err != nil {
		t.Fatalf("home capture: %v", err)
	}
	// Strip raw_url just like runCapture does before serializing
	if links, ok := home["profile_links"].([]any); ok {
		for _, it := range links {
			if m, ok := it.(map[string]any); ok {
				delete(m, "raw_url")
			}
		}
	}
	homeJSON, _ := json.Marshal(home)
	if strings.Contains(string(homeJSON), "SecretUser_99") {
		t.Fatalf("PII leaked in home capture: %s", homeJSON)
	}
	if !strings.Contains(string(homeJSON), `"has_shadow":true`) || !strings.Contains(string(homeJSON), `"count_prop":3`) {
		t.Fatalf("expected shadow badge details in home capture: %s", homeJSON)
	}
	if strings.Contains(string(homeJSON), "grecaptcha-badge") {
		t.Fatalf("expected grecaptcha-badge to be filtered out: %s", homeJSON)
	}

	if err := sess.Page.Timeout(10 * time.Second).Navigate(srv.URL + "/user/SecretUser_99/submitted/"); err != nil {
		t.Fatal(err)
	}
	lst, err := evalCapturePhase(sess.Page, "list", srv.URL, "/", "")
	if err != nil {
		t.Fatalf("list capture: %v", err)
	}
	lstJSON, _ := json.Marshal(lst)
	if strings.Contains(string(lstJSON), "SecretUser_99") || strings.Contains(string(lstJSON), "My Secret Post Title") {
		t.Fatalf("PII leaked in list capture: %s", lstJSON)
	}
	if !strings.Contains(string(lstJSON), `"matched_selector":"custom-feed-card"`) {
		t.Fatalf("expected generic repeating custom-element card detection: %s", lstJSON)
	}

	draft := SynthesizeDraftSpec("demo", "https://www.demo.example/", "https://www.demo.example/login/", captureReport{
		Platform: "demo",
		Home:     home,
		List:     lst,
	})
	if err := specpkg.Validate(draft); err != nil {
		t.Fatalf("synthesized draft invalid: %v", err)
	}
	if draft.Posts.ItemSelector != "custom-feed-card" {
		t.Fatalf("expected draft item_selector custom-feed-card, got %q", draft.Posts.ItemSelector)
	}
}

func TestBumpMinorVersion(t *testing.T) {
	t.Parallel()
	if got := bumpMinorVersion("1.8.0"); got != "1.9.0" {
		t.Fatalf("got %q want 1.9.0", got)
	}
	if got := bumpMinorVersion("2.0.3"); got != "2.1.0" {
		t.Fatalf("got %q want 2.1.0", got)
	}
}

func TestComputeCaptureNextAction(t *testing.T) {
	t.Parallel()
	unauth := computeCaptureNextAction(false, captureReport{Platform: "demo"})
	if !strings.HasPrefix(unauth, "reopen_capture_wait_login:") {
		t.Fatalf("unexpected unauth next_action: %q", unauth)
	}
	pass := computeCaptureNextAction(true, captureReport{
		Platform:  "demo",
		DraftSpec: "/tmp/demo.draft.json",
		FinalSpec: "/tmp/demo.json",
		DraftDryRun: &draftDryRunReport{
			Valid: true, IdentityState: "ok", HasID: true, PostsOK: true, PostsCount: 1,
			SamplePost: &draftSamplePost{HasID: true, TitleLen: 12},
		},
	})
	if !strings.HasPrefix(pass, "cp_and_verify:") {
		t.Fatalf("unexpected pass next_action: %q", pass)
	}
	refine := computeCaptureNextAction(true, captureReport{
		Platform:  "demo",
		FinalSpec: "/tmp/demo.json",
		DraftDryRun: &draftDryRunReport{
			Valid: true, IdentityState: "", HasID: false, PostsOK: false,
		},
	})
	if !strings.HasPrefix(refine, "write_minimal_spec_then_verify:") {
		t.Fatalf("unexpected refine next_action: %q", refine)
	}
}
