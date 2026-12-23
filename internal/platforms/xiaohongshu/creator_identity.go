package xiaohongshu

import (
	"errors"
	"time"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/proto"
)

// The public profile and the creator console use different origins. Verify
// the labelled public account number independently on the creator home page.
// The editor badge is only a continuity check, never proof of identity.
type creatorBadge struct{ Name, Avatar string }

func creatorIdentity(page *rod.Page, redID string) (creatorBadge, error) {
	missing := errors.New("creator account unavailable")
	if redID == "" {
		return creatorBadge{}, missing
	}
	tab, err := page.Browser().Context(page.GetContext()).Page(proto.TargetCreateTarget{Background: true})
	if err != nil {
		return creatorBadge{}, err
	}
	defer tab.Close()
	p := tab.Timeout(12 * time.Second)
	defer p.CancelTimeout()
	if err = p.Navigate("https://creator.xiaohongshu.com/new/home"); err != nil {
		return creatorBadge{}, err
	}
	var badge creatorBadge
	err = p.Wait(rod.Eval(`()=>[...document.querySelectorAll('.personal .base .text .others.description-text>div')].some(el=>/^小红书账号\s*[:：]\s*\S/.test(el.innerText.trim()))&&!!document.querySelector('.user-info img.user_avatar,.user-info .user_avatar img')?.currentSrc&&!!document.querySelector('.user-info')?.innerText.trim()`))
	if err != nil {
		return creatorBadge{}, err
	}
	v, err := p.Eval(`red=>{
    if(location.href!=='https://creator.xiaohongshu.com/new/home'||document.querySelector('.login-container,.captcha-container'))return null
    const shown=sel=>[...document.querySelectorAll(sel)].filter(el=>el.getClientRects().length&&el.checkVisibility({visibilityProperty:true,opacityProperty:true}))
    const rows=shown('.personal .base .text .others.description-text>div').map(el=>el.innerText.trim()).filter(t=>/^小红书账号/.test(t))
    const users=shown('.user-info')
    if(rows.length!==1||rows[0].replace(/^小红书账号\s*[:：]\s*/,'')!==red||users.length!==1||users[0].querySelectorAll('img.user_avatar,.user_avatar img').length!==1)return null
    return {Name:users[0].innerText.trim(),Avatar:users[0].querySelector('img.user_avatar,.user_avatar img').currentSrc}
    }`, redID)
	if err != nil || v.Value.Unmarshal(&badge) != nil || badge.Name == "" || badge.Avatar == "" {
		return creatorBadge{}, missing
	}
	return badge, nil
}
