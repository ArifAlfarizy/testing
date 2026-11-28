/* KAKILIMA service worker: Web Push, notification clicks, and an app shell
 * cache so the installed app opens without a network. API calls and map
 * tiles (other origins) are never cached here. */
const SHELL = 'kakilima-shell-v1'

self.addEventListener('install', (event) => {
  event.waitUntil(
    caches
      .open(SHELL)
      .then((c) => c.addAll(['/', '/manifest.webmanifest', '/icons/icon-192.png']))
      .catch(() => undefined)
      .then(() => self.skipWaiting()),
  )
})

self.addEventListener('activate', (event) => {
  event.waitUntil(
    caches
      .keys()
      .then((keys) => Promise.all(keys.filter((k) => k !== SHELL).map((k) => caches.delete(k))))
      .then(() => self.clients.claim()),
  )
})

self.addEventListener('fetch', (event) => {
  const req = event.request
  if (req.method !== 'GET') return
  const url = new URL(req.url)
  if (url.origin !== self.location.origin) return
  if (req.mode === 'navigate') {
    // Network first for pages, falling back to the cached shell when offline.
    event.respondWith(
      fetch(req)
        .then((res) => {
          const copy = res.clone()
          caches.open(SHELL).then((c) => c.put('/', copy)).catch(() => undefined)
          return res
        })
        .catch(() => caches.match('/').then((r) => r || Response.error())),
    )
    return
  }
  if (url.pathname.startsWith('/assets/') || url.pathname.startsWith('/icons/')) {
    // Hashed build assets never change, so cache first.
    event.respondWith(
      caches.match(req).then(
        (hit) =>
          hit ||
          fetch(req).then((res) => {
            if (res.ok) {
              const copy = res.clone()
              caches.open(SHELL).then((c) => c.put(req, copy)).catch(() => undefined)
            }
            return res
          }),
      ),
    )
  }
})

function parsePush(event) {
  if (!event.data) return {}
  try {
    return event.data.json()
  } catch {
    return { body: event.data.text() }
  }
}

self.addEventListener('push', (event) => {
  const data = parsePush(event)
  const tasks = [
    // Every push shows a notification: iOS and Chrome require it.
    self.registration.showNotification(data.title || 'KAKILIMA', {
      body: data.body || '',
      tag: data.tag || 'kakilima',
      icon: '/icons/icon-192.png',
      badge: '/icons/badge-96.png',
      lang: 'id',
      data: { url: data.url || '/', vendorCode: data.vendor_code || null },
    }),
  ]
  // Test-only delay probes: report arrival so the team can measure delay.
  if (data.type === 'probe' && typeof data.receipt_url === 'string') {
    tasks.push(
      fetch(data.receipt_url, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ client_received_at: new Date().toISOString() }),
      }).catch(() => undefined),
    )
  }
  event.waitUntil(Promise.all(tasks))
})

self.addEventListener('notificationclick', (event) => {
  event.notification.close()
  const data = event.notification.data || {}
  const target = new URL(data.url || '/', self.location.origin)
  if (target.origin !== self.location.origin) return
  event.waitUntil(
    self.clients.matchAll({ type: 'window', includeUncontrolled: true }).then((windows) => {
      for (const w of windows) {
        if (new URL(w.url).origin === self.location.origin && 'focus' in w) {
          // Reuse the open app: tell it which vendor to select.
          w.postMessage({ type: 'open-vendor', code: data.vendorCode })
          return w.focus()
        }
      }
      return self.clients.openWindow(target.href)
    }),
  )
})
