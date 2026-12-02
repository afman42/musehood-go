<script lang="ts">
  import { api, errorText } from './api';
  import type { EventLogEntry, State } from './types';

  let { current, refresh, notify }: {
    current: State | undefined;
    refresh: () => Promise<void>;
    notify: (message: string, error?: boolean) => void;
  } = $props();

  let entries = $state<EventLogEntry[]>([]);
  let kindFilter = $state('');
  let seatFilter = $state('');
  let toggleBusy = $state(false);
  // Pilihan filter kursi diambil dari entri yang sedang tampil.
  const seatOptions = $derived([...new Map(entries.filter((e) => e.seatCode).map((e) => [e.seatCode, e.seatName ?? e.seatCode])).entries()]);
  const kindOptions = ['tool', 'seat', 'provider', 'provider_retry', 'message', 'schedule', 'telegram', 'git', 'approval', 'backup', 'system'];
  // Penjaga muatan sekali jalan: sengaja NON-reaktif (pola
  // SettingsToolLog) agar $effect di bawah tidak berlangganan
  // variabel yang ditulisnya sendiri.
  let loaded = false;

  async function load() {
    try {
      const params = new URLSearchParams({ limit: '100' });
      if (kindFilter) params.set('kind', kindFilter);
      if (seatFilter) params.set('seat', seatFilter);
      const result = await api<{ entries: EventLogEntry[] }>(`/api/event-log?${params}`);
      entries = result.entries ?? [];
      loaded = true;
    } catch (error) {
      notify(errorText(error), true);
    }
  }

  $effect(() => {
    if (!loaded) void load();
  });

  // Dipanggil Settings.open() agar log selalu segar saat dialog dibuka.
  export function reload() {
    loaded = false;
    void load();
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
</script>

<fieldset>
  <legend>Log Proses</legend>
  <p class="hint">Catatan semua proses aplikasi (tool, kursi, provider + reconnect, jadwal, Telegram, Git, persetujuan, backup) sebagai file JSONL harian di folder <code>logs/</code> direktori data server — disimpan 14 hari, disensor dari pola rahasia. Di bawah ini 100 entri terakhir.</p>
  <label class="toggle-row"><span><strong>Log proses aktif</strong><small>Server menulis tiap proses ke file events-YYYY-MM-DD.jsonl di folder logs/ (bagian baru sesudah 10 MB).</small></span><input type="checkbox" role="switch" checked={current?.settings.eventLogEnabled !== false} disabled={toggleBusy} onchange={toggleEventLog}></label>
  <label>Filter jenis<select bind:value={kindFilter} onchange={load}>
    <option value="">Semua jenis</option>
    {#each kindOptions as kind (kind)}<option value={kind}>{kind}</option>{/each}
  </select></label>
  <label>Filter kursi<select bind:value={seatFilter} onchange={load}>
    <option value="">Semua kursi</option>
    {#each seatOptions as [code, name] (code)}<option value={code}>{name} ({code})</option>{/each}
  </select></label>
  <div class="settings-actions">
    <button class="secondary-button" type="button" onclick={load}>Segarkan</button>
  </div>
  {#if entries.length}
    <!-- svelte-ignore a11y_no_noninteractive_tabindex -- area gulir wajib bisa difokus keyboard (axe scrollable-region-focusable) -->
    <div class="table-scroll" tabindex="0">
      <table class="stats-table tool-log-table">
        <thead><tr><th>Waktu</th><th>Jenis</th><th>Kursi</th><th>Ruang</th><th>Ringkasan</th><th>Status</th><th>Durasi</th></tr></thead>
        <tbody>
          {#each entries as entry, i (entry.time + '|' + entry.kind + '|' + entry.summary + '|' + i)}
            <tr>
              <td data-label="Waktu">{timeText(entry.time)}</td>
              <td data-label="Jenis"><code>{entry.kind}</code></td>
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
  {:else}
    <p class="hint">Belum ada proses tercatat.</p>
  {/if}
</fieldset>
