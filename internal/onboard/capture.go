package onboard

import (
	_ "embed"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/browser"
	sitespkg "github.com/cht123456abc/ai-social-mcp/internal/sites"
	specpkg "github.com/cht123456abc/ai-social-mcp/sites"
	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/proto"
)

//go:embed capture.js
var captureJS string

type warmState struct {
	Platform  string    `json:"platform"`
	WSURL     string    `json:"ws_url"`
	PID       int       `json:"pid,omitempty"`
	ExpiresAt time.Time `json:"expires_at"`
}

type draftSamplePost struct {
	HasID        bool     `json:"has_id"`
	IDShape      string   `json:"id_shape,omitempty"`
	TitleLen     int      `json:"title_len"`
	HasPublished bool     `json:"has_published"`
	MetricKeys   []string `json:"metric_keys,omitempty"`
}

type draftDryRunReport struct {
	Valid           bool             `json:"valid"`
	CompileError    string           `json:"compile_error,omitempty"`
	IdentityState   string           `json:"identity_state,omitempty"`
	HasID           bool             `json:"has_id"`
	HasNickname     bool             `json:"has_nickname"`
	NoticeChecked   bool             `json:"notice_checked,omitempty"`
	NoticeOK        bool             `json:"notice_ok,omitempty"`
	NoticeIndicator bool             `json:"notice_indicator,omitempty"`
	PostsOK         bool             `json:"posts_ok"`
	PostsCount      int              `json:"posts_count"`
	SamplePost      *draftSamplePost `json:"sample_post,omitempty"`
}

type captureReport struct {
	Platform    string             `json:"platform"`
	DurationMS  int64              `json:"duration_ms"`
	Login       map[string]any     `json:"login"`
	Home        map[string]any     `json:"home,omitempty"`
	APIShapes   map[string]any     `json:"api_shapes,omitempty"`
	List        map[string]any     `json:"list,omitempty"`
	DraftSpec   string             `json:"draft_spec,omitempty"`
	FinalSpec   string             `json:"final_spec"`
	Draft       *specpkg.Spec      `json:"draft,omitempty"`
	DraftDryRun *draftDryRunReport `json:"draft_dry_run,omitempty"`
	WarmKept    bool               `json:"warm_kept,omitempty"`
	NextAction  string             `json:"next_action"`
}

type captureOptions struct {
	Platform          string
	HomeURL           string
	LoginURL          string
	ListURL           string
	ListSel           string
	APIURLs           []string
	CookieName        string
	Headed            bool
	LoginTimeout      time.Duration
	Settle            time.Duration
	KeepWarm          time.Duration
	dataDirOverride   string
	chromePath        string
	allowLoopbackHTTP bool
	suppressStdout    bool
}

func warmFilePath(dataDir, platform string) string {
	return filepath.Join(dataDir, "sites", ".warm-"+platform+".json")
}

