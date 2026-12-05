# Musehood Go

Grup chat lokal berbahasa Indonesia untuk pemilik dan tujuh kursi AI — satu binary Go dengan frontend SvelteKit tertanam di dalamnya.

![Rilis v1.12.23](https://img.shields.io/badge/rilis-v1.12.23-blue)
![Lisensi MIT](https://img.shields.io/badge/lisensi-MIT-green)
![Go 1.27](https://img.shields.io/badge/Go-1.27-00ADD8?logo=go&logoColor=white)

Panduan penggunaan lengkap: [USAGE.md](USAGE.md).

## Apa ini

Musehood Go adalah aplikasi grup chat yang berjalan lokal: kamu mengobrol dengan tujuh kursi AI (Muse, Opus, Plamo, GLM, Argon, Deepseek, Fable) yang masing-masing punya peran, model, dan memori sendiri. Kursi dapat bertindak memakai **119 tool bawaan** — pencarian web, file, eksekusi kode di sandbox, browser, GitHub, LSP, debugger, memori, hub antar-kursi, hingga server MCP — dan menuntaskan tugas multi-langkah dalam satu balasan.

Backend ditulis dengan Go (standard library + tiga dependensi langsung: driver SQLite pure-Go `modernc.org/sqlite` untuk backend penyimpanan opsional, `github.com/go-telegram/bot` untuk jembatan Telegram, dan `github.com/andybalholm/brotli`). Frontend SvelteKit 3, Svelte 5, dan TypeScript dibangun sebagai SPA dan disertakan di binary Go, jadi tidak ada file terpisah yang perlu dipasang. Data tersimpan lokal di direktori data (`data.json`, atau `data.db` bila backend SQLite diaktifkan).

![Antarmuka Musehood Go: tujuh kursi AI dan ruang chat](tests/visual-baselines/chat-dengan-pesan.png)

## Fitur utama

- **Tujuh kursi AI + kursi kustom** — nama, peran, prompt, provider, model, rantai fallback, dan skill per kursi dapat diubah dari Pengaturan
- **119 tool bawaan** untuk kursi gateway: web, file, kode sandbox, proyek coding, browser CDP, GitHub, LSP, debugger DAP, memori semantik lokal, hub antar-kursi, subagen, dan server MCP
- **Loop agen satu balasan** — kursi meneruskan memakai tool sampai tugas tuntas (batas putaran bisa diatur, bawaan 12; bila batas tercapai, satu putaran ringkasan akhir tanpa tool), termasuk menulis → menjalankan → memperbaiki → memverifikasi kode
- **Banyak provider gateway** sekaligus (OpenAI, OpenAI Responses, Anthropic, Gemini, Ollama) dengan streaming, tool-calling native (termasuk saat streaming) + fallback protokol teks, fallback berantai, dan routing `alias/model`
- **Multi-ruang, pencarian lintas ruang, ekspor, cadangan/pulihkan**, ringkasan otomatis, dan template diskusi
- **Keamanan**: PIN login, persetujuan pemilik untuk aksi berisiko, sandbox bubblewrap untuk eksekusi kode (dengan mode cadangan otomatis bila user namespace tidak tersedia, mis. di VPS/container), penjaga SSRF
- **Jembatan Telegram bawaan binary** — bot Telegram berjalan di dalam binary yang sama (bukan program terpisah): notifikasi kursi selesai/error/persetujuan, menu tombol inline (pilih kursi, ruang, status, riwayat, hentikan pekerjaan, setujui/tolak, lampiran foto/file, mode senyap, biaya, jadwal, skill, git baca-saja), dan pesan masuk diteruskan ke kursi terpilih
- **PWA** yang dapat di-install, tema terang/gelap/otomatis, antarmuka Indonesia/English
- **Satu binary** untuk 40 kombinasi OS/arsitektur — tanpa dependensi runtime

## Mulai cepat

Rilis terakhir: **v1.12.23** (5 Des 2026) di [GitHub Releases](https://github.com/afman42/musehood-go/releases/tag/v1.12.23). Repo bersifat privat — unduhan rilis butuh autentikasi GitHub.

### Unduh rilis (disarankan)

Unduh arsip untuk OS/arsitekturmu (`musehood-go-<os>-<arch>.tar.gz`, Windows `.zip`), ekstrak, lalu jalankan. Verifikasi unduhan dengan `SHA256SUMS.txt` di rilis yang sama.

```sh
tar -xzf musehood-go-linux-amd64.tar.gz
./musehood-go
```

Buka **http://127.0.0.1:3001**. Windows: `Expand-Archive musehood-go-windows-amd64.zip` (PowerShell), lalu `.\musehood-go.exe`.

### Docker

```sh
VERSION=v1.12.23 docker compose up -d --build
```

Buka **http://127.0.0.1:3001**. Data persisten di volume `musehood-data`.

### install.sh (service Linux)

```sh
./install.sh                      # binary saja
sudo ./install.sh --service       # binary + service latar (systemd/OpenRC/SysV)
sudo ./install.sh --service --https --domain contoh.com   # + nginx + certbot HTTPS
sudo ./install.sh --uninstall     # lepas service + binary (data dipertahankan)
```

Untuk akses dari mesin lain tambahkan `--host 0.0.0.0` (bawaan `127.0.0.1`); template `trusted-hosts.env` dibuat otomatis di direktori data bila belum ada. HTTPS publik opsional: `--https --domain ...` memasang nginx + certbot (Let's Encrypt) di depan aplikasi — termasuk mode satu port untuk provider yang meneruskan 80+443 ke satu port internal. Detail: [docs/deployment.md](docs/deployment.md#https-dengan-nginx--certbot-opsional).

### Jalankan manual / build dari sumber

Binary rilis bisa langsung dijalankan dari terminal di semua OS. Untuk akses via domain/IP + port:

```sh
./musehood-go -host 0.0.0.0 -port 3001 -trusted-hosts contoh.com
```

Build dari sumber butuh Go **1.27** dan Node.js **24**:

```sh
./build.sh
./musehood-go
```

Detail tiap jalur (tabel arsip per OS, systemd, Gatekeeper macOS, firewall Windows, flag CLI lengkap): [docs/deployment.md](docs/deployment.md).

## Konfigurasi penting

- **PIN login** — atur di Pengaturan → Keamanan. Sesudah PIN dipasang, semua alamat akses meminta login; endpoint pekerja Muse memakai token pekerja terpisah.
- **Provider gateway** — Pengaturan → Provider Gateway: tambah provider (Base URL + API key + protokol), klik **Fetch Models** dan **Tes Model**, lalu isi model tiap kursi. Detail: [docs/configuration.md](docs/configuration.md).
- **Akses via domain/IP + port** — jalankan dengan `-host 0.0.0.0` dan daftarkan host-nya di `TRUSTED_HOSTS` (hostname, IP, `*.domain`, atau `*`; port diabaikan), mis. `TRUSTED_HOSTS=contoh.com,203.0.113.7`. Bila memakai systemd/install.sh, isi file `trusted-hosts.env` di direktori data lalu restart service. Detail + catatan keamanan: [docs/deployment.md](docs/deployment.md#akses-via-domainip--port).
- **Update** — cek dan terapkan rilis terbaru dari Pengaturan → Update, atau unduh binary baru dari halaman rilis dan ganti binary lama (data dipertahankan).

## Dokumentasi

- [USAGE.md](USAGE.md) — panduan penggunaan: cara memakai kursi, panel kerja ruang, persetujuan pemilik, katalog 119 tool, contoh alur kerja
- [docs/deployment.md](docs/deployment.md) — instalasi, build, flag CLI, akses domain/IP + port, penyimpanan, performa
- [docs/configuration.md](docs/configuration.md) — kursi AI, provider gateway, statistik pemakaian
- [docs/features.md](docs/features.md) — fitur percakapan/ruang, referensi lengkap 119 tool, catatan pendalaman fitur
- [docs/api.md](docs/api.md) — protokol pekerja Muse dan referensi endpoint HTTP
- [TESTS.md](TESTS.md) — cara menjalankan tes dan cakupan pengujian

## Lisensi

MIT — lihat [LICENSE](LICENSE).
