<script lang="ts">
  import { NOTIFY_KEY } from './desktopNotify';
  import { i18n, setLocale, t, type Locale } from './i18n.svelte';
  import type { GatewayProvider, ReviewLevel, SeatEdit } from './types';

  let notifyOn = $state(typeof localStorage !== 'undefined' && localStorage.getItem(NOTIFY_KEY) === '1');

  async function toggleNotify(event: Event) {
    const input = event.currentTarget as HTMLInputElement;
    if (input.checked) {
      if (typeof Notification === 'undefined') { input.checked = false; return; }
      const permission = await Notification.requestPermission();
      if (permission !== 'granted') { input.checked = false; notifyOn = false; return; }
      localStorage.setItem(NOTIFY_KEY, '1');
      notifyOn = true;
    } else {
      localStorage.setItem(NOTIFY_KEY, '0');
      notifyOn = false;
    }
  }

  let {
    roundRobin = $bindable(true), reviewLevel = $bindable<ReviewLevel>('Sedang'),
    integratorSeat = $bindable('MUSE'), imageProviderId = $bindable(''), imageModel = $bindable(''), providers = [], demoFallback = $bindable(false), toolsEnabled = $bindable(true), codeToolEnabled = $bindable(true), streamingEnabled = $bindable(true),
    responseCacheEnabled = $bindable(false), chainReplies = $bindable(false), density = $bindable('normal'),
    nativeToolsEnabled = $bindable(true), loadBalanceProviders = $bindable(false), parallelMode = $bindable(false),
    webhookUrl = $bindable(''), webhookEnabled = $bindable(false),
    telegramBotToken = $bindable(''), telegramChatId = $bindable(''), telegramEnabled = $bindable(false), hasTelegramToken = false,
    theme = $bindable('light'), fontSize = $bindable('M'),
    autoReview = $bindable(false), reviewerSeat = $bindable(''),
    dailySummaryEnabled = $bindable(false), dailySummaryTime = $bindable('21:00'), dailySummaryChannel = $bindable('inbox'),
    maxToolRounds = $bindable(12),
    modelHealthMinutes = $bindable(30),
    seats,
  }: {
    roundRobin?: boolean;
    reviewLevel?: ReviewLevel;
    integratorSeat?: string;
    imageProviderId?: string;
    imageModel?: string;
    providers?: GatewayProvider[];
    demoFallback?: boolean;
    toolsEnabled?: boolean;
    codeToolEnabled?: boolean;
    streamingEnabled?: boolean;
    responseCacheEnabled?: boolean;
    chainReplies?: boolean;
    density?: string;
    nativeToolsEnabled?: boolean;
    loadBalanceProviders?: boolean;
    parallelMode?: boolean;
    webhookUrl?: string;
    webhookEnabled?: boolean;
    telegramBotToken?: string;
    telegramChatId?: string;
    telegramEnabled?: boolean;
    hasTelegramToken?: boolean;
    theme?: string;
    fontSize?: string;
    autoReview?: boolean;
    reviewerSeat?: string;
    dailySummaryEnabled?: boolean;
    dailySummaryTime?: string;
    dailySummaryChannel?: string;
    maxToolRounds?: number;
    modelHealthMinutes?: number;
    seats: SeatEdit[];
  } = $props();

  const levels: ReviewLevel[] = ['Longgar', 'Santai', 'Sedang', 'Ketat'];
</script>

