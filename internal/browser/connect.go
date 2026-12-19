package browser

import (
	"context"
	_ "embed"
	"html"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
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

//go:embed connect.html
var connectHTML string

// Keep the controls outside the website. Use the guide's own screen data,
// including the available work area on displays with a nonzero origin.
func openGuide(site *rod.Page, platform, home string) (*rod.Page, error) {
	panel, err := site.Browser().Context(site.GetContext()).Page(proto.TargetCreateTarget{NewWindow: true})
	if err != nil {
		return nil, err
	}
	content := strings.NewReplacer("{{until}}", strconv.FormatInt(deadlineMillis(site.GetContext()), 10),
		"{{platform}}", html.EscapeString(strings.ReplaceAll(platform, "_", " ")),
		"{{home}}", html.EscapeString(strings.TrimSuffix(strings.TrimPrefix(home, "https://"), "/"))).Replace(connectHTML)
	if err := panel.SetDocumentContent(content); err != nil {
		return nil, err
	}
	screen, err := panel.Eval(`()=>[screen.availLeft,screen.availTop,screen.availWidth,screen.availHeight]`)
	if err == nil {
		v := screen.Value
		x, y, w, h := v.Get("0").Int(), v.Get("1").Int(), v.Get("2").Int(), v.Get("3").Int()
		// Chrome on macOS enforces a 500px minimum and may start maximized.
		const width = 500
		if w > 0 && h > 0 {
			if room := w - width - 10; room >= 540 {
				_ = site.SetWindow(&proto.BrowserBounds{WindowState: proto.BrowserWindowStateNormal})
				_ = site.SetWindow(&proto.BrowserBounds{Left: &x, Top: &y, Width: &room, Height: &h})
			}
			_ = panel.SetWindow(&proto.BrowserBounds{WindowState: proto.BrowserWindowStateNormal})
			_ = panel.SetWindow(&proto.BrowserBounds{Left: new(x + max(0, w-width)), Top: &y, Width: new(width), Height: new(min(h, 450))})
		}
	}
	_, _ = panel.Activate()
	return panel, nil
}

func deadlineMillis(ctx context.Context) int64 {
	if deadline, ok := ctx.Deadline(); ok {
		return deadline.UnixMilli()
	}
	return 0
}

// Retry only transient reads, never a user's decision or a changed guide URL.
func readGuide(ctx context.Context, read func(context.Context) (string, string)) (string, string) {
	for attempt := 0; ; attempt++ {
		if ctx.Err() != nil {
			return "", "call_cancelled"
		}
		poll, cancel := context.WithTimeout(ctx, 2*time.Second)
		choice, problem := read(poll)
		cancel()
		if problem == "" || problem == "guide_navigated" || attempt == 2 {
			return choice, problem
		}
		_ = Sleep(ctx, 250*time.Millisecond)
	}
}

func waitForCompletion(ctx context.Context, site, panel *rod.Page) string {
	for ctx.Err() == nil {
		choice, problem := readGuide(ctx, func(poll context.Context) (string, string) {
			// Rod's Page.Info uses the browser context, not Page.Timeout.
			if _, err := (proto.TargetGetTargetInfo{TargetID: site.TargetID}).Call(site.Browser().Context(poll)); err != nil {
				return "", "site_unavailable"
			}
			info, err := (proto.TargetGetTargetInfo{TargetID: panel.TargetID}).Call(panel.Browser().Context(poll))
			if err != nil || info.TargetInfo == nil {
				return "", "guide_unavailable"
			}
			if info.TargetInfo.URL != "about:blank" {
				return "", "guide_navigated"
			}
			value, err := panel.Context(poll).Eval(`()=> {
				if (location.href!=="about:blank") return "navigated"
				if (!document.querySelector("#done")) return "missing"
				return document.body.dataset.choice || ""
			}`)
			if err != nil || value.Value.Str() == "missing" {
				return "", "guide_read_failed"
			}
			return value.Value.Str(), ""
		})
		if problem != "" {
			return problem
		}
		switch choice {
		case "navigated":
			return "guide_navigated"
		case "done":
			return ""
		case "cancel":
			return "cancelled"
		}
		_ = Sleep(ctx, 300*time.Millisecond)
	}
	return "call_cancelled"
}

// Keep completion on the official site, allowing a bare-host/www redirect.
func sameHome(u *url.URL, home string) bool {
	if u.User != nil {
		return false
	}
	origin := u.Scheme + "://" + u.Host + "/"
	if origin == home {
		return true
	}
	base := strings.TrimPrefix(strings.TrimPrefix(home, "https://"), "www.")
	return u.Scheme == "https" && strings.TrimPrefix(u.Host, "www.")+"/" == base
}

func (d *CDPDriver) Connect(ctx context.Context, home string, allowReuse bool) social.Result {
	if h, ok := ConnectHome(home); !ok || h == "" || h != home || d.ExternalCDP != "" {
		return social.Fail("invalid_input", "connect", "仅支持本机隔离环境与官方 HTTPS 首页。")
	}
	return d.connect(ctx, home, true, allowReuse, waitForCompletion)
}

func (d *CDPDriver) connect(ctx context.Context, home string, headed, allowReuse bool, wait func(context.Context, *rod.Page, *rod.Page) string) (out social.Result) {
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
	if site.Timeout(15*time.Second).Navigate(home) != nil {
		return social.Fail("unreachable", "connect", "无法打开官网。")
	}
	panel, err := openGuide(site, d.platform, home)
	if err != nil {
		return social.Fail("browser_unavailable", "connect", "无法打开接入窗口。")
	}
	metrics["open_ms"] = time.Since(start).Milliseconds()
	before := time.Now()
	problem := wait(ctx, site, panel)
	metrics["wait_ms"] = time.Since(before).Milliseconds()
	if problem != "" {
		advice := map[string]string{
			"cancelled":         "你已取消接入。",
			"site_unavailable":  "无法连接官网窗口，请检查窗口是否已关闭。",
			"guide_unavailable": "无法连接引导窗口，请检查窗口是否已关闭。",
			"guide_navigated":   "引导窗口已跳转，接入已停止。",
			"guide_read_failed": "无法读取引导窗口的确认结果。",
			"call_cancelled":    "接入调用已中断。",
		}
		return social.Fail(problem, "connect", advice[problem])
	}
	raw, err := MainFrameURL(site)
	u, parseErr := url.Parse(raw)
	if err != nil || parseErr != nil || !sameHome(u, home) {
		return social.Fail("unconfirmed", "connect", "请返回官网后再完成接入。")
	}
	d.Stop()
	if !hasProfile() {
		return social.Fail("profile_unavailable", "connect", "未找到保存的 Chrome 环境。")
	}
	metrics["connected"] = true
	return social.Success()
}
