# Deployment & Operasi

Bagian dari dokumentasi [Musehood Go](../README.md): cara memasang, menjalankan, membangun, dan mengoperasikan aplikasi.

## Instalasi dari rilis (binary)

Binary mandiri: frontend tertanam di dalamnya, konfigurasi diatur lewat UI Pengaturan (tersimpan di `data.json` pada direktori data). Tidak ada file config wajib. Unduh arsip untuk OS/arsitektur Anda dari [rilis v1.12.28](https://github.com/afman42/musehood-go/releases/tag/v1.12.28), ekstrak, lalu jalankan. Verifikasi unduhan dengan `SHA256SUMS.txt` di rilis yang sama.

| OS | Arsip (contoh amd64) | Ekstrak | Jalankan |
| --- | --- | --- | --- |
| Linux | `musehood-go-linux-amd64.tar.gz` | `tar -xzf musehood-go-linux-amd64.tar.gz` | `./musehood-go` |
| macOS | `musehood-go-darwin-arm64.tar.gz` | `tar -xzf musehood-go-darwin-arm64.tar.gz` | `./musehood-go` |
| Windows | `musehood-go-windows-amd64.zip` | `Expand-Archive musehood-go-windows-amd64.zip` (PowerShell) | `.\musehood-go.exe` |

Isi tiap arsip adalah satu binary bernama `musehood-go` (Windows: `musehood-go.exe`).

Arsip tersedia untuk semua pasangan OS/arsitektur hasil build (linux, darwin, windows, freebsd, openbsd, netbsd, dragonfly, solaris, illumos, aix, plan9, android/arm64); pola namanya `musehood-go-<os>-<arch>.tar.gz` (Windows `.zip`). Binary polos tanpa arsip (nama sama tanpa ekstensi arsip) juga tersedia untuk `install.sh` dan auto-update.

Sesudah jalan, buka **http://127.0.0.1:3001**. Opsi host/port/data: lihat [Flag CLI](#flag-cli) di bawah.

### Docker

Image dibangun lokal dari `Dockerfile` (tidak di-push ke Docker Hub):

```sh
VERSION=v1.12.28 docker compose up -d --build
```

Buka **http://127.0.0.1:3001**. Data persisten di volume `musehood-data`. Tool kode (`run_code`/`run_shell`/`run_build`/`run_tests`/`run_server`) memakai bubblewrap di dalam container — aktifkan `privileged: true` di `docker-compose.yml` agar sandbox bekerja; tanpa itu tool kode jatuh ke **mode cadangan** (eksekusi berjalan tanpa isolasi bwrap dan selalu butuh persetujuan pemilik — lihat [Sandbox kode](#sandbox-kode-bubblewrap--mode-cadangan)), fitur chat lain tetap jalan.

### systemd (Linux)

Contoh unit generik siap salin: [`deploy/musehood-go.service`](../deploy/musehood-go.service) — sesuaikan `User`, `WorkingDirectory`, dan `ExecStart`, lalu `systemctl enable --now musehood-go`. Unit contoh memuat `TRUSTED_HOSTS` dari file env lewat `EnvironmentFile=-/opt/musehood-go/trusted-hosts.env` (tanda `-` = tidak gagal bila file belum ada); isi file itu satu baris, mis. `TRUSTED_HOSTS=contoh.com,*.contoh.com,203.0.113.7` — lihat [Akses via domain/IP + port](#akses-via-domainip--port). Alternatif otomatis: `./install.sh --service` (lihat [Instalasi sebagai service](#instalasi-sebagai-service-opsional)).

#### Autostart sesudah mesin diganti (watchdog)

Unit di `/etc/systemd/system` hilang bila VM diganti, sedangkan direktori home bertahan. Skrip `restore-units.sh` di root repo memulihkan unit dari salinan di repo: skrip menyalin unit yang belum ada, menjalankan `systemctl daemon-reload`, lalu menyalakan service yang belum aktif. Skrip bersifat idempotent — aman dijalankan kapan saja; unit yang sudah ada dan aktif dibiarkan.

Pola yang dipakai di instalasi pemilik: pemeriksaan berkala tiap 5 menit menjalankan `restore-units.sh`, lalu memverifikasi `GET /healthz` menjawab status ok dan bot Telegram menjawab `getMe`. Bot Telegram tergabung dalam binary yang sama, jadi memulihkan service `musehood-go` juga memulihkan bot. Pemeriksaan diam bila semua sehat; laporan hanya keluar bila ada unit yang dipulihkan atau perbaikan gagal. `restore-units.sh` juga memeriksa `version` di `/healthz` sama dengan versi yang diharapkan (`EXPECTED_VERSION` di skrip, kini v1.12.28) dan alarm bila bukan — mis. `dev` dari build dev yang tertukar.

Binary produksi di VM adalah salinan berversi `musehood-go-v1.12.28` di root repo (salinan `dist/linux-amd64/musehood-go`), dan `ExecStart` di `musehood-go.service` menunjuk ke sana. Build dev (`./build.sh`) dan tes E2E menulis/membaca `dist/dev/musehood-go`, bukan path produksi, jadi build dev tidak lagi bisa menimpa binary yang dipakai service. Cadangan binary lama diarsipkan di `~/workspace/musehood-go-backups/`.

Instalasi pemilik berjalan di dua tempat dengan binary yang sama: VM pengembangan (port 3001) dan VPS yang melayani publik di **https://msgo.just-wrapper.my.id** — di VPS, nginx mendengarkan HTTPS di port internal 3001 (mode satu port, lihat bagian HTTPS di bawah) dan mem-proxy ke aplikasi di port 3002. Rilis v1.12.28 live di keduanya (19 Des 2026). Log server ditulis terstruktur lewat `log/slog` (handler teks ke stderr: `time=... level=... msg=... kunci=nilai`), terbaca di `journalctl` dan bisa diproses mesin.

## Mulai

Gunakan Go **1.27.4** dan Node.js **24** untuk build pada VM ini.

```sh
cd ~/workspace/musehood-go
./build.sh
./dist/dev/musehood-go
```

Buka **http://127.0.0.1:3001**. Skrip memasang dependensi npm, membuat `frontend/build/`, lalu menjalankan `go build` dengan `GOPROXY=off`, `GOFLAGS=-mod=mod`, dan `GOTOOLCHAIN=local`. Node.js dipakai untuk build dan tes browser. Saat dijalankan, binary membawa HTML, JavaScript, CSS, dan avatar bawaannya sendiri. Build dev masuk ke `dist/dev/musehood-go`, bukan ke root repo: binary produksi yang dipakai service adalah `musehood-go-v<versi>` di root repo dan tidak boleh ditimpa build dev.

### Flag CLI

```sh
./dist/dev/musehood-go -host 127.0.0.1 -port 3001 -data-dir /path/data -trusted-hosts chat.example.org
./dist/dev/musehood-go -version   # tampilkan versi
./dist/dev/musehood-go -h         # bantuan
```

| Flag | Bawaan | Env | Keterangan |
| --- | --- | --- | --- |
| `-host` | `127.0.0.1` | `HOST` | Host untuk mendengarkan; kosongkan (`-host ""`) untuk semua antarmuka |
| `-port` | `3001` | `PORT` | Port untuk mendengarkan (1–65535) |
| `-data-dir` | direktori kerja | `DATA_DIR` | Direktori data runtime |
| `-trusted-hosts` | — | `TRUSTED_HOSTS` | Host tambahan yang dipercaya, dipisahkan koma (hostname, IP, `*.domain`, atau `*`; port diabaikan) |
| `-trusted-proxies` | loopback | `TRUSTED_PROXIES` | IP/CIDR proxy yang header `X-Forwarded-For`/`X-Forwarded-Proto`-nya dipercaya, dipisahkan koma; kosong = loopback saja (`127.0.0.0/8`, `::1`) |
| `-version` | — | — | Tampilkan versi lalu keluar |

Flag mengalahkan env, env mengalahkan bawaan. Proxy lokal perlu meneruskan Host yang sama dengan host pada Origin browser. Host dan Origin diperiksa pada request, termasuk endpoint pekerja.

### Akses via domain/IP + port

Selain loopback dan hostname tunnel, aplikasi bisa dipakai langsung lewat **domain + port** (mis. `http://contoh.com:3001`) atau **IP + port** (mis. `http://203.0.113.7:3001`). Dua hal yang perlu diatur:

1. **Bind ke antarmuka publik** — bawaan hanya `127.0.0.1`. Untuk akses dari mesin lain jalankan dengan `-host 0.0.0.0` (semua antarmuka) atau IP antarmuka tertentu, dan buka port-nya di firewall/router bila perlu.
2. **Tambahkan host ke `TRUSTED_HOSTS`** — tanpa ini permintaan ditolak 403. Format daftar dipisah koma; port pada entri maupun permintaan diabaikan, jadi satu entri berlaku untuk port berapa pun:

   | Entri | Arti |
   | --- | --- |
   | `contoh.com` | domain itu saja |
   | `203.0.113.7` / `[2001:db8::1]` | IP literal itu saja |
   | `*.contoh.com` | subdomain mana pun dari `contoh.com` (domain telanjang tidak ikut) |
   | `*` | host apa pun — paling longgar, pakai hanya bila perlu |

   Contoh: `TRUSTED_HOSTS=contoh.com,203.0.113.7` atau `-trusted-hosts "*.contoh.com"`.

   Bila memakai systemd, contoh unit [`deploy/musehood-go.service`](../deploy/musehood-go.service) memuat variabel itu dari file env lewat `EnvironmentFile=-/opt/musehood-go/trusted-hosts.env` — buat file tersebut berisi satu baris `TRUSTED_HOSTS=...`, lalu `systemctl restart musehood-go`. Binary sendiri tidak membaca file env; tanpa systemd, set variabelnya saat menjalankan (`TRUSTED_HOSTS=contoh.com ./musehood-go -host 0.0.0.0 -port 3001`) atau pakai flag `-trusted-hosts`.

**Proxy tepercaya (`TRUSTED_PROXIES`).** Header `X-Forwarded-For` dan `X-Forwarded-Proto` hanya dipercaya bila permintaan datang dari IP di daftar ini; dari IP lain header itu diabaikan, IP klien yang dipakai untuk rate limit login dan audit adalah hop terakhir `X-Forwarded-For`, yaitu nilai yang ditambah proxy tepercaya sendiri, sehingga nilai palsu kiriman klien di depan header tidak bisa dipakai menghindari batas percobaan PIN. Script nginx bawaan repo menimpa header itu dengan `$remote_addr`. Bawaannya loopback saja — nginx di mesin yang sama dan tunnel lokal sama-sama loopback, jadi susunan itu tidak perlu diubah. Isi daftar ini hanya bila proxy berada di mesin/IP lain, mis. `TRUSTED_PROXIES=10.0.0.0/8,192.0.2.1`. Begitu daftar diisi, loopback tidak lagi dipercaya kecuali ikut ditulis.

Frontend memakai URL relatif (`/api/...`), jadi API dan SSE otomatis mengikuti host+port yang dipakai browser. Catatan keamanan: `*` menerima Host apa pun (cek Origin tetap ketat — Origin harus sama dengan Host), dan PIN login tetap melindungi aplikasi; untuk pemakaian publik tetap disarankan PIN aktif dan, bila bisa, reverse proxy HTTPS di depannya.

### Jalankan manual di lokal (Linux/macOS/Windows)

Tanpa systemd/Docker, binary bisa dijalankan langsung dari terminal di komputer sendiri. Untuk akses dari mesin lain (domain/IP + port), tambahkan `-host 0.0.0.0` dan isi `TRUSTED_HOSTS` — caranya beda per OS. Flag `-trusted-hosts` adalah cara paling portabel (sama di semua OS). File `trusted-hosts.env` **hanya** dibaca systemd lewat `EnvironmentFile`; binary sendiri tidak membaca file env, jadi saat menjalankan manual pakai variabel lingkungan atau flag seperti di bawah.

**Linux** (bash):

```sh
chmod +x musehood-go   # bila perlu
TRUSTED_HOSTS=contoh.com ./musehood-go -host 0.0.0.0 -port 3001
# atau dengan flag:
./musehood-go -host 0.0.0.0 -port 3001 -trusted-hosts contoh.com
```

**macOS** (zsh) — sama seperti Linux:

```sh
chmod +x musehood-go   # bila perlu
TRUSTED_HOSTS=contoh.com ./musehood-go -host 0.0.0.0 -port 3001
# atau dengan flag:
./musehood-go -host 0.0.0.0 -port 3001 -trusted-hosts contoh.com
```

Catatan Gatekeeper: binary hasil unduhan bisa diblokir macOS ("tidak dapat dibuka karena dari pengembang tidak dikenal"). Klik kanan binary → **Open** → **Open** sekali untuk mengizinkan, atau hapus atribut karantinanya: `xattr -d com.apple.quarantine ./musehood-go`.

**Windows** — flag `-trusted-hosts` paling portabel dan disarankan:

```powershell
.\musehood-go.exe -host 0.0.0.0 -port 3001 -trusted-hosts contoh.com
```

Atau lewat variabel lingkungan — PowerShell:

```powershell
$env:TRUSTED_HOSTS="contoh.com"; .\musehood-go.exe -host 0.0.0.0 -port 3001
```

cmd:

```bat
set TRUSTED_HOSTS=contoh.com && musehood-go.exe -host 0.0.0.0 -port 3001
```

Saat pertama kali dijalankan dengan `-host 0.0.0.0`, Windows Firewall biasanya meminta izin akses jaringan — pilih **Allow access** agar bisa diakses dari mesin lain; bila hanya untuk komputer sendiri, pakai bawaan `127.0.0.1` tanpa `-host`.

Di semua OS: buka `http://contoh.com:3001` atau `http://<IP-mesin>:3001` (ganti `contoh.com`/IP dengan alamat mesinmu, dan daftarkan alamat persis itu di `TRUSTED_HOSTS`). PIN login tetap berlaku di semua alamat.

### Instalasi sebagai service (opsional)

Untuk menjalankan Musehood Go sebagai service latar di Linux, gunakan `install.sh`:

```sh
./install.sh                      # binary saja (ke /usr/local/bin atau ~/.local/bin)
sudo ./install.sh --service       # binary + service latar
sudo ./install.sh --uninstall     # lepas service + binary (data dipertahankan)
```

`install.sh` mengunduh binary rilis yang sesuai arsitektur mesin (atau pakai `--binary PATH` untuk binary lokal), lalu — bila `--service` — mendeteksi init system dan memasang service yang cocok:

| Init system | Template | Contoh distro |
| --- | --- | --- |
| systemd | `packaging/systemd/musehood-go.service` | Ubuntu, Debian, Fedora, Arch, RHEL, openSUSE |
| OpenRC | `packaging/openrc/musehood-go` | Alpine, Gentoo, Artix |
| SysV init | `packaging/sysv/musehood-go` | distro lama |

Service berjalan sebagai user sistem khusus (`musehood`, dibuat otomatis), data di `/var/lib/musehood-go`, dan memakai flag CLI (`-host`, `-port`, `-data-dir`). Semua bisa diubah lewat opsi: `--user`, `--host`, `--port`, `--data-dir`, `--service-name`, `--version`. Lihat `./install.sh --help`. Repo GitHub bersifat privat — set `GITHUB_TOKEN` bila unduhan butuh autentikasi.

`install.sh` juga membuat template `trusted-hosts.env` di direktori data (`/var/lib/musehood-go/trusted-hosts.env`) bila file itu belum ada — file lama tidak pernah ditimpa. Untuk akses via domain/IP + port, isi baris `TRUSTED_HOSTS=...` di file tersebut lalu restart service (`sudo systemctl restart musehood-go`).

Catatan: unit systemd menyertakan pengerasan dasar (`NoNewPrivileges`, `ProtectSystem=full`, dll.). Tool `run_code`/`run_shell` memakai bubblewrap, jadi pastikan user namespace tidak dimatikan di kernel.

## HTTPS dengan nginx + certbot (opsional)

Untuk situs publik, taruh nginx sebagai reverse proxy HTTPS di depan Musehood Go dengan sertifikat Let's Encrypt dari certbot. Script [`deploy/install-https.sh`](../deploy/install-https.sh) mengotomatiskan semuanya di Debian/Ubuntu: pasang nginx + certbot, tulis situs nginx (header proxy lengkap: Host, X-Real-IP, X-Forwarded-For, X-Forwarded-Proto, Upgrade/Connection untuk WebSocket, `proxy_read_timeout 300s`, `client_max_body_size 64m`), terbitkan sertifikat via webroot, alihkan HTTP→HTTPS, dan aktifkan renewal otomatis. Script bersifat idempotent — aman dijalankan ulang (sertifikat yang masih berlaku dipakai ulang, konfigurasi ditimpa konsisten).

Syarat: DNS domain (record A) sudah menunjuk ke server ini dan port publik 80 bisa mencapai server (untuk validasi Let's Encrypt). Sesudah selesai, tambahkan domain ke `TRUSTED_HOSTS` lalu restart Musehood Go — tanpa itu aplikasi menolak permintaan dengan 403.

### Mode umum (port 80 + 443)

```sh
sudo ./deploy/install-https.sh --domain contoh.com --email saya@contoh.com
```

nginx mendengarkan HTTP di port 80 (dialihkan 301 ke HTTPS, kecuali jalur challenge ACME `/.well-known/acme-challenge/`) dan HTTPS di port 443, lalu mem-proxy ke Musehood Go di `127.0.0.1:3001`. `--email` opsional (tanpa email dipakai `--register-unsafely-without-email`). Port bisa diubah: `--http-port`, `--https-port`, `--app-host`, `--app-port` — mis. port eksternal custom `--https-port 8443` (redirect HTTP otomatis menyertakan port itu; buka juga port-nya di firewall/router).

### Mode satu port (provider meneruskan 80+443 ke satu port internal)

Sebagian provider VPS (mis. container LXC) meneruskan port publik 80 **dan** 443 ke satu port internal yang sama. Satu port tidak bisa melayani HTTP dan HTTPS sekaligus, jadi nginx mendengarkan HTTPS di port itu dan mengalihkan HTTP polos yang masuk ke port yang sama ke HTTPS (`error_page 497`). Aplikasi harus pindah ke port lain:

```sh
# Musehood Go di port 3002, nginx mengambil port internal 3001:
sudo ./deploy/install-https.sh --domain contoh.com --single-port 3001 --app-port 3002
```

Jalankan Musehood Go dengan `-port 3002` (mis. lewat `install.sh --service --port 3002`). Mode ini mengasumsikan provider meneruskan port publik 443 (dan 80) ke port internal tersebut, jadi redirect tidak menyertakan nomor port.

### Lewat install.sh

`install.sh` bisa memasang HTTPS sekalian sesudah instalasi service:

```sh
sudo ./install.sh --service --https --domain contoh.com --email saya@contoh.com
# mode satu port:
sudo ./install.sh --service --port 3002 --https --domain contoh.com --single-port 3001
```

Tanpa `--https`, perilaku `install.sh` tidak berubah. Lihat `./deploy/install-https.sh --help` untuk semua opsi, termasuk `--dry-run` (tampilkan rencana + konfigurasi tanpa mengubah apa pun, tidak butuh root) dan `--staging` (tes dengan server staging Let's Encrypt; sertifikatnya tidak dipercaya browser).

Renewal: sertifikat diperbarui otomatis oleh `certbot.timer` dari paket Debian/Ubuntu; deploy hook `/etc/letsencrypt/renewal-hooks/deploy/reload-nginx.sh` me-reload nginx sesudah renewal agar sertifikat baru langsung dipakai. Uji manual: `sudo certbot renew --dry-run`.

## Build release (semua platform)

`build-release.sh` membangun frontend sekali, lalu cross-compile binary Go untuk semua pasangan `GOOS/GOARCH` dari `go tool dist list` (`CGO_ENABLED=0`, `GOPROXY=off`, `GOFLAGS=-mod=mod`). Hasilnya di `dist/<os>-<arch>/musehood-go` (`.exe` untuk windows).

```sh
cd ~/workspace/musehood-go
./build-release.sh
```

Yang wajib berhasil: `linux/amd64`, `linux/arm64`, `darwin/amd64`, `darwin/arm64`, `windows/amd64`, `windows/arm64`. Platform yang gagal (Android 32-bit/amd64 dan iOS — butuh external linking cgo) dan yang bukan executable mandiri (`js/wasm`, `wasip1/wasm`) dilewati dan dicatat di `dist/build-release.log`. Direktori `dist/` tidak masuk git (lihat `.gitignore`); binary release diunggah sebagai asset GitHub Release (tag `v1.1.0` ke atas). Lihat hasil build tiap platform di [TESTS.md](../TESTS.md).

Sesudah cross-compile, skrip mengompres binary dengan UPX bila perintah `upx` terpasang di mesin build. Hanya target yang lolos `upx -t` yang tetap terkompres (terverifikasi: linux, windows, dragonfly, illumos, solaris); target lain (darwin/Mach-O, freebsd, netbsd, openbsd, aix, plan9, android, sebagian arch) memakai binary asli. Bila `upx` tidak terpasang, langkah ini dilewati dengan peringatan dan build tetap jalan. Mode kompres diatur lewat `UPX_ARGS`, mis. `UPX_ARGS="--best --lzma"`. Binary terkompres bisa dikembalikan dengan `upx -d`; info build Go (`go version -m`) tidak terbaca selama binary masih terkompres.

## Sandbox kode (bubblewrap) & mode cadangan

Tool eksekusi kode (`run_code`, `run_shell`, `eval`, `execute`, tool proyek seperti `run_build`/`run_tests`/`run_server`) berjalan di sandbox **bubblewrap** sebagai user `nobody`: filesystem di luar folder kerja tidak terlihat, tanpa jaringan, dengan batas CPU/memori/proses. Bubblewrap memerlukan **user namespace tak-privilege** di kernel host (`--unshare-user`). Di sebagian VPS/container user namespace dimatikan host sehingga bwrap gagal dengan `creating new namespace failed: Permission denied`.

Musehood Go mendeteksi ketersediaan bwrap sekali saat pertama dibutuhkan (hasilnya terlihat di `GET /api/tools` → field `sandbox`). Bila tidak tersedia, eksekusi otomatis jatuh ke **mode cadangan**:

- Perintah dijalankan langsung tanpa bwrap, dengan direktori kerja, env minimal (tanpa env sensitif server), dan batas waktu yang sama; batas cgroup lewat `systemd-run --scope` tetap dipakai bila tersedia.
- `run_code`, `eval`, `execute`, dan `run_server` **selalu memerlukan persetujuan pemilik** dalam mode cadangan (kode berjalan sebagai user server tanpa isolasi filesystem/jaringan).
- Hasil tool menyertakan catatan bahwa sandbox tidak tersedia.
- Env `MUSEHOOD_NO_BWRAP=1` memaksa mode cadangan (mis. untuk tes).

Untuk mengaktifkan sandbox penuh di VPS Ubuntu, aktifkan user namespace (perlu root; pada container LXC/OpenVZ kernel dikunci host — minta provider mengaktifkannya):

```sh
sudo sysctl -w kernel.unprivileged_userns_clone=1
echo "kernel.unprivileged_userns_clone=1" | sudo tee -a /etc/sysctl.conf
# Ubuntu 24.04 juga membatasi lewat AppArmor:
sudo sysctl -w kernel.apparmor_restrict_unprivileged_userns=0
echo "kernel.apparmor_restrict_unprivileged_userns=0" | sudo tee -a /etc/sysctl.conf
# Tes:
bwrap --unshare-user --ro-bind / / true && echo OK
```

Restart Musehood Go sesudah mengubah sysctl agar deteksi dijalankan ulang.

## Penyimpanan

`DATA_DIR` memakai direktori kerja sebagai default. Isinya `data.json` dengan skema Musehood versi 1 (atau `data.db` bila backend SQLite diaktifkan via env `MUSEHOOD_STORAGE=sqlite` — migrasi otomatis dari `data.json`, JSON dipertahankan sebagai cadangan), folder `queue/`, `avatars/` untuk unggahan, `images/` untuk gambar, `uploads/` untuk lampiran file, `sandbox/` sebagai folder kerja tool kursi, `projects/` untuk proyek coding bernama, `exports/` untuk zip hasil ekspor proyek, `snapshots/` untuk snapshot proyek, `skills/` untuk skill lokal per kursi, dan `tools/` untuk definisi tool kustom JSON. `data.json` ditulis atomik dengan izin `0600` dan memuat key gateway konfigurasi. Untuk memindahkan data Node, salin `data.json`, `queue/`, isi unggahan dari `public/avatars/`, serta `public/images/` ke struktur runtime Go. Jalankan satu proses per `DATA_DIR`.

## Performa

Terukur di VM pengembangan (RAM tersedia ~400 MB, GOMAXPROCS=2):

- `/api/state` lokal: median **2 ms** per request; proses server memakai **~10 MB** RAM; binary ~21 MB (termasuk driver SQLite pure-Go).
- Muatan awal frontend (JS+CSS yang benar-benar diunduh): **229 KB** sesudah code splitting (panel Pengaturan 82 KB + 7 dialog dimuat malas saat pertama dibuka, lalu di-prefetch saat idle).
- Ganti tema: **5–23 ms** (optimistis, tanpa render ulang daftar pesan); render awal 1000 pesan ±2,9 detik; rating optimistis 12–86 ms klik→aktif.
- `run_code` Python: **~50 ms** per eksekusi (termasuk startup sandbox + interpreter); JavaScript **~93 ms**.
- Deteksi pola berbahaya: 47 µs; tulis+baca file sandbox: 22 µs.

Benchmark dapat dijalankan ulang dengan `go test -bench . ./internal/musehood/`.
