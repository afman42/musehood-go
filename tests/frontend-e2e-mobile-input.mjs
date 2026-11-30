// E2E input mobile (30 Nov 2026): tap input tidak melompat, tap di luar
// input tidak menutup keyboard/fokus, dan sesudah kirim pesan input
// tetap fokus. Regresi keluhan Arman: "ketika tap ke input langsung
// keatas dan ketika tap diluar input langsung ketutup. Dan ketika
// mengirim pesan input ketutup".
// Keyboard virtual disimulasikan dengan menyusutkan viewport
// (844 -> 500); Chromium headless tidak punya keyboard sungguhan,
// jadi yang diverifikasi adalah mekanisme fokus + sinkronisasi
// visualViewport yang membuat keyboard nyata tetap terbuka.
// Jalankan: node tests/frontend-e2e-mobile-input.mjs
import { configureMockProvider, eventually, launchBrowser, makeReporter, startApp, startGateway } from './frontend-harness.mjs';

const report = makeReporter('FRONTEND E2E MOBILE INPUT');
const app = await startApp();
const gateway = await startGateway();
const browser = await launchBrowser();

try {
  await configureMockProvider(app.url, gateway.url, { M01: 'plain' });
  const context = await browser.newContext({ viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true });
  const page = await context.newPage();
  page.on('dialog', d => d.accept());
  const pageErrors = [];
  page.on('pageerror', e => pageErrors.push(e.message));
  await page.goto(app.url);
  await page.getByText(/Pemilik Arman - Admin Muse - Hadir \d+\/8/).waitFor();

  // Hitung blur textarea sejak awal: blur = keyboard tertutup di HP nyata.
  await page.evaluate(() => {
    window.__blurCount = 0;
    document.getElementById('messageInput').addEventListener('blur', () => { window.__blurCount++; });
  });
  const state = () => page.evaluate(() => {
    const msgs = document.querySelector('.messages');
    const composer = document.querySelector('.composer-area').getBoundingClientRect();
    const chips = document.querySelector('.action-chips').getBoundingClientRect();
    return {
      active: document.activeElement?.id || document.activeElement?.tagName,
      blur: window.__blurCount,
      scrollY: window.scrollY,
      appHeightVar: document.documentElement.style.getPropertyValue('--app-height'),
      composerBottom: Math.round(composer.bottom),
      chipsHeight: Math.round(chips.height),
      msgsClientH: msgs.clientHeight,
      msgsAtBottom: msgs.scrollHeight - msgs.scrollTop - msgs.clientHeight < 2,
    };
  });

  // 1. Tap input: fokus masuk, halaman tidak melompat (scrollY tetap 0).
  await page.tap('#messageInput');
  await page.waitForTimeout(300);
  let s = await state();
  report.check('tap input: textarea fokus', s.active === 'messageInput', JSON.stringify(s));
  report.check('tap input: halaman tidak melompat (scrollY 0)', s.scrollY === 0, JSON.stringify(s));

  // 2. Keyboard terbuka (simulasi viewport menyusut): .app mengikuti
  //    visualViewport, komposer tetap di dalam viewport, daftar pesan
  //    yang tadinya di bawah tetap menempel di bawah, komposer ringkas.
  await page.evaluate(() => { const m = document.querySelector('.messages'); m.scrollTop = m.scrollHeight; });
  await page.setViewportSize({ width: 390, height: 500 });
  await page.waitForTimeout(400);
  s = await state();
  report.check('keyboard terbuka: --app-height mengikuti visualViewport (500px)', s.appHeightVar === '500px', JSON.stringify(s));
  report.check('keyboard terbuka: komposer utuh di dalam viewport', s.composerBottom <= 500.5, JSON.stringify(s));
  report.check('keyboard terbuka: daftar pesan tetap menempel di bawah', s.msgsAtBottom, JSON.stringify(s));
  report.check('keyboard terbuka: tombol aksi ringkas satu baris', s.chipsHeight < 60, JSON.stringify(s));
  report.check('keyboard terbuka: area pesan tidak terhimpit habis (>80px)', s.msgsClientH > 80, JSON.stringify(s));
  report.check('keyboard terbuka: fokus tidak hilang', s.active === 'messageInput' && s.blur === 0, JSON.stringify(s));

  // 3. Tap di luar input (area pesan non-interaktif): fokus/keyboard tetap.
  //    Titik tap di padding bawah daftar pesan (bukan tombol saran empty-state).
  const msgsBox = await page.locator('.messages').boundingBox();
  await page.tap('.messages', { position: { x: 12, y: msgsBox.height - 8 } });
  await page.waitForTimeout(300);
  s = await state();
  report.check('tap area pesan: fokus tetap di textarea (tanpa blur)', s.active === 'messageInput' && s.blur === 0, JSON.stringify(s));

  // 4. Ketik + tap tombol kirim: pesan terkirim, input tetap fokus.
  await page.keyboard.type('halo dari tes input mobile');
  await page.tap('#sendButton');
  await eventually(async () => (await page.locator('.message-owner').filter({ hasText: 'halo dari tes input mobile' }).count()) > 0, 15000);
  report.check('tap tombol kirim: pesan terkirim', true);
  await page.waitForTimeout(500);
  s = await state();
  report.check('sesudah kirim: input tetap fokus untuk pesan berikutnya', s.active === 'messageInput', JSON.stringify(s));
  report.check('sesudah kirim: tidak ada blur selama pengiriman', s.blur === 0, JSON.stringify(s));
  const cleared = await page.evaluate(() => document.getElementById('messageInput').value);
  report.check('sesudah kirim: textarea kosong', cleared === '', JSON.stringify(cleared));

  // 5. Keyboard tertutup lagi (viewport pulih): tinggi .app ikut pulih.
  await page.setViewportSize({ width: 390, height: 844 });
  await page.waitForTimeout(400);
  s = await state();
  report.check('viewport pulih: --app-height kembali 844px', s.appHeightVar === '844px', JSON.stringify(s));

  report.check('tanpa pageerror', pageErrors.length === 0, pageErrors.join(' | '));
} finally {
  await browser.close().catch(() => {});
  await gateway.stop().catch(() => {});
  await app.stop().catch(() => {});
}
process.exit(report.summary() ? 1 : 0);
