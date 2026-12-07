<script lang="ts">
  import { api, downloadExport, errorText } from './api';
  import type { EventLogEntry, State } from './types';

  let { current, refresh, notify }: {
    current: State | undefined;
    refresh: () => Promise<void>;
    notify: (message: string, error?: boolean) => void;
  } = $props();

  let entries = $state<EventLogEntry[]>([]);
  let total = $state(0);
  let kindFilter = $state('');
  let seatFilter = $state('');
  let levelFilter = $state('');
  let searchQuery = $state('');
  let limitChoice = $state(100);
  let offset = $state(0);
  let toggleBusy = $state(false);
  let exportBusy = $state(false);
  let searchTimer: ReturnType<typeof setTimeout> | undefined;
  // Pilihan filter kursi diambil dari entri yang sedang tampil.
  const seatOptions = $derived([...new Map(entries.filter((e) => e.seatCode).map((e) => [e.seatCode, e.seatName ?? e.seatCode])).entries()]);
  const kindOptions = ['tool', 'seat', 'provider', 'provider_retry', 'message', 'schedule', 'telegram', 'git', 'approval', 'backup', 'system'];
  const levelOptions = [
    { value: '', label: 'Semua level' },
    { value: 'info', label: 'Info' },
    { value: 'warn', label: 'Peringatan' },
    { value: 'error', label: 'Error' }
  ];
  const limitOptions = [10, 25, 50, 100, 250, 500];
  // Penjaga muatan sekali jalan: sengaja NON-reaktif (pola
  // SettingsToolLog) agar $effect di bawah tidak berlangganan
  // variabel yang ditulisnya sendiri.
  let loaded = false;
  // Nomor urut muatan: jawaban dari muatan lama yang selesai belakangan
  // dibuang, agar saringan yang diubah cepat tidak tertimpa hasil usang.
  let loadSeq = 0;

  function filterParams() {
    const params = new URLSearchParams({ limit: String(limitChoice), offset: String(offset) });
    if (kindFilter) params.set('kind', kindFilter);
    if (seatFilter) params.set('seat', seatFilter);
    if (levelFilter) params.set('level', levelFilter);
    if (searchQuery.trim()) params.set('q', searchQuery.trim());
    return params;
  }

  async function load() {
    const seq = ++loadSeq;
    try {
      const result = await api<{ entries: EventLogEntry[]; total: number }>(`/api/event-log?${filterParams()}`);
      if (seq !== loadSeq) return;
      entries = result.entries ?? [];
      total = result.total ?? entries.length;
      loaded = true;
    } catch (error) {
      if (seq !== loadSeq) return;
      notify(errorText(error), true);
    }
  }

  $effect(() => {
    if (!loaded) void load();
  });

  // Dipanggil Settings.open() agar log selalu segar saat dialog dibuka.
  export function reload() {
    offset = 0;
    loaded = false;
    void load();
  }

  function refilter() {
    offset = 0;
    void load();
  }

  function onSearchInput() {
    clearTimeout(searchTimer);
    searchTimer = setTimeout(() => { offset = 0; void load(); }, 300);
  }

  function prevPage() {
    offset = Math.max(0, offset - limitChoice);
    void load();
  }

  function nextPage() {
    if (offset + entries.length < total) {
      offset += limitChoice;
      void load();
    }
  }

  async function exportLog(format: 'jsonl' | 'csv') {
    exportBusy = true;
    try {
      const params = filterParams();
      params.set('limit', '1000');
      params.delete('offset');
      await downloadExport(`/api/event-log/export?format=${format}&${params}`);
      notify(`Log diunduh sebagai ${format.toUpperCase()}.`);
    } catch (error) { notify(errorText(error), true); }
    finally { exportBusy = false; }
  }

  async function toggleEventLog(event: Event) {
    const enabled = (event.currentTarget as HTMLInputElement).checked;
    toggleBusy = true;
    try {
      await api('/api/settings', { settings: { eventLogEnabled: enabled } });
      await refresh();
      notify(enabled ? 'Log proses aktif.' : 'Log proses dimatikan.');
    } catch (error) { notify(errorText(error), true); }
    finally { toggleBusy = false; }
  }

  function timeText(value: string) {
    const date = new Date(value);
    return Number.isNaN(date.getTime()) ? value : date.toLocaleString('id-ID');
  }

  function statusText(entry: EventLogEntry) {
    if (entry.ok === undefined) return '—';
    return entry.ok ? 'OK' : 'Gagal';
  }

  function levelText(entry: EventLogEntry) {
    if (entry.level === 'error') return 'Error';
    if (entry.level === 'warn') return 'Peringatan';
    return 'Info';
  }
