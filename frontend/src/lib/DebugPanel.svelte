<script lang="ts">
  import { api, dismissBackdrop, errorText } from './api';

  type DebugBreakpoint = { file: string; line: number; condition?: string; enabled: boolean; verified: boolean };
  type DebugVariable = { name: string; value: string; type?: string };
  type DebugFrame = { name: string; file: string; line: number };
  type DebugWatch = { expression: string; value?: string; error?: string };
  type DebugSnapshot = {
    active: boolean; project: string; program: string; stopped: boolean; exited?: boolean;
    file?: string; line?: number; function?: string;
    stack: DebugFrame[]; variables: DebugVariable[]; watches: DebugWatch[];
    breakpoints: DebugBreakpoint[]; message?: string;
  };
  type GitProject = { name: string; branch: string; changes: number };

  let { roomId }: { roomId: string } = $props();

  let dialog: HTMLDialogElement;
  let projects = $state<GitProject[]>([]);
  let project = $state('default');
  let program = $state('.');
  let args = $state('');
  let snap = $state<DebugSnapshot | null>(null);
  let bpFile = $state('');
  let bpLine = $state('');
  let bpCondition = $state('');
  let watchExpr = $state('');
  let busy = $state(false);
  let statusText = $state('');
  let statusError = $state(false);

  function note(text: string, error = false) {
    statusText = text;
    statusError = error;
  }

  function applySnapshot(next: DebugSnapshot | undefined | null) {
    if (next) snap = next;
  }

  export async function open() {
    // show() bukan showModal(): launch menunggu persetujuan di banner
    // persetujuan, yang harus tetap bisa diklik selagi panel terbuka.
    if (!dialog.open) dialog.show();
    await loadProjects();
    await refresh();
  }

  async function loadProjects() {
    try {
      const result = await api<{ projects: GitProject[] }>('/api/git/projects');
      projects = result.projects ?? [];
      if (!projects.some((p) => p.name === project)) project = projects[0]?.name ?? 'default';
    } catch (error) { note(errorText(error), true); }
  }

  async function refresh() {
    try {
      const result = await api<DebugSnapshot>(`/api/debug/state?room=${encodeURIComponent(roomId)}&project=${encodeURIComponent(project)}`);
      snap = result;
    } catch (error) { note(errorText(error), true); }
  }

  async function launch() {
    if (busy) return;
    busy = true;
    note('Menunggu persetujuanmu di banner persetujuan…');
    try {
      const result = await api<{ message: string; state?: DebugSnapshot }>('/api/debug/launch', { room: roomId, project, program: program.trim() || '.', args: args.trim() });
      note(result.message);
      applySnapshot(result.state);
      await refresh();
    } catch (error) { note(errorText(error), true); }
    finally { busy = false; }
  }

  async function stop() {
    if (busy) return;
    busy = true;
    try {
      const result = await api<{ message: string }>('/api/debug/stop', { room: roomId });
      note(result.message);
      await refresh();
    } catch (error) { note(errorText(error), true); }
    finally { busy = false; }
  }

  async function step(action: 'continue' | 'next' | 'stepIn' | 'stepOut') {
    if (busy) return;
    busy = true;
    try {
      const result = await api<{ message: string; state?: DebugSnapshot }>('/api/debug/step', { room: roomId, action });
      note(result.message);
      applySnapshot(result.state);
      await refresh();
    } catch (error) { note(errorText(error), true); }
    finally { busy = false; }
  }

  async function addBreakpoint(event: Event) {
    event.preventDefault();
    const file = bpFile.trim();
    const line = Number(bpLine);
    if (!file || !Number.isInteger(line) || line < 1) { note('Isi file dan nomor baris breakpoint (≥ 1).', true); return; }
    if (busy) return;
    busy = true;
    try {
      const result = await api<{ message: string; state?: DebugSnapshot }>('/api/debug/breakpoint', { room: roomId, project, file, line, condition: bpCondition.trim() });
      note(result.message);
      bpFile = '';
      bpLine = '';
      bpCondition = '';
      applySnapshot(result.state);
      await refresh();
    } catch (error) { note(errorText(error), true); }
    finally { busy = false; }
  }

  async function removeBreakpoint(bp: DebugBreakpoint) {
    if (busy) return;
    busy = true;
    try {
      const result = await api<{ message: string }>('/api/debug/breakpoint/remove', { room: roomId, project, file: bp.file, line: bp.line });
      note(result.message);
      await refresh();
    } catch (error) { note(errorText(error), true); }
    finally { busy = false; }
  }

  async function toggleBreakpoint(bp: DebugBreakpoint, enabled: boolean) {
    if (busy) return;
    busy = true;
    try {
      const result = await api<{ message: string }>('/api/debug/breakpoint/toggle', { room: roomId, project, file: bp.file, line: bp.line, enabled });
      note(result.message);
      await refresh();
    } catch (error) { note(errorText(error), true); }
    finally { busy = false; }
  }

  async function addWatch(event: Event) {
    event.preventDefault();
    const expression = watchExpr.trim();
    if (!expression) { note('Isi ekspresi watch.', true); return; }
    if (busy) return;
    busy = true;
    try {
      const result = await api<{ message: string; state?: DebugSnapshot }>('/api/debug/watch', { room: roomId, expression });
      note(result.message);
      watchExpr = '';
      applySnapshot(result.state);
      await refresh();
    } catch (error) { note(errorText(error), true); }
    finally { busy = false; }
  }

  async function removeWatch(watch: DebugWatch) {
    if (busy) return;
    busy = true;
    try {
      const result = await api<{ message: string; state?: DebugSnapshot }>('/api/debug/watch/remove', { room: roomId, expression: watch.expression });
      note(result.message);
      applySnapshot(result.state);
      await refresh();
    } catch (error) { note(errorText(error), true); }
    finally { busy = false; }
  }

  const canStep = $derived(!!snap?.active && !!snap?.stopped);
