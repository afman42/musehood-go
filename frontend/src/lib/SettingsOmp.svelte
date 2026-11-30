<script lang="ts">
  import { api, apiDelete, errorText } from './api';
  import type { DurableMemory, State } from './types';

  let { current, mutate, notify }: {
    current: State | undefined;
    mutate: (route: string, body: object) => Promise<void>;
    notify: (message: string, error?: boolean) => void;
  } = $props();

  let githubToken = $state('');
  let lspText = $state('');
  let shellRulesText = $state('');
  // Penjaga muatan sekali jalan: sengaja NON-reaktif agar $effect
  // tidak berlangganan variabel yang ditulisnya sendiri (fetch ganda
  // saat reload()).
  let lspLoaded = false;
  let shellRulesLoaded = false;
  let tools = $state<string[]>([]);
  let memories = $state<DurableMemory[]>([]);
  let loaded = false;
  let saving = $state(false);

  const settings = $derived(current?.settings);
  // Salinan lokal optimistis: perubahan kebijakan cepat beruntun harus
  // menumpuk di atas perubahan sebelumnya, bukan menimpa dari prop
  // server yang belum segar (lost update).
  let localPolicies = $state<Record<string, string> | null>(null);
  const policies = $derived(localPolicies ?? settings?.toolPolicies ?? {});

  async function load() {
    try {
      const [toolsResult, memoriesResult] = await Promise.all([
        api<{ builtin: string[] }>('/api/tools'),
        api<{ memories: DurableMemory[] }>('/api/memories'),
      ]);
      tools = toolsResult.builtin ?? [];
      memories = memoriesResult.memories ?? [];
      loaded = true;
    } catch (error) {
      notify(errorText(error), true);
    }
  }

  $effect(() => {
    if (!loaded) void load();
  });

  function fillLspText() {
    if (settings) lspText = Object.entries(settings.lspServers ?? {}).map(([lang, cmd]) => `${lang}=${cmd}`).join('\n');
  }

  function fillShellRulesText() {
    if (settings) shellRulesText = (settings.shellRules ?? []).map((rule) => `${rule.prefix}=${rule.decision}`).join('\n');
  }

  $effect(() => {
    if (!lspLoaded && settings) {
      fillLspText();
      lspLoaded = true;
    }
    if (!shellRulesLoaded && settings) {
      fillShellRulesText();
      shellRulesLoaded = true;
    }
  });

  export function reload() {
    localPolicies = null;
    loaded = false;
    // Segarkan teks LSP dari nilai server secara eksplisit: penjaga
    // non-reaktif tidak lagi memicu $effect di atas.
    fillLspText();
    lspLoaded = true;
    fillShellRulesText();
    shellRulesLoaded = true;
    void load();
  }

  async function saveToken() {
    const token = githubToken.trim();
    if (!token) { notify('Isi token GitHub dulu (kosong = token lama dipertahankan).', true); return; }
    saving = true;
    try {
      await mutate('/api/settings', { settings: { githubToken: token } });
      githubToken = '';
      notify('Token GitHub tersimpan.');
    } catch (error) { notify(errorText(error), true); }
    finally { saving = false; }
  }

  async function saveLSP() {
    const servers: Record<string, string> = {};
    for (const line of lspText.split('\n')) {
      const entry = line.trim();
      if (!entry) continue;
      const eq = entry.indexOf('=');
      if (eq <= 0) { notify(`Baris LSP tidak valid: "${entry}" (format bahasa=perintah).`, true); return; }
      servers[entry.slice(0, eq).trim()] = entry.slice(eq + 1).trim();
    }
    saving = true;
    try {
      await mutate('/api/settings', { settings: { lspServers: servers } });
      notify('Server LSP tersimpan.');
    } catch (error) { notify(errorText(error), true); }
    finally { saving = false; }
  }

  async function toggleSetting(key: 'memoryEnabled' | 'onDemandTools' | 'crossVerifyEnabled', value: boolean) {
    try {
      await mutate('/api/settings', { settings: { [key]: value } });
    } catch (error) { notify(errorText(error), true); }
  }

  async function saveShellRules() {
    const rules: { prefix: string; decision: string }[] = [];
    for (const line of shellRulesText.split('\n')) {
      const entry = line.trim();
      if (!entry) continue;
      const eq = entry.lastIndexOf('=');
      if (eq <= 0) { notify(`Baris aturan shell tidak valid: "${entry}" (format awalan=allow|prompt|deny).`, true); return; }
      const decision = entry.slice(eq + 1).trim();
      if (!['allow', 'prompt', 'deny'].includes(decision)) { notify(`Keputusan aturan shell harus allow, prompt, atau deny: "${entry}".`, true); return; }
      rules.push({ prefix: entry.slice(0, eq).trim(), decision });
    }
    saving = true;
    try {
      await mutate('/api/settings', { settings: { shellRules: rules } });
      notify('Aturan awalan shell tersimpan.');
    } catch (error) { notify(errorText(error), true); }
    finally { saving = false; }
  }

  async function setVerifierSeat(code: string) {
    try {
      await mutate('/api/settings', { settings: { verifierSeat: code } });
    } catch (error) { notify(errorText(error), true); }
  }

  async function setPolicy(tool: string, policy: string) {
    const next = { ...policies };
    if (policy === 'allow') delete next[tool];
    else next[tool] = policy;
    localPolicies = next;
    try {
      await mutate('/api/settings', { settings: { toolPolicies: next } });
    } catch (error) { localPolicies = null; notify(errorText(error), true); }
  }

  async function deleteMemory(id: string) {
    try {
      await apiDelete(`/api/memories/${id}`);
      memories = memories.filter((m) => m.id !== id);
      notify('Memori dihapus.');
    } catch (error) { notify(errorText(error), true); }
  }
