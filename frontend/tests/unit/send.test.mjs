// Unit tests untuk rencana kirim pesan (planSend): logika murni di balik
// send() halaman — penjaga kosong/submitting dan bentuk payload.
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { planSend } from '../../src/lib/send.ts';

function input(overrides = {}) {
  return {
    text: 'halo semua',
    submitting: false,
    pendingImage: '',
    pendingFile: null,
    replyToId: undefined,
    ...overrides,
  };
}

test('planSend: tunggu unggahan selesai walau ada teks', () => {
  assert.equal(planSend(input({ uploading: true })).kind, 'ignore');
});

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

test('planSend: teks diawali / dikirim apa adanya', () => {
  const plan = planSend(input({ text: '/ringkas' }));
  assert.deepEqual(plan, { kind: 'send', payload: { text: '/ringkas' } });
  const unknown = planSend(input({ text: '/tidakkenal sesuatu' }));
  assert.deepEqual(unknown, { kind: 'send', payload: { text: '/tidakkenal sesuatu' } });
});

test('planSend: payload membawa replyTo hanya bila terisi', () => {
  const plan = planSend(input({ replyToId: 'm1' }));
  assert.deepEqual(plan.payload, { text: 'halo semua', replyTo: 'm1' });
});
