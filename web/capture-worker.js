const precached = new Set(shellFiles)

self.addEventListener('install', event => {
  event.waitUntil(caches.open(cacheName).then(cache => cache.addAll(shellFiles.map(path => new Request(path, { cache: 'reload' })))))
})

self.addEventListener('activate', event => {
  event.waitUntil(Promise.all([
    self.clients.claim(),
    caches.keys().then(keys => Promise.all(keys.filter(key => key.startsWith('mission-shell-') && key !== cacheName).map(key => caches.delete(key)))),
  ]))
})

async function cachedShell() {
  return (await caches.open(cacheName)).match('/')
}

async function openCapture(request) {
  return await cachedShell() ?? await fetch(request)
}

async function openSharedCapture(request) {
  const shell = await cachedShell()
  if (!shell) return fetch(request)
  let shared
  try {
    const body = await request.text()
    if (body.length > (3 * 128 + 8) * 1024) throw new Error('Share is too large')
    const fields = new URLSearchParams(body)
    shared = Object.fromEntries(['title', 'text', 'url'].map(key => [key, fields.get(key) ?? '']))
  } catch {
    shared = { error: 'Der geteilte Inhalt konnte nicht gelesen werden.' }
  }
  const payload = JSON.stringify(shared).replace(/</g, '\\u003c')
  const markup = (await shell.text()).replace('</body>', () => '<script type="application/json" id="mission-share">' + payload + '</script>\n</body>')
  const headers = new Headers({ 'Content-Type': 'text/html; charset=utf-8', 'Cache-Control': 'no-store' })
  for (const name of ['Content-Security-Policy', 'Referrer-Policy', 'X-Content-Type-Options']) {
    const value = shell.headers.get(name)
    if (value) headers.set(name, value)
  }
  return new Response(markup, { headers })
}

self.addEventListener('fetch', event => {
  const request = event.request
  const url = new URL(request.url)
  if (url.origin !== self.location.origin) return

  if (request.mode === 'navigate' && request.method === 'POST' && url.pathname === '/teilen') {
    event.respondWith(openSharedCapture(request))
  } else if (request.mode === 'navigate' && request.method === 'GET' && url.pathname === '/erfassen') {
    event.respondWith(openCapture(request))
  } else if (request.mode === 'navigate' && request.method === 'GET' && url.pathname === '/') {
    event.respondWith(fetch(request).catch(async () => await cachedShell() ?? Response.error()))
  } else if (request.method === 'GET' && url.pathname !== '/' && precached.has(url.pathname)) {
    event.respondWith(caches.open(cacheName).then(async cache => await cache.match(request) ?? fetch(request)))
  }
})
