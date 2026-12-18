(origin, path, elements = false) => {
  const cur = location.pathname.replace(/\/+$/, '').toLowerCase()
  const want = path.replace(/\/+$/, '').toLowerCase()
  if (location.origin !== origin || (cur !== want && !cur.startsWith(want + '/'))) return null
  const section = document.querySelector('ytcp-video-section-content, #video-list')
  if (!section) return null
  const rows = [...section.querySelectorAll('ytcp-video-row')]
  if (!rows.length) {
    const loading = [...section.querySelectorAll('[role="progressbar"], tp-yt-paper-progress')].some(e =>
      e.getClientRects().length > 0 && !e.hidden && e.getAttribute('aria-hidden') !== 'true'
    )
    if (loading) return null
    const empty = !!section.querySelector('.no-content, .no-content-header, ytcp-uploads-empty-state, #upload-button-empty-state') ||
      /没有可显示的内容|没有找到匹配的视频|No content available|No matching videos/i.test(section.innerText || '')
    if (!empty) return null
    return []
  }
  if (elements) return rows
  const clean = s => String(s || '').replace(/\s+/g, ' ').trim()
  const lines = el => (el?.innerText || '').split('\n').map(s => s.trim()).filter(Boolean)
  const isDash = s => !s || /^[-—–]+$|^n\/a$/i.test(s)
  const cleanMetric = el => {
    const first = lines(el)[0] || ''
    return isDash(first) ? '' : first
  }
  const normalizeVisibility = raw => {
    const s = clean(raw)
    if (!s) return ''
    if (/^(公开|Public)$/i.test(s)) return '公开可见'
    if (/^(私享|私人|私密|Private)$/i.test(s)) return '仅自己可见'
    if (/^(不公开列出|Unlisted)$/i.test(s)) return '不公开列出'
    if (/^(会员专享|Members only)$/i.test(s)) return '会员专享'
    return s
  }
  const seen = new Set()
  const out = []
  for (const row of rows) {
    const titleLink = row.querySelector('a#video-title')
    const link = titleLink || row.querySelector('a[href*="/video/"]')
    const href = link?.getAttribute('href') || ''
    const id = href.match(/\/video\/([A-Za-z0-9_-]{6,})/)?.[1] || ''
    if (!id || seen.has(id)) continue
    seen.add(id)
    const titleEl = row.querySelector('#video-title') || titleLink || link
    const title = clean(titleEl?.innerText || titleEl?.textContent || '') || ('[Video ' + id + ']')
    const visLines = lines(row.querySelector('.tablecell-visibility'))
    const rawVis = visLines[0] || ''
    let visibility = ''
    let status = ''
    if (/^(草稿|Draft|定时发布|Scheduled|正在处理|Processing|正在检查|Checking)/i.test(rawVis)) {
      status = rawVis
    } else {
      visibility = normalizeVisibility(rawVis)
    }
    const dateLines = lines(row.querySelector('.tablecell-date'))
    const published = isDash(dateLines[0]) ? '' : dateLines[0]
    if (!status && dateLines[1] && /(草稿|Draft|定时|Scheduled|处理|Processing|检查|Checking)/i.test(dateLines[1])) {
      status = dateLines[1]
    }
    if (!status) {
      const draftBadge = clean(row.querySelector('.draft-badge')?.innerText || '')
      if (draftBadge) status = draftBadge
    }
    const metrics = {}
    const views = cleanMetric(row.querySelector('.tablecell-views'))
    const comments = cleanMetric(row.querySelector('.tablecell-comments'))
    const likes = cleanMetric(row.querySelector('.tablecell-likes'))
    if (views) metrics.views = views
    if (comments) metrics.comments = comments
    if (likes) metrics.likes = likes
    out.push({ id, title, published, visibility, status, metrics })
  }
  return out
}
