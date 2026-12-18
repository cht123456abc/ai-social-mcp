const maskText = s => String(s || '').trim()
const maskShape = s => maskText(s).replace(/\d/g, '0')
const maskHref = h => String(h || '')
  .replace(/BV[0-9A-Za-z]+/g, 'BV_MASKED')
  .replace(/\/channel\/UC[A-Za-z0-9_-]{10,}/g, '/channel/UC_MASKED')
  .replace(/\/video\/(?!BV_MASKED\b)[A-Za-z0-9_-]{6,}/g, '/video/VID_MASKED')
  .replace(/\/[^/]+\/status\/\d+/g, '/HANDLE_MASKED/status/NUM_MASKED')
  .replace(/\b\d{5,}\b/g, 'NUM_MASKED')
const isVisible = el => !!(el && el.getClientRects().length && !el.hidden && el.getAttribute('aria-hidden') !== 'true')
const hasVisibleProgressbar = scope => [...(scope || document).querySelectorAll('[role="progressbar"],tp-yt-paper-progress')].some(isVisible)
const collectCustomElements = scope => {
  const counts = new Map()
  const root = scope || document
  const list = root instanceof Element ? [root, ...root.querySelectorAll('*')] : [...root.querySelectorAll('*')]
  for (const el of list) {
    const tag = el.tagName || ''
    if (!tag.includes('-') || !isVisible(el)) continue
    const lower = tag.toLowerCase()
    counts.set(lower, (counts.get(lower) || 0) + 1)
  }
  return [...counts.entries()].sort((a, b) => b[1] - a[1]).slice(0, 15).map(([tag, count]) => ({ tag, count }))
}
const collectTableHeaders = scope => [...new Set(
  [...(scope || document).querySelectorAll('th,[role="columnheader"],ytcp-table-header h3,ytcp-table-header button,[class*="header-cell"]')]
    .filter(isVisible)
    .map(e => maskShape(e.innerText).replace(/\s+/g, ' ').slice(0, 24))
    .filter(Boolean)
)].slice(0, 12)
const maskTestID = s => String(s || '')
  .replace(/UserAvatar-Container-[^,\s]+/g, 'UserAvatar-Container-MASKED')
  .replace(/\b\d{5,}\b/g, 'NUM_MASKED')

