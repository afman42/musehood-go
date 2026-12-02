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
  uploadingImage = $state(false);
  uploadingFile = $state(false);
  progress = $state<number | null>(null);

  async chooseImage(input: HTMLInputElement, upload: Uploader<string>, hooks: UploadHooks) {
    await this.#choose(input, 2 * 1024 * 1024, 'Ukuran gambar maksimal 2 MB.', upload,
      (url) => { this.pendingImage = url; },
      (busy) => { this.uploadingImage = busy; }, hooks);
  }

  async chooseFile(input: HTMLInputElement, upload: Uploader<Attachment>, hooks: UploadHooks) {
    await this.#choose(input, 10 * 1024 * 1024, 'Ukuran file maksimal 10 MB.', upload,
      (att) => { this.pendingFile = att; },
      (busy) => { this.uploadingFile = busy; }, hooks);
  }

  async #choose<T>(
    input: HTMLInputElement,
    maxBytes: number,
    tooBig: string,
    upload: Uploader<T>,
    apply: (result: T) => void,
    setBusy: (busy: boolean) => void,
    hooks: UploadHooks,
  ) {
    const file = input.files?.[0];
    input.value = '';
    if (!file) return;
    if (file.size > maxBytes) { hooks.notify(tooBig, true); return; }
    setBusy(true);
    this.progress = 0;
    try {
      apply(await upload(file, (pct) => { this.progress = pct; }));
      hooks.onDone?.();
    } catch (error) { hooks.notify(errorText(error), true); }
    finally { setBusy(false); this.progress = null; }
  }
}
