# Review gabungan semua skill (5 Des 2026)

Perintah Arman 11:37 WIB: "Refresh ulang skill. Gabungkan semua skill
utk projek musehood-go dan cek semua file dan review". Skill sudah
di-refresh (539 folder Muse + pi, disinkronkan). Rantai yang dipakai:
`skill-combos` §1 (project code) + skill domain terpasang
(golang-*, golang-pro, svelte-*, senior-*, software-architecture,
api-security-best-practices, web-performance-optimization,
code-review-skill, code-reviewer, find-bugs, vulnerability-scanner,
top-web-vulnerabilities, test-detect, software-testing-lifecycle,
telegram-bot-builder, mcp-builder/mcp-integration, agent-memory-mcp,
systematic-debugging, verification-before-completion). Script
pendamping skill dipindai, tidak dijalankan membabi buta.

Empat reviewer read-only paralel memeriksa semua file (backend Go,
frontend SvelteKit, tes, skrip, konfigurasi, docs) dengan lensa skill
per kelompok. Temuan diverifikasi ke kode; bug/risiko nyata
diperbaiki dengan tes regresi (gagal dulu → hijau); keputusan lama
yang disengaja dicatat apa adanya; saran perubahan perilaku/fitur
dicatat sebagai usulan. Produksi v1.12.22 di VM + VPS tidak disentuh
(healthz terverifikasi di akhir). Tanpa push/rilis/deploy.

## Diperbaiki — keamanan (`5572fe7`, `4c7effa`, `d2c8900`)

- **Oracle PIN (TINGGI):** kode TOTP kosong tidak dihitung kegagalan
  rate-limit, sehingga pesan "Kode TOTP diperlukan" bisa dipakai
  menebak PIN tanpa batas. Kini dihitung kegagalan; pesan UX tetap.
- **Eksekusi proyek tanpa persetujuan (TINGGI):** di mode cadangan
  (tanpa bwrap) `run_build`/`run_tests`/`run_lint`/`format_code`/
  `allowlist_shell` berjalan langsung sebagai user server tanpa
  persetujuan. Kini wajib persetujuan saat sandbox tidak tersedia;
  `debug_launch` wajib persetujuan di kedua mode; cek path memakai
  `withinDir` (bukan prefix leksikal).
- **`run_server` tanpa persetujuan + jaringan host:** kini wajib
  persetujuan di kedua mode.
- **Git repo mengeksekusi sebagai user server:** semua pemanggilan
  git kini memakai `gitHardeningArgs()` (hooksPath=/dev/null,
  fsmonitor kosong, pager=cat, protocol.ext=never) +
  `--no-ext-diff/--no-textconv` untuk diff/log/show;
  `projectPath` menolak segmen `.git`; tool `git` "baca-saja"
  dibatasi (branch hanya daftar, remote hanya -v/show/get-url);
  URL remote dengan kredensial tertanam disensor di detail
  persetujuan, respons API, keluaran tool, dan pesan error push
  (`redactRemoteURL` + `redactRemoteURLsInText`).
- **Nama ekspor dapat ditebak:** zip ekspor proyek di `/exports/`
  (disajikan tanpa PIN) kini memuat uuid, bukan hanya timestamp
  per detik.
- **Restore mematikan TOTP diam-diam:** restore kini mempertahankan
  `TOTPSecret` + `TOTPLastCounter` mesin ini, seperti PINHash.
- **`data.db` tanpa 0600:** file SQLite dibuat dan di-chmod 0600
  (termasuk -wal/-shm) karena memuat semua kunci API/token.
- **Spam login menulis ulang seluruh data:** log audit kegagalan
  masuk di-debounce 10 detik.
- **allowlist_shell mode direct** menolak argumen path absolut/`..`.

Tes: `internal/musehood/review20261205_security_test.go` (11 tes).

## Diperbaiki — konkurensi/engine (`2a15e6c`, `cec9f6c`, `d2c8900`)

