// Composable unggahan komposer: memegang gambar/file tertunda, status
// sibuk, dan progres unggah. Pola pilih-file yang sama untuk gambar
// dan file (batas ukuran, fungsi unggah, state tujuan berbeda) ada di
// sini; halaman hanya memasang input file dan fokus sesudahnya.

import { errorText } from './api';
import type { Attachment } from './types';

export type UploadHooks = {
  notify: (text: string, error?: boolean) => void;
  onDone?: () => void;
};

type Uploader<T> = (file: File, onProgress: (pct: number) => void) => Promise<T>;

export class Uploads {
  pendingImage = $state('');
  pendingFile = $state<Attachment | null>(null);
  #room = '';
  #ready = new Map<string, { image: string; file: Attachment | null }>();
  #sequence = { image: 0, file: 0 };
  #progress = $state<{ image: number | null; file: number | null }>({ image: null, file: null });
  get uploadingImage() { return this.#progress.image !== null; }
  get uploadingFile() { return this.#progress.file !== null; }
  get progress() { return this.#progress.image ?? this.#progress.file; }

  switchRoom(room: string) {
    if (room === this.#room) return;
    if (this.pendingImage || this.pendingFile) {
      this.#ready.set(this.#room, { image: this.pendingImage, file: this.pendingFile });
    }
    this.#room = room;
    const ready = this.#ready.get(room);
    this.#ready.delete(room);
    this.pendingImage = ready?.image ?? '';
    this.pendingFile = ready?.file ?? null;
    // Abaikan unggahan lama meski pengguna kembali sebelum respons tiba.
    this.#sequence.image++;
    this.#sequence.file++;
    this.#progress = { image: null, file: null };
  }

  async chooseImage(input: HTMLInputElement, upload: Uploader<string>, hooks: UploadHooks) {
    await this.#choose(input, 2 * 1024 * 1024, 'Ukuran gambar maksimal 2 MB.', upload,
      (url) => { this.pendingImage = url; },
      'image', hooks);
  }

  async chooseFile(input: HTMLInputElement, upload: Uploader<Attachment>, hooks: UploadHooks) {
    await this.#choose(input, 10 * 1024 * 1024, 'Ukuran file maksimal 10 MB.', upload,
      (att) => { this.pendingFile = att; },
      'file', hooks);
  }

  async #choose<T>(
    input: HTMLInputElement,
    maxBytes: number,
    tooBig: string,
    upload: Uploader<T>,
    apply: (result: T) => void,
    kind: 'image' | 'file',
    hooks: UploadHooks,
  ) {
    const file = input.files?.[0];
    input.value = '';
    if (!file) return;
    if (file.size > maxBytes) { hooks.notify(tooBig, true); return; }
    const id = ++this.#sequence[kind];
    const current = () => this.#sequence[kind] === id;
    this.#progress[kind] = 0;
    try {
      const result = await upload(file, (pct) => {
        if (current()) this.#progress[kind] = pct;
      });
      if (!current()) return;
      apply(result);
      hooks.onDone?.();
    } catch (error) {
      if (current()) hooks.notify(errorText(error), true);
    } finally {
      if (current()) this.#progress[kind] = null;
    }
  }
}
