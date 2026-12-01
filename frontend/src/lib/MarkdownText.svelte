<script lang="ts">
  import CodeBlock from './CodeBlock.svelte';
  import { highlightParts, splitMentions } from './format';
  import { parseMarkdown, type Block, type Inline, type ListItem } from './markdown';
  import type { Seat } from './types';

  let { text, seats, query, onMentionClick }: {
    text: string;
    seats: Seat[];
    query: string;
    onMentionClick: (seat: Seat) => void;
  } = $props();

  const blocks = $derived(parseMarkdown(text));
</script>

{#snippet plainText(value: string)}{#each value.split('\n') as line, li (li)}{#if li > 0}<br>{/if}{#each highlightParts(line, query) as part, pi (pi)}{#if typeof part === 'string'}{part}{:else}<mark class="search-mark">{part.hit}</mark>{/if}{/each}{/each}{/snippet}

{#snippet inlines(nodes: Inline[])}{#each nodes as node, ni (ni)}{#if node.type === 'text'}{#each splitMentions(node.text, seats) as segment, si (si)}{#if segment.seat}<button class="mention-link" type="button" title="Lihat info {segment.seat.name}" onclick={() => { const mentioned = segment.seat; if (mentioned) onMentionClick(mentioned); }}>{segment.text}</button>{:else}{@render plainText(segment.text)}{/if}{/each}{:else if node.type === 'strong'}<strong>{@render inlines(node.children)}</strong>{:else if node.type === 'em'}<em>{@render inlines(node.children)}</em>{:else if node.type === 'del'}<del>{@render inlines(node.children)}</del>{:else if node.type === 'code'}<code class="md-inline-code">{node.text}</code>{:else if node.type === 'link'}<a href={node.href} title={node.title} target="_blank" rel="noopener noreferrer">{@render inlines(node.children)}</a>{:else if node.type === 'image'}<img class="md-img" src={node.src} alt={node.alt} title={node.title} loading="lazy">{/if}{/each}{/snippet}

{#snippet listItem(item: ListItem)}{#if item.checked !== undefined}<input class="md-check" type="checkbox" disabled checked={item.checked} aria-label={item.checked ? 'Selesai' : 'Belum selesai'}>{/if}{@render inlines(item.children)}{@render blockList(item.blocks)}{/snippet}

{#snippet blockList(list: Block[])}{#each list as block, bi (bi)}{#if block.type === 'p'}<p class="md-p">{@render inlines(block.children)}</p>{:else if block.type === 'h'}<svelte:element this={'h' + block.level} class="md-h md-h{block.level}">{@render inlines(block.children)}</svelte:element>{:else if block.type === 'code'}<CodeBlock code={block.text} lang={block.lang} />{:else if block.type === 'quote'}<blockquote class="md-quote">{@render blockList(block.blocks)}</blockquote>{:else if block.type === 'ul'}<ul class="md-list">{#each block.items as item, ii (ii)}<li>{@render listItem(item)}</li>{/each}</ul>{:else if block.type === 'ol'}<ol class="md-list" start={block.start}>{#each block.items as item, ii (ii)}<li>{@render listItem(item)}</li>{/each}</ol>{:else if block.type === 'table'}<div class="md-table-wrap"><table class="md-table"><thead><tr>{#each block.header as cell, ci (ci)}<th scope="col" style={block.aligns[ci] ? `text-align:${block.aligns[ci]}` : undefined}>{@render inlines(cell)}</th>{/each}</tr></thead><tbody>{#each block.rows as row, ri (ri)}<tr>{#each row as cell, ci (ci)}<td style={block.aligns[ci] ? `text-align:${block.aligns[ci]}` : undefined}>{@render inlines(cell)}</td>{/each}</tr>{/each}</tbody></table></div>{:else if block.type === 'hr'}<hr class="md-hr">{/if}{/each}{/snippet}

{@render blockList(blocks)}
