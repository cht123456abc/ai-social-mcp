package browser

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

func TestValidateLoopbackCDP(t *testing.T) {
	for _, ok := range []string{
		"",
		"http://127.0.0.1:9222",
		"http://localhost:9222",
		"http://[::1]:9222",
		"ws://127.0.0.1:9222/devtools/browser/abc",
		"ws://localhost:9222/devtools/browser/abc",
	} {
		if err := ValidateLoopbackCDP(ok); err != nil {
			t.Fatalf("expected valid loopback CDP %q, got %v", ok, err)
		}
	}
	for _, bad := range []string{
		"https://127.0.0.1:9222",
		"wss://127.0.0.1:9222/devtools/browser/abc",
		"http://0.0.0.0:9222",
		"http://192.168.1.10:9222",
		"http://example.com:9222",
		"http://127.0.0.1",
		"http://127.0.0.1:0",
		"http://127.0.0.1:70000",
		"http://user:pass@127.0.0.1:9222",
		"not-a-url",
	} {
		if err := ValidateLoopbackCDP(bad); err == nil {
			t.Fatalf("expected error for invalid CDP URL %q", bad)
		}
	}
}

func TestSessionEnvironment(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte("<!doctype html><html><body>ok</body></html>"))
	}))
	defer srv.Close()

	s := New(t.TempDir(), "test-profile", os.Getenv("AI_SOCIAL_CHROME"))
	defer s.Close()
	if err := s.Start(); err != nil {
		t.Fatalf("Start failed: %v", err)
	}
	if err := s.Page.Navigate(srv.URL); err != nil {
		t.Fatalf("Navigate failed: %v", err)
	}
	if err := s.Page.WaitLoad(); err != nil {
		t.Fatalf("WaitLoad failed: %v", err)
	}

	var env struct {
		Webdriver bool   `json:"webdriver"`
		UA        string `json:"ua"`
		Lang      string `json:"lang"`
		Width     int    `json:"width"`
	}
	r, err := s.Page.Eval(`() => ({
		webdriver: !!navigator.webdriver,
		ua: navigator.userAgent,
		lang: navigator.language,
		width: window.innerWidth
	})`)
	if err != nil {
		t.Fatalf("Eval failed: %v", err)
	}
	if err := r.Value.Unmarshal(&env); err != nil {
		t.Fatalf("Unmarshal failed: %v", err)
	}
	if env.Webdriver {
		t.Fatalf("expected navigator.webdriver to be false")
	}
	if strings.Contains(env.UA, "HeadlessChrome") {
		t.Fatalf("expected non-headless UA, got %q", env.UA)
	}
	if !strings.HasPrefix(env.Lang, "zh") {
		t.Fatalf("expected zh locale, got %q", env.Lang)
	}
	if env.Width < 1200 {
		t.Fatalf("expected desktop viewport width >= 1200, got %d", env.Width)
	}
}

func TestCDPHandoffAndExternalAttach(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte("<!doctype html><html><body>cdp-ok</body></html>"))
	}))
	defer srv.Close()

	host := New(t.TempDir(), "cdp-host", os.Getenv("AI_SOCIAL_CHROME"))
	defer host.Close()

	host.Acquire(DefaultCDPLease)
	info, err := host.StartCDP(false, DefaultCDPLease)
	host.Release()
	if err != nil {
		t.Fatalf("StartCDP failed: %v", err)
	}
	if !strings.HasPrefix(info.CDPURL, "http://127.0.0.1:") || !strings.HasPrefix(info.WSURL, "ws://127.0.0.1:") {
		t.Fatalf("unexpected CDP endpoints: %+v", info)
	}
	if info.Headed || info.External || info.LeaseSeconds != int(DefaultCDPLease.Seconds()) {
		t.Fatalf("unexpected CDP metadata: %+v", info)
	}

	// Verify repeat StartCDP in the same mode reuses the live browser without restarting.
	host.Acquire(DefaultCDPLease)
	again, err := host.StartCDP(false, DefaultCDPLease)
	host.Release()
	if err != nil || again.WSURL != info.WSURL {
		t.Fatalf("expected live browser reuse, got %+v err=%v", again, err)
	}

	// Verify an external HTTP client can inspect the local CDP endpoint.
	resp, err := (&http.Client{Timeout: 3 * time.Second}).Get(info.CDPURL + "/json/version")
	if err != nil {
		t.Fatalf("GET /json/version failed: %v", err)
	}
	var ver map[string]any
	err = json.NewDecoder(resp.Body).Decode(&ver)
	resp.Body.Close()
	if err != nil || ver["webSocketDebuggerUrl"] == nil {
		t.Fatalf("unexpected /json/version payload: %v %+v", err, ver)
	}

	// Attach a second Session as an external CDP consumer, run a page action, and detach
	// without terminating the host Chrome process.
	guest := New(t.TempDir(), "cdp-guest", "/not-a-browser")
	guest.SetExternalCDP(info.CDPURL)
	guest.Acquire(time.Minute)
	if err := guest.Start(); err != nil {
		guest.Release()
		t.Fatalf("external attach Start failed: %v", err)
	}
	if err := guest.Page.Navigate(srv.URL); err != nil {
		guest.Release()
		t.Fatalf("external Navigate failed: %v", err)
	}
	if err := guest.Page.WaitLoad(); err != nil {
		guest.Release()
		t.Fatalf("external WaitLoad failed: %v", err)
	}
	v, err := guest.Page.Eval(`() => document.body.innerText`)
	if err != nil || strings.TrimSpace(v.Value.Str()) != "cdp-ok" {
		guest.Release()
		t.Fatalf("unexpected external page text: %v %q", err, v.Value.Str())
	}
	guest.Release()
	guest.Close()

	// Host Chrome must still be alive, and must self-heal if its original tab was closed.
	host.Acquire(time.Minute)
	if err := host.Page.Close(); err != nil {
		host.Release()
		t.Fatalf("close host page failed: %v", err)
	}
	if err := host.Start(); err != nil {
		host.Release()
		t.Fatalf("host self-heal Start failed: %v", err)
	}
	if err := host.Page.Navigate(srv.URL); err != nil {
		host.Release()
		t.Fatalf("host post-heal Navigate failed: %v", err)
	}
	if err := host.Page.WaitLoad(); err != nil {
		host.Release()
		t.Fatalf("host post-heal WaitLoad failed: %v", err)
	}
	host.Release()
}

