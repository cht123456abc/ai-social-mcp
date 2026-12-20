package xiaohongshu

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/browser"
	"github.com/cht123456abc/ai-social-mcp/internal/media"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

func New(root, chrome string, writes bool) social.Driver { return newRodDriver(root, chrome, writes) }

// A project-owned browser profile. Neither the user's daily Chrome nor any external
// cookie file is attached. The page lease spans identity check and action.
type rodDriver struct {
	*browser.Session
	profile string
	owner   string
	writes  bool
	tokens  map[string]string
}

func newRodDriver(root, chrome string, writes bool) *rodDriver {
	s := browser.New(root, "xhs-profile", chrome)
	s.PlatformName = "xiaohongshu"
	d := &rodDriver{Session: s, tokens: map[string]string{}, writes: writes}
	d.OnStop = func() { clear(d.tokens) }
	return d
}

func (d *rodDriver) SetProfile(alias string) {
	if alias == "" {
		return
	}
	d.profile = alias
	d.SetProfileSuffix(alias)
}

func (d *rodDriver) Source() string { return "xhs-rod" }
func (d *rodDriver) Supports(op string) bool {
	return op == social.Inspect || slices.Contains(social.Capabilities(), op)
}

func browserFailure(e error) social.Result {
	switch {
	case errors.Is(e, errVerificationRequired):
		return social.Fail("verification", "account", "需用户完成平台验证。")
	case errors.Is(e, errLoginRequired):
		return social.Fail("login_required", "account", "需用户重新登录。")
	case errors.Is(e, errStatsPermRequired), errors.Is(e, errStatsPermPending):
		return social.Fail("permission", "account", "请由用户核对创作者权限。")
	case errors.Is(e, context.Canceled), errors.Is(e, context.DeadlineExceeded):
		return social.Fail("timeout", "read", "核对页面状态。")
	default:
		return social.PageError()
	}
}

func (d *rodDriver) Prepare(ctx context.Context, c social.Command) social.Result {
	d.Acquire(30 * time.Second)
	if c.Mutation() && !d.writes {
		return social.Fail("permission", "preflight", "独立浏览器当前禁止写入。")
	}
	if ctx.Err() != nil {
		return social.Fail("cancelled", "preflight", "本次操作已取消。")
	}
	if d.Start() != nil {
		return social.Fail("browser_unavailable", "browser", "检查 Chrome 和独立会话占用。")
	}
	ok, err := checkLogin(ctx, d.Page)
	if err != nil {
		return browserFailure(err)
	}
	if e := checkPageBlocked(d.Page.Context(ctx)); e != nil && !errors.Is(e, errLoginRequired) {
		return browserFailure(e)
	}
	id := ""
	name := ""
	if ok {
		me, e := currentUser(ctx, d.Page)
		if e != nil || me == nil || !social.Valid(me.UserID, 128) {
			return social.Fail("identity_unknown", "account", "无法读取稳定用户 ID。")
		}
		id = me.UserID
		name = strings.TrimSpace(me.Nickname)
	}
	if d.owner != id {
		clear(d.tokens)
		d.owner = id
	}
	data := map[string]any{"logged_in": ok, "writes_enabled": d.writes}
	if d.profile != "" {
		data["profile"] = d.profile
	}
	if name != "" {
		data["nickname"] = name
	}
	r := social.DataResult(id, data)
	if c.Op == social.Inspect {
		r.Capabilities = social.FilterCapabilities(social.Capabilities(), ok, d.writes)
		return r
	}
	if c.Anonymous() || c.Account != id {
		return r
	}
	if c.Feed != "" && c.Op != "get_note_stats" && c.Op != "delete_post" && d.tokens["n:"+c.Feed] == "" {
		return social.Fail("reference_required", "preflight", "先在本会话通过首页、主页、搜索或通知获取该笔记。")
	}
	if c.Op == "publish_content" || c.Op == "publish_with_video" {
		for _, path := range append(slices.Clone(c.Images), c.Media.Video) {
			if path == "" {
				continue
			}
			if !d.asset(path) {
				return social.Fail("invalid_asset", "preflight", "仅可使用项目 .local/data/media 内的普通素材文件。")
			}
		}
	}
	return r
}

func (d *rodDriver) asset(path string) bool { return media.Valid(d.Root, path) }

func (d *rodDriver) remember(kind, id, token string) {
	if id == "" || token == "" {
		return
	}
	if len(d.tokens) >= 512 {
		clear(d.tokens)
	}
	d.tokens[kind+id] = token
}

