package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/proto"
)

//go:embed probe.js
var probeLib string

type probeConfig struct {
	bin          string
	platform     string
	builtin      bool
	homeURL      string
	listURL      string
	listSelector string
	uploadURL    string
	apiURLs      []string
	cookieName   string
	headed       bool
	loginTimeout time.Duration
	settle       time.Duration
}

type loginSnapshot struct {
	Origin       string           `json:"origin"`
	Pathname     string           `json:"pathname"`
	CrossOrigin  bool             `json:"cross_origin"`
	HasLoginText bool             `json:"has_login_text"`
	HasLoginPath bool             `json:"has_login_path"`
	HasVerify    bool             `json:"has_verify"`
	CookieOK     bool             `json:"cookie_ok"`
	LoggedIn     bool             `json:"logged_in"`
	QRWidgets    []map[string]any `json:"qr_widgets,omitempty"`
}

type probeReport struct {
	Platform    string         `json:"platform"`
	Mode        string         `json:"mode"`
	Stage1Check map[string]any `json:"stage1_check,omitempty"`
	Login       loginSnapshot  `json:"login"`
	Home        map[string]any `json:"home,omitempty"`
	APIShapes   map[string]any `json:"api_shapes,omitempty"`
	List        map[string]any `json:"list,omitempty"`
	Upload      map[string]any `json:"upload,omitempty"`
}

func parseOrigin(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", fmt.Errorf("invalid http(s) URL %q", raw)
	}
	return u.Scheme + "://" + u.Host, nil
}

func evalProbePhase(page *rod.Page, phase, homeOrigin, homePath, cookieName string) (map[string]any, error) {
	script := fmt.Sprintf(`(phase, homeOrigin, homePath, cookieName) => { %s; return runProbeJS(phase, homeOrigin, homePath, cookieName) }`, probeLib)
	v, err := page.Timeout(15*time.Second).Eval(script, phase, homeOrigin, homePath, cookieName)
	if err != nil {
		return nil, err
	}
	var out map[string]any
	if err := v.Value.Unmarshal(&out); err != nil {
		return nil, err
	}
	return out, nil
}

func evalLoginSnapshot(page *rod.Page, homeOrigin, homePath, cookieName string) (loginSnapshot, error) {
	script := fmt.Sprintf(`(phase, homeOrigin, homePath, cookieName) => { %s; return runProbeJS(phase, homeOrigin, homePath, cookieName) }`, probeLib)
	v, err := page.Timeout(10*time.Second).Eval(script, "login", homeOrigin, homePath, cookieName)
	if err != nil {
		return loginSnapshot{}, err
	}
	var snap loginSnapshot
	if err := v.Value.Unmarshal(&snap); err != nil {
		return loginSnapshot{}, err
	}
	return snap, nil
}

func evalAPIShapes(page *rod.Page, urls []string) map[string]any {
	if len(urls) == 0 {
		return nil
	}
	v, err := page.Timeout(15*time.Second).Eval(`async urls => {
		const out = {}
		for (const u of urls) {
			try {
				const r = await fetch(u, {credentials: 'include'})
				const j = await r.json()
				out[u] = {
					status: r.status,
					code: j.code,
					keys: j.data && typeof j.data === 'object' ? Object.keys(j.data).slice(0, 25) : null,
					has_login_flag: typeof j.data?.isLogin === 'boolean' ? j.data.isLogin : undefined
				}
			} catch (e) {
				out[u] = {error: String(e).slice(0, 120)}
			}
		}
		return out
	}`, urls)
	if err != nil {
		return map[string]any{"error": err.Error()}
	}
	var out map[string]any
	if v.Value.Unmarshal(&out) != nil {
		return nil
	}
	return out
}

func resolveListURL(page *rod.Page, homeOrigin, selector string) string {
	selector = strings.TrimSpace(selector)
	if selector == "" {
		return ""
	}
	v, err := page.Timeout(8*time.Second).Eval(`(sel, homeOrigin) => {
		const el = document.querySelector(sel)
		const href = el?.getAttribute('href') || ''
		if (!href) return ''
		try {
			const u = new URL(href, location.href)
			return u.origin === homeOrigin ? u.href : ''
		} catch {
			return ''
		}
	}`, selector, homeOrigin)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(v.Value.Str())
}

