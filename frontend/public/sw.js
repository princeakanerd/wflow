// Pehli Saans service worker: the app shell works offline; clinical data
// never comes from a cache. API, webhook and health requests always go to
// the network (the offline outbox in IndexedDB covers writes).
const SHELL = 'pehli-shell-v4';
const PRECACHE = ['/', '/app', '/manifest.webmanifest', '/favicon.svg', '/icon.svg', '/icon-192.png', '/icon-512.png', '/pcm-worklet.js'];

self.addEventListener('install', (event) => {
  event.waitUntil(caches.open(SHELL).then((c) => c.addAll(PRECACHE)).then(() => self.skipWaiting()));
});

self.addEventListener('activate', (event) => {
  event.waitUntil(
    caches.keys()
      .then((keys) => Promise.all(keys.filter((k) => k !== SHELL).map((k) => caches.delete(k))))
      .then(() => self.clients.claim()),
  );
});

function neverCache(url) {
  return url.pathname.startsWith('/api/') || url.pathname.startsWith('/webhooks/') ||
    url.pathname === '/health' || url.pathname === '/ready' || url.pathname === '/openapi.json';
}

self.addEventListener('fetch', (event) => {
  const req = event.request;
  const url = new URL(req.url);
  if (req.method !== 'GET' || url.origin !== self.location.origin || neverCache(url)) return;

  // Page navigations: network first, so a deploy shows at once; the cached
  // shell when offline.
  if (req.mode === 'navigate') {
    event.respondWith(
      fetch(req)
        .then((res) => {
          const copy = res.clone();
          caches.open(SHELL).then((c) => c.put('/app', copy));
          return res;
        })
        .catch(() => caches.match(url.pathname.startsWith('/app') ? '/app' : '/').then((r) => r || caches.match('/app'))),
    );
    return;
  }

  // Fingerprinted assets never change: cache first.
  if (url.pathname.startsWith('/assets/')) {
    event.respondWith(
      caches.match(req).then((hit) => hit || fetch(req).then((res) => {
        const copy = res.clone();
        caches.open(SHELL).then((c) => c.put(req, copy));
        return res;
      })),
    );
  }
});

// A tapped alert notification brings the ward back to the front.
self.addEventListener('notificationclick', (event) => {
  event.notification.close();
  event.waitUntil(
    self.clients.matchAll({ type: 'window', includeUncontrolled: true }).then((windows) => {
      const open = windows.find((w) => new URL(w.url).pathname.startsWith('/app'));
      return open ? open.focus() : self.clients.openWindow('/app');
    }),
  );
});
