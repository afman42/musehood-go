// Tes komponen titik kesehatan kursi: hijau (sehat), merah (bermasalah),
// abu (belum dicek) dari seat.health yang diisi server.
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { renderComponent } from './compile.mjs';

const noop = () => {};
const base = { code: 'M01', name: 'Plamo', role: 'Pelaksana', provider: 'gateway', present: false, avatar: '/avatars/m01.svg' };
const healthy = { ...base, present: true, health: { ok: true, latencyMs: 12, checkedAt: '2026-11-30T01:23:45.000Z' } };
const broken = { ...base, code: 'M02', name: 'GLM', role: 'Peninjau', health: { ok: false, latencyMs: 3, checkedAt: '2026-11-30T01:24:00.000Z', error: 'koneksi ditolak' } };
const unchecked = { ...base, code: 'M03', name: 'Argon', role: 'Visual' };

test('SeatStrip: titik hijau/merah/abu sesuai kesehatan kursi', async () => {
  const html = await renderComponent('SeatStrip', { seats: [healthy, broken, unchecked], onMention: noop });
  assert.match(html, /Sehat — dicek \d{2}:\d{2}/);
  assert.match(html, /Bermasalah: koneksi ditolak/);
  assert.match(html, /Belum dicek/);
  assert.match(html, /presence-dot bad/);
  assert.match(html, /presence-dot offline/);
});

test('SeatStrip: kursi sehat tidak membawa kelas bad/offline', async () => {
  const html = await renderComponent('SeatStrip', { seats: [healthy], onMention: noop });
  assert.ok(!html.includes('presence-dot bad'));
  assert.ok(!html.includes('presence-dot offline'));
});

// Regresi audit frontend putaran 4: status kesehatan tidak boleh hanya
// lewat warna — aria-label tombol kursi menyertakan judul kesehatan.
test('SeatStrip: aria-label tombol kursi menyertakan status kesehatan', async () => {
  const html = await renderComponent('SeatStrip', { seats: [healthy, broken, unchecked], onMention: noop });
  assert.match(html, /aria-label="Sebut Plamo Pelaksana — Sehat — dicek \d{2}:\d{2}"/);
  assert.match(html, /aria-label="Sebut GLM Peninjau — Bermasalah: koneksi ditolak"/);
  assert.match(html, /aria-label="Sebut Argon Visual — Belum dicek"/);
  // Titik dekoratif disembunyikan dari teknologi bantu (status sudah di label).
  assert.match(html, /presence-dot[^>]*aria-hidden="true"/);
});
