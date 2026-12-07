<script lang="ts">
  import { onMount, tick } from 'svelte';
  import Toast from '../../lib/Toast.svelte';
  import LoginScreen from '../../lib/LoginScreen.svelte';
  import GroupHeader from '../../lib/GroupHeader.svelte';
  import BranchBar from '../../lib/BranchBar.svelte';
  import LoadingOverlay from '../../lib/LoadingOverlay.svelte';
  import RoomBar from '../../lib/RoomBar.svelte';
  import RoomWorkPanel from '../../lib/RoomWorkPanel.svelte';
  import SearchBar from '../../lib/SearchBar.svelte';
  import SeatStrip from '../../lib/SeatStrip.svelte';
  import PinnedBar from '../../lib/PinnedBar.svelte';
  import MessageList from '../../lib/MessageList.svelte';
  import Composer from '../../lib/Composer.svelte';
  import { shortcutAction, roomForShortcut, escapeTarget } from '../../lib/shortcuts';
  import { SLASH_HELP_TEXT } from '../../lib/slash';
  import { planSend } from '../../lib/send';
  import { nextRating } from '../../lib/rating';
  import { isNearBottom, highlightMessage, waitForPaint } from '../../lib/scroll';
  import { createDraftSync } from '../../lib/draft.svelte';
  import { Uploads } from '../../lib/uploads.svelte';
  import { MessageSearch } from '../../lib/search.svelte';
  import { messageAuthorName } from '../../lib/format';
  import { DialogLoading, openLazyDialog, prefetchDialogs } from '../../lib/dialogs.svelte';
  import { closeDocumentViewer, documentViewer, type DocumentViewerTarget } from '../../lib/documentViewer.svelte';
  import { startViewportSync } from '../../lib/viewport';
  import ApprovalBanner from '../../lib/ApprovalBanner.svelte';
  import QuestionBanner from '../../lib/QuestionBanner.svelte';
  import { createChat } from '../../lib/chat.svelte';
  import { downloadExport, errorText } from '../../lib/api';
  import type { Message, SearchResult, Seat } from '../../lib/types';
  // Komponen berat (panel Pengaturan + dialog) dimuat malas lewat dynamic
  // import agar tidak masuk muatan awal (code splitting). Impor tipe saja
  // di sini — tidak menghasilkan kode runtime.
  import type SettingsType from '../../lib/Settings.svelte';
  import type MentionDialogType from '../../lib/MentionDialog.svelte';
  import type SeatInfoDialogType from '../../lib/SeatInfoDialog.svelte';
  import type ScheduleDialogType from '../../lib/ScheduleDialog.svelte';
  import type DebateDialogType from '../../lib/DebateDialog.svelte';
  import type ABTestDialogType from '../../lib/ABTestDialog.svelte';
  import type ShortcutHelpDialogType from '../../lib/ShortcutHelpDialog.svelte';
  import type RoomDialogType from '../../lib/RoomDialog.svelte';
  import type DocumentChunksDialogType from '../../lib/DocumentChunksDialog.svelte';

  // Referensi DOM. Sengaja BUKAN $state: hanya dibaca imperatif
  // (scrollTo/querySelector di callback & handler), tidak pernah di
  // $effect/$derived/template — peringatan non_reactive_update dari
  // svelte-check untuk baris ini adalah false positive yang terverifikasi.
  let messages: HTMLElement;
  let settingsPanel = $state<ReturnType<typeof SettingsType>>();
  let mentionDialog = $state<ReturnType<typeof MentionDialogType>>();
  let seatInfoDialog = $state<ReturnType<typeof SeatInfoDialogType>>();
  let scheduleDialog = $state<ReturnType<typeof ScheduleDialogType>>();
  let debateDialog = $state<ReturnType<typeof DebateDialogType>>();
  let abDialog = $state<ReturnType<typeof ABTestDialogType>>();
  let shortcutHelp = $state<ReturnType<typeof ShortcutHelpDialogType>>();
  let roomDialog = $state<ReturnType<typeof RoomDialogType>>();
  let docChunksDialog = $state<ReturnType<typeof DocumentChunksDialogType>>();
  let composer = $state<ReturnType<typeof Composer>>();
  let searchBar = $state<ReturnType<typeof SearchBar>>();

  // Pemegang komponen malas: undefined sampai pertama kali dibutuhkan.
  let Settings = $state.raw<typeof SettingsType | undefined>(undefined);
  let MentionDialog = $state.raw<typeof MentionDialogType | undefined>(undefined);
  let SeatInfoDialog = $state.raw<typeof SeatInfoDialogType | undefined>(undefined);
  let ScheduleDialog = $state.raw<typeof ScheduleDialogType | undefined>(undefined);
  let DebateDialog = $state.raw<typeof DebateDialogType | undefined>(undefined);
  let ABTestDialog = $state.raw<typeof ABTestDialogType | undefined>(undefined);
  let ShortcutHelpDialog = $state.raw<typeof ShortcutHelpDialogType | undefined>(undefined);
  let RoomDialog = $state.raw<typeof RoomDialogType | undefined>(undefined);
  let DocumentChunksDialog = $state.raw<typeof DocumentChunksDialogType | undefined>(undefined);

  // Indikator muatan dialog malas (spinner bila muatan >150 ms).
  const dialogLoading = new DialogLoading();

  // Urutan buka (muat chunk → tick → open, spinner selama muatan) ada
  // di openLazyDialog; di sini hanya pemegang komponen dan argumen open.
  // Settings di-await seperti sebelumnya; Schedule tidak.
  async function openSettings() {
    await openLazyDialog(dialogLoading, 'Pengaturan',
      async () => { Settings ??= (await import('../../lib/Settings.svelte')).default; },
      async () => { await settingsPanel?.open(); });
  }

  async function openMention() {
    await openLazyDialog(dialogLoading, 'Mention',
      async () => { MentionDialog ??= (await import('../../lib/MentionDialog.svelte')).default; },
      () => { mentionDialog?.open(); });
  }

  async function openSeatInfo(seat: Seat) {
    await openLazyDialog(dialogLoading, 'Info kursi',
      async () => { SeatInfoDialog ??= (await import('../../lib/SeatInfoDialog.svelte')).default; },
      () => { seatInfoDialog?.open(seat); });
  }

  async function openSchedule() {
    await openLazyDialog(dialogLoading, 'Jadwal',
      async () => { ScheduleDialog ??= (await import('../../lib/ScheduleDialog.svelte')).default; },
      () => { scheduleDialog?.open(draft.text); });
  }

  async function openDebate() {
    await openLazyDialog(dialogLoading, 'Debat',
      async () => { DebateDialog ??= (await import('../../lib/DebateDialog.svelte')).default; },
      () => { debateDialog?.open(); });
  }

  async function openABTest() {
    await openLazyDialog(dialogLoading, 'Uji A/B',
      async () => { ABTestDialog ??= (await import('../../lib/ABTestDialog.svelte')).default; },
      () => { abDialog?.open(); });
  }

  async function openShortcutHelp() {
    await openLazyDialog(dialogLoading, 'Bantuan shortcut',
      async () => { ShortcutHelpDialog ??= (await import('../../lib/ShortcutHelpDialog.svelte')).default; },
      () => { shortcutHelp?.open(); });
  }

  async function openRoomDialog() {
    await openLazyDialog(dialogLoading, 'Ruang',
      async () => { RoomDialog ??= (await import('../../lib/RoomDialog.svelte')).default; },
      () => { roomDialog?.open(); });
  }

  // Penampil potongan dokumen (fitur 33): dipicu dari mana saja lewat
  // store documentViewer (chip sumber di balasan, daftar dokumen ruang).
  // Target dikosongkan sesudah dialog dibuka agar klik yang sama bisa
  // membuka lagi.
  async function openDocumentChunks(target: DocumentViewerTarget) {
    await openLazyDialog(dialogLoading, 'Potongan dokumen',
      async () => { DocumentChunksDialog ??= (await import('../../lib/DocumentChunksDialog.svelte')).default; },
      () => { docChunksDialog?.open(target); });
    closeDocumentViewer();
  }

  $effect(() => {
    const target = documentViewer.target;
    if (!target) return;
    void openDocumentChunks(target);
  });
  let imageInput: HTMLInputElement;
  let fileInput: HTMLInputElement;

  // State scroll.
  let forceScroll = false;
  let scrolledOnce = false;
  let shouldScroll = false;

  const chat = createChat({
    beforeApply: () => {
      shouldScroll = Boolean(messages) && (forceScroll || isNearBottom(messages));
    },
    afterApply: async () => {
      forceScroll = false;
      if (shouldScroll) {
        await tick();
        messages.scrollTo({ top: messages.scrollHeight, behavior: scrolledOnce ? 'smooth' : 'auto' });
        scrolledOnce = true;
      }
    },
  });
  const current = $derived(chat.current);

  // Draft otomatis per ruang (muat saat ruang berganti, simpan saat
  // teks berubah) — lihat lib/draft.svelte.
  const draft = createDraftSync(() => current?.activeRoomId ?? '');

  // Unggahan gambar/file komposer (state tertunda, sibuk, progres).
  const uploads = new Uploads();
  const uploadHooks = { notify: chat.notify, onDone: () => composer?.focus() };

  // Pencarian pesan dalam ruang (keadaan bilah + hasil turunan).
  const search = new MessageSearch(() => current?.messages ?? []);

  // State UI lokal.
  const emojis = ['👍', '❤️', '😂', '😮', '😢', '🙏', '🔥', '👏'];
  let submitting = $state(false);
  let asking = $state(false);
  let voting = $state(false);
  let replyTo = $state<Message>();
  let editingId = $state('');
  let editText = $state('');
  let reactFor = $state('');
  let selectedTemplate = $state('');
  // Nama pengirim terpilih (fitur 21): '' = pemilik.
  let author = $state('');
  // Pesan lokal (hasil /bantu) yang tidak dikirim ke server (fitur 34).
  let localMessages = $state<Array<{ id: string; text: string }>>([]);

  // Pengumuman pembaca layar untuk balasan kursi terbaru.
  const liveAnnouncement = $derived.by(() => {
    const msgs = current?.messages ?? [];
    const last = [...msgs].reverse().find((m) => m.authorType === 'seat' && m.status === 'completed' && m.text);
    return last ? `${authorName(last)}: ${last.text.slice(0, 120)}` : '';
  });

  onMount(() => {
    // Skeleton statis dari app.html digantikan UI asli begitu aplikasi
    // mount; sesudah ini tidak pernah muncul lagi (polling tidak
    // menyentuhnya).
    document.getElementById('app-skeleton')?.remove();
    document.getElementById('app-skeleton-status')?.remove();
    // Cleanup polling/SSE dikembalikan ke onMount agar listener window
    // dan koneksi EventSource benar-benar dilepas bila komponen
    // dihancurkan (remount/HMR) — sebelumnya fungsi cleanup dibuang.
    const stopPolling = chat.startPolling();
    const stopViewportSync = startViewportSync(() => messages);
    if ('serviceWorker' in navigator) {
      navigator.serviceWorker.register('/sw.js').catch(() => { /* PWA opsional */ });
    }
    // Prefetch chunk dialog malas saat browser idle (lihat dialogs.svelte).
    const ric = (window as { requestIdleCallback?: (cb: () => void, opts?: { timeout: number }) => void }).requestIdleCallback;
    if (ric) ric(prefetchDialogs, { timeout: 5000 });
    else setTimeout(prefetchDialogs, 2500);
    return () => { stopPolling(); stopViewportSync?.(); };
  });

  function handleShortcut(event: KeyboardEvent) {
    const target = event.target as HTMLElement | null;
    const inInput = Boolean(target && (target.tagName === 'INPUT' || target.tagName === 'TEXTAREA' || target.tagName === 'SELECT' || target.isContentEditable));
    const action = shortcutAction(event, inInput);
    if (!action) return;
    if (action === 'search') {
      event.preventDefault();
      if (!search.open) toggleSearch();
      else searchBar?.focus();
    } else if (action === 'send') {
      event.preventDefault();
      composer?.submit();
    } else if (action === 'focusComposer') {
      event.preventDefault();
      composer?.focus();
    } else if (action === 'closeDialog') {
      const target = escapeTarget({ pickerOpen: reactFor !== '', searchOpen: search.open, dialogOpen: Boolean(document.querySelector('dialog[open]')) });
      if (target === 'picker') reactFor = '';
      else if (target === 'search') toggleSearch();
      else if (target === 'dialog') document.querySelector<HTMLDialogElement>('dialog[open]')?.close();
    } else if (action === 'help') {
      event.preventDefault();
      void openShortcutHelp();
    } else if (action.startsWith('room')) {
      const room = roomForShortcut(current?.rooms ?? [], action);
      if (room) {
        event.preventDefault();
        switchRoom(room.id);
      }
    }
  }

  function scrollForImage() {
    if (isNearBottom(messages, 450)) messages.scrollTo({ top: messages.scrollHeight, behavior: 'smooth' });
  }

  async function send(event: SubmitEvent) {
    event.preventDefault();
    // Keputusan kirim (penjaga, /slash, payload) ada di lib/send;
    // halaman hanya menjalankan efek DOM-nya.
    const plan = planSend({
      text: draft.text,
      submitting,
      pendingImage: uploads.pendingImage,
      pendingFile: uploads.pendingFile,
      replyToId: replyTo?.id,
      selectedTemplate,
      author,
      seats: current?.seats ?? [],
      integratorSeatCode: current?.settings.integratorSeat,
    });
    if (plan.kind === 'ignore') return;
    if (plan.kind === 'localHelp') {
      localMessages = [...localMessages, { id: `local-${Date.now()}`, text: SLASH_HELP_TEXT }];
      await composer?.setText('');
      await tick();
      messages?.scrollTo({ top: messages.scrollHeight, behavior: 'smooth' });
      composer?.focus();
      return;
    }
    if (plan.kind === 'needsArg') {
      chat.notify(`Perintah /${plan.command} butuh teks sesudahnya. Ketik /bantu untuk daftar perintah.`, true);
      return;
    }
    submitting = true;
    try {
      forceScroll = true;
      await chat.sendMessage(plan.payload);
      await composer?.setText('');
      replyTo = undefined;
      uploads.pendingImage = '';
      uploads.pendingFile = null;
    } catch (error) { chat.notify(errorText(error), true); }
    finally { submitting = false; composer?.focus(); }
  }

  // Jalankan aksi chat: error diteruskan ke toast, pesan sukses
  // (bila ada) ditampilkan sesudahnya. Mengembalikan true bila sukses.
  async function run(action: () => Promise<unknown>, success?: string): Promise<boolean> {
    try {
      await action();
      if (success) chat.notify(success);
      return true;
    } catch (error) {
      chat.notify(errorText(error), true);
      return false;
    }
  }

  // Tombol "Buat Gambar": arahkan permintaan ke kursi visual (M03) lewat
  // @mention; kursi itu memakai tool generate_image bila perlu.
  function imagePromptText(text: string): string {
    const visual = current?.seats.find((s) => s.code === 'M03') ?? current?.seats[0];
    const name = visual?.name ?? 'Muse';
    if (new RegExp(`^@${name}\\s*`, 'i').test(text)) return text;
    return `@${name} Buat gambar: ${text}`;
  }

  async function startVote() {
    voting = true;
    forceScroll = true;
    await run(() => chat.startVote());
    voting = false;
  }

  async function switchRoom(id: string) {
    if (!current || id === current.activeRoomId) return;
    forceScroll = true;
    // Indikator "Memuat ruang…" bila perpindahan >150 ms (jaringan
    // tunnel + render ruang besar bisa terasa membeku tanpa umpan
    // balik); tunggu dua frame agar overlay tidak hilang sebelum
    // ruang baru sempat terlukis.
    if (await run(() => dialogLoading.run('ruang', async () => {
      await chat.activateRoom(id);
      await waitForPaint();
    }))) replyTo = undefined;
  }

  async function createRoom(name: string, seatCodes: string[]) {
    const trimmed = name.trim();
    if (!trimmed) { chat.notify('Nama ruang wajib diisi.', true); return; }
    forceScroll = true;
    if (await run(() => dialogLoading.run('ruang', async () => {
      await chat.createRoom(trimmed, seatCodes);
      await waitForPaint();
    }))) {
      roomDialog?.close();
      chat.notify(`Ruang ${trimmed} dibuat.`);
    }
  }

  function startReply(message: Message) {
    replyTo = message;
    reactFor = '';
    composer?.focus();
  }

  function startEdit(message: Message) {
    editingId = message.id;
    editText = message.text;
    composer?.focus();
  }

  async function saveEdit(event: SubmitEvent) {
    event.preventDefault();
    const target = editingId;
    const value = editText.trim();
    if (!value) { chat.notify('Pesan tidak boleh kosong.', true); return; }
    if (await run(() => chat.saveEdit(target, value))) {
      editingId = '';
      editText = '';
    }
  }

  async function removeMessage(message: Message) {
    if (!window.confirm('Hapus pesan ini secara permanen?')) return;
    if (editingId === message.id) { editingId = ''; editText = ''; }
    await run(() => chat.removeMessage(message));
  }

  async function regenerateMessage(message: Message) {
    await run(() => chat.regenerateMessage(message));
  }

  async function rerunMessage(message: Message) {
    if (!window.confirm('Jalankan ulang dari pesan ini? Semua pesan sesudahnya di ruang ini akan dihapus dan diskusi dibuat ulang.')) return;
    await run(() => chat.rerunMessage(message), 'Diskusi dijalankan ulang dari pesan ini.');
  }

  async function forkMessage(message: Message) {
    await run(() => dialogLoading.run('ruang', async () => {
      await chat.forkMessage(message);
      await waitForPaint();
    }), 'Ruang fork dibuat dan dibuka.');
  }

  async function branchMessage(message: Message) {
    await run(() => chat.branchMessage(message), 'Branch baru dibuat dan dibuka.');
  }

  async function setTags(message: Message, tags: string[]) {
    await run(() => chat.setMessageTags(message, tags));
  }

  async function exportDiscussion(message: Message) {
    try {
      await downloadExport(`/api/export?message=${message.id}&format=html`);
    } catch (error) {
      chat.notify(errorText(error), true);
    }
  }

  async function startDebate(seatA: string, seatB: string, topic: string) {
    try {
      await chat.startDebate(seatA, seatB, topic);
    } catch (error) {
      chat.notify(errorText(error), true);
      throw error;
    }
    chat.notify('Debat dimulai.');
  }

  async function startABTest(question: string, modelA: string, modelB: string) {
    try {
      forceScroll = true;
      await chat.startABTest(question, modelA, modelB);
      chat.notify('Uji A/B dimulai — dua jawaban sedang dibuat.');
    } catch (error) {
      chat.notify(errorText(error), true);
      throw error;
    }
  }

  async function rateMessage(message: Message, clicked: number) {
    await run(() => chat.rateMessage(message, nextRating(message.rating ?? 0, clicked)));
  }

  async function pickAB(message: Message) {
    const group = message.abGroup;
    if (!group) return;
    await run(() => chat.pickABWinner(group, message.id));
  }

  async function toggleReact(message: Message, emoji: string) {
    reactFor = '';
    await run(() => chat.toggleReact(message, emoji));
  }

  async function togglePin(message: Message) {
    await run(() => chat.togglePin(message));
  }

  async function chooseImage() {
    await uploads.chooseImage(imageInput, (file, onProgress) => chat.uploadImage(file, onProgress), uploadHooks);
  }

  async function chooseFile() {
    await uploads.chooseFile(fileInput, (file, onProgress) => chat.uploadFile(file, onProgress), uploadHooks);
  }

  async function toggleSearch() {
    search.toggle(() => chat.clearSearchResults());
    if (search.open) {
      await tick();
      searchBar?.focus();
    }
  }

  async function jumpTo(direction: 1 | -1) {
    const id = search.step(direction);
    if (!id) return;
    await tick();
    highlightMessage(messages, id);
  }

  async function jumpToQuote(id: string) {
    await tick();
    if (!highlightMessage(messages, id)) chat.notify('Pesan yang dibalas sudah dihapus.', true);
  }

  async function jumpToResult(result: SearchResult) {
    await run(async () => {
      if (current && result.roomId !== current.activeRoomId) {
        await chat.activateRoom(result.roomId);
      }
      await jumpToQuote(result.id);
    });
  }

  function authorName(message: Message): string {
    return messageAuthorName(message, current?.owner.name ?? '', current?.seats ?? []);
  }
