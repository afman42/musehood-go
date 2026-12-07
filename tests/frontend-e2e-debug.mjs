// E2E Panel Debug: breakpoint -> launch (persetujuan) -> berhenti di
// breakpoint -> variabel + watch benar -> step over pindah baris ->
// continue sampai program selesai -> stop, lewat UI Chromium
// terhadap binary asli + delve asli. Jalankan:
//   MUSEHOOD_DLV=$HOME/.local/bin/dlv node tests/frontend-e2e-debug.mjs
// (PATH harus memuat toolchain Go agar delve bisa membangun target.)
import { mkdirSync, writeFileSync } from 'node:fs';
import { homedir } from 'node:os';
import { join } from 'node:path';
import { launchBrowser, makeReporter, startApp } from './frontend-harness.mjs';

// Delve dicari di PATH + ~/.local/bin; HOME harness terisolasi, jadi
// tunjukkan langsung bila belum diatur.
if (!process.env.MUSEHOOD_DLV) {
  process.env.MUSEHOOD_DLV = join(homedir(), '.local', 'bin', 'dlv');
}
const goBin = join(homedir(), 'go-toolchain', 'go', 'bin');
if (!process.env.PATH.includes(goBin)) {
  process.env.PATH = `${process.env.PATH}:${goBin}`;
}

const report = makeReporter('PANEL DEBUG E2E');
const app = await startApp();
const browser = await launchBrowser();

async function domClick(locator) {
  await locator.evaluate((el) => el.click());
}

const mainGo = `package main

import "fmt"

func main() {
\tx := 40
\ty := 2
\ttotal := x + y
\tfmt.Println("total:", total)
}
`;

try {
  const projectDir = join(app.dir, 'runtime', 'projects', 'e2e-debug');
  mkdirSync(projectDir, { recursive: true });
  writeFileSync(join(projectDir, 'go.mod'), 'module e2edebug\n\ngo 1.23\n');
  writeFileSync(join(projectDir, 'main.go'), mainGo);

  const page = await browser.newPage({ viewport: { width: 1280, height: 900 } });
  const pageErrors = [];
  page.on('pageerror', (e) => pageErrors.push(e.message));
  await page.goto(app.url);
  await page.getByText(/Pemilik Arman - Admin Muse/).waitFor();

  await page.locator('.work-toggle').click();
  await page.getByRole('button', { name: 'Buka panel Debug' }).click();
  const dialog = page.locator('.debug-dialog');
  await dialog.waitFor({ state: 'visible' });
  await dialog.locator('select').selectOption('e2e-debug');

  // Breakpoint di baris 8 (total := x + y) sebelum sesi dimulai.
  await dialog.getByLabel('File breakpoint').fill('main.go');
  await dialog.getByLabel('Nomor baris breakpoint').fill('8');
  await domClick(dialog.getByRole('button', { name: 'Tambah', exact: true }));
  try {
    await dialog.locator('.debug-path').getByText('main.go:8', { exact: true }).waitFor({ timeout: 8000 });
  } catch {
    console.log('DEBUG dialog:', (await dialog.textContent())?.slice(0, 600));
    throw new Error('breakpoint main.go:8 tidak tampil');
  }
  report.check('breakpoint main.go:8 tercatat sebelum launch', true);

  // Launch (dengan persetujuan) — berhenti dulu di awal program.
  await domClick(dialog.getByRole('button', { name: 'Mulai debug' }));
  await page.getByRole('button', { name: 'Setujui & jalankan' }).click();
  try {
    await dialog.getByText(/Sesi debug dimulai/).waitFor({ timeout: 60000 });
  } catch {
    console.log('DEBUG dialog:', (await dialog.textContent())?.slice(0, 800));
    throw new Error('launch tidak terkonfirmasi');
  }
  report.check('launch sesudah persetujuan berhasil', true);
  // Delve berhenti di awal program; stack entry kadang belum bisa
  // dibaca delve, jadi lokasi boleh belum tampil di sini.
  await dialog.locator('[data-testid="debug-status"]').getByText(/Berhenti/).waitFor({ timeout: 30000 });
  report.check('program berhenti di awal (stopOnEntry)', true);

  // Lanjutkan ke breakpoint baris 8.
  await domClick(dialog.getByRole('button', { name: 'Lanjutkan' }));
  await dialog.locator('[data-testid="debug-status"]').getByText(/Berhenti di main\.go:8/).waitFor({ timeout: 30000 });
  report.check('program berhenti di breakpoint main.go:8', true);

  // Variabel lokal terbaca benar: x = 40, y = 2.
  await dialog.getByText('x', { exact: true }).waitFor({ timeout: 8000 });
  const dialogText = await dialog.textContent();
  report.check('variabel x = 40 tampil', /x\s*=\s*40/.test(dialogText ?? ''), dialogText?.slice(0, 500));
  report.check('variabel y = 2 tampil', /y\s*=\s*2/.test(dialogText ?? ''), dialogText?.slice(0, 500));

  // Watch x + y menghitung 42.
  await dialog.getByLabel('Ekspresi watch').fill('x + y');
  await domClick(dialog.getByRole('button', { name: 'Tambah watch' }));
  try {
    await dialog.locator('.debug-var').getByText('x + y', { exact: true }).waitFor({ timeout: 8000 });
  } catch {
    console.log('DEBUG dialog:', (await dialog.textContent())?.slice(0, 600));
    throw new Error('watch x + y tidak tampil');
  }
  const watchText = await dialog.textContent();
  report.check('watch x + y = 42', /x \+ y\s*=\s*42/.test(watchText ?? ''), watchText?.slice(0, 600));

  // Step over: baris saat ini pindah 8 -> 9.
  await domClick(dialog.getByRole('button', { name: 'Step over' }));
  await dialog.locator('[data-testid="debug-status"]').getByText(/Berhenti di main\.go:9/).waitFor({ timeout: 30000 });
  report.check('step over memindah baris 8 ke 9', true);
  const afterStep = await dialog.textContent();
  report.check('variabel total = 42 sesudah step', /total\s*=\s*42/.test(afterStep ?? ''), afterStep?.slice(0, 500));

  // Lanjutkan: program selesai.
  await domClick(dialog.getByRole('button', { name: 'Lanjutkan' }));
  await dialog.locator('[data-testid="debug-status"]').getByText(/Program selesai/).waitFor({ timeout: 30000 });
  report.check('continue menjalankan program sampai selesai', true);

  // Hentikan sesi.
  await domClick(dialog.getByRole('button', { name: 'Hentikan sesi' }));
  await dialog.getByText(/Tidak ada sesi debug aktif/).waitFor({ timeout: 8000 });
  report.check('stop menutup sesi debug', true);

  report.check('tanpa error halaman', pageErrors.length === 0, pageErrors.join('; '));
} finally {
  await browser.close();
  await app.stop();
}
process.exit(report.summary() > 0 ? 1 : 0);
