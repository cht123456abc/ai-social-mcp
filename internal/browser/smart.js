const runSmartSnapshot = (limit, prefix, edit, inspect, record, records) => {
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
      const p = u.origin === location.origin ? u.pathname : u.origin + u.pathname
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

  // Include open shadow trees and same-origin frames, even on unregistered sites.
  for (const entry of docs) {
    for(const host of entry.doc.querySelectorAll('*')) {
      if(host.shadowRoot && docs.length < 60) docs.push({doc:host.shadowRoot,frame:entry.frame})
    }
  }
  const selector = [
    'label','[tabindex]','[onclick]','[role=option]','[role=radio]','[role=combobox]',
    'summary', 'a[href]', 'button', 'input', 'textarea', 'select',
    '[role="button"]', '[role="link"]', '[role="tab"]', '[role="menuitem"]',
    '[role="checkbox"]', '[role="switch"]', '[role="combobox"]', '[role="textbox"]',
    '[contenteditable="true"]', '[contenteditable=""]',
  ].join(',')

  // References live in a CDP object, never in the page DOM. Invalidate them
  // on navigation, replacement, role changes or a new snapshot.
  const controls = new Map()
  const url = location.href
  const belongs = el => {
    if (!record) return true
    for (let row=el.closest(records.selector); row; row=row.parentElement?.closest(records.selector)) {
      const id=records.identify(row)
      if (id && id!==record) return false
    }
    return true
  }
  const operations = el => {
    if (!belongs(el)) return []
    if (el.matches(':disabled,[aria-disabled=true],input[type=password],input[autocomplete=one-time-code],input[autocomplete^=cc-]') ||
        el.closest('[inert],[aria-hidden=true]')) return []
    if(el.matches('input[type=file]')) return edit && !el.webkitdirectory ? ['upload'] : []
    const ops = inspect ? ['scroll','hover'] : ['scroll']
    if(edit) {
      const link=el.closest('a[href]')
      if(link && (link.download || link.hasAttribute('download') || link.target && link.target!=='_self' ||
        !['http:','https:'].includes(link.protocol) || link.origin!==location.origin))return ops
      ops.push('click','hover')
      if(el.matches('select') && !el.multiple) ops.push('select')
      if(!el.readOnly && (el.matches('textarea') || el.isContentEditable ||
          (el.matches('input') && ['text','url','email','tel','number','search','date','time'].includes(el.type))))
        ops.push('type')
      ops.push('press')
      return ops
    }
    if (el.matches('a[href]') && !el.hasAttribute('download') && (!el.target || el.target==='_self') &&
        el.origin===location.origin && ['http:','https:'].includes(el.protocol)) ops.push('click')
    if (el.closest('form,a,[form],[contenteditable]')) return ops
    if (el.matches('summary,[role=tab],button[aria-expanded][aria-controls]')) ops.push('click')
    if (el.matches('input[type=search],input[role=searchbox]') && ['search','text'].includes(el.type) && !el.readOnly)
      ops.push('type','press')
    if (el.matches('select') && !el.multiple) ops.push('select')
    return ops
  }
  const fingerprint = el => [el.ownerDocument.URL, el.tagName, el.type, el.value,
    el.getAttribute('role'), el.getAttribute('aria-label'), el.getAttribute('aria-controls'),
    el.getAttribute('aria-expanded'), el.getAttribute('href'), el.getAttribute('accept'), el.checked, el.innerText,
    !el.matches(selector) ? el.parentElement?.parentElement?.innerText?.slice(0,180) : null].join('\n')
  const resolve = (ref,op) => {
    const bound = controls.get(ref)
    if (!bound || location.href !== url || !bound.ops.includes(op)) return false
    const {el,stamp} = bound
    if (!el.isConnected || (op!=='upload' && !isVisible(el)) || fingerprint(el)!==stamp || !operations(el).includes(op)) return false
    const win = el.ownerDocument.defaultView
    if (!win || (win!==window && win.frameElement?.contentDocument!==el.ownerDocument)) return false
    return el
  }
  const describe = (ref,op,final,text) => {
    const el=resolve(ref,op)
    if(!el)return ''
    if (!final && el.form && ((op==='click' && ['submit','image'].includes(el.type)) ||
        (op==='press' && text==='Enter'))) return ''
    const kind=el.isContentEditable?'editable':el.tagName.toLowerCase()
    const safe=['input','button','label','select','textarea','editable','a','summary'].includes(kind)?kind:'element'
    return safe
  }
  const act = (ref,op,text) => {
    const el=resolve(ref,op)
    if(!el)return false
    const win=el.ownerDocument.defaultView
    switch(op) {
      case 'scroll':
        if (text) return false
        el.scrollIntoView({block:'center'})
        break
      case 'click':
        if (text) return false
        win.HTMLElement.prototype.click.call(el)
        break
      case 'type':
        if (!edit && !text) return false
        if(el.isContentEditable){
          el.focus()
          if(resolve(ref,op)!==el)return false
          const range=el.ownerDocument.createRange()
          range.selectNodeContents(el)
          const selection=win.getSelection()
          selection.removeAllRanges()
          selection.addRange(range)
          if(!el.ownerDocument.execCommand('insertText',false,text))return false
          break
        }
        const proto=el.matches('textarea')?win.HTMLTextAreaElement.prototype:win.HTMLInputElement.prototype
        Object.getOwnPropertyDescriptor(proto,'value').set.call(el,text)
        el.dispatchEvent(new win.Event('input',{bubbles:true}))
        break
      case 'press':
        if (!['ArrowUp','ArrowDown','Escape'].includes(text) && !(edit && ['Enter','Tab','ArrowLeft','ArrowRight',' '].includes(text))) return false
        el.dispatchEvent(new win.KeyboardEvent('keydown',{key:text,bubbles:true,cancelable:true}))
        el.dispatchEvent(new win.KeyboardEvent('keyup',{key:text,bubbles:true}))
        break
      case 'select': {
        const matches=[...el.options].filter(o=>!o.matches(':disabled') && o.label===text)
        if(matches.length!==1) return false
        el.selectedIndex=matches[0].index
        el.dispatchEvent(new win.Event('change',{bubbles:true}))
        break
      }
      default: return false
    }
    controls.clear()
    return true
  }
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
    // Framework event handlers and CSS hover menus often have no ARIA role.
    // Keep semantic controls first and bound the extra scan to editable tabs.
    const nodes = [...entry.doc.querySelectorAll(selector)]
    if ((edit || inspect) && nodes.length < maxItems) {
      for (const el of entry.doc.querySelectorAll('div,span,li,i')) {
        if (nodes.length >= maxItems * 2) break
        if (el.closest(selector) || !isVisible(el) || !el.checkVisibility({opacityProperty:true,visibilityProperty:true})) continue
        const win=el.ownerDocument.defaultView
        if(win.getComputedStyle(el).cursor==='pointer' &&
            (!el.parentElement || win.getComputedStyle(el.parentElement).cursor!=='pointer')) nodes.push(el)
      }
    }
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

      const item = { tag }
      if((edit || inspect) && !el.matches(selector)) {
        const rect=el.getBoundingClientRect()
        item.xy=[Math.round(rect.x+rect.width/2),Math.round(rect.y+rect.height/2)]
      }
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
      if (el.disabled || el.getAttribute('aria-disabled') === 'true') item.disabled = true
      if (isFileInput && !visible) item.hidden = true

      if(edit && isFileInput) item.accept=clip(el.accept,100)
      if(edit && ['checkbox','radio'].includes(inputType)) item.checked=el.checked
      if(edit && (tag==='textarea' || tag==='select' || ['text','search'].includes(inputType))) item.value=clip(el.value,100)
      const ops = visible || isFileInput ? operations(el) : []
      if (ops.length) {
        item.ref = prefix + elements.length
        item.ops = ops
        if (ops.includes('select')) item.options = [...el.options].slice(0,20).map(o=>clip(o.label,40))
        controls.set(item.ref,{el,ops,stamp:fingerprint(el)})
      }
      elements.push(item)
    }
    if (elements.length >= maxItems) break
  }

  let textParts = []
  let textBudget = 2400
  for (const entry of docs) {
    if (textBudget <= 0) break
    const content = entry.doc.body?.innerText ?? [...entry.doc.children]
      .filter(isVisible).map(el=>el.innerText).join('\n')
    const raw = String(content).replace(/[ \t]+/g, ' ').replace(/\n{3,}/g, '\n\n').trim()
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
    url: location.origin + location.pathname,
    title: clip(document.title || '', 120),
    text: textParts.join('\n---\n'),
    elements,
    element_count: elements.length,
  }
  if (iframes.length > 0) out.iframes = iframes
  return {out,act,resolve,describe}
}
