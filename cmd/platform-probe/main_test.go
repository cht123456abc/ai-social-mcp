package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/cht123456abc/ai-social-mcp/internal/browser"
)

func TestParseOriginAndFilteredEnv(t *testing.T) {
	got, err := parseOrigin("https://member.bilibili.com/platform/home?a=1")
	if err != nil || got != "https://member.bilibili.com" {
		t.Fatalf("parseOrigin=%q err=%v", got, err)
	}
	for _, bad := range []string{"", "ftp://example.com", "not-a-url", "https://"} {
		if _, err := parseOrigin(bad); err == nil {
			t.Fatalf("expected error for %q", bad)
		}
	}

	t.Setenv("AI_SOCIAL_BILIBILI_WRITES", "1")
	t.Setenv("AI_SOCIAL_CHROME", "/custom/chrome")
	env := filteredEnv("AI_SOCIAL_BILIBILI_WRITES=0", "AI_SOCIAL_EXTRA_PLATFORMS=weibo")
	joined := strings.Join(env, "\n")
	if strings.Contains(joined, "AI_SOCIAL_BILIBILI_WRITES=1") {
		t.Fatal("stale AI_SOCIAL_BILIBILI_WRITES=1 leaked")
	}
	if !strings.Contains(joined, "AI_SOCIAL_CHROME=/custom/chrome") {
		t.Fatal("AI_SOCIAL_CHROME should be preserved")
	}
	if !strings.Contains(joined, "AI_SOCIAL_EXTRA_PLATFORMS=weibo") {
		t.Fatal("override missing")
	}
}

func TestProbeJSOfflineSanitization(t *testing.T) {
	t.Parallel()
	passportSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, `<!doctype html><html><body style="margin:0">
<div>扫码登录</div>
<div class="login-scan__qrcode" style="width:158px;height:158px"><img alt="Scan me!" width="140" height="140" src="data:image/gif;base64,R0lGODlhAQABAIAAAAAAAP///yH5BAEAAAAALAAAAAABAAEAAAIBRAA7"></div>
</body></html>`)
	}))
	defer passportSrv.Close()

	memberSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/platform/home":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			fmt.Fprint(w, `<!doctype html><html><body>
<div class="cc-header-v2__message"><div class="num" style="width:18px;height:14px">12</div></div>
<a href="/platform/upload-manager/article">视频管理</a>
</body></html>`)
		case "/x/web-interface/nav":
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"code":0,"data":{"isLogin":true,"mid":987654321,"uname":"SECRET_NAME"}}`)
		case "/platform/list":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			fmt.Fprint(w, `<!doctype html><html><body>
<div class="article-card">
  <a class="name" href="//www.bilibili.com/video/BV1SecretID99/">私密标题不应泄漏</a>
  <span class="date">2026年03月02日 13:24:52</span>
  <div class="view-stat" title="播放"><span class="icon-text">1234</span></div>
  <button class="more-btn">更多</button>
</div>
</body></html>`)
		case "/platform/upload":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			fmt.Fprint(w, `<!doctype html><html><body>
<div class="bcc-upload-wrapper"><input type="file" accept=".mp4,.mov"></div>
<input placeholder="请输入稿件标题">
<div contenteditable="true"></div>
<button>立即投稿</button>
</body></html>`)
		}
	}))
	defer memberSrv.Close()

	sess := browser.New(t.TempDir(), "probe-test", os.Getenv("AI_SOCIAL_CHROME"))
	if err := sess.Start(); err != nil {
		t.Fatal(err)
	}
	defer sess.Stop()

	// 1. Cross-origin login detection + QR widget extraction
	if err := sess.Page.Navigate(passportSrv.URL + "/login"); err != nil {
		t.Fatal(err)
	}
	sess.Page.MustWaitLoad()
	snap, err := evalLoginSnapshot(sess.Page, memberSrv.URL, "/platform/home", "")
	if err != nil {
		t.Fatal(err)
	}
	if snap.LoggedIn || !snap.CrossOrigin || !snap.HasLoginText || len(snap.QRWidgets) == 0 {
		t.Fatalf("unexpected cross-origin login snap: %+v", snap)
	}

	// 2. Authenticated home + API shape (must NOT leak raw mid/uname values)
	if err := sess.Page.Navigate(memberSrv.URL + "/platform/home"); err != nil {
		t.Fatal(err)
	}
	sess.Page.MustWaitLoad()
	snap, err = evalLoginSnapshot(sess.Page, memberSrv.URL, "/platform/home", "")
	if err != nil || !snap.LoggedIn {
		t.Fatalf("expected logged_in=true, got snap=%+v err=%v", snap, err)
	}
	home, err := evalProbePhase(sess.Page, "home", memberSrv.URL, "/platform/home", "")
	if err != nil || home["pathname"] != "/platform/home" {
		t.Fatalf("unexpected home probe: %+v err=%v", home, err)
	}
	apiShapes := evalAPIShapes(sess.Page, []string{memberSrv.URL + "/x/web-interface/nav"})
	apiJSON, _ := json.Marshal(apiShapes)
	if strings.Contains(string(apiJSON), "SECRET_NAME") || strings.Contains(string(apiJSON), "987654321") {
		t.Fatalf("API shape leaked raw values: %s", apiJSON)
	}
	if !strings.Contains(string(apiJSON), `"mid"`) || !strings.Contains(string(apiJSON), `"uname"`) {
		t.Fatalf("API shape missing expected keys: %s", apiJSON)
	}

	// 3. List probe (must mask BV IDs and raw date digits; never dump raw title)
	if err := sess.Page.Navigate(memberSrv.URL + "/platform/list"); err != nil {
		t.Fatal(err)
	}
	sess.Page.MustWaitLoad()
	lst, err := evalProbePhase(sess.Page, "list", memberSrv.URL, "/platform/home", "")
	if err != nil {
		t.Fatal(err)
	}
	lstJSON, _ := json.Marshal(lst)
	if strings.Contains(string(lstJSON), "BV1SecretID99") || strings.Contains(string(lstJSON), "私密标题不应泄漏") || strings.Contains(string(lstJSON), "2026年03月02日") {
		t.Fatalf("list probe leaked raw PII/ID/date: %s", lstJSON)
	}
	if !strings.Contains(string(lstJSON), "BV_MASKED") || !strings.Contains(string(lstJSON), "0000年00月00日 00:00:00") {
		t.Fatalf("list probe missing masked patterns: %s", lstJSON)
	}

	// 4. Upload probe
	if err := sess.Page.Navigate(memberSrv.URL + "/platform/upload"); err != nil {
		t.Fatal(err)
	}
	sess.Page.MustWaitLoad()
	up, err := evalProbePhase(sess.Page, "upload", memberSrv.URL, "/platform/home", "")
	if err != nil {
		t.Fatal(err)
	}
	upJSON, _ := json.Marshal(up)
	if !strings.Contains(string(upJSON), "bcc-upload-wrapper") || !strings.Contains(string(upJSON), "立即投稿") {
		t.Fatalf("upload probe missing expected controls: %s", upJSON)
	}
}

