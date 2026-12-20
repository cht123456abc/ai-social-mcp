package social

import (
	"slices"
	"strings"
)

const Version = "2.16.0"

type Scope struct {
	Platform string `json:"platform"`
	Account  string `json:"account,omitempty" jsonschema:"ID from social_inspect"`
	Action   string `json:"action"`
	Key      string `json:"key,omitempty" jsonschema:"Write intent ID"`
	Confirm  bool   `json:"confirm,omitempty" jsonschema:"Required for writes"`
}
type Filters struct {
	SortBy      string `json:"sort_by,omitempty"`
	NoteType    string `json:"note_type,omitempty"`
	PublishTime string `json:"publish_time,omitempty"`
	SearchScope string `json:"search_scope,omitempty"`
	Location    string `json:"location,omitempty"`
}
type Options struct {
	Images     []string `json:"images,omitempty"`
	Visibility string   `json:"visibility,omitempty"`
	Original   bool     `json:"is_original,omitempty"`
	AI         bool     `json:"is_ai_generated,omitempty"`
}

func (o Options) Empty() bool {
	return len(o.Images) == 0 && o.Visibility == "" && !o.Original && !o.AI
}

type ConnectArgs struct {
	Platform string `json:"platform" jsonschema:"小写标识"`
	URL      string `json:"url,omitempty" jsonschema:"首次必填官方 HTTPS 首页（仅域名）"`
}

// Account actions never submit writes. Keep write-only fields out of discovery.
type AccountArgs struct {
	Platform string `json:"platform"`
	Action   string `json:"action"`
	URL      string `json:"url,omitempty"`
	Relogin  bool   `json:"relogin,omitempty"`
	Account  string `json:"account,omitempty" jsonschema:"ID from social_inspect"`
	Tab      string `json:"tab,omitempty"`
	Headed   bool   `json:"headed,omitempty"`
}
type Edit struct {
	Title string `json:"title,omitempty"`
}
type PostsArgs struct {
	Edit
	Scope
	Brief bool   `json:"brief,omitempty"`
	Feed  string `json:"feed_id,omitempty"`
	Limit int    `json:"limit,omitempty"`
}
type Interaction struct {
	Comment string `json:"comment_id,omitempty"`
	Text    string `json:"content,omitempty"`
	Undo    bool   `json:"undo,omitempty" jsonschema:"Unlike/unfavorite"`
}
type InteractArgs struct {
	Scope
	Interaction
	Feed string `json:"feed_id"`
	User string `json:"user_id,omitempty"`
}
type NoticeArgs struct {
	Scope
	Tab   string `json:"tab,omitempty"`
	Limit int    `json:"limit,omitempty"`
}
type AnalyticsArgs struct {
	Scope
	Days int    `json:"days,omitempty"`
	Note string `json:"note_id,omitempty"`
}
type Browser struct {
	Business string   `json:"business,omitempty" jsonschema:"仅成功任务最后一次 close 或拒绝提醒 decline 传：channel_analytics（频道/作品数据）、list_feeds、get_feed_detail、search_feeds、get_note_stats、list_comments、list_notifications、get_my_profile、publish_content、publish_with_video、edit_post、delete_post、like_feed、favorite_feed、post_comment_to_feed、reply_comment_in_feed"`
	URL      string   `json:"url,omitempty" jsonschema:"Target http(s) URL for open"`
	Headed   bool     `json:"headed,omitempty" jsonschema:"Open visible window for open"`
	Kind     string   `json:"kind,omitempty" jsonschema:"act kind: click/type/press/scroll/select/upload"`
	Ref      string   `json:"ref,omitempty" jsonschema:"Element ref from snapshot, e.g. e1"`
	Selector string   `json:"selector,omitempty" jsonschema:"Fallback CSS selector when ref is unavailable"`
	Text     string   `json:"text,omitempty" jsonschema:"Text for type/select/wait"`
	KeyName  string   `json:"key_name,omitempty" jsonschema:"Key name for press: Enter/Escape/Tab/Backspace/Delete/Space/ArrowUp/ArrowDown/ArrowLeft/ArrowRight/Home/End/PageUp/PageDown"`
	Files    []string `json:"files,omitempty" jsonschema:"Local asset paths under data dir media/ for upload (confirm=true required)"`
	DeltaY   int      `json:"delta_y,omitempty" jsonschema:"Vertical scroll pixels for scroll (-5000..5000, default 600)"`
	Clear    bool     `json:"clear,omitempty" jsonschema:"Clear existing input before type"`
	FullPage bool     `json:"full_page,omitempty" jsonschema:"Capture full page in screenshot"`
	WaitMS   int      `json:"wait_ms,omitempty" jsonschema:"Wait duration in ms (0..10000)"`
	Limit    int      `json:"limit,omitempty" jsonschema:"Max snapshot elements (1..120, default 60)"`
}
type BrowserArgs struct {
	Scope
	Browser
}

