<script lang="ts">
  let { avatar, avatarAlt, name, subtitle, hasPin, settingsBusy, onSearch, onToggleTheme, onOpenSettings, onLock }: {
    avatar: string;
    avatarAlt: string;
    name: string;
    subtitle: string;
    hasPin: boolean;
    settingsBusy: boolean;
    onSearch: () => void;
    onToggleTheme: () => void;
    onOpenSettings: () => void;
    onLock: () => void;
  } = $props();
</script>

<header class="group-header">
  <img id="groupAvatar" class="group-avatar" src={avatar} alt={avatarAlt} width="42" height="42">
  <div class="group-heading">
    <h1 id="groupName" title={name}>{name}</h1>
    <p id="groupSubtitle">{subtitle}</p>
  </div>
  <div class="header-actions">
    <button id="searchToggle" class="icon-button" type="button" aria-label="Cari pesan" title="Cari pesan" onclick={onSearch}>
      <svg viewBox="0 0 24 24" aria-hidden="true"><circle cx="10.5" cy="10.5" r="6.5"/><path d="m15.5 15.5 5 5"/></svg>
    </button>
    <button id="darkToggle" class="icon-button" type="button" aria-label="Mode gelap" title="Mode gelap/terang" onclick={onToggleTheme}>
      <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M20 13.5A8.5 8.5 0 0 1 10.5 4 8.5 8.5 0 1 0 20 13.5Z"/></svg>
    </button>
    <button id="openSettings" class="icon-button" type="button" aria-label="Pengaturan grup" title="Pengaturan grup" aria-busy={settingsBusy} onclick={onOpenSettings}>
      <svg viewBox="0 0 24 24" aria-hidden="true"><path d="m9.7 3-.6 2.2-2 .9L5 5.5 2.8 9.3l1.6 1.6v2.2l-1.6 1.6L5 18.5l2.1-.6 2 .9.6 2.2h4.6l.6-2.2 2-.9 2.1.6 2.2-3.8-1.6-1.6v-2.2l1.6-1.6L19 5.5l-2.1.6-2-.9L14.3 3Z"/><circle cx="12" cy="12" r="3.2"/></svg>
    </button>
    {#if hasPin}
      <button id="lockApp" class="icon-button" type="button" aria-label="Kunci aplikasi" title="Kunci aplikasi" onclick={onLock}>
        <svg viewBox="0 0 24 24" aria-hidden="true"><rect x="5" y="11" width="14" height="9" rx="2"/><path d="M8 11V7a4 4 0 0 1 8 0v4"/><circle cx="12" cy="15.5" r="1.6"/></svg>
      </button>
    {/if}
  </div>
</header>
