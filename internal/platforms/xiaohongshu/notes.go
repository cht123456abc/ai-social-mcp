package xiaohongshu

// Only accept stable note IDs on the creator's management page.
const ownNotes = `(origin,path,elements=false)=>{
 if(location.origin!==origin || location.pathname!==path)return null
 const rows=[...document.querySelectorAll('.note-card,.note-item,[data-note-id]')]
 if(!rows.length && !/暂无笔记|还没有发布笔记/.test(document.body.innerText))return null
 if(elements)return rows
 return rows.map(row=>{
   const link=row.querySelector('a[href*="/explore/"]')
   const linkId=link && new URL(link.href).pathname.match(/^\/explore\/([a-f0-9]{24})$/)?.[1]
   let impId=''
   try{
     const raw=JSON.parse(row.getAttribute('data-impression')||'null')?.noteTarget?.value?.noteId||''
     if(/^[a-f0-9]{24}$/.test(raw))impId=raw
   }catch{}
   return {
     id:row.dataset.noteId||impId||linkId||'',
     title:row.querySelector('.note-card__title,.note-title,.title')?.innerText.trim()||''
   }
 })
}`
