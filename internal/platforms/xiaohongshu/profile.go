package xiaohongshu

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/browser"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
	"github.com/go-rod/rod"
)

var displayCount = regexp.MustCompile(`^(0|[1-9][0-9]*)(\.[0-9]+)?(万|亿|[wWkK])?\+?$`)

type profileSnapshot struct {
	URL, LoginID, LoginRedID, OwnerID, PageID string
	Guest                                     bool
	Basic                                     userBasicInfo
	Interactions                              []userInteraction
	Tab                                       profileTab
	Notes                                     []feed
}

func (s profileSnapshot) verify(id string) (string, social.Result) {
	if s.Guest {
		return "", browserFailure(errLoginRequired)
	}
	mismatch := social.Fail("account_mismatch", "profile", "登录账号、主页地址或资料归属不符。")
	if s.LoginID != id || s.URL != home+"user/profile/"+id {
		return "", mismatch
	}
	// If the web profile omits the internal ID, require its public account
	// number to match the one from the current signed-in session.
	matched := false
	for _, owner := range []string{s.OwnerID, s.PageID} {
		if owner != "" {
			if owner != id {
				return "", mismatch
			}
			matched = true
		}
	}
	if strings.TrimSpace(s.LoginRedID) != "" && s.Basic.RedID != "" {
		if s.LoginRedID != s.Basic.RedID {
			return "", mismatch
		}
		matched = true
	}
	if !matched {
		return "", social.Fail("identity_unknown", "profile", "缺少可核实的主页归属。")
	}
	if strings.TrimSpace(s.Basic.Nickname) == "" {
		return "", social.Fail("page_changed", "profile", "未加载昵称，请核对主页。")
	}
	count := ""
	for _, m := range s.Interactions {
		if m.Type != "fans" && m.Name != "粉丝" {
			continue
		}
		if m.Type != "fans" || m.Name != "粉丝" || count != "" || !displayCount.MatchString(m.Count) {
			return "", social.Fail("page_changed", "profile", "粉丝标签、数量或唯一性异常，请核对主页。")
		}
		count = m.Count
	}
	if count == "" {
		return "", social.Fail("page_changed", "profile", "未加载粉丝数，请核对主页。")
	}
	return count, social.Success()
}

// Capture identity, owner and values from the same document in one evaluation.
func readSnapshot(page *rod.Page, includeNotes bool) (profileSnapshot, error) {
	r, err := page.Eval(`withNotes => {
 const u=window.__INITIAL_STATE__?.user, unwrap=x=>x?.value??x?._value??x
 const me=unwrap(u?.userInfo), data=unwrap(u?.userPageData), basic=data?.basicInfo
 const tab=unwrap(u?.activeTab)
 return JSON.stringify({URL:location.origin+location.pathname,LoginID:me?.userId||me?.user_id,
 LoginRedID:me?.redId||me?.red_id, Guest:!!me?.guest||!!document.querySelector('.login-container'),
 OwnerID:basic?.userId||basic?.user_id,PageID:data?.userId||data?.user_id,Basic:basic,Interactions:data?.interactions,
 Tab:tab?.query||'note',Notes:withNotes?unwrap(u?.notes)?.[tab?.index??0]:undefined})
}`, includeNotes)
	if err != nil {
		return profileSnapshot{}, err
	}
	var s profileSnapshot
	err = json.Unmarshal([]byte(r.Value.Str()), &s)
	return s, err
}

func profile(ctx context.Context, v social.View, in profileInput) social.Result {
	p := v.Page.Timeout(15 * time.Second)
	el, err := p.Timeout(3 * time.Second).ElementByJS(rod.Eval(`id=>{
 const links=[...document.querySelectorAll('div.main-container li.user.side-bar-component a.link-wrapper')].filter(a=>a.getClientRects().length && getComputedStyle(a).visibility==='visible')
 if(location.origin!=='https://www.xiaohongshu.com'||links.length!==1||links[0].origin!==location.origin||links[0].pathname!=='/user/profile/'+id)return null
 return links[0].querySelector('span.channel')
 }`, v.Account))
	if err != nil {
		return social.Fail("identity_unknown", "profile", "缺少唯一且匹配账号的本人主页入口。")
	}
	if browser.Click(el.Context(p.GetContext())) != nil {
		return social.PageError()
	}
	if err = p.Wait(rod.Eval(`()=>{const d=window.__INITIAL_STATE__?.user?.userPageData
 return !!(d?.value??d?._value)?.basicInfo||!!document.querySelector('.login-container')}`)); err != nil {
		if blocked := checkPageBlocked(v.Page); blocked != nil {
			return browserFailure(blocked)
		}
		return social.Fail("page_changed", "profile", "主页信息未加载，请核对登录和页面。")
	}
	if blocked := checkPageBlocked(p); blocked != nil {
		return browserFailure(blocked)
	}
	tab, _ := parseProfileTab(in.Tab)
	if err = selectProfileTab(ctx, p, tab); err != nil {
		return social.PageError()
	}
	withNotes := v.Legacy || in.Tab != ""
	s, err := readSnapshot(p, withNotes)
	if err != nil {
		return social.PageError()
	}
	count, check := s.verify(v.Account)
	if check.Code != "" {
		return check
	}
	result := social.DataResult(v.Account, map[string]any{"nickname": s.Basic.Nickname, "followers": count})
	if withNotes {
		if s.Tab != tab || len(s.Notes) == 0 {
			return social.Fail("page_changed", "profile", "未核实笔记列表或选项卡。")
		}
		for _, f := range s.Notes {
			if f.ID == "" {
				return social.PageError()
			}
			if tab == tabNotes && f.NoteCard.User.UserID != "" && f.NoteCard.User.UserID != v.Account {
				return social.Fail("account_mismatch", "profile", "作品归属不符。")
			}
		}
		result.Items = feedResult(v.Account, s.Notes, v.Remember).Items
		if v.Legacy {
			result.Data = map[string]any{"user_id": v.Account, "profile": s.Basic, "interactions": s.Interactions}
		}
	}
	return result
}
