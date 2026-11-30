const CACHE_NAME = 'forge-ade-remote-v2';
const SHELL_URLS = ['/', '/index.html', '/manifest.json', '/icon.svg'];
const NAV_TIMEOUT_MS = 5000;

self.addEventListener('install', (event) => {
  event.waitUntil(
    caches.open(CACHE_NAME).then((cache) => cache.addAll(SHELL_URLS)).then(() => self.skipWaiting())
  );
});

self.addEventListener('activate', (event) => {
  event.waitUntil(
    caches.keys().then((keys) =>
      Promise.all(keys.filter((k) => k !== CACHE_NAME).map((k) => caches.delete(k)))
    ).then(() => self.clients.claim())
  );
});

function fetchWithTimeout(request, timeoutMs) {
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), timeoutMs);
  return fetch(request, { signal: controller.signal }).finally(() => clearTimeout(timer));
}

self.addEventListener('fetch', (event) => {
  const { request } = event;
  if (request.method !== 'GET') return;

  const url = new URL(request.url);

  // Never cache API, WebSocket, or cross-origin host requests.
  if (url.origin !== self.location.origin) return;
  if (url.pathname.startsWith('/api/') || url.pathname.startsWith('/ws/') || url.pathname === '/health') {
    return;
  }

  // Navigation requests: always try network first (bypassing HTTP cache) so updates apply immediately.
  if (request.mode === 'navigate') {
    event.respondWith(
      fetchWithTimeout(new Request(request.url, { cache: 'no-cache' }), NAV_TIMEOUT_MS)
        .then((response) => {
          if (response && response.ok) {
            const copy1 = response.clone();
            const copy2 = response.clone();
            caches.open(CACHE_NAME).then((cache) => {
              cache.put('/index.html', copy1);
              cache.put('/', copy2);
            });
          }
          return response;
        })
        .catch(() => caches.match('/index.html').then((cached) => cached || caches.match('/')))
    );
    return;
  }

  // Hashed Vite assets (/assets/*): cache-first (filenames change on every build).
  if (url.pathname.startsWith('/assets/')) {
    event.respondWith(
      caches.match(request).then((cached) => {
        if (cached) return cached;
        return fetch(request).then((response) => {
          if (response && response.ok) {
            const copy = response.clone();
            caches.open(CACHE_NAME).then((cache) => cache.put(request, copy));
          }
          return response;
        });
      })
    );
    return;
  }

  // Unhashed shell files (/manifest.json, /icon.svg): network-first with cache fallback.
  if (SHELL_URLS.includes(url.pathname)) {
    event.respondWith(
      fetchWithTimeout(new Request(request.url, { cache: 'no-cache' }), NAV_TIMEOUT_MS)
        .then((response) => {
          if (response && response.ok) {
            const copy = response.clone();
            caches.open(CACHE_NAME).then((cache) => cache.put(request, copy));
          }
          return response;
        })
        .catch(() => caches.match(request))
    );
  }
});