- **Job dibatalkan jalan lagi (TINGGI):** `advanceLocked` hanya
  melewati status "completed", jadi job "error" (dibatalkan/yatim)
  dijalankan lagi oleh tick. Perbaikan akhir memakai `jobTerminal`:
  job error hanya terminal bila langkah aktifnya juga error
  (dibatalkan); job yatim sesudah restart (langkah masih
  pending/waiting) tetap dilanjutkan — membedakan batal vs yatim
  adalah pelajaran dari 4 regresi suite penuh pertama
  (TestRestart*/TestHeavyRestartMidJob). Pembatalan juga menghapus
  file antrean job.
- **Timeout klien gateway 60 detik** memotong balasan/stream model
  lambat: panggilan gateway/stream/unduhan kini memakai klien tanpa
  Timeout total (batasnya konteks pemanggil).
- **Keluaran proses tanpa batas:** `runCappedOutput` membatasi
  keluaran yang dikendalikan model (build/test/run_code/git/
  ast-grep/audit) ke 1 MB (awal+akhir + penanda potong).
- **CDP tanpa deadline:** handshake WebSocket, panggilan CDP, dan
  tulis frame kini ber-deadline; deadline `waitEvent` dibersihkan
  agar tidak memotong panggilan berikutnya.
- **Jadwal gagal dicoba tiap tick 750 ms:** kini dimajukan ke
  kejadian berikutnya (sekali-kirim yang gagal dibuang).
- **Kesehatan per model:** satu fetch `/models` gagal tidak lagi
  menandai semua model mati (hasil sebelumnya dipertahankan);
  `modelHealthLoop` ditulis ulang (cek pertama 10 detik, lalu tiap
  interval, tanpa dobel); model mati terlihat di kesehatan kursi
  walau cek provider belum mengisi peta.
- **Kebocoran:** folder `eval-*` dihapus saat sesi berhenti/gagal;
  sesi debug yang gagal handshake dibersihkan, dan launch baru yang
  gagal tidak lagi membunuh sesi lama yang bekerja.
- **Baca baris tanpa batas:** `readRPCLine` memakai `ReadSlice`;
  MCP stdio + stream gateway memakai `readBoundedLine` berbatas
  keras.

Tes: `internal/musehood/review20261205_engine_test.go` (7 tes) +
`TestSeatHealthDeadModelBeforeProviderCheck` +
`TestFallbackSkipsKnownDeadModel` + `TestWrapPDFTextLongWord`
(kata tunggal panjang di ekspor PDF kini dipecah, tidak meluber).

## Diperbaiki — frontend (`0bb63a9`, `faacf60`)

- **Ekspor 401 saat PIN aktif:** tiga jalur ekspor memakai
  `window.open` (tanpa header sesi). Kini fetch+blob berheader
  `X-Page-Session` (`downloadExport`), nama file dari
  Content-Disposition.
- **Toast hilang di dialog:** ScheduleDialog kini menampilkan Toast;
  GitPanel diberi id agar target toast konsisten; kegagalan Debat
  kini dinotifikasi (sebelumnya senyap).
