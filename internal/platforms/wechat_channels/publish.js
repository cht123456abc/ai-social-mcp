(doc, stage, visibility, select, bind) => {
  if (visibility !== '公开可见') return 'visibility_unsupported'
  const visible = el => el?.getClientRects().length && el.checkVisibility({visibilityProperty:true,opacityProperty:true})
  const positions = [...doc.querySelectorAll('.position-display')]
  const shown = positions.filter(visible)
  if (shown.length !== 1) return 'location_missing'
  const [position] = shown
  const location = position.innerText.trim()
  if (positions.some(el => el !== position && el.textContent.trim() !== location)) return 'location_not_ready'
  bind(position)

  const schedule = [...doc.querySelectorAll('input[type=radio]')].flatMap(input => {
    const label = input.labels?.[0] || input.parentElement
    const text = label?.textContent.trim()
    return /^(不定时|定时|定时发表|定时发布)$/.test(text) ? [{input, label, text}] : []
  })
  const shownSchedule = schedule.filter(({input, label}) => visible(input) && visible(label))
  const immediate = shownSchedule.filter(({text}) => text === '不定时')
  const delayed = shownSchedule.filter(({text}) => text !== '不定时')
  if (immediate.length !== 1 || delayed.length > 1 ||
      schedule.some(({input}) => input.checked !== (input === immediate[0].input))) return 'schedule_not_ready'
  if (schedule.some(({input, label}) => input.indeterminate ||
      (input.hasAttribute('aria-checked') && input.getAttribute('aria-checked') !== String(input.checked)) ||
      (label.hasAttribute('aria-checked') && label.getAttribute('aria-checked') !== String(input.checked)))) return 'schedule_not_ready'
  for (const {input, label, text} of shownSchedule) {
    if (label.innerText.trim() !== text || label.querySelectorAll('input[type=radio]').length > 1) return 'schedule_not_ready'
    bind(label, input)
  }

  if (location !== '不显示位置') {
    if (stage !== 'configure') return 'location_not_ready'
    const menus = [...doc.querySelectorAll('.location-filter-wrap')].filter(visible)
    if (menus.length === 0) return select(position)
    if (menus.length !== 1) return 'location_not_ready'
    const choices = [...menus[0].querySelectorAll('.name')]
      .filter(e => visible(e) && visible(e.parentElement) && e.innerText.trim() === '不显示位置')
    if (choices.length !== 1) return 'location_not_ready'
    bind(menus[0], choices[0])
    return select(choices[0].parentElement)
  }
  const editorText = [...doc.querySelectorAll('[contenteditable]:not([contenteditable=false])')].map(e => e.innerText || '').join('\n')
  let bodyText = (doc.body || doc.querySelector('body'))?.innerText || ''
  if (editorText) bodyText = bodyText.replace(editorText, '')
  if (!bodyText.includes('封面预览')) return 'cover_not_ready'
  if (/上传失败/.test(bodyText)) return 'upload_failed'
  if (/上传中|正在上传/.test(bodyText)) return 'uploading'
  if ([...doc.querySelectorAll('button.weui-desktop-btn_disabled')].some(e => visible(e) && e.innerText.trim() === '发表')) return 'submit_button_disabled'
  return true
}
