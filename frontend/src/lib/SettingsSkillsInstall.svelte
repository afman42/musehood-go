<script lang="ts">
  import { api, errorText } from './api';

  let { notify }: {
    notify: (message: string, error?: boolean) => void;
  } = $props();

  type SkillItem = { name: string; description?: string; source?: string };

  let url = $state('');
  let overwrite = $state(false);
  let installing = $state(false);
  let installed = $state<SkillItem[]>([]);
  // Penjaga muatan sekali jalan, non-reaktif (pola SettingsToolLog).
  let loaded = false;

  async function load() {
    try {
      const result = await api<{ skills: SkillItem[] }>('/api/skills');
      installed = (result.skills ?? []).filter((s) => s.source === 'lokal');
      loaded = true;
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

  async function install() {
    const trimmed = url.trim();
    if (!trimmed) { notify('URL skill wajib diisi.', true); return; }
    installing = true;
    try {
      const result = await api<{ name: string }>('/api/skills/install', { url: trimmed, overwrite });
      notify(`Skill ${result.name} terpasang dan muncul di katalog kursi.`);
      url = '';
      overwrite = false;
      await load();
    } catch (error) { notify(errorText(error), true); }
    finally { installing = false; }
  }
</script>

<fieldset>
  <legend>Pasang Skill dari URL</legend>
  <p class="hint">Tempel URL HTTPS ke file SKILL.md, repo git, atau arsip .zip/.tar/.tar.gz berisi SKILL.md (maks 5 MB). Arsip dengan jalur file berbahaya ditolak. Skill yang terpasang langsung masuk katalog dan bisa dimuat kursi lewat tool <code>skill</code>.</p>
  <label>URL skill<input type="url" placeholder="https://…/SKILL.md atau https://…/skill.zip" bind:value={url}></label>
  <label class="toggle-row"><span><strong>Timpa skill lama</strong><small>Bila skill dengan nama sama sudah ada, ganti isinya.</small></span><input type="checkbox" role="switch" bind:checked={overwrite}></label>
  <div class="settings-actions">
    <button class="secondary-button" type="button" disabled={installing} onclick={install}>{installing ? 'Memasang…' : 'Pasang Skill'}</button>
  </div>
  {#if installed.length}
    <p class="hint">Skill lokal terpasang ({installed.length}):</p>
    <div class="model-list">
      {#each installed as skill (skill.name)}
        <span class="model-tag" title={skill.description ?? ''}>{skill.name}</span>
      {/each}
    </div>
  {/if}
</fieldset>
