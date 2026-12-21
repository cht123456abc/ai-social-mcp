package xiaohongshu

import (
	"context"
	"errors"
	"regexp"

	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

type searchInput struct {
	Keyword string         `json:"keyword"`
	Filters social.Filters `json:"filters,omitempty"`
}
type detailInput struct {
	Feed  string `json:"feed_id"`
	Brief bool   `json:"brief,omitempty" jsonschema:"只取正文和基本字段"`
	Limit int    `json:"limit,omitempty" jsonschema:"评论上限 1 至 50，默认 10"`
}
type statsInput struct {
	Feed string `json:"note_id"`
}
type daysInput struct {
	Days int `json:"days,omitempty" jsonschema:"7 或 30，默认 7 天"`
}

var refID = regexp.MustCompile("^[A-Za-z0-9_-]{1,128}$")

func validateSearch(in searchInput) error {
	if !social.Valid(in.Keyword, 200) {
		return errors.New("missing keyword")
	}
	_, err := collectSearchFilters(in.Filters)
	return err
}
func validateDetail(in detailInput) error {
	if !refID.MatchString(in.Feed) || in.Limit < 0 || in.Limit > 50 || in.Brief && in.Limit != 0 {
		return errors.New("invalid note or limit")
	}
	return nil
}
func validateStats(in statsInput) error {
	if !refID.MatchString(in.Feed) {
		return errors.New("invalid note")
	}
	return nil
}
func validateDays(in daysInput) error {
	if in.Days != 0 && in.Days != 7 && in.Days != 30 {
		return errors.New("invalid period")
	}
	return nil
}
func sameReader(ctx context.Context, v social.View) social.Result {
	me, err := currentUser(ctx, v.Page)
	if err != nil || me.UserID != v.Account {
		return social.Fail("account_mismatch", "account", "读取时本人账号发生变化或已不可核实。")
	}
	return social.Success()
}

// Studio has a different origin. Check its labelled owner on both sides
// of the read, then return to the verified main site before releasing data.
func checkStudio(ctx context.Context, v social.View) (func() social.Result, social.Result) {
	me, err := currentUser(ctx, v.Page)
	fail := social.Fail("identity_unknown", "account", "无法核实创作者中心与当前账号一致。")
	if err != nil || me.UserID != v.Account {
		return nil, fail
	}
	if me.RedID == "" {
		s, check := openSnapshot(ctx, v, tabNotes, false)
		if check.Code != "" {
			return nil, check
		}
		if check = s.verifyOwner(v.Account); check.Code != "" {
			return nil, check
		}
		if s.Basic.RedID == "" {
			return nil, fail
		}
		me.RedID = s.Basic.RedID
	}
	badge, err := creatorIdentity(v.Page, me.RedID)
	if err != nil {
		return nil, fail
	}
	return func() social.Result {
		if now, e := creatorIdentity(v.Page, me.RedID); e != nil || badge != now {
			return fail
		}
		id := identify(ctx, v.Page)
		if id.Code != "" {
			return id
		}
		if id.Account != v.Account {
			return fail
		}
		return social.Success()
	}, social.Success()
}

func search(ctx context.Context, view social.View, c searchInput) social.Result {
	page := view.Page
	feeds, err := searchFeeds(ctx, page, c.Keyword, c.Filters)
	if err != nil {
		return browserFailure(err)
	}
	if check := sameReader(ctx, view); check.Code != "" {
		return check
	}
	seen := map[string]bool{}
	for _, f := range feeds {
		if !refID.MatchString(f.ID) || seen[f.ID] {
			return social.PageError()
		}
		seen[f.ID] = true
	}
	return feedResult(view.Account, feeds, view.Remember)
}

func readDetail(ctx context.Context, view social.View, c detailInput) social.Result {
	page := view.Page
	if view.Reference == nil || view.Reference("n:", c.Feed) == "" {
		return social.Fail("reference_required", "preflight", "请在当前会话先通过列表、主页或搜索获取笔记。")
	}
	v, e := getFeedDetail(ctx, page, c.Feed, view.Reference("n:", c.Feed))
	if e != nil {
		return browserFailure(e)
	}
	if check := sameReader(ctx, view); check.Code != "" {
		return check
	}
	n := v.Note
	if n.NoteID != c.Feed {
		return social.PageError()
	}
	if c.Brief {
		return social.DataResult(view.Account, map[string]any{"id": n.NoteID, "title": n.Title, "content": n.Desc, "user_id": n.User.UserID})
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
	return social.DataResult(view.Account, data)
}

func unreadCount(ctx context.Context, view social.View, _ struct{}) social.Result {
	page := view.Page
	v, e := getUnreadCount(ctx, page, true)
	if e != nil {
		return browserFailure(e)
	}
	if check := sameReader(ctx, view); check.Code != "" {
		return check
	}
	return social.DataResult(view.Account, map[string]any{"mentions": v.Mentions, "likes": v.Likes, "connections": v.Connections, "unread": v.Unread})
}

func accountStats(ctx context.Context, view social.View, c daysInput) social.Result {
	page := view.Page
	verify, r := checkStudio(ctx, view)
	if r.Code != "" {
		return r
	}
	if c.Days == 0 {
		c.Days = 7
	}
	v, e := getCreatorStats(ctx, page, c.Days)
	if e != nil {
		return browserFailure(e)
	}
	if check := verify(); check.Code != "" {
		return check
	}
	return social.DataResult(view.Account, map[string]any{
		"days": c.Days, "overview": v.Overview, "change": v.Change, "daily": v.Daily,
		"sources": v.Sources, "notes": v.Notes, "notes_total": v.NotesTotal,
		"fans": v.Fans, "fans_daily": v.FansDaily, "active_fans": v.ActiveFans,
	})
}

func postStats(ctx context.Context, view social.View, c statsInput) social.Result {
	page := view.Page
	verify, r := checkStudio(ctx, view)
	if r.Code != "" {
		return r
	}
	v, e := getNoteStats(ctx, page, c.Feed)
	if e != nil {
		return browserFailure(e)
	}
	if v.NoteID != c.Feed {
		return social.PageError()
	}
	if check := verify(); check.Code != "" {
		return check
	}
	return social.DataResult(view.Account, map[string]any{"note_id": v.NoteID, "stats": v})
}
