(origin, loginOrigin, channel, tab, previous) => {
  const visible = e => !!e && e.getClientRects().length > 0
  const text = e => e?.innerText?.trim() || ''
  const path = location.pathname
  if (location.origin !== origin) return location.origin === loginOrigin ? {state:'login'} : null
  if (/^(验证是你本人在操作|Verify it.s you)$/im.test(text(document.body)) ||
      [...document.querySelectorAll('ytcp-dialog, [role="dialog"], tp-yt-paper-dialog, ytcp-reauth-dialog')]
        .some(e => visible(e) && /验证是你本人|确认自己的身份|verify it.s you|verify your identity/i.test(text(e)))) {
    return {state:'verify'}
  }
  if (document.querySelector('a[href*="accounts.google.com/ServiceLogin"]')) return {state:'login'}
  const match = path.match(/^\/channel\/(UC[\w-]{22})(?:\/|$)/)
  if (!match) return null
  const id = match[1]
  const links = [...document.querySelectorAll('ytcp-navigation-drawer a[href$="/videos/upload"]')]
  if (!links.length) return null
  if (links.some(link => link.origin !== origin || link.pathname !== '/channel/'+id+'/videos/upload') || (channel && channel !== id)) return {state:'mismatch'}
  if (!channel) {
    const names = new Set([...document.querySelectorAll('ytcp-navigation-drawer #entity-name')].map(text).filter(Boolean))
    if (names.size > 1) return {state:'mismatch'}
    return names.size ? {state:'ok', id, nickname:[...names][0]} : null
  }
  if (!tab) {
    const card = document.querySelector('ytcd-channel-facts-item')
    const get = sel => text(card?.querySelector(sel))
    if (!/\b28\b/.test(get('.section-subtitle-text'))) return null
    const summary = {subscribers:get('.metric-value-big'), views:get('#metric-0-value'), hours:get('#metric-1-value')}
    return Object.values(summary).every(Boolean) ? {state:'ok', summary} : null
  }
  if (path !== '/channel/'+channel+'/videos/'+tab) return null
  const selected = {upload:'uploads',short:'shorts',live:'live'}[tab]
  if (!document.querySelector('#video-list-'+selected+'-tab[aria-selected="true"]')) return null
  const list = document.querySelector('#video-list')
  if (!list || [...list.querySelectorAll('[role="progressbar"],[aria-busy="true"]')].some(visible)) return null
  const rows = [...list.querySelectorAll('ytcp-video-row')].filter(visible)
  if (!rows.length) {
    const empty = list.querySelector('.no-content-header')
    return !previous && visible(empty) && /没有可显示的内容|你的直播会显示在此处|no content available|no content to display|your live streams will appear here/i.test(text(empty)) ? {state:'ok',items:[]} : null
  }
  const items = []
  for (const row of rows) {
    const title = row.querySelector('a#video-title, a#video-title-link, a[href$="/edit"][title]')
    const video = title?.pathname.match(/^\/video\/([\w-]{11})\/edit$/)?.[1]
    const name = title?.getAttribute('title')?.trim() || text(title)
    if (!video || !name) return null
    const cell = sel => text(row.querySelector(sel))
    const metrics = {}
    for (const [key,raw] of Object.entries({
      views:cell('.tablecell-views'), comments:cell('.tablecell-comments'),
      likes:cell('.tablecell-likes')
    })) {
      // A ratio, a dash, or a disabled counter is never an exact count.
      for (const line of raw.split('\n')) {
        const value = line.trim().match(/^([0-9]+(?:[,\u00a0\u202f ]\d{3})*)\s*(?:likes?|次点赞|个赞|次赞|次顶|次“顶”|人点赞|次喜欢)?$/i)
        if (value) {metrics[key]=value[1].replace(/\D/g,'');break}
      }
    }
    if (!row.querySelector('.tablecell-views, .tablecell-comments, .tablecell-likes')) return {state:'invalid'}
    items.push({id:video,title:name,kind:tab,published:cell('.tablecell-date').split('\n')[0],
      visibility:cell('.tablecell-visibility').split('\n')[0],metrics})
  }
  if (items[0].id === previous) return null
  const next = list.querySelector('#navigate-after, #next-page-button, ytcp-table-footer [aria-label="Next page"], ytcp-table-footer [aria-label="下一页"]')
  if (!next && visible(list.querySelector('ytcp-table-footer'))) return null
  const more = visible(next) && !next.matches('[disabled],[aria-disabled="true"]') && !next.querySelector('button:disabled')
  if (more) next.click()
  return {state:'ok',items,next:!!more}
}
