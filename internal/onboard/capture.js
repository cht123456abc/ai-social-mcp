const maskText = s => String(s || '').trim()
const maskShape = s => maskText(s).replace(/\d/g, '0')
const maskHref = h => {
  let raw = String(h || '')
  try {
    const u = new URL(raw, location.href)
    for (const k of [...u.searchParams.keys()]) {
      if (/^(__cft__|__tn__|utm_|fbclid|ref_src|ref_url|tracking)/i.test(k)) {
        u.searchParams.delete(k)
      }
    }
    raw = (u.origin === location.origin ? '' : u.origin) + u.pathname + (u.search ? u.search : '')
  } catch {}
  return raw
    .replace(/BV[0-9A-Za-z]+/g, 'BV_MASKED')
    .replace(/pfbid[0-9A-Za-z]+/g, 'pfbid_MASKED')
    .replace(/\/channel\/UC[A-Za-z0-9_-]{10,}/g, '/channel/UC_MASKED')
    .replace(/\/video\/(?!BV_MASKED\b)[A-Za-z0-9_-]{6,}/g, '/video/VID_MASKED')
    .replace(/\/user\/[^/?#]+/g, '/user/HANDLE_MASKED')
    .replace(/\/u\/[^/?#]+/g, '/u/HANDLE_MASKED')
    .replace(/\/@[^/?#]+/g, '/@HANDLE_MASKED')
    .replace(/\/comments\/[A-Za-z0-9]+/g, '/comments/ID_MASKED')
    .replace(/\/[^/?#]+\/status\/\d+/g, '/HANDLE_MASKED/status/NUM_MASKED')
    .replace(/(story_fbid|fbid)=[^&]+/g, '$1=ID_MASKED')
    .replace(/\b\d{5,}\b/g, 'NUM_MASKED')
    .slice(0, 140)
}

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

const shortSelHint = el => {
  if (!el || !el.tagName) return ''
  const tag = el.tagName.toLowerCase()
  if (el.id && !/\d{4,}/.test(el.id)) return '#' + el.id
  const dt = el.getAttribute('data-testid')
  if (dt) return `[data-testid="${dt}"]`
  const dp = el.getAttribute('data-ad-preview') || el.getAttribute('data-ad-comet-preview') || el.getAttribute('data-ad-rendering-role')
  if (dp) {
    const an = el.hasAttribute('data-ad-preview') ? 'data-ad-preview' : (el.hasAttribute('data-ad-comet-preview') ? 'data-ad-comet-preview' : 'data-ad-rendering-role')
    return `[${an}="${dp}"]`
  }
  const role = el.getAttribute('role')
  if (role) return `${tag}[role="${role}"]`
  const cls = typeof el.className === 'string'
    ? el.className.split(/\s+/).filter(c => c && !/^x[0-9a-z]{5,}$/i.test(c) && !/^css-/.test(c)).slice(0, 2)
    : []
  if (cls.length) return tag + '.' + cls.join('.')
  return tag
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
    '[id*="notification"],[id*="inbox"],[class*="notification"],[class*="inbox"],[class*="message"],[class*="notice"],[class*="bell"],[class*="unread"],[class*="badge"],[aria-label*="通知"],[aria-label*="Notification" i],[aria-label*="inbox" i],ytcp-inbox-trigger,[data-testid*="Notification"],dynamic-badge,rpl-badge'
  )]
  for (const e of candidates) {
    if (out.length >= 12) break
    const cls = typeof e.className === 'string' ? e.className : ''
    if (/grecaptcha-badge/i.test(cls)) continue
    if (!isVisible(e) && !e.shadowRoot && !e.hasAttribute('initial-count') && !e.hasAttribute('data-id')) continue
    const shadowText = maskShape(e.shadowRoot?.textContent || '').slice(0, 20)
    const lightText = maskShape(e.innerText || e.textContent || '').slice(0, 20)
    out.push({
      tag: e.tagName.toLowerCase(),
      role: e.getAttribute('role') || undefined,
      id: e.id || undefined,
      cls: cls.slice(0, 50) || undefined,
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

const isPostLikeHref = h => /(?:\/posts?\/|\/status\/|\/comments\/|\/video\/|\/videos\/|\/reel\/|\/photo|\/p\/|\/notes?\/|\/articles?\/|story_fbid=|fbid=|\/item\?id=)/i.test(String(h || ''))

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
  // Generic fallback: find the most common custom element or repeating card container inside main/feed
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

  const postCards = cards.filter(c => [...c.querySelectorAll('a[href]')].some(a => isPostLikeHref(a.getAttribute('href'))))
  const scoreCard = c => {
    const links = c.querySelectorAll('a[href]').length
    const hasPost = [...c.querySelectorAll('a[href]')].some(a => isPostLikeHref(a.getAttribute('href'))) ? 10 : 0
    const texts = c.querySelectorAll('[data-ad-preview],[data-ad-comet-preview],[data-ad-rendering-role],[data-testid*="Text" i],[data-testid*="title" i],h1,h2,h3,blockquote,p').length
    const btns = c.querySelectorAll('[role="button"][aria-label],button[aria-label]').length
    const times = c.querySelectorAll('time[datetime]').length
    return hasPost + Math.min(links, 4) * 3 + Math.min(texts, 3) * 2 + Math.min(btns, 4) + times * 2
  }
  const samplePool = (postCards.length ? postCards : cards).slice().sort((a, b) => scoreCard(b) - scoreCard(a))

  const samples = samplePool.slice(0, 2).map(c => {
    const attrs = {}
    for (const a of c.attributes || []) {
      if (Object.keys(attrs).length >= 14) break
      if (/^(class|style)$/.test(a.name)) continue
      attrs[a.name] = maskAttrVal(a.name, a.value)
    }
    const seenHref = new Set()
    const links = []
    for (const a of c.querySelectorAll('a[href]')) {
      if (links.length >= 6) break
      const hp = maskHref(a.getAttribute('href'))
      if (!hp || seenHref.has(hp)) continue
      seenHref.add(hp)
      const txtLen = maskText(a.innerText || '').length
      const aria = maskShape(a.getAttribute('aria-label') || '').slice(0, 40)
      links.push({
        id: a.id || undefined,
        sel_hint: shortSelHint(a),
        href_pattern: hp,
        is_post_link: isPostLikeHref(a.getAttribute('href')) || undefined,
        aria_shape: aria || undefined,
        text_len: txtLen || undefined
      })
    }
    const times = [...c.querySelectorAll('time[datetime]')].slice(0, 2).map(t => maskShape(t.getAttribute('datetime') || ''))
    const textBlocks = []
    const seenTextSel = new Set()
    for (const tb of c.querySelectorAll('[data-ad-preview],[data-ad-comet-preview],[data-ad-rendering-role],[data-testid*="Text"],[data-testid*="title"],[data-testid*="Title"],h1,h2,h3,blockquote,[dir="auto"],p')) {
      if (textBlocks.length >= 5) break
      const txt = maskText(tb.innerText || '')
      if (txt.length < 2) continue
      const sh = shortSelHint(tb)
      if (seenTextSel.has(sh)) continue
      seenTextSel.add(sh)
      textBlocks.push({ sel_hint: sh, text_len: txt.length })
    }
    const buttons = []
    const seenBtn = new Set()
    for (const b of c.querySelectorAll('[role="button"][aria-label],button[aria-label],a[aria-label],[data-testid="reply"],[data-testid="retweet"],[data-testid="like"],[class*="stat"],[class*="metric"],[class*="count"],a[href*="/analytics"]')) {
      if (buttons.length >= 8) break
      const aria = maskShape(b.getAttribute('aria-label') || '').slice(0, 40)
      const tshape = maskShape(b.innerText || '').slice(0, 24)
      const dt = b.getAttribute('data-testid') || undefined
      const key = `${b.tagName}|${dt || ''}|${aria}|${tshape}`
      if (seenBtn.has(key)) continue
      seenBtn.add(key)
      buttons.push({
        sel_hint: shortSelHint(b),
        testid: dt,
        title: maskShape(b.getAttribute('title') || '').slice(0, 24) || undefined,
        aria_shape: aria || undefined,
        text_shape: tshape || undefined
      })
    }
    return {
      tag: c.tagName.toLowerCase(),
      cls: (typeof c.className === 'string' ? c.className : '').slice(0, 50) || undefined,
      testid: c.getAttribute('data-testid') || undefined,
      attrs: Object.keys(attrs).length ? attrs : undefined,
      links: links.length ? links : undefined,
      text_blocks: textBlocks.length ? textBlocks : undefined,
      times: times.length ? times : undefined,
      buttons: buttons.length ? buttons : undefined,
      has_video: !!c.querySelector('video') || undefined,
      has_img: !!c.querySelector('img') || undefined
    }
  })
  return {
    matched_selector: matchedSel,
    card_count: cards.length,
    post_link_card_count: postCards.length || undefined,
    samples
  }
}

const discoverProfileLinks = homeOrigin => {
  const out = []
  const seen = new Set()
  const add = (href, reason, selHint, textLen) => {
    if (!href) return
    try {
      const u = new URL(href, location.href)
      if (u.origin !== homeOrigin) return
      const key = u.pathname + u.search
      if (seen.has(key)) return
      seen.add(key)
      out.push({
        reason,
        raw_url: u.href,
        masked_path: maskHref(u.pathname + u.search),
        sel_hint: selHint || undefined,
        text_len: textLen || undefined
      })
    } catch {}
  }
  const profileSels = [
    ['a[data-testid="AppTabBar_Profile_Link"]', 'x_profile'],
    ['a[href*="/videos/upload"], a[href*="/videos"]', 'videos'],
    ['a[href*="/submitted"]', 'submitted'],
    ['a[href*="/user/"]', 'user_link'],
    ['a[href*="/u/"]', 'u_link'],
    ['a[href*="/@"]', 'at_handle'],
    ['a[href*="/profile"]', 'profile'],
    ['a[href*="/upload-manager"], a[href*="/content/manage"], a[href*="/post/list"]', 'creator_list']
  ]
  for (const [sel, reason] of profileSels) {
    for (const a of document.querySelectorAll(sel)) {
      add(a.getAttribute('href'), reason, shortSelHint(a), maskText(a.innerText || '').length)
      if (out.length >= 8) break
    }
  }
  const app = document.querySelector('shreddit-app[logged-in-username]')
  if (app) {
    const u = (app.getAttribute('logged-in-username') || '').trim().replace(/^u\//i, '')
    if (u) add('/user/' + u + '/submitted/', 'shreddit_submitted', 'shreddit-app', 0)
  }
  for (const a of document.querySelectorAll('a[href]')) {
    if (out.length >= 8) break
    if (a.closest('article, main')) continue
    const t = maskText(a.innerText || '')
    const href = (a.getAttribute('href') || '').trim()
    const pathOnly = href.split(/[?#]/)[0]
    const hasAvatarImg = !!a.querySelector('img[alt*="头像"], img[alt*="profile picture" i], img[alt*="Profile photo" i]')
    const isProfileText = /^(主页|个人主页|我的主页|Profile)$/i.test(t)
    if ((isProfileText || hasAvatarImg) && /^\/[A-Za-z0-9._-]{2,}\/?$/.test(pathOnly) && !/^\/(explore|reels|direct|accounts|notifications|search|home)\b/i.test(pathOnly)) {
      const reason = hasAvatarImg ? 'nav_avatar_profile' : 'nav_profile'
      try {
        const u = new URL(href, location.href)
        if (u.origin === homeOrigin && !seen.has(u.pathname + u.search)) {
          seen.add(u.pathname + u.search)
          out.push({
            reason,
            raw_url: u.href,
            masked_path: '/HANDLE_MASKED/' + (u.search ? '?...' : ''),
            sel_hint: shortSelHint(a) || undefined,
            text_len: t.length || undefined
          })
        }
      } catch {}
    }
  }
  return out
}

const collectIdentityHints = () => {
  const hints = []
  for (const el of document.querySelectorAll('[data-user],[data-uid],[data-username],[data-handle],[data-account-id]')) {
    if (hints.length >= 4) break
    const attr = ['data-user', 'data-uid', 'data-username', 'data-handle', 'data-account-id'].find(a => el.hasAttribute(a))
    if (attr) hints.push({ kind: 'attr', selector: shortSelHint(el), attr })
  }
  for (const h of document.querySelectorAll('[role="main"] h1, main h1, header h1, header .nick, [data-testid*="user" i], [data-testid*="name" i], [data-testid*="nick" i], [data-testid*="profile" i]')) {
    if (hints.length >= 8) break
    const len = maskText(h.innerText || '').length
    if (len > 0 && len <= 80) hints.push({ kind: 'text', selector: shortSelHint(h), text_len: len })
  }
  return hints
}

const runCaptureJS = (phase, homeOrigin, homePath, cookieName) => {
  const text = document.body?.innerText || ''
  const hasVisibleCaptcha = [...document.querySelectorAll('iframe[src*="hcaptcha"],iframe[src*="arkoselabs"],iframe[src*="funcaptcha"],iframe[src*="recaptcha"]:not([src*="size=invisible"]),iframe[src*="challenges.cloudflare.com"]')].some(f => {
    const r = f.getBoundingClientRect()
    return r.width > 0 && r.height > 100
  })
  const hasVisiblePassword = [...document.querySelectorAll('input[type="password"]')].some(isVisible)
  const hasLoginWidget = hasVisiblePassword || !!document.querySelector('#login-button,[data-testid="loginButton"],a[href="/login"],a[href="/login/"],a[href="/i/flow/login"],a[href^="/accounts/login"],input[type="email"][name="identifier"],shreddit-login-button,form[action*="/login"],button[name="login"],#loginbutton')
  const appLoggedAttr = (document.querySelector('shreddit-app')?.getAttribute('user-logged-in') || '').toLowerCase()
  const hasLoginText = hasLoginWidget || appLoggedAttr === 'false' ||
    /扫码登录|扫码登陆|扫码使用|扫描二维码|微信扫码|手机号登录|密码登录|短信登录|登录即代表|Sign in to X|Log in to X|Log into Facebook|Log in to Facebook|登录 Facebook|Log in to Instagram|登录 Instagram/.test(text)
  const hasLoginPath = /(^|\/)(login|signin|sign-in|sign_in|ServiceLogin|v3\/signin|i\/flow\/login|accounts\/login|register|signup|r\.php)(\/|$)/i.test(location.pathname)
  const bouncedToRoot = !!(homePath && homePath !== '/' && location.pathname === '/')
  const hasVerify = hasVisibleCaptcha ||
    /(^|\/)(captcha|verify|verification|challenge|checkpoint|two_step_verification|two_factor|recover|login\/checkpoint|login\/identify|sorry|account\/access|blocked|auth_platform|recaptcha|accounts\/suspended)(\/|$)/i.test(location.pathname) ||
    /安全验证|请完成验证|接收短信验证码|确认你的身份|双重验证|输入验证码|你的账户已被暂停|Verify your identity|Confirm your identity|Two-factor authentication|Enter login code|Are you a robot|Authenticate your account|Verify it.?s you/i.test(text)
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
    const idHints = collectIdentityHints()
    return {
      origin: location.origin,
      pathname: maskHref(location.pathname),
      cookie_names: cookieNames,
      identity_hints: idHints.length ? idHints : undefined,
      custom_elements: collectCustomElements(document),
      badge_candidates: collectShadowBadges(document),
      profile_links: discoverProfileLinks(homeOrigin),
      feed_cards: cards.card_count > 0 ? cards : undefined,
      global_flags: Object.keys(globalFlags).length ? globalFlags : undefined
    }
  }

  if (phase === 'list') {
    const scope = document.querySelector('main#main-content, main, [role="main"], [data-testid="primaryColumn"], ytcp-video-section-content, #video-list') || document.body
    const cards = collectRepeatingCards(scope)
    const emptyEl = !!(scope && scope.querySelector('[data-testid="emptyState"],[data-testid="empty-state"],.empty-state,.bcc-empty,.no-content,.no-content-header,ytcp-uploads-empty-state'))
    const emptyText = !!(scope && /没有可显示的内容|没有可显示的帖子|暂无作品|暂无帖子|暂无稿件|No content available|No posts available|No posts yet|don.?t have any posts/i.test(scope.innerText || ''))
    return {
      origin: location.origin,
      pathname: maskHref(location.pathname),
      container_hint: scope?.tagName ? shortSelHint(scope) : '',
      has_progressbar: hasVisibleProgressbar(scope),
      has_empty_state: emptyEl || emptyText,
      cards,
      custom_elements: collectCustomElements(scope)
    }
  }
  return {}
}
