const maskText = s => String(s || '').trim()
const maskShape = s => maskText(s).replace(/\d/g, '0')
const maskHref = h => String(h || '')
  .replace(/BV[0-9A-Za-z]+/g, 'BV_MASKED')
  .replace(/\/channel\/UC[A-Za-z0-9_-]{10,}/g, '/channel/UC_MASKED')
  .replace(/\/video\/(?!BV_MASKED\b)[A-Za-z0-9_-]{6,}/g, '/video/VID_MASKED')
  .replace(/\/user\/[^/]+/g, '/user/HANDLE_MASKED')
  .replace(/\/u\/[^/]+/g, '/u/HANDLE_MASKED')
  .replace(/\/comments\/[A-Za-z0-9]+/g, '/comments/ID_MASKED')
  .replace(/\/[^/]+\/status\/\d+/g, '/HANDLE_MASKED/status/NUM_MASKED')
  .replace(/\b\d{5,}\b/g, 'NUM_MASKED')

const isVisible = el => !!(el && el.getClientRects().length && !el.hidden && el.getAttribute('aria-hidden') !== 'true')
const hasVisibleProgressbar = scope => [...(scope || document).querySelectorAll('[role="progressbar"],[aria-busy="true"],tp-yt-paper-progress')].some(isVisible)

const maskAttrVal = (name, val) => {
  const n = String(name || '').toLowerCase()
  const v = String(val || '')
  if (/user|name|handle|email|phone|id|token|csrf|nonce|author|permalink|href|src|title|body|text|desc|bio|nick|content|summary/i.test(n)) {
    if (v === 'true' || v === 'false' || /^\d{1,3}$/.test(v)) return v
    if (v.startsWith('/') || v.startsWith('http')) return maskHref(v).slice(0, 80)
    return v ? '<MASKED:' + Math.min(v.length, 32) + '>' : ''
  }
  return maskShape(v).slice(0, 48)
}

const collectCustomElements = scope => {
  const counts = new Map()
  const samples = new Map()
  const root = scope || document
  const list = root instanceof Element ? [root, ...root.querySelectorAll('*')] : [...root.querySelectorAll('*')]
  for (const el of list) {
    const tag = el.tagName || ''
    if (!tag.includes('-')) continue
    const lower = tag.toLowerCase()
    if (!isVisible(el) && !/-app$|badge|inbox|notification|post|feed|row|card/i.test(lower)) continue
    counts.set(lower, (counts.get(lower) || 0) + 1)
    if (!samples.has(lower)) {
      const attrs = {}
      for (const a of el.attributes || []) {
        if (Object.keys(attrs).length >= 12) break
        if (/^(class|style)$/.test(a.name)) continue
        attrs[a.name] = maskAttrVal(a.name, a.value)
      }
      samples.set(lower, {
        attrs: Object.keys(attrs).length ? attrs : undefined,
        has_shadow: !!el.shadowRoot
      })
    }
  }
  return [...counts.entries()]
    .sort((a, b) => b[1] - a[1])
    .slice(0, 15)
    .map(([tag, count]) => ({ tag, count, ...(samples.get(tag) || {}) }))
}

const collectShadowBadges = scope => {
  const out = []
  const candidates = [...(scope || document).querySelectorAll(
    '[id*="notification"],[id*="inbox"],[class*="notification"],[class*="inbox"],[class*="message"],[class*="notice"],[class*="bell"],[class*="unread"],[class*="badge"],[aria-label*="通知"],[aria-label*="Notification"],[aria-label*="inbox" i],ytcp-inbox-trigger,[data-testid*="Notification"],dynamic-badge,rpl-badge'
  )]
  for (const e of candidates) {
    if (out.length >= 15) break
    const cls = typeof e.className === 'string' ? e.className : ''
    if (/grecaptcha-badge/i.test(cls)) continue
    if (!isVisible(e) && !e.shadowRoot && !e.hasAttribute('initial-count') && !e.hasAttribute('data-id')) continue
    const shadowText = maskShape(e.shadowRoot?.textContent || '').slice(0, 20)
    const lightText = maskShape(e.innerText || e.textContent || '').slice(0, 20)
    out.push({
      tag: e.tagName.toLowerCase(),
      id: e.id || undefined,
      cls: cls.slice(0, 60) || undefined,
      testid: e.getAttribute('data-testid') || e.getAttribute('data-id') || undefined,
      aria: maskShape(e.getAttribute('aria-label') || '').slice(0, 40) || undefined,
      has_shadow: !!e.shadowRoot,
      shadow_shape: shadowText || undefined,
      text_shape: lightText || undefined,
      count_prop: typeof e.count === 'number' ? e.count : undefined,
      initial_count: e.getAttribute('initial-count') || undefined
    })
  }
  return out
}

