// Unit tests untuk pemetaan shortcut keyboard (fitur 33).
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { shortcutAction, roomForShortcut, escapeTarget } from '../../src/lib/shortcuts.ts';

test('shortcutAction: kombinasi Ctrl/Cmd', () => {
  assert.equal(shortcutAction({ key: 'k', ctrlKey: true }, false), 'search');
  assert.equal(shortcutAction({ key: 'K', metaKey: true }, true), 'search');
  assert.equal(shortcutAction({ key: 'Enter', ctrlKey: true }, true), 'send');
  assert.equal(shortcutAction({ key: '/', metaKey: true }, false), 'focusComposer');
  assert.equal(shortcutAction({ key: 'k' }, false), null);
  assert.equal(shortcutAction({ key: 'Enter' }, true), null);
});

test('shortcutAction: Escape dan Alt+angka', () => {
  assert.equal(shortcutAction({ key: 'Escape' }, false), 'closeDialog');
  assert.equal(shortcutAction({ key: 'Escape' }, true), 'closeDialog');
  assert.equal(shortcutAction({ key: '1', altKey: true }, false), 'room1');
  assert.equal(shortcutAction({ key: '9', altKey: true }, false), 'room9');
  assert.equal(shortcutAction({ key: '0', altKey: true }, false), null);
  assert.equal(shortcutAction({ key: '2', altKey: true, ctrlKey: true }, false), null);
});

test('shortcutAction: bantuan "?" hanya di luar input', () => {
  assert.equal(shortcutAction({ key: '?' }, false), 'help');
  assert.equal(shortcutAction({ key: '?' }, true), null);
  assert.equal(shortcutAction({ key: '?', ctrlKey: true }, false), null);
  assert.equal(shortcutAction({ key: 'a' }, false), null);
});

test('shortcutAction: semua binding lengkap + modifier campuran', () => {
  // Ctrl+K / Cmd+K bekerja juga saat fokus di input (pencarian global).
  assert.equal(shortcutAction({ key: 'k', ctrlKey: true }, true), 'search');
  assert.equal(shortcutAction({ key: 'K', ctrlKey: true, shiftKey: true }, false), 'search');
  // Ctrl+Enter = kirim; Enter polos dan Shift+Enter bukan.
  assert.equal(shortcutAction({ key: 'Enter', metaKey: true }, true), 'send');
  assert.equal(shortcutAction({ key: 'Enter', shiftKey: true }, true), null);
  // Ctrl+/ fokus composer.
  assert.equal(shortcutAction({ key: '/', ctrlKey: true }, true), 'focusComposer');
  assert.equal(shortcutAction({ key: '/' }, false), null);
  // Alt+1..9 batas ruang; Alt+0 dan Alt+huruf bukan.
  for (let n = 1; n <= 9; n++) {
    assert.equal(shortcutAction({ key: String(n), altKey: true }, true), `room${n}`);
  }
  assert.equal(shortcutAction({ key: 'a', altKey: true }, false), null);
  assert.equal(shortcutAction({ key: '3', altKey: true, metaKey: true }, false), null);
  // "?" dengan Alt bukan bantuan; Esc selalu menutup dialog.
  assert.equal(shortcutAction({ key: '?', altKey: true }, false), null);
  assert.equal(shortcutAction({ key: 'Escape', ctrlKey: true }, true), 'closeDialog');
  // Huruf polos dan kombinasi tak dikenal tidak beraksi.
  assert.equal(shortcutAction({ key: 's', ctrlKey: true }, false), null);
  assert.equal(shortcutAction({ key: 'Tab' }, false), null);
});

test('roomForShortcut: ruang terpin didahulukan, terarsip dilewati', () => {
  const rooms = [
    { id: 'a', pinned: false },
    { id: 'b', pinned: true },
    { id: 'c', archived: true, pinned: true },
    { id: 'd' },
  ];
  assert.equal(roomForShortcut(rooms, 'room1').id, 'b');
  assert.equal(roomForShortcut(rooms, 'room2').id, 'a');
  assert.equal(roomForShortcut(rooms, 'room3').id, 'd');
  assert.equal(roomForShortcut(rooms, 'room4'), undefined);
});

test('escapeTarget: pemilih emoji didahulukan, lalu pencarian, lalu dialog', () => {
  assert.equal(escapeTarget({ pickerOpen: true, searchOpen: true, dialogOpen: true }), 'picker');
  assert.equal(escapeTarget({ pickerOpen: false, searchOpen: true, dialogOpen: true }), 'search');
  assert.equal(escapeTarget({ pickerOpen: false, searchOpen: false, dialogOpen: true }), 'dialog');
  assert.equal(escapeTarget({ pickerOpen: true, searchOpen: false, dialogOpen: false }), 'picker');
  assert.equal(escapeTarget({ pickerOpen: false, searchOpen: false, dialogOpen: false }), null);
});

test('roomForShortcut: urutan asli tidak diubah; aksi bukan ruang → undefined', () => {
  const rooms = [{ id: 'x' }, { id: 'y', pinned: true }];
  roomForShortcut(rooms, 'room1');
  assert.deepEqual(rooms.map((r) => r.id), ['x', 'y']);
  assert.equal(roomForShortcut(rooms, 'search'), undefined);
  assert.equal(roomForShortcut([], 'room1'), undefined);
});
