(doc, stage, visibility, select, bind) => {
  if (!['仅自己可见', '公开可见'].includes(visibility)) return 'visibility_unsupported'
  const labels = [...doc.querySelectorAll('label')].filter(e => e.getClientRects().length && e.checkVisibility({visibilityProperty: true}))
  const options = new Map()
  for (const name of ['公开', '好友可见', '仅自己可见', '立即发布', '定时发布']) {
    const error = ['立即发布', '定时发布'].includes(name) ? 'schedule_not_ready' : 'visibility_not_ready'
    const matches = labels.filter(e => e.innerText.trim() === name)
    if (matches.length !== 1) return error
    const label = matches[0]
    const input = label.control
    if (!input || !label.contains(input) || label.querySelectorAll('input').length !== 1 ||
        !['checkbox', 'radio'].includes(input.type) || input.indeterminate ||
        label.dataset.checked !== String(input.checked)) return error
    bind(label, input)
    options.set(name, input)
  }
  if (!options.get('立即发布').checked || options.get('定时发布').checked) return 'schedule_not_ready'
  const target = options.get(visibility === '仅自己可见' ? '仅自己可见' : '公开')
  const selected = ['公开', '好友可见', '仅自己可见'].filter(name => options.get(name).checked)
  if (selected.length !== 1) return 'visibility_not_ready'
  if (!target.checked) {
    if (stage !== 'configure' || target.matches(':disabled')) return 'visibility_not_ready'
    return select(target.closest('label'))
  }
  const editorText = [...doc.querySelectorAll('[contenteditable]:not([contenteditable=false])')].map(e => e.innerText || '').join('\n')
  let bodyText = doc.body.innerText.replace(/如作品还在上传中/g, '')
  if (editorText) bodyText = bodyText.replace(editorText, '')
  if (/上传失败/.test(bodyText)) return 'upload_failed'
  if (/上传中|正在上传|处理中/.test(bodyText)) return 'uploading'
  return true
}
