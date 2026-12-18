const maskText = s => String(s || '').trim()
const maskShape = s => maskText(s).replace(/\d/g, '0')
const maskHref = h => String(h || '')
  .replace(/BV[0-9A-Za-z]+/g, 'BV_MASKED')
  .replace(/\b\d{5,}\b/g, 'NUM_MASKED')

const sameOriginDocs = () => [
  document,
  ...Array.from(document.querySelectorAll('iframe'), f => {
    try { return f.contentDocument } catch { return null }
  }).filter(Boolean)
]

const inspectIframes = () => [...document.querySelectorAll('iframe')].map(f => {
  const r = f.getBoundingClientRect()
  let sameOrigin = false
  try { sameOrigin = !!f.contentDocument } catch {}
  return {
    src: maskHref(f.getAttribute('src') || ''),
    cls: typeof f.className === 'string' ? f.className : '',
    w: Math.round(r.width),
    h: Math.round(r.height),
    same_origin: sameOrigin
  }
})

// phase: "login" | "home" | "list" | "upload"
const runProbeJS = (phase, homeOrigin, cookieName) => {
  const text = document.body?.innerText || ''
  const hasLoginText = /扫码登录|扫码登陆|扫码使用|扫描二维码|微信扫码|手机号登录|密码登录|短信登录|登录即代表/.test(text)
  const hasLoginPath = /(^|\/)(login|login\.html|website-login)(\/|$)/i.test(location.pathname)
  const hasVerify = /安全验证|请完成验证|接收短信验证码/.test(text)
  const cookieOK = !cookieName || new RegExp('(?:^|;\\s*)' + cookieName.replace(/[.*+?^${}()|[\]\\]/g, '\\$&') + '=[^;]+').test(document.cookie || '')

  if (phase === 'login') {
    const qrWidgets = []
    for (const el of document.querySelectorAll('img,canvas,svg,iframe,div')) {
      const r = el.getBoundingClientRect()
      if (r.width < 130 || r.width > 340 || Math.abs(r.width - r.height) > 6) continue
      const hasMedia = el.tagName === 'IMG' || el.tagName === 'CANVAS' || el.tagName === 'IFRAME' ||
        !!el.querySelector('img,canvas,iframe')
      if (!hasMedia) continue
      const cls = typeof el.className === 'string' ? el.className : ''
      if (el.tagName === 'DIV' && !/qr|scan|code|login/i.test(cls)) continue
      qrWidgets.push({
        tag: el.tagName,
        cls,
        alt: el.getAttribute('alt') || '',
        parent_cls: typeof el.parentElement?.className === 'string' ? el.parentElement.className : '',
        w: Math.round(r.width),
        h: Math.round(r.height)
      })
      if (qrWidgets.length >= 6) break
    }
    return {
      origin: location.origin,
      pathname: location.pathname,
      cross_origin: location.origin !== homeOrigin,
      has_login_text: hasLoginText,
      has_login_path: hasLoginPath,
      has_verify: hasVerify,
      cookie_ok: cookieOK,
      logged_in: location.origin === homeOrigin && !hasLoginText && !hasLoginPath && !hasVerify && cookieOK,
      qr_widgets: qrWidgets
    }
  }

  if (phase === 'home') {
    const docs = sameOriginDocs()
    const badges = docs.flatMap(d => [...d.querySelectorAll('[class*="message"],[class*="notice"],[class*="bell"],[class*="notify"],[class*="unread"],[class*="badge"],[class*="dot"],[aria-label*="通知"]')]
      .filter(e => e.getClientRects().length)
      .slice(0, 15)
      .map(e => ({
        tag: e.tagName,
        cls: typeof e.className === 'string' ? e.className : '',
        aria: e.getAttribute('aria-label') || '',
        has_num: /^\d+$/.test(maskText(e.innerText)),
        w: Math.round(e.getBoundingClientRect().width),
        h: Math.round(e.getBoundingClientRect().height)
      })))
    const navs = [...document.querySelectorAll('a[href*="/platform"],a[href*="/creator"],a[href*="manage"],a[href*="upload"],a[href*="post"]')].slice(0, 20).map(a => ({
      href: maskHref(a.getAttribute('href')),
      cls: typeof a.className === 'string' ? a.className : '',
      label: maskText(a.innerText).slice(0, 20)
    }))
    return {
      origin: location.origin,
      pathname: location.pathname,
      iframes: inspectIframes(),
      badge_candidates: badges.slice(0, 15),
      nav_links: navs
    }
  }

  if (phase === 'list') {
    const docs = sameOriginDocs()
    const out = docs.map((d, idx) => {
      const selectors = [
        '.article-card', '.post-feed-item', '.note-card',
        'article[class*="card"]', '[class*="work-card"]', '[class*="archive-card"]',
        '[class*="video-card"]', '[class*="content-item"]', '[class*="list-item"]'
      ]
      let matchedSel = ''
      let cards = []
      for (const sel of selectors) {
        const found = [...d.querySelectorAll(sel)]
        if (found.length) { matchedSel = sel; cards = found; break }
      }
      const samples = cards.slice(0, 2).map(c => {
        const links = [...c.querySelectorAll('a[href]')].slice(0, 5).map(a => ({
          cls: typeof a.className === 'string' ? a.className : '',
          href_pattern: maskHref(a.getAttribute('href'))
        }))
        const dates = [...c.querySelectorAll('*')].filter(e => !e.children.length)
          .map(e => ({ cls: typeof e.className === 'string' ? e.className : '', text: maskText(e.innerText) }))
          .filter(x => /\d{4}[-年/]\d{1,2}[-月/]\d{1,2}/.test(x.text))
          .slice(0, 3)
          .map(x => ({ cls: x.cls, shape: maskShape(x.text) }))
        const metrics = [...c.querySelectorAll('[class*="stat"],[class*="metric"],[class*="data-item"],[class*="count"]')].slice(0, 10).map(m => ({
          cls: typeof m.className === 'string' ? m.className : '',
          title: m.getAttribute('title') || '',
          text_shape: maskShape(m.innerText).slice(0, 20)
        }))
        const actions = [...c.querySelectorAll('button,[role=button],[class*="btn"],[class*="more"],[class*="opr"],[class*="del"]')]
          .filter(e => e.getClientRects().length && !e.matches('[class*="title"],.name'))
          .slice(0, 10)
          .map(b => ({
            tag: b.tagName,
            cls: typeof b.className === 'string' ? b.className : '',
            label: maskText(b.innerText).slice(0, 16),
            aria: b.getAttribute('aria-label') || ''
          }))
        return {
          tag: c.tagName,
          cls: typeof c.className === 'string' ? c.className : '',
          links,
          dates,
          metrics,
          actions
        }
      })
      return {
        doc_index: idx,
        pathname: d.location?.pathname || '',
        matched_selector: matchedSel,
        card_count: cards.length,
        samples
      }
    })
    return { origin: location.origin, pathname: location.pathname, iframes: inspectIframes(), docs: out }
  }

  if (phase === 'upload') {
    const docs = sameOriginDocs()
    const out = docs.map((d, idx) => ({
      doc_index: idx,
      pathname: d.location?.pathname || '',
      file_inputs: [...d.querySelectorAll('input[type=file]')].map(e => ({
        accept: e.accept || '',
        multiple: !!e.multiple,
        parent_cls: typeof e.parentElement?.className === 'string' ? e.parentElement.className : '',
        parent_visible: (e.parentElement?.getClientRects().length || 0) > 0
      })),
      text_inputs: [...d.querySelectorAll('input[placeholder],textarea,[contenteditable]:not([contenteditable=false])')]
        .filter(e => e.getClientRects().length)
        .slice(0, 10)
        .map(e => ({
          tag: e.tagName,
          cls: typeof e.className === 'string' ? e.className : '',
          placeholder: e.getAttribute('placeholder') || '',
          contenteditable: e.getAttribute('contenteditable') || ''
        })),
      submit_buttons: [...d.querySelectorAll('button,[role=button],[class*="submit"],[class*="publish"]')]
        .filter(e => e.getClientRects().length && /发布|发表|投稿|提交/.test(maskText(e.innerText)))
        .slice(0, 8)
        .map(e => ({
          tag: e.tagName,
          cls: typeof e.className === 'string' ? e.className : '',
          label: maskText(e.innerText).slice(0, 20)
        }))
    }))
    return { origin: location.origin, pathname: location.pathname, iframes: inspectIframes(), docs: out }
  }
  return null
}