func TestProfileSessionLifecycle(t *testing.T) {
	d := NewProfile("bilibili", t.TempDir(), os.Getenv("AI_SOCIAL_CHROME"))
	defer d.Close()

	// Prepare (inspect) must not launch Chrome.
	r := d.Prepare(t.Context(), social.Command{Op: social.Inspect})
	d.Release()
	if r.Code != "" || r.Data["mode"] != "browser_only" || d.Browser != nil {
		t.Fatalf("expected lazy inspect without Chrome, got %+v browser=%v", r, d.Browser)
	}

	// OpenCDP launches an isolated Chrome profile on loopback.
	cdp := d.OpenCDP(t.Context(), false)
	if cdp.Code != "" {
		t.Fatalf("OpenCDP failed: %+v", cdp)
	}
	cdpURL, _ := cdp.Data["cdp_url"].(string)
	if !strings.HasPrefix(cdpURL, "http://127.0.0.1:") {
		t.Fatalf("unexpected cdp_url: %+v", cdp.Data)
	}
	d.Close()
	if d.Browser != nil {
		t.Fatal("expected Browser nil after Close")
	}
}

func TestResolveChromeCrossPlatform(t *testing.T) {
	noEnv := func(string) string { return "" }
	noLook := func(string) (string, error) { return "", os.ErrNotExist }

	// macOS prefers /Applications Chrome or ~/Applications Chrome.
	macUserChrome := "/Users/alice/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"
	gotMac := resolveChrome(
		"darwin",
		func(k string) string {
			if k == "HOME" {
				return "/Users/alice"
			}
			return ""
		},
		func(p string) bool { return p == macUserChrome },
		noLook,
	)
	if gotMac != macUserChrome {
		t.Fatalf("darwin user chrome: got %q want %q", gotMac, macUserChrome)
	}

	// Linux resolves via PATH first, then falls back to known paths.
	gotLinuxPath := resolveChrome(
		"linux",
		noEnv,
		func(string) bool { return false },
		func(bin string) (string, error) {
			if bin == "chromium" {
				return "/usr/local/bin/chromium", nil
			}
			return "", os.ErrNotExist
		},
	)
	if gotLinuxPath != "/usr/local/bin/chromium" {
		t.Fatalf("linux PATH chrome: got %q", gotLinuxPath)
	}
	gotLinuxFallback := resolveChrome(
		"linux",
		noEnv,
		func(p string) bool { return p == "/snap/bin/chromium" },
		noLook,
	)
	if gotLinuxFallback != "/snap/bin/chromium" {
		t.Fatalf("linux fallback chrome: got %q", gotLinuxFallback)
	}

	// Windows resolves from LOCALAPPDATA / PROGRAMFILES.
	gotWin := resolveChrome(
		"windows",
		func(k string) string {
			if k == "LOCALAPPDATA" {
				return `C:\Users\bob\AppData\Local`
			}
			return ""
		},
		func(p string) bool { return strings.Contains(p, "AppData") && strings.HasSuffix(p, "chrome.exe") },
		noLook,
	)
	if !strings.Contains(gotWin, "AppData") || !strings.HasSuffix(gotWin, "chrome.exe") {
		t.Fatalf("windows chrome: got %q", gotWin)
	}

	// SetProfile isolates ProfileSession profile directory and reports profile metadata.
	d := NewProfile("weibo", t.TempDir(), "/not-a-browser")
	d.SetProfile("work")
	if d.Profile != "weibo-profile-work" {
		t.Fatalf("unexpected profile dir: %q", d.Profile)
	}
	ins := d.Prepare(t.Context(), social.Command{Op: social.Inspect})
	d.Release()
	if ins.Data["profile"] != "work" {
		t.Fatalf("expected profile=work in inspect data, got %+v", ins.Data)
	}

	// isolatedEnv keeps TMPDIR short even for deeply nested profile paths so Linux
	// Chromium SingletonSocket never exceeds the 108-byte sun_path limit.
	deepProfile := "/tmp/TestWeChatChannelsTranscodingAndVerify1234567890/001/wechat_channels-profile"
	for _, entry := range isolatedEnv(deepProfile) {
		if strings.HasPrefix(entry, "TMPDIR=") {
			val := strings.TrimPrefix(entry, "TMPDIR=")
			if len(val) > 40 || val == deepProfile {
				t.Fatalf("TMPDIR too long for Unix SingletonSocket: %q", val)
			}
		}
	}
}
