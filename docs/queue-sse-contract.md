# Kontrak antrean file + nomor urut SSE

Dokumen ini menulis perjanjian pengiriman antara server Musehood Go dan
pekerja Muse eksternal (antrean berkas `queue/`), serta antara server dan
klien SSE (`/api/events`). Tulis di sini agar perilaku saat gagal bisa
diuji, bukan ditebak. Berlaku sejak v1.12.26 (item perbaikan 2).

## 1. Antrean berkas: semantik at-least-once

Satu langkah kursi yang memakai pekerja Muse ditulis sebagai satu request
`queue/requests/<uuid>.json`. Pekerja menjawab dengan menulis
`queue/responses/<uuid>.json`, atau lewat `POST /api/queue/muse/<id>`.

Semantiknya **at-least-once**: balasan bisa tiba dua kali (pekerja menulis
ulang, server dimulai ulang sesudah memakai balasan tapi sebelum
menyimpan). Karena itu penerima harus tahan terhadap pengulangan — dan
inilah yang dijamin di bawah. Tidak ada exactly-once: balasan yang sama
tidak pernah dieksekusi dua kali, tapi balasan bisa hilang (langkah gagal
terlihat) bila pengiriman pertamanya tidak sempat tersimpan.

## 2. Kunci idempotensi: QueueID

- Tiap langkah mendapat satu `QueueID` (uuid) saat diantrekan. Inilah
  kunci idempotensi langkah itu: satu kunci, satu eksekusi.
- Saat balasan JSON utuh pertama kali dibaca, server memindahkan berkas
  respons dari `queue/responses/<id>.json` ke arsip
  `queue/consumed/<id>.json` **sebelum** balasan dikembalikan ke mesin
  langkah. Arsip ini adalah bukti pengiriman pertama, dan tahan terhadap
  restart (berkas, bukan memori).
- Bila balasan untuk kunci yang sama dibaca lagi — pekerja menulis
  respons baru untuk kunci itu, atau server dimulai ulang sesudah memakai
  balasan tapi sebelum menyimpan — server menolaknya dengan error
  `balasan antrean sudah dipakai; balasan ganda ditolak`. Mesin langkah
  lalu menandai langkah itu gagal dengan pesan yang terlihat, bukan
  menjalankan balasan dua kali (notifikasi ganda, memori ringkasan ganda,
  dan posting subagent ganda tidak terjadi).
- Endpoint `POST /api/queue/muse/<id>` sudah menolak balasan kedua
  dengan 409 selama berkas respons masih ada; arsip `consumed/` menutup
  celah sesudah berkas dipindah.
- Membersihkan ruang menghapus berkas `consumed/` untuk kunci ruang itu;
  berkas `dead/` tidak ikut dihapus (lihat §5).

## 3. Balasan belum valid: batas baca

Pekerja menulis berkas respons langsung (tanpa rename atomik), jadi
pembaca bisa mendapat JSON yang belum lengkap. Aturannya:

- JSON belum valid dibaca ulang di tick berikut (750 ms), seperti dulu.
- Batasnya: **40 kali baca berurutan dengan isi berkas yang tidak
  berubah** (kira-kira 30 detik). Selama pekerja masih menulis (ukuran
  atau waktu ubah berkas berubah), penghitung diulang dari awal — tulisan
  lambat yang sah tidak pernah kena batas ini.
- Sesudah batas, request masuk dead-letter (§5) dan langkah gagal dengan
  error `balasan antrean tidak pernah menjadi JSON valid`.
- Penghitung hanya di memori dan diikat ke uuid request; entri dibuang
  saat balasan dipakai, saat masuk dead-letter, saat berkas hilang, atau
  saat antrean dibatalkan.

## 4. Request yang tak pernah dibalas: batas tunggu + dead-letter

- Satu request boleh menunggu balasan paling lama **6 × `museWait`**
  (bawaan: `museWait` 10 menit, jadi batasnya 60 menit). Patokan waktu
  adalah `QueuedAt` langkah; bila tidak ada, waktu ubah berkas request.
