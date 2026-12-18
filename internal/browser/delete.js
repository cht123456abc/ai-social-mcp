(origin,path,target,phase)=>{
  const read = READ_ROWS
  const visible = e => {
    if (!e.getClientRects().length) return false
    const win = e.ownerDocument.defaultView
    for (let cur = e; cur && cur.nodeType === 1; cur = cur.parentElement) {
      const cs = win.getComputedStyle(cur)
      if (cs.visibility !== 'visible' || cs.opacity === '0') return false
    }
    return true
  }
  if(location.origin!==origin || location.pathname!==path)return 'stop'
  const rows=read(origin,path), nodes=read(origin,path,true)
  const docSet = new Set([document])
  if (nodes?.length) {
    for (const n of nodes) if (n?.ownerDocument) docSet.add(n.ownerDocument)
  } else {
    const hasWujie = !!document.querySelector('wujie-app')
    for (const f of document.querySelectorAll('iframe')) {
      if (!f.contentDocument) continue
      if (visible(f) || hasWujie) docSet.add(f.contentDocument)
    }
  }
  const docs = [...docSet]
  const find = selector => docs.flatMap(d=>[...d.querySelectorAll(selector)].filter(visible))
  const currentDialogs = () => {
    const raw = find('[role=dialog],dialog,.weui-desktop-dialog,.semi-modal,.d-modal,.el-message-box,.ant-modal')
    return raw.filter(d => !raw.some(o => o !== d && o.contains(d)))
  }
  const dialogs = currentDialogs()
  const success = find('[role=status],[role=alert],.toast,.semi-toast,.weui-desktop-toast,.weui-desktop-tips,.weui-desktop-msg,.el-message,.ant-message-notice')
    .some(e=>/^(已删除|删除成功|作品删除成功|笔记删除成功|视频删除成功)$/.test((e.innerText||'').trim()))
  const matches=(rows && nodes?.length===rows.length) ? rows.flatMap((r,i)=> (target.ID ? r.id===target.ID :
    !r.id && r.title===target.Title && r.published===target.Published) ? [i] : []) : null
  if(phase==='success')return (success || (!dialogs.length && matches && matches.length===0))?'done':'wait'
  if(success)return 'stop'
  if(!matches || matches.length!==1)return 'stop'
  const i=matches[0], row=nodes[i]
  if(!visible(row) || rows[i].title!==target.Title || (rows[i].published||'')!==target.Published)return 'stop'
  const frameOffset = el => {
    const doc = el.ownerDocument, frame = doc.defaultView.frameElement
    if (!frame) return {dx: 0, dy: 0}
    const bounds = frame.getBoundingClientRect()
    if (bounds.width === 0 && bounds.height === 0) return {dx: 0, dy: 0}
    return {dx: bounds.left + frame.clientLeft, dy: bounds.top + frame.clientTop}
  }
  const boxOf = el => {
    el.scrollIntoView({block:'center',behavior:'instant'})
    const rect = el.getBoundingClientRect()
    if (rect.width <= 0 || rect.height <= 0) return null
    const {dx, dy} = frameOffset(el)
    return {x: rect.left + rect.width/2 + dx, y: rect.top + rect.height/2 + dy, w: rect.width, h: rect.height}
  }
  const rectOf = el => {
    const rect = el.getBoundingClientRect()
    if (rect.width <= 0 || rect.height <= 0) return null
    const {dx, dy} = frameOffset(el)
    return {left: rect.left + dx, top: rect.top + dy, right: rect.right + dx, bottom: rect.bottom + dy}
  }
  const armGuard = (el, check) => {
    el.ownerDocument.defaultView.addEventListener('click', e => {
      if (!e.composedPath().includes(el) || !check()) {
        e.preventDefault()
        e.stopImmediatePropagation()
      }
    }, {capture: true, once: true})
  }
  if(phase==='hover'){
    if(dialogs.length)return null
    row.scrollIntoView({block:'center',behavior:'instant'})
    const doc=row.ownerDocument, frame=doc.defaultView.frameElement
    const rect=row.getBoundingClientRect()
    let x=rect.left+rect.width/2, y=rect.top+rect.height/2
    if(!row.contains(doc.elementFromPoint(x,y)))return null
    if(frame){
      const bounds=frame.getBoundingClientRect()
      const wujie=bounds.width===0 && bounds.height===0
      if(!wujie){
        x+=bounds.left+frame.clientLeft
        y+=bounds.top+frame.clientTop
      }
      const hit=document.elementFromPoint(x,y)
      if(hit!==frame && !(wujie && hit?.tagName==='WUJIE-APP'))return null
    }
    return {x,y}
  }
  // Channels (.post-feed-item) and XHS (.note-card) reveal row actions on hover.
  const label=(e,root)=>{
    const t=(e.innerText||'').trim()
    if(t)return t
    if(root===row && row.matches('.note-card') && e.matches('.note-card__action-btn--del'))return '删除'
    if(root===row && row.matches('.post-feed-item'))return (e.getAttribute('aria-label') || e.title || '').trim()
    return ''
  }
  const selector=root=>{
    if(root===row && row.matches('.post-feed-item'))return 'button,[role=button],a,.weui-desktop-btn,.delete-btn,.opr-item-wrap'
    if(root===row && row.matches('.note-card'))return 'button,[role=button],a,.weui-desktop-btn,.delete-btn,.note-card__action-btn'
    if(root===row && row.matches('article[class*="creator-work-card-"],[data-aweme-id]'))return 'button,[role=button],a,.weui-desktop-btn,.delete-btn,[class*="op-btn-"]'
    return 'button,[role=button],a,.weui-desktop-btn,.delete-btn'
  }
  const controls=root=>[...root.querySelectorAll(selector(root))]
      .filter(e=>visible(e) && !e.matches(':disabled,[aria-disabled=true]'))
  const button=(root,re)=>{
    const found=controls(root).filter(e=>re.test(label(e,root)))
    return found.length===1 && found[0]
  }
  if(phase==='probe'){
    const all=controls(row), del=all.filter(e=>/^删除(作品|笔记|视频)?$/.test(label(e,row)))
    return {dialogs:dialogs.length, delete:del.length, linked:del.some(e=>e.closest('a[href]')),
      more:all.some(e=>/^(更多|⋯|…|\.{3}|•••|···)$/.test(label(e,row)))}
  }
  if(phase==='ready' || phase==='open'){
    const del=button(row,/^删除(作品|笔记|视频)?$/)
    if(dialogs.length || !del || del.closest('a[href]'))return phase==='open' ? {state:'stop'} : 'stop'
    if(phase==='ready')return 'ready'
    const clickTarget=del.matches('.opr-item-wrap') ? (del.querySelector('.opr-item') || del) : del
    const box=boxOf(clickTarget)
    if(!box){
      clickTarget.click()
      return {state:'opened'}
    }
    const bounds=rectOf(row)
    armGuard(clickTarget, ()=>clickTarget.isConnected && row.isConnected && currentDialogs().length===0)
    return {state:'click', box, bounds}
  }
  if(!dialogs.length)return {state:'wait'}
  const box=dialogs[0]
  const prompt=box.innerText||''
  if(dialogs.length!==1 || !/(?:删除|移除).{0,10}(作品|视频|笔记|内容|动态)|确定删除|确认删除/.test(prompt)
      || /批量|全部|账号|所有|删除.{0,6}评论|草稿|合集|多条/.test(prompt))return {state:'stop'}
  if(box.dataset.feedId && box.dataset.feedId!==target.ID)return {state:'stop'}
  const title=box.querySelector('.post-title,.note-title,[data-post-title]')
  if(title && (title.innerText||'').trim()!==target.Title)return {state:'stop'}
  const yes=button(box,/^(确认删除|确定删除|删除|确认|确定)$/)
  if(!yes)return {state:'stop'}
  const targetBox=boxOf(yes)
  if(!targetBox)return {state:'stop'}
  armGuard(yes, ()=>yes.isConnected && box.isConnected && currentDialogs().length===1)
  return {state:'click', box:targetBox}
}
