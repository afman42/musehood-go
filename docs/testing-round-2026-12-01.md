# Ronde testing menyeluruh — 1 Desember 2026

Perintah Arman: "Boleh dicoba semua, asalkan jangan merusak fitur dan jangan merusak tampilan sebelumnya yang sudah dikerjakan." Ronde ini memakai kerangka STLC 7 fase dan skill testing backend (golang-testing, golang-stretchr-testify, golang-benchmark, golang-concurrency, golang-safety, golang-security, golang-lint, golang-troubleshooting) serta frontend (svelte-core-bestpractices, ui-ux-tester, ui-ux-pro-max, svelte-reference). Empat celah yang belum punya skill khusus dicoba dengan tool yang ada: E2E browser menyeluruh, fuzzing Go, load test, dan audit aksesibilitas axe.

## Syarat Arman dipenuhi

Tidak ada fitur yang diubah dan tidak ada tampilan yang diubah dalam ronde ini. Satu-satunya perubahan kode produk adalah perbaikan aksesibilitas yang tidak mengubah tampilan: `tabindex="0"` pada teks pertanyaan agar area gulir bisa difokus keyboard (commit `f32889c` + `0b70adb`). Sisanya adalah perubahan baseline visual (artefak tes) dan dokumentasi. Binary produksi v1.12.7 (sha256 `1aff0918…`) dipulihkan persis sesudah E2E; service lokal terverifikasi 200 di akhir. Tidak ada push, deploy, atau rilis.

Catatan awal: saat ronde dimulai, service produksi mati (unit systemd hilang sesudah VM berganti). Service dipulihkan dengan `restore-units.sh` sebelum testing; produksi 200 sejak saat itu.

## Backend

- `go test ./...` penuh hijau (581 fungsi tes `internal/musehood` + 5 `main`, 237 dtk), coverage total **82,2%** — ratchet ≥81,8% lolos, file >1.900 baris tidak membesar.
- `go vet` bersih, `gofmt` bersih, `govulncheck` 0 kerentanan.
- Subset `-race` (spend limit, TOTP, autobackup, healthz, symlink path, health, PIN/lock, queue, konkuren) bersih.
- `staticcheck` hanya hint gaya lama ST1005/ST1013 yang sudah dikenal; tidak ada temuan baru.
- Benchmark (23, 100x): angka sejalan catatan sebelumnya (ParseToolBlock ~2,0 µs, DangerousCode ~49 µs, HTMLToText ~150 µs, VerifyPIN ~0,52 µs, RepairLooseJSON ~6,0 µs).
- **Fuzzing**: `FuzzParseToolBlock` 45 dtk / 113.023 eksekusi PASS; `FuzzRepairLooseJSON` 45 dtk / 154.059 eksekusi PASS. Tidak ada crash baru.

## Frontend

- svelte-check 0 error (1 peringatan lama), unit **107/107**, component **52/52**.

## E2E browser (Chromium lokal, binary uji + mock gateway)

Semua suite dijalankan: inti 21, Markdown 11, Pengaturan 20, Health 10, Depth Settings 10, Aksi Pesan 10, PIN Lock 11, Mobile UI 26, Mobile Input 15, Depth 23, live-e2e 49, Heavy 26, Heavy Stress 16, Heavy2 Stress 18, Heavy3 6, Perf 34, Buttons Perf 10 — **semua PASS**.

Dua kegagalan baseline visual, keduanya dibuktikan bukan regresi kode:

- `frontend-visual`: `dialog-pengaturan` (0,112%, lulus pada jalan ulang — flake font-swap lama) dan `pengaturan-log-tool` (1,07–1,08%; binary produksi v1.12.7 juga gagal 0,183% — isi log tool dinamis, angka durasi berubah tiap jalan). Baseline tidak diubah; ini flake lama yang sudah dicatat.
- `frontend-visual-heavy`: 8 baseline gagal 0,5–1,1% dengan rasio **identik** di binary produksi v1.12.7 — drift metrik font lingkungan sesudah VM berganti. Baseline diperbarui (commit `4290187`), suite kini 8 PASS.
- `frontend-heavy2-visual`: 4 baseline pengaturan gagal di binary uji tetapi lulus 0,000% di binary produksi. Penyebabnya geser teks 1px dari reset CSS h4–h6 (commit `69d3b5f`, ronde "Boleh diperbaiki" sebelumnya); isi dan tata letak identik. Baseline diperbarui (commit `58b19d0`), suite kini 8 PASS. Ini perubahan 1px dari ronde sebelumnya, bukan ronde ini; dicatat di sini agar Arman tahu.
- `frontend-e2e-chains`: 9 PASS, 1 FAIL `visual pengaturan-rantai` (2,809% binary uji; 2,645% binary produksi) — drift lingkungan yang sama, bukan regresi.

`tests/binary.test.mjs`: 1 gagal karena port 3001 dipakai service produksi (batasan lama yang sudah dicatat di TESTS.md), 1 dilewati (butuh `MUSEHOOD_BROWSER=1`). Perilaku binary yang sama tercakup live-e2e 49 PASS di port acak.

## Load test

Script Node sekali pakai di `/tmp` (bukan bagian repo) memakai harness repo: binary uji + mock gateway, data sementara, 50 konkuren. Hasil (VM 1,5 CPU bersama; latensi termasuk overhead klien Node):

| Endpoint | n | Error | Rata-rata | p95 | p99 | RPS |
|---|---|---|---|---|---|---|
| `GET /` | 1.000 | 0 | 26,5 ms | 58,8 ms | 59,5 ms | 1.582 |
| `GET /api/state` | 1.000 | 0 | 27,9 ms | 65,4 ms | 86,1 ms | 1.277 |
| `GET /healthz` | 1.000 | 0 | 4,8 ms | 7,8 ms | 36,0 ms | 7.143 |
| `POST /api/message` (20 konkuren) | 200 | 0 | 64,6 ms | 195,4 ms | 268,4 ms | 163 |

State tetap 200 sesudah beban. Tidak ada provider eksternal yang dibebani.

## Aksesibilitas

Audit axe-core lokal (suite yang sudah ada): a11y 19 PASS, a11y-depth 18 PASS, a11y-heavy 16 PASS. Satu temuan nyata di heavy2-a11y: pelanggaran serius `scrollable-region-focusable` pada teks pertanyaan (area gulir tanpa akses keyboard) di tema terang dan gelap. Diperbaiki dengan `tabindex="0"` + komentar alasan (commit `f32889c`, `0b70adb`); suite kini 11 PASS. Perbaikan ini tidak mengubah tampilan saat diam; garis fokus hanya muncul saat navigasi keyboard.

## Celah yang tersisa (jujur)

- Baseline `pengaturan-log-tool` dan `pengaturan-rantai` tetap flake karena isi dinamis dan drift font; tidak diperbarui karena akan gagal lagi pada jalan berikutnya.
- `binary.test.mjs` kasus port 3001 tidak bisa jalan selama produksi hidup (batasan lama).
- Load test memakai mock gateway; latensi provider sungguhan tidak diukur (di luar cakupan, dan provider eksternal tidak boleh dibebani).
- Cross-browser tetap Chromium saja (unduhan browser lain diblokir di VM).
- TOCTOU symlink/DNS dari review 1 Des belum dikerjakan (di luar cakupan ronde ini).
- Fuzz hanya dua target parser yang sudah ada; target fuzz baru tidak ditambah ronde ini.
