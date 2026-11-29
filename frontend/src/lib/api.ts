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

function authHeaders(extra?: Record<string, string>): Record<string, string> | undefined {
  const headers: Record<string, string> = { ...extra };
  if (pageSession) headers['X-Page-Session'] = pageSession;
  return Object.keys(headers).length ? headers : undefined;
}

export async function api<T = unknown>(route: string, body?: object | FormData): Promise<T> {
  const multipart = body instanceof FormData;
  const headers = body === undefined || multipart ? authHeaders() : authHeaders({ 'Content-Type': 'application/json' });
  const response = await fetch(route, body === undefined
    ? { cache: 'no-store', ...(headers ? { headers } : {}) }
    : { method: 'POST', body: multipart ? body : JSON.stringify(body), headers });
  let result;
  try { result = await response.json(); }
  catch { throw new Error('Respons server tidak valid.'); }
  if (!response.ok) throw new Error(result.error || `HTTP ${response.status}`);
  // Respons login/pasang PIN membawa id sesi halaman baru.
  if (typeof result?.pageSession === 'string' && result.pageSession) {
    pageSession = result.pageSession;
  }
  return result as T;
}

export async function apiDelete<T = unknown>(route: string): Promise<T> {
  const headers = authHeaders();
  const response = await fetch(route, { method: 'DELETE', cache: 'no-store', ...(headers ? { headers } : {}) });
  let result;
  try { result = await response.json(); }
  catch { throw new Error('Respons server tidak valid.'); }
  if (!response.ok) throw new Error(result.error || `HTTP ${response.status}`);
  return result as T;
}

export function errorText(error: unknown): string {
  return error instanceof Error ? error.message : String(error);
}

export function dismissBackdrop(event: MouseEvent, dialog: HTMLDialogElement) {
  if (event.target !== dialog) return;
  const { left, right, top, bottom } = dialog.getBoundingClientRect();
  if (event.clientX < left || event.clientX > right || event.clientY < top || event.clientY > bottom) dialog.close();
}
