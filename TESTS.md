# Pengujian Musehood Go

Terakhir dijalankan 19 Desember 2026 dengan Go 1.27.4 (`linux/amd64`), Node.js 24.22.1, dan Chromium lokal melalui Playwright 1.65.1. Pengujian memakai gateway mock di loopback dan direktori data sementara.

## Cara menjalankan tes

```sh
export PATH=/home/hatch/go-toolchain/go/bin:$PATH
export GOPROXY=off GOFLAGS=-mod=mod GOTOOLCHAIN=local
./build.sh
go test ./...
go test -race ./...
go test -bench . ./internal/musehood/
(cd frontend && npm run check)
node tests/live-e2e.mjs
node --test tests/binary.test.mjs
MUSEHOOD_BROWSER=1 node --test tests/binary.test.mjs
(cd frontend && npm run test:unit && npm run test:component)
node tests/frontend-e2e.mjs
node tests/frontend-e2e-settings.mjs
node tests/frontend-e2e-actions.mjs
node tests/frontend-a11y.mjs
node tests/frontend-visual.mjs        # --update untuk memperbarui baseline
node tests/frontend-perf.mjs
node tests/frontend-e2e-health.mjs    # --update untuk baseline kursi-sehat
node tests/frontend-e2e-mobile-ui.mjs # UI mobile 390x844: tombol satu baris geser + textarea ringkas + kartu persetujuan utuh
node tests/frontend-e2e-mobile-input.mjs # input mobile: tap tidak melompat, tap luar/kirim tidak menutup fokus
.agents/skills/verify-musehood-go/control-musehood-go.mjs all # verifikasi runtime: instance uji data kosong + UI asli + bukti
```

Verifikasi runtime (`/verify-musehood-go`, skill di `.agents/skills/verify-musehood-go/`): satu perintah menjalankan instance uji terpisah dari data kosong di port bebas (produksi 3001 tidak disentuh), doctor, lalu mengemudikan UI asli di Chromium dengan mock gateway untuk 5 fitur inti (chat kursi, ruang, pencarian, pengaturan, persetujuan tool). Bukti screenshot/log tinggal di `/tmp/musehood-verify-evidence/<run-id>/` dan tetap ada sesudah cleanup mematikan PID uji. Peta fitur dan resepnya di `.agents/skills/verify-musehood-go/features/`; audit berkala lewat `/maintain-verification-skill`. Pertama dijalankan 19 Des 2026: doctor 5/5 dan drive 6/6 PASS pada binary dev dan v1.12.28, produksi tetap `healthz` v1.12.28.

`tests/live-e2e.mjs` menjalankan binary asli terhadap gateway mock dan menguji 46 skenario end-to-end. Uji Chromium menggunakan instalasi Playwright lokal. Isi `PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH` bila menggunakan executable Chromium dari lokasi lain. Hasil dan cakupan pengujian tercatat di file ini.

Suite backend (`internal/musehood/*_test.go` + `main_test.go`, 773 fungsi tes `internal/musehood` + 6 `main` + 25 benchmark + 2 fuzz) mencakup: unit (parsing, tool, gambar, ruang), API/endpoint + kontrak respons (status, bentuk JSON, redaksi kredensial, validasi), database/penyimpanan (roundtrip `data.json`, data rusak, migrasi, konkurensi, restore termasuk penolakan file >32MB), keamanan (matriks SSRF, traversal sandbox, zip-slip, pola kode berbahaya, gerbang persetujuan), integrasi/E2E layanan (injeksi skill, fallback model + rantai fallback, persetujuan via API, tool kustom, isolasi ruang, streaming SSE + fallback, regenerate, pesan terjadwal + jadwal berulang, template diskusi, ringkasan + kompaksi konteks, pencarian berfilter, sematan ruang + tema), jalur sukses tool jaringan (`fetch_url`, `web_search`, `http_get` kustom, terjemahan, kurs, QR, RSS, transkrip YouTube, `http_post` berpersetujuan — resolver DNS di-stub ke IP publik dan URL API diganti server lokal dalam tes, penjaga SSRF produksi tidak dilemahkan), pengetesan berat (konkurensi 100 POST bersamaan, fuzz 31 endpoint × 23 payload, 5000 pesan, semua 119 tool bawaan dengan argumen valid + invalid, SQLite 1000 pesan), tool gaya OpenCode (alur tanya-jawab + timeout, spawn/check subagent + penolakan kedalaman 2, Code Mode RPC + batas panggilan, worktree git nyata, degradasi + render Chromium nyata, server MCP palsu stdio + persetujuan + redaksi env), penyelarasan tool koding dengan kode referensi OpenCode + oh-my-pi (selektor baris inline di path, batas read 2000 baris + baca direktori, edit mempertahankan CRLF + petunjuk baris terdekat/sudah-diterapkan, grep skip/case/batas pratinjau 2000 karakter, glob hidden + catatan pemotongan + glob-di-path, shell timeout/workdir + persetujuan, patch amplop `*** Begin Patch` atomik + tingkatan pencocokan konteks, deskripsi skema native), tool-calling native streaming + kelanjutan loop agen (akumulasi delta `tool_calls`, argumen objek, id kosong lokal, fallback streaming→teks, kelanjutan `finish_reason: length`, coba ulang balasan kosong, dorongan kelanjutan, putaran ringkasan akhir saat batas putaran tercapai), tool gaya omp (ast-grep nyata + pratinjau/apply, LSP gopls nyata + server LSP palsu, kernel eval persisten, DAP delve nyata + server DAP palsu, CDP Chromium nyata, API GitHub palsu lokal, pemindaian keamanan, hub/checkpoint/todo/memori, kebijakan deny/prompt, katalog on-demand) dan **skenario agen gabungan** (8 alur multi-tool lewat dispatch penuh: coding, riset, orkestrasi, Code Mode, plan mode, MCP dalam rantai, eval persisten, kebijakan), dan performa/beban/stres (300 request konkuren, 24 pesan konkuren, state 3.000 pesan, throughput `run_code` — dilewati pada `go test -short`).

Suite frontend mencakup: unit (169 tes: `frontend/tests/unit/`, helper format/API, parser Markdown, lazy-load syntax highlighting + composable `chat.svelte.ts` yang dikompilasi dan dijalankan di Node dengan fetch/document stub, via `node --test`; sejak refactor v1.12.20 juga keputusan kirim pesan `send.ts`, urutan `openLazyDialog`, pemilihan ruang `shortcuts.ts`, sinkronisasi draft/unggahan/pencarian, dan `viewport.ts`; sejak ronde 3 Des 2026 juga `keepMessageFocus` (`focus.ts`) dan pipa dalam kode backtick ganda pada tabel Markdown; sejak 7 Des 2026 juga `desktopNotify` + notifikasi error/persetujuan), komponen (65 tes: `frontend/tests/component/`, render SSR komponen Svelte, termasuk komponen hasil refactor `LoginScreen`, `GroupHeader`, `BranchBar`, `LoadingOverlay`, `MessageList`; sejak ronde 3 Des 2026 juga `CodeBlock`, `MentionDialog`, lampiran gambar/non-gambar, dan pemilih reaksi; sejak 7 Des 2026 juga chip sumber RAG + komponen panel debug), E2E UI (`tests/frontend-e2e.mjs` 21 + `frontend-e2e-markdown.mjs` 11: semua sintaks dasar Markdown ter-render di bubble + `frontend-e2e-depth.mjs` 22 + `frontend-e2e-depth-settings.mjs` 10: chat, mention + modal info kursi, render Markdown + syntax highlighting, pengaturan, pin, ruang, pencarian, persetujuan tool, alur PIN, ringkasan ruang, fork, rerun, reaksi, arsip, ekspor, urutan kursi, shortcut; `tests/frontend-e2e-settings.mjs` 20: CRUD provider + fetch/test models, toggle, kursi custom, kelola ruang, preset, statistik, backup/restore, ekspor; `tests/frontend-e2e-actions.mjs` 10: edit/hapus pesan, reaksi, balas/kutip, unggah gambar & file; sejak 7 Des 2026 juga `frontend-e2e-touch-targets.mjs` 12: target sentuh ≥28px mobile+desktop, `frontend-e2e-event-log.mjs` 10: cari/filter level/paginasi/ekspor log, `frontend-e2e-desktop-notify.mjs` 12: notifikasi desktop, `frontend-e2e-debug.mjs` 12: panel debug DAP), aksesibilitas (`tests/frontend-a11y.mjs` 20 + `frontend-a11y-depth.mjs` 18: audit axe-core mode terang + gelap, nama aksesibel, alt, keyboard/fokus, kontras WCAG, target sentuh), visual regression (`tests/frontend-visual.mjs`: screenshot 12 skenario vs baseline piksel di `tests/visual-baselines/`), cross-browser/performance (`tests/frontend-perf.mjs` 34: viewport 320–1920px, emulasi sentuh iPhone, anggaran timing/bundle/polling — Chromium saja karena unduhan browser lain diblokir di VM pengembangan), pengetesan berat UI (`frontend-e2e-heavy.mjs` 29 + `frontend-heavy-stress.mjs` 16 + `frontend-a11y-heavy.mjs` 16 + `frontend-visual-heavy.mjs` 8 baseline), dan performa tombol (`tests/frontend-buttons-perf.mjs` 10: tema <300 ms tanpa longtask, rating optimistis, spinner dialog malas, prefetch tanpa fetch tool-log, spinner ganti ruang).

## Review gabungan semua skill (5 Des 2026)

Perintah Arman 11:37 WIB: refresh skill, gabungkan semua skill untuk proyek, cek dan review semua file. Laporan lengkap di `docs/review-combined-2026-12-05.md`. Empat reviewer read-only (keamanan, konkurensi/engine, frontend, skrip/config/docs/tes) menghasilkan ±70 temuan terverifikasi; yang nyata diperbaiki dengan tes regresi (gagal dulu → hijau) dalam 12 commit lokal di atas `72dcfee`, tanpa push/rilis/deploy. Tes baru: `review20261205_security_test.go` (oracle PIN/TOTP kosong, gerbang eksekusi tanpa persetujuan, allowlist_shell direct, run_server wajib persetujuan, projectPath tolak `.git`, git baca-saja tolak mutasi, hardening args, restore pertahankan TOTP, nama ekspor acak, izin data.db 0600, sensor kredensial remote), `review20261205_engine_test.go` (job dibatalkan tidak jalan lagi, file antrean dibatalkan terhapus, gateway lambat tidak terpotong timeout klien, keluaran proses dibatasi, jadwal gagal dimajukan, fetch kesehatan gagal tidak menimpa hasil sehat, fallback melewati model mati), `TestWrapPDFTextLongWord`, `TestLoginRateLimitViaTrustedProxy`, `TestMCPAnnotatedToolsApprovalHTTP`, `TestSeatHealthDeadModelBeforeProviderCheck`. Suite penuh pertama menemukan 4 regresi dari perbaikan itu sendiri (job yatim restart ikut terminal + sesi debug lama terbunuh launch gagal) — diperbaiki (`jobTerminal` membedakan batal vs yatim; penggantian sesi debug sesudah handshake berhasil) dan suite diulang hijau: `go test ./...` PASS (456,8 dtk, coverage internal 83,3%, total 83,1%), ratchet OK, `govulncheck` 0, vet/gofmt bersih; frontend check 0 error, unit 158/0, component 66/0, E2E inti 21 PASS, E2E aksi 10 PASS, E2E Panel Git 8 PASS (sekaligus memperbaiki `report.finish()` yang tidak ada di harness). Binary produksi dipulihkan persis (sha256 `1da25960…` = salinan dist), healthz v1.12.22 di VM + VPS.

## Rilis v1.12.26 (8 Des 2026)

Rilis ini menggabungkan sembilan perbaikan dari laporan `/reframe` 8 Des 2026 (verifikasi jalur native di batas putaran, kontrak antrean file + nomor urut SSE, kunci DATA_DIR, rotasi token pekerja + audit ambient authority, ukur blob state + nomor urut simpan, arsip ToolLog sebelum FIFO memotong, token streaming dicatat + biaya tes kesehatan dipisah, produk satu pemilik di docs, `docs/decisions.md`) + 1 perbaikan integrasi (fsync dihapus dari tulis save-seq). Validasi rilis: `go test ./... -count=1` hijau (2 paket ok, 756 fungsi tes internal + 5 main + 25 benchmark, 757,8 dtk; run pertama kena timeout 10 menit di bawah beban VM, run ulang `-timeout 20m` hijau), ratchet `--lines-only` OK, `govulncheck` 0, vet bersih, gofmt bersih sesudah format ulang 1 file tes baru (hanya spasi). Frontend tidak berubah di rilis ini, jadi check/unit/component/E2E tidak diulang (terakhir hijau pada validasi v1.12.25). Coverage tidak diukur ulang pada patch ini (terakhir 82,8% pada validasi v1.12.24). Build multi-arch + verifikasi hash aset ada di catatan rilis GitHub.

## Rilis v1.12.25 (8 Des 2026)

Rilis ini menggabungkan tiga perbaikan temuan rendah dari deep-dive 7 Des 2026 (fase verifikasi jalan walau batas 12 putaran tool habis, komentar retensi ToolLog 500 → 5.000, Panel Git tidak lagi `git init` diam-diam saat dibuka). Validasi rilis: `go test ./... -count=1` hijau (2 paket ok, 724 fungsi tes internal + 5 main + 25 benchmark, 464,1 dtk; run ini ulangan bersih dari run sebelumnya yang sempat FAIL sekali tanpa nama tes lalu lolos), ratchet `--lines-only` OK, `govulncheck` 0, vet/gofmt bersih; frontend check 0 error 0 warning, unit 156, component 65, E2E Panel Git 12 PASS (termasuk 4 cek baru alur init eksplisit). Coverage tidak diukur ulang pada patch ini (terakhir 82,8% pada validasi v1.12.24). Build multi-arch + verifikasi hash aset ada di catatan rilis GitHub.

## Rilis v1.12.24 (7 Des 2026)

