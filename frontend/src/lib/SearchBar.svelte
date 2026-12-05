<script lang="ts">
  import { downloadExport, errorText } from './api';
  import { t } from './i18n.svelte';
  import { emptySearchFilters, type Room, type SearchFilters, type SearchResult, type Seat } from './types';

  let { query = $bindable(''), filters = $bindable(emptySearchFilters()), seats = [], rooms = [], matchCount, matchIndex, serverResults, onInput, onPrev, onNext, onClose, onJumpResult }: {
    query?: string;
    filters?: SearchFilters;
    seats?: Seat[];
    rooms?: Room[];
    matchCount: number;
    matchIndex: number;
    serverResults: SearchResult[];
    onInput: () => void;
    onPrev: () => void;
    onNext: () => void;
    onClose: () => void;
    onJumpResult: (result: SearchResult) => void;
  } = $props();

  const filterActive = $derived(Boolean(filters.seat || filters.room || filters.from || filters.to || filters.hasImage || filters.includeArchived || filters.tag));

  function clearFilters() {
    filters = emptySearchFilters();
    onInput();
  }

  // Ekspor per topik: parameter yang sama dengan pencarian server.
  async function exportResults(format: string) {
    const params = new URLSearchParams({ format, q: query.trim() });
    if (filters.seat) params.set('seat', filters.seat);
    if (filters.room) params.set('room', filters.room);
    if (filters.from) params.set('from', filters.from);
    if (filters.to) params.set('to', filters.to);
    if (filters.hasImage) params.set('hasImage', '1');
    if (filters.includeArchived) params.set('includeArchived', '1');
    if (filters.tag) params.set('tag', filters.tag);
    try {
      await downloadExport(`/api/export?${params.toString()}`);
    } catch (error) {
      window.alert(errorText(error));
    }
  }

  let searchInput = $state<HTMLInputElement>();

  export function focus() {
    searchInput?.focus();
  }
</script>

<div class="search-bar" role="search">
  <input bind:this={searchInput} bind:value={query} type="search" placeholder={t('search')} aria-label="Cari pesan" oninput={onInput}>
  <span class="search-count" aria-live="polite">{query.trim() ? `${matchCount ? matchIndex + 1 : 0}/${matchCount}` : ''}</span>
  <button class="icon-button" type="button" aria-label="Hasil sebelumnya" title="Sebelumnya" disabled={!matchCount} onclick={onPrev}>↑</button>
  <button class="icon-button" type="button" aria-label="Hasil berikutnya" title="Berikutnya" disabled={!matchCount} onclick={onNext}>↓</button>
  <button class="icon-button" type="button" aria-label="Tutup pencarian" title="Tutup" onclick={onClose}>✕</button>
</div>
<details class="search-filters" open={filterActive}>
  <summary>{t('filters')}{filterActive ? ' (aktif)' : ''}</summary>
  <div class="search-filter-grid">
    <label>Pengirim
      <select aria-label="Filter pengirim" bind:value={filters.seat} onchange={onInput}>
        <option value="">Semua</option>
        <option value="owner">Pemilik</option>
        {#each seats as seat (seat.code)}<option value={seat.code}>{seat.name}</option>{/each}
      </select>
    </label>
    <label>Ruang
      <select aria-label="Filter ruang" bind:value={filters.room} onchange={onInput}>
        <option value="">{t('allRooms')}</option>
        {#each rooms as room (room.id)}<option value={room.id}>{room.name}</option>{/each}
      </select>
    </label>
    <label>Dari tanggal<input aria-label="Dari tanggal" type="date" bind:value={filters.from} onchange={onInput}></label>
    <label>Sampai tanggal<input aria-label="Sampai tanggal" type="date" bind:value={filters.to} onchange={onInput}></label>
    <label class="check-label"><input type="checkbox" bind:checked={filters.hasImage} onchange={onInput}> {t('hasImage')}</label>
    <label class="check-label"><input type="checkbox" bind:checked={filters.includeArchived} onchange={onInput}> Sertakan arsip</label>
    <label>{t('tagFilter')}<input aria-label="Filter tag" type="text" placeholder="mis. penting" bind:value={filters.tag} onchange={onInput}></label>
    {#if filterActive}<button class="text-button" type="button" onclick={clearFilters}>{t('clearFilters')}</button>{/if}
  </div>
</details>
{#if serverResults.length}
  <div class="search-export-actions">
    <button class="text-button" type="button" onclick={() => exportResults('pdf')}>Ekspor hasil (PDF)</button>
    <button class="text-button" type="button" onclick={() => exportResults('md')}>Ekspor hasil (Markdown)</button>
  </div>
  <div class="search-results" aria-label="Hasil pencarian semua ruang">
    {#each serverResults as result (result.id)}
      <button class="search-result" type="button" onclick={() => onJumpResult(result)}>
        <span class="search-result-room">{result.roomName}</span>
        <span class="search-result-text"><strong>{result.author}:</strong> {result.text.slice(0, 120)}{result.text.length > 120 ? '…' : ''}</span>
      </button>
    {/each}
  </div>
{/if}
