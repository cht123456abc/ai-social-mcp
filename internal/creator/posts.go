package creator

import (
	"context"
	"strconv"
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/browser"
	"github.com/cht123456abc/ai-social-mcp/internal/media"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

type post struct {
	ID, Title, Published, Visibility, Status string
}

func pendingStatus(status string) bool {
	switch status {
	case "处理中", "正在处理", "转码中", "发表中", "发布中":
		return true
	default:
		return false
	}
}

func (d *Session) list(ctx context.Context, account string) ([]post, social.Result) {
	handle := d.Handle()
	if handle == "" || d.status.Account != account {
		return nil, social.Fail("identity_unknown", "account", "缺少本人标识。")
	}
	p := d.Page.Context(ctx).Timeout(18 * time.Second)
	defer p.CancelTimeout()
	if p.Navigate(d.Origin+d.List) != nil {
		return nil, social.PageError()
	}
	for p.GetContext().Err() == nil {
		switch browser.CheckRoute(p) {
		case browser.RouteVerification:
			return nil, social.Fail("verification", "read", "平台跳转至安全验证页，暂停读取。")
		case browser.RouteLogin:
			return nil, social.Fail("login_required", "account", "登录已失效，请重新登录。")
		}
		value, err := p.Eval(d.Read, d.Origin, d.List, handle)
		var rows []post
		if err != nil || value.Value.Unmarshal(&rows) != nil || rows == nil {
			time.Sleep(350 * time.Millisecond)
			continue
		}
		seen := map[string]bool{}
		for i := range rows {
			r := &rows[i]
			if r.Title == "" || (r.ID == "" && r.Published == "" && !pendingStatus(r.Status)) {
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
		if current := d.Identify(ctx, d.Page); current.Code != "" {
			return nil, current
		} else if current.Account != account {
			return nil, social.Fail("account_mismatch", "account", "重新核对账号。")
		}
		return rows, social.Success()
	}
	return nil, social.PageError()
}

// Review only reads the original file and the authenticated management list.
// Reconstruct the same content-addressed intent used by social.Service.
func (d *VideoSession) Review(ctx context.Context, id string, q social.PublicationReview) string {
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
