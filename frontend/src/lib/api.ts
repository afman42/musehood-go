import type { GatewayProtocol } from './types';

export const protocolLabels: Record<GatewayProtocol, string> = {
  'openai': 'OpenAI — Chat Completions',
  'openai-responses': 'OpenAI — Responses',
  'anthropic': 'Anthropic — Messages',
  'gemini': 'Google Gemini',
  'ollama': 'Ollama (lokal)',
};

// Id sesi halaman PIN: hanya hidup di memori JS halaman ini (tidak
// pernah disimpan ke localStorage/sessionStorage/cookie), dikirim
// sebagai header X-Page-Session. Refresh/muat ulang penuh
// menghilangkannya → server menolak 401 → halaman terkunci lagi;
// navigasi SPA di dalam aplikasi tetap terbuka.
let pageSession = '';

export function setPageSession(id: string) {
  pageSession = id;
}

export function getPageSession(): string {
  return pageSession;
}

// withPageSession menambahkan ?ps= ke URL konten pengguna (gambar di
// chat, lampiran, avatar) agar <img> dan tautan unduh yang tidak bisa
// mengirim header tetap lolos gate sesi halaman sesudah login (Fix 1).
// Sebelum login pageSession kosong dan URL dibiarkan apa adanya.
export function withPageSession(url: string): string {
  if (!pageSession || !url.startsWith('/')) return url;
  const sep = url.includes('?') ? '&' : '?';
  return `${url}${sep}ps=${encodeURIComponent(pageSession)}`;
}

// clearAppCaches menghapus Cache Storage service worker (termasuk
// salinan /api/state untuk offline) saat logout/kunci, agar data
// terakhir tidak tertinggal di perangkat sesudah sesi berakhir.
export async function clearAppCaches(): Promise<void> {
  try {
    if ('caches' in window) {
      const keys = await caches.keys();
      await Promise.all(keys.map((key) => caches.delete(key)));
    }
  } catch { /* cache opsional */ }
}

function authHeaders(extra?: Record<string, string>): Record<string, string> | undefined {
  const headers: Record<string, string> = { ...extra };
  if (pageSession) headers['X-Page-Session'] = pageSession;
  return Object.keys(headers).length ? headers : undefined;
}

// Batas waktu per panggilan API: tanpa ini fetch yang menggantung
// membiarkan UI menunggu selamanya. Unggahan berkas besar memakai
// XHR sendiri (uploads.svelte.ts) dengan timeout-nya sendiri.
const API_TIMEOUT_MS = 60_000;

export class HttpError extends Error {
  readonly status: number;
  constructor(status: number, message: string) {
    super(message);
    this.status = status;
  }
}

export async function api<T = unknown>(route: string, body?: object | FormData): Promise<T> {
  const multipart = body instanceof FormData;
  const headers = body === undefined || multipart ? authHeaders() : authHeaders({ 'Content-Type': 'application/json' });
  const signal = AbortSignal.timeout(API_TIMEOUT_MS);
  const response = await fetch(route, body === undefined
    ? { cache: 'no-store', signal, ...(headers ? { headers } : {}) }
    : { method: 'POST', body: multipart ? body : JSON.stringify(body), headers, signal });
  let result;
  try { result = await response.json(); }
  catch {
    if (!response.ok) throw new HttpError(response.status, `HTTP ${response.status}`);
    throw new Error('Respons server tidak valid.');
  }
  if (!response.ok) throw new HttpError(response.status, result?.error || `HTTP ${response.status}`);
  // Respons login/pasang PIN membawa id sesi halaman baru.
  if (typeof result?.pageSession === 'string' && result.pageSession) {
    pageSession = result.pageSession;
  }
  return result as T;
}

export async function apiDelete<T = unknown>(route: string): Promise<T> {
  const headers = authHeaders();
  const response = await fetch(route, { method: 'DELETE', cache: 'no-store', signal: AbortSignal.timeout(API_TIMEOUT_MS), ...(headers ? { headers } : {}) });
  let result;
  try { result = await response.json(); }
  catch { throw new Error('Respons server tidak valid.'); }
  if (!response.ok) throw new Error(result?.error || `HTTP ${response.status}`);
  return result as T;
}

// downloadExport mengunduh hasil /api/export lewat fetch (membawa
// header sesi halaman) lalu menyimpannya sebagai berkas. window.open
// tidak bisa membawa header X-Page-Session sehingga ekspor selalu
// 401 saat PIN aktif.
export async function downloadExport(route: string): Promise<void> {
  const headers = authHeaders();
  const response = await fetch(route, { cache: 'no-store', signal: AbortSignal.timeout(API_TIMEOUT_MS), ...(headers ? { headers } : {}) });
  if (!response.ok) {
    let message = `HTTP ${response.status}`;
    try {
      const result = await response.json();
      if (result?.error) message = result.error;
    } catch { /* badan bukan JSON: pakai status */ }
    throw new Error(message);
  }
  const disposition = response.headers.get('Content-Disposition') || '';
  const match = disposition.match(/filename="?([^";]+)"?/i);
  const filename = match ? match[1] : 'musehood-export';
  const blob = await response.blob();
  const url = URL.createObjectURL(blob);
  const anchor = document.createElement('a');
  anchor.href = url;
  anchor.download = filename;
  document.body.appendChild(anchor);
  anchor.click();
  anchor.remove();
  setTimeout(() => URL.revokeObjectURL(url), 10_000);
}

export function errorText(error: unknown): string {
  return error instanceof Error ? error.message : String(error);
}

export function dismissBackdrop(event: MouseEvent, dialog: HTMLDialogElement) {
  if (event.target !== dialog) return;
  const { left, right, top, bottom } = dialog.getBoundingClientRect();
  if (event.clientX < left || event.clientX > right || event.clientY < top || event.clientY > bottom) dialog.close();
}