const collectRepeatingCards = scope => {
  const root = scope || document
  const knownSelectors = [
    'shreddit-post', 'ytcp-video-row', 'article[data-testid="tweet"]', '.article-card',
    '.post-feed-item', '.note-card', 'article', '[role="article"]',
    '[class*="post-card"]', '[class*="feed-item"]', '[class*="video-card"]', '[class*="content-item"]'
  ]
  let matchedSel = ''
  let cards = []
  for (const sel of knownSelectors) {
    const found = [...root.querySelectorAll(sel)].filter(el => !el.hasAttribute('is-promoted'))
    if (found.length) { matchedSel = sel; cards = found; break }
  }
  // Generic fallback: find the most common custom element inside main/feed with >= 2 instances
  if (!cards.length) {
    const main = root.querySelector('main, [role="main"]') || root
    const freq = new Map()
    for (const el of main.querySelectorAll('*')) {
      const tag = el.tagName.toLowerCase()
      if (!tag.includes('-') || !isVisible(el)) continue
      if (el.getBoundingClientRect().height < 40) continue
      freq.set(tag, (freq.get(tag) || 0) + 1)
    }
    const best = [...freq.entries()].sort((a, b) => b[1] - a[1]).find(([, c]) => c >= 2)
    if (best) {
      matchedSel = best[0]
      cards = [...main.querySelectorAll(best[0])]
    }
  }
  const samples = cards.slice(0, 2).map(c => {
    const attrs = {}
    for (const a of c.attributes || []) {
      if (Object.keys(attrs).length >= 14) break
      if (/^(class|style)$/.test(a.name)) continue
      attrs[a.name] = maskAttrVal(a.name, a.value)
    }
    const links = [...c.querySelectorAll('a[href]')].slice(0, 4).map(a => ({
      id: a.id || undefined,
      cls: (typeof a.className === 'string' ? a.className : '').slice(0, 40) || undefined,
      href_pattern: maskHref(a.getAttribute('href'))
    }))
    const times = [...c.querySelectorAll('time[datetime]')].slice(0, 2).map(t => maskShape(t.getAttribute('datetime') || ''))
    const metrics = [...c.querySelectorAll('[class*="stat"],[class*="metric"],[class*="count"],[data-testid="reply"],[data-testid="retweet"],[data-testid="like"],a[href*="/analytics"]')].slice(0, 8).map(m => ({
      cls: (typeof m.className === 'string' ? m.className : '').slice(0, 40) || undefined,
      testid: m.getAttribute('data-testid') || undefined,
      title: m.getAttribute('title') || undefined,
      text_shape: maskShape(m.innerText).slice(0, 20) || undefined
    }))
    return {
      tag: c.tagName.toLowerCase(),
      cls: (typeof c.className === 'string' ? c.className : '').slice(0, 50) || undefined,
      testid: c.getAttribute('data-testid') || undefined,
      attrs: Object.keys(attrs).length ? attrs : undefined,
      links: links.length ? links : undefined,
      times: times.length ? times : undefined,
      metrics: metrics.length ? metrics : undefined
    }
  })
  return { matched_selector: matchedSel, card_count: cards.length, samples }
}

