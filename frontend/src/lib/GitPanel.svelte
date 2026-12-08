<script lang="ts">
  import { api, dismissBackdrop, errorText } from './api';

  type GitProject = { name: string; branch: string; changes: number };
  type GitFile = { path: string; code: string; staged: boolean };
  type GitCommit = { hash: string; message: string; time: string };

  let dialog: HTMLDialogElement;
  let projects = $state<GitProject[]>([]);
  let project = $state('default');
  let branch = $state('');
  let remote = $state('');
  let hasGit = $state(true);
  let files = $state<GitFile[]>([]);
  let selected = $state<string[]>([]);
  let diffFile = $state('');
  let diffText = $state('');
  let commits = $state<GitCommit[]>([]);
  let message = $state('');
  let busy = $state(false);
  let statusText = $state('');
  let statusError = $state(false);
  let refreshGeneration = 0;

  function note(text: string, error = false) {
    statusText = text;
    statusError = error;
  }

  export async function open() {
    // show() bukan showModal(): commit/push menunggu persetujuan di
    // banner persetujuan, yang harus tetap bisa diklik selagi panel
    // terbuka.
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
    const generation = ++refreshGeneration;
    const refreshProject = project;
    const isCurrent = () => generation === refreshGeneration && project === refreshProject;
    try {
      const result = await api<{ branch: string; hasGit?: boolean; files: GitFile[]; remote?: string }>(`/api/git/status?project=${encodeURIComponent(refreshProject)}`);
      if (!isCurrent()) return;
      branch = result.branch;
      hasGit = result.hasGit ?? true;
      remote = result.remote ?? '';
      files = result.files ?? [];
      selected = selected.filter((path) => files.some((f) => f.path === path));
      const log = await api<{ commits: GitCommit[] }>(`/api/git/log?project=${encodeURIComponent(refreshProject)}&limit=10`);
      if (!isCurrent()) return;
      commits = log.commits ?? [];
    } catch (error) {
      if (isCurrent()) note(errorText(error), true);
    }
  }

  async function showDiff(file: GitFile) {
    diffFile = file.path;
    diffText = 'Memuat diff…';
    try {
      const result = await api<{ diff: string }>(`/api/git/diff?project=${encodeURIComponent(project)}&file=${encodeURIComponent(file.path)}`);
      diffText = result.diff || '(tidak ada diff)';
    } catch (error) { diffText = errorText(error); }
  }

  function toggle(path: string, checked: boolean) {
    selected = checked ? [...selected, path] : selected.filter((p) => p !== path);
  }

  // Repo git hanya dibuat dari tombol eksplisit ini (dengan
  // konfirmasi): membuka panel tidak pernah membuat .git sendiri.
  async function initGit() {
    if (busy) return;
    if (!window.confirm(`Buat repo git baru di proyek ${project}? Folder .git dibuat di folder proyek; file yang ada tidak diubah.`)) return;
    busy = true;
    try {
      await api('/api/git/init', { project });
      note(`Repo git dibuat di proyek ${project}.`);
      await refresh();
    } catch (error) { note(errorText(error), true); }
    finally { busy = false; }
  }

  async function stage() {
    if (busy || !selected.length) return;
    busy = true;
    try {
      await api('/api/git/stage', { project, files: selected });
      note(`${selected.length} file di-stage.`);
      selected = [];
      await refresh();
    } catch (error) { note(errorText(error), true); }
    finally { busy = false; }
  }

  async function push() {
    if (busy) return;
    busy = true;
    note('Menunggu persetujuanmu di banner persetujuan…');
    try {
      const result = await api<{ branch: string; output: string }>('/api/git/push', { project });
      note(`Push branch ${result.branch} berhasil.`);
      await refresh();
    } catch (error) { note(errorText(error), true); }
    finally { busy = false; }
  }

  async function commit() {
    if (busy) return;
    const trimmed = message.trim();
    if (!trimmed) { note('Pesan commit wajib diisi.', true); return; }
    busy = true;
    note('Menunggu persetujuanmu di banner persetujuan…');
    try {
      const result = await api<{ hash: string }>('/api/git/commit', { project, message: trimmed });
      note(`Commit ${result.hash} dibuat.`);
      message = '';
      diffFile = '';
      diffText = '';
      await refresh();
    } catch (error) { note(errorText(error), true); }
    finally { busy = false; }
  }
</script>