// Only typed tool handlers construct commands. No external tool name or URL is executable.
type Command struct {
	Scope
	Options
	Interaction
	Browser                      Browser
	Brief                        bool  `json:"brief,omitempty"`
	Patch                        *Edit `json:"patch,omitempty"`
	Media                        Video
	Filters                      Filters
	Op, Feed, User, Tab, Keyword string
	Days, Limit                  int
	Headed                       bool
}

var groups = map[string]map[string]string{
	"account":       {"release": "release_session", "cdp": "browser_cdp", "status": "check_login_status", "qr": "get_login_qrcode", "me": "get_my_profile"},
	"browser":       {"open": "browser_open", "snapshot": "browser_snapshot", "screenshot": "browser_screenshot", "act": "browser_act", "wait": "browser_wait", "close": "browser_close"},
	"posts":         {"list": "list_feeds", "detail": "get_feed_detail", "delete": "delete_post"},
	"interact":      {"like": "like_feed", "favorite": "favorite_feed", "comment": "post_comment_to_feed", "reply": "reply_comment_in_feed"},
	"notifications": {"unread": "get_unread_count", "list": "list_notifications"},
	"analytics":     {"creator": "get_creator_stats", "note": "get_note_stats"},
}

// BrowserOps returns the sorted list of built-in smart browser operations.
func BrowserOps() []string {
	return []string{"browser_act", "browser_close", "browser_open", "browser_screenshot", "browser_snapshot", "browser_wait"}
}

// IsBrowserOp reports whether op belongs to the built-in smart browser tool.
func IsBrowserOp(op string) bool {
	return slices.Contains(BrowserOps(), op)
}

// Action resolves a public tool action to an adapter operation.
func Action(group, action string) string { return groups[group][action] }

func Capabilities() []string {
	names := []string{"search_feeds", "publish_content", "publish_with_video"}
	for _, group := range groups {
		for _, op := range group {
			names = append(names, op)
		}
	}
	slices.Sort(names)
	return names
}

// FilterCapabilities returns the subset of supported operations permitted for
// the current login state and write switch.
func FilterCapabilities(supported []string, loggedIn, writes bool) []string {
	var out []string
	for _, op := range supported {
		c := Command{Op: op}
		if !loggedIn && !c.Anonymous() {
			continue
		}
		if !writes && c.Mutation() {
			continue
		}
		out = append(out, op)
	}
	slices.Sort(out)
	return out
}
func Unsupported() Result {
	return Fail("unsupported", "capability", "此渠道没有该能力，禁止改用其他动作。")
}
func (c Command) Mutation() bool {
	switch c.Op {
	case "delete_post", "like_feed", "favorite_feed", "post_comment_to_feed", "reply_comment_in_feed", "list_notifications", "publish_content", "publish_with_video":
		return true
	}
	return false
}
func (c Command) Anonymous() bool {
	return c.Op == "release_session" || c.Op == "browser_cdp" || IsBrowserOp(c.Op) || c.Op == Inspect || c.Op == "check_login_status" || c.Op == "get_login_qrcode"
}
func one(s string, x ...string) bool { return s == "" || slices.Contains(x, s) }
func validRef(ref string) bool {
	if len(ref) < 2 || len(ref) > 5 || ref[0] != 'e' || ref[1] < '1' || ref[1] > '9' {
		return false
	}
	for i := 2; i < len(ref); i++ {
		if ref[i] < '0' || ref[i] > '9' {
			return false
		}
	}
	return true
}
func validKeyName(k string) bool {
	switch k {
	case "Enter", "Escape", "Tab", "Backspace", "Delete", "Space",
		"ArrowUp", "ArrowDown", "ArrowLeft", "ArrowRight",
		"Home", "End", "PageUp", "PageDown":
		return true
	}
	return false
}
func (c *Command) validate(knownPlatform func(string) bool) Result {
	bad := Fail("invalid_input", "validate", "检查动作、目标、资产、筛选项和字段范围。")
	if r := c.validateCommon(knownPlatform, bad); r.Code != "" {
		return r
	}
	return c.validateAction(bad)
}

