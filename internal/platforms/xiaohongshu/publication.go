package xiaohongshu

import (
	"context"
	"time"

	"github.com/go-rod/rod/lib/proto"

	"github.com/cht123456abc/ai-social-mcp/internal/publication"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

func prepare(ctx context.Context, v social.View, in publication.Post) (social.Intent, social.Result) {
	return publication.Prepare(ctx, v, in, execute)
}

func execute(ctx context.Context, v social.View, in publication.Post, submit social.Submit) social.Result {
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
	remove, err := page.EvalOnNewDocument(publishGuard)
	if err != nil {
		return social.Fail("page_changed", "publish_preflight", "无法启用提交保护。")
	}
	defer remove()
	if in.Visibility == "仅自己可见" {
		removePrivate, err := page.EvalOnNewDocument(privateGuard)
		if err != nil {
			return social.Fail("page_changed", "publish_preflight", "无法启用私密保护。")
		}
		defer removePrivate()
	}
	fn, err := prepareNote(ctx, page, in, badge)
	if err == errUploadTab {
		r := social.Fail("page_changed", "publish_preflight", "上传入口改用标签页角色。")
		return social.Offer(r, "upload", "role.tab", func(ctx context.Context, grant social.Submit) social.Result {
			v.Page = v.Page.Context(ctx)
			if current, err := creatorIdentity(v.Page, red); err != nil || current != badge {
				return social.Fail("account_mismatch", "publish_preflight", "上传前创作者身份变化。")
			}
			if ok, err := v.Page.Eval(`()=>window.__socialPublish('upload')`); err != nil || !ok.Value.Bool() {
				return social.PageError()
			}
			social.Step(ctx, "select_tab")
			fn, err := uploadNote(ctx, v.Page, in)
			if err == nil {
				social.Step(ctx, "upload")
				social.Step(ctx, "fill")
			}
			return finishNote(ctx, v, in, grant, red, badge, prior, managed, fn, err)
		})
	}
	return finishNote(ctx, v, in, submit, red, badge, prior, managed, fn, err)
}

func finishNote(ctx context.Context, v social.View, in publication.Post, submit social.Submit, red string, badge creatorBadge, prior profileSnapshot, managed map[string]managedNote, fn *proto.RuntimeRemoteObject, err error) social.Result {
	page, public := v.Page.Context(ctx), in.Visibility == "公开可见"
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

func newPostID(before, after []feed, in publication.Post) string {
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
