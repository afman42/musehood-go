// Unit test desktopNotify.ts: saklar/izin, tab terlihat, nada per jenis,
// banner + bunyi, dan diam saat tab fokus. Modul dikompilasi dari TS
// (strip tipe) lalu dijalankan di Node dengan Notification, document,
// localStorage, dan AudioContext yang di-stub.
import assert from 'node:assert/strict';
import { mkdirSync, readFileSync, writeFileSync } from 'node:fs';
import { stripTypeScriptTypes } from 'node:module';
import { dirname, join } from 'node:path';
import test from 'node:test';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const tmpDir = join(here, '.tmp');
mkdirSync(tmpDir, { recursive: true });
const source = readFileSync(join(here, '..', '..', 'src', 'lib', 'desktopNotify.ts'), 'utf8');
writeFileSync(join(tmpDir, 'desktopNotify.mjs'), stripTypeScriptTypes(source));
const { NOTIFY_KEY, notificationsEnabled, tabInView, playAlertTone, showDesktopAlert } = await import('./.tmp/desktopNotify.mjs');

function stubEnv({ permission = 'granted', enabled = true, hidden = false, focused = true, notifyThrows = false } = {}) {
  const shown = [];
  globalThis.Notification = class {
    static permission = permission;
    constructor(title, opts) {
      if (notifyThrows) throw new Error('tidak bisa tampil');
      shown.push({ title, body: opts?.body, tag: opts?.tag });
    }
  };
  const store = new Map();
  if (enabled) store.set(NOTIFY_KEY, '1');
  globalThis.localStorage = {
    getItem: k => (store.has(k) ? store.get(k) : null),
    setItem: (k, v) => store.set(k, String(v)),
    removeItem: k => store.delete(k),
  };
  globalThis.document = { hidden, hasFocus: () => focused };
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
  return { shown, tones };
}

test('notificationsEnabled: hanya saklar nyala + izin granted', () => {
  stubEnv();
  assert.equal(notificationsEnabled(), true);
  stubEnv({ enabled: false });
  assert.equal(notificationsEnabled(), false);
  stubEnv({ permission: 'denied' });
  assert.equal(notificationsEnabled(), false);
  stubEnv({ permission: 'default' });
  assert.equal(notificationsEnabled(), false);
  stubEnv();
  delete globalThis.Notification;
  assert.equal(notificationsEnabled(), false);
});

test('tabInView: tersembunyi = tidak dilihat; terlihat + fokus = dilihat', () => {
  stubEnv({ hidden: true, focused: false });
  assert.equal(tabInView(), false);
  stubEnv({ hidden: false, focused: true });
  assert.equal(tabInView(), true);
  stubEnv({ hidden: false, focused: false });
  assert.equal(tabInView(), false);
  // Tanpa hasFocus (lingkungan lama): tab terlihat dianggap dilihat.
  stubEnv({ hidden: false, focused: true });
  delete globalThis.document.hasFocus;
  assert.equal(tabInView(), true);
});

test('playAlertTone: nada beda tiap jenis', () => {
  const { tones } = stubEnv();
  playAlertTone('done');
  assert.deepEqual(tones, [660, 880]);
  playAlertTone('error');
  assert.deepEqual(tones, [660, 880, 330, 220]);
  playAlertTone('approval');
  assert.deepEqual(tones, [660, 880, 330, 220, 523, 523]);
  // Tanpa AudioContext: diam tanpa lempar.
  delete globalThis.AudioContext;
  assert.doesNotThrow(() => playAlertTone('done'));
  assert.equal(tones.length, 6);
});

test('showDesktopAlert: banner + bunyi hanya bila tab tidak dilihat dan saklar nyala', () => {
  const env = stubEnv({ hidden: true, focused: false });
  assert.equal(showDesktopAlert('done', 'Plamo membalas', 'halo', 'm1'), true);
  assert.equal(env.shown.length, 1);
  assert.equal(env.shown[0].title, 'Plamo membalas');
  assert.equal(env.shown[0].tag, 'm1');
  assert.deepEqual(env.tones, [660, 880]);

  // Tab fokus: diam.
  const focused = stubEnv({ hidden: false, focused: true });
  assert.equal(showDesktopAlert('done', 'Plamo membalas', 'halo', 'm2'), false);
  assert.equal(focused.shown.length, 0);
  assert.equal(focused.tones.length, 0);

  // Saklar mati: diam walau tab tersembunyi.
  const off = stubEnv({ hidden: true, focused: false, enabled: false });
  assert.equal(showDesktopAlert('error', 'Plamo gagal membalas', '401', 'm3'), false);
  assert.equal(off.shown.length, 0);
  assert.equal(off.tones.length, 0);

  // Banner gagal dibuat (izin dicabut sesudah saklar nyala): bunyi tetap jalan.
  const throws = stubEnv({ hidden: true, focused: false, notifyThrows: true });
  assert.equal(showDesktopAlert('approval', 'Persetujuan menunggu', 'rm', 'a1'), true);
  assert.equal(throws.shown.length, 0);
  assert.deepEqual(throws.tones, [523, 523]);
});
