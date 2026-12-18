// Package sites embeds declarative built-in platform site packs and defines the
// shared pure-data SiteSpec schema used by both built-in and hot-loaded drivers.
package sites

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

// Spec is a purely declarative, data-driven read-only platform adapter.
// No arbitrary JavaScript is permitted in Spec; all selectors and extractors are
// interpreted by the audited built-in runtime in internal/sites/runtime.js.
type Spec struct {
	Platform       string       `json:"platform"`
	DisplayName    string       `json:"display_name,omitempty"`
	DisplayNameEN  string       `json:"display_name_en,omitempty"`
	EnvPrefix      string       `json:"env_prefix,omitempty"`
	Order          int          `json:"order,omitempty"`
	Origin         string       `json:"origin"`
	LoginOrigin    string       `json:"login_origin,omitempty"`
	LoginURL       string       `json:"login_url,omitempty"`
	Home           string       `json:"home,omitempty"`
	List           string       `json:"list"`
	AllowedDomains []string     `json:"allowed_domains"`
	QRSelector     string       `json:"qr_selector,omitempty"`
	QRText         string       `json:"qr_text,omitempty"`
	QRSwitch       string       `json:"qr_switch_selector,omitempty"`
	LoginAdvice    string       `json:"login_advice,omitempty"`
	Docs           *DocsMeta    `json:"docs,omitempty"`
	Identity       IdentitySpec `json:"identity"`
	Notice         *NoticeSpec  `json:"notice,omitempty"`
	Posts          PostsSpec    `json:"posts"`
}

// DocsMeta holds concise metadata used by sitegen to render README tables and docs/<platform>.md.
type DocsMeta struct {
	LoginSummary      string   `json:"login_summary,omitempty"`
	LoginSummaryEN    string   `json:"login_summary_en,omitempty"`
	PostIDLabel       string   `json:"post_id_label,omitempty"`
	NoticeSummary     string   `json:"notice_summary,omitempty"`
	MetricsSummary    string   `json:"metrics_summary,omitempty"`
	Summary           string   `json:"summary,omitempty"`
	ReadCapabilities  []string `json:"read_capabilities,omitempty"`
	BrowserFallback   string   `json:"browser_fallback,omitempty"`
	LoginInstructions string   `json:"login_instructions,omitempty"`
	ExtraNotes        []string `json:"extra_notes,omitempty"`
}

// AttrMatch asserts that an element matching Selector has attribute Attr equal to Equals.
type AttrMatch struct {
	Selector string `json:"selector"`
	Attr     string `json:"attr"`
	Equals   string `json:"equals"`
}

// ValueSource describes one declarative extraction strategy.
type ValueSource struct {
	Type          string     `json:"type"` // url_regex | attr | href_regex | text | text_regex | text_line_regex | text_line_not_prefix | window_path | json_api
	Selector      string     `json:"selector,omitempty"`
	Attr          string     `json:"attr,omitempty"`
	Regex         string     `json:"regex,omitempty"`
	Path          string     `json:"path,omitempty"`            // dot path on window or API JSON
	APIURL        string     `json:"api_url,omitempty"`         // relative API path e.g. /x/web-interface/nav
	ProdAPIOrigin string     `json:"prod_api_origin,omitempty"` // optional cross-subdomain API origin on prod
	LoggedInPath  string     `json:"logged_in_path,omitempty"`  // bool dot path confirming login (window or API)
	LoggedOutCode *int       `json:"logged_out_code,omitempty"` // API code indicating logged out (e.g. -101)
	RequireAttr   *AttrMatch `json:"require_attr,omitempty"`
	PreferWith    string     `json:"prefer_with,omitempty"` // prefer matched element containing this descendant (e.g. "time")
	StripPrefix   string     `json:"strip_prefix,omitempty"`
	AddPrefix     string     `json:"add_prefix,omitempty"`
	ValidateRegex string     `json:"validate_regex,omitempty"`
	FirstLine     bool       `json:"first_line,omitempty"`
	IgnoreDash    bool       `json:"ignore_dash,omitempty"`
	LineIndex     int        `json:"line_index,omitempty"`
	SkipPrefix    string     `json:"skip_prefix,omitempty"` // for text_line_not_prefix (e.g. "@")
}

