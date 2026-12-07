// E2E target sentuh mobile (7 Des 2026, fitur #39): semua target
// interaktif yang terlihat di viewport 390x844 berukuran >= 28px.
// Regresi audit UI 6 Des 2026: 7 target < 28px di sekitar pesan —
// tombol nilai (👍/👎), pil reaksi, tautan sebutan, ringkasan kartu
// tool/rollout, item tersemat, pin ruang.
// Jalankan: node tests/frontend-e2e-touch-targets.mjs
import { api, configureMockProvider, eventually, launchBrowser, makeReporter, startApp, startGateway } from './frontend-harness.mjs';

const report = makeReporter('FRONTEND E2E TARGET SENTUH');
const app = await startApp();
const gateway = await startGateway();
const browser = await launchBrowser();

// Ukur semua elemen interaktif yang tampil (rect > 0, tidak display:none).
async function sweep(page) {
  return page.evaluate(() => {
    const els = [...document.querySelectorAll('button, a[href], input, select, textarea, summary, [role="button"]')];
    const out = [];
    for (const el of els) {
      const r = el.getBoundingClientRect();
      if (r.width === 0 || r.height === 0) continue;
      const cs = getComputedStyle(el);
      if (cs.display === 'none' || cs.visibility === 'hidden') continue;
      const label = el.getAttribute('aria-label') || (el.textContent || '').trim().slice(0, 32) || el.tagName;
      const cls = (el.className && el.className.baseVal !== undefined ? el.className.baseVal : el.className || '').toString().split(' ')[0];
      out.push({ tag: el.tagName.toLowerCase(), cls, label, w: r.width, h: r.height });
    }
    return out;
  });
}

function smallList(measured) {
  return measured.filter(e => e.w < 28 || e.h < 28)
    .map(e => `${e.w.toFixed(1)}x${e.h.toFixed(1)} <${e.tag} class=${e.cls}> ${e.label}`);
}

