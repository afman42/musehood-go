<script lang="ts">
  // Overlay spinner saat chunk dialog malas sedang diunduh; halaman
  // mengisi `name` hanya bila muatan melewati ambang 150 ms.
  let { name }: { name: string | null } = $props();
</script>

{#if name}
  <div class="dialog-loading" role="status" aria-live="polite">
    <span class="dialog-loading-card">
      <span class="spinner" aria-hidden="true"></span>
      <span>Memuat {name}…</span>
    </span>
  </div>
{/if}
