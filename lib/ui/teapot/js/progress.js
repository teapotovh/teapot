document.addEventListener('DOMContentLoaded', () => {
  let pending = 0
  let timer = null
  let hide = null

  const bar = () => document.getElementById('progress-bar')

  const start = () => {
    const el = bar()
    if (!el) {
      return
    }

    clearTimeout(hide)
    clearInterval(timer)

    el.style.transition = 'none'
    el.style.width = '0%'
    document.documentElement.dataset.loading = ''

    requestAnimationFrame(() => {
      el.style.transition = 'width 0.2s ease-out'
      el.style.width = '10%'
    })

    timer = setInterval(() => {
      const width = parseFloat(el.style.width) || 0
      el.style.width = `${Math.min(90, width + 10)}%`
    }, 150)
  }

  const finish = () => {
    const el = bar()
    if (!el) {
      return
    }

    clearInterval(timer)
    el.style.width = '100%'

    hide = setTimeout(() => {
      delete document.documentElement.dataset.loading
      el.style.transition = 'none'
      el.style.width = '0%'
    }, 200)
  }

  document.body.addEventListener('htmx:beforeRequest', () => {
    if (pending === 0) {
      start()
    }

    pending += 1
  })

  document.body.addEventListener('htmx:afterRequest', () => {
    pending = Math.max(0, pending - 1)

    if (pending === 0) {
      finish()
    }
  })
})
