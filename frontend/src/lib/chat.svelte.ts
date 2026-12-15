import { HttpError, api, apiDelete, clearAppCaches, errorText, getPageSession, setPageSession } from './api';
import { NOTIFY_KEY, notificationsEnabled, showDesktopAlert } from './desktopNotify';
import type { Attachment, Message, Notice, RolePreset, Room, RoomDocument, ScheduledMessage, SearchFilters, SearchResult, State } from './types';

export const OUTBOX_KEY = 'musehood-outbox';

type OutboxItem = {
  submissionId: string; attempts?: number; failure?: string;
  text: string; roomId?: string; replyTo?: string; imageUrl?: string; attachment?: Attachment;
};

function newSubmissionId() {
  return Array.from(crypto.getRandomValues(new Uint8Array(16)), n => n.toString(16).padStart(2, '0')).join('');
}

function temporary(error: unknown) {
  return error instanceof TypeError || (error instanceof Error && error.name === 'TimeoutError') ||
    (error instanceof HttpError && (error.status === 429 || error.status >= 500));
}

function loadOutbox(): OutboxItem[] {
  try {
    const raw = localStorage.getItem(OUTBOX_KEY);
    const parsed = raw ? JSON.parse(raw) : [];
    if (!Array.isArray(parsed) || parsed.some(i => typeof i?.text !== 'string')) throw new Error();
    return parsed;
  } catch { throw new Error('Gagal membaca antrean lokal.'); }
}

function saveOutbox(items: OutboxItem[]) {
  try {
    if (items.length === 0) localStorage.removeItem(OUTBOX_KEY);
    else localStorage.setItem(OUTBOX_KEY, JSON.stringify(items));
  } catch { throw new Error('Gagal menyimpan antrean lokal. Periksa ruang penyimpanan browser.'); }
}

export { NOTIFY_KEY, notificationsEnabled } from './desktopNotify';

const SEEN_KEY = 'musehood-seencount-';

export function seenCount(roomId: string): number {
  try {
    return Number(localStorage.getItem(SEEN_KEY + roomId) ?? 0) || 0;
  } catch {
    return 0;
  }
}

function markSeen(result: State) {
  try {
    const room = result.rooms.find((r) => r.id === result.activeRoomId);
    if (room) localStorage.setItem(SEEN_KEY + room.id, String(room.messageCount ?? result.messages.length));
  } catch {
    // abaikan
  }
}

export function unreadCount(room: { id: string; messageCount?: number }): number {
  return Math.max(0, (room.messageCount ?? 0) - seenCount(room.id));
}

const FONT_SCALES: Record<string, string> = { S: '0.9', M: '1', L: '1.15' };

// Pilihan tema optimistis: tombol tema membalik kelas `dark` seketika,
// sebelum POST + refresh selesai. Selama pilihan ini belum tercermin di
// state server, applyTheme tidak boleh membalikkannya kembali — polling
// yang membawa settings lama akan membuat tema berkedip.
let pendingDark: boolean | null = null;

function effectiveDark(settings: State['settings']): boolean {
  const theme = settings.theme ?? (settings.darkMode ? 'dark' : 'light');
  return theme === 'dark' || (theme === 'auto' && typeof window !== 'undefined' && typeof window.matchMedia === 'function' && window.matchMedia('(prefers-color-scheme: dark)').matches);
}

// Tema terpilih disimpan lokal agar skrip pra-paint di app.html bisa
// memasang kelas `dark` (dan mewarnai skeleton muatan awal) sebelum
// state server tiba — tanpa ini skeleton/tema berkedip salah warna.
export function persistTheme(dark: boolean) {
  try {
    localStorage.setItem('musehood-theme', dark ? 'dark' : 'light');
  } catch { /* penyimpanan lokal opsional */ }
}

function applyTheme(result: State) {
  const serverDark = effectiveDark(result.settings);
  if (pendingDark !== null && serverDark === pendingDark) pendingDark = null;
  const dark = pendingDark ?? serverDark;
  document.documentElement.classList.toggle('dark', dark);
  persistTheme(dark);
  document.documentElement.classList.toggle('density-compact', result.settings.density === 'compact');
  document.documentElement.style?.setProperty('--font-scale', FONT_SCALES[result.settings.fontSize ?? 'M'] ?? '1');
}

