package creator_test

import (
	"github.com/cht123456abc/ai-social-mcp/internal/creator"
	"github.com/cht123456abc/ai-social-mcp/internal/platforms/bilibili"
	"github.com/cht123456abc/ai-social-mcp/internal/platforms/douyin"
	"github.com/cht123456abc/ai-social-mcp/internal/platforms/wechat_channels"
	"github.com/cht123456abc/ai-social-mcp/internal/platforms/x"
	"github.com/cht123456abc/ai-social-mcp/internal/platforms/youtube"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

var sites = map[string]creator.Site{"douyin": douyin.Site(), "wechat_channels": wechat_channels.Site()}

func TestLocalWorkflow(t *testing.T) {
	t.Parallel()
	for platform, site := range sites {
		t.Run(platform, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			site.EditPath = site.Upload
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				switch r.URL.Path {
				case site.Home:
					if platform == "wechat_channels" {
						fmt.Fprint(w, "<div class='finder-card finder-info'><h2 class='finder-nickname'>测试视频号</h2>视频号ID:<br>test_123</div><div class=notifications-card></div>")
					} else {
						fmt.Fprint(w, `<div class="name-test">测试抖音</div><div class="unique_id-test">抖音号：test_123</div><button aria-label="通知"></button>`)
					}
				case site.List, "/items":
					row := `<article class="creator-work-card-test" data-aweme-id="123"><button class="creator-work-card__title-test">样片</button><span>__PUB_TIME__</span><span>私密</span><div class="metric-item-a"><span class="metric-label-a">播放</span><span class="metric-value-a">1</span></div></article>`
					if site.Frame {
						row = `<div class="post-feed-item"><div class="post-title">样片</div><span class="time-label">__PUB_TIME__</span><div class="data-item"><span class="weui-icon-outlined-eyes-on"></span><span class="count">1</span></div></div>`
					}
					if site.Frame && r.URL.Path == site.List {
						fmt.Fprint(w, `<iframe src="/items"></iframe>`)
						return
					}
					renderPosts(w, row)
				case site.Upload:
					if platform == "wechat_channels" {
						fmt.Fprint(w, `<iframe src="/frame"></iframe>`)
						return
					}
					fallthrough
				case "/frame":
					fmt.Fprint(w, `<input type=file accept="video/*"><input placeholder="标题"><div contenteditable></div>`)
					if site.Frame {
						fmt.Fprint(w, `封面预览<label><input type=radio checked>不定时</label><div class="position-display" onclick="document.querySelector('.location-filter-wrap').style.display='block'">默认位置</div><div class="location-filter-wrap" style="display:none"><div onclick="document.querySelector('.position-display').innerText='不显示位置'"><span class="name">不显示位置</span></div></div>`)
					} else {
						fmt.Fprint(w, `<label data-checked=true><input type=checkbox checked>公开</label><label data-checked=false><input type=checkbox>好友可见</label><label data-checked=false><input type=checkbox onchange="let a=document.querySelectorAll('label');a[0].dataset.checked=false;a[0].firstChild.checked=false;a[2].dataset.checked=true">仅自己可见</label><label data-checked=true><input type=checkbox checked>立即发布</label><label data-checked=false><input type=checkbox>定时发布</label>`)
					}
					fmt.Fprint(w, `<button onclick="if(document.querySelector('input').files.length){const d=new Date(Date.now()+8*3600*1000);const pad=n=>String(n).padStart(2,'0');localStorage.pubTime=d.getUTCFullYear()+'年'+(d.getUTCMonth()+1)+'月'+d.getUTCDate()+'日 '+pad(d.getUTCHours())+':'+pad(d.getUTCMinutes());localStorage.sent=1;document.body.innerText='发布成功'}">`+site.Button+`</button>`)
				}
			}))
			defer srv.Close()
			site.Origin = srv.URL
			d := creator.New(site, root, os.Getenv("AI_SOCIAL_CHROME"), true)

			s, err := social.New(filepath.Join(root, "db"), map[string]social.Driver{platform: d})
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
			defer cancel()
			c := social.Command{Scope: social.Scope{Platform: platform}, Op: social.Inspect}
			r := s.Invoke(ctx, c)
			wantName := "测试抖音"
			if platform == "wechat_channels" {
				wantName = "测试视频号"
			}
			if r.Account == "" || r.Data["handle"] != "test_123" || r.Data["nickname"] != wantName || r.Data["writes_enabled"] != true {
				t.Fatal(r)
			}
			c.Account = "wrong"
			c.Op = "list_feeds"
			if got := s.Invoke(ctx, c); got.Code != "account_mismatch" {
				t.Fatal(got)
			}
			c.Account = r.Account
			c.Op = "publish_with_video"
			c.Key = "test"
			c.Visibility = "公开可见"
			if site.Private {
				c.Visibility = "仅自己可见"
			}
			path := filepath.Join(root, "media", "sample.mp4")
			if err = os.Mkdir(filepath.Dir(path), 0700); err != nil {
				t.Fatal(err)
			}
			if err = os.WriteFile(path, []byte("sample"), 0600); err != nil {
				t.Fatal(err)
			}
			c.Media = social.Video{Platform: platform, Account: r.Account, Title: "样片", Content: "模拟", Video: path}
			if got := s.Invoke(ctx, c); got.Code != "confirmation_required" {
				t.Fatal(got)
			}
			c.Confirm = true
			pub := s.Invoke(ctx, c)
			if pub.Submission != "verified" || pub.Receipt == "" {
				t.Fatal(pub)
			}
			ref := pub.Receipt
			if site.Frame {
				if !strings.HasPrefix(ref, "local_") {
					t.Fatal(pub)
				}
			} else if ref != "123" {
				t.Fatal(pub)
			}
			c.Op = "list_feeds"
			if got := s.Invoke(ctx, c); len(got.Items) != 1 || got.Items[0].ID != ref {
				t.Fatal(got)
			}
			query := social.Command{Scope: social.Scope{Platform: platform, Account: r.Account}, Op: "search_feeds", Keyword: "样"}
			if got := s.Invoke(ctx, query); len(got.Items) != 1 || got.Data["scope"] != "own_page" {
				t.Fatal(got)
			}
			query.Op = "get_unread_count"
			query.Keyword = ""
			if got := s.Invoke(ctx, query); got.Data["has_indicator"] != false {
				t.Fatal(got)
			}
			query.Op = "get_note_stats"
			query.Feed = ref
			if got := s.Invoke(ctx, query); got.Data["metrics"] == nil {
				t.Fatal(got)
			}
			query.Op = "get_feed_detail"
			detail := s.Invoke(ctx, query)
			if detail.Data["title"] != "样片" {
				t.Fatal(detail)
			}
			if site.Private && detail.Data["visibility"] != "仅自己可见" {
				t.Fatal("private status missing")
			}
			c.Op = "publish_with_video"
			c.Key = "again"
			if got := s.Invoke(ctx, c); !got.Reused || got.Receipt != ref {
				t.Fatal(got)
			}
			query.Op = "delete_post"
			query.Patch = &social.Edit{Title: "样片"}
			query.Key = "delete"
			if got := s.Invoke(ctx, query); got.Code != "confirmation_required" {
				t.Fatal(got)
			}
			query.Confirm = true
			if got := s.Invoke(ctx, query); got.Submission != "verified" || got.Receipt != ref {
				t.Fatal(got)
			}
			if got := s.Invoke(ctx, query); !got.Reused {
				t.Fatal(got)
			}
			release := social.Command{Scope: social.Scope{Platform: platform}, Op: "release_session"}
			for range 2 {
				if got := s.Invoke(ctx, release); got.Data["released"] != true || d.Browser != nil || d.Page != nil {
					t.Fatal(got)
				}
			}
			if got := s.Invoke(ctx, social.Command{Scope: release.Scope, Op: social.Inspect}); got.Account != r.Account {
				t.Fatal(got)
			}
		})
	}
}

