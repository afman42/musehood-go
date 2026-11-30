// E2E UI mobile (30 Nov 2026): di viewport 390x844 tombol aksi komposer
// satu baris ringkas yang bisa digeser (semua terjangkau), textarea pendek,
// daftar pesan dominan, dan kartu persetujuan menampilkan kode + kedua
// tombol utuh di dalam viewport.
// Regresi keluhan Arman: (1) tombol hilang + kartu persetujuan terpotong;
// (2) 20:16 tombol wrap 3 baris besar menenggelamkan daftar pesan.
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
  const context = await browser.newContext({ viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true });
  const page = await context.newPage();
  page.on('dialog', d => d.accept());
  const pageErrors = [];
  page.on('pageerror', e => pageErrors.push(e.message));
  await page.goto(app.url);
  await page.getByText(/Pemilik Arman - Admin Muse - Hadir \d+\/8/).waitFor();

  // 1. Tombol aksi: satu baris ringkas yang bisa digeser; semua terjangkau.
  const chips = await page.evaluate((ids) => ids.map(id => {
    const el = document.getElementById(id);
    if (!el) return { id, found: false };
    const r = el.getBoundingClientRect();
    return { id, found: true, x: r.x, y: r.y, w: r.width, h: r.height, visible: r.width > 0 && r.height > 0 };
  }), CHIP_IDS);
  const allFound = chips.every(c => c.found && c.visible);
  report.check('semua 9 tombol aksi ada di mobile', allFound, JSON.stringify(chips.filter(c => !c.found || !c.visible)));
  const oneRow = chips.every(c => Math.abs(c.y - chips[0].y) <= 2);
  report.check('tombol aksi satu baris (tidak wrap 3 baris)', oneRow, JSON.stringify(chips.map(c => Math.round(c.y))));
  const touchOk = chips.every(c => c.h >= 43.5);
  report.check('target sentuh tombol aksi >= 44px', touchOk, JSON.stringify(chips.map(c => Math.round(c.h))));
  const rowInfo = await page.evaluate(() => {
    const el = document.querySelector('.action-chips');
    const msg = document.querySelector('.messages');
    const area = document.querySelector('.composer-area');
    const hint = document.querySelector('.composer-hint');
    return {
      scrollable: !!el && el.scrollWidth > el.clientWidth + 1,
      rowH: el ? el.getBoundingClientRect().height : 0,
      msgH: msg ? msg.getBoundingClientRect().height : 0,
      areaH: area ? area.getBoundingClientRect().height : 0,
      hintHidden: !hint || getComputedStyle(hint).display === 'none',
    };
  });
  report.check('baris tombol bisa digeser horizontal', rowInfo.scrollable === true, JSON.stringify(rowInfo));
  report.check('tinggi baris tombol <= 56px (satu baris)', rowInfo.rowH > 0 && rowInfo.rowH <= 56, JSON.stringify(rowInfo));
  report.check('daftar pesan lebih tinggi dari area komposer', rowInfo.msgH > rowInfo.areaH, JSON.stringify(rowInfo));
  report.check('petunjuk keyboard disembunyikan di mobile', rowInfo.hintHidden === true);
  // Setiap chip bisa digeser masuk viewport dan diklik.
  for (const id of CHIP_IDS) {
    const ok = await page.evaluate((chipId) => {
      const el = document.getElementById(chipId);
      el.scrollIntoView({ inline: 'center', block: 'nearest' });
      const r = el.getBoundingClientRect();
      return r.x >= -1 && r.x + r.width <= 391;
    }, id);
    report.check(`chip ${id} terjangkau dengan geser`, ok === true);
  }
  await page.evaluate(() => { document.querySelector('.action-chips').scrollLeft = 0; });

  // 1b. Textarea pendek di mobile: awal <= 48px, tumbuh maks 96px.
  const composer = page.getByRole('textbox', { name: 'Pesan untuk grup' });
  const taStart = await composer.evaluate(el => el.getBoundingClientRect().height);
  report.check('textarea awal pendek di mobile (<= 48px)', taStart <= 48, String(taStart));
  await composer.fill('baris satu\nbaris dua\nbaris tiga\nbaris empat\nbaris lima\nbaris enam');
  const taGrown = await composer.evaluate(el => el.getBoundingClientRect().height);
  report.check('textarea tumbuh maks 96px di mobile', taGrown <= 97, String(taGrown));
  await composer.fill('');

  // 2. Kartu persetujuan utuh: kode + Tolak + Setujui di dalam viewport.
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
