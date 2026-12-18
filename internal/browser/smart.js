const runSmartSnapshot = (limit) => {
  const maxItems = Math.max(1, Math.min(120, Number(limit) || 60))
  const clip = (s, n) => {
    const t = String(s || '').replace(/\s+/g, ' ').trim()
    return t.length > n ? t.slice(0, n) + '…' : t
  }
  const safeHref = (href) => {
    const raw = String(href || '').trim()
    if (!raw || raw.startsWith('javascript:')) return ''
    try {
      const u = new URL(raw, location.href)
      const p = u.origin === location.origin ? u.pathname + u.search : u.origin + u.pathname
      return clip(p, 120)
    } catch {
      return clip(raw, 120)
    }
  }

  const docs = [{ doc: document, frame: 0 }]
  const iframes = []
  const frameEls = [...document.querySelectorAll('iframe')]
  for (let i = 0; i < frameEls.length; i++) {
    const f = frameEls[i]
    const r = f.getBoundingClientRect()
    let sameOrigin = false
    try {
      if (f.contentDocument && f.contentDocument.documentElement) {
        sameOrigin = true
        docs.push({ doc: f.contentDocument, frame: docs.length })
      }
    } catch {}
    if (iframes.length < 10) {
      iframes.push({
        frame: sameOrigin ? docs.length - 1 : -1,
        same_origin: sameOrigin,
        src: safeHref(f.getAttribute('src') || ''),
        w: Math.round(r.width),
        h: Math.round(r.height),
      })
    }
  }

  for (const entry of docs) {
    for (const old of entry.doc.querySelectorAll('[data-ai-social-ref]')) {
      old.removeAttribute('data-ai-social-ref')
    }
  }

  const selector = [
    'a[href]', 'button', 'input', 'textarea', 'select',
    '[role="button"]', '[role="link"]', '[role="tab"]', '[role="menuitem"]',
    '[role="checkbox"]', '[role="switch"]', '[role="combobox"]', '[role="textbox"]',
    '[contenteditable="true"]', '[contenteditable=""]',
  ].join(',')

  const elements = []
  const seen = new Set()
  const isVisible = (el) => {
    const style = el.ownerDocument.defaultView?.getComputedStyle(el)
    if (!style || style.display === 'none' || style.visibility === 'hidden' || Number(style.opacity) === 0) {
      return false
    }
    const r = el.getBoundingClientRect()
    return r.width >= 2 && r.height >= 2
  }

  for (const entry of docs) {
    const nodes = entry.doc.querySelectorAll(selector)
    for (const el of nodes) {
      if (elements.length >= maxItems) break
      if (seen.has(el)) continue
      seen.add(el)

      const tag = el.tagName.toLowerCase()
      const inputType = tag === 'input' ? String(el.getAttribute('type') || 'text').toLowerCase() : ''
      const isFileInput = tag === 'input' && inputType === 'file'
      const visible = isVisible(el)
      if (!visible && !isFileInput) continue
      if (tag === 'input' && inputType === 'hidden') continue

      const ref = 'e' + (elements.length + 1)
      el.setAttribute('data-ai-social-ref', ref)

      const item = { ref, tag }
      if (entry.frame > 0) item.frame = entry.frame
      if (inputType) item.type = inputType
      const role = el.getAttribute('role')
      if (role) item.role = clip(role, 24)

      const label = clip(
        el.getAttribute('aria-label') ||
        el.getAttribute('title') ||
        el.innerText ||
        el.textContent ||
        '',
        80,
      )
      if (label) item.text = label

      const ph = clip(el.getAttribute('placeholder') || '', 60)
      if (ph) item.placeholder = ph
      const name = clip(el.getAttribute('name') || '', 40)
      if (name) item.name = name

      if (tag === 'a') {
        const href = safeHref(el.getAttribute('href'))
        if (href) item.href = href
      }
      if (tag === 'input' || tag === 'textarea' || tag === 'select') {
        if (inputType === 'password') {
          if (el.value) item.value = '***'
        } else if (inputType === 'checkbox' || inputType === 'radio') {
          item.checked = !!el.checked
        } else if (!isFileInput && el.value) {
          item.value = clip(el.value, 80)
        }
      }
      if (el.disabled || el.getAttribute('aria-disabled') === 'true') item.disabled = true
      if (isFileInput && !visible) item.hidden = true

      elements.push(item)
    }
    if (elements.length >= maxItems) break
  }

  let textParts = []
  let textBudget = 2400
  for (const entry of docs) {
    if (textBudget <= 0) break
    const raw = String(entry.doc.body?.innerText || '').replace(/[ \t]+/g, ' ').replace(/\n{3,}/g, '\n\n').trim()
    if (!raw) continue
    if (raw.length > textBudget) {
      textParts.push(raw.slice(0, textBudget) + '…')
      textBudget = 0
    } else {
      textParts.push(raw)
      textBudget -= raw.length
    }
  }

  const out = {
    url: location.href,
    title: clip(document.title || '', 120),
    text: textParts.join('\n---\n'),
    elements,
    element_count: elements.length,
  }
  if (iframes.length > 0) out.iframes = iframes
  return out
}
