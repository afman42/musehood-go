# Pencarian

Pencarian menemukan pesan lama dari kata kuncinya dan menampilkan
hasilnya tanpa mengubah data.

## Sub-features

- `cari-buka` — tombol cari membuka kotak pencarian.
- `cari-hasil` — kata kunci yang cocok menampilkan daftar hasil.
- `cari-tutup` — Escape menutup pencarian dan kembali ke chat.

## How to get to it (user POV)

- Tombol cari/pencarian di kepala grup, ketik kata kunci.

## Driving it with control-musehood-go

Preconditions:

- Doctor lolos; ada pesan berisi `halo verifikasi` (dari chat-kursi).

- **Buka dan cari.** Jalankan `control-musehood-go.mjs drive --state <file> --feature pencarian`. Di dalamnya: klik tombol `/cari|pencarian/i` pertama, isi kotak pencarian `halo verifikasi`.
- **Hasil.** Elemen `.search-results` tampil; screenshot `pencarian.png`.
- **Tutup.** Tekan Escape; chat kembali menjadi tampilan utama.

## Gotchas

- Hasil bisa datang dari server sesudah jeda singkat: tunggu elemen
  hasil, jangan tidur tetap.
- Escape menutup picker emoji lebih dulu bila terbuka; tekan lagi
  untuk menutup pencarian.
- Mencari kata yang belum pernah dikirim menghasilkan keadaan kosong
  yang sah — itu bukan kegagalan pencarian. Resep sengaja memakai kata
  dari pesan yang baru dibuat run ini.
