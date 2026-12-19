#!/usr/bin/env node
// control-musehood-go — lever verifikasi runtime Musehood Go.
// Menjalankan instance UJI terpisah (data kosong, port bebas, HOME terisolasi),
// mengemudikannya lewat UI asli (Playwright Chromium) + mock gateway lokal,
// dan menyimpan bukti di luar direktori run agar cleanup tidak menghapusnya.
// Instance produksi (port 3001) tidak pernah disentuh: port 3001 ditolak,
// dan cleanup hanya membunuh PID yang dicatat launch (bukan nama proses).
//
// Pakai:
//   control-musehood-go.mjs all [--feature <id>]   launch+doctor+drive+cleanup
//   control-musehood-go.mjs launch                 cetak path state JSON
//   control-musehood-go.mjs doctor   --state <f>
//   control-musehood-go.mjs drive    --state <f> [--feature <id>|all]
//   control-musehood-go.mjs cleanup  --state <f>
// Env: VERIFY_BINARY (path binary), VERIFY_EVIDENCE (dir bukti),
//      PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH (Chromium lain).
import { spawn, spawnSync } from 'node:child_process';
import { once } from 'node:events';
import {
  existsSync, mkdirSync, mkdtempSync, readdirSync, readFileSync,
  rmSync, writeFileSync,
} from 'node:fs';
import { createServer } from 'node:http';
import { tmpdir } from 'node:os';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const skillDir = dirname(fileURLToPath(import.meta.url));
const repo = resolve(skillDir, '..', '..', '..');
const FEATURES = ['chat-kursi', 'ruang', 'pencarian', 'pengaturan', 'persetujuan-tool'];
const log = (...a) => console.log(...a);
const fail = (msg) => { throw new Error(msg); };

function pickBinary() {
  if (process.env.VERIFY_BINARY) return resolve(process.env.VERIFY_BINARY);
  const dev = join(repo, 'dist', 'dev', 'musehood-go');
  if (existsSync(dev)) return dev;
  const rel = readdirSync(repo).filter((f) => /^musehood-go-v\d/.test(f)).sort();
  if (rel.length) return join(repo, rel[rel.length - 1]);
  fail('binary tidak ditemukan: build dulu (./build.sh) atau set VERIFY_BINARY');
}

async function freePort() {
  const s = createServer().listen(0, '127.0.0.1');
  await once(s, 'listening');
  const { port } = s.address();
  await new Promise((r) => s.close(r));
  if (port === 3001) return freePort();
  return port;
}