</script>

<fieldset>
  <legend>Log Proses</legend>
  <p class="hint">Catatan semua proses aplikasi (tool, kursi, provider + reconnect, jadwal, Telegram, Git, persetujuan, backup) sebagai file JSONL harian di folder <code>logs/</code> direktori data server — disimpan 14 hari, disensor dari pola rahasia. Level dihitung dari isi entri: error bila proses gagal, peringatan bila panggilan provider gagal lalu diulang, info untuk sisanya.</p>
  <label class="toggle-row"><span><strong>Log proses aktif</strong><small>Server menulis tiap proses ke file events-YYYY-MM-DD.jsonl di folder logs/ (bagian baru sesudah 10 MB).</small></span><input type="checkbox" role="switch" checked={current?.settings.eventLogEnabled !== false} disabled={toggleBusy} onchange={toggleEventLog}></label>
  <label>Cari teks<input type="search" bind:value={searchQuery} oninput={onSearchInput} placeholder="Cari di ringkasan, kursi, ruang…" aria-label="Cari teks di log proses"></label>
  <label>Filter jenis<select bind:value={kindFilter} onchange={refilter}>
    <option value="">Semua jenis</option>
    {#each kindOptions as kind (kind)}<option value={kind}>{kind}</option>{/each}
  </select></label>
  <label>Filter kursi<select bind:value={seatFilter} onchange={refilter}>
    <option value="">Semua kursi</option>
    {#each seatOptions as [code, name] (code)}<option value={code}>{name} ({code})</option>{/each}
  </select></label>
  <label>Filter level<select bind:value={levelFilter} onchange={refilter} aria-label="Filter level log">
    {#each levelOptions as level (level.value)}<option value={level.value}>{level.label}</option>{/each}
  </select></label>
  <label>Entri per halaman<select bind:value={limitChoice} onchange={refilter} aria-label="Entri per halaman">
    {#each limitOptions as n (n)}<option value={n}>{n}</option>{/each}
  </select></label>
  <div class="settings-actions">
    <button class="secondary-button" type="button" onclick={load}>Segarkan</button>
    <button class="secondary-button" type="button" disabled={exportBusy || total === 0} onclick={() => exportLog('jsonl')}>Unduh JSONL</button>
    <button class="secondary-button" type="button" disabled={exportBusy || total === 0} onclick={() => exportLog('csv')}>Unduh CSV</button>
  </div>
  {#if entries.length}
    <p class="hint" data-testid="event-log-range">Menampilkan {offset + 1}–{offset + entries.length} dari {total} entri.</p>
    <!-- svelte-ignore a11y_no_noninteractive_tabindex -- area gulir wajib bisa difokus keyboard (axe scrollable-region-focusable) -->
    <div class="table-scroll" tabindex="0">
      <table class="stats-table tool-log-table">
        <thead><tr><th>Waktu</th><th>Jenis</th><th>Level</th><th>Kursi</th><th>Ruang</th><th>Ringkasan</th><th>Status</th><th>Durasi</th></tr></thead>
        <tbody>
          {#each entries as entry, i (entry.time + '|' + entry.kind + '|' + entry.summary + '|' + i)}
            <tr>
              <td data-label="Waktu">{timeText(entry.time)}</td>
              <td data-label="Jenis"><code>{entry.kind}</code></td>
              <td data-label="Level">{levelText(entry)}</td>
              <td data-label="Kursi">{entry.seatName ?? ''}{entry.seatCode ? ` (${entry.seatCode})` : ''}</td>
              <td data-label="Ruang">{entry.room ?? ''}</td>
              <td class="tool-log-arg" data-label="Ringkasan">{entry.summary}</td>
              <td data-label="Status">{statusText(entry)}</td>
              <td data-label="Durasi">{entry.durationMs ? `${entry.durationMs} mdtk` : '—'}</td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
    <div class="settings-actions">
      <button class="secondary-button" type="button" disabled={offset === 0} onclick={prevPage}>Sebelumnya</button>
      <button class="secondary-button" type="button" disabled={offset + entries.length >= total} onclick={nextPage}>Berikutnya</button>
    </div>
  {:else}
    <p class="hint">Belum ada proses tercatat{searchQuery.trim() || kindFilter || seatFilter || levelFilter ? ' yang cocok dengan saringan.' : '.'}</p>
  {/if}
</fieldset>
