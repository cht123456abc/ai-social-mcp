package onboard

import (
	_ "embed"
	"encoding/json"
	"flag"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/browser"
	specpkg "github.com/cht123456abc/ai-social-mcp/sites"
	"github.com/go-rod/rod"
)

//go:embed capture.js
var captureJS string

type warmState struct {
	Platform  string    `json:"platform"`
	WSURL     string    `json:"ws_url"`
	ExpiresAt time.Time `json:"expires_at"`
}

type captureReport struct {
	Platform   string         `json:"platform"`
	DurationMS int64          `json:"duration_ms"`
	Login      map[string]any `json:"login"`
	Home       map[string]any `json:"home,omitempty"`
	APIShapes  map[string]any `json:"api_shapes,omitempty"`
	List       map[string]any `json:"list,omitempty"`
	DraftSpec  string         `json:"draft_spec,omitempty"`
	FinalSpec  string         `json:"final_spec"`
	WarmKept   bool           `json:"warm_kept,omitempty"`
}

func warmFilePath(dataDir, platform string) string {
	return filepath.Join(dataDir, "sites", ".warm-"+platform+".json")
}

func loadWarmWS(dataDir, platform string) string {
	raw, err := os.ReadFile(warmFilePath(dataDir, platform))
	if err != nil {
		return ""
	}
	var st warmState
	if json.Unmarshal(raw, &st) != nil || st.WSURL == "" || time.Now().After(st.ExpiresAt) {
		_ = os.Remove(warmFilePath(dataDir, platform))
		return ""
	}
	if browser.ValidateLoopbackCDP(st.WSURL) != nil {
		_ = os.Remove(warmFilePath(dataDir, platform))
		return ""
	}
	return st.WSURL
}

func clearWarmWS(dataDir, platform string) {
	_ = os.Remove(warmFilePath(dataDir, platform))
}

func evalCapturePhase(page *rod.Page, phase, homeOrigin, homePath, cookieName string) (map[string]any, error) {
	script := fmt.Sprintf(`(phase, homeOrigin, homePath, cookieName) => { %s; return runCaptureJS(phase, homeOrigin, homePath, cookieName) }`, captureJS)
	v, err := page.Timeout(12*time.Second).Eval(script, phase, homeOrigin, homePath, cookieName)
	if err != nil {
		return nil, err
	}
	var out map[string]any
	if err := v.Value.Unmarshal(&out); err != nil {
		return nil, err
	}
	return out, nil
}

