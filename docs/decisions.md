# Keputusan Musehood Go

Dokumen ini mencatat keputusan besar di repo ini: tanggal, commit,
pemicu, dan statusnya. Sumbernya laporan `/recall` 8 Des 2026
(`~/workspace/musehood-go-recall-2026-12-08.md`) dan `git log` pada
HEAD v1.12.25 (`3729709`, 8 Des 2026). Tiap hash dan tanggal di sini
sudah dicek ulang ke `git show` sebelum ditulis.

## Cara membaca

- **FAKTA** — ada di commit, kode, atau dokumen repo.
- **INFERENSI** — dugaan dari bukti yang ada, bukan catatan tertulis.
  Inferensi selalu berlabel dan terpisah dari fakta.
- **Status:**
  - `berlaku` — masih jadi cara kerja sekarang.
  - `digantikan` — ada commit pengganti; yang lama tidak berlaku lagi.
  - `dihapus` — fitur atau perilaku dicabut dari repo.
  - `menggantung` — sudah dicatat, belum diputuskan atau belum dikerjakan.
  - `tanpa jejak git` — keputusan nyata, tapi tidak ada commitnya di
    repo ini.

## 1. Pertanyaan terbuka untuk Arman

Empat keputusan fondasi tidak punya jawaban di git. Git tidak bisa
menjawabnya. Yang di bawah ini pertanyaan, bukan jawaban. Inferensi
yang ikut ditulis berlabel jelas dan bukan pengganti jawaban Arman.

### Q1. Kenapa 9Router?

**FAKTA** — Tidak ada satu commit pun yang memutuskan "pakai 9Router".
`git log -S 9router` hanya menemukan commit yang kebetulan menyebut
string itu (skrip tunnel, `vps-ssh.sh`, dokumen skenario). Di kode,
9Router tidak pernah muncul kecuali sebagai contoh di tes alias
(`internal/musehood/alias_routing_test.go:11`, provider `rs` di
`https://api.samp.team/v1`). Provider adalah konfigurasi runtime
(`store_providers.go:18-34`): provider lama dari `Settings.BaseURL`
dimigrasi jadi `prov-utama`; provider baru dibuat lewat API, bukan
kode. Jejak tertulis di repo hanya dua: `docs/fixes-2026-12-04.md:128`
("Go, 9Router, relay, dan agy-wrapper dipulihkan dengan skrip restore
resmi") dan `docs/scenarios-easy-hard-2026-12-06.md` (tes 133 model,
9Router 45/85 OK).

**INFERENSI** — 9Router dipilih di luar repo (lapisan operasi, perintah
Arman) sebelum atau bersamaan dengan repo ini. Aplikasi sengaja dibuat
agnostik: provider apa pun yang bicara OpenAI-compatible bisa dicolok
lewat BaseURL. Itu sebabnya kematian rs upstream (7 Des 2026, 403
`subscription_required`) ditangani sebagai ganti konfigurasi kursi
(M01 ke `hc/DeepSeek-V4.1-Flash`, `b64fc04`), bukan perubahan kode.

**Pertanyaan:** Kenapa 9Router yang dipilih — bukan gateway lain, bukan
langsung ke tiap provider? Kapan mulai dipakai, dan apa yang membuat
`api.samp.team` jadi alamatnya?

### Q2. Kenapa Go (bukan Node lagi)?

**FAKTA** — Commit pertama (`092cdea`, 21 Nov 2026): "Build Musehood
Go single-binary chat app". Dokumen desain yang ikut ter-commit
(`docs/superpowers/specs/2026-11-21-musehood-go-design.md`): "Musehood
Go memindahkan Musehood milik Arman ke satu binary Go dengan frontend
SvelteKit statis. API, data versi 1, urutan kursi, perilaku chat,
antrean file pekerja, teks UI Indonesia, CSS, dan avatar mengikuti
repo Musehood Node." Backend `internal/musehood` memakai standard
library saja; frontend dibangun adapter-static dan di-embed lewat
`//go:embed` (`main.go:18`).

