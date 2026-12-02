// Muatan dialog malas: indikator spinner saat chunk dialog diunduh,
// dan prefetch chunk saat browser idle agar klik pertama instan.

// DialogLoading menahan nama dialog yang sedang dimuat. Spinner hanya
// tampil bila muatan melewati 150 ms agar buka-ulang yang sudah hangat
// tidak berkedip (chunk Pengaturan 82 KB bisa >1 detik lewat tunnel).
export class DialogLoading {
  name = $state<string | null>(null);
  #timer: ReturnType<typeof setTimeout> | undefined;

  async run<T>(name: string, load: () => Promise<T>): Promise<T> {
    this.#timer = setTimeout(() => { this.name = name; }, 150);
    try {
      return await load();
    } finally {
      clearTimeout(this.#timer);
      this.name = null;
    }
  }
}

// prefetchDialogs mengunduh chunk dialog malas saat browser idle agar
// klik pertama instan, tanpa membebani muatan awal (bukan preload di
// index.html). Hanya modulnya yang diunduh — komponen tidak
// di-instantiate, jadi tidak ada fetch/API yang terpicu sebelum dialog
// benar-benar dibuka.
export function prefetchDialogs() {
  const conn = (navigator as { connection?: { saveData?: boolean } }).connection;
  if (conn?.saveData) return;
  void import('./Settings.svelte').catch(() => {});
  void import('./MentionDialog.svelte').catch(() => {});
  void import('./SeatInfoDialog.svelte').catch(() => {});
  void import('./ScheduleDialog.svelte').catch(() => {});
  void import('./DebateDialog.svelte').catch(() => {});
  void import('./ABTestDialog.svelte').catch(() => {});
  void import('./ShortcutHelpDialog.svelte').catch(() => {});
  void import('./RoomDialog.svelte').catch(() => {});
}
