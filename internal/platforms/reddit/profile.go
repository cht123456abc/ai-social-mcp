package reddit

import (
	"context"
	"encoding/json"
	"regexp"
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/social"
	"github.com/go-rod/rod"
)

var (
	userPath     = regexp.MustCompile(`^/user/([A-Za-z0-9_-]{1,128})/?$`)
	followerText = regexp.MustCompile(`^(0|[1-9][0-9]*(,[0-9]{3})*)(\.[0-9]+)?[KMB]? followers?$`)
)

type profileSnapshot struct {
	URL, Owner, DisplayName, Followers string
}

const profileReady = `account =>
 location.origin === 'https://www.reddit.com' &&
 (location.pathname === '/user/' + account || location.pathname === '/user/' + account + '/') &&
 document.readyState !== 'loading' &&
 !!document.querySelector('#profile-header-main[data-testid="profile-main"]')
`

const readProfile = `() => {
 const roots = document.querySelectorAll('#profile-header-main[data-testid="profile-main"]')
 const text = (root, selector) => {
   const matches = root.querySelectorAll(selector)
   if (matches.length !== 1 || !matches[0].getClientRects().length ||
       getComputedStyle(matches[0]).visibility !== 'visible') return ''
   return matches[0].innerText.trim()
 }
 const snapshot = {URL: location.href}
 if (roots.length === 1) {
   const root = roots[0]
   snapshot.Owner = text(root, 'p[data-testid="profile-prefixed-name"] > span')
   snapshot.DisplayName = text(root, 'h1[data-testid="profile-display-name"]')
   snapshot.Followers = text(root, '[data-testid="profile-followers-widget"]')
 }
 return JSON.stringify(snapshot)
}`

func (s profileSnapshot) verify(account string) social.Result {
	target := home + "user/" + account
	if s.URL != target && s.URL != target+"/" || s.Owner != "" && s.Owner != "u/"+account {
		return social.Fail("account_mismatch", "profile", "Reddit 资料地址或显示的账号与登录菜单不一致。")
	}
	if s.Owner == "" || !social.Valid(s.DisplayName, 256) || !followerText.MatchString(s.Followers) {
		return social.Fail("page_changed", "profile", "Reddit 资料归属、名称或粉丝数未能核实。")
	}
	return social.DataResult(account, map[string]any{
		"display_name": s.DisplayName,
		"followers":    s.Followers,
	})
}

func profile(_ context.Context, v social.View, _ profileInput) social.Result {
	path := "/user/" + v.Account + "/"
	if !userPath.MatchString(path) {
		return social.Fail("identity_unknown", "account", "无法核实 Reddit 本人资料地址。")
	}
	p := v.Page.Timeout(20 * time.Second)
	defer p.CancelTimeout()
	if p.Navigate(home+path[1:]) != nil {
		return social.PageError()
	}
	if p.Wait(rod.Eval(profileReady, v.Account)) != nil {
		return social.Fail("page_changed", "profile", "Reddit 本人资料页未加载。")
	}
	result, err := p.Eval(readProfile)
	if err != nil {
		return social.PageError()
	}
	var snapshot profileSnapshot
	if json.Unmarshal([]byte(result.Value.Str()), &snapshot) != nil {
		return social.PageError()
	}
	// A public profile alone cannot detect logout or an account change.
	verified := snapshot.verify(v.Account)
	if verified.Code != "" {
		return verified
	}
	current := drawerIdentity(p)
	if current.Code != "" {
		current.Stage = "profile_account"
		return current
	}
	if current.Account != v.Account {
		return social.Fail("account_mismatch", "profile", "资料读取过程中登录账号已变化。")
	}
	return verified
}
