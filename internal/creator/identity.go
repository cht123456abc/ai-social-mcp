package creator

import (
	"context"
	"strings"
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/browser"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/proto"
)

const profile = `(origin,home,selector,pattern)=> {
 if(location.origin!==origin) return null
 const text=document.body?.innerText||''
 if(/安全验证|请完成验证|接收短信验证码/.test(text))return {state:'verify'}
 if(/扫码登录|扫码登陆|扫码使用|扫描二维码|微信扫码|手机号登录|登录即代表/.test(text)||/login/.test(location.pathname))return {state:'login'}
 if(location.href!==origin+home)return {state:'route'}
 const re=new RegExp(pattern,'g')
 const handles=e=>Array.from(e.innerText.matchAll(re),m=>m[1])
 const regions=[...document.querySelectorAll(selector)]
 const ids=[...new Set(regions.flatMap(handles))]
 if(ids.length>1)return {state:'mismatch'}
 if(ids.length!==1)return null
 if(!regions.some(e=>e.getClientRects().length&&e.checkVisibility({visibilityProperty:true,opacityProperty:true})&&
    !e.closest('[aria-hidden=true],[inert]')&&handles(e).length))return {state:'hidden'}
 return {state:'ok',id:ids[0]}
}`

type identityProbe struct {
	State string `json:"state"`
	ID    string `json:"id"`
}

func (s Site) evalIdentity(p *rod.Page) identityProbe {
	v, err := p.Eval(profile, s.Origin, s.Home, s.ProfileSelector, s.HandlePattern)
	var out identityProbe
	if err != nil || v.Value.Unmarshal(&out) != nil {
		return identityProbe{}
	}
	out.ID = strings.TrimSpace(out.ID)
	return out
}

func (s Site) readIdentity(ctx context.Context, page *rod.Page) social.Result {
	p := page.Context(ctx).Timeout(18 * time.Second)
	defer p.CancelTimeout()
	// Never read the prior document when a reused tab is still navigating.
	committed := p.EachEvent(func(e *proto.PageFrameNavigated) bool {
		return e.Frame.ID == p.FrameID
	})
	if p.Navigate(s.Origin+s.Home) != nil {
		return social.Fail("navigation", "connect", "检查创作者中心网络连接。")
	}
	committed()
	var res identityProbe
	var loginSince time.Time
	for p.GetContext().Err() == nil {
		route := browser.CheckRoute(p)
		if route == browser.RouteVerification {
			return social.Fail("verification", "account", "平台跳转至安全验证页，暂停操作。")
		}
		res = s.evalIdentity(p)
		// A cold SPA can briefly show login before restoring the profile.
		// A login route never proves ownership, even with a stale badge.
		if route == browser.RouteLogin && res.State != "verify" && res.State != "mismatch" {
			res = identityProbe{State: "login"}
		}
		if res.State == "login" && s.LoginGrace > 0 {
			if loginSince.IsZero() {
				loginSince = time.Now()
			}
			if time.Since(loginSince) < s.LoginGrace {
				res = identityProbe{}
			}
		} else {
			loginSince = time.Time{}
		}
		if res.State != "" {
			break
		}
		time.Sleep(300 * time.Millisecond)
	}
	switch res.State {
	case "verify":
		return social.Fail("verification", "account", "平台要求额外验证，暂停登录。")
	case "mismatch":
		return social.Fail("account_mismatch", "account", "页面账号标识不一致，请重新核对账号。")
	case "login":
		r := social.DataResult("", map[string]any{"logged_in": false})
		r.Advice = "使用 social_inspect 的 session=qr 扫码。"
		return r
	}
	if res.State != "ok" || res.ID == "" {
		return social.Fail("identity_unknown", "account", "未读取到唯一账号标识，请检查创作者中心。")
	}
	return social.DataResult(s.Platform+"_"+social.Digest(res.ID)[:24], map[string]any{"handle": res.ID})
}

func (s Site) Identify(ctx context.Context, p *rod.Page) social.Result {
	r := s.readIdentity(ctx, p)
	if r.Code == "" && r.Account == "" {
		return social.Fail("login_required", "account", r.Advice)
	}
	return r
}
