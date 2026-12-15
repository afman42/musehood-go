// Unit test composable chat.svelte.ts: file dikompilasi dengan
// svelte/compiler (setelah strip tipe TS) lalu dijalankan di Node
// dengan fetch + document yang di-stub.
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
const source = readFileSync(join(libDir, 'chat.svelte.ts'), 'utf8');
const compiled = compileModule(stripTypeScriptTypes(source), { filename: 'chat.svelte.js' }).js.code
  .replace(/from\s+['"]\.\/api['"]/g, "from '../../../src/lib/api.ts'")
  .replace(/from\s+['"]\.\/types['"]/g, "from '../../../src/lib/types.ts'")
  .replace(/from\s+['"]\.\/desktopNotify['"]/g, "from '../../../src/lib/desktopNotify.ts'")
  .replace(/from\s+['"]\.\/format['"]/g, "from '../../../src/lib/format.ts'");
writeFileSync(join(tmpDir, 'chat.mjs'), compiled);
const { createChat, seenCount, unreadCount, notificationsEnabled, NOTIFY_KEY } = await import('./.tmp/chat.mjs');

const darkToggles = [];
globalThis.document = {
  hidden: false,
  querySelector: () => null,
  documentElement: { classList: { toggle: (name, on) => darkToggles.push([name, on]) } },
};

const sampleState = () => ({
  owner: { name: 'Arman' },
  group: { name: 'Grup' },
  seats: [
    { code: 'M01', name: 'Plamo', avatar: '' },
    { code: 'M02', name: 'GLM', avatar: '' },
  ],
  rooms: [
    { id: 'r1', name: 'Utama', seatCodes: [] },
    { id: 'r2', name: 'Riset', seatCodes: ['M02'] },
  ],
  activeRoomId: 'r2',
  messages: [
    { id: 'm1', text: 'satu', pinned: true },
    { id: 'm2', text: 'dua' },
  ],
  settings: { baseUrl: 'http://gateway', gatewayProtocol: 'openai', hasApiKey: true, darkMode: true },
});

let calls;
let stateBody;
let failState;
function stubFetch() {
  calls = [];
  stateBody = sampleState();
  failState = false;
  globalThis.fetch = async (url, init = {}) => {
    const body = typeof init.body === 'string' ? JSON.parse(init.body) : init.body;
    calls.push({ url: String(url), method: init.method || 'GET', body });
    if (String(url) === '/api/state') {
      if (failState) throw new Error('jaringan putus');
      return { ok: true, status: 200, json: async () => structuredClone(stateBody) };
    }
    if (String(url).startsWith('/api/search')) {
      return { ok: true, status: 200, json: async () => ({ results: [{ id: 'm1', text: 'satu' }] }) };
    }
    if (String(url) === '/api/upload-image') {
      return { ok: true, status: 200, json: async () => ({ imageUrl: '/images/x.png' }) };
    }
    return { ok: true, status: 200, json: async () => ({}) };
  };
}
const wait = ms => new Promise(r => setTimeout(r, ms));

test('keadaan awal kosong', () => {
  stubFetch();
  const chat = createChat({});
  assert.equal(chat.current, undefined);
  assert.deepEqual(chat.pinnedMessages, []);
  assert.equal(chat.connectionReady, false);
  assert.equal(chat.notice, undefined);
});

test('refresh menerapkan state + derived', async () => {
  stubFetch();
  let before = 0;
  let after = 0;
  const chat = createChat({ beforeApply: () => before++, afterApply: () => after++ });
  await chat.refresh();
  assert.equal(chat.current.seats.length, 2);
  assert.equal(chat.activeRoom.name, 'Riset');
  assert.deepEqual(chat.roomSeats.map(s => s.code), ['M02']); // seatCodes ruang aktif
  assert.deepEqual(chat.pinnedMessages.map(m => m.id), ['m1']);
  assert.equal(chat.connectionReady, true);
  assert.deepEqual(darkToggles.find(([name]) => name === 'dark'), ['dark', true]);
  assert.deepEqual(darkToggles.find(([name]) => name === 'density-compact'), ['density-compact', false]);
  assert.equal(before, 1);
  assert.equal(after, 1);
  // Refresh kedua tanpa perubahan pesan: afterApply tidak dipanggil lagi.
  await chat.refresh();
  assert.equal(before, 2);
  assert.equal(after, 1);
});

test('notify mengisi notice', () => {
  stubFetch();
  const chat = createChat({});
  chat.notify('Halo', true);
  assert.equal(chat.notice.text, 'Halo');
  assert.equal(chat.notice.error, true);
  assert.equal(chat.notice.target, null);
});

test('sendMessage memposting payload lengkap lalu refresh', async () => {
  stubFetch();
  const chat = createChat({});
  await chat.refresh();
  calls = [];
  await chat.sendMessage({ text: 'hai', replyTo: 'm1' });
  assert.equal(calls[0].url, '/api/message');
  assert.equal(calls[0].method, 'POST');
  const { submissionId, ...payload } = calls[0].body;
  assert.ok(submissionId);
  assert.deepEqual(payload, { text: 'hai', roomId: 'r2', replyTo: 'm1' });
  assert.equal(calls[1].url, '/api/state');
});

test('aksi pesan memanggil route yang benar', async () => {
  stubFetch();
  const chat = createChat({});
  await chat.togglePin({ id: 'm1' });
  await chat.toggleReact({ id: 'm2' }, '👍');
  await chat.removeMessage({ id: 'm3' });
  await chat.saveEdit('m4', 'baru');
  await chat.decideApproval('a1', true);
  const posts = calls.filter(c => c.method === 'POST').map(c => [c.url, c.body]);
  assert.deepEqual(posts, [
    ['/api/message/m1/pin', {}],
    ['/api/message/m2/react', { emoji: '👍' }],
    ['/api/message/m3/delete', {}],
    ['/api/message/m4/edit', { text: 'baru' }],
    ['/api/approvals/a1', { approved: true }],
  ]);
});

test('uploadImage mengembalikan imageUrl', async () => {
  stubFetch();
  const chat = createChat({});
  const url = await chat.uploadImage(new File(['x'], 'x.png', { type: 'image/png' }));
  assert.equal(url, '/images/x.png');
  assert.ok(calls[0].body instanceof FormData);
});

test('upload dengan callback progress tetap jalan (fallback fetch di Node)', async () => {
  stubFetch();
  const chat = createChat({});
  const seen = [];
  const url = await chat.uploadImage(new File(['x'], 'x.png', { type: 'image/png' }), pct => seen.push(pct));
  assert.equal(url, '/images/x.png');
  // Di Node tidak ada XMLHttpRequest, jadi jalur fetch dipakai dan
  // callback progress tidak dipanggil — hasil unggahan tetap benar.
  assert.deepEqual(seen, []);
});

test('scheduleSearch debounce + clearSearchResults', async () => {
  stubFetch();
  const chat = createChat({});
  chat.scheduleSearch('satu');
  await wait(450);
  assert.deepEqual(chat.serverResults.map(r => r.id), ['m1']);
  assert.ok(calls.some(c => c.url === '/api/search?q=satu'));
  chat.clearSearchResults();
  assert.deepEqual(chat.serverResults, []);
});

test('scheduleSearch: respons query lama yang tiba belakangan tidak menimpa query baru', async () => {
  stubFetch();
  globalThis.fetch = async (url) => {
    const u = String(url);
    if (u.startsWith('/api/search?q=lama')) {
      await wait(400);
      return { ok: true, status: 200, json: async () => ({ results: [{ id: 'lama', text: 'lama' }] }) };
    }
    if (u.startsWith('/api/search?q=baru')) {
      return { ok: true, status: 200, json: async () => ({ results: [{ id: 'baru', text: 'baru' }] }) };
    }
    return { ok: true, status: 200, json: async () => ({}) };
  };
  const chat = createChat({});
  chat.scheduleSearch('lama');
  await wait(350); // timer 300 ms menyala, request lama sedang terbang
  chat.scheduleSearch('baru');
  await wait(350); // request baru selesai lebih dulu
  assert.deepEqual(chat.serverResults.map(r => r.id), ['baru']);
  await wait(500); // respons lama tiba belakangan — tidak boleh menimpa
  assert.deepEqual(chat.serverResults.map(r => r.id), ['baru']);
});

test('clearSearchResults: request yang sudah terbang tidak menghidupkan lagi hasil', async () => {
  stubFetch();
  globalThis.fetch = async (url) => {
    const u = String(url);
    if (u.startsWith('/api/search')) {
      await wait(300);
      return { ok: true, status: 200, json: async () => ({ results: [{ id: 'm1', text: 'satu' }] }) };
    }
    return { ok: true, status: 200, json: async () => ({}) };
  };
  const chat = createChat({});
  chat.scheduleSearch('satu');
  await wait(350); // request sedang terbang
  chat.clearSearchResults();
  assert.deepEqual(chat.serverResults, []);
  await wait(400); // respons tiba sesudah dibersihkan
  assert.deepEqual(chat.serverResults, []);
});

test('sendMessage: refresh gagal sesudah POST sukses tidak melaporkan gagal', async () => {
  stubFetch();
  globalThis.fetch = async (url) => {
    const u = String(url);
    if (u === '/api/message') return { ok: true, status: 200, json: async () => ({}) };
    if (u === '/api/state') throw new Error('jaringan goyang');
    return { ok: true, status: 200, json: async () => ({}) };
  };
  const chat = createChat({});
  // Pesan sudah terkirim (POST sukses); refresh yang gagal tidak boleh
  // membuat pemanggil mengira pengiriman gagal (risiko kirim ganda).
  await chat.sendMessage({ text: 'halo' });
});

function outboxFixture(t, items = []) {
  stubFetch();
  const old = globalThis.localStorage;
  const store = new Map([['musehood-outbox', JSON.stringify(items)]]);
  globalThis.localStorage = {
    getItem: k => store.get(k), setItem: (k,v) => store.set(k,v), removeItem: k => store.delete(k),
  };
  t.after(() => { globalThis.localStorage = old; });
  return () => JSON.parse(store.get('musehood-outbox') ?? '[]');
}

for (const offline of [true, false]) {
  test(`antrean penuh saat ${offline ? 'luring' : 'koneksi putus'} menolak kiriman`, async t => {
    outboxFixture(t);
    localStorage.setItem = () => { throw new Error('penuh'); };
    Object.defineProperty(navigator, 'onLine', { value: !offline, configurable: true });
    t.after(() => { delete navigator.onLine; });
    const chat = createChat({});
    globalThis.fetch = async () => { throw new TypeError('putus'); };
    await assert.rejects(chat.sendMessage({ text: 'jangan hilang' }), /antrean/i);
    assert.equal(chat.notice, undefined);
  });
}

for (const status of [429, 503, 422]) {
  test(`antrean HTTP ${status} menjaga pesan dan membatasi percobaan`, async t => {
    const read = outboxFixture(t, [{ text: 'pesan lama' }]);
    const fallback = fetch;
    const ids = [];
    globalThis.fetch = async (url, init) => {
      if (url !== '/api/message') return fallback(url, init);
      ids.push(JSON.parse(init.body).submissionId);
      return new Response(status === 503 ? 'down' : JSON.stringify({ error: 'ditolak' }), { status });
    };
    const chat = createChat({});
    for (let i = 0; i < 6; i++) {
      const stop = chat.startPolling();
      await wait(10);
      stop();
      assert.equal(read()[0]?.text, 'pesan lama');
    }
    assert.equal(ids.length, status === 422 ? 1 : 3);
    assert.ok(ids[0]);
    assert.equal(new Set(ids).size, 1);
    assert.ok(chat.notice?.error);
    assert.match(chat.notice.text, /pesan lama/);
  });
}

test('kirim langsung mengantrekan 503 dan memakai ID yang sama saat berhasil', async t => {
  const read = outboxFixture(t);
  const fallback = fetch;
  const ids = [];
  globalThis.fetch = async (url, init) => {
    if (url !== '/api/message') return fallback(url, init);
    ids.push(JSON.parse(init.body).submissionId);
    return new Response('{}', { status: ids.length === 1 ? 503 : 202 });
  };
  const chat = createChat({});
  await chat.sendMessage({ text: 'ulang' });
  assert.ok(read()[0]?.submissionId);
  const stop = chat.startPolling();
  await wait(20);
  stop();
  assert.deepEqual(ids, [ids[0], ids[0]]);
  assert.deepEqual(read(), []);
});

test('flushOutbox: pesan yang diantrekan di tengah flush tidak hilang', async () => {
  stubFetch();
  const store = new Map();
  store.set('musehood-outbox', JSON.stringify([{ text: 'antre1' }]));
  globalThis.localStorage = {
    getItem: k => (store.has(k) ? store.get(k) : null),
    setItem: (k, v) => store.set(k, String(v)),
    removeItem: k => store.delete(k),
  };
  globalThis.fetch = async (url, init = {}) => {
    const u = String(url);
    if (u === '/api/message') {
      const body = typeof init.body === 'string' ? JSON.parse(init.body) : {};
      if (body.text === 'antre1') {
        await wait(300);
        return { ok: true, status: 200, json: async () => ({}) };
      }
      throw new TypeError('Failed to fetch');
    }
    if (u === '/api/state') return { ok: true, status: 200, json: async () => structuredClone(stateBody) };
    return { ok: true, status: 200, json: async () => ({}) };
  };
  const chat = createChat({});
  const stop = chat.startPolling(); // memicu flushOutbox untuk antre1
  await chat.sendMessage({ text: 'antre2' }); // gagal jaringan → ikut antre di tengah flush
  await wait(500); // flush antre1 selesai
  stop();
  const left = JSON.parse(store.get('musehood-outbox') ?? '[]');
  assert.deepEqual(left.map(i => i.text), ['antre2']);
});

test('startPolling berulang lalu berhenti', async () => {
  stubFetch();
  const chat = createChat({});
  const stop = chat.startPolling();
  await wait(1600);
  const during = calls.filter(c => c.url === '/api/state').length;
  assert.ok(during >= 3, `polling hanya ${during}x`);
  stop();
  await wait(900);
  const after = calls.filter(c => c.url === '/api/state').length;
  assert.equal(after, during);
});

test('polling gagal memberi notifikasi koneksi terputus sekali', async () => {
  stubFetch();
  failState = true;
  const chat = createChat({});
  const stop = chat.startPolling();
  await wait(1600);
  stop();
  assert.ok(chat.notice?.text.includes('Koneksi server terputus'), chat.notice?.text);
  assert.equal(chat.notice.error, true);
});

test('polling saat tab tersembunyi memakai interval lambat', async () => {
  stubFetch();
  const chat = createChat({});
  globalThis.document.hidden = true;
  try {
    const stop = chat.startPolling();
    await wait(1600);
    stop();
    const count = calls.filter(c => c.url === '/api/state').length;
    // Interval tersembunyi 3000 ms: dalam 1,6 dtk hanya polling awal.
    assert.equal(count, 1, `polling tersembunyi ${count}x`);
  } finally {
    globalThis.document.hidden = false;
  }
});

test('SSE: event state memicu refresh; error SSE jatuh kembali ke polling cepat', async () => {
  stubFetch();
  const instances = [];
  class FakeEventSource {
    constructor(url) {
      this.url = url;
      this.listeners = {};
      this.closed = false;
      instances.push(this);
    }
    addEventListener(type, fn) { this.listeners[type] = fn; }
    close() { this.closed = true; }
  }
  globalThis.EventSource = FakeEventSource;
  let stop;
  try {
    const chat = createChat({});
    stop = chat.startPolling();
    assert.equal(instances.length, 1);
    assert.equal(instances[0].url, '/api/events');
    // Koneksi SSE sehat: polling melambat, jadi sesudah polling awal
    // tidak ada fetch state berikutnya dalam 900 ms…
    instances[0].onopen();
    await wait(900);
    const afterOpen = calls.filter(c => c.url === '/api/state').length;
    // …tetapi event 'state' dari server memicu refresh (debounce 150 ms).
    instances[0].listeners.state();
    await wait(400);
    const afterEvent = calls.filter(c => c.url === '/api/state').length;
    assert.ok(afterEvent > afterOpen, `event SSE tidak memicu refresh (${afterOpen} -> ${afterEvent})`);
    // SSE putus: polling kembali cepat (700 ms) sebagai fallback.
    instances[0].onerror();
    const beforeFallback = calls.filter(c => c.url === '/api/state').length;
    await wait(1600);
    const afterFallback = calls.filter(c => c.url === '/api/state').length;
    assert.ok(afterFallback >= beforeFallback + 2, `fallback polling lambat (${beforeFallback} -> ${afterFallback})`);
    stop();
    stop = undefined;
    assert.equal(instances[0].closed, true);
  } finally {
    stop?.();
    delete globalThis.EventSource;
  }
});

test('SSE: koneksi ditutup permanen (401 PIN) disambung ulang sesudah login', async () => {
  stubFetch();
  // /api/state menolak dengan 401 selama PIN belum login.
  let pinBlocked = true;
  globalThis.fetch = async (url, init = {}) => {
    const body = typeof init.body === 'string' ? JSON.parse(init.body) : init.body;
    calls.push({ url: String(url), method: init.method || 'GET', body });
    if (String(url) === '/api/state') {
      if (pinBlocked) return { ok: false, status: 401, json: async () => ({ error: 'PIN diperlukan' }) };
      return { ok: true, status: 200, json: async () => structuredClone(stateBody) };
    }
    return { ok: true, status: 200, json: async () => ({}) };
  };
  const instances = [];
  class FakeEventSource {
    constructor(url) {
      this.url = url;
      this.listeners = {};
      this.closed = false;
      this.readyState = 0;
      instances.push(this);
    }
    addEventListener(type, fn) { this.listeners[type] = fn; }
    close() { this.closed = true; this.readyState = 2; }
  }
  globalThis.EventSource = FakeEventSource;
  let stop;
  try {
    const chat = createChat({});
    stop = chat.startPolling();
    assert.equal(instances.length, 1);
    // Browser menutup EventSource permanen sesudah respons 401.
    instances[0].readyState = 2;
    instances[0].onerror();
    // Selama PIN masih diperlukan, polling tidak menyambung ulang.
    await wait(1800);
    assert.equal(chat.pinRequired, true);
    assert.equal(instances.length, 1, 'SSE disambung ulang padahal PIN masih diperlukan');
    // Sesudah login (state bisa dimuat), polling menyambung ulang SSE.
    pinBlocked = false;
    await wait(1800);
    assert.equal(chat.pinRequired, false);
    assert.equal(instances.length, 2, 'SSE tidak disambung ulang sesudah login');
    stop();
    stop = undefined;
    assert.equal(instances[1].closed, true);
  } finally {
    stop?.();
    delete globalThis.EventSource;
  }
});

test('SSE: pelanggan penuh (503/CLOSED) disambung ulang sekali, throttle 5 dtk menahan berikutnya', async () => {
  stubFetch();
  const instances = [];
  class FakeEventSource {
    constructor(url) {
      this.url = url;
      this.listeners = {};
      this.closed = false;
      this.readyState = 0;
      instances.push(this);
    }
    addEventListener(type, fn) { this.listeners[type] = fn; }
    close() { this.closed = true; this.readyState = 2; }
  }
  globalThis.EventSource = FakeEventSource;
  let stop;
  try {
    const chat = createChat({});
    stop = chat.startPolling();
    assert.equal(instances.length, 1);
    // Server menolak 503 (pelanggan penuh): browser menutup permanen.
    instances[0].readyState = 2;
    instances[0].onerror();
    // Polling berikutnya (tanpa PIN) menyambung ulang tepat sekali.
    await wait(1600);
    assert.equal(instances.length, 2, 'SSE tidak disambung ulang sesudah CLOSED');
    // Koneksi baru juga ditutup server: throttle 5 dtk menahan
    // sambung-ulang berikutnya walau polling terus berjalan.
    instances[1].readyState = 2;
    instances[1].onerror();
    await wait(2200);
    assert.equal(instances.length, 2, 'throttle 5 dtk tidak menahan sambung-ulang');
    stop();
    stop = undefined;
    assert.equal(instances[1].closed, true);
  } finally {
    stop?.();
    delete globalThis.EventSource;
  }
});

test('SSE: error saat CONNECTING/OPEN tidak memicu sambung-ulang manual', async () => {
  stubFetch();
  const instances = [];
  class FakeEventSource {
    constructor(url) {
      this.url = url;
      this.listeners = {};
      this.closed = false;
      this.readyState = 0; // CONNECTING: browser mencoba ulang sendiri
      instances.push(this);
    }
    addEventListener(type, fn) { this.listeners[type] = fn; }
    close() { this.closed = true; this.readyState = 2; }
  }
  globalThis.EventSource = FakeEventSource;
  let stop;
  try {
    const chat = createChat({});
    stop = chat.startPolling();
    assert.equal(instances.length, 1);
    instances[0].onerror(); // error transien, readyState tetap 0
    await wait(1600);
    assert.equal(instances.length, 1, 'sambung-ulang manual padahal browser masih mencoba');
    // OPEN (1) pun tidak disambung ulang manual.
    instances[0].readyState = 1;
    instances[0].onerror();
    await wait(1600);
    assert.equal(instances.length, 1, 'sambung-ulang manual saat OPEN');
    stop();
    stop = undefined;
  } finally {
    stop?.();
    delete globalThis.EventSource;
  }
});

function stubNotifyEnv({ permission = 'granted', enabled = true } = {}) {
  const shown = [];
  globalThis.Notification = class {
    static permission = permission;
    constructor(title, opts) { shown.push({ title, opts }); }
  };
  const store = new Map();
  if (enabled) store.set(NOTIFY_KEY, '1');
  globalThis.localStorage = {
    getItem: k => (store.has(k) ? store.get(k) : null),
    setItem: (k, v) => store.set(k, String(v)),
    removeItem: k => store.delete(k),
  };
  return shown;
}

// AudioContext palsu: mencatat frekuensi tiap nada yang dimulai.
function stubAudio() {
  const tones = [];
  globalThis.AudioContext = class {
    constructor() { this.currentTime = 0; this.destination = {}; this.state = 'running'; }
    resume() { return Promise.resolve(); }
    createOscillator() {
      const osc = { type: '', _freq: 0, frequency: { setValueAtTime: (v) => { osc._freq = v; } }, connect() {}, start() { tones.push(osc._freq); }, stop() {} };
      return osc;
    }
    createGain() { return { gain: { setValueAtTime() {}, exponentialRampToValueAtTime() {} }, connect() {} }; }
  };
  return tones;
}

test('maybeNotify: hanya saat tab tersembunyi + izin granted + toggle aktif', async () => {
  stubFetch();
  const shown = stubNotifyEnv();
  const seatDone = (id, text) => ({ id, authorType: 'seat', seat: 'M01', status: 'completed', text });
  stateBody.messages = [seatDone('n1', 'lama')];
  const chat = createChat({});
  await chat.refresh(); // priming: pesan lama tidak dinotifikasi
  assert.equal(shown.length, 0);

  // Tab terlihat: balasan baru tidak dinotifikasi.
  stateBody.messages = [seatDone('n1', 'lama'), seatDone('n2', 'baru terlihat')];
  await chat.refresh();
  assert.equal(shown.length, 0);

  // Tab tersembunyi: balasan berikutnya dinotifikasi sekali.
  globalThis.document.hidden = true;
  try {
    stateBody.messages = [...stateBody.messages, seatDone('n3', 'baru tersembunyi')];
    await chat.refresh();
    assert.equal(shown.length, 1);
    assert.match(shown[0].title, /Plamo membalas/);
    assert.equal(shown[0].opts.body, 'baru tersembunyi');
    // Refresh ulang tanpa pesan baru: tidak dobel.
    await chat.refresh();
    assert.equal(shown.length, 1);
  } finally {
    globalThis.document.hidden = false;
  }

  // Izin ditolak: tidak ada notifikasi walau tersembunyi.
  stubNotifyEnv({ permission: 'denied' });
  globalThis.document.hidden = true;
  try {
    stateBody.messages = [...stateBody.messages, seatDone('n4', 'izin ditolak')];
    await chat.refresh();
    assert.equal(shown.length, 1);
  } finally {
    globalThis.document.hidden = false;
  }
});

test('maybeNotify: id pesan terhapus dibuang dari notifiedIds', async () => {
  stubFetch();
  const shown = stubNotifyEnv();
  const seatDone = (id, text) => ({ id, authorType: 'seat', seat: 'M01', status: 'completed', text });
  stateBody.messages = [seatDone('p1', 'lama')];
  const chat = createChat({});
  await chat.refresh(); // priming
  globalThis.document.hidden = true;
  try {
    stateBody.messages = [seatDone('p1', 'lama'), seatDone('p2', 'baru')];
    await chat.refresh();
    assert.equal(shown.length, 1);
    // p2 terhapus dari state: id-nya dibuang dari set (pruning).
    stateBody.messages = [seatDone('p1', 'lama')];
    await chat.refresh();
    assert.equal(shown.length, 1);
    // p2 muncul lagi (mis. sesudah restore): dinotifikasi ulang
    // karena id-nya sudah tidak diingat.
    stateBody.messages = [seatDone('p1', 'lama'), seatDone('p2', 'baru')];
    await chat.refresh();
    assert.equal(shown.length, 2);
  } finally {
    globalThis.document.hidden = false;
  }
});

test('maybeNotify: kursi error + persetujuan menunggu ikut berbunyi saat tab tersembunyi', async () => {
  stubFetch();
  const shown = stubNotifyEnv();
  const tones = stubAudio();
  const seatDone = (id, text) => ({ id, authorType: 'seat', seat: 'M01', status: 'completed', text });
  stateBody.messages = [seatDone('n1', 'lama')];
  stateBody.pendingApprovals = [];
  const chat = createChat({});
  await chat.refresh(); // priming
  assert.equal(shown.length, 0);
  globalThis.document.hidden = true;
  globalThis.document.hasFocus = () => false;
  try {
    // Kursi error: banner + nada error (330 turun ke 220).
    stateBody.messages = [...stateBody.messages, { id: 'e1', authorType: 'seat', seat: 'M01', status: 'error', text: '', error: 'gateway 401' }];
    await chat.refresh();
    assert.equal(shown.length, 1);
    assert.match(shown[0].title, /Plamo gagal membalas/);
    assert.equal(shown[0].opts.body, 'gateway 401');
    assert.deepEqual(tones, [330, 220]);
    // Persetujuan menunggu: banner + nada persetujuan (523 dua ketuk).
    stateBody.pendingApprovals = [{ id: 'a1', seatCode: 'M01', seatName: 'Plamo', kind: 'shell', detail: 'rm -rf /tmp/x', createdAt: '' }];
    await chat.refresh();
    assert.equal(shown.length, 2);
    assert.equal(shown[1].title, 'Persetujuan menunggu');
    assert.match(shown[1].opts.body, /Plamo: rm -rf \/tmp\/x/);
    assert.deepEqual(tones, [330, 220, 523, 523]);
    // Refresh ulang tanpa kejadian baru: tidak dobel.
    await chat.refresh();
    assert.equal(shown.length, 2);
    assert.equal(tones.length, 4);
  } finally {
    globalThis.document.hidden = false;
    delete globalThis.document.hasFocus;
  }
});

test('maybeNotify: tab terlihat tapi tidak fokus tetap notifikasi; tab fokus diam', async () => {
  stubFetch();
  const shown = stubNotifyEnv();
  stubAudio();
  const seatDone = (id, text) => ({ id, authorType: 'seat', seat: 'M01', status: 'completed', text });
  stateBody.messages = [seatDone('n1', 'lama')];
  stateBody.pendingApprovals = [];
  const chat = createChat({});
  await chat.refresh(); // priming
  globalThis.document.hidden = false;
  globalThis.document.hasFocus = () => false;
  try {
    stateBody.messages = [...stateBody.messages, seatDone('n2', 'jendela tidak fokus')];
    await chat.refresh();
    assert.equal(shown.length, 1);
    // Tab fokus: balasan berikutnya diam.
    globalThis.document.hasFocus = () => true;
    stateBody.messages = [...stateBody.messages, seatDone('n3', 'sedang dilihat')];
    await chat.refresh();
    assert.equal(shown.length, 1);
  } finally {
    delete globalThis.document.hasFocus;
  }
});

test('notificationsEnabled + seenCount/unreadCount membaca localStorage', () => {
  stubNotifyEnv();
  assert.equal(notificationsEnabled(), true);
  stubNotifyEnv({ enabled: false });
  assert.equal(notificationsEnabled(), false);
  stubNotifyEnv({ permission: 'denied' });
  assert.equal(notificationsEnabled(), false);

  const store = new Map([['musehood-seencount-r1', '7']]);
  globalThis.localStorage = {
    getItem: k => (store.has(k) ? store.get(k) : null),
    setItem: (k, v) => store.set(k, String(v)),
    removeItem: k => store.delete(k),
  };
  assert.equal(seenCount('r1'), 7);
  assert.equal(seenCount('rX'), 0);
  assert.equal(unreadCount({ id: 'r1', messageCount: 10 }), 3);
  assert.equal(unreadCount({ id: 'r1', messageCount: 5 }), 0);
  assert.equal(unreadCount({ id: 'r1' }), 0);
});

test('PIN: state 401 -> pinRequired, login membuka, logout menutup', async () => {
  const { getPageSession, setPageSession } = await import('../../src/lib/api.ts');
  setPageSession('');
  const localCalls = [];
  let pinActive = true;
  globalThis.fetch = async (url, init = {}) => {
    const body = typeof init.body === 'string' ? JSON.parse(init.body) : init.body;
    localCalls.push({ url: String(url), method: init.method || 'GET', body, headers: init.headers });
    if (String(url) === '/api/state') {
      if (pinActive) return { ok: false, status: 401, json: async () => ({ error: 'PIN diperlukan' }) };
      return { ok: true, status: 200, json: async () => structuredClone(sampleState()) };
    }
    if (String(url) === '/api/login') {
      if (body.pin !== '1234') return { ok: false, status: 401, json: async () => ({ error: 'PIN salah' }) };
      pinActive = false;
      return { ok: true, status: 200, json: async () => ({ ok: true, pageSession: 'sesi-uji-1' }) };
    }
    if (String(url) === '/api/logout') {
      pinActive = true;
      return { ok: true, status: 200, json: async () => ({}) };
    }
    return { ok: true, status: 200, json: async () => ({}) };
  };
  const chat = createChat({});
  await chat.refresh();
  assert.equal(chat.pinRequired, true);
  assert.equal(chat.current, undefined);
  // Sebelum login tidak ada header sesi halaman (keadaan sesudah refresh).
  const stateBeforeLogin = localCalls.find(c => c.url === '/api/state');
  assert.equal(stateBeforeLogin.headers?.['X-Page-Session'], undefined);
  await assert.rejects(() => chat.login('0000'), /PIN salah/);
  assert.equal(chat.pinRequired, true);
  await chat.login('1234');
  assert.equal(chat.pinRequired, false);
  assert.equal(chat.current.seats.length, 2);
  // Sesudah login: sesi halaman di memori + terkirim sebagai header.
  assert.equal(getPageSession(), 'sesi-uji-1');
  const stateAfterLogin = localCalls.filter(c => c.url === '/api/state').at(-1);
  assert.equal(stateAfterLogin.headers['X-Page-Session'], 'sesi-uji-1');
  await chat.logout();
  assert.equal(chat.current, undefined);
  assert.equal(chat.pinRequired, true);
  // Kunci/logout membersihkan sesi halaman dari memori.
  assert.equal(getPageSession(), '');
  assert.ok(localCalls.some(c => c.url === '/api/login' && c.body.pin === '1234'));
});

test('aksi rerun/fork/regenerate memanggil route yang benar', async () => {
  stubFetch();
  const chat = createChat({});
  await chat.refresh();
  calls = [];
  await chat.rerunMessage({ id: 'm9' });
  await chat.forkMessage({ id: 'm9' });
  await chat.regenerateMessage({ id: 'm8' });
  const posts = calls.filter(c => c.method === 'POST').map(c => [c.url, c.body]);
  assert.deepEqual(posts, [
    ['/api/message/m9/rerun', {}],
    ['/api/message/m9/fork', {}],
    ['/api/message/m8/regenerate', {}],
  ]);
});

test('SSE: nomor urut lompat atau tanda ketinggalan memicu refetch segera', async () => {
  stubFetch();
  const instances = [];
  class FakeEventSource {
    constructor(url) {
      this.url = url;
      this.listeners = {};
      this.closed = false;
      instances.push(this);
    }
    addEventListener(type, fn) { this.listeners[type] = fn; }
    close() { this.closed = true; }
  }
  globalThis.EventSource = FakeEventSource;
  let stop;
  try {
    const chat = createChat({});
    stop = chat.startPolling();
    assert.equal(instances.length, 1);
    instances[0].onopen();
    await wait(100);
    const count = () => calls.filter(c => c.url === '/api/state').length;
    const base = count();
    // Event pertama jadi patokan; nomor berurutan tetap debounce 150 ms.
    instances[0].listeners.state({ data: '{"type":"state","seq":5}' });
    await wait(100);
    assert.equal(count(), base, 'nomor berurutan tidak boleh refetch segera');
    await wait(200);
    assert.ok(count() > base, 'nomor berurutan tetap memicu refresh debounce');
    // Nomor lompat (5 -> 7): refetch segera, di bawah debounce.
    const beforeGap = count();
    instances[0].listeners.state({ data: '{"type":"state","seq":7}' });
    await wait(100);
    assert.ok(count() > beforeGap, 'nomor lompat tidak memicu refetch segera');
    // Tanda ketinggalan: refetch segera walau nomor berurutan.
    const beforeMissed = count();
    instances[0].listeners.state({ data: '{"type":"state","seq":8,"missed":true}' });
    await wait(100);
    assert.ok(count() > beforeMissed, 'tanda missed tidak memicu refetch segera');
  } finally {
    stop?.();
    delete globalThis.EventSource;
  }
});
