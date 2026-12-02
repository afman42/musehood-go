// Helper scroll daftar pesan: dipakai halaman untuk auto-scroll,
// lompat ke pesan, dan sinkronisasi viewport mobile.

// isNearBottom benar bila elemen scroll berada dalam `threshold` px
// dari bawah — ambang yang sama dipakai untuk memutuskan auto-scroll
// saat pesan baru masuk.
export function isNearBottom(el: HTMLElement, threshold = 120): boolean {
  return el.scrollHeight - el.scrollTop - el.clientHeight < threshold;
}

// highlightMessage menggulir ke pesan ber-id dan menyorotnya sesaat.
// Mengembalikan false bila pesan tidak ada di DOM (sudah dihapus).
export function highlightMessage(container: HTMLElement, id: string): boolean {
  const target = container.querySelector(`[data-message-id="${id}"]`);
  if (!target) return false;
  target.scrollIntoView({ block: 'center', behavior: 'smooth' });
  target.classList.add('search-hit');
  setTimeout(() => target.classList.remove('search-hit'), 1600);
  return true;
}

// waitForPaint menunggu dua frame animasi agar perubahan DOM sempat
// terlukis sebelum overlay muatan ditutup.
export function waitForPaint(): Promise<void> {
  return new Promise<void>((resolve) => requestAnimationFrame(() => requestAnimationFrame(() => resolve())));
}
