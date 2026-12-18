package browser

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

func TestValidateSmartURL(t *testing.T) {
	allowedCases := []struct {
		platform string
		url      string
	}{
		{"xiaohongshu", "https://www.xiaohongshu.com/explore"},
		{"xiaohongshu", "https://creator.xiaohongshu.com/publish/publish"},
		{"xiaohongshu:work", "https://creator.xiaohongshu.com/publish/publish"},
		{"douyin", "https://creator.douyin.com/creator-micro/home"},
		{"douyin:brand", "https://creator.douyin.com/creator-micro/home"},
		{"wechat_channels", "https://channels.weixin.qq.com/platform"},
		{"bilibili", "https://member.bilibili.com/platform/home"},
		{"bilibili:alt", "https://passport.bilibili.com/login"},
		{"bilibili", "https://passport.bilibili.com/login"},
		{"x", "https://x.com/home"},
		{"x", "https://twitter.com/i/flow/login"},
		{"x:alt", "https://pro.x.com/"},
		{"youtube", "https://studio.youtube.com/"},
		{"youtube", "https://www.youtube.com/watch?v=dQw4w9WgXcQ"},
		{"youtube", "https://youtu.be/dQw4w9WgXcQ"},
		{"youtube", "https://accounts.google.com/ServiceLogin"},
		{"youtube:alt", "https://studio.youtube.com/channel/UC123456789012"},
		{"reddit", "https://www.reddit.com/"},
		{"reddit", "https://old.reddit.com/r/golang/"},
		{"reddit", "https://i.redd.it/sample.png"},
		{"reddit", "https://accounts.google.com/ServiceLogin"},
		{"reddit:alt", "https://www.reddit.com/user/test_user/submitted/"},
		{"weibo", "https://creator.weibo.com/home"},
		{"x_new", "https://x.com/home"},
	}
	for _, tc := range allowedCases {
		if err := ValidateSmartURL(tc.platform, tc.url, false); err != nil {
			t.Fatalf("expected allowed (%s, %s), got error: %v", tc.platform, tc.url, err)
		}
	}

	blockedCases := []struct {
		platform string
		url      string
	}{
		// Built-in domain allowlist violations
		{"xiaohongshu", "https://example.com"},
		{"xiaohongshu", "https://evilxiaohongshu.com/explore"},
		{"xiaohongshu", "https://xiaohongshu.com.evil.com/explore"},
		{"xiaohongshu:work", "https://example.com"},
		{"bilibili", "https://douyin.com/"},
		{"bilibili:alt", "https://douyin.com/"},
		{"douyin", "https://member.bilibili.com/"},
		{"wechat_channels", "https://example.org/"},
		{"x", "https://example.com/"},
		{"x:alt", "https://bilibili.com/"},
		{"x", "https://evilx.com/home"},
		{"youtube", "https://example.com/"},
		{"youtube:alt", "https://x.com/home"},
		{"youtube", "https://evilyoutube.com/"},
		{"reddit", "https://example.com/"},
		{"reddit:alt", "https://x.com/home"},
		{"reddit", "https://evilreddit.com/"},
		// Scheme / credential / SSRF violations on extra platforms
		{"weibo", "file:///etc/passwd"},
		{"weibo", "javascript:alert(1)"},
		{"weibo", "chrome://settings"},
		{"weibo", "https://user:pass@creator.weibo.com/"},
		{"weibo", "http://localhost:8080/"},
		{"weibo", "http://sub.localhost/"},
		{"weibo", "http://printer.local/"},
		{"weibo", "http://meta.internal/"},
		{"weibo", "http://127.0.0.1:9222/json/version"},
		{"weibo", "http://10.0.0.1/"},
		{"weibo", "http://172.16.0.1/"},
		{"weibo", "http://192.168.1.1/"},
		{"weibo", "http://169.254.169.254/latest/meta-data/"},
		{"weibo", "http://100.64.0.1/"},
		{"weibo", "http://[::1]:8080/"},
	}
	for _, tc := range blockedCases {
		if err := ValidateSmartURL(tc.platform, tc.url, false); err == nil {
			t.Fatalf("expected blocked (%s, %s), got nil", tc.platform, tc.url)
		}
	}

	// Dynamic contract: every built-in platform in social.BuiltinPlatforms must
	// allow its VerifyHome and reject external domains automatically.
	for _, meta := range social.BuiltinPlatforms {
		if err := ValidateSmartURL(meta.Name, meta.VerifyHome, false); err != nil {
			t.Fatalf("built-in %s verify home %s blocked: %v", meta.Name, meta.VerifyHome, err)
		}
		if err := ValidateSmartURL(meta.Name+":alt", meta.VerifyHome, false); err != nil {
			t.Fatalf("built-in %s:alt verify home %s blocked: %v", meta.Name, meta.VerifyHome, err)
		}
		if err := ValidateSmartURL(meta.Name, "https://example.com/", false); err == nil {
			t.Fatalf("built-in %s unexpectedly allowed https://example.com/", meta.Name)
		}
	}
}

