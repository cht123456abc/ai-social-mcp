(origin, button) => {
  if (location.origin !== origin) return
  const block = e => {
    e.preventDefault()
    e.stopImmediatePropagation()
  }

  // A replacement document never inherits a selected file or a submit grant.
  let pending, uploaded, alternate
  const rootOf = el => Node.prototype.getRootNode.call(el)
  const fileEvent = e => {
    const input = e.composedPath()[0]
    if (!input.matches?.('input[type=file]')) return
    let valid = false
    try {
      const file = input.files[0]
      valid = pending?.input === input && input.files.length === 1 &&
        file.name === pending.name && file.size === pending.size && pending.current()
      if (valid && e.type === 'change') {
        uploaded = {input, file, root: pending.root, original: pending.original}
        pending = null
      }
    } finally {
      if (!valid) {
        block(e)
        input.value = ''
      }
    }
  }
  for (const type of ['input', 'change']) window.addEventListener(type, fileEvent, true)

  let attempt
  // Match the click to its bound button and check the form at delivery.
  window.addEventListener('submit', block, true)
  window.addEventListener('click', e => {
    const clicked = e.composedPath()[0]
    if (clicked !== attempt?.target && !e.composedPath().some(node =>
      node.matches?.('button,[role=button],input[type=submit]') &&
      ((node.innerText || node.value || '').trim() === button || node.getAttribute('aria-label') === button))) return
    let valid = false
    try {
      valid = attempt && !attempt.event && clicked === attempt.target && attempt.current()
      if (valid) attempt.event = e
    } finally {
      if (!valid) block(e)
    }
  }, true)

  Object.defineProperty(window, '__creatorPublish', {value: Object.freeze({
    pin(node) {
      if (alternate || !uploaded || rootOf(node) !== uploaded.root) return false
      alternate = node
      return true
    },
    same(node) { return alternate === node && node.isConnected },
    bind(input, name, size, current, original) {
      if (pending || uploaded || !current()) return false
      const root = rootOf(input)
      if (root !== document) {
        if (!root.host || !document.contains(root.host)) return false
        // File changes and form submissions can stop at the shadow boundary.
        for (const type of ['input', 'change']) root.addEventListener(type, e => {
          if (!e.composed) fileEvent(e)
        }, true)
        root.addEventListener('submit', block, true)
      }
      pending = {root, input, name, size, current, original}
      return true
    },
    duration() {
      if (!uploaded) return 0
      return new Promise(resolve => {
        const video = document.createElement('video')
        const url = URL.createObjectURL(uploaded.file)
        const done = seconds => {
          clearTimeout(timer)
          URL.revokeObjectURL(url)
          resolve(seconds)
        }
        const timer = setTimeout(() => done(0), 1500)
        video.preload = 'metadata'
        video.onloadedmetadata = () => done(Number.isFinite(video.duration) ? Math.round(video.duration) : 0)
        video.onerror = () => done(0)
        video.src = url
      })
    },
    ready(root) {
      // The upload input can legitimately disappear when the SPA opens its editor.
      return !!uploaded && uploaded.root === root && uploaded.original() && uploaded.input.files.length === 1 && uploaded.input.files[0] === uploaded.file
    },
    commit(target, current) {
      if (!uploaded || rootOf(target) !== uploaded.root || !current()) return false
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
