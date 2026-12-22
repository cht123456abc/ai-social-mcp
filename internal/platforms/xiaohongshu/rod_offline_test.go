package xiaohongshu

import (
	"context"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/social"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/launcher"
	"github.com/go-rod/rod/lib/proto"
)

func TestRodOffline(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(t.Context(), 180*time.Second)
	defer cancel()
	tmp := t.TempDir()
	d := newRodSession(tmp, os.Getenv("AI_SOCIAL_CHROME"), true)
	l := launcher.New().Context(ctx).Bin(d.Chrome).Headless(true).Leakless(false).UserDataDir(tmp).
		Set("remote-debugging-port", "0").Set("disable-extensions").Set("disable-component-update").Set("host-resolver-rules", "MAP * ~NOTFOUND").Set("proxy-server", "http://127.0.0.1:1").Env("HOME="+tmp, "TMPDIR="+tmp, "PATH=/usr/bin:/bin")
	endpoint, err := l.Launch()
	if err != nil {
		t.Fatal(err)
	}
	doc, err := os.ReadFile("testdata/xhs.html")
	if err != nil {
		t.Fatal(err)
	}
	b := rod.New().ControlURL(endpoint).Context(ctx)
	if err = b.Connect(); err != nil {
		l.Kill()
		t.Fatal(err)
	}
	defer func() {
		if b.Timeout(2*time.Second).Close() != nil {
			l.Kill()
		}
		l.Cleanup()
	}()
	p, err := b.Page(proto.TargetCreateTarget{})
	if err != nil {
		t.Fatal(err)
	}
	// Fulfill the real HTTPS origins before network access. The Chrome launch
	// also disables network access independently of this fixture.
	var mu sync.Mutex
	document := string(doc)
	navigates := 0
	var blocked []string
	router := p.HijackRequests()
	err = router.Add("*", "", func(h *rod.Hijack) {
		mu.Lock()
		defer mu.Unlock()
		u := h.Request.URL()
		if u.Scheme == "https" && u.Host == "www.xiaohongshu.com" && h.Request.Method() == "GET" {
			switch u.Path {
			case "/explore":
				navigates++
				h.Response.SetHeader("Content-Type", "text/html; charset=utf-8", "Cache-Control", "no-store").SetBody(document)
				return
			case "/favicon.ico":
				h.Response.Payload().ResponseCode = 204
				return
			}
		}
		blocked = append(blocked, u.Path)
		h.Response.Fail(proto.NetworkErrorReasonBlockedByClient)
	})
	if err != nil {
		t.Fatal(err)
	}
	go router.Run()
	defer router.Stop()
	navCount := func() int {
		mu.Lock()
		defer mu.Unlock()
		return navigates
	}
	defer func() {
		mu.Lock()
		defer mu.Unlock()
		if len(blocked) != 0 {
			t.Errorf("unexpected fixture requests: %v", blocked)
		}
	}()

	d.Chrome = "/invalid/offline-only"
	d.Page = p
	s := actionService(t, d)
	invoke := func(c social.Command) social.Result {
		t.Helper()
		c.Platform = "xiaohongshu"
		c.Account = fixtureAccount
		c.Confirm = true
		c.Key = c.Op
		r := s.Invoke(ctx, c)
		if r.Code != "" || r.Source != "xhs-rod" || r.Action != c.Op {
			t.Fatalf("%s: %+v", c.Op, r)
		}
		return r
	}
	if r := invoke(social.Command{Op: "check_login_status"}); r.Account != fixtureAccount {
		t.Fatal(r)
	}
	mu.Lock()
	document = `<!doctype html><meta http-equiv="Content-Security-Policy" content="default-src 'none'; img-src data:">
    <div class="login-container"><img class="qrcode-img" src="data:image/png;base64,AA=="></div>`
	mu.Unlock()
	beforeNav := navCount()
	if r := invoke(social.Command{Op: "get_login_qrcode"}); r.Data["image"] == nil {
		t.Fatal(r)
	}
	if got := navCount() - beforeNav; got != 1 {
		t.Fatalf("get_login_qrcode navigated %d times, want 1", got)
	}
}

func TestReadOnlyLogin(t *testing.T) {
	d := newRodSession(t.TempDir(), "/invalid/offline-only", false)
	if d.writes {
		t.Fatal("QR login must retain read-only mode")
	}
	for _, op := range []string{"publish_content", "publish_with_video"} {
		r := d.Prepare(t.Context(), social.Command{Op: op})
		d.Release()
		if r.Code != "permission" || r.Stage != "preflight" || r.Submission != "not_sent" {
			t.Errorf("%s was not blocked before browser startup", op)
		}
	}
}
