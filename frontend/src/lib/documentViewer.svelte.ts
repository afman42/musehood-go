// Penampil potongan dokumen (fitur 33): satu target bersama yang dibuka
// dari chip sumber di balasan kursi atau dari daftar dokumen ruang.
// Halaman memantau target ini dan membuka DocumentChunksDialog.
export type DocumentViewerTarget = {
  roomId: string;
  docId: string;
  // Nomor potongan 1-based yang disorot saat dialog dibuka; kosong
  // berarti tampilkan semua potongan tanpa sorotan.
  chunk?: number;
  // Skor relevansi potongan saat dibuka dari hasil pencarian.
  score?: number;
};

export const documentViewer = $state<{ target: DocumentViewerTarget | null }>({ target: null });

export function openDocumentChunk(roomId: string, docId: string, chunk?: number, score?: number) {
  documentViewer.target = { roomId, docId, chunk, score };
}

export function closeDocumentViewer() {
  documentViewer.target = null;
}
