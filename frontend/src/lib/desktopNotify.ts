// Notifikasi desktop: banner (Notification API) + bunyi (WebAudio oscillator,
// tanpa file suara eksternal). Dipakai maybeNotify di chat.svelte.ts untuk
// tiga kejadian: kursi selesai membalas, kursi error, persetujuan menunggu.
// Pemicu ikut refresh() yang sudah digerakkan SSE /api/events + polling
// fallback; modul ini tidak membuat polling baru.
//
// Saklar + izin disimpan lokal (localStorage musehood-notify, bawaan mati):
// izin Notification bersifat per-browser/per-perangkat — menyimpannya di
// settings server akan salah, karena perangkat lain tidak punya izin yang
// sama. Pola ini sama dengan saklar notifikasi yang sudah ada sebelumnya;
// yang baru di sini hanya bunyi dan dua pemicu tambahan (error, persetujuan).

export const NOTIFY_KEY = 'musehood-notify';

export type AlertKind = 'done' | 'error' | 'approval';

// Nada per jenis, dua ketuk tiap jenis agar mudah dibedakan tanpa melihat
// layar: selesai naik dua nada, error turun dua nada rendah, persetujuan
// dua ketuk nada tengah yang sama.
const TONES: Record<AlertKind, { freq: number; at: number; dur: number }[]> = {
  done: [
    { freq: 660, at: 0, dur: 0.12 },
    { freq: 880, at: 0.14, dur: 0.2 },
  ],
  error: [
    { freq: 330, at: 0, dur: 0.2 },
    { freq: 220, at: 0.22, dur: 0.3 },
  ],
  approval: [
    { freq: 523, at: 0, dur: 0.1 },
    { freq: 523, at: 0.16, dur: 0.1 },
  ],
};

export function notificationsEnabled(): boolean {
  try {
    return localStorage.getItem(NOTIFY_KEY) === '1' && typeof Notification !== 'undefined' && Notification.permission === 'granted';
  } catch {
    return false;
  }
}

// Benar bila pengguna sedang melihat tab ini: terlihat dan fokus.
// Bila tab tersembunyi atau jendela tidak fokus, banner + bunyi boleh jalan.
export function tabInView(): boolean {
  try {
    if (typeof document === 'undefined') return false;
    if (document.hidden) return false;
    return typeof document.hasFocus !== 'function' || document.hasFocus();
  } catch {
    return false;
  }
}

export function playAlertTone(kind: AlertKind): void {
  try {
    const AC = globalThis.AudioContext;
    if (typeof AC === 'undefined') return;
    const ctx = new AC();
    if (ctx.state === 'suspended' && typeof ctx.resume === 'function') void ctx.resume();
    const notes = TONES[kind] ?? TONES.done;
    const t0 = ctx.currentTime + 0.02;
    for (const note of notes) {
      const osc = ctx.createOscillator();
      const gain = ctx.createGain();
      osc.type = 'sine';
      osc.frequency.setValueAtTime(note.freq, t0 + note.at);
      gain.gain.setValueAtTime(0.0001, t0 + note.at);
      gain.gain.exponentialRampToValueAtTime(0.15, t0 + note.at + 0.02);
      gain.gain.exponentialRampToValueAtTime(0.0001, t0 + note.at + note.dur);
      osc.connect(gain);
      gain.connect(ctx.destination);
      osc.start(t0 + note.at);
      osc.stop(t0 + note.at + note.dur + 0.05);
    }
  } catch {
    // Bunyi opsional: gagal bunyi tidak boleh mengganggu chat.
  }
}

// Banner + bunyi untuk satu kejadian. Mengembalikan false bila tidak ada
// yang ditampilkan (tab sedang dilihat, atau saklar/izin mati). Banner
// yang gagal dibuat (mis. izin dicabut sesudah saklar nyala) tidak
// membatalkan bunyi.
export function showDesktopAlert(kind: AlertKind, title: string, body: string, tag: string): boolean {
  if (tabInView() || !notificationsEnabled()) return false;
  playAlertTone(kind);
  try {
    new Notification(title, { body, tag });
  } catch {
    // Banner tidak tersedia; bunyi sudah jalan.
  }
  return true;
}
