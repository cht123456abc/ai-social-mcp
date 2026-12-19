package browser

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-rod/rod"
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

func TestConnectBrowser(t *testing.T) {
	var visits atomic.Int32
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			visits.Add(1)
		}
		fmt.Fprint(w, "<body>Site</body>")
	}))
	defer site.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
	defer cancel()
	d := NewCDPDriver("example", t.TempDir(), os.Getenv("AI_SOCIAL_CHROME"))
	home := site.URL + "/"
	confirm := func(ctx context.Context, site, panel *rod.Page) string {
		if err := site.WaitLoad(); err != nil {
			t.Fatal(err)
		}
		button, err := panel.Element("#done")
		if err != nil {
			t.Fatal(err)
		}
		if err := button.Click("left", 1); err != nil {
			t.Fatal(err)
		}
		return waitForCompletion(ctx, site, panel)
	}
	r := d.connect(ctx, home, false, false, confirm)
	if r.Data["connected"] != true || r.Data["login"] != nil || d.Browser != nil || visits.Load() != 1 {
		t.Fatal(r, visits.Load())
	}
	// Re-login must open the guide even when a saved profile exists.
	r = d.connect(ctx, home, false, false, confirm)
	if r.Data["connected"] != true || r.Data["reused"] != nil || visits.Load() != 2 || d.Browser != nil {
		t.Fatal(r, visits.Load())
	}
	d.Chrome = "missing-chrome"
	r = d.connect(ctx, home, false, true, nil)
	if r.Data["reused"] != true || r.Data["connected"] != true || r.Data["wait_ms"] != int64(0) || visits.Load() != 2 {
		t.Fatal(r)
	}
	d = NewCDPDriver("example", t.TempDir(), os.Getenv("AI_SOCIAL_CHROME"))
	r = d.connect(ctx, home, false, true, func(ctx context.Context, site, panel *rod.Page) string {
		button, err := panel.Element("#cancel")
		if err != nil {
			t.Fatal(err)
		}
		if err := button.Click("left", 1); err != nil {
			t.Fatal(err)
		}
		return waitForCompletion(ctx, site, panel)
	})
	if r.Code != "cancelled" || r.Data["connected"] != nil || d.Browser != nil {
		t.Fatal(r)
	}
}