func TestSmartBrowserOfflineWorkflow(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if r.URL.Path == "/frame" {
			fmt.Fprint(w, `<!doctype html><html><body>
<button id="frame-btn" onclick="document.getElementById('frame-status').textContent='IFRAME_CLICKED'">FrameAction</button>
<div id="frame-status">waiting</div>
</body></html>`)
			return
		}
		fmt.Fprint(w, `<!doctype html><html><head><title>Smart Test</title></head><body style="height:2000px">
<h1>Creator Studio</h1>
<input id="title" type="text" placeholder="Enter title" />
<input id="secret" type="password" value="top-secret-password" />
<select id="vis"><option value="public">公开可见</option><option value="private">仅自己可见</option></select>
<input id="uploader" type="file" style="display:none" onchange="document.getElementById('upload-out').textContent=this.files[0]?.name||''" />
<button id="submit-btn" onclick="setTimeout(() => { document.getElementById('result').textContent = document.getElementById('title').value + '|' + document.getElementById('vis').value }, 150)">SaveDraft</button>
<div id="result">idle</div>
<div id="upload-out">no-file</div>
<iframe src="/frame" style="width:300px;height:120px"></iframe>
</body></html>`)
	}))
	defer srv.Close()

	root := t.TempDir()
	mediaDir := filepath.Join(root, "media")
	if err := os.MkdirAll(mediaDir, 0700); err != nil {
		t.Fatal(err)
	}
	sampleFile := filepath.Join(mediaDir, "cover.txt")
	if err := os.WriteFile(sampleFile, []byte("hello-media"), 0600); err != nil {
		t.Fatal(err)
	}
	outsideFile := filepath.Join(root, "outside.txt")
	if err := os.WriteFile(outsideFile, []byte("forbidden"), 0600); err != nil {
		t.Fatal(err)
	}

	s := New(root, "smart-test", os.Getenv("AI_SOCIAL_CHROME"))
	s.PlatformName = "demo"
	s.AllowLoopbackSmartURL = true
	defer s.Close()

	// Snapshot before open returns a clear validation error.
	pre := s.RunBrowser(t.Context(), social.Command{Scope: social.Scope{Platform: "demo"}, Op: "browser_snapshot"})
	if pre.Code != "invalid_input" {
		t.Fatalf("expected invalid_input before open, got %+v", pre)
	}

	// Open navigates SmartPage and returns a compact snapshot.
	opened := s.RunBrowser(t.Context(), social.Command{
		Scope:   social.Scope{Platform: "demo"},
		Op:      "browser_open",
		Browser: social.Browser{URL: srv.URL, Limit: 40},
	})
	if opened.Code != "" || opened.Data["title"] != "Smart Test" {
		t.Fatalf("open failed: %+v", opened)
	}
	// SmartPage must be distinct from the deterministic Page.
	if s.SmartPage == nil || s.Page == nil || s.SmartPage == s.Page {
		t.Fatalf("expected distinct SmartPage and Page")
	}

	elems, _ := opened.Data["elements"].([]any)
	findRef := func(match func(map[string]any) bool) string {
		for _, raw := range elems {
			m, _ := raw.(map[string]any)
			if match(m) {
				ref, _ := m["ref"].(string)
				return ref
			}
		}
		return ""
	}
	// Password value must be masked.
	pwRef := findRef(func(m map[string]any) bool { return m["type"] == "password" })
	if pwRef == "" {
		t.Fatalf("missing password element in snapshot: %+v", elems)
	}
	for _, raw := range elems {
		m, _ := raw.(map[string]any)
		if m["ref"] == pwRef && m["value"] != "***" {
			t.Fatalf("password value was not masked: %+v", m)
		}
	}
	titleRef := findRef(func(m map[string]any) bool { return m["placeholder"] == "Enter title" })
	visRef := findRef(func(m map[string]any) bool { return m["tag"] == "select" })
	btnRef := findRef(func(m map[string]any) bool { return m["text"] == "SaveDraft" })
	frameBtnRef := findRef(func(m map[string]any) bool { return m["text"] == "FrameAction" && m["frame"] == float64(1) })
	fileRef := findRef(func(m map[string]any) bool { return m["type"] == "file" && m["hidden"] == true })
	if titleRef == "" || visRef == "" || btnRef == "" || frameBtnRef == "" || fileRef == "" {
		t.Fatalf("missing expected refs title=%q vis=%q btn=%q frameBtn=%q file=%q elems=%+v", titleRef, visRef, btnRef, frameBtnRef, fileRef, elems)
	}

	// Type + select + click + wait(text)
	if r := s.RunBrowser(t.Context(), social.Command{
		Scope:   social.Scope{Platform: "demo"},
		Op:      "browser_act",
		Browser: social.Browser{Kind: "type", Ref: titleRef, Text: "HelloSmart"},
	}); r.Code != "" {
		t.Fatalf("type failed: %+v", r)
	}
	if r := s.RunBrowser(t.Context(), social.Command{
		Scope:   social.Scope{Platform: "demo"},
		Op:      "browser_act",
		Browser: social.Browser{Kind: "select", Ref: visRef, Text: "仅自己可见"},
	}); r.Code != "" {
		t.Fatalf("select failed: %+v", r)
	}
	if r := s.RunBrowser(t.Context(), social.Command{
		Scope:   social.Scope{Platform: "demo"},
		Op:      "browser_act",
		Browser: social.Browser{Kind: "click", Ref: btnRef},
	}); r.Code != "" {
		t.Fatalf("click failed: %+v", r)
	}
	w := s.RunBrowser(t.Context(), social.Command{
		Scope:   social.Scope{Platform: "demo"},
		Op:      "browser_wait",
		Browser: social.Browser{Text: "HelloSmart|private", WaitMS: 3000},
	})
	if w.Code != "" || w.Data["matched"] != true {
		t.Fatalf("wait failed: %+v", w)
	}

	// Click inside same-origin iframe using its snapshot ref.
	if r := s.RunBrowser(t.Context(), social.Command{
		Scope:   social.Scope{Platform: "demo"},
		Op:      "browser_act",
		Browser: social.Browser{Kind: "click", Ref: frameBtnRef},
	}); r.Code != "" {
		t.Fatalf("iframe click failed: %+v", r)
	}
	wFrame := s.RunBrowser(t.Context(), social.Command{
		Scope:   social.Scope{Platform: "demo"},
		Op:      "browser_wait",
		Browser: social.Browser{Text: "IFRAME_CLICKED", WaitMS: 2000},
	})
	if wFrame.Code != "" || wFrame.Data["matched"] != true {
		t.Fatalf("iframe click did not update text: %+v", wFrame)
	}

	// Scroll + Press
	if r := s.RunBrowser(t.Context(), social.Command{
		Scope:   social.Scope{Platform: "demo"},
		Op:      "browser_act",
		Browser: social.Browser{Kind: "scroll", DeltaY: 400},
	}); r.Code != "" {
		t.Fatalf("scroll failed: %+v", r)
	}
	if r := s.RunBrowser(t.Context(), social.Command{
		Scope:   social.Scope{Platform: "demo"},
		Op:      "browser_act",
		Browser: social.Browser{Kind: "press", KeyName: "Escape"},
	}); r.Code != "" {
		t.Fatalf("press failed: %+v", r)
	}

	// Upload guard rejects outside-media files and accepts valid media files.
	if r := s.RunBrowser(t.Context(), social.Command{
		Scope:   social.Scope{Platform: "demo", Confirm: true},
		Op:      "browser_act",
		Browser: social.Browser{Kind: "upload", Ref: fileRef, Files: []string{outsideFile}},
	}); r.Code != "invalid_asset" {
		t.Fatalf("expected invalid_asset for outside file, got %+v", r)
	}
	if r := s.RunBrowser(t.Context(), social.Command{
		Scope:   social.Scope{Platform: "demo", Confirm: true},
		Op:      "browser_act",
		Browser: social.Browser{Kind: "upload", Ref: fileRef, Files: []string{sampleFile}},
	}); r.Code != "" {
		t.Fatalf("valid upload failed: %+v", r)
	}
	snapAfter := s.RunBrowser(t.Context(), social.Command{Scope: social.Scope{Platform: "demo"}, Op: "browser_snapshot"})
	if snapAfter.Code != "" || !strings.Contains(fmt.Sprint(snapAfter.Data["text"]), "cover.txt") {
		t.Fatalf("upload filename missing in snapshot: %+v", snapAfter)
	}

	// Screenshot returns JPEG data URI.
	shot := s.RunBrowser(t.Context(), social.Command{Scope: social.Scope{Platform: "demo"}, Op: "browser_screenshot"})
	img, _ := shot.Data["image"].(string)
	if shot.Code != "" || !strings.HasPrefix(img, "data:image/jpeg;base64,") {
		t.Fatalf("unexpected screenshot: code=%s prefix=%q", shot.Code, img[:min(32, len(img))])
	}

	// Close closes only SmartPage while leaving the deterministic Page intact.
	closed := s.RunBrowser(t.Context(), social.Command{Scope: social.Scope{Platform: "demo"}, Op: "browser_close"})
	if closed.Code != "" || closed.Data["closed"] != true || s.SmartPage != nil || s.Page == nil {
		t.Fatalf("unexpected close state: %+v smart=%v page=%v", closed, s.SmartPage, s.Page)
	}
	if _, err := s.Page.Info(); err != nil {
		t.Fatalf("deterministic page was unexpectedly closed: %v", err)
	}
}
