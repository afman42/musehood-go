# Deployment & Operasi

Bagian dari dokumentasi [Musehood Go](../README.md): cara memasang, menjalankan, membangun, dan mengoperasikan aplikasi.

## Instalasi dari rilis (binary)

Binary mandiri: frontend tertanam di dalamnya, konfigurasi diatur lewat UI Pengaturan (tersimpan di `data.json` pada direktori data). Tidak ada file config wajib. Unduh arsip untuk OS/arsitektur Anda dari [rilis v1.12.3](https://github.com/afman42/musehood-go/releases/tag/v1.12.3), ekstrak, lalu jalankan. Verifikasi unduhan dengan `SHA256SUMS.txt` di rilis yang sama.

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
VERSION=v1.12.3 docker compose up -d --build
```

Buka **http://127.0.0.1:3001**. Data persisten di volume `musehood-data`. Tool kode (`run_code`/`run_shell`/`run_build`/`run_tests`/`run_server`) memakai bubblewrap di dalam container — aktifkan `privileged: true` di `docker-compose.yml` agar sandbox bekerja; tanpa itu tool kode jatuh ke mode terbatas (pesan error jelas), fitur chat lain tetap jalan.

### systemd (Linux)

Contoh unit generik siap salin: [`deploy/musehood-go.service`](../deploy/musehood-go.service) — sesuaikan `User`, `WorkingDirectory`, dan `ExecStart`, lalu `systemctl enable --now musehood-go`. Unit contoh memuat `TRUSTED_HOSTS` dari file env lewat `EnvironmentFile=-/opt/musehood-go/trusted-hosts.env` (tanda `-` = tidak gagal bila file belum ada); isi file itu satu baris, mis. `TRUSTED_HOSTS=contoh.com,*.contoh.com,203.0.113.7` — lihat [Akses via domain/IP + port](#akses-via-domainip--port). Alternatif otomatis: `./install.sh --service` (lihat [Instalasi sebagai service](#instalasi-sebagai-service-opsional)).

## Mulai

Gunakan Go **1.27.4** dan Node.js **24** untuk build pada VM ini.

```sh
cd ~/workspace/musehood-go
./build.sh
./musehood-go
```

Buka **http://127.0.0.1:3001**. Skrip memasang dependensi npm, membuat `frontend/build/`, lalu menjalankan `go build` dengan `GOPROXY=off`, `GOFLAGS=-mod=mod`, dan `GOTOOLCHAIN=local`. Node.js dipakai untuk build dan tes browser. Saat dijalankan, binary membawa HTML, JavaScript, CSS, dan avatar bawaannya sendiri.

### Flag CLI

```sh
./musehood-go -host 127.0.0.1 -port 3001 -data-dir /path/data -trusted-hosts chat.example.org
./musehood-go -version   # tampilkan versi
./musehood-go -h         # bantuan
```

| Flag | Bawaan | Env | Keterangan |
| --- | --- | --- | --- |
| `-host` | `127.0.0.1` | `HOST` | Host untuk mendengarkan; kosongkan (`-host ""`) untuk semua antarmuka |
| `-port` | `3001` | `PORT` | Port untuk mendengarkan (1–65535) |
| `-data-dir` | direktori kerja | `DATA_DIR` | Direktori data runtime |
| `-trusted-hosts` | — | `TRUSTED_HOSTS` | Host tambahan yang dipercaya, dipisahkan koma (hostname, IP, `*.domain`, atau `*`; port diabaikan) |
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

## Build release (semua platform)

`build-release.sh` membangun frontend sekali, lalu cross-compile binary Go untuk semua pasangan `GOOS/GOARCH` dari `go tool dist list` (`CGO_ENABLED=0`, `GOPROXY=off`, `GOFLAGS=-mod=mod`). Hasilnya di `dist/<os>-<arch>/musehood-go` (`.exe` untuk windows).

```sh
cd ~/workspace/musehood-go
./build-release.sh
```

Yang wajib berhasil: `linux/amd64`, `linux/arm64`, `darwin/amd64`, `darwin/arm64`, `windows/amd64`, `windows/arm64`. Platform yang gagal (Android 32-bit/amd64 dan iOS — butuh external linking cgo) dan yang bukan executable mandiri (`js/wasm`, `wasip1/wasm`) dilewati dan dicatat di `dist/build-release.log`. Direktori `dist/` tidak masuk git (lihat `.gitignore`); binary release diunggah sebagai asset GitHub Release (tag `v1.1.0` ke atas). Lihat hasil build tiap platform di [TESTS.md](../TESTS.md).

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
