// Unit tests untuk parser Markdown subset (lib/markdown.ts).
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { parseInline, parseMarkdown } from '../../src/lib/markdown.ts';

test('parseInline: teks polos utuh', () => {
  assert.deepEqual(parseInline('halo dunia'), [{ type: 'text', text: 'halo dunia' }]);
});

test('parseInline: bold, italic, strike, kode inline', () => {
  const out = parseInline('**tebal** *miring* ~~coret~~ `kode`');
  assert.equal(out[0].type, 'strong');
  assert.equal(out[0].children[0].text, 'tebal');
  assert.equal(out[2].type, 'em');
  assert.equal(out[4].type, 'del');
  assert.equal(out[6].type, 'code');
  assert.equal(out[6].text, 'kode');
});

test('parseInline: *** jadi strong+em, ** bersarang *', () => {
  const both = parseInline('***penting***');
  assert.equal(both[0].type, 'strong');
  assert.equal(both[0].children[0].type, 'em');
  const nested = parseInline('**luar *dalam* akhir**');
  assert.equal(nested[0].type, 'strong');
  assert.equal(nested[0].children[1].type, 'em');
});

test('parseInline: penanda tak berpasangan tetap literal', () => {
  assert.deepEqual(parseInline('harga ** 5 ribu'), [{ type: 'text', text: 'harga ** 5 ribu' }]);
  assert.deepEqual(parseInline('a * b'), [{ type: 'text', text: 'a * b' }]);
});

test('parseInline: underscore di tengah kata bukan italic', () => {
  assert.deepEqual(parseInline('nama_file_saya'), [{ type: 'text', text: 'nama_file_saya' }]);
  const em = parseInline('ini _miring_ ya');
  assert.equal(em[1].type, 'em');
});

test('parseInline: tautan aman saja yang jadi link', () => {
  const ok = parseInline('[situs](https://example.com)');
  assert.deepEqual(ok, [{ type: 'link', children: [{ type: 'text', text: 'situs' }], href: 'https://example.com' }]);
  const bad = parseInline('[klik](javascript:alert(1))');
  assert.equal(bad[0].type, 'text');
});

test('parseInline: escape backslash', () => {
  assert.deepEqual(parseInline('\\*bukan italic\\*'), [{ type: 'text', text: '*bukan italic*' }]);
});

test('parseMarkdown: heading, hr, paragraf', () => {
  const blocks = parseMarkdown('# Judul\n\nisi paragraf\n\n---\n\npenutup');
  assert.deepEqual(blocks.map(b => b.type), ['h', 'p', 'hr', 'p']);
  assert.equal(blocks[0].level, 1);
});

test('parseMarkdown: daftar ul dan ol', () => {
  const blocks = parseMarkdown('- satu\n- dua\n\n1. pertama\n2. kedua');
  assert.deepEqual(blocks.map(b => b.type), ['ul', 'ol']);
  assert.equal(blocks[0].items.length, 2);
  assert.equal(blocks[1].items.length, 2);
});

test('parseMarkdown: kutipan bersarang sangat dalam tidak meledakkan stack', () => {
  const deep = '>'.repeat(20000) + ' halo';
  const blocks = parseMarkdown(deep);
  assert.equal(blocks[0].type, 'quote');
  // Kedalaman pohon hasil parse dibatasi.
  let depth = 0;
  let cur = blocks[0];
  while (cur && cur.type === 'quote') { depth++; cur = cur.blocks[0]; }
  assert.ok(depth <= 64, `kedalaman kutipan ${depth} melebihi batas`);
});

test('parseMarkdown: daftar bersarang sangat dalam tidak meledakkan stack', () => {
  let deep = '- ujung';
  for (let i = 0; i < 2000; i++) deep = '- tingkat\n' + deep.split('\n').map(l => '  ' + l).join('\n');
  const blocks = parseMarkdown(deep);
  assert.equal(blocks[0].type, 'ul');
});

test('parseMarkdown: blockquote rekursif', () => {
  const blocks = parseMarkdown('> kutipan **tebal**\n> baris dua');
  assert.equal(blocks[0].type, 'quote');
  assert.equal(blocks[0].blocks[0].type, 'p');
});

test('parseMarkdown: blok kode literal tanpa parse inline', () => {
  const blocks = parseMarkdown('```js\nconst x = "**bukan bold**";\n```');
  assert.deepEqual(blocks, [{ type: 'code', text: 'const x = "**bukan bold**";', lang: 'js' }]);
});

