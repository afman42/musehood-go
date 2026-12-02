<script lang="ts">
  import type { RoomBranch } from './types';

  let { branches, activeBranch, onSwitch }: {
    branches: RoomBranch[];
    activeBranch: string;
    onSwitch: (branchId: string) => void;
  } = $props();
</script>

<nav class="room-bar branch-bar" aria-label="Branch percakapan">
  {#each branches as branch, index (branch.id)}
    <button class={['room-chip', { active: activeBranch === branch.id }]} type="button" title={`Branch ${index + 1} (${branch.messageCount} pesan)`} onclick={() => onSwitch(branch.id)}>{branch.id === 'main' ? '⎇ Utama' : `⎇ Branch ${index + 1}`}</button>
  {/each}
</nav>
