# Konfigurasi

Bagian dari dokumentasi [Musehood Go](../README.md): kursi AI, provider gateway, dan statistik pemakaian.

## Kursi

| Kode | Nama awal | Peran |
| --- | --- | --- |
| MUSE | Muse | Admin dan Integrasi |
| M10 | Opus | Perencana |
| M01 | Plamo | Pelaksana |
| M02 | GLM | Peninjau |
| M03 | Argon | Visual |
| M04 | Deepseek | Penasihat |
| M05 | Fable | Analis Data |

Semua kursi — termasuk MUSE — dapat diubah dari Pengaturan: nama, peran, **prompt kustom peran** (editor system prompt per kursi), provider ("muse" untuk antrean pekerja atau "gateway"), model, **rantai fallback bertingkat** (satu model fallback utama + sampai 5 model cadangan yang dicoba berurutan bila model utama gagal), **tool yang dinonaktifkan** untuk kursi itu (allowlist per kursi), memori per kursi, skill aktif, dan avatar. Pengaturan `integratorSeat` memilih kursi yang menutup pipeline "Tugas:" dan menjawab Tanya Progres (bawaan MUSE).

Selain tujuh kursi bawaan, pemilik dapat menambah kursi AI sendiri dari Pengaturan (bagian "Tambah kursi"): isi nama, peran, dan nama model gateway. Kursi custom mendapat kode otomatis `C01`, `C02`, … dan langsung muncul di daftar kursi, bisa di-mention (`@Nama`), ikut Diskusi Bergilir, serta bisa diganti avatar dan modelnya seperti kursi lain. Kursi custom dapat dihapus dari Pengaturan (kursi bawaan tidak dapat dihapus, dan kursi yang sedang dipakai tugas berjalan tidak dapat dihapus sampai tugas selesai).

**Preset kursi** menyimpan susunan kursi saat ini (nama, peran, provider, model, fallback, memori) sebagai snapshot bernama yang dapat diterapkan kembali atau dihapus.

API: `POST /api/seats` (`{name, role, model}` → 201 kursi baru), `DELETE /api/seats/{code}` (→ `{ok:true}`), `GET/POST /api/presets`, `POST /api/presets/{id}/apply`, `DELETE /api/presets/{id}`. Nama tiap kursi harus unik agar @mention tidak ambigu.

## Konfigurasi gateway

Aplikasi mendukung **banyak provider gateway** sekaligus. Setiap provider punya nama, alias opsional, Base URL, API key, dan protokol (`openai`, `openai-responses`, `anthropic`, `gemini`, `ollama`). Satu provider aktif dipakai sebagai bawaan; Base URL boleh berakhiran `/v1` (dipotong otomatis). API key tidak pernah dikirim ke klien — tampilan hanya memuat `hasApiKey` dan status aktif. Provider dapat **dinonaktifkan** (`disabled`, tombol Nonaktifkan di Pengaturan) tanpa dihapus: provider nonaktif dilewati cek kesehatan otomatis dan resolusi `alias/model` kursi, tidak bisa dijadikan provider aktif, dan provider yang sedang aktif tidak bisa dinonaktifkan — API key-nya tetap tersimpan.

1. Buka ikon gir **Pengaturan grup**, bagian Provider Gateway. Tambah provider, isi Base URL dan API key melalui formulir password.
2. Klik **Fetch Models** untuk melihat daftar model asli provider, dan **Tes Model** untuk menguji model terpilih (maksimal 10 model sekali tes). Selain itu, server menjalankan **cek kesehatan per model berkala**: fetch daftar model lalu tes completion kecil untuk model yang dipakai kursi lebih dulu (lalu model lain di daftar, maks 20 per provider, serial berjeda). Intervalnya diatur lewat `modelHealthMinutes` di Pengaturan (bawaan 30 menit; 0 = mati). Model yang gagal dites menimpa titik kesehatan kursi yang memakainya, tampil sebagai peringatan di editor kursi, dan dilewati saat fallback kursi berjalan; pemakaian model cadangan dicatat ke log proses. Model tidak pernah dihapus otomatis dari kursi. Hasil tes menampilkan **error asli dari gateway apa adanya** (mis. kredit habis, model tidak ada, upstream menolak — dipotong 300 karakter), bukan pesan generik, sehingga penyebab kegagalan langsung terlihat.
3. Isi nama model untuk tiap kursi gateway. Model dapat ditulis `alias/model` untuk mengarahkan kursi ke provider beralias itu tanpa mengganti provider aktif (awalan alias dibuang sebelum dikirim).
4. Klik **Tes Koneksi** untuk menyimpan pengaturan dan melihat status tiap kursi. Input key kosong mempertahankan key yang tersimpan; **Hapus key** menghapusnya.