func fakeQRDataURL(t *testing.T) string {
	t.Helper()
	im := image.NewGray(image.Rect(0, 0, 158, 158))
	for y := 0; y < 158; y++ {
		for x := 0; x < 158; x++ {
			if ((x / 6) ^ (y / 6))&1 == 1 {
				im.SetGray(x, y, color.Gray{Y: 20})
			} else {
				im.SetGray(x, y, color.Gray{Y: 245})
			}
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, im); err != nil {
		t.Fatal(err)
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
}

func TestBilibiliWorkflow(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	qrURL := fakeQRDataURL(t)
	var loggedIn atomic.Bool
	var unreadCount atomic.Int32
	unreadCount.Store(8)

	passportSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(w, `<!doctype html><html><body style="margin:0"><div>使用手机 哔哩哔哩客户端 扫码登录</div><div class="login-scan__qrcode" style="width:158px;height:158px"><img alt="Scan me!" width="140" height="140" src="%s"></div></body></html>`, qrURL)
	}))
	defer passportSrv.Close()

	memberSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/x/web-interface/nav":
			w.Header().Set("Content-Type", "application/json")
			if !loggedIn.Load() {
				fmt.Fprint(w, `{"code":-101,"data":{"isLogin":false}}`)
				return
			}
			fmt.Fprint(w, `{"code":0,"data":{"isLogin":true,"mid":12345678,"uname":"测试UP主"}}`)
		case "/platform/home":
			if !loggedIn.Load() {
				http.Redirect(w, r, passportSrv.URL+"/login", http.StatusFound)
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			badge := ""
			if n := unreadCount.Load(); n > 0 {
				badge = fmt.Sprintf(`<div class="num" style="width:20px;height:14px">%d</div>`, n)
			}
			fmt.Fprintf(w, `<!doctype html><html><body><div class="cc-header-v2"><div class="nav-item cc-header-v2__message is-creator">%s</div></div></body></html>`, badge)
		case "/platform/upload-manager/article":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			fmt.Fprint(w, `<!doctype html><html><body>
<div class="article-card clearfix v2">
  <div class="meta-title"><a class="name ellipsis" href="//www.bilibili.com/video/BV1TestBili01/">公开样片</a></div>
  <div class="pubdate is-success"><span class="date">2026年03月02日 13:24:52</span></div>
  <div class="view-stat" title="播放"><span class="icon-text">102</span></div>
  <div class="view-stat" title="点赞"><span class="icon-text">2</span></div>
  <div class="view-stat" title="弹幕"><span class="icon-text">1</span></div>
  <div class="view-stat" title="评论"><span class="icon-text">0</span></div>
  <div class="view-stat" title="硬币"><span class="icon-text">0</span></div>
  <div class="view-stat" title="收藏"><span class="icon-text">0</span></div>
  <div class="view-stat" title="分享"><span class="icon-text">0</span></div>
</div>
<div class="article-card clearfix v2">
  <div class="meta-title"><a class="name ellipsis" href="//www.bilibili.com/video/BV1TestBili02/">私密样片</a></div>
  <span class="article-only-self-tag only-self-tag">仅自己可见</span>
  <div class="pubdate is-success"><span class="date">2025年06月16日 21:28:18</span></div>
  <div class="view-stat" title="播放"><span class="icon-text">9</span></div>
</div>
</body></html>`)
		}
	}))
	defer memberSrv.Close()

	site := bilibili.Site()
	site.Origin = memberSrv.URL
	site.LoginOrigin = passportSrv.URL
	d := creator.New(site, root, os.Getenv("AI_SOCIAL_CHROME"), true)

	s, err := social.New(filepath.Join(root, "db"), map[string]social.Driver{"bilibili": d})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()

	// 1. Unauthenticated cross-origin passport redirect + QR capture
	ins := s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: "bilibili"}, Op: social.Inspect})
	if ins.Code != "" || ins.Data["logged_in"] != false || ins.Data["writes_enabled"] != false {
		t.Fatalf("unexpected logged-out inspect: %+v", ins)
	}
	qr := s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: "bilibili"}, Op: "get_login_qrcode"})
	if img, _ := qr.Data["image"].(string); qr.Code != "" || !strings.HasPrefix(img, "data:image/png;base64,") {
		t.Fatalf("unexpected cross-origin qr: %+v", qr)
	}

	// 2. Simulate user completing QR scan on passport -> browser redirects back to member origin
	loggedIn.Store(true)
	if err := d.Page.Context(ctx).Navigate(memberSrv.URL + "/platform/home"); err != nil {
		t.Fatal(err)
	}
	ins = s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: "bilibili"}, Op: social.Inspect})
	if ins.Code != "" || ins.Account == "" || ins.Data["handle"] != "12345678" || ins.Data["nickname"] != "测试UP主" || ins.Data["writes_enabled"] != false {
		t.Fatalf("unexpected logged-in inspect: %+v", ins)
	}
	if slices.Contains(ins.Capabilities, "publish_with_video") || slices.Contains(ins.Capabilities, "delete_post") || slices.Contains(ins.Capabilities, "browser_cdp") || !slices.Contains(ins.Capabilities, "browser_open") || len(ins.Capabilities) != 15 {
		t.Fatalf("unexpected bilibili capabilities: %+v", ins.Capabilities)
	}

	// 3. List, search, detail (public + private), stats (7 metrics), unread (true -> false)
	lst := s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: "bilibili", Account: ins.Account}, Op: "list_feeds"})
	if lst.Code != "" || len(lst.Items) != 2 || lst.Items[0].ID != "BV1TestBili01" || lst.Items[1].ID != "BV1TestBili02" {
		t.Fatalf("unexpected list: %+v", lst)
	}
	srch := s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: "bilibili", Account: ins.Account}, Op: "search_feeds", Keyword: "私密"})
	if srch.Code != "" || len(srch.Items) != 1 || srch.Items[0].ID != "BV1TestBili02" || srch.Data["scope"] != "own_page" {
		t.Fatalf("unexpected search: %+v", srch)
	}
	detPub := s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: "bilibili", Account: ins.Account}, Op: "get_feed_detail", Feed: "BV1TestBili01"})
	if detPub.Code != "" || detPub.Data["title"] != "公开样片" || detPub.Data["published"] != "2026年03月02日 13:24:52" || detPub.Data["visibility"] != "公开可见" {
		t.Fatalf("unexpected public detail: %+v", detPub)
	}
	detPriv := s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: "bilibili", Account: ins.Account}, Op: "get_feed_detail", Feed: "BV1TestBili02"})
	if detPriv.Code != "" || detPriv.Data["visibility"] != "仅自己可见" {
		t.Fatalf("unexpected private detail: %+v", detPriv)
	}
	stats := s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: "bilibili", Account: ins.Account}, Op: "get_note_stats", Feed: "BV1TestBili01"})
	metrics, _ := stats.Data["metrics"].(map[string]string)
	if stats.Code != "" || len(metrics) != 7 || metrics["播放"] != "102" || metrics["点赞"] != "2" || metrics["弹幕"] != "1" {
		t.Fatalf("unexpected stats: %+v", stats)
	}
	unread := s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: "bilibili", Account: ins.Account}, Op: "get_unread_count"})
	if unread.Code != "" || unread.Data["has_indicator"] != true {
		t.Fatalf("expected unread indicator true, got %+v", unread)
	}
	unreadCount.Store(0)
	unread = s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: "bilibili", Account: ins.Account}, Op: "get_unread_count"})
	if unread.Code != "" || unread.Data["has_indicator"] != false {
		t.Fatalf("expected unread indicator false, got %+v", unread)
	}

	// 4. Unsolidified write actions cleanly return unsupported (handled via CDP smart layer)
	del := s.Invoke(ctx, social.Command{
		Scope: social.Scope{Platform: "bilibili", Account: ins.Account, Confirm: true, Key: "bili-del"},
		Op:    "delete_post",
		Feed:  "BV1TestBili01",
		Patch: &social.Edit{Title: "公开样片"},
	})
	if del.Code != "unsupported" || del.Stage != "capability" {
		t.Fatalf("expected unsupported delete_post, got %+v", del)
	}
	pub := s.Invoke(ctx, social.Command{
		Scope:   social.Scope{Platform: "bilibili", Account: ins.Account, Confirm: true, Key: "bili-pub"},
		Op:      "publish_with_video",
		Options: social.Options{Visibility: "公开可见"},
		Media:   social.Video{Platform: "bilibili", Account: ins.Account, Title: "t", Video: "/tmp/a.mp4"},
	})
	if pub.Code != "unsupported" || pub.Stage != "capability" {
		t.Fatalf("expected unsupported publish_with_video, got %+v", pub)
	}

	// 5. Release and re-inspect
	rel := s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: "bilibili"}, Op: "release_session"})
	if rel.Code != "" || rel.Data["released"] != true || d.Browser != nil {
		t.Fatalf("unexpected release: %+v", rel)
	}
	again := s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: "bilibili"}, Op: social.Inspect})
	if again.Account != ins.Account {
		t.Fatalf("expected same account after release, got %+v", again)
	}
}

