(origin, path, elements = false, handle = '') => {
  if (location.origin !== origin || location.pathname !== path) return null
  // A parent empty state may be visible before the actual list frame loads.
  if (document.readyState !== 'complete') return null
  const docs = [document, ...Array.from(document.querySelectorAll('iframe'), f => f.contentDocument).filter(Boolean)]
  // Never accept a receipt from a different account or a second list.
  if (handle) {
    for (const d of docs) {
      for (const el of d.querySelectorAll('.finder-card.finder-info,.account-info,header')) {
        for (const [, id] of el.innerText.matchAll(/视频号\s*(?:ID|id|帐号|账号)\s*[:：]\s*([\w.@-]+)/g)) {
          if (id !== handle) return [null]
        }
      }
    }
  }
  const candidates = docs.filter(d => d.querySelector('.post-list,.post-feed-item') || /没有发表过视频|暂无视频|暂无作品/.test(d.body?.innerText))
  if (candidates.length > 1) return elements ? null : [null]
  const doc = candidates[0]
  if (!doc) return null
  const rows = [...doc.querySelectorAll('.post-feed-item')]
  if (!rows.length && !/没有发表过视频|暂无视频|暂无作品/.test(doc.body.innerText)) return null
  if (elements) return rows
  const statusRe = /处理中|正在处理|转码中|发表中|发布中|审核中|未通过|已下架|发表失败|草稿/
  return rows.map(row => {
    const statusText = [...row.querySelectorAll('.post-status,.post-time')].map(e => e.innerText || '').join('\n')
    const fallbackStatus = () => [...row.querySelectorAll('*')]
      .filter(e => !e.children.length && !e.closest('.post-title,.data-item,.opr'))
      .map(e => e.innerText?.trim() || '')
      .find(t => statusRe.test(t)) || ''
    return {
      metrics: Object.fromEntries([
        ['播放', '.weui-icon-outlined-eyes-on'], ['喜欢', '.weui-icon-outlined-like'],
        ['评论', '.weui-icon-outlined-comment'], ['分享', 'use[*|href="#icon-share"]'],
        ['点赞', 'use[*|href="#icon-thumb"]']
      ].map(([k, selector]) => [k, row.querySelector('.data-item ' + selector)?.closest('.data-item').querySelector('.count')?.innerText.trim()]).filter(([,v]) => v)),
      id: row.dataset.objectId || row.dataset.feedId || '',
      title: row.querySelector('.post-title')?.innerText.trim() || '',
      published: row.querySelector('.post-time .time-label,.time-label')?.innerText.trim() || '',
      visibility: row.querySelector('.post-visibility')?.innerText.trim() || '',
      status: statusText.match(statusRe)?.[0] || fallbackStatus().match(statusRe)?.[0] || ''
    }
  })
}