<dialog bind:this={dialog} id="gitDialog" class="mention-dialog git-dialog" aria-label="Panel Git proyek" onclick={(event) => dismissBackdrop(event, dialog)}>
  <div class="git-panel">
    <header class="git-head">
      <h3>Git proyek</h3>
      <button class="icon-button" type="button" aria-label="Tutup panel Git" onclick={() => dialog.close()}>✕</button>
    </header>
    <label class="git-label">Proyek
      <select bind:value={project} onchange={() => { diffFile = ''; diffText = ''; void refresh(); }}>
        {#each projects as p (p.name)}<option value={p.name}>{p.name}{p.branch ? ` · ${p.branch}` : ''}{p.changes ? ` · ${p.changes} berubah` : ''}</option>{/each}
      </select>
    </label>
    <p class="git-hint">Branch: {branch || '(belum ada commit)'} · {files.length} file berubah{remote ? ` · Remote: ${remote}` : ' · Tanpa remote origin'}. Commit dan push selalu menunggu persetujuanmu, sama seperti tool git kursi.</p>
    {#if statusText}<p class={['connection-result', { error: statusError }]}>{statusText}</p>{/if}
    {#if !hasGit}
      <p class="git-hint">Proyek ini belum punya repo git. Membuka panel tidak membuat repo sendiri — tekan tombol di bawah bila kamu mau menginisialisasinya.</p>
      <div class="git-actions">
        <button class="primary-button" type="button" disabled={busy} onclick={initGit}>Inisialisasi Git</button>
      </div>
    {/if}
    <div class="git-files">
      {#each files as file (file.path)}
        <div class="git-file">
          <input type="checkbox" aria-label={`Pilih ${file.path}`} checked={selected.includes(file.path)} onchange={(e) => toggle(file.path, (e.currentTarget as HTMLInputElement).checked)}>
          <button class="git-path" type="button" onclick={() => showDiff(file)}>{file.path}</button>
          <span class="git-code">{file.code.trim() || '·'}{file.staged ? ' staged' : ''}</span>
        </div>
      {:else}
        {#if !hasGit}<p class="git-hint">Belum ada repo git di proyek ini.</p>{:else}<p class="git-hint">Tidak ada perubahan.</p>{/if}
      {/each}
    </div>
    {#if diffFile}
      <p class="git-label">Diff: {diffFile}</p>
      <pre class="git-diff">{diffText}</pre>
    {/if}
    <div class="git-actions">
      <button class="secondary-button" type="button" disabled={busy || !selected.length || !hasGit} onclick={stage}>Stage terpilih ({selected.length})</button>
      <button class="secondary-button" type="button" disabled={busy} onclick={() => refresh()}>Muat ulang</button>
    </div>
    <label class="git-label">Pesan commit<input type="text" maxlength="500" placeholder="Pesan commit…" bind:value={message}></label>
    <div class="git-actions">
      <button class="primary-button" type="button" disabled={busy || !hasGit} onclick={commit}>{busy ? 'Menunggu…' : 'Commit'}</button>
      <button class="secondary-button" type="button" disabled={busy || !remote || !hasGit} onclick={push}>Push</button>
    </div>
    {#if commits.length}
      <p class="git-label">Commit terakhir</p>
      <ul class="git-log">
        {#each commits as entry (entry.hash)}
          <li><code>{entry.hash}</code> {entry.message} <span class="git-time">{entry.time}</span></li>
        {/each}
      </ul>
    {/if}
  </div>
</dialog>

<style>
  .git-dialog { width: min(560px, 94vw); }
  .git-panel { padding: 18px; max-height: 86vh; overflow: auto; }
  .git-head { display: flex; align-items: center; justify-content: space-between; }
  .git-head h3 { margin: 0; font-size: 15px; }
  .git-label { display: block; font-size: 11px; font-weight: 650; margin-top: 12px; }
  .git-label select, .git-label input { display: block; width: 100%; height: 38px; margin-top: 5px; border: 1px solid var(--border, #dfe6da); border-radius: 8px; padding: 8px 10px; font-size: 13px; background: var(--surface, #fff); color: var(--text, inherit); }
  .git-hint { font-size: 11px; color: var(--muted, #6b7a6b); line-height: 1.6; margin: 8px 0 0; }
  .git-files { margin-top: 10px; display: flex; flex-direction: column; gap: 4px; }
  .git-file { display: flex; align-items: center; gap: 8px; font-size: 12px; }
  .git-path { background: none; border: 0; padding: 2px 0; font: inherit; cursor: pointer; text-align: left; overflow-wrap: anywhere; }
  .git-code { margin-left: auto; font-family: ui-monospace, monospace; font-size: 10px; color: var(--muted, #6b7a6b); white-space: nowrap; }
  .git-diff { background: #0f1a12; color: #d7e8d0; border-radius: 8px; padding: 10px; font-size: 11px; line-height: 1.5; max-height: 260px; overflow: auto; white-space: pre-wrap; overflow-wrap: anywhere; }
  .git-actions { display: flex; gap: 8px; margin-top: 12px; flex-wrap: wrap; }
  .git-log { margin: 6px 0 0; padding-left: 16px; font-size: 12px; line-height: 1.7; }
  .git-time { color: var(--muted, #6b7a6b); font-size: 10px; }
</style>
