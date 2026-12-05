// Service worker Musehood (mode offline PWA penuh, fitur 28).
// - Aset ber-hash Vite (/_app/immutable/): cache-first (tidak pernah basi).
// - Aset nama tetap (style.css, ikon, avatar): network-first agar selalu
//   terevalidasi (ETag), fallback cache saat offline.
// - Navigasi: network-first, fallback ke shell tersimpan.
// - /api/state: network-first; salinan terakhir disimpan di Cache Storage
//   dan dipakai saat offline agar aplikasi tetap menampilkan data terakhir.
// - API lain: TIDAK dicegat sama sekali. Respons API bisa memuat data
//   sensitif (pengaturan, log peristiwa) dan Cache Storage tidak
//   dibersihkan saat logout/kunci PIN — hanya /api/state yang boleh
//   disimpan untuk mode offline.
// - /api/events (SSE): tidak dicegat sama sekali — aliran tidak pernah
//   selesai dan tidak boleh masuk Cache Storage.
const CACHE = 'musehood-v4';
const SHELL = ['/', '/style.css', '/manifest.webmanifest', '/icon-192.png', '/icon-512.png'];

self.addEventListener('install', (event) => {
  event.waitUntil(
    caches.open(CACHE).then((cache) => cache.addAll(SHELL)).then(() => self.skipWaiting())
  );
});

self.addEventListener('activate', (event) => {
  event.waitUntil(
    caches.keys()
      .then((keys) => Promise.all(keys.filter((key) => key !== CACHE).map((key) => caches.delete(key))))
      .then(() => self.clients.claim())
  );
});

async function cacheFirst(request) {
  const cached = await caches.match(request);
  if (cached) return cached;
  const response = await fetch(request);
  if (response.ok) {
    const cache = await caches.open(CACHE);
    cache.put(request, response.clone());
  }
  return response;
}

async function networkFirst(request, fallbackUrl) {
  const cache = await caches.open(CACHE);
  try {
    const response = await fetch(request);
    if (response.ok && request.method === 'GET') {
      cache.put(request, response.clone());
    }
    return response;
  } catch (error) {
    const cached = await cache.match(request);
    if (cached) return cached;
    if (fallbackUrl) {
      const fallback = await cache.match(fallbackUrl);
      if (fallback) return fallback;
    }
    throw error;
  }
}

self.addEventListener('fetch', (event) => {
  const { request } = event;
  if (request.method !== 'GET') return;
  const url = new URL(request.url);
  if (url.origin !== self.location.origin) return;
  // SSE: aliran tidak pernah selesai — jangan dicegat/dicache.
  if (url.pathname === '/api/events') return;

  if (url.pathname === '/api/state') {
    // Snapshot terakhir disimpan; offline → tampilkan data terakhir.
    event.respondWith(networkFirst(request));
    return;
  }
  if (url.pathname.startsWith('/api/')) {
    // Selain /api/state: biarkan lewat tanpa cache.
    return;
  }
  if (request.mode === 'navigate') {
    event.respondWith(networkFirst(request, '/'));
    return;
  }
  // Aset ber-hash Vite aman cache-first; aset nama tetap (style.css,
  // ikon, avatar) wajib network-first agar perubahan langsung terlihat.
  if (url.pathname.startsWith('/_app/immutable/')) {
    event.respondWith(cacheFirst(request));
    return;
  }
  event.respondWith(networkFirst(request));
});
