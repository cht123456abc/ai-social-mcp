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
	Home           string       `json:"home"`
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

type PostsSpec struct {
	PathMatch            string           `json:"path_match,omitempty"` // exact (default) | prefix
	ContainerSelector    string           `json:"container_selector,omitempty"`
	ItemSelector         string           `json:"item_selector"`
	ExcludeAttr          string           `json:"exclude_attr,omitempty"`
	BusySelector         string           `json:"busy_selector,omitempty"`
	EmptySelector        string           `json:"empty_selector,omitempty"`
	EmptyTextRegex       string           `json:"empty_text_regex,omitempty"`
	EmptyRequireSelector string           `json:"empty_require_selector,omitempty"`
	TitleMaxLen          int              `json:"title_max_len,omitempty"`
	Dedupe               *bool            `json:"dedupe,omitempty"`
	ID                   []ValueSource    `json:"id"`
	Title                []ValueSource    `json:"title"`
	TitleFallbacks       []SelectorLabel  `json:"title_fallbacks,omitempty"`
	TitleFallbackPrefix  string           `json:"title_fallback_prefix,omitempty"`
	Published            []ValueSource    `json:"published,omitempty"`
	Visibility           *VisibilitySpec  `json:"visibility,omitempty"`
	Status               *StatusSpec      `json:"status,omitempty"`
	Metrics              []MetricSpec     `json:"metrics,omitempty"`
	MetricPairs          *MetricPairsSpec `json:"metric_pairs,omitempty"`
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
	return strings.TrimRight(s.Origin, "/") + s.Home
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
	if strings.TrimSpace(s.Posts.ItemSelector) == "" {
		return errors.New("posts.item_selector must not be empty")
	}
	if len(s.Posts.ID) == 0 {
		return errors.New("posts.id must not be empty")
	}
	if len(s.Posts.Title) == 0 {
		return errors.New("posts.title must not be empty")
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
