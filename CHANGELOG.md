# Changelog Musehood Go

Catatan rilis lengkap ada di `docs/release-v<versi>-<tanggal>.md`
dan di GitHub Releases. File ini ringkasannya.

## v1.12.28 — 19 Des 2026

15 perbaikan audit pstack + softeng 19 Des 2026: rate limit PIN
tidak bisa dipalsukan lewat `X-Forwarded-For` maupun login
bersamaan, hash PIN PBKDF2, penjaga SSRF menolak alamat
non-publik, rahasia tersimpan tetap tersensor sesudah restart,
restore mempertahankan token API + Telegram lokal, ekspor CSV
menetralkan rumus spreadsheet, auto-update menolak unduhan tidak
utuh dan penurunan versi, jadwal tidak hilang saat simpan gagal
sesaat. Sisa terbuka audit ditutup: `/api/state` dipangkas ke
field yang dibaca frontend, skrip tes basi fitur terhapus
dibetulkan dan baseline visualnya dibuat ulang. Tanpa fitur baru.
Detail: `docs/release-v1.12.28-2026-12-19.md`.

## v1.12.27 — 18 Des 2026

Perbaikan review 15 Des 2026: draf aman saat pengiriman gagal dan
pesan tidak ganda, jadwal disimpan bersama pesan, lampiran
dipisah per ruang, pencarian dibatasi posisi, port dipilih satu
kali. Detail: `docs/release-v1.12.27-2026-12-18.md`.

## Sebelumnya

Lihat `docs/release-*.md` dan GitHub Releases:
https://github.com/afman42/musehood-go/releases
