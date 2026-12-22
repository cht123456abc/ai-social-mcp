package browser

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"

	"strings"
	"testing"

	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

func TestValidateSmartURL(t *testing.T) {
	domains := []string{"demo.example"}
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
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if r.URL.Path == "/frame" {
			fmt.Fprint(w, "<body>FrameAction</body>")
			return
		}
		fmt.Fprint(w, `<!doctype html><title>Smart Test</title><body>Creator Studio<input type=password value="secret-password"><button onclick="document.title='sent'">Save</button><iframe src="/frame"></iframe></body>`)
	}))
	defer srv.Close()
	s := New(t.TempDir(), "smart-test", os.Getenv("AI_SOCIAL_CHROME"))
	s.AllowLoopbackSmartURL = true
	defer s.Close()
	run := func(action string) social.Result {
		return s.RunBrowser(t.Context(), social.BrowserArgs{Action: action, URL: srv.URL, Text: "FrameAction", WaitMS: 2000})
	}
	if r := run("snapshot"); r.Code != "invalid_input" {
		t.Fatal(r)
	}
	if r := run("open"); r.Code != "" || r.Data["title"] != "Smart Test" || s.Page == s.SmartPage {
		t.Fatal(r)
	}
	if r := run("act"); r.Code != "unsupported" {
		t.Fatal(r)
	}
	if r := run("wait"); r.Data["matched"] != true {
		t.Fatal(r)
	}
	if r := run("snapshot"); r.Data["title"] != "Smart Test" || strings.Contains(fmt.Sprint(r.Data), "secret-password") {
		t.Fatal("invalid snapshot", r.Code)
	}
	if r := run("screenshot"); r.Data["image"] == nil {
		t.Fatal(r.Code)
	}
	if r := run("close"); r.Data["closed"] != true || s.SmartPage != nil {
		t.Fatal(r)
	}
}
