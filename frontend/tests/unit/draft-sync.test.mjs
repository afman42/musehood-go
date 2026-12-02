// Unit test composable DraftSync (draft.svelte.ts): file dikompilasi
// dengan svelte/compiler lalu dijalankan di Node dengan localStorage
// yang di-stub. Method sync() dites langsung tanpa $effect.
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
const source = readFileSync(join(libDir, 'draft.svelte.ts'), 'utf8');
const compiled = compileModule(stripTypeScriptTypes(source), { filename: 'draft.svelte.js' }).js.code
  .replace(/from\s+['"]\.\/draft['"]/g, "from '../../../src/lib/draft.ts'");
writeFileSync(join(tmpDir, 'draft-sync.mjs'), compiled);
const { DraftSync } = await import('./.tmp/draft-sync.mjs');

function stubStorage() {
  const map = new Map();
  globalThis.localStorage = {
    getItem: (k) => (map.has(k) ? map.get(k) : null),
    setItem: (k, v) => map.set(k, String(v)),
    removeItem: (k) => map.delete(k),
  };
  return map;
}

test('DraftSync: ruang baru memuat draft tersimpan ruang itu', () => {
  const map = stubStorage();
  map.set('musehood-draft-r1', 'halo dari draft');
  const draft = new DraftSync();
  draft.sync('r1');
  assert.equal(draft.text, 'halo dari draft');
});

test('DraftSync: teks berubah di ruang sama disimpan ke draft ruang itu', () => {
  const map = stubStorage();
  const draft = new DraftSync();
  draft.sync('r1');
  draft.text = 'ketikan baru';
  draft.sync('r1');
  assert.equal(map.get('musehood-draft-r1'), 'ketikan baru');
});

test('DraftSync: pindah ruang tidak menimpa draft ruang baru dengan teks ruang lama', () => {
  const map = stubStorage();
  map.set('musehood-draft-r2', 'draft r2 asli');
  const draft = new DraftSync();
  draft.sync('r1');
  draft.text = 'teks r1';
  draft.sync('r1');
  draft.sync('r2');
  assert.equal(draft.text, 'draft r2 asli');
  assert.equal(map.get('musehood-draft-r2'), 'draft r2 asli');
  assert.equal(map.get('musehood-draft-r1'), 'teks r1');
});

test('DraftSync: teks kosong menghapus draft, ruang kosong diabaikan', () => {
  const map = stubStorage();
  const draft = new DraftSync();
  draft.sync('r1');
  draft.text = 'isi';
  draft.sync('r1');
  draft.text = '';
  draft.sync('r1');
  assert.equal(map.has('musehood-draft-r1'), false);
  draft.text = 'tidak disimpan';
  draft.sync('');
  assert.equal(map.size, 0);
});
