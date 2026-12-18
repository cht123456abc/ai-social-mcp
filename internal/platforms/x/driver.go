package x

import (
	_ "embed"

	"github.com/cht123456abc/ai-social-mcp/internal/creator"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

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
  const prof = document.querySelector('a[data-testid="AppTabBar_Profile_Link"]')
  const switcher = document.querySelector('[data-testid="SideNav_AccountSwitcher_Button"]')
  const profHref = prof?.getAttribute('href') || ''
  const hrefMatch = profHref.match(/^\/([A-Za-z0-9_]{1,30})$/)
  let handle = hrefMatch ? hrefMatch[1] : ''
  let nickname = ''
  if (switcher) {
    const lines = (switcher.innerText || '').split('\n').map(s => s.trim()).filter(Boolean)
    const atLine = lines.find(s => /^@[A-Za-z0-9_]{1,30}$/.test(s))
    if (!handle && atLine) handle = atLine.slice(1)
    nickname = lines.find(s => !s.startsWith('@')) || ''
  }
  if (handle && (hasTwid || origin !== 'https://x.com')) {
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

func New(root, chrome string, writes bool) social.Driver {
	return creator.New(Site(), root, chrome, writes)
}
