(origin, path, handle) => {
  if (location.href !== origin + path) return null
  if (document.readyState !== 'complete') return null
  const visible = el => el.getClientRects().length && el.checkVisibility({visibilityProperty:true,opacityProperty:true})
  // The home check remains mandatory. A conflicting account visible here
  // invalidates even an empty list, including during read-only task review.
  if (handle) {
    const badges = document.querySelectorAll('[class*="unique_id-"],header,aside,[class*="user-info"]')
    for (const badge of badges) {
      for (const [, id] of (badge.innerText || '').matchAll(/抖音号\s*[:：]\s*([\w.-]+)/g)) {
        if (id !== handle) return [null]
      }
    }
  }
  const cards = 'article[class*="creator-work-card-"],[data-aweme-id]'
  const items = [...document.querySelectorAll(cards)]
  const rows = items.filter(visible)
  if (rows.some(row => row.parentElement.closest(cards))) return [null]
  if ([...document.querySelectorAll('[aria-busy=true],[role=progressbar]')].some(visible)) return null
  const emptyState = [document.body, ...document.querySelectorAll('div,p,span')].some(el =>
    !el.closest(cards) && visible(el) && /^暂无作品[。！!]?$/.test(el.innerText.trim()))
  if (items.length && emptyState) return [null]
  if (!rows.length && (!emptyState || [...document.querySelectorAll('div,p,span')].some(el =>
    visible(el) && /^(正在加载|加载中)[.。…]*$/.test(el.innerText.trim())))) return null
  return rows.map(row => {
    const title = row.querySelector('[class*="creator-work-card__title"]')
    const labels = [...row.querySelectorAll('*')].filter(e => !e.children.length && visible(e) && !title?.contains(e))
      .map(e => e.innerText?.trim() || '')
    const field = re => labels.find(t => re.test(t)) || ''
    const scopes = new Set(labels.filter(t => /^(仅自己可见|私密|好友可见|公开|公开可见)$/.test(t))
      .map(t => t === '私密' ? '仅自己可见' : t === '公开' ? '公开可见' : t))
    // An invalid row stops both receipt matching and read-only review. Missing
    // visibility alone is still valid for older public cards.
    const covers = [...row.querySelectorAll('button[class*="creator-work-card__cover-"][data-private]')].filter(visible)
    const privateCover = covers.length === 1 && covers[0].dataset.private === 'true'
    const privateIcon = privateCover && [...covers[0].querySelectorAll('[aria-label="私密作品"]')].some(visible)
    if (scopes.size > 1 || covers.length > 1 ||
        (privateCover && scopes.size && !scopes.has('仅自己可见')) ||
        (covers[0]?.dataset.private === 'false' && scopes.has('仅自己可见'))) return null
    const clocks = privateIcon && title && visible(title) ?
      [...covers[0].querySelectorAll('*')].filter(e => !e.children.length && visible(e))
        .map(e => /^(?:(\d+):)?(\d+):([0-5]\d)$/.exec(e.innerText?.trim())).filter(Boolean) : []
    const clock = clocks.length === 1 && clocks[0]
    // Private cards can omit the platform ID. Require both the cover and the textual privacy label.
    const privateSeconds = clock && scopes.has('仅自己可见') ?
      Number(clock[1] || 0) * 3600 + Number(clock[2]) * 60 + Number(clock[3]) : 0
    return {
      privateSeconds,
      id: row.dataset.awemeId || '',
      title: title?.innerText.trim() || '',
      published: field(/^\d{4}年\d+月\d+日\s*\d+:\d+$/),
      visibility: [...scopes][0] || '',
      status: field(/处理中|正在处理|转码中|发表中|发布中|审核中|未通过|已下架|发布失败|草稿/)
    }

  })
}
