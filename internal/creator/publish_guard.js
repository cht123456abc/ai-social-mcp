(origin, button) => {
  if (location.origin !== origin) return
  const block = e => {
    e.preventDefault()
    e.stopImmediatePropagation()
  }

  // A replacement document never inherits a selected file or a submit grant.
  let pending, uploaded
  for (const type of ['input', 'change']) {
    window.addEventListener(type, e => {
      const input = e.target
      if (!input.matches?.('input[type=file]')) return
      let valid = false
      try {
        const file = input.files[0]
        valid = pending?.input === input && input.files.length === 1 &&
          file.name === pending.name && file.size === pending.size && pending.current()
        if (valid && type === 'change') {
          uploaded = {input, file, original: pending.original}
          pending = null
        }
      } finally {
        if (!valid) {
          block(e)
          input.value = ''
        }
      }
    }, true)
  }

  let attempt, used = false
  // Block implicit Enter submission, configuration side effects and re-entry
  // before the site's own handlers run. Permit one event on the bound button.
  window.addEventListener('submit', block, true)
  window.addEventListener('click', e => {
    if (e.target !== attempt?.target && !e.composedPath().some(node =>
      node.matches?.('button,[role=button],input[type=submit]') &&
      (node.innerText || node.value || '').trim() === button)) return
    let valid = false
    try {
      valid = attempt && !attempt.event && e.target === attempt.target && attempt.current()
      if (valid) attempt.event = e
    } finally {
      if (!valid) block(e)
    }
  }, true)

  Object.defineProperty(window, '__creatorPublish', {value: Object.freeze({
    bind(input, name, size, current, original) {
      if (pending || uploaded || !current()) return false
      pending = {input, name, size, current, original}
      return true
    },
    ready() {
      // The upload input can legitimately disappear when the SPA opens its editor.
      return !!uploaded && uploaded.original() && (!uploaded.input.isConnected || uploaded.input.files[0] === uploaded.file)
    },
    commit(target, current) {
      if (used || target.ownerDocument !== document || !current()) return false
      used = true
      attempt = {target, current}
      let delivered = false
      const confirm = e => {
        try {
          delivered = e === attempt.event && current()
        } finally {
          if (!delivered) block(e)
        }
      }
      // Check once more after document capture handlers may have changed the form.
      target.addEventListener('click', confirm, true)
      try {
        HTMLElement.prototype.click.call(target)
      } finally {
        target.removeEventListener('click', confirm, true)
        attempt = null
      }
      return delivered
    }
  })})
}
