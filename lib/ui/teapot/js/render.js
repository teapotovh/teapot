window.teapot = window.teapot || { styles: new Set(), dependencies: new Set() }

document.addEventListener('DOMContentLoaded', () => {
  const busy = new WeakSet()

  const submitButton = (element) => {
    if (!element || element.tagName !== 'FORM') {
      return null
    }

    return element.querySelector('button[type="submit"]') ||
      element.querySelector('input[type="submit"]') ||
      element.querySelector('button')
  }

  const start = (event) => {
    const button = submitButton(event.detail.elt)
    if (!button || busy.has(button) || button.disabled) {
      return
    }

    busy.add(button)
    button.setAttribute('aria-busy', 'true')
    button.disabled = true
  }

  const finish = (event) => {
    const button = submitButton(event.detail.elt)
    if (!button || !busy.has(button)) {
      return
    }

    busy.delete(button)
    button.removeAttribute('aria-busy')
    button.disabled = false
  }

  document.body.addEventListener('htmx:configRequest', (event) => {
    event.detail.headers['X-Teapot-Styles'] = JSON.stringify(Array.from(window.teapot.styles))
    event.detail.headers['X-Teapot-Dependencies'] = JSON.stringify(Array.from(window.teapot.dependencies))
  })

  document.body.addEventListener('htmx:beforeRequest', start)
  document.body.addEventListener('htmx:afterRequest', finish)
})