const discoverProfileLinks = homeOrigin => {
  const out = []
  const seen = new Set()
  const add = (href, reason) => {
    if (!href) return
    try {
      const u = new URL(href, location.href)
      if (u.origin !== homeOrigin) return
      if (seen.has(u.pathname)) return
      seen.add(u.pathname)
      out.push({ reason, raw_url: u.href, masked_path: maskHref(u.pathname) })
    } catch {}
  }
  const profileSels = [
    ['a[data-testid="AppTabBar_Profile_Link"]', 'x_profile'],
    ['a[href*="/videos/upload"], a[href*="/videos"]', 'videos'],
    ['a[href*="/submitted"]', 'submitted'],
    ['a[href*="/user/"]', 'user_link'],
    ['a[href*="/u/"]', 'u_link'],
    ['a[href*="/profile"]', 'profile'],
    ['a[href*="/upload-manager"], a[href*="/content/manage"], a[href*="/post/list"]', 'creator_list']
  ]
  for (const [sel, reason] of profileSels) {
    for (const a of document.querySelectorAll(sel)) {
      add(a.getAttribute('href'), reason)
      if (out.length >= 8) break
    }
  }
  // Check custom root elements exposing logged-in username attribute (e.g. shreddit-app)
  const app = document.querySelector('shreddit-app[logged-in-username]')
  if (app) {
    const u = (app.getAttribute('logged-in-username') || '').trim().replace(/^u\//i, '')
    if (u) add('/user/' + u + '/submitted/', 'shreddit_submitted')
  }
  return out
}

const runCaptureJS = (phase, homeOrigin, homePath, cookieName) => {
  const text = document.body?.innerText || ''
  const hasVisibleCaptcha = [...document.querySelectorAll('iframe[src*="hcaptcha"],iframe[src*="arkoselabs"],iframe[src*="funcaptcha"],iframe[src*="recaptcha"]:not([src*="size=invisible"])')].some(f => {
    const r = f.getBoundingClientRect()
    return r.width > 0 && r.height > 100
  })
  const hasLoginWidget = !!document.querySelector('#login-button,[data-testid="loginButton"],a[href="/login"],a[href="/login/"],a[href="/i/flow/login"],input[type="email"][name="identifier"],shreddit-login-button')
  const appLoggedAttr = (document.querySelector('shreddit-app')?.getAttribute('user-logged-in') || '').toLowerCase()
  const hasLoginText = hasLoginWidget || appLoggedAttr === 'false' ||
    /扫码登录|扫码登陆|扫码使用|扫描二维码|微信扫码|手机号登录|密码登录|短信登录|登录即代表|Sign in to X|Log in to X/.test(text)
  const hasLoginPath = /(^|\/)(login|signin|ServiceLogin|v3\/signin|i\/flow\/login|register)(\/|$)/i.test(location.pathname)
  const bouncedToRoot = !!(homePath && homePath !== '/' && location.pathname === '/')
  const hasVerify = hasVisibleCaptcha || /(^|\/)(captcha|verify|verification|challenge|sorry|account\/access)(\/|$)/i.test(location.pathname) ||
    /安全验证|请完成验证|接收短信验证码|Verify your identity|Are you a robot|Authenticate your account|Verify it.?s you/i.test(text)
  const cookieOK = !cookieName || new RegExp('(?:^|;\\s*)' + cookieName.replace(/[.*+?^${}()|[\]\\]/g, '\\$&') + '=[^;]+').test(document.cookie || '')

  if (phase === 'login') {
    const qrWidgets = []
    for (const el of document.querySelectorAll('img,canvas,svg,iframe,div')) {
      const r = el.getBoundingClientRect()
      if (r.width < 130 || r.width > 340 || Math.abs(r.width - r.height) > 6) continue
      const hasMedia = el.tagName === 'IMG' || el.tagName === 'CANVAS' || el.tagName === 'IFRAME' || !!el.querySelector('img,canvas,iframe')
      if (!hasMedia) continue
      const cls = typeof el.className === 'string' ? el.className : ''
      if (el.tagName === 'DIV' && !/qr|scan|code|login/i.test(cls)) continue
      qrWidgets.push({ tag: el.tagName.toLowerCase(), cls: cls.slice(0, 60), w: Math.round(r.width), h: Math.round(r.height) })
      if (qrWidgets.length >= 4) break
    }
    return {
      origin: location.origin,
      pathname: maskHref(location.pathname),
      cross_origin: location.origin !== homeOrigin,
      has_login_text: hasLoginText,
      has_login_path: hasLoginPath || bouncedToRoot,
      has_verify: hasVerify,
      cookie_ok: cookieOK,
      logged_in: location.origin === homeOrigin && !hasLoginText && !hasLoginPath && !bouncedToRoot && !hasVerify && cookieOK,
      qr_widgets: qrWidgets.length ? qrWidgets : undefined
    }
  }

  if (phase === 'home') {
    const cookieNames = (document.cookie || '').split(';').map(s => s.split('=')[0].trim()).filter(Boolean).slice(0, 20)
    const globalFlags = {}
    if (window.ytcfg?.data_) {
      globalFlags.ytcfg_logged_in = window.ytcfg.data_.LOGGED_IN === true
      globalFlags.has_ytcfg_channel_id = !!window.ytcfg.data_.CHANNEL_ID
    }
    const shreddit = document.querySelector('shreddit-app')
    if (shreddit) {
      globalFlags.shreddit_logged_in = shreddit.getAttribute('user-logged-in')
      globalFlags.shreddit_has_username = !!(shreddit.getAttribute('logged-in-username') || '').trim()
    }
    const cards = collectRepeatingCards(document)
    return {
      origin: location.origin,
      pathname: maskHref(location.pathname),
      cookie_names: cookieNames,
      custom_elements: collectCustomElements(document),
      badge_candidates: collectShadowBadges(document),
      profile_links: discoverProfileLinks(homeOrigin),
      feed_cards: cards.card_count > 0 ? cards : undefined,
      global_flags: Object.keys(globalFlags).length ? globalFlags : undefined
    }
  }

  if (phase === 'list') {
    const scope = document.querySelector('main#main-content, main, [data-testid="primaryColumn"], ytcp-video-section-content, #video-list') || document.body
    const cards = collectRepeatingCards(scope)
    const emptyEl = !!(scope && scope.querySelector('[data-testid="emptyState"],[data-testid="empty-state"],.empty-state,.bcc-empty,.no-content,.no-content-header,ytcp-uploads-empty-state'))
    const emptyText = !!(scope && /没有可显示的内容|暂无作品|暂无帖子|暂无稿件|No content available|No posts yet|don.?t have any posts/i.test(scope.innerText || ''))
    return {
      origin: location.origin,
      pathname: maskHref(location.pathname),
      container_hint: scope?.tagName ? (scope.tagName.toLowerCase() + (scope.id ? '#' + scope.id : '')) : '',
      has_progressbar: hasVisibleProgressbar(scope),
      has_empty_state: emptyEl || emptyText,
      cards,
      custom_elements: cards.card_count === 0 ? collectCustomElements(scope) : undefined
    }
  }

  return null
}