test('parseMarkdown: fence belum ditutup — sisa teks jadi blok kode', () => {
  const blocks = parseMarkdown('Pembuka\n\n```python\nprint(1)\nprint(2)');
  assert.deepEqual(blocks.map(b => b.type), ['p', 'code']);
  assert.equal(blocks[1].text, 'print(1)\nprint(2)');
  assert.equal(blocks[1].lang, 'python');
});

test('parseMarkdown: fence dengan spasi di info-string — kata pertama jadi bahasa', () => {
  const blocks = parseMarkdown('```js extra\nconst x = 1;\n```');
  assert.deepEqual(blocks, [{ type: 'code', text: 'const x = 1;', lang: 'js' }]);
});

test('parseMarkdown: heading level 2-6 dan bukan heading tanpa spasi', () => {
  const blocks = parseMarkdown('## Dua\n\n###### Enam\n\n#tanpa spasi');
  assert.equal(blocks[0].type, 'h');
  assert.equal(blocks[0].level, 2);
  assert.equal(blocks[1].level, 6);
  assert.equal(blocks[2].type, 'p');
});

test('parseMarkdown: daftar bertingkat dalam kutipan + format inline item', () => {
  const blocks = parseMarkdown('> - **satu**\n> - dua `kode`\n\n1. **pertama**\n2) kedua');
  assert.equal(blocks[0].type, 'quote');
  assert.equal(blocks[0].blocks[0].type, 'ul');
  assert.equal(blocks[0].blocks[0].items[0].children[0].type, 'strong');
  assert.equal(blocks[0].blocks[0].items[1].children[1].type, 'code');
  assert.equal(blocks[1].type, 'ol');
  assert.equal(blocks[1].items.length, 2);
});

test('parseInline: HTML mentah tetap teks (tidak ada node HTML)', () => {
  const out = parseInline('<script>alert(1)</script> dan <b>tebal</b>');
  assert.deepEqual(out, [{ type: 'text', text: '<script>alert(1)</script> dan <b>tebal</b>' }]);
});

test('parseInline: skema tautan berbahaya ditolak, mailto diterima', () => {
  for (const href of ['javascript:alert(1)', 'data:text/html;base64,x', 'ftp://example.com', '//example.com', 'vbscript:x']) {
    const out = parseInline(`[klik](${href})`);
    assert.equal(out[0].type, 'text', href);
  }
  const mail = parseInline('[surat](mailto:a@b.id)');
  assert.deepEqual(mail, [{ type: 'link', children: [{ type: 'text', text: 'surat' }], href: 'mailto:a@b.id' }]);
  const upper = parseInline('[situs](HTTPS://example.com)');
  assert.equal(upper[0].type, 'link');
});

test('parseInline: kode inline tak berpasangan tetap literal', () => {
  assert.deepEqual(parseInline('pakai `saja'), [{ type: 'text', text: 'pakai `saja' }]);
  assert.deepEqual(parseInline('`` kosong'), [{ type: 'text', text: '`` kosong' }]);
});

test('parseMarkdown: contoh gaya balasan AI', () => {
  const sample = 'Dari sisi **Pelaksana**, berikut draftnya:\n\n---\n\n> **Produk:** *Airport Asli*\n> - *Baterai:* tahan lama\n> - *Material:* batu\n\nBeri tahu saya!';
  const blocks = parseMarkdown(sample);
  assert.deepEqual(blocks.map(b => b.type), ['p', 'hr', 'quote', 'p']);
  const quoteTypes = blocks[2].blocks.map(b => b.type);
  assert.deepEqual(quoteTypes, ['p', 'ul']);
});

// --- Sintaks dasar lengkap (perbaikan 30 Nov 2026: keluhan ruang Coding) ---

test('parseMarkdown: tabel GFM dengan perataan dan format inline sel', () => {
  const blocks = parseMarkdown('| File | Isi | Skor |\n|:-----|-----:|:----:|\n| `a.js` | **tebal** | 9 |\n| b.js | polos | 8 |');
  assert.equal(blocks[0].type, 'table');
  assert.deepEqual(blocks[0].aligns, ['left', 'right', 'center']);
  assert.equal(blocks[0].header[0][0].text, 'File');
  assert.equal(blocks[0].rows.length, 2);
  assert.equal(blocks[0].rows[0][0][0].type, 'code');
  assert.equal(blocks[0].rows[0][1][0].type, 'strong');
});

