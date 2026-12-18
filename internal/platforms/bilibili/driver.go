package bilibili

import (
	"github.com/cht123456abc/ai-social-mcp/internal/creator"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
	_ "embed"
)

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
    if (body.code === 0 && body.data?.isLogin && body.data?.mid) {
      return {state: 'ok', id: String(body.data.mid), nickname: String(body.data.uname || '').trim()}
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

func New(root, chrome string, writes bool) social.Driver {
	return creator.New(Site(), root, chrome, writes)
}
