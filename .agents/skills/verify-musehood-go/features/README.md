# Peta verifikasi Musehood Go

Direktori ini sumber resep verifikasi perilaku pengguna Musehood Go.
Baca indeks ini sebelum mengemudi, lalu pakai file fitur yang cocok.
Cara launch/doctor/cleanup ada di `../SKILL.md`.

## Prasyarat dasar

- Instance uji dari `control-musehood-go.mjs launch` (data kosong, port
  bebas bukan 3001, `HOME` terisolasi) dan `doctor` lolos.
- Provider mock terpasang oleh drive: M01/Plamo model `plain`
  ("Balasan polos"), M02 model `sse` ("Balasan SSE").
- Jangan pernah mengemudikan instance yang tidak dimulai run ini.

## Konvensi mengemudi

- Mulai dari keadaan dasar kecuali prasyarat fitur berkata lain.
- Utamakan peran ARIA dan nama aksesibel; `data-seat` dan id dialog
  hanya bila tidak ada handle aksesibel.
- Urutan `all`: chat-kursi → ruang → pencarian → pengaturan →
  persetujuan-tool. Ruang dan pencarian memakai pesan dari chat-kursi.
- Pulihkan keadaan sesudah mutasi (kembali ke ruang Utama, tutup
  dialog). Bukti tidak dihapus saat cleanup.

## Bukti dan laporan lewatan

- Tangkap aksi dan keadaan hasilnya, bukan hanya layar akhir:
  screenshot per fitur + `drive.json` + pemeriksaan `/api/state`.
- Laporkan jalur yang tidak terjangkau dengan perintah yang dicoba dan
  prasyarat yang tidak terpenuhi. Jalur yang dilewati tidak dilaporkan
  terverifikasi lewat jalur lain.

## Kontrak file fitur

Tiap file fitur: judul H1, satu paragraf perilaku dari sisi pengguna,
lalu tepat empat H2 berurutan — `Sub-features`,
`How to get to it (user POV)`, `Driving it with control-musehood-go`,
`Gotchas`. Tanpa detail implementasi: hanya jalur pengguna, handle
stabil, keadaan yang dibutuhkan, perintah, dan bukti yang terlihat.

## Fitur

- [Chat kursi](./chat-kursi.md) — mention kursi, kirim pesan, balasan tampil.
- [Ruang](./ruang.md) — buat ruang baru kosong, pindah, kembali utuh.
- [Pencarian](./pencarian.md) — cari pesan lintas tampilan, hasil tampil.
- [Pengaturan](./pengaturan.md) — dialog pengaturan grup dan model kursi tersimpan di server.
- [Persetujuan tool](./persetujuan-tool.md) — tool berbahaya menunggu persetujuan pemilik; Tolak menyelesaikan balasan.