type IdentitySpec struct {
	CheckLoginBeforeID     bool          `json:"check_login_before_id,omitempty"`
	CrossOriginIsLogin     bool          `json:"cross_origin_is_login,omitempty"`
	VerifyPaths            []string      `json:"verify_paths,omitempty"`
	VerifyIframeSelector   string        `json:"verify_iframe_selector,omitempty"`
	VerifyIframeMinHeight  int           `json:"verify_iframe_min_height,omitempty"`
	VerifyTextRegex        string        `json:"verify_text_regex,omitempty"`
	LoginPaths             []string      `json:"login_paths,omitempty"`
	LoginSelectors         []string      `json:"login_selectors,omitempty"`
	LoginTextRegex         string        `json:"login_text_regex,omitempty"`
	LoginAttr              *AttrMatch    `json:"login_attr,omitempty"`
	CookieName             string        `json:"cookie_name,omitempty"`
	ShellSelector          string        `json:"shell_selector,omitempty"`
	RequireShellOnProd     bool          `json:"require_shell_on_prod,omitempty"`
	RequireShellOrFlag     bool          `json:"require_shell_or_flag,omitempty"`
	LoggedInWindowPath     string        `json:"logged_in_window_path,omitempty"`
	NicknameWaitSelector   string        `json:"nickname_wait_selector,omitempty"`
	NicknamePrefix         string        `json:"nickname_prefix,omitempty"`
	IDSources              []ValueSource `json:"id_sources"`
	NicknameSources        []ValueSource `json:"nickname_sources,omitempty"`
}

type NoticeSpec struct {
	ContainerSelector    string `json:"container_selector"`
	BadgeSelector        string `json:"badge_selector,omitempty"`
	CheckShadow          bool   `json:"check_shadow,omitempty"`
	CheckAria            bool   `json:"check_aria,omitempty"`
	CheckVisibleChildren bool   `json:"check_visible_children,omitempty"`
	ChildSelector        string `json:"child_selector,omitempty"`
	MaxBadgeWidth        int    `json:"max_badge_width,omitempty"`
	RequireBadgeVisible  bool   `json:"require_badge_visible,omitempty"`
	AllowBadgeOnly       bool   `json:"allow_badge_only,omitempty"`
}

type SelectorLabel struct {
	Selector string `json:"selector"`
	Label    string `json:"label"`
}

type VisibilitySpec struct {
	Selector            string            `json:"selector,omitempty"`
	ContainerFlagSel    string            `json:"container_flag_selector,omitempty"`
	ContainerFlagTrue   string            `json:"container_flag_true,omitempty"`
	ContainerFlagFalse  string            `json:"container_flag_false,omitempty"`
	TrueAttr            string            `json:"true_attr,omitempty"`
	TrueAttrLabel       string            `json:"true_attr_label,omitempty"`
	FalseAttrLabel      string            `json:"false_attr_label,omitempty"`
	ExistsFallbackSel   string            `json:"exists_fallback_selector,omitempty"`
	ExistsFallbackLabel string            `json:"exists_fallback_label,omitempty"`
	FirstLine           bool              `json:"first_line,omitempty"`
	RouteToStatusRegex  string            `json:"route_to_status_regex,omitempty"`
	NormalizeMap        map[string]string `json:"normalize_map,omitempty"` // regex -> normalized label
}

type AttrStatusRule struct {
	Attr      string   `json:"attr"`
	EqualsAny []string `json:"equals_any,omitempty"` // uppercase comparison
	Truthy    bool     `json:"truthy,omitempty"`
	Label     string   `json:"label"`
}

type SelectorRegexRule struct {
	Selector  string `json:"selector"`
	Regex     string `json:"regex"`
	LineIndex int    `json:"line_index,omitempty"` // 0 = full text; >0 = 1-based line index (or -1 = all lines joined)
	UseMatch  bool   `json:"use_match,omitempty"`  // true = use regex match[0]; false = use trimmed line/text
}

type StatusSpec struct {
	AttrRules     []AttrStatusRule    `json:"attr_rules,omitempty"`
	SelectorRules []SelectorRegexRule `json:"selector_rules,omitempty"`
}

type MetricSpec struct {
	Name         string `json:"name"`
	Selector     string `json:"selector,omitempty"`
	Attr         string `json:"attr,omitempty"`
	Mode         string `json:"mode,omitempty"` // text | first_line | first_token_or_aria | percent_ratio | positive_int | attr
	FallbackZero bool   `json:"fallback_zero,omitempty"`
	IgnoreDash   bool   `json:"ignore_dash,omitempty"`
}

type MetricPairsSpec struct {
	ItemSelector  string `json:"item_selector"`
	LabelAttr     string `json:"label_attr"`
	ValueSelector string `json:"value_selector"`
}