<section class="settings-section">
  <h3>Cara berdiskusi</h3>
  <label class="toggle-row"><span><strong>Diskusi Bergilir</strong><small>Semua kursi membalas bergiliran. Jika mati, hanya Muse tanpa @mention.</small></span><input id="roundRobin" type="checkbox" role="switch" bind:checked={roundRobin}></label>
  <label>Level Review<select id="reviewLevel" bind:value={reviewLevel}>{#each levels as level (level)}<option value={level}>{level}</option>{/each}</select></label>
  <p class="field-hint">Mengatur ketajaman pemeriksaan kursi Peninjau.</p>
  <label>Kursi integrator<select id="integratorSeat" bind:value={integratorSeat}>{#each seats as item (item.code)}<option value={item.code}>{item.name} ({item.code})</option>{/each}</select></label>
  <p class="field-hint">Kursi yang menutup pipeline "Tugas:" (Hasil Akhir - Integrasi) dan menjawab "Tanya Progres". Bawaan: Muse (MUSE).</p>
  <label>Provider gambar<select id="imageProviderId" bind:value={imageProviderId}><option value="">Sama dengan kursi (bawaan)</option>{#each providers as item (item.id)}<option value={item.id}>{item.name}{item.alias ? ` (${item.alias})` : ''}</option>{/each}</select></label>
  <label>Model gambar<input id="imageModel" bind:value={imageModel} placeholder="mis. gpt-image-1"></label>
  <p class="field-hint">Provider dan model khusus tool generate_image. Kosongkan untuk memakai provider kursi; bila provider tidak punya endpoint gambar, aplikasi memakai layanan gambar gratis Pollinations.</p>
  <label class="toggle-row"><span><strong>Fallback demo</strong><small>Simulasi berlabel DEMO jika chat gateway gagal. Tidak berlaku untuk Muse atau gambar.</small></span><input id="demoFallback" type="checkbox" role="switch" bind:checked={demoFallback}></label>
  <label class="toggle-row"><span><strong>Tool untuk kursi gateway</strong><small>Kursi gateway dapat memakai tool saat menjawab: pencarian web, mengambil halaman web, membaca/menulis/mengubah/mengunduh file di folder kerja (sandbox), membuat gambar, menyimpan catatan ke memori kursi, dan waktu sekarang. Menghapus file menunggu persetujuanmu. Kursi meneruskan memakai tool sampai tugas tuntas, hingga batas putaran di bawah.</small></span><input id="toolsEnabled" type="checkbox" role="switch" bind:checked={toolsEnabled}></label>
  {#if toolsEnabled}<label>Putaran tool maksimum per balasan<input id="maxToolRounds" type="number" min="1" max="25" step="1" bind:value={maxToolRounds}></label>
  <label>Cek kesehatan model berkala (menit, 0 = mati)<input id="modelHealthMinutes" type="number" min="0" max="1440" step="1" bind:value={modelHealthMinutes}></label>
  <p class="field-hint">Berapa kali kursi boleh memakai tool dalam satu balasan (tulis → jalankan → perbaiki → verifikasi). Bawaan 12, rentang 1–25. Bila batas tercapai sebelum tugas tuntas, kursi menyatakannya dengan jujur.</p>{/if}
  <label class="toggle-row"><span><strong>Notifikasi browser</strong><small>Tampilkan banner + bunyi saat kursi selesai membalas, kursi error, atau persetujuan menunggu — hanya bila tab aplikasi sedang tidak dilihat. Nada bunyi beda tiap kejadian. Izin notifikasi diminta dari browser perangkat ini.</small></span><input id="notifyEnabled" type="checkbox" role="switch" checked={notifyOn} onchange={toggleNotify}></label>
  <label class="toggle-row"><span><strong>Streaming balasan</strong><small>Teks balasan kursi gateway muncul bertahap selagi model menjawab. Bila gateway tidak mendukung streaming, aplikasi otomatis memakai cara biasa.</small></span><input id="streamingEnabled" type="checkbox" role="switch" bind:checked={streamingEnabled}></label>
  <label class="toggle-row"><span><strong>Cache respons</strong><small>Balasan identik dari model yang sama dipakai ulang dari cache selama 10 menit tanpa memanggil gateway. Hanya berlaku untuk jalur non-streaming.</small></span><input id="responseCacheEnabled" type="checkbox" role="switch" bind:checked={responseCacheEnabled}></label>
  <label class="toggle-row"><span><strong>Balasan berantai</strong><small>Pada diskusi bergilir, kursi berikutnya diminta menanggapi balasan kursi sebelumnya secara eksplisit (menyebut namanya) dan pesan ditautkan sebagai balasan.</small></span><input id="chainReplies" type="checkbox" role="switch" bind:checked={chainReplies}></label>
  <label class="toggle-row"><span><strong>{t('nativeTools')}</strong><small>{t('nativeToolsHint')}</small></span><input id="nativeToolsEnabled" type="checkbox" role="switch" bind:checked={nativeToolsEnabled}></label>
  <label class="toggle-row"><span><strong>{t('loadBalance')}</strong><small>{t('loadBalanceHint')}</small></span><input id="loadBalanceProviders" type="checkbox" role="switch" bind:checked={loadBalanceProviders}></label>
  <label class="toggle-row"><span><strong>{t('parallelMode')}</strong><small>{t('parallelModeHint')}</small></span><input id="parallelMode" type="checkbox" role="switch" bind:checked={parallelMode}></label>
  <label class="toggle-row"><span><strong>{t('webhook')}</strong><small>{t('webhookHint')}</small></span><input id="webhookEnabled" type="checkbox" role="switch" bind:checked={webhookEnabled}></label>
  {#if webhookEnabled}<label>{t('webhookUrl')}<input id="webhookUrl" maxlength="500" placeholder="https://contoh.com/hook" autocomplete="off" spellcheck="false" bind:value={webhookUrl}></label>{/if}
  <label class="toggle-row"><span><strong>{t('telegramBridge')}</strong><small>{t('telegramBridgeHint')}</small></span><input id="telegramEnabled" type="checkbox" role="switch" bind:checked={telegramEnabled}></label>
  {#if telegramEnabled}
    <label>{t('telegramToken')}<input id="telegramBotToken" type="password" maxlength="200" placeholder={hasTelegramToken ? '•••••••• (tersimpan)' : '123456:ABC-DEF…'} autocomplete="off" bind:value={telegramBotToken}></label>
    <label>{t('telegramChatId')}<input id="telegramChatId" maxlength="30" placeholder="123456789" autocomplete="off" spellcheck="false" bind:value={telegramChatId}></label>
  {/if}
  <label>Kepadatan tampilan<select id="densitySelect" bind:value={density}><option value="normal">Normal</option><option value="compact">Kompak</option></select></label>
  <label class="toggle-row"><span><strong>Tool coding (run_code & run_shell)</strong><small>Kursi gateway dapat menjalankan kode Python/JavaScript dan perintah shell di sandbox terisolasi (user nobody, tanpa jaringan, maks 10 detik). Kode berbahaya dan semua perintah shell menunggu persetujuanmu di banner chat sebelum dijalankan.</small></span><input id="codeToolEnabled" type="checkbox" role="switch" bind:checked={codeToolEnabled}></label>
  <label>{t('theme')}<select id="themeSelect" bind:value={theme}><option value="light">{t('themeLight')}</option><option value="dark">{t('themeDark')}</option><option value="auto">{t('themeAuto')}</option></select></label>
  <label>{t('fontSize')}<select id="fontSizeSelect" bind:value={fontSize}><option value="S">{t('fontSmall')}</option><option value="M">{t('fontMedium')}</option><option value="L">{t('fontLarge')}</option></select></label>
  <label>{t('language')}<select id="localeSelect" value={i18n.locale} onchange={(e) => setLocale((e.currentTarget as HTMLSelectElement).value as Locale)}><option value="id">Bahasa Indonesia</option><option value="en">English</option></select></label>
  <label class="toggle-row"><span><strong>Koreksi otomatis balasan</strong><small>Sebelum ditampilkan, balasan kursi diperiksa kursi peninjau dan diperbaiki hanya bila ada kesalahan nyata. Teks asli tetap bisa dilihat di pesan.</small></span><input id="autoReview" type="checkbox" role="switch" bind:checked={autoReview}></label>
  {#if autoReview}<label>Kursi peninjau<select id="reviewerSeat" bind:value={reviewerSeat}><option value="">Kursi integrator</option>{#each seats as item (item.code)}<option value={item.code}>{item.name} ({item.code})</option>{/each}</select></label>{/if}
  <label class="toggle-row"><span><strong>Ringkasan harian terjadwal</strong><small>Setiap hari pada jam yang ditentukan (WIB), kursi integrator merangkum diskusi hari ini dari semua ruang.</small></span><input id="dailySummaryEnabled" type="checkbox" role="switch" bind:checked={dailySummaryEnabled}></label>
  {#if dailySummaryEnabled}
    <label>Jam ringkasan (WIB)<input id="dailySummaryTime" type="time" bind:value={dailySummaryTime}></label>
    <label>Saluran ringkasan<select id="dailySummaryChannel" bind:value={dailySummaryChannel}><option value="inbox">Pesan di ruang utama saja</option><option value="webhook">Webhook</option><option value="telegram">Telegram</option></select></label>
  {/if}
</section>
