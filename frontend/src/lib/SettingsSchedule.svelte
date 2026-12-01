<script lang="ts">
  import { api, apiDelete, errorText } from './api';
  import type { ScheduledMessage, State } from './types';

  let { current, notify }: {
    current: State | undefined;
    notify: (message: string, error?: boolean) => void;
  } = $props();

  let items = $state<ScheduledMessage[]>([]);
  // Penjaga muatan sekali jalan, non-reaktif (pola SettingsToolLog).
  let loaded = false;

  let text = $state('');
  let roomId = $state('');
  let mode = $state<'once' | 'daily' | 'weekly' | 'minutes' | 'hours' | 'cron'>('daily');
  let onceAt = $state('');
  let timeOfDay = $state('21:00');
  let weekday = $state(1);
  let intervalValue = $state(60);
  let repeat = $state('');
  let saving = $state(false);

  const dayNames = ['Minggu', 'Senin', 'Selasa', 'Rabu', 'Kamis', 'Jumat', 'Sabtu'];
  const rooms = $derived(current?.rooms ?? []);

  async function load() {
    try {
      const result = await api<{ scheduled: ScheduledMessage[] }>('/api/scheduled');
      items = result.scheduled ?? [];
      loaded = true;
      if (!roomId) roomId = current?.activeRoomId ?? rooms[0]?.id ?? '';
    } catch (error) {
      notify(errorText(error), true);
    }
  }

  $effect(() => {
    if (!loaded) void load();
  });

  export function reload() {
    loaded = false;
    void load();
  }

  function describe(item: ScheduledMessage): string {
    if (item.repeat) return `Cron ${item.repeat}`;
    if (!item.recur) return `Sekali · ${item.nextAt ? new Date(item.nextAt).toLocaleString('id-ID') : ''}`;
    if (item.recur === 'daily') return `Harian · ${item.timeOfDay}`;
    if (item.recur === 'weekly') return `Mingguan · ${dayNames[item.weekday ?? 0]} ${item.timeOfDay}`;
    if (item.intervalMinutes) return `Tiap ${item.intervalMinutes} menit`;
    return `Tiap ${item.intervalHours} jam`;
  }

  function roomName(id: string): string {
    return rooms.find((r) => r.id === id)?.name ?? id;
  }

  async function add() {
    if (saving) return;
    const trimmed = text.trim();
    if (!trimmed) { notify('Teks pesan terjadwal wajib diisi.', true); return; }
    const body: Record<string, unknown> = { text: trimmed, roomId, tzOffsetMinutes: -new Date().getTimezoneOffset() };
    if (mode === 'once') {
      if (!onceAt) { notify('Pilih tanggal dan jam pengiriman.', true); return; }
      body.sendAt = new Date(onceAt).toISOString();
    } else if (mode === 'daily') {
      body.recur = 'daily'; body.timeOfDay = timeOfDay;
    } else if (mode === 'weekly') {
      body.recur = 'weekly'; body.timeOfDay = timeOfDay; body.weekday = weekday;
    } else if (mode === 'minutes') {
      body.recur = 'interval'; body.intervalMinutes = intervalValue;
    } else if (mode === 'hours') {
      body.recur = 'interval'; body.intervalHours = intervalValue;
    } else {
      if (!repeat.trim()) { notify('Pola cron wajib diisi.', true); return; }
      body.repeat = repeat.trim();
    }
    saving = true;
    try {
      await api('/api/scheduled', body);
      items = (await api<{ scheduled: ScheduledMessage[] }>('/api/scheduled')).scheduled ?? [];
      text = '';
      notify('Pesan terjadwal ditambahkan.');
    } catch (error) { notify(errorText(error), true); }
    finally { saving = false; }
  }

  async function toggle(item: ScheduledMessage) {
    try {
      await api(`/api/scheduled/${item.id}`, { enabled: !item.enabled });
      items = (await api<{ scheduled: ScheduledMessage[] }>('/api/scheduled')).scheduled ?? [];
    } catch (error) { notify(errorText(error), true); }
  }

  async function remove(item: ScheduledMessage) {
    if (!window.confirm('Hapus pesan terjadwal ini?')) return;
    try {
      await apiDelete(`/api/scheduled/${item.id}`);
      items = (await api<{ scheduled: ScheduledMessage[] }>('/api/scheduled')).scheduled ?? [];
    } catch (error) { notify(errorText(error), true); }
  }
</script>

<fieldset>
  <legend>Pesan Terjadwal</legend>
  <p class="hint">Pesan dikirim sebagai pesanmu di ruang terpilih pada waktunya (zona waktu perangkatmu), lalu kursi menjawab seperti biasa. Jadwal tersimpan di server dan tetap jalan sesudah restart.</p>
  {#if items.length}
    <div class="table-scroll">
      <table class="stats-table">
        <thead><tr><th>Teks</th><th>Ruang</th><th>Jadwal</th><th>Berikutnya</th><th>Aktif</th><th></th></tr></thead>
        <tbody>
          {#each items as item (item.id)}
            <tr>
              <td>{item.text}</td>
              <td>{roomName(item.roomId)}</td>
              <td>{describe(item)}</td>
              <td>{item.nextAt ? new Date(item.nextAt).toLocaleString('id-ID') : '-'}</td>
              <td><input type="checkbox" checked={item.enabled} aria-label="Aktifkan jadwal" onchange={() => toggle(item)}></td>
              <td><button class="secondary-button" type="button" onclick={() => remove(item)}>Hapus</button></td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  {:else}
    <p class="hint">Belum ada pesan terjadwal.</p>
  {/if}
  <label>Teks pesan<textarea aria-label="Teks pesan terjadwal" rows="2" maxlength="20000" placeholder="Tulis pesan, @kursi, atau Tugas: …" bind:value={text}></textarea></label>
  <label>Ruang<select bind:value={roomId}>{#each rooms as room (room.id)}<option value={room.id}>{room.name}</option>{/each}</select></label>
  <label>Pengulangan<select bind:value={mode}>
    <option value="once">Sekali kirim</option>
    <option value="daily">Harian</option>
    <option value="weekly">Mingguan</option>
    <option value="minutes">Tiap N menit</option>
    <option value="hours">Tiap N jam</option>
    <option value="cron">Pola cron</option>
  </select></label>
  {#if mode === 'once'}
    <label>Waktu kirim<input type="datetime-local" bind:value={onceAt}></label>
  {:else if mode === 'daily' || mode === 'weekly'}
    {#if mode === 'weekly'}<label>Hari<select bind:value={weekday}>{#each dayNames as day, i (day)}<option value={i}>{day}</option>{/each}</select></label>{/if}
    <label>Jam<input type="time" bind:value={timeOfDay}></label>
  {:else if mode === 'minutes' || mode === 'hours'}
    <label>{mode === 'minutes' ? 'Interval (menit)' : 'Interval (jam)'}<input type="number" min="1" max={mode === 'minutes' ? 10080 : 720} bind:value={intervalValue}></label>
  {:else}
    <label>Pola cron (menit jam tgl bulan hari)<input type="text" placeholder="*/15 * * * *" bind:value={repeat}></label>
  {/if}
  <div class="settings-actions">
    <button class="secondary-button" type="button" disabled={saving} onclick={add}>Tambah Jadwal</button>
  </div>
</fieldset>