Rilis ini menggabungkan lima fitur pilihan Arman (#39, #8, #24, #33, #34) dan perbaikan audit softeng-principle 7 Des 2026 (11 fitur tak terpakai dihapus, tool 119 → 112, binary produksi dipisah dari build dev, watchdog memeriksa versi di `/healthz`). Validasi rilis: `go test ./... -count=1` hijau dua kali (2 paket ok, 697 fungsi tes + 25 benchmark; jalan pertama 545,0 dtk, jalan kedua dengan coverage 507,9 dtk, coverage total 82,8%, internal 82,8%), ratchet lolos, `govulncheck` 0, vet/gofmt bersih; frontend check 0 error 0 warning, unit 165, component 69, E2E baru target sentuh 12 + log proses 10 + notifikasi desktop 12 + panel debug 12 PASS. Build multi-arch + verifikasi hash aset ada di catatan rilis GitHub.

## Rilis v1.12.23 (5 Des 2026)

Rilis ini menggabungkan ronde 5 fitur pilihan Arman (proxy tepercaya, tes tanpa tidur tetap, ekspor PDF + per topik, kesehatan per model berkala, Panel Git tuntas) dan review gabungan semua skill di atas. Validasi rilis: suite backend hijau (718 tes, coverage 83,3%, ratchet lolos, `govulncheck` 0, vet/gofmt bersih); frontend check 0 error, unit 158/0, component 66/0, E2E inti 21 PASS, E2E aksi 10 PASS, E2E Panel Git 8 PASS. Build multi-arch + verifikasi hash aset ada di catatan rilis GitHub.

## MCP annotations + slog + rilis v1.12.22 (4 Des 2026)

Perintah Arman 17:30 WIB: implementasi usulan #2 dan #5 laporan 16 skill, lalu rilis. **MCP annotations**: tool dengan `readOnlyHint: true` dan tidak destruktif berjalan tanpa persetujuan; `destructiveHint: true` dan tool tanpa annotations tetap wajib persetujuan kind `mcp` (tes `TestMCPToolNeedsApproval` 8 kasus + `TestMCPAnnotatedToolsApproval` ujung-ke-ujung dengan server MCP palsu stdio beranotasi). **protocolVersion**: balasan `initialize` di luar 2024-11-05, 2025-03-26, 2025-06-18 (termasuk kosong) ditolak dengan error jelas (tes `TestMCPInitializeProtocolVersion` dengan server HTTP palsu). **slog**: semua `log.Printf` backend pindah ke `log/slog` handler teks (tes `TestLogHandlerFormat`). Validasi: `go test ./... -count=1` hijau (coverage total 83,2%, internal 83,1%), ratchet OK, vet/gofmt bersih, `govulncheck` 0; frontend check 0 error, unit 158/0, component 66/0, E2E inti 21 PASS, E2E aksi 10 PASS.

## Menjalankan 16 skill baru (4 Des 2026)

Perintah Arman: jalankan satu per satu skill golang-pro, sveltekit, telegram-bot-builder, telegram-mini-app, mcp-builder, mcp-integration, agent-memory-mcp, fastmcp-server, test-detect, senior-frontend, senior-backend, software-architecture, senior-qa, senior-security, api-security-best-practices, web-performance-optimization. Laporan lengkap di `docs/skills-run-2026-12-04.md`. **1 celah diperbaiki**: `memory_save`/`memory_retain`/`learn`/`memory_edit update` menyimpan teks kursi tanpa redaksi — nilai rahasia yang dikenal aplikasi kini disembunyikan sebelum disimpan (tes regresi `TestMemorySaveRedactsSecrets`, commit `436d3cc`). **1 tes baru**: `TestActiveTarget` (server CDP palsu lokal) untuk satu dari tiga fungsi tanpa cakupan (commit `689dd3c`). Validasi: `go test ./internal/musehood/` hijau (441,6 dtk, coverage 83,1%), ratchet OK, vet/gofmt bersih, `govulncheck` 0; frontend check 0 error, unit 158/0, component 66/0. Skill lain bersih atau tidak relevan (telegram-mini-app tidak dibangun; pola SSR sveltekit dan server MCP tidak cocok dengan desain). Produksi v1.12.21 tidak berubah.

## Refactor internal/musehood (4 Des 2026)

Perintah Arman 15:07 WIB: pecah file `internal/musehood` per fungsi, tanpa perubahan perilaku. Laporan lengkap di `docs/refactor-2026-12-04.md`. Tiga file di atas ratchet dipecah (store 2.316→330, tools 2.096→1.056, http 1.989→519) plus features/gateway/mcp/messages; 7 commit lokal terpisah, tiap langkah suite penuh hijau. Validasi akhir: coverage 83,1% ≥ baseline 81,8%, ratchet OK (tidak ada file >1.900 baris), vet/gofmt bersih, govulncheck 0, smoke test binary refactor di port uji. Produksi v1.12.21 tidak berubah.

## Ronde semua-tool (4 Des 2026)

Perintah Arman: "Gunakan semua tools, gabungkan semua skenario selain koding. Tambah atau update terbaru." Laporan lengkap di `docs/all-tools-scenarios-2026-12-04.md`. Semua 120 tool (119 builtin + custom `cuaca`) dipakai nyata oleh kursi sementara dalam 33 skenario gabungan (non-koding N01–N14 dulu, koding C01–C06, destruktif di instance uji terpisah R01–R04/D01/P01–P06): **116/120 terbukti OK** dari tool-log; 4 celah layanan luar dengan error persis (`generate_image` provider rs 404 endpoint gambar, `github_push` butuh token GitHub di Pengaturan, `translate_text` MyMemory 429, `youtube_transcript` caption tidak didapat dari IP VM). Model: produksi `rs/minimax-m3.1-flash` + `rs/kimi-k3.1-pro`, lalu sesudah perintah 10:48 WIB provider rs aktif dengan `rs/deepseek-v4.1-flash-1017` (utama) + minimax, fallback `agy/gemini-4-hydrogen-medium` disiapkan tidak terpakai. **2 bug diperbaiki**: parser blok tool menerima tanda kutip liar sesudah nama tool (`1df82b8`, regresi `TestParseToolBlock`) dan `lsp_rename` menunggu muatan gopls + ulang sekali pada "no views" (regresi `TestLSPRenameRetryNoViews`, terbukti live P02); probe delve asli `TestDebugLaunchRealProbe` (terjaga `DEEPCHECK=1`) membuktikan kegagalan debug di produksi adalah format argumen kursi. Validasi: `go test ./...` hijau (coverage total 83,2%, internal 83,1%), vet/gofmt bersih, `govulncheck` 0; ratchet OK sesudah helper direktif shell dipindah dari `tools.go` (2155→2096 baris) ke `tools_shell.go`. Dua kegagalan suite awal adalah lingkungan: /tmp tmpfs penuh oleh sisa profil CDP (`TestHeavyAllBuiltinTools` gagal juga di HEAD) dan flake beban `TestScheduleNoDuplicateAfterRestart` (hijau terisolasi). Commit lokal terpisah, tanpa push/rilis/deploy; produksi VM v1.12.20 tidak berubah, VPS hanya dibaca.

## Perbaikan celah + pengulangan semua-tool (4 Des 2026)

Perintah Arman: "Perbaikan dulu" (11:24 WIB) lalu "Setelah itu dan Lakukan ini lagi utk mastikan" (11:25 WIB). Laporan lengkap di `docs/fixes-2026-12-04.md` dan `docs/all-tools-rerun-2026-12-04.md`. Perbaikan (commit lokal terpisah): `translate_text` fallback ke model kursi bila MyMemory gagal/429 (`eba910c`); `youtube_transcript` fallback yt-dlp + pesan jujur tanpa-caption vs ditolak, 429 dikenali, urutan trek en,id (`73d4f64`, `6567090`, `1d8fb9e`); `generate_image` pengaturan provider/model gambar terpisah + fallback Pollinations dengan ulang 3× (`cfd66fd`, `6567090`); kompaksi jatuh ke kursi gateway bila integrator antrean (`153c416`, tes konkurensi disesuaikan `7e91568`); Escape menutup pemilih emoji (`eabc8a1`); pembersihan profil CDP basi (`7dd86ff`); `git` baca-saja jalan di sandbox/proyek tanpa repo awal (`8436f04`, temuan pengulangan); validasi provider + patch gambar dipindah ke `gateway.go` untuk ratchet (`64b16f0`). `github_push` tanpa perubahan kode: token kosong di Pengaturan VM, celah butuh Arman. Validasi: `go test ./...` hijau (coverage 83,2%), vet/gofmt bersih, `govulncheck` 0, ratchet OK; frontend check 0 error, unit hijau, component 66/66. Kegagalan suite awal adalah lingkungan (/tmp tmpfs penuh; hijau dengan TMPDIR di disk). Pengulangan 33 skenario + 3 terarah di instance uji (binary perbaikan, `rs/deepseek-v4.1-flash-1017` + `rs/minimax-m3.1-flash`): **117/120 terbukti OK** (ronde pertama 116/120); 3 celah tersisa — `github_push` (token kosong, butuh Arman), `ocr_image` + `text_to_speech` (binary tesseract/espeak-ng hilang sesudah VM berganti di tengah pekerjaan; kemarin terbukti, apt tidak bisa mengambil paket dari VM ini). VM berganti ±05:20 UTC; service produksi dipulihkan skrip restore resmi (healthz 200). Tanpa push/rilis/deploy; produksi v1.12.20 tidak berubah selain pemulihan service, VPS hanya dibaca.

## Verifikasi fitur + skenario gabungan (4 Des 2026)

Perintah Arman: "Aku ingin semua fitur bekerja dengan lancar. Dan gabungkan semua skenario terkait apapun." Laporan lengkap di `docs/feature-scenario-verification-2026-12-04.md`. Matriks fitur dari kode+docs diverifikasi per jalur (unit, E2E, live API, skenario kursi, VPS baca-saja). Suite: `go test ./...` PASS dua kali (293,9 + 304,1 dtk), coverage 83,0% (ratchet OK), vet/gofmt bersih, subset `-race` PASS, `govulncheck` 0; frontend check 0 error, unit 157/0, component 66/0; E2E semua suite PASS (live-e2e 49, inti 21, Markdown 11, Pengaturan 20, Aksi 10, Health 10, PIN Lock 11, Chains 10, Depth 23, Depth Settings 10, Mobile UI 26, Mobile Input 15, Heavy 26, Heavy Stress 16, Heavy2 Stress 18, Heavy3 6, axe 20+18+16+11, perf 34, buttons 10); visual 5 flake lama yang sama persis, baseline tidak diubah. Live API VM: 119 tool builtin, backup mengosongkan key; instance uji terpisah: PIN+TOTP+anti-replay, backup→restore mempertahankan key lama, jadwal terkirim, token eksternal 202/401. Skenario kursi gabungan S1–S16 di VM (kursi sementara `rs/minimax-m3.1-flash` + `rs/deepseek-v4.1-flash-1017`; hc 521, ht kuota habis, xi 403 saat dites): 14 lulus dengan bukti luar (file sandbox, tool-log, API Git), S15 kompaksi celah live (integrator MUSE tanpa pekerja di instance uji; tercakup unit test). **1 bug diperbaiki**: `delete_file` hanya mengenal folder kerja, sehingga folder proyek tidak bisa dihapus kursi (S9 berhenti jujur) — kini sadar-proyek seperti `write_file`, menolak folder tidak kosong dengan pesan jelas, skema native membawa `project`; tes regresi `TestDeleteFileProject` (gagal dulu, hijau sesudah), S9 diulang lulus di instance uji dengan binary perbaikan. Commit lokal `c0b12ff`, tanpa push/rilis/deploy. Binary produksi dipulihkan persis (sha256 `25b1fff1…`), healthz v1.12.20 di VM + VPS; VPS hanya dibaca, tidak diubah.

## Ronde tes backend + frontend (3 Des 2026)

Perintah Arman: "Tambah atau ubah tests backend dan frontend banyak test dilakukan. Baca sebelumnya. Kerjakan." Laporan lengkap di `docs/tests-round-2026-12-03.md`. Coverage diukur dulu (total 82,7%), tes baru hanya untuk celah nyata: **11 fungsi tes Go + 3 benchmark baru** di `tests_round_20261203_test.go` (MCP schema/instruksi/HTTP, `pdfEscape`, cross-verify, kursi subagent, ringkasan harian, npm audit palsu, redaksi cadangan, `telegramSend` polos), **6 unit frontend** (`focus.test.mjs` + regresi tabel backtick ganda), **6 component** (`CodeBlock`, `MentionDialog`, lampiran, pemilih reaksi). **1 bug diperbaiki**: `computeNextAt` menerima jam `12:30x`/`1a:2b` (Sscanf longgar, dicatat review 2 Des) — kini parse ketat 1–2 digit, tes regresi + jalur API 400. Hasil: `go test ./...` PASS (301,9 dtk), coverage total **83,0%** (ratchet OK), vet/gofmt bersih, subset `-race` area berubah PASS, fuzz 30 dtk ×2 PASS (62.536 + 60.728 eksekusi), `govulncheck` 0; frontend check 0 error, unit **157/0**, component **66/0**; E2E/a11y/perf/stress semua suite PASS (live-e2e 49, inti 21, Markdown 11, Pengaturan 20, Aksi 10, Health 10, PIN Lock 11, Mobile UI 26, Mobile Input 15, Depth 23, Depth Settings 10, Chains 10, Heavy 26, Heavy Stress 16, Heavy2 Stress 18, Heavy3 6, axe 20+18+16+11, perf 34, buttons 10). Visual: 5 kegagalan flake lama (`pengaturan-log-tool`, `heavy-rantai-light`, 3× heavy2-settings) terbukti sama di binary produksi v1.12.20 — baseline tidak diubah. `binary.test.mjs` gagal port 3001 dipakai produksi (batasan lama). Binary produksi dipulihkan persis (sha256 `25b1fff1…`), healthz v1.12.20. Commit lokal `62891dd` + `c4b05d3` + `ffba77f`, tanpa push/rilis/deploy.

## Review kode gabungan skill (1 Des 2026)

Perintah Arman: "review files musehood-go dengan gabungan skill". Laporan lengkap di `docs/review-2026-12-01.md`. Suite Go penuh hijau sebelum dan sesudah perbaikan (coverage **82,2%**, ratchet OK, `govulncheck` 0, subset `-race` area berubah bersih); frontend svelte-check 0 error, unit **107**, component **51**, E2E inti 21 + E2E Markdown 11 PASS (binary uji lokal; binary produksi dipulihkan persis, service tidak disentuh). **8 perbaikan dengan tes regresi, commit lokal terpisah, tanpa push/rilis/deploy**: (1) symlink di dalam proyek/sandbox yang menunjuk keluar kini ditolak `projectPath`/`sandboxPath` + `walkProject` melewati symlink (tes baru `projectpath_symlink_test.go`); (2) path relatif (`./git`) tidak lagi mewarisi aturan awalan shell binary sistem; (3) kedalaman rekursi parser Markdown dibatasi 32 (kutipan 20.000 tingkat tidak lagi meledakkan stack); (4) hasil pencarian server tidak lagi tertimpa respons query lama (nomor urut); (5) pesan antrean outbox tidak hilang di tengah flush + refresh gagal sesudah kirim sukses tidak lagi dilaporkan gagal; (6) state `RoomWorkPanel` ter-reset per ruang (`{#key}`); (7) `scope="col"` tabel Markdown + `aria-label` input panel kerja; (8) konstanta mati `verificationNudgePrompt` dihapus. XSS frontend terverifikasi bersih. Celah terbuka dicatat di laporan (heading Markdown semantik, TOCTOU symlink/DNS, item launch-checks menunggu Arman).

## Tindak lanjut review: heading semantik + item launch-checks (1 Des 2026)

Perintah Arman: "Boleh diperbaiki" — celah terbuka dari review di atas ditutup, commit lokal terpisah per item, **tanpa push/rilis/deploy** (binary produksi v1.12.7 dipulihkan persis sesudah E2E, service tidak diganti). (1) **Heading Markdown semantik**: `MarkdownText.svelte` kini merender `<h1>`–`<h6>` asli dengan class yang sama; reset global `style.css` dilengkapi h4–h6 agar tampilan tidak bergeser. Tes komponen diperbarui + tes level 1–6. (2) **`GET /healthz` publik** (`healthz.go`): hanya `{status, version}`, tanpa PIN, host tetap divalidasi, 405 untuk non-GET/HEAD — `healthz_test.go`. (3) **Batas belanja harian per provider** (`spendlimit.go`): `dailyLimitUsd` per provider, biaya hari ini dari token tercatat × harga provider (`ProviderDailyUsage`), penolakan 429 di jalur chat/streaming/tool native — `spendlimit_test.go` (4 tes). Jujur: panggilan streaming tidak mencatat token, jadi biayanya tidak ikut terhitung. (4) **TOTP faktor kedua** (`totp.go`, RFC 6238 stdlib HMAC-SHA1, jendela ±1 langkah): secret hanya tampil sekali saat setup, login PIN+kode, secret tidak keluar lewat state/backup — `totp_test.go` (vektor RFC + alur login penuh). Tanpa QR (entri manual). (5) **Backup otomatis harian** (`autobackup.go`): isi sama dengan `GET /api/backup` ke `backups/`, 7 berkas terakhir, mode 0600, saklar `autoBackupEnabled` bawaan aktif — `autobackup_test.go` (3 tes). Validasi akhir: suite Go penuh hijau (581 fungsi tes `internal/musehood` + 5 `main`), coverage **82,2%** (baseline ratchet 81,8% OK), `go vet`/`gofmt` bersih, `govulncheck` 0; frontend svelte-check 0 error, unit **107**, component **52**; E2E Markdown 11, Pengaturan 20, Depth Settings 10, Health 10, inti 21 PASS. Baseline visual `kursi-sehat` dibuat ulang: tinggi screenshot bergeser 120→122 piksel karena metrik font lingkungan — terbukti bukan regresi (binary produksi v1.12.7 tanpa perubahan gagal dengan cara yang sama), isi visual identik. Celah jujur yang tersisa: biaya streaming tidak terhitung di batas belanja; cek kesehatan (`GET /models`) dan generasi gambar tidak diblokir batas; TOTP tanpa QR; TOCTOU symlink/DNS dari review belum dikerjakan.

## Ronde testing menyeluruh: E2E penuh + fuzz + load + a11y (1 Des 2026)

Perintah Arman: "Boleh dicoba semua, asalkan jangan merusak fitur dan jangan merusak tampilan sebelumnya yang sudah dikerjakan." Laporan lengkap di `docs/testing-round-2026-12-01.md`. Kerangka STLC 7 fase; skill backend golang-testing/testify/benchmark/concurrency/safety/security/lint/troubleshooting + frontend svelte-core-bestpractices/ui-ux-tester/ui-ux-pro-max/svelte-reference. **Tidak ada fitur/tampilan yang diubah**; satu-satunya perubahan kode produk adalah `tabindex="0"` pada `.question-text` (commit `f32889c` + `0b70adb`) agar area gulir bisa difokus keyboard (axe `scrollable-region-focusable`, serius, terang+gelap) — heavy2-a11y kini 11 PASS. Backend: suite penuh hijau (581 + 5), coverage **82,2%** (ratchet OK), vet/gofmt bersih, govulncheck 0, subset `-race` bersih, staticcheck hanya ST1005/ST1013 lama, benchmark 23 sejalan catatan sebelumnya; **fuzz** `FuzzParseToolBlock` 45 dtk/113 rb eksekusi + `FuzzRepairLooseJSON` 45 dtk/154 rb eksekusi PASS tanpa crash. Frontend: svelte-check 0 error, unit **107**, component **52**. E2E semua suite dijalankan (inti 21, Markdown 11, Pengaturan 20, Health 10, Depth Settings 10, Aksi 10, PIN Lock 11, Mobile UI 26, Mobile Input 15, Depth 23, live-e2e 49, Heavy 26, Heavy Stress 16, Heavy2 Stress 18, Heavy3 6, Perf 34, Buttons 10 — semua PASS). Kegagalan baseline visual dibuktikan bukan regresi dengan binary produksi v1.12.7: `visual-heavy` 8 baseline gagal dengan rasio identik di binary produksi (drift metrik font lingkungan) → baseline diperbarui (commit `4290187`); `heavy2-visual` 4 baseline pengaturan geser teks 1px dari reset h4–h6 commit `69d3b5f` (isi identik) → baseline diperbarui (commit `58b19d0`); `pengaturan-log-tool` + `pengaturan-rantai` tetap flake isi dinamis/drift (binary produksi juga gagal, baseline tidak diubah). **Load test** (script `/tmp`, binary uji + mock gateway, 50 konkuren): `GET /` 1.000 req 0 error p95 58,8 ms (1.582 rps), `GET /api/state` p95 65,4 ms (1.277 rps), `GET /healthz` p95 7,8 ms (7.143 rps), `POST /api/message` 200 req 0 error p95 195 ms; state tetap 200 sesudah beban. A11y axe: 19 + 18 + 16 + 11 PASS. `binary.test.mjs` 1 gagal port 3001 dipakai produksi (batasan lama). Binary produksi v1.12.7 dipulihkan persis (sha256 `1aff0918…`), service 200 di akhir; service sempat mati di awal ronde (unit hilang sesudah VM berganti) dan dipulihkan via `restore-units.sh`. Tanpa push/rilis/deploy.

## Hover mobile + palet teal + Plus Jakarta Sans (30 Nov 2026)

Empat opsi laporan skill copybook disetujui Arman ("Iya"). (1) **Hover**: 25 aturan `:hover` di `frontend/static/style.css` yang belum terbungkus kini di dalam `@media(hover:hover) and (pointer:fine)` agar tidak lengket sesudah tap di HP; perilaku desktop tidak berubah. (2) **Bersih-bersih**: 16 binary cadangan lama (377.540.686 byte) dipindah ke trash Muse (entri `old-binary-backups-20261130/`, bisa dipulihkan sampai 30 Des 2026); 3 cadangan terbaru disimpan. (3) **Kursi ke ht — dicoba lalu dikembalikan**: Argon + Fable dipindah ke `ht/grok-4.6` (fetch + tes model lolos 5,1 dtk), tetapi skenario koding prima tidak tuntas satu balasan (Argon: file benar tertulis lalu gateway timeout `context deadline exceeded` ±12 menit; Fable: menggantung >5 menit tanpa file) → dikembalikan ke hc dan tes ulang OK. (4) **Palet teal + Plus Jakarta Sans**: variabel warna terang/gelap diganti keluarga teal (semua pasangan teks ≥4,5:1 terverifikasi hitung), font Plus Jakarta Sans variabel 400–800 (latin + latin-ext) di-self-host di `frontend/static/fonts/`; `theme-color` = `#0f766e`. Tes: svelte-check 0 error (1 peringatan lama), unit 83, component 48, e2e 21, mobile-ui 11, mobile-input 15, a11y 19 (kontras gelap 6,72–13,5), perf 34; baseline visual 12 + visual-heavy 8 + heavy2-visual 8 diperbarui (2 baseline dialog sesekali beda 0,1% karena timing font-swap — lulus pada jalan ulang). Dideploy ke VM (rollback `musehood-go.bak-20261130-copybook-pre`), lokal + tunnel 200, font terlayani 200. **Tanpa rilis baru, VPS tidak disentuh.**

## run_tests: deteksi tes Node + jalur cadangan berjenjang (30 Nov 2026)

Keluhan Arman (ruang Coding VPS just-wrapper.my.id): proyek `package.json` + `server.js` + `test/server.test.mjs` gagal di `run_tests` dengan "tidak ada tes terdeteksi". Diagnosis terverifikasi: (1) deteksi lama hanya mengenali `go.mod`, `package.json` ber-script `test`, dan file tes Python — file `*.test.mjs` tidak masuk pola; (2) `package.json` proyek itu tidak punya script `test`; (3) Node VPS **v12.22.9** (bawaan Ubuntu 22.04) memang tidak mendukung `node --test` (butuh ≥18) — baris "Node lama tidak mendukung --test" di keluhan adalah komentar kursi, bukan pesan kode. Perbaikan di `toolRunTests` (`tools_code_exec.go`): deteksi file tes Node (`*.test.mjs|js|cjs` di mana pun + `.mjs|js|cjs` di folder `test/`/`tests/`/`__tests__/`) dijalankan dengan `node --test --test-reporter=tap` (ringkasan TAP diurai), dan seluruh tool kini **berjenjang**: cara utama yang tidak bisa dipakai otomatis diganti cara lain dan cara yang dipakai dilaporkan — script `test` ada tapi `npm` hilang → lanjut ke deteksi file; Node <18 → runner terpasang di `node_modules/.bin` (vitest/jest/mocha/ava) bila ada, selain itu file tes dijalankan langsung dengan `node <file>`; `pytest` tidak terpasang → file tes dijalankan langsung dengan `python3 <file>`. Error hanya bila tidak ada jalur sama sekali, dan pesannya kini menyebut semua pola yang dicari. **10 fungsi tes baru** di `run_tests_node_test.go` (deteksi lulus/gagal nyata, error akurat, Node lama simulasi → jalur langsung lulus/gagal, Node lama + runner palsu, npm hilang → node --test, `findNodeRunner`, `nodeMajorVersion`, `isNodeTestFile`); suite Go penuh hijau (544 + 5, 272 dtk), `go vet`/`gofmt` bersih. Skenario produksi VM (kursi Deepseek, proyek persis kasus keluhan): `test/server.test.mjs` **lulus via node --test**; satu file template `index.test.js` (CommonJS di proyek ESM) gagal sah dan dilaporkan "1 lulus, 1 gagal". Dideploy ke VM (cadangan `musehood-go.bak-20261130-runtestsfix-pre`), lokal + tunnel 200, proyek uji dibersihkan. **Tanpa rilis baru, VPS tidak disentuh** — di VPS perbaikan ini baru berlaku sesudah update VPS; Node v12 di sana tetap tidak bisa menjalankan tes `node:test`, tetapi kini `run_tests` akan mencoba jalur cadangan dan melaporkan versi Node + cara yang dipakai secara akurat.

## UI mobile disamakan dengan desktop (30 Nov 2026)

Keluhan Arman (screenshot just-wrapper.my.id): di mobile baris tombol aksi komposer hanya menampilkan 3 tombol dan kartu persetujuan kode berbahaya terpotong (kode + tombol Tolak/Setujui tidak terlihat). Akar: (1) `.action-chips` satu baris `overflow-x:auto` dengan scrollbar disembunyikan — tombol lain ada tapi tidak terlihat bisa digeser; (2) `.approval-banner` anak flex `.app` tanpa batas tinggi — di viewport pendek isinya terpotong `overflow:hidden`. Perbaikan murni CSS (`frontend/static/style.css`): banner kini flex kolom `max-height:45dvh` (50dvh di ≤699px) dengan area kode menyusut + scroll internal dan tombol selalu terlihat; di ≤699px tombol aksi `flex-wrap:wrap` sehingga kesembilan tombol terlihat tanpa geser horizontal. Desktop tidak berubah (terverifikasi satu baris di 1280). Tes baru `tests/frontend-e2e-mobile-ui.mjs` (**11 PASS**): 9 tombol utuh di lebar 390, tanpa scroll horizontal, kode + kedua tombol persetujuan di dalam viewport 844, Tolak berfungsi, desktop satu baris. Baseline visual `utama-mobile` diperbarui (wrap tombol); 11 baseline lain tidak berubah. Suite terkait hijau: svelte-check 0 error, unit 83, component 48, e2e 21, e2e-health 10, visual 12, a11y-heavy 16, perf 34. Dideploy ke VM (cadangan binary sebelumnya `musehood-go.bak-20261130-pre1126`), lokal + tunnel 200, screenshot mobile produksi terverifikasi. **Tanpa rilis baru, VPS tidak disentuh** — perbaikan ini belum ada di VPS.

## Perilaku input pesan mobile (30 Nov 2026)

Keluhan Arman: di HP tap ke input membuat tampilan melompat ke atas, tap di luar input menutup input, dan sesudah mengirim pesan input tertutup. Akar: (1) browser mobile yang mengabaikan `interactive-widget=resizes-content` menggeser halaman untuk menampilkan textarea yang fokus (viewport visual menyusut karena keyboard, layout tetap 100dvh); (2) ketukan pada area non-interaktif mem-blur textarea = keyboard virtual tertutup; (3) ketukan tombol kirim memindahkan fokus ke tombol sebelum submit, dan `focus()` programatik sesudah `await` pengiriman berada di luar gestur pengguna sehingga keyboard nyata tidak terbuka lagi; ditambah komposer setinggi 208 px (tombol aksi wrap 3 baris) menghimpit daftar pesan sampai 42 px saat keyboard terbuka. Perbaikan: tinggi `.app` disinkronkan ke `visualViewport` lewat variabel CSS `--app-height` (+ scroll jendela dipaksa 0, daftar pesan yang di bawah tetap menempel di bawah) di `+page.svelte`; helper `keepMessageFocus` (`lib/focus.ts`) membatalkan perubahan fokus pada `pointerdown` di area non-interaktif daftar pesan + komposer (elemen interaktif tidak disentuh, scroll sentuh tidak terhalang); tombol kirim + petunjuk slash memakai `pointerdown` preventDefault agar textarea tidak pernah kehilangan fokus saat diketuk; saat keyboard terbuka (kelas `kb-open` dari visualViewport, bukan dari fokus — berbasis fokus terbukti menggeser layout di tengah ketukan dan membuat klik tombol persetujuan meleset) tombol aksi diringkas satu baris bisa digeser dan petunjuk disembunyikan di ≤699px. Tes baru `tests/frontend-e2e-mobile-input.mjs` (**15 PASS**): tap input fokus tanpa lompat, viewport menyusut (simulasi keyboard 844→500) diikuti `--app-height` + komposer utuh + pesan menempel bawah + area pesan >80 px, tap area pesan tanpa blur, tap tombol kirim terkirim tanpa blur dan input tetap fokus, viewport pulih. Suite terkait hijau: svelte-check 0 error, unit 83, component 48 (allowlist modul `compile.mjs` ditambah `focus`), e2e 21, e2e-health 10, e2e-mobile-ui 11, visual 12, perf 34, a11y-heavy 16. **Tanpa rilis baru, VPS tidak disentuh** — perbaikan ini belum ada di VPS.

## Layout mobile ringkas (30 Nov 2026, 20:16)

Keluhan Arman (screenshot + 🤦‍♂️): wrap tombol aksi dari perbaikan sebelumnya membuat 3 baris tombol besar + "Lampirkan File" selebar layar + kotak pesan tinggi; daftar pesan nyaris tidak terlihat. Perbaikan di ≤699px (`frontend/static/style.css` + batas tumbuh `Composer.svelte`): tombol aksi satu baris yang bisa digeser horizontal dengan fade di tepi kanan sebagai petunjuk (target sentuh ≥44px tetap, jarak 8px — sesuai data ui-ux-pro-max), textarea `min-height:40px` tumbuh maks 96px (desktop tetap 130px), petunjuk keyboard disembunyikan, padding komposer diperketat. Mode `kb-open` dan perbaikan persetujuan/fokus/hover tidak berubah. Tes `frontend-e2e-mobile-ui.mjs` diperbarui (**26 PASS**): satu baris, bisa digeser, kesembilan chip terjangkau, target ≥44px, daftar pesan lebih tinggi dari area komposer, textarea ≤48px awal dan ≤96px tumbuh, kartu persetujuan utuh, desktop satu baris; `frontend-e2e-mobile-input.mjs` 15 PASS; svelte-check 0 error, unit 83, component 48, e2e 21. Baseline visual `utama-mobile` diperbarui sesudah verifikasi visual (baseline dialog pengaturan sesekali beda ±0,2% karena angka durasi log tool berubah tiap jalan — flake lama). Produksi VM terverifikasi 390×844: baris chip 44px bisa digeser, daftar pesan 422px vs area komposer 115px, textarea 40px; lokal + tunnel 200 (cadangan `musehood-go.bak-20261130-mobilecompact-pre`). **Tanpa rilis baru, VPS tidak disentuh.**

## Tool-calling native streaming, kelanjutan loop, dan cek mendalam (30 Nov 2026)

Tiga ronde sesudah rilis v1.12.4 (dirilis di v1.12.5):

- **Tool-calling native streaming** (`tools_native_stream_test.go`): gerbang `!stream` dihapus — jalur native kini jalan termasuk streaming (delta `tool_calls` diakumulasi per index; provider yang membalas JSON polos walau diminta streaming tetap diurai). Argumen `arguments` berbentuk objek JSON diterima, `tool_call.id` kosong dibuatkan id lokal, dan provider yang menolak `tools[]` di putaran 0 jatuh ke protokol teks. Uji model nyata: kursi Plamo (rs) native SSE 5 tool/0 error; kursi jembatan CLI (cmc) tuntas lewat teks di loop native.
- **Kelanjutan loop agen** (`loop_continuation_test.go`): `finish_reason` kini dibaca — balasan terpotong (`length`) dilanjutkan otomatis (maks 2; tool call yang ikut terpotong tidak dijalankan), balasan kosong dicoba sekali lagi, model yang berhenti sambil mengumumkan langkah berikutnya diberi dorongan kelanjutan terbatas (maks 2), dan saat batas `maxToolRounds` tercapai server menjalankan satu putaran ringkasan akhir tanpa tool (pola MAX_STEPS_PROMPT OpenCode; catatan jujur bila gagal). Skenario produksi kursi Plamo (koding multi-step, campuran ≥3 tool, CSV, faktorial, memori) semua tuntas satu balasan.
- **Cek mendalam semua fitur** (`deepcheck_real_test.go`, `deepcheck_browser_debug_test.go`, `deepcheck_regression_test.go`): 115 tool dieksekusi nyata tanpa mock — **101 OK**, 14 error adalah penolakan input yang memang benar (file/id tidak ada, 429, feed 404, dsb.). **Dua bug diperbaiki**: (1) tool browser tidak bisa memuat halaman di belakang proxy egress berkredensial — kini ada proxy penerus lokal bawaan aplikasi (CONNECT + HTTP polos + `Proxy-Authorization`, jalur CDP screenshot/DOM, `Fetch.authRequired` cadangan); (2) hasil `test-models` menyamarkan error gateway asli — kini error asli ditampilkan (dipotong 300 karakter). Provider **hc** dites segar: 21 model, **9 lolos chat** (`auto`, `DeepSeek-V4.1-Flash`, `Qwen3.8-Flash-Next`, `sensenova-6.8-flash-lite`, `spark-x2.5`, `step-5-preview`, `stepaudio-2.5-chat`, `hy4`, `kimi-k3`); skenario kursi `hc/DeepSeek-V4.1-Flash` tuntas satu balasan. Kursi cmc (Deepseek/GLM/Opus/Argon/Fable) tidak bisa diuji ulang ronde ini — akun Command Code kehabisan kredit (batas eksternal, bukan bug kode); agentrouter upstream content-blocked; xingchi 403 klien non-koding.

Suite Go penuh hijau (**534 fungsi tes** `internal/musehood` + 5 `main`, 23 benchmark, 2 fuzz), `govulncheck` **0 kerentanan**, `gofmt`/`go vet` bersih. Baseline coverage **81,8%** (diukur pada ronde tests9; fungsi 0% tersisa: `defaultRestartProcess` dan jalur CDP nyata `activeTarget`).

## Pendalaman tes 8 kategori backend + 6 kategori frontend (30 Nov 2026)

Perintah Arman 30 Nov 02:20: tambah/update tests backend (performance/load/stress, security, database, contract, E2E service, unit, API endpoint, integration) lalu frontend (a11y, E2E, unit, visual regression, component & integration, cross-browser & performance), sesudah audit frontend 6 skill. Baseline diukur dulu: suite Go hijau dengan coverage **81,8%** dan hanya 8 fungsi 0% coverage — tambahan difokuskan ke celah nyata itu + fitur sesudah ronde tests8 (sandbox fallback, tool koding, kunci PIN, titik kesehatan), bukan duplikasi. **12 fungsi tes Go baru + 3 benchmark baru + 2 fuzz baru** (489 → **500 fungsi tes** `internal/musehood` + 5 `main`, 20 → **23 benchmark**), **2 unit frontend baru** (81 → **83**), **1 component baru** (47 → **48**), skrip baru `tests/frontend-e2e-health.mjs` (**10 PASS**) + baseline visual baru `kursi-sehat`. Suite Go penuh hijau (217 dtk), subset `-race` tes baru bersih, `govulncheck` **0 kerentanan**, `go vet` + `gofmt` bersih, `svelte-check` 0 error, unit 83, component 48, e2e 21, pin-lock 11, visual 12, a11y 19, perf 34, e2e-settings 20, e2e-health 10 — semua hijau. Tidak ada bug produk ditemukan ronde ini (satu kegagalan awal adalah kesalahan tes sendiri: provider stub tanpa API key ditolak `models()` — diperbaiki di tes). Kode produk tidak berubah; binary dibangun ulang v1.12.3 dan dideploy (cadangan `musehood-go.bak-20261130-tests9-pre`), lokal + tunnel 200.

## Heavy test putaran 5 + rilis v1.12.4 (30 Nov 2026)

Perintah Arman 30 Nov 02:37: heavy test backend lalu frontend, commit terpisah, push, rilis GitHub, update VPS. Backend: suite Go penuh hijau (211 dtk, 500 fungsi tes + 5 `main`), subset `-race` (Health/PIN/Lock/Sandbox/Queue/Circuit) bersih, `govulncheck` 0, `gofmt`/`go vet` bersih, `gopls check` hanya hint gaya (b.Loop, WriteString concat — dicatat, bukan bug), benchmark 2000x tanpa regresi (ParseToolBlock 1,9 µs, DangerousCode 46,4 µs, HTMLToText 135 µs, VerifyPIN 0,44 µs, SessionToken 3,4 µs). Frontend: svelte-check 0 error, unit 83, component 48, E2E 21+20+10+23+10+11+10+49(live)+26+10+6, a11y 19+18+16+11, visual 12+8+8, perf 34, stress 16+18, buttons 10 — semua PASS. Skenario kursi nyata produksi: Deepseek `run_code` → 42, completed. **Satu temuan diperbaiki**: cek anggaran muatan awal di `frontend-perf.mjs`, `frontend-e2e-chains.mjs`, dan `frontend-heavy3.mjs` tidak deterministik — prefetch idle halaman (requestIdleCallback timeout 5 dtk di `+page.svelte`) kadang menyala di tengah jendela ukur di VM lambat sehingga chunk malas ikut terhitung (356 KB vs 248 KB stabil); tes kini menunda callback idle selama pengukuran agar sesuai intent anggaran (muatan boot saja). `tests/binary.test.mjs` kasus port-default 3001 tidak dijalankan di VM produksi (port dipakai service live; perilaku binary yang sama tercakup live-e2e 49 PASS di port uji).

### Peta kategori → file tes

**Backend** (`internal/musehood/`):

| Kategori | File utama | Tambahan 30 Nov |
|---|---|---|
| Performance/load/stress | `load_test.go`, `depth_perf_test.go`, `heavy_concurrency_test.go`, `bench_test.go`, `tests8_unit_perf_test.go` | `tests9_perf_test.go`: BenchmarkRepairLooseJSON **6,6 µs/op**, BenchmarkNormalizeToolCall **24,8 µs/op**, BenchmarkStateLockedWithHealth **12,8 µs/op**, TestLoadStateWithPIN (100 GET konkuren ber-PIN) |
| Security | `security_test.go`, `depth_security_test.go`, `heavy_security_test.go`, `heavy2_security_test.go`, `tests8_security_db_test.go` | TestAPILockGetDoesNotLock (GET tidak menggugurkan sesi), 2 fuzz robustness parser di `tests9_unit_test.go` |
| Database | `store_db_test.go`, `depth_store_test.go`, `tests8_security_db_test.go` | TestEphemeralStateNotPersisted (health + id sesi halaman tidak bocor ke `data.json` mentah sesudah save) |
| Contract | `api_contract_test.go`, `depth_contract_test.go`, `tests8_contract_api_test.go` | TestContractToolsSandboxField (`sandbox {available, mode, reason}` konsisten), TestContractSeatHealthJSONShape (bentuk JSON `seat.health` di `/api/state`) |
| E2E service | `e2e_test.go`, `depth_e2e_test.go`, `tests8_e2e_integration_test.go`, `agent_scenarios_test.go`, `tests/live-e2e.mjs` | TestE2EPINLockHealthFlow (PIN → login → cek kesehatan → health di state → kunci → 401 → login lagi) |
| Unit | `unit_gaps_test.go`, `depth_unit_test.go`, `tests8_unit_perf_test.go` | `tests9_unit_test.go`: TestParseOllamaText, TestNpmScript, TestStopSessionsUnknownKey, TestRunNpmAuditNoLockfile (4 fungsi 0% coverage), FuzzParseToolBlock + FuzzRepairLooseJSON (seed corpus jalan di suite biasa; fuzz 15 dtk: 39 rb + 36 rb eksekusi tanpa panic/pelanggaran invariant) |
| API endpoint | `http_test.go`, `depth_api_test.go`, `tests8_contract_api_test.go` | TestAPITemplateUpdate (endpoint update template, sebelumnya 0% — UI hanya buat/hapus), TestAPILockGetDoesNotLock |
| Integration | `integration_flow_test.go`, `http_integration_test.go`, `depth_integration_test.go` | TestHealthLoopAutoCheck (healthLoop memeriksa provider stub otomatis sesudah start tanpa pemanggilan manual) |

Fungsi 0% coverage yang tersisa sesudah ronde ini: `defaultRestartProcess` (mengganti proses server — tidak aman diuji di suite) dan `activeTarget` jalur CDP nyata (butuh Chromium hidup; jalur plumbing CDP sudah teruji di `tools_deep_test.go`).

**Frontend**:

| Kategori | File utama | Tambahan 30 Nov |
|---|---|---|
| Accessibility (a11y) | `tests/frontend-a11y.mjs`, `frontend-a11y-depth.mjs`, `frontend-a11y-heavy.mjs`, `frontend-heavy2-a11y.mjs` | nama aksesibel tombol kursi memuat status kesehatan (component + E2E health), titik dekoratif `aria-hidden` |
| End-to-End (E2E) | `tests/frontend-e2e*.mjs`, `frontend-pin-lock.mjs`, `frontend-heavy3.mjs` | `tests/frontend-e2e-health.mjs` (10 PASS): cek kesehatan → titik hijau, gateway mati → titik merah, teks Hadir |
| Unit | `frontend/tests/unit/` (8 file) | `format.test.mjs` +2: seatHealthState + seatHealthTitle (semua cabang judul status) |
| Visual regression | `tests/frontend-visual.mjs`, `frontend-visual-heavy.mjs`, `frontend-heavy2-visual.mjs` | baseline baru `kursi-sehat` (bilah kursi titik hijau, stabil 2× jalan) di skrip e2e-health |
| Component & integration | `frontend/tests/component/` (5 file) | `seat-health-components.test.mjs` +1: aria-label SeatStrip menyertakan status (regresi perbaikan audit putaran 4) |
| Cross-browser & performance | `tests/frontend-perf.mjs`, `frontend-buttons-perf.mjs` | viewport mobile 390×844 di e2e-health (bilah kursi tetap terlihat) + waktu cek→hijau terukur 328 ms; cross-browser tetap Chromium saja (unduhan Firefox/WebKit terblokir 403 di VM — batas jujur yang sama) |

## Mode cadangan sandbox bubblewrap (29 Nov 2026, dirilis di v1.12.3)

Perintah Arman 29 Nov 23:09: di VPS LXC miliknya `run_code` gagal `creating new namespace failed: Permission denied` (user namespace dimatikan host). Ditambahkan deteksi otomatis ketersediaan bubblewrap (probe `bwrap --unshare-user --ro-bind / / true`, timeout 5 dtk, di-cache per App; env `MUSEHOOD_NO_BWRAP=1` memaksa mode cadangan; status di `GET /api/tools` → `sandbox`). Bila bwrap tidak tersedia, `run_code`/`run_shell`/`eval`/`execute` dan tool proyek berjalan langsung tanpa bwrap (direktori kerja, env minimal, timeout sama; cgroup `systemd-run --scope` tetap bila ada) dan hasil tool diberi catatan. Dalam mode cadangan, `run_code`/`eval`/`execute`/`run_server` **selalu memerlukan persetujuan pemilik** untuk semua eksekusi; tool proyek ber-argv tetap dan `allowlist_shell` tanpa persetujuan tambahan. **9 fungsi tes Go baru** di `sandbox_fallback_test.go` (464 → **473 fungsi tes** `internal/musehood`, total **478** dengan `main`): deteksi mock + env override + cache, `run_code` cadangan wajib persetujuan (tanpa persetujuan tidak jalan; disetujui jalan + catatan), jalur bwrap normal tidak berubah, `execInProject` cadangan (jalan + timeout 1 dtk dihormati), RPC `execute`, `eval`, `run_server` (persetujuan → jalan → stop). Suite Go penuh hijau (212 dtk), `gofmt` bersih. Simulasi bwrap gagal: instans uji `MUSEHOOD_NO_BWRAP=1` di port 3099 melaporkan `mode: fallback` di `/api/tools` + log peringatan; produksi (bwrap jalan di VM ini) tetap `available: true`, skenario kursi `run_code` terverifikasi.

## Audit 21 skill golang (30 Nov 2026)

Perintah Arman 30 Nov 01:49: jalankan satu-persatu 21 skill `golang-*` (cli, code-style, concurrency, context, database, design-patterns, documentation, error-handling, gopls, how-to, lint, modernize, naming, performance, project-layout, refactoring, safety, security, structs-interfaces, testing, benchmark) atas keadaan kode sesudah tool koding + kunci PIN + titik hijau kursi. Suite Go penuh hijau (**215 dtk**, **489 fungsi tes** `internal/musehood` + 5 `main`, 20 benchmark), `go vet` bersih, `gofmt` bersih, `govulncheck` **0 kerentanan**, subset `-race` area berubah bersih, `staticcheck` hanya ST1005/ST1013 yang sudah dikenal, `gopls check` bersih pada file yang diubah.

Temuan + perbaikan:

- **safety (repairLooseJSON)**: regex perbaikan JSON longgar (koma gantung, kunci tanpa kutip, literal Python) diterapkan ke seluruh string termasuk isi literal string — kata `True` atau pola `,}` di dalam isi `write_file`/`run_code` bisa ikut berubah. Kini perbaikan hanya di luar literal string (pemindai sadar-string). +1 tes `TestRepairLooseJSONPreservesStringContents`.
- **safety (systemd-run)**: pengulangan perintah tanpa systemd-run dipicu `strings.Contains(out, "Failed to")` — program yang mencetak frasa itu lalu gagal bisa berjalan dua kali. Kini helper `systemdRunUnavailable` hanya mengenali pesan kegagalan khas systemd-run (connect to bus, start transient scope, dst.) di awal keluaran; dipakai di 5 titik (run_code, execute RPC, execInProject, jalur cadangan). +1 tes `TestSystemdRunUnavailable`.
- **structs-interfaces (edit_many)**: skema JSON mengiklankan `replaceAll` per edit tetapi konverter membuangnya dan parser blok lama tidak mendukungnya. Kini parser menerima penanda `<<<REPLACE_ALL>>>` per pasangan dan konverter JSON meneruskannya. +1 tes `TestEditManyReplaceAll` (ambigu tanpa replaceAll gagal; dengan replaceAll ketiga kemunculan terganti).
- **error-handling (gopls)**: `bufio.Scanner` stderr pada `serveRPCPipes` tanpa cek `scanner.Err()` — kini error scanner dicatat sebagai catatan "[stderr terpotong: …]". Konkatenasi string di `WriteString` (convertEditMany) dipecah sesuai saran gopls.
- **performance**: `strings.NewReplacer` di `normalizeEditLine` dibangun ulang per baris → kini var paket `editLineReplacer`. `limit:` pada `list_tree` tanpa batas atas → dibatasi `min(n, 2000)`.
- **documentation**: komentar `http.go` menyebut pemeriksaan kesehatan pertama "menunggu satu interval", padahal `healthLoop` memeriksa pertama kali sesudah 3 detik → komentar diperbaiki.

Dicatat tanpa perubahan perilaku: `clientIP` mempercayai `X-Forwarded-For` (fitur lama, di belakang tunnel), cookie sesi tanpa flag `Secure` (tunnel HTTP), hash PIN SHA-256 satu putaran (sudah rate-limited), `bwrapProbeFunc` var paket yang diubah tes (suite tidak memakai `t.Parallel`), layout `main.go` di root + `internal/` (standar untuk satu binary; memindah ke `cmd/` hanya churn). Catatan proses: SKILL.md `golang-refactoring` ditandai pemberitahuan keamanan saat dibaca — instruksi di dalam file itu tidak diikuti; refactor di atas (helper, struct `editPair`) atas penilaian sendiri.

## Audit putaran 3: 18 skill Go + 2 skill Svelte (29 Nov 2026, dirilis di v1.12.2)

Perintah Arman 29 Nov 21:10: terapkan lagi 18 skill `golang-*` lalu 2 skill Svelte, fokus pada kode yang berubah sejak putaran 2 (wildcard TRUSTED_HOSTS, loop `maxToolRounds`, fallback Bing `web_search`, parser blok tool longgar, input Pengaturan `maxToolRounds`). Suite Go penuh hijau (**209 dtk**, **464 fungsi tes** `internal/musehood` + 5 `main`, 20 benchmark), `go vet` bersih, `govulncheck` **0 kerentanan**, subset `-race` area berubah bersih, `staticcheck` hanya menyisakan ST1005 (string error Bahasa Indonesia untuk pengguna — disengaja) dan ST1013 (literal 401 di tes), `svelte-check` 0 error (1 peringatan lama), unit **80**, component **45**.

Temuan + perbaikan (Go):

- **code-style**: `http.go` tidak lolos `gofmt` sejak commit wildcard TRUSTED_HOSTS → diformat.
- **security/correctness**: FQDN dengan titik di akhir (`contoh.com.`, termasuk bentuk `contoh.com.:3001`) ditolak `hostName`/`hostTrusted` padahal nama yang sama → satu titik akhir kini dibuang sesudah hostname diekstrak (berlaku untuk entri TRUSTED_HOSTS maupun header Host). +4 kasus di `TestTrustedHostPatterns`; terverifikasi live di produksi (host tunnel + titik akhir → 200, sebelumnya 403).
- **safety**: `parseBingResults` — parameter `u=a1` tanpa muatan ter-decode menjadi string kosong dan menghapus href asli → href hanya diganti bila hasil decode tidak kosong. +1 kasus di `TestParseBingResults`.
- **lint**: SA4010 di `tests8_unit_perf_test.go` — slice `cancels` hasil `append` tidak pernah dibaca (tiap cancel sudah di-`defer`) → dihapus.
- **documentation**: komentar dokumentasi `chatWithTools` menempel pada `truncateRunes` → dipindah ke `chatWithTools`; `truncateRunes` diberi komentarnya sendiri.
- **error-handling**: error putaran lanjutan di `chatWithTools` ditelan diam-diam → kini dicatat `log.Printf` (perilaku degradasi anggun tidak berubah: teks terakhir yang berhasil tetap dipakai).
- **refactoring/performance**: jalur native memanggil `parseToolBlock` dua kali pada cabang yang sama → kini sekali. Benchmark `BenchmarkParseToolBlock` **1,75 µs/op** (setara pengukuran ronde 3 ±2,0 µs/op; pola longgar baru tidak menimbulkan regresi).
- **Dinilai bersih/tidak diubah**: concurrency (pola host tak berubah sesudah konstruktor; `cfg` salinan nilai), context (ctx diteruskan ke `toolGet`/gateway), database (`maxToolRounds` `omitempty` — data lama termuat sebagai bawaan 12), cli (bantuan flag `-trusted-hosts` sudah diperbarui), naming, design-patterns (rantai fallback DDG→Bing berbatas waktu/hasil), modernize (`go 1.27`; pola baru sudah idiomatis). Pemotongan hasil tool tetap per-tool — pemotongan terpusat di `runTool` dinilai tidak aman karena Code Mode (`tools_execute.go`) membutuhkan hasil utuh.

Temuan Svelte (hanya `Settings.svelte` + `SettingsDiscussion.svelte` yang berubah sejak putaran 2):

- Autofixer `@sveltejs/mcp`: `SettingsDiscussion.svelte` bersih tanpa issue/saran; `Settings.svelte` tanpa issue, hanya 3 saran lama `bind:this` → attachment (referensi instance komponen + elemen dialog/form — dinilai disengaja sejak putaran 2, tidak diubah).
- Input `maxToolRounds` memakai pola yang sama dengan field lain (`$bindable`, `bind:value`); nilai di luar 1–25 tertahan `reportValidity()` + validasi API 400 yang tampil via notify. Input dikosongkan → `null` → backend mempertahankan nilai lama (dinilai aman, tidak diubah).

Deploy: binary dibangun ulang (cadangan `musehood-go.bak-20261129-audit3`), lokal + tunnel 200, `/api/tools` = 115, skenario kursi singkat di ruang uji (Plamo menjawab "42" untuk 17+25, ruang uji dihapus sesudahnya). Belum dirilis sebagai versi baru.

## Tes berat ronde 4 — regresi pasca-v1.12.1 + loop agen (29 Nov 2026, dirilis di v1.12.2)

Perintah Arman 29 Nov 21:24: heavy test lagi sesudah membaca memory. Fokus: regresi dari semua perubahan sejak ronde 3 (TRUSTED_HOSTS wildcard + titik akhir, `maxToolRounds`, jembatan cmc non-agen, fallback Bing, parser blok tool longgar, README/docs baru, template `trusted-hosts.env` di install.sh). **1 fungsi tes Go baru** (`TestChatWithToolsRoundLimitAliasSeat`, total **464 fungsi tes** `internal/musehood` + 5 `main`, benchmark tetap **20**). Suite Go penuh hijau (218 dtk), `go vet` bersih, `govulncheck` **0 kerentanan**, subset `-race` area berubah bersih, `svelte-check` 0 error, unit **80**, component **45**, dan semua skrip browser hijau: live-e2e 49, e2e 21, settings 20, actions 10, chains 10, depth 23, depth-settings 10, heavy 26, heavy-stress 16, heavy2-stress 18, heavy3 6, a11y 19 + depth 18 + heavy 16 + heavy2 11, buttons-perf 10, perf 34, visual 12 + visual-heavy 8 + heavy2-visual 8.

**Dua bug produk ditemukan + diperbaiki:**

- **Parser blok tool tanpa penutup**: Deepseek (cmc) kadang hanya menulis `<<TOOL:nama>>` + argumen tanpa `<</TOOL>>` → blok tidak terparse, bocor mentah ke balasan, tugas berhenti (skenario campuran gagal di produksi). Kini `toolBlockPatternUnclosed` menerima blok tanpa penutup **hanya bila seluruh teks adalah blok itu** (prosa yang menyebut sintaks tidak ikut terparse); `stripToolBlocks` ikut membersihkannya. +3 kasus di `TestParseToolBlock`; skenario campuran diulang di produksi sesudah deploy: tuntas 4 tool (web_search→fetch_url→write_file→read_file, Puncak Jaya 4.884 mdpl).
- **`providerConfig` membuang setting untuk kursi beralias**: routing "alias/model" mengganti cfg dengan struct berisi hanya field koneksi, sehingga `maxToolRounds` (dan setting lain seperti MCPServers) selalu jatuh ke bawaan untuk semua kursi produksi beralias — batas 1 putaran tidak pernah berlaku live (terbukti: 4 tool tetap jalan). `providerConfig` kini menyalin setting dasar lalu menimpa field koneksi saja; semua pemanggil diperbarui. Tes regresi: `TestChatWithToolsRoundLimitAliasSeat` (kursi `rsx/toolbot`, batas 2 → tepat 2 eksekusi + catatan jujur) + asersi pelestarian di `TestResolveModelProviderAlias`. Verifikasi live sesudah deploy: batas 1 pada Plamo → 1 tool jalan lalu catatan jujur "batas 1 putaran tool per balasan tercapai…" muncul.

**Benchmark ronde 4 (20 benchmark, `-benchtime 100x`)** vs ronde 3: fan-out SSE 64 **8,0 µs/op** (9,1), kondisi rantai **48 ns/op** (46), skor sparse **9,7 µs/op** (9,5), inbox hub 200 **847 ns/op** (1,2 µs), recall semantik 500 **9,3 ms/op + 4,8 MB/op** (10,0 ms), parse tool block **1,96 µs/op** (2,0), dispatch kebijakan **900 ns/op** (1,7 µs), cache hit **118 ns/op** (123) — tidak ada regresi >20%. Produksi: `/api/state` 17.154 B → gzip 4.582 (−73%) → brotli 4.385 (−74%), lokal ±2–5 ms; sweep 115 tool (`TestHeavyAllBuiltinTools`) lulus; `/api/backup` 8 provider semua key kosong.

**Skenario agen produksi (ruang uji, dibersihkan; persetujuan shell disetujui via API):** Deepseek (cmc) — koding multi-langkah tuntas 4 tool (10! dan 15! benar, format ribuan Indonesia), riset web tuntas 5 tool (BTC US$59.988 via CoinGecko + catatan kejujuran satu sumber), file/data tuntas 3 tool (total 245 terverifikasi), campuran ≥3 tool gagal sebelum perbaikan parser → tuntas sesudahnya, memori tuntas 2 tool (UNGU-9137 terbukti dari recall); Plamo (API polos) — koding prima tuntas 2 tool. Batas putaran menghitung **putaran model**, bukan panggilan: pada jalur native satu respons boleh memuat banyak `tool_calls` (teramati 3–4 eksekusi dalam 1 putaran) — sesuai desain.

**Tes basi/flake (bukan bug produk):** 4 baseline visual panel Pengaturan (pengaturan-rantai, pengaturan-log-tool, heavy-rantai light/dark, heavy2-settings-mcp-light) beda 0,3–1,0% hanya di tepi teks sesudah input `maxToolRounds` masuk panel — baseline diperbarui (`--update`), layout terverifikasi visual tidak berubah. `frontend-perf` sekali mengukur muatan awal 354 KB (prefetch idle chunk Pengaturan ikut terhitung saat VM lambat; preload awal sebenarnya ±156 KB) — ulangan sendirian 34/34 PASS. Satu kegagalan `TestHeavy2BrowserCDPParallelTabs` pada satu run suite penuh (VM terganti di tengah run) lulus 3/3 sendirian — flake beban.

**Keamanan live:** matriks TRUSTED_HOSTS di produksi + instans sementara — exact 200, wildcard subdomain 200 / domain polos 403, titik akhir FQDN 200, host asing 403, `*` menerima host apa pun tetapi Origin tetap ketat (mismatch 403), `/api/events` tanpa sesi PIN → 401. Tautan 7 file dokumentasi (README/USAGE/TESTS + docs/) semua valid; perintah README cocok dengan flag binary + opsi install.sh. Cross-browser: Chromium saja (unduhan Firefox/WebKit terblokir 403 — sama seperti ronde sebelumnya). `tests/binary.test.mjs` tidak dijalankan (memakai port 3001 produksi).

Deploy: binary dibangun ulang dua kali (cadangan `musehood-go.bak-20261129-heavy4` + `-heavy4b`), lokal + tunnel 200, `/api/tools` = 115, ruang uji + berkas sandbox uji dibersihkan, `maxToolRounds` dikembalikan ke bawaan. Belum dirilis sebagai versi baru.

## Loop agen kursi: batas putaran tool bisa diatur (29 Nov 2026)

Perintah Arman 29 Nov 19:36: skenario buat program harus bisa selesai dalam satu balasan. Diagnosis: `maxToolRounds = 3` terpotong alur tulis→jalankan→perbaiki→verifikasi. Perubahan: setting `maxToolRounds` (bawaan **12**, rentang 1–25, 0 = bawaan) berlaku di jalur teks + native; instruksi kursi diubah menjadi "lanjut sampai selesai" + verifikasi wajib untuk tugas kode; pesan lanjutan sesudah hasil tool meminta model menuntaskan tugas (putaran terakhir diberi peringatan); bila batas tercapai selagi model masih ingin memakai tool, server menambahkan catatan jujur ke balasan akhir. **5 fungsi tes Go baru** di `toolrounds_test.go` (455 → **460 fungsi tes** `internal/musehood`, total **465** dengan `main`): getter setting (bawaan/potong/negatif), validasi API (30/-1 ditolak 400), batas jalur teks + catatan jujur, skenario coding 4 putaran dalam satu balasan (write→run→edit→run), dan batas jalur native + catatan jujur. Suite Go penuh hijau, `go vet` bersih, `svelte-check` 0 error. Uji pakai produksi: kursi Deepseek diminta membuat program 10 bilangan prima pertama dalam satu balasan (hasil tercatat di laporan tugas).

## Tes berat ronde 3 — semua bentuk tes, semua fitur (29 Nov 2026, v1.12.0)

Perintah Arman 29 Nov 11:08: heavy test semua bentuk tes dan semua fitur backend + frontend, sesudah membaca memory. **5 fungsi tes Go baru** di `heavy3_test.go` (450 → **455 fungsi tes** `internal/musehood`, total **460** dengan `main`; benchmark tetap **20**) + **1 skrip frontend baru** `tests/frontend-heavy3.mjs` (**6 PASS**). Suite Go penuh hijau (212 dtk), `go vet` bersih, `govulncheck` **0 kerentanan**, subset `-race` (SSE/hub/chains/eval/memori/heavy2 + heavy3) bersih, `svelte-check` 0 error, unit **80**, component **45**, dan SEMUA skrip browser dijalankan ulang hijau: e2e 21 + settings 20 + actions 10 + depth 23 + depth-settings 10 + chains 10 + heavy 26, visual 12 + visual-heavy 8 + heavy2-visual 8, a11y 19 + a11y-depth 18 + a11y-heavy 16 + heavy2-a11y 11, heavy-stress 16 + heavy2-stress 18, perf 34, buttons-perf 10, live-e2e 49, heavy3 6.

**Backend baru (`heavy3_test.go`)**:

- **Batas pelanggan SSE**: 64 pelanggan diterima, ke-65 ditolak **503**, slot bebas lagi sesudah satu putus (sebelumnya belum teruji).
- **Skenario gabungan pendalaman**: SSE tersambung → `hub_delegate` ke M02 selesai + tampil di state → `memory_retain` pribadi M01 tidak bocor ke M02 → rantai paralel 2 langkah lewat API lengkap → SSE menerima `event: state` selama skenario.
- **Ketahanan delegasi**: gateway kursi tujuan selalu HTTP 500 → delegasi berstatus `failed`, pesan "Delegasi gagal" tampil di ruang, tidak menggantung (±4 dtk).
- **Delegasi konkuren**: 8 `hub_delegate` paralel ke kursi berbeda selesai semua (juga bersih di `-race`).
- **Angka terukur ulang**: `GET /api/state` 200 ruang + 995 pesan **22 ms**; recall semantik 500 memori **19 ms**; `execute` 20 RPC `current_time` **69 ms**.

**Benchmark ronde 3 (20 benchmark, `-benchtime 100x`)**: fan-out SSE 64 pelanggan **9,1 µs/op**, kondisi rantai **46 ns/op**, skor sparse **9,5 µs/op**, inbox hub 200 **1,2 µs/op**, recall semantik 500 **10,0 ms/op + 4,8 MB/op**, dispatch kebijakan **1,7 µs/op**, parse tool block 2,0 µs/op, cache hit 123 ns/op.

**Frontend baru (`tests/frontend-heavy3.mjs`, 6 PASS)**: muatan awal **78,6 KB** terukur (siap 926 ms), SSE tersambung sejak muat pertama, rantai paralel 3 langkah via API tampil **tanpa refresh**, ruang baru dari sesi lain tampil tanpa refresh, panel 100 todo dirender 342 ms tanpa long task.

**Dua tes basi diperbaiki (bukan bug produk)**:

- `tests/frontend-heavy2-stress.mjs` mengharapkan **111** pemilih kebijakan SettingsOmp (zaman 111 tool) → diperbarui ke **115**; kini 18/18 PASS.
- `tests/frontend-perf.mjs` mengharapkan polling `/api/state` 3–7× dalam 3,5 dtk (kadens pra-SSE 700 ms); sejak SSE polling sehat melambat ke 5 dtk, jadi ekspektasi diperbarui ke 0–7× **plus** asersi SSE `/api/events` tersambung (listener dipasang sebelum navigasi); kini 34/34 PASS. Satu kegagalan "total long task 678 ms" pada satu run terbukti flake beban VM (run berikutnya 276–289 ms) — ambang tidak diubah.

**Angka produksi ronde 3**: `/api/state` polos **40.743 B** → gzip **10.966 B (−73%)** → brotli **10.482 B (−74%)**, lokal ±3 ms; `/api/tools` = **115** builtin; muatan awal frontend **265 KB** dari 22 aset (total semua chunk 381 KB termasuk chunk malas); render 300 pesan 1,3 dtk / kompak 0,6 dtk, 3000 pesan 4,7 dtk, ketik ±52 ms/karakter pada 3000 pesan (VM 1,5 CPU berbagi dengan pi batch 41), Ctrl+K 632 ms, log tool 500 entri 2,9 dtk.

Deploy: binary dibangun ulang `v1.12.0-dev` (cadangan `musehood-go.bak-20261129-heavy3`), lokal + publik 200, `/api/tools` = 115, brotli + SSE `: terhubung` terverifikasi. Cross-browser: Chromium saja — unduhan Firefox/WebKit terblokir 403 di VM (dicatat jujur). Dirilis sebagai **v1.12.0** (29 Nov 2026, 40/40 asset di GitHub Releases).

## Pendalaman tes 8 kategori backend + 6 kategori frontend (29 Nov 2026, v1.12.0)

Perintah Arman 29 Nov 10:49: tambah/perbarui tests backend (performance/load/stress, security, database, contract, E2E service, unit, API endpoint, integration) lalu frontend (a11y, E2E, unit, visual regression, component & integration, cross-browser & performance). **33 fungsi tes Go baru + 4 benchmark baru** (417 → **450 fungsi tes**, 16 → **20 benchmark**), **2 unit frontend baru** (78 → **80**), **2 component baru** (43 → **45**), skrip baru `tests/frontend-e2e-chains.mjs` **10 PASS** + baseline visual baru `pengaturan-rantai`. Suite Go penuh hijau (210 dtk), subset `-race` tes baru bersih, `govulncheck` **0 kerentanan**, `go vet` bersih, `svelte-check` 0 error, visual 12, a11y 19, e2e 21 — semua hijau.

**Backend** (`tests8_unit_perf_test.go`, `tests8_security_db_test.go`, `tests8_contract_api_test.go`, `tests8_e2e_integration_test.go`):

- **Unit**: stemming ID+EN bertemu di akar sama (`menyimpan`/`penyimpanan` → `impan`; akar minimum 4 huruf menjaga `kucing`/`cats`), fitur trigram TF-IDF, `validChainCondition` (terima/tolak), negosiasi encoding kasus tepi (huruf besar, q rusak → 1, wildcard berbobot), `firstSentenceExcerpt` aman rune, kosinus sparse == padat.
- **Performance/load/stress**: benchmark baru — fan-out SSE 64 pelanggan **11,7 µs/op**, evaluasi kondisi rantai **33,8 ns/op**, skor sparse **9,6 µs/op**, pindai inbox hub 200 **903 ns/op** (recall semantik 500 tetap ±10,7 ms/op); stress 40 pelanggan SSE konkuren menerima event yang sama tanpa memblokir; cap antrean hub 200 (tertua dibuang); ringkasan memori pada ambang bawaan 300/200/5 dengan 305 memori (200 terbaru utuh).
- **Security**: `/api/events` di belakang gerbang PIN (401 persis `{"error":"PIN diperlukan"}` tanpa sesi, stream terbuka dengan sesi); injeksi state GitHub (`open&per_page=999`, `../admin`, dsb.) ditolak allowlist dan server GitHub tidak pernah dipanggil; batas 5 hop redirect SSRF + hop ke alamat privat/metadata ditolak.
- **Database**: SQLite konkuren 4 penulis × 25 simpan/muat tanpa error + berkas WAL ada; catatan delegasi hub bertahan lintas restart; simpan atomik tidak menyisakan `.tmp` dan `data.json` selalu sah; ambang ringkasan memori sesuai kontrak.
- **Contract**: `/api/tools` = 115 builtin termasuk 4 tool pendalaman; payload SSE JSON `{type, roomId, at RFC3339}` + baris `event: state`; `/api/backup` utuh dengan semua rahasia dikosongkan + header unduhan; rantai berfield pendalaman terbaca kembali utuh.
- **API endpoint**: header SSE (`text/event-stream`, `no-cache`, `X-Accel-Buffering: no`, baris `: terhubung`); validasi field rantai baru di endpoint (retries/grup/backoff/kondisi/cron/ruang jadwal → 400 berpesan); state `closed`/`all` GitHub diteruskan; pelanggan SSE lambat (buffer penuh) dilewati tanpa memblokir.
- **E2E service**: skenario delegasi hub penuh (delegate → selesai → hasil di `/api/state` → daftar delegasi; tolak diri sendiri/kursi gaib); memori pribadi + ringkasan paksa + recall semantik; rantai grup paralel + retry (sukses percobaan ke-3) + kondisi tak terpenuhi dilewati, lewat API.
- **Integration**: perubahan settings + pembuatan rantai menyiarkan SSE (hook `persistLocked`); `memory_retain` memicu ringkasan otomatis; rantai lalu hub berbagi state ruang; `/api/state` brotli/gzip/polos mengurai ke JSON yang sama.

**Bug ditemukan + diperbaiki**: pemotongan teks per byte yang bisa merusak UTF-8 di `hub_message` (batas 4000) dan `memory_retain` (batas 2000) diganti `truncateRunes` — konsisten dengan `hub_delegate` yang sudah rune-safe sejak audit ulang. Masing-masing punya tes regresi (`TestSecurityHubMessageUTF8Truncation`, `TestSecurityMemoryRetainUTF8Truncation`).

**Frontend**:

- **Unit** (`chat.test.mjs` +2): SSE ditutup permanen karena pelanggan penuh (503/CLOSED) disambung ulang tepat sekali dan throttle 5 dtk menahan berikutnya; error saat CONNECTING/OPEN tidak memicu sambung-ulang manual (browser mencoba sendiri).
- **Component & integration** (`chains-components.test.mjs` +2): SettingsChains merender daftar rantai + kontrol berlabel aksesibel; form buat hanya menawarkan kursi gateway dan tombol hapus langkah hanya bila > 1 langkah.
- **E2E + a11y + visual + perf** (`tests/frontend-e2e-chains.mjs`, 10 PASS): buat rantai 3 langkah lewat UI, hapus langkah tengah — nilai langkah lain tidak bergeser (regresi key identitas objek); simpan + jalankan rantai dari UI; axe bagian Rantai prompt terang + gelap bersih; baseline visual `pengaturan-rantai` baru (stabil 0,000%); login PIN lewat UI lalu perubahan state dari sesi lain tampil tanpa refresh (SSE tersambung ulang); muatan awal **265 KB** < 350 KB, siap ±1,3 dtk. Cross-browser: Chromium saja — unduhan Firefox/WebKit terblokir 403 di VM (dicatat jujur, sama seperti ronde sebelumnya).

Deploy: binary dibangun ulang `v1.12.0-dev` (cadangan `musehood-go.bak-20261129-tests8`), lokal + publik 200, `/api/tools` = 115, SSE `: terhubung` terverifikasi, E2E chains hijau ulang terhadap binary baru. Belum commit/push/release.

## Audit ulang 2 skill Svelte terhadap frontend SSE (29 Nov 2026, dirilis di v1.12.0)

2 skill yang sama (`svelte-code-writer` + `svelte-core-bestpractices`) diterapkan ulang satu per satu ke frontend sesudah integrasi SSE (EventSource + debounce 150 ms + fallback polling) dan audit Go ulang. Autofixer `@sveltejs/mcp` dijalankan ke semua komponen `.svelte` + `chat.svelte.ts`: tidak ada `issues` tersisa (satu-satunya issue di `+page.svelte` — `messages` bukan `$state` — terverifikasi false positive: referensi DOM yang hanya dibaca imperatif untuk scroll/querySelector, kini diberi komentar penjelas). **1 unit frontend baru** (77 → **78**); `svelte-check` 0 error (1 peringatan lama yang sama), unit 78, component 43, visual 12 (baseline tidak berubah — perubahan non-visual), e2e 21 + e2e-settings 20 + e2e-depth-settings 10. Backend tidak disentuh (417 fungsi tes Go tetap).

Temuan + perbaikan:

- **svelte-core-bestpractices / SSE**: EventSource yang menerima respons bukan 200 (401 saat PIN belum login — `/api/events` di belakang `authorizeAPI` — atau 503 saat pelanggan SSE penuh) ditutup **permanen** oleh browser tanpa sambung-ulang otomatis, sehingga pengguna ber-PIN tidak pernah mendapat SSE sesudah login (polling tetap 700 ms sampai halaman dimuat ulang). Diperbaiki di `chat.svelte.ts`: setup SSE diekstrak ke `connectSSE()` dan polling kini memanggil `maybeReconnectSSE()` sesudah refresh — menyambung ulang bila `readyState === CLOSED`, paling cepat tiap 5 dtk, dan hanya saat `pinRequired` false. Tes regresi baru: SSE tidak disambung ulang selama PIN diperlukan, disambung ulang sesudah login.
- **svelte-core-bestpractices / cleanup**: `+page.svelte` membuang fungsi cleanup dari `chat.startPolling()` (listener window + EventSource tidak pernah dilepas bila komponen dihancurkan/remount). Kini cleanup dikembalikan dari `onMount`.
- **svelte-core-bestpractices / keyed each**: langkah rantai yang bisa diedit di `SettingsChains` memakai key indeks → diganti key identitas objek `(step)` agar DOM input (fokus/karet) mengikuti langkahnya saat langkah tengah dihapus. Key indeks lain (token CodeBlock, tag model, nama hari, urutan template) dinilai aman: daftar statis/tampilan-saja atau nilai bisa berulang sehingga tidak ada identitas stabil.
- **Dinilai sesuai/disengaja (tidak diubah)**: `Set`/`Map` non-reaktif di `chat.svelte.ts` (buku catatan internal — SvelteSet/SvelteMap justru salah); `bind:this` untuk referensi instance komponen (attachments hanya untuk elemen DOM); `$effect` pemuat data panel Pengaturan dengan penjaga non-reaktif (pola hasil audit sebelumnya); `tokens` CodeBlock + `sendSeconds` Composer di `$effect` (highlight asinkron malas + timer interval — kasus sah untuk effect); draft per-ruang di `+page.svelte` (sinkronisasi dari localStorage saat ruang berganti, effect penulis tidak membaca `text`); `createSubscriber` tidak dipakai untuk SSE karena SSE tidak memberi nilai reaktif — ia memicu refresh imperatif, dan siklus hidupnya sudah terikat cleanup `startPolling`.

Deploy: frontend + binary dibangun ulang (cadangan `musehood-go.bak-20261129-svelte-audit2`), lokal + publik 200, `/api/tools` = 115, SSE `: terhubung` terverifikasi. Belum commit/push/release.

## Audit ulang 18 skill Go terhadap kode pendalaman (29 Nov 2026, dirilis di v1.12.0)

18 skill `golang-*` yang sama diterapkan ulang satu per satu ke kode sesudah 6 pendalaman (tool 115, SSE, brotli/h2c, hub persisten, workflow, memori semantik). **6 tes regresi baru** di `audit2_regression_test.go` (411 → **417 fungsi tes**) + **1 benchmark baru** `BenchmarkSemanticSearch500` (15 → **16**). Suite Go penuh hijau (207 dtk), `go vet` bersih, subset `-race` kode baru bersih (SSE, hub, chains, eval, memori), `svelte-check` 0 error, unit 77, component 43.

Temuan + perbaikan:

- **security**: `govulncheck` menemukan 5 kerentanan di `golang.org/x/net` v0.57.0 (dependensi baru untuk h2c). Diperbaiki dengan mengganti `h2c.NewHandler` (deprecated, SA1019) ke `http.Server.Protocols` + `SetUnencryptedHTTP2` bawaan stdlib di `main.go` dan tes — dependensi x/net terbuang seluruhnya, `govulncheck` kini **0 kerentanan**. SSE `/api/events` terverifikasi di belakang `authorizeAPI`; state GitHub issues/PRs divalidasi allowlist sebelum masuk URL; SSRF `browser_capture` memakai `checkPublicURL` yang sama.
- **lint/refactoring**: 3 dead code dari refactor pendalaman dihapus (`acceptsGzip` di `compress.go`, `lspServerCommand` + `startLSP` di `tools_lsp.go`); 4 SA4006 lama di tes diperbaiki (nilai tertimpa sebelum dipakai). Sisa staticcheck hanya ST1013 (literal 401 di tes) dan ST1005 (string error Bahasa Indonesia yang memang ditampilkan ke pengguna — disengaja).
- **code-style**: `gofmt` pada `http.go`, `tools_hub.go`, `memory_semantic_test.go`.
- **context/design-patterns**: retry langkah rantai kini memeriksa pembatalan konteks antar percobaan juga tanpa backoff; pesan langkah yang dibatalkan kini difinalkan sebagai error (sebelumnya tersangkut "typing" selamanya — ditemukan oleh tes regresi baru); jadwal rantai yang gagal permanen (ruang dihapus) memajukan `NextRunAt` alih-alih dicoba ulang tiap tick.
- **safety**: pemotongan teks per byte yang bisa merusak UTF-8 diganti per rune (sub-tugas delegasi hub 4000, teks ringkasan memori 2000); `memoryCosine` menjaga beda panjang vektor; akumulasi keluaran parsial eval dibatasi 1 MiB (`evalPartialLimit`); pelanggan SSE dibatasi 64 koneksi (`sseMaxSubscribers`, selebihnya 503).
- **error-handling**: kegagalan `saveLocked` di jalur delegasi hub kini dicatat ke log (2 titik di `runHubDelegation`).
- **modernize**: `itoa` buatan tangan → `strconv.Itoa`; h2c → `Protocols` (di atas).
- **performance/benchmark**: recall semantik 500 memori terukur 14,9 ms/op + 9,1 MB/op → dioptimalkan dengan cache fitur per memori (`memoryFeatureCache`, kunci menyertakan teks) + skor sparse tanpa vektor padat per dokumen → **10,2 ms/op + 4,9 MB/op**, hasil skor identik (tes memori lama tetap hijau).
- **concurrency**: subset `-race` atas tes SSE/hub/chains/eval/memori bersih; `a.wg.Go` delegasi memakai konteks aplikasi, `finish` memeriksa `a.closed`.
- **database/cli/documentation/naming/testing**: SQLite `busy_timeout(5000)` + WAL utuh; `parseConfig` tetap membungkus error `%w`; `doc.go` + komentar Bahasa Indonesia di kode baru; penamaan konsisten (`hubMessageRecord`, `hubDelegation`, `sseSubscriber`); tes baru mengikuti pola fixture yang ada. Catatan jujur: suite tidak memakai `t.Parallel`/`goleak` (pola lama, tidak diubah audit ini).

Deploy: binary dibangun ulang (cadangan `musehood-go.bak-20261129-audit2`), lokal + publik 200, `/api/tools` = 115, brotli + SSE terverifikasi. Belum commit/push/release.

## Pendalaman 6 item: tool, memori, workflow, hub, brotli/HTTP2, SSE (29 Nov 2026, dirilis di v1.12.0)

**22 fungsi tes Go baru** (389 → **411**) + **1 unit frontend baru** (76 → **77**); total tool bawaan 111 → **115**. Suite Go penuh hijau (208 dtk), `go vet` bersih, `svelte-check` 0 error, unit 77, component 43.

- **Tool agen** (`tools_deep_test.go`, 5 tes): `browser_capture` CDP `Page.captureScreenshot` PNG asli (viewport + seluruh halaman; loopback ditolak SSRF di jalur tool, plumbing diuji langsung); LSP multi-server per bahasa (`settings.lspServers` boleh berisi beberapa perintah dipisah `;` — dua server palsu, definisi digabung, referensi didedupe, diagnostik digabung; rename memakai server pertama); eval streaming (kernel Python/JS mengirim baris `{"partial":...}` segera — partial pertama tiba jauh sebelum panggilan selesai, keluaran parsial tidak hilang saat timeout); debug breakpoint bersyarat (payload DAP `condition`, fake DAP menerima); `github_read` tambah `issues`/`prs` (server palsu: daftar + label PR di dalam daftar issue + branch head→base + validasi state).
- **Memori agen** (`memory_semantic_test.go`, 4 tes): recall semantik lokal TF-IDF hashed (1024 dimensi, stemming awalan/akhiran Indonesia+Inggris + trigram karakter, cosine) menemukan entri terkait walau kata beda; scope per kursi (`pribadi:` hanya untuk kursi pemilik, sisanya bersama); ringkasan otomatis entri tua (ambang 300, simpan 200 segar, grup ≥5 per tag+scope, ekstraktif kalimat pertama bertag `ringkasan`) tidak menyentuh yang segar; `memory_edit summarize` memaksa ringkasan. `TestHeavy2MemoryFIFO500` disesuaikan (ringkasan mengompresi sebelum FIFO).
- **Workflow/rantai** (`chains_deep_test.go`, 6 tes): langkah paralel fan-out/fan-in (grup sama jalan konkuren — konkurensi maks ≥2 terukur, keluaran digabung berlabel `[kursi]`); kondisi per langkah (`contains:`/`notcontains:`/`equals:`/`notempty`/`empty` atas keluaran sebelumnya, langkah dilewati meneruskan keluaran); retry per langkah 0–3 + backoff linear (HTTP 400 dipakai agar retry internal gateway tidak ikut — sukses di percobaan ke-3, habis = gagal + langkah berikut dibatalkan, retries=9 ditolak); jadwal cron 5-field di dalam aplikasi (`schedule`/`scheduleInput`/`scheduleRoomId`, dijalankan ticker internal zona Asia/Jakarta, `nextRunAt` maju).
- **Hub antar-kursi** (`tools_hub_deep_test.go`, 3 tes): antrean pesan persisten di data (tahan restart state, maks 200); `hub_delegate` asinkron menjalankan sub-tugas di kursi tujuan dan memposting hasil ke ruang; `hub_delegation` melaporkan status selesai/gagal; `hub_inbox` membaca + menandai terkirim.
- **Brotli + HTTP/2** (`compress_brotli_test.go`): negosiasi `Accept-Encoding` (q dihormati, `br` didahulukan saat seri, `q=0` jatuh ke gzip/polos); brotli untuk JSON API + aset statis dengan ETag per-encoding + 304; h2c HTTP/2 di atas HTTP polos (`golang.org/x/net/http2/h2c`) terverifikasi proto 2 + HTTP/1.1 tetap jalan. Terukur pada badan uji repetitif 4.013 B: brotli **47 B** vs gzip 81 B; aset 3.200 B: brotli **53 B** vs gzip 89 B. Dependensi baru `github.com/andybalholm/brotli` + `golang.org/x/net` (di module cache, build `GOPROXY=off` jalan).
- **SSE** (`events_test.go`, 4 tes + 1 unit frontend): `/api/events` menyiarkan event `{"type":"state","roomId":...}` tiap state berubah (hook `persistLocked` — semua jalur simpan, dibatasi ~5/dtk dengan trailing flush); pelanggan putus dibersihkan; heartbeat komentar `: ping` (20 dtk produksi); ledakan 50 broadcast tidak memblokir. Frontend `EventSource` me-refetch state (debounce 150 ms), polling melambat 700 ms → 5 dtk saat SSE sehat, dan kembali cepat segera saat SSE error (timer dipasang ulang — bug fallback lambat ditemukan + diperbaiki lewat tes unit).

## Audit 18 skill Go + 2 skill Svelte, gzip aset + skeleton (28 Nov 2026, v1.11.0)

**Audit backend** — 18 skill `golang-*` diterapkan satu per satu (benchmark 12 benchmark diukur; CLI: error `run()` dibungkus `%w`; code-style: 15 file gofmt; concurrency: sehat, subset `-race` bersih; context: timeout DNS webhook 5 dtk, `projectDiff` + `proposeCommitGroups` ber-`CommandContext`; database: SQLite `busy_timeout(5000)` + WAL, fsync sebelum rename; documentation: `doc.go` baru; error-handling: kegagalan `saveLocked` kini dicatat; gopls: 1 temuan diperbaiki; lint: staticcheck — 4 dead code dihapus; modernize: 28 `sort.*` → `slices.*`; performance: transport gateway `MaxIdleConnsPerHost=10`; security: **SSRF via redirect diperbaiki** (`checkRedirectPublic` di semua client HTTP tool), `govulncheck` 0 kerentanan). Tes baru: `TestSecurityRedirectGuard`, `TestValidateWebhookURL` (10 kasus), `TestGatewayTransport`.

**Audit frontend** — `svelte-code-writer` + `svelte-core-bestpractices`: key pada `each` SettingsToolLog, 15 direktif `class:` → clsx, guard `$state` read-own-write → `let` polos (3 panel), `serverResults` → `$state.raw`, listener polling kini dilepas saat cleanup, `aria-label` pada select kebijakan (axe `select-name`). Tiga kegagalan suite saat verifikasi terbukti pra-ada (race tes hapus pesan, artefak animasi pada axe, 11 baseline visual mendahului batch omp) — diperbaiki di sisi tes.

**Perbaikan layout Pengaturan** — aturan CSS `.settings-section textarea` ditambahkan (textarea sebelumnya inline-block 161 px menimpa label di Rantai prompt/Template diskusi/MCP); diverifikasi Playwright mobile 390×844 + 360×800 sebelum/sesudah; 7 baseline visual diperbarui.

**Gzip aset statis + skeleton loading** — 10 tes baru `static_compress_test.go` (gzip, `q=0`, berkas kecil/biner, Range, ETag 304 dua varian, header cache, HEAD, fallback index, hash CSP). Initial load 161.055 → **54.693 byte (-66%)**; skeleton terlihat 251–266 ms pada throttle 400 kbps (sebelumnya putih kosong ±2,9 dtk), 0 error konsol.

Total akhir v1.11.0: **389 fungsi tes Go** (`go test -list`) + **15 benchmark**, unit **76**, component **43**, `svelte-check` 0 error, `go vet` bersih, suite Go penuh hijau. Dirilis sebagai **v1.11.0** (28 Nov 2026).

## Kompresi gzip respons API JSON (28 Nov 2026)

`gzipJSONBody` di `internal/musehood/http.go` mengompresi badan JSON utuh >1 KB di `writeJSON` (semua endpoint API) dan unduhan cadangan (`/api/backup`), menghormati `Accept-Encoding` termasuk `q=0`, dengan `Content-Encoding: gzip` + `Vary: Accept-Encoding` + `Content-Length` eksplisit; hasil yang tidak lebih kecil dikembalikan polos. Streaming tidak tersentuh: tidak ada endpoint SSE ke browser (frontend polling `/api/state`), dan streaming gateway→server (`gatewayStream`) membaca baris demi baris — dibuktikan `TestGatewayStreamIncremental` (baris pertama tiba selagi server mock masih menahan baris kedua). 8 tes baru di `api_compress_test.go` (kompresi, q=0, di bawah ambang, tanpa Accept-Encoding, error kecil, `/api/state` ujung-ke-ujung, cadangan, streaming inkremental). Terukur di produksi: `/api/state` 33.218 → 9.435 byte (-72%), `/api/search?q=muse` 6.891 → 3.061 (-56%), `/api/backup` 44.870 → 10.282 (-77%), `/api/tools` 1.865 → 855 (-54%). Suite Go penuh hijau (242 dtk), `go vet` bersih, svelte-check 0 error, unit 76, component 43, e2e 21, perf 33, e2e-actions 10, buttons-perf 10. Deploy: binary dibangun ulang (cadangan `musehood-go.bak-20261128-api-gzip`), lokal + publik 200, balasan kursi M04 terverifikasi di produksi.

## Tes berat ronde 2 — backend + UI/UX (28 Nov 2026)

**Backend** (`internal/musehood/heavy2_*_test.go`, 30 tes + 3 benchmark baru): konkurensi tool omp (eval paralel 8 kernel terisolasi, hub/todo paralel 30+40, checkpoint/rewind saat job berjalan, spawn_subagent paralel kedalaman maks 1, CDP 6 tab paralel); keamanan (plan mode menyapu 111 tool, kebijakan deny/prompt di jalur langsung + `execute` + pipeline, MCP deny, `ast_edit`/`lsp_rename` tanpa approval ditolak, guard `github_push`, SSRF redirect GitHub + CDP, `security_scan` tanpa bocor 6 jenis secret, gate eval berbahaya, rewind via tool butuh approval); skala (memori FIFO 500, todo 100/ruang, checkpoint 50/ruang, 200 ruang dengan goal/todo/checkpoint — state 35 ms, search 3 ms, autoresearch 10 iterasi, review diff besar, `execute` 20 RPC ~95 ms, MCP berulang dengan cache 60 dtk); ketahanan (kernel eval dibunuh di tengah panggilan → pulih, LSP mati/hang tanpa hang, debug tanpa dlv, browser tanpa Chromium, CDP dibunuh → pulih). Benchmark baru: dispatch kebijakan 585 ns/op, `memory_recall` atas 500 memori 91 µs/op, `todo_list` 100 item 73 µs/op. Subset `-race` bersih.

Bug produk ditemukan + diperbaiki (semua dites ulang hijau): (1) data race `lastUsed` kernel eval → `atomic.Int64`; (2) kernel eval mati tidak dievakuasi → panggilan berikutnya gagal sekali; (3) LSP `drainDiagnostics` balapan membaca `bufio.Reader` yang sama dengan `request()` → respons shutdown tertelan → hang; kini satu readLoop + antrean pending; (4) rewind checkpoint mempertahankan checkpoint lebih baru bertimestamp ms sama → kini memotong berdasarkan urutan slice; (5) `githubGet` memakai `http.DefaultClient` → redirect ke alamat privat diikuti (SSRF) → `CheckRedirect` publik; (6) CDP `browser_tabs list` membaca `activeTab` tanpa kunci + `debug stop()` balapan dengan operasi aktif.

**Frontend** (`tests/frontend-heavy2-stress.mjs` 18 cek, `frontend-heavy2-a11y.mjs` 11 cek, `frontend-heavy2-visual.mjs` 8 baseline baru): SettingsOmp 111 pemilih kebijakan diubah beruntun, RoomWorkPanel goal/plan/vibe/20 todo/3 checkpoint lewat UI, QuestionBanner jawaban pilihan + bebas, SettingsMCP tambah/hapus; initial load 249,3 KB (< 350 KB), buka Pengaturan pertama 252–334 ms, render 100 todo + 50 checkpoint 457 ms tanpa long task > 2 dtk; axe bersih di panel baru × 2 tema; navigasi keyboard (Enter/Tab/Escape + fokus kembali). Bug UI ditemukan + diperbaiki: perubahan kebijakan cepat beruntun di SettingsOmp saling menimpa (lost update) → salinan lokal optimistis; select/status todo di RoomWorkPanel tanpa nama aksesibel (axe critical `select-name`) → `aria-label`. Baseline visual-heavy ronde 1 diperbarui (bilah "Kerja ruang" baru + timestamp server nyata; tes itu sensitif tanggal) dan skripnya dibuat deterministik (scroll dikunci ke bawah).

Total sesudah ronde ini: **371 fungsi tes Go** (341 → +30) + **15 benchmark** (12 → +3), unit **76**, component **43**, `svelte-check` 0 error, `go vet` bersih, suite Go penuh hijau (194 dtk), semua skrip frontend lama + baru hijau (satu flake `frontend-buttons-perf` lulus pada rerun). Deploy: binary dibangun ulang, unit systemd dipulihkan dari salinan repo (VM terganti), lokal + publik 200, `/api/tools` = 111, 3 tool nyata via kursi M04 (`memory_recall`, `eval`, `todo_add`) terverifikasi di log tool. Batas jujur: Firefox/WebKit tidak teruji (unduhan 403).

## 13 item gaya omp + skenario agen (28 Nov 2026, v1.10.0)

36 tool bawaan baru (total **111**) dari pesanan "implementasi semuanya" gaya omp, dengan **14 fungsi tes Go baru** di `internal/musehood/tools_omp_test.go` + **8 skenario agen** di `internal/musehood/agent_scenarios_test.go` + **36 kasus baru** di `heavy_tools_test.go` (semua 111 tool bawaan diuji argumen valid + invalid):

- `ast_grep`/`ast_edit`: ast-grep 0.51.3 nyata — pola ditemukan, pratinjau diff tidak mengubah file, `apply` mengubah file (persetujuan `edit` + snapshot), argumen invalid ditolak.
- LSP: gopls nyata (definition/references/diagnostics pada proyek Go sungguhan; `workspaceFolders` wajib — ditemukan lewat debug manual) + server LSP palsu Python (rename menerapkan WorkspaceEdit `changes` + `documentChanges`); tanpa server = pesan instalasi.
- `eval`: kernel Python persisten — variabel panggilan pertama terbaca di kedua, `reset` mengosongkan state, pola berbahaya = persetujuan.
- Debug DAP: delve nyata (launch program Go, breakpoint, inspect variabel, stop) + server DAP palsu Python (handshake request_seq); tanpa dlv = pesan jelas.
- Browser CDP: Chromium nyata terhadap halaman lokal (plumbing diuji langsung karena tool menolak loopback via SSRF; navigasi/klik/isi/snapshot/tab) + degradasi tanpa Chromium.
- GitHub: server HTTP palsu lokal (`MUSEHOOD_GITHUB_API`) — baca repo/file/issue/PR/diff, search, actions; token dikosongkan di backup + dipulihkan saat restore; tanpa token = baca publik + pesan jelas.
- `security_scan`: govulncheck nyata pada proyek Go bersih, pola secret terdeteksi tanpa menampilkan nilai, pemindai hilang dilaporkan jujur.
- Hub/checkpoint/rewind/todo/memori/learn/manage_skill: pesan antar-kursi masuk ruang, registri proses latar, checkpoint + rewind memotong pesan (persetujuan), todo API+tool, memori durable retain/recall/reflect/edit + toggle, skill terkelola dibuat/dipensiunkan.
- Workflow: `/api/review` membuat job tinjauan, `/api/commit-workflow` mengusulkan grup lalu commit sesudah `approve:true`, goal/plan/vibe mode (plan menolak tool tulis di dispatch), `/api/autoresearch` mencatat metrik per iterasi tanpa reset destruktif.
- Kebijakan per tool + katalog on-demand: `deny` menolak dengan pesan jelas, `prompt` memicu persetujuan kind `tool`, `tool_info` mengembalikan deskripsi.
- **Skenario agen gabungan** (rantai multi-tool lewat dispatch penuh, bukan fungsi internal): (a) coding create→edit→ast_grep→run_tests gagal→perbaiki→lulus→git_commit berpersetujuan; (b) riset web_search→fetch_url→browser_open→memory_retain→recall; (c) orkestrasi todo→spawn_subagent→hub_message→check_subagent→checkpoint→rewind berpersetujuan; (d) Code Mode `execute` memanggil 3 tool berbeda dalam satu skrip; (e) plan mode menolak tulis lalu lolos sesudah persetujuan; (f) MCP palsu dipanggil langsung + dari dalam `execute`; (g) eval persisten berbagi state; (h) kebijakan deny/prompt. **8/8 lulus.**
- **Skenario LIVE** via kursi gateway sungguhan (M04 Deepseek): `todo_add` → `eval` python `print(6*7)` = 42 → `memory_retain` — terverifikasi ujung-ke-ujung di produksi, ruang uji dibersihkan.

Bug ditemukan + diperbaiki saat pengetesan: (1) kernel eval mati di produksi karena path bind bwrap relatif (`a.dir` = direktori kerja) — dijadikan absolut; (2) `systemd-run --scope` gagal dari dalam service ("Failed to connect to bus") — eval kini jatuh ke bwrap langsung seperti `run_code`; (3) handshake DAP menelan respons `launch` — digabung ke satu loop request_seq; (4) target CDP hancur saat navigasi — `evaluate` mencoba ulang sekali dengan target baru; (5) parsing `git status --porcelain` tidak boleh TrimSpace (spasi depan signifikan).

Total sesudah batch ini: **338 fungsi tes Go** (`go test -list`) + 12 benchmark, unit **76**, component **43**, `svelte-check` 0 error, `go vet` bersih, suite Go penuh hijau.

Dirilis sebagai **v1.10.0** (28 Nov 2026, tag `cf87afb9` di remote main `0128947b`, **40/40 asset** binary lintas platform ter-upload dan terverifikasi via API; build release OK=40, FAIL=5 cgo android/ios, SKIP=2 wasm — sama seperti rilis sebelumnya). Rilis: https://github.com/afman42/musehood-go/releases/tag/v1.10.0

## 6 tool gaya OpenCode (28 Nov 2026, v1.10.0)

Sepuluh tool bawaan baru (total 75) dari pesanan "implementasi semuanya" gaya OpenCode, dengan **9 fungsi tes Go baru** di `internal/musehood/tools_opencode_test.go` + **10 kasus baru** di `heavy_tools_test.go` (semua 75 tool bawaan kini diuji argumen valid + invalid) + **5 tes component baru** (`tests/component/opencode-components.test.mjs`):

- `ask_question`: alur tanya → pemilik menjawab via API (pilihan + jawaban bebas) → hasil tool; timeout = hasil informatif "tidak menjawab"; argumen tidak valid ditolak.
- `spawn_subagent`/`check_subagent`: spawn membuat ruang sub + job, check membaca balasan, ringkasan diposting ke ruang induk, spawn dari ruang sub ditolak (kedalaman 2), kursi tujuan harus gateway.
- `execute` (Code Mode): RPC JSON-lines memanggil tool lain (`current_time`) dari JS sandbox, nilai return, batas 20 panggilan, `execute` bersarang diblokir, `throw` → teks error.
- `worktree_create/list/remove`: proyek tanpa commit ditolak dengan pesan jelas; commit nyata via git, create/list/remove, duplikat + nama tidak valid ditolak.
- `browser_open/screenshot/links`: degradasi tanpa Chromium (pesan instalasi bahasa Indonesia), penjaga SSRF loopback, ekstraksi tautan; render nyata Chromium pada URL `data:` dengan konten yang disuntikkan JS (dilewati bila Chromium tidak ada). Klik/isi form kini tersedia lewat tool CDP gaya omp (lihat bagian di atas); Lighthouse tetap tidak diimplementasikan.
- MCP stdio: server MCP palsu (script Python JSON-RPC) → initialize + tools/list + tools/call; nilai env tidak bocor ke respons API/state; tool muncul di `GET /api/tools`; panggilan butuh persetujuan kind `mcp` (timeout = ditolak); tool tak dikenal ditolak; batas 5 server; hapus server + 404.

Bug ditemukan + diperbaiki saat pengetesan: map cache MCP `mcpRefreshing` tidak pernah diinisialisasi → panic "assignment to entry in nil map" saat memegang mutex cache → deadlock permanen pada `GET /api/tools`. Diperbaiki dengan inisialisasi map di bawah lock + `defer Unlock` di ketiga jalur cache.

Total sesudah batch ini: **316 fungsi tes Go** (`go test -list`) + 12 benchmark, unit **76**, component **43**, `svelte-check` 0 error, `go vet` bersih, suite Go penuh hijau (123 dtk).

## Pendalaman fitur gelombang 3 + code splitting + perbaikan tombol (27 Nov 2026, v1.9.0)

12 fitur gelombang 3 (ruang multi-pengguna, preset peran kursi, uji A/B model, rantai prompt, koreksi otomatis, dokumen RAG, ringkasan harian, offline PWA penuh, ekspor Markdown Notion/Obsidian, rating balasan, deteksi Ollama, perintah /slash) ditambah **10 fungsi tes baru** di `depth3_test.go` → total **286 fungsi tes** saat itu; unit frontend naik ke **76**, component **38**, `svelte-check` 0 error. Terverifikasi live: rantai prompt dijalankan ujung-ke-ujung lewat gateway asli, peserta ruang/rating/ekspor/deteksi Ollama dicek lewat API.

**Code splitting**: panel Pengaturan (82 KB) + 7 dialog (Mention, Info Kursi, Jadwal, Debat, A/B, Shortcut, Ruang) dimuat malas via dynamic import. Muatan awal (JS+CSS yang benar-benar diunduh) turun dari ±328 KB menjadi **229 KB**; `frontend-perf.mjs` kini menerapkan ambang <350 KB pada muatan awal dan **lulus** (margin 121 KB). Efek samping baik: baseline visual `login-pin` diperbarui — toast error "PIN diperlukan" di layar login hilang (penyebabnya: panel Log Tool yang selalu ter-mount memanggil `/api/tool-log` saat muat halaman → 401).

**Perbaikan tombol lambat** (keluhan pemilik: tombol tema + Pengaturan lama): terukur sebelumnya tema 1.224 ms lokal / 1.902 ms lewat tunnel (menunggu server + render ulang semua bubble), Pengaturan 1.695 ms klik pertama (chunk 82 KB tanpa indikator). Sesudah perbaikan: tema optimistis **5–23 ms** tanpa longtask, Pengaturan dingin 705 ms / hangat 262 ms dengan spinner bila >150 ms + prefetch chunk saat idle, rating optimistis 12–86 ms, render awal 1000 pesan 4.201 → ±2.900 ms. Audit 45 tombol (ruang 300 pesan, Playwright) — semua aman; yang memang butuh waktu (debat, voting, A/B) bersifat job-based dan sudah berindikator. Tes baru `tests/frontend-buttons-perf.mjs` **10/10** (tema <300 ms tanpa longtask, rating optimistis, spinner saat chunk ditunda, prefetch tanpa fetch `/api/tool-log`, spinner ganti ruang). Bug produk ditemukan + diperbaiki: `/api/pin` kini menerbitkan cookie sesi (sebelumnya sesi langsung 401 sesudah PIN pertama dipasang, tombol Keluar tidak pernah muncul) — ada tes regresinya.

Total akhir v1.9.0: **308 fungsi tes Go** (termasuk pengetesan berat di bawah) + 12 benchmark, unit **76**, component **38**, semua suite hijau.

## Tool coding proyek + Docker (27 Nov 2026)

29 tool coding baru (`tools_code*.go`, total 65 tool bawaan) diuji oleh 7 fungsi tes di `tools_code_test.go`:

- `TestProjectCreateAndFiles` — create_project (template Go, tolak duplikat/nama buruk), list_tree, read_file_lines, mkdir, copy/move (tolak menimpa), search_code, find_files glob `**`, penolakan traversal path (`../`, absolut).
- `TestProjectPatchEditManySnapshot` — apply_patch ubah+tambah file, kegagalan konteks = atomik (tidak ada file berubah), edit_many multi-file, snapshot otomatis (auto-patch/auto-edit), create/list/restore (persetujuan)/delete.
- `TestProjectBuildTestLintFormat` — proyek Go nyata di sandbox: run_build, run_tests, run_lint, format_code, allowlist_shell (perintah aman jalan; metakarakter `;` dan perintah di luar allowlist ditolak).
- `TestProjectRunServer` — python http.server di port eksplisit: start, HTTP GET 200 di 127.0.0.1, status, penolakan server kedua, stop.
- `TestProjectGit` — git_commit (persetujuan; commit bersih = tidak ada perubahan), git_branch create/list/checkout, git_stash push/list/pop (persetujuan).
- `TestProjectIntelligence` — outline, find_references, dependency_graph, todo_scan, complexity_report, generate_tests (kerangka Go + tolak menimpa).
- `TestProjectExportImportEnv` — export_project (zip + pola nama unduhan), import_project dari uploads, penolakan zip-slip, env_file set/get ter-mask/list/delete, redaksi argumen log audit (`redactToolArg`).

Hasil: `go test ./... -timeout 900s -count=1` hijau (internal 79,9 dtk). svelte-check 0 error. Demo live via kursi Plamo: create_project → run_build → run_tests semuanya ok. Docker: CLI docker tidak tersedia di VM ini — `docker-compose.yml` terverifikasi sebagai YAML valid, tetapi build image TIDAK teruji di sini.

## Pendalaman fitur putaran 2 — 26 fitur (27 Nov 2026)

Implementasi 26 fitur pendalaman (perintah Arman: nomor 3,4,5,6,7,8,9,10,12,13,14,15,17,18,19,22,23,24,25,27,28,35,34,41,42,43,45) ditambah **30 fungsi tes baru** di 6 file `depth2_*_test.go`. Total kini **268 fungsi tes** (263 `internal/musehood` + 5 `main`); `go test ./... -timeout 600s -count=1` semua hijau; frontend unit **71** + component **38** hijau; `svelte-check` 0 error.

| Grup | File | Isi |
| --- | --- | --- |
| A — Kursi (3,4,5,6) | `depth2_a_test.go` (4) | Kloning kursi menyalin konfigurasi; memori otomatis sesudah ringkasan ruang; budget harian melewati kursi; model per tugas (chat/tools/summary) tercatat di mock gateway. |
| B — Gateway (7,8,9,10,12) | `depth2_b_test.go` (7) | Retry 500→sukses & 400 tanpa retry; circuit breaker membuka/menutup + badge health; parser streaming anthropic/gemini/ollama + mock SSE/NDJSON; tool-calling native + fallback teks; load balancing ke provider kedua. |
| C — Percakapan (13,14,15,17,18) | `depth2_c_test.go` (5) | Edit+regenerasi (perilaku berubah: 202 + job baru); branching terisolasi; mode paralel konkuren; tag pesan + filter pencarian; cron mini (next-occurrence + penolakan range). |
| D — Ruang & tool (19,22,23,24,25,27) | `depth2_d_test.go` (7) | Ikon/warna ruang + validasi; header tool kustom hasil substitusi (tidak masuk log audit); tool javascript di sandbox node + approval kode berbahaya; pipeline 2 langkah + larangan bersarang; tool nonaktif per ruang; hitungan pemakaian skill. |
| E — Keamanan & data (28,35,34) | `depth2_e_test.go` (3) | Rate limit PIN (5 gagal → 429, IP lain bebas) + log audit; indeks full-text (AND multi-kata, substring sebagian, pesan terhapus hilang); backend SQLite roundtrip + migrasi dari data.json + pemilihan env. |
| F — Integrasi (41,42,43,45) | `depth2_f_test.go` (4) | Webhook terkirim saat balasan selesai + URL privat ditolak; token API eksternal (benar 202, salah/kosong 401, bebas gerbang PIN, tidak bocor di state); jembatan Telegram via mock (update masuk jadi pesan, balasan terkirim, token tidak bocor); cek + terapkan update via mock GitHub (binary terganti, `.bak` tersimpan, restart di-stub). |

Tiga regresi grup B ditemukan oleh suite penuh dan diperbaiki: (1) jalur tool native kini menghormati cache respons (sebelumnya pertanyaan identik selalu memukul gateway); (2) jalur native mengurai balasan SSE menjadi teks (sebelumnya payload mentah tampil sebagai balasan); (3) teks EN i18n menghindari apostrof ter-escape agar paritas tes i18n lulus. Tes lama yang disesuaikan dengan perilaku baru yang memang diperintahkan: edit pesan kini 202+regenerasi (3 tes), stres login memakai IP berbeda per percobaan agar tidak kena rate limit baru.

Catatan penyimpanan (34): driver pure-Go `modernc.org/sqlite` v1.63.0 berhasil diunduh; backend SQLite menyimpan blob JSON yang sama di tabel kv `data.db`. Pemilihan: env `MUSEHOOD_STORAGE=sqlite|json`; tanpa env, SQLite hanya bila `data.db` sudah ada — produksi tetap JSON. Migrasi otomatis dari `data.json` saat tabel kosong; berkas JSON dipertahankan sebagai cadangan.

## Pendalaman tes backend 8 kategori (27 Nov 2026)

Untuk 19 fitur pendalaman (PIN/auth, log audit tool, cache respons, health check, uji latency, pasang skill, persona, urutan bicara ruang, arsip ruang, rerun, fork, ekspor diskusi, reaksi, balasan berantai, debat, mode kompak, tool kustom http_post + parameter ber-tipe) ditambahkan **48 fungsi tes + 6 benchmark baru** di 8 file `depth_*_test.go`. Total kini **238 fungsi tes** (233 `internal/musehood` + 5 `main`) dan **12 benchmark** di 44 file `*_test.go`; cakupan pernyataan `internal/musehood` **82,8%** (`go test ./... -timeout 600s -count=1 -cover`, semua hijau).

| Kategori | File | Isi |
| --- | --- | --- |
| Security | `depth_security_test.go` (6) | Bypass PIN (cookie dimodifikasi/kedaluwarsa/asing, token pekerja salah), PINHash + WorkerToken tidak bocor di state/backup/ekspor, restore backup asing tidak menimpa PIN lokal, penolakan skill install (SSRF, traversal, >200 KB), isolasi lintas ruang, truncasi argumen log. |
| Unit | `depth_unit_test.go` (8) | Hash+verify PIN, token sesi (expiry/tamper), kunci cache + TTL + cap 200, validasi parameter ber-tipe, 6 persona valid, filter seatOrder, reaksi toggle. |
| Database | `depth_store_test.go` (6) | Roundtrip field baru, default aman data lama, cap log sesudah reload, data korup parsial tanpa panic, save atomik konkuren, PIN/token bertahan sesudah restart. |
| Contract | `depth_contract_test.go` (8) | Bentuk respons + status endpoint baru (login/PIN, tool-log, persona, debat, skill install, health/latency terurut, rerun/fork/arsip, header ekspor), semua error `{error}`. |
| API endpoint | `depth_api_test.go` (6) | Matriks metode 405/404, body rusak 400, ID tak dikenal 404, konflik 409/400/403, header cookie (HttpOnly/SameSite), gerbang PIN persis `{"error":"PIN diperlukan"}`. |
| E2E service | `depth_e2e_test.go` (4) | Alur PIN penuh, debat 5 tahap dengan integrator antrean Muse, skill terpasang memengaruhi prompt, cache pada alur pesan nyata. |
| Integration | `depth_integration_test.go` (7) | Arsip + pencarian, rerun membatalkan job berjalan, fork me-remap replyTo, rantai pada kursi antrean, health + CRUD provider, log audit dari chat nyata, persona dipakai diskusi. |
| Performance/load/stress | `depth_perf_test.go` (3 + 6 benchmark) | Benchmark PIN/sesi/log/cache/instruksi tool; state 3000 pesan + log penuh (state 46 ms, tool-log 6,5 ms); konkurensi rerun+fork+arsip (juga bersih di `-race`); 50 login salah tidak mengunci server. |

Dua perbaikan produksi ditemukan oleh tes ini: (1) restore backup kini selalu mempertahankan PINHash + WorkerToken lokal (sebelumnya backup rekayasa bisa menimpa PIN dan mengunci pemilik); (2) peta health in-memory dibersihkan saat provider dihapus.

## Pendalaman tes frontend 6 kategori (27 Nov 2026)

Untuk UI 19 fitur pendalaman (login PIN + Keamanan, Log Audit Tool, dialog debat, bantuan shortcut, mode kompak, editor urutan bicara, dropdown persona, arsip ruang, rerun/fork, pemilih reaksi, ekspor diskusi, form pasang skill, tabel latency, badge health, toggle cache respons) semua kategori tes frontend diperdalam. Semua suite hijau pada menjalankan terakhir (27 Nov 2026); `svelte-check` 0 error (1 peringatan lama di `+page.svelte`); `tests/binary.test.mjs` dilewati karena memakai port 3001 yang sedang dipakai service produksi.

| Kategori | Perintah | Hasil |
| --- | --- | --- |
| Unit | `(cd frontend && npm run test:unit)` | **71 lulus** (sebelumnya 48): batas `humanSize` (0/999/1024/MB/GB), `splitMentions` (nama mirip awalan, `@` tengah kata, banyak mention), `highlightParts`, fence Markdown belum ditutup, skema link berbahaya ditolak, heading/list bertingkat, escape HTML mentah, semua binding shortcut, paritas kunci i18n ID/EN + fallback, `maybeNotify` (hanya tab tersembunyi + izin granted), interval polling visible/hidden, alur PIN dan rute debat/rerun/fork di `chat.svelte.ts`. |
| Component & integration | `(cd frontend && npm run test:component)` | **38 lulus** (sebelumnya 22): render SSR DebateDialog (dua select, mulai nonaktif saat kursi sama), ShortcutHelpDialog, SettingsSecurity (PIN aktif/nonaktif), SettingsToolLog (kosong vs terisi), SeatInfoDialog + persona, MessageBubble reaksi (8 emoji + hitungan), PinnedBar ringkasan ruang, RoomBar (arsip tersembunyi, badge `99+`), editor urutan bicara, toggle cache/chain/density. Interaksi komponen↔API (persona diterapkan, density → kelas `density-compact`, penolakan pasang skill) diverifikasi di E2E karena SSR tidak bisa berinteraksi. |
| E2E | `node tests/frontend-e2e-depth.mjs`, `node tests/frontend-e2e-depth-settings.mjs` | **23 + 10 PASS**: alur PIN penuh (pasang → login salah ditolak → benar masuk → logout), debat 5 tahap berurutan dengan label, fork (riwayat tersalin sampai titik fork), rerun (balasan lama hilang, baru muncul), reaksi naik/turun, arsip ruang sembunyi/pulih, ekspor diskusi (nama file `diskusi-musehood.html`), urutan bicara diikuti round-robin, shortcut Ctrl+K/`?`/Alt+1-2/Ctrl+Enter, persona diterapkan ke server, penolakan pasang skill (non-HTTPS + SSRF; jalur sukses/409 tidak bisa di-E2E karena backend mengambil URL sebelum cek duplikat — dicakup tes backend), density+cache+chain tersimpan, badge health, tabel latency, log tool terisi dari chat nyata. |
| Accessibility | `node tests/frontend-a11y-depth.mjs` | **18 PASS**: axe pada login PIN, dialog debat, bantuan shortcut, info kursi, Keamanan, Log Audit Tool; Esc menutup dialog + fokus kembali ke pemicu; aria-live mengumumkan balasan debat/rerun; target reaksi ≥ 24px; label form pasang skill + dropdown persona; kontras mode kompak. |
| Visual regression | `node tests/frontend-visual.mjs` | **12 PASS** (sebelumnya 5): baseline baru `login-pin`, `dialog-debat`, `dialog-shortcut`, `chat-kompak`, `bubble-tool-reaksi` (kartu tool + pil reaksi), `pengaturan-log-tool` (log terisi + Keamanan), `bilah-ruang-badge` (badge belum dibaca + ruang arsip tersembunyi). Baseline lama disegarkan untuk perubahan warna kontras; stabil tanpa `--update` (beda maks 0,036%). |
| Cross-browser & perf | `node tests/frontend-perf.mjs` | **33 PASS** (sebelumnya 14): dialog debat/bantuan/pengaturan + login PIN di 1280/768/390px dan sentuh iPhone 13 tanpa overflow, login PIN via sentuh; ruang besar (seed `data.json`): render 300 pesan normal ~0,8–1,0 dtk vs kompak ~0,8–0,9 dtk, render 3000 pesan ~3,7 dtk, idle 3,5 dtk pada 3000 pesan ≤ 2 long task (total ≤ 132 ms), ketik 60 karakter pada 3000 pesan ~76–126 ms/karakter (dibatasi biaya frame browser untuk DOM besar di VM 1,5 CPU; pada 300 pesan ~15 ms/karakter), pencarian Ctrl+K pada 3000 pesan ~0,5–0,8 dtk, buka log tool 500 entri ~2,2–2,4 dtk. |

Enam perbaikan produksi ditemukan oleh tes ini: (1) `humanSize` kini punya cabang GB (sebelumnya ≥ 1 GB tampil sebagai ribuan MB); (2) Log Audit Tool dimuat ulang setiap dialog pengaturan dibuka (sebelumnya basi/kosong karena komponen selalu ter-mount); (3) warna meta bubble pemilik + tautan mention digelapkan agar kontras axe stabil ≥ 4,5; (4) `/api/state` kini menyertakan `messageCount` per ruang — badge belum dibaca sebelumnya tidak pernah tampil (tes regresi Go `TestAPIStateRoomsIncludeMessageCount`); (5) form dialog debat + bagian fieldset Keamanan/Log Audit Tool kini ter-style seperti bagian pengaturan lain; (6) polling yang tidak membawa perubahan tidak lagi me-render ulang daftar pesan (signature state di `chat.svelte.ts` — sebelumnya long task 400–515 ms per poll pada ruang 3000 pesan) dan resize textarea composer hanya berjalan bila tinggi perlu berubah.

## E2E semua fitur + test live (26 Nov 2026)

Dua lapis pengujian end-to-end yang memetakan **semua** fitur aplikasi sebagai alur pengguna:

| Perintah | Hasil |
| --- | --- |
| `go test -run TestE2EAllFeatures -count=1 -v ./internal/musehood/` | **16/16 subtest LULUS** (`e2e_test.go`): halaman utama + fallback SPA, state awal, pengaturan (level review/mode gelap/demo/bergilir), kustomisasi kursi + integrator, CRUD provider + alias + Fetch/Test Models, Tes Koneksi + Tes Model, diskusi bergilir, mention, antrean Muse via API, pipeline `Tugas:` 6 tahap + progres, `Gambar:`, operasi pesan (edit/hapus/balas/reaksi), unggah avatar/gambar/file, kursi kustom, ekspor JSON/MD, keamanan (Host/metode/JSON rusak), bersihkan chat. |
| `go test -race -run TestE2EAllFeatures -count=1 ./internal/musehood/` | Lulus, race detector bersih. |
| `go test -count=1 -cover ./...` | Lulus. Cakupan pernyataan `internal/musehood` **84,4%** (140 fungsi tes). |
| `node tests/live-e2e.mjs` | **49 PASS, 0 FAIL** (~1,2 dtk). Menjalankan binary asli pada port uji 3198 dengan direktori data sementara + mock gateway 3199, lalu menguji semua fitur lewat HTTP sungguhan (termasuk file gambar/unggahan diambil kembali, Host asing ditolak 403 via HTTP mentah, dan cek read-only terhadap server produksi lokal 127.0.0.1:3001 tanpa mengubah data). Keluar dengan kode 1 bila ada yang gagal; port uji dibersihkan setelah selesai. |

Catatan perilaku yang terverifikasi e2e: dengan Diskusi Bergilir aktif, pesan biasa dijawab semua kursi berurutan (MUSE via antrean pekerja lebih dulu); error provider pada Tes Model diteruskan apa adanya (mis. 401 dari gateway); field file unggahan adalah `avatar` (avatar), `image` (gambar), dan `file` (file umum).

| Perintah | Hasil |
| --- | --- |
| `./build.sh` setelah menghapus `frontend/build/`, `frontend/.svelte-kit/`, dan binary | Lulus. Adapter-static membuat `frontend/build/index.html`. Go menghasilkan binary dengan `GOPROXY=off` dan `GOFLAGS=-mod=mod`. |
| `(cd frontend && npm run check)` | 0 error dan 0 peringatan. |
| `go test -count=1 -cover ./...` | Lulus. Cakupan pernyataan `internal/musehood` 83,0%. |
| `go test -race -count=1 ./...` | Lulus. Race detector tidak melaporkan masalah. |
| `go vet ./...` | Lulus. |
| `MUSEHOOD_BROWSER=1 node --test tests/binary.test.mjs` | 2 tes lulus dengan `frontend/build/` disisihkan. Keduanya menjalankan salinan binary dari direktori kosong. |
| `(cd frontend && npm run test:unit)` | **71 lulus**: helper format/API, parser Markdown, lazy-load syntax highlighting, composable `chat.svelte.ts`, i18n, shortcut. |
| `(cd frontend && npm run test:component)` | **38 lulus**: render SSR komponen Svelte (termasuk Markdown, blok kode, modal info kursi, dialog debat/bantuan, panel Keamanan/Log Tool). |
| `node tests/frontend-e2e.mjs` | **21 PASS**: chat, mention + modal info kursi, render Markdown + syntax highlighting, pin, ruang, pencarian, voting, persetujuan tool. |
| `node tests/frontend-e2e-settings.mjs` | **20 PASS**: CRUD provider, fetch/test models, toggle, kursi custom, ruang, preset, statistik, backup/restore, ekspor. |
| `node tests/frontend-e2e-actions.mjs` | **10 PASS**: edit/hapus pesan, reaksi, balas/kutip, unggah gambar & file. |
| `node tests/frontend-e2e-depth.mjs` | **23 PASS**: PIN, debat 5 tahap, fork, rerun, reaksi, arsip ruang, ekspor diskusi, urutan bicara, shortcut. |
| `node tests/frontend-e2e-depth-settings.mjs` | **10 PASS**: persona, pasang skill (penolakan), density/cache/chain, badge health, tabel latency, log tool. |
| `node tests/frontend-e2e-desktop-notify.mjs` | **12 PASS**: notifikasi desktop — tab fokus diam (tanpa banner/bunyi), tab tersembunyi banner + bunyi selesai naik, banner + bunyi persetujuan menunggu, banner + bunyi kursi error, saklar Pengaturan nyala. |
| `node tests/frontend-a11y.mjs` | **20 PASS**: audit axe-core terang + gelap, nama aksesibel, keyboard/fokus, kontras WCAG, target sentuh. |
| `node tests/frontend-a11y-depth.mjs` | **18 PASS**: axe permukaan baru, Esc + fokus kembali, aria-live, target reaksi, label form. |
| `node tests/frontend-visual.mjs` | **12 PASS**: screenshot 12 skenario vs baseline piksel. |
| `node tests/frontend-perf.mjs` | **33 PASS**: viewport 320–1920px + permukaan baru, emulasi sentuh iPhone, anggaran bundle <350 KB (aktual 303 KB), perf ruang 300/3000 pesan. |

## Backend dan API

Tes Go memakai `httptest` untuk menguji:

- Semua endpoint API, termasuk validasi Host, Origin, HTTP method, dan payload kosong.
- Tes Koneksi menampilkan daftar model asli, menandai model yang hilang, dan mempertahankan status serta body HTTP 401. Field konfigurasi direspons dengan key termask.
- Parser menerima SSE meski request memakai `stream:false`, termasuk format SSE multiline, event beruntun, delta langsung, array konten, dan plain text.
- Mention membatasi jumlah panggilan. Diskusi bergilir mengikuti urutan kursi. Saat toggle dimatikan, pesan biasa menuju Muse.
- Keenam tahap `Tugas:` diproses berurutan. Respons ringkasan berasal dari file pekerja dan berlabel **Hasil Akhir - Integrasi**. Progres menyertakan status tugas. Empat level review menghasilkan instruksi Peninjau yang berbeda.
- Gambar PNG yang dihasilkan bisa didekode. Jika gateway gambar gagal, antrean fallback meminta gambar asli dan tetap menampilkan error gateway.
- Muse menunggu jawaban pekerja. Pengujian memperpendek timeout melalui opsi internal, lalu memverifikasi jawaban terlambat. Pekerjaan yang tertunda dilanjutkan setelah restart dengan ID antrean yang sama.
- Unggahan avatar tersedia untuk grup, pemilik, dan seluruh kursi. File dengan tipe salah atau ukuran lebih dari 2 MB ditolak.
- Clear menghapus pesan dan pekerjaan sambil mempertahankan konfigurasi, termasuk saat panggilan gateway tertahan. Key fixture disamarkan ketika provider menggemakannya, termasuk bentuk JSON yang di-escape.

## Protokol gateway (Workstream A)

`gatewayProtocol` kini bagian dari `data.json` (`openai`, `openai-responses`, `anthropic`, `gemini`, `ollama`; nilai di luar daftar ditolak dan perubahan protokol mereset koneksi). Pengujian `protocols_test.go` memakai mock per protokol di `tests/mock-gateway.mjs`:

- **Anthropic**: header `x-api-key` + `anthropic-version`, system prompt pada field terpisah, `max_tokens: 1024`; HTTP 401 mock diteruskan apa adanya (`HTTP 401: auth anthropic asli`).
- **Gemini**: endpoint `:generateContent` pada `/v1beta` (base URL dengan akhiran `/v1beta` atau `/v1` dinormalisasi tanpa duplikasi), key lewat query `?key=`, SSE diekstrak dari `candidates[0].content.parts`.
- **Ollama**: `/api/chat` tanpa API key, format NDJSON.
- **OpenAI Responses**: `POST /v1/responses` dengan Bearer, snapshot `response.output_text` yang berulang dideduplikasi saat streaming.
- Pembuatan gambar hanya pada protokol `openai`; pada protokol lain pesan `Gambar:` otomatis dialihkan ke jalur gambar pekerja Muse.

## CRUD Provider Gateway

Beberapa provider gateway tersimpan di `data.json` (`providers[]`); satu provider aktif disinkronkan ke settings tunggal yang dipakai engine, jadi jalur chat lama tidak berubah. Pengujian `providers_test.go` mencakup:

- **CRUD** (`GET/POST /api/providers`, `POST/DELETE /api/providers/{id}`, `POST /api/providers/{id}/activate`): buat/ubah/hapus/aktifkan, validasi nama/URL/protokol, key wajib kecuali Ollama, key kosong saat update mempertahankan key lama, hapus provider aktif mengaktifkan provider pertama yang tersisa, hapus semua mengosongkan gateway. API key tidak pernah muncul di respons (hanya `hasApiKey`); rotasi key tidak membocorkan key lama lewat state.
- **Migrasi**: `data.json` lama (hanya settings gateway tunggal) otomatis menjadi satu provider `prov-utama` saat dimuat; migrasi idempotent. Pengaturan gateway lewat `/api/settings` juga menulis-balik ke provider aktif, atau membuat provider bila belum ada.
- **Fetch Models** (`GET /api/providers/{id}/models`): daftar model dari provider mana pun tanpa harus mengaktifkannya; untuk provider aktif hasilnya juga disimpan ke `Connection` seperti Tes Koneksi.
- **Tes Models** (`POST /api/providers/{id}/test-models`, maksimal 10 model): satu prompt minimal per model secara berurutan, hasil per model (latensi + cuplikan balasan atau error); model gagal tidak menghentikan yang lain; key yang digemakan provider pada error disamarkan `[RAHASIA DISEMBUNYIKAN]`.
- **UI**: panel Pengaturan → Provider Gateway (daftar + tambah/edit/hapus/aktifkan, Fetch Models, Tes Models). `npm run check` 0 error, `npm run build` lulus.

## Fitur chat (Workstream B)

Pengujian `chatops_test.go` mencakup:

- **Edit** (`POST /api/message/:id/edit`): hanya pesan pemilik (403 untuk pesan kursi), kosong ditolak 400, `editedAt` tersimpan dan tampil sebagai "(diedit)".
- **Hapus** (`POST /api/message/:id/delete`): dengan konfirmasi di UI; pesan yang sedang dikerjakan ditolak 409; menghapus semua pesan tugas membersihkan `activeTask`.
- **Balasan** (`replyTo`): tersimpan, ditampilkan sebagai kutipan yang bisa diklik untuk melompat ke pesan sumber; ID tak dikenal ditolak 400.
- **Cari**: sisi klien dengan sorotan, navigasi sebelumnya/berikutnya, dan jumlah hasil.
- **Ekspor** (`GET /api/export?format=json|md`): JSON berisi pesan + pengaturan tanpa API key; Markdown memuat label **Hasil Akhir - Integrasi** dan nama pemilik; format lain ditolak 400.
- **Reaksi** (`POST /api/message/:id/react`): enam emoji diizinkan, toggle menaikkan/menurunkan hitungan dengan penanda pemilik; emoji di luar daftar ditolak 400.
- **Mode gelap**: `darkMode` tersimpan di `data.json`, default terang, kelas `dark` pada `documentElement`.
- **Unggah gambar** (`POST /api/upload-image`): PNG/JPEG/GIF/WebP maksimal 2 MB (413 bila lebih), SVG ditolak, URL `/images/*` dilayani dan dirender inline dalam gelembung chat; `imageUrl` eksternal ditolak.

## Binary dan browser

Tes menjalankan binary dari folder sementara yang terpisah dari repo. Tes pertama memastikan port default 3001 melayani halaman utama, fallback SPA, dan SVG ter-embed. Tes Chromium memakai override port lokal dan memuat aplikasi dari rute SPA. Tes memeriksa strip kursi horizontal, composer, dan lebar halaman pada viewport 320, 390, serta 1440 piksel.

Chromium juga menjalankan alur pengaturan, daftar model, mask key, unggah avatar, mention, SSE, error 401 asli, redaksi key, gambar inline, pipeline, respons file Muse, progres via API pekerja, serta konfirmasi clear. Tes memverifikasi halaman bebas error JavaScript dan CSP. Log proses diperiksa terhadap key fixture, lalu binary dihentikan dengan SIGTERM.

## Kompatibilitas data Node

Verifikasi manual dengan modul `Store`, `Engine`, dan `MuseQueue` dari repo Node referensi. Node membuat state dan request `@Muse` yang tertunda dalam direktori sementara. Binary Go membuka data itu pada port lokal 3011 dan menerima jawaban dari file respons. Setelah Go berhenti, `Store` Node membaca kembali nama pemilik, pesan, status job `completed`, dan ID antrean yang sama. Tes Go juga memeriksa pemulihan state yang tersimpan di antara tahap terakhir dan penandaan job selesai.

Model gateway pemilik dan pekerja Muse nyata berada di luar cakupan pengujian. Gateway lokal dan penulisan file respons menguji kontrak integrasi yang dipakai masing-masing.

## Build release lintas platform (v1.1.0)

Dijalankan 22 November 2026 dengan Go 1.27.4 via `./build-release.sh` (frontend dibangun sekali, lalu cross-compile `CGO_ENABLED=0`, `GOPROXY=off`, `GOFLAGS=-mod=mod` untuk semua 47 pasangan `go tool dist list`). Hasil: **40 berhasil, 5 gagal, 2 dilewati**.

Keenam platform wajib semuanya berhasil:

| Platform | Ukuran binary |
| --- | --- |
| linux/amd64 | 11.649.619 byte |
| linux/arm64 | 10.803.775 byte |
| darwin/amd64 | 11.904.384 byte |
| darwin/arm64 | 11.139.282 byte |
| windows/amd64 | 11.821.568 byte (`musehood-go.exe`) |
| windows/arm64 | 10.813.952 byte (`musehood-go.exe`) |

34 platform lain juga berhasil: aix/ppc64, android/arm64, dragonfly/amd64, freebsd/386, freebsd/amd64, freebsd/arm, freebsd/arm64, illumos/amd64, linux/386, linux/arm, linux/loong64, linux/mips, linux/mips64, linux/mips64le, linux/mipsle, linux/ppc64, linux/ppc64le, linux/riscv64, linux/s390x, netbsd/386, netbsd/amd64, netbsd/arm, netbsd/arm64, openbsd/386, openbsd/amd64, openbsd/arm, openbsd/arm64, openbsd/ppc64, openbsd/riscv64, plan9/386, plan9/amd64, plan9/arm, solaris/amd64, windows/386.

Gagal (5) — semuanya butuh external linking cgo, yang tidak tersedia saat cross-compile dengan `CGO_ENABLED=0`: android/386, android/amd64, android/arm, ios/amd64, ios/arm64. Dilewati (2) — bukan executable mandiri: js/wasm dan wasip1/wasm (butuh runtime JS/WASI). Log lengkap: `dist/build-release.log` (tidak masuk git).

### Arsip rilis + verifikasi bisa dibuka (29 Nov 2026)

Asset rilis v1.12.0 awalnya hanya binary polos tanpa ekstensi — valid, tetapi gagal dibuka sebagai arsip oleh pengguna. `build-release.sh` kini juga mengemas tiap binary ke `dist/archives/musehood-go-<os>-<arch>.tar.gz` (Windows: `.zip`, isi binary `musehood-go[.exe]`), lalu **memverifikasi tiap arsip bisa dibuka** (`unzip -t` / `tar -tzf`) dan binary host hasil ekstrak jalan (`--version`); arsip yang gagal dibuka menggagalkan build. Asset binary polos tetap diunggah (dipakai `install.sh` dan auto-update berdasarkan nama), ditambah `SHA256SUMS.txt`. Perbaikan rilis: `fix-release-v1120-archives.py` di `~/workspace/custom-connectors/custom.github/bin/`. Build ulang v1.12.0 (29 Nov 2026): OK=40, FAIL=5 cgo, SKIP=2 wasm, ARSIP_OK=40/40.

## Mock gateway mandiri

Jalankan `node tests/mock-gateway.mjs` untuk melayani loopback pada port 3101 atau atur `MOCK_PORT`. Masukkan `http://127.0.0.1:3101` dan key fixture `browser-fixture-only-9876` pada pengaturan Musehood. Model fixture tersedia dengan nama `sse`, `array`, `plain`, `delta`, `image`, `denied`, dan `key-echo`. Mock juga melayani jalur per protokol: `/v1/messages` (Anthropic, key `anthropic-mock-key`), `/v1beta/models/…:generateContent` (Gemini, key `gemini-mock-key`), `/v1/responses` (OpenAI Responses), dan `/api/chat` (Ollama, tanpa key).

## Kustomisasi kursi bawaan & kursi integrator (25 Nov 2026)

Peran, provider (jalur jawaban: `muse` antrean file / `gateway` model), dan model kini dapat diganti untuk **semua** kursi lewat `POST /api/settings` — termasuk kursi MUSE (Admin dan Integrasi), yang sebelumnya perannya dipaksa dari kode dan tidak punya model. Kursi bawaan tetap tidak dapat dihapus dan kodenya tetap. Nilai kustom bertahan setelah reload (`loadData` hanya mengisi bawaan bila kosong/tidak valid). Prompt bawaan kursi bawaan mengikuti teks peran barunya bila peran diganti.

Pengaturan baru `settings.integratorSeat`: kursi yang menutup pipeline "Tugas:" (Hasil Akhir - Integrasi) dan menjawab "Tanya Progres". Bawaan `MUSE`. Kode tidak dikenal ditolak (400); menghapus kursi custom yang sedang menjadi integrator mengembalikannya ke MUSE. Routing antrean kini berdasarkan `provider`, bukan kode kursi.

Bug terkait yang diperbaiki: write-through field gateway ke provider aktif kini hanya menyinkronkan field yang dibawa patch — patch pengaturan non-gateway (mis. `integratorSeat`) tidak lagi mengosongkan nama/BaseURL provider aktif yang membuat `data.json` tidak valid saat dimuat ulang.

Tes: `internal/musehood/seat_custom_test.go` (`TestSeatRoleProviderModelPatch`, `TestSettingsPatchKeepsProviderName`, `TestIntegratorSeat`). Verifikasi: `go vet` + `go test` + `go test -race` lulus, coverage 85,1%, `npm run check` 0 error, `npm run build` lulus; dites live lewat API (buat kursi custom → ganti peran/provider → jadikan integrator → kembalikan → hapus).

## Alias provider gateway (25 Nov 2026)

Tiap provider gateway kini punya field `alias` opsional (maks 40 karakter, tanpa spasi/`@`/`/`) sebagai label pembeda. Alias tampil di daftar provider dan menjadi awalan nama model di daftar model (Fetch Models, hasil Tes Models, dan tag model koneksi provider aktif), mis. `xc/gpt-6.1-sol` — agar model bernama sama dari provider lain mudah dibedakan. Alias hanya tampilan: nama model yang dikirim ke gateway tetap apa adanya, dan pencocokan model kursi dengan daftar gateway tetap memakai nama mentah. Alias dapat diisi saat tambah provider, diubah, atau dikosongkan lewat edit; tampil di view provider (`alias`, dihilangkan bila kosong) dan bertahan setelah reload.

Tes: `TestProviderAlias` di `internal/musehood/providers_test.go`.

## Pengetesan berat (27 Nov 2026)

Perintah pemilik: test berat UI/UX + backend menyeluruh. Semua tes baru hijau; bug yang ditemukan diperbaiki + diuji ulang.

### Backend (`internal/musehood/heavy_*_test.go`, +22 fungsi → total 308)

- `heavy_concurrency_test.go` (6): 100 POST pesan bersamaan (semua 202, tanpa hilang/duplikat), 50 operasi campuran bersamaan, 200 ruang, 5000 pesan (`/api/state` ±180 ms, `/api/search` ±86 ms), 50 dokumen RAG (batas 10/ruang ditegakkan), rantai 6 langkah + A/B dua sisi, pesan 20.000 karakter + emoji/RTL. Subset konkurensi lulus `-race` bersih.
- `heavy_security_test.go` (9): fuzz sweep 31 endpoint × 23 payload (JSON rusak, tipe salah, string 300 KB, null byte) — tidak pernah 500; path traversal ID → 4xx; SSRF (metadata IP, DNS rebinding, host campuran) ditolak; brute-force PIN → 429 + LoginLog; restore jahat (PIN/token asing diabaikan, 1000 kursi tidak 500); upload abuse (6 MB, PDF rusak, nama traversal); sandbox tool (metakarakter shell, traversal, 101 KB); redaksi secret di state/backup/export/tool-log/stats; token eksternal salah → 401; approval timeout (var diperpendek 300 ms) gagal rapi tanpa deadlock; 30 login salah bersamaan → 429 tanpa 500.
- `heavy_tools_test.go` (1 fungsi, 65 kasus = semua tool builtin): tiap tool dipanggil dengan argumen valid + invalid; jaringan dimock (RoundTripper palsu); tool ber-approval diuji sampai gerbang approval.
- `heavy_data_test.go` (5): SQLite 1000 pesan roundtrip (simpan 13,7 ms, muat 4,3 ms), migrasi JSON→SQLite data besar, `data.db` rusak → error jelas, restart di tengah job (job selesai, tidak menggantung), sapu method salah di 54 route → 404/405/401, tidak pernah 5xx.

Perubahan produksi (testability, perilaku sama): `approvalTimeout` const → var; klien HTTP unduhan jadi var `downloadHTTPClient`.

### Frontend (`tests/frontend-*-heavy.mjs`)

- `frontend-e2e-heavy.mjs` (26 PASS): alur penuh — mention + streaming, tool call → approval → kartu tool, rating + statistik, pin, voting, edit, branch, A/B dialog, rantai 3 langkah, dokumen upload/hapus, peserta ruang, /slash, offline → antrean → terkirim, ekspor Markdown, PIN + rate limit.
- `frontend-heavy-stress.mjs` (16 PASS): render 3000 pesan ±6–6,8 dtk, long task terburuk ±53–62 ms saat scroll+polling, ketik 15 karakter ±1,5–2,9 dtk, 50 ruang (ganti ruang ±165–192 ms), pesan 20.000 karakter, tabel Markdown tidak crash, kode >20.000 karakter tampil tanpa highlight, dialog A/B tanpa overflow 360/768/1440 px, emulasi iPhone 13.
- `frontend-a11y-heavy.mjs` (16 PASS): axe di 5 permukaan × 2 tema + keyboard (Tab, fokus terlihat, Enter, aria-live, Esc + fokus kembali), label rating.
- `frontend-visual-heavy.mjs` (8 baseline baru): dialog A/B, panel Rantai, banner offline, kartu rating — terang + gelap, stabil 0,000%.

### Bug ditemukan + diperbaiki

- Kontras warna (axe serious): `.eyebrow`/`.field-hint`/placeholder memakai warna tetap yang gagal di tema gelap (2,79:1) → `var(--muted)`; `.danger-text` → `var(--red)`; `.typing-status` terang 3,44:1 → `var(--muted)`; tombol utama tema gelap teks putih di atas hijau terang (2,12:1) → teks gelap. Baseline visual lama diperbarui mengikuti warna baru.
- `tests/live-e2e.mjs` masih mengharapkan edit pesan = 200; perilaku sekarang 202 + regenerasi — ekspektasi diperbarui (bukan bug produk).

### Tidak bisa diuji (jujur)

- Firefox/WebKit: unduhan browser diblokir runtime (403) — cross-browser hanya Chromium multi-viewport + emulasi iPhone 13.
- Timeout approval 180 detik asli diuji lewat var yang diperpendek (jalur kode sama).
- `frontend-perf.mjs`: ukuran bundle JS+CSS 349,79 KB membulat 350 → gagal ambang `< 350 KB` (sudah di ambang sejak fitur depth3, bukan dari perubahan ini). **Teratasi di v1.9.0**: code splitting menurunkan muatan awal menjadi 229 KB dan ambang kini diterapkan pada muatan awal — tes lulus (lihat bagian gelombang 3 di atas).

## Audit frontend putaran 4 — 6 skill (30 Nov 2026)

Dijalankan satu-persatu: svelte-code-writer (autofixer `@sveltejs/mcp`, 36 file), svelte-core-bestpractices, sveltekit-advanced, sveltekit-data, cursor-web-app-optimization, ui-ux-tester (E2E Chromium).

### Temuan + perbaikan

- **Service worker (sveltekit-advanced):** (1) `/api/events` (SSE) ikut dicegat `networkFirst` → `cache.put` pada aliran yang tidak pernah selesai; kini dilewati sepenuhnya. (2) Aset nama tetap (`style.css`, ikon, avatar) dilayani `cacheFirst` dengan versi cache manual — perubahan CSS tidak pernah sampai ke pengguna lama; kini `cacheFirst` hanya untuk `/_app/immutable/` (ber-hash), aset nama tetap `networkFirst` (revalidasi ETag, fallback cache offline), `CACHE` naik ke `musehood-v3`.
- **Aksesibilitas titik kesehatan (ui-ux-tester):** status kursi hanya lewat warna titik; `aria-label` tombol kursi di `SeatStrip` kini menyertakan `seatHealthTitle(seat)`; titik dekoratif di `SeatStrip`/`SeatInfoDialog` diberi `aria-hidden` (status sudah ada sebagai teks di dialog).
- **Suite E2E basi terhadap fitur PIN + titik kesehatan:** ekspektasi teks `Hadir 8/8` (46 titik di 22 file) diganti regex `\d+/8` (presence kini = kesehatan provider, `health.go`); `getByRole('link')` untuk unduhan cadangan/ekspor diganti `button` (unduhan kini fetch berheader `X-Page-Session`); baseline visual `login-pin` diperbarui (teks petunjuk login berubah: "Halaman terkunci lagi setiap dimuat ulang").

### Dinilai disengaja / bersih

- Autofixer: 1 `issue` (`messages` tanpa `$state` di `+page.svelte`) = false positive terverifikasi (referensi DOM `bind:this`, hanya dibaca imperatif); semua `suggestions` (`bind:this`, assignment di `$effect` berpenjaga non-reaktif, `Set` polos di `chat.svelte.ts`) sudah dinilai disengaja di putaran 1–3.
- Tanpa sintaks legacy (`on:`, `export let`, `$:`, `<slot>`, `class:`), semua `#each` berkey, `$state.raw` untuk respons API, 18 `$effect` semua kategori sah (lazy loader, timer, highlight async, sinkronisasi draft, scroll).
- sveltekit-data sebagian besar tidak berlaku (SPA murni `ssr=false`, tanpa `load`/form actions); lapisan `api()` konsisten memasang `X-Page-Session`, hanya 2 `fetch(` langsung (keduanya di `SettingsBackup`, sudah berheader sesi).
- cursor-web-app-optimization: TS `strict`, `loading="lazy"` pada gambar chat, code splitting (±229 KB awal), skeleton + `prefers-reduced-motion`, meta lengkap. Nama file PascalCase dipertahankan (konvensi existing); Tailwind/Shadcn/Paraglide tidak dipakai.

### Hasil

- `svelte-check` 0 error / 1 warning (false positive terdokumentasi); unit 81/81; component 47/47.
- E2E: utama 21, pengaturan 20, a11y 19, visual 12, pin-lock 11 — semua PASS.
- Deploy: binary dibangun ulang (cadangan `musehood-go.bak-auditfe-*`), lokal + tunnel 200, `sw.js` v3 terlayani.

## Kelanjutan loop agen (30 Nov 2026)

Perintah Arman: skenario kursi harus berjalan semestinya dan tuntas seperti AI agent lain. Perbandingan loop dengan opencode (`packages/core/src/session/runner/llm.ts`) + oh-my-pi (`packages/agent/src/agent-loop.ts`) menemukan tiga celah: `finish_reason` tidak pernah dibaca (balasan terpotong batas token mengakhiri tugas diam-diam), balasan kosong tidak dicoba ulang, dan model yang berhenti di tengah tugas sambil mengumumkan langkah berikutnya tidak didorong melanjutkan.

Perbaikan (`tools.go`, `depth2_gateway.go`): (1) jalur native membaca `finish_reason` (stream + non-stream); `length` → prompt kelanjutan sintetik (pola CONTINUE_AFTER_OUTPUT_LIMIT opencode, maks 2), tool call yang ikut terpotong tidak dijalankan (pola oh-my-pi); (2) balasan kosong tanpa error dicoba sekali lagi di jalur native maupun teks (termasuk error "tidak berisi teks" dari parser); (3) dorongan kelanjutan terbatas (maks 2) bila model sudah memakai tool lalu berhenti sambil mengumumkan langkah berikutnya (`announcesContinuation`, frasa niat ID/EN, bukan bila teks menandai selesai) — berlaku di jalur native + teks, tetap di dalam batas `maxToolRounds`.

**6 tes baru** di `loop_continuation_test.go` (512 → **517 fungsi tes** `internal/musehood` terdaftar): detektor niat lanjut, kelanjutan `length` native streaming, tool terpotong tidak dijalankan, retry kosong native, retry kosong jalur teks, dorongan kelanjutan jalur teks. Suite Go penuh hijau, `govulncheck` 0. Uji skenario produksi VM (kursi Plamo rs native): koding prima multi-step, campuran ≥3 tool, CSV, faktorial 10!/15!, memori simpan→ambil — semua tuntas satu balasan sebelum dan sesudah perbaikan (tanpa regresi). Kursi cmc (Deepseek/GLM/Opus/Argon/Fable) tidak bisa diuji ulang: akun Command Code kehabisan kredit ("Insufficient credits for Command Code", terverifikasi dari error gateway) — batas akun, bukan kode.

## Cek mendalam fitur nyata (30 Nov 2026)

Perintah Arman 30 Nov 08:49: cek lebih dalam apakah semua fitur benar-benar bekerja (bukan hanya tes hijau). Metode: eksekusi nyata 115 tool bawaan lewat jalur produksi `runTool` tanpa mock jaringan (`deepcheck_real_test.go`, hanya jalan dengan `DEEPCHECK=1` karena memakai jaringan/Chromium nyata), cek API produksi live (state/tools/SSE/backup/settings nested/template/ruang/jadwal/health provider + kursi), skenario kursi nyata memakai provider **hc** (fetch /models segar: 21 model; dites satu-satu: 9 lolos chat — `auto`, `DeepSeek-V4.1-Flash`, `Qwen3.8-Flash-Next`, `sensenova-6.8-flash-lite`, `spark-x2.5`, `step-5-preview`, `stepaudio-2.5-chat`, `hy4`, `kimi-k3` — sisanya timeout/500-no-channel/404 termasuk model audio/embedding non-chat), PIN lock + backup/restore di instance terpisah, dan rantai (paralel + kondisi) live. **Dua bug kode ditemukan + diperbaiki**: (1) tool browser gagal memuat halaman apa pun di belakang proxy egress berkredensial — Chromium menolak URL proxy ber-userinfo (`ERR_NO_SUPPORTED_PROXIES`) dan `screenshot_url` bahkan tanpa argumen proxy; diperbaiki dengan proxy penerus lokal (CONNECT + HTTP polos, menambahkan `Proxy-Authorization`) + jalur CDP untuk screenshot/DOM + handler `Fetch.authRequired` sebagai cadangan; (2) hasil `test-models` menyamarkan error gateway asli menjadi pesan "izin penyimpanan lokal" yang menyesatkan; kini error asli ditampilkan terpotong 300 karakter. Tes regresi: `deepcheck_regression_test.go` (3 tes). Suite Go penuh hijau, `govulncheck` 0, `go vet`/`gofmt` bersih. Batas eksternal saat cek: kursi cmc kehabisan kredit Command Code, agentrouter upstream mati (content-blocked), xingchi menolak klien non-koding (403), model cm butuh bentuk Anthropic Messages, `tesseract`/`espeak-ng` hilang sesudah VM terganti (tool memberi pesan instalasi), MyMemory/YouTube 429.

## Penyelarasan sistem skill (30 Nov 2026)

Perintah Arman 30 Nov 10:08: samakan skill agar berjalan tuntas seperti AI agent lain. Temuan awal: 430 skill terpasang terdeteksi untuk UI, tetapi model tidak pernah melihatnya — hanya skill yang diaktifkan manual per kursi yang disisipkan ke system prompt, badannya dipotong 6.000 karakter saat parse (langkah akhir skill panjang hilang), dan tidak ada tool untuk memuat skill. Uji nyata sebelum perbaikan: kursi Plamo diminta memakai skill uji multi-langkah — hanya menemukan `manage_skill`, mencari-cari lewat shell, habis 12 putaran, tugas tidak tuntas. Perbaikan mengikuti pola progressive disclosure OpenCode/pi: katalog `<available_skills>` (nama + deskripsi, diurutkan relevansi terhadap permintaan, maks 40 entri, skill aktif ditandai) di system prompt; tool baru `skill` (tool ke-116) memuat badan utuh maks 30.000 karakter dibungkus `<skill_content>` tanpa batas hasil tool 4.000; badan skill tidak lagi dipotong saat parse (pemotongan 6.000 hanya saat injeksi system prompt); cache skill dibatalkan saat skill dibuat/diubah/dipensiunkan. Tes regresi: `skills_catalog_test.go` (4 tes). Uji nyata sesudah: kursi Plamo (rs native) dan kursi sementara `hc/DeepSeek-V4.1-Flash` (dihapus sesudah uji) sama-sama memuat skill uji (9.301 karakter, langkah akhir di luar batas lama) dan menuntaskan semua langkah dalam satu balasan (file + `run_code` 17×19=323 + laporan berkode terverifikasi). Percobaan pertama kursi hc gagal timeout gateway hc (eksternal), percobaan kedua tuntas. Suite Go penuh hijau (**526 fungsi tes** `internal/musehood` + 5 `main`), `govulncheck` 0, `gofmt`/`go vet` bersih. Deploy VM saja (cadangan `musehood-go.bak-20261130-skillalign-pre`), tanpa rilis baru, VPS tidak disentuh.

## Penyelarasan MCP + fitur agent (30 Nov 2026)

Perintah Arman 30 Nov 10:42: cek lebih dalam dukungan MCP dan fitur agent lain, samakan dengan opencode/oh-my-pi. **MCP**: client stdio sudah ada (tools/list+call, persetujuan pemilik), tetapi celah nyata vs opencode: `inputSchema` server dibuang (definisi native memakai skema generik `{arg}`), tidak ada transport remote, tidak ada `disabled`/timeout per server/`cwd`, pagination `nextCursor` diabaikan, dan resources/prompts tidak diekspos. Perbaikan (`mcp.go`): `inputSchema` ikut ke `GET /api/tools`, definisi native `tools[]`, dan baris instruksi teks (nama properti); transport **remote streamable HTTP** (POST JSON-RPC, respons JSON/SSE, `Mcp-Session-Id`, header statis — nilai header tidak pernah tampil, dikosongkan di backup/state seperti env); `disabled`, `timeoutSec` (maks 600), `cwd`; pagination tools/list; pseudo-tool resources/prompts (`mcp_<srv>_list_resources`/`_read_resource`/`_list_prompts`/`_get_prompt`) bila server mengiklankan kapabilitasnya. **Fitur agent lain**: subagent (`spawn_subagent`/`check_subagent` + `hub_delegate`), todo, LSP, formatter, snapshot/rewind, ekspor chat, kompaksi konteks (ringkasan + 40 pesan terakhir), dan mode izin per tool (allow/prompt/deny + plan mode) sudah ada dan bekerja. Yang ditambahkan: **@file** (token `@<berkas>` yang cocok dengan berkas sandbox diperluas isinya ke pesan; mention kursi tidak disentuh), **!cmd** (pesan diawali `!` menjalankan allowlist shell yang sama dengan `allowlist_shell`, keluarannya dilampirkan), **slash command** (`/<nama-template> <teks>` menjalankan template diskusi), dan **hooks tool** (`settings.toolHooks`: peristiwa webhook `tool.pre`/`tool.post` di sekitar setiap panggilan tool). Tidak diterapkan (jujur): sampling/roots/OAuth MCP, plugin lokal ala TUI, dan hashline edit — tidak cocok untuk arsitektur chat multi-kursi. Tes regresi: `mcp_align_test.go` (5 tes: remote HTTP + pagination + resources/prompts, skema native + disabled + header tidak bocor, @file/!cmd, slash template, hooks webhook). Uji nyata produksi: server MCP uji stdio (tool `hitung` + resource `uji://data`) dikonfigurasi via API, kursi Deepseek (`hc/DeepSeek-V4.1-Flash`) memanggil `mcp_uji_hitung` 17+25 → `HASIL-HITUNG:42` dan `mcp_uji_read_resource` → `DATA-UJI-777` dalam satu balasan (persetujuan pemilik via API); server uji dihapus sesudahnya.

**Provider cmc dihapus (30 Nov 2026, perintah Arman)**: custom provider `cmc` (jembatan CLI Command Code, prov-3c273492114b28e6) dihapus dari produksi VM karena akun Command Code kehabisan kredit; provider `cm` (API) tetap ada. Kursi yang memakai `cmc/*` dialihkan ke model hc yang lolos tes 30 Nov: Deepseek → `hc/DeepSeek-V4.1-Flash`, GLM → `hc/Qwen3.8-Flash-Next`, Opus → `hc/kimi-k3`, Argon → `hc/auto`, Fable → `hc/spark-x2.5`. Plamo (rs) dan Muse (antrean) tidak diubah. Deploy VM saja (cadangan `musehood-go.bak-20261130-mcpalign-pre`), tanpa rilis baru, VPS tidak disentuh.

## Jembatan free-pi (30 Nov 2026)

Perintah Arman 30 Nov 11:12: buatkan bridge free-pi-cli ke custom provider baru. Temuan: free-pi-cli v0.6.28 hanya punya TUI — wrapper tidak mengenali `--print`/headless (argumen selain `--help`/`--version` diteruskan ke aplikasi TUI), jadi jalur non-interaktif yang sah adalah otomasi PTY: jembatan lokal `~/workspace/free-pi-proxy/proxy.py` (systemd `free-pi-proxy.service`, 127.0.0.1:7198, pola commandcode-proxy) menjalankan TUI lewat PTY di folder sandbox khusus, mengirim satu prompt gabungan berinstruksi non-agen (teks saja, tool internal free-pi tidak dipakai), lalu membaca jawaban akhir dari file sesi JSONL `~/.free-pi/agent/sessions/**` (pesan assistant terakhir ber-`stopReason` stop/end_turn; file sesi uji dibersihkan sesudahnya). Satu proses CLI pada satu waktu (lock). `GET /v1/models` mengembalikan `particle` (Particle-1, model yang tertera di sesi). Provider terdaftar di produksi VM via API: **free-pi** (prov-77b137c375dd665c, alias `fp`, baseUrl `http://127.0.0.1:7198/v1`, protokol openai, key lokal dummy). Tes nyata: `test-models` OK (reply "OK", 12,3 dtk); skenario kursi sementara `fp/particle` (dihapus sesudah uji) — koding prima tuntas satu balasan (file `prima.py` ditulis via tool, output `[2, 3, 5, 7, 11, 13, 17, 19, 23, 29]` dilaporkan; kursi mencatat jujur bahwa verifikasi eksekusi berjalan pada kode identik di sandbox Python-nya). Batasan jujur: free-pi menampilkan iklan dan boleh melatih data (syarat layanan yang disetujui Arman saat login GitHub @afman42, 4.000 credits) — jangan kirim data sensitif lewat jembatan ini; latensi per balasan ±10–60 dtk (start TUI + inferensi); hanya satu model (`particle`); streaming tidak didukung jembatan (balasan JSON polos, tetap diurai gateway). Unit masuk `restore-units.sh`. Tanpa rilis baru, VPS tidak disentuh.

## Ronde tes menyeluruh + provider nonaktif + pemulihan yatim (30 Nov 2026)

Perintah Arman 30 Nov 10:58: tes backend + frontend banyak, semua skenario dijalankan dan dites, lalu update. **Backend**: suite Go penuh hijau (**534 fungsi tes** `internal/musehood` + 5 `main`), `go vet`/`gofmt` bersih, `govulncheck` 0, 23 benchmark jalan, fuzz singkat bersih (`FuzzParseToolBlock` 36.634 exec + `FuzzRepairLooseJSON` 29.383 exec, tanpa panic). **Frontend**: svelte-check 0 error; unit 83 + component 48 lulus; semua suite browser lulus (E2E 21, health 10, pin-lock 11, actions 10, chains 10, depth 23, depth-settings 10, settings 20, a11y 19+18+16+11, perf 34, buttons-perf 10, visual 12+8+8, e2e-heavy 26, heavy3 6, heavy-stress 16, heavy2-stress 18, live-e2e 49). Satu kegagalan awal adalah tes basi: `frontend-heavy2-stress` mengharap 115 pemilih kebijakan padahal tool kini 116 — tes diperbarui ke 116 dan lulus 18/18. `binary.test.mjs` tidak bisa jalan di VM ini karena port bawaan 3001 dipakai produksi (tercakup live-e2e).

**Dua perbaikan kode ronde ini**: (1) **Flag `disabled` untuk provider** (`provider_disabled_test.go`): provider bisa dinonaktifkan tanpa dihapus — dilewati cek kesehatan otomatis dan resolusi alias/model kursi, tidak bisa dijadikan provider aktif, dan provider aktif tidak bisa dinonaktifkan; API key tetap tersimpan; UI Pengaturan punya tombol Nonaktifkan/Aktifkan Kembali + badge Nonaktif. Dipakai untuk menonaktifkan provider **xingchiapi** (alias `as`, prov-ee4d61e30f015c19) atas perintah Arman — model satu-satunya `gpt-6-astra` terblokir (Musehood Go 403 `client_not_allowed`, hanya klien koding yang diizinkan upstream; via pi 403 `billing_error`, grup key belum bersaldo untuk model itu). (2) **Pemulihan pekerjaan yatim** (`orphan_recovery_test.go`): pesan kursi `typing`/`waiting` dan job `processing`/`waiting` yang terbaca saat data dimuat kini ditandai `error` ("Balasan terhenti karena server dimulai ulang.") — sebelumnya pesan menggantung berstatus typing selamanya sesudah service di-restart di tengah balasan (terjadi nyata saat rotasi tunnel me-restart service). Provider **htfxid** (alias `ht`) dijadikan provider aktif atas perintah Arman; model di-fetch segar (11 model) dan dites: 10 lolos (`grok-4.6`, `hy4-flash-free`, `deepseek-v4-flash-0731`, `grok-4.6-liberated`, `grok-4.5`, `glm-5.3-flash`, `grok-4.5-liberated`, `grok-4.7`, `deepseek-v4.1-flash-1017` lambat 63 dtk, `grok-4.7-liberated`), `minimax-m2.7` gagal HTTP 400 upstream.

**Skenario nyata produksi** (semua tuntas satu balasan kecuali dicatat): Plamo (rs native) — prima multi-step ✓, faktorial 10!/15! ✓, CSV urut+total ✓, riset web ✓, memori simpan→ambil ✓, skill multi-langkah via tool `skill` ✓ (skill uji 6.569 karakter, langkah akhir tercapai), campuran ≥3 tool ✗ (timeout gateway rs berulang — batas eksternal; skenario yang sama tuntas di Deepseek). Deepseek (hc) — prima ✓, MCP hitung+resource ✓, campuran ≥3 tool ✓, hub delegasi ke Plamo ✓ (hasil 42). Spot-check kursi hc: GLM ✓, Argon ✓, Fable ✓ (menjawab tanpa tool), Opus ✓ pada percobaan kedua (percobaan pertama berhenti sesudah `write_file` — perilaku model). @file ✓, slash command ✓, !cmd ✓ (keluaran terlampir ke pesan pemilik). Chain workflow: fan-out paralel ✓, kondisi `contains:` ✓, batal-saat-gagal ✓, konfigurasi retry diterima ✓ — lulus bersih 3 langkah terhalang restart service (rotasi tunnel) + timeout provider di tengah jalan (lingkungan, bukan kode). MaxToolRounds: batas 2 → tugas selesai dalam batas; batas 1 → berhenti sesudah 1 putaran tool + catatan jujur batas tercapai, pengaturan dikembalikan ke bawaan sesudah uji. Artefak uji (server MCP uji, template, chain, skill uji, berkas sandbox uji) dibersihkan sesudahnya. Deploy VM saja (cadangan `musehood-go.bak-20261130-fulltest-pre` + `musehood-go.bak-20261130-orphanfix-pre`), lokal + tunnel 200, tanpa rilis baru, VPS tidak disentuh.

Dirilis sebagai **v1.12.6** (30 Nov 2026) bersama penyelarasan skill (katalog `<available_skills>` + tool `skill`) dan MCP (remote streamable HTTP, skema native, resources/prompts) sesudah v1.12.5; produksi VM dan VPS diperbarui dari binary rilis.

## Ronde skill copybook + ui-ux-pro-max (30 Nov 2026)

Perintah Arman 30 Nov 15:48: jalankan satu-persatu skill design-tips, launch-tips, long-run-tips, model-tips, review-tips, writing-tips, lalu ui-ux-pro-max. Temuan yang jelas+aman diperbaiki; sisanya dicatat sebagai opsi di `docs/ui-audit.md`, `docs/launch-checks.md`, `docs/agent-perf-audit.md`, `docs/model-review.md`, `docs/first-principles.md`. Dua file referensi skill (good-css, setup-review model) gagal pemeriksaan keamanan runtime — instruksinya tidak diikuti; tinjauan dilakukan langsung dari kode/keadaan produksi.

**Perbaikan**: (1) CSS — target sentuh tombol aksi komposer ≥44px di perangkat sentuh + angka tabular pada jam pesan/status mengetik. (2) Cookie sesi kini membawa flag `Secure` hanya saat HTTPS (TLS langsung atau `X-Forwarded-Proto: https`) agar login HTTP lokal tidak rusak — tes regresi `TestAPICookieSecureOnlyOnHTTPS`. (3) Kode mati `executeCodeDirect` (wrapper tanpa pemanggil, staticcheck U1000) dihapus. (4) `AGENTS.md` repo baru: aturan menulis Orwell (diparasafrase) + aturan pesan commit/laporan.

**Hasil tes**: suite Go penuh hijau (397 dtk) + vet/gofmt bersih; svelte-check 0 error; E2E mobile-ui 11 PASS, visual 12 PASS, mobile-input 15 PASS. Kontras teks terverifikasi hitung ≥4,5:1 terang+gelap. Deploy VM saja (cadangan `musehood-go.bak-20261130-copybook-pre`), lokal + tunnel 200, tanpa rilis baru, VPS tidak disentuh.

## Harness Book 1 (30 Nov 2026)

Perintah Arman 30 Nov 17:18: pelajari Book 1 *Harness Engineering: A Design Guide to Claude Code* (wquguru/harness-books) dan implementasikan pelajarannya. Peta 10 prinsip ke kode ada di `docs/harness-book1.md`. Yang sudah kuat: model sebagai komponen tidak stabil (circuit breaker, health, fallback, pemulihan yatim), query loop dengan semantik berhenti berbeda, tool terkelola (allow/prompt/deny, persetujuan pemilik, sandbox, log audit), pemulihan yang mengutamakan kelanjutan, multi-agent dengan peran terpisah. Tiga celah nyata ditutup (`harness_book1.go`): (1) **pemulihan reaktif prompt-too-long** — error konteks-terlalu-panjang dari provider kini memotong riwayat ke sistem + 8 pesan terakhir dan mencoba sekali lagi (loop teks dan native; satu percobaan, anti-loop); sebelumnya error itu langsung menggagalkan balasan. (2) **Budget konteks sebelum kirim** — `applyContextBudget` menegakkan batas 100.000 karakter pada riwayat di `gatewayMessages` (pesan non-sistem tertua dibuang; sistem + 10 terakhir selalu utuh). (3) **Circuit breaker kompaksi** — 3 kegagalan ringkasan berurutan menghentikan kompaksi otomatis untuk ruang itu sampai ringkasan berhasil lagi. Ditambah **gerbang verifikasi runtime** (bab 7): balasan yang menulis file kode tanpa menjalankan tool verifikasi apa pun mendapat satu dorongan verifikasi sebelum ditutup (file teks tidak memicu). Institusi harness ditulis di `AGENTS.md`. Tes regresi: `harness_book1_test.go` (6 tes). Satu kegagalan awal suite adalah tes lama `TestChatWithToolsFlow` yang mock-nya menolak prompt verifikasi untuk penulisan `.txt` — desain gerbang dipersempit ke file kode saja dan tes lulus tanpa diubah. Suite Go penuh hijau + vet/gofmt bersih. Deploy VM saja, tanpa rilis baru, VPS tidak disentuh.

## Harness Book 1 — 5 opsi lanjutan (30 Nov 2026)

Tes regresi di `internal/musehood/harness_book1_ext_test.go` (6 tes):

- `TestTurnStateRecordTool` — state mencatat tool, file kode yang
  diubah (tanpa duplikat), dan status verifikasi OK/gagal.
- `TestEstimateTokensAndTrimToTokenBudget` — estimasi token dan
  pemangkasan per lapisan dengan penanda jujur, aman UTF-8.
- `TestReactiveCompactHistory` — ringkasan berhasil (sistem +
  ringkasan + 10 terakhir), fallback potong bila ringkas gagal/kosong,
  riwayat pendek tidak memanggil summarize.
- `TestAppendVerificationNote` — catatan jujur hanya untuk kode tanpa
  verifikasi, tidak digandakan.
- `TestCancelSubagentsOfLocked` — abort induk membatalkan konteks +
  menandai error pekerjaan anak, pekerjaan selesai/ruang lain utuh,
  panggilan kedua 0.
- `TestVerificationPhasePromptNamesFiles` — prompt fase verifikasi
  menyebut file yang diubah.

## Harness Book 2 (30 Nov 2026)

Book 2 (wquguru/harness-books) dibaca dan dipetakan ke Musehood Go;
peta lengkap di `docs/harness-book2.md`. Yang ditambah dari sisi
Codex: penanda fragmen konteks (`<context-fragment source=...
precedence=...>`) untuk lapisan memory/skills/role-preset/documents/
tools/skill-catalog/room-mode di `prompts.go`; peristiwa siklus
hidup hook `message.submit` (pesan pemilik diterima) dan
`message.error` (balasan kursi berakhir error) melengkapi
`message.completed`; tool baru `wait_subagent` (tool ke-117, timeout
5–300 detik dijepit, bawaan 60) sebagai padanan `wait_agent`;
fingerprint skill (12 hex pertama SHA-256 badan) di `skillDef`.
Tes regresi `harness_book2_test.go` (4 tes) lulus. Suite Go penuh
hijau (235 dtk) sesudah dua tes lama diperbarui: jumlah tool 116→117
(`heavy2_security_test.go`, `tests8_contract_api_test.go`, kasus
sapuan `heavy_tools_test.go`, `tests/frontend-heavy2-stress.mjs`) dan
`TestWebhookOnCompleted` kini melewati peristiwa `message.submit`
yang datang lebih dulu. `go vet`/`gofmt` bersih. Deploy VM saja
(cadangan `musehood-go.bak-20261130-book2-pre`), lokal + tunnel 200,
`/api/tools` melaporkan 117 tool bawaan. Tanpa rilis baru, VPS tidak
disentuh.

## Harness Book 2 — 4 opsi lanjutan (30 Nov 2026)

Empat opsi lanjutan Book 2 dikerjakan atas perintah Arman dengan
syarat fitur berjalan sempurna; peta di `docs/harness-book2.md`.
Kode baru di `internal/musehood/harness_book2_ext.go`:

1. **Rollout persisten per balasan** — `rolloutRecord` dibangun dari
   `turnState` di semua titik kembali loop (teks + native + cache
   hit), disimpan di `message.Rollout`/`workerReply.Rollout` (detail
   tool tetap di `message.ToolCalls`, tidak diduplikasi). API
   `GET /api/rollout?messageId=` (rollout + toolCalls + teks replay;
   404 jujur bila pesan/rollout tidak ada) dan `GET /api/rollouts`
   (maks 200). Replay = membaca ulang catatan, bukan menjalankan
   ulang tool. Balasan error tidak punya rollout (disengaja). Kartu
   `<details>` rollout di `MessageBubble`.
2. **Aturan awalan perintah shell** — `settings.ShellRules`
   (`{prefix, decision}`, maks 100, divalidasi; awalan dinormalkan,
   maks 200 karakter). Cocok per token utuh (token pertama via
   `filepath.Base`); deny menang; awalan terpanjang menang di antara
   allow/prompt; seri → prompt; tanpa cocok → prompt (perilaku lama
   utuh). `allow` hanya melewati persetujuan untuk perintah sederhana
   (tanpa `;|&><` + backtick + `$()`/newline dan bukan
   dangerousCode), selain itu jatuh ke prompt. Keputusan allow/deny
   dicatat di log. UI textarea `awalan=keputusan` di SettingsOmp.
3. **`send_input`** (tool ke-118) — JSON `{id, input, interrupt}`,
   bungkus `{"arg":...}`, atau teks (baris 1 id, baris 2 opsional
   `interrupt:true`). Hanya ruang subagent; input maks 4.000
   karakter. Pekerjaan berjalan + interrupt=false → antre di
   `room.PendingInputs` (maks 10), dimulai dari `completeJobLocked`;
   interrupt=true → `cancelJobLocked` (konteks dibatalkan, pesan
   error jujur) lalu pekerjaan lanjutan baru; ruang idle → pekerjaan
   baru langsung.
4. **Verifikasi lintas-kursi** — `settings.CrossVerifyEnabled`
   (`nil` = nyala) + `settings.VerifierSeat` (divalidasi: kosong
   atau kode kursi ada). Jalan di goroutine `runLocked` sesudah
   autoReview, di luar mutex, hanya balasan gateway dengan
   `Rollout.WroteCode`. Urutan kursi pemeriksa: VerifierSeat →
   ReviewerSeat → integratorSeat; harus gateway dan ≠ penulis.
   Pemeriksa menjalankan `chatWithTools` penuh (tanpa stream) dengan
   prompt `crossVerifyPrompt` (wajib awalan `PUTUSAN: OK`/`GAGAL`).
   Hasil di `rollout.crossVerify` + catatan di teks balasan; tidak
   tersedia → verdict `unavailable` + catatan jujur; error →
   `error` + catatan jujur. Tanpa rekursi (panggilan langsung
   melewati `runLocked`).

Jumlah tool 117→118 (`heavy2_security_test.go`,
`tests8_contract_api_test.go`, kasus sapuan `heavy_tools_test.go`,
`tests/frontend-heavy2-stress.mjs`). Tes regresi
`harness_book2_ext_test.go` (6 tes) lulus. Suite Go penuh hijau
(239 dtk), `go vet`/`gofmt` bersih, svelte-check 0 error, unit 83,
component 48.

Skenario kursi nyata di produksi (pengaturan uji dikembalikan sesudah
uji: `verifierSeat` dikosongkan, `shellRules` dikosongkan):

- Deepseek menulis + menjalankan `prima_ds.py` (keluaran
  `[2, 3, 5, 7, 11, 13, 17, 19, 23, 29]`, persetujuan pemilik via
  API untuk `python3 prima_ds.py`); GLM (M02, verifierSeat uji)
  memverifikasi lintas-kursi: verdict `ok` (read_file + run_code,
  ringkasan "PUTUSAN: OK"), catatan ditempel di balasan; rollout
  tercatat (5 putaran, wroteCode/verified/verifyOk true, durasi
  224187 ms) dan terbaca lewat `GET /api/rollout` + `/api/rollouts`.
- Aturan shell: `echo halo-aturan-shell` jalan tanpa persetujuan
  (log "diizinkan tanpa persetujuan (allow awalan \"echo\")");
  `rm -rf /tmp/folder-uji-tidak-ada` ditolak aturan (log "ditolak
  (deny awalan \"rm\")") — putaran lanjutan kursi kena timeout
  gateway hc (eksternal), penolakan aturan sudah tercatat.
- `send_input`: Deepseek merangkai spawn_subagent (seat:M02) →
  send_input interrupt:true (pekerjaan lama dibatalkan, pekerjaan
  baru jalan) → wait_subagent; terbukti di tool-log. Isi hasil anak
  GLM berupa kerangka review (perilaku peran Peninjau), bukan puisi —
  mekanisme benar, isi tugas tidak sesuai harapan.
- Percobaan Plamo (rs) kena timeout gateway rs dan satu percobaan
  Deepseek terpotong restart layanan (pemulihan yatim menandai
  error jujur) — keduanya eksternal, bukan regresi.

Bug ditemukan + diperbaiki saat verifikasi: banner pertanyaan
(`.approval-banner`) menyusut saat ruang vertikal sempit tetapi
isinya meluber menimpa composer sehingga tombol "Kirim jawaban"
tidak bisa diklik (suite `frontend-heavy2-stress` gagal konsisten;
bug lama dari fix mobile 30 Nov 14:44, bukan dari perubahan ini).
Fix: `overflow-y:auto` pada banner + `flex-shrink:0` pada
`.question-options`/`.question-free`. Sesudah fix: heavy2-stress
18/18, mobile-ui 11, mobile-input 15, e2e 21, e2e-settings 20,
a11y-heavy 16, perf 34 lulus; baseline visual diperbarui (baris
rollout + field pengaturan baru) lalu visual 12 + heavy2-visual 8
lulus.

Deploy VM saja (cadangan `musehood-go.bak-20261130-book2ext-pre`),
lokal + tunnel 200, `/api/tools` melaporkan 118 tool bawaan
termasuk `send_input`. Tanpa rilis baru, VPS tidak disentuh.

## Render Markdown sintaks dasar lengkap (30 Nov 2026)

Keluhan Arman dari ruang Coding (VPS): ada Markdown yang belum
ter-render. Pemeriksaan pesan ruang Coding menemukan tabel GFM
dipakai tiga kali dan daftar bersarang empat kali; parser lama tidak
punya tabel sama sekali (tampil sebagai teks pipa) dan memecah daftar
bersarang jadi blok terpisah sehingga penomoran mulai ulang.

Parser (`frontend/src/lib/markdown.ts`) kini mendukung semua sintaks
dasar: heading ATX + setext, bold/italic/bold+italic/strike
(termasuk `__` dan `___`), kode inline (termasuk backtick ganda),
blok kode fence ``` / ~~~ + indentasi 4 spasi, blockquote termasuk
kelanjutan malas, daftar ul/ol bersarang + checkbox + nomor awal,
tabel GFM (perataan, pipa ter-escape, pipa di dalam kode), tautan
(judul opsional, teks berformat, kurung seimbang di URL), gambar,
autolink `<url>`, URL polos, `www.`, email, garis horizontal
termasuk bentuk berjarak, dan escape. HTML mentah tetap teks;
skema tautan/gambar berbahaya tetap ditolak.

Bukti: unit frontend 101 lulus (18 tes Markdown baru), komponen 51
lulus (3 tes render baru: tabel, daftar bersarang + checkbox,
gambar + autolink + setext), `svelte-check` 0 error, E2E baru
`tests/frontend-e2e-markdown.mjs` 11 PASS (pesan berisi semua
sintaks dikirim lewat komposer, DOM diperiksa, screenshot di
`/tmp/md-e2e.png`). Regresi: e2e 21 PASS, mobile-ui 26 PASS,
visual 12 PASS (satu kegagalan pertama pada baseline log tool
0,179% adalah flake lama angka durasi; lulus pada jalan ulang).
Parser dijalankan atas 25 pesan terakhir ruang Coding: 3 tabel
terdeteksi, 4 item bersub-blok, nol sisa sintaks tabel di paragraf.

Deploy VM saja (cadangan `musehood-go.bak-20261130-markdown-pre`),
tanpa rilis baru, VPS tidak disentuh.

## Ratchet (ossrules, 30 Nov 2026)

Baseline hanya boleh membaik; nilai ada di `scripts/ratchet-baseline.txt`
(coverage backend ≥ 81,8%; file Go >1.900 baris hanya yang tercatat dan
tidak boleh bertambah baris — sejak refactor 4 Des 2026 tidak ada file
di atas 1.900 baris, entri file di baseline kosong; lihat
`docs/refactor-2026-12-04.md`).
Periksa dengan `bash scripts/ratchet.sh` (baris file) atau
`bash scripts/ratchet.sh coverage.txt` (tambah coverage dari keluaran
`go tool cover -func=cover.out > coverage.txt`; profil mentah
`-coverprofile` tidak punya baris `total:` dan akan ditolak). Skrip exit 1 bila memburuk. Workflow GitHub
`.github/workflows/ratchet.yml` menjalankan pemeriksaan baris file pada
tiap push/PR. Aturan lengkap di `AGENTS.md` bagian "Ratchet".

## Rilis v1.12.7 (30 Nov 2026)

Dirilis sebagai **v1.12.7** (30 Nov 2026), merangkum pekerjaan sesudah
v1.12.6: UI mobile ringkas + perbaikan fokus input, `run_tests`
fallback berjenjang, Harness Book 1 + 5 opsi lanjutan, Harness
Book 2 + 4 opsi lanjutan (rollout, aturan awalan shell, `send_input`,
verifikasi lintas-kursi; 118 tool), render Markdown sintaks dasar
lengkap, palet teal + Plus Jakarta Sans, aturan ossrules di
`AGENTS.md` + ratchet. Bukti per fitur ada di bagian masing-masing
di atas; suite penuh hijau sebelum rilis.

## Rilis v1.12.8 (1 Des 2026)

Dirilis sebagai **v1.12.8** (1 Des 2026), merangkum pekerjaan sesudah
v1.12.7: tindak lanjut review 1 Des 2026 (heading Markdown semantik,
`GET /healthz`, batas belanja harian per provider, TOTP faktor kedua,
backup otomatis harian — lihat `docs/review-2026-12-01.md` dan
`docs/launch-checks.md`), ronde testing menyeluruh 1 Des 2026 (lihat
`docs/testing-round-2026-12-01.md`), lima fitur pilihan Arman
(notifikasi Telegram tiga peristiwa, jadwal tugas interval menit +
UI Pesan Terjadwal, skill installer dari arsip, Panel Git, audit log
5.000 entri + filter), dan perbaikan header `X-Page-Session` pada
unggahan XHR (lampiran tidak lagi ditolak 401 PIN). Bukti per fitur
ada di bagian masing-masing di atas; validasi rilis penuh (backend +
frontend + ratchet) hijau sebelum rilis.

## Dukungan HUMANS.md + Markdown Telegram (dirilis di v1.12.9)

Perintah Arman: muat profil `~/.humans/HUMANS.md` (draft 0.3) sebagai
lapisan preferensi bentuk komunikasi — bentuk saja, bukan izin.
Backend (`humans.go`): parser frontmatter YAML sederhana (kunci atas +
satu tingkat sarang, daftar inline, kutip; field tak dikenal diabaikan;
file tidak ada/tidak valid = perilaku lama), cache TTL 30 dtk, fragmen
`humans` precedence 10 budget 500 token di `gatewayMessages`. Tes baru
5 (`humans_test.go`): parse valid + tak dikenal diabaikan, file hilang,
render lapisan (frasa + penegasan bukan-izin), fragmen di
`gatewayMessages` hadir/absen, skenario kursi nyata lewat HTTP
(system prompt yang dikirim ke gateway memuat fragmen). Suite Go penuh
hijau, ratchet OK. Ekstensi pi `~/.pi/agent/extensions/humans-md.ts`
memuat profil yang sama di `before_agent_start`; tes sesi pi baru
(rs/glm-5.3-flash): menjawab isi profil dengan benar, dan jawaban umum
mengikuti bentuk profil (TL;DR di awal, 142 kata < batas 149, contoh).
Dirilis di v1.12.9 bersama render MarkdownV2 notifikasi Telegram (escape teks dinamis + cadangan teks polos; tes formatter, escaping, parse_mode, dan fallback lolos).

## Review menyeluruh + ronde tes (2 Des 2026)

Review gabungan skill atas kode yang berubah sejak 1 Des + sapuan
repo; laporan lengkap di `docs/review-2026-12-02.md`. Hasil akhir
sesudah 9 perbaikan berkode + 2 perbaikan tes (semua dengan tes
regresi, commit lokal terpisah):

- Backend: `go test ./...` hijau (636 fungsi tes internal + 5 main),
  coverage total 82,5% (ratchet ≥81,8% lolos), `go vet`/`gofmt`
  bersih, `govulncheck` 0 kerentanan. Fuzz 30 detik:
  `FuzzParseToolBlock` 110.455 eksekusi dan `FuzzRepairLooseJSON`
  81.286 eksekusi, tanpa crash. Subset `-race` (konkurensi, antrean,
  spend, TOTP, health, PIN/lock, Telegram, http_test, symlink,
  chains, SSE, hub) hijau sesudah perbaikan data race var Telegram
  (atomics) dan batas tunggu khusus tes 100 pesan konkuren.
- Frontend: `svelte-check` 0 error (1 peringatan lama), unit 108,
  component 52.
- E2E (binary uji + mock gateway): live-e2e 49, inti 21, Markdown
  11, Pengaturan 20, Aksi Pesan 10, Depth 23, Depth Settings 10,
  Health 10, Mobile UI 26, Mobile Input 15, PIN Lock 11, Chains 10,
  Heavy 26 — semua PASS. Aksesibilitas axe 20+18+16+11 PASS.
- Performa/stress: perf 34 PASS, buttons-perf 10 PASS (1 flake
  timing pada jalan pertama), heavy-stress 16, heavy2-stress 18
  (sesudah koreksi ekspektasi 118→119 pemilih kebijakan), heavy3 6.
- Visual: heavy2-visual 8 PASS dan visual-heavy 8 PASS sesudah
  pembaruan baseline (drift metrik font lingkungan, dibuktikan
  identik pada binary produksi). frontend-visual 10 PASS, 2 FAIL
  flake lama berisi teks dinamis (`dialog-pengaturan`,
  `pengaturan-log-tool`) — tidak diperbarui karena akan gagal lagi.
- Binary produksi dipulihkan persis (sha256 sama); healthz live
  terverifikasi v1.12.16. Tidak ada push/rilis/deploy ronde ini.

## Rilis v1.12.16 + v1.12.17 (2 Des 2026)

Dua rilis pada 2 Desember 2026, keduanya live di VM dan VPS
(healthz terverifikasi v1.12.17 di kedua sisi, bot Telegram `getMe`
ok):

- **v1.12.16** — tool baru `http_test` (total 119 tool bawaan):
  kursi menguji HTTP server proyeknya sendiri lewat `run_server` →
  `http_test` → `run_server stop`. Terbukti di skenario kursi nyata
  (instans uji port 3101): kursi membangun hello-api Go, `http_test
  GET /` mengembalikan 200 dan POST mengembalikan 405 dalam satu
  balasan. Penjaga SSRF dan isolasi jaringan sandbox tidak berubah.
  Validasi rilis penuh hijau (backend + frontend + ratchet).
- **v1.12.17** — rilis perbaikan dari review 2 Desember di atas:
  sebelas temuan yang diperbaiki pada ronde itu (9 perbaikan kode +
  2 perbaikan tes, semua dengan tes regresi) kini live. Validasi
  rilis: `go test ./...` hijau, coverage 82,5%, `go vet`/`gofmt`
  bersih, ratchet lolos, `govulncheck` 0; frontend svelte-check 0
  error, unit 108, component 52, 12 suite E2E semua PASS; build
  multi-arch 40 arsip (84 asset rilis). Tidak ada fitur baru dan
  tidak ada perubahan tampilan.

## Rilis v1.12.18 (2 Des 2026)

Dua perbaikan dari laporan pemakaian, dirilis sesudah validasi
penuh hijau:

- **Log Audit Tool di layar mobile**: tabel tujuh kolom meluber
  karena `.table-scroll` tidak punya aturan CSS dan sel tabel
  tidak digaya. Diperbaiki dengan gaya sel + wadah gulir, dan di
  layar ≤699px baris menjadi kartu bertumpuk berlabel. Terverifikasi
  dengan reproduksi sebelum/sesudah (dialog 570px → 389px pada
  viewport 390px, tanpa overflow) dan suite E2E Mobile UI 26,
  Mobile Input 15, Pengaturan 20, Depth Settings 10, a11y 20 + 18 —
  semua PASS.
- **Reconnect provider**: backoff naik 2/5/15/30 detik (maks 4×
  percobaan ulang) untuk 429/5xx/timeout/koneksi putus, `Retry-After`
  dihormati maks 60 detik, retry streaming hanya sebelum baris
  pertama terkirim. Tujuh tes baru (`retry_reconnect_test.go`):
  mock 429 + `Retry-After` → 200, 503 terus (berhenti di batas,
  pesan provider utuh), stream 500 → sukses, stream 400 tidak
  diulang, parsing `Retry-After`, jeda bawaan. Empat tes lama yang
  memakai gateway selalu-5xx kini memakai backoff cepat agar tidak
  melewati batas tunggu tes delegasi.
- Validasi rilis: `go test ./...` hijau (643 + 5 tes), coverage
  82,6%, `go vet`/`gofmt` bersih, ratchet lolos, `govulncheck` 0;
  frontend svelte-check 0 error, unit 108, component 52, suite E2E
  semua PASS; build multi-arch 40 arsip (84 asset rilis).

## Rilis v1.12.19 — log proses di direktori data (2 Des 2026)

Fitur baru di rilis ini: log menyeluruh semua proses sebagai
JSONL harian di folder `logs/` direktori data (`eventlog.go`),
dengan panel **Log Proses** di Pengaturan dan endpoint
`GET /api/event-log`. Tujuh tes baru (`eventlog_test.go`):
tulis/baca + filter jenis/kursi, sensor rahasia di file, rotasi
ukuran ke bagian `.1`, retensi 14 hari, saklar `eventLogEnabled`,
kait tool (`runTool` menulis entri tool), kait provider
(`runGatewayAttempts` menulis `provider_retry` + `provider`).
Verifikasi: suite backend penuh hijau; frontend svelte-check
0 error (1 peringatan lama), unit 108, component 52; E2E
Pengaturan 20, Mobile UI 26, Mobile Input 15, inti 21, a11y 20 —
semua PASS (satu kegagalan a11y awal, `scrollable-region-focusable`
pada area gulir tabel log, diperbaiki dengan `tabindex="0"` +
`svelte-ignore` seperti pola `.question-text`, lalu hijau).
Bukti manual: binary uji dengan `-data-dir` sementara menulis
`logs/events-2026-12-02.jsonl` dan endpoint mengembalikan entrinya.
- Validasi rilis v1.12.19: `go test ./...` hijau (650 + 5 tes),
  coverage 82,7% (total; paket internal 82,6%), `go vet`/`gofmt`
  bersih, ratchet lolos (≥81,8%), `govulncheck` 0; frontend
  svelte-check 0 error, unit 108, component 52, suite E2E semua
  PASS (live-e2e 49, inti 21, Pengaturan 20, Aksi Pesan 10,
  Markdown 11, Depth 23, Depth Settings 10, Health 10, Mobile UI
  26, Mobile Input 15, PIN Lock 11, Chains 10, a11y 20 + 18);
  build multi-arch 40 arsip (84 asset rilis).

## Rilis v1.12.20 — refactor halaman utama frontend (2 Des 2026)

Tidak ada fitur baru; tampilan dan perilaku tidak berubah.
Halaman utama chat dipecah dari 837 menjadi 584 baris:
komponen baru `LoginScreen`, `GroupHeader`, `BranchBar`,
`LoadingOverlay`, `MessageList` di `frontend/src/lib/`; modul
baru `send.ts` (keputusan kirim pesan), `dialogs.svelte.ts`
(`openLazyDialog` untuk delapan dialog malas), `shortcuts.ts`
(pemilihan ruang Alt+1..9), dan composable `draft.svelte.ts`,
`uploads.svelte.ts`, `search.svelte.ts`. Tes baru menutup logika
yang dipindah: unit 108 → 151 (termasuk `viewport.ts` yang
sebelumnya tanpa tes), komponen 52 → 60 (render komponen hasil
refactor). Sisa `$state` UI lokal dibiarkan di halaman —
referensinya tersebar dan memindahnya tidak mengurangi kerumitan.
- Validasi rilis v1.12.20: `go test ./...` hijau (650 + 5 tes),
  coverage 82,6% (total; paket internal 82,6%), `go vet`/`gofmt`
  bersih, ratchet lolos (≥81,8%), `govulncheck` 0; frontend
  svelte-check 0 error (1 peringatan lama), unit 151, component
  60, suite E2E semua PASS (live-e2e 49, inti 21, Pengaturan 20,
  Aksi Pesan 10, Markdown 11, Depth 23, Depth Settings 10, Health
  10, Mobile UI 26, Mobile Input 15, PIN Lock 11, Chains 10,
  a11y 20 + 18); build multi-arch 40 arsip (84 asset rilis).

## Rilis v1.12.21 — perbaikan review + tes + semua-tool (4 Des 2026)

Rilis ini memuat 25 commit sesudah v1.12.20: review Antigravity
3 Des (replay TOTP paralel ditutup, peta loginFails dipangkas,
pipa backtick ganda pada tabel Markdown), ronde tes 3 Des (jam
jadwal ketat + tes backend/frontend baru), verifikasi fitur +
skenario 4 Des (`delete_file` sadar-proyek), ronde semua-tool
(parser blok tool, `lsp_rename`, probe debug delve), dan perbaikan
celah (fallback `translate_text`/`youtube_transcript`/
`generate_image`, kompaksi jatuh ke kursi gateway, Escape menutup
pemilih emoji, pembersihan profil CDP basi, `git` baca-saja di
sandbox) — laporan lengkap di `docs/fixes-2026-12-04.md` dan
`docs/all-tools-rerun-2026-12-04.md` (117/120 tool terbukti).
- Validasi rilis v1.12.21: `go test ./...` hijau (681 + 5 tes),
  coverage 83,1% (total; paket internal 83,1%), `go vet`/`gofmt`
  bersih, ratchet lolos (≥81,8%), `govulncheck` 0; frontend
  svelte-check 0 error (1 peringatan lama), unit 158, component
  66, E2E inti 21 + Aksi Pesan 10 PASS terhadap binary rilis;
  build multi-arch 40 arsip (84 asset rilis).
