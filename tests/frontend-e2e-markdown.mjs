// E2E render Markdown sintaks dasar lengkap (30 Nov 2026): keluhan Arman
// dari ruang Coding — tabel dan daftar bersarang belum ter-render.
// Pesan pemilik berisi semua sintaks dasar dikirim lewat komposer dan
// DOM hasil render diperiksa satu per satu.
// Jalankan: node tests/frontend-e2e-markdown.mjs
import { configureMockProvider, eventually, launchBrowser, makeReporter, startApp, startGateway } from './frontend-harness.mjs';

const report = makeReporter('FRONTEND E2E MARKDOWN');
const app = await startApp();
const gateway = await startGateway();
const browser = await launchBrowser();

const SAMPLE = [
  '# Judul ATX',
  '',
  'Judul Setext',
  '============',
  '',
  'Teks **tebal**, *miring*, ***keduanya***, ~~coret~~, `kode`, __tebal2__, dan ``kode ` dalam``.',
  '',
  '> kutipan **tebal**',
  'baris kelanjutan malas',
  '',
  '3. **Induk bernomor**',
  '   - anak satu',
  '   - anak dua',
  '4. Berikutnya',
  '',
  '- [x] tugas selesai',
  '- [ ] tugas belum',
  '',
  '| File | Status |',
  '|------|--------|',
  '| `a.js` | **200** |',
  '| b.js | 404 |',
  '',
  '![logo](https://example.com/logo.png)',
  '',
  'Lihat https://example.com/docs dan [situs](https://example.com "Judul") serta <https://example.org>.',
  '',
  '```js',
  'const x = 1;',
  '```',
  '',
  '- - -',
  '',
  'Penutup \\*bukan italic\\*.',
].join('\n');

try {
  await configureMockProvider(app.url, gateway.url, { M01: 'plain', M02: 'sse', M10: 'array' });
  const context = await browser.newContext({ viewport: { width: 1280, height: 900 } });
  const page = await context.newPage();
  page.on('dialog', d => d.accept());
  const pageErrors = [];
  page.on('pageerror', e => pageErrors.push(e.message));
  await page.goto(app.url);
  await page.getByText(/Pemilik Arman - Admin Muse - Hadir \d+\/8/).waitFor();

  const composer = page.getByRole('textbox', { name: 'Pesan untuk grup' });
  await composer.fill(SAMPLE);
  await composer.press('Enter');

  const bubble = page.locator('.message-owner .message-text').last();
  await bubble.locator('table.md-table').waitFor();

  const dom = await bubble.evaluate(el => ({
    h1: [...el.querySelectorAll('.md-h1')].map(n => n.textContent),
    strong: [...el.querySelectorAll('strong')].map(n => n.textContent),
    em: [...el.querySelectorAll('em')].map(n => n.textContent),
    del: [...el.querySelectorAll('del')].map(n => n.textContent),
    code: [...el.querySelectorAll('code.md-inline-code')].map(n => n.textContent),
    quote: el.querySelector('blockquote.md-quote')?.textContent ?? '',
    olStart: el.querySelector('ol.md-list')?.getAttribute('start'),
    nestedUl: el.querySelectorAll('ol.md-list > li > ul.md-list > li').length,
    checks: [...el.querySelectorAll('input.md-check')].map(n => n.checked),
    th: [...el.querySelectorAll('th')].map(n => n.textContent),
    td: [...el.querySelectorAll('td')].map(n => n.textContent),
    img: el.querySelector('img.md-img')?.getAttribute('src') ?? '',
    imgAlt: el.querySelector('img.md-img')?.getAttribute('alt') ?? '',
    links: [...el.querySelectorAll('a')].map(n => n.getAttribute('href')),
    linkTitle: [...el.querySelectorAll('a')].find(n => n.textContent === 'situs')?.getAttribute('title') ?? '',
    hr: el.querySelectorAll('hr.md-hr').length,
    codeBlock: el.querySelector('pre.md-code')?.textContent ?? '',
    rawTable: el.textContent.includes('| File |'),
    rawTask: el.textContent.includes('[x]'),
    escapeOk: el.textContent.includes('*bukan italic*'),
  }));

  report.check('heading ATX + setext ter-render', dom.h1.includes('Judul ATX') && dom.h1.includes('Judul Setext'), JSON.stringify(dom.h1));
  report.check('bold/italic/bold+italic/strike', dom.strong.includes('tebal') && dom.strong.includes('tebal2') && dom.em.includes('miring') && dom.strong.includes('keduanya') && dom.del.includes('coret'), JSON.stringify(dom));
  report.check('kode inline + backtick ganda', dom.code.includes('kode') && dom.code.includes('kode ` dalam'), JSON.stringify(dom.code));
  report.check('blockquote + kelanjutan malas', dom.quote.includes('kutipan') && dom.quote.includes('baris kelanjutan malas'), dom.quote);
  report.check('ol mulai 3 + daftar bersarang', dom.olStart === '3' && dom.nestedUl === 2, `start=${dom.olStart} nested=${dom.nestedUl}`);
  report.check('checkbox selesai/belum', JSON.stringify(dom.checks) === '[true,false]' && !dom.rawTask, JSON.stringify(dom.checks));
  report.check('tabel ter-render (th/td, tanpa sintaks mentah)', dom.th.join() === 'File,Status' && dom.td.includes('200') && !dom.rawTable, JSON.stringify(dom.th) + JSON.stringify(dom.td));
  report.check('gambar ter-render', dom.img === 'https://example.com/logo.png' && dom.imgAlt === 'logo', dom.img);
  report.check('autolink polos + sudut + tautan berjudul', dom.links.includes('https://example.com/docs') && dom.links.includes('https://example.org') && dom.linkTitle === 'Judul', JSON.stringify(dom.links));
  report.check('blok kode + hr spasi + escape', dom.codeBlock.includes('const x = 1;') && dom.hr === 1 && dom.escapeOk, `hr=${dom.hr} esc=${dom.escapeOk}`);

  await page.screenshot({ path: '/tmp/md-e2e.png', fullPage: true });
  report.check('tanpa pageerror', pageErrors.length === 0, pageErrors.join(' | '));
} finally {
  await browser.close().catch(() => {});
  await gateway.stop().catch(() => {});
  await app.stop().catch(() => {});
}
process.exit(report.summary() ? 1 : 0);
