// E2E frontend: notifikasi desktop (fitur #24) — banner Notification +
// bunyi WebAudio saat kursi selesai membalas, kursi error, dan persetujuan
// menunggu; diam saat tab fokus. Izin disimulasikan: Notification dan
// AudioContext di-stub lewat addInitScript (mencatat banner + nada),
// izin context Playwright 'notifications' juga diberikan. Tab tersembunyi
// disimulasikan dengan menimpa visibilityState/hidden/hasFocus.
// Jalankan: node tests/frontend-e2e-desktop-notify.mjs
import { api, configureMockProvider, eventually, launchBrowser, makeReporter, startApp, startGateway } from './frontend-harness.mjs';

const report = makeReporter('FRONTEND E2E DESKTOP NOTIFY');
const app = await startApp({});
const gateway = await startGateway();
const browser = await launchBrowser();

try {
  await configureMockProvider(app.url, gateway.url, { M01: 'plain', M02: 'sse', M10: 'array' });
  const context = await browser.newContext({ permissions: ['notifications'], viewport: { width: 1280, height: 800 } });
  const page = await context.newPage();
  const pageErrors = [];
  page.on('pageerror', e => pageErrors.push(e.message));
  await page.addInitScript(() => {
    try { localStorage.setItem('musehood-notify', '1'); } catch { /* penyimpanan tidak tersedia */ }
    window.__notifications = [];
    window.__tones = [];
    window.Notification = class {
      static permission = 'granted';
      static requestPermission = async () => 'granted';
      constructor(title, opts) { window.__notifications.push({ title, body: opts?.body, tag: opts?.tag }); }
    };
    window.AudioContext = class {
      constructor() { this.currentTime = 0; this.destination = {}; this.state = 'running'; }
      resume() { return Promise.resolve(); }
      createOscillator() {
        const osc = { type: '', _freq: 0, frequency: { setValueAtTime: (v) => { osc._freq = v; } }, connect() {}, start() { window.__tones.push(osc._freq); }, stop() {} };
        return osc;
      }
      createGain() { return { gain: { setValueAtTime() {}, exponentialRampToValueAtTime() {} }, connect() {} }; }
    };
  });
  await page.goto(app.url);
  await page.getByText(/Pemilik Arman - Admin Muse - Hadir \d+\/8/).waitFor();
  const composer = page.getByRole('textbox', { name: 'Pesan untuk grup' });
  const notes = () => page.evaluate(() => window.__notifications);
  const tones = () => page.evaluate(() => window.__tones);

  // 1. Tab fokus: balasan selesai tampil di chat, tanpa banner/bunyi.
  await composer.fill('@Plamo halo fokus');
  await composer.press('Enter');
  await page.getByText('Balasan polos', { exact: true }).waitFor();
  report.check('tab fokus: balasan tampil tanpa banner', (await notes()).length === 0);
  report.check('tab fokus: balasan tampil tanpa bunyi', (await tones()).length === 0);

  // 2. Tab tersembunyi (simulasi): balasan selesai -> banner + bunyi naik.
  await page.evaluate(() => {
    Object.defineProperty(document, 'visibilityState', { get: () => 'hidden', configurable: true });
    Object.defineProperty(document, 'hidden', { get: () => true, configurable: true });
    document.hasFocus = () => false;
  });
  report.check('simulasi tab tersembunyi aktif', await page.evaluate(() => document.hidden === true));
  await composer.fill('@Plamo halo sembunyi');
  await composer.press('Enter');
  await page.getByText('Balasan polos', { exact: true }).last().waitFor();
  const doneNote = await eventually(async () => {
    const list = await notes();
    return list.find(n => /membalas/.test(n.title));
  }, 10000).catch(() => null);
  report.check('tab tersembunyi: banner kursi selesai muncul', doneNote?.title === 'Plamo membalas');
  const doneTones = await tones();
  report.check('tab tersembunyi: bunyi selesai naik 660->880', doneTones.includes(660) && doneTones.includes(880), `tones=${doneTones.join(',')}`);

  // 3. Persetujuan menunggu: banner + bunyi persetujuan.
  await api(app.url, 'POST', '/api/settings', { seats: [{ code: 'M01', model: 'toolcode' }] }, 200);
  await composer.fill('@Plamo jalankan kode uji');
  await composer.press('Enter');
  await page.getByRole('button', { name: 'Setujui' }).waitFor({ timeout: 15000 });
  const apprNote = await eventually(async () => {
    const list = await notes();
    return list.find(n => n.title === 'Persetujuan menunggu');
  }, 10000).catch(() => null);
  report.check('persetujuan: banner menunggu muncul', apprNote?.body?.includes('Plamo') === true, JSON.stringify(apprNote));
  const apprTones = await tones();
  report.check('persetujuan: bunyi dua ketuk 523', apprTones.filter(f => f === 523).length >= 2, `tones=${apprTones.join(',')}`);
  await page.getByRole('button', { name: 'Tolak' }).click();
  await page.getByText('Kode selesai diproses.', { exact: true }).waitFor({ timeout: 15000 });

  // 4. Kursi error: banner + bunyi error.
  await api(app.url, 'POST', '/api/settings', { seats: [{ code: 'M01', model: 'denied' }] }, 200);
  await composer.fill('@Plamo halo error');
  await composer.press('Enter');
  const errState = await eventually(async () => {
    const state = await api(app.url, 'GET', '/api/state');
    return state.messages.find(m => m.seat === 'M01' && m.status === 'error');
  }, 15000).catch(() => null);
  report.check('kursi error tercatat di state', errState != null);
  const errNote = await eventually(async () => {
    const list = await notes();
    return list.find(n => /gagal membalas/.test(n.title));
  }, 10000).catch(() => null);
  report.check('error: banner gagal membalas muncul', errNote?.title === 'Plamo gagal membalas');
  const errTones = await tones();
  report.check('error: bunyi turun 330->220', errTones.includes(330) && errTones.includes(220), `tones=${errTones.join(',')}`);

  // 5. Saklar di Pengaturan mencerminkan pilihan lokal (nyala).
  await page.getByRole('button', { name: 'Pengaturan grup', exact: true }).click();
  await page.locator('#settingsForm').waitFor({ state: 'visible' });
  report.check('saklar notifikasi di Pengaturan nyala', await page.locator('#notifyEnabled').isChecked());
  await page.getByRole('button', { name: 'Tutup pengaturan' }).click();

  report.check('tanpa pageerror selama E2E', pageErrors.length === 0, pageErrors.join('; '));
} finally {
  await browser.close();
  await gateway.stop();
  await app.stop();
}
process.exit(report.summary() > 0 ? 1 : 0);
