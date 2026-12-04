// Component tests ronde 3 Des 2026: celah nyata dari inventaris —
// CodeBlock (render polos SSR + escape), MentionDialog (daftar kursi
// + label aksesibel), MessageBubble lampiran gambar/non-gambar dan
// pemilih reaksi sebagai tombol asli (bisa difokus keyboard).
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { renderComponent } from './compile.mjs';

const noop = () => {};
const seat = { code: 'M01', name: 'Plamo', role: 'Pelaksana', provider: 'gateway', present: true, avatar: '/avatars/m01.svg' };
const baseMessage = {
  id: 'm1', createdAt: '2026-11-26T10:00:00.000Z', authorType: 'seat', seat: 'M01',
  text: 'Halo dunia', status: 'completed',
};
const bubbleProps = {
  seat, seats: [seat, { ...seat, code: 'M02', name: 'GLM', role: 'Peninjau' }],
  own: false, name: 'Plamo', avatar: '/avatars/m01.svg',
  quoted: undefined, quotedAuthorName: '', editing: false, reactOpen: false,
  emojis: ['👍', '👎'], query: '',
  onReply: noop, onToggleReactPicker: noop, onReact: noop, onPin: noop,
  onEditStart: noop, onEditSave: noop, onEditCancel: noop, onDelete: noop,
  onJumpQuote: noop, onImageLoad: noop, onMentionClick: noop, onRegenerate: noop,
  onRerun: noop, onFork: noop, onExport: noop, onBranch: noop, onTags: noop, onRate: noop, onPickAB: noop,
};

test('CodeBlock: kode polos di SSR dan HTML di-escape', async () => {
  const html = await renderComponent('CodeBlock', { code: 'const x = "<b>halo</b>";', lang: 'js' });
  assert.match(html, /<pre class="md-code">/);
  assert.ok(!html.includes('<b>halo</b>'), 'HTML dalam kode tidak boleh lolos');
  assert.match(html, /&lt;b>halo&lt;\/b>/);
});

test('CodeBlock: kode kosong tetap merender pre kosong', async () => {
  const raw = await renderComponent('CodeBlock', { code: '', lang: '' });
  const html = raw.replace(/<!--[^>]*-->/g, '');
  assert.match(html, /<pre class="md-code"><code><\/code><\/pre>/);
});

test('MentionDialog: daftar kursi dengan kode, peran, dan label tutup', async () => {
  const html = await renderComponent('MentionDialog', {
    seats: [seat, { ...seat, code: 'M02', name: 'GLM', role: 'Peninjau' }],
    notice: undefined, onPick: noop,
  });
  assert.match(html, /aria-labelledby="mentionTitle"/);
  assert.match(html, /aria-label="Tutup daftar kursi"/);
  assert.match(html, /data-seat="M01"/);
  assert.match(html, /data-seat="M02"/);
  assert.match(html, /Plamo/);
  assert.match(html, /Peninjau/);
  assert.match(html, /Hanya kursi yang disebut akan membalas/);
});

test('MessageBubble: lampiran gambar lazy dengan alt nama berkas', async () => {
  const html = await renderComponent('MessageBubble', {
    ...bubbleProps,
    message: { ...baseMessage, attachment: { url: '/uploads/foto.png', name: 'foto.png', size: 2048, mime: 'image/png' } },
  });
  assert.match(html, /<img class="chat-image" src="\/uploads\/foto\.png" alt="foto\.png" loading="lazy"/);
});

test('MessageBubble: lampiran non-gambar jadi tautan unduh berukuran', async () => {
  const html = await renderComponent('MessageBubble', {
    ...bubbleProps,
    message: { ...baseMessage, attachment: { url: '/uploads/laporan.pdf', name: 'laporan.pdf', size: 1536, mime: 'application/pdf' } },
  });
  assert.match(html, /class="attachment-link"/);
  assert.match(html, /download="laporan\.pdf"/);
  assert.match(html, /1\.5 KB/);
  assert.ok(!html.includes('class="chat-image"'), 'PDF tidak boleh dirender sebagai gambar');
});

test('MessageBubble: pemilih reaksi memakai tombol asli role menuitem', async () => {
  const html = await renderComponent('MessageBubble', {
    ...bubbleProps, reactOpen: true,
    message: baseMessage,
  });
  assert.match(html, /class="emoji-picker" role="menu"/);
  assert.match(html, /<button type="button" role="menuitem">👍<\/button>/);
  assert.match(html, /<button type="button" role="menuitem">👎<\/button>/);
});
