(origin, path, elements = false) => {
  if (location.origin !== origin || location.pathname.toLowerCase() !== path.toLowerCase()) return null
  const col = document.querySelector('[data-testid="primaryColumn"]')
  if (!col) return null
  const cards = [...col.querySelectorAll('article[data-testid="tweet"]')]
  if (!cards.length) {
    if (col.querySelector('[role="progressbar"]')) return null
    const ready = !!col.querySelector('[data-testid="emptyState"],[data-testid="UserCell"],section [data-testid="cellInnerDiv"]') ||
      (!!col.querySelector('[data-testid="UserName"]') && /(?:^|\n)0\s*(?:帖子|条帖子|posts?)(?:\n|$)/i.test(col.innerText || ''))
    if (!ready) return null
    return []
  }
  if (elements) return cards
  const isProtected = !!col.querySelector('[data-testid="UserName"] [data-testid="icon-lock"]')
  const visibility = isProtected ? '仅关注者可见' : '公开可见'
  const seen = new Set()
  const out = []
  const cleanCount = (el, fallbackZero) => {
    if (!el) return ''
    const firstToken = (el.innerText || '').trim().split(/\s+/)[0] || ''
    if (firstToken) return firstToken
    const aria = (el.getAttribute('aria-label') || '').trim()
    const m = aria.match(/^([\d,]+(?:\.\d+)?[KMB万亿]?)\b/i)
    if (m) return m[1]
    return fallbackZero ? '0' : ''
  }
  const shorten = s => {
    const clean = String(s || '').replace(/\s+/g, ' ').trim()
    const chars = [...clean]
    return chars.length > 120 ? chars.slice(0, 120).join('') + '…' : clean
  }
  for (const card of cards) {
    const timeLink = [...card.querySelectorAll('a[href*="/status/"]')].find(a => a.querySelector('time'))
    const link = timeLink || card.querySelector('a[href*="/status/"]')
    const href = link?.getAttribute('href') || ''
    const id = href.match(/\/status\/(\d+)/)?.[1] || ''
    if (!id || seen.has(id)) continue
    seen.add(id)
    const published = (timeLink?.querySelector('time') || card.querySelector('time'))?.getAttribute('datetime') || ''
    const text = (card.querySelector('[data-testid="tweetText"]')?.innerText || '').trim()
    let title = shorten(text)
    if (!title) {
      if (card.querySelector('[data-testid="videoPlayer"],video')) title = '[Video]'
      else if (card.querySelector('[data-testid="tweetPhoto"]')) title = '[Photo]'
      else title = '[Post ' + id + ']'
    }
    const metrics = {}
    const replies = cleanCount(card.querySelector('[data-testid="reply"]'), true)
    const reposts = cleanCount(card.querySelector('[data-testid="retweet"],[data-testid="unretweet"]'), true)
    const likes = cleanCount(card.querySelector('[data-testid="like"],[data-testid="unlike"]'), true)
    const views = cleanCount(card.querySelector('a[href*="/analytics"]'), false)
    const bookmarks = cleanCount(card.querySelector('[data-testid="bookmark"],[data-testid="removeBookmark"]'), false)
    if (replies) metrics.replies = replies
    if (reposts) metrics.reposts = reposts
    if (likes) metrics.likes = likes
    if (views) metrics.views = views
    if (bookmarks) metrics.bookmarks = bookmarks
    out.push({ id, title, published, visibility, status: '', metrics })
  }
  return out
}
