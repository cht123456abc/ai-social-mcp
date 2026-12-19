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
func openGuide(site *rod.Page, platform, home, step string) (*rod.Page, error) {
	panel, err := site.Browser().Context(site.GetContext()).Page(proto.TargetCreateTarget{NewWindow: true})
	if err != nil {
		return nil, err
	}
	content := strings.NewReplacer("{{until}}", strconv.FormatInt(deadlineMillis(site.GetContext()), 10),
		"{{platform}}", html.EscapeString(strings.ReplaceAll(platform, "_", " ")), "{{step}}", step,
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

func showGuide(panel *rod.Page, step string) bool {
	v, err := panel.Timeout(time.Second).Eval(`step=> {
		if(location.href!=="about:blank" || typeof render!=="function") return false
		render(step)
		return true
	}`, step)
	return err == nil && v.Value.Bool()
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

func confirmLogin(ctx context.Context, site, panel *rod.Page, home, step string) string {
	previous := ""
	verify := step == "review"
	reviewPending := verify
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
			if reviewPending {
				return "", ""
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
		if reviewPending {
			if !showGuide(panel, "review") {
				return "guide_render_failed"
			}
			_, _ = panel.Activate()
			reviewPending = false
			continue
		}
		switch choice {
		case "navigated":
			return "guide_navigated"
		case "done":
			if step == "existing" {
				return "existing"
			}
			return "manual"
		case "recent":
			if step == "existing" {
				return "manual"
			}
		case "cancel":
			if verify {
				return "unconfirmed"
			}
			return "cancelled"
		}
		if !verify {
			code := loginEvidence(site, home)
			if step == "existing" && (choice == "need" || loginGate(code)) {
				step = "login"
				if !showGuide(panel, step) {
					return "guide_render_failed"
				}
			}
			if automaticLogin(code) && code == previous {
				return "auto"
			}
			previous = code
		}
		_ = Sleep(ctx, 450*time.Millisecond)
	}
	return "call_cancelled"
}

// Keep the post-login check on the supplied site, allowing the usual
// bare-host/www redirect. Never use the URL of an SSO intermediary as proof.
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

// Accept a visible sign-out control or a combination of private navigation
// controls. A public profile link, a directory or a prior registration alone
// proves nothing. Only the evidence category leaves the page.
func loginEvidence(p *rod.Page, home string) string {
	raw, err := MainFrameURL(p)
	u, parseErr := url.Parse(raw)
	if err != nil || parseErr != nil || !sameHome(u, home) {
		return "unavailable"
	}
	if code := ClassifyPath(u.EscapedPath()); code != "" {
		return code
	}
	v, err := p.Timeout(2 * time.Second).Eval(`() => {
  const visible=e=>e.checkVisibility({visibilityProperty:true,opacityProperty:true}) && e.getClientRects().length>0
  if ([...document.querySelectorAll('input[type=password]')].some(visible)) return 'login_required'
  const controls=document.querySelectorAll('a,button,[role=button],[role=link],[role=menuitem]')
  const label=e=>(e.getAttribute('aria-label')||e.title||e.querySelector('svg[aria-label]')?.getAttribute('aria-label')||
    e.querySelector('svg title')?.textContent||e.innerText||e.querySelector('img[alt]')?.alt||'').trim()
  const guest=/^(登录|登入|注册|註冊|sign in|log in|login|sign up|register)$/i
  const nav='nav,header,aside,[role=navigation],[role=banner],[role=menu],[role=menuitem]'
  let logout=false, profile=false, inbox=false, compose=false
  for (const e of controls) {
    if (!visible(e)) continue
    const name=label(e)
    if (guest.test(name)) return 'guest'
    if (e.matches(':disabled,[aria-disabled=true]') || e.closest('article,[role=article]')) continue
    const local=e.origin===location.origin
    if (e.matches('a[href]') && !local) continue
    const inNav=e.closest(nav)
    if ((inNav || e.matches('a[href*="logout"],a[href*="signout"]')) &&
        /^(退出登录|退出登录账号|登出|注销登录|log out|logout|sign out)$/i.test(name)) logout=true
    const icon=e.querySelector('svg')
    const personal=local && /^\/@[^/]+\/?$/.test(e.pathname)
    const avatar=local && e.querySelector('img') && /^\/[^/]+\/?$/.test(e.pathname)
    if ((avatar && /^(profile|your profile|个人主页|个人资料|個人檔案|我的主页)$/i.test(name)) ||
        (personal && /^(profile|个人主页|個人檔案|个人资料|主页)$/i.test(name)) ||
        (e.querySelector('img') && /^(my profile|my account|account menu|我的主页|我的账号|帐户菜单|账号菜单)$/i.test(name))) profile=true
    if (/^(activity|notifications|inbox|messages|direct messages|动态|动态消息|通知|消息|私信|收件箱)$/i.test(name) &&
        (inNav || icon || (local && /^\/(messages|activity|notifications|inbox)\/?$/.test(e.pathname)))) inbox=true
    if ((inNav || icon) && /^(create|create post|new post|compose|创建|新建|创建帖子|新帖子|創建|发帖|发布|新建帖子)$/i.test(name)) compose=true
    if (e.matches('[role=button],button') && /^(新建串文|建立串文|new thread|create thread)$/i.test(name)) compose=true
  }
  if (logout) return 'logout_control'
  return profile && inbox && compose ? 'account_navigation' : 'unconfirmed'
 }`)
	if err != nil {
		return "unavailable"
	}
	return v.Value.Str()
}

func loginGate(code string) bool {
	return code == RouteLogin || code == RouteVerification || code == "guest"
}

func automaticLogin(code string) bool {
	return code == "logout_control" || code == "account_navigation"
}

func (d *CDPDriver) Connect(ctx context.Context, home string, registered bool) social.Result {
	if h, ok := ConnectHome(home); !ok || h == "" || h != home || d.ExternalCDP != "" {
		return social.Fail("invalid_input", "connect", "仅支持本机隔离环境与官方 HTTPS 首页。")
	}
	return d.connect(ctx, home, true, registered, confirmLogin)
}

func (d *CDPDriver) connect(ctx context.Context, home string, headed, registered bool, confirm func(context.Context, *rod.Page, *rod.Page, string, string) string) (out social.Result) {
	if !d.mu.TryLock() {
		return social.Fail("busy", "connect", "浏览器正在使用。")
	}
	defer d.mu.Unlock()
	if d.Browser != nil {
		return social.Fail("busy", "connect", "请先结束该平台已有的浏览器操作并 release。")
	}
	start := time.Now()
	var loginWait, reviewWait time.Duration
	var restart time.Time
	metrics := map[string]any{"mode": "browser_only"}
	defer func() {
		d.Stop()
		metrics["login_wait_ms"] = loginWait.Milliseconds()
		metrics["review_wait_ms"] = reviewWait.Milliseconds()
		metrics["wait_ms"] = loginWait.Milliseconds() + reviewWait.Milliseconds()
		if !restart.IsZero() {
			metrics["verify_ms"] = (time.Since(restart) - reviewWait).Milliseconds()
		}
		out.Data = metrics
	}()
	// Prior Chrome state only permits asking about the opening screen.
	// It is never sufficient to verify login.
	_, statErr := os.Stat(filepath.Join(d.Root, d.Profile, "Local State"))
	history := statErr == nil
	// Only a previously verified registration can start with a silent check.
	// A fresh Chrome process must still show current, same-site login evidence.
	for _, phase := range []string{"check", "login", "reopen"} {
		check, verify := phase == "check", phase == "reopen"
		if check && !registered {
			continue
		}
		if ctx.Err() != nil {
			return social.Fail("cancelled", "connect", "接入已取消。")
		}
		if d.ensureStarted(headed && !check, true) != nil {
			return social.Fail("browser_unavailable", "connect", "无法启动独立浏览器，请检查 Chrome 或会话占用。")
		}
		p := d.Page.Context(ctx)
		var panel *rod.Page
		if verify {
			var err error
			panel, err = openGuide(p, d.platform, home, "checking")
			if err != nil {
				return social.Fail("browser_unavailable", "reopen", "无法打开登录引导窗口。")
			}
		}
		if p.Timeout(15*time.Second).Navigate(home) != nil {
			return social.Fail("unreachable", "connect", "无法打开官网。")
		}
		if !verify {
			metrics["open_ms"] = time.Since(start).Milliseconds()
		}
		if check {
			restart = time.Now()
		}
		_ = p.Timeout(4 * time.Second).WaitLoad()
		_ = Sleep(ctx, 450*time.Millisecond)
		code := loginEvidence(p, home)
		history = history && !loginGate(code)
		if code == "unconfirmed" || code == "unavailable" || code == "guest" || (verify && !automaticLogin(code)) {
			// Allow one bounded wait for delayed navigation controls.
			_ = Sleep(ctx, 750*time.Millisecond)
			code = loginEvidence(p, home)
		}
		if check {
			history = history && !loginGate(code)
			// Avoid accepting a stale navigation bar during hydration.
			if automaticLogin(code) && Sleep(ctx, 300*time.Millisecond) == nil && loginEvidence(p, home) == code {
				metrics["verification"] = code
				metrics["silent"] = true
				metrics["login_method"] = "silent"
				break
			}
			d.Stop()
			restart = time.Time{}
			continue
		}
		if verify && (code == RouteLogin || code == RouteVerification) {
			return social.Fail(code, "reopen", "重启后仍需登录或验证。")
		}
		if !automaticLogin(code) {
			step := "review"
			if !verify {
				step = "login"
				if history && code == "unconfirmed" {
					step = "existing"
				}
				var err error
				panel, err = openGuide(p, d.platform, home, step)
				if err != nil {
					return social.Fail("browser_unavailable", "connect", "无法打开登录引导窗口。")
				}
			}
			before := time.Now()
			method := confirm(ctx, p, panel, home, step)
			if verify {
				reviewWait = time.Since(before)
			} else {
				loginWait = time.Since(before)
			}
			switch method {
			case "manual", "existing", "auto":
				if !verify {
					metrics["login_method"] = method
				}
			default:
				advice := map[string]string{
					"cancelled":           "你已取消接入。",
					"unconfirmed":         "未能确认重新打开后仍已登录。",
					"site_unavailable":    "无法连接官网窗口，请检查窗口是否已关闭。",
					"guide_unavailable":   "无法连接引导窗口，请检查窗口是否已关闭。",
					"guide_navigated":     "引导窗口已跳转，接入已停止。",
					"guide_render_failed": "无法显示登录确认提示。",
					"guide_read_failed":   "无法读取引导窗口的确认结果。",
					"call_cancelled":      "接入调用已中断。",
				}
				return social.Fail(method, step, advice[method])
			}
			if method == "existing" && step == "existing" {
				restart = time.Now()
				verify = true
			}
			if verify {
				// Re-read the current site after a trusted click. No acceptance
				// on a different origin, a failed read, or an explicit login gate.
				code = loginEvidence(p, home)
				if code == "guest" {
					code = RouteLogin
				}
				if code == RouteLogin || code == RouteVerification {
					return social.Fail(code, step, "官网仍需登录或验证。")
				}
				if code != "unconfirmed" && !automaticLogin(code) {
					return social.Fail("unconfirmed", step, "无法确认官网当前的登录状态。")
				}
				metrics["verification"] = "user_confirmed"
			}
		} else if verify {
			metrics["verification"] = code
		} else {
			metrics["login_method"] = "auto"
		}
		if verify {
			if headed && showGuide(panel, "success") {
				_ = Sleep(ctx, 850*time.Millisecond)
			}
			break
		}
		restart = time.Now()
		d.Stop()
	}
	metrics["login"] = "verified"
	return social.Success()
}
