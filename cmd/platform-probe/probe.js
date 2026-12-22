origin => {
  if (location.origin !== origin) return { same_origin: false }

  const visible = el => el.getClientRects().length > 0 && !el.hidden &&
    el.getAttribute('aria-hidden') !== 'true' &&
    el.ownerDocument.defaultView.getComputedStyle(el).visibility === 'visible'
  const selector = el => {
    const parts = []
    for (let current = el; current.parentElement; current = current.parentElement) {
      let index = 1
      for (let prev = current.previousElementSibling; prev; prev = prev.previousElementSibling) index++
      parts.unshift(`:nth-child(${index})`)
    }
    return [':root', ...parts].join(' > ')
  }

  const kinds = [
    ['heading', 'h1,h2,h3,[role=heading]'],
    ['navigation', 'nav,[role=navigation]'],
    ['link', 'a[href]'],
    ['table', 'table,[role=table],[role=grid]'],
    ['row', 'tr,[role=row]'],
    ['column_header', 'th,[role=columnheader]'],
    ['list', 'ol,ul,[role=list]'],
    ['article', 'article,[role=article]'],
    ['status', '[role=status],[role=alert]'],
    ['progress', 'progress,[role=progressbar]'],
    ['text_input', 'textarea,[contenteditable=true],input[type=text],input:not([type])'],
    ['file_input', 'input[type=file]'],
    ['button', 'button,[role=button],input[type=submit]']
  ]
  const docs = [{ document, frames: [] }]
  let unread_frames = 0
  const summaries = []
  for (const { document: doc, frames } of docs) {
    const groups = []
    for (const [kind, query] of kinds) {
      const elements = [...doc.querySelectorAll(query)].filter(visible)
      if (elements.length) groups.push({
        kind,
        count: elements.length,
        selectors: elements.slice(0, 4).map(selector)
      })
    }
    summaries.push({ frames, groups })
    for (const frame of doc.querySelectorAll('iframe')) {
      if (!visible(frame)) continue
      const child = frame.contentDocument
      if (child?.defaultView.origin === origin && docs.length < 6) {
        docs.push({ document: child, frames: [...frames, selector(frame)] })
      } else {
        unread_frames++
      }
    }
  }

  // Compare a few known UI phrases locally. Return neither their source text
  // nor any DOM attributes, URLs, application data, or browser state.
  const login_prompt = docs.some(({ document: doc }) =>
    /扫码登录|密码登录|短信登录|sign in|log in/i.test(doc.body?.innerText || ''))
  const verification_prompt = docs.some(({ document: doc }) =>
    /安全验证|请完成验证|verify your identity|are you a robot/i.test(doc.body?.innerText || ''))
  return { same_origin: true, login_prompt, verification_prompt, unread_frames, documents: summaries }
}
