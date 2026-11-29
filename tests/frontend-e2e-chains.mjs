// E2E + a11y + visual + perf untuk panel Rantai prompt dan SSE
// sesudah login PIN (29 Nov 2026):
// - E2E: buat rantai 3 langkah lewat UI, hapus langkah tengah
//   (regresi key identitas objek: nilai langkah lain tidak bergeser),
//   simpan, jalankan rantai dari UI, hasil tampil di ruang.
// - E2E: PIN dipasang -> login lewat UI -> perubahan state dari API
//   tampil tanpa refresh manual (SSE tersambung ulang sesudah login).
// - a11y: axe pada bagian Rantai prompt (terang + gelap).
// - Visual: baseline pengaturan-rantai (buat: --update).
// - Perf: muatan awal JS+CSS terukur (Chromium saja — unduhan
//   Firefox/WebKit terblokir 403 di VM ini).
// Jalankan: node tests/frontend-e2e-chains.mjs [--update]
import { existsSync, mkdirSync, readFileSync, statSync, writeFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import pixelmatch from '../frontend/node_modules/pixelmatch/index.js';
import { PNG } from '../frontend/node_modules/pngjs/lib/png.js';
import { api, configureMockProvider, eventually, launchBrowser, makeReporter, startApp, startGateway } from './frontend-harness.mjs';

const repo = dirname(dirname(fileURLToPath(import.meta.url)));
const axePath = join(repo, 'frontend', 'node_modules', 'axe-core', 'axe.min.js');
const baselineDir = join(repo, 'tests', 'visual-baselines');
const diffDir = join(repo, 'tests', 'visual-diffs');
mkdirSync(baselineDir, { recursive: true });
mkdirSync(diffDir, { recursive: true });
const update = process.argv.includes('--update');

const report = makeReporter('FRONTEND E2E CHAINS');
const app = await startApp();
const gateway = await startGateway();
const browser = await launchBrowser();

async function axeAudit(page, label, headingText) {
  await page.addStyleTag({ content: '*{animation:none!important;transition:none!important}' }).catch(() => {});
  await page.waitForTimeout(250);
  await page.addScriptTag({ path: axePath });
  const results = await page.evaluate(async (heading) => {
    const root = [...document.querySelectorAll('section.settings-section')]
      .find(s => s.querySelector('h3')?.textContent.includes(heading)) || document;
    const out = await window.axe.run(root, { resultTypes: ['violations'] });
    return out.violations.map(v => ({ id: v.id, impact: v.impact, nodes: v.nodes.length, help: v.help }));
  }, headingText);
  const serious = results.filter(v => v.impact === 'critical' || v.impact === 'serious');
  for (const v of results) console.log(`  axe [${label}] ${v.impact}: ${v.id} (${v.nodes} node) — ${v.help}`);
  report.check(`axe ${label}: tanpa pelanggaran critical/serious`, serious.length === 0, serious.map(v => v.id).join(', '));
}

async function compareScreenshot(page, name) {
  const shot = await page.screenshot({ animations: 'disabled' });
  const baselinePath = join(baselineDir, `${name}.png`);
  if (update || !existsSync(baselinePath)) {
    writeFileSync(baselinePath, shot);
    report.check(`baseline ${name} ${update ? 'diperbarui' : 'dibuat'}`, true);
    return;
  }
  const expected = PNG.sync.read(readFileSync(baselinePath));
  const actual = PNG.sync.read(shot);
  if (expected.width !== actual.width || expected.height !== actual.height) {
    report.check(`visual ${name}`, false, `ukuran berubah ${expected.width}x${expected.height} -> ${actual.width}x${actual.height}`);
    writeFileSync(join(diffDir, `${name}-actual.png`), shot);
    return;
  }
  const diff = new PNG({ width: expected.width, height: expected.height });
  const diffPixels = pixelmatch(expected.data, actual.data, diff.data, expected.width, expected.height, { threshold: 0.1 });
  const ratio = diffPixels / (expected.width * expected.height);
  if (ratio > 0.001) {
    writeFileSync(join(diffDir, `${name}-diff.png`), PNG.sync.write(diff));
    writeFileSync(join(diffDir, `${name}-actual.png`), shot);
  }
  report.check(`visual ${name} (beda ${(ratio * 100).toFixed(3)}%)`, ratio <= 0.001, `diff: tests/visual-diffs/${name}-diff.png`);
}

try {
  await configureMockProvider(app.url, gateway.url, { M01: 'plain', M02: 'sse' });
  const context = await browser.newContext({ viewport: { width: 1280, height: 900 }, reducedMotion: 'reduce', bypassCSP: true });
  const page = await context.newPage();
  const pageErrors = [];
  page.on('pageerror', e => pageErrors.push(e.message));
  page.on('dialog', d => d.accept());

  // Perf: ukur muatan awal JS+CSS yang benar-benar diminta halaman.
  // Tunda prefetch idle halaman (requestIdleCallback di +page.svelte)
  // agar chunk malas tidak ikut terhitung secara acak di VM lambat —
  // anggaran ini hanya untuk muatan boot.
  await page.addInitScript(() => { window.requestIdleCallback = cb => setTimeout(cb, 60000); });
  const initialAssets = new Set();
  page.on('response', res => {
    const url = res.url();
    if (/\.(js|css)(\?|$)/.test(url)) initialAssets.add(new URL(url).pathname);
  });
  const loadStart = Date.now();
  await page.goto(app.url);
  await page.getByText(/Pemilik Arman - Admin Muse - Hadir \d+\/8/).waitFor();
  const loadMs = Date.now() - loadStart;
  let initialBytes = 0;
  for (const pathname of initialAssets) {
    try { initialBytes += statSync(join(repo, 'frontend', 'build', pathname)).size; } catch { /* aset non-file */ }
  }
  const initialKb = Math.round(initialBytes / 1024);
  report.check(`muatan awal JS+CSS ${initialKb} KB < 350 KB (Chromium)`, initialKb < 350);
  console.log(`  [perf] muatan awal ${initialKb} KB dari ${initialAssets.size} aset, siap dalam ${loadMs} ms (Chromium saja; Firefox/WebKit terblokir 403 di VM)`);

  async function openSettings() {
    await page.getByRole('button', { name: 'Pengaturan grup', exact: true }).click();
    await page.locator('#settingsForm').waitFor({ state: 'visible' });
  }
  async function closeSettings() {
    await page.getByRole('button', { name: 'Tutup pengaturan' }).click();
    await eventually(async () => (await page.locator('#settingsForm').isVisible().catch(() => false)) === false);
  }

  // 1. Buat rantai 3 langkah, hapus langkah tengah: nilai langkah
  //    pertama & ketiga tidak boleh bergeser (key identitas objek).
  await openSettings();
  const chainsSection = page.locator('section.settings-section', { has: page.getByRole('heading', { name: 'Rantai prompt' }) });
  await chainsSection.scrollIntoViewIfNeeded();
  await page.getByLabel('Nama rantai').fill('Rantai E2E');
  await page.getByLabel('Kursi langkah 1').selectOption('M01');
  await page.getByLabel('Instruksi langkah 1').fill('instruksi-satu');
  await page.getByRole('button', { name: '+ Langkah' }).click();
  await page.getByLabel('Instruksi langkah 2').fill('instruksi-dua');
  await page.getByRole('button', { name: '+ Langkah' }).click();
  await page.getByLabel('Instruksi langkah 3').fill('instruksi-tiga');
  // Hapus langkah tengah (tombol hapus kedua).
  await page.getByRole('button', { name: 'Hapus langkah' }).nth(1).click();
  const step1 = await page.getByLabel('Instruksi langkah 1').inputValue();
  const step2 = await page.getByLabel('Instruksi langkah 2').inputValue();
  report.check('hapus langkah tengah: nilai langkah lain utuh', step1 === 'instruksi-satu' && step2 === 'instruksi-tiga', `${step1} | ${step2}`);

  // 2. Simpan -> tersimpan di server dengan 2 langkah yang benar.
  await page.getByRole('button', { name: 'Simpan rantai' }).click();
  await page.getByText('Rantai prompt tersimpan.').waitFor();
  const chains = await api(app.url, 'GET', '/api/chains');
  const saved = chains.chains.find(c => c.name === 'Rantai E2E');
  report.check('rantai tersimpan di server (2 langkah)',
    !!saved && saved.steps.length === 2 && saved.steps[0].instruction === 'instruksi-satu' && saved.steps[1].instruction === 'instruksi-tiga',
    JSON.stringify(saved?.steps));

  // 3. Jalankan rantai dari UI -> hasil langkah tampil di ruang.
  await page.getByLabel('Teks awal rantai Rantai E2E').fill('topik uji');
  await page.getByRole('button', { name: 'Jalankan' }).click();
  await page.getByText(/Rantai dijalankan/).waitFor();
  await closeSettings();
  await eventually(async () => {
    const state = await api(app.url, 'GET', '/api/state');
    return state.messages.some(m => m.chainId === saved.id && m.status === 'completed' && m.text.includes('Balasan polos'));
  }, 20000);
  report.check('rantai dijalankan dari UI, hasil langkah selesai di ruang', true);

  // 4. a11y + visual pada bagian Rantai prompt (terang).
  await openSettings();
  await chainsSection.scrollIntoViewIfNeeded();
  await axeAudit(page, 'rantai-terang', 'Rantai prompt');
  await page.waitForTimeout(300);
  await compareScreenshot(page, 'pengaturan-rantai');
  await closeSettings();

  // 5. Tema gelap: axe bagian yang sama.
  await api(app.url, 'POST', '/api/settings', { settings: { darkMode: true } }, 200);
  await page.reload();
  await page.getByText(/Pemilik Arman - Admin Muse - Hadir \d+\/8/).waitFor();
  await openSettings();
  await chainsSection.scrollIntoViewIfNeeded();
  await axeAudit(page, 'rantai-gelap', 'Rantai prompt');
  await closeSettings();
  await api(app.url, 'POST', '/api/settings', { settings: { darkMode: false } }, 200);

  // 6. PIN -> login lewat UI -> SSE hidup: pesan dari sesi lain
  //    tampil tanpa refresh manual. App terpisah agar gerbang PIN
  //    tidak mengganggu alur di atas.
  const pinApp = await startApp();
  const pinGateway = await startGateway();
  try {
    await configureMockProvider(pinApp.url, pinGateway.url, { M01: 'plain' });
    const pinPage = await context.newPage();
    pinPage.on('pageerror', e => pageErrors.push(e.message));
    await pinPage.goto(pinApp.url);
    await pinPage.getByText(/Pemilik Arman - Admin Muse - Hadir \d+\/8/).waitFor();
    await pinPage.getByRole('button', { name: 'Pengaturan grup', exact: true }).click();
    await pinPage.locator('#settingsForm').waitFor({ state: 'visible' });
    await pinPage.getByPlaceholder('4–64 karakter').fill('1234');
    await pinPage.getByRole('button', { name: 'Pasang PIN', exact: true }).click();
    await pinPage.getByText('PIN tersimpan.').waitFor();
    await pinPage.getByRole('button', { name: 'Tutup pengaturan' }).click();

    const fresh = await browser.newContext({ viewport: { width: 1280, height: 900 }, bypassCSP: true });
    const loginPage = await fresh.newPage();
    loginPage.on('pageerror', e => pageErrors.push(e.message));
    await loginPage.goto(pinApp.url);
    await loginPage.locator('.login-card').waitFor({ state: 'visible' });
    await loginPage.locator('.login-card input[type="password"]').fill('1234');
    await loginPage.getByRole('button', { name: 'Masuk', exact: true }).click();
    await loginPage.getByText(/Pemilik Arman - Admin Muse - Hadir \d+\/8/).waitFor({ timeout: 15000 });
    report.check('login PIN lewat UI berhasil', true);
    // Beri waktu SSE tersambung ulang sesudah login, lalu kirim pesan
    // dari sesi pertama: harus tampil di sesi kedua tanpa reload.
    await loginPage.waitForTimeout(2500);
    const composer = pinPage.getByRole('textbox', { name: 'Pesan untuk grup' });
    await composer.fill('pesan-sse-sesudah-login');
    await composer.press('Enter');
    await loginPage.getByText('pesan-sse-sesudah-login').waitFor({ timeout: 10000 });
    report.check('perubahan state tampil tanpa refresh sesudah login (SSE tersambung ulang)', true);
    await fresh.close();
    await pinPage.close();
  } finally {
    await pinGateway.stop();
    await pinApp.stop();
  }

  report.check('tanpa pageerror selama E2E chains', pageErrors.length === 0, pageErrors.join('; '));
} finally {
  await browser.close();
  await gateway.stop();
  await app.stop();
}
process.exit(report.summary() > 0 ? 1 : 0);
