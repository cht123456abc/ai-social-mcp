// Installed before the creator application's own event handlers. Bound to this
// document only. A navigation drops all upload references and the armed button.
(() => {
  const editorURL = 'https://creator.xiaohongshu.com/publish/publish?source=official'
  const onEditor = () => location.href === editorURL || location.href === editorURL + '&from=tab_switch'
  if (window !== top || !onEditor()) return

  const all = (selector, root = document) => [...root.querySelectorAll(selector)]
  const visible = el => el.isConnected && el.getClientRects().length &&
    !el.closest('[hidden],[inert],[aria-hidden=true]') &&
    el.checkVisibility({ visibilityProperty: true, opacityProperty: true })
  const shown = selector => all(selector).filter(visible)
  const one = list => list.length === 1 ? list[0] : null
  const label = el => el?.innerText.trim()
  const enabled = el => el && !el.matches(':disabled,.disabled,[disabled],[aria-disabled=true],[submit-disabled=true],[is-publish=false]')
  const previews = () => all('.img-preview-area .pr')
  // Clicking a component host can fire capture listeners without reaching
  // the inner button. Bind the one actionable node, including closed shadow DOM.
  let componentRoot
  const buttons = () => {
    const targets = shown('.publish-page-publish-btn button.bg-red').filter(b => !b.closest('xhs-publish-btn'))
    for (const host of shown('xhs-publish-btn')) {
      if (!enabled(host)) return []
      // Before arming, only check the component's readiness. At arm time
      // Rod supplies the actual root, including for closed components.
      if (!componentRoot) targets.push(host)
      else {
        if (componentRoot !== host && componentRoot.host !== host) return []
        targets.push(...all('button', componentRoot).filter(b => visible(b) && label(b) === '发布'))
      }
    }
    return targets
  }
  const title = () => one(shown('div.d-input input'))
  const editor = () => one(shown('div[role=textbox][contenteditable=true],div.tiptap[contenteditable=true],div.ql-editor'))
  const scope = () => one(shown('div.permission-card-wrapper div.d-select-content'))

  let expected, pending, lastFile, firing, delivered
  const uploaded = []
  const album = []
  const previewImage = row => one(all('img', row))
  const imageSource = row => {
    const img = previewImage(row)
    return img?.getAttribute('src') && !row.querySelector('picture source')
      ? JSON.stringify([img.src, img.srcset, img.sizes]) : null
  }
  // Each SetFiles replaces the preceding FileList. Pin its new preview before
  // accepting the next file, then recheck the ordered nodes and their content.
  function sameAlbum(editorImage = false) {
    const rows = previews()
    if (expected.video) return rows.length === 0
    if (rows.length !== uploaded.length || !album.every((item, i) =>
      item.node === rows[i] && (editorImage
        ? item.source && item.source === imageSource(rows[i])
        : item.content === rows[i].outerHTML))) return false
    if (rows.length === album.length) return true
    if (rows.length !== album.length + 1) return false
    const node = rows.at(-1)
    const source = imageSource(node)
    if (editorImage ? !source :
        !node.querySelector('img[src]:not([src=""])') && node.textContent.trim() !== lastFile.name) return false
    album.push({node, content:node.outerHTML, source})
    return true
  }
  // A carousel can render multiple copies of the tabs. Only the element
  // actually hit at its centre is a selectable target.
  const selectable = el => {
    const r = el.getBoundingClientRect()
    return el.contains(document.elementFromPoint(r.left + r.width/2, r.top + r.height/2))
  }
  function owner() {
    const info = window.__INITIAL_STATE__?.user?.userInfo
    const me = info?.value ?? info?._value ?? info
    const users = shown('.user-info')
    // Video previews include a second, non-account user label.
    const badge = one(expected.video && uploaded.length && !uploaded[0].isConnected
      ? users.filter(el => el.querySelector('.user_avatar')) : users)
    return onEditor() && !document.querySelector('.login-container,.captcha-container') &&
      (!me || (!me.guest && (me.userId || me.user_id) === expected.account &&
        (!me.user_id || me.user_id === expected.account))) &&
      !!badge && label(badge) === expected.badge.Name &&
      one(all('img.user_avatar,.user_avatar img',badge))?.currentSrc === expected.badge.Avatar
  }
  let smartTab
  function alternateTab() {
    if (shown('.creator-tab').length || !owner() || uploaded.length || pending) return null
    const tabs = shown('[role=tab]').filter(selectable)
    const target = one(tabs.filter(el => label(el) === expected.tab))
    return enabled(target) && !target.closest('form,a,[contenteditable]') &&
      !target.querySelector('button,a,input') ? target : null
  }
  function selected() {
    if (smartTab) return owner() && !shown('.creator-tab').length &&
      one(shown('[role=tab][aria-selected=true]').filter(selectable)) === smartTab && label(smartTab) === expected.tab
    const active = one(shown('.creator-tab.active,.creator-tab[aria-selected=true]').filter(selectable))
    return owner() && label(active) === expected.tab
  }
  function uploadTarget() {
    const input = one(all('input[type=file]'))
    if (!selected() || !enabled(input) || !input.closest('div.upload-content') ||
        !visible(input.closest('div.upload-content')) || !sameAlbum()) return null
    const accepts = input.accept.toLowerCase().split(',').map(s => s.trim())
    const type = expected.video ? /^(video\/|\.(mp4|mov)$)/ : /^(image\/|\.(png|jpe?g|webp)$)/
    return accepts.some(ext => type.test(ext)) ? input : null
  }
  function stop(event) {
    event.preventDefault()
    event.stopImmediatePropagation()
  }
  // SetFiles targets a specific node. Check again at delivery, before the SPA
  // can read bytes if the account, tab, input, or document changed meanwhile.
  for (const type of ['input', 'change']) window.addEventListener(type, event => {
    const input = event.target
    if (!input.matches?.('input[type=file]')) return
    let valid = false
    try {
      const file = one(input.files)
      valid = pending?.input === input && uploadTarget() === input &&
        file?.name === pending.name && file.size === pending.size
      if (valid && type === 'change') {
        lastFile = file
        uploaded.push(input)
        pending = null
      }
    } finally {
      if (!valid) {
        stop(event)
        input.value = ''
      }
    }
  }, true)
  // The video editor replaces the upload panel. Only trust preview URLs
  // created from the exact File observed during the authorized change.
  const previewURLs = new Set()
  const createURL = URL.createObjectURL.bind(URL)
  URL.createObjectURL = blob => {
    const url = createURL(blob)
    if (expected?.video && blob === lastFile) previewURLs.add(url)
    return url
  }
  function mediaReady() {
    if (pending || uploaded.length !== expected.count ||
        document.querySelector('.upload-error,.upload-failed,.uploading,[aria-busy=true]')) return false
    const source = uploaded.at(-1)
    const inputs = all('input[type=file]')
    if (!source || one(source.files) !== lastFile) return false
    if (selected() && one(inputs) === source) return sameAlbum()
    if (expected.video) {
      const preview = one(all('video.exact-video'))
      const replace = one(inputs)
      return expected.count === 1 && !source.isConnected && owner() &&
        !document.querySelector('.creator-tab,div.upload-content') &&
        !!replace?.matches('.cover-container input.upload-input') && !replace.files.length &&
        !!preview && previewURLs.has(preview.currentSrc) && preview.src === preview.currentSrc && sameAlbum()
    }
    // After the first image upload the creator UI can replace the whole
    // uploader with the editor. Keep the authorized File and exact preview
    // bound to this document and reject files on any replacement input.
    return !expected.video && expected.count === 1 && owner() && !source.isConnected &&
      !document.querySelector('.creator-tab,div.upload-content') &&
      !!title() && !!editor() && !!scope() && !!one(buttons()) &&
      inputs.every(input => !input.files.length) && sameAlbum(true)
  }
  function bodyMatches(el) {
    const body = el.innerText.replaceAll('\r\n', '\n')
    if (!expected.tags.length) return body === expected.body ||
      (expected.video && expected.body === '' && body === '\n' && !el.textContent)
    if (!body.startsWith(expected.body + '\n\n')) return false
    const tags = body.slice(expected.body.length + 2).trim().split(/\s+/)
    if (tags.length !== expected.tags.length || tags.some((v, i) => v !== '#' + expected.tags[i])) return false
    return all('a[data-topic]', el).every(node => {
      const name = JSON.parse(node.dataset.topic).name
      return expected.tags.includes(name) && label(node) === '#' + name
    })
  }
  function declarationsMatch() {
    const cards = shown('div.custom-switch-card').filter(el => label(el).includes('原创声明'))
    if (expected.original || cards.length) {
      if (cards.length !== 1 || one(all('.d-switch input[type=checkbox]', cards[0]))?.checked !== expected.original) return false
    }
    const ai = shown('div.d-select-wrapper').filter(el => el.matches('.declaration-wrapper,[lass~="declaration-wrapper"]') ||
      ['添加内容类型声明','虚构演绎，仅供娱乐','笔记含AI合成内容','内容包含营销广告','内容来源声明'].includes(label(el)))
    if (!ai.length) return !expected.ai
    return label(one(ai)) === (expected.ai ? '笔记含AI合成内容' : '添加内容类型声明')
  }
  function matches(target) {
    return mediaReady() && target === one(buttons()) && enabled(target) &&
      target.matches('button') && label(target) === '发布' &&
      title()?.value === expected.title && editor() && bodyMatches(editor()) &&
      label(scope()) === expected.visibility && declarationsMatch() &&
      !document.querySelector('.publish-success,.length-error,.max_suffix')
  }
  // Refuse implicit submit, unrelated clicks, and re-entry by the page. Use
  // the exact node captured before the Go submission boundary, never a point.
  for (const type of ['pointerdown','mousedown','pointerup','mouseup','click','submit']) {
    window.addEventListener(type, event => {
      if (type !== 'submit' && !event.composedPath().some(el => el.matches?.('xhs-publish-btn,.publish-page-publish-btn'))) return
      let allow = false
      try {
        const origin = componentRoot?.mode === 'closed' ? componentRoot.host : firing
        allow = type === 'click' && firing && !delivered && event.composedPath()[0] === origin && matches(firing)
        if (allow) delivered = event
      } finally {
        if (!allow) stop(event)
      }
    }, true)
  }
  function commit(target) {
    if (!matches(target)) return false
    firing = target
    // Capture changes made by document-level listeners before target handlers.
    let passed = false
    const confirm = event => {
      try {
        passed = event === delivered && matches(target)
      } finally {
        if (!passed) stop(event)
      }
    }
    target.addEventListener('click', confirm, true)
    try {
      HTMLElement.prototype.click.call(target)
    } finally {
      target.removeEventListener('click', confirm, true)
      firing = delivered = null
    }
    return passed
  }
  Object.defineProperty(window, '__socialPublish', {value: (stage, data) => {
    switch (stage) {
      case 'start': {
        if (expected) return false
        expected = data
        const tab = one(shown('.creator-tab').filter(selectable).filter(el => label(el) === expected.tab))
        if (!owner() || !enabled(tab)) return false
        tab.click()
        return true
      }
      case 'alternative': {
        const tab = alternateTab()
        if (!tab) return false
        smartTab = tab
        return true
      }
      case 'upload': {
        if (!smartTab || smartTab !== alternateTab()) return false
        HTMLElement.prototype.click.call(smartTab)
        return true
      }
      case 'input': {
        const input = uploadTarget()
        if (!input || pending || (uploaded.length === 0 && input.files.length)) return null
        pending = {input, name:data.name, size:data.size}
        return input
      }
      case 'edit': return mediaReady() && title()?.value === '' && editor()?.innerText.trim() === ''
      case 'ready': return enabled(one(buttons())) === true
      case 'arm': {
        componentRoot = data
        const target = one(buttons())
        return target && matches(target) ? () => commit(target) : null
      }
    }
  }})
})()
