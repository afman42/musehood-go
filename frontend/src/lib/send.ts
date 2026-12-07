// Rencana kirim pesan: logika murni di balik send() halaman.
// planSend memutuskan apa yang terjadi untuk satu submit composer —
// abaikan (kosong/sedang kirim) atau kirim payload.
// Halaman yang menjalankan efek DOM-nya (scroll, fokus, toast).

import type { Attachment } from './types';

export type SendPayload = {
  text: string;
  replyTo?: string;
  imageUrl?: string;
  attachment?: Attachment;
  templateId?: string;
  author?: string;
};

export type SendPlan = { kind: 'ignore' } | { kind: 'send'; payload: SendPayload };

export type SendInput = {
  text: string;
  submitting: boolean;
  pendingImage: string;
  pendingFile: Attachment | null;
  replyToId?: string;
  selectedTemplate: string;
  author: string;
};

export function planSend(input: SendInput): SendPlan {
  if ((!input.text.trim() && !input.pendingImage && !input.pendingFile) || input.submitting) {
    return { kind: 'ignore' };
  }
  const outgoing = input.text.trim();
  return {
    kind: 'send',
    payload: {
      text: outgoing,
      ...(input.replyToId ? { replyTo: input.replyToId } : {}),
      ...(input.pendingImage ? { imageUrl: input.pendingImage } : {}),
      ...(input.pendingFile ? { attachment: input.pendingFile } : {}),
      ...(input.selectedTemplate ? { templateId: input.selectedTemplate } : {}),
      ...(input.author ? { author: input.author } : {}),
    },
  };
}
