<script lang="ts">
  import { api, errorText } from './api';
  import type { ToolLogEntry } from './types';

  let { notify }: { notify: (message: string, error?: boolean) => void } = $props();

  let entries = $state<ToolLogEntry[]>([]);
  let seatFilter = $state('');
  let toolFilter = $state('');
  // Pilihan filter diambil dari entri yang sedang tampil.
  const seatOptions = $derived([...new Map(entries.map((e) => [e.seatCode, e.seatName])).entries()]);
  const toolOptions = $derived([...new Set(entries.map((e) => e.tool))].sort());
  // Penjaga muatan sekali jalan: sengaja NON-reaktif (seperti
  // SettingsRooms/SettingsSeats) agar $effect di bawah tidak
  // berlangganan variabel yang ditulisnya sendiri — dengan $state,
  // reload() memicu effect sekali lagi dan fetch menjadi ganda.
  let loaded = false;

  async function load() {
    try {
      const params = new URLSearchParams({ limit: '100' });
      if (seatFilter) params.set('seat', seatFilter);
      if (toolFilter) params.set('tool', toolFilter);
      const result = await api<{ entries: ToolLogEntry[] }>(`/api/tool-log?${params}`);
      entries = result.entries ?? [];
      loaded = true;
    } catch (error) {
      notify(errorText(error), true);
    }
  }

  $effect(() => {
    if (!loaded) void load();
  });

  // Dipanggil Settings.open() agar log selalu segar saat dialog dibuka
  // (komponen ini selalu terpasang, jadi muatan awal bisa sudah basi).
  export function reload() {
    loaded = false;
    void load();
  }

  function timeText(value: string) {
    const date = new Date(value);
    return Number.isNaN(date.getTime()) ? value : date.toLocaleString('id-ID');
  }
</script>

<fieldset>
  <legend>Log Audit Tool</legend>
  <p class="hint">100 pemakaian tool terakhir oleh kursi (server menyimpan maksimal 5.000 entri; argumen disensor dari pola rahasia).</p>
  <label>Filter kursi<select bind:value={seatFilter} onchange={load}>
    <option value="">Semua kursi</option>
    {#each seatOptions as [code, name] (code)}<option value={code}>{name} ({code})</option>{/each}
  </select></label>
  <label>Filter tool<select bind:value={toolFilter} onchange={load}>
    <option value="">Semua tool</option>
    {#each toolOptions as tool (tool)}<option value={tool}>{tool}</option>{/each}
  </select></label>
  <div class="settings-actions">
    <button class="secondary-button" type="button" onclick={load}>Segarkan</button>
  </div>
  {#if entries.length}
    <!-- svelte-ignore a11y_no_noninteractive_tabindex -- area gulir wajib bisa difokus keyboard (axe scrollable-region-focusable) -->
    <div class="table-scroll" tabindex="0">
      <table class="stats-table tool-log-table">
        <thead><tr><th>Waktu</th><th>Kursi</th><th>Ruang</th><th>Tool</th><th>Argumen</th><th>Status</th><th>Durasi</th></tr></thead>
        <tbody>
          {#each entries as entry (entry.time + '|' + entry.seatCode + '|' + entry.tool + '|' + entry.durationMs + '|' + (entry.arg ?? ''))}
            <tr>
              <td data-label="Waktu">{timeText(entry.time)}</td>
              <td data-label="Kursi">{entry.seatName} ({entry.seatCode})</td>
              <td data-label="Ruang">{entry.room ?? ''}</td>
              <td data-label="Tool"><code>{entry.tool}</code></td>
              <td class="tool-log-arg" data-label="Argumen">{entry.arg ?? ''}</td>
              <td data-label="Status">{entry.ok ? 'OK' : 'Gagal'}</td>
              <td data-label="Durasi">{entry.durationMs} mdtk</td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  {:else}
    <p class="hint">Belum ada pemakaian tool tercatat.</p>
  {/if}
</fieldset>
