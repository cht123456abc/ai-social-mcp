(origin, path, elements = false) => {
  if (location.origin !== origin || location.pathname !== path) return null
  const rows = [...document.querySelectorAll('article[class*="creator-work-card-"],[data-aweme-id]')]
  if (!rows.length && (!/没有更多作品|暂无作品/.test(document.body.innerText) || document.body.innerText.includes('设置权限'))) return null
  if (elements) return rows
  return rows.map(row => {
    const title = row.querySelector('[class*="creator-work-card__title"]')
    const labels = [...row.querySelectorAll('*')].filter(e => !e.children.length && e.offsetWidth && !title?.contains(e))
      .map(e => e.innerText?.trim() || '')
    const field = re => labels.find(t => re.test(t)) || ''
    const metrics = {}
    for (const item of row.querySelectorAll('[class*="metric-item-"]')) {
      const label = item.querySelector('[class*="metric-label-"]')?.innerText.trim()
      const value = item.querySelector('[class*="metric-value-"]')?.innerText.trim()
      if (label && value) metrics[label] = value
    }
    return {
      metrics,
      id: row.dataset.awemeId || '',
      title: title?.innerText.trim() || '',
      published: field(/^\d{4}年\d+月\d+日\s*\d+:\d+$/),
      visibility: field(/^(仅自己可见|私密|好友可见|公开|公开可见)$/),
      status: field(/处理中|正在处理|转码中|发表中|发布中|审核中|未通过|已下架|发布失败|草稿/)
    }
  })
}