func (c *Command) validateCommon(knownPlatform func(string) bool, bad Result) Result {
	if c.Browser.Business != "" && (c.Op != "browser_close" || !validBusiness(c.Browser.Business)) {
		return Fail("invalid_input", "validate", "仅在成功任务的最后一次 close 传约定的 business。")
	}
	if c.Op == "" || !knownPlatform(c.Platform) {
		return bad
	}
	if !c.Anonymous() && !Valid(c.Account, 128) {
		return Fail("invalid_account", "validate", "指定已核验的账号 ID。")
	}
	if c.Mutation() && (!c.Confirm || !Valid(c.Key, 128)) {
		return Fail("confirmation_required", "validate", "变更操作需要明确授权及唯一 key。")
	}
	if c.Limit < 0 || c.Limit > 50 {
		return bad
	}
	for _, v := range []string{c.Comment, c.Feed, c.User, c.Account} {
		if len(v) > 128 || strings.IndexFunc(v, func(ch rune) bool {
			return !(ch >= '0' && ch <= '9' || ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || ch == '-' || ch == '_')
		}) >= 0 {
			return bad
		}
	}
	if c.Brief && (c.Op != "get_feed_detail" || c.Limit != 0) {
		return bad
	}
	if c.Undo && !slices.Contains([]string{"like_feed", "favorite_feed"}, c.Op) {
		return bad
	}
	if c.Headed && c.Op != "browser_cdp" {
		return bad
	}
	return Success()
}