func TestProbeDynamicListSelectorAndEmptyDiagnostics(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		switch r.URL.Path {
		case "/home":
			fmt.Fprint(w, `<!doctype html><html><body>
<a data-testid="AppTabBar_Profile_Link" href="/SecretHandle99">Profile</a>
<a data-testid="External_Link" href="https://evil.example.com/pwn">Ext</a>
<article data-testid="tweet">
  <a href="/SecretAuthor/status/1999999999999"><time datetime="2026-12-18T06:00:00.000Z">1h</time></a>
  <button data-testid="like" aria-label="123 Likes">123</button>
</article>
</body></html>`)
		case "/SecretHandle99":
			fmt.Fprint(w, `<!doctype html><html><body>
<div data-testid="primaryColumn">
  <div data-testid="UserAvatar-Container-SecretHandle99"></div>
  <div data-testid="UserName">Secret Name</div>
  <div data-testid="cellInnerDiv"><div data-testid="UserCell">Rec</div></div>
</div></body></html>`)
		}
	}))
	defer srv.Close()

	sess := browser.New(t.TempDir(), "probe-dyn-test", os.Getenv("AI_SOCIAL_CHROME"))
	if err := sess.Start(); err != nil {
		t.Fatal(err)
	}
	defer sess.Stop()

	if err := sess.Page.Navigate(srv.URL + "/home"); err != nil {
		t.Fatal(err)
	}
	sess.Page.MustWaitLoad()

	// 1. Dynamic selector resolves same-origin href and rejects cross-origin href
	got := resolveListURL(sess.Page, srv.URL, `a[data-testid="AppTabBar_Profile_Link"]`)
	if got != srv.URL+"/SecretHandle99" {
		t.Fatalf("resolveListURL=%q", got)
	}
	if bad := resolveListURL(sess.Page, srv.URL, `a[data-testid="External_Link"]`); bad != "" {
		t.Fatalf("expected cross-origin selector rejected, got %q", bad)
	}

	// 2. Home probe captures sanitized feed_cards without leaking author or status ID
	home, err := evalProbePhase(sess.Page, "home", srv.URL, "/home", "")
	if err != nil {
		t.Fatal(err)
	}
	homeJSON, _ := json.Marshal(home)
	if strings.Contains(string(homeJSON), "SecretAuthor") || strings.Contains(string(homeJSON), "1999999999999") {
		t.Fatalf("home feed_cards leaked PII: %s", homeJSON)
	}
	if !strings.Contains(string(homeJSON), "HANDLE_MASKED/status/NUM_MASKED") {
		t.Fatalf("home feed_cards missing masked status pattern: %s", homeJSON)
	}

	// 3. Dynamic empty list page emits masked empty_diagnostics and masks dynamic pathname
	if err := sess.Page.Navigate(got); err != nil {
		t.Fatal(err)
	}
	sess.Page.MustWaitLoad()
	lst, err := evalProbePhase(sess.Page, "list", srv.URL, "/home", "")
	if err != nil {
		t.Fatal(err)
	}
	maskDynamicListPaths(lst)
	lstJSON, _ := json.Marshal(lst)
	if strings.Contains(string(lstJSON), "SecretHandle99") || strings.Contains(string(lstJSON), "Secret Name") {
		t.Fatalf("dynamic list leaked handle/name: %s", lstJSON)
	}
	if !strings.Contains(string(lstJSON), "UserAvatar-Container-MASKED") || !strings.Contains(string(lstJSON), "DYNAMIC_PATH_MASKED") {
		t.Fatalf("missing masked diagnostics/pathname: %s", lstJSON)
	}
}

