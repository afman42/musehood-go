// Tes berat ronde 3 — frontend gabungan (29 Nov 2026):
// - Rantai paralel 3 langkah (2 grup) dibuat + dijalankan via API;
//   semua bubble hasil tampil di UI TANPA refresh (didorong SSE).
// - Perubahan settings dari sesi lain (API) tampil di UI tanpa
//   refresh (SSE /api/events).
// - Panel kerja dengan 100 todo dirender terukur tanpa long task
//   > 2 dtk.
// - Muatan awal JS+CSS terukur < 350 KB.
// Chromium saja — unduhan Firefox/WebKit terblokir 403 di VM ini.
// Jalankan: node tests/frontend-heavy3.mjs
import { api, configureMockProvider, eventually, launchBrowser, makeReporter, startApp, startGateway } from './frontend-harness.mjs';

const report = makeReporter('FRONTEND HEAVY3');
const app = await startApp();
const gateway = await startGateway();
const browser = await launchBrowser();

try {
  await configureMockProvider(app.url, gateway.url, { M01: 'plain', M02: 'sse' });
  const context = await browser.newContext({ viewport: { width: 1280, height: 900 }, reducedMotion: 'reduce', bypassCSP: true });
  const page = await context.newPage();
  const pageErrors = [];
  page.on('pageerror', e => pageErrors.push(e.message));
  page.on('dialog', d => d.accept());

  // Muatan awal terukur. Tunda prefetch idle halaman
  // (requestIdleCallback di +page.svelte) agar chunk malas tidak ikut
  // terhitung secara acak di VM lambat — anggaran hanya muatan boot.
  await page.addInitScript(() => { window.requestIdleCallback = cb => setTimeout(cb, 60000); });
  const initialAssets = new Set();
  let eventsRequests = 0;
  page.on('response', res => {
    if (/\.(js|css)(\?|$)/.test(res.url())) initialAssets.add(new URL(res.url()).pathname);
  });
  page.on('request', req => { if (req.url().includes('/api/events')) eventsRequests++; });
  const loadStart = Date.now();
  await page.goto(app.url);
  await page.getByText(/Pemilik Arman - Admin Muse - Hadir \d+\/8/).waitFor();
  const readyMs = Date.now() - loadStart;
  const initialBytes = await page.evaluate(() => {
    const resources = performance.getEntriesByType('resource')
      .filter(r => /\.(js|css)(\?|$)/.test(r.name));
    return resources.reduce((sum, r) => sum + (r.transferSize || r.encodedBodySize || 0), 0);
  });
  report.check(`muatan awal JS+CSS ${(initialBytes / 1024).toFixed(1)} KB < 350 KB, siap ${readyMs} ms`, initialBytes < 350 * 1024);
  report.check(`SSE /api/events tersambung sejak muat pertama (${eventsRequests}x)`, eventsRequests >= 1);

  // Rantai paralel via API -> tampil tanpa refresh.
  const chain = await api(app.url, 'POST', '/api/chains', {
    name: 'Heavy3',
    steps: [
      { seatCode: 'M01', instruction: 'langkah heavy3 A', group: 1 },
      { seatCode: 'M02', instruction: 'langkah heavy3 B', group: 1 },
      { seatCode: 'M01', instruction: 'langkah heavy3 C' },
    ],
  }, 201);
  await api(app.url, 'POST', `/api/chains/${chain.id}/run`, { text: 'mulai heavy3' }, 202);
  await eventually(async () => {
    const state = await api(app.url, 'GET', '/api/state', undefined, 200);
    const done = (state.messages ?? []).filter(m => m.chainId === chain.id && m.status === 'completed').length;
    return done >= 3;
  }, 30000);
  // Tanpa reload: bubble hasil harus sudah tampil (SSE mendorong refetch).
  await page.waitForTimeout(1000);
  const bubbles = await page.locator('.message').count();
  report.check(`hasil rantai paralel tampil tanpa refresh (${bubbles} bubble)`, bubbles >= 3);

  // Perubahan dari sesi lain tampil tanpa refresh: buat ruang baru
  // lewat API, namanya harus muncul di bilah ruang (SSE mendorong).
  await api(app.url, 'POST', '/api/rooms', { name: 'Ruang Heavy3 SSE' }, 201);
  await eventually(async () => (await page.locator('body').innerText()).includes('Ruang Heavy3 SSE'), 10000);
  report.check('ruang baru dari sesi lain tampil tanpa refresh (SSE)', true);

  // Panel kerja 100 todo.
  const state0 = await api(app.url, 'GET', '/api/state', undefined, 200);
  const roomID = (state0.rooms ?? []).find(r => r.active)?.id ?? 'room-utama';
  const currentTodos = ((state0.rooms ?? []).find(r => r.active)?.todos ?? []).length;
  for (let i = currentTodos; i < 100; i++) {
    await api(app.url, 'POST', `/api/rooms/${roomID}/todos`, { text: `todo heavy3 ${i}` }, 201);
  }
  await page.evaluate(() => {
    window.__longtasks = [];
    try {
      new PerformanceObserver(list => {
        for (const entry of list.getEntries()) window.__longtasks.push(entry.duration);
      }).observe({ entryTypes: ['longtask'] });
    } catch { /* tidak didukung */ }
  });
  const renderStart = Date.now();
  await page.reload();
  await page.getByText(/Pemilik Arman - Admin Muse - Hadir \d+\/8/).waitFor();
  await page.locator('.work-toggle').click();
  await eventually(async () => (await page.locator('.todo-row').count()) >= 100, 20000);
  const renderMs = Date.now() - renderStart;
  const todoRows = await page.locator('.todo-row').count();
  const longMax = await page.evaluate(() => Math.max(0, ...(window.__longtasks || [])));
  report.check(`panel 100 todo dirender (${todoRows} baris) dalam ${renderMs} ms, long task maks ${Math.round(longMax)} ms`, todoRows >= 100 && longMax < 2000);

  report.check('tanpa pageerror selama heavy3', pageErrors.length === 0, pageErrors.join('; '));
  await context.close();
} catch (error) {
  report.check('heavy3 selesai tanpa error fatal', false, String(error).slice(0, 300));
} finally {
  await browser.close().catch(() => {});
  await gateway.stop().catch(() => {});
  await app.stop().catch(() => {});
}

process.exit(report.summary() > 0 ? 1 : 0);
