# Ruang

Ruang memisahkan percakapan: ruang baru mulai kosong, dan kembali ke
ruang Utama menampilkan pesannya utuh.

## Sub-features

- `ruang-buat` — buat ruang bernama dari dialog.
- `ruang-kosong` — ruang baru tidak mewarisi pesan ruang lain.
- `ruang-kembali` — pindah kembali ke Utama, pesan lama utuh.

## How to get to it (user POV)

- Tombol `Buat ruang baru`, isi `Nama ruang baru`, klik `Buat ruang`.
- Klik nama ruang di daftar ruang untuk berpindah.

## Driving it with control-musehood-go

Preconditions:

- Doctor lolos; ruang Utama berisi minimal satu pesan (dari chat-kursi).
- Belum ada ruang bernama `Ruang Verifikasi`.

- **Buat.** Jalankan `control-musehood-go.mjs drive --state <file> --feature ruang`. Di dalamnya: klik `Buat ruang baru`, dialog `#roomDialog` tampil, isi `Ruang Verifikasi`, klik `Buat ruang`.
- **Kosong.** Nama ruang tampil dan jumlah `.message` adalah 0.
- **Kembali.** Klik `Utama`; teks `Balasan polos` tampil lagi. Screenshot `ruang.png`.

## Gotchas

- Nama ruang yang sudah ada membuat asersi "kosong" tidak sah — pakai
  instance data kosong dari launch, bukan instance lama.
- Klik nama ruang harus mengenai entri daftar ruang, bukan teks yang
  sama di dalam pesan; resep memakai kemunculan pertama.