async function api(url, method, path, body, expect = 200) {
  const res = await fetch(url + path, {
    method,
    headers: body === undefined ? undefined : { 'Content-Type': 'application/json' },
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  const text = await res.text();
  let json = {};
  try { json = JSON.parse(text); } catch { /* bukan JSON */ }
  if (res.status !== expect) fail(`${method} ${path}: mau ${expect}, dapat ${res.status} ${text.slice(0, 200)}`);
  return json;
}

function evidenceDir(runId) {
  const base = process.env.VERIFY_EVIDENCE || join(tmpdir(), 'musehood-verify-evidence');
  const dir = join(base, runId);
  mkdirSync(dir, { recursive: true });
  return dir;
}

async function launch() {
  const binary = pickBinary();
  const version = spawnSync(binary, ['-version'], { encoding: 'utf8' }).stdout.trim();
  const runDir = mkdtempSync(join(tmpdir(), 'musehood-verify-'));
  const dataDir = join(runDir, 'data');       // kosong: launch dari nol
  const home = join(runDir, 'home');          // isolasi ~/.agents/skills asli
  mkdirSync(dataDir, { recursive: true });
  mkdirSync(home, { recursive: true });
  const port = await freePort();
  const url = `http://127.0.0.1:${port}`;
  const logFile = join(runDir, 'app.log');
  const child = spawn(binary, ['-host', '127.0.0.1', '-port', String(port), '-data-dir', dataDir], {
    cwd: runDir, detached: true,
    env: { ...process.env, HOME: home },
    stdio: ['ignore', 'pipe', 'pipe'],
  });
  let appLog = '';
  child.stdout.on('data', (c) => { appLog += c; writeFileSync(logFile, appLog); });
  child.stderr.on('data', (c) => { appLog += c; writeFileSync(logFile, appLog); });
  child.unref();
  const runId = runDir.split('/').pop();
  const state = {
    runId, pid: child.pid, port, url, binary, version,
    runDir, dataDir, logFile, evidence: evidenceDir(runId),
    emptyAtLaunch: readdirSync(dataDir).length === 0,
    startedAt: new Date().toISOString(),
  };
  // Siap = bisa dipakai, bukan sekadar proses menjawab: /api/state 200.
  const deadline = Date.now() + 20000;
  for (;;) {
    if (child.exitCode !== null) fail(`binary berhenti saat launch:\n${appLog}`);
    try { await api(url, 'GET', '/api/state'); break; } catch { /* belum siap */ }
    if (Date.now() > deadline) fail(`timeout menunggu /api/state:\n${appLog}`);
    await new Promise((r) => setTimeout(r, 150));
  }
  state.stateFile = join(runDir, 'run.json');
  writeFileSync(state.stateFile, JSON.stringify(state, null, 2));
  writeFileSync(join(state.evidence, 'launch.json'), JSON.stringify(state, null, 2));
  log(`LAUNCH ok pid=${state.pid} url=${url} versi="${version}" dataKosong=${state.emptyAtLaunch}`);
  log(`STATE ${state.stateFile}`);
  log(`EVIDENCE ${state.evidence}`);
  return state;
}

function loadState(file) {
  if (!file) fail('perlu --state <file> dari keluaran launch');
  return JSON.parse(readFileSync(file, 'utf8'));
}

async function doctor(state) {
  const checks = [];
  const check = (name, ok, detail = '') => { checks.push({ name, ok, detail }); log(`${ok ? 'PASS' : 'FAIL'}  doctor: ${name}${detail ? ' — ' + detail : ''}`); };
  check('port bukan produksi 3001', state.port !== 3001, `port=${state.port}`);
  let alive = false;
  try { process.kill(state.pid, 0); alive = true; } catch { /* mati */ }
  check('proses uji hidup (PID tercatat)', alive, `pid=${state.pid}`);
  // PID harus benar-benar instance kita: cmdline memuat data-dir run ini.
  let cmdline = '';
  try { cmdline = readFileSync(`/proc/${state.pid}/cmdline`, 'utf8').replaceAll('\0', ' '); } catch { /* bukan Linux */ }
  check('cmdline PID memuat data-dir run ini', cmdline === '' || cmdline.includes(state.dataDir), cmdline.slice(0, 120));
  const health = await api(state.url, 'GET', '/healthz');
  check('/healthz status ok + versi', health.status === 'ok' && typeof health.version === 'string', JSON.stringify(health));
  const st = await api(state.url, 'GET', '/api/state');
  const seats = st.seats?.length ?? 0;
  check('/api/state memuat kursi', seats >= 7, `kursi=${seats}`);
  const result = { at: new Date().toISOString(), url: state.url, version: state.version, checks };
  writeFileSync(join(state.evidence, 'doctor.json'), JSON.stringify(result, null, 2));
  if (checks.some((c) => !c.ok)) fail('doctor gagal — instance tidak layak dikemudikan');
  return result;
}

// --- Drive: UI asli + mock gateway lokal (tests/mock-gateway.mjs) ---
async function drive(state, feature) {
  const wanted = feature === 'all' ? FEATURES : [feature];
  for (const f of wanted) if (!FEATURES.includes(f)) fail(`fitur tidak dikenal: ${f} (pilihan: ${FEATURES.join(', ')})`);
  const { mockGateway, fixtureKey } = await import(join(repo, 'tests', 'mock-gateway.mjs'));
  const gateway = await mockGateway();
  const results = [];
  const record = (id, ok, detail = '') => { results.push({ id, ok, detail }); log(`${ok ? 'PASS' : 'FAIL'}  drive: ${id}${detail ? ' — ' + detail : ''}`); };
  let browser;
  try {
    // Provider mock + model kursi: batas eksternal satu-satunya yang di-mock.
    const created = await api(state.url, 'POST', '/api/providers',
      { name: 'MockVerifikasi', baseUrl: gateway.url + '/v1', apiKey: fixtureKey, protocol: 'openai' }, 201);
    await api(state.url, 'POST', `/api/providers/${created.id}/activate`, {});
    await api(state.url, 'POST', '/api/settings', { seats: [{ code: 'M01', model: 'plain' }, { code: 'M02', model: 'sse' }] });

    const { chromium } = await import(join(repo, 'frontend', 'node_modules', 'playwright', 'index.mjs'));
    browser = await chromium.launch({
      executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH || undefined,
      args: ['--no-sandbox'],
    });
    const page = await browser.newPage({ viewport: { width: 1280, height: 800 } });
    const pageErrors = [];
    page.on('pageerror', (e) => pageErrors.push(e.message));
    await page.goto(state.url);
    await page.getByText(/Pemilik Arman - Admin Muse - Hadir \d+\/8/).waitFor({ timeout: 15000 });
    const composer = page.getByRole('textbox', { name: 'Pesan untuk grup' });
    const shot = (name) => page.screenshot({ path: join(state.evidence, name) });

    if (wanted.includes('chat-kursi')) {
      await page.getByRole('button', { name: '@ Kursi', exact: true }).click();
      await page.locator('[data-seat=M01]').click();
      const filled = await composer.inputValue();
      await composer.fill('@Plamo halo verifikasi');
      await composer.press('Enter');
      await page.getByText('Balasan polos', { exact: true }).waitFor({ timeout: 15000 });
      record('chat-kursi', filled === '@Plamo ', `mention mengisi "${filled}", balasan kursi tampil`);
      await shot('chat-kursi.png');
    }
    if (wanted.includes('ruang')) {
      await page.getByRole('button', { name: 'Buat ruang baru', exact: true }).click();
      await page.locator('#roomDialog').waitFor({ state: 'visible' });
      await page.locator('#roomDialog').getByLabel('Nama ruang baru').fill('Ruang Verifikasi');
      await page.locator('#roomDialog').getByRole('button', { name: 'Buat ruang', exact: true }).click();
      await page.getByText('Ruang Verifikasi').first().waitFor({ timeout: 10000 });
      const empty = (await page.locator('.message').count()) === 0;
      await page.getByText('Utama', { exact: true }).first().click();
      await page.getByText('Balasan polos', { exact: true }).waitFor({ timeout: 10000 });
      record('ruang', empty, 'ruang baru kosong, kembali ke Utama pesan utuh');
      await shot('ruang.png');
    }
    if (wanted.includes('pencarian')) {
      await page.getByRole('button', { name: /cari|pencarian/i }).first().click();
      const input = page.getByRole('searchbox').or(page.locator('.search-bar input')).first();
      await input.fill('halo verifikasi');
      await page.locator('.search-results').first().waitFor({ timeout: 10000 });
      record('pencarian', true, 'hasil pencarian tampil untuk "halo verifikasi"');
      await shot('pencarian.png');
      await page.keyboard.press('Escape');
    }
    if (wanted.includes('pengaturan')) {
      await page.getByRole('button', { name: 'Pengaturan grup', exact: true }).click();
      await page.locator('#settingsForm').waitFor({ state: 'visible', timeout: 10000 });
      await shot('pengaturan.png');
      await page.getByRole('button', { name: 'Tutup pengaturan' }).click();
      // Efek samping terverifikasi dari sisi server, bukan hanya tampilan.
      const st = await api(state.url, 'GET', '/api/state');
      const m01 = st.seats?.find((s) => s.code === 'M01');
      record('pengaturan', m01?.model === 'plain', `dialog terbuka; model M01 di server=${m01?.model}`);
    }
    if (wanted.includes('persetujuan-tool')) {
      await api(state.url, 'POST', '/api/settings', { seats: [{ code: 'M01', model: 'toolcode' }] });
      await composer.fill('@Plamo jalankan kode uji verifikasi');
      await composer.press('Enter');
      await page.getByRole('button', { name: /Setujui/ }).waitFor({ timeout: 15000 });
      await shot('persetujuan-tool.png');
      await page.getByRole('button', { name: 'Tolak' }).click();
      await page.getByText('Kode selesai diproses.', { exact: true }).waitFor({ timeout: 15000 });
      record('persetujuan-tool', true, 'banner persetujuan muncul, Tolak menyelesaikan balasan');
    }
    record('tanpa-error-halaman', pageErrors.length === 0, pageErrors.join('; '));
    await shot('akhir.png');
    const aria = await page.locator('body').ariaSnapshot().catch(() => '');
    if (aria) writeFileSync(join(state.evidence, 'akhir.aria.txt'), aria);
  } finally {
    await browser?.close().catch(() => {});
    await new Promise((r) => gateway.server.close(r));
  }
  writeFileSync(join(state.evidence, 'drive.json'), JSON.stringify({ at: new Date().toISOString(), results }, null, 2));
  if (results.some((r) => !r.ok)) fail('drive ada yang gagal — lihat drive.json di bukti');
  return results;
}

async function cleanup(state) {
  // Salin log aplikasi ke bukti sebelum direktori run dihapus.
  try { writeFileSync(join(state.evidence, 'app.log'), readFileSync(state.logFile, 'utf8')); } catch { /* log kosong */ }
  let alive = false;
  try { process.kill(state.pid, 0); alive = true; } catch { /* sudah mati */ }
  if (alive) {
    let cmdline = '';
    try { cmdline = readFileSync(`/proc/${state.pid}/cmdline`, 'utf8'); } catch { /* abaikan */ }
    if (cmdline && !cmdline.includes(state.dataDir)) fail(`PID ${state.pid} bukan instance run ini — tidak dibunuh`);
    process.kill(state.pid, 'SIGTERM');           // PID tercatat, bukan nama proses
    const deadline = Date.now() + 10000;
    for (;;) {
      try { process.kill(state.pid, 0); } catch { break; }
      if (Date.now() > deadline) { process.kill(state.pid, 'SIGKILL'); break; }
      await new Promise((r) => setTimeout(r, 150));
    }
  }
  rmSync(state.runDir, { recursive: true, force: true });
  const kept = readdirSync(state.evidence);
  log(`CLEANUP ok pid=${state.pid} dimatikan, runDir dihapus, bukti tetap: ${kept.join(', ')}`);
  if (!kept.length) fail('bukti hilang sesudah cleanup');
  return kept;
}

const [cmd, ...rest] = process.argv.slice(2);
const opt = (name) => { const i = rest.indexOf(name); return i >= 0 ? rest[i + 1] : undefined; };
try {
  if (cmd === 'launch') await launch();
  else if (cmd === 'doctor') await doctor(loadState(opt('--state')));
  else if (cmd === 'drive') await drive(loadState(opt('--state')), opt('--feature') || 'all');
  else if (cmd === 'cleanup') await cleanup(loadState(opt('--state')));
  else if (cmd === 'all') {
    const state = await launch();
    try {
      await doctor(state);
      await drive(state, opt('--feature') || 'all');
    } finally {
      await cleanup(state);   // jalan juga sesudah drive gagal
    }
    log(`SELESAI bukti di ${state.evidence}`);
  } else {
    console.error('pakai: control-musehood-go.mjs all|launch|doctor|drive|cleanup [--state <f>] [--feature <id>]');
    process.exit(2);
  }
} catch (e) {
  console.error('GAGAL:', e.message);
  process.exit(1);
}