func TestProbeWebComponentsAndHiddenProgressbar(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		switch r.URL.Path {
		case "/channel/UCSecretChannel999":
			fmt.Fprint(w, `<!doctype html><html><body>
<script>window.ytcfg = {data_: {CHANNEL_ID: "UCSecretChannel999", LOGGED_IN: true}};</script>
<ytcp-inbox-trigger style="display:inline-block;width:40px;height:40px"><ytcp-icon-button aria-label="通知" style="display:inline-block;width:40px;height:40px"></ytcp-icon-button></ytcp-inbox-trigger>
<ytcp-navigation-drawer style="display:block"><div id="entity-name">Secret Channel</div><a href="/channel/UCSecretChannel999/videos/upload">内容</a></ytcp-navigation-drawer>
</body></html>`)
		case "/channel/UCSecretChannel999/videos/upload":
			fmt.Fprint(w, `<!doctype html><html><body>
<tp-yt-paper-progress hidden></tp-yt-paper-progress>
<ytcp-video-section-content id="video-list" style="display:block">
  <ytcp-table-header style="display:block"><h3>视频</h3><h3>公开范围</h3><button>日期</button></ytcp-table-header>
  <div class="no-content" style="display:block"><div class="no-content-header">没有可显示的内容</div></div>
</ytcp-video-section-content>
</body></html>`)
		}
	}))
	defer srv.Close()

	sess := browser.New(t.TempDir(), "probe-wc-test", os.Getenv("AI_SOCIAL_CHROME"))
	if err := sess.Start(); err != nil {
		t.Fatal(err)
	}
	defer sess.Stop()

	if err := sess.Page.Navigate(srv.URL + "/channel/UCSecretChannel999"); err != nil {
		t.Fatal(err)
	}
	sess.Page.MustWaitLoad()

	home, err := evalProbePhase(sess.Page, "home", srv.URL, "/", "")
	if err != nil {
		t.Fatal(err)
	}
	homeJSON, _ := json.Marshal(home)
	if strings.Contains(string(homeJSON), "UCSecretChannel999") || strings.Contains(string(homeJSON), "Secret Channel") {
		t.Fatalf("home probe leaked channel ID or name: %s", homeJSON)
	}
	if !strings.Contains(string(homeJSON), "/channel/UC_MASKED") || !strings.Contains(string(homeJSON), `"has_ytcfg_channel_id":true`) || !strings.Contains(string(homeJSON), "ytcp-inbox-trigger") {
		t.Fatalf("home probe missing Web Components / global_flags clues: %s", homeJSON)
	}

	if err := sess.Page.Navigate(srv.URL + "/channel/UCSecretChannel999/videos/upload"); err != nil {
		t.Fatal(err)
	}
	sess.Page.MustWaitLoad()
	lst, err := evalProbePhase(sess.Page, "list", srv.URL, "/", "")
	if err != nil {
		t.Fatal(err)
	}
	lstJSON, _ := json.Marshal(lst)
	if strings.Contains(string(lstJSON), "UCSecretChannel999") {
		t.Fatalf("list probe leaked channel ID: %s", lstJSON)
	}
	if !strings.Contains(string(lstJSON), `"has_progressbar":false`) || !strings.Contains(string(lstJSON), `"has_empty_state":true`) || !strings.Contains(string(lstJSON), "ytcp-video-section-content") || !strings.Contains(string(lstJSON), `"公开范围"`) {
		t.Fatalf("list probe missing hidden-progressbar filtering or Web Components empty_diagnostics: %s", lstJSON)
	}
}
