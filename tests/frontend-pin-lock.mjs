// E2E kunci PIN: tanpa PIN halaman langsung masuk dan tombol Kunci
// tidak tampil; sesudah PIN dipasang, refresh mengunci lagi, tombol
// Kunci mengunci seketika, dan login ulang membuka.
// Jalankan: node tests/frontend-pin-lock.mjs
import { api, eventually, launchBrowser, makeReporter, startApp } from './frontend-harness.mjs';

const report = makeReporter('FRONTEND PIN LOCK');
const app = await startApp();
const browser = await launchBrowser();

try {
  const page = await browser.newPage({ viewport: { width: 1280, height: 800 } });
  const pageErrors = [];
  page.on('pageerror', e => pageErrors.push(e.message));
  await page.goto(app.url);
  await page.locator('#groupName').waitFor();

  // Tanpa PIN: langsung masuk, tidak ada layar PIN, tidak ada tombol Kunci.
  report.check('tanpa PIN: halaman utama langsung tampil', await page.locator('.login-screen').count() === 0);
  report.check('tanpa PIN: tombol Kunci tidak tampil', await page.locator('#lockApp').count() === 0);

  // Pasang PIN lewat API (instance uji, bukan produksi).
  const set = await api(app.url, 'POST', '/api/pin', { pin: '2468' });
  report.check('pasang PIN via API berhasil', set.ok === true && set.hasPin === true);

  // Refresh sesudah PIN dipasang: terkunci (sesi halaman hilang).
  await page.reload();
  await page.locator('.login-screen').waitFor();
  report.check('refresh sesudah PIN dipasang: layar PIN tampil', true);
  report.check('terkunci: header aplikasi tidak tampil', await page.locator('#groupName').count() === 0);

  // PIN salah ditolak, tetap terkunci.
  await page.locator('.login-card input[type=password]').fill('0000');
  await page.locator('.login-card button[type=submit]').click();
  await eventually(async () => (await page.locator('.login-screen').count()) === 1);
  report.check('PIN salah: tetap terkunci', true);

  // Login benar: masuk, tombol Kunci tampil.
  await page.locator('.login-card input[type=password]').fill('2468');
  await page.locator('.login-card button[type=submit]').click();
  await page.locator('#groupName').waitFor();
  report.check('login benar: masuk aplikasi', true);
  report.check('PIN aktif: tombol Kunci tampil', await page.locator('#lockApp').count() === 1);

  // Refresh lagi: terkunci lagi walau cookie sesi masih ada.
  await page.reload();
  await page.locator('.login-screen').waitFor();
  report.check('refresh sesudah login: terkunci lagi', true);

  // Login lagi lalu tombol Kunci: terkunci seketika.
  await page.locator('.login-card input[type=password]').fill('2468');
  await page.locator('.login-card button[type=submit]').click();
  await page.locator('#lockApp').waitFor();
  await page.locator('#lockApp').click();
  await page.locator('.login-screen').waitFor();
  report.check('tombol Kunci: terkunci seketika', true);

  report.check('tidak ada error halaman', pageErrors.length === 0, pageErrors.join('; '));
} finally {
  await browser.close();
  await app.stop();
}
process.exit(report.summary() ? 1 : 0);
