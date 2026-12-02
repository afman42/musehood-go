// Unit test startViewportSync (viewport.ts): sumber di-strip tipenya
// lalu dijalankan di Node dengan window/document/visualViewport yang
// di-stub.
import assert from 'node:assert/strict';
import { mkdirSync, readFileSync, writeFileSync } from 'node:fs';
import { stripTypeScriptTypes } from 'node:module';
import { dirname, join } from 'node:path';
import test from 'node:test';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const libDir = join(here, '..', '..', 'src', 'lib');
const tmpDir = join(here, '.tmp');
mkdirSync(tmpDir, { recursive: true });
const source = readFileSync(join(libDir, 'viewport.ts'), 'utf8');
const compiled = stripTypeScriptTypes(source)
  .replace(/from\s+['"]\.\/scroll['"]/g, "from '../../../src/lib/scroll.ts'");
writeFileSync(join(tmpDir, 'viewport.mjs'), compiled);
const { startViewportSync } = await import('./.tmp/viewport.mjs');

function fakeViewport(height) {
  const listeners = new Map();
  return {
    height,
    listeners,
    addEventListener: (type, fn) => listeners.set(type, fn),
    removeEventListener: (type, fn) => { if (listeners.get(type) === fn) listeners.delete(type); },
    fire: (type) => listeners.get(type)?.(),
  };
}

function setup({ height = 800, withViewport = true } = {}) {
  const vv = withViewport ? fakeViewport(height) : undefined;
  const classes = new Map();
  const props = new Map();
  const scrollToCalls = [];
  const rafCallbacks = [];
  globalThis.window = {
    visualViewport: vv,
    scrollY: 0,
    scrollTo: (x, y) => scrollToCalls.push([x, y]),
  };
  globalThis.document = {
    documentElement: {
      classList: { toggle: (name, on) => classes.set(name, on) },
      style: { setProperty: (name, value) => props.set(name, value) },
    },
  };
  globalThis.requestAnimationFrame = (cb) => { rafCallbacks.push(cb); return rafCallbacks.length; };
  return { vv, classes, props, scrollToCalls, rafCallbacks };
}

test('startViewportSync: tanpa visualViewport mengembalikan undefined', () => {
  setup({ withViewport: false });
  assert.equal(startViewportSync(() => undefined), undefined);
});

test('startViewportSync: memasang --app-height dan listener resize/scroll', () => {
  const { vv, props } = setup({ height: 812 });
  const stop = startViewportSync(() => undefined);
  assert.equal(props.get('--app-height'), '812px');
  assert.equal(vv.listeners.has('resize'), true);
  assert.equal(vv.listeners.has('scroll'), true);
  stop();
  assert.equal(vv.listeners.size, 0);
});

test('startViewportSync: kb-open menyala saat viewport jauh lebih pendek dari maksimum', () => {
  const { vv, classes } = setup({ height: 800 });
  startViewportSync(() => undefined);
  assert.equal(classes.get('kb-open'), false);
  vv.height = 500; // keyboard terbuka: 300 px lebih pendek
  vv.fire('resize');
  assert.equal(classes.get('kb-open'), true);
  vv.height = 790; // keyboard tertutup lagi
  vv.fire('resize');
  assert.equal(classes.get('kb-open'), false);
});

test('startViewportSync: daftar yang sedang di bawah tetap menempel di bawah saat resize', () => {
  const { vv, rafCallbacks } = setup({ height: 800 });
  const container = { scrollHeight: 2000, scrollTop: 1900, clientHeight: 100 };
  startViewportSync(() => container);
  rafCallbacks.length = 0; // sinkronisasi awal juga menjadwalkan satu frame
  vv.height = 500;
  vv.fire('resize');
  assert.equal(rafCallbacks.length, 1);
  container.scrollHeight = 2100;
  rafCallbacks[0]();
  assert.equal(container.scrollTop, 2100);
});

test('startViewportSync: scroll jendela dipaksa kembali ke 0', () => {
  const { vv, scrollToCalls } = setup({ height: 800 });
  startViewportSync(() => undefined);
  globalThis.window.scrollY = 120;
  vv.fire('scroll');
  assert.deepEqual(scrollToCalls, [[0, 0]]);
});
