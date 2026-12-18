package creator_test

import (
	"github.com/cht123456abc/ai-social-mcp/internal/browser"
	"github.com/cht123456abc/ai-social-mcp/internal/creator"
	"github.com/cht123456abc/ai-social-mcp/internal/platforms/douyin"
	"github.com/cht123456abc/ai-social-mcp/internal/platforms/wechat_channels"
	sitespkg "github.com/cht123456abc/ai-social-mcp/internal/sites"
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
	sharedPool.Attach(d.Session)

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

	site, ok := sitespkg.BuiltinSite("bilibili")
	if !ok {
		t.Fatal("missing built-in bilibili declarative site")
	}
	site.Origin = memberSrv.URL
	site.LoginOrigin = passportSrv.URL
	d := creator.New(site, root, os.Getenv("AI_SOCIAL_CHROME"), true)
	sharedPool.Attach(d.Session)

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

type readOnlyContract struct {
	Site            creator.Site
	State           *atomic.Int32 // 0=logged_out, 1=verify, 2=empty, 3=populated
	UnreadCount     *atomic.Int32
	ServerURL       string
	WantHandle      string
	WantNickname    string
	WantCapsCount   int
	WantItems       []social.Item
	SearchKeyword   string
	WantSearchID    string
	DetailID        string
	WantDetailTitle string
	WantDetailPub   string
	WantDetailVis   string
	ExtraDetailID   string
	WantExtraStatus string
	StatsID         string
	WantStats       map[string]string
}

func runReadOnlySiteContract(t *testing.T, cfg readOnlyContract) {
	t.Helper()
	root := t.TempDir()
	platform := cfg.Site.Platform
	site := cfg.Site
	site.Origin = cfg.ServerURL
	site.LoginOrigin = cfg.ServerURL
	d := creator.New(site, root, os.Getenv("AI_SOCIAL_CHROME"), true)
	sharedPool.Attach(d.Session)

	s, err := social.New(filepath.Join(root, "db"), map[string]social.Driver{platform: d})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()

	// 1. Logged-out redirect + QR cleanly unsupported
	ins := s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: platform}, Op: social.Inspect})
	if ins.Code != "" || ins.Data["logged_in"] != false || ins.Data["writes_enabled"] != false || !strings.Contains(ins.Advice, "social_browser") {
		t.Fatalf("%s unexpected logged-out inspect: %+v", platform, ins)
	}
	if slices.Contains(ins.Capabilities, "get_login_qrcode") {
		t.Fatalf("%s should not advertise get_login_qrcode: %+v", platform, ins.Capabilities)
	}
	qr := s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: platform}, Op: "get_login_qrcode"})
	if qr.Code != "unsupported" || qr.Stage != "capability" {
		t.Fatalf("%s expected unsupported qr, got %+v", platform, qr)
	}

	// 2. Verification challenge route
	cfg.State.Store(1)
	ver := s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: platform}, Op: social.Inspect})
	if ver.Code != "verification" {
		t.Fatalf("%s expected verification, got %+v", platform, ver)
	}

	// 3. Logged in with empty content list
	cfg.State.Store(2)
	ins = s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: platform}, Op: social.Inspect})
	if ins.Code != "" || ins.Account == "" || ins.Data["handle"] != cfg.WantHandle || ins.Data["nickname"] != cfg.WantNickname || ins.Data["writes_enabled"] != false {
		t.Fatalf("%s unexpected logged-in inspect: %+v", platform, ins)
	}
	if slices.Contains(ins.Capabilities, "get_login_qrcode") || slices.Contains(ins.Capabilities, "publish_with_video") || slices.Contains(ins.Capabilities, "delete_post") || slices.Contains(ins.Capabilities, "browser_cdp") || !slices.Contains(ins.Capabilities, "browser_open") || len(ins.Capabilities) != cfg.WantCapsCount {
		t.Fatalf("%s unexpected capabilities: %+v", platform, ins.Capabilities)
	}
	emptyLst := s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: platform, Account: ins.Account}, Op: "list_feeds"})
	if emptyLst.Code != "" || len(emptyLst.Items) != 0 || emptyLst.Data["count"] != 0 {
		t.Fatalf("%s expected empty list, got %+v", platform, emptyLst)
	}

	// 4. Populated content list: list, search, detail, stats, unread
	cfg.State.Store(3)
	lst := s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: platform, Account: ins.Account}, Op: "list_feeds"})
	if lst.Code != "" || len(lst.Items) != len(cfg.WantItems) {
		t.Fatalf("%s unexpected list: %+v", platform, lst)
	}
	for i, want := range cfg.WantItems {
		if lst.Items[i].ID != want.ID || (want.Title != "" && lst.Items[i].Title != want.Title) {
			t.Fatalf("%s item[%d] got %+v want %+v", platform, i, lst.Items[i], want)
		}
	}
	srch := s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: platform, Account: ins.Account}, Op: "search_feeds", Keyword: cfg.SearchKeyword})
	if srch.Code != "" || len(srch.Items) != 1 || srch.Items[0].ID != cfg.WantSearchID || srch.Data["scope"] != "own_page" {
		t.Fatalf("%s unexpected search: %+v", platform, srch)
	}
	det := s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: platform, Account: ins.Account}, Op: "get_feed_detail", Feed: cfg.DetailID})
	if det.Code != "" || det.Data["title"] != cfg.WantDetailTitle || det.Data["published"] != cfg.WantDetailPub || det.Data["visibility"] != cfg.WantDetailVis {
		t.Fatalf("%s unexpected detail: %+v", platform, det)
	}
	if cfg.ExtraDetailID != "" {
		extraDet := s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: platform, Account: ins.Account}, Op: "get_feed_detail", Feed: cfg.ExtraDetailID})
		if extraDet.Code != "" || extraDet.Data["status"] != cfg.WantExtraStatus {
			t.Fatalf("%s unexpected extra detail: %+v", platform, extraDet)
		}
	}
	stats := s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: platform, Account: ins.Account}, Op: "get_note_stats", Feed: cfg.StatsID})
	metrics, _ := stats.Data["metrics"].(map[string]string)
	if stats.Code != "" {
		t.Fatalf("%s unexpected stats: %+v", platform, stats)
	}
	for k, want := range cfg.WantStats {
		if metrics[k] != want {
			t.Fatalf("%s metric %s=%q want %q (all=%+v)", platform, k, metrics[k], want, metrics)
		}
	}
	unread := s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: platform, Account: ins.Account}, Op: "get_unread_count"})
	if unread.Code != "" || unread.Data["has_indicator"] != true {
		t.Fatalf("%s expected unread true, got %+v", platform, unread)
	}
	cfg.UnreadCount.Store(0)
	unread = s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: platform, Account: ins.Account}, Op: "get_unread_count"})
	if unread.Code != "" || unread.Data["has_indicator"] != false {
		t.Fatalf("%s expected unread false, got %+v", platform, unread)
	}

	// 5. Write operations cleanly return unsupported
	del := s.Invoke(ctx, social.Command{
		Scope: social.Scope{Platform: platform, Account: ins.Account, Confirm: true, Key: platform + "-del"},
		Op:    "delete_post",
		Feed:  cfg.DetailID,
		Patch: &social.Edit{Title: cfg.WantDetailTitle},
	})
	if del.Code != "unsupported" || del.Stage != "capability" {
		t.Fatalf("%s expected unsupported delete_post, got %+v", platform, del)
	}

	// 6. Release & re-inspect
	rel := s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: platform}, Op: "release_session"})
	if rel.Code != "" || rel.Data["released"] != true || d.Browser != nil {
		t.Fatalf("%s unexpected release: %+v", platform, rel)
	}
	again := s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: platform}, Op: social.Inspect})
	if again.Account != ins.Account {
		t.Fatalf("%s expected same account after release, got %+v", platform, again)
	}
}

