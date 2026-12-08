// E2E Panel Git: status -> diff -> stage -> commit (persetujuan) ->
// log -> push ke repo bare lokal (persetujuan), lewat UI Chromium
// terhadap binary asli. Jalankan: node tests/frontend-e2e-git.mjs
import { execFileSync } from 'node:child_process';
import { existsSync, mkdirSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { launchBrowser, makeReporter, startApp } from './frontend-harness.mjs';

const report = makeReporter('PANEL GIT E2E');
const app = await startApp();
const browser = await launchBrowser();

function git(dir, ...args) {
  return execFileSync('git', ['-C', dir, ...args], {
    encoding: 'utf8',
    env: { ...process.env, GIT_CONFIG_NOSYSTEM: '1', HOME: join(app.dir, 'home') },
  }).trim();
}


async function domClick(locator) {
  await locator.evaluate((el) => el.click());
}

try {
  // Repo proyek sementara + bare remote lokal.
  const projectDir = join(app.dir, 'runtime', 'projects', 'e2e-git');
  const bareDir = join(app.dir, 'bare.git');
  mkdirSync(projectDir, { recursive: true });
  git(app.dir, 'init', '--bare', bareDir);
  git(projectDir, 'init', '-b', 'main');
  git(projectDir, 'config', 'user.email', 'e2e@musehood.local');
  git(projectDir, 'config', 'user.name', 'E2E');
  writeFileSync(join(projectDir, 'halo.txt'), 'isi awal\n');
  git(projectDir, 'add', 'halo.txt');
  git(projectDir, 'commit', '-m', 'commit awal');
  writeFileSync(join(projectDir, 'halo.txt'), 'isi awal\nbaris baru dari panel\n');
  git(projectDir, 'remote', 'add', 'origin', 'file://' + bareDir);

  // Proyek kedua tanpa repo git: panel tidak boleh membuat .git sendiri.
  const noinitDir = join(app.dir, 'runtime', 'projects', 'e2e-git-noinit');
  mkdirSync(noinitDir, { recursive: true });
  writeFileSync(join(noinitDir, 'baru.txt'), 'file tanpa repo\n');

  const page = await browser.newPage({ viewport: { width: 1280, height: 900 } });
  const pageErrors = [];
  page.on('pageerror', (e) => pageErrors.push(e.message));
  // Terima dialog konfirmasi (tombol init memakai window.confirm).
  page.on('dialog', (dialog) => dialog.accept());
  await page.goto(app.url);
  await page.getByText(/Pemilik Arman - Admin Muse/).waitFor();

  await page.locator('.work-toggle').click();
  await page.getByRole('button', { name: 'Buka panel Git' }).click();
  const dialog = page.locator('.git-dialog');
  await dialog.waitFor({ state: 'visible' });
  await dialog.locator('select').selectOption('e2e-git');

  // Status: file berubah tampil.
  try {
    await dialog.getByRole('button', { name: 'halo.txt' }).waitFor({ timeout: 8000 });
  } catch {
    console.log('DEBUG dialog:', (await dialog.textContent())?.slice(0, 600));
    console.log('DEBUG select value:', await dialog.locator('select').inputValue());
    throw new Error('halo.txt tidak tampil');
  }
  report.check('status menampilkan halo.txt berubah', true);

  // Diff per file.
  await domClick(dialog.getByRole('button', { name: 'halo.txt' }));
  await dialog.locator('.git-diff').getByText(/baris baru dari panel/).waitFor();
  report.check('diff menampilkan baris baru', true);

  // Stage + commit (dengan persetujuan).
  await dialog.getByLabel('Pilih halo.txt').check({ force: true });
  await domClick(dialog.getByRole('button', { name: /Stage terpilih/ }));
  try {
    await dialog.getByText(/1 file di-stage/).waitFor({ timeout: 8000 });
  } catch {
    console.log('DEBUG dialog:', (await dialog.textContent())?.slice(0, 800));
    throw new Error('stage tidak terkonfirmasi');
  }
  report.check('stage berhasil', true);
  await dialog.getByPlaceholder('Pesan commit…').fill('commit dari panel e2e');
  await domClick(dialog.getByRole('button', { name: 'Commit', exact: true }));
  await page.getByRole('button', { name: 'Setujui & jalankan' }).click();
  await dialog.getByText(/Commit .* dibuat/).waitFor();
  report.check('commit sesudah persetujuan berhasil', true);

  // Log memuat commit baru.
  await dialog.locator('.git-log').getByText('commit dari panel e2e').waitFor();
  report.check('log menampilkan commit baru', true);

  // Push ke bare lokal (dengan persetujuan).
  await domClick(dialog.getByRole('button', { name: 'Push', exact: true }));
  await page.getByRole('button', { name: 'Setujui & jalankan' }).click();
  await dialog.getByText(/Push branch main berhasil/).waitFor();
  // Tunggu refresh sesudah push selesai (busy=false) sebelum ganti
  // proyek: refresh trailing push yang masih jalan bisa menimpa
  // status proyek baru dan membuat tombol init tidak bisa diklik.
  await page.waitForFunction(() => {
    const dialogEl = document.querySelector('.git-dialog');
    const push = [...(dialogEl?.querySelectorAll('button') ?? [])].find((b) => b.textContent?.trim() === 'Push');
    return !!push && !push.disabled;
  });
  report.check('push sesudah persetujuan berhasil', true);
  const bareLog = git(bareDir, 'log', '--oneline', '-1', 'main');
  report.check('bare menerima commit panel', bareLog.includes('commit dari panel e2e'), bareLog);

  // Proyek tanpa .git: panel tidak membuat repo sendiri; tombol init eksplisit.
  await dialog.locator('select').selectOption('e2e-git-noinit');
  await dialog.getByRole('button', { name: 'Inisialisasi Git' }).waitFor({ timeout: 8000 });
  report.check('tombol init tampil untuk proyek tanpa repo', true);
  report.check('membuka panel tidak membuat .git', !existsSync(join(noinitDir, '.git')), '.git sudah ada sebelum tombol ditekan');
  await domClick(dialog.getByRole('button', { name: 'Inisialisasi Git', exact: true }));
  await dialog.getByText(/Repo git dibuat/).waitFor({ timeout: 8000 });
  report.check('init eksplisit membuat repo', existsSync(join(noinitDir, '.git')));
  await dialog.getByRole('button', { name: 'baru.txt' }).waitFor({ timeout: 8000 });
  report.check('status sesudah init menampilkan file baru', true);

  report.check('tanpa error halaman', pageErrors.length === 0, pageErrors.join('; '));
} finally {
  await browser.close();
  await app.stop();
}
process.exit(report.summary() > 0 ? 1 : 0);
