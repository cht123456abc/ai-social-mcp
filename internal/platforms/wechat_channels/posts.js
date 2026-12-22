(origin, path, elements = false, handle = '', receiptOnly = false) => {
  if (location.origin !== origin || location.pathname !== path) return null
  const visible = el => el.getClientRects().length && el.checkVisibility({visibilityProperty:true,opacityProperty:true})
  // A parent empty state can appear before the management frame loads.
  if (document.readyState !== 'complete') return null
  const frames = [...document.querySelectorAll('iframe')]
  const docs = [document, ...frames.map(f => f.contentDocument).filter(d => d?.location.origin === origin)]
  const invalid = () => elements ? null : [null]
  if (handle) {
    for (const d of docs) {
      for (const el of d.querySelectorAll('.finder-card.finder-info,.account-info,header')) {
        for (const [, id] of (el.innerText || '').matchAll(/视频号\s*(?:ID|id|帐号|账号)\s*[:：]\s*([\w.@-]+)/g)) {
          if (id !== handle) return invalid()
        }
      }
    }
  }
  const visibleFrames = frames.filter(visible)
  if (visibleFrames.some(f => f.contentDocument?.location.origin === origin && f.contentDocument.readyState !== 'complete')) return null
  const empty = /^(没有发表过视频|暂无视频|暂无作品)[。！!]?$/
  const candidates = []
  for (const d of [document, ...visibleFrames.map(f => f.contentDocument).filter(f => f?.location.origin === origin)]) {
    const lists = [...d.querySelectorAll('.post-list')].filter(visible)
    const cards = [...d.querySelectorAll('.post-feed-item')]
    const items = cards.filter(visible)
    if (lists.length > 1 || lists.length === 1 && items.some(row => !lists[0].contains(row))) return invalid()
    const root = lists[0] || d.body
    if (!root) continue
    const emptyState = [root, ...root.querySelectorAll('div,p,span')].some(el =>
      !el.closest('.post-feed-item') && visible(el) && empty.test(el.innerText.trim()))
    if (cards.length && emptyState) return invalid()
    if (lists.length || items.length || emptyState) candidates.push({d, root, items, emptyState})
  }
  if (candidates.length > 1) return invalid()
  if (!candidates.length) return null
  const [{d, root, items:rows, emptyState}] = candidates
  if (root.closest('[aria-busy=true]') ||
      [...root.querySelectorAll('[aria-busy=true],[role=progressbar]')].some(visible)) return null
  if (!rows.length && (!emptyState || d === document && visibleFrames.length ||
      [...root.querySelectorAll('div,p,span')].some(el =>
        visible(el) && /^(正在加载|加载中)[.。…]*$/.test(el.innerText.trim())))) return null
  if (elements) return rows
  const statusRe = /处理中|正在处理|转码中|发表中|发布中|审核中|未通过|已下架|发表失败|草稿/
  return rows.map(row => {
    const statusText = [...row.querySelectorAll('.post-status,.post-time')].map(e => e.innerText || '').join('\n')
    const fallbackStatus = () => [...row.querySelectorAll('*')]
      .filter(e => !e.children.length && !e.closest('.post-title,.data-item,.opr'))
      .map(e => e.innerText?.trim() || '')
      .find(t => statusRe.test(t)) || ''
    const scopes = new Set([...row.querySelectorAll('.post-visibility')].filter(visible).map(e =>
      e.innerText.trim()).filter(Boolean).map(t => t === '公开' ? '公开可见' : t === '私密' ? '仅自己可见' : t))
    if (scopes.size > 1) return null
    return {
      metrics: receiptOnly ? undefined : Object.fromEntries([
        ['播放', '.weui-icon-outlined-eyes-on'], ['喜欢', '.weui-icon-outlined-like'],
        ['评论', '.weui-icon-outlined-comment'], ['分享', 'use[*|href="#icon-share"]'],
        ['点赞', 'use[*|href="#icon-thumb"]']
      ].map(([k, selector]) => [k, row.querySelector('.data-item ' + selector)?.closest('.data-item').querySelector('.count')?.innerText.trim()]).filter(([,v]) => v)),
      id: row.dataset.objectId || row.dataset.feedId || '',
      title: row.querySelector('.post-title')?.innerText.trim() || '',
      published: row.querySelector('.post-time .time-label,.time-label')?.innerText.trim() || '',
      visibility: [...scopes][0] || '',
      status: statusText.match(statusRe)?.[0] || fallbackStatus().match(statusRe)?.[0] || ''
    }
  })
}
