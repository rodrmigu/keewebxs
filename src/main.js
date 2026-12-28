import { createApp } from 'vue'
import App from './App.vue'
import vuetify from './plugins/vuetify'
import './style.css'

// Polyfill Array.prototype.at for older mobile browsers (iOS < 15.4 / Chrome < 92)
if (!Array.prototype.at) {
  Object.defineProperty(Array.prototype, 'at', {
    value(n) {
      const idx = Math.trunc(n) || 0
      const resolved = idx < 0 ? this.length + idx : idx
      return resolved < 0 || resolved >= this.length ? undefined : this[resolved]
    },
    writable: true,
    enumerable: false,
    configurable: true,
  })
}

function showBootError(title, detail) {
  const el = document.getElementById('app')
  if (!el || el.dataset.mounted === 'true') return
  el.innerHTML =
    '<div style="font-family:system-ui,sans-serif;padding:24px;background:#0d1117;color:#e6edf3;min-height:100vh;box-sizing:border-box;">' +
    '<h2 style="margin:0 0 8px;color:#f87171;">KeeWebXS failed to start</h2>' +
    '<p style="margin:0 0 12px;color:#9ca3af;font-size:14px;">' +
    String(title || 'Runtime error') +
    '</p>' +
    '<pre style="white-space:pre-wrap;word-break:break-word;background:#161b22;padding:12px;border-radius:8px;font-size:12px;color:#fbbf24;">' +
    String(detail || '') +
    '</pre></div>'
}

window.addEventListener('error', (ev) => {
  showBootError(ev.message, ev.error?.stack || `${ev.filename || ''}:${ev.lineno || ''}`)
})
window.addEventListener('unhandledrejection', (ev) => {
  const r = ev.reason
  showBootError('Unhandled promise rejection', r?.stack || r?.message || String(r))
})

try {
  const app = createApp(App)
  app.config.errorHandler = (err, _instance, info) => {
    console.error('[Vue error]', err, info)
    showBootError(`Vue error (${info})`, err?.stack || err?.message || String(err))
  }
  app.use(vuetify).mount('#app')
  const rootEl = document.getElementById('app')
  if (rootEl) rootEl.dataset.mounted = 'true'
} catch (err) {
  console.error('[Mount error]', err)
  showBootError('Mount failed', err?.stack || err?.message || String(err))
}

if ('serviceWorker' in navigator && import.meta.env.PROD) {
  window.addEventListener('load', () => {
    navigator.serviceWorker.register('/sw.js').catch(() => {
      // Service worker registration requires HTTPS (or localhost)
    })
  })
}
