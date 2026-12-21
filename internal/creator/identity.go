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

func (s Site) loginOrigin() string {
	if s.LoginOrigin != "" {
		return s.LoginOrigin
	}
	return s.Origin
}

// Take the display name and the unique owner ID in one DOM observation.
// A name can be omitted but can never serve as the owner ID.
const profile = `(origin,loginOrigin,selector,pattern,nameSelector)=> {
 if(location.origin!==origin&&location.origin!==loginOrigin) return null
 const text=document.body?.innerText||''
 if(/安全验证|请完成验证|接收短信验证码/.test(text))return {state:'verify'}
 if(location.origin!==origin||/扫码登录|扫码登陆|扫码使用|扫描二维码|微信扫码|手机号登录|登录即代表/.test(text)||/login/.test(location.pathname))return {state:'login'}
 const re=new RegExp(pattern,'g')
 const regions=document.querySelectorAll(selector)
 const ids=[...new Set(Array.from(regions).flatMap(e=>Array.from(e.innerText.matchAll(re),m=>m[1])))]
 if(ids.length>1)return {state:'mismatch'}
 if(ids.length!==1)return null
 const names=nameSelector?[...new Set([...document.querySelectorAll(nameSelector)]
   .filter(e=>e.getClientRects().length)
   .map(e=>(e.innerText||'').trim())
   .filter(Boolean))]:[]
 return {state:'ok',id:ids[0],nickname:names.length===1?names[0]:''}
}`

type identityProbe struct {
	State    string `json:"state"`
	ID       string `json:"id"`
	Nickname string `json:"nickname"`
}

func (s Site) evalIdentity(p *rod.Page) identityProbe {
	script := s.Identity
	args := []any{s.Origin, s.loginOrigin()}
	if script == "" {
		script = profile
		args = append(args, s.ProfileSelector, s.HandlePattern, s.NameSelector)
	}
	v, err := p.Eval(script, args...)
	var out identityProbe
	if err != nil || v.Value.Unmarshal(&out) != nil {
		return identityProbe{}
	}
	out.ID = strings.TrimSpace(out.ID)
	out.Nickname = strings.TrimSpace(out.Nickname)
	return out
}

func (s Site) readIdentity(ctx context.Context, page *rod.Page, navigate bool) social.Result {
	p := page.Context(ctx).Timeout(18 * time.Second)
	defer p.CancelTimeout()
	if navigate {
		// Never read the prior document when a reused tab is still navigating.
		committed := p.EachEvent(func(e *proto.PageFrameNavigated) bool {
			return e.Frame.ID == p.FrameID
		})
		if p.Navigate(s.Origin+s.Home) != nil {
			return social.Fail("navigation", "connect", "检查创作者中心网络连接。")
		}
		committed()
	}
	var res identityProbe
	for p.GetContext().Err() == nil {
		if browser.CheckRoute(p) == browser.RouteVerification {
			return social.Fail("verification", "account", "平台跳转至安全验证页，暂停操作。")
		}
		res = s.evalIdentity(p)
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
		r.Advice = s.LoginAdvice
		if r.Advice == "" {
			r.Advice = "使用 social_account 的 qr 动作在当前会话扫码。"
		}
		return r
	}
	if res.State != "ok" || res.ID == "" {
		return social.Fail("identity_unknown", "account", "未读取到唯一账号标识，请检查创作者中心。")
	}
	data := map[string]any{"logged_in": true, "handle": res.ID}
	if res.Nickname != "" && len(res.Nickname) <= 128 {
		data["nickname"] = res.Nickname
	}
	return social.DataResult(s.Platform+"_"+social.Digest(res.ID)[:24], data)
}

func (s Site) Identify(ctx context.Context, p *rod.Page) social.Result {
	r := s.readIdentity(ctx, p, true)
	if r.Code == "" && r.Account == "" {
		return social.Fail("login_required", "account", r.Advice)
	}
	return r
}

func NoArgs(struct{}) error { return nil }

// ReadProfile returns the atomic owner observation already checked by the
// service. It never reuses the session's last login status.
func ReadProfile(_ context.Context, v social.View, _ struct{}) social.Result {
	r := v.Identity
	handle, _ := r.Data["handle"].(string)
	if v.Account == "" || r.Account != v.Account || handle == "" || r.Data["logged_in"] != true {
		return social.Fail("identity_unknown", "account", "本人资料缺少已核验的账号标识。")
	}
	if v.Legacy {
		return r
	}
	data := map[string]any{"handle": handle}
	if nickname, ok := r.Data["nickname"].(string); ok {
		data["nickname"] = nickname
	}
	return social.DataResult(v.Account, data)
}
