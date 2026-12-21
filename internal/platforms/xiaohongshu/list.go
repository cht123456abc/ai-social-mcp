package xiaohongshu

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/social"
	"github.com/go-rod/rod"
)

type listInput struct {
	Limit int `json:"limit,omitempty" jsonschema:"首页推荐笔记上限 1 到 5，省略或 0 时为 5"`
}

func validateList(in listInput) error {
	if in.Limit < 0 || in.Limit > 5 {
		return errors.New("invalid limit")
	}
	return nil
}

func list(ctx context.Context, v social.View, in listInput) social.Result {
	p := v.Page.Context(ctx).Timeout(10 * time.Second)
	defer p.CancelTimeout()
	// Read the route, login, sidebar owner and recommendations in one turn.
	const snapshot = `id=>{
		const state=window.__INITIAL_STATE__, u=state?.user?.userInfo, me=u?.value??u?._value??u
		const links=[...document.querySelectorAll('.main-container li.user a.link-wrapper')].filter(a=>a.getClientRects().length)
		if(location.origin!=='https://www.xiaohongshu.com'||location.pathname!=='/explore'||
			!me||me.guest||(me.userId||me.user_id)!==id||(me.user_id&&me.user_id!==id)||
			links.length!==1||links[0].origin!==location.origin||links[0].pathname!=='/user/profile/'+id||
			document.querySelector('.login-container,.captcha-container'))return 'mismatch'
		const f=state?.feed?.feeds, rows=f?.value??f?._value
		return Array.isArray(rows)&&rows.some(x=>x?.modelType==='note')?JSON.stringify(rows):''
	}`
	if err := p.Wait(rod.Eval("id=>!!("+snapshot+")(id)", v.Account)); err != nil {
		return social.Fail("page_changed", "list", "首页推荐尚未加载。")
	}
	if blocked := checkPageBlocked(p); blocked != nil {
		return browserFailure(blocked)
	}
	raw, err := p.Eval(snapshot, v.Account)
	if err != nil {
		return social.PageError()
	}
	if raw.Value.Str() == "mismatch" {
		return social.Fail("account_mismatch", "list", "账号或推荐页发生变化。")
	}
	var rows []feed
	if json.Unmarshal([]byte(raw.Value.Str()), &rows) != nil {
		return social.PageError()
	}
	notes := onlyNotes(rows)
	if len(notes) == 0 {
		return social.PageError()
	}
	if in.Limit == 0 {
		in.Limit = 5
	}
	notes = notes[:min(in.Limit, len(notes))]
	seen := map[string]bool{}
	for _, f := range notes {
		if !social.Valid(f.ID, 128) || seen[f.ID] {
			return social.PageError()
		}
		seen[f.ID] = true
	}
	return feedResult(v.Account, notes, v.Remember)
}