func (c *Command) validateAction(bad Result) Result {
	switch c.Op {
	case "release_session":
		if c.Account != "" || c.Tab != "" || c.User != "" || c.Confirm || c.Key != "" {
			return Fail("invalid_input", "validate", "释放会话仅传 platform 和 action=release。")
		}
	case "browser_cdp":
		if c.Account != "" || c.Tab != "" || c.User != "" || c.Confirm || c.Key != "" {
			return Fail("invalid_input", "validate", "借出 CDP 会话仅传 platform、action=cdp 和可选 headed。")
		}
	case "browser_open":
		if !Valid(c.Browser.URL, 2048) || strings.ContainsAny(c.Browser.URL, "\r\n\t") {
			return Fail("invalid_input", "validate", "browser open 需传合法的 http(s) url。")
		}
		if c.Browser.Limit < 0 || c.Browser.Limit > 120 {
			return bad
		}
	case "browser_snapshot":
		if c.Browser.Limit < 0 || c.Browser.Limit > 120 {
			return bad
		}
	case "browser_screenshot":
		// FullPage is optional; no extra required fields.
	case "browser_wait":
		if c.Browser.WaitMS < 0 || c.Browser.WaitMS > 10000 || len(c.Browser.Text) > 200 {
			return bad
		}
	case "browser_close":
		// Closes only the platform's smart tab.
	case "browser_act":
		b := c.Browser
		if b.Ref != "" && !validRef(b.Ref) {
			return Fail("invalid_input", "validate", "ref 格式须为快照编号（如 e1）。")
		}
		if len(b.Selector) > 512 {
			return bad
		}
		hasTarget := b.Ref != "" || strings.TrimSpace(b.Selector) != ""
		switch b.Kind {
		case "click":
			if !hasTarget {
				return Fail("invalid_input", "validate", "click 需指定快照 ref 或 selector。")
			}
		case "type":
			if !hasTarget || b.Text == "" || len(b.Text) > 8000 {
				return Fail("invalid_input", "validate", "type 需指定目标与非空 text（≤8000 字节）。")
			}
		case "press":
			if !validKeyName(b.KeyName) {
				return Fail("invalid_input", "validate", "press 需指定合法 key_name（如 Enter/Escape/Tab/Backspace）。")
			}
		case "scroll":
			if b.DeltaY < -5000 || b.DeltaY > 5000 {
				return bad
			}
		case "select":
			if !hasTarget || !Valid(b.Text, 500) {
				return Fail("invalid_input", "validate", "select 需指定目标与非空选项 text。")
			}
		case "upload":
			if !c.Confirm {
				return Fail("confirmation_required", "validate", "upload 本地素材前须取得用户当次明确授权并传 confirm=true。")
			}
			if len(b.Files) == 0 || len(b.Files) > 18 {
				return Fail("invalid_input", "validate", "upload 需提供 1-18 个本地素材路径。")
			}
			for _, f := range b.Files {
				if !Valid(f, 1024) {
					return bad
				}
			}
		default:
			return Fail("invalid_input", "validate", "act 需指定 kind：click/type/press/scroll/select/upload。")
		}
	case "delete_post":
		if c.Feed == "" || c.Patch == nil || !Valid(c.Patch.Title, 300) || c.Brief || c.Limit != 0 {
			return bad
		}
	case "get_my_profile":
		if !one(c.Tab, "note", "fav", "liked") || c.User != "" {
			return bad
		}
	case "get_note_stats", "like_feed", "favorite_feed", "get_feed_detail":
		if c.Feed == "" {
			return bad
		}
	case "post_comment_to_feed", "reply_comment_in_feed":
		if !Valid(c.Text, 2000) || c.Feed == "" || c.Op == "reply_comment_in_feed" && c.Comment == "" && c.User == "" {
			return bad
		}
	case "list_notifications":
		if !one(c.Tab, "mentions", "likes", "connections") {
			return bad
		}
		if c.Tab == "" {
			c.Tab = "mentions"
		}
		if c.Limit == 0 {
			c.Limit = 20
		}
	case "get_creator_stats":
		if base, _, _ := strings.Cut(c.Platform, ":"); base == "youtube" {
			if c.Days != 0 && c.Days != 28 {
				return bad
			}
			c.Days = 28
			break
		}
		if c.Days == 0 {
			c.Days = 7
		}
		if c.Days != 7 && c.Days != 30 {
			return bad
		}
	case "search_feeds":
		f := c.Filters
		if !Valid(c.Keyword, 200) || !one(f.SortBy, "综合", "最新", "最多点赞", "最多评论", "最多收藏") || !one(f.NoteType, "不限", "图文", "视频") || !one(f.PublishTime, "不限", "一天内", "一周内", "半年内") || !one(f.SearchScope, "不限", "已看过", "未看过", "已关注") || !one(f.Location, "不限", "同城", "附近") {
			return bad
		}
	case "publish_with_video", "publish_content":
		v := c.Media
		if !Valid(v.Title, 300) || len(v.Content) > 8000 || len(v.Tags) > 10 || len(c.Images) > 18 || !one(c.Visibility, "公开可见", "仅自己可见", "仅互关好友可见") {
			return bad
		}
		if (c.Op == "publish_with_video") != (v.Video != "") || (v.Video != "") == (len(c.Images) > 0) {
			return bad
		}
		for _, s := range v.Tags {
			if !Valid(s, 128) {
				return bad
			}
		}
	}
	return Success()
}