func TestXWorkflow(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	var state atomic.Int32 // 0=logged_out, 1=verify, 2=logged_in_empty, 3=logged_in_posts
	var unreadCount atomic.Int32
	unreadCount.Store(3)

	xSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		cur := state.Load()
		switch r.URL.Path {
		case "/":
			fmt.Fprint(w, `<!doctype html><html><body><div>Sign in to X</div><a href="/i/flow/login" data-testid="loginButton">Log in</a></body></html>`)
		case "/account/access":
			fmt.Fprint(w, `<!doctype html><html><body><div>Verify your identity</div></body></html>`)
		case "/home":
			if cur == 0 {
				http.Redirect(w, r, "/", http.StatusTemporaryRedirect)
				return
			}
			if cur == 1 {
				http.Redirect(w, r, "/account/access", http.StatusFound)
				return
			}
			http.SetCookie(w, &http.Cookie{Name: "twid", Value: "u%3D99887766", Path: "/"})
			notifAria := "Notifications"
			badge := ""
			if n := unreadCount.Load(); n > 0 {
				notifAria = fmt.Sprintf("%d unread items", n)
				badge = fmt.Sprintf(`<div aria-live="polite" style="width:18px;height:18px">%d</div>`, n)
			}
			fmt.Fprintf(w, `<!doctype html><html><body>
<a data-testid="AppTabBar_Notifications_Link" href="/notifications" aria-label="%s">%s</a>
<a data-testid="AppTabBar_Profile_Link" href="/TestXHandle">Profile</a>
<button data-testid="SideNav_AccountSwitcher_Button"><div>Test Display</div><div>@TestXHandle</div></button>
</body></html>`, notifAria, badge)
		case "/TestXHandle":
			if cur == 2 {
				fmt.Fprint(w, `<!doctype html><html><body>
<a data-testid="AppTabBar_Profile_Link" href="/TestXHandle">Profile</a>
<button data-testid="SideNav_AccountSwitcher_Button"><div>Test Display</div><div>@TestXHandle</div></button>
<div data-testid="primaryColumn">
  <div data-testid="UserName">Test Display</div>
  <div>0 帖子</div>
  <section><div data-testid="cellInnerDiv"><div data-testid="UserCell">Who to follow</div></div></section>
</div></body></html>`)
				return
			}
			fmt.Fprint(w, `<!doctype html><html><body>
<a data-testid="AppTabBar_Profile_Link" href="/TestXHandle">Profile</a>
<button data-testid="SideNav_AccountSwitcher_Button"><div>Test Display</div><div>@TestXHandle</div></button>
<div data-testid="primaryColumn">
  <div data-testid="UserName">Test Display</div>
  <article data-testid="tweet">
    <a href="/TestXHandle/status/1900000000000000001"><time datetime="2026-12-18T06:00:00.000Z">1h</time></a>
    <div data-testid="tweetText">Hello X from ai-social-mcp</div>
    <button data-testid="reply" aria-label="2 Replies. Reply">2</button>
    <button data-testid="retweet" aria-label="5 Reposts. Repost">5</button>
    <button data-testid="like" aria-label="1234 Likes. Like"><div>1,234</div><div>1,234</div></button>
    <a href="/TestXHandle/status/1900000000000000001/analytics" aria-label="8800 views">8.8K</a>
    <button data-testid="bookmark" aria-label="Bookmark"></button>
  </article>
  <article data-testid="tweet">
    <a href="/TestXHandle/status/1900000000000000001"><time datetime="2026-12-18T06:00:00.000Z">1h</time></a>
    <div data-testid="tweetText">Duplicate pinned copy should be deduped</div>
  </article>
  <article data-testid="tweet">
    <a href="/TestXHandle/status/1900000000000000002"><time datetime="2026-12-17T12:30:00.000Z">1d</time></a>
    <div data-testid="tweetPhoto"></div>
    <button data-testid="reply" aria-label="Reply"></button>
    <button data-testid="retweet" aria-label="Repost"></button>
    <button data-testid="like" aria-label="Like"></button>
  </article>
  <article data-testid="tweet">
    <div data-testid="tweetText">Promoted card without status link should be skipped</div>
  </article>
</div></body></html>`)
		}
	}))
	defer xSrv.Close()

	site := x.Site()
	site.Origin = xSrv.URL
	site.LoginOrigin = xSrv.URL
	d := creator.New(site, root, os.Getenv("AI_SOCIAL_CHROME"), true)

	s, err := social.New(filepath.Join(root, "db"), map[string]social.Driver{"x": d})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()

	// 1. Logged-out redirect to "/" + QR cleanly unsupported
	ins := s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: "x"}, Op: social.Inspect})
	if ins.Code != "" || ins.Data["logged_in"] != false || ins.Data["writes_enabled"] != false || !strings.Contains(ins.Advice, "social_browser") {
		t.Fatalf("unexpected logged-out inspect: %+v", ins)
	}
	if slices.Contains(ins.Capabilities, "get_login_qrcode") {
		t.Fatalf("x should not advertise get_login_qrcode: %+v", ins.Capabilities)
	}
	qr := s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: "x"}, Op: "get_login_qrcode"})
	if qr.Code != "unsupported" || qr.Stage != "capability" {
		t.Fatalf("expected unsupported qr for x, got %+v", qr)
	}

	// 2. Verification challenge route (/account/access)
	state.Store(1)
	ver := s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: "x"}, Op: social.Inspect})
	if ver.Code != "verification" {
		t.Fatalf("expected verification on /account/access, got %+v", ver)
	}

	// 3. Logged in with empty profile (0 posts + UserCell recommendations)
	state.Store(2)
	ins = s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: "x"}, Op: social.Inspect})
	if ins.Code != "" || ins.Account == "" || ins.Data["handle"] != "TestXHandle" || ins.Data["nickname"] != "Test Display" || ins.Data["writes_enabled"] != false {
		t.Fatalf("unexpected logged-in inspect: %+v", ins)
	}
	if slices.Contains(ins.Capabilities, "get_login_qrcode") || slices.Contains(ins.Capabilities, "publish_with_video") || slices.Contains(ins.Capabilities, "delete_post") || slices.Contains(ins.Capabilities, "browser_cdp") || !slices.Contains(ins.Capabilities, "browser_open") || len(ins.Capabilities) != 14 {
		t.Fatalf("unexpected x capabilities: %+v", ins.Capabilities)
	}
	emptyLst := s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: "x", Account: ins.Account}, Op: "list_feeds"})
	if emptyLst.Code != "" || len(emptyLst.Items) != 0 || emptyLst.Data["count"] != 0 {
		t.Fatalf("expected empty list on 0-post profile, got %+v", emptyLst)
	}

	// 4. Populated profile: dedup pinned copy, media-only fallback title, skip promoted card, detail, search, stats, unread
	state.Store(3)
	lst := s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: "x", Account: ins.Account}, Op: "list_feeds"})
	if lst.Code != "" || len(lst.Items) != 2 || lst.Items[0].ID != "1900000000000000001" || lst.Items[1].ID != "1900000000000000002" || lst.Items[1].Title != "[Photo]" {
		t.Fatalf("unexpected x list: %+v", lst)
	}
	srch := s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: "x", Account: ins.Account}, Op: "search_feeds", Keyword: "ai-social-mcp"})
	if srch.Code != "" || len(srch.Items) != 1 || srch.Items[0].ID != "1900000000000000001" || srch.Data["scope"] != "own_page" {
		t.Fatalf("unexpected x search: %+v", srch)
	}
	det := s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: "x", Account: ins.Account}, Op: "get_feed_detail", Feed: "1900000000000000001"})
	if det.Code != "" || det.Data["title"] != "Hello X from ai-social-mcp" || det.Data["published"] != "2026-12-18T06:00:00.000Z" || det.Data["visibility"] != "公开可见" {
		t.Fatalf("unexpected x detail: %+v", det)
	}
	stats := s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: "x", Account: ins.Account}, Op: "get_note_stats", Feed: "1900000000000000001"})
	metrics, _ := stats.Data["metrics"].(map[string]string)
	if stats.Code != "" || metrics["replies"] != "2" || metrics["reposts"] != "5" || metrics["likes"] != "1,234" || metrics["views"] != "8.8K" {
		t.Fatalf("unexpected x stats: %+v", stats)
	}
	unread := s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: "x", Account: ins.Account}, Op: "get_unread_count"})
	if unread.Code != "" || unread.Data["has_indicator"] != true {
		t.Fatalf("expected x unread true, got %+v", unread)
	}
	unreadCount.Store(0)
	unread = s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: "x", Account: ins.Account}, Op: "get_unread_count"})
	if unread.Code != "" || unread.Data["has_indicator"] != false {
		t.Fatalf("expected x unread false, got %+v", unread)
	}

	// 5. Write operations cleanly return unsupported
	del := s.Invoke(ctx, social.Command{
		Scope: social.Scope{Platform: "x", Account: ins.Account, Confirm: true, Key: "x-del"},
		Op:    "delete_post",
		Feed:  "1900000000000000001",
		Patch: &social.Edit{Title: "Hello X from ai-social-mcp"},
	})
	if del.Code != "unsupported" || del.Stage != "capability" {
		t.Fatalf("expected unsupported delete_post on x, got %+v", del)
	}

	// 6. Release & re-inspect
	rel := s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: "x"}, Op: "release_session"})
	if rel.Code != "" || rel.Data["released"] != true || d.Browser != nil {
		t.Fatalf("unexpected x release: %+v", rel)
	}
	again := s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: "x"}, Op: social.Inspect})
	if again.Account != ins.Account {
		t.Fatalf("expected same x account after release, got %+v", again)
	}
}

