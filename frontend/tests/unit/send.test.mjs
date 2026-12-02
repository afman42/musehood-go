// Unit tests untuk rencana kirim pesan (planSend): logika murni di balik
// send() halaman — penjaga kosong/submitting, transformasi /slash,
// /bantu lokal, perintah tanpa argumen, dan bentuk payload.
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { planSend } from '../../src/lib/send.ts';

const seats = [
  { code: 'MUSE', name: 'Muse', rolePreset: '' },
  { code: 'PLAMO', name: 'Plamo', rolePreset: 'coder' },
];

function input(overrides = {}) {
  return {
    text: 'halo semua',
    submitting: false,
    pendingImage: '',
    pendingFile: null,
    replyToId: undefined,
    selectedTemplate: '',
    author: '',
    seats,
    integratorSeatCode: undefined,
    ...overrides,
  };
}

test('planSend: kirim normal → payload teks saja', () => {
  const plan = planSend(input());
  assert.deepEqual(plan, { kind: 'send', payload: { text: 'halo semua' } });
});

test('planSend: teks di-trim sebelum dikirim', () => {
  const plan = planSend(input({ text: '  halo  ' }));
  assert.equal(plan.payload.text, 'halo');
});

test('planSend: penjaga — kosong tanpa lampiran dan submitting → ignore', () => {
  assert.deepEqual(planSend(input({ text: '   ' })), { kind: 'ignore' });
  assert.deepEqual(planSend(input({ text: '' })), { kind: 'ignore' });
  assert.deepEqual(planSend(input({ submitting: true })), { kind: 'ignore' });
});

test('planSend: teks kosong tapi ada gambar/file tetap kirim', () => {
  const img = planSend(input({ text: '', pendingImage: 'data:image/png;base64,x' }));
  assert.deepEqual(img, { kind: 'send', payload: { text: '', imageUrl: 'data:image/png;base64,x' } });
  const file = { id: 'f1', name: 'a.txt' };
  const withFile = planSend(input({ text: '', pendingFile: file }));
  assert.deepEqual(withFile, { kind: 'send', payload: { text: '', attachment: file } });
});

test('planSend: /bantu → localHelp (tidak dikirim ke server)', () => {
  assert.deepEqual(planSend(input({ text: '/bantu' })), { kind: 'localHelp' });
});

test('planSend: /slash diubah menjadi pesan pemilik dengan nama kursi', () => {
  const ringkas = planSend(input({ text: '/ringkas' }));
  assert.match(ringkas.payload.text, /^@Muse Ringkas diskusi/);
  const kode = planSend(input({ text: '/kode buat fungsi tambah' }));
  assert.match(kode.payload.text, /^@Plamo Tulis kode/);
  const gambar = planSend(input({ text: '/gambar kucing oren' }));
  assert.equal(gambar.payload.text, 'Gambar: kucing oren');
});

test('planSend: perintah berargumen tanpa argumen → needsArg', () => {
  assert.deepEqual(planSend(input({ text: '/terjemah' })), { kind: 'needsArg', command: 'terjemah' });
  assert.deepEqual(planSend(input({ text: '/kode' })), { kind: 'needsArg', command: 'kode' });
  assert.deepEqual(planSend(input({ text: '/gambar' })), { kind: 'needsArg', command: 'gambar' });
});

test('planSend: perintah slash asing dikirim apa adanya', () => {
  const plan = planSend(input({ text: '/tidakkenal sesuatu' }));
  assert.deepEqual(plan, { kind: 'send', payload: { text: '/tidakkenal sesuatu' } });
});

test('planSend: ada lampiran → slash tidak diubah', () => {
  const plan = planSend(input({ text: '/bantu', pendingImage: 'data:image/png;base64,x' }));
  assert.equal(plan.kind, 'send');
  assert.equal(plan.payload.text, '/bantu');
});

test('planSend: payload membawa replyTo/template/author hanya bila terisi', () => {
  const plan = planSend(input({ replyToId: 'm1', selectedTemplate: 't1', author: 'Muse' }));
  assert.deepEqual(plan.payload, { text: 'halo semua', replyTo: 'm1', templateId: 't1', author: 'Muse' });
});

test('planSend: integrator dari settings; coder fallback ke integrator', () => {
  const custom = planSend(input({ text: '/ringkas', integratorSeatCode: 'PLAMO' }));
  assert.match(custom.payload.text, /^@Plamo Ringkas diskusi/);
  const noCoder = planSend(input({ text: '/kode x', seats: [{ code: 'MUSE', name: 'Muse', rolePreset: '' }] }));
  assert.match(noCoder.payload.text, /^@Muse Tulis kode/);
  const noSeats = planSend(input({ text: '/ringkas', seats: [] }));
  assert.match(noSeats.payload.text, /^@Muse Ringkas diskusi/);
});
