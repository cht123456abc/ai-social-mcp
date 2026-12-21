package x

import (
	_ "embed"

	"github.com/cht123456abc/ai-social-mcp/internal/creator"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

func Platform() social.Platform {
	site := Site()
	return social.Platform{Name: site.Platform, Home: site.Origin + "/", Open: New, Identify: site.Identify, Capabilities: []social.Capability{
		social.Read("account.profile", "本人 X 用户名与可读取的显示名。", social.Self, creator.NoArgs, creator.ReadProfile).LegacyRead("get_my_profile"),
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
	}
	return d
}

//go:embed posts.js
var posts string

const identity = `(origin, loginOrigin) => {
  if (location.origin !== origin && location.origin !== loginOrigin) return null
  const p = location.pathname
  const text = document.body?.innerText || ''
  if (
    /^\/account\/access\b/i.test(p) ||
    document.querySelector('iframe[src*="arkoselabs"],iframe[src*="funcaptcha"]') ||
    /Verify your identity|Authenticate your account|Are you a robot|Your account has been locked|确认你的身份|安全验证|你的账号已被锁定/i.test(text)
  ) {
    return {state: 'verify'}
  }
  const hasTwid = /(?:^|;\s*)twid=[^;]+/.test(document.cookie || '')
  const handles = [...document.querySelectorAll('a[data-testid="AppTabBar_Profile_Link"]')]
    .map(a => a.getAttribute('href')?.match(/^\/([A-Za-z0-9_]{1,30})$/)?.[1]).filter(Boolean)
  const names = new Set()
  for (const switcher of document.querySelectorAll('[data-testid="SideNav_AccountSwitcher_Button"]')) {
    const lines = (switcher.innerText || '').split('\n').map(s => s.trim()).filter(Boolean)
    for (const line of lines) {
      if (/^@[A-Za-z0-9_]{1,30}$/.test(line)) handles.push(line.slice(1))
    }
    const name = lines.find(s => !s.startsWith('@'))
    if (name) names.add(name)
  }
  const handle = handles[0]
  if (handles.some(h => h.toLowerCase() !== handle.toLowerCase())) return {state:'mismatch'}
  const nickname = names.size === 1 ? [...names][0] : ''
  if (handle && hasTwid) {
    return {state: 'ok', id: handle, nickname}
  }
  const hasLoginUI = !!document.querySelector('[data-testid="loginButton"],a[href="/login"],a[href="/i/flow/login"]')
  if (
    p === '/' ||
    /^\/(login|i\/flow\/login)\b/i.test(p) ||
    hasLoginUI ||
    /Sign in to X|Log in to X|登录 X|立即加入/i.test(text)
  ) {
    return {state: 'login'}
  }
  return null
}`

const notice = `origin => {
  if (location.origin !== origin) return null
  const link = document.querySelector('a[data-testid="AppTabBar_Notifications_Link"]')
  if (!link) return null
  const aria = link.getAttribute('aria-label') || ''
  if (/\d/.test(aria) || /unread|未读/i.test(aria)) return true
  const badges = [...link.querySelectorAll('[aria-live],[aria-label],div,span')]
  return badges.some(e => {
    if (e === link || !e.offsetWidth) return false
    const a = e.getAttribute('aria-label') || ''
    if (/unread|未读/i.test(a) && !/^0\b/.test(a.trim())) return true
    const t = (e.innerText || '').trim()
    return /^[1-9]\d*\+?$/.test(t) && e.getBoundingClientRect().width < 40
  })
}`

func Site() creator.Site {
	return creator.Site{
		Platform:    "x",
		Origin:      "https://x.com",
		LoginOrigin: "https://twitter.com",
		Home:        "/home",
		List:        "/{handle}",
		LoginAdvice: "X 不支持扫码登录，请用 social_browser(platform=\"x\", action=\"open\", url=\"https://x.com/i/flow/login\", headed=true) 在独立窗口完成登录，或通过 AI_SOCIAL_X_CDP_URL 附着已登录的本地 Chrome。",
		Identity:    identity,
		Notice:      notice,
		Read:        posts,
	}
}
