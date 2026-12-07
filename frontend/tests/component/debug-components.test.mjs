// Component tests: render SSR panel Debug dan periksa markup hasil
// (judul, status tanpa sesi, form breakpoint dan watch).
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { renderComponent } from './compile.mjs';

test('DebugPanel: judul, status tanpa sesi, dan form breakpoint/watch tampil', async () => {
  const html = await renderComponent('DebugPanel', { roomId: 'room-utama' });
  assert.match(html, /Debug \(DAP \/ delve\)/);
  assert.match(html, /Tidak ada sesi debug aktif/);
  assert.match(html, /Mulai debug/);
  assert.match(html, /Hentikan sesi/);
  assert.match(html, /File breakpoint/);
  assert.match(html, /Nomor baris breakpoint/);
  assert.match(html, /Belum ada breakpoint/);
  // Form watch hanya tampil saat sesi aktif, jadi tidak ada di
  // render awal tanpa sesi.
  assert.doesNotMatch(html, /Ekspresi watch/);
});