try {
  await configureMockProvider(app.url, gateway.url, { M01: 'plain', M04: 'toolcode' });
  await api(app.url, 'POST', '/api/settings', { settings: { integratorSeat: 'M10' } }, 200);
  const context = await browser.newContext({ viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true });
  const page = await context.newPage();
  page.on('dialog', d => d.accept());
  const pageErrors = [];
  page.on('pageerror', e => pageErrors.push(e.message));
  await page.goto(app.url);
  await page.getByText(/Pemilik Arman - Admin Muse - Hadir \d+\/8/).waitFor();
  const composer = page.getByRole('textbox', { name: 'Pesan untuk grup' });

  // Pesan pemilik + balasan kursi (ada tautan sebutan @Plamo di teks).
  await composer.fill('@Plamo halo uji');
  await composer.press('Enter');
  await page.getByText('Balasan polos', { exact: true }).waitFor({ timeout: 20000 });

  const seatMessage = page.locator('.message').filter({ hasText: 'Balasan polos' }).first();

  // Reaksi -> pil reaksi muncul.
  await seatMessage.hover();
  await seatMessage.getByRole('button', { name: 'Beri reaksi' }).click();
  await page.locator('.emoji-picker [role="menuitem"]').first().click();
  await eventually(async () => (await page.locator('.reaction-pill').count()) > 0, 10000);

  // Semat -> item tersemat muncul di PinnedBar.
  await seatMessage.hover();
  await seatMessage.getByRole('button', { name: /Sematkan pesan/ }).click();
  await eventually(async () => (await page.locator('.pinned-item').count()) > 0, 10000);

  // Balas -> blok kutipan muncul.
  await seatMessage.hover();
  await seatMessage.getByRole('button', { name: 'Balas pesan' }).click();
  await page.locator('.reply-chip').waitFor();
  await composer.fill('setuju');
  await composer.press('Enter');
  await page.locator('.quote-block').first().waitFor({ timeout: 20000 });

  // Toolcode -> setujui -> kartu tool + ringkasan rollout muncul.
  await composer.fill('@Deepseek jalankan kode');
  await composer.press('Enter');
  const banner = page.locator('.approval-banner');
  await banner.waitFor({ state: 'visible', timeout: 20000 });
  await banner.getByRole('button', { name: /Setujui & jalankan/ }).first().click();
  await eventually(async () => (await page.locator('.tool-card').count()) > 0, 30000);

  // Buka pemilih emoji agar tombolnya ikut terukur.
  const ownMsg = page.locator('.message-owner').first();
  await ownMsg.hover();
  await ownMsg.getByRole('button', { name: 'Beri reaksi' }).click();
  await page.locator('.emoji-picker').waitFor();

  // 1. Sapuan penuh mobile: tidak ada target < 28px.
  const measured = await sweep(page);
  const small = smallList(measured);
  report.check('mobile: semua target interaktif terlihat >= 28px', small.length === 0, small.join(' | ') || `${measured.length} target terukur`);

  // 2. Ketujuh target yang dulu < 28px, disebut satu per satu.
  const byClass = (cls) => measured.filter(e => e.cls === cls);
  const minBox = (list) => list.length > 0 && list.every(e => e.w >= 28 && e.h >= 28);
  const fmt = (list) => list.map(e => `${e.w.toFixed(1)}x${e.h.toFixed(1)}`).join(', ');
  const rating = byClass('rating-button');
  report.check('tombol nilai 👍/👎 >= 28px', minBox(rating), fmt(rating));
  const pills = byClass('reaction-pill');
  report.check('pil reaksi >= 28px', minBox(pills), fmt(pills));
  const mentions = byClass('mention-link');
  report.check('tautan sebutan >= 28px', minBox(mentions), fmt(mentions));
  const summaries = measured.filter(e => e.tag === 'summary');
  report.check('ringkasan kartu tool/rollout >= 28px', minBox(summaries), fmt(summaries));
  const pinned = byClass('pinned-item');
  report.check('item tersemat >= 28px', minBox(pinned), fmt(pinned));
  const pins = byClass('room-pin');
  report.check('pin ruang >= 28px', minBox(pins), fmt(pins));
  const actions = byClass('msg-action');
  report.check('tombol aksi pesan >= 28px', minBox(actions), fmt(actions));

  // 3. Mode ubah pesan: tombol Batal/Simpan >= 28px.
  await page.keyboard.press('Escape');
  await ownMsg.hover();
  await ownMsg.getByRole('button', { name: 'Ubah pesan', exact: true }).click();
  await page.locator('.edit-area').waitFor();
  const editBtns = await page.evaluate(() => [...document.querySelectorAll('.edit-area button')].map(b => {
    const r = b.getBoundingClientRect();
    return { label: (b.textContent || '').trim(), w: r.width, h: r.height };
  }));
  report.check('tombol ubah pesan >= 28px', editBtns.length === 2 && editBtns.every(b => b.w >= 28 && b.h >= 28), JSON.stringify(editBtns));
  await page.locator('.edit-area').getByRole('button', { name: 'Batal', exact: true }).click();

  // 4. Desktop tidak berubah: target yang sama tetap >= 28px.
  await page.setViewportSize({ width: 1280, height: 800 });
  await page.waitForTimeout(300);
  const desk = await sweep(page);
  const deskSmall = smallList(desk);
  report.check('desktop: semua target interaktif terlihat >= 28px', deskSmall.length === 0, deskSmall.join(' | ') || `${desk.length} target terukur`);
  const deskActions = desk.filter(e => e.cls === 'msg-action');
  report.check('desktop: tombol aksi pesan tetap 38px', deskActions.length > 0 && deskActions.every(e => e.w === 38 && e.h === 38), deskActions.map(e => `${e.w.toFixed(1)}x${e.h.toFixed(1)}`).join(', '));

  report.check('tanpa pageerror', pageErrors.length === 0, pageErrors.join(' | '));
} finally {
  await browser.close().catch(() => {});
  await gateway.stop().catch(() => {});
  await app.stop().catch(() => {});
}
process.exit(report.summary() ? 1 : 0);