func isWarmWSAlive(wsURL string) bool {
	u, err := url.Parse(wsURL)
	if err != nil || u.Host == "" {
		return false
	}
	client := &http.Client{Timeout: 800 * time.Millisecond}
	resp, err := client.Get("http://" + u.Host + "/json/version")
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

func loadWarmState(dataDir, platform string) warmState {
	raw, err := os.ReadFile(warmFilePath(dataDir, platform))
	if err != nil {
		return warmState{}
	}
	var st warmState
	if json.Unmarshal(raw, &st) != nil || st.WSURL == "" {
		_ = os.Remove(warmFilePath(dataDir, platform))
		return warmState{}
	}
	if browser.ValidateLoopbackCDP(st.WSURL) != nil || !isWarmWSAlive(st.WSURL) {
		_ = os.Remove(warmFilePath(dataDir, platform))
		return warmState{}
	}
	// Never delete .warm-<platform>.json while Chrome is still alive (even right past
	// ExpiresAt before _reap finishes), otherwise a fresh launch hits SingletonLock!
	return st
}

func loadWarmWS(dataDir, platform string) string {
	return loadWarmState(dataDir, platform).WSURL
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
				const nested = {}
				if (obj && typeof obj === 'object') {
					for (const k of Object.keys(obj).slice(0, 10)) {
						const v = obj[k]
						if (v && typeof v === 'object' && !Array.isArray(v)) {
							nested[k] = Object.keys(v).slice(0, 20)
						}
					}
				}
				out[u] = {
					status: r.status,
					code: j?.code,
					keys: obj && typeof obj === 'object' ? Object.keys(obj).slice(0, 20) : null,
					nested_keys: Object.keys(nested).length ? nested : undefined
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

func collectHTTPOnlyCookieNames(page *rod.Page, homeURL string) []string {
	res, err := proto.NetworkGetCookies{Urls: []string{homeURL}}.Call(page.Timeout(3 * time.Second))
	if err != nil || res == nil {
		return nil
	}
	seen := map[string]bool{}
	var out []string
	for _, c := range res.Cookies {
		if !c.HTTPOnly || c.Name == "" || seen[c.Name] {
			continue
		}
		seen[c.Name] = true
		out = append(out, c.Name)
		if len(out) >= 15 {
			break
		}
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

func isLoopbackHost(host string) bool {
	h := strings.ToLower(strings.TrimSpace(host))
	return h == "127.0.0.1" || h == "localhost" || h == "::1"
}

func maskIDShape(id string) string {
	if id == "" {
		return ""
	}
	if strings.HasPrefix(id, "pfbid") {
		return "pfbid_MASKED"
	}
	if strings.HasPrefix(id, "BV") {
		return "BV_MASKED"
	}
	var b strings.Builder
	for i, r := range id {
		if i >= 24 {
			break
		}
		switch {
		case r >= '0' && r <= '9':
			b.WriteByte('0')
		case (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z'):
			b.WriteByte('a')
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// SynthesizeDraftSpec builds a concise (~25-40 line) declarative Spec draft from captured clues.
// Universal verify/login/empty guards are supplied automatically by Spec.WithDefaults().
func SynthesizeDraftSpec(platform, homeURL, loginURL string, report captureReport) specpkg.Spec {
	u, _ := url.Parse(homeURL)
	origin := u.Scheme + "://" + u.Host
	if u.Scheme == "http" && isLoopbackHost(u.Hostname()) {
		// Keep synthesized Spec valid HTTPS even when captured from a local loopback mock server.
		origin = "https://" + platform + ".example.com"
	}
	homePath := u.Path
	if homePath == "" {
		homePath = "/"
	}
	var domains []string
	if bd := baseDomain(u.Hostname()); bd != "" && !isLoopbackHost(u.Hostname()) {
		domains = append(domains, bd)
	} else {
		domains = append(domains, platform+".example.com")
	}

	loginOrigin := ""
	if report.Login != nil {
		if lo, _ := report.Login["origin"].(string); lo != "" && lo != u.Scheme+"://"+u.Host {
			if lu, err := url.Parse(lo); err == nil && lu.Scheme == "https" && !isLoopbackHost(lu.Hostname()) {
				loginOrigin = lo
				if bd := baseDomain(lu.Hostname()); bd != "" && bd != domains[0] {
					domains = append(domains, bd)
				}
			}
		}
	}
	cleanLoginURL := ""
	if loginURL != "" {
		if lu, err := url.Parse(loginURL); err == nil && lu.Scheme == "https" {
			cleanLoginURL = loginURL
		}
	}

	listPath := "/{handle}"
	if report.List != nil {
		if lp, _ := report.List["pathname"].(string); lp != "" {
			lp = strings.SplitN(lp, "?", 2)[0]
			lp = strings.ReplaceAll(lp, "HANDLE_MASKED", "{handle}")
			lp = strings.ReplaceAll(lp, "UC_MASKED", "{handle}")
			listPath = lp
		}
	}

	var idSources []specpkg.ValueSource
	var nickSources []specpkg.ValueSource
	var notice *specpkg.NoticeSpec
	if report.Home != nil {
		if gf, ok := report.Home["global_flags"].(map[string]any); ok && gf["shreddit_has_username"] == true {
			idSources = append(idSources, specpkg.ValueSource{
				Type:        "attr",
				Selector:    "shreddit-app",
				Attr:        "logged-in-username",
				StripPrefix: "u/",
				RequireAttr: &specpkg.AttrMatch{Selector: "shreddit-app", Attr: "user-logged-in", Equals: "true"},
			})
		}
		if hints, ok := report.Home["identity_hints"].([]any); ok {
			for _, rawH := range hints {
				h, _ := rawH.(map[string]any)
				kind, _ := h["kind"].(string)
				sel, _ := h["selector"].(string)
				if kind == "attr" && sel != "" {
					attr, _ := h["attr"].(string)
					if attr != "" {
						idSources = append(idSources, specpkg.ValueSource{Type: "attr", Selector: sel, Attr: attr})
					}
				} else if kind == "text" && sel != "" && len(nickSources) == 0 {
					nickSources = append(nickSources, specpkg.ValueSource{Type: "text", Selector: sel, FirstLine: true})
				}
			}
		}
		if plinks, ok := report.Home["profile_links"].([]any); ok {
			for _, rawPL := range plinks {
				pl, _ := rawPL.(map[string]any)
				mp, _ := pl["masked_path"].(string)
				if strings.Contains(mp, "profile.php?id=") {
					idSources = append(idSources, specpkg.ValueSource{Type: "href_regex", Selector: `a[href*="profile.php?id="]`, Regex: `[?&]id=(\d+)`})
					if len(nickSources) == 0 {
						nickSources = append(nickSources, specpkg.ValueSource{Type: "text", Selector: `a[href*="profile.php?id="]`, FirstLine: true})
					}
				} else if strings.Contains(mp, "/user/HANDLE_MASKED") {
					idSources = append(idSources, specpkg.ValueSource{Type: "href_regex", Selector: `a[href*="/user/"]`, Regex: `/user/([^/?#]+)`})
				} else if strings.Contains(mp, "/u/HANDLE_MASKED") {
					idSources = append(idSources, specpkg.ValueSource{Type: "href_regex", Selector: `a[href*="/u/"]`, Regex: `/u/([^/?#]+)`})
				} else if strings.Contains(mp, "/@HANDLE_MASKED") {
					idSources = append(idSources, specpkg.ValueSource{Type: "href_regex", Selector: `a[href*="/@"]`, Regex: `/@([^/?#]+)`})
				}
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
				} else if aria, _ := first["aria"].(string); aria != "" {
					if strings.Contains(aria, "通知") {
						sel = `[aria-label*="通知"]`
					} else if strings.Contains(strings.ToLower(aria), "notification") {
						sel = `[aria-label*="Notification" i]`
					} else if strings.Contains(strings.ToLower(aria), "inbox") {
						sel = `[aria-label*="inbox" i]`
					}
				}
				if sel != "" {
					notice = &specpkg.NoticeSpec{
						ContainerSelector:    sel,
						CheckShadow:          first["has_shadow"] == true,
						CheckAria:            true,
						CheckVisibleChildren: first["has_shadow"] != true,
					}
				}
			}
		}
	}
	if len(idSources) == 0 {
		idSources = []specpkg.ValueSource{{Type: "url_regex", Regex: "^/([^/]+)"}}
	}

	itemSel := "article"
	containerSel := ""
	idPostSources := []specpkg.ValueSource{{Type: "attr", Attr: "data-id"}, {Type: "attr", Attr: "id"}, {Type: "href_regex", Selector: "a[href]", Regex: "/([A-Za-z0-9_-]{5,})(?:/|$)"}}
	titleSources := []specpkg.ValueSource{{Type: "text", Selector: "h1, h2, h3, a[href]"}}
	var titleFallbacks []specpkg.SelectorLabel
	pubSources := []specpkg.ValueSource{{Type: "attr", Selector: "time[datetime]", Attr: "datetime"}}
	var metrics []specpkg.MetricSpec

	if report.List != nil {
		if ch, _ := report.List["container_hint"].(string); ch != "" && ch != "body" {
			containerSel = ch
		}
		if cards, ok := report.List["cards"].(map[string]any); ok {
			if ms, _ := cards["matched_selector"].(string); ms != "" {
				itemSel = ms
			}
			cardCount, _ := cards["card_count"].(float64)
			postLinkCount, _ := cards["post_link_card_count"].(float64)
			if samples, ok := cards["samples"].([]any); ok && len(samples) > 0 {
				if s0, ok := samples[0].(map[string]any); ok {
					// Refine item selector when container has non-post skeleton/comment articles
					if links, ok := s0["links"].([]any); ok {
						matchedKnown := false
						for _, rawL := range links {
							l, _ := rawL.(map[string]any)
							hp, _ := l["href_pattern"].(string)
							if l["is_post_link"] == true {
								linkHint := ""
								switch {
								case strings.Contains(hp, "story_fbid="):
									linkHint = `a[href*="story_fbid="]`
									idPostSources = []specpkg.ValueSource{{Type: "href_regex", Selector: linkHint, Regex: `story_fbid=(pfbid[A-Za-z0-9]+|\d+)`}}
								case strings.Contains(hp, "/posts/"):
									linkHint = `a[href*="/posts/"]`
									idPostSources = []specpkg.ValueSource{{Type: "href_regex", Selector: linkHint, Regex: `/posts/([A-Za-z0-9_-]+)`}}
								case strings.Contains(hp, "/status/"):
									linkHint = `a[href*="/status/"]`
									idPostSources = []specpkg.ValueSource{{Type: "href_regex", Selector: linkHint, Regex: `/status/(\d+)`}}
								case strings.Contains(hp, "/comments/"):
									linkHint = `a[href*="/comments/"]`
									idPostSources = []specpkg.ValueSource{{Type: "href_regex", Selector: linkHint, Regex: `/comments/([A-Za-z0-9]+)`}}
								case strings.Contains(hp, "/p/"):
									linkHint = `a[href*="/p/"]`
									idPostSources = []specpkg.ValueSource{{Type: "href_regex", Selector: linkHint, Regex: `/p/([A-Za-z0-9_-]+)`}}
								}
								if linkHint != "" {
									matchedKnown = true
									if postLinkCount > 0 && postLinkCount < cardCount {
										itemSel = itemSel + ":has(" + linkHint + ")"
									}
								}
								break
							}
						}
						// Generic 2-segment permalink fallback e.g. /thread_item/TH99102 -> prefix "/thread_item/" + trailing ID
						if !matchedKnown {
							for _, rawL := range links {
								l, _ := rawL.(map[string]any)
								hp, _ := l["href_pattern"].(string)
								cleanPath := strings.Trim(strings.SplitN(hp, "?", 2)[0], "/")
								segs := strings.Split(cleanPath, "/")
								if len(segs) >= 2 && segs[0] != "" && segs[len(segs)-1] != "" && !strings.HasPrefix(segs[0], "@") && segs[0] != "user" && segs[0] != "u" && segs[0] != "profile.php" {
									prefix := "/" + segs[len(segs)-2] + "/"
									idPostSources = []specpkg.ValueSource{{
										Type:     "href_regex",
										Selector: fmt.Sprintf(`a[href*=%q]`, prefix),
										Regex:    prefix + `([^/?#]+)`,
									}}
									break
								}
							}
						}
					}
					if attrs, ok := s0["attrs"].(map[string]any); ok {
						if _, hasDataID := attrs["data-id"]; hasDataID {
							idPostSources = append([]specpkg.ValueSource{{Type: "attr", Attr: "data-id"}}, idPostSources...)
						} else if _, hasID := attrs["id"]; hasID {
							idPostSources = append([]specpkg.ValueSource{{Type: "attr", Attr: "id"}}, idPostSources...)
						}
					}
					if tbs, ok := s0["text_blocks"].([]any); ok && len(tbs) > 0 {
						var built []specpkg.ValueSource
						for _, rawTB := range tbs {
							tb, _ := rawTB.(map[string]any)
							if sh, _ := tb["sel_hint"].(string); sh != "" {
								built = append(built, specpkg.ValueSource{Type: "text", Selector: sh})
								if len(built) >= 2 {
									break
								}
							}
						}
						if len(built) > 0 {
							titleSources = built
						}
					}
					if s0["has_video"] == true {
						titleFallbacks = append(titleFallbacks, specpkg.SelectorLabel{Selector: "video", Label: "[Video]"})
					}
					if s0["has_img"] == true {
						titleFallbacks = append(titleFallbacks, specpkg.SelectorLabel{Selector: "img", Label: "[Photo]"})
					}
					if btns, ok := s0["buttons"].([]any); ok {
						seenMetric := map[string]bool{}
						for _, rawB := range btns {
							b, _ := rawB.(map[string]any)
							aria, _ := b["aria_shape"].(string)
							td, _ := b["testid"].(string)
							sh, _ := b["sel_hint"].(string)
							low := strings.ToLower(aria + " " + td)
							name := ""
							switch {
							case strings.Contains(low, "like") || strings.Contains(low, "react") || strings.Contains(aria, "赞") || strings.Contains(aria, "心情"):
								name = "likes"
							case strings.Contains(low, "comment") || strings.Contains(low, "reply") || strings.Contains(aria, "评论") || strings.Contains(aria, "回复"):
								name = "comments"
							case strings.Contains(low, "share") || strings.Contains(low, "retweet") || strings.Contains(low, "repost") || strings.Contains(aria, "分享") || strings.Contains(aria, "转发"):
								name = "shares"
							case strings.Contains(low, "view") || strings.Contains(aria, "浏览"):
								name = "views"
							}
							if name == "" || seenMetric[name] {
								continue
							}
							sel := ""
							if td != "" {
								sel = fmt.Sprintf(`[data-testid=%q]`, td)
							} else if aria != "" {
								// Extract stable non-numeric label token from aria_shape
								tok := strings.TrimSpace(strings.Trim(aria, "0 ,.:："))
								if tok != "" {
									sel = fmt.Sprintf(`[aria-label*=%q]`, tok)
								}
							} else if sh != "" {
								sel = sh
							}
							if sel != "" {
								seenMetric[name] = true
								metrics = append(metrics, specpkg.MetricSpec{
									Name:         name,
									Selector:     sel,
									Mode:         "first_token_or_aria",
									FallbackZero: true,
								})
							}
						}
					}
				}
			}
		}
	}

	display := strings.ToUpper(platform[:1]) + platform[1:]
	return specpkg.Spec{
		Platform:       platform,
		DisplayName:    display,
		Origin:         origin,
		LoginOrigin:    loginOrigin,
		LoginURL:       cleanLoginURL,
		Home:           homePath,
		List:           listPath,
		AllowedDomains: domains,
		Identity: specpkg.IdentitySpec{
			IDSources:       idSources,
			NicknameSources: nickSources,
		},
		Notice: notice,
		Posts: specpkg.PostsSpec{
			ContainerSelector: containerSel,
			ItemSelector:      itemSel,
			ID:                idPostSources,
			Title:             titleSources,
			TitleFallbacks:    titleFallbacks,
			Published:         pubSources,
			Metrics:           metrics,
		},
	}
}

func runDraftDryRun(page *rod.Page, draft specpkg.Spec, liveOrigin, liveHomeURL, liveListURL string) *draftDryRunReport {
	rep := &draftDryRunReport{}
	site, err := sitespkg.Compile(draft)
	if err != nil {
		rep.CompileError = err.Error()
		return rep
	}
	rep.Valid = true

	// 1. Evaluate posts directly on the current list page (0 extra navigation!)
	if liveListURL != "" {
		if lu, err := url.Parse(liveListURL); err == nil {
			v, err := page.Timeout(4*time.Second).Eval(site.Read, liveOrigin, lu.Path)
			if err == nil {
				var rows []struct {
					ID        string            `json:"id"`
					Title     string            `json:"title"`
					Published string            `json:"published"`
					Metrics   map[string]string `json:"metrics"`
				}
				if v.Value.Unmarshal(&rows) == nil && rows != nil {
					rep.PostsOK = true
					rep.PostsCount = len(rows)
					if len(rows) > 0 {
						first := rows[0]
						var mkeys []string
						for k := range first.Metrics {
							mkeys = append(mkeys, k)
						}
						rep.SamplePost = &draftSamplePost{
							HasID:        first.ID != "",
							IDShape:      maskIDShape(first.ID),
							TitleLen:     len([]rune(strings.TrimSpace(first.Title))),
							HasPublished: strings.TrimSpace(first.Published) != "",
							MetricKeys:   mkeys,
						}
					}
				}
			}
		}
	}

	// 2. Navigate back to home (or stay if already on home) and evaluate identity + notice
	if liveHomeURL != "" {
		if info, err := page.Info(); err != nil || info.URL != liveHomeURL {
			_ = page.Timeout(8 * time.Second).Navigate(liveHomeURL)
			time.Sleep(300 * time.Millisecond)
		}
	}
	loginOrigin := site.LoginOrigin
	if loginOrigin == "" || liveOrigin != site.Origin {
		loginOrigin = liveOrigin
	}
	if v, err := page.Timeout(4*time.Second).Eval(site.Identity, liveOrigin, loginOrigin); err == nil {
		var idRes struct {
			State    string `json:"state"`
			ID       string `json:"id"`
			Nickname string `json:"nickname"`
		}
		if v.Value.Unmarshal(&idRes) == nil {
			rep.IdentityState = idRes.State
			rep.HasID = strings.TrimSpace(idRes.ID) != ""
			rep.HasNickname = strings.TrimSpace(idRes.Nickname) != ""
		}
	}
	if site.Notice != "" {
		rep.NoticeChecked = true
		if v, err := page.Timeout(3*time.Second).Eval(site.Notice, liveOrigin); err == nil && !v.Value.Nil() {
			rep.NoticeOK = true
			rep.NoticeIndicator = v.Value.Bool()
		}
	}
	return rep
}

func findLoggedInPage(sess *browser.Session, current *rod.Page, homeOrigin, homePath, cookieName string) (*rod.Page, map[string]any, bool) {
	if cur, err := evalCapturePhase(current, "login", homeOrigin, homePath, cookieName); err == nil {
		if ok, _ := cur["logged_in"].(bool); ok {
			return current, cur, true
		}
	}
	if sess.Browser == nil {
		return current, nil, false
	}
	pages, err := sess.Browser.Pages()
	if err != nil {
		return current, nil, false
	}
	for _, p := range pages {
		if p == current {
			continue
		}
		info, err := p.Timeout(1 * time.Second).Info()
		if err != nil || !strings.HasPrefix(info.URL, homeOrigin) {
			continue
		}
		if cur, err := evalCapturePhase(p, "login", homeOrigin, homePath, cookieName); err == nil {
			if ok, _ := cur["logged_in"].(bool); ok {
				return p, cur, true
			}
		}
	}
	return current, nil, false
}

func runCapture(args []string) error {
	fs := flag.NewFlagSet("capture", flag.ContinueOnError)
	var opts captureOptions
	var rawAPIs string
	fs.StringVar(&opts.Platform, "platform", "", "platform slug (lowercase letters, digits, underscore)")
	fs.StringVar(&opts.HomeURL, "home", "", "platform home URL (https://...)")
	fs.StringVar(&opts.LoginURL, "login-url", "", "optional login page URL if distinct from home")
	fs.StringVar(&opts.ListURL, "list", "", "optional own-posts list URL")
	fs.StringVar(&opts.ListSel, "list-selector", "", "optional CSS selector on home page linking to list page")
	fs.StringVar(&rawAPIs, "api", "", "optional comma-separated read-only JSON API URLs")
	fs.StringVar(&opts.CookieName, "cookie", "", "optional non-secret cookie name confirming login")
	fs.BoolVar(&opts.Headed, "headed", true, "open headed Chrome window when login is required")
	fs.DurationVar(&opts.LoginTimeout, "login-timeout", 4*time.Minute, "max wait for manual login")
	fs.DurationVar(&opts.Settle, "settle", 1200*time.Millisecond, "brief settle delay after navigation")
	fs.DurationVar(&opts.KeepWarm, "keep-warm", 3*time.Minute, "keep Chrome warm for immediate verify (0 to close immediately)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	for _, raw := range strings.Split(rawAPIs, ",") {
		if s := strings.TrimSpace(raw); s != "" {
			opts.APIURLs = append(opts.APIURLs, s)
		}
	}
	_, err := runCaptureOpts(opts)
	return err
}

func runCaptureOpts(opts captureOptions) (captureReport, error) {
	if !specpkg.ValidSlug(opts.Platform) {
		return captureReport{}, fmt.Errorf("invalid -platform %q", opts.Platform)
	}
	uHome, err := url.Parse(strings.TrimSpace(opts.HomeURL))
	validScheme := uHome != nil && (uHome.Scheme == "https" || (opts.allowLoopbackHTTP && uHome.Scheme == "http" && isLoopbackHost(uHome.Hostname())))
	if err != nil || !validScheme || uHome.Host == "" {
		return captureReport{}, fmt.Errorf("invalid -home %q: must be https URL", opts.HomeURL)
	}
	homeOrigin := uHome.Scheme + "://" + uHome.Host
	homePath := uHome.Path
	if homePath == "" {
		homePath = "/"
	}

	dataDir := opts.dataDirOverride
	if dataDir == "" {
		dataDir, err = ResolveDataDir()
		if err != nil {
			return captureReport{}, err
		}
	}
	sitesDir := filepath.Join(dataDir, "sites")
	if err := os.MkdirAll(sitesDir, 0700); err != nil {
		return captureReport{}, err
	}
	chromePath := opts.chromePath
	if chromePath == "" {
		chromePath = os.Getenv("AI_SOCIAL_CHROME")
	}

	tStart := time.Now()
	sess := browser.New(dataDir, opts.Platform+"-profile", chromePath)
	sess.PlatformName = opts.Platform
	warmSt := loadWarmState(dataDir, opts.Platform)
	warmWS := warmSt.WSURL
	if warmWS != "" {
		sess.SetExternalCDP(warmWS)
	}
	cdpInfo, err := sess.StartCDP(opts.Headed, 10*time.Minute)
	if err != nil && warmWS != "" {
		// Stale/locked warm Chrome recovery: cleanly close and launch fresh
		closeWarmChrome(warmWS, warmSt.PID)
		clearWarmWS(dataDir, opts.Platform)
		sess.SetExternalCDP("")
		warmSt = warmState{}
		warmWS = ""
		cdpInfo, err = sess.StartCDP(opts.Headed, 10*time.Minute)
	}
	if err != nil {
		return captureReport{}, fmt.Errorf("start chrome: %w", err)
	}

	keptWarm := false
	defer func() {
		if !keptWarm {
			sess.Close()
			if warmWS != "" {
				closeWarmChrome(warmWS, warmSt.PID)
			}
			clearWarmWS(dataDir, opts.Platform)
		}
	}()

	page := sess.Page
	// When reusing a warm Chrome, prefer an existing live tab already on homeOrigin
	// instead of stranding the user's login tab while polling a blank new tab.
	if warmWS != "" && sess.Browser != nil {
		if pages, err := sess.Browser.Pages(); err == nil {
			for _, p := range pages {
				if p == page {
					continue
				}
				if info, err := p.Timeout(1 * time.Second).Info(); err == nil && strings.HasPrefix(info.URL, homeOrigin) {
					_ = page.Close()
					page = p
					sess.Page = p
					break
				}
			}
		}
	}

	startURL := opts.HomeURL
	if opts.LoginURL != "" {
		startURL = opts.LoginURL
	}
	// Only navigate if reusing warm tab isn't already logged in on homeOrigin!
	alreadyOnHome := false
	if warmWS != "" {
		if pFound, snap, ok := findLoggedInPage(sess, page, homeOrigin, homePath, opts.CookieName); ok {
			page = pFound
			sess.Page = pFound
			alreadyOnHome = true
			_ = snap
		}
	}
	if !alreadyOnHome {
		if err := page.Timeout(25 * time.Second).Navigate(startURL); err != nil {
			return captureReport{}, fmt.Errorf("navigate %s: %w", startURL, err)
		}
		time.Sleep(opts.Settle)
	}

	loginSnap, err := evalCapturePhase(page, "login", homeOrigin, homePath, opts.CookieName)
	if err != nil {
		return captureReport{}, fmt.Errorf("inspect login: %w", err)
	}

	loggedIn, _ := loginSnap["logged_in"].(bool)
	if !loggedIn && opts.Headed && opts.LoginTimeout > 0 {
		fmt.Fprintf(os.Stderr, "WAITING_LOGIN: complete login in opened window (timeout %s)...\n", opts.LoginTimeout)
		deadline := time.Now().Add(opts.LoginTimeout)
		for time.Now().Before(deadline) {
			time.Sleep(500 * time.Millisecond)
			if pFound, cur, ok := findLoggedInPage(sess, page, homeOrigin, homePath, opts.CookieName); ok {
				page = pFound
				sess.Page = pFound
				loginSnap = cur
				loggedIn = true
				break
			}
		}
	}

	report := captureReport{
		Platform:  opts.Platform,
		Login:     loginSnap,
		FinalSpec: filepath.Join(sitesDir, opts.Platform+".json"),
	}

	if loggedIn {
		if info, err := page.Info(); err == nil {
			if curU, err := url.Parse(info.URL); err == nil && (curU.Scheme+"://"+curU.Host != homeOrigin || curU.Path != homePath) {
				if page.Timeout(15*time.Second).Navigate(opts.HomeURL) == nil {
					time.Sleep(opts.Settle)
				}
			}
		}
		waitVisibleProgressbarGone(page, 5*time.Second)

		liveListURL := ""
		if home, err := evalCapturePhase(page, "home", homeOrigin, homePath, opts.CookieName); err == nil {
			if httpOnly := collectHTTPOnlyCookieNames(page, opts.HomeURL); len(httpOnly) > 0 {
				home["httponly_cookie_names"] = httpOnly
			}
			autoListURL := ""
			if links, ok := home["profile_links"].([]any); ok {
				for _, item := range links {
					if m, ok := item.(map[string]any); ok {
						if autoListURL == "" {
							if rawU, _ := m["raw_url"].(string); rawU != "" {
								autoListURL = rawU
							}
						}
						delete(m, "raw_url")
					}
				}
			}
			report.Home = home
			report.APIShapes = evalAPIShapes(page, opts.APIURLs)

			targetList := opts.ListURL
			if targetList == "" && opts.ListSel != "" {
				if v, err := page.Timeout(5*time.Second).Eval(`(sel, orig) => {
					const a = document.querySelector(sel)
					const h = a?.getAttribute('href') || ''
					if (!h) return ''
					try { const u = new URL(h, location.href); return u.origin === orig ? u.href : '' } catch { return '' }
				}`, opts.ListSel, homeOrigin); err == nil {
					targetList = strings.TrimSpace(v.Value.Str())
				}
			}
			if targetList == "" {
				targetList = autoListURL
			}
			if targetList != "" {
				liveListURL = targetList
				if page.Timeout(15*time.Second).Navigate(targetList) == nil {
					time.Sleep(opts.Settle)
					waitVisibleProgressbarGone(page, 5*time.Second)
					// Wait briefly for lazy-hydrated SPA cards when page is not explicitly empty
					// (including when only bare skeleton articles without links/text have rendered).
					var lst map[string]any
					hydrateDeadline := time.Now().Add(3500 * time.Millisecond)
					for {
						curLst, err := evalCapturePhase(page, "list", homeOrigin, homePath, opts.CookieName)
						if err == nil {
							lst = curLst
							cards, _ := curLst["cards"].(map[string]any)
							cnt, _ := cards["card_count"].(float64)
							postLinkCnt, _ := cards["post_link_card_count"].(float64)
							hasHydratedSample := postLinkCnt > 0
							if !hasHydratedSample && cnt > 0 {
								if samples, ok := cards["samples"].([]any); ok && len(samples) > 0 {
									if s0, ok := samples[0].(map[string]any); ok {
										_, hasLinks := s0["links"]
										_, hasText := s0["text_blocks"]
										_, hasTimes := s0["times"]
										_, hasBtns := s0["buttons"]
										hasHydratedSample = hasLinks || hasText || hasTimes || hasBtns
									}
								}
							}
							empty, _ := curLst["has_empty_state"].(bool)
							if hasHydratedSample || empty || time.Now().After(hydrateDeadline) {
								break
							}
						} else if time.Now().After(hydrateDeadline) {
							break
						}
						time.Sleep(250 * time.Millisecond)
					}
					if lst != nil {
						report.List = lst
					}
				}
			}
		}

		draft := SynthesizeDraftSpec(opts.Platform, opts.HomeURL, opts.LoginURL, report)
		report.Draft = &draft
		draftPath := filepath.Join(sitesDir, opts.Platform+".draft.json")
		if raw, err := json.MarshalIndent(draft, "", "  "); err == nil {
			if os.WriteFile(draftPath, append(raw, '\n'), 0600) == nil {
				report.DraftSpec = draftPath
			}
		}

		// Live 0.5s dry-run of synthesized draft directly on the warm session
		report.DraftDryRun = runDraftDryRun(page, draft, homeOrigin, opts.HomeURL, liveListURL)

		wsToKeep := cdpInfo.WSURL
		pidToKeep := cdpInfo.PID
		if wsToKeep == "" {
			wsToKeep = warmWS
			pidToKeep = warmSt.PID
		}
		if opts.KeepWarm > 0 && wsToKeep != "" {
			st := warmState{
				Platform:  opts.Platform,
				WSURL:     wsToKeep,
				PID:       pidToKeep,
				ExpiresAt: time.Now().Add(opts.KeepWarm),
			}
			if raw, err := json.Marshal(st); err == nil && os.WriteFile(warmFilePath(dataDir, opts.Platform), raw, 0600) == nil {
				keptWarm = true
				report.WarmKept = true
				if !cdpInfo.External {
					_ = startWarmReaper(wsToKeep, pidToKeep, opts.KeepWarm+10*time.Second)
				}
			}
		}
	}

	report.NextAction = computeCaptureNextAction(loggedIn, report)
	report.DurationMS = time.Since(tStart).Milliseconds()
	if !opts.suppressStdout {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return report, enc.Encode(report)
	}
	return report, nil
}

func computeCaptureNextAction(loggedIn bool, rep captureReport) string {
	if !loggedIn {
		return fmt.Sprintf("reopen_capture_wait_login: do NOT edit Go/JS source; re-run capture for %s (optionally with -cookie <name>) and wait for user login", rep.Platform)
	}
	dr := rep.DraftDryRun
	if dr != nil && dr.Valid && dr.IdentityState == "ok" && dr.HasID && dr.PostsOK &&
		(dr.PostsCount == 0 || (dr.SamplePost != nil && dr.SamplePost.HasID && dr.SamplePost.TitleLen > 0)) {
		if rep.DraftSpec != "" && rep.FinalSpec != "" {
			return fmt.Sprintf("cp_and_verify: cp %s %s && ./bin/ai-social-mcp onboard verify -platform %s (do NOT read or edit Go/JS source)", rep.DraftSpec, rep.FinalSpec, rep.Platform)
		}
	}
	return fmt.Sprintf("write_minimal_spec_then_verify: write concise 25-45 line %s (use SKILL.md schema or a flash subagent; do NOT edit Go/JS source or write scripts), then run onboard verify -platform %s", rep.FinalSpec, rep.Platform)
}

func startWarmReaper(wsURL string, pid int, delay time.Duration) error {
	// Never spawn a detached self-reaper under `go test`: os.Executable() is
	// `<pkg>.test`, which ignores "onboard _reap" and recursively re-runs the
	// entire test suite. Tests must clean up via t.Cleanup instead.
	if testing.Testing() || wsURL == "" {
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	base := strings.ToLower(filepath.Base(exe))
	if strings.HasSuffix(base, ".test") || strings.HasSuffix(base, ".test.exe") {
		return nil
	}
	args := []string{"onboard", "_reap", "-ws", wsURL, "-after", delay.String()}
	if pid > 0 {
		args = append(args, "-pid", fmt.Sprintf("%d", pid))
	}
	cmd := exec.Command(exe, args...)
	cmd.Stdin = nil
	cmd.Stdout = nil
	cmd.Stderr = nil
	return cmd.Start()
}
