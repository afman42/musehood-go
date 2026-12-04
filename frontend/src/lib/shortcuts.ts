// Pemetaan shortcut keyboard (fitur 33). Logika murni agar bisa diuji
// unit tanpa DOM; halaman yang menjalankan aksinya.

export type ShortcutAction = 'search' | 'send' | 'focusComposer' | 'closeDialog' | 'help' | `room${number}`;

export type ShortcutEvent = {
  key: string;
  ctrlKey?: boolean;
  metaKey?: boolean;
  altKey?: boolean;
  shiftKey?: boolean;
};

// shortcutAction menentukan aksi untuk satu peristiwa keyboard.
// inInput=true bila fokus sedang di input/textarea/select/editor.
export function shortcutAction(event: ShortcutEvent, inInput: boolean): ShortcutAction | null {
  const mod = Boolean(event.ctrlKey || event.metaKey);
  if (mod && (event.key === 'k' || event.key === 'K')) return 'search';
  if (mod && event.key === 'Enter') return 'send';
  if (mod && event.key === '/') return 'focusComposer';
  if (event.key === 'Escape') return 'closeDialog';
  if (event.altKey && !mod && /^[1-9]$/.test(event.key)) return `room${event.key}` as ShortcutAction;
  if (event.key === '?' && !inInput && !mod && !event.altKey) return 'help';
  return null;
}

// escapeTarget menentukan apa yang ditutup tombol Escape, dari yang
// paling atas: pemilih emoji, bilah pencarian, lalu dialog terbuka.
export function escapeTarget(state: { pickerOpen: boolean; searchOpen: boolean; dialogOpen: boolean }): 'picker' | 'search' | 'dialog' | null {
  if (state.pickerOpen) return 'picker';
  if (state.searchOpen) return 'search';
  if (state.dialogOpen) return 'dialog';
  return null;
}

// roomForShortcut memilih ruang untuk aksi Alt+1..9: ruang terarsip
// dilewati, ruang terpin didahulukan. Urutan daftar asli tidak diubah.
export function roomForShortcut<T extends { archived?: boolean; pinned?: boolean }>(
  rooms: T[],
  action: ShortcutAction,
): T | undefined {
  if (!action.startsWith('room')) return undefined;
  const visible = rooms
    .filter((room) => !room.archived)
    .sort((a, b) => Number(b.pinned ?? false) - Number(a.pinned ?? false));
  return visible[Number(action.slice(4)) - 1];
}
