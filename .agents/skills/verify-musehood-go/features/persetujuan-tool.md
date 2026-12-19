# Persetujuan tool

Tool berisiko tidak jalan sendiri: kursi yang memintanya berhenti di
banner persetujuan, dan pemilik memilih Setujui atau Tolak. Menolak
menyelesaikan balasan tanpa menjalankan tool.

## Sub-features

- `setuju-banner` — permintaan tool berbahaya menampilkan banner.
- `setuju-tolak` — Tolak membatalkan tool dan balasan selesai.
- `setuju-setujui` — `Setujui & jalankan` menjalankan tool (tidak dikemudikan di
  sini: resep sengaja menolak agar tidak ada eksekusi kode uji).

## How to get to it (user POV)

- Minta kursi menjalankan sesuatu yang berisiko (mis. kode shell);
  banner persetujuan muncul di atas komposer dengan tombol `Setujui & jalankan`
  dan `Tolak`.

## Driving it with control-musehood-go

Preconditions:

- Doctor lolos; drive memasang model mock `toolcode` ke M01 (model ini
  meminta `run_code` berbahaya pada pesan tanpa hasil tool).

- **Picu.** Jalankan `control-musehood-go.mjs drive --state <file> --feature persetujuan-tool`. Di dalamnya: kirim `@Plamo jalankan kode uji verifikasi`.
- **Banner.** Tombol `Setujui & jalankan` tampil; screenshot `persetujuan-tool.png` sebelum memilih.
- **Tolak.** Klik `Tolak`; teks `Kode selesai diproses.` tampil sebagai balasan akhir.

## Gotchas

- Banner muncul karena kode/shell berbahaya selalu butuh persetujuan,
  terpisah dari kebijakan tool per kursi (`allow/prompt/deny` di
  Pengaturan; belum diatur berarti `allow` untuk tool biasa). Bila
  banner tidak muncul, periksa kebijakan dan model kursi dulu sebelum
  menyimpulkan regresi.
- Jangan klik `Setujui` dalam verifikasi rutin — kode uji mock memang
  tidak berbahaya, tetapi kebiasaan menyetujui banner di instance mana
  pun adalah yang dicegah fitur ini.
- Sesudah fitur ini M01 bermodel `toolcode`; jalankan terakhir dalam
  urutan `all`, atau pasang ulang model `plain` sebelum chat lagi.