func TestXWorkflow(t *testing.T) {
	t.Parallel()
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

	xSite, ok := sitespkg.BuiltinSite("x")
	if !ok {
		t.Fatal("missing built-in x declarative site")
	}
	runReadOnlySiteContract(t, readOnlyContract{
		Site:            xSite,
		State:           &state,
		UnreadCount:     &unreadCount,
		ServerURL:       xSrv.URL,
		WantHandle:      "TestXHandle",
		WantNickname:    "Test Display",
		WantCapsCount:   14,
		WantItems:       []social.Item{{ID: "1900000000000000001"}, {ID: "1900000000000000002", Title: "[Photo]"}},
		SearchKeyword:   "ai-social-mcp",
		WantSearchID:    "1900000000000000001",
		DetailID:        "1900000000000000001",
		WantDetailTitle: "Hello X from ai-social-mcp",
		WantDetailPub:   "2026-12-18T06:00:00.000Z",
		WantDetailVis:   "公开可见",
		StatsID:         "1900000000000000001",
		WantStats:       map[string]string{"replies": "2", "reposts": "5", "likes": "1,234", "views": "8.8K"},
	})
}

func TestYouTubeReadOnlyWorkflow(t *testing.T) {
	t.Parallel()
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

	ytSite, ok := sitespkg.BuiltinSite("youtube")
	if !ok {
		t.Fatal("missing built-in youtube declarative site")
	}
	runReadOnlySiteContract(t, readOnlyContract{
		Site:            ytSite,
		State:           &state,
		UnreadCount:     &unreadCount,
		ServerURL:       ytSrv.URL,
		WantHandle:      "UCTestChannel123456",
		WantNickname:    "测试频道",
		WantCapsCount:   14,
		WantItems:       []social.Item{{ID: "dQw4w9WgXcQ"}, {ID: "AbCdEfGh123"}},
		SearchKeyword:   "MCP Demo",
		WantSearchID:    "dQw4w9WgXcQ",
		DetailID:        "dQw4w9WgXcQ",
		WantDetailTitle: "YouTube MCP Demo Video",
		WantDetailPub:   "2026年12月18日",
		WantDetailVis:   "公开可见",
		ExtraDetailID:   "AbCdEfGh123",
		WantExtraStatus: "草稿",
		StatsID:         "dQw4w9WgXcQ",
		WantStats:       map[string]string{"views": "1,234", "comments": "12", "likes": "100%"},
	})
}

