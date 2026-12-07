<script lang="ts">
  import { tick } from 'svelte';
  import { api, dismissBackdrop } from './api';
  import { closeDocumentViewer, type DocumentViewerTarget } from './documentViewer.svelte';
  import type { RoomDocumentDetail } from './types';

  let dialog: HTMLDialogElement;
  let target = $state<DocumentViewerTarget | null>(null);
  let detail = $state<RoomDocumentDetail | null>(null);
  let loading = $state(false);
  let error = $state('');

  export async function open(next: DocumentViewerTarget) {
    target = next;
    detail = null;
    error = '';
    loading = true;
    if (!dialog.open) dialog.showModal();
    try {
      detail = await api<RoomDocumentDetail>(`/api/rooms/${next.roomId}/documents/${next.docId}`);
    } catch (e) {
      error = e instanceof Error ? e.message : 'Gagal memuat dokumen.';
    } finally {
      loading = false;
    }
    if (next.chunk) {
      await tick();
      document.getElementById(`chunk-${next.chunk}`)?.scrollIntoView({ block: 'center' });
    }
  }

  function close() {
    dialog.close();
    closeDocumentViewer();
  }
</script>

<dialog bind:this={dialog} id="documentChunksDialog" class="mention-dialog document-chunks-dialog" aria-labelledby="documentChunksTitle" onclick={(event) => dismissBackdrop(event, dialog)} onclose={closeDocumentViewer}>
  <div class="mention-heading"><h2 id="documentChunksTitle">Potongan dokumen</h2><button class="icon-button" type="button" aria-label="Tutup penampil potongan" onclick={close}>✕</button></div>
  {#if loading}
    <p>Memuat potongan…</p>
  {:else if error}
    <p class="field-hint">{error}</p>
  {:else if detail}
    <p><strong>{detail.name}</strong> <span class="field-hint">· {detail.chunks.length} potongan · {detail.status ?? 'siap'}</span></p>
    {#if target?.score !== undefined && target?.chunk !== undefined}
      <p class="field-hint">Potongan {target.chunk} dipilih dengan skor relevansi {target.score}.</p>
    {/if}
    <ol class="chunk-list">
      {#each detail.chunks as chunk (chunk.n)}
        <li id="chunk-{chunk.n}" class={['chunk-item', { 'chunk-highlight': target?.chunk === chunk.n }]}>
          <div class="chunk-head"><span>Potongan {chunk.n}</span>{#if target?.chunk === chunk.n && target?.score !== undefined}<span>skor {target.score}</span>{/if}</div>
          <p class="chunk-text">{chunk.text}</p>
        </li>
      {/each}
    </ol>
  {/if}
  <div class="seat-info-actions">
    <button class="secondary-button" type="button" onclick={close}>Tutup</button>
  </div>
</dialog>