</script>

<section class="settings-section">
  <h3>Tool agen (omp)</h3>
  <p class="section-hint">GitHub, language server (LSP), memori durable, katalog tool on-demand, dan kebijakan per tool untuk tool kursi gaya omp.</p>

  <label>Token GitHub (untuk tool github_*)
    <input type="password" bind:value={githubToken} placeholder={settings?.hasGithubToken ? 'Token tersimpan (isi untuk mengganti)' : 'ghp_… / github_pat_…'} autocomplete="off" />
  </label>
  <span class="field-hint">Tanpa token, github_read/search/actions hanya membaca repo publik. Token tidak pernah ditampilkan dan dikosongkan di cadangan.</span>
  <button class="secondary-button" type="button" disabled={saving} onclick={saveToken}>Simpan token</button>

  <label>Server LSP per bahasa (satu per baris: bahasa=perintah)
    <textarea class="omp-textarea" bind:value={lspText} placeholder="go=gopls&#10;python=pylsp" rows="3"></textarea>
  </label>
  <span class="field-hint">Kosong = bawaan (go→gopls, python→pylsp, typescript→typescript-language-server, rust→rust-analyzer) bila terpasang.</span>
  <button class="secondary-button" type="button" disabled={saving} onclick={saveLSP}>Simpan server LSP</button>

  <label class="toggle-row">
    <span><strong>Memori durable bersama</strong><small>Tool memory_*/learn menyimpan fakta lintas ruang (maks 500).</small></span>
    <input type="checkbox" checked={settings?.memoryEnabled ?? true} onchange={(e) => void toggleSetting('memoryEnabled', (e.currentTarget as HTMLInputElement).checked)} />
  </label>

  <label class="toggle-row">
    <span><strong>Katalog tool on-demand</strong><small>System prompt hanya memuat deskripsi tool inti; sisanya diambil lewat tool_info.</small></span>
    <input type="checkbox" checked={settings?.onDemandTools ?? false} onchange={(e) => void toggleSetting('onDemandTools', (e.currentTarget as HTMLInputElement).checked)} />
  </label>

  <label>Aturan awalan perintah shell (satu per baris: awalan=allow|prompt|deny)
    <textarea class="omp-textarea" bind:value={shellRulesText} placeholder="git status=allow&#10;rm=deny" rows="3"></textarea>
  </label>
  <span class="field-hint">allow = jalan tanpa persetujuan (hanya perintah sederhana non-berbahaya), prompt = minta persetujuanmu, deny = dilarang. Tanpa aturan cocok, shell selalu minta persetujuan.</span>
  <button class="secondary-button" type="button" disabled={saving} onclick={saveShellRules}>Simpan aturan shell</button>

  <label class="toggle-row">
    <span><strong>Verifikasi lintas-kursi</strong><small>Tugas kode diverifikasi kursi pemeriksa terpisah sebelum balasan ditutup; bila tidak ada pemeriksa, verifikasi kursi penulis berlaku dengan catatan jujur.</small></span>
    <input type="checkbox" checked={settings?.crossVerifyEnabled ?? true} onchange={(e) => void toggleSetting('crossVerifyEnabled', (e.currentTarget as HTMLInputElement).checked)} />
  </label>

  <label>Kursi pemeriksa
    <select aria-label="Kursi pemeriksa" value={settings?.verifierSeat ?? ''} onchange={(e) => void setVerifierSeat((e.currentTarget as HTMLSelectElement).value)}>
      <option value="">Otomatis (kursi peninjau / integrator)</option>
      {#each current?.seats ?? [] as item (item.code)}<option value={item.code}>{item.name} ({item.code})</option>{/each}
    </select>
  </label>

  <h4 class="omp-subtitle">Kebijakan per tool</h4>
  <p class="section-hint">allow = langsung jalan, prompt = minta persetujuanmu dulu, deny = dilarang.</p>
  <div class="policy-list">
    {#each tools as tool (tool)}
      <div class="policy-row">
        <code>{tool}</code>
        <select aria-label={`Kebijakan tool ${tool}`} value={policies[tool] ?? 'allow'} onchange={(e) => void setPolicy(tool, (e.currentTarget as HTMLSelectElement).value)}>
          <option value="allow">allow</option>
          <option value="prompt">prompt</option>
          <option value="deny">deny</option>
        </select>
      </div>
    {/each}
  </div>

  <h4 class="omp-subtitle">Memori durable ({memories.length})</h4>
  {#if memories.length === 0}
    <p class="section-hint">Belum ada memori tersimpan.</p>
  {:else}
    <div class="memory-list">
      {#each memories as memory (memory.id)}
        <div class="memory-row">
          <span class="memory-text">{memory.text}{#if memory.tags?.length}<small> [{memory.tags.join(', ')}]</small>{/if}</span>
          <button class="text-button danger-text" type="button" onclick={() => void deleteMemory(memory.id)}>Hapus</button>
        </div>
      {/each}
    </div>
  {/if}
</section>
