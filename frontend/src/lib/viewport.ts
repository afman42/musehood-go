import { isNearBottom } from './scroll';

// Keyboard virtual mobile: samakan tinggi .app dengan visualViewport
// (--app-height) agar komposer tetap tepat di atas keyboard tanpa
// halaman melompat. Browser yang mengabaikan
// interactive-widget=resizes-content menggeser halaman untuk
// menampilkan input yang fokus; scroll jendela dipaksa kembali ke 0
// dan daftar pesan yang sedang di bawah tetap menempel di bawah.
// Mengembalikan fungsi cleanup, atau undefined bila visualViewport
// tidak tersedia.
export function startViewportSync(getContainer: () => HTMLElement | undefined): (() => void) | undefined {
  const vv = window.visualViewport;
  if (!vv) return undefined;
  let lastHeight = 0;
  let maxHeight = 0;
  const syncViewport = () => {
    const height = Math.round(vv.height);
    if (height > maxHeight) maxHeight = height;
    // Kelas kb-open: keyboard virtual terbuka (viewport visual jauh
    // lebih pendek dari tinggi maksimum). Dipakai CSS untuk
    // meringkas komposer; berbasis viewport — bukan fokus — agar
    // ketukan yang mem-blur textarea tidak menggeser layout di
    // tengah ketukan (klik bisa meleset dari tombol di atas komposer).
    document.documentElement.classList.toggle('kb-open', height < maxHeight - 120);
    if (Math.abs(height - lastHeight) > 1) {
      const container = getContainer();
      const wasNearBottom = Boolean(container) && isNearBottom(container!);
      lastHeight = height;
      document.documentElement.style.setProperty('--app-height', `${height}px`);
      if (wasNearBottom) requestAnimationFrame(() => { const el = getContainer(); if (el) el.scrollTop = el.scrollHeight; });
    }
    if (window.scrollY !== 0) window.scrollTo(0, 0);
  };
  syncViewport();
  vv.addEventListener('resize', syncViewport);
  vv.addEventListener('scroll', syncViewport);
  return () => {
    vv.removeEventListener('resize', syncViewport);
    vv.removeEventListener('scroll', syncViewport);
  };
}