</script>

<svelte:head><title>{current ? `${current.group.name} — Musehood` : 'Musehood — Grup multi-AI'}</title></svelte:head>
<svelte:window onkeydown={handleShortcut} />

{#if chat.pinRequired}
  <LoginScreen onLogin={(pin, totp) => chat.login(pin, totp)} notify={chat.notify} />
{:else}
<main class="app">
  <GroupHeader
    avatar={current?.group.avatar ?? '/avatars/group.svg'}
    avatarAlt={current ? `Foto grup ${current.group.name}` : 'Foto grup'}
    name={current?.group.name ?? 'Musehood'}
    subtitle={current ? `Pemilik ${current.owner.name} - Admin ${current.seats[0]?.name ?? '-'} - Hadir ${current.presence.present}/${current.presence.total}` : 'Menghubungkan grup…'}
    hasPin={Boolean(current?.settings.hasPin)}
    settingsBusy={dialogLoading.name === 'Pengaturan'}
    onSearch={toggleSearch}
    onToggleTheme={() => chat.toggleTheme().catch(e => chat.notify(errorText(e), true))}
    onOpenSettings={() => void openSettings()}
    onLock={() => chat.logout().catch(e => chat.notify(errorText(e), true))} />
  {#if current && current.rooms.length > 0}
    <RoomBar rooms={current.rooms} activeRoomId={current.activeRoomId} onSwitch={switchRoom} onAdd={() => void openRoomDialog()} onSummarize={() => chat.summarizeRoom().catch((e) => chat.notify(errorText(e), true))} onTogglePin={(room) => chat.toggleRoomPin(room).catch((e) => chat.notify(errorText(e), true))} />
    {@const workRoom = current.rooms.find((room) => room.id === current.activeRoomId)}
    {#if workRoom}
      {#key workRoom.id}
      <RoomWorkPanel room={workRoom}
        onAddTodo={(text) => chat.addRoomTodo(workRoom.id, text).catch((e) => chat.notify(errorText(e), true))}
        onTodoStatus={(todoId, status) => chat.setRoomTodoStatus(workRoom.id, todoId, status).catch((e) => chat.notify(errorText(e), true))}
        onDeleteTodo={(todoId) => chat.deleteRoomTodo(workRoom.id, todoId).catch((e) => chat.notify(errorText(e), true))}
        onCheckpoint={(label) => chat.addRoomCheckpoint(workRoom.id, label).catch((e) => chat.notify(errorText(e), true))}
        onRewind={(checkpointId) => chat.rewindRoom(workRoom.id, checkpointId).catch((e) => chat.notify(errorText(e), true))}
        onModes={(patch) => chat.setRoomModes(workRoom.id, patch).catch((e) => chat.notify(errorText(e), true))} />
      {/key}
    {/if}
  {/if}
  {#if search.open}
    <SearchBar bind:this={searchBar} bind:query={search.query} bind:filters={search.filters} seats={current?.seats ?? []} rooms={current?.rooms ?? []} matchCount={search.matches.length} matchIndex={search.matchIndex} serverResults={chat.serverResults}
      onInput={() => chat.scheduleSearch(search.query.trim(), search.filters)} onPrev={() => jumpTo(-1)} onNext={() => jumpTo(1)} onClose={toggleSearch} onJumpResult={jumpToResult} />
  {/if}
  <div class="visually-hidden" aria-live="polite">{liveAnnouncement}</div>
  {#if !chat.online}
    <div class="offline-banner" role="status">Offline — menampilkan data terakhir. Pesan yang dikirim masuk antrean dan terkirim otomatis saat online kembali.</div>
  {/if}
  <SeatStrip seats={chat.roomSeats} onMention={(seat) => composer?.insertMention(seat.name)} />
  {#if current && !chat.connectionReady}
    <button id="connectionNotice" class="connection-notice" type="button" onclick={() => void openSettings()}><span class="notice-dot"></span><span>Hubungkan gateway melalui Pengaturan untuk mengaktifkan enam kursi AI.</span><span aria-hidden="true">›</span></button>
  {/if}
  {#if chat.pinnedMessages.length}
    <PinnedBar pinned={chat.pinnedMessages} ownerName={current?.owner.name} seats={current?.seats ?? []} onJump={jumpToQuote} />
  {/if}
  {#if current}
    {@const activeRoom = current.rooms.find((room) => room.id === current.activeRoomId)}
    {#if activeRoom?.branches && activeRoom.branches.length > 1}
      <BranchBar branches={activeRoom.branches} activeBranch={activeRoom.activeBranch ?? 'main'} onSwitch={(branchId) => chat.switchBranch(activeRoom.id, branchId).catch((e) => chat.notify(errorText(e), true))} />
    {/if}
  {/if}
  <MessageList bind:container={messages} {current} roomSeats={chat.roomSeats} {editingId} bind:editText {reactFor} {emojis} query={search.query} {localMessages}
    onSuggest={(t) => composer?.setText(t)}
    onReply={startReply}
    onToggleReactPicker={(m) => reactFor = reactFor === m.id ? '' : m.id}
    onReact={toggleReact}
    onPin={togglePin}
    onEditStart={startEdit}
    onEditSave={saveEdit}
    onEditCancel={() => { editingId = ''; editText = ''; }}
    onDelete={removeMessage}
    onJumpQuote={jumpToQuote}
    onImageLoad={scrollForImage}
    onMentionClick={(mentioned) => void openSeatInfo(mentioned)}
    onRegenerate={regenerateMessage}
    onRerun={rerunMessage}
    onFork={forkMessage}
    onBranch={branchMessage}
    onTags={setTags}
    onExport={exportDiscussion}
    onRate={rateMessage}
    onPickAB={pickAB} />
  {#if current?.pendingApprovals?.length}
    <ApprovalBanner approvals={current.pendingApprovals} onDecide={(id, approved) => chat.decideApproval(id, approved).catch(e => chat.notify(errorText(e), true))} />
  {/if}
  {#if current?.pendingQuestions?.length}
    <QuestionBanner questions={current.pendingQuestions} onAnswer={(id, answer) => chat.answerQuestion(id, answer).catch(e => chat.notify(errorText(e), true))} />
  {/if}
  <Composer bind:this={composer} bind:text={draft.text} {submitting} {asking} {voting} uploadingImage={uploads.uploadingImage} uploadingFile={uploads.uploadingFile} uploadProgress={uploads.progress}
    {replyTo} replyAuthorName={replyTo ? authorName(replyTo) : ''} pendingImage={uploads.pendingImage} pendingFile={uploads.pendingFile}
    templates={current?.templates ?? []} bind:selectedTemplate
    participants={current?.rooms.find((room) => room.id === current.activeRoomId)?.participants ?? []}
    ownerName={current?.owner.name ?? ''} bind:author
    onSend={send} onVote={startVote}
    onOpenMention={() => { if (current) void openMention(); }}
    onImagePrompt={() => composer?.setText(imagePromptText(draft.text))}
    onUploadImage={() => imageInput.click()} onUploadFile={() => fileInput.click()}
    onCancelReply={() => replyTo = undefined} onCancelImage={() => uploads.pendingImage = ''} onCancelFile={() => uploads.pendingFile = null}
    onSchedule={() => void openSchedule()}
    onDebate={() => void openDebate()}
    onABTest={() => void openABTest()} />
</main>
{/if}

<LoadingOverlay name={dialogLoading.name} />

{#if Settings}
  <Settings bind:this={settingsPanel} current={chat.current} refresh={chat.refresh} mutate={chat.mutate} notify={chat.notify} notice={chat.notice} />
{/if}
{#if MentionDialog}
  <MentionDialog bind:this={mentionDialog} seats={chat.roomSeats} notice={chat.notice} onPick={(seat) => composer?.insertMention(seat.name)} />
{/if}
{#if SeatInfoDialog}
  <SeatInfoDialog bind:this={seatInfoDialog} onMention={(seat) => composer?.insertMention(seat.name)} />
{/if}
{#if ScheduleDialog}
  <ScheduleDialog bind:this={scheduleDialog} listScheduled={chat.listScheduled} createScheduled={chat.createScheduled} updateScheduled={chat.updateScheduled} deleteScheduled={chat.deleteScheduled} notify={chat.notify} notice={chat.notice} roomId={current?.activeRoomId ?? ''} />
{/if}
{#if RoomDialog}
  <RoomDialog bind:this={roomDialog} seats={current?.seats ?? []} notice={chat.notice} onCreate={createRoom} />
{/if}
{#if DebateDialog}
  <DebateDialog bind:this={debateDialog} seats={current?.seats ?? []} notice={chat.notice} onStart={startDebate} />
{/if}
{#if ABTestDialog}
  <ABTestDialog bind:this={abDialog} current={chat.current} notice={chat.notice} onStart={startABTest} />
{/if}
{#if ShortcutHelpDialog}
  <ShortcutHelpDialog bind:this={shortcutHelp} />
{/if}
{#if DocumentChunksDialog}
  <DocumentChunksDialog bind:this={docChunksDialog} />
{/if}
<Toast notice={chat.notice} target={null} />
<input id="chatImageInput" type="file" accept="image/png,image/jpeg,image/gif,image/webp" hidden bind:this={imageInput} onchange={chooseImage}>
<input id="chatFileInput" type="file" hidden bind:this={fileInput} onchange={chooseFile}>