func TestRedditReadOnlyWorkflow(t *testing.T) {
	t.Parallel()
	var state atomic.Int32 // 0=logged_out, 1=verify, 2=empty, 3=populated
	var unreadCount atomic.Int32
	unreadCount.Store(2)

	redditSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		cur := state.Load()
		switch r.URL.Path {
		case "/login/":
			fmt.Fprint(w, `<!doctype html><html><body><shreddit-app user-logged-in="false"></shreddit-app><a id="login-button" href="/login/">Log In</a></body></html>`)
		case "/challenge":
			fmt.Fprint(w, `<!doctype html><html><body><div>Verify your identity</div></body></html>`)
		case "/":
			switch cur {
			case 0:
				fmt.Fprint(w, `<!doctype html><html><body><shreddit-app user-logged-in="false"></shreddit-app><a id="login-button" href="/login/">Log In</a></body></html>`)
			case 1:
				http.Redirect(w, r, "/challenge", http.StatusFound)
			default:
				n := unreadCount.Load()
				fmt.Fprintf(w, `<!doctype html><html><body>
<shreddit-app user-logged-in="true" logged-in-username="Test_Reddit_User">
  <reddit-header-large>
    <a id="notifications-inbox-button" href="/notifications">Open inbox</a>
    <dynamic-badge initial-count="%d" set-count-event="inbox_count_changed" data-id="notification-count-element"></dynamic-badge>
    <button id="expand-user-drawer-button">Expand user menu</button>
  </reddit-header-large>
  <iframe src="https://www.google.com/recaptcha/enterprise/anchor?size=invisible" style="width:256px;height:60px"></iframe>
</shreddit-app>
</body></html>`, n)
			}
		case "/user/Test_Reddit_User/submitted/":
			if cur == 2 {
				fmt.Fprint(w, `<!doctype html><html><body>
<shreddit-app user-logged-in="true" logged-in-username="Test_Reddit_User">
  <main id="main-content">
    <shreddit-feed>
      <div>You don't have any posts yet</div>
    </shreddit-feed>
  </main>
</shreddit-app>
</body></html>`)
				return
			}
			fmt.Fprint(w, `<!doctype html><html><body>
<shreddit-app user-logged-in="true" logged-in-username="Test_Reddit_User">
  <main id="main-content">
    <shreddit-feed>
      <article>
        <shreddit-post id="t3_1xc3c9z" post-title="Reddit MCP Demo Post" permalink="/r/Snoo/comments/1xc3c9z/reddit_mcp_demo_post/" created-timestamp="2026-10-21T23:52:20.372000+0000" score="1241" comment-count="358" upvote-ratio="0.9565" award-count="7" item-state="UNMODERATED">
          <time datetime="2026-10-21T23:52:20.372Z"></time>
        </shreddit-post>
      </article>
      <article>
        <shreddit-post id="t3_1xc3c9z" post-title="Duplicate copy should be deduped" score="1" comment-count="0"></shreddit-post>
      </article>
      <article>
        <shreddit-post id="t3_1sbpwv9" post-title="Locked Archive Thread" permalink="/r/help/comments/1sbpwv9/locked_archive_thread/" created-timestamp="2026-04-03T21:09:08.120000+0000" score="207" comment-count="809" upvote-ratio="0.99" award-count="0" is-locked="">
          <time datetime="2026-04-03T21:09:08.120Z"></time>
        </shreddit-post>
      </article>
      <article>
        <shreddit-post id="t3_promoted1" post-title="Promoted ad should be skipped" is-promoted=""></shreddit-post>
      </article>
    </shreddit-feed>
  </main>
</shreddit-app>
</body></html>`)
		}
	}))
	defer redditSrv.Close()

	redditSite, ok := sitespkg.BuiltinSite("reddit")
	if !ok {
		t.Fatal("missing built-in reddit declarative site")
	}
	runReadOnlySiteContract(t, readOnlyContract{
		Site:            redditSite,
		State:           &state,
		UnreadCount:     &unreadCount,
		ServerURL:       redditSrv.URL,
		WantHandle:      "Test_Reddit_User",
		WantNickname:    "u/Test_Reddit_User",
		WantCapsCount:   14,
		WantItems:       []social.Item{{ID: "t3_1xc3c9z"}, {ID: "t3_1sbpwv9"}},
		SearchKeyword:   "MCP Demo",
		WantSearchID:    "t3_1xc3c9z",
		DetailID:        "t3_1xc3c9z",
		WantDetailTitle: "Reddit MCP Demo Post",
		WantDetailPub:   "2026-10-21T23:52:20.372Z",
		WantDetailVis:   "公开可见",
		ExtraDetailID:   "t3_1sbpwv9",
		WantExtraStatus: "已锁定",
		StatsID:         "t3_1xc3c9z",
		WantStats:       map[string]string{"score": "1241", "comments": "358", "upvote_ratio": "96%", "awards": "7"},
	})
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
