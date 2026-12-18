(doc, stage, visibility, boxOf) => {
  const labels = [...doc.querySelectorAll('label')].filter(e => e.getClientRects().length)
  const find = name => labels.filter(e => e.innerText.trim() === name)
  const checked = (name, on) => {
    const a = find(name)
    return a.length === 1 && a[0].dataset.checked === String(on) && a[0].querySelector('input')?.checked === on
  }
  const target = visibility === '仅自己可见' ? '仅自己可见' : '公开'
  if (stage === 'configure' && find(target).length === 1 && !checked(target, true)) {
    return boxOf(find(target)[0])
  }
  if (!checked('公开', target === '公开') || !checked('好友可见', false) || !checked('仅自己可见', target === '仅自己可见')) {
    return 'visibility_not_ready'
  }
  if (!checked('立即发布', true) || !checked('定时发布', false)) {
    return 'schedule_not_ready'
  }
  const editorText = [...doc.querySelectorAll('[contenteditable]:not([contenteditable=false])')].map(e => e.innerText || '').join('\n')
  let bodyText = doc.body.innerText.replace(/如作品还在上传中/g, '')
  if (editorText) bodyText = bodyText.replace(editorText, '')
  if (/上传失败/.test(bodyText)) return 'upload_failed'
  if (/上传中|正在上传|处理中/.test(bodyText)) return 'uploading'
  return true
}
