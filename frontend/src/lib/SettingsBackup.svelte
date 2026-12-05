<script lang="ts">
  import { api, errorText, getPageSession } from './api';
  import type { State } from './types';

  let { current, refresh, notify, onSync }: {
    current: State | undefined;
    refresh: () => Promise<void>;
    notify: (message: string, error?: boolean) => void;
    onSync: () => void;
  } = $props();

  let restoring = $state(false);
  let autoBackupBusy = $state(false);

  async function toggleAutoBackup(event: Event) {
    const enabled = (event.currentTarget as HTMLInputElement).checked;
    autoBackupBusy = true;
    try {
      await api('/api/settings', { settings: { autoBackupEnabled: enabled } });
      await refresh();
      notify(enabled ? 'Backup otomatis aktif.' : 'Backup otomatis dimatikan.');
    } catch (error) { notify(errorText(error), true); }
    finally { autoBackupBusy = false; }
  }
  let restoreInput: HTMLInputElement;

  async function restoreBackup() {
    const file = restoreInput.files?.[0];
    restoreInput.value = '';
    if (!file) return;
    if (!window.confirm('Pulihkan cadangan ini? Semua data saat ini (ruang, pesan, kursi, provider) diganti. Kunci API yang tersimpan dipertahankan.')) return;
    restoring = true;
    try {
      const text = await file.text();
      const ps = getPageSession();
      const response = await fetch('/api/restore', { method: 'POST', body: text, headers: { 'Content-Type': 'application/json', ...(ps ? { 'X-Page-Session': ps } : {}) } });
      const result = await response.json().catch(() => ({}));
      if (!response.ok) throw new Error(result.error || `HTTP ${response.status}`);
      await refresh();
      onSync();
      notify('Cadangan dipulihkan.');
    } catch (error) { notify(errorText(error), true); }
    finally { restoring = false; }
  }

  // Unduhan lewat fetch agar header X-Page-Session ikut (tautan <a>
  // biasa tidak bisa memasang header dan akan 401 saat PIN aktif).
  async function downloadFile(route: string, filename: string) {
    try {
      const ps = getPageSession();
      const response = await fetch(route, { cache: 'no-store', headers: ps ? { 'X-Page-Session': ps } : undefined });
      if (!response.ok) {
        const result = await response.json().catch(() => ({}));
        throw new Error(result.error || `HTTP ${response.status}`);
      }
      const blob = await response.blob();
      const url = URL.createObjectURL(blob);
      const link = document.createElement('a');
      link.href = url;
      link.download = filename;
      link.click();
      URL.revokeObjectURL(url);
    } catch (error) { notify(errorText(error), true); }
  }
</script>

<section class="settings-section">
  <h3>Cadangan & ekspor</h3><p class="section-hint">Cadangan memuat ruang, kursi, provider, pesan, preset, dan statistik — tanpa kunci API. Saat dipulihkan, kunci yang sudah tersimpan dipertahankan.</p>
  <div class="provider-form-actions">
    <button class="secondary-button" type="button" onclick={() => downloadFile('/api/backup', 'cadangan-musehood.json')}>Unduh cadangan</button>
    <button class="secondary-button" type="button" onclick={() => restoreInput.click()} disabled={restoring}>{restoring ? 'Memulihkan…' : 'Pulihkan cadangan'}</button>
  </div>
  <label class="toggle-row"><span><strong>Backup otomatis harian</strong><small>Server menulis cadangan yang sama ke folder backups/ di samping data sekali sehari dan menyimpan 7 terakhir. Tanpa kunci API, sama seperti unduhan cadangan.</small></span><input type="checkbox" role="switch" checked={current?.settings.autoBackupEnabled !== false} disabled={autoBackupBusy} onchange={toggleAutoBackup}></label>
  <p class="section-hint mt-14">Ekspor riwayat ruang aktif:</p>
  <div class="provider-form-actions">
    <button class="secondary-button" type="button" onclick={() => downloadFile(`/api/export?format=md&room=${current?.activeRoomId ?? ''}`, 'riwayat-musehood.md')}>Markdown</button>
    <button class="secondary-button" type="button" onclick={() => downloadFile(`/api/export?format=json&room=${current?.activeRoomId ?? ''}`, 'riwayat-musehood.json')}>JSON</button>
    <button class="secondary-button" type="button" onclick={() => downloadFile(`/api/export?format=html&room=${current?.activeRoomId ?? ''}`, 'riwayat-musehood.html')}>HTML (cetak/PDF)</button>
    <button class="secondary-button" type="button" onclick={() => downloadFile(`/api/export?format=pdf&room=${current?.activeRoomId ?? ''}`, 'riwayat-musehood.pdf')}>PDF</button>
  </div>
</section>
<input id="restoreInput" type="file" accept="application/json,.json" hidden bind:this={restoreInput} onchange={restoreBackup}>