func evalAPIShapes(page *rod.Page, urls []string) map[string]any {
	if len(urls) == 0 {
		return nil
	}
	v, err := page.Timeout(12*time.Second).Eval(`async urls => {
		const out = {}
		for (const u of urls) {
			try {
				const r = await fetch(u, {credentials: 'include'})
				const j = await r.json()
				const obj = (j && typeof j.data === 'object' && j.data) ? j.data : j
				out[u] = {
					status: r.status,
					code: j?.code,
					keys: obj && typeof obj === 'object' ? Object.keys(obj).slice(0, 20) : null
				}
			} catch (e) {
				out[u] = {error: String(e).slice(0, 100)}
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

func waitVisibleProgressbarGone(page *rod.Page, maxWait time.Duration) {
	deadline := time.Now().Add(maxWait)
	for time.Now().Before(deadline) {
		v, err := page.Timeout(2 * time.Second).Eval(`() => {
			return [...document.querySelectorAll('[role="progressbar"],[aria-busy="true"],tp-yt-paper-progress')].some(e =>
				e.getClientRects().length > 0 && !e.hidden && e.getAttribute('aria-hidden') !== 'true'
			)
		}`)
		if err != nil || !v.Value.Bool() {
			return
		}
		time.Sleep(250 * time.Millisecond)
	}
}

func baseDomain(host string) string {
	host = strings.ToLower(strings.TrimSpace(host))
	parts := strings.Split(host, ".")
	if len(parts) >= 2 {
		return parts[len(parts)-2] + "." + parts[len(parts)-1]
	}
	return host
}

// SynthesizeDraftSpec builds a pre-filled declarative Spec draft from captured clues.
func SynthesizeDraftSpec(platform, homeURL, loginURL string, report captureReport) specpkg.Spec {
	u, _ := url.Parse(homeURL)
	origin := u.Scheme + "://" + u.Host
	homePath := u.Path
	if homePath == "" {
		homePath = "/"
	}
	domains := []string{baseDomain(u.Hostname())}
	loginOrigin := ""
	if report.Login != nil {
		if lo, _ := report.Login["origin"].(string); lo != "" && lo != origin {
			loginOrigin = lo
			if lu, err := url.Parse(lo); err == nil {
				bd := baseDomain(lu.Hostname())
				if bd != "" && bd != domains[0] {
					domains = append(domains, bd)
				}
			}
		}
	}
	listPath := "/{handle}"
	if report.List != nil {
		if lp, _ := report.List["pathname"].(string); lp != "" {
			lp = strings.ReplaceAll(lp, "HANDLE_MASKED", "{handle}")
			lp = strings.ReplaceAll(lp, "UC_MASKED", "{handle}")
			listPath = lp
		}
	}
	itemSel := "article"
	containerSel := "main"
	if report.List != nil {
		if ch, _ := report.List["container_hint"].(string); ch != "" {
			containerSel = ch
		}
		if cards, ok := report.List["cards"].(map[string]any); ok {
			if ms, _ := cards["matched_selector"].(string); ms != "" {
				itemSel = ms
			}
		}
	}
	idSources := []specpkg.ValueSource{{Type: "url_regex", Regex: "^/([^/]+)"}}
	var notice *specpkg.NoticeSpec
	if report.Home != nil {
		if gf, ok := report.Home["global_flags"].(map[string]any); ok {
			if gf["shreddit_has_username"] == true {
				idSources = []specpkg.ValueSource{{
					Type:        "attr",
					Selector:    "shreddit-app",
					Attr:        "logged-in-username",
					StripPrefix: "u/",
					RequireAttr: &specpkg.AttrMatch{Selector: "shreddit-app", Attr: "user-logged-in", Equals: "true"},
				}}
			}
		}
		if badges, ok := report.Home["badge_candidates"].([]any); ok && len(badges) > 0 {
			if first, ok := badges[0].(map[string]any); ok {
				sel := ""
				if id, _ := first["id"].(string); id != "" {
					sel = "#" + id
				} else if tid, _ := first["testid"].(string); tid != "" {
					sel = fmt.Sprintf(`[data-testid=%q],[data-id=%q]`, tid, tid)
				} else if tag, _ := first["tag"].(string); tag != "" && strings.Contains(tag, "-") {
					sel = tag
				}
				if sel != "" {
					notice = &specpkg.NoticeSpec{
						ContainerSelector: sel,
						CheckShadow:       first["has_shadow"] == true,
						CheckAria:         true,
					}
				}
			}
		}
	}

	display := strings.ToUpper(platform[:1]) + platform[1:]
	return specpkg.Spec{
		Platform:       platform,
		DisplayName:    display,
		DisplayNameEN:  display,
		Origin:         origin,
		LoginOrigin:    loginOrigin,
		LoginURL:       loginURL,
		Home:           homePath,
		List:           listPath,
		AllowedDomains: domains,
		Identity: specpkg.IdentitySpec{
			CrossOriginIsLogin:    loginOrigin != "",
			VerifyPaths:           []string{"^/(captcha|verify|verification|challenge|blocked)\\b"},
			VerifyIframeSelector:  `iframe[src*="hcaptcha"],iframe[src*="arkoselabs"],iframe[src*="funcaptcha"],iframe[src*="recaptcha"]:not([src*="size=invisible"])`,
			VerifyIframeMinHeight: 100,
			VerifyTextRegex:       "安全验证|请完成验证|Verify your identity|Are you a robot|Two-factor authentication",
			LoginPaths:            []string{"^/(login|signin|register)\\b"},
			LoginSelectors:        []string{`#login-button`, `[data-testid="loginButton"]`, `a[href="/login"]`, `a[href="/login/"]`},
			IDSources:             idSources,
		},
		Notice: notice,
		Posts: specpkg.PostsSpec{
			PathMatch:         "exact",
			ContainerSelector: containerSel,
			ItemSelector:      itemSel,
			EmptySelector:     `[data-testid="emptyState"],[data-testid="empty-state"],.empty-state`,
			EmptyTextRegex:    "暂无作品|暂无帖子|还没有帖子|No posts yet|No content available",
			TitleMaxLen:       200,
			ID:                []specpkg.ValueSource{{Type: "attr", Attr: "id"}, {Type: "href_regex", Selector: "a[href]", Regex: "/([A-Za-z0-9_-]{5,})(?:/|$)"}},
			Title:             []specpkg.ValueSource{{Type: "text", Selector: "h1, h2, h3, a[href]"}},
			Published:         []specpkg.ValueSource{{Type: "attr", Selector: "time", Attr: "datetime"}},
		},
	}
}