Gateway memakai `GET /v1/models`, `POST /v1/chat/completions` (atau endpoint sesuai protokol), dan `POST /v1/images/generations`. Balasan kursi gateway **di-streaming** (SSE per protokol: openai, openai-responses, anthropic, gemini, ollama) sehingga teks muncul bertahap; bila streaming gagal atau kosong, otomatis jatuh ke permintaan biasa. Saklarnya ada di Pengaturan (`streamingEnabled`, bawaan aktif). **Tool-calling native** (provider berprotokol OpenAI) berjalan juga saat streaming — delta `tool_calls` diakumulasi per index; provider yang menolak atau mengabaikan `tools[]` (mis. jembatan CLI yang hanya mengembalikan teks) tetap bekerja lewat protokol teks `<<TOOL:…>>`. Error provider ditampilkan bersama status HTTP dan isi asli, dengan key disamarkan. Fallback demo dapat diaktifkan dari pengaturan untuk chat gateway dan ditandai **DEMO** pada pesan. Pengaturan awalnya mati. Bila model utama kursi gagal, **rantai fallback per kursi** dicoba berurutan secara otomatis. Tiap provider dapat diisi **harga input/output per 1M token** untuk estimasi biaya di statistik.

API: `GET/POST /api/providers`, `POST/DELETE /api/providers/{id}`, `POST /api/providers/{id}/activate`, `GET /api/providers/{id}/models`, `POST /api/providers/{id}/test-models`, `POST /api/test-model`, `POST /api/test-connection`.

**Batas belanja harian per provider** (`dailyLimitUsd`, diisi di form provider; 0/kosong = tanpa batas): biaya hari ini per provider dihitung dari token panggilan sukses × harga token provider, dan panggilan model baru ke provider itu ditolak (error 429 jujur) bila batas tercapai. Penegakan berlaku di jalur chat, streaming, dan tool-calling native. Jujur: panggilan streaming tidak mencatat token, jadi biayanya tidak ikut terhitung — batas ini penjaga kasar, bukan meteran persis.

**Reconnect saat provider error**: panggilan gateway yang gagal karena 429, 5xx, timeout, atau koneksi putus dicoba ulang otomatis — jeda naik 2 → 5 → 15 → 30 detik, maksimal empat kali percobaan ulang, semua di dalam balasan yang sama. Header `Retry-After` dari provider dihormati (bentuk detik dan tanggal HTTP), dibatasi 60 detik, dan tidak pernah memendekkan jeda bawaan. Jalur streaming ikut mencoba ulang hanya sebelum baris pertama terkirim, agar teks tidak dobel. Error permanen (400/401/404 dan 4xx lain) tidak diulang; pesan error provider diteruskan apa adanya (status + isi asli). Circuit breaker per provider tetap mencatat hasil akhir saja (5 gagal berurutan → buka 60 detik).

## Keamanan login (PIN + TOTP)

PIN aplikasi (`/api/pin`) mengunci semua endpoint `/api/*`. Di atasnya, **TOTP** (RFC 6238, kode 6 digit dari aplikasi authenticator) bisa diaktifkan sebagai faktor kedua: Pengaturan → Keamanan → "Buat secret TOTP" menampilkan secret sekali untuk entri manual (tanpa QR), lalu verifikasi dengan kode dari authenticator untuk mengaktifkan. Login berikutnya butuh PIN + kode; layar login menampilkan kolom kode sesudah PIN terbukti benar. Kode yang sudah diterima tidak bisa dipakai ulang — counter langkah waktu terakhir yang diterima disimpan, dan kode dengan counter sama atau lebih lama ditolak. Menonaktifkan butuh PIN. API: `POST /api/totp/setup`, `POST /api/totp/enable` (`{secret, code}`), `POST /api/totp/disable` (`{pin}`), login `POST /api/login` menerima `{pin, totp}`. Secret tidak pernah keluar lewat state (`hasTotp` saja) maupun cadangan.

## Monitoring dan backup otomatis

- **`GET /healthz`** publik tanpa PIN/sesi: mengembalikan `{"status":"ok","version":...}` untuk ping layanan uptime eksternal. Host tetap melewati `TRUSTED_HOSTS`.
- **Backup otomatis** (`autoBackupEnabled`, bawaan aktif; saklar di Pengaturan → Cadangan): sekali sehari server menulis cadangan yang sama dengan `GET /api/backup` (rahasia dikosongkan) ke folder `backups/` di samping data, menyimpan 7 berkas terakhir (`backup-YYYYMMDD-HHMMSS.json`, mode 0600).
- **Log proses** (`eventLogEnabled`, bawaan aktif; saklar di Pengaturan → Log Proses): semua proses aplikasi — pemakaian tool, kursi mulai/selesai, panggilan provider dan reconnect-nya, pesan diterima, jadwal terkirim/gagal, notifikasi dan balasan menu Telegram, git stage/commit panel, keputusan persetujuan, backup otomatis, server mulai/berhenti — ditulis sebagai JSONL ke folder `logs/` di direktori data (`-data-dir`): satu file per hari `events-YYYY-MM-DD.jsonl` (mode 0600), bagian baru (`.1`, `.2`, …) sesudah 10 MB, file lebih tua dari 14 hari dihapus. Ringkasan dan detail disensor dari pola rahasia dan dipotong sebelum ditulis. Baca dari disk langsung (`grep`/`jq`), dari panel **Log Proses** di Pengaturan (filter jenis/kursi), atau `GET /api/event-log`. Kegagalan menulis log tidak pernah menggagalkan proses yang dicatat.

## Statistik pemakaian

`GET /api/stats` mengembalikan pemakaian per kursi dan per model (jumlah request, sukses/gagal, latensi, token) untuk chat dan gambar. Bila harga provider diisi (per 1M token input/output), statistik menyertakan **estimasi biaya** (`estimatedCostUsd`) per model. Tabel statistik tampil di Pengaturan.
