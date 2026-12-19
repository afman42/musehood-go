# Pengaturan

Pengaturan grup adalah tempat pemilik mengubah kursi, provider, dan
model; perubahan yang tersimpan terlihat juga dari sisi server.

## Sub-features

- `pengaturan-buka` — dialog pengaturan grup terbuka dari kepala grup.
- `pengaturan-model` — model kursi yang terpasang terbaca di `/api/state`.
- `pengaturan-tutup` — dialog tertutup dan chat kembali bisa dipakai.

## How to get to it (user POV)

- Tombol `Pengaturan grup` di kepala grup.
- Di dialog: bagian Provider Gateway dan kartu tiap kursi; tombol
  `Tutup pengaturan` untuk keluar.

## Driving it with control-musehood-go

Preconditions:

- Doctor lolos; drive sudah memasang provider mock dan model M01 `plain`.

- **Buka.** Jalankan `control-musehood-go.mjs drive --state <file> --feature pengaturan`. Di dalamnya: klik `Pengaturan grup`, formulir `#settingsForm` tampil; screenshot `pengaturan.png`.
- **Tutup.** Klik `Tutup pengaturan`.
- **Efek server.** `GET /api/state` menunjukkan kursi M01 bermodel `plain` — bukti tersimpan, bukan hanya tampilan.

## Gotchas

- Dialog pengaturan dimuat malas; tunggu `#settingsForm` terlihat,
  jangan mengklik isinya sebelum tampil.
- Mengubah provider/model lewat UI di luar resep ini dicakup suite
  `tests/frontend-e2e-settings.mjs`; di sini provider dipasang lewat
  API sebagai prasyarat, dan yang dibuktikan adalah dialog + keadaan
  server yang konsisten.
