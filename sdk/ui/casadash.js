// casadash.js: helper for a plugin's own widget UI (ui.html).
//
// CasaDash shows ui.html in a sandboxed iframe: it can run scripts but has
// no network, no storage and no access to CasaDash. Data arrives by message.
// In ui.html load it with a script tag whose src is "casadash.js"; tools/dist puts this
// file inline when it builds the plugin.
//
//   casadash.onUpdate(({ result, data, theme, actions }) => { ...draw... })
//   casadash.open(url)       open an http(s) link in a new tab
//   casadash.action(id)      run a declared action (CasaDash asks the admin first)
//   casadash.h(tag, attrs, ...children)   build elements safely (text is never HTML)
const casadash = (() => {
  let handler = () => {}
  const send = (m) => parent.postMessage(m, '*')
  const resize = () => send({ type: 'casadash:height', height: document.documentElement.scrollHeight })
  const theme = (t) => {
    if (!t) return
    const r = document.documentElement.style
    for (const [k, v] of Object.entries({ text: t.text, 'text-dim': t.textDim, accent: t.accent, ok: t.ok, warn: t.warn, crit: t.crit, border: t.border })) {
      if (v) r.setProperty('--' + k, v)
    }
    document.documentElement.dataset.theme = t.mode
  }
  addEventListener('message', (e) => {
    if (e.source !== parent || !e.data || e.data.type !== 'casadash:update') return
    theme(e.data.theme)
    handler(e.data)
    requestAnimationFrame(resize)
  })
  new ResizeObserver(resize).observe(document.documentElement)
  const h = (tag, attrs, ...kids) => {
    const el = document.createElement(tag)
    for (const [k, v] of Object.entries(attrs || {})) {
      if (v == null || v === false) continue
      if (k.startsWith('on')) el.addEventListener(k.slice(2), v)
      else if (k === 'style' && typeof v === 'object') Object.assign(el.style, v)
      else el.setAttribute(k, v === true ? '' : v)
    }
    for (const k of kids.flat()) if (k != null && k !== false) el.append(k instanceof Node ? k : String(k))
    return el
  }
  return {
    onUpdate(fn) {
      handler = fn
      send({ type: 'casadash:ready' })
    },
    open: (url) => send({ type: 'casadash:open', url }),
    action: (id) => send({ type: 'casadash:action', action: id }),
    h,
  }
})()
