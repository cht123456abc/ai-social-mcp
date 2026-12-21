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
		"list_notifications":    d.notifications,
		"like_feed":             d.like,
		"favorite_feed":         d.favorite,
		"post_comment_to_feed":  d.comment,
		"reply_comment_in_feed": d.comment,
	}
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
