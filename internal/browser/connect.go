package browser

import (
	"context"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/social"
	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/proto"
)

// ConnectHome accepts only public HTTPS homepages. Never store login links,
// query parameters, account paths or redirected URLs in the registry.
func ConnectHome(raw string) (string, bool) {
	if raw == "" {
		return "", true
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || (u.Path != "" && u.Path != "/") || u.RawPath != "" || strings.ContainsAny(raw, "?#") || (u.Port() != "" && u.Port() != "443") {
		return "", false
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if !strings.Contains(host, ".") || isPrivateOrLocalHost(host) || len(host) > 253 {
		return "", false
	}
	for _, label := range strings.Split(host, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return "", false
		}
		for _, c := range label {
			if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-') {
				return "", false
			}
		}
	}
	// Chrome accepts several numeric spellings of IPv4 hosts.
	tld := host[strings.LastIndexByte(host, '.')+1:]
	if tld[0] < 'a' || tld[0] > 'z' {
		return "", false
	}
	return "https://" + host + "/", true
}

// The isolated browser starts with one page. Track additional sign-in tabs
// so closing a popup alone cannot complete setup. A dropped connection is
// not evidence that Chrome closed the last page.
func waitForClose(site *rod.Page, events <-chan *rod.Message) bool {
	pages := map[proto.TargetTargetID]bool{site.TargetID: true}
	for msg := range events {
		var created proto.TargetTargetCreated
		var destroyed proto.TargetTargetDestroyed
		var crashed proto.TargetTargetCrashed
		switch {
		case msg.Load(&created):
			if created.TargetInfo.Type == "page" && created.TargetInfo.Subtype == "" {
				pages[created.TargetInfo.TargetID] = true
			}
		case msg.Load(&crashed):
			if pages[crashed.TargetID] {
				return false
			}
		case msg.Load(&destroyed):
			delete(pages, destroyed.TargetID)
			if len(pages) == 0 {
				return site.GetContext().Err() == nil
			}
		}
	}
	return false
}

func (d *CDPDriver) Connect(ctx context.Context, home string, allowReuse bool) social.Result {
	if h, ok := ConnectHome(home); !ok || h == "" || h != home || d.ExternalCDP != "" {
		return social.Fail("invalid_input", "connect", "仅支持本机隔离环境与官方 HTTPS 首页。")
	}
	return d.connect(ctx, home, true, allowReuse, waitForClose)
}

func (d *CDPDriver) connect(ctx context.Context, home string, headed, allowReuse bool, wait func(*rod.Page, <-chan *rod.Message) bool) (out social.Result) {
	if !d.mu.TryLock() {
		return social.Fail("busy", "connect", "浏览器正在使用。")
	}
	defer d.mu.Unlock()
	// Local State marks an initialized Chrome directory. Never read its
	// contents or infer whether a website will accept the saved login.
	hasProfile := func() bool {
		info, err := os.Stat(filepath.Join(d.Root, d.Profile, "Local State"))
		return err == nil && info.Mode().IsRegular()
	}
	metrics := map[string]any{"mode": "browser_only", "wait_ms": int64(0)}
	defer func() { out.Data = metrics }()
	if allowReuse && hasProfile() {
		metrics["connected"] = true
		metrics["reused"] = true
		return social.Success()
	}
	if d.Browser != nil {
		return social.Fail("busy", "connect", "请先结束该平台已有的浏览器操作并 release。")
	}
	start := time.Now()
	if d.ensureStarted(headed, true) != nil {
		return social.Fail("browser_unavailable", "connect", "无法启动独立浏览器，请检查 Chrome 或会话占用。")
	}
	defer func() {
		if d.Browser != nil {
			d.Stop()
		}
	}()
	site := d.Page.Context(ctx)
	events := d.Browser.Context(ctx).Event()
	if site.Timeout(15*time.Second).Navigate(home) != nil {
		return social.Fail("unreachable", "connect", "无法打开官网。")
	}
	metrics["open_ms"] = time.Since(start).Milliseconds()
	before := time.Now()
	closed := wait(site, events)
	metrics["wait_ms"] = time.Since(before).Milliseconds()
	if !closed {
		return social.Fail("browser_unavailable", "connect", "未收到浏览器正常关窗信号。")
	}
	d.Stop()
	if !hasProfile() {
		return social.Fail("profile_unavailable", "connect", "未找到保存的 Chrome 环境。")
	}
	metrics["connected"] = true
	return social.Success()
}
