// Component tests: render SSR komponen Svelte dan periksa markup hasil
// (teks, atribut aksesibilitas, chip tool, badge, status).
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
  emojis: ['👍'], query: '',
  onReply: noop, onToggleReactPicker: noop, onReact: noop, onPin: noop,
  onEditStart: noop, onEditSave: noop, onEditCancel: noop, onDelete: noop,
  onJumpQuote: noop, onImageLoad: noop, onMentionClick: noop, onRegenerate: noop,
};

test('MessageBubble: teks, nama penulis, dan waktu tampil', async () => {
  const html = await renderComponent('MessageBubble', { ...bubbleProps, message: baseMessage });
  assert.match(html, /Halo dunia/);
  assert.match(html, /Plamo/);
  assert.match(html, /author-name/);
});

test('MessageBubble: chip tool dan badge jawaban terbaik', async () => {
  const html = await renderComponent('MessageBubble', {
    ...bubbleProps,
    message: { ...baseMessage, toolsUsed: ['cuaca', 'run_code'], bestAnswer: true, votes: 2 },
  });
  assert.match(html, /tool-chip/);
  assert.match(html, /cuaca/);
  assert.match(html, /run_code/);
  assert.match(html, /best/i);
});

test('MessageBubble: chip sumber dokumen tampil beserta labelnya', async () => {
  const html = await renderComponent('MessageBubble', {
    ...bubbleProps,
    message: {
      ...baseMessage, roomId: 'r1',
      text: 'Momo tidur di keyboard. [kucing.txt#1]',
      sources: [
        { docId: 'd1', docName: 'kucing.txt', chunk: 1, score: 5, kind: 'sitasi' },
        { docId: 'd2', docName: 'anjing.txt', chunk: 2, score: 3, kind: 'kutipan' },
      ],
    },
  });
  assert.match(html, /message-sources/);
  assert.match(html, /Sumber:/);
  assert.match(html, /kucing\.txt #1/);
  assert.match(html, /anjing\.txt #2/);
  assert.match(html, /Disitasi kursi dari kucing\.txt #1/);
  assert.match(html, /Dikutip kata per kata dari anjing\.txt #2/);
});

test('MessageBubble: tanpa sumber, tidak ada baris sumber', async () => {
  const html = await renderComponent('MessageBubble', { ...bubbleProps, message: baseMessage });
  assert.ok(!html.includes('message-sources'), 'baris sumber tidak boleh tampil tanpa sources');
});

test('MessageBubble: status mengetik menampilkan indikator', async () => {
  const html = await renderComponent('MessageBubble', {
    ...bubbleProps,
    message: { ...baseMessage, text: '', status: 'typing', statusText: 'Plamo sedang mengetik...' },
  });
  assert.match(html, /typing-dots|sedang mengetik/);
});

test('MessageBubble: teks pemilik tidak di-render sebagai HTML mentah', async () => {
  const html = await renderComponent('MessageBubble', {
    ...bubbleProps, own: true, name: 'Arman',
    message: { ...baseMessage, authorType: 'owner', seat: undefined, text: '<img src=x onerror=alert(1)>' },
  });
  assert.ok(!html.includes('<img src=x'), 'tag img mentah tidak boleh lolos');
  assert.match(html, /&lt;img/);
});

test('MessageBubble: mention kursi dikenal jadi tombol mention-link', async () => {
  const html = await renderComponent('MessageBubble', {
    ...bubbleProps,
    message: { ...baseMessage, text: 'Halo @Plamo dan @M02, cc @Siapa' },
  });
  assert.match(html, /class="mention-link"[^>]*>@Plamo</);
  assert.match(html, /class="mention-link"[^>]*>@M02</);
  assert.ok(!html.includes('>@Siapa</button>'), 'mention tak dikenal tidak jadi tombol');
  assert.match(html, /@Siapa/);
});

test('MessageBubble: teks Markdown dirender (bold, daftar, kutipan, kode)', async () => {
  const raw = await renderComponent('MessageBubble', {
    ...bubbleProps,
    message: { ...baseMessage, text: 'Halo **@Plamo**, ini *penting*:\n\n- satu\n- dua\n\n> kutipan\n\n`kode` dan <b>mentah</b>' },
  });
  const html = raw.replace(/<!--[^>]*-->/g, '');
  assert.match(html, /<strong><button class="mention-link"[^>]*>@Plamo<\/button><\/strong>/);
  assert.match(html, /<em>penting<\/em>/);
  assert.match(html, /<ul class="md-list"><li>satu<\/li><li>dua<\/li><\/ul>/);
  assert.match(html, /<blockquote class="md-quote">/);
  assert.match(html, /<code class="md-inline-code">kode<\/code>/);
  assert.ok(!html.includes('<b>mentah</b>'), 'HTML mentah tidak boleh lolos');
  assert.match(html, /&lt;b>mentah&lt;\/b>/);
});

test('MessageBubble: tabel Markdown ter-render sebagai table', async () => {
  const raw = await renderComponent('MessageBubble', {
    ...bubbleProps,
    message: { ...baseMessage, text: '| File | Status |\n|------|--------|\n| `a.js` | **200** |\n| b.js | 404 |' },
  });
  const html = raw.replace(/<!--[^>]*-->/g, '');
  assert.match(html, /<table class="md-table">/);
  assert.match(html, /<th scope="col">File<\/th>/);
  assert.match(html, /<td><code class="md-inline-code">a\.js<\/code><\/td>/);
  assert.match(html, /<td><strong>200<\/strong><\/td>/);
  assert.ok(!html.includes('| File |'), 'sintaks tabel mentah tidak boleh tampil');
});

test('MessageBubble: daftar bersarang, checkbox, dan nomor awal ol', async () => {
  const raw = await renderComponent('MessageBubble', {
    ...bubbleProps,
    message: { ...baseMessage, text: '3. **Induk**\n   - anak satu\n   - anak dua\n4. Berikutnya\n\n- [x] selesai\n- [ ] belum' },
  });
  const html = raw.replace(/<!--[^>]*-->/g, '');
  assert.match(html, /<ol class="md-list" start="3">/);
  assert.match(html, /<li><strong>Induk<\/strong><ul class="md-list"><li>anak satu<\/li><li>anak dua<\/li><\/ul><\/li>/);
  assert.match(html, /<input class="md-check" type="checkbox" disabled="" checked=""/);
  assert.match(html, /<input class="md-check" type="checkbox" disabled="" aria-label="Belum selesai"/);
});

test('MessageBubble: gambar, autolink, heading setext, hr', async () => {
  const raw = await renderComponent('MessageBubble', {
    ...bubbleProps,
    message: { ...baseMessage, text: 'Judul Setext\n============\n\n![logo](https://example.com/logo.png)\n\nLihat https://example.com/docs dan [situs](https://example.com "Judul")\n\n- - -' },
  });
  const html = raw.replace(/<!--[^>]*-->/g, '');
  assert.match(html, /<h1 class="md-h md-h1">Judul Setext<\/h1>/);
  assert.match(html, /<img class="md-img" src="https:\/\/example\.com\/logo\.png" alt="logo"/);
  assert.match(html, /<a href="https:\/\/example\.com\/docs"[^>]*>https:\/\/example\.com\/docs<\/a>/);
  assert.match(html, /<a href="https:\/\/example\.com" title="Judul"[^>]*>situs<\/a>/);
  assert.match(html, /<hr class="md-hr"\/?>/);
});

test('MessageBubble: heading ATX level 1-6 jadi elemen h1-h6 semantik', async () => {
  const raw = await renderComponent('MessageBubble', {
    ...bubbleProps,
    message: { ...baseMessage, text: '# Satu\n\n## Dua\n\n### Tiga\n\n#### Empat\n\n##### Lima\n\n###### Enam' },
  });
  const html = raw.replace(/<!--[^>]*-->/g, '');
  assert.match(html, /<h1 class="md-h md-h1">Satu<\/h1>/);
  assert.match(html, /<h2 class="md-h md-h2">Dua<\/h2>/);
  assert.match(html, /<h3 class="md-h md-h3">Tiga<\/h3>/);
  assert.match(html, /<h4 class="md-h md-h4">Empat<\/h4>/);
  assert.match(html, /<h5 class="md-h md-h5">Lima<\/h5>/);
  assert.match(html, /<h6 class="md-h md-h6">Enam<\/h6>/);
  assert.doesNotMatch(html, /<p class="md-h/);
});

test('MessageBubble: blok kode ter-render sebagai pre (polos di SSR)', async () => {
  const raw = await renderComponent('MessageBubble', {
    ...bubbleProps,
    message: { ...baseMessage, text: 'Contoh:\n\n```js\nconst x = 1;\n```' },
  });
  const html = raw.replace(/<!--[^>]*-->/g, '');
  assert.match(html, /<pre class="md-code"><code>const x = 1;<\/code><\/pre>/);
});

test('MessageBubble: kartu hasil tool ter-render', async () => {
  const raw = await renderComponent('MessageBubble', {
    ...bubbleProps,
    message: {
      ...baseMessage,
      text: 'Hasil pencarian di atas.',
      toolCalls: [{ name: 'web_search', arg: 'berita hari ini', result: '3 hasil ditemukan', ok: true }],
    },
  });
  const html = raw.replace(/<!--[^>]*-->/g, '');
  assert.match(html, /<details class="tool-card">/);
  assert.match(html, /web_search/);
  assert.match(html, /3 hasil ditemukan/);
});

test('SeatInfoDialog: dialog info kursi ter-render', async () => {
  const html = await renderComponent('SeatInfoDialog', { onMention: noop });
  assert.match(html, /<dialog/);
  assert.match(html, /seatInfoDialog/);
});

test('SeatStrip: kartu kursi dengan nama dan peran', async () => {
  const html = await renderComponent('SeatStrip', {
    seats: [seat, { ...seat, code: 'M02', name: 'GLM', role: 'Peninjau' }],
    onMention: noop,
  });
  assert.match(html, /Plamo/);
  assert.match(html, /GLM/);
  assert.match(html, /Pelaksana/);
  assert.match(html, /seat-card/);
});

test('ApprovalBanner: judul per kind dan tombol Setujui/Tolak', async () => {
  const approvals = [
    { id: 'a1', seatCode: 'M01', seatName: 'Plamo', kind: 'code', language: 'python', detail: 'print(1)', createdAt: '' },
    { id: 'a2', seatCode: 'M01', seatName: 'Plamo', kind: 'shell', detail: 'ls -la', createdAt: '' },
    { id: 'a3', seatCode: 'M01', seatName: 'Plamo', kind: 'delete', detail: 'file.txt', createdAt: '' },
  ];
  const html = await renderComponent('ApprovalBanner', { approvals, onDecide: noop });
  assert.match(html, /Setujui/);
  assert.match(html, /Tolak/);
  assert.match(html, /print\(1\)/);
  assert.match(html, /ls -la/);
  assert.match(html, /file\.txt/);
});

test('ApprovalBanner: kosong bila tidak ada persetujuan', async () => {
  const html = await renderComponent('ApprovalBanner', { approvals: [], onDecide: noop });
  assert.ok(!html.includes('Setujui'));
});

test('Toast: tampil hanya untuk target yang cocok', async () => {
  const shown = await renderComponent('Toast', { notice: { text: 'Tersimpan', error: false, target: 'page' }, target: 'page' });
  assert.match(shown, /Tersimpan/);
  assert.match(shown, /role="status"/);
  const hidden = await renderComponent('Toast', { notice: { text: 'Tersimpan', error: false, target: 'settings' }, target: 'page' });
  assert.match(hidden, /hidden/);
  assert.ok(!hidden.includes('Tersimpan'));
});

test('RoomBar: ruang aktif ditandai dan tombol tambah ada', async () => {
  const html = await renderComponent('RoomBar', {
    rooms: [{ id: 'room-utama', name: 'Utama', createdAt: '' }, { id: 'r2', name: 'Kedua', createdAt: '' }],
    activeRoomId: 'r2', onSwitch: noop, onAdd: noop,
  });
  assert.match(html, /Utama/);
  assert.match(html, /Kedua/);
  assert.match(html, /active/);
});

test('PinnedBar: daftar pesan terpin dengan label lampiran', async () => {
  const html = await renderComponent('PinnedBar', {
    pinned: [{ ...baseMessage, pinned: true }, { ...baseMessage, id: 'm2', text: '', imageUrl: '/images/x.png' }],
    ownerName: 'Arman', seats: [seat], onJump: noop,
  });
  assert.match(html, /Halo dunia/);
  assert.match(html, /\[gambar\]/);
});

test('SearchBar: jumlah hasil dan navigasi tampil', async () => {
  const html = await renderComponent('SearchBar', {
    query: 'halo', matchCount: 3, matchIndex: 0, serverResults: [],
    onInput: noop, onPrev: noop, onNext: noop, onClose: noop, onJumpResult: noop,
  });
  assert.match(html, /3/);
  assert.match(html, /aria-label/);
});

const composerProps = {
  text: '', submitting: false, asking: false, voting: false,
  uploadingImage: false, uploadingFile: false, uploadProgress: null,
  replyTo: undefined, replyAuthorName: '', pendingImage: '', pendingFile: null,
  onSend: noop, onProgress: noop, onVote: noop, onOpenMention: noop,
  onImagePrompt: noop, onUploadImage: noop, onUploadFile: noop,
  onCancelReply: noop, onCancelImage: noop, onCancelFile: noop, onSchedule: noop,
};

test('Composer: textarea pesan dan tombol aksi berlabel', async () => {
  const html = await renderComponent('Composer', composerProps);
  assert.match(html, /<textarea/);
  assert.match(html, /aria-label/);
  assert.match(html, /Kirim|@ Kursi/);
});

test('Composer: saat mengirim tombol menampilkan status + detik', async () => {
  const html = await renderComponent('Composer', { ...composerProps, submitting: true });
  assert.match(html, /Mengirim… 0 dtk/);
  assert.match(html, /sending/);
});

test('Composer: unggahan menampilkan progress bar + persen', async () => {
  const html = await renderComponent('Composer', { ...composerProps, uploadingFile: true, uploadProgress: 45 });
  assert.match(html, /role="progressbar"/);
  assert.match(html, /aria-valuenow="45"/);
  assert.match(html, /Mengunggah file… 45%/);
});

test('Composer: lampiran selesai bertanda siap dikirim', async () => {
  const html = await renderComponent('Composer', {
    ...composerProps,
    pendingImage: '/images/x.png',
    pendingFile: { name: 'a.txt', size: 12 },
  });
  assert.match(html, /✓ Gambar siap dikirim/);
  assert.match(html, /✓ siap dikirim/);
});

test('SkillPicker: chip terpilih + kotak pencarian', async () => {
  const html = await renderComponent('SkillPicker', {
    value: 'gaya-singkat',
    available: [
      { name: 'gaya-singkat', description: 'Jawab singkat' },
      { name: 'contoh', description: 'Skill contoh' },
    ],
    code: 'M01',
  });
  assert.match(html, /skill-chip/);
  assert.match(html, /gaya-singkat/);
  assert.match(html, /Hapus skill gaya-singkat/);
  assert.match(html, /data-skill-search="M01"/);
  // Hasil pencarian hanya muncul saat mengetik (diuji di E2E).
  assert.doesNotMatch(html, /skill-result/);
});

test('AvatarButton: tombol dengan label dan gambar avatar', async () => {
  const html = await renderComponent('AvatarButton', {
    target: 'owner', src: '/avatars/owner.svg', label: 'Ganti foto pemilik', onChoose: noop,
  });
  assert.match(html, /<button/);
  assert.match(html, /Ganti foto pemilik/);
  assert.match(html, /owner\.svg/);
});
