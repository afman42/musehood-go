// E2E kesehatan kursi: cek kesehatan provider lewat API mengubah
// titik kursi di UI (abu -> hijau sesudah gateway sehat, merah sesudah
// gateway mati), nama aksesibel tombol kursi memuat status, baseline
// visual bilah kursi sehat, dan bilah tetap terlihat di viewport mobile.
// Jalankan: node tests/frontend-e2e-health.mjs [--update]
import { existsSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import pixelmatch from '../frontend/node_modules/pixelmatch/index.js';
import { PNG } from '../frontend/node_modules/pngjs/lib/png.js';
import { api, configureMockProvider, eventually, launchBrowser, makeReporter, startApp, startGateway } from './frontend-harness.mjs';

const repo = dirname(dirname(fileURLToPath(import.meta.url)));
const baselineDir = join(repo, 'tests', 'visual-baselines');
const diffDir = join(repo, 'tests', 'visual-diffs');
mkdirSync(baselineDir, { recursive: true });
mkdirSync(diffDir, { recursive: true });
const update = process.argv.includes('--update');

const report = makeReporter('FRONTEND E2E HEALTH');
const app = await startApp();
const gateway = await startGateway();
const browser = await launchBrowser();

// Baca keadaan semua kartu kursi dari DOM: label aksesibel + kelas titik.
async function seatCards(page) {
  return page.evaluate(() => [...document.querySelectorAll('.seat-card')].map(card => ({
    label: card.getAttribute('aria-label') || '',
    dot: card.querySelector('.presence-dot')?.className || '',
    dotHidden: card.querySelector('.presence-dot')?.getAttribute('aria-hidden') === 'true',
  })));
}

try {
  const providerId = await configureMockProvider(app.url, gateway.url);
  const page = await browser.newPage({ viewport: { width: 1280, height: 800 } });
  const pageErrors = [];
  page.on('pageerror', e => pageErrors.push(e.message));
  await page.goto(app.url);
  await page.locator('.seat-card').first().waitFor();

  // Cek kesehatan manual: gateway mock sehat -> kursi gateway hijau.
  const started = Date.now();
  const checked = await api(app.url, 'POST', `/api/providers/${providerId}/health`, {});
  report.check('cek kesehatan provider mock OK', checked.health?.ok === true, JSON.stringify(checked.health));
  await eventually(async () => {
    const cards = await seatCards(page);
    return cards.some(c => c.label.includes('Sehat') && !c.dot.includes('bad') && !c.dot.includes('offline'));
  }, 15000);
  const greenMs = Date.now() - started;
  report.check(`titik hijau tampil sesudah cek (${greenMs} ms)`, greenMs < 15000);

  const cards = await seatCards(page);
  const sehat = cards.filter(c => c.label.includes('Sehat'));
  report.check('kursi gateway berlabel Sehat di nama aksesibel', sehat.length >= 3, JSON.stringify(cards.map(c => c.label)));
  report.check('titik dekoratif aria-hidden', cards.every(c => c.dotHidden));
  report.check('teks Hadir tampil', /Hadir \d+\/\d+/.test(await page.locator('body').innerText()));

  // Visual: bilah kursi dengan titik hijau vs baseline.
  const strip = page.locator('.seat-strip').first();
  const shot = await strip.screenshot({ animations: 'disabled' });
  const baselinePath = join(baselineDir, 'kursi-sehat.png');
  if (update || !existsSync(baselinePath)) {
    writeFileSync(baselinePath, shot);
    report.check(`baseline kursi-sehat ${update ? 'diperbarui' : 'dibuat'}`, true);
  } else {
    const expected = PNG.sync.read(readFileSync(baselinePath));
    const actual = PNG.sync.read(shot);
    if (expected.width !== actual.width || expected.height !== actual.height) {
      report.check('visual kursi-sehat', false, `ukuran berubah ${expected.width}x${expected.height} -> ${actual.width}x${actual.height}`);
      writeFileSync(join(diffDir, 'kursi-sehat-actual.png'), shot);
    } else {
      const diff = new PNG({ width: expected.width, height: expected.height });
      const diffPixels = pixelmatch(expected.data, actual.data, diff.data, expected.width, expected.height, { threshold: 0.1 });
      const ratio = diffPixels / (expected.width * expected.height);
      if (ratio > 0.001) {
        writeFileSync(join(diffDir, 'kursi-sehat-diff.png'), PNG.sync.write(diff));
        writeFileSync(join(diffDir, 'kursi-sehat-actual.png'), shot);
      }
      report.check(`visual kursi-sehat (beda ${(ratio * 100).toFixed(3)}%)`, ratio <= 0.001);
    }
  }

  // Gateway mati -> cek ulang -> titik merah berlabel Bermasalah.
  await Promise.race([gateway.stop(), new Promise(r => setTimeout(r, 3000))]);
  const rechecked = await api(app.url, 'POST', `/api/providers/${providerId}/health`, {});
  report.check('cek sesudah gateway mati: tidak OK', rechecked.health?.ok === false, JSON.stringify(rechecked.health));
  await eventually(async () => {
    const now = await seatCards(page);
    return now.some(c => c.label.includes('Bermasalah') && c.dot.includes('bad'));
  }, 15000);
  report.check('titik merah + label Bermasalah tampil', true);

  // Viewport mobile: bilah kursi tetap terlihat di dalam viewport.
  await page.setViewportSize({ width: 390, height: 844 });
  await page.waitForTimeout(300);
  const box = await strip.boundingBox();
  report.check('viewport mobile: bilah kursi terlihat', !!box && box.width > 0 && box.x < 390, JSON.stringify(box));

  report.check('tidak ada error halaman', pageErrors.length === 0, pageErrors.join('; '));
} finally {
  await browser.close();
  await gateway.stop().catch(() => {});
  await app.stop();
}
process.exit(report.summary() ? 1 : 0);
