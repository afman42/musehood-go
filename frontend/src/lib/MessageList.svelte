<script lang="ts">
  import MessageBubble from './MessageBubble.svelte';
  import { keepMessageFocus } from './focus';
  import { messageAuthorName } from './format';
  import type { Message, Seat, State } from './types';

  let {
    container = $bindable(),
    current,
    roomSeats,
    editingId,
    editText = $bindable(''),
    reactFor,
    emojis,
    query,
    localMessages,
    onSuggest,
    onReply,
    onToggleReactPicker,
    onReact,
    onPin,
    onEditStart,
    onEditSave,
    onEditCancel,
    onDelete,
    onJumpQuote,
    onImageLoad,
    onMentionClick,
    onRegenerate,
    onRerun,
    onFork,
    onBranch,
    onTags,
    onExport,
    onRate,
    onPickAB,
  }: {
    container?: HTMLElement;
    current: State | undefined;
    roomSeats: Seat[];
    editingId: string;
    editText?: string;
    reactFor: string;
    emojis: string[];
    query: string;
    localMessages: Array<{ id: string; text: string }>;
    onSuggest: (text: string) => void;
    onReply: (message: Message) => void;
    onToggleReactPicker: (message: Message) => void;
    onReact: (message: Message, emoji: string) => void;
    onPin: (message: Message) => void;
    onEditStart: (message: Message) => void;
    onEditSave: (event: SubmitEvent) => void;
    onEditCancel: () => void;
    onDelete: (message: Message) => void;
    onJumpQuote: (id: string) => void;
    onImageLoad: () => void;
    onMentionClick: (seat: Seat) => void;
    onRegenerate: (message: Message) => void;
    onRerun: (message: Message) => void;
    onFork: (message: Message) => void;
    onBranch: (message: Message) => void;
    onTags: (message: Message, tags: string[]) => void;
    onExport: (message: Message) => void;
    onRate: (message: Message, clicked: number) => void;
    onPickAB: (message: Message) => void;
  } = $props();

  const day = new Intl.DateTimeFormat('id-ID');
  const fullDay = new Intl.DateTimeFormat('id-ID', { day: 'numeric', month: 'long', year: 'numeric' });

  function authorName(message: Message): string {
    return messageAuthorName(message, current?.owner.name ?? '', current?.seats ?? []);
  }
</script>

<section bind:this={container} id="messages" class="messages" aria-label="Percakapan grup" aria-live="polite" aria-relevant="additions text" onpointerdown={keepMessageFocus}>
  {#if !current}
    <div class="loading-state">Memuat percakapan…</div>
  {:else if !current.messages.length}
    <div class="empty-state">
      <img src={current.group.avatar} alt="Ikon grup"><p class="eyebrow">SELAMAT DATANG DI GRUP</p>
      <h2>Satu ruang.<br>Tujuh sudut pandang.</h2>
      <p>{current.owner.name} bersama tujuh kursi AI. Bagikan ide, selesaikan tugas, dan temukan jawaban dari beragam peran.</p>
      <div class="suggestions">
        <button type="button" onclick={() => onSuggest('Tugas: ')}>Mulai sebuah tugas</button>
        <button type="button" onclick={() => onSuggest('Gambar: ')}>Buat sebuah gambar</button>
        <button type="button" onclick={() => onSuggest(`@${current?.seats[0].name ?? 'Muse'} `)}>Sapa {current.seats[0].name}</button>
      </div>
      <p class="empty-note">Muse terhubung melalui antrean pekerja lokal.</p>
    </div>
  {:else}
    {#snippet bubble(message: Message)}
      {@const own = message.authorType === 'owner'}
      {@const seat = current.seats.find(s => s.code === message.seat)}
      {@const authorIdentity = own ? current.owner : seat}
      {@const quoted = message.replyTo ? current.messages.find(m => m.id === message.replyTo) : undefined}
      <MessageBubble
        {message} {seat} seats={roomSeats} {own}
        name={own ? (message.author || authorIdentity?.name || '') : (authorIdentity?.name ?? message.seat ?? '')}
        avatar={authorIdentity?.avatar ?? '/avatars/group.svg'}
        {quoted}
        quotedAuthorName={quoted ? authorName(quoted) : ''}
        editing={editingId === message.id}
        bind:editText
        reactOpen={reactFor === message.id}
        {emojis}
        {query}
        onReply={() => onReply(message)}
        onToggleReactPicker={() => onToggleReactPicker(message)}
        onReact={(emoji) => onReact(message, emoji)}
        onPin={() => onPin(message)}
        onEditStart={() => onEditStart(message)}
        {onEditSave}
        {onEditCancel}
        onDelete={() => onDelete(message)}
        {onJumpQuote}
        {onImageLoad}
        {onMentionClick}
        onRegenerate={() => onRegenerate(message)}
        onRerun={() => onRerun(message)}
        onFork={() => onFork(message)}
        onBranch={() => onBranch(message)}
        onTags={(tags) => onTags(message, tags)}
        onExport={() => onExport(message)}
        onRate={(clicked) => onRate(message, clicked)}
        onPickAB={() => onPickAB(message)}
      />
    {/snippet}
    {#each current.messages as message, index (message.id)}
      {@const date = new Date(message.createdAt)}
      {@const prev = current.messages[index - 1]}
      {@const next = current.messages[index + 1]}
      {#if index === 0 || day.format(date) !== day.format(new Date(current.messages[index - 1].createdAt))}
        <div class="date-divider"><span>{day.format(date) === day.format(new Date()) ? 'Hari ini' : fullDay.format(date)}</span></div>
      {/if}
      {#if message.abLabel === 'B' && prev?.abGroup && prev.abGroup === message.abGroup}
        <!-- sudah dirender berdampingan dengan model A -->
      {:else if message.abLabel === 'A' && next?.abGroup === message.abGroup && next.abLabel === 'B'}
        <div class="ab-pair">{@render bubble(message)}{@render bubble(next)}</div>
      {:else}
        {@render bubble(message)}
      {/if}
    {/each}
    {#each localMessages as local (local.id)}
      <article class="message local-message" data-message-id={local.id}>
        <img class="message-avatar" src={current.group.avatar} alt="Musehood">
        <div class="bubble">
          <div class="message-meta"><span class="author-name">Musehood</span><span class="author-role">Bantuan lokal</span></div>
          <div class="message-text local-text">{local.text}</div>
        </div>
      </article>
    {/each}
  {/if}
</section>
