(doc, stage, visibility, boxOf) => {
  if (visibility !== '公开可见') return 'visibility_unsupported'
  const position = doc.querySelector('.position-display')
  if (!position) return 'location_missing'
  if (position.innerText.trim() !== '不显示位置') {
    if (stage !== 'configure') return 'location_not_ready'
    const none = [...doc.querySelectorAll('.location-filter-wrap .name')].find(e => e.offsetWidth && e.textContent.trim() === '不显示位置')
    if (none) return boxOf(none.parentElement)
    if (!doc.querySelector('.location-filter-wrap')?.offsetWidth) return boxOf(position)
    return 'location_not_ready'
  }
  const radios = [...doc.querySelectorAll('input[type=radio]:checked')]
  if (!radios.some(e => e.parentElement.innerText.trim() === '不定时')) return 'schedule_not_ready'
  const editorText = [...doc.querySelectorAll('[contenteditable]:not([contenteditable=false])')].map(e => e.innerText || '').join('\n')
  let bodyText = doc.body.innerText
  if (editorText) bodyText = bodyText.replace(editorText, '')
  if (!bodyText.includes('封面预览')) return 'cover_not_ready'
  if (/上传失败/.test(bodyText)) return 'upload_failed'
  if (/上传中|正在上传/.test(bodyText)) return 'uploading'
  return true
}
