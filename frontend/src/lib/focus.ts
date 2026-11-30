// Ketukan pada area non-interaktif (daftar pesan, padding komposer)
// tidak boleh mencuri fokus dari textarea pesan: di mobile blur berarti
// keyboard virtual tertutup dan tampilan melompat naik-turun.
// preventDefault pada pointerdown membatalkan perubahan fokus tanpa
// menghalangi scroll sentuh; elemen interaktif (tombol, tautan, input)
// tidak disentuh.
export function keepMessageFocus(event: PointerEvent) {
  const target = event.target as HTMLElement | null;
  if (!target) return;
  if (target.closest('button, a, input, select, textarea, label, [contenteditable="true"], [role="button"]')) return;
  if (document.activeElement?.id === 'messageInput') event.preventDefault();
}
