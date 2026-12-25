package xiaohongshu

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/browser"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
	"github.com/go-rod/rod"
)

type profileSnapshot struct {
	URL, LoginID, LoginRedID, OwnerID, PageID, ProfileRedID string
	Guest, NotesReady, ConflictingID                        bool
	Notes                                                   []feed
}

func (s profileSnapshot) verifyOwner(id string) social.Result {
	if s.Guest {
		return browserFailure(errLoginRequired)
	}
	mismatch := social.Fail("account_mismatch", "profile", "登录账号、主页地址或资料归属不符。")
	if s.ConflictingID || s.LoginID != id || s.URL != home+"user/profile/"+id {
		return mismatch
	}
	// If the web profile omits the internal ID, require its public account
	// number to match the one from the current signed-in session.
	matched := false
	for _, owner := range []string{s.OwnerID, s.PageID} {
		if owner != "" {
			if owner != id {
				return mismatch
			}
			matched = true
		}
	}
	if strings.TrimSpace(s.LoginRedID) != "" && s.ProfileRedID != "" {
		if s.LoginRedID != s.ProfileRedID {
			return mismatch
		}
		matched = true
	}
	if !matched {
		return social.Fail("identity_unknown", "profile", "缺少可核实的主页归属。")
	}
	return social.Success()
}

// Capture identity, owner and values from the same document in one evaluation.
func readSnapshot(page *rod.Page) (profileSnapshot, error) {
	r, err := page.Eval(`() => {
 const u=window.__INITIAL_STATE__?.user, unwrap=x=>x?.value??x?._value??x
 const me=unwrap(u?.userInfo), data=unwrap(u?.userPageData), basic=data?.basicInfo
 const tab=unwrap(u?.activeTab), lists=unwrap(u?.notes)
 const index=tab?.index??0, notes=Array.isArray(lists)?lists[index]:null
 const conflict=o=>Boolean((o?.userId && o?.user_id && o.userId!==o.user_id) ||
    (o?.redId && o?.red_id && o.redId!==o.red_id))
 const fetching=unwrap(u?.isFetchingNotes)
 const loading=unwrap(u?.notesLoading)
 const loaded=Array.isArray(fetching)?fetching[index]===false && loading!==true:loading===false
 const ready=location.href===location.origin+location.pathname &&
    tab?.query==='note' && tab.index===0 && Array.isArray(notes) &&
    loaded && !document.querySelector('.feeds-container[aria-busy="true"]') &&
    (notes.length>0 || (unwrap(u?.notesLoaded)===true && unwrap(u?.hasMore)===false))
 const items=Array.isArray(notes)?notes.map(n=>({
   id:n?.id, modelType:n?.modelType, noteCard:{
     type:n?.noteCard?.type, displayTitle:n?.noteCard?.displayTitle,
     user:{userId:n?.noteCard?.user?.userId}
   }
 })):null
 return JSON.stringify({URL:location.origin+location.pathname,LoginID:me?.userId||me?.user_id,
 LoginRedID:me?.redId||me?.red_id, Guest:!!me?.guest||!!document.querySelector('.login-container'),
 OwnerID:basic?.userId||basic?.user_id,PageID:data?.userId||data?.user_id,ProfileRedID:basic?.redId||basic?.red_id,
 ConflictingID:[me,basic,data].some(conflict)||(Array.isArray(notes)&&notes.some(n=>conflict(n?.noteCard?.user))), NotesReady:ready,
 Notes:items})
}`)
	if err != nil {
		return profileSnapshot{}, err
	}
	var s profileSnapshot
	err = json.Unmarshal([]byte(r.Value.Str()), &s)
	return s, err
}

// A publish comparison needs the full loaded slice and exact note ownership.
// Missing, out-of-bounds or still-loading lists can never prove an empty baseline.
func publishProfile(ctx context.Context, page *rod.Page, id string) (profileSnapshot, social.Result) {
	p := page.Context(ctx).Timeout(15 * time.Second)
	defer p.CancelTimeout()
	el, err := p.Timeout(3 * time.Second).ElementByJS(rod.Eval(`id=>{
 const links=[...document.querySelectorAll('div.main-container li.user.side-bar-component a.link-wrapper')].filter(a=>a.getClientRects().length && getComputedStyle(a).visibility==='visible')
 if(location.origin!=='https://www.xiaohongshu.com'||links.length!==1||links[0].origin!==location.origin||links[0].pathname!=='/user/profile/'+id)return null
 return links[0].querySelector('span.channel')
 }`, id))
	if err != nil {
		return profileSnapshot{}, social.Fail("identity_unknown", "profile", "缺少唯一且匹配账号的本人主页入口。")
	}
	if browser.Click(el.Context(p.GetContext())) != nil {
		return profileSnapshot{}, social.PageError()
	}
	return loadedProfile(p, id)
}

func loadedProfile(p *rod.Page, id string) (profileSnapshot, social.Result) {
	if err := p.Wait(rod.Eval(`()=>{const d=window.__INITIAL_STATE__?.user?.userPageData
 return !!(d?.value??d?._value)?.basicInfo||!!document.querySelector('.login-container')}`)); err != nil {
		if blocked := checkPageBlocked(p); blocked != nil {
			return profileSnapshot{}, browserFailure(blocked)
		}
		return profileSnapshot{}, social.Fail("page_changed", "profile", "主页信息未加载，请核对登录和页面。")
	}
	if blocked := checkPageBlocked(p); blocked != nil {
		return profileSnapshot{}, browserFailure(blocked)
	}
	// Identity and notes arrive independently. Recheck ownership on every
	// sample, including the one used for the publication baseline.
	deadline := time.Now().Add(3 * time.Second)
	var s profileSnapshot
	var err error
	for {
		s, err = readSnapshot(p)
		if err != nil {
			return profileSnapshot{}, social.PageError()
		}
		if check := s.verifyOwner(id); check.Code != "" {
			return profileSnapshot{}, check
		}
		if s.NotesReady && s.Notes != nil {
			break
		}
		if time.Now().After(deadline) || browser.Sleep(p.GetContext(), 200*time.Millisecond) != nil {
			return profileSnapshot{}, social.Fail("page_changed", "profile", "笔记列表未加载或选项卡不符。")
		}
	}
	seen := make(map[string]bool, len(s.Notes))
	for _, f := range s.Notes {
		if f.ID == "" || seen[f.ID] || (f.ModelType != "" && f.ModelType != modelTypeNote) || (f.NoteCard.Type != "video" && f.NoteCard.Type != "normal") || f.NoteCard.User.UserID != id {
			return profileSnapshot{}, social.Fail("page_changed", "profile", "未核实笔记标识或作者。")
		}
		seen[f.ID] = true
	}
	return s, social.Success()
}