- **Service worker meng-cache semua GET /api/*:** kini hanya
  `/api/state` yang disimpan untuk offline; logout/kunci menghapus
  Cache Storage. Cache diganti ke `musehood-v4`.
- **Panel Git tak terbaca di mode gelap:** warna keras `#fff`
  diganti variabel tema.
- **SettingsOmp.reload() tak pernah dipanggil:** kini di-reload
  saat dialog Pengaturan dibuka.
- **Enter di sub-panel men-submit form induk:** submit Pengaturan
  hanya dari tombol submit eksplisit.
- **Fetch/XHR tanpa timeout:** fetch API 60 detik
  (`AbortSignal.timeout`), XHR unggah 300 detik.
- **Kecil:** `seats[0]` aman (`?.`), live region ganda dihapus,
  ABTestDialog selalu menyegarkan daftar model, textarea edit
  autofocus, kontras outline fokus ≥3:1, tombol aksi pesan 28px.

## Diperbaiki — skrip/config/docs/tes (`869ee68`, `da76e0c`, `a3981fc`)

- `build-release.sh`: platform wajib yang gagal kini menggagalkan
  build; `npm ci`; langkah 5 membuat `SHA256SUMS.txt` (arsip +
  binary polos) yang dirujuk README/docs.
- `install.sh`: verifikasi SHA256 unduhan terhadap SHA256SUMS.txt;
  cek layanan via `/healthz` (bukan `/api/state` yang butuh PIN).
- `musehood-go.service`: EnvironmentFile opsional (`-`).
  Catatan: `Environment=PORT=3001` dipertahankan — env PORT memang
  dibaca `main.go`, bukan mati.
- `.gitignore`: menutup `data.db`/`-wal`/`-shm`; `run-tunnel.sh`
  kini ter-commit (dipakai unit tunnlgg-tunnel, sebelumnya
  di-ignore).
- `restore-units.sh`: komentar 6 unit; gagal keras (exit ≠ 0) bila
  sumber unit hilang atau gagal start.
- `scripts/ratchet.sh`: menerima profil coverage mentah
  `-coverprofile` (menghitung dari blok statements).
- Docs: `trustedProxies` bukan file config (hanya flag/env) di
  `features.md` + `features-round-2026-12-04.md`; TESTS.md 718
  fungsi tes + cara membuat coverage.txt; README tiga dependensi
  langsung (sqlite, go-telegram/bot, brotli); `api.md` format
  ekspor lengkap (html/json/md/pdf).
- Tes: `mcp_annotations_test.go` memulihkan `approvalTimeout` via
  `t.Cleanup`; tes baru E2E login rate-limit via proxy tepercaya
  (`TestLoginRateLimitViaTrustedProxy`) dan annotations MCP jalur
  HTTP (`TestMCPAnnotatedToolsApprovalHTTP`); E2E Panel Git
  diperbaiki (`report.finish()` tidak ada di harness →
  `report.summary()` + exit code).

## Keputusan lama yang disengaja (dicatat, tidak diubah)

- X-Forwarded-For/Proto hanya dari proxy tepercaya (fitur #10,
  4 Des) — sudah benar, kini ditambah tes E2E login.
- slog terstruktur, MCP annotations + protocolVersion (usulan #2/#5
  ronde 16 skill) — sudah terpasang di v1.12.22.
- Escape menutup pemilih emoji (keputusan standar 4 Des) — tetap.
- Folder proyek 0777/file 0666 di sandbox eval/run_code: disengaja
  agar kernel berjalan sebagai nobody bisa membaca (pola lama);
  tidak diubah.
- Sisa `CombinedOutput` pada perintah beroutput kecil (git push,
  probe bwrap, versi chrome, error TTS) dibiarkan.

## Usulan menunggu Arman (tidak diterapkan)

- Dashboard biaya/token per kursi/provider.
- Memori kursi yang bisa dicari (full-text atas memory kursi).
- Rantai kursi visual (editor grafis rantai).
- Telegram Mini App (perlu keputusan auth: initData vs PIN).
- Musehood Go sebagai server MCP (permukaan baru).
- Mode rapat terjadwal.
- Celah yang butuh Arman: token GitHub di Pengaturan + repo uji
  (github_push + push Panel Git nyata), terima Telegram live,
  konfirmasi/batalkan keputusan Escape pemilih emoji.

## Validasi akhir

- `go test ./... -count=1`: PASS (456,8 dtk; coverage internal
  83,3%, total 83,1%; 718 fungsi tes internal + 5 main + 26
  benchmark + 2 fuzz). Suite pertama menemukan 4 regresi dari
  perbaikan ronde ini; diperbaiki dan diulang hijau penuh.
- Ratchet OK (≥81,8%), `govulncheck` 0, `go vet`/`gofmt` bersih.
- Frontend: svelte-check 0 error (1 warning false positive lama),
  unit 158/0, component 66/0.
- E2E: inti 21 PASS, aksi 10 PASS, Panel Git 8 PASS.
- Produksi: binary dipulihkan persis (sha256 `1da25960…` sama
  dengan salinan dist), healthz v1.12.22 di VM (127.0.0.1:3001)
  dan VPS (https://msgo.just-wrapper.my.id). VM sempat berganti di
  tengah ronde; 6 unit dipulihkan via restore-units.sh.
- 12 commit lokal di atas `72dcfee` (HEAD `d2c8900` + commit docs
  laporan ini), tanpa push/rilis/deploy.
