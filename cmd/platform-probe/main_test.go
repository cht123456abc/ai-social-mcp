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
