# Tinjauan kode dari prinsip pertama — 30 Nov 2026

Skill review-tips (code review prompt). Sasaran: ruang chat multi-kursi AI yang andal untuk satu pemilik. Ruang lingkup: `internal/musehood` + frontend.

## Diubah

| Lokasi | Perubahan | Bukti | Yang hilang | Verifikasi |
|---|---|---|---|---|
| tools.go `executeCodeDirect` | Dihapus (wrapper tanpa pemanggil) | staticcheck U1000; grep: hanya varian Timeout yang dipanggil | Tidak ada perilaku (kode mati) | go vet + suite backend |

## Ditolak / disengaja (jangan diulang tinjauan berikutnya)

- ST1005 (string error berhuruf kapital + titik): pesan error Musehood Go adalah kalimat Bahasa Indonesia untuk pengguna — gaya disengaja, bukan gaya Go library.
- ST1013 di file tes (literal 401): kosmetik, tidak mengubah perilaku.

## Usulan (menunggu pilihan Arman)

1. **Pecah file besar**: store.go (2.267 baris), tools.go (2.024), http.go (1.924). Pemecahan per domain mengurangi risiko konflik edit, tapi perubahan besar — satu commit terpisah per file dengan suite penuh. **Selesai 4 Des 2026** atas perintah Arman (store 2.316→330, tools 2.096→1.056, http 1.989→519, plus features/gateway/mcp/messages); laporan `docs/refactor-2026-12-04.md`.
2. **Asumsi belum teruji**: jalur PATH fallback sandbox tidak memuat `/usr/local/bin` (temuan upgrade Node VPS 30 Nov — diatasi symlink di VPS). Perbaikan permanen di kode: tambah `/usr/local/bin` ke PATH mode fallback. Belum dilakukan.
