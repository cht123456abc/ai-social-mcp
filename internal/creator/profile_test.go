package creator_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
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
func TestAccountProfile(t *testing.T) {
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
		{"bilibili", "123456", "<header>Home</header>", "扫码登录", ""},
		{"x", "owner", `<script>document.cookie="twid=u%3D123"</script><a data-testid="AppTabBar_Profile_Link" href="/owner">Me</a><button data-testid="SideNav_AccountSwitcher_Button">Test<br>@owner</button>`, "Sign in to X", `<a data-testid="AppTabBar_Profile_Link" href="/other">Me</a>`},
		{"youtube", "UCabcdefghijklmnopqrstuv", `<script>history.replaceState({}, "", "/channel/UCabcdefghijklmnopqrstuv")</script><ytcp-navigation-drawer><div id="entity-name">Test</div><a href="/channel/UCabcdefghijklmnopqrstuv/videos/upload">Content</a></ytcp-navigation-drawer>`, `<a href="https://accounts.google.com/ServiceLogin">Login</a>`, `<ytcp-navigation-drawer><a href="/channel/UCabcdefghijklmnopqrstuX/videos/upload">Content</a></ytcp-navigation-drawer>`},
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
			_, publishes := sites[tc.platform]
			_, publisher := opened.(social.Publisher)
			if publisher != publishes {
				t.Fatalf("publisher=%t", publisher)
			}
			owner := p.Name + "_" + social.Digest(tc.handle)[:24]
			scope := social.Scope{Platform: slot, Action: "account.profile"}
			if r := s.Run(ctx, social.RunArgs{Scope: scope, Args: map[string]any{"tab": "note"}}); r.Code != "invalid_input" {
				t.Fatal(r)
			}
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
				if p.Name == "bilibili" && u.String() == "https://api.bilibili.com/x/web-interface/nav" {
					mid := 123456
					if state == 1 {
						mid++
					}
					h.Response.SetHeader("Access-Control-Allow-Origin", d.Origin, "Access-Control-Allow-Credentials", "true", "Content-Type", "application/json").
						SetBody(fmt.Sprintf(`{"code":0,"data":{"isLogin":true,"mid":%d,"uname":"Test"}}`, mid))
					return
				}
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
			r := s.Run(ctx, social.RunArgs{Scope: scope})
			if r.Code != "" || r.Account != owner || r.Data["handle"] != tc.handle || r.Data["nickname"] != "Test" {
				t.Fatal(r)
			}
			if got := s.InspectAccount(ctx, slot); got.Account != owner || !slices.Contains(got.Capabilities, "account.profile") || slices.Contains(got.Capabilities, "post.publish") != publishes {
				t.Fatal(got)
			}
			scope.Account = owner
			old := social.Command{Op: "get_my_profile", Scope: scope}
			legacy := s.Invoke(ctx, old)
			if legacy.Code != "" || legacy.Account != owner || legacy.Action != old.Op || legacy.Data["logged_in"] != true || legacy.Data["profile"] != "work" || legacy.Data["writes_enabled"] != publishes || legacy.Data["handle"] != tc.handle || legacy.Data["nickname"] != "Test" || !slices.Contains(legacy.Capabilities, "get_my_profile") {
				t.Fatal(legacy)
			}
			for i, want := range []string{"account_mismatch", "login_required", "account_mismatch"} {
				if i == 2 && tc.conflict == "" {
					break
				}
				mode.Store(int32(i + 1))
				if i == 1 {
					if got := s.InspectAccount(ctx, slot); got.Account != "" || len(got.Capabilities) != 0 {
						t.Fatal("guest capabilities", got)
					}
				}
				for _, got := range []social.Result{s.Run(ctx, social.RunArgs{Scope: scope}), s.Invoke(ctx, old)} {
					if got.Code != want || got.Account != "" || len(got.Data) != 0 {
						t.Fatalf("state %d want %s, got %+v", i+1, want, got)
					}
				}
			}
		})
	}
}