test('parseMarkdown: tabel — pipa ter-escape dan di dalam kode bukan pemisah, baris timpang dirapikan', () => {
  const blocks = parseMarkdown('A | B\n--|--\nx \\| y | `p|q`\n| hanya satu');
  assert.equal(blocks[0].type, 'table');
  assert.equal(blocks[0].rows[0][0][0].text, 'x | y');
  assert.equal(blocks[0].rows[0][1][0].type, 'code');
  assert.equal(blocks[0].rows[0][1][0].text, 'p|q');
  assert.equal(blocks[0].rows[1].length, 2);
});

test('parseMarkdown: bukan tabel bila baris kedua bukan pemisah', () => {
  const blocks = parseMarkdown('a | b\nbukan pemisah');
  assert.equal(blocks[0].type, 'p');
});

test('parseMarkdown: daftar bersarang ol > ul tetap satu daftar, penomoran tidak restart', () => {
  const blocks = parseMarkdown('1. **Adaptasi:**\n   - `server.js`: ubah\n   - `verify.mjs`: ubah\n2. Berikutnya');
  assert.equal(blocks.length, 1);
  assert.equal(blocks[0].type, 'ol');
  assert.equal(blocks[0].items.length, 2);
  assert.equal(blocks[0].items[0].blocks[0].type, 'ul');
  assert.equal(blocks[0].items[0].blocks[0].items.length, 2);
  assert.equal(blocks[0].items[1].children[0].text, 'Berikutnya');
});

test('parseMarkdown: daftar bersarang ul > ul dan checkbox', () => {
  const blocks = parseMarkdown('- [x] selesai\n  - anak satu\n  - anak dua\n- [ ] belum');
  assert.equal(blocks[0].type, 'ul');
  assert.equal(blocks[0].items[0].checked, true);
  assert.equal(blocks[0].items[0].blocks[0].type, 'ul');
  assert.equal(blocks[0].items[0].blocks[0].items.length, 2);
  assert.equal(blocks[0].items[1].checked, false);
  assert.equal(blocks[0].items[1].children[0].text, 'belum');
});

test('parseMarkdown: ol mulai dari nomor selain 1, daftar longgar tetap satu', () => {
  const blocks = parseMarkdown('3. tiga\n\n4. empat');
  assert.equal(blocks.length, 1);
  assert.equal(blocks[0].type, 'ol');
  assert.equal(blocks[0].start, 3);
  assert.equal(blocks[0].items.length, 2);
});

test('parseMarkdown: kelanjutan teks item daftar yang membungkus', () => {
  const blocks = parseMarkdown('- item panjang\n  lanjutan barisnya\n- item dua');
  assert.equal(blocks[0].items.length, 2);
  assert.match(blocks[0].items[0].children[0].text, /lanjutan barisnya/);
});

test('parseInline: gambar, judul tautan, teks tautan berformat, kurung di URL', () => {
  const img = parseInline('![alt teks](https://example.com/x.png "Judul")');
  assert.deepEqual(img, [{ type: 'image', alt: 'alt teks', src: 'https://example.com/x.png', title: 'Judul' }]);
  const badImg = parseInline('![x](javascript:alert(1))');
  assert.equal(badImg[0].type, 'text');
  const titled = parseInline('[teks](https://example.com "Judul")');
  assert.equal(titled[0].type, 'link');
  assert.equal(titled[0].title, 'Judul');
  const fmt = parseInline('[**tebal**](https://example.com)');
  assert.equal(fmt[0].children[0].type, 'strong');
  const parens = parseInline('[wiki](https://en.wikipedia.org/wiki/A_(b))');
  assert.equal(parens[0].href, 'https://en.wikipedia.org/wiki/A_(b)');
  assert.equal(parens.length, 1);
});

test('parseInline: autolink sudut, URL polos, www, dan email', () => {
  const angle = parseInline('<https://example.com/a>');
  assert.equal(angle[0].type, 'link');
  assert.equal(angle[0].href, 'https://example.com/a');
  const bare = parseInline('buka https://example.com/path?a=1, lalu lanjut');
  assert.equal(bare[1].type, 'link');
  assert.equal(bare[1].href, 'https://example.com/path?a=1');
  const www = parseInline('lihat www.example.com/x.');
  assert.equal(www[1].type, 'link');
  assert.equal(www[1].href, 'https://www.example.com/x');
  const mail = parseInline('<a@b.id>');
  assert.equal(mail[0].href, 'mailto:a@b.id');
  // URL di dalam kode inline tidak jadi tautan.
  const inCode = parseInline('`https://example.com`');
  assert.equal(inCode[0].type, 'code');
});