type PostsAPISpec struct {
	APIURL         string            `json:"api_url"`                   // relative API path e.g. /api/v1/posts
	ProdAPIOrigin  string            `json:"prod_api_origin,omitempty"` // optional cross-subdomain https origin on prod
	ItemsPath      string            `json:"items_path"`                // dot path to items array e.g. data.items
	IDPath         string            `json:"id_path"`                   // dot path per item
	TitlePath      string            `json:"title_path"`                // dot path per item
	PublishedPath  string            `json:"published_path,omitempty"`
	VisibilityPath string            `json:"visibility_path,omitempty"`
	StatusPath     string            `json:"status_path,omitempty"`
	MetricPaths    map[string]string `json:"metric_paths,omitempty"` // metric_name -> dot path
}

type PostsSpec struct {
	PathMatch            string           `json:"path_match,omitempty"` // exact (default) | prefix
	ContainerSelector    string           `json:"container_selector,omitempty"`
	ItemSelector         string           `json:"item_selector,omitempty"`
	ExcludeAttr          string           `json:"exclude_attr,omitempty"`
	BusySelector         string           `json:"busy_selector,omitempty"`
	EmptySelector        string           `json:"empty_selector,omitempty"`
	EmptyTextRegex       string           `json:"empty_text_regex,omitempty"`
	EmptyRequireSelector string           `json:"empty_require_selector,omitempty"`
	TitleMaxLen          int              `json:"title_max_len,omitempty"`
	Dedupe               *bool            `json:"dedupe,omitempty"`
	API                  *PostsAPISpec    `json:"api,omitempty"`
	ID                   []ValueSource    `json:"id,omitempty"`
	Title                []ValueSource    `json:"title,omitempty"`
	TitleFallbacks       []SelectorLabel  `json:"title_fallbacks,omitempty"`
	TitleFallbackPrefix  string           `json:"title_fallback_prefix,omitempty"`
	Published            []ValueSource    `json:"published,omitempty"`
	Visibility           *VisibilitySpec  `json:"visibility,omitempty"`
	Status               *StatusSpec      `json:"status,omitempty"`
	Metrics              []MetricSpec     `json:"metrics,omitempty"`
	MetricPairs          *MetricPairsSpec `json:"metric_pairs,omitempty"`
}

const (
	defaultVerifyPathRE   = `^/(captcha|verify|verification|challenge|checkpoint|two_step_verification|two_factor|recover|login/checkpoint|login/identify|blocked|account/access|auth_platform|recaptcha|accounts/suspended)\b`
	defaultVerifyIframe   = `iframe[src*="hcaptcha"],iframe[src*="arkoselabs"],iframe[src*="funcaptcha"],iframe[src*="recaptcha"]:not([src*="size=invisible"]),iframe[src*="challenges.cloudflare.com"]`
	defaultVerifyTextRE   = `安全验证|请完成验证|接收短信验证码|确认你的身份|双重验证|输入验证码|Verify your identity|Confirm your identity|Two-factor authentication|Enter login code|Are you a robot|Verify it.?s you`
	defaultLoginPathRE    = `^/(login|signin|sign-in|sign_in|register|signup|i/flow/login|ServiceLogin|v3/signin|accounts/login)\b`
	defaultBusySelector   = `[role="progressbar"], [aria-busy="true"], tp-yt-paper-progress`
	defaultEmptySelector  = `[data-testid="emptyState"],[data-testid="empty-state"],.empty-state,.no-content`
	defaultEmptyTextRegex = `暂无作品|暂无帖子|暂无稿件|没有可显示的帖子|没有可显示的内容|No posts yet|No posts available|No content available`
)

// HasMetrics reports whether this declarative Spec extracts per-post engagement metrics.
func (s Spec) HasMetrics() bool {
	return len(s.Posts.Metrics) > 0 || s.Posts.MetricPairs != nil || (s.Posts.API != nil && len(s.Posts.API.MetricPaths) > 0)
}

func baseDomainHost(rawOrigin string) string {
	u, err := url.Parse(strings.TrimSpace(rawOrigin))
	if err != nil {
		return ""
	}
	host := strings.ToLower(strings.TrimSpace(u.Hostname()))
	parts := strings.Split(host, ".")
	if len(parts) >= 2 {
		return parts[len(parts)-2] + "." + parts[len(parts)-1]
	}
	return host
}

func appendUniqueStr(list []string, item string) []string {
	for _, existing := range list {
		if existing == item {
			return list
		}
	}
	return append(list, item)
}

func mergeRegex(custom, fallback string) string {
	c := strings.TrimSpace(custom)
	if c == "" {
		return fallback
	}
	if strings.Contains(c, fallback) {
		return c
	}
	return c + "|" + fallback
}

