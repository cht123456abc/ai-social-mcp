package creator_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/browser"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/launcher"
	"github.com/go-rod/rod/lib/proto"
)

// Fulfill the real registered origins from memory, with no DNS or network fallback.
func TestInspectCreatorAccount(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	chrome := browser.New(tmp, "offline", os.Getenv("AI_SOCIAL_CHROME")).Chrome
	l := launcher.New().Context(ctx).Bin(chrome).Headless(true).Leakless(false).UserDataDir(tmp).
		Set("remote-debugging-port", "0").Set("disable-extensions").Set("disable-component-update").
		Set("host-resolver-rules", "MAP * ~NOTFOUND").Set("proxy-server", "http://127.0.0.1:1").
		Env("HOME="+tmp, "TMPDIR="+tmp, "PATH=/usr/bin:/bin")
	url, err := l.Launch()
	if err != nil {
		t.Fatal(err)
	}
	b := rod.New().ControlURL(url).Context(ctx)
	if err := b.Connect(); err != nil {
		l.Kill()
		t.Fatal(err)
	}
	defer func() {
		if b.Timeout(2*time.Second).Close() != nil {
			l.Kill()
		}
		l.Cleanup()
	}()

	for _, tc := range []struct{ platform, handle, doc, guest, conflict string }{
		{"douyin", "owner", `<header>抖音号：owner</header><div class="name-test">Test</div>`, "扫码登录", `<aside>抖音号：other</aside>`},
		{"wechat_channels", "owner", `<div class="finder-card finder-info"><h2 class="finder-nickname">Test</h2>视频号ID：owner</div>`, "扫码登录", `<header>视频号ID：other</header>`},
	} {
		t.Run(tc.platform, func(t *testing.T) {
			p := platforms[tc.platform]
			root := t.TempDir()
			slot := p.Name + ":work"
			opened := p.Open(root, "/invalid/offline-only", true)
			d := testSession(opened)
			d.SetProfile("work")
			s, err := social.New(filepath.Join(root, "db"), map[string]social.Session{slot: opened})
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			if err := s.Install([]social.Platform{p}); err != nil {
				t.Fatal(err)
			}
			for _, op := range []string{social.Inspect, "release_session", "browser_open", "get_my_profile", "publish_with_video"} {
				if social.LegacyOperations(opened)[op] != nil {
					t.Fatalf("unexpected legacy callback %s", op)
				}
			}
			if _, publisher := opened.(social.Publisher); !publisher {
				t.Fatal("missing publisher")
			}
			owner := p.Name + "_" + social.Digest(tc.handle)[:24]
			page, err := b.Page(proto.TargetCreateTarget{})
			if err != nil {
				t.Fatal(err)
			}
			defer page.Close()
			d.Page = page
			var mode atomic.Int32
			router := page.HijackRequests()
			if err := router.Add("*", "", func(h *rod.Hijack) {
				u := h.Request.URL()
				state := mode.Load()
				h.Response.SetHeader("Cache-Control", "no-store")
				if u.String() != d.Origin+d.Home {
					h.Response.Fail(proto.NetworkErrorReasonBlockedByClient)
					return
				}
				doc := tc.doc
				switch state {
				case 1:
					doc = strings.ReplaceAll(doc, tc.handle, tc.handle[:len(tc.handle)-1]+"X")
				case 2:
					doc = tc.guest
				case 3:
					doc += tc.conflict
				}
				h.Response.SetHeader("Content-Type", "text/html; charset=utf-8").SetBody("<!doctype html><body>" + doc)
			}); err != nil {
				t.Fatal(err)
			}
			go router.Run()
			defer router.Stop()
			got := s.InspectAccount(ctx, slot)
			if got.Code != "" || got.Account != owner || got.Data["handle"] != tc.handle ||
				got.Data["nickname"] != "Test" || got.Data["profile"] != "work" ||
				got.Data["writes_enabled"] != true || len(got.Capabilities) != 1 || got.Capabilities[0] != "post.publish" {
				t.Fatal(got)
			}
			mode.Store(1)
			got = s.InspectAccount(ctx, slot)
			if got.Code != "" || got.Account == "" || got.Account == owner {
				t.Fatal("changed account", got)
			}
			mode.Store(2)
			got = s.InspectAccount(ctx, slot)
			if got.Account != "" || len(got.Capabilities) != 0 || got.Data["logged_in"] != false {
				t.Fatal("guest account", got)
			}
			mode.Store(3)
			got = s.InspectAccount(ctx, slot)
			if got.Code != "account_mismatch" || got.Account != "" || len(got.Capabilities) != 0 {
				t.Fatal("ambiguous account", got)
			}
		})
	}
}
