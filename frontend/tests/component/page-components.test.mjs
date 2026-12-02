// Component tests untuk komponen halaman hasil refactor +page.svelte
// (LoginScreen, GroupHeader, BranchBar, LoadingOverlay, MessageList):
// render SSR dan periksa markup hasil.
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { renderComponent } from './compile.mjs';

const noop = () => {};
const seat = { code: 'M01', name: 'Plamo', role: 'Pelaksana', provider: 'gateway', present: true, avatar: '/avatars/m01.svg' };

test('LoginScreen: form PIN tampil tanpa kolom TOTP', async () => {
  const html = await renderComponent('LoginScreen', { onLogin: async () => {}, notify: noop });
  assert.match(html, /Masukkan PIN/);
  assert.match(html, /type="password"/);
  assert.match(html, /Masuk/);
  assert.ok(!html.includes('Kode TOTP'), 'kolom TOTP hanya tampil sesudah PIN benar');
});

test('GroupHeader: nama, subjudul, dan tombol kunci hanya bila PIN diatur', async () => {
  const base = {
    avatar: '/avatars/group.svg', avatarAlt: 'Foto grup', name: 'Grup Uji',
    subtitle: 'Pemilik Arman - Admin Plamo - Hadir 2/8', settingsBusy: false,
    onSearch: noop, onToggleTheme: noop, onOpenSettings: noop, onLock: noop,
  };
  const withPin = await renderComponent('GroupHeader', { ...base, hasPin: true });
  assert.match(withPin, /Grup Uji/);
  assert.match(withPin, /Pemilik Arman/);
  assert.match(withPin, /id="lockApp"/);
  const noPin = await renderComponent('GroupHeader', { ...base, hasPin: false });
  assert.ok(!noPin.includes('id="lockApp"'), 'tombol kunci tidak tampil tanpa PIN');
});

test('GroupHeader: aria-busy mengikuti settingsBusy', async () => {
  const html = await renderComponent('GroupHeader', {
    avatar: '', avatarAlt: '', name: 'G', subtitle: 'S', hasPin: false, settingsBusy: true,
    onSearch: noop, onToggleTheme: noop, onOpenSettings: noop, onLock: noop,
  });
  assert.match(html, /aria-busy="true"/);
});

test('BranchBar: chip branch dengan label utama dan keadaan aktif', async () => {
  const html = await renderComponent('BranchBar', {
    branches: [{ id: 'main', messageCount: 5 }, { id: 'b2', messageCount: 2 }],
    activeBranch: 'b2',
    onSwitch: noop,
  });
  assert.match(html, /Utama/);
  assert.match(html, /Branch 2/);
  assert.match(html, /room-chip active/);
});

test('LoadingOverlay: kosong tanpa nama, tampil dengan nama', async () => {
  const empty = await renderComponent('LoadingOverlay', { name: null });
  assert.ok(!empty.includes('dialog-loading'), 'overlay tidak tampil tanpa nama');
  const shown = await renderComponent('LoadingOverlay', { name: 'Pengaturan' });
  assert.match(shown, /Memuat Pengaturan/);
  assert.match(shown, /role="status"/);
});

const listProps = {
  roomSeats: [seat], editingId: '', reactFor: '', emojis: ['👍'], query: '', localMessages: [],
  onSuggest: noop, onReply: noop, onToggleReactPicker: noop, onReact: noop, onPin: noop,
  onEditStart: noop, onEditSave: noop, onEditCancel: noop, onDelete: noop, onJumpQuote: noop,
  onImageLoad: noop, onMentionClick: noop, onRegenerate: noop, onRerun: noop, onFork: noop,
  onBranch: noop, onTags: noop, onExport: noop, onRate: noop, onPickAB: noop,
};
const fakeState = (messages) => ({
  owner: { name: 'Arman', avatar: '/avatars/owner.svg' },
  group: { name: 'Grup', avatar: '/avatars/group.svg' },
  seats: [seat],
  messages,
});

test('MessageList: tanpa state menampilkan keadaan memuat', async () => {
  const html = await renderComponent('MessageList', { ...listProps, current: undefined });
  assert.match(html, /Memuat percakapan/);
});

test('MessageList: ruang kosong menampilkan sambutan dan saran', async () => {
  const html = await renderComponent('MessageList', { ...listProps, current: fakeState([]) });
  assert.match(html, /SELAMAT DATANG DI GRUP/);
  assert.match(html, /Mulai sebuah tugas/);
  assert.match(html, /Sapa Plamo/);
});

test('MessageList: pesan tampil dengan pemisah tanggal dan pesan lokal', async () => {
  const message = {
    id: 'm1', createdAt: '2026-11-26T10:00:00.000Z', authorType: 'seat', seat: 'M01',
    text: 'Halo dari daftar', status: 'completed',
  };
  const html = await renderComponent('MessageList', {
    ...listProps,
    current: fakeState([message]),
    localMessages: [{ id: 'local-1', text: 'Bantuan lokal uji' }],
  });
  assert.match(html, /Halo dari daftar/);
  assert.match(html, /date-divider/);
  assert.match(html, /Bantuan lokal uji/);
  assert.match(html, /local-message/);
});