- Batas ini diperiksa tiap tick, hanya bila belum ada balasan JSON yang
  utuh. Balasan utuh yang tiba — walau sesudah batas — tetap dipakai;
  batas hanya memutus penantian yang kosong.
- Sesudah batas, request masuk dead-letter (§5) dan langkah gagal dengan
  error `antrean Muse kedaluwarsa: balasan tidak tiba sebelum batas tunggu`.
  Pesan kursi berubah dari "menunggu" menjadi error yang terlihat, bukan
  menggantung selamanya.
- Status "menunggu" tetap muncul lebih dulu (sesudah `museWait`), jauh
  sebelum batas ini — jadi pemilik melihat peringatan sebelum langkah
  gagal.

## 5. Dead-letter

Request yang gagal menurut §3 atau §4 dipindah (rename, satu filesystem)
ke:

- `queue/dead/requests/<id>.json`
- `queue/dead/responses/<id>.json` (bila ada)

Pemindahan dicatat ke log server (`slog.Warn`, alasan ikut). Berkas
dead-letter adalah arsip diagnosis: tidak dibaca ulang oleh server dan
tidak dihapus saat ruang dibersihkan. Cara pulih: jalankan ulang pesan
pemilik (fitur 11) — langkah baru mendapat `QueueID` baru. Jangan
memindah berkas dead-letter kembali ke `queue/requests/` dengan tangan:
langkah lama sudah gagal dan kuncinya sudah tidak berlaku.

## 6. SSE: nomor urut + tanda ketinggalan

Tiap event `state` di `/api/events` membawa nomor urut monotonik:

```json
{"type": "state", "roomId": "…", "at": "…", "seq": 42}
```

- Nomor naik 1 tiap event yang dikirim, dihitung per proses server.
  Nomor mulai dari 1 tiap server dimulai ulang.
- Beberapa siaran yang rapat digabung jadi satu event (throttle 200 ms),
  jadi satu event bisa mewakili beberapa perubahan state — itu bukan
  lompatan, dan tidak memicu refetch paksa.
- Klien menyimpan nomor terakhir. Aturannya:
  - Event pertama sesudah sambung adalah patokan (tidak ada perbandingan).
  - Nomor berikut harus tepat `patokan + 1`. Bila lompat, klien
    ketinggalan event dan **refetch `/api/state` segera** (tanpa tunggu
    debounce 150 ms).
  - Bila event membawa `"missed": true`, klien juga refetch segera.
- Pelanggan SSE yang lambat (buffer 16 penuh) tidak lagi dilewati
  diam-diam: server menandai pelanggan itu ketinggalan, dan event
  berikutnya yang berhasil terkirim ke pelanggan itu membawa
  `"missed": true`. Tanda dibersihkan sesudah satu event bertanda
  terkirim.
- Polling `/api/state` tetap berjalan sebagai fallback (5 detik saat SSE
  sehat, 700 ms saat SSE putus), jadi klien yang kehilangan semua event
  tetap mengejar lewat polling.

## 7. Yang tidak dijamin

- **Tidak ada exactly-once untuk efek samping di luar state.** Bila
  server mati tepat sesudah notifikasi terkirim tapi sebelum state
  tersimpan, notifikasi itu sudah terkirim sekali; langkahnya lalu gagal
  terlihat (§2), bukan mengulang notifikasi.
- **Nomor urut SSE tidak lestari antar restart.** Klien yang sambung
  ulang sesudah restart server memakai event pertama sebagai patokan
  baru.
- **Dua proses dengan satu `DATA_DIR` tetap tidak didukung.** Kontrak
  ini menutup balasan ganda dan penantian tanpa batas, bukan split-brain
  antar proses.
- **Batas baca §3 dihitung per proses.** Server yang dimulai ulang
  mengulang hitungan dari awal untuk berkas yang masih tidak valid —
  tapi batas tunggu §4 (berdasar waktu) tetap berlaku dan memutusnya.
