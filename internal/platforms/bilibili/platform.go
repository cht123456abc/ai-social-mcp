package bilibili

import (
	_ "embed"

	"github.com/cht123456abc/ai-social-mcp/internal/creator"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

func Platform() social.Platform {
	site := Site()
	return social.Platform{Name: site.Platform, Home: site.Origin + "/", Open: New, Identify: site.Identify, Capabilities: []social.Capability{
		social.Read("account.profile", "本人哔哩哔哩 UID 与可读取的昵称。", social.Self, creator.NoArgs, creator.ReadProfile).LegacyRead("get_my_profile"),
	}}
}

func New(root, chrome string, _ bool) social.Session {
	d := creator.New(Site(), root, chrome, false)
	d.Operations = social.Legacy{
		"check_login_status": d.LoginStatus,
		"get_login_qrcode":   d.LoginQR,
		"list_feeds":         d.ListPosts,
		"search_feeds":       d.SearchPosts,
		"get_feed_detail":    d.PostDetail,
		"get_note_stats":     d.PostStats,
		"get_unread_count":   d.Unread,
	}
	return d
}

//go:embed posts.js
var posts string

const identity = `async (origin, loginOrigin) => {
  if (location.origin !== origin && location.origin !== loginOrigin) return null
  const text = document.body?.innerText || ''
  if (/安全验证|请完成验证|接收短信验证码/.test(text)) return {state: 'verify'}
  if (location.origin !== origin || /\/login\b/.test(location.pathname) || /扫码登录|密码登录|短信登录|登录即代表/.test(text)) {
    return {state: 'login'}
  }
  const api = origin === 'https://member.bilibili.com' ? 'https://api.bilibili.com' : origin
  try {
    const res = await fetch(api + '/x/web-interface/nav', {credentials: 'include'})
    if (!res.ok) return null
    const body = await res.json()
    if (body.code === -101 || body.data?.isLogin === false) return {state: 'login'}
    const mid = body.data?.mid
    if (body.code === 0 && body.data?.isLogin === true && (Number.isSafeInteger(mid) || typeof mid === 'string') && /^[1-9]\d*$/.test(mid)) {
      return {state: 'ok', id: String(mid), nickname: String(body.data.uname || '').trim()}
    }
  } catch {}
  return null
}`

const notice = `origin => {
  if (location.origin !== origin) return null
  const box = document.querySelector('.cc-header-v2__message')
  if (!box) return null
  const num = box.querySelector('.num,[class*="dot"],[class*="badge"]')
  return !!(num && num.offsetWidth > 0 && (num.innerText || '').trim() !== '0')
}`

func Site() creator.Site {
	return creator.Site{
		Platform:    "bilibili",
		Origin:      "https://member.bilibili.com",
		LoginOrigin: "https://passport.bilibili.com",
		Home:        "/platform/home",
		List:        "/platform/upload-manager/article",
		QRSelector:  ".login-scan__qrcode",
		Identity:    identity,
		Notice:      notice,
		Read:        posts,
	}
}
