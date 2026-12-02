// Rencana kirim pesan: logika murni di balik send() halaman.
// planSend memutuskan apa yang terjadi untuk satu submit composer —
// abaikan (kosong/sedang kirim), tampilkan bantuan lokal (/bantu),
// minta argumen (perintah /slash tanpa teks), atau kirim payload.
// Halaman yang menjalankan efek DOM-nya (scroll, fokus, toast).

import { parseSlashCommand, slashMessageText } from './slash.ts';
import type { Attachment, Seat } from './types';

export type SendPayload = {
  text: string;
  replyTo?: string;
  imageUrl?: string;
  attachment?: Attachment;
  templateId?: string;
  author?: string;
};

export type SendPlan =
  | { kind: 'ignore' }
  | { kind: 'localHelp' }
  | { kind: 'needsArg'; command: string }
  | { kind: 'send'; payload: SendPayload };

export type SendInput = {
  text: string;
  submitting: boolean;
  pendingImage: string;
  pendingFile: Attachment | null;
  replyToId?: string;
  selectedTemplate: string;
  author: string;
  seats: Seat[];
  integratorSeatCode?: string;
};

export function planSend(input: SendInput): SendPlan {
  if ((!input.text.trim() && !input.pendingImage && !input.pendingFile) || input.submitting) {
    return { kind: 'ignore' };
  }
  // Perintah /slash (fitur 34): ubah menjadi pesan pemilik biasa.
  // Hanya bila tidak ada lampiran.
  let outgoing = input.text.trim();
  if (!input.pendingImage && !input.pendingFile) {
    const parsed = parseSlashCommand(outgoing);
    if (parsed) {
      if (parsed.command === 'bantu') return { kind: 'localHelp' };
      const integrator = input.seats.find((s) => s.code === (input.integratorSeatCode || 'MUSE')) ?? input.seats[0];
      const coder = input.seats.find((s) => s.rolePreset === 'coder') ?? integrator;
      const transformed = slashMessageText(parsed, integrator?.name ?? 'Muse', coder?.name ?? integrator?.name ?? 'Muse');
      if (transformed === null) return { kind: 'needsArg', command: parsed.command };
      outgoing = transformed;
    }
  }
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
