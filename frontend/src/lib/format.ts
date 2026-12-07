import type { Attachment, Message, MessageSource, Seat } from './types';

// Status titik kursi dari kesehatan provider+model terakhir (server
// mengisi seat.health): ok = hijau, bad = merah, unknown = abu (belum dicek).
export type SeatHealthState = 'ok' | 'bad' | 'unknown';

export function seatHealthState(seat: Seat): SeatHealthState {
  if (!seat.health) return 'unknown';
  return seat.health.ok ? 'ok' : 'bad';
}

export function seatHealthTitle(seat: Seat): string {
  const state = seatHealthState(seat);
  if (state === 'unknown') return 'Belum dicek';
  if (state === 'bad') return `Bermasalah: ${seat.health?.error || 'cek terakhir gagal'}`;
  const at = seat.health?.checkedAt ? new Date(seat.health.checkedAt) : null;
  if (!at || Number.isNaN(at.getTime())) return 'Sehat';
  const hh = String(at.getHours()).padStart(2, '0');
  const mm = String(at.getMinutes()).padStart(2, '0');
  return `Sehat — dicek ${hh}:${mm}`;
}

export function humanSize(size: number): string {
  if (size < 1024) return `${size} B`;
  if (size < 1024 * 1024) return `${(size / 1024).toFixed(1)} KB`;
  if (size < 1024 * 1024 * 1024) return `${(size / (1024 * 1024)).toFixed(1)} MB`;
  return `${(size / (1024 * 1024 * 1024)).toFixed(1)} GB`;
}

export function isImageAttachment(att: Attachment): boolean {
  return att.mime.startsWith('image/');
}

// Nama tampil pengirim pesan: nama peserta (atau pemilik) untuk pesan
// pemilik, nama kursi untuk pesan kursi.
export function messageAuthorName(message: Message, ownerName: string, seats: Seat[]): string {
  if (message.authorType === 'owner') return message.author || ownerName || '';
  return seats.find(s => s.code === message.seat)?.name ?? message.seat ?? '';
}

export function attachmentLabel(message: Message): string {
  if (message.text) return message.text;
  if (message.imageUrl) return '[gambar]';
  if (message.attachment) return `[lampiran: ${message.attachment.name}]`;
  return '';
}

// Sorot kemunculan kata kunci pencarian di dalam teks (untuk <mark>).
export function highlightParts(value: string, query: string): Array<string | { hit: string }> {
  const q = query.trim().toLowerCase();
  if (!q || !value.toLowerCase().includes(q)) return [value];
  const parts: Array<string | { hit: string }> = [];
  let rest = value;
  let lower = rest.toLowerCase();
  while (true) {
    const at = lower.indexOf(q);
    if (at < 0) { parts.push(rest); break; }
    parts.push(rest.slice(0, at), { hit: rest.slice(at, at + q.length) });
    rest = rest.slice(at + q.length);
    lower = rest.toLowerCase();
  }
  return parts;
}

export type MentionSegment = { text: string; seat?: Seat };

// Pecah teks pesan menjadi segmen biasa dan segmen mention (@Nama/@KODE
// kursi yang dikenal). "@" hanya dihitung bila tidak menempel pada kata
// sebelumnya (mis. email) dan nama tidak diikuti karakter kata lain.
export function splitMentions(text: string, seats: Seat[]): MentionSegment[] {
  if (!text || seats.length === 0) return [{ text }];
  const candidates: Array<{ label: string; seat: Seat }> = [];
  for (const seat of seats) {
    if (seat.name) candidates.push({ label: seat.name, seat });
    if (seat.code && seat.code !== seat.name) candidates.push({ label: seat.code, seat });
  }
  candidates.sort((a, b) => b.label.length - a.label.length);
  const isWord = (ch: string | undefined) => ch !== undefined && /[\p{L}\p{N}_-]/u.test(ch);
  const segments: MentionSegment[] = [];
  let plain = '';
  let i = 0;
  while (i < text.length) {
    if (text[i] === '@' && !isWord(text[i - 1])) {
      const rest = text.slice(i + 1);
      const lower = rest.toLowerCase();
      const hit = candidates.find(c => lower.startsWith(c.label.toLowerCase()) && !isWord(rest[c.label.length]));
      if (hit) {
        if (plain) { segments.push({ text: plain }); plain = ''; }
        segments.push({ text: text.slice(i, i + 1 + hit.label.length), seat: hit.seat });
        i += 1 + hit.label.length;
        continue;
      }
    }
    plain += text[i];
    i += 1;
  }
  if (plain) segments.push({ text: plain });
  return segments.length ? segments : [{ text }];
}

// Label chip sumber dokumen di balasan kursi: "nama-dokumen #nomor".
// Dipakai MessageBubble dan penampil potongan agar tulisannya sama.
export function formatSourceLabel(source: MessageSource): string {
  return `${source.docName} #${source.chunk}`;
}

// Keterangan sumber untuk tooltip chip: cara potongan itu terverifikasi.
export function sourceKindTitle(source: MessageSource): string {
  if (source.kind === 'kutipan') return `Dikutip kata per kata dari ${formatSourceLabel(source)} (skor ${source.score}) — klik untuk melihat potongan`;
  return `Disitasi kursi dari ${formatSourceLabel(source)} (skor ${source.score}) — klik untuk melihat potongan`;
}
