// Component tests SettingsChains (panel Rantai prompt): daftar
// rantai tersimpan + form buat rantai dengan langkah berkunci
// identitas objek (perbaikan audit Svelte 29 Nov 2026). Interaksi
// hapus-langkah-tengah diuji di tests/frontend-e2e-chains.mjs
// karena SSR tidak bisa berinteraksi.
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { renderComponent } from './compile.mjs';

const noop = () => {};
const seats = [
  { code: 'MUSE', name: 'Muse', provider: 'muse', avatar: '' },
  { code: 'M01', name: 'Plamo', provider: 'gateway', avatar: '' },
  { code: 'M02', name: 'GLM', provider: 'gateway', avatar: '' },
];
const chain = {
  id: 'chain-1', name: 'Riset lalu ringkas',
  steps: [
    { seatCode: 'M01', instruction: 'Teliti topik' },
    { seatCode: 'M02', instruction: 'Ringkas hasil' },
  ],
};

test('SettingsChains: daftar rantai + kontrol jalankan/hapus berlabel', async () => {
  const html = await renderComponent('SettingsChains', {
    current: { seats, chains: [chain], activeRoomId: 'r1' },
    refresh: async () => {}, notify: noop,
  });
  assert.match(html, /Rantai prompt/);
  assert.match(html, /Riset lalu ringkas/);
  // Urutan langkah tampil dengan nama kursi.
  assert.match(html, /1\. Plamo → 2\. GLM/);
  // Input teks awal + tombol jalankan berlabel aksesibel per rantai.
  assert.match(html, /aria-label="Teks awal rantai Riset lalu ringkas"/);
  assert.match(html, />Jalankan<\/button>/);
  assert.match(html, />Hapus<\/button>/);
});

test('SettingsChains: form buat — hanya kursi gateway, label langkah lengkap', async () => {
  const html = await renderComponent('SettingsChains', {
    current: { seats, chains: [], activeRoomId: 'r1' },
    refresh: async () => {}, notify: noop,
  });
  // Tanpa rantai: tidak ada daftar, form tetap tampil.
  assert.ok(!html.includes('template-item'), 'daftar rantai kosong tidak boleh tampil');
  assert.match(html, /aria-label="Nama rantai"/);
  assert.match(html, /aria-label="Kursi langkah 1"/);
  assert.match(html, /aria-label="Instruksi langkah 1"/);
  // Pilihan kursi hanya gateway (Muse antrean tidak ikut).
  assert.match(html, /Plamo \(M01\)/);
  assert.match(html, /GLM \(M02\)/);
  assert.ok(!html.includes('Muse (MUSE)'), 'kursi muse tidak boleh jadi langkah rantai');
  assert.match(html, />\+ Langkah<\/button>/);
  assert.match(html, />Simpan rantai<\/button>/);
  // Satu langkah awal: tombol hapus langkah belum tampil.
  assert.ok(!html.includes('Hapus langkah'), 'hapus langkah hanya bila > 1 langkah');
});