func runCapture(args []string) error {
	fs := flag.NewFlagSet("capture", flag.ContinueOnError)
	var platform, homeURL, loginURL, listURL, listSel, rawAPIs, cookieName string
	var headed bool
	var loginTimeout, settle, keepWarm time.Duration
	fs.StringVar(&platform, "platform", "", "platform slug (lowercase letters, digits, underscore)")
	fs.StringVar(&homeURL, "home", "", "platform home URL (https://...)")
	fs.StringVar(&loginURL, "login-url", "", "optional login page URL if distinct from home")
	fs.StringVar(&listURL, "list", "", "optional own-posts list URL")
	fs.StringVar(&listSel, "list-selector", "", "optional CSS selector on home page linking to list page")
	fs.StringVar(&rawAPIs, "api", "", "optional comma-separated read-only JSON API URLs")
	fs.StringVar(&cookieName, "cookie", "", "optional non-secret cookie name confirming login")
	fs.BoolVar(&headed, "headed", true, "open headed Chrome window when login is required")
	fs.DurationVar(&loginTimeout, "login-timeout", 4*time.Minute, "max wait for manual login")
	fs.DurationVar(&settle, "settle", 1200*time.Millisecond, "brief settle delay after navigation")
	fs.DurationVar(&keepWarm, "keep-warm", 90*time.Second, "keep Chrome warm for immediate verify (0 to close immediately)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if !specpkg.ValidSlug(platform) {
		return fmt.Errorf("invalid -platform %q", platform)
	}
	uHome, err := url.Parse(strings.TrimSpace(homeURL))
	if err != nil || uHome.Scheme != "https" || uHome.Host == "" {
		return fmt.Errorf("invalid -home %q: must be https URL", homeURL)
	}
	homeOrigin := uHome.Scheme + "://" + uHome.Host
	homePath := uHome.Path
	if homePath == "" {
		homePath = "/"
	}
	var apiURLs []string
	for _, raw := range strings.Split(rawAPIs, ",") {
		if s := strings.TrimSpace(raw); s != "" {
			apiURLs = append(apiURLs, s)
		}
	}

	dataDir, err := ResolveDataDir()
	if err != nil {
		return err
	}
	sitesDir := filepath.Join(dataDir, "sites")
	if err := os.MkdirAll(sitesDir, 0700); err != nil {
		return err
	}

	tStart := time.Now()
	sess := browser.New(dataDir, platform+"-profile", os.Getenv("AI_SOCIAL_CHROME"))
	sess.PlatformName = platform
	if warmWS := loadWarmWS(dataDir, platform); warmWS != "" {
		sess.SetExternalCDP(warmWS)
	}
	cdpInfo, err := sess.StartCDP(headed, 10*time.Minute)
	if err != nil {
		return fmt.Errorf("start chrome: %w", err)
	}

	keptWarm := false
	defer func() {
		if !keptWarm {
			sess.Close()
			clearWarmWS(dataDir, platform)
		}
	}()

	page := sess.Page
	startURL := homeURL
	if loginURL != "" {
		startURL = loginURL
	}
	if err := page.Timeout(25 * time.Second).Navigate(startURL); err != nil {
		return fmt.Errorf("navigate %s: %w", startURL, err)
	}
	time.Sleep(settle)

	loginSnap, err := evalCapturePhase(page, "login", homeOrigin, homePath, cookieName)
	if err != nil {
		return fmt.Errorf("inspect login: %w", err)
	}

	loggedIn, _ := loginSnap["logged_in"].(bool)
	if !loggedIn && headed && loginTimeout > 0 {
		fmt.Fprintf(os.Stderr, "WAITING_LOGIN: complete login in opened window (timeout %s)...\n", loginTimeout)
		deadline := time.Now().Add(loginTimeout)
		for time.Now().Before(deadline) {
			time.Sleep(500 * time.Millisecond)
			cur, err := evalCapturePhase(page, "login", homeOrigin, homePath, cookieName)
			if err == nil {
				if ok, _ := cur["logged_in"].(bool); ok {
					loginSnap = cur
					loggedIn = true
					break
				}
			}
		}
	}

	report := captureReport{
		Platform:  platform,
		Login:     loginSnap,
		FinalSpec: filepath.Join(sitesDir, platform+".json"),
	}

	if loggedIn {
		// Always ensure we capture home at homeURL (crucial when loginURL != homeURL!)
		if info, err := page.Info(); err == nil {
			if curU, err := url.Parse(info.URL); err == nil && (curU.Scheme+"://"+curU.Host != homeOrigin || curU.Path != homePath) {
				if page.Timeout(15*time.Second).Navigate(homeURL) == nil {
					time.Sleep(settle)
				}
			}
		}
		waitVisibleProgressbarGone(page, 5*time.Second)

		if home, err := evalCapturePhase(page, "home", homeOrigin, homePath, cookieName); err == nil {
			// Extract raw navigation target before removing raw_url from sanitized report!
			autoListURL := ""
			if links, ok := home["profile_links"].([]any); ok {
				for _, item := range links {
					if m, ok := item.(map[string]any); ok {
						if autoListURL == "" {
							if rawU, _ := m["raw_url"].(string); rawU != "" {
								autoListURL = rawU
							}
						}
						delete(m, "raw_url") // never leak raw handle URL to report stdout!
					}
				}
			}
			report.Home = home
			report.APIShapes = evalAPIShapes(page, apiURLs)

			targetList := listURL
			if targetList == "" && listSel != "" {
				if v, err := page.Timeout(5*time.Second).Eval(`(sel, orig) => {
					const a = document.querySelector(sel)
					const h = a?.getAttribute('href') || ''
					if (!h) return ''
					try { const u = new URL(h, location.href); return u.origin === orig ? u.href : '' } catch { return '' }
				}`, listSel, homeOrigin); err == nil {
					targetList = strings.TrimSpace(v.Value.Str())
				}
			}
			if targetList == "" {
				targetList = autoListURL
			}
			if targetList != "" {
				if page.Timeout(15*time.Second).Navigate(targetList) == nil {
					time.Sleep(settle)
					waitVisibleProgressbarGone(page, 6*time.Second)
					if lst, err := evalCapturePhase(page, "list", homeOrigin, homePath, cookieName); err == nil {
						report.List = lst
					}
				}
			}
		}

		// Synthesize pre-filled draft spec for 1-turn Agent completion
		draft := SynthesizeDraftSpec(platform, homeURL, loginURL, report)
		draftPath := filepath.Join(sitesDir, platform+".draft.json")
		if raw, err := json.MarshalIndent(draft, "", "  "); err == nil {
			if os.WriteFile(draftPath, raw, 0600) == nil {
				report.DraftSpec = draftPath
			}
		}

		// Optionally keep Chrome warm so `onboard verify` reuses it with 0ms cold boot
		if keepWarm > 0 && cdpInfo.WSURL != "" && !cdpInfo.External {
			st := warmState{
				Platform:  platform,
				WSURL:     cdpInfo.WSURL,
				ExpiresAt: time.Now().Add(keepWarm),
			}
			if raw, err := json.Marshal(st); err == nil && os.WriteFile(warmFilePath(dataDir, platform), raw, 0600) == nil {
				keptWarm = true
				report.WarmKept = true
				// Spawn silent watchdog reaper to prevent leaked Chrome if verify is never run
				_ = startWarmReaper(cdpInfo.WSURL, keepWarm+10*time.Second)
			}
		}
	}

	report.DurationMS = time.Since(tStart).Milliseconds()
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(report)
}

func startWarmReaper(wsURL string, delay time.Duration) error {
	exe, err := os.Executable()
	if err != nil || wsURL == "" {
		return err
	}
	cmd := exec.Command(exe, "onboard", "_reap", "-ws", wsURL, "-after", delay.String())
	cmd.Stdin = nil
	cmd.Stdout = nil
	cmd.Stderr = nil
	return cmd.Start()
}
