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
		social.Read("post.own.list", "本人当前作品页，默认最多五条。", social.Self, creator.ValidateList, site.ListPosts).LegacyRead("list_feeds"),
		social.Read("post.own.search", "在本人当前作品页按标题搜索，最多五条。", social.Self, creator.ValidateSearch, site.SearchPosts).LegacyRead("search_feeds"),
		social.Read("post.detail", "核对本人作品页指定作品的详情。", social.Self, creator.ValidateDetail, site.PostDetail).LegacyRead("get_feed_detail"),
		social.Read("post.stats", "本人当前作品页可读取的单条作品指标。", social.Self, creator.ValidateStats, site.PostStats).LegacyRead("get_note_stats"),
		social.Read("notification.unread", "本人未读提示是否可见，不提供未读数。", social.Self, creator.NoArgs, site.Unread).LegacyRead("get_unread_count"),
	}}
}

func New(root, chrome string, _ bool) social.Session {
	d := creator.New(Site(), root, chrome, false)
	d.Operations = social.Legacy{
		"check_login_status": d.LoginStatus,
		"get_login_qrcode":   d.LoginQR,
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