func TestYouTubeReadOnlyWorkflow(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	var state atomic.Int32 // 0=logged_out, 1=verify, 2=empty, 3=populated
	var unreadCount atomic.Int32
	unreadCount.Store(2)

	ytSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		cur := state.Load()
		switch r.URL.Path {
		case "/v3/signin/identifier":
			fmt.Fprint(w, `<!doctype html><html><body><form action="/v3/signin"><input type="email" name="identifier"></form></body></html>`)
		case "/v3/signin/challenge/pwd":
			fmt.Fprint(w, `<!doctype html><html><body>Verify it's you</body></html>`)
		case "/":
			switch cur {
			case 0:
				http.Redirect(w, r, "/v3/signin/identifier", http.StatusFound)
			case 1:
				http.Redirect(w, r, "/v3/signin/challenge/pwd", http.StatusFound)
			default:
				http.Redirect(w, r, "/channel/UCTestChannel123456", http.StatusFound)
			}
		case "/channel/UCTestChannel123456":
			notifAria := "通知"
			badge := ""
			if n := unreadCount.Load(); n > 0 {
				notifAria = fmt.Sprintf("%d 条未读通知", n)
				badge = fmt.Sprintf(`<span class="notification-badge" style="display:inline-block;width:16px;height:16px">%d</span>`, n)
			}
			fmt.Fprintf(w, `<!doctype html><html><body>
<script>window.ytcfg = {data_: {CHANNEL_ID: "UCTestChannel123456", LOGGED_IN: true}};</script>
<ytcp-inbox-trigger><ytcp-icon-button aria-label="%s"></ytcp-icon-button>%s</ytcp-inbox-trigger>
<ytcp-navigation-drawer>
  <div id="entity-name">测试频道</div>
  <a id="menu-item-1" href="/channel/UCTestChannel123456/videos/upload">内容</a>
</ytcp-navigation-drawer>
</body></html>`, notifAria, badge)
		case "/channel/UCTestChannel123456/videos/upload":
			if cur == 2 {
				fmt.Fprint(w, `<!doctype html><html><body>
<ytcp-navigation-drawer><div id="entity-name">测试频道</div></ytcp-navigation-drawer>
<tp-yt-paper-progress hidden></tp-yt-paper-progress>
<ytcp-video-section-content id="video-list">
  <div class="no-content"><div class="no-content-header">没有可显示的内容</div></div>
</ytcp-video-section-content></body></html>`)
				return
			}
			fmt.Fprint(w, `<!doctype html><html><body>
<ytcp-navigation-drawer><div id="entity-name">测试频道</div></ytcp-navigation-drawer>
<ytcp-video-section-content id="video-list">
  <ytcp-video-row>
    <a id="video-title" href="/video/dQw4w9WgXcQ/edit">YouTube MCP Demo Video</a>
    <div class="tablecell-visibility">公开</div>
    <div class="tablecell-date">2026年12月18日<br>发布日期</div>
    <div class="tablecell-views">1,234</div>
    <div class="tablecell-comments">12</div>
    <div class="tablecell-likes">100%</div>
  </ytcp-video-row>
  <ytcp-video-row>
    <a id="video-title" href="/video/dQw4w9WgXcQ/edit">Duplicate copy should be deduped</a>
  </ytcp-video-row>
  <ytcp-video-row>
    <a id="video-title" href="/video/AbCdEfGh123/edit">Private Draft Clip</a>
    <div class="tablecell-visibility">草稿</div>
    <div class="tablecell-date">—</div>
    <div class="tablecell-views">—</div>
    <div class="tablecell-comments">—</div>
  </ytcp-video-row>
</ytcp-video-section-content></body></html>`)
		}
	}))
	defer ytSrv.Close()

	site := youtube.Site()
	site.Origin = ytSrv.URL
	site.LoginOrigin = ytSrv.URL
	d := creator.New(site, root, os.Getenv("AI_SOCIAL_CHROME"), true)

	s, err := social.New(filepath.Join(root, "db"), map[string]social.Driver{"youtube": d})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()

	// 1. Logged-out redirect + QR cleanly unsupported
	ins := s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: "youtube"}, Op: social.Inspect})
	if ins.Code != "" || ins.Data["logged_in"] != false || ins.Data["writes_enabled"] != false || !strings.Contains(ins.Advice, "social_browser") {
		t.Fatalf("unexpected logged-out inspect: %+v", ins)
	}
	if slices.Contains(ins.Capabilities, "get_login_qrcode") {
		t.Fatalf("youtube should not advertise get_login_qrcode: %+v", ins.Capabilities)
	}
	qr := s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: "youtube"}, Op: "get_login_qrcode"})
	if qr.Code != "unsupported" || qr.Stage != "capability" {
		t.Fatalf("expected unsupported qr for youtube, got %+v", qr)
	}

	// 2. Verification challenge route (/v3/signin/challenge/pwd)
	state.Store(1)
	ver := s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: "youtube"}, Op: social.Inspect})
	if ver.Code != "verification" {
		t.Fatalf("expected verification on /v3/signin/challenge/pwd, got %+v", ver)
	}

	// 3. Logged in with empty video list (hidden progressbar + .no-content)
	state.Store(2)
	ins = s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: "youtube"}, Op: social.Inspect})
	if ins.Code != "" || ins.Account == "" || ins.Data["handle"] != "UCTestChannel123456" || ins.Data["nickname"] != "测试频道" || ins.Data["writes_enabled"] != false {
		t.Fatalf("unexpected logged-in inspect: %+v", ins)
	}
	if slices.Contains(ins.Capabilities, "get_login_qrcode") || slices.Contains(ins.Capabilities, "publish_with_video") || slices.Contains(ins.Capabilities, "delete_post") || slices.Contains(ins.Capabilities, "browser_cdp") || !slices.Contains(ins.Capabilities, "browser_open") || len(ins.Capabilities) != 14 {
		t.Fatalf("unexpected youtube capabilities: %+v", ins.Capabilities)
	}
	emptyLst := s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: "youtube", Account: ins.Account}, Op: "list_feeds"})
	if emptyLst.Code != "" || len(emptyLst.Items) != 0 || emptyLst.Data["count"] != 0 {
		t.Fatalf("expected empty list on 0-video channel, got %+v", emptyLst)
	}

	// 4. Populated channel: dedup, visibility/status normalization, detail, search, stats, unread
	state.Store(3)
	lst := s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: "youtube", Account: ins.Account}, Op: "list_feeds"})
	if lst.Code != "" || len(lst.Items) != 2 || lst.Items[0].ID != "dQw4w9WgXcQ" || lst.Items[1].ID != "AbCdEfGh123" {
		t.Fatalf("unexpected youtube list: %+v", lst)
	}
	srch := s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: "youtube", Account: ins.Account}, Op: "search_feeds", Keyword: "MCP Demo"})
	if srch.Code != "" || len(srch.Items) != 1 || srch.Items[0].ID != "dQw4w9WgXcQ" || srch.Data["scope"] != "own_page" {
		t.Fatalf("unexpected youtube search: %+v", srch)
	}
	det := s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: "youtube", Account: ins.Account}, Op: "get_feed_detail", Feed: "dQw4w9WgXcQ"})
	if det.Code != "" || det.Data["title"] != "YouTube MCP Demo Video" || det.Data["published"] != "2026年12月18日" || det.Data["visibility"] != "公开可见" {
		t.Fatalf("unexpected youtube detail: %+v", det)
	}
	draftDet := s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: "youtube", Account: ins.Account}, Op: "get_feed_detail", Feed: "AbCdEfGh123"})
	if draftDet.Code != "" || draftDet.Data["status"] != "草稿" {
		t.Fatalf("unexpected youtube draft detail: %+v", draftDet)
	}
	stats := s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: "youtube", Account: ins.Account}, Op: "get_note_stats", Feed: "dQw4w9WgXcQ"})
	metrics, _ := stats.Data["metrics"].(map[string]string)
	if stats.Code != "" || metrics["views"] != "1,234" || metrics["comments"] != "12" || metrics["likes"] != "100%" {
		t.Fatalf("unexpected youtube stats: %+v", stats)
	}
	unread := s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: "youtube", Account: ins.Account}, Op: "get_unread_count"})
	if unread.Code != "" || unread.Data["has_indicator"] != true {
		t.Fatalf("expected youtube unread true, got %+v", unread)
	}
	unreadCount.Store(0)
	unread = s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: "youtube", Account: ins.Account}, Op: "get_unread_count"})
	if unread.Code != "" || unread.Data["has_indicator"] != false {
		t.Fatalf("expected youtube unread false, got %+v", unread)
	}

	// 5. Write operations cleanly return unsupported
	del := s.Invoke(ctx, social.Command{
		Scope: social.Scope{Platform: "youtube", Account: ins.Account, Confirm: true, Key: "yt-del"},
		Op:    "delete_post",
		Feed:  "dQw4w9WgXcQ",
		Patch: &social.Edit{Title: "YouTube MCP Demo Video"},
	})
	if del.Code != "unsupported" || del.Stage != "capability" {
		t.Fatalf("expected unsupported delete_post on youtube, got %+v", del)
	}

	// 6. Release & re-inspect
	rel := s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: "youtube"}, Op: "release_session"})
	if rel.Code != "" || rel.Data["released"] != true || d.Browser != nil {
		t.Fatalf("unexpected youtube release: %+v", rel)
	}
	again := s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: "youtube"}, Op: social.Inspect})
	if again.Account != ins.Account {
		t.Fatalf("expected same youtube account after release, got %+v", again)
	}
}

