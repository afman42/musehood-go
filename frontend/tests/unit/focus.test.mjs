// Unit tests untuk keepMessageFocus (lib/focus.ts): ketukan area
// non-interaktif tidak mencuri fokus dari textarea pesan, elemen
// interaktif tidak disentuh. File di-strip tipenya lalu dijalankan
// di Node dengan document yang di-stub (pola viewport.test.mjs).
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
const source = readFileSync(join(libDir, 'focus.ts'), 'utf8');
writeFileSync(join(tmpDir, 'focus.mjs'), stripTypeScriptTypes(source));
const { keepMessageFocus } = await import('./.tmp/focus.mjs');

function fakeEvent({ closestMatch = null } = {}) {
  let prevented = false;
  return {
    target: { closest: (selector) => (closestMatch && selector.includes(closestMatch) ? {} : null) },
    preventDefault: () => { prevented = true; },
    get prevented() { return prevented; },
  };
}

function setActive(id) {
  globalThis.document = { activeElement: id ? { id } : null };
}

test('keepMessageFocus: area non-interaktif + input fokus → preventDefault', () => {
  setActive('messageInput');
  const event = fakeEvent();
  keepMessageFocus(event);
  assert.equal(event.prevented, true);
});

test('keepMessageFocus: elemen interaktif tidak disentuh', () => {
  setActive('messageInput');
  for (const match of ['button', 'a', 'input', 'select', 'textarea', 'label']) {
    const event = fakeEvent({ closestMatch: match });
    keepMessageFocus(event);
    assert.equal(event.prevented, false, match);
  }
});

test('keepMessageFocus: fokus bukan di input pesan → tidak mencegah', () => {
  setActive('lainnya');
  const event = fakeEvent();
  keepMessageFocus(event);
  assert.equal(event.prevented, false);
  setActive(null);
  const event2 = fakeEvent();
  keepMessageFocus(event2);
  assert.equal(event2.prevented, false);
});

test('keepMessageFocus: target null aman', () => {
  setActive('messageInput');
  let prevented = false;
  keepMessageFocus({ target: null, preventDefault: () => { prevented = true; } });
  assert.equal(prevented, false);
});
