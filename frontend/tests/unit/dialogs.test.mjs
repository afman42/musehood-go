// Unit tests untuk muatan dialog malas (dialogs.svelte.ts): urutan
// load → tick → open, spinner 150 ms, dan jalur gagal. File dikompilasi
// dengan svelte/compiler seperti chat.test.mjs.
import assert from 'node:assert/strict';
import { mkdirSync, readFileSync, writeFileSync } from 'node:fs';
import { stripTypeScriptTypes } from 'node:module';
import { dirname, join } from 'node:path';
import test, { mock } from 'node:test';
import { fileURLToPath } from 'node:url';
import { compileModule } from 'svelte/compiler';

const here = dirname(fileURLToPath(import.meta.url));
const libDir = join(here, '..', '..', 'src', 'lib');
const tmpDir = join(here, '.tmp');
mkdirSync(tmpDir, { recursive: true });
const source = readFileSync(join(libDir, 'dialogs.svelte.ts'), 'utf8');
const compiled = compileModule(stripTypeScriptTypes(source), { filename: 'dialogs.svelte.js' }).js.code;
writeFileSync(join(tmpDir, 'dialogs.mjs'), compiled);
const { DialogLoading, openLazyDialog } = await import('./.tmp/dialogs.mjs');

function deferred() {
  let resolve;
  let reject;
  const promise = new Promise((res, rej) => { resolve = res; reject = rej; });
  return { promise, resolve, reject };
}

test('openLazyDialog: open dipanggil sesudah load selesai, bukan sebelumnya', async () => {
  const loading = new DialogLoading();
  const gate = deferred();
  const calls = [];
  const done = openLazyDialog(loading, 'Uji',
    async () => { calls.push('load'); await gate.promise; },
    () => { calls.push('open'); });
  await Promise.resolve();
  assert.deepEqual(calls, ['load']);
  gate.resolve();
  await done;
  assert.deepEqual(calls, ['load', 'open']);
});

test('openLazyDialog: spinner hanya tampil bila muatan melewati 150 ms', async () => {
  mock.timers.enable({ apis: ['setTimeout'] });
  try {
    const loading = new DialogLoading();
    const gate = deferred();
    const done = openLazyDialog(loading, 'Pengaturan',
      async () => { await gate.promise; },
      () => {});
    mock.timers.tick(149);
    assert.equal(loading.name, null);
    mock.timers.tick(1);
    assert.equal(loading.name, 'Pengaturan');
    gate.resolve();
    await done;
    assert.equal(loading.name, null);
  } finally {
    mock.timers.reset();
  }
});

test('openLazyDialog: load gagal → open tidak dipanggil, error diteruskan, spinner bersih', async () => {
  const loading = new DialogLoading();
  let opened = false;
  await assert.rejects(
    openLazyDialog(loading, 'Uji',
      async () => { throw new Error('chunk gagal'); },
      () => { opened = true; }),
    /chunk gagal/,
  );
  assert.equal(opened, false);
  assert.equal(loading.name, null);
});

test('openLazyDialog: closure yang mengembalikan promise di-await; yang tidak, tidak ditunggu', async () => {
  const loading = new DialogLoading();
  const gate = deferred();
  let finished = false;
  const awaited = openLazyDialog(loading, 'Uji', async () => {}, async () => { await gate.promise; });
  void awaited.then(() => { finished = true; });
  await Promise.resolve();
  await Promise.resolve();
  assert.equal(finished, false);
  gate.resolve();
  await awaited;
  assert.equal(finished, true);

  // Pola ScheduleDialog saat ini: open async tapi tidak di-await halaman.
  const gate2 = deferred();
  let finished2 = false;
  const notAwaited = openLazyDialog(loading, 'Uji', async () => {}, () => { void gate2.promise; });
  void notAwaited.then(() => { finished2 = true; });
  await notAwaited;
  assert.equal(finished2, true);
  gate2.resolve();
});