// WithDefaults fills universal Convention-over-Configuration defaults so new site
// specs only need to declare platform-specific differences (~25-35 lines of JSON).
func (s Spec) WithDefaults() Spec {
	out := s
	if strings.TrimSpace(out.Home) == "" {
		out.Home = "/"
	}
	if strings.TrimSpace(out.DisplayName) == "" && out.Platform != "" {
		out.DisplayName = strings.ToUpper(out.Platform[:1]) + out.Platform[1:]
	}
	if strings.TrimSpace(out.DisplayNameEN) == "" {
		out.DisplayNameEN = out.DisplayName
	}
	if strings.TrimSpace(out.EnvPrefix) == "" && out.Platform != "" {
		out.EnvPrefix = out.EffectiveEnvPrefix()
	}
	if len(out.AllowedDomains) == 0 {
		var doms []string
		if d := baseDomainHost(out.Origin); d != "" {
			doms = appendUniqueStr(doms, d)
		}
		if d := baseDomainHost(out.LoginOrigin); d != "" {
			doms = appendUniqueStr(doms, d)
		}
		out.AllowedDomains = doms
	}

	// Universal identity security guards (never miss /recover, /checkpoint, or CAPTCHA iframes)
	id := out.Identity
	if out.LoginOrigin != "" {
		id.CrossOriginIsLogin = true
	}
	id.VerifyPaths = appendUniqueStr(append([]string(nil), id.VerifyPaths...), defaultVerifyPathRE)
	if strings.TrimSpace(id.VerifyIframeSelector) == "" {
		id.VerifyIframeSelector = defaultVerifyIframe
	}
	if id.VerifyIframeMinHeight <= 0 {
		id.VerifyIframeMinHeight = 100
	}
	id.VerifyTextRegex = mergeRegex(id.VerifyTextRegex, defaultVerifyTextRE)
	id.LoginPaths = appendUniqueStr(append([]string(nil), id.LoginPaths...), defaultLoginPathRE)
	out.Identity = id

	// Universal posts defaults
	p := out.Posts
	if strings.TrimSpace(p.PathMatch) == "" {
		p.PathMatch = "exact"
	}
	if strings.TrimSpace(p.BusySelector) == "" {
		p.BusySelector = defaultBusySelector
	}
	if strings.TrimSpace(p.EmptySelector) == "" {
		p.EmptySelector = defaultEmptySelector
	}
	p.EmptyTextRegex = mergeRegex(p.EmptyTextRegex, defaultEmptyTextRegex)
	if p.TitleMaxLen <= 0 {
		p.TitleMaxLen = 200
	}
	out.Posts = p
	return out
}

// EffectiveEnvPrefix returns EnvPrefix or derives AI_SOCIAL_<UPPER(Platform)>.
func (s Spec) EffectiveEnvPrefix() string {
	if strings.TrimSpace(s.EnvPrefix) != "" {
		return strings.TrimSpace(s.EnvPrefix)
	}
	return "AI_SOCIAL_" + strings.ToUpper(strings.TrimSpace(s.Platform))
}

// VerifyHomeURL returns the canonical home URL for live verification.
func (s Spec) VerifyHomeURL() string {
	home := strings.TrimSpace(s.Home)
	if home == "" {
		home = "/"
	}
	return strings.TrimRight(s.Origin, "/") + home
}

// EffectiveLoginAdvice returns explicit LoginAdvice or a sensible default.
func (s Spec) EffectiveLoginAdvice() string {
	if strings.TrimSpace(s.LoginAdvice) != "" {
		return strings.TrimSpace(s.LoginAdvice)
	}
	if s.QRSelector != "" {
		return "使用 social_account 的 qr 动作在当前会话扫码。"
	}
	loginURL := s.LoginURL
	if loginURL == "" {
		loginURL = s.VerifyHomeURL()
	}
	name := s.DisplayName
	if name == "" {
		name = s.Platform
	}
	return fmt.Sprintf("%s 不支持扫码登录，请用 social_browser(platform=%q, action=\"open\", url=%q, headed=true) 在独立窗口完成登录，或通过 %s_CDP_URL 附着已登录的本地 Chrome。",
		name, s.Platform, loginURL, s.EffectiveEnvPrefix())
}

