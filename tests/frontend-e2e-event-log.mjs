// E2E panel Log Proses (fitur #8): pencarian teks bebas, filter
// level, paginasi dengan total, dan ekspor JSONL/CSV terfilter.
// Jalankan: node tests/frontend-e2e-event-log.mjs
import { appendFileSync, mkdirSync, readFileSync } from 'node:fs';
import { join } from 'node:path';
import { eventually, launchBrowser, makeReporter, startApp } from './frontend-harness.mjs';

const report = makeReporter('FRONTEND E2E EVENT LOG');
const app = await startApp();
const browser = await launchBrowser();

try {
  const page = await browser.newPage({ viewport: { width: 1280, height: 900 } });
  const pageErrors = [];
  page.on('pageerror', e => pageErrors.push(e.message));
  await page.goto(app.url);
  await page.getByText(/Pemilik Arman - Admin Muse - Hadir \d+\/8/).waitFor();

  // Isi file log hari ini langsung (server membaca file segar tiap
  // permintaan): 5 entri dengan jenis/level/ringkasan yang berbeda.
  // Tanggal lokal, sama seperti penamaan file di server.
  const now = new Date();
  const today = `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, '0')}-${String(now.getDate()).padStart(2, '0')}`;
  const logDir = join(app.dir, 'runtime', 'logs');
  mkdirSync(logDir, { recursive: true });
  // Urutan tulis meniru waktu nyata (lama dulu): 7 entri isi 07:00–07:06
  // lalu 5 entri bernama 08:00–08:04, agar "terbaru dulu" = urutan balik
  // file. Total 12 isi + 1 entri "server mulai" = 13.
  const seeded = [
    ...Array.from({ length: 7 }, (_, i) => ({ time: `${today}T07:0${i}:00Z`, kind: 'tool', seatCode: 'M01', seatName: 'Plamo', summary: `entri isi ${i + 1}`, ok: true })),
    { time: `${today}T08:00:00Z`, kind: 'tool', seatCode: 'M01', seatName: 'Plamo', summary: 'tool current_time', ok: true, durationMs: 3 },
    { time: `${today}T08:01:00Z`, kind: 'tool', seatCode: 'M01', seatName: 'Plamo', summary: 'tool web_search gagal', ok: false },
    { time: `${today}T08:02:00Z`, kind: 'provider_retry', summary: 'provider rs gagal, coba lagi' },
    { time: `${today}T08:03:00Z`, kind: 'git', summary: 'git commit demo', ok: true },
    { time: `${today}T08:04:00Z`, kind: 'message', seatCode: 'M02', seatName: 'GLM', summary: 'pesan balasan kursi', ok: true }
  ];
  appendFileSync(join(logDir, `events-${today}.jsonl`), seeded.map(e => JSON.stringify(e)).join('\n') + '\n');

  const range = page.getByTestId('event-log-range');
  const rangeText = () => range.textContent();
  // Total bisa bertambah selama tes (mis. entri backup otomatis),
  // jadi rentang dibaca dari teks yang tampil, bukan angka tetap.
  async function rangeParts() {
    const text = (await rangeText()) ?? '';
    const m = text.match(/(\d+)–(\d+) dari (\d+) entri/);
    return m ? { from: Number(m[1]), to: Number(m[2]), total: Number(m[3]) } : null;
  }
  async function openSettings() {
    await page.getByRole('button', { name: 'Pengaturan grup', exact: true }).click();
    await page.locator('#settingsForm').waitFor({ state: 'visible' });
    await range.waitFor({ timeout: 15000 });
  }

  // 1. Semua entri tampil dengan total yang jelas (12 isi + 1 server mulai,
  // ditambah entri latar yang mungkin muncul).
  await openSettings();
  await eventually(async () => {
    const parts = await rangeParts();
    return parts !== null && parts.total >= 13 && parts.from === 1 && parts.to === parts.total;
  });
  report.check('semua entri tampil dengan nomor halaman dan total', true, await rangeText() ?? '');

  // 2. Pencarian teks bebas: hanya entri yang cocok yang tampil.
  const search = page.getByLabel('Cari teks di log proses');
  await search.fill('web_search');
  await eventually(async () => (await rangeText())?.includes('dari 1 entri'));
  const panelText = await page.locator('#settingsForm').textContent();
  report.check('pencarian web_search menyisakan 1 entri', panelText.includes('tool web_search gagal') && !panelText.includes('git commit demo'), (await rangeText()) ?? '');
  await search.fill('');
  await eventually(async () => {
    const parts = await rangeParts();
    return parts !== null && parts.total >= 13;
  });

  // 3. Filter level error: hanya entri gagal.
  await page.getByLabel('Filter level log').selectOption('error');
  await eventually(async () => (await rangeText())?.includes('dari 1 entri'));
  const errorText = await page.locator('#settingsForm').textContent();
  report.check('filter level error hanya menampilkan entri gagal', errorText.includes('tool web_search gagal') && !errorText.includes('git commit demo'));
  await page.getByLabel('Filter level log').selectOption('warn');
  await eventually(async () => (await rangeText())?.includes('dari 1 entri'));
  report.check('filter level peringatan hanya menampilkan provider_retry', (await page.locator('#settingsForm').textContent()).includes('coba lagi'));
  await page.getByLabel('Filter level log').selectOption('');

  // 4. Paginasi: 10 per halaman, halaman maju-mundur tanpa tumpang tindih.
  await page.getByLabel('Entri per halaman').selectOption('10');
  await eventually(async () => {
    const parts = await rangeParts();
    return parts !== null && parts.from === 1 && parts.to === 10 && parts.total >= 13;
  });
  await page.getByRole('button', { name: 'Berikutnya', exact: true }).click();
  await eventually(async () => {
    const parts = await rangeParts();
    return parts !== null && parts.from === 11 && parts.to === parts.total && parts.total >= 13;
  });
  const page2Text = await page.locator('#settingsForm').textContent();
  await page.getByRole('button', { name: 'Sebelumnya', exact: true }).click();
  await eventually(async () => {
    const parts = await rangeParts();
    return parts !== null && parts.from === 1 && parts.to === 10;
  });
  report.check('halaman 2 berisi entri tertua (tanpa entri halaman 1)', page2Text.includes('entri isi 1') && !page2Text.includes('git commit demo'));
  await page.getByLabel('Entri per halaman').selectOption('100');
  await eventually(async () => {
    const parts = await rangeParts();
    return parts !== null && parts.from === 1 && parts.to === parts.total;
  });

  // 5. Ekspor JSONL lewat tombol: isi berkas = semua entri, terbaru dulu.
  const [jsonlDownload] = await Promise.all([
    page.waitForEvent('download'),
    page.getByRole('button', { name: 'Unduh JSONL', exact: true }).click()
  ]);
  const jsonlPath = await jsonlDownload.path();
  const jsonlLines = readFileSync(jsonlPath, 'utf8').trim().split('\n');
  const jsonlEntries = jsonlLines.map(l => JSON.parse(l));
  const shownTotal = (await rangeParts())?.total ?? 0;
  report.check('unduh JSONL berisi semua entri dengan level', jsonlEntries.length >= 13 && jsonlEntries.length >= shownTotal - 1 && jsonlEntries.every(e => typeof e.level === 'string') && jsonlEntries.some(e => e.summary === 'pesan balasan kursi'), `${jsonlEntries.length} baris, total tampil ${shownTotal}`);

  // 6. Ekspor CSV terfilter lewat API: hanya entri error.
  const csvRes = await fetch(`${app.url}/api/event-log/export?format=csv&level=error`);
  const csvText = await csvRes.text();
  const csvLines = csvText.trim().split('\n');
  report.check('ekspor CSV level=error berisi kepala + 1 baris', csvRes.ok && csvLines.length === 2 && csvLines[0].startsWith('time,kind,level') && csvLines[1].includes('tool web_search gagal'), csvLines.join(' | ').slice(0, 160));
  const badRes = await fetch(`${app.url}/api/event-log/export?format=xml`);
  report.check('format ekspor tidak dikenal ditolak 400', badRes.status === 400);
  const badLevel = await fetch(`${app.url}/api/event-log?level=bogus`);
  report.check('level tidak dikenal ditolak 400', badLevel.status === 400);

  report.check('tanpa pageerror selama E2E event log', pageErrors.length === 0, pageErrors.join('; '));
} finally {
  await browser.close();
  await app.stop();
}
process.exit(report.summary() > 0 ? 1 : 0);
