(origin, path, elements = false) => {
  if (location.origin !== origin || location.pathname !== path) return null
  const rows = [...document.querySelectorAll('.article-card')]
  const text = document.body?.innerText || ''
  if (!rows.length && !document.querySelector('.bcc-empty') && !/暂无稿件|还没有投稿|暂无视频|暂无作品|空空如也|暂无数据/.test(text)) return null
  if (elements) return rows
  const statusRe = /处理中|正在处理|转码中|审核中|发表中|发布中|未通过|已退回|已锁定|已下架|草稿/
  return rows.map(row => {
    const link = row.querySelector('.meta-title a.name, a.cover-wrp, a[href*="/video/BV"]')
    const href = link?.getAttribute('href') || ''
    const id = href.match(/(BV[0-9A-Za-z]+)/)?.[1] || ''
    const title = (row.querySelector('.meta-title a.name, .meta-title .name')?.innerText || '').trim()
    const published = (row.querySelector('.pubdate .date, .date')?.innerText || '').trim()
    const onlySelf = (row.querySelector('.article-only-self-tag, .only-self-tag')?.innerText || '').trim()
    const visibility = onlySelf === '仅自己可见'
      ? '仅自己可见'
      : (row.querySelector('.pubdate.is-success') ? '公开可见' : '')
    const statusText = [...row.querySelectorAll('.status-info, .article-video-reject-state, .pubdate')]
      .map(e => e.innerText || '').join('\n')
    const status = statusText.match(statusRe)?.[0] || ''
    const metrics = {}
    for (const item of row.querySelectorAll('.view-stat')) {
      const label = (item.getAttribute('title') || '').trim()
      const value = (item.querySelector('.icon-text')?.innerText || '').trim()
      if (label && value) metrics[label] = value
    }
    return { id, title, published, visibility, status, metrics }
  })
}
