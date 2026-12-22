(origin, path, elements = false, handle = '', receiptOnly = false) => {
  if (location.origin !== origin || location.pathname !== path) return null
  if (document.readyState !== 'complete') return null
  const visible = el => el.getClientRects().length && el.checkVisibility({visibilityProperty:true,opacityProperty:true})
  // The home check remains mandatory. A conflicting account visible here
  // invalidates even an empty list, including during read-only task review.
  if (handle) {
    const badges = document.querySelectorAll('[class*="unique_id-"],header,aside,[class*="user-info"]')
    for (const badge of badges) {
      for (const [, id] of (badge.innerText || '').matchAll(/抖音号\s*[:：]\s*([\w.-]+)/g)) {
        if (id !== handle) return elements ? null : [null]
      }
    }
  }
  const cards = 'article[class*="creator-work-card-"],[data-aweme-id]'
  const items = [...document.querySelectorAll(cards)]
  const rows = items.filter(visible)
  if (rows.some(row => row.parentElement.closest(cards))) return elements ? null : [null]
  if ([...document.querySelectorAll('[aria-busy=true],[role=progressbar]')].some(visible)) return null
  const emptyState = [document.body, ...document.querySelectorAll('div,p,span')].some(el =>
    !el.closest(cards) && visible(el) && /^暂无作品[。！!]?$/.test(el.innerText.trim()))
  if (items.length && emptyState) return elements ? null : [null]
  if (!rows.length && (!emptyState || [...document.querySelectorAll('div,p,span')].some(el =>
    visible(el) && /^(正在加载|加载中)[.。…]*$/.test(el.innerText.trim())))) return null
  if (elements) return rows
  return rows.map(row => {
    const title = row.querySelector('[class*="creator-work-card__title"]')
    const labels = [...row.querySelectorAll('*')].filter(e => !e.children.length && visible(e) && !title?.contains(e))
      .map(e => e.innerText?.trim() || '')
    const field = re => labels.find(t => re.test(t)) || ''
    const scopes = new Set(labels.filter(t => /^(仅自己可见|私密|好友可见|公开|公开可见)$/.test(t))
      .map(t => t === '私密' ? '仅自己可见' : t === '公开' ? '公开可见' : t))
    // An invalid row stops both receipt matching and read-only review. Missing
    // visibility alone is still valid for older public cards.
    if (scopes.size > 1) return null
    const post = {
      id: row.dataset.awemeId || '',
      title: title?.innerText.trim() || '',
      published: field(/^\d{4}年\d+月\d+日\s*\d+:\d+$/),
      visibility: [...scopes][0] || '',
      status: field(/处理中|正在处理|转码中|发表中|发布中|审核中|未通过|已下架|发布失败|草稿/)
    }
    if (!receiptOnly) {
      post.metrics = {}
      for (const item of row.querySelectorAll('[class*="metric-item-"]')) {
        const label = item.querySelector('[class*="metric-label-"]')?.innerText.trim()
        const value = item.querySelector('[class*="metric-value-"]')?.innerText.trim()
        if (label && value) post.metrics[label] = value
      }
    }
    return post
  })
}
