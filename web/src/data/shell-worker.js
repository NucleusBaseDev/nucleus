// Vite substitutes only the hashed JS and CSS referenced by the entry HTML.
const shell = new Set(__SHELL_URLS__.map((path) => new URL(path, self.location.origin).href))
const prefix = 'nucleus-shell-'
const cacheName = prefix + '__SHELL_HASH__'

self.addEventListener('install', (event) => {
  event.waitUntil(caches.open(cacheName).then((cache) =>
    cache.addAll([...shell].map((url) => new Request(url, { credentials: 'omit', redirect: 'error' }))),
  ))
})

// Let existing tabs finish with their own worker before retiring its assets.
self.addEventListener('activate', (event) => {
  event.waitUntil(caches.keys().then((names) => Promise.all(
    names.filter((name) => name.startsWith(prefix) && name !== cacheName).map((name) => caches.delete(name)),
  )).then(() => self.clients.claim()))
})

self.addEventListener('fetch', (event) => {
  const request = event.request
  if (request.method !== 'GET' || request.mode === 'navigate' || !shell.has(request.url)) return
  event.respondWith(caches.match(request, { cacheName }).catch(() => undefined).then((hit) => hit ?? self.fetch(request)))
})
