package youtube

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
    /^\/v3\/signin\/challenge\b/i.test(p) ||
    /^\/sorry\b/i.test(p) ||
    document.querySelector('iframe[src*="recaptcha"],iframe[src*="google.com/recaptcha"]') ||
    /Verify it.?s you|2-Step Verification|Confirm it.?s you|Are you a robot|验证您的身份|两步验证|确认是您本人|安全验证/i.test(text)
  ) {
    return {state: 'verify'}
  }
  const hasLoginForm = !!document.querySelector('input[type="email"][name="identifier"],form[action*="signin"]')
  if (
    (origin !== loginOrigin && location.origin === loginOrigin) ||
    /^\/(v3\/signin|ServiceLogin|InteractiveLogin|signin|login)\b/i.test(p) ||
    hasLoginForm
  ) {
    return {state: 'login'}
  }
  let channelID = p.match(/^\/channel\/(UC[A-Za-z0-9_-]{10,})(?:\/|$)/)?.[1] || ''
  if (!channelID) {
    const cfgID = String(window.ytcfg?.data_?.CHANNEL_ID || '')
    if (/^UC[A-Za-z0-9_-]{10,}$/.test(cfgID)) channelID = cfgID
  }
  if (!channelID) {
    const navHref = document.querySelector('a#menu-item-1, ytcp-navigation-drawer a[href*="/channel/UC"]')?.getAttribute('href') || ''
    channelID = navHref.match(/\/channel\/(UC[A-Za-z0-9_-]{10,})(?:\/|$)/)?.[1] || ''
  }
  const loggedFlag = window.ytcfg?.data_?.LOGGED_IN === true
  const entityEl = document.querySelector('#entity-name')
  const nickname = (entityEl?.innerText || entityEl?.textContent || '').trim()
  const hasShell = !!document.querySelector('#entity-name, a#menu-item-1, ytcp-navigation-drawer, #avatar-btn')
  if (channelID && (loggedFlag || hasShell || origin !== 'https://studio.youtube.com')) {
    if (!hasShell && origin === 'https://studio.youtube.com') return null
    if (entityEl && !nickname) return null
    return {state: 'ok', id: channelID, nickname}
  }
  return null
}`

const notice = `origin => {
  if (location.origin !== origin) return null
  const trigger = document.querySelector('ytcp-inbox-trigger')
  if (!trigger) return null
  const btn = trigger.querySelector('ytcp-icon-button, button, [role="button"]') || trigger
  const aria = (btn.getAttribute('aria-label') || trigger.getAttribute('aria-label') || '').trim()
  if (/\b[1-9]\d*\b/.test(aria) || (/(?:unread|未读)/i.test(aria) && !/(?:^|\D)0(?:\D|$)/.test(aria))) return true
  const badges = [...trigger.querySelectorAll('*')].filter(e => e !== btn && e.getClientRects().length > 0)
  return badges.some(e => {
    const cls = typeof e.className === 'string' ? e.className : ''
    const tag = e.tagName || ''
    const t = (e.innerText || '').trim()
    if (/^[1-9]\d*\+?$/.test(t) && e.getBoundingClientRect().width < 48) return true
    if (/badge|unread|dot|count|indicator/i.test(cls + ' ' + tag) && !/^0$/.test(t)) return true
    return false
  })
}`

func Site() creator.Site {
	return creator.Site{
		Platform:    "youtube",
		Origin:      "https://studio.youtube.com",
		LoginOrigin: "https://accounts.google.com",
		Home:        "/",
		List:        "/channel/{handle}/videos/upload",
		LoginAdvice: "YouTube 不支持扫码登录，请用 social_browser(platform=\"youtube\", action=\"open\", url=\"https://studio.youtube.com/\", headed=true) 在独立窗口完成 Google 登录，或通过 AI_SOCIAL_YOUTUBE_CDP_URL 附着已登录的本地 Chrome。",
		Identity:    identity,
		Notice:      notice,
		Read:        posts,
	}
}

func New(root, chrome string, writes bool) social.Driver {
	return creator.New(Site(), root, chrome, writes)
}