func waitForVisibleProgressbarDone(page *rod.Page, maxWait time.Duration) {
	deadline := time.Now().Add(maxWait)
	for time.Now().Before(deadline) {
		v, err := page.Timeout(3 * time.Second).Eval(`() => {
			return [...document.querySelectorAll('[role="progressbar"],tp-yt-paper-progress')].some(e =>
				e.getClientRects().length > 0 && !e.hidden && e.getAttribute('aria-hidden') !== 'true'
			)
		}`)
		if err != nil || !v.Value.Bool() {
			return
		}
		time.Sleep(350 * time.Millisecond)
	}
}

func maskDynamicListPaths(report map[string]any) {
	if report == nil {
		return
	}
	report["pathname"] = "/DYNAMIC_PATH_MASKED"
	if docs, ok := report["docs"].([]any); ok {
		for _, item := range docs {
			if m, ok := item.(map[string]any); ok {
				m["pathname"] = "/DYNAMIC_PATH_MASKED"
			}
		}
	}
}

func runProbe(args []string) error {
	fs := flag.NewFlagSet("probe", flag.ContinueOnError)
	var cfg probeConfig
	var rawAPIs string
	fs.StringVar(&cfg.bin, "bin", "./bin/ai-social-mcp", "path to ai-social-mcp binary")
	fs.StringVar(&cfg.platform, "platform", "", "platform slug (e.g. weibo, bilibili)")
	fs.BoolVar(&cfg.builtin, "builtin", false, "probe an already built-in platform instead of AI_SOCIAL_EXTRA_PLATFORMS")
	fs.StringVar(&cfg.homeURL, "home", "", "creator center home URL")
	fs.StringVar(&cfg.listURL, "list", "", "optional content management list URL")
	fs.StringVar(&cfg.listSelector, "list-selector", "", "optional CSS selector on home page whose same-origin href locates the dynamic profile/list page")
	fs.StringVar(&cfg.uploadURL, "upload", "", "optional upload page URL")
	fs.StringVar(&rawAPIs, "api", "", "optional comma-separated read-only JSON API URLs to inspect key shapes")
	fs.StringVar(&cfg.cookieName, "cookie", "", "optional non-secret cookie name confirming authenticated session")
	fs.BoolVar(&cfg.headed, "headed", false, "open headed Chrome window to allow manual QR login")
	fs.DurationVar(&cfg.loginTimeout, "login-timeout", 4*time.Minute, "max wait for manual login when -headed is set")
	fs.DurationVar(&cfg.settle, "settle", 3*time.Second, "settle delay after each navigation")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if strings.TrimSpace(cfg.platform) == "" || strings.TrimSpace(cfg.homeURL) == "" {
		return errors.New("-platform and -home are required")
	}
	homeOrigin, err := parseOrigin(cfg.homeURL)
	if err != nil {
		return fmt.Errorf("-home: %w", err)
	}
	parsedHome, _ := url.Parse(strings.TrimSpace(cfg.homeURL))
	homePath := parsedHome.Path
	if homePath == "" {
		homePath = "/"
	}
	for _, u := range []string{cfg.listURL, cfg.uploadURL} {
		if u != "" {
			if _, err := parseOrigin(u); err != nil {
				return err
			}
		}
	}
	for _, raw := range strings.Split(rawAPIs, ",") {
		if s := strings.TrimSpace(raw); s != "" {
			if _, err := parseOrigin(s); err != nil {
				return fmt.Errorf("-api: %w", err)
			}
			cfg.apiURLs = append(cfg.apiURLs, s)
		}
	}

	timeout := 2 * time.Minute
	if cfg.headed {
		timeout += cfg.loginTimeout
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	overrides := []string{"AI_SOCIAL_CDP=1"}
	if !cfg.builtin {
		overrides = append(overrides, "AI_SOCIAL_EXTRA_PLATFORMS="+cfg.platform)
	}
	sess, err := connectMCP(ctx, cfg.bin, filteredEnv(overrides...))
	if err != nil {
		return fmt.Errorf("connect mcp: %w", err)
	}
	defer sess.Close()

	defer func() {
		rctx, rcancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer rcancel()
		_, _, _ = callTool(rctx, sess, "social_account", map[string]any{"platform": cfg.platform, "action": "release"})
	}()

	report := probeReport{Platform: cfg.platform, Mode: "browser_only"}
	if cfg.builtin {
		report.Mode = "builtin"
	} else {
		ins, dur, err := callTool(ctx, sess, "social_inspect", map[string]any{"platform": cfg.platform})
		if err != nil {
			return err
		}
		lst, _, err := callTool(ctx, sess, "social_posts", map[string]any{"platform": cfg.platform, "account": "probe_acc", "action": "list"})
		if err != nil {
			return err
		}
		report.Stage1Check = map[string]any{
			"inspect_ms":       dur.Milliseconds(),
			"source":           ins["source"],
			"mode":             ins["data"].(map[string]any)["mode"],
			"unsupported_code": lst["code"],
		}
	}

	cdpRes, _, err := callTool(ctx, sess, "social_account", map[string]any{
		"platform": cfg.platform,
		"action":   "cdp",
		"headed":   cfg.headed,
	})
	if err != nil {
		return err
	}
	data, _ := cdpRes["data"].(map[string]any)
	wsURL, _ := data["ws_url"].(string)
	if wsURL == "" {
		return fmt.Errorf("cdp handoff failed: %+v", cdpRes)
	}

	browser := rod.New().ControlURL(wsURL).NoDefaultDevice()
	if err := browser.Connect(); err != nil {
		return fmt.Errorf("cdp connect: %w", err)
	}
	page, err := browser.Page(proto.TargetCreateTarget{})
	if err != nil {
		return fmt.Errorf("create tab: %w", err)
	}
	defer page.Close()
	if ver, err := browser.Version(); err == nil && strings.Contains(ver.UserAgent, "HeadlessChrome/") {
		_ = page.SetUserAgent(&proto.NetworkSetUserAgentOverride{
			UserAgent:      strings.ReplaceAll(ver.UserAgent, "HeadlessChrome/", "Chrome/"),
			AcceptLanguage: "zh-CN,zh;q=0.9,en;q=0.8",
		})
	}
	if err := page.Timeout(30 * time.Second).Navigate(cfg.homeURL); err != nil {
		return fmt.Errorf("open home: %w", err)
	}

	// Always settle before checking login state so initial 302 redirects finish first.
	time.Sleep(cfg.settle)
	snap, err := evalLoginSnapshot(page, homeOrigin, homePath, cfg.cookieName)
	if err != nil {
		return fmt.Errorf("inspect login: %w", err)
	}
	report.Login = snap

	if !snap.LoggedIn && cfg.headed && cfg.loginTimeout > 0 {
		fmt.Fprintf(os.Stderr, "WAITING_LOGIN: complete login in opened window (timeout %s)...\n", cfg.loginTimeout)
		deadline := time.Now().Add(cfg.loginTimeout)
		for time.Now().Before(deadline) && ctx.Err() == nil {
			time.Sleep(1 * time.Second)
			cur, err := evalLoginSnapshot(page, homeOrigin, homePath, cfg.cookieName)
			if err == nil && cur.LoggedIn {
				snap = cur
				time.Sleep(cfg.settle)
				break
			}
		}
		report.Login.LoggedIn = snap.LoggedIn
	}

	if snap.LoggedIn {
		if home, err := evalProbePhase(page, "home", homeOrigin, homePath, cfg.cookieName); err == nil {
			report.Home = home
		}
		report.APIShapes = evalAPIShapes(page, cfg.apiURLs)
		targetList := cfg.listURL
		dynamicList := false
		if targetList == "" && cfg.listSelector != "" {
			targetList = resolveListURL(page, homeOrigin, cfg.listSelector)
			dynamicList = targetList != ""
		}
		if targetList != "" {
			if page.Timeout(15*time.Second).Navigate(targetList) == nil {
				time.Sleep(cfg.settle)
				waitForVisibleProgressbarDone(page, 8*time.Second)
				if lst, err := evalProbePhase(page, "list", homeOrigin, homePath, cfg.cookieName); err == nil {
					if dynamicList {
						maskDynamicListPaths(lst)
					}
					report.List = lst
				}
			}
		}
		if cfg.uploadURL != "" {
			if page.Timeout(15*time.Second).Navigate(cfg.uploadURL) == nil {
				time.Sleep(cfg.settle)
				if up, err := evalProbePhase(page, "upload", homeOrigin, homePath, cfg.cookieName); err == nil {
					report.Upload = up
				}
			}
		}
	}

	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(report)
}
