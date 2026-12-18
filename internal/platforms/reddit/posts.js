(origin, path, elements = false) => {
  const norm = s => String(s || '').replace(/\/+$/, '').toLowerCase()
  if (location.origin !== origin || norm(location.pathname) !== norm(path)) return null
  const main = document.querySelector('main#main-content, main, shreddit-feed')
  if (!main) return null
  const cards = [...main.querySelectorAll('shreddit-post')].filter(el => !el.hasAttribute('is-promoted'))
  if (!cards.length) {
    const busy = [...main.querySelectorAll('[role="progressbar"], [aria-busy="true"]')].some(
      e => e.getClientRects().length > 0 && !e.hidden && e.getAttribute('aria-hidden') !== 'true'
    )
    if (busy) return null
    const txt = main.innerText || ''
    const hasEmptyText = /You don.?t have any posts yet|hasn.?t posted yet|doesn.?t have any posts|No posts yet|haven.?t posted anything|暂无帖子|还没有帖子|没有可显示的内容/i.test(txt)
    const hasEmptyEl = !!main.querySelector('[data-testid="empty-state"], .empty-state')
    if (!hasEmptyText && !hasEmptyEl) return null
    return []
  }
  if (elements) return cards
  const seen = new Set()
  const out = []
  const cleanTitle = s => {
    const clean = String(s || '').replace(/\s+/g, ' ').trim()
    const chars = [...clean]
    return chars.length > 200 ? chars.slice(0, 200).join('') + '…' : clean
  }
  const isTrueAttr = (el, name) => {
    if (!el.hasAttribute(name)) return false
    const v = (el.getAttribute(name) || '').trim().toLowerCase()
    return v !== 'false' && v !== '0'
  }
  for (const card of cards) {
    let id = (card.getAttribute('id') || '').trim()
    if (!/^t3_[A-Za-z0-9]+$/i.test(id)) {
      const permalink = (card.getAttribute('permalink') || card.querySelector('a[href*="/comments/"]')?.getAttribute('href') || '').trim()
      const m = permalink.match(/\/comments\/([A-Za-z0-9]+)(?:\/|$)/i)
      id = m ? 't3_' + m[1] : ''
    }
    if (!id || seen.has(id)) continue
    seen.add(id)

    const rawTitle = card.getAttribute('post-title') ||
      card.querySelector('[slot="title"], a[id^="post-title-"], h1, h2, h3')?.innerText || ''
    const title = cleanTitle(rawTitle) || ('[Post ' + id + ']')

    const published = (
      card.querySelector('time')?.getAttribute('datetime') ||
      card.getAttribute('created-timestamp') ||
      ''
    ).trim()

    const visibility = isTrueAttr(card, 'is-hidden') ? '已隐藏' : '公开可见'

    const verdict = (card.getAttribute('moderation-verdict') || '').trim().toUpperCase()
    const itemState = (card.getAttribute('item-state') || '').trim().toUpperCase()
    let status = ''
    if (verdict === 'REMOVED' || itemState === 'REMOVED' || itemState === 'SPAM') status = '已移除'
    else if (isTrueAttr(card, 'is-locked')) status = '已锁定'
    else if (isTrueAttr(card, 'is-archived')) status = '已归档'

    const metrics = {}
    const score = (card.getAttribute('score') || '').trim()
    const comments = (card.getAttribute('comment-count') || '').trim()
    const awards = (card.getAttribute('award-count') || '').trim()
    const ratioRaw = (card.getAttribute('upvote-ratio') || '').trim()
    if (score !== '') metrics.score = score
    if (comments !== '') metrics.comments = comments
    if (ratioRaw !== '') {
      const ratio = Number(ratioRaw)
      if (!Number.isNaN(ratio) && ratio >= 0 && ratio <= 1) {
        metrics.upvote_ratio = Math.round(ratio * 100) + '%'
      }
    }
    if (awards !== '' && Number(awards) > 0) metrics.awards = awards

    out.push({ id, title, published, visibility, status, metrics })
  }
  return out
}
