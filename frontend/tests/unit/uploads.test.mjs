// Unit test composable Uploads (uploads.svelte.ts): file dikompilasi
// dengan svelte/compiler lalu dijalankan di Node dengan input file
// yang di-stub.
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
const source = readFileSync(join(libDir, 'uploads.svelte.ts'), 'utf8');
const compiled = compileModule(stripTypeScriptTypes(source), { filename: 'uploads.svelte.js' }).js.code
  .replace(/from\s+['"]\.\/api['"]/g, "from '../../../src/lib/api.ts'");
writeFileSync(join(tmpDir, 'uploads.mjs'), compiled);
const { Uploads } = await import('./.tmp/uploads.mjs');

function fakeInput(file) {
  return { files: file ? [file] : [], value: 'C:\\fakepath\\x' };
}

test('Uploads: hasil lama tidak mengganti pilihan terakhir', async () => {
  const uploads = new Uploads();
  const gate = Promise.withResolvers();
  const old = uploads.chooseImage(fakeInput({ size: 1 }), () => gate.promise, hooks());
  await uploads.chooseImage(fakeInput({ size: 1 }), async () => 'baru', hooks());
  gate.resolve('lama');
  await old;
  assert.equal(uploads.pendingImage, 'baru');
});

test('Uploads: progres file tetap ada saat gambar selesai', async () => {
  const uploads = new Uploads();
  const gate = Promise.withResolvers();
  const file = uploads.chooseFile(fakeInput({ size: 1 }), (_, progress) => {
    progress(42);
    return gate.promise;
  }, hooks());
  await uploads.chooseImage(fakeInput({ size: 1 }), async () => 'gambar', hooks());
  assert.equal(uploads.uploadingFile, true);
  assert.equal(uploads.progress, 42);
  gate.resolve({ name: 'a.pdf' });
  await file;
  assert.equal(uploads.progress, null);
});

function hooks() {
  const notes = [];
  let done = 0;
  return {
    notes,
    get done() { return done; },
    notify: (text, error = false) => notes.push([text, error]),
    onDone: () => { done++; },
  };
}

test('Uploads: tanpa file tidak melakukan apa-apa', async () => {
  const uploads = new Uploads();
  const h = hooks();
  let called = false;
  await uploads.chooseImage(fakeInput(null), async () => { called = true; return 'url'; }, h);
  assert.equal(called, false);
  assert.equal(uploads.pendingImage, '');
  assert.deepEqual(h.notes, []);
});

test('Uploads: gambar di atas 2 MB ditolak dengan pesan', async () => {
  const uploads = new Uploads();
  const h = hooks();
  let called = false;
  await uploads.chooseImage(fakeInput({ size: 2 * 1024 * 1024 + 1 }), async () => { called = true; return 'url'; }, h);
  assert.equal(called, false);
  assert.deepEqual(h.notes, [['Ukuran gambar maksimal 2 MB.', true]]);
  assert.equal(uploads.uploadingImage, false);
});

test('Uploads: unggah gambar sukses mengisi pendingImage, progres, dan onDone', async () => {
  const uploads = new Uploads();
  const h = hooks();
  const progressSeen = [];
  await uploads.chooseImage(fakeInput({ size: 100 }), async (file, onProgress) => {
    assert.equal(uploads.uploadingImage, true);
    onProgress(40);
    progressSeen.push(uploads.progress);
    onProgress(100);
    return '/uploads/gambar.png';
  }, h);
  assert.equal(uploads.pendingImage, '/uploads/gambar.png');
  assert.deepEqual(progressSeen, [40]);
  assert.equal(uploads.uploadingImage, false);
  assert.equal(uploads.progress, null);
  assert.equal(h.done, 1);
  assert.deepEqual(h.notes, []);
});

test('Uploads: unggah gagal memberi tahu error dan membersihkan status', async () => {
  const uploads = new Uploads();
  const h = hooks();
  await uploads.chooseFile(fakeInput({ size: 100 }), async () => { throw new Error('server menolak'); }, h);
  assert.deepEqual(h.notes, [['server menolak', true]]);
  assert.equal(uploads.uploadingFile, false);
  assert.equal(uploads.progress, null);
  assert.equal(uploads.pendingFile, null);
  assert.equal(h.done, 0);
});

test('Uploads: file di atas 10 MB ditolak, di bawahnya diterima', async () => {
  const uploads = new Uploads();
  const h = hooks();
  await uploads.chooseFile(fakeInput({ size: 10 * 1024 * 1024 + 1 }), async () => ({ id: 'a1' }), h);
  assert.deepEqual(h.notes, [['Ukuran file maksimal 10 MB.', true]]);
  await uploads.chooseFile(fakeInput({ size: 10 * 1024 * 1024 }), async () => ({ id: 'a1', name: 'x.pdf' }), h);
  assert.deepEqual(uploads.pendingFile, { id: 'a1', name: 'x.pdf' });
});