const inspectCards = d => {
  const selectors = [
    '.article-card', '.post-feed-item', '.note-card', 'article[data-testid="tweet"]',
    'ytcp-video-row', 'article[class*="card"]', '[class*="work-card"]', '[class*="archive-card"]',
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
    const dates = [
      ...[...c.querySelectorAll('time[datetime]')].map(t => ({
        cls: 'time[datetime]',
        shape: maskShape(t.getAttribute('datetime') || '')
      })),
      ...[...c.querySelectorAll('*')].filter(e => !e.children.length)
        .map(e => ({ cls: typeof e.className === 'string' ? e.className : '', text: maskText(e.innerText) }))
        .filter(x => /\d{4}[-年/]\d{1,2}[-月/]\d{1,2}/.test(x.text))
        .map(x => ({ cls: x.cls, shape: maskShape(x.text) }))
    ].slice(0, 3)
    const metrics = [...c.querySelectorAll('[class*="stat"],[class*="metric"],[class*="data-item"],[class*="count"],[data-testid="reply"],[data-testid="retweet"],[data-testid="unretweet"],[data-testid="like"],[data-testid="unlike"],[data-testid="bookmark"],[data-testid="removeBookmark"],a[href*="/analytics"]')].slice(0, 10).map(m => ({
      cls: typeof m.className === 'string' ? m.className : '',
      testid: maskTestID(m.getAttribute('data-testid') || ''),
      title: m.getAttribute('title') || '',
      aria_shape: maskShape(m.getAttribute('aria-label') || '').slice(0, 30),
      text_shape: maskShape(m.innerText).slice(0, 20)
    }))
    const actions = [...c.querySelectorAll('button,[role=button],[class*="btn"],[class*="more"],[class*="opr"],[class*="del"]')]
      .filter(e => e.getClientRects().length && !e.matches('[class*="title"],.name'))
      .slice(0, 10)
      .map(b => ({
        tag: b.tagName,
        cls: typeof b.className === 'string' ? b.className : '',
        testid: maskTestID(b.getAttribute('data-testid') || ''),
        label: maskText(b.innerText).slice(0, 16),
        aria: maskShape(b.getAttribute('aria-label') || '').slice(0, 30)
      }))
    return {
      tag: c.tagName,
      cls: typeof c.className === 'string' ? c.className : '',
      testid: maskTestID(c.getAttribute('data-testid') || ''),
      links,
      dates,
      metrics,
      actions
    }
  })
  return { matched_selector: matchedSel, card_count: cards.length, samples }
}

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
const runProbeJS = (phase, homeOrigin, homePath, cookieName) => {
  const text = document.body?.innerText || ''
  const hasLoginWidget = !!document.querySelector('[data-testid="loginButton"],a[href="/login"],a[href="/i/flow/login"]')
  const hasLoginText = hasLoginWidget || /扫码登录|扫码登陆|扫码使用|扫描二维码|微信扫码|手机号登录|密码登录|短信登录|登录即代表|Sign in to X|Log in to X/.test(text)
  const hasLoginPath = /(^|\/)(login|login\.html|website-login|i\/flow\/login)(\/|$)/i.test(location.pathname)
  const bouncedToRoot = !!(homePath && homePath !== '/' && location.pathname === '/')
  const hasVerify = /安全验证|请完成验证|接收短信验证码|Verify your identity|Are you a robot|Authenticate your account/i.test(text)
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
      pathname: maskHref(location.pathname),
      cross_origin: location.origin !== homeOrigin,
      has_login_text: hasLoginText,
      has_login_path: hasLoginPath || bouncedToRoot,
      has_verify: hasVerify,
      cookie_ok: cookieOK,
      logged_in: location.origin === homeOrigin && !hasLoginText && !hasLoginPath && !bouncedToRoot && !hasVerify && cookieOK,
      qr_widgets: qrWidgets
    }
  }

  if (phase === 'home') {
    const docs = sameOriginDocs()
    const badges = docs.flatMap(d => [...d.querySelectorAll('[class*="message"],[class*="notice"],[class*="bell"],[class*="notify"],[class*="unread"],[class*="badge"],[class*="dot"],[aria-label*="通知"],[aria-label*="Notification"],ytcp-inbox-trigger,[data-testid*="Notification"],[data-testid*="AccountSwitcher"],[data-testid*="Profile"]')]
      .filter(isVisible)
      .slice(0, 20)
      .map(e => ({
        tag: e.tagName,
        cls: typeof e.className === 'string' ? e.className : '',
        testid: e.getAttribute('data-testid') || '',
        aria: maskShape(e.getAttribute('aria-label') || '').slice(0, 40),
        has_num: /^\d+$/.test(maskText(e.innerText)),
        w: Math.round(e.getBoundingClientRect().width),
        h: Math.round(e.getBoundingClientRect().height)
      })))
    const navs = [...document.querySelectorAll('a[href*="/platform"],a[href*="/creator"],a[href*="manage"],a[href*="upload"],a[href*="post"],a[href*="/videos"],a[data-testid^="AppTabBar_"]')].slice(0, 20).map(a => {
      const testid = a.getAttribute('data-testid') || ''
      const rawHref = a.getAttribute('href') || ''
      const href = testid === 'AppTabBar_Profile_Link' ? '/HANDLE_MASKED' : maskHref(rawHref)
      return {
        href,
        cls: typeof a.className === 'string' ? a.className : '',
        testid,
        label: maskText(a.innerText).slice(0, 20)
      }
    })
    const feedCards = inspectCards(document)
    const customEls = collectCustomElements(document)
    const ytcfgData = window.ytcfg?.data_
    const globalFlags = {}
    if (ytcfgData && typeof ytcfgData === 'object') {
      if (typeof ytcfgData.LOGGED_IN === 'boolean') globalFlags.ytcfg_logged_in = ytcfgData.LOGGED_IN
      if (ytcfgData.CHANNEL_ID) globalFlags.has_ytcfg_channel_id = true
    }
    if (document.querySelector('#entity-name')) globalFlags.has_entity_name = true
    return {
      origin: location.origin,
      pathname: maskHref(location.pathname),
      iframes: inspectIframes(),
      badge_candidates: badges.slice(0, 20),
      nav_links: navs,
      feed_cards: feedCards.card_count > 0 ? feedCards : undefined,
      custom_elements: customEls.length > 0 ? customEls : undefined,
      global_flags: Object.keys(globalFlags).length > 0 ? globalFlags : undefined
    }
  }

  if (phase === 'list') {
    const docs = sameOriginDocs()
    const out = docs.map((d, idx) => {
      const cardInfo = inspectCards(d)
      const res = {
        doc_index: idx,
        pathname: maskHref(d.location?.pathname || ''),
        matched_selector: cardInfo.matched_selector,
        card_count: cardInfo.card_count,
        samples: cardInfo.samples
      }
      if (cardInfo.card_count === 0) {
        const scope = d.querySelector('[data-testid="primaryColumn"],ytcp-video-section-content,#video-list') || d.body
        if (scope) {
          const emptyByEl = [...scope.querySelectorAll('[data-testid="emptyState"],.bcc-empty,.no-content,.no-content-header,ytcp-uploads-empty-state,#upload-button-empty-state')].some(isVisible)
          const emptyByText = /没有可显示的内容|暂无作品|No content available|No matching videos/i.test(scope.innerText || '')
          const headers = collectTableHeaders(scope)
          const customEls = collectCustomElements(scope)
          res.empty_diagnostics = {
            has_empty_state: emptyByEl || emptyByText,
            has_progressbar: hasVisibleProgressbar(scope),
            cell_count: scope.querySelectorAll('[data-testid="cellInnerDiv"]').length,
            container_testids: [...new Set([...scope.querySelectorAll('[data-testid]')].map(e => maskTestID(e.getAttribute('data-testid') || '')).filter(Boolean))].slice(0, 20),
            table_headers: headers.length > 0 ? headers : undefined,
            custom_elements: customEls.length > 0 ? customEls : undefined
          }
        }
      }
      return res
    })
    return { origin: location.origin, pathname: maskHref(location.pathname), iframes: inspectIframes(), docs: out }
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
