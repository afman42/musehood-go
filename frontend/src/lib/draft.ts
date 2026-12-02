// Draft pesan otomatis per ruang, disimpan di localStorage agar teks
// yang belum terkirim tidak hilang saat pindah ruang atau muat ulang.
// Kegagalan storage (mode privat, kuota) diabaikan diam-diam.

const DRAFT_KEY = 'musehood-draft-';

export function loadDraft(roomId: string): string {
  try { return localStorage.getItem(DRAFT_KEY + roomId) ?? ''; } catch { return ''; }
}

export function saveDraft(roomId: string, text: string): void {
  try {
    if (text) localStorage.setItem(DRAFT_KEY + roomId, text);
    else localStorage.removeItem(DRAFT_KEY + roomId);
  } catch { /* abaikan */ }
}
