// Unit tests untuk helper scroll (isNearBottom, highlightMessage) dan
// draft per ruang (loadDraft/saveDraft), plus messageAuthorName.
import assert from 'node:assert/strict';
import { afterEach, mock, test } from 'node:test';
import { highlightMessage, isNearBottom } from '../../src/lib/scroll.ts';
import { loadDraft, saveDraft } from '../../src/lib/draft.ts';
import { messageAuthorName } from '../../src/lib/format.ts';

const originalStorage = globalThis.localStorage;
afterEach(() => { globalThis.localStorage = originalStorage; mock.timers.reset(); });

function fakeElement({ scrollHeight = 1000, scrollTop = 0, clientHeight = 100 } = {}) {
  return { scrollHeight, scrollTop, clientHeight };
}

test('isNearBottom: ambang bawaan 120 px dari bawah', () => {
  assert.equal(isNearBottom(fakeElement({ scrollTop: 900 })), true); // sisa 0
  assert.equal(isNearBottom(fakeElement({ scrollTop: 781 })), true); // sisa 119
  assert.equal(isNearBottom(fakeElement({ scrollTop: 780 })), false); // sisa 120, tidak < 120
  assert.equal(isNearBottom(fakeElement({ scrollTop: 0 })), false);
});

test('isNearBottom: ambang khusus (450 untuk gambar)', () => {
  assert.equal(isNearBottom(fakeElement({ scrollTop: 451 }), 450), true); // sisa 449
  assert.equal(isNearBottom(fakeElement({ scrollTop: 450 }), 450), false); // sisa 450
});

test('highlightMessage: gulir + sorot + lepas sorotan sesudah 1600 ms', () => {
  mock.timers.enable({ apis: ['setTimeout'] });
  const calls = [];
  const classes = new Set();
  const target = {
    scrollIntoView: (opts) => calls.push(opts),
    classList: { add: (c) => classes.add(c), remove: (c) => classes.delete(c) },
  };
  const container = { querySelector: (sel) => (sel === '[data-message-id="m1"]' ? target : null) };
  assert.equal(highlightMessage(container, 'm1'), true);
  assert.deepEqual(calls, [{ block: 'center', behavior: 'smooth' }]);
  assert.equal(classes.has('search-hit'), true);
  mock.timers.tick(1600);
  assert.equal(classes.has('search-hit'), false);
});

test('highlightMessage: pesan tidak ada mengembalikan false', () => {
  const container = { querySelector: () => null };
  assert.equal(highlightMessage(container, 'hilang'), false);
});

function stubStorage() {
  const map = new Map();
  return {
    getItem: (k) => (map.has(k) ? map.get(k) : null),
    setItem: (k, v) => map.set(k, String(v)),
    removeItem: (k) => map.delete(k),
    map,
  };
}

test('draft: simpan, baca, dan hapus saat teks kosong', () => {
  globalThis.localStorage = stubStorage();
  assert.equal(loadDraft('r1'), '');
  saveDraft('r1', 'halo');
  assert.equal(loadDraft('r1'), 'halo');
  assert.equal(loadDraft('r2'), '');
  saveDraft('r1', '');
  assert.equal(loadDraft('r1'), '');
  assert.equal(globalThis.localStorage.map.size, 0);
});

test('draft: storage yang melempar error diabaikan', () => {
  globalThis.localStorage = {
    getItem: () => { throw new Error('denied'); },
    setItem: () => { throw new Error('denied'); },
    removeItem: () => { throw new Error('denied'); },
  };
  assert.equal(loadDraft('r1'), '');
  saveDraft('r1', 'halo'); // tidak boleh melempar
});

test('messageAuthorName: pemilik, peserta, kursi dikenal dan tidak', () => {
  const seats = [{ code: 'M01', name: 'Plamo' }];
  assert.equal(messageAuthorName({ authorType: 'owner' }, 'Arman', seats), 'Arman');
  assert.equal(messageAuthorName({ authorType: 'owner', author: 'Budi' }, 'Arman', seats), 'Budi');
  assert.equal(messageAuthorName({ authorType: 'owner' }, '', seats), '');
  assert.equal(messageAuthorName({ authorType: 'seat', seat: 'M01' }, 'Arman', seats), 'Plamo');
  assert.equal(messageAuthorName({ authorType: 'seat', seat: 'M99' }, 'Arman', seats), 'M99');
});