func (d *rodDriver) feeds(feeds []feed) social.Result {
	return feedResult(d.owner, feeds, d.remember)
}

func feedResult(owner string, feeds []feed, remember func(string, string, string)) social.Result {
	r := social.DataResult(owner, nil)
	for _, f := range feeds {
		if len(r.Items) >= 5 {
			break
		}
		if f.ID == "" {
			continue
		}
		if remember != nil {
			remember("n:", f.ID, f.XsecToken)
		}
		r.Items = append(r.Items, social.Item{ID: f.ID, Title: shorten(f.NoteCard.DisplayTitle, 80)})
	}
	return r
}

func shorten(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

func (d *rodDriver) Perform(ctx context.Context, c social.Command) social.Result {
	page := d.Page.Context(ctx)
	result := func(data map[string]any) social.Result { return social.DataResult(d.owner, data) }
	token := d.tokens["n:"+c.Feed]
	switch c.Op {
	case "delete_post":
		return browser.DeletePost(page, c, "https://creator.xiaohongshu.com", "/new/note-manager", ownNotes)
	case "check_login_status":
		return result(map[string]any{"logged_in": d.owner != ""})
	case "get_login_qrcode":
		if d.owner != "" {
			return result(map[string]any{"logged_in": true})
		}
		img, ok, e := fetchQRCode(ctx, page)
		if e != nil {
			return browserFailure(e)
		}
		if ok {
			return result(map[string]any{"logged_in": true})
		}
		if !strings.HasPrefix(img, "data:image/") || len(img) > 512*1024 {
			return social.PageError()
		}
		d.TTL = 2 * time.Minute
		return result(map[string]any{"image": img, "expires_in": 120})
	case "list_feeds":
		feeds, err := listFeeds(ctx, page, true)
		if err != nil {
			return browserFailure(err)
		}
		return d.feeds(feeds)
	case "search_feeds":
		feeds, err := searchFeeds(ctx, page, c.Keyword, c.Filters)
		if err != nil {
			return browserFailure(err)
		}
		return d.feeds(feeds)
	case "get_my_profile":
		tab, e := parseProfileTab(c.Tab)
		if e != nil {
			return social.Unsupported()
		}
		v, e := myProfile(ctx, page, tab, true)
		if e != nil {
			return browserFailure(e)
		}
		r := d.feeds(v.Feeds)
		r.Data = map[string]any{"user_id": d.owner, "profile": v.UserBasicInfo, "interactions": v.Interactions}
		return r
	case "get_feed_detail":
		v, e := getFeedDetail(ctx, page, c.Feed, token)
		if e != nil {
			return browserFailure(e)
		}
		n := v.Note
		if n.NoteID != c.Feed {
			return social.PageError()
		}
		if c.Brief {
			return result(map[string]any{"id": n.NoteID, "title": n.Title, "content": n.Desc, "user_id": n.User.UserID})
		}
		limit := c.Limit
		if limit == 0 {
			limit = 10
		}
		list := v.Comments.List[:min(limit, len(v.Comments.List))]
		data := map[string]any{
			"id": n.NoteID, "title": n.Title, "content": n.Desc, "user_id": n.User.UserID,
			"author": n.User, "interaction": n.InteractInfo, "liked": n.InteractInfo.Liked,
			"collected": n.InteractInfo.Collected,
			"comments":  list, "has_more": v.Comments.HasMore || len(list) < len(v.Comments.List),
		}
		if len(n.ImageList) > 0 {
			data["images"] = n.ImageList
		}
		if n.Video != nil {
			data["video"] = n.Video
		}
		return result(data)
	case "get_unread_count":
		v, e := getUnreadCount(ctx, page, true)
		if e != nil {
			return browserFailure(e)
		}
		return result(map[string]any{"mentions": v.Mentions, "likes": v.Likes, "connections": v.Connections, "unread": v.Unread})
	case "list_notifications":
		tab, e := parseNotificationTab(c.Tab)
		if e != nil {
			return social.Unsupported()
		}
		v, e := listNotifications(ctx, page, tab, c.Limit)
		if e != nil || v.Tab != tab {
			return social.Uncertain("")
		}
		for i := range v.Items {
			item := &v.Items[i]
			d.remember("n:", item.FeedID, item.FeedXsecToken)
			item.FeedXsecToken = ""
			item.From.XsecToken = ""
		}
		r := social.Receipt(c, "list-"+social.Digest(v)[:20], "verified")
		r.Data = map[string]any{"items": v.Items, "filtered": v.Filtered, "tab": v.Tab}
		return r
	case "like_feed":
		if e := toggleFeedInteract(ctx, page, c.Feed, token, selectorLikeButton, !c.Undo, func(liked, _ bool) bool { return liked }); e != nil {
			return social.Uncertain("")
		}
		return social.Receipt(c, c.Feed, "verified")
	case "favorite_feed":
		if e := toggleFeedInteract(ctx, page, c.Feed, token, selectorCollectButton, !c.Undo, func(_, collected bool) bool { return collected }); e != nil {
			return social.Uncertain("")
		}
		return social.Receipt(c, c.Feed, "verified")
	case "get_creator_stats":
		v, e := getCreatorStats(ctx, page, c.Days)
		if e != nil {
			return browserFailure(e)
		}
		return result(map[string]any{
			"days": c.Days, "overview": v.Overview, "change": v.Change, "daily": v.Daily,
			"sources": v.Sources, "notes": v.Notes, "notes_total": v.NotesTotal,
			"fans": v.Fans, "fans_daily": v.FansDaily, "active_fans": v.ActiveFans,
		})
	case "get_note_stats":
		v, e := getNoteStats(ctx, page, c.Feed)
		if e != nil {
			return browserFailure(e)
		}
		if v.NoteID != c.Feed {
			return social.PageError()
		}
		return result(map[string]any{"note_id": v.NoteID, "stats": v})
	case "post_comment_to_feed", "reply_comment_in_feed":
		return d.comment(ctx, c, token)
	case "publish_content", "publish_with_video":
		return d.publish(ctx, c)
	}
	return social.Unsupported()
}

func (d *rodDriver) comment(ctx context.Context, c social.Command, token string) social.Result {
	page := d.Page.Context(ctx)
	var e error
	if c.Op == "post_comment_to_feed" {
		e = postComment(ctx, page, c.Feed, token, c.Text)
	} else {
		e = replyComment(ctx, page, c.Feed, token, c.Comment, c.User, c.Text)
	}
	if e != nil {
		return social.Uncertain("")
	}
	comments, err := getFeedDetail(ctx, page, c.Feed, token)
	if err != nil || comments.Note.NoteID != c.Feed {
		return social.Uncertain("")
	}
	for _, m := range comments.Comments.List {
		if c.Op == "post_comment_to_feed" && m.UserInfo.UserID == c.Account && m.Content == c.Text && m.ID != "" {
			return social.Receipt(c, m.ID, "verified")
		}
		if c.Op == "reply_comment_in_feed" && ((c.Comment != "" && m.ID == c.Comment) || (c.Comment == "" && m.UserInfo.UserID == c.User)) {
			for _, reply := range m.SubComments {
				if reply.UserInfo.UserID == c.Account && reply.Content == c.Text && reply.ID != "" {
					return social.Receipt(c, reply.ID, "verified")
				}
			}
		}
	}
	return social.Uncertain("")
}

func (d *rodDriver) publish(ctx context.Context, c social.Command) social.Result {
	page := d.Page.Context(ctx)
	prior, e := myProfile(ctx, page, tabNotes, true)
	if e != nil {
		return social.Uncertain("")
	}
	if e := publishNote(ctx, page, c); e != nil {
		return social.Uncertain("")
	}
	after, e := myProfile(ctx, page, tabNotes, false)
	if e != nil {
		return social.Uncertain("")
	}
	id := newPostID(prior.Feeds, after.Feeds, c)
	if id == "" {
		return social.Uncertain("")
	}
	d.feeds(after.Feeds)
	return social.Receipt(c, id, "verified")
}

func newPostID(before, after []feed, c social.Command) string {
	old := map[string]bool{}
	for _, f := range before {
		old[f.ID] = true
	}
	found := ""
	for _, f := range after {
		n := f.NoteCard
		if f.ID == "" || old[f.ID] || n.DisplayTitle != c.Media.Title || n.User.UserID != c.Account || (c.Op == "publish_with_video") != (n.Type == "video") {
			continue
		}
		if found != "" {
			return ""
		}
		found = f.ID
	}
	return found
}

// Fingerprint hashes local media contents for duplicate detection across renames.
func (d *rodDriver) Fingerprint(ctx context.Context, c *social.Command) error {
	hash := func(path string) (string, error) {
		return media.Hash(ctx, d.Root, path, nil)
	}
	if c.Media.Video != "" {
		v, e := hash(c.Media.Video)
		if e != nil {
			return e
		}
		c.Media.Video = v
	}
	c.Images = slices.Clone(c.Images)
	for i, img := range c.Images {
		v, e := hash(img)
		if e != nil {
			return e
		}
		c.Images[i] = v
	}
	return nil
}
