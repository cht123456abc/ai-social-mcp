const __aiSocialRuntime = (() => {
  const clean = s => String(s || '').replace(/\s+/g, ' ').trim()
  const lines = el => (el?.innerText || '').split('\n').map(s => s.trim()).filter(Boolean)
  const isDash = s => !s || /^[-—–]+$|^n\/a$/i.test(s)
  const isVisible = el => !!(el && el.getClientRects().length > 0 && !el.hidden && el.getAttribute('aria-hidden') !== 'true')
  const isTrueAttr = (el, name) => {
    if (!el || !el.hasAttribute(name)) return false
    const v = (el.getAttribute(name) || '').trim().toLowerCase()
    return v !== 'false' && v !== '0'
  }
  const getPath = (obj, path) => {
    let cur = obj
    for (const part of String(path || '').split('.')) {
      if (!part) continue
      if (cur == null || typeof cur !== 'object') return undefined
      cur = cur[part]
    }
    return cur
  }
  const matchAttr = (root, m) => {
    if (!m || !m.selector) return true
    const el = root.querySelector(m.selector)
    if (!el) return false
    return (el.getAttribute(m.attr) || '').trim().toLowerCase() === String(m.equals || '').toLowerCase()
  }
  const shorten = (s, maxLen) => {
    const c = clean(s)
    const lim = maxLen > 0 ? maxLen : 200
    const chars = [...c]
    return chars.length > lim ? chars.slice(0, lim).join('') + '…' : c
  }
  const pickEl = (root, selector, preferWith) => {
    if (!selector) return root instanceof Element ? root : null
    if (preferWith) {
      const preferred = [...root.querySelectorAll(selector)].find(el => el.querySelector(preferWith))
      if (preferred) return preferred
    }
    return root.querySelector(selector)
  }
  const applyPostProcess = (val, src) => {
    let s = String(val == null ? '' : val).trim()
    if (src.ignore_dash && isDash(s)) return ''
    if (src.strip_prefix) {
      const re = new RegExp('^' + src.strip_prefix.replace(/[.*+?^${}()|[\]\\]/g, '\\$&'), 'i')
      s = s.replace(re, '')
    }
    if (src.regex) {
      const m = s.match(new RegExp(src.regex, 'i'))
      if (!m) return ''
      s = (m[1] !== undefined ? m[1] : m[0]) || ''
    }
    if (src.add_prefix && s) s = src.add_prefix + s
    if (src.validate_regex && s && !new RegExp(src.validate_regex, 'i').test(s)) return ''
    return s.trim()
  }
  const readSource = async (root, src, origin, prodOrigin, apiCache) => {
    if (src.require_attr && !matchAttr(document, src.require_attr)) return { value: '' }
    switch (src.type) {
      case 'url_regex':
        return { value: applyPostProcess(location.pathname, src) }
      case 'window_path': {
        const raw = getPath(window, src.path)
        return { value: applyPostProcess(raw == null ? '' : String(raw), src) }
      }
      case 'attr': {
        const el = pickEl(root, src.selector, src.prefer_with)
        if (!el) return { value: '' }
        return { value: applyPostProcess(el.getAttribute(src.attr) || '', src) }
      }
      case 'href_regex': {
        const el = pickEl(root, src.selector, src.prefer_with)
        if (!el) return { value: '' }
        return { value: applyPostProcess(el.getAttribute('href') || '', src) }
      }
      case 'text': {
        const el = pickEl(root, src.selector, src.prefer_with)
        if (!el) return { value: '' }
        if (src.first_line) return { value: applyPostProcess(lines(el)[0] || '', src) }
        return { value: applyPostProcess(el.innerText || el.textContent || '', src) }
      }
      case 'text_regex': {
        const el = pickEl(root, src.selector, src.prefer_with)
        if (!el) return { value: '' }
        return { value: applyPostProcess(el.innerText || el.textContent || '', src) }
      }
      case 'text_line_regex': {
        const el = pickEl(root, src.selector, src.prefer_with)
        if (!el) return { value: '' }
        const re = new RegExp(src.regex, 'i')
        for (const ln of lines(el)) {
          const m = ln.match(re)
          if (m) return { value: (m[1] !== undefined ? m[1] : m[0]).trim() }
        }
        return { value: '' }
      }
      case 'text_line_not_prefix': {
        const el = pickEl(root, src.selector, src.prefer_with)
        if (!el) return { value: '' }
        const pref = src.skip_prefix || ''
        const found = lines(el).find(ln => !pref || !ln.startsWith(pref)) || ''
        return { value: found.trim() }
      }
      case 'json_api': {
        const apiBase = (src.prod_api_origin && origin === prodOrigin) ? src.prod_api_origin : origin
        const url = apiBase + src.api_url
        let body = apiCache.get(url)
        if (body === undefined) {
          try {
            const res = await fetch(url, { credentials: 'include' })
            if (!res.ok) {
              apiCache.set(url, null)
              return { value: '' }
            }
            body = await res.json()
            apiCache.set(url, body)
          } catch {
            apiCache.set(url, null)
            return { value: '' }
          }
        }
        if (!body) return { value: '' }
        if (src.logged_out_code != null && body.code === src.logged_out_code) {
          return { state: 'login', value: '' }
        }
        if (src.logged_in_path) {
          const flag = getPath(body, src.logged_in_path)
          if (flag === false) return { state: 'login', value: '' }
          if (flag !== true) return { value: '' }
        }
        const raw = getPath(body, src.path)
        return { value: applyPostProcess(raw == null ? '' : String(raw), src) }
      }
    }
    return { value: '' }
  }

  const evalIdentity = async (spec, origin, loginOrigin) => {
    if (location.origin !== origin && location.origin !== loginOrigin) return null
    const idSpec = spec.identity || {}
    const p = location.pathname
    const text = document.body?.innerText || ''

    // 1. Verification checks (highest priority)
    const verifyByPath = (idSpec.verify_paths || []).some(pat => new RegExp(pat, 'i').test(p))
    let verifyByIframe = false
    if (idSpec.verify_iframe_selector) {
      const frames = [...document.querySelectorAll(idSpec.verify_iframe_selector)]
      if (idSpec.verify_iframe_min_height > 0) {
        verifyByIframe = frames.some(f => {
          const r = f.getBoundingClientRect()
          return r.width > 0 && r.height > idSpec.verify_iframe_min_height
        })
      } else {
        verifyByIframe = frames.length > 0
      }
    }
    if (verifyByPath || verifyByIframe) return { state: 'verify' }

    const checkLogin = () => {
      if (idSpec.cross_origin_is_login && origin !== loginOrigin && location.origin === loginOrigin) return true
      if ((idSpec.login_paths || []).some(pat => new RegExp(pat, 'i').test(p))) return true
      if ((idSpec.login_selectors || []).some(sel => !!document.querySelector(sel))) return true
      if (idSpec.login_attr && matchAttr(document, idSpec.login_attr)) return true
      if (idSpec.login_text_regex && new RegExp(idSpec.login_text_regex, 'i').test(text)) return true
      return false
    }

    const verifyByText = !!(idSpec.verify_text_regex && new RegExp(idSpec.verify_text_regex, 'i').test(text))
    if (idSpec.check_login_before_id) {
      if (verifyByText) return { state: 'verify' }
      if (checkLogin()) return { state: 'login' }
    }

    const isProd = origin === spec.origin
    const apiCache = new Map()
    let id = ''
    for (const src of (idSpec.id_sources || [])) {
      const res = await readSource(document, src, origin, spec.origin, apiCache)
      if (res.state === 'login') return { state: 'login' }
      if (res.value) { id = res.value; break }
    }

    const cookieOK = !idSpec.cookie_name || !isProd ||
      new RegExp('(?:^|;\\s*)' + idSpec.cookie_name.replace(/[.*+?^${}()|[\]\\]/g, '\\$&') + '=[^;]+').test(document.cookie || '')
    const hasShell = !idSpec.shell_selector || !!document.querySelector(idSpec.shell_selector)
    const loggedFlag = idSpec.logged_in_window_path ? getPath(window, idSpec.logged_in_window_path) === true : false

    if (id && cookieOK) {
      const shellSatisfied = (!idSpec.require_shell_on_prod || !isProd || hasShell) &&
        (!idSpec.require_shell_or_flag || !isProd || hasShell || loggedFlag)
      if (!shellSatisfied) return null

      let nickname = ''
      for (const src of (idSpec.nickname_sources || [])) {
        const res = await readSource(document, src, origin, spec.origin, apiCache)
        if (res.value) { nickname = res.value; break }
      }
      if (!nickname && idSpec.nickname_prefix) nickname = idSpec.nickname_prefix + id
      if (idSpec.nickname_wait_selector && document.querySelector(idSpec.nickname_wait_selector) && !nickname) {
        return null
      }
      return { state: 'ok', id, nickname }
    }

    if (verifyByText) return { state: 'verify' }
    if (!idSpec.check_login_before_id && checkLogin()) return { state: 'login' }
    return null
  }

  const evalNotice = (spec, origin) => {
    if (location.origin !== origin) return null
    const n = spec.notice
    if (!n) return null
    const container = n.container_selector ? document.querySelector(n.container_selector) : null
    const badge = n.badge_selector
      ? (document.querySelector(n.badge_selector) || container?.querySelector(n.badge_selector) || container?.parentElement?.querySelector(n.badge_selector))
      : null
    if (!container && !(n.allow_badge_only && badge)) return null

    const shadowTarget = badge || (n.check_shadow ? container : null)
    if (shadowTarget) {
      if (badge && n.require_badge_visible) {
        return !!(badge.offsetWidth > 0 && (badge.innerText || '').trim() !== '0')
      }
      if (n.check_shadow) {
        if (typeof shadowTarget.count === 'number' && !Number.isNaN(shadowTarget.count)) return shadowTarget.count > 0
        const shadowText = (shadowTarget.shadowRoot?.textContent || '').trim()
        if (/^[1-9]\d*\+?$/.test(shadowText)) return true
        if (shadowText === '0') return false
        const lightText = (shadowTarget.innerText || shadowTarget.textContent || '').trim()
        if (/^[1-9]\d*\+?$/.test(lightText)) return true
        if (lightText === '0') return false
        const init = shadowTarget.getAttribute('initial-count')
        if (init != null && init !== '') return Number(init) > 0
      }
    }

    if (n.check_aria && container) {
      const btn = container.querySelector('ytcp-icon-button, button, [role="button"]') || container
      const aria = (btn.getAttribute('aria-label') || container.getAttribute('aria-label') || '').trim()
      if (/\b[1-9]\d*\b/.test(aria) || (/(?:unread|未读)/i.test(aria) && !/(?:^|\D)0(?:\D|$)/.test(aria))) {
        return true
      }
    }

    if (n.check_visible_children && container) {
      const btn = container.querySelector('ytcp-icon-button, button, [role="button"]') || container
      const maxW = n.max_badge_width > 0 ? n.max_badge_width : 48
      const kids = [...container.querySelectorAll(n.child_selector || '*')].filter(e => e !== container && e !== btn && isVisible(e))
      const hit = kids.some(e => {
        const a = (e.getAttribute('aria-label') || '').trim()
        if (/(?:unread|未读)/i.test(a) && !/^0\b/.test(a)) return true
        const t = (e.innerText || '').trim()
        if (/^[1-9]\d*\+?$/.test(t) && e.getBoundingClientRect().width < maxW) return true
        const cls = typeof e.className === 'string' ? e.className : ''
        const tag = e.tagName || ''
        if (/badge|unread|dot|count|indicator/i.test(cls + ' ' + tag) && !/^0$/.test(t)) return true
        return false
      })
      if (hit) return true
    }

    return false
  }

  const evalPosts = async (spec, origin, path, elements = false) => {
    const p = spec.posts || {}
    const norm = s => String(s || '').replace(/\/+$/, '').toLowerCase()
    const cur = norm(location.pathname)
    const want = norm(path)
    const pathOK = p.path_match === 'prefix'
      ? (cur === want || cur.startsWith(want + '/'))
      : (cur === want)
    if (location.origin !== origin || !pathOK) return null

    if (p.api && !elements) {
      const apiBase = (p.api.prod_api_origin && origin === spec.origin) ? p.api.prod_api_origin : origin
      try {
        const res = await fetch(apiBase + p.api.api_url, { credentials: 'include' })
        if (!res.ok) return null
        const body = await res.json()
        const rawItems = getPath(body, p.api.items_path)
        if (!Array.isArray(rawItems)) return null
        const dedupe = p.dedupe !== false
        const seen = new Set()
        const out = []
        for (const it of rawItems) {
          if (!it || typeof it !== 'object') continue
          const idVal = getPath(it, p.api.id_path)
          const id = idVal == null ? '' : String(idVal).trim()
          if (!id) continue
          if (dedupe && seen.has(id)) continue
          seen.add(id)
          const rawTitle = getPath(it, p.api.title_path)
          let title = shorten(rawTitle == null ? '' : String(rawTitle), p.title_max_len)
          if (!title && p.title_fallback_prefix) title = p.title_fallback_prefix + id + ']'
          const pubVal = p.api.published_path ? getPath(it, p.api.published_path) : ''
          const visVal = p.api.visibility_path ? getPath(it, p.api.visibility_path) : ''
          const stVal = p.api.status_path ? getPath(it, p.api.status_path) : ''
          const metrics = {}
          for (const [k, mp] of Object.entries(p.api.metric_paths || {})) {
            const mv = getPath(it, mp)
            if (mv != null && String(mv).trim() !== '') metrics[k] = String(mv).trim()
          }
          out.push({
            id,
            title,
            published: pubVal == null ? '' : String(pubVal).trim(),
            visibility: visVal == null ? '' : String(visVal).trim(),
            status: stVal == null ? '' : String(stVal).trim(),
            metrics
          })
        }
        return out
      } catch {
        return null
      }
    }

    const scope = p.container_selector ? document.querySelector(p.container_selector) : document
    if (!scope) return null

    let cards = [...scope.querySelectorAll(p.item_selector)]
    if (p.exclude_attr) {
      cards = cards.filter(el => !el.hasAttribute(p.exclude_attr))
    }

    if (!cards.length) {
      const busySel = p.busy_selector || '[role="progressbar"], [aria-busy="true"], tp-yt-paper-progress'
      if ([...scope.querySelectorAll(busySel)].some(isVisible)) return null
      const scopeText = (scope instanceof Document ? document.body?.innerText : scope.innerText) || ''
      const emptyEl = !!(p.empty_selector && scope.querySelector(p.empty_selector))
      const reqOK = !p.empty_require_selector || !!scope.querySelector(p.empty_require_selector)
      const emptyText = !!(p.empty_text_regex && reqOK && new RegExp(p.empty_text_regex, 'i').test(scopeText))
      if (!emptyEl && !emptyText) return null
      return []
    }
    if (elements) return cards

    const dedupe = p.dedupe !== false
    const seen = new Set()
    const out = []
    const apiCache = new Map()

    let containerVis = ''
    if (p.visibility?.container_flag_selector) {
      containerVis = scope.querySelector(p.visibility.container_flag_selector)
        ? (p.visibility.container_flag_true || '')
        : (p.visibility.container_flag_false || '')
    }

    const cleanMetricCount = (el, fallbackZero) => {
      if (!el) return ''
      const firstToken = (el.innerText || '').trim().split(/\s+/)[0] || ''
      if (firstToken && /^[\d,]+(?:\.\d+)?[KMB万亿]?$/i.test(firstToken)) return firstToken
      const aria = (el.getAttribute('aria-label') || '').trim()
      const mStart = aria.match(/^([\d,]+(?:\.\d+)?[KMB万亿]?)(?:\b|[^\d.])/i)
      if (mStart) return mStart[1]
      const mLabel = aria.match(/([\d,]+(?:\.\d+)?[KMB万亿]?)\s*(?:条评论|次分享|次转发|赞|喜欢|心情|浏览|reactions?|likes?|comments?|shares?|replies?|reposts?|views?)/i)
      if (mLabel) return mLabel[1]
      if (firstToken && !fallbackZero) return firstToken
      return fallbackZero ? '0' : ''
    }

    for (const card of cards) {
      let id = ''
      for (const src of (p.id || [])) {
        const res = await readSource(card, src, origin, spec.origin, apiCache)
        if (res.value) { id = res.value; break }
      }
      if (!id) continue
      if (dedupe && seen.has(id)) continue
      seen.add(id)

      let rawTitle = ''
      for (const src of (p.title || [])) {
        const res = await readSource(card, src, origin, spec.origin, apiCache)
        if (res.value) { rawTitle = res.value; break }
      }
      let title = shorten(rawTitle, p.title_max_len)
      if (!title) {
        for (const fb of (p.title_fallbacks || [])) {
          if (card.querySelector(fb.selector)) { title = fb.label; break }
        }
      }
      if (!title && p.title_fallback_prefix) {
        title = p.title_fallback_prefix + id + ']'
      }

      let published = ''
      for (const src of (p.published || [])) {
        const res = await readSource(card, src, origin, spec.origin, apiCache)
        if (res.value) { published = res.value; break }
      }

      let visibility = containerVis
      let status = ''
      if (p.visibility && !containerVis) {
        const v = p.visibility
        if (v.true_attr) {
          visibility = isTrueAttr(card, v.true_attr) ? (v.true_attr_label || '') : (v.false_attr_label || '')
        } else if (v.selector) {
          const el = card.querySelector(v.selector)
          const rawVis = el ? (v.first_line ? (lines(el)[0] || '') : clean(el.innerText || el.textContent || '')) : ''
          if (rawVis && v.route_to_status_regex && new RegExp(v.route_to_status_regex, 'i').test(rawVis)) {
            status = rawVis
          } else if (rawVis) {
            let mapped = ''
            for (const [pat, label] of Object.entries(v.normalize_map || {})) {
              if (new RegExp(pat, 'i').test(rawVis)) { mapped = label; break }
            }
            visibility = mapped || rawVis
          }
          if (!visibility && !status && v.exists_fallback_selector && card.querySelector(v.exists_fallback_selector)) {
            visibility = v.exists_fallback_label || ''
          }
        }
      }

      if (!status && p.status) {
        for (const rule of (p.status.attr_rules || [])) {
          if (rule.truthy && isTrueAttr(card, rule.attr)) {
            status = rule.label; break
          }
          if (rule.equals_any?.length) {
            const val = (card.getAttribute(rule.attr) || '').trim().toUpperCase()
            if (rule.equals_any.includes(val)) { status = rule.label; break }
          }
        }
        if (!status) {
          for (const rule of (p.status.selector_rules || [])) {
            let txt = ''
            if (rule.line_index === -1) {
              txt = [...card.querySelectorAll(rule.selector)].map(e => e.innerText || '').join('\n')
            } else {
              const el = card.querySelector(rule.selector)
              if (!el) continue
              if (rule.line_index > 0) {
                txt = lines(el)[rule.line_index - 1] || ''
              } else {
                txt = clean(el.innerText || '')
              }
            }
            if (!txt) continue
            const m = txt.match(new RegExp(rule.regex, 'i'))
            if (m) {
              status = rule.use_match ? m[0] : txt
              break
            }
          }
        }
      }

      const metrics = {}
      for (const m of (p.metrics || [])) {
        let val = ''
        const el = m.selector ? card.querySelector(m.selector) : card
        switch (m.mode || 'text') {
          case 'attr':
            val = (el?.getAttribute(m.attr) || '').trim()
            break
          case 'percent_ratio': {
            const raw = (el?.getAttribute(m.attr) || '').trim()
            if (raw !== '') {
              const num = Number(raw)
              if (!Number.isNaN(num) && num >= 0 && num <= 1) val = Math.round(num * 100) + '%'
            }
            break
          }
          case 'positive_int': {
            const raw = (el?.getAttribute(m.attr) || '').trim()
            if (raw !== '' && Number(raw) > 0) val = raw
            break
          }
          case 'first_line': {
            const first = el ? (lines(el)[0] || '') : ''
            val = (m.ignore_dash && isDash(first)) ? '' : first
            break
          }
          case 'first_token_or_aria':
            val = cleanMetricCount(el, m.fallback_zero)
            break
          default:
            val = clean(el?.innerText || '')
            if (m.ignore_dash && isDash(val)) val = ''
            break
        }
        if (val !== '') metrics[m.name] = val
      }
      if (p.metric_pairs) {
        const mp = p.metric_pairs
        for (const item of card.querySelectorAll(mp.item_selector)) {
          const label = (item.getAttribute(mp.label_attr) || '').trim()
          const value = (item.querySelector(mp.value_selector)?.innerText || '').trim()
          if (label && value) metrics[label] = value
        }
      }

      out.push({ id, title, published, visibility, status, metrics })
    }
    if (!out.length) {
      const busySel = p.busy_selector || '[role="progressbar"], [aria-busy="true"], tp-yt-paper-progress'
      if ([...scope.querySelectorAll(busySel)].some(isVisible)) return null
      const scopeText = (scope instanceof Document ? document.body?.innerText : scope.innerText) || ''
      const emptyEl = !!(p.empty_selector && scope.querySelector(p.empty_selector))
      const reqOK = !p.empty_require_selector || !!scope.querySelector(p.empty_require_selector)
      const emptyText = !!(p.empty_text_regex && reqOK && new RegExp(p.empty_text_regex, 'i').test(scopeText))
      if (!emptyEl && !emptyText) return null
    }
    return out
  }

  return { evalIdentity, evalNotice, evalPosts }
})();