**INFERENSI** — Ini pindahan, bukan rancangan baru: struktur (7 kursi,
urutan kursi, antrean file) diwarisi dari Node, hanya bahasanya
diganti. Pilihan stdlib-only dan satu binary sejalan dengan etos "tanpa
dependensi runtime" yang muncul lagi sesudahnya (buang `x/net` di
`892979f`, TOTP stdlib saja).

**Pertanyaan:** Apa yang membuat Node ditinggal — performa, penyebaran,
perawatan, atau hal lain? Kenapa satu binary, bukan frontend terpisah?
Kenapa SvelteKit, bukan framework lain?

### Q3. Kenapa Telegram di dalam binary yang sama?

**FAKTA** — Commit `0129081` (27 Nov 2026): "feat(depth): grup F —
webhook (41), API eksternal ber-token (42), jembatan Telegram (43),
auto-update (45)". File yang masuk: `internal/musehood/
depth2_integrations.go` (375 baris, baru) — jembatan Telegram, webhook,
dan API eksternal lahir dalam satu commit yang sama. Bot memakai
long-poll `getUpdates` di dalam proses yang sama; satu token untuk
kirim dan terima; pesan chat terdaftar jadi job kursi; notifikasi hanya
selesai/error/persetujuan + ringkasan harian.

**INFERENSI** — Tidak ada commit yang membahas alternatif (bot
terpisah, webhook saja). Padahal webhook (fitur 41) ada di commit yang
sama dengan jembatan Telegram, jadi long-poll adalah pilihan sadar,
bukan satu-satunya jalan yang ada.

**Pertanyaan:** Kenapa bot jalan satu binary dengan aplikasi, bukan
proses terpisah? Kenapa long-poll, bukan webhook? Kenapa satu token
untuk kirim dan terima?

### Q4. Kenapa VPS?

**FAKTA** — Tunnel localhost.run + `TRUSTED_HOSTS` diputuskan di
`b512f9b` (26 Nov 2026): "TRUSTED_HOSTS kini dibaca dari
`trusted-hosts.env`; runner `run-lhr-tunnel.sh` memperbaruinya +
restart musehood-go tiap subdomain localhost.run berubah. tunnl.gg
tetap dipercaya sebagai cadangan. zrok tidak bisa dipakai di VM ini
(proxy egress MITM memutus mTLS Ziti)." Dua hari sebelumnya, `f442163`
(23 Nov 2026) memperbaiki 403 cross-site saat buka lewat halaman
warning tunnl.gg. VPS publik (`msgo.just-wrapper.my.id`, nginx ke port
3002) hidup berdampingan sebagai jalur kedua; kapan persisnya VPS mulai
melayani tercatat di `docs/deployment.md:43` dan commit `c0b9ccb`
(2 Des 2026, "catat URL produksi"), bukan sebagai satu keputusan
tunggal.

**INFERENSI** — Tidak ada catatan yang membandingkan VPS dengan
pilihan lain (tunnel saja, hosting lain, tanpa jalur publik tetap).
VPS tampak lahir dari kebutuhan alamat publik yang stabil karena URL
tunnel berotasi, tapi itu dugaan — bukan catatan.

**Pertanyaan:** Kenapa VPS (dan kenapa penyedia serta ukuran yang
dipakai sekarang)? Apa yang tidak bisa dipenuhi tunnel saja? Apakah
VPS tetap jadi jalur utama, atau tunnel cukup bila URL-nya stabil?

## 2. Keputusan yang masih berlaku

| # | Keputusan | Tanggal | Commit | Pemicu | Status |
|---|-----------|---------|--------|--------|--------|
| 1 | Go + SvelteKit satu binary | 21 Nov 2026 | `092cdea` | Perintah Arman 21 Nov 2026; rencana di `docs/superpowers/plans/2026-11-21-musehood-go.md` | berlaku |
| 2 | Antrean file untuk kursi Muse | 21 Nov 2026 | `092cdea` | Warisan Node: pekerja Muse proses luar (pi/CLI), komunikasi lewat file | berlaku; diperkuat `adb49e4` (30 Nov 2026, pemulihan yatim) dan `a90c907` (5 Des 2026, jobTerminal bedakan batal vs yatim) |
| 3 | Satu blob `data.json`, tulis atomik | 21 Nov 2026 | `092cdea` | Kesederhanaan migrasi dari Node | berlaku; `fsync` ditambah `d0112d0` (28 Nov 2026) |
| 4 | Gateway multi-protokol (openai, openai-responses, anthropic, gemini, ollama) | 22 Nov 2026 | `98bac3d` | Butuh bicara ke banyak provider lewat satu antarmuka (workstream A/B) | berlaku, minus Ollama (dihapus `59d9cda`, 7 Des 2026) |
| 5 | 9Router sebagai gateway | — | — | Tidak ada di git; lihat Q1 | berlaku (tanpa jejak git) |
| 6 | Routing `alias/model` | 26 Nov 2026 | `2f03dba` | Butuh menulis model sebagai `alias/model` di kursi | berlaku sebagian; lihat §3 |
| 7 | User-Agent browser di request gateway | 26 Nov 2026 | `5d91261` | Insiden live: WAF Tencent EdgeOne memblokir `Go-http-client/1.1` dengan HTTP 567 | berlaku |
| 8 | Tunnel localhost.run + `TRUSTED_HOSTS` | 26 Nov 2026 | `b512f9b` | tunnl.gg menampilkan halaman warning interstitial (403, lihat `f442163` 23 Nov 2026); URL localhost.run berotasi | berlaku; tunnl.gg cadangan; VPS jalur kedua (lihat Q4) |
| 9 | PIN + TOTP + page-session | 27 Nov–1 Des 2026 | `f0b2b9f` (27 Nov 2026), `431f33e` (1 Des 2026), `f5131aa` (30 Nov 2026) | Paket fitur bernomor (grup-a, fitur 31/24/21/22) — daftar pilihan Arman | berlaku; diperbaiki `4788f5e` (5 Des 2026, tutup oracle PIN), `ca584bb` (2 Des 2026, tolak pemakaian ulang kode TOTP), `9866923` (5 Des 2026, restore pertahankan TOTP) |
| 10 | Telegram di dalam binary yang sama | 27 Nov 2026 | `0129081` | Paket "depth" grup F bernomor (fitur 41–45) | berlaku (lihat Q3); diperluas `745bbcb`, `54e3435`, `49d9732` (2 Des 2026) |
| 11 | SSE hanya sinyal `state`, tanpa payload | 29 Nov 2026 | `892979f` | v1.12.0: SSE `/api/events`, batas 64 pelanggan; frontend me-refetch `/api/state` | berlaku; angka throttle 200 ms, 64 pelanggan, heartbeat 20 detik tidak pernah berubah |
| 12 | Health check: provider 5 menit, model 30 menit | 4 Des 2026 | `bafcb71` (duplikat isi sama: `f7f85dc`, 5 Des 2026) | Laporan review gabungan 5 Des 2026 (`7f75a85`); model mati upstream berulang membuat fallback butuh daftar model mati yang segar | berlaku; diperbaiki `564c06e` (5 Des 2026, kesehatan model tidak ditimpa fetch gagal) |
| 13 | Backend SQLite opsional | 27 Nov 2026 | `0bef99a` | Grup E bernomor (fitur 28, 35, 34); alasan memilih SQLite tidak tercatat | berlaku; produksi tetap JSON; `ad5c2d1` (27 Nov 2026) mencatat driver SQLite hanya mendukung sebagian platform |
| 14 | Backup/restore + backup otomatis harian | 26 Nov–2 Des 2026 | `e4330e4` (26 Nov 2026), `69a1d67` (1 Des 2026), `2f06c34` (2 Des 2026) | Pilihan Arman 26 Nov 2026 (10 fitur); insiden crash di tengah tulis untuk perbaikan atomik (`2f06c34`) | berlaku; diperluas `0c79651` (7 Des 2026, data korup dipulihkan otomatis dari cadangan terbaru) |
| 15 | Harness Book 1 & 2 (prompt, budget, verifikasi) | 30 Nov 2026 | `fcdf0e2` (18:31), `72e8723` (19:05) | Opsi Book 1 disetujui Arman 30 Nov 2026; aturan diabadikan di `AGENTS.md` ("Institusi harness") | berlaku; diperbaiki `5a851cd` (7 Des 2026, samakan satuan ke rune + lindungi ringkasan ruang) dan `ff3989e` (7 Des 2026, verifikasi tetap jalan walau batas ronde habis) |
| 16 | Ronde fitur pilihan Arman 4 Des 2026 | 4 Des 2026 | `bb52c96` (#10 proxy tepercaya), `21fa1b4` (#11 kurangi Sleep di tes), `395f342` (#9 ekspor PDF + per topik), `bafcb71` (#3 kesehatan per model), `a31b466` (#1 Panel Git tuntas) | Arman memilih nomor 10, 11, 9, 3, 1 dari daftar ide fitur (`docs/features-round-2026-12-04.md`) | berlaku |
| 17 | Ronde fitur pilihan Arman 7 Des 2026 | 7 Des 2026 | `1bf3b01` (#8 log viewer), `c75ce47` (#24 notifikasi desktop), `e4b8cd5` + `d06897e` (#33 pendalaman RAG), `f2a657b` (#39 touch target ≥28px), `13fb034` (#34 panel Debug) | Arman memilih #8, #24, #33, #39, #34 dari daftar 39 item (`docs/features-8-24-33-39-34-2026-12-07.md`); rilis v1.12.24 | berlaku |
| 18 | Perbaikan deep-dive + v1.12.25 | 7–8 Des 2026 | `664ab9b`, `5a851cd`, `17f0978`, `5a67c16`, `9c11f50`, `ae5aaf4`, `aaa43e5` (7 Des 2026); `ff3989e`, `8939e2f`, `2ea9c64`, `860b79b`, `28de06a`, `032ba12`, `3729709` (8 Des 2026) | 8 perbaikan deep-dive + 3 perbaikan rendah; rencana di luar repo (`~/workspace/musehood-go-fixes-2026-12-08/plan.md`) | berlaku; v1.12.26 (9 perbaikan + 1 integration fix, `302ca79`, `4e175d8`, `c14c460`, `ce6d653`, `5d20721`, `781a299`, `ebfabc3`, `6f9ae2e`, `cb9ceb0`, `f57b780`) dirilis 8 Des 2026 |

## 3. Keputusan yang digantikan

| Keputusan lama | Commit lama | Digantikan oleh | Tanggal ganti | Catatan |
|---|---|---|---|---|
| Routing alias: "tanpa kecocokan, model dikirim utuh ke provider aktif" | `2f03dba` (26 Nov 2026) | `ae5aaf4` — "Tolak alias model tak dikenal, jangan diam-diam ke provider aktif" | 7 Des 2026 | Nama model ber-slash yang memang ada di daftar `/v1/models` tetap lolos; daftar belum pernah diambil → lolos + warning (fail-open) |
| Model kursi M01 `rs/kimi-k3.1-pro` | — (konfigurasi, bukan kode) | `hc/DeepSeek-V4.1-Flash` | 7 Des 2026 | `b64fc04` — rs mati upstream (403 `subscription_required`); kursi diganti, bukan kode |
| Tulis backup otomatis langsung ke berkas akhir | `69a1d67` (1 Des 2026) | `2f06c34` — tulis ke `.tmp` lalu rename atomik | 2 Des 2026 | Crash di tengah `os.WriteFile` menyisakan cadangan rusak yang tetap terhitung terbaru, sehingga backup berikutnya tertunda 24 jam |
| Komentar retensi ToolLog 500 | — | `8939e2f` — luruskan jadi 5000 | 8 Des 2026 | Koreksi komentar saja |
| Panel Git `git init` diam-diam saat dibuka | — | `2ea9c64` — Panel Git tidak lagi `git init` diam-diam | 8 Des 2026 | — |

## 4. Keputusan yang dihapus (7 Des 2026)

Satu hari, satu rangkaian hapusan. Pemicu tercatat di luar repo:
audit softeng-principle 7 Des 2026 + Arman "Boleh semuanya". Laporan
auditnya ada di luar repo
(`~/workspace/musehood-go-audit-softeng-2026-12-07.md`). Polanya:
fitur yang tidak dipakai atau sudah tercakup jalur lain dihapus tanpa
sentimen (Panel Git menggantikan tool git kursi).

| Yang dihapus | Commit | Tanggal |
|---|---|---|
| Ruang multi-pengguna (participants) | `abe685d` | 7 Des 2026 |
| Deteksi Ollama lokal | `59d9cda` | 7 Des 2026 |
| Uji A/B model | `fa3823c` | 7 Des 2026 |
| Mode debat dan voting jawaban terbaik | `5917649` | 7 Des 2026 |
| Autoresearch (workflow API) | `38ccf89` | 7 Des 2026 |
| Tool git kursi: git, git_branch, git_stash, git_commit | `13efb6b` | 7 Des 2026 |
| Tool worktree (worktree_create/list/remove) | `bb759ee` | 7 Des 2026 |
| Template diskusi | `dd417eb` | 7 Des 2026 |
| Rantai prompt (chains) | `9fe32b2` | 7 Des 2026 |
| Perintah /slash | `0042f39` | 7 Des 2026 |
| Rujukan ollama yang tertinggal di tes | `253042b` | 7 Des 2026 |
| Dokumen sesudah hapusan: 112 tool | `2029673` | 7 Des 2026 |

Penghitung tool turun 119 → 112. Yang sengaja dipertahankan: DAP
debugger dan dokumen/RAG (dipakai fitur #34 dan #33).

## 5. Keputusan tanpa jejak git

Keputusan nyata yang tidak bisa dibuktikan dari repo saja. Jejaknya
hanya di dokumen luar repo dan memori percakapan.

| Keputusan | Tanggal | Jejak yang ada | Status |
|---|---|---|---|
| Hapus Hermes/Bridge | 1 Des 2026 | `docs/agent-perf-audit.md:24` ("`commandcode-proxy` dihapus 1 Des 2026 atas perintah Arman (bersama Hermes + Bridge)"); `docs/features.md:163` menyebut Hermes hanya sebagai analogi | berlaku; Hermes + Bridge di `~/.trash-20261201-hermes-bridge/` |
| Hapus provider cm/cmc | 1 Des 2026 (cmc 30 Nov 2026) | `depth2_gateway.go:660` menyebut `cmc` hanya sebagai contoh di komentar; contoh `cmc/...` di pesan commit `2f03dba` menjadi basi; kursi cmc dialihkan ke hc | berlaku; cm/cmc tidak ada lagi di provider aktif |
| Pilihan model kursi M01 yang berubah-ubah mengikuti kesehatan upstream | Berjalan | Hanya perubahan terakhir tercatat sebagai commit docs (`b64fc04`) | berlaku |
| Token dan password disimpan di `~/muse-secrets/` | Berjalan | Di luar repo; nilai tidak pernah dicatat di sini | berlaku |

## 6. Keputusan yang masih menggantung

| # | Hal | Status |
|---|---|---|
| 1 | Sisa daftar 39 item (7 Des 2026): dashboard biaya, memori kursi bisa dicari, rantai kursi visual, Telegram Mini App, Musehood server MCP, mode rapat terjadwal, dan sisanya | `[planned, not started]` — belum dipilih Arman |
| 2 | Usulan first-principles #2 (`docs/first-principles.md`): tambah `/usr/local/bin` ke PATH mode fallback sandbox | `[planned, not started]` — tercatat "Belum dilakukan." |
| 3 | Celah verifikasi jalur native: di batas putaran, jalur native langsung ke ringkasan tanpa dorongan verifikasi; perlu restrukturisasi cabang batas | `[done]` — diperbaiki di v1.12.26 (`302ca79`, "Jalankan fase verifikasi di jalur native walau batas putaran habis") |
| 4 | Lomba `refresh()` di panel Git: bisa menampilkan status proyek yang salah; sudah ada sebelumnya, minor | `[done]` — diperbaiki di `481153d` (generation counter + guard proyek aktif, E2E Panel Git 24/24), belum masuk rilis |
| 5 | Penerimaan live Telegram: apakah jembatan Telegram sudah diuji live sampai tuntas oleh Arman | `[open, unconfirmed]` |
| 6 | Rilis berikutnya: v1.12.26 dirilis 8 Des 2026 — sembilan perbaikan + 1 integration fix | `[done]` |

## 7. Angka tanpa alasan (catatan)

Angka-angka ini berlaku di kode tapi tidak satu pun punya pengukuran,
benchmark, atau insiden pemicu di commit:

- SSE: throttle 200 ms, 64 pelanggan, heartbeat 20 detik
  (`events.go:20-26`). Satu-satunya alasan tertulis: komentar
  heartbeat ("menjaga tunnel/proxy tidak memutus koneksi").
- Estimasi 4 rune/token (`harness_book1_ext.go:163-166`); budget tiap
  lapisan (6.000/1.500/3.000/2.000/8.000/2.000/1.000/500, total
  22.000); `contextBudgetChars` 100.000 (`harness_book1.go:24-26`);
  riwayat 80/40 (`prompts.go:86`); 12 ronde tool (`tools.go:20`
  `defaultMaxToolRounds = 12`); timeout persetujuan 180 detik; ticker
  750 ms (`http.go:204` `PollInterval = 750ms`); 7 kursi bawaan; 5
  menit provider loop vs 30 menit model loop.
- Precedence lapisan prompt: komentar `wrapFragment` dan `prompts.go`
  bahkan bertentangan satu sama lain soal arti angka precedence
  (komentarnya diluruskan di `5a851cd`, tapi alasan urutannya tetap
  tidak tercatat). Satu-satunya alasan yang tercatat: HUMANS di posisi
  terakhir ("bentuk saja, bukan izin").

Mengubah angka-angka ini tidak punya pembanding. Bila suatu angka
diubah kelak, catat alasan dan hasil ukurnya di commit dan di sini.

## 8. Cara mencatat keputusan ke depan

Pelajaran dari `/recall`: hampir semua GAP di atas berakar pada pesan
commit yang hanya berisi subjek (`fcdf0e2`, `f5131aa`, `0129081`,
dan banyak lainnya) dan keputusan operasi yang tidak masuk repo.
Aturan untuk keputusan berikutnya:

1. Pesan commit menyebut **apa yang berubah dan mengapa** (lihat
   `AGENTS.md` bagian "Pesan commit"). Bila pemicunya perintah Arman,
   tulis itu. Bila pemicunya insiden, tulis kode error dan tempatnya.
2. Bila keputusan hidup di luar repo (gateway, layanan pendamping,
   model kursi, token), catat tanggal + alasan + penggantinya di
   dokumen ini, bukan hanya di memori percakapan.
3. Bila satu angka dipilih (interval, batas, cap), catat alasannya
   di commit atau di §7 di atas. Angka tanpa alasan tidak bisa
   diubah dengan aman.
4. Bila satu keputusan digantikan, perbarui statusnya di §2/§3 dan
   sebut commit penggantinya — jangan biarkan dokumen ini basi.

## Koreksi terhadap laporan /recall

Dua hal di laporan `/recall` 8 Des 2026 diperbaiki di sini sesudah
cek ulang ke git:

1. Perbaikan replay TOTP dikaitkan ke hash `735dcd8` di laporan itu.
   Hash itu **tidak ada** di repo. Commit yang benar: `ca584bb`
   (2 Des 2026, "Tolak pemakaian ulang kode TOTP yang sama saat
   login").
2. Loop kesehatan per model dikaitkan ke `f7f85dc` (5 Des 2026) di
   laporan itu. Commit pertama dengan isi yang sama adalah `bafcb71`
   (4 Des 2026, ronde fitur #3); `f7f85dc` membawa subjek dan isi
   yang sama persis satu hari kemudian.