export type ChatHooks = {
  // Dipanggil tepat sebelum state baru diterapkan (mis. untuk mengukur
  // posisi scroll), dan sesudahnya bila pesan/identitas berubah.
  beforeApply?: () => void;
  afterApply?: () => void | Promise<void>;
};

// Composable state chat: memegang state server, polling, notifikasi, dan
// semua aksi API. Halaman hanya mengurus DOM (scroll, fokus, dialog).
export function createChat(hooks: ChatHooks = {}) {
  let current = $state.raw<State>();
  let notice = $state<Notice>();
  let pinRequired = $state(false);
  let online = $state(typeof navigator === 'undefined' || typeof navigator.onLine !== 'boolean' ? true : navigator.onLine);
  // Hasil pencarian server hanya pernah DIGANTI utuh (tidak dimutasi),
  // jadi $state.raw menghindari overhead proxy deep-reactive.
  let serverResults = $state.raw<SearchResult[]>([]);
  let timer: ReturnType<typeof setTimeout>;
  let searchTimer: ReturnType<typeof setTimeout>;
  // Nomor urut pencarian: respons query lama yang tiba belakangan
  // tidak boleh menimpa hasil query yang lebih baru.
  let searchSeq = 0;
  let requested = 0;
  let applied = 0;
  let messageKey = '';
  // Signature JSON state terakhir yang diterapkan. Polling yang tidak
  // membawa perubahan tidak mengganti `current`, sehingga Svelte tidak
  // me-render ulang seluruh daftar pesan tiap 700 ms (pada ruang besar
  // render ulang itu memblokir thread utama ratusan ms dan membuat
  // ketikan di composer terasa berat).
  let stateSignature = '';
  // Signature JSON daftar kursi terakhir; dipakai refresh() untuk
  // memutuskan apakah array pesan/kursi lama bisa dipakai ulang.
  let lastSeatKey = '';
  const notifiedIds = new Set<string>();
  const notifiedErrorIds = new Set<string>();
  const notifiedApprovalIds = new Set<string>();
  let notificationsPrimed = false;

  // Buang id yang sudah tidak ada di state agar set tidak tumbuh tanpa
  // batas selama halaman hidup.
  function pruneNotified(seen: Set<string>, present: { id: string }[]) {
    if (seen.size <= present.length) return;
    const ids = new Set(present.map((m) => m.id));
    for (const id of seen) if (!ids.has(id)) seen.delete(id);
  }

  // Notifikasi desktop: kursi selesai membalas, kursi error, dan
  // persetujuan menunggu. Banner + bunyi hanya jalan bila tab tidak
  // sedang dilihat (lihat tabInView di desktopNotify.ts) dan saklar
  // notifikasi nyala. Pemicu ikut refresh() yang sudah digerakkan SSE
  // /api/events + polling fallback; tidak ada polling baru.
  function maybeNotify(result: State) {
    const completed = result.messages.filter(m => m.authorType === 'seat' && m.status === 'completed');
    const failed = result.messages.filter(m => m.authorType === 'seat' && m.status === 'error');
    const approvals = result.pendingApprovals ?? [];
    if (!notificationsPrimed) {
      for (const m of completed) notifiedIds.add(m.id);
      for (const m of failed) notifiedErrorIds.add(m.id);
      for (const a of approvals) notifiedApprovalIds.add(a.id);
      notificationsPrimed = true;
      return;
    }
    pruneNotified(notifiedIds, completed);
    pruneNotified(notifiedErrorIds, failed);
    pruneNotified(notifiedApprovalIds, approvals);
    const seatName = (code?: string) => result.seats.find(s => s.code === code)?.name ?? code ?? 'Kursi';
    for (const m of completed) {
      if (notifiedIds.has(m.id)) continue;
      notifiedIds.add(m.id);
      showDesktopAlert('done', `${seatName(m.seat)} membalas`, (m.text || 'Balasan baru').slice(0, 120), m.id);
    }
    for (const m of failed) {
      if (notifiedErrorIds.has(m.id)) continue;
      notifiedErrorIds.add(m.id);
      showDesktopAlert('error', `${seatName(m.seat)} gagal membalas`, (m.error || m.text || 'Terjadi kesalahan').slice(0, 120), m.id);
    }
    for (const a of approvals) {
      if (notifiedApprovalIds.has(a.id)) continue;
      notifiedApprovalIds.add(a.id);
      showDesktopAlert('approval', 'Persetujuan menunggu', `${a.seatName}: ${a.detail}`.slice(0, 120), a.id);
    }
  }

  const activeRoom = $derived.by(() => current?.rooms?.find(r => r.id === current?.activeRoomId));
  const roomSeats = $derived.by(() => {
    if (!current) return [];
    const codes = activeRoom?.seatCodes;
    if (!codes || codes.length === 0) return current.seats;
    return current.seats.filter(s => codes.includes(s.code));
  });
  const pinnedMessages = $derived((current?.messages ?? []).filter(m => m.pinned));
  const connectionReady = $derived(Boolean(current) && Boolean(current!.settings.baseUrl) && (current!.settings.gatewayProtocol === 'ollama' || current!.settings.hasApiKey));

  function notify(text: string, error = false) {
    const target = document.querySelector<HTMLDialogElement>('dialog[open]')?.id ?? null;
    notice = { text, error, target };
    clearTimeout(timer);
    timer = setTimeout(() => { notice = undefined; }, error ? 6500 : 3500);
  }

  async function refresh() {
    const request = ++requested;
    let result: State;
    try {
      result = await api<State>('/api/state');
    } catch (error) {
      // PIN aktif dan sesi belum masuk: tampilkan layar login, bukan error.
      if (errorText(error) === 'PIN diperlukan') { pinRequired = true; return; }
      throw error;
    }
    pinRequired = false;
    if (request < applied) return;
    applied = request;
    const nextKey = JSON.stringify([result.messages, result.owner, result.group, result.seats.map(s => [s.name, s.avatar])]);
    const changed = nextKey !== messageKey;
    hooks.beforeApply?.();
    messageKey = nextKey;
    const signature = JSON.stringify(result);
    if (signature !== stateSignature) {
      stateSignature = signature;
      // Bila isi pesan & kursi tidak berubah (mis. hanya settings yang
      // berubah, seperti ganti tema), pakai ulang referensi array lama
      // agar Svelte tidak me-render ulang ratusan bubble — render ulang
      // itu memblokir thread utama ratusan ms pada ruang besar dan
      // membuat klik tombol terasa lambat.
      const seatKey = JSON.stringify(result.seats);
      if (current && !changed && seatKey === lastSeatKey) {
        result = { ...result, messages: current.messages, seats: current.seats };
      } else if (current) {
        // Pesan berubah sebagian (mis. satu rating/pin/reaksi, atau
        // satu balasan streaming): pakai ulang objek pesan lama yang
        // isinya identik agar bubble lain tidak ikut dirender ulang.
        const prevById = new Map(current.messages.map(m => [m.id, m]));
        result = {
          ...result,
          messages: result.messages.map(m => {
            const prev = prevById.get(m.id);
            return prev && JSON.stringify(prev) === JSON.stringify(m) ? prev : m;
          })
        };
      }
      lastSeatKey = seatKey;
      current = result;
    }
    maybeNotify(result);
    applyTheme(result);
    markSeen(result);
    if (changed) await hooks.afterApply?.();
  }

  async function mutate(route: string, body: object) {
    await api(route, body);
    await refresh();
  }

  // Pembaruan optimistis untuk aksi toggle kecil (rating, pin pesan,
  // reaksi, pin ruang, hapus pesan, pilih pemenang A/B): UI berubah
  // SEKETIKA, server menyusul di latar belakang. Tanpa ini klik
  // terasa lambat karena harus menunggu POST + GET /api/state (di
  // tunnel publik bisa >1 detik). Bila server menolak, keadaan
  // dipaksa dimuat ulang dari server agar tidak menyimpang.
  function patchMessageLocal(id: string, patch: Partial<Message>) {
    if (!current) return;
    current = { ...current, messages: current.messages.map(m => m.id === id ? { ...m, ...patch } : m) };
  }

  function patchRoomLocal(id: string, patch: Partial<Room>) {
    if (!current?.rooms) return;
    current = { ...current, rooms: current.rooms.map(r => r.id === id ? { ...r, ...patch } : r) };
  }

  async function optimistic(route: string, body: object, apply: () => void) {
    apply();
    try {
      await api(route, body);
      await refresh();
    } catch (error) {
      stateSignature = '';
      await refresh().catch(() => { /* keadaan server tetap dimuat polling berikutnya */ });
      throw error;
    }
  }

  // Ganti tema secara optimistis: kelas `dark` dibalik SEKETIKA agar
  // terasa instan, lalu disimpan ke server di latar belakang. Tanpa
  // ini, tema baru berubah setelah POST + GET /api/state selesai
  // (di tunnel publik bisa >1 detik) dan halaman membeku selama
  // render ulang. darkMode dan theme ditulis bersama agar tombol
  // selalu berpengaruh walau tema pernah diatur lewat Pengaturan.
  async function toggleTheme() {
    if (!current) return;
    const target = !(pendingDark ?? effectiveDark(current.settings));
    pendingDark = target;
    document.documentElement.classList.toggle('dark', target);
    persistTheme(target);
    try {
      await mutate('/api/settings', { settings: { darkMode: target, theme: target ? 'dark' : 'light' } });
    } catch (error) {
      pendingDark = null;
      if (current) applyTheme(current);
      throw error;
    }
  }

  async function login(pin: string, totp = '') {
    await api('/api/login', { pin, totp });
    pinRequired = false;
    await refresh();
  }

  // Kunci aplikasi: sesi halaman digugurkan di server + memori
  // halaman dibersihkan, layar PIN tampil lagi. Dipakai tombol
  // Kunci di header (hanya tampil bila PIN diatur).
  async function logout() {
    await api('/api/logout', {});
    await clearAppCaches();
    setPageSession('');
    current = undefined;
    stateSignature = '';
    messageKey = '';
    pinRequired = true;
  }

  function startPolling() {
    // Handler bernama agar bisa dilepas di cleanup — tanpa ini,
    // listener window menumpuk bila startPolling dipanggil ulang.
    const mq = typeof window !== 'undefined' && typeof window.matchMedia === 'function'
      ? window.matchMedia('(prefers-color-scheme: dark)')
      : undefined;
    const onSchemeChange = () => {
      if (current?.settings.theme === 'auto') applyTheme(current);
    };
    mq?.addEventListener('change', onSchemeChange);
    // Deteksi offline (fitur 28): banner + antrean pesan keluar yang
    // otomatis terkirim saat koneksi kembali.
    const onOnline = () => { online = true; void flushOutbox(); };
    const onOffline = () => { online = false; };
    if (typeof window !== 'undefined') {
      window.addEventListener('online', onOnline);
      window.addEventListener('offline', onOffline);
    }
    polling = true;
    void flushOutbox();
    let stopped = false;
    let pollTimer: ReturnType<typeof setTimeout>;
    let pollError = false;
    // SSE (/api/events): server menyiarkan event kecil tiap state
    // berubah; frontend me-refetch state. Selama SSE sehat polling
    // melambat (5 dtk); bila SSE putus/gagal, polling kembali 700 ms
    // sebagai fallback (EventSource menyambung ulang sendiri).
    let sseHealthy = false;
    let sse: EventSource | undefined;
    let sseRefreshTimer: ReturnType<typeof setTimeout>;
    let pollInFlight = false;
    // Nomor urut SSE terakhir yang diterima (kontrak
    // docs/queue-sse-contract.md §6). 0 = belum ada patokan: event
    // pertama sesudah sambung menjadi patokan, bukan perbandingan.
    let lastSseSeq = 0;
    // EventSource yang menerima respons bukan 200 (401 saat PIN belum
    // login, 503 saat pelanggan SSE penuh) ditutup PERMANEN oleh
    // browser — tidak ada sambung-ulang otomatis. Polling memeriksa
    // keadaan CLOSED ini dan menyambung ulang paling cepat tiap 5 dtk,
    // dan hanya sesudah sesi masuk (pinRequired false) agar tidak
    // menghantam 401 berulang selama layar login tampil.
    let sseRetryAt = 0;
    function armPollTimer() {
      clearTimeout(pollTimer);
      pollTimer = setTimeout(poll, document.hidden ? 3000 : (sseHealthy ? 5000 : 700));
    }
    function connectSSE() {
      if (typeof EventSource === 'undefined') return;
      try {
        sse?.close();
        // Sambungan baru: patokan nomor urut diulang dari awal.
        lastSseSeq = 0;
        // EventSource tidak bisa memasang header: id sesi halaman
        // lewat query ?ps= agar SSE ikut terkunci sesudah refresh.
        const ps = getPageSession();
        sse = new EventSource(ps ? `/api/events?ps=${encodeURIComponent(ps)}` : '/api/events');
        sse.onopen = () => { sseHealthy = true; };
        sse.addEventListener('state', (event) => {
          sseHealthy = true;
          clearTimeout(sseRefreshTimer);
          // Nomor urut monotonik: event pertama jadi patokan; nomor
          // lompat atau tanda ketinggalan berarti ada event yang
          // terlewat — refetch segera, jangan tunggu debounce 150 ms.
          // Payload lama tanpa seq diperlakukan seperti biasa.
          let gap = false;
          const raw = (event as MessageEvent | undefined)?.data;
          if (typeof raw === 'string') {
            try {
              const data = JSON.parse(raw) as { seq?: unknown; missed?: unknown };
              if (typeof data.seq === 'number') {
                if (lastSseSeq > 0 && data.seq !== lastSseSeq + 1) gap = true;
                lastSseSeq = data.seq;
              }
              if (data.missed === true) gap = true;
            } catch { /* bukan JSON ber-seq: abaikan */ }
          }
          sseRefreshTimer = setTimeout(() => { void refresh().catch(() => { /* polling fallback menyusul */ }); }, gap ? 0 : 150);
        });
        sse.onerror = () => {
          sseHealthy = false;
          // Kembali ke polling cepat segera (jangan menunggu timer
          // lambat yang sudah terpasang); bila polling sedang jalan,
          // arm berikutnya otomatis memakai interval cepat.
          if (!stopped && !pollInFlight) armPollTimer();
        };
      } catch { sse = undefined; }
    }
    function maybeReconnectSSE() {
      if (stopped || pinRequired) return;
      if (sse && sse.readyState !== 2) return; // 2 = CLOSED
      const now = Date.now();
      if (now < sseRetryAt) return;
      sseRetryAt = now + 5000;
      connectSSE();
    }
    connectSSE();
    async function poll() {
      pollInFlight = true;
      try { await refresh(); pollError = false; }
      catch (error) {
        if (!stopped && !pollError) notify(`Koneksi server terputus: ${errorText(error)}`, true);
        pollError = true;
      } finally { pollInFlight = false; }
      maybeReconnectSSE();
      if (!stopped) armPollTimer();
    }
    void poll();
    return () => {
      stopped = true;
      polling = false;
      clearTimeout(retryTimer);
      sse?.close();
      clearTimeout(sseRefreshTimer);
      clearTimeout(pollTimer);
      clearTimeout(timer);
      clearTimeout(searchTimer);
      mq?.removeEventListener('change', onSchemeChange);
      if (typeof window !== 'undefined') {
        window.removeEventListener('online', onOnline);
        window.removeEventListener('offline', onOffline);
      }
    };
  }

  async function sendMessage(payload: { text: string; replyTo?: string; imageUrl?: string; attachment?: Attachment }) {
    const item: OutboxItem = {
      submissionId: newSubmissionId(),
      text: payload.text,
      ...(current?.activeRoomId ? { roomId: current.activeRoomId } : {}),
      ...(payload.replyTo ? { replyTo: payload.replyTo } : {}),
      ...(payload.imageUrl ? { imageUrl: payload.imageUrl } : {}),
      ...(payload.attachment ? { attachment: payload.attachment } : {}),
    };
    if (!online) {
      saveOutbox([...loadOutbox(), item]);
      notify('Offline — pesan masuk antrean dan akan terkirim saat online kembali.');
      return;
    }
    try {
      await api('/api/message', item);
    } catch (error) {
      if (!temporary(error)) throw error;
      saveOutbox([...loadOutbox(), item]);
      notify('Pesan masuk antrean lokal. Aplikasi akan mencoba lagi.');
      scheduleRetry();
      return;
    }
    // Pesan sudah terkirim; refresh yang gagal tidak boleh dilaporkan
    // sebagai kegagalan kirim (pemanggil bisa mengirim ulang → ganda).
    // Polling berikutnya akan memuat keadaan terbaru.
    await refresh().catch(() => { /* dimuat ulang oleh polling */ });
  }

  let polling = false;
  let retryTimer: ReturnType<typeof setTimeout>;
  function scheduleRetry() {
    if (!polling || !online) return;
    clearTimeout(retryTimer);
    retryTimer = setTimeout(() => void flushOutbox(), 5000);
  }

  let flushing = false;
  async function flushOutbox() {
    if (flushing || !online) return;
    flushing = true;
    try {
      const items = loadOutbox();
      // Simpan ID antrean versi lama sebelum POST pertama.
      if (items.some(i => !i.submissionId)) {
        for (const i of items) i.submissionId ||= newSubmissionId();
        saveOutbox(items);
      }
      let sent = false;
      for (const item of items) {
        if (!online) break;
        if (item.failure) continue;
        const { attempts = 0, failure, ...payload } = item;
        let accepted = false;
        try {
          await api('/api/message', payload);
          accepted = sent = true;
        } catch (error) {
          item.attempts = attempts + 1;
          if (!temporary(error) || item.attempts >= 3) item.failure = errorText(error) || 'Gagal kirim';
        }
        // Pertahankan kiriman lain yang masuk selama menunggu respons.
        const latest = loadOutbox();
        const index = latest.findIndex(i => i.submissionId === item.submissionId);
        if (index < 0) continue;
        if (accepted) latest.splice(index, 1);
        else latest[index] = item;
        saveOutbox(latest);
      }
      const left = loadOutbox();
      if (left.some(i => !i.failure)) scheduleRetry();
      const failed = left.filter(i => i.failure);
      if (failed.length) {
        notify(failed.map(i => `Gagal mengirim “${i.text.slice(0, 60) || i.attachment?.name || 'gambar'}”. ${i.failure}`).join('\n'), true);
      }
      if (sent) await refresh().catch(() => { /* polling */ });
    } catch (error) {
      notify(errorText(error), true);
    } finally {
      flushing = false;
    }
  }

  async function summarizeRoom() {
    if (!current?.activeRoomId) return;
    await api(`/api/rooms/${current.activeRoomId}/summarize`, {});
    notify('Ringkasan diskusi sedang dibuat oleh kursi integrator.');
    await refresh();
  }

  async function activateRoom(id: string) {
    await api(`/api/rooms/${id}/activate`, {});
    await refresh();
  }

  async function createRoom(name: string, seatCodes: string[]) {
    await api('/api/rooms', { name, seatCodes });
    await refresh();
  }

  async function togglePin(message: Message) {
    await optimistic(`/api/message/${message.id}/pin`, {}, () => patchMessageLocal(message.id, { pinned: !message.pinned }));
  }

  async function toggleReact(message: Message, emoji: string) {
    await optimistic(`/api/message/${message.id}/react`, { emoji }, () => {
      const list = [...(message.reactions ?? [])];
      const i = list.findIndex(r => r.emoji === emoji);
      if (i >= 0 && list[i].byOwner) {
        if (list[i].count <= 1) list.splice(i, 1);
        else list[i] = { ...list[i], count: list[i].count - 1, byOwner: false };
      } else if (i >= 0) {
        list[i] = { ...list[i], count: list[i].count + 1, byOwner: true };
      } else {
        list.push({ emoji, count: 1, byOwner: true });
      }
      patchMessageLocal(message.id, { reactions: list });
    });
  }

  async function removeMessage(message: Message) {
    await optimistic(`/api/message/${message.id}/delete`, {}, () => {
      if (!current) return;
      current = { ...current, messages: current.messages.filter(m => m.id !== message.id) };
    });
  }

  async function toggleRoomPin(room: Room) {
    await optimistic(`/api/rooms/${room.id}`, { pinned: !room.pinned }, () => patchRoomLocal(room.id, { pinned: !room.pinned }));
  }

  // --- Panel kerja ruang (fitur omp): todo, checkpoint/rewind, goal/plan/vibe ---
  async function addRoomTodo(roomId: string, text: string) {
    await mutate(`/api/rooms/${roomId}/todos`, { text });
  }

  async function setRoomTodoStatus(roomId: string, todoId: string, status: string) {
    await mutate(`/api/rooms/${roomId}/todos/${todoId}/status`, { status });
  }

  async function deleteRoomTodo(roomId: string, todoId: string) {
    await apiDelete(`/api/rooms/${roomId}/todos/${todoId}`);
    await refresh();
  }

  async function addRoomCheckpoint(roomId: string, label: string) {
    await mutate(`/api/rooms/${roomId}/checkpoint`, { label });
  }

  async function rewindRoom(roomId: string, checkpointId: string) {
    await mutate(`/api/rooms/${roomId}/rewind`, { checkpointId });
  }

  async function setRoomModes(roomId: string, patch: { goal?: string; planMode?: boolean; vibeMode?: boolean }) {
    await optimistic(`/api/rooms/${roomId}`, patch, () => patchRoomLocal(roomId, patch));
  }

  async function saveEdit(id: string, text: string) {
    await mutate(`/api/message/${id}/edit`, { text });
  }

  async function regenerateMessage(message: Message) {
    await mutate(`/api/message/${message.id}/regenerate`, {});
  }

  async function rerunMessage(message: Message) {
    await mutate(`/api/message/${message.id}/rerun`, {});
  }

  async function forkMessage(message: Message) {
    await mutate(`/api/message/${message.id}/fork`, {});
  }

  async function branchMessage(message: Message) {
    await mutate(`/api/message/${message.id}/branch`, {});
  }

  async function switchBranch(roomId: string, branchId: string) {
    await mutate(`/api/rooms/${roomId}/branch`, { branchId });
  }

  async function setMessageTags(message: Message, tags: string[]) {
    await mutate(`/api/message/${message.id}/tags`, { tags });
  }

  async function listScheduled(): Promise<ScheduledMessage[]> {
    const out = await api<{ scheduled: ScheduledMessage[] }>('/api/scheduled');
    return out.scheduled ?? [];
  }

  async function createScheduled(body: object): Promise<ScheduledMessage> {
    return api<ScheduledMessage>('/api/scheduled', body);
  }

  async function updateScheduled(id: string, body: object): Promise<ScheduledMessage> {
    return api<ScheduledMessage>(`/api/scheduled/${id}`, body);
  }

  async function deleteScheduled(id: string) {
    await apiDelete(`/api/scheduled/${id}`);
  }

  // Unggah FormData dengan laporan kemajuan (0-100) lewat XHR; di
  // lingkungan tanpa XHR (tes Node) kembali ke fetch biasa.
  function uploadForm<T>(route: string, body: FormData, onProgress?: (pct: number) => void): Promise<T> {
    if (typeof XMLHttpRequest === 'undefined' || !onProgress) return api<T>(route, body);
    return new Promise<T>((resolve, reject) => {
      const xhr = new XMLHttpRequest();
      xhr.open('POST', route);
      // XHR mentah tidak lewat helper api(): header sesi halaman PIN
      // wajib dipasang manual, kalau tidak server menolak 401
      // "PIN diperlukan" khusus untuk unggahan lampiran.
      const ps = getPageSession();
      if (ps) xhr.setRequestHeader('X-Page-Session', ps);
      xhr.upload.onprogress = event => {
        if (event.lengthComputable) onProgress(Math.round((event.loaded / event.total) * 100));
      };
      xhr.onload = () => {
        let result;
        try { result = JSON.parse(xhr.responseText); } catch { reject(new Error('Respons server tidak valid.')); return; }
        if (xhr.status < 200 || xhr.status >= 300) { reject(new Error(result.error || `HTTP ${xhr.status}`)); return; }
        onProgress(100);
        resolve(result as T);
      };
      xhr.onerror = () => reject(new Error('Unggahan gagal: koneksi terputus.'));
      xhr.timeout = 300_000;
      xhr.ontimeout = () => reject(new Error('Unggahan gagal: batas waktu terlampaui.'));
      xhr.send(body);
    });
  }

  async function uploadImage(file: File, onProgress?: (pct: number) => void): Promise<string> {
    const body = new FormData();
    body.set('image', file);
    const out = await uploadForm<{ imageUrl: string }>('/api/upload-image', body, onProgress);
    return out.imageUrl;
  }

  async function uploadFile(file: File, onProgress?: (pct: number) => void): Promise<Attachment> {
    const body = new FormData();
    body.set('file', file);
    return uploadForm<Attachment>('/api/upload-file', body, onProgress);
  }

  function scheduleSearch(q: string, filters?: SearchFilters) {
    clearTimeout(searchTimer);
    const seq = ++searchSeq;
    const hasFilters = Boolean(filters && (filters.seat || filters.room || filters.from || filters.to || filters.hasImage || filters.includeArchived || filters.tag));
    if (!q && !hasFilters) { serverResults = []; return; }
    searchTimer = setTimeout(async () => {
      try {
        const params = new URLSearchParams({ q });
        if (filters?.seat) params.set('seat', filters.seat);
        if (filters?.room) params.set('room', filters.room);
        if (filters?.from) params.set('from', filters.from);
        if (filters?.to) params.set('to', filters.to);
        if (filters?.hasImage) params.set('hasImage', '1');
        if (filters?.includeArchived) params.set('includeArchived', '1');
        if (filters?.tag) params.set('tag', filters.tag);
        const out = await api<{ results: SearchResult[] }>(`/api/search?${params.toString()}`);
        if (seq === searchSeq) serverResults = out.results;
      } catch { /* pencarian lokal di ruang aktif tetap jalan */ }
    }, 300);
  }

  async function decideApproval(id: string, approved: boolean) {
    await api(`/api/approvals/${id}`, { approved });
    await refresh();
  }

  async function answerQuestion(id: string, answer: string) {
    await api(`/api/questions/${id}`, { answer });
    await refresh();
  }

  function clearSearchResults() {
    clearTimeout(searchTimer);
    searchSeq++;
    serverResults = [];
  }

  // --- Fitur batch 3 ---

  async function rateMessage(message: Message, rating: number) {
    await optimistic(`/api/message/${message.id}/rate`, { rating }, () => patchMessageLocal(message.id, { rating }));
  }

  async function listDocuments(roomId: string): Promise<RoomDocument[]> {
    const out = await api<{ documents: RoomDocument[] }>(`/api/rooms/${roomId}/documents`);
    return out.documents ?? [];
  }

  async function uploadDocument(roomId: string, file: File): Promise<RoomDocument> {
    const form = new FormData();
    form.set('file', file);
    const out = await api<RoomDocument>(`/api/rooms/${roomId}/documents`, form);
    await refresh();
    return out;
  }

  async function deleteDocument(roomId: string, docId: string) {
    await mutate(`/api/rooms/${roomId}/documents/${docId}/delete`, {});
  }

  let rolesCache: RolePreset[] | undefined;
  async function fetchRoles(): Promise<RolePreset[]> {
    if (!rolesCache) {
      const out = await api<{ roles: RolePreset[] }>('/api/roles');
      rolesCache = out.roles ?? [];
    }
    return rolesCache;
  }

  return {
    get current() { return current; },
    get notice() { return notice; },
    get pinRequired() { return pinRequired; },
    get online() { return online; },
    login,
    logout,
    get serverResults() { return serverResults; },
    get activeRoom() { return activeRoom; },
    get roomSeats() { return roomSeats; },
    get pinnedMessages() { return pinnedMessages; },
    get connectionReady() { return connectionReady; },
    notify,
    refresh,
    mutate,
    toggleTheme,
    startPolling,
    sendMessage,
    summarizeRoom,
    activateRoom,
    createRoom,
    togglePin,
    toggleReact,
    removeMessage,
    toggleRoomPin,
    addRoomTodo,
    setRoomTodoStatus,
    deleteRoomTodo,
    addRoomCheckpoint,
    rewindRoom,
    setRoomModes,
    saveEdit,
    regenerateMessage,
    rerunMessage,
    forkMessage,
    branchMessage,
    switchBranch,
    setMessageTags,
    listScheduled,
    createScheduled,
    updateScheduled,
    deleteScheduled,
    uploadImage,
    uploadFile,
    scheduleSearch,
    clearSearchResults,
    decideApproval,
    answerQuestion,
    rateMessage,
    listDocuments,
    uploadDocument,
    deleteDocument,
    fetchRoles,
  };
}

export type Chat = ReturnType<typeof createChat>;
