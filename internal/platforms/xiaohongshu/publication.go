package xiaohongshu

import (
	"context"

	"github.com/cht123456abc/ai-social-mcp/internal/publication"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

func prepare(ctx context.Context, v social.View, in publication.Post) (social.Intent, social.Result) {
	return publication.Prepare(ctx, v, in, execute)
}

func execute(ctx context.Context, v social.View, in publication.Post, submit social.Submit) social.Result {
	page := v.Page.Context(ctx)
	prior, check := publishProfile(ctx, page, in.Account)
	if check.Code != "" {
		return social.Fail(check.Code, "publish_preflight", check.Advice)
	}
	badge, err := creatorIdentity(page, prior.ProfileRedID)
	if err != nil {
		return social.Fail("identity_unknown", "publish_preflight", "未核实创作者首页的小红书账号。")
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
	if err != nil {
		return social.Fail("page_changed", "publish_preflight", "未能核实创作账号、素材或发布表单，请核对页面。")
	}
	if current, err := creatorIdentity(page, prior.ProfileRedID); err != nil || current != badge {
		return social.Fail("account_mismatch", "publish_preflight", "提交前创作者身份变化。")
	}
	if err := submit(func() error {
		return clickPublish(page, fn)
	}); err != nil {
		return social.Uncertain("")
	}
	id := publishReceipt(page, in.Account, badge)
	if id == "" {
		return social.Uncertain("")
	}
	me := identify(ctx, page)
	if me.Code != "" || me.Account != in.Account {
		return social.Uncertain("")
	}
	after, check := publishProfile(ctx, page, in.Account)
	if check.Code != "" || after.ProfileRedID != prior.ProfileRedID || newPostID(prior.Notes, after.Notes, in) != id {
		return social.Uncertain("")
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
