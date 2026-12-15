// Composable draft per ruang: memegang teks komposer dan menyinkronkannya
// dengan localStorage. Satu $effect mengurus dua arah — saat ruang
// berganti draft ruang baru dimuat, saat teks berubah draft disimpan.
// Satu effect (bukan dua) agar urutan muat/simpan tidak bergantung pada
// urutan flush antar-effect: teks ruang lama tidak bisa tersimpan ke
// draft ruang baru.

import { loadDraft, saveDraft } from './draft';

export class DraftSync {
  #text = $state('');
  revision = 0;
  get text() { return this.#text; }
  set text(value: string) {
    if (this.#text !== value) this.revision++;
    this.#text = value;
  }
  #roomId = '';

  // Dipanggil effect tiap ruang aktif atau teks berubah. Ruang baru:
  // muat draftnya dan berhenti (perubahan teks memicu effect lagi
  // untuk menyimpan). Ruang sama: simpan teks sekarang.
  sync(roomId: string) {
    if (!roomId) return;
    if (roomId !== this.#roomId) {
      this.#roomId = roomId;
      this.text = loadDraft(roomId);
      return;
    }
    saveDraft(roomId, this.text);
  }
}

export function createDraftSync(getRoomId: () => string): DraftSync {
  const draft = new DraftSync();
  $effect(() => {
    draft.sync(getRoomId());
  });
  return draft;
}
