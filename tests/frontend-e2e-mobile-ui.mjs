// E2E UI mobile (30 Nov 2026): di viewport 390x844 semua tombol aksi
// komposer terjangkau (wrap, tanpa geser horizontal tersembunyi) dan kartu
// persetujuan menampilkan kode + kedua tombol utuh di dalam viewport.
// Regresi keluhan Arman: UI mobile tidak sama dengan laptop (tombol hilang,
// kartu persetujuan terpotong).
// Jalankan: node tests/frontend-e2e-mobile-ui.mjs
import { api, configureMockProvider, eventually, launchBrowser, makeReporter, startApp, startGateway } from './frontend-harness.mjs';

const report = makeReporter('FRONTEND E2E MOBILE UI');
const app = await startApp();
const gateway = await startGateway();
const browser = await launchBrowser();

const CHIP_IDS = ['mentionButton', 'progressButton', 'voteButton', 'scheduleButton', 'debateButton', 'abTestButton', 'imageButton', 'uploadImageButton', 'uploadFileButton'];

try {
  await configureMockProvider(app.url, gateway.url, { M01: 'plain', M02: 'sse', M10: 'array', M04: 'toolcode' });
  await api(app.url, 'POST', '/api/settings', { settings: { integratorSeat: 'M10' } }, 200);
  const context = await browser.newContext({ viewport: { width: 390, height: 844 } });
  const page = await context.newPage();
  page.on('dialog', d => d.accept());
  const pageErrors = [];
  page.on('pageerror', e => pageErrors.push(e.message));
  await page.goto(app.url);
  await page.getByText(/Pemilik Arman - Admin Muse - Hadir \d+\/8/).waitFor();

  // 1. Semua tombol aksi terlihat utuh di lebar 390 tanpa scroll horizontal.
  const chips = await page.evaluate((ids) => ids.map(id => {
    const el = document.getElementById(id);
    if (!el) return { id, found: false };
    const r = el.getBoundingClientRect();
    return { id, found: true, x: r.x, y: r.y, w: r.width, h: r.height, visible: r.width > 0 && r.height > 0 };
  }), CHIP_IDS);
  const allFound = chips.every(c => c.found && c.visible);
  report.check('semua 9 tombol aksi ada + terlihat di mobile', allFound, JSON.stringify(chips.filter(c => !c.found || !c.visible)));
  const withinWidth = chips.every(c => c.x >= 0 && c.x + c.w <= 390.5);
  report.check('semua tombol aksi utuh di dalam lebar 390', withinWidth, JSON.stringify(chips.filter(c => !(c.x >= 0 && c.x + c.w <= 390.5))));
  const noHScroll = await page.evaluate(() => {
    const el = document.querySelector('.action-chips');
    return el && el.scrollWidth <= el.clientWidth + 1;
  });
  report.check('baris tombol tidak butuh geser horizontal (wrap)', noHScroll === true);

  // 2. Kartu persetujuan utuh: kode + Tolak + Setujui di dalam viewport.
  const composer = page.getByRole('textbox', { name: 'Pesan untuk grup' });
  await composer.fill('@Deepseek jalankan kode');
  await composer.press('Enter');
  const banner = page.locator('.approval-banner');
  await banner.waitFor({ state: 'visible', timeout: 20000 });
  const codeVisible = await banner.locator('.approval-code').isVisible();
  report.check('blok kode persetujuan terlihat di mobile', codeVisible);
  const codeText = await banner.locator('.approval-code').innerText();
  report.check('isi kode persetujuan tampil', /os\.system/.test(codeText), codeText.slice(0, 80));
  for (const name of [/Tolak/, /Setujui & jalankan/]) {
    const btn = banner.getByRole('button', { name }).first();
    const box = await btn.boundingBox();
    report.check(`tombol ${name} utuh di dalam viewport 844`, !!box && box.y >= 0 && box.y + box.height <= 844.5, JSON.stringify(box));
  }
  const bannerBox = await banner.boundingBox();
  report.check('tinggi kartu persetujuan <= 50dvh (+toleransi)', !!bannerBox && bannerBox.height <= 844 * 0.5 + 24, JSON.stringify(bannerBox));

  // 3. Tolak berfungsi dari mobile.
  await banner.getByRole('button', { name: /Tolak/ }).first().click();
  await eventually(async () => (await page.locator('.approval-banner').count()) === 0, 15000);
  report.check('klik Tolak menutup kartu persetujuan', true);

  // 4. Desktop tidak berubah: tombol satu baris di 1280.
  await page.setViewportSize({ width: 1280, height: 800 });
  await page.waitForTimeout(300);
  const deskChips = await page.evaluate((ids) => ids.map(id => {
    const el = document.getElementById(id);
    const r = el?.getBoundingClientRect();
    return r ? { id, y: Math.round(r.y), visible: r.width > 0 } : { id, y: -1, visible: false };
  }), CHIP_IDS);
  const sameRow = deskChips.every(c => c.visible && Math.abs(c.y - deskChips[0].y) <= 2);
  report.check('desktop: tombol tetap satu baris', sameRow, JSON.stringify(deskChips));

  report.check('tanpa pageerror', pageErrors.length === 0, pageErrors.join(' | '));
} finally {
  await browser.close().catch(() => {});
  await gateway.stop().catch(() => {});
  await app.stop().catch(() => {});
}
process.exit(report.summary() ? 1 : 0);