test('parseInline: __bold__, ___bold+italic___, underscore tengah kata tetap literal', () => {
  assert.equal(parseInline('__tebal__')[0].type, 'strong');
  const both = parseInline('___keduanya___');
  assert.equal(both[0].type, 'strong');
  assert.equal(both[0].children[0].type, 'em');
  assert.deepEqual(parseInline('nama__file__saya'), [{ type: 'text', text: 'nama__file__saya' }]);
});

test('parseInline: kode backtick ganda memuat backtick tunggal', () => {
  const out = parseInline('pakai ``kode ` di dalam`` ya');
  assert.equal(out[1].type, 'code');
  assert.equal(out[1].text, 'kode ` di dalam');
});

test('parseMarkdown: heading setext h1/h2, penutup hashes dibuang, indentasi 3 spasi', () => {
  const blocks = parseMarkdown('Judul Besar\n===========\n\nJudul Kecil\n-----------\n\n## Tertutup ##\n\n   ### Tiga spasi');
  assert.deepEqual(blocks.map(b => [b.type, b.level]), [['h', 1], ['h', 2], ['h', 2], ['h', 3]]);
  assert.equal(blocks[2].children[0].text, 'Tertutup');
});

test('parseMarkdown: --- sesudah baris kosong tetap hr, bukan setext', () => {
  const blocks = parseMarkdown('paragraf\n\n---\n\npenutup');
  assert.deepEqual(blocks.map(b => b.type), ['p', 'hr', 'p']);
});

test('parseMarkdown: blok kode indentasi 4 spasi dan fence tilde', () => {
  const ind = parseMarkdown('    const x = 1;\n    const y = 2;');
  assert.deepEqual(ind, [{ type: 'code', text: 'const x = 1;\nconst y = 2;', lang: '' }]);
  const tilde = parseMarkdown('~~~python\nprint(1)\n~~~');
  assert.deepEqual(tilde, [{ type: 'code', text: 'print(1)', lang: 'python' }]);
});

test('parseMarkdown: hr dengan spasi antar penanda', () => {
  assert.deepEqual(parseMarkdown('- - -'), [{ type: 'hr' }]);
  assert.deepEqual(parseMarkdown('* * *'), [{ type: 'hr' }]);
});

test('parseMarkdown: blockquote kelanjutan malas', () => {
  const blocks = parseMarkdown('> baris satu\nbaris dua tanpa tanda\n\nparagraf luar');
  assert.equal(blocks[0].type, 'quote');
  assert.equal(blocks[0].blocks[0].children[0].text, 'baris satu\nbaris dua tanpa tanda');
  assert.equal(blocks[1].type, 'p');
});

test('parseMarkdown: tabel di dalam blockquote', () => {
  const blocks = parseMarkdown('> | A | B |\n> |---|---|\n> | 1 | 2 |');
  assert.equal(blocks[0].type, 'quote');
  assert.equal(blocks[0].blocks[0].type, 'table');
});

test('parseMarkdown: contoh pesan ruang Coding (tabel + heading + daftar)', () => {
  const sample = '## ✅ Yang Terverifikasi\n| Item | Status |\n|------|--------|\n| `GET /` → status **200** | ✅ Lulus |\n\n## 📁 Struktur\n- **`index.js`** — server\n- **`package.json`** — script';
  const blocks = parseMarkdown(sample);
  assert.deepEqual(blocks.map(b => b.type), ['h', 'table', 'h', 'ul']);
  assert.equal(blocks[1].rows[0][0][0].type, 'code');
  assert.equal(blocks[3].items[0].children[0].type, 'strong');
});

test('parseMarkdown: pipa dalam kode backtick ganda tidak membelah sel tabel (regresi 8fb7528)', () => {
  const blocks = parseMarkdown('| Kode | Arti |\n|------|------|\n| ``a|b`` | pipa |\n| `x|y` | satu |');
  assert.equal(blocks[0].type, 'table');
  assert.equal(blocks[0].rows.length, 2);
  assert.equal(blocks[0].rows[0].length, 2);
  assert.equal(blocks[0].rows[0][0][0].type, 'code');
  assert.equal(blocks[0].rows[0][0][0].text, 'a|b');
  assert.equal(blocks[0].rows[1][0][0].text, 'x|y');
});

test('parseMarkdown: pipa ter-escape dalam sel tabel tetap satu sel', () => {
  const blocks = parseMarkdown('| A | B |\n|---|---|\n| satu \\| dua | tiga |');
  assert.equal(blocks[0].type, 'table');
  assert.equal(blocks[0].rows[0].length, 2);
  assert.match(blocks[0].rows[0][0][0].text, /satu \| dua/);
});