</script>

<dialog bind:this={dialog} id="debugDialog" class="mention-dialog debug-dialog" aria-label="Panel Debug" onclick={(event) => dismissBackdrop(event, dialog)}>
  <div class="debug-panel">
    <header class="debug-head">
      <h3>Debug (DAP / delve)</h3>
      <button class="icon-button" type="button" aria-label="Tutup panel Debug" onclick={() => dialog.close()}>✕</button>
    </header>
    <p class="debug-hint">Satu sesi per ruang. Launch menjalankan program Go sebagai user server dan selalu menunggu persetujuanmu, sama seperti tool debug kursi.</p>
    <label class="debug-label">Proyek
      <select bind:value={project} onchange={() => void refresh()}>
        {#each projects as p (p.name)}<option value={p.name}>{p.name}{p.branch ? ` · ${p.branch}` : ''}</option>{/each}
      </select>
    </label>
    <div class="debug-row">
      <label class="debug-label grow">Program
        <input type="text" placeholder="., mis. ./cmd/app" bind:value={program} aria-label="Program debug" />
      </label>
      <label class="debug-label grow">Argumen
        <input type="text" placeholder="(opsional)" bind:value={args} aria-label="Argumen program debug" />
      </label>
    </div>
    <div class="debug-actions">
      <button class="primary-button" type="button" disabled={busy || !!snap?.active} onclick={launch}>{busy ? 'Menunggu…' : 'Mulai debug'}</button>
      <button class="secondary-button" type="button" disabled={busy || !snap?.active} onclick={stop}>Hentikan sesi</button>
      <button class="secondary-button" type="button" disabled={busy} onclick={() => void refresh()}>Muat ulang</button>
    </div>
    {#if statusText}<p class={['connection-result', { error: statusError }]}>{statusText}</p>{/if}
    {#if snap?.active}
      <p class="debug-status" data-testid="debug-status">
        {#if snap.stopped}
          {#if snap.file}
            Berhenti di {snap.file ?? '?'}:{snap.line ?? '?'} {#if snap.function}({snap.function}){/if}
          {:else}
            Berhenti — lanjutkan ke breakpoint.
          {/if}
        {:else if snap.exited}
          Program selesai.
        {:else}
          Program berjalan…
        {/if}
      </p>
      {#if snap.message}<p class="debug-hint">{snap.message}</p>{/if}
      <div class="debug-actions">
        <button class="secondary-button" type="button" disabled={busy || !canStep} onclick={() => void step('continue')}>Lanjutkan</button>
        <button class="secondary-button" type="button" disabled={busy || !canStep} onclick={() => void step('next')}>Step over</button>
        <button class="secondary-button" type="button" disabled={busy || !canStep} onclick={() => void step('stepIn')}>Step into</button>
        <button class="secondary-button" type="button" disabled={busy || !canStep} onclick={() => void step('stepOut')}>Step out</button>
      </div>
    {:else}
      <p class="debug-status">Tidak ada sesi debug aktif.</p>
    {/if}

    <p class="debug-label">Breakpoint</p>
    <form class="debug-row" onsubmit={addBreakpoint}>
      <input class="debug-input grow" type="text" placeholder="File, mis. main.go" bind:value={bpFile} aria-label="File breakpoint" />
      <input class="debug-input line" type="number" min="1" placeholder="Baris" bind:value={bpLine} aria-label="Nomor baris breakpoint" />
      <input class="debug-input grow" type="text" placeholder="Kondisi (opsional), mis. x > 5" bind:value={bpCondition} aria-label="Kondisi breakpoint" />
      <button class="secondary-button" type="submit" disabled={busy}>Tambah</button>
    </form>
    <div class="debug-list">
      {#each snap?.breakpoints ?? [] as bp (`${bp.file}:${bp.line}`)}
        <div class="debug-item">
          <input type="checkbox" aria-label={`Aktifkan breakpoint ${bp.file}:${bp.line}`} checked={bp.enabled} onchange={(e) => void toggleBreakpoint(bp, (e.currentTarget as HTMLInputElement).checked)}>
          <span class="debug-path">{bp.file}:{bp.line}</span>
          {#if bp.condition}<span class="debug-cond">if {bp.condition}</span>{/if}
          <span class="debug-verified">{bp.verified ? '✓ terverifikasi' : 'belum terverifikasi'}</span>
          <button class="todo-del" type="button" title="Hapus breakpoint" aria-label={`Hapus breakpoint ${bp.file}:${bp.line}`} onclick={() => void removeBreakpoint(bp)}>✕</button>
        </div>
      {:else}
        <p class="debug-hint">Belum ada breakpoint. Breakpoint bisa ditambah sebelum sesi dimulai.</p>
      {/each}
    </div>

    {#if snap?.active}
      <p class="debug-label">Variabel lokal</p>
      <div class="debug-list">
        {#each snap.variables as v (`${v.name}`)}
          <div class="debug-item"><span class="debug-var">{v.name}</span><span class="debug-value">= {v.value}</span>{#if v.type}<span class="debug-type">{v.type}</span>{/if}</div>
        {:else}
          <p class="debug-hint">{snap.stopped ? 'Tidak ada variabel lokal.' : 'Program berjalan; variabel dibaca saat berhenti.'}</p>
        {/each}
      </div>
      {#if snap.stack.length}
        <p class="debug-label">Stack</p>
        <ol class="debug-stack">
          {#each snap.stack as frame, i (i)}
            <li>{frame.name} ({frame.file}:{frame.line})</li>
          {/each}
        </ol>
      {/if}
      <p class="debug-label">Watch</p>
      <form class="debug-row" onsubmit={addWatch}>
        <input class="debug-input grow" type="text" placeholder="Ekspresi watch, mis. x * 2" bind:value={watchExpr} aria-label="Ekspresi watch" />
        <button class="secondary-button" type="submit" disabled={busy || !snap.stopped}>Tambah watch</button>
      </form>
      <div class="debug-list">
        {#each snap.watches as watch (watch.expression)}
          <div class="debug-item">
            <span class="debug-var">{watch.expression}</span>
            {#if watch.value !== undefined}<span class="debug-value">= {watch.value}</span>{:else if watch.error}<span class="debug-error">{watch.error}</span>{/if}
            <button class="todo-del" type="button" title="Hapus watch" aria-label={`Hapus watch ${watch.expression}`} onclick={() => void removeWatch(watch)}>✕</button>
          </div>
        {:else}
          <p class="debug-hint">Belum ada watch.</p>
        {/each}
      </div>
    {/if}
  </div>
</dialog>

<style>
  .debug-dialog { width: min(620px, 94vw); }
  .debug-panel { padding: 18px; max-height: 86vh; overflow: auto; }
  .debug-head { display: flex; align-items: center; justify-content: space-between; }
  .debug-head h3 { margin: 0; font-size: 15px; }
  .debug-label { display: block; font-size: 11px; font-weight: 650; margin-top: 12px; }
  .debug-label select, .debug-label input, .debug-input { display: block; width: 100%; height: 38px; margin-top: 5px; border: 1px solid var(--border, #dfe6da); border-radius: 8px; padding: 8px 10px; font-size: 13px; background: var(--surface, #fff); color: var(--text, inherit); }
  .debug-hint { font-size: 11px; color: var(--muted, #6b7a6b); line-height: 1.6; margin: 8px 0 0; }
  .debug-row { display: flex; gap: 8px; margin-top: 8px; align-items: end; flex-wrap: wrap; }
  .debug-row .grow { flex: 1; min-width: 120px; }
  .debug-row .line { max-width: 90px; }
  .debug-actions { display: flex; gap: 8px; margin-top: 12px; flex-wrap: wrap; }
  .debug-status { font-size: 13px; font-weight: 650; margin: 12px 0 0; }
  .debug-list { margin-top: 8px; display: flex; flex-direction: column; gap: 4px; }
  .debug-item { display: flex; align-items: center; gap: 8px; font-size: 12px; min-height: 28px; }
  .debug-path { font-family: ui-monospace, monospace; overflow-wrap: anywhere; }
  .debug-cond { font-family: ui-monospace, monospace; font-size: 11px; color: var(--muted, #6b7a6b); }
  .debug-verified { margin-left: auto; font-size: 10px; color: var(--muted, #6b7a6b); white-space: nowrap; }
  .debug-var { font-family: ui-monospace, monospace; }
  .debug-value { font-family: ui-monospace, monospace; overflow-wrap: anywhere; }
  .debug-type { font-size: 10px; color: var(--muted, #6b7a6b); }
  .debug-error { font-size: 11px; color: #b3261e; }
  .debug-stack { margin: 6px 0 0; padding-left: 18px; font-size: 12px; line-height: 1.7; font-family: ui-monospace, monospace; }
</style>
