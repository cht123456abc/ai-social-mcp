(mode, owner, content, id) => {
  if (location.origin !== 'https://x.com') return ''
  const visible = el => el.getClientRects().length &&
    el.checkVisibility({visibilityProperty: true, opacityProperty: true}) &&
    !el.closest('[hidden],[inert],[aria-hidden="true"]')
  const all = (selector, root = document) => [...root.querySelectorAll(selector)].filter(visible)
  const one = (selector, root) => {
    const nodes = all(selector, root)
    return nodes.length === 1 ? nodes[0] : null
  }
  const by = name => '[data-testid="' + name + '"]'
  const account = () => {
    const menu = one('header ' + by('SideNav_AccountSwitcher_Button'))
    const profile = one('header a' + by('AppTabBar_Profile_Link'))
    if (!menu || !profile || profile.origin !== location.origin ||
        !/^\/[a-zA-Z0-9_]{1,15}$/.test(profile.pathname)) return ''
    const handles = menu.innerText.split('\n').map(s => s.trim()).filter(s => /^@[a-zA-Z0-9_]{1,15}$/.test(s))
    return handles.length === 1 && handles[0].slice(1).toLowerCase() === profile.pathname.slice(1).toLowerCase()
      ? handles[0] : ''
  }
  const home = () => location.href === 'https://x.com/home'
  if (mode === 'identify') return home() ? account() : ''
  if (!owner || account() !== owner) return false

  const path = '/' + owner.slice(1).toLowerCase()
  const status = link => {
    if (!link || link.origin !== location.origin) return ''
    const match = link.pathname.match(/^\/(\w+)\/status\/([1-9]\d{15,19})$/)
    return match && '/' + match[1].toLowerCase() === path ? match[2] : ''
  }
  const articles = () => all('article' + by('tweet'))
  const articleID = article => status(one('a:has(time)', article))
  const matches = article => {
    const name = one(by('User-Name'), article)
    const body = one(by('tweetText'), article)
    return name && all('a', name).some(a => a.origin === location.origin && a.pathname.toLowerCase() === path) &&
      body && body.innerText === content
  }
  if (mode === 'detail') {
    if (location.href.toLowerCase() !== location.origin + path + '/status/' + id) return false
    const posts = articles().filter(article => articleID(article) === id)
    return posts.length === 1 && !!matches(posts[0])
  }

  const primary = one('main ' + by('primaryColumn'))
  if (!primary) return false
  const textbox = '[contenteditable=true]' + by('tweetTextarea_0')
  const submitter = 'button' + by('tweetButtonInline')
  const box = one(textbox, primary), button = one(submitter, primary)
  const disabled = () => button.disabled || button.getAttribute('aria-disabled') === 'true'
  const extras = ['attachments', 'pollPreview', 'tweetTextarea_1', 'tweetPhoto', 'scheduledTweetIndicator']
  const valid = () => home() && account() === owner && primary.isConnected &&
    box && button && one(textbox, primary) === box && one(submitter, primary) === button &&
    !all('[role=dialog],' + by('toast')).length &&
    !all(extras.map(by).join(','), primary).some(el => !el.closest('article'))
  if (!valid() || box.innerText.trim() || !disabled()) return false
  let sent = 0, replaced = false, before
  const ready = () => valid() && !sent && box.innerText === content && !disabled()
  // X can echo an insert twice on first focus. Only replace that exact echo.
  const fill = expected => {
    if (sent || !valid()) return false
    box.focus()
    if (!valid() || document.activeElement !== box ||
        (expected ? box.innerText !== expected : box.innerText.trim() || !disabled())) return false
    const range = document.createRange()
    range.selectNodeContents(box)
    const selection = window.getSelection()
    selection.removeAllRanges()
    selection.addRange(range)
    return document.execCommand('insertText', false, content)
  }
  return {
    fill: () => fill(''),
    ready() {
      if (!replaced && box.innerText === content + content) {
        replaced = true
        fill(content + content)
        return false
      }
      return ready()
    },
    submit() {
      before = new Set(articles().map(articleID))
      if (!ready()) return false
      sent = Date.now()
      button.click()
      return true
    },
    receipt() {
      if (!sent || !home() || account() !== owner) return ''
      const ids = new Set()
      const toast = one(by('toast'))
      const linked = toast && status(one('a[href]', toast))
      if (linked && !before.has(linked)) ids.add(linked)
      for (const article of articles()) {
        const key = articleID(article)
        if (!key || before.has(key) || !matches(article)) continue
        const created = Date.parse(one('time', article)?.dateTime)
        if (created >= sent - 2000 && created <= Date.now() + 2000) ids.add(key)
      }
      return ids.size === 1 ? [...ids][0] : ''
    }
  }
}
