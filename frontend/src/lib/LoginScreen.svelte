<script lang="ts">
  import { errorText } from './api';

  let { onLogin, notify }: {
    onLogin: (pin: string, totp: string) => Promise<void>;
    notify: (text: string, error?: boolean) => void;
  } = $props();

  let pinInput = $state('');
  let totpInput = $state('');
  let needTotp = $state(false);
  let pinBusy = $state(false);

  async function submitLogin(event: SubmitEvent) {
    event.preventDefault();
    if (pinBusy) return;
    pinBusy = true;
    try {
      await onLogin(pinInput, totpInput.trim());
      pinInput = '';
      totpInput = '';
      needTotp = false;
    } catch (error) {
      // PIN benar tetapi server meminta faktor kedua: tampilkan kolom
      // kode TOTP dan biarkan PIN terisi agar pemilik tinggal lanjut.
      if (errorText(error) === 'Kode TOTP diperlukan.') {
        needTotp = true;
        notify('PIN benar. Masukkan kode TOTP dari aplikasi authenticator.');
      } else {
        notify(errorText(error), true);
      }
    } finally {
      pinBusy = false;
    }
  }
</script>

<main class="login-screen">
  <form class="login-card" onsubmit={submitLogin}>
    <p class="eyebrow">MUSEHOOD</p>
    <h1>Masukkan PIN</h1>
    <p>Grup ini dilindungi PIN aplikasi. Halaman terkunci lagi setiap dimuat ulang.</p>
    <label>PIN<input bind:value={pinInput} type="password" autocomplete="current-password" required maxlength="64" placeholder="PIN"></label>
    {#if needTotp}
      <label>Kode TOTP<input bind:value={totpInput} type="text" inputmode="numeric" autocomplete="one-time-code" required maxlength="6" placeholder="6 digit dari authenticator"></label>
    {/if}
    <button class="primary-button" type="submit" disabled={pinBusy}>Masuk</button>
  </form>
</main>
