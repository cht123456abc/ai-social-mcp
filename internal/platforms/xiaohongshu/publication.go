package xiaohongshu

import (
	"context"
	"strings"
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/browser"
	"github.com/cht123456abc/ai-social-mcp/internal/media"
	"github.com/cht123456abc/ai-social-mcp/internal/publication"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

type Post struct {
	Account    string   `json:"-"`
	Title      string   `json:"title"`
	Content    string   `json:"content,omitempty"`
	Video      string   `json:"video,omitempty" jsonschema:"视频绝对路径，与 images 二选一"`
	Images     []string `json:"images,omitempty" jsonschema:"图片绝对路径，1–18 张，与 video 二选一"`
	Tags       []string `json:"tags,omitempty"`
	Visibility string   `json:"visibility,omitempty" jsonschema:"公开可见、仅自己可见或仅互关好友可见"`
	Original   bool     `json:"is_original,omitempty"`
	AI         bool     `json:"is_ai_generated,omitempty"`
}

func topic(raw string) string {
	return strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(raw), "#"))
}

func (p Post) normalized() Post {
	p.Content = strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(p.Content)
	if p.Visibility == "" {
		p.Visibility = "公开可见"
	}
	if len(p.Tags) > 0 {
		tags := make([]string, len(p.Tags))
		for i, tag := range p.Tags {
			tags[i] = topic(tag)
		}
		p.Tags = tags
	}
	return p
}

func prepare(ctx context.Context, v social.View, in Post) (social.Intent, social.Result) {
	in = in.normalized()
	in.Account = v.Account
	paths := in.Images
	if in.Video != "" {
		paths = []string{in.Video}
	}
	values := append([]string{in.Title, in.Content, in.Visibility}, in.Tags...)
	return publication.Prepare(ctx, v, paths, values, false, func(ctx context.Context, snap media.Snapshot, submit social.Submit) social.Result {
		if in.Video != "" {
			in.Video = snap.Files[0]
		} else {
			in.Images = snap.Files
		}
		return execute(ctx, v, in, submit)
	})
}

func execute(ctx context.Context, v social.View, in Post, submit social.Submit) (result social.Result) {
	page := v.Page.Context(ctx)
	public := in.Visibility == "公开可见"
	red, _ := v.Identity.Data["red_id"].(string)
	var prior profileSnapshot
	if public || red == "" {
		var check social.Result
		prior, check = publishProfile(ctx, page, in.Account)
		if check.Code != "" {
			return social.Fail(check.Code, "publish_preflight", check.Advice)
		}
		red = prior.ProfileRedID
	}
	badge, err := creatorIdentity(page, red)
	if err != nil {
		return social.Fail("identity_unknown", "publish_preflight", "未核实创作者首页的小红书账号。")
	}
	var managed map[string]managedNote
	if !public {
		var stage string
		managed, stage = readManaged(ctx, page, in.Account, badge)
		if stage != "" {
			return social.Fail("page_changed", stage, "无法核实原账号的笔记管理页，未提交。")
		}
	}
	remove, err := browser.EditorGuard(page, publishGuard)
	if err != nil {
		return social.Fail("page_changed", "publish_preflight", "无法启用提交保护。")
	}
	defer remove(&result)
	if in.Visibility == "仅自己可见" {
		removePrivate, err := page.EvalOnNewDocument(privateGuard)
		if err != nil {
			return social.Fail("page_changed", "publish_preflight", "无法启用私密保护。")
		}
		defer removePrivate()
	}
	fn, err := prepareNote(ctx, page, in, badge)
	if err != nil {
		return social.Fail("page_changed", "publish_preflight", "未能核实创作账号、素材或发布表单，请核对页面。")
	}
	if current, err := creatorIdentity(page, red); err != nil || current != badge {
		return social.Fail("account_mismatch", "publish_preflight", "提交前创作者身份变化。")
	}
	pending := social.Uncertain("")
	started := time.Now()
	attempted := false
	if err := submit(func() error { attempted = true; return clickPublish(page, fn) }); err != nil {
		if !attempted {
			return social.Fail("cancelled", "submit_preflight", "未获提交许可，未点击发布。")
		}
		return pending
	}
	id, accepted := publishReceipt(page, in.Account, badge)
	if !accepted || (public && id == "") {
		pending.Stage = "receipt_missing"
		return pending
	}
	var afterRows map[string]managedNote
	if id == "" {
		var stage string
		afterRows, stage = readManaged(ctx, page, in.Account, badge)
		if stage != "" {
			pending.Stage = stage
			return pending
		}
		id = newManagedID(managed, afterRows, in, started, time.Now())
		if id == "" {
			pending.Stage = "management_unconfirmed"
			return pending
		}
	}
	if _, exists := managed[id]; exists {
		pending.Stage = "receipt_conflict"
		return pending
	}
	for _, n := range prior.Notes {
		if n.ID == id {
			pending.Stage = "receipt_conflict"
			return pending
		}
	}
	evidence := managedNote{ID: id, Title: in.Title, Visibility: in.Visibility}.evidence()
	social.Observe(ctx, evidence)
	// Private posts may never appear on the main profile. Use the creator
	// console directly and require affirmative confirmation of visibility.
	if public {
		if identify(ctx, page).Account != in.Account {
			pending.Stage = "account_unconfirmed"
			return pending
		}
		after, check := publishProfile(ctx, page, in.Account)
		if check.Code == "" && after.ProfileRedID == prior.ProfileRedID && newPostID(prior.Notes, after.Notes, in) == id {
			return social.Verified(v.Account, id)
		}
		if check.Code == "account_mismatch" || check.Code == "verification" || check.Code == "login_required" || after.ProfileRedID != "" && after.ProfileRedID != prior.ProfileRedID {
			pending.Stage = "account_unconfirmed"
			return pending
		}
	}
	ref, stage := managementReceipt(ctx, page, in.Account, badge, social.Digest(evidence), afterRows)
	if ref != id {
		pending.Stage = stage
		return pending
	}
	return social.Verified(v.Account, id)
}

func newPostID(before, after []feed, in Post) string {
	old := map[string]bool{}
	for _, f := range before {
		old[f.ID] = true
	}
	want := "normal"
	if in.Video != "" {
		want = "video"
	}
	found := ""
	for _, f := range after {
		n := f.NoteCard
		if f.ID == "" || old[f.ID] || n.DisplayTitle != in.Title || n.User.UserID != in.Account || n.Type != want {
			continue
		}
		if found != "" {
			return ""
		}
		found = f.ID
	}
	return found
}
