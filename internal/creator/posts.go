package creator

import (
	"github.com/cht123456abc/ai-social-mcp/internal/browser"
	"github.com/cht123456abc/ai-social-mcp/internal/media"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
	"context"
	"strconv"
	"strings"
	"time"
)

type post struct {
	ID, Title, Published, Visibility, Status string
	Metrics                                  map[string]string
}

func (d *Driver) resolveListPath() string {
	if !strings.Contains(d.List, "{handle}") {
		return d.List
	}
	handle, _ := d.status.Data["handle"].(string)
	handle = strings.TrimPrefix(strings.TrimSpace(handle), "@")
	if handle == "" {
		return ""
	}
	return strings.ReplaceAll(d.List, "{handle}", handle)
}

func (d *Driver) list(ctx context.Context, account string) ([]post, social.Result) {
	listPath := d.resolveListPath()
	if listPath == "" {
		return nil, social.Fail("identity_unknown", "account", "未读取到账号句柄，无法定位作品页。")
	}
	p := d.Page.Context(ctx).Timeout(18 * time.Second)
	if p.Navigate(d.Origin+listPath) != nil {
		return nil, social.PageError()
	}
	for p.GetContext().Err() == nil {
		switch browser.CheckRoute(p) {
		case browser.RouteVerification:
			return nil, social.Fail("verification", "read", "平台跳转至安全验证页，暂停读取。")
		case browser.RouteLogin:
			return nil, social.Fail("login_required", "account", "登录已失效，请重新登录。")
		}
		handle, _ := d.status.Data["handle"].(string)
		v, err := p.Eval(d.Read, d.Origin, listPath, false, handle)
		var rows []post
		if err != nil || v.Value.Unmarshal(&rows) != nil || rows == nil {
			time.Sleep(350 * time.Millisecond)
			continue
		}
		seen := map[string]bool{}
		for i := range rows {
			r := &rows[i]
			if r.Title == "" || (r.ID == "" && r.Published == "" && !browser.IsPendingStatus(r.Status)) {
				return nil, social.PageError()
			}
			if r.ID == "" {
				if r.Published != "" {
					r.ID = "local_" + social.Digest([]string{account, r.Title, r.Published})[:24]
				} else {
					r.ID = "pending_" + social.Digest([]string{account, r.Title, r.Status, strconv.Itoa(i)})[:24]
				}
			}
			if seen[r.ID] {
				return nil, social.PageError()
			}
			seen[r.ID] = true
			if r.Visibility == "私密" {
				r.Visibility = "仅自己可见"
			}
			if r.Visibility == "公开" {
				r.Visibility = "公开可见"
			}
		}
		if current := d.identity(ctx); current.Account != account {
			return nil, social.Fail("account_mismatch", "account", "重新核对账号。")
		}
		return rows, social.Success()
	}
	return nil, social.PageError()
}

func (d *Driver) posts(ctx context.Context, c social.Command) social.Result {
	rows, r := d.list(ctx, c.Account)
	if r.Code != "" {
		return r
	}
	if c.Op == "get_feed_detail" || c.Op == "get_note_stats" {
		for _, row := range rows {
			if row.ID == c.Feed {
				if c.Op == "get_note_stats" {
					if len(row.Metrics) == 0 {
						return social.PageError()
					}
					return social.DataResult(c.Account, map[string]any{"metrics": row.Metrics})
				}
				data := map[string]any{"title": row.Title, "published": row.Published}
				if row.Visibility != "" {
					data["visibility"] = row.Visibility
				}
				if row.Status != "" {
					data["status"] = row.Status
				}
				return social.DataResult(c.Account, data)
			}
		}
		return social.Fail("not_found", "read", "当前作品页没有这条记录。")
	}
	limit := c.Limit
	if limit == 0 {
		limit = 5
	}
	r.Account = c.Account
	for _, row := range rows {
		if c.Op == "search_feeds" && !strings.Contains(strings.ToLower(row.Title), strings.ToLower(c.Keyword)) {
			continue
		}
		if len(r.Items) == limit {
			break
		}
		r.Items = append(r.Items, social.Item{ID: row.ID, Title: strings.TrimSpace(row.Title)})
	}
	r.Data = map[string]any{"count": len(r.Items)}
	if c.Op == "search_feeds" {
		r.Data["scope"] = "own_page"
	}
	return r
}

// Review only reads the original file and the authenticated management list.
// Reconstruct the same content-addressed intent used by social.Service.
func (d *Driver) Review(ctx context.Context, id string, q social.PublicationReview) string {
	at, e := parsePublished(q.Published)
	if e != nil || at.After(time.Now()) || !social.Valid(q.Title, 300) || len(q.Content) > 8000 {
		return ""
	}
	hash, e := media.Hash(ctx, d.Root, q.Video, nil)
	if e != nil {
		return ""
	}
	slot := d.slot
	if slot == "" {
		slot = d.Platform
	}
	defer d.Release()
	r := d.Prepare(ctx, social.Command{Op: social.Inspect, Scope: social.Scope{Platform: slot}})
	if r.Code != "" || r.Account == "" {
		return ""
	}
	c := social.Command{Op: "publish_with_video", Scope: social.Scope{Platform: slot, Account: r.Account, Confirm: true}, Options: social.Options{Visibility: q.Visibility}, Media: social.Video{Platform: slot, Account: r.Account, Title: q.Title, Content: q.Content, Video: q.Video}}
	if !validVideo(c, d.Private) {
		return ""
	}
	c.Media.Video = hash
	if social.OperationID("platform", c) != id {
		return ""
	}
	rows, res := d.list(ctx, r.Account)
	if res.Code != "" {
		return ""
	}
	return match(c, nil, rows, at, at)
}
