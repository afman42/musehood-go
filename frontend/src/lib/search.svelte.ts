// Composable pencarian pesan dalam ruang: memegang keadaan bilah
// pencarian (terbuka, kata kunci, filter, posisi hasil) dan daftar
// hasil turunan dari pesan ruang aktif. Halaman mengurus fokus dan
// sorotan DOM; langkah antar-hasil dihitung di sini.

import { emptySearchFilters, type Message, type SearchFilters } from './types';

export class MessageSearch {
  open = $state(false);
  #query = $state('');
  get query() { return this.#query; }
  set query(value: string) {
    if (value !== this.#query) this.matchIndex = 0;
    this.#query = value;
  }
  filters = $state<SearchFilters>(emptySearchFilters());
  #position = $state(0);
  get matchIndex() { return Math.max(0, Math.min(this.#position, this.matches.length - 1)); }
  set matchIndex(value: number) { this.#position = value; }
  #getMessages: () => Message[];

  constructor(getMessages: () => Message[]) {
    this.#getMessages = getMessages;
  }

  matches = $derived.by(() => {
    const q = this.query.trim().toLowerCase();
    return q ? this.#getMessages().filter((m) => m.text.toLowerCase().includes(q)) : [];
  });

  toggle(clearResults: () => void) {
    this.open = !this.open;
    this.query = '';
    this.matchIndex = 0;
    clearResults();
  }

  // Langkah ke hasil berikutnya/sebelumnya (memutar di ujung daftar).
  // Mengembalikan id pesan tujuan, atau null bila tidak ada hasil.
  step(direction: 1 | -1): string | null {
    const list = this.matches;
    if (!list.length) return null;
    this.matchIndex = (this.matchIndex + direction + list.length) % list.length;
    return list[this.matchIndex].id;
  }
}
