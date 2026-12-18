package reddit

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
  const hasVisibleCaptcha = [...document.querySelectorAll('iframe[src*="hcaptcha"],iframe[src*="arkoselabs"],iframe[src*="funcaptcha"],iframe[src*="recaptcha"]:not([src*="size=invisible"])')].some(f => {
    const r = f.getBoundingClientRect()
    return r.width > 0 && r.height > 100
  })
  if (/^\/(captcha|verify|verification|challenge|blocked)\b/i.test(p) || hasVisibleCaptcha) {
    return {state: 'verify'}
  }
  const app = document.querySelector('shreddit-app')
  const loggedAttr = (app?.getAttribute('user-logged-in') || '').toLowerCase()
  const rawUser = (app?.getAttribute('logged-in-username') || '').trim().replace(/^u\//i, '')
  const hasUserShell = !!document.querySelector('#expand-user-drawer-button, #user-drawer-avatar-logged-in, #notifications-inbox-button')
  if (loggedAttr === 'true' && /^[A-Za-z0-9_-]{1,32}$/.test(rawUser) && (hasUserShell || origin !== 'https://www.reddit.com')) {
    return {state: 'ok', id: rawUser, nickname: 'u/' + rawUser}
  }
  if (/whoa there, pardner|You.?ve been blocked by network security|Prove your humanity|Verify your identity|Two-factor authentication|6-digit code from your authenticator|验证你的身份|两步验证|双重身份验证/i.test(text)) {
    return {state: 'verify'}
  }
  const hasLoginUI = !!document.querySelector('#login-button, a[href="/login"], a[href="/login/"], a[href^="https://www.reddit.com/login"], shreddit-login-button')
  if (/^\/(login|register|account\/login)\b/i.test(p) || loggedAttr === 'false' || hasLoginUI) {
    return {state: 'login'}
  }
  return null
}`

const notice = `origin => {
  if (location.origin !== origin) return null
  const btn = document.querySelector('#notifications-inbox-button, a[href="/notifications"], a[href="/notifications/"]')
  const badge = document.querySelector('dynamic-badge[data-id="notification-count-element"]') ||
    btn?.querySelector('dynamic-badge, rpl-badge') ||
    btn?.parentElement?.querySelector('dynamic-badge, rpl-badge')
  if (!btn && !badge) return null
  if (badge) {
    if (typeof badge.count === 'number' && !Number.isNaN(badge.count)) return badge.count > 0
    const shadowText = (badge.shadowRoot?.textContent || '').trim()
    if (/^[1-9]\d*\+?$/.test(shadowText)) return true
    if (shadowText === '0') return false
    const lightText = (badge.innerText || badge.textContent || '').trim()
    if (/^[1-9]\d*\+?$/.test(lightText)) return true
    if (lightText === '0') return false
    const init = badge.getAttribute('initial-count')
    if (init != null && init !== '') return Number(init) > 0
  }
  const aria = (btn?.getAttribute('aria-label') || '').trim()
  if (/\b[1-9]\d*\b/.test(aria) || (/(?:unread|未读)/i.test(aria) && !/(?:^|\D)0(?:\D|$)/.test(aria))) return true
  return false
}`

func Site() creator.Site {
	return creator.Site{
		Platform:    "reddit",
		Origin:      "https://www.reddit.com",
		Home:        "/",
		List:        "/user/{handle}/submitted/",
		LoginAdvice: "Reddit 不支持扫码登录，请用 social_browser(platform=\"reddit\", action=\"open\", url=\"https://www.reddit.com/login/\", headed=true) 在独立窗口完成登录，或通过 AI_SOCIAL_REDDIT_CDP_URL 附着已登录的本地 Chrome。",
		Identity:    identity,
		Notice:      notice,
		Read:        posts,
	}
}

func New(root, chrome string, writes bool) social.Driver {
	return creator.New(Site(), root, chrome, writes)
}
