package xiaohongshu

import (
	"context"
	"strings"
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/browser"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

func (d *rodSession) Legacy() social.Legacy {
	return social.Legacy{
		"delete_post":           d.deletePost,
		"check_login_status":    d.loginStatus,
		"get_login_qrcode":      d.loginQRCode,
		"search_feeds":          d.search,
		"get_feed_detail":       d.feedDetail,
		"get_unread_count":      d.unreadCount,
		"list_notifications":    d.notifications,
		"like_feed":             d.like,
		"favorite_feed":         d.favorite,
		"get_creator_stats":     d.creatorStats,
		"get_note_stats":        d.noteStats,
		"post_comment_to_feed":  d.comment,
		"reply_comment_in_feed": d.comment,
	}
}

func (d *rodSession) ValidateLegacy(c *social.Command) social.Result {
	if c.Op == "search_feeds" {
		if _, err := collectSearchFilters(c.Filters); err != nil {
			return social.Fail("invalid_input", "validate", "检查搜索筛选参数。")
		}
	}
	if c.Op == "get_creator_stats" {
		switch c.Days {
		case 0:
			c.Days = 7
		case 7, 30:
		default:
			return social.Fail("invalid_input", "validate", "检查动作、目标、资产、筛选项和字段范围。")
		}
	}
	return social.Success()
}

func (d *rodSession) deletePost(ctx context.Context, c social.Command) social.Result {
	page := d.Page.Context(ctx)
	return browser.DeletePost(page, c, "https://creator.xiaohongshu.com", "/new/note-manager", ownNotes)
}

func (d *rodSession) loginStatus(_ context.Context, _ social.Command) social.Result {
	return social.DataResult(d.owner, map[string]any{"logged_in": d.owner != ""})
}

func (d *rodSession) loginQRCode(ctx context.Context, _ social.Command) social.Result {
	page := d.Page.Context(ctx)
	if d.owner != "" {
		return social.DataResult(d.owner, map[string]any{"logged_in": true})
	}
	img, ok, e := fetchQRCode(ctx, page)
	if e != nil {
		return browserFailure(e)
	}
	if ok {
		return social.DataResult(d.owner, map[string]any{"logged_in": true})
	}
	if !strings.HasPrefix(img, "data:image/") || len(img) > 512*1024 {
		return social.PageError()
	}
	d.TTL = 2 * time.Minute
	return social.DataResult(d.owner, map[string]any{"image": img, "expires_in": 120})
}

func (d *rodSession) search(ctx context.Context, c social.Command) social.Result {
	page := d.Page.Context(ctx)
	feeds, err := searchFeeds(ctx, page, c.Keyword, c.Filters)
	if err != nil {
		return browserFailure(err)
	}
	return d.feeds(feeds)
}

func (d *rodSession) feedDetail(ctx context.Context, c social.Command) social.Result {
	page := d.Page.Context(ctx)
	v, e := getFeedDetail(ctx, page, c.Feed, d.tokens["n:"+c.Feed])
	if e != nil {
		return browserFailure(e)
	}
	n := v.Note
	if n.NoteID != c.Feed {
		return social.PageError()
	}
	if c.Brief {
		return social.DataResult(d.owner, map[string]any{"id": n.NoteID, "title": n.Title, "content": n.Desc, "user_id": n.User.UserID})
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
	return social.DataResult(d.owner, data)
}

func (d *rodSession) unreadCount(ctx context.Context, _ social.Command) social.Result {
	page := d.Page.Context(ctx)
	v, e := getUnreadCount(ctx, page, true)
	if e != nil {
		return browserFailure(e)
	}
	return social.DataResult(d.owner, map[string]any{"mentions": v.Mentions, "likes": v.Likes, "connections": v.Connections, "unread": v.Unread})
}

func (d *rodSession) notifications(ctx context.Context, c social.Command) social.Result {
	page := d.Page.Context(ctx)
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
}

func (d *rodSession) like(ctx context.Context, c social.Command) social.Result {
	page := d.Page.Context(ctx)
	if e := toggleFeedInteract(ctx, page, c.Feed, d.tokens["n:"+c.Feed], selectorLikeButton, !c.Undo, func(liked, _ bool) bool { return liked }); e != nil {
		return social.Uncertain("")
	}
	return social.Receipt(c, c.Feed, "verified")
}

func (d *rodSession) favorite(ctx context.Context, c social.Command) social.Result {
	page := d.Page.Context(ctx)
	if e := toggleFeedInteract(ctx, page, c.Feed, d.tokens["n:"+c.Feed], selectorCollectButton, !c.Undo, func(_, collected bool) bool { return collected }); e != nil {
		return social.Uncertain("")
	}
	return social.Receipt(c, c.Feed, "verified")
}

func (d *rodSession) creatorStats(ctx context.Context, c social.Command) social.Result {
	page := d.Page.Context(ctx)
	v, e := getCreatorStats(ctx, page, c.Days)
	if e != nil {
		return browserFailure(e)
	}
	return social.DataResult(d.owner, map[string]any{
		"days": c.Days, "overview": v.Overview, "change": v.Change, "daily": v.Daily,
		"sources": v.Sources, "notes": v.Notes, "notes_total": v.NotesTotal,
		"fans": v.Fans, "fans_daily": v.FansDaily, "active_fans": v.ActiveFans,
	})
}

func (d *rodSession) noteStats(ctx context.Context, c social.Command) social.Result {
	page := d.Page.Context(ctx)
	v, e := getNoteStats(ctx, page, c.Feed)
	if e != nil {
		return browserFailure(e)
	}
	if v.NoteID != c.Feed {
		return social.PageError()
	}
	return social.DataResult(d.owner, map[string]any{"note_id": v.NoteID, "stats": v})
}

func (d *rodSession) comment(ctx context.Context, c social.Command) social.Result {
	page := d.Page.Context(ctx)
	token := d.tokens["n:"+c.Feed]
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