var slugRE = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)
var domainRE = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$`)

// ValidSlug reports whether a platform slug is safe for profile directories and env prefixes.
func ValidSlug(s string) bool {
	return slugRE.MatchString(s)
}

// Validate checks Spec structure, URL schemes, domain allowlists, and regex safety.
func Validate(s Spec) error {
	s = s.WithDefaults()
	if !ValidSlug(s.Platform) {
		return fmt.Errorf("invalid platform slug %q: use lowercase letters, digits, underscore (start with letter, max 32)", s.Platform)
	}
	if err := validateHTTPSOrigin("origin", s.Origin); err != nil {
		return err
	}
	if s.LoginOrigin != "" {
		if err := validateHTTPSOrigin("login_origin", s.LoginOrigin); err != nil {
			return err
		}
	}
	if s.LoginURL != "" {
		u, err := url.Parse(s.LoginURL)
		if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
			return fmt.Errorf("invalid login_url %q: must be https URL without credentials", s.LoginURL)
		}
	}
	if !strings.HasPrefix(s.Home, "/") {
		return fmt.Errorf("home %q must start with '/'", s.Home)
	}
	if !strings.HasPrefix(s.List, "/") {
		return fmt.Errorf("list %q must start with '/'", s.List)
	}
	if len(s.AllowedDomains) == 0 {
		return errors.New("allowed_domains must not be empty")
	}
	for _, d := range s.AllowedDomains {
		if !domainRE.MatchString(strings.ToLower(strings.TrimSpace(d))) {
			return fmt.Errorf("invalid allowed_domains entry %q", d)
		}
	}
	if len(s.Identity.IDSources) == 0 {
		return errors.New("identity.id_sources must not be empty")
	}
	if s.Posts.PathMatch != "exact" && s.Posts.PathMatch != "prefix" {
		return fmt.Errorf("posts.path_match %q must be \"exact\" or \"prefix\"", s.Posts.PathMatch)
	}
	if s.Posts.API != nil {
		if !strings.HasPrefix(s.Posts.API.APIURL, "/") {
			return fmt.Errorf("posts.api.api_url %q must start with '/'", s.Posts.API.APIURL)
		}
		if s.Posts.API.ProdAPIOrigin != "" {
			if err := validateHTTPSOrigin("posts.api.prod_api_origin", s.Posts.API.ProdAPIOrigin); err != nil {
				return err
			}
		}
		if strings.TrimSpace(s.Posts.API.ItemsPath) == "" || strings.TrimSpace(s.Posts.API.IDPath) == "" || strings.TrimSpace(s.Posts.API.TitlePath) == "" {
			return errors.New("posts.api requires non-empty items_path, id_path, and title_path")
		}
	} else {
		if strings.TrimSpace(s.Posts.ItemSelector) == "" {
			return errors.New("posts.item_selector must not be empty when posts.api is unset")
		}
		if len(s.Posts.ID) == 0 {
			return errors.New("posts.id must not be empty when posts.api is unset")
		}
		if len(s.Posts.Title) == 0 {
			return errors.New("posts.title must not be empty when posts.api is unset")
		}
	}
	for _, src := range s.Identity.IDSources {
		if err := validateSource("identity.id_sources", src); err != nil {
			return err
		}
	}
	for _, src := range s.Identity.NicknameSources {
		if err := validateSource("identity.nickname_sources", src); err != nil {
			return err
		}
	}
	for _, src := range s.Posts.ID {
		if err := validateSource("posts.id", src); err != nil {
			return err
		}
	}
	for _, src := range s.Posts.Title {
		if err := validateSource("posts.title", src); err != nil {
			return err
		}
	}
	for _, src := range s.Posts.Published {
		if err := validateSource("posts.published", src); err != nil {
			return err
		}
	}
	for _, m := range s.Posts.Metrics {
		if strings.TrimSpace(m.Name) == "" {
			return errors.New("posts.metrics entry requires non-empty name")
		}
		switch m.Mode {
		case "", "text", "first_line", "first_token_or_aria", "percent_ratio", "positive_int", "attr":
		default:
			return fmt.Errorf("posts.metrics[%s]: unsupported mode %q", m.Name, m.Mode)
		}
	}
	return nil
}

func validateHTTPSOrigin(field, raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || (u.Path != "" && u.Path != "/") || u.RawQuery != "" {
		return fmt.Errorf("invalid %s %q: must be https://<host> without path or credentials", field, raw)
	}
	return nil
}

func validateSource(field string, src ValueSource) error {
	switch src.Type {
	case "url_regex", "attr", "href_regex", "text", "text_regex", "text_line_regex", "text_line_not_prefix", "window_path", "json_api":
	default:
		return fmt.Errorf("%s: unsupported source type %q", field, src.Type)
	}
	if src.ProdAPIOrigin != "" {
		if err := validateHTTPSOrigin(field+".prod_api_origin", src.ProdAPIOrigin); err != nil {
			return err
		}
	}
	if src.APIURL != "" && !strings.HasPrefix(src.APIURL, "/") {
		return fmt.Errorf("%s: api_url %q must be a relative path starting with '/'", field, src.APIURL)
	}
	return nil
}