func renderPosts(w http.ResponseWriter, row string) {
	fmt.Fprint(w, `<body>暂无作品<script>
 if(localStorage.sent){
 document.body.innerHTML=('`+row+`').replace('__PUB_TIME__', localStorage.pubTime || '')
 let trigger
 if(document.querySelector('.post-feed-item')){
   const style=document.createElement('style')
   style.textContent='.post-feed-item .opr {opacity:0} .post-feed-item:hover .opr {opacity:1}'
   document.head.append(style)
   const opr=document.createElement('div')
   opr.className='opr'
   opr.innerHTML='<div class="opr-item-wrap"><div class="opr-item"></div><div class="action-content">删除</div></div>'
   document.body.firstChild.append(opr)
   trigger=opr.querySelector('.opr-item')
 }else{
   const btn=document.createElement('button')
   btn.innerText='删除'
   document.body.firstChild.append(btn)
   trigger=btn
 }
 trigger.onclick=()=>{
 const dialog=document.createElement('dialog')
 dialog.innerHTML='是否删除作品？<button>确认删除</button>'
 document.body.append(dialog)
 dialog.showModal()
 dialog.querySelector('button').onclick=()=>{
   localStorage.removeItem('sent')
   if(document.querySelector('.post-feed-item')){
     dialog.close()
     document.body.innerHTML='暂无作品'
   }else document.body.innerHTML='<div role=status>删除成功</div>'
 }
 }
 }</script>`)
}
