package creator

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/browser"
	"github.com/cht123456abc/ai-social-mcp/internal/media"
	"github.com/cht123456abc/ai-social-mcp/internal/publication"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

type post struct {
	ID, Title, Published, Visibility, Status string
	PrivateSeconds                           int
	Untitled                                 bool
}

func pendingStatus(status string) bool {
	switch status {
	case "处理中", "正在处理", "转码中", "发表中", "发布中":
		return true
	default:
		return false
	}
}

func (d Site) list(ctx context.Context, v social.View) ([]post, social.Result) {
	handle, _ := v.Identity.Data["handle"].(string)
	account := v.Account
	if handle == "" || v.Identity.Account != account {
		return nil, social.Fail("identity_unknown", "account", "缺少本人标识。")
	}
	p := v.Page.Context(ctx).Timeout(18 * time.Second)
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
		value, err := p.Eval(d.Read, d.Origin, d.List, handle, d.ShadowHost)
		var rows []post
		if err != nil || value.Value.Unmarshal(&rows) != nil || rows == nil {
			time.Sleep(350 * time.Millisecond)
			continue
		}
		seen := map[string]bool{}
		for i := range rows {
			r := &rows[i]
			// Keep a confirmed untitled row in the baseline. It cannot match
			// a receipt, and an incomplete placeholder is still a hard stop.
			if r.Title == "" {
				if _, err := parsePublished(r.Published); !r.Untitled || err != nil {
					return nil, social.PageError()
				}
			}
			if r.ID == "" && r.Published == "" && !pendingStatus(r.Status) {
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
		if current := d.Identify(ctx, v.Page); current.Code != "" {
			return nil, current
		} else if current.Account != account {
			return nil, social.Fail("account_mismatch", "account", "重新核对账号。")
		}
		return rows, social.Success()
	}
	return nil, social.PageError()
}

// Review only reads the original file and the authenticated management list.
func (d Site) review(ctx context.Context, v social.View, old social.Result, verify map[string]any) string {
	if old.Action != publication.Action || old.Data["review_digest"] == nil {
		return ""
	}
	var in VideoPost
	var published string
	for k, value := range verify {
		field, ok := value.(string)
		if !ok {
			return ""
		}
		switch k {
		case "title":
			in.Title = field
		case "content":
			in.Content = field
		case "video":
			in.Video = field
		case "visibility":
			in.Visibility = field
		case "published":
			published = field
		default:
			return ""
		}
	}
	at, err := parsePublished(published)
	if err != nil || at.After(time.Now()) || d.ValidatePost(in) != nil {
		return ""
	}
	if !reviewTimeMatches(old, at) {
		return ""
	}
	hash, err := media.Hash(ctx, in.Video, nil)
	if err != nil {
		return ""
	}
	post := publication.Post{Title: in.Title, Content: in.Content, VideoDigest: hash, Visibility: in.Visibility, Account: v.Account}
	rows, res := d.list(ctx, v)
	if res.Code != "" {
		return ""
	}
	ref := match(post, nil, rows, at, at)
	if ref == "" || old.Data["review_digest"] != social.Digest(videoReceipt(ref, post)) {
		return ""
	}
	return ref
}

// Bind the editor receipt to the video and fields the user approved.
func videoReceipt(ref string, post publication.Post) []string {
	body := strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(post.Content)
	return []string{ref, post.VideoDigest, post.Title, body, post.Visibility}
}

func reviewTimeMatches(old social.Result, published time.Time) bool {
	start, _ := old.Data["started_at"].(string)
	started, err := time.Parse(time.RFC3339, start)
	if err != nil || published.After(started.Add(25*time.Minute)) {
		return false
	}
	sent, hasSent := old.Data["sent_at"]
	if !hasSent {
		return false
	}
	value, _ := sent.(string)
	issued, err := time.Parse(time.RFC3339, value)
	return err == nil && !issued.Before(started) && !published.Before(issued.Truncate(time.Minute))
}
