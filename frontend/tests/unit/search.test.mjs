// Unit test composable MessageSearch (search.svelte.ts): file
// dikompilasi dengan svelte/compiler lalu dijalankan di Node.
import assert from 'node:assert/strict';
import { mkdirSync, readFileSync, writeFileSync } from 'node:fs';
import { stripTypeScriptTypes } from 'node:module';
import { dirname, join } from 'node:path';
import test from 'node:test';
import { fileURLToPath } from 'node:url';
import { compileModule } from 'svelte/compiler';

const here = dirname(fileURLToPath(import.meta.url));
const libDir = join(here, '..', '..', 'src', 'lib');
const tmpDir = join(here, '.tmp');
mkdirSync(tmpDir, { recursive: true });
const source = readFileSync(join(libDir, 'search.svelte.ts'), 'utf8');
const compiled = compileModule(stripTypeScriptTypes(source), { filename: 'search.svelte.js' }).js.code
  .replace(/from\s+['"]\.\/types['"]/g, "from '../../../src/lib/types.ts'");
writeFileSync(join(tmpDir, 'search.mjs'), compiled);
const { MessageSearch } = await import('./.tmp/search.mjs');

const messages = [
  { id: 'm1', text: 'Halo dunia' },
  { id: 'm2', text: 'halo lagi' },
  { id: 'm3', text: 'Tidak terkait' },
];

test('MessageSearch: kata kunci kosong menghasilkan nol hasil', () => {
  const search = new MessageSearch(() => messages);
  assert.deepEqual(search.matches, []);
  search.query = '   ';
  assert.deepEqual(search.matches, []);
});

test('MessageSearch: hasil menyaring pesan tanpa peka huruf besar/kecil', () => {
  const search = new MessageSearch(() => messages);
  search.query = 'HALO';
  assert.deepEqual(search.matches.map((m) => m.id), ['m1', 'm2']);
});

test('MessageSearch: step memutar di ujung daftar dua arah', () => {
  const search = new MessageSearch(() => messages);
  search.query = 'halo';
  assert.equal(search.step(1), 'm2');
  assert.equal(search.step(1), 'm1');
  assert.equal(search.step(-1), 'm2');
  assert.equal(search.matchIndex, 1);
});

test('MessageSearch: kata kunci baru mulai dari hasil pertama', () => {
  const search = new MessageSearch(() => messages);
  search.query = 'halo';
  search.step(1);
  search.query = 'a';
  assert.equal(search.matchIndex, 0);
});

test('MessageSearch: posisi mengikuti jumlah hasil saat pesan berkurang', () => {
  const search = new MessageSearch(() => messages);
  search.query = 'halo';
  search.step(1);
  search.matches = [messages[0]];
  assert.equal(search.matchIndex, 0);
  assert.equal(search.step(-1), 'm1');
});

test('MessageSearch: step tanpa hasil mengembalikan null', () => {
  const search = new MessageSearch(() => messages);
  assert.equal(search.step(1), null);
  search.query = 'tidakada';
  assert.equal(search.step(-1), null);
});

test('MessageSearch: toggle membalik keadaan, mengosongkan kata kunci, dan membersihkan hasil server', () => {
  const search = new MessageSearch(() => messages);
  search.query = 'halo';
  search.matchIndex = 1;
  let cleared = 0;
  search.toggle(() => { cleared++; });
  assert.equal(search.open, true);
  assert.equal(search.query, '');
  assert.equal(search.matchIndex, 0);
  assert.equal(cleared, 1);
  search.toggle(() => { cleared++; });
  assert.equal(search.open, false);
  assert.equal(cleared, 2);
});
