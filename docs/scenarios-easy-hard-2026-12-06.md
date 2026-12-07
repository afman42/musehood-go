# Skenario mudah→susah + refresh provider/model — 6 Des 2026

TL;DR: Semua model dari semua provider produksi VM di-fetch ulang dan dites satu per satu (133 hasil tes tercatat, 67 OK; atmorouter dilewati karena larangan Arman). Suite skenario bertingkat memakai semua fitur yang sebelumnya nol pemakaian: suite stub 26/26 lulus, suite model nyata 12/13 selesai (1 balasan akhir gagal stream provider, bukti filenya lulus). Workflow ujung-ke-ujung "ide → spec → kode → tes → build → deploy port uji → healthz" terbukti dengan bukti luar. UI/UX VPS dites dengan Chromium (login PIN dari Arman, tanpa mengubah data produksi) dan log VPS diperiksa: tidak ada panic; pola berulang hanya timeout health check VPS→9Router. Kursi produksi M01 diganti dua kali mengikuti aturan Arman karena modelnya mati di upstream. Tidak ada perubahan kode aplikasi; tidak ada bug kode yang ditemukan. Produksi VM + VPS tetap v1.12.23 dan sehat sesudahnya.

## Bagian 1 — Provider + model

Metode: `GET /api/providers/{id}/models` (fetch segar) lalu `POST /api/providers/{id}/test-models` satu model per panggilan, serial, prompt tes bawaan aplikasi ("Balas dengan satu kata: OK"). Hasil mentah: `~/workspace/musehood-scenarios-20261206/provider-test-results.json` + `provider-test.log` (di luar repo). atmorouter dilewati (larangan Arman 21:25 WIB). API key tidak ditampilkan di mana pun.

Catatan volatilitas: hasil berubah dalam hitungan jam. Contoh: `rs/deepseek-v4-pro` OK 1.152 ms pada tes pertama, lalu HTTP 400 "model tidak tersedia" pada tes ulang sore harinya; `rs/kimi-k3.1-pro` timeout 180 dtk pada tes pertama, lalu OK 17.431 ms pada tes ulang. Tabel di bawah adalah gabungan tes utama + tes ulang untuk entri yang gagal karena koneksi terputus (service produksi restart beberapa kali selama tes, termasuk dua kali VM berganti).

Peringkat per provider (OK diurut latensi tercepat; gagal dikelompokkan per kelas error):

### xi — 0/1 OK

Gagal:
- 403 client_not_allowed: gpt-6.1-sol

### as — 0/1 OK

Gagal:
- 403 client_not_allowed: gpt-6-astra

### fp — 1/1 OK

| Model | Latensi (ms) | Balasan |
|---|---:|---|
| particle | 14014 | OK |

### ag — 0/3 OK

Gagal:
- content-blocked upstream: gpt-5.6-sol, gpt-6-astra, gpt-6.1-sol

### agy — 0/5 OK

Gagal:
- Unknown model ID (wrapper): gemini-3.8-flash-high, gemini-3.8-flash-medium, gemini-3.8-flash-low, claude-sonnet-4-6, claude-opus-4-6-thinking

### rs — 5/7 OK

| Model | Latensi (ms) | Balasan |
|---|---:|---|
| deepseek-v4-pro | 1152 | OK |
| glm-5.3-flash | 5579 | OK |
| gpt-6-luna | 25748 | OK |
| gpt-6.1-sol | 34199 | OK |
| minimax-m3.1-flash | 43542 | OK |

Gagal:
- 400 invalid_request (model tidak tersedia): deepseek-v4.1-flash-1017
- timeout 180 dtk: kimi-k3.1-pro

### ht — 0/9 OK

Gagal:
- 429 kuota harian: grok-4.6, deepseek-v4-flash-0731, grok-4.6-liberated, grok-4.5, glm-5.3-flash
- circuit breaker terbuka: grok-4.5-liberated, grok-4.7, deepseek-v4.1-flash-1017, grok-4.7-liberated

### hc — 16/21 OK

| Model | Latensi (ms) | Balasan |
|---|---:|---|
| stepaudio-2.5-chat | 1589 | OK |
| sensenova-6.8-flash-lite | 1689 | OK |
| glm-5.3-flash | 1905 | OK |
| Qwen3.8-27B | 1936 | OK |
| DeepSeek-V4.1-Flash | 2009 | OK |
| Qwen3.6-35B-A3B | 2895 | OK |
| kimi-k3 | 3214 | OK |
| spark-x2.5 | 3630 | OK |
| step-5-preview | 4107 | OK |
| auto | 4207 | OK |
| sensenova-6.8-flash | 5135 | OK |
| step-5 | 5412 | OK |
| glm-5.3 | 6018 | OK |
| Qwen3.8-Flash-Next | 6795 | OK |
| MiniMax-M3.1-Flash | 24294 | OK |
| kimi-k3.1-pro | 75990 | OK |

Gagal:
- 404 model tidak ditemukan: Qwen3-Embedding-8B, sensenova-u1.5-lite, stepaudio-2.5-asr, stepaudio-2.5-realtime, stepaudio-2.5-tts

### 9r — 45/85 OK

| Model | Latensi (ms) | Balasan |
|---|---:|---|
| agy/gemini-4-hydrogen-low | 1403 | ⚠ Individual quota reached. Please upgra |
| ocv/subq-savant-1.4-free | 1436 | OK |
| ocv/seaglass-alpha-free | 1519 | OK |
| agy/gemini-4-hydrogen-medium | 1522 | ⚠ Individual quota reached. Please upgra |
| agy/gemini-4-hydrogen-xhigh | 1531 | ⚠ Individual quota reached. Please upgra |
| hc/stepaudio-2.5-chat | 1733 | OK |
| rs/deepseek-v4-pro | 1886 | OK |
| ocv/deepseek-v4.1-flash-free | 1956 | OK |
| hc/glm-5.3 | 2053 | OK |
| fp/glm-5.3-flash | 2082 | OK |
| ocv/hy4-flash-free | 2214 | OK |
| ocv/flint-40b-free | 2227 | OK |
| fp/deepseek-v4.1-flash | 2280 | OK |
| ocv/nemotron-3.5-lightning-free | 2565 | OK |
| hc/Qwen3.8-27B | 2631 | OK |
| agy/gemini-4-hydrogen-high | 3281 | ⚠ Individual quota reached. Please upgra |
| ocv/nemotron-3.5-super-vl-free | 3291 | OK |
| fp/particle | 3429 | OK |
| ocv/tinsel-alpha-free | 3598 | OK |
| hc/spark-x2.5 | 3647 | OK |
| ocv/big-pickle | 4051 | OK |
| BG/gpt-6.2-astra | 4103 | OK |
| hc/step-5 | 4486 | OK |
| BG/qwen4-max | 4717 | OK |
| ocv/iceman-free | 4943 | OK |
| hc/sensenova-6.8-flash | 6278 | OK |
| BG/gpt-6.2-sol | 6310 | OK |
| hc/auto | 6787 | OK |
| hc/DeepSeek-V4.1-Flash | 7465 | OK |
| BG/deepseek-v4.1-flash-1017 | 10054 | OK |
| hc/Qwen3.6-35B-A3B | 10121 | OK |
| rs/kimi-k3.1-pro | 10935 | OK |
| BG/kimi-k3.1-pro | 11155 | OK |
| BG/gemini-4-carbon | 11218 | OK |
| BG/claude-opus-5.5 | 11698 | OK |
| rs/minimax-m3.1-flash | 11849 | OK |
| BG/claude-fable-5.2 | 12514 | OK |
| hc/step-5-preview | 13301 | OK |
| hc/Qwen3.8-Flash-Next | 14860 | OK |
| hc/MiniMax-M3.1-Flash | 27747 | OK |
| BG/glm-5.4 | 32373 | OK |
| rs/gpt-6-luna | 33401 | OK |
| hc/kimi-k3.1-pro | 33992 | OK |
| hc/kimi-k3 | 52730 | OK |
| hc/sensenova-6.8-flash-lite | 55039 | OK |

Gagal:
- 400 invalid_request (model tidak tersedia): rs/deepseek-v4.1-flash-1017
- 404 model tidak ditemukan: hc/sensenova-u1.5-lite, mmf/mimo-auto
- 429 kuota harian: htfxid/grok-4.6
- 503 upstream: muse, agy/gemini-3.8-flash-high, agy/gemini-3.8-flash-medium, agy/gemini-3.8-flash-low, agy/claude-sonnet-4-6, agy/claude-opus-4-6-thinking
- HTTP 400: {"error":{"message":"[400]: {\"type\":\": oc/jev-1.13-free
- koneksi terputus (restart service): htfxid/grok-4.7-liberated
- respons tanpa teks: ar/gpt-5.6-sol, ar/gpt-6-astra, ar/gpt-6.1-sol, ocv/mimo-v2.6-flash-free
- timeout 180 dtk: hc/glm-5.3-flash, hc/Qwen3-Embedding-8B, hc/stepaudio-2.5-asr, hc/stepaudio-2.5-realtime, hc/stepaudio-2.5-tts, htfxid/deepseek-v4-flash-0731, htfxid/grok-4.6-liberated, htfxid/grok-4.5, htfxid/glm-5.3-flash, htfxid/grok-4.5-liberated, htfxid/grok-4.7, htfxid/deepseek-v4.1-flash-1017, htfxid/minimax-m2.7, oc/big-pickle, oc/mimo-v2.6-flash-free, oc/deepseek-v4.1-flash-free, oc/iceman-free, oc/flint-40b-free, oc/nemotron-3.5-super-vl-free, oc/nemotron-3.5-lightning-free, oc/hy4-flash-free, oc/seaglass-alpha-free, oc/subq-savant-1.4-free, oc/tinsel-alpha-free

### Kesimpulan Bagian 1

- **hc paling sehat untuk kursi**: 16/21 OK, banyak yang 1,5–7 dtk. Model non-chat (embedding/audio) gagal 404 sesuai sifatnya. Pilihan bagus: `hc/DeepSeek-V4.1-Flash` (2.009 ms), `hc/glm-5.3-flash` (1.905 ms), `hc/kimi-k3` (3.214 ms), `hc/spark-x2.5` (3.630 ms), `hc/Qwen3.8-Flash-Next` (6.795 ms), `hc/auto` (4.207 ms).
- **rs (provider aktif) masih hidup tapi menyusut**: fetch pertama 6 model, fetch berikutnya 4 model. `rs/deepseek-v4.1-flash-1017` mati (400 invalid_request, terkonfirmasi dua jalur: langsung + via 9r). Tes ulang terakhir: hanya `rs/kimi-k3.1-pro` (OK 17.431 ms) dan `rs/gpt-6-luna` (OK 74.672 ms) yang menjawab; `deepseek-v4-pro`, `glm-5.3-flash`, `minimax-m3.1-flash` menjadi 400. Provider aktif tidak diubah (rs tidak mati total).
- **ht habis kuota harian**: 0/9, semua 429 `free_group_daily_quota_reached` lalu circuit breaker terbuka.
- **ag (agentrouter)**: 0/3, semua content-blocked upstream (pola lama).
- **xi + as (xingchiapi)**: 403 `client_not_allowed` — upstream hanya menerima klien pemrograman tertentu.
- **agy (wrapper lokal)**: 0/5 — wrapper mengiklankan 5 model tetapi semuanya ditolak "Unknown model ID" oleh ACP. Daftar model wrapper basi/tidak cocok dengan yang diterima. Via 9r, `agy/gemini-4-hydrogen-*` menjawab tetapi isinya peringatan kuota ("Individual quota reached"), bukan jawaban model.
- **fp**: `particle` OK (14.014 ms langsung; 3.429 ms via 9r/freepi-proxy).
- **9r (9Router)**: 45/85 OK. Yang bagus: `ocv/*` (bridge VPS2, 1,4–4,9 dtk, 10/11 OK), `fp/*` via freepi-proxy (2,1–3,4 dtk), `BG/*` (9/9 OK, 4–32 dtk), `rs/*` dan `hc/*` mengikuti provider asalnya. Yang jelek: `oc/*` (provider opencode bawaan 9Router) 0/12 — hampir semua timeout 180 dtk; `htfxid/*` timeout/429; `ar/*` respons tanpa teks; `muse` 503.

### Perubahan kursi produksi (aturan Arman: model error saat dites diganti)

| Kursi | Sebelum | Sesudah | Alasan |
|---|---|---|---|
| M01 | `rs/deepseek-v4.1-flash-1017` | `rs/deepseek-v4-pro` → `rs/kimi-k3.1-pro` | Model lama 400 mati. Pengganti pertama (`deepseek-v4-pro`, OK 1.152 ms saat dipilih) ikut mati beberapa jam kemudian (400); diganti lagi ke `rs/kimi-k3.1-pro` yang OK 17.431 ms pada tes ulang terakhir. |

Kursi lain tidak diubah: M10 `hc/kimi-k3` OK, M02 `hc/Qwen3.8-Flash-Next` OK, M03 `hc/auto` OK, M04 `hc/DeepSeek-V4.1-Flash` OK, M05 `hc/spark-x2.5` OK. Provider aktif tetap rs (`prov-8de0a6aeed49c566`). Tidak ada provider yang dihapus.

Model pilihan untuk skenario Bagian 2: kursi uji utama `hc/DeepSeek-V4.1-Flash` (awalnya `hc/glm-5.3-flash`, diganti karena model itu mengulang langkah pada skenario panjang), kursi uji kedua `rs/kimi-k3.1-pro`.

## Bagian 2 — Skenario mudah→susah (semua fitur, termasuk nol pemakaian)

Dua suite dijalankan di instance uji terpisah (binary rilis v1.12.23, port 3199/3203, data-dir terpisah). Produksi VM/VPS tidak disentuh selain Bagian 1 dan tes UI baca-saja.

### Suite stub (model mock deterministik) — 26/26 lulus

Instance port 3199 + mock gateway lokal (`tests/mock-gateway.mjs`). Yang diuji adalah perilaku aplikasi, bukan kualitas model.

| Tingkat | Skenario | Hasil |
|---|---|---|
| 1 | S0 healthz; T1.1 chat+mention; T1.2 reaksi/rating/tag/pin; T1.3 pencarian; T1.4 unggah file + lampiran; T1.5 branching; T1.6 awalan `Tugas:` (pipeline 6 tahap + hasil akhir); T1.7 awalan `Gambar:`; T1.8 `/slash` template (tanpa teks → 400); T1.9 skill per kursi (terbukti masuk system prompt lewat gateway perekam) | 10/10 |
| 2 | T2.1 pesan terjadwal jatuh tempo; T2.2 template diskusi 2 langkah; T2.3 debat pro/kontra/rebuttal/kesimpulan; T2.4 voting; T2.5 uji A/B + pilih pemenang; T2.6 checkpoint+rewind; T2.7 ringkasan/kompaksi ruang; T2.8 ekspor per topik + PDF; T2.9 webhook ke penangkap lokal; T2.10 participants tambah/hapus; T2.11 API eksternal ber-token (benar 202, salah 401) | 11/11 |
| 3 | T3.1 chains 3 langkah + kondisi `contains:` dilewati; T3.2 chains cron `* * * * *` terpicu ticker; T3.3 autoresearch 2 iterasi; T3.4 server MCP lokal (tool terekspos di /api/tools); T3.5 RAG dokumen ruang (konteks terbukti masuk system prompt) | 5/5 |

Catatan jujur: putaran pertama 23/26 — tiga "gagal" (T2.1, T2.5, T3.1) ternyata balapan waktu di script uji (memeriksa sebelum pekerjaan async selesai); keadaan akhir ketiganya benar. Script diperbaiki (menunggu kondisi, bukan sekadar idle), instance diulang dari bersih: 26/26. Bukan bug aplikasi.

### Suite model nyata (kursi `hc/DeepSeek-V4.1-Flash`) — 12/13 selesai, 1 bukti lulus tanpa balasan akhir

Instance port 3203 dengan salinan data produksi (provider asli), ruang segar per skenario, bukti dicek dari filesystem/HTTP di luar klaim kursi.

| Skenario | Isi | Hasil + bukti luar |
|---|---|---|
| R3-GIT-A | create_project, write_file, git status, git_commit | completed 213 dtk; `.git` ada, `catatan.txt` ada |
| R3-GIT-B | git_branch create/checkout, append_file, git_stash push/pop | completed 254 dtk; satu `git_stash pop` gagal "No stash entries found" (push tidak men-stash), kursi memverifikasi ulang dengan git/read |
| R3-GIT-C | worktree_create/list/remove, project_snapshot create/list, env_file set/get/delete, export_project | completed 133 dtk; zip ekspor ada di `exports/` |
| R3-IMPORT | import_project dari zip ekspor + list_tree | completed 105 dtk; folder `projects/uji-git2-impor` ada |
| R3-DEBUG | debug_launch → breakpoint → step continue → inspect → step next → stop (proyek Go) | completed 129 dtk; semua tool debug ok |
| R3-MCP | panggil `mcp_uji_echo_text` (server MCP lokal) | completed 28 dtk; hasil persis `ECHO:halo-mcp` |
| R3-GHPUSH | github_push proyek uji-git2 | tool dipanggil, gagal jujur: "token GitHub belum diisi di Pengaturan" — celah lama, menunggu Arman mengisi token lewat Pengaturan |
| W1-RISET | web_search + fetch_url + summarize_url → ringkasan-riset.md | completed 138 dtk; file ada dan memuat "Canberra" |
| W2-TULIS | write draf.md → edit_file → pdf_from_markdown | completed 82 dtk; `draf.pdf` ada (811 byte) |
| W3-DATA | CSV 6 baris → csv_json → laporan-data.md | completed 125 dtk; laporan memuat total 840 (rata-rata 140) |
| W4-TERJEMAH | translate_text id>en → hasil-terjemahan.txt | completed 50 dtk; file ada |
| W5-RENCANA | current_time + currency_convert → rencana-perjalanan.md | completed 101 dtk; file ada (1.230 byte) |
| W6-PRESENTASI | presentasi.md → pdf_from_markdown | kedua tool berhasil dan file lengkap (`presentasi.pdf` 1.537 byte), tetapi balasan akhir kursi gagal: "Gagal membaca respons gateway: stream error" (provider, bukan aplikasi) |
| E2E-PRODUKSI | lihat di bawah | completed 694 dtk; bukti luar lulus |

Percobaan pertama R3-GIT (18 langkah dalam satu pesan, kursi `hc/glm-5.3-flash`, ruang bersama) timeout 1.200 dtk karena model mengulang langkah awal berulang kali. Dipecah menjadi A/B/C (4–9 langkah) + ruang segar per skenario + ganti model kursi uji → semua tuntas. Itu perilaku model, bukan bug aplikasi; tidak ada perubahan kode.

### Workflow ujung-ke-ujung: dari pembuatan sampai final produksi (E2E-PRODUKSI)

Proyek kecil nyata `halo-api` dikerjakan kursi di instance uji:

1. Ide/spec: `SPEC.md` ditulis kursi (endpoint `GET /healthz` → `{"status":"ok"}`, port dari env `PORT`, bawaan 3205).
2. Kode: `main.go` + `main_test.go` ditulis kursi.
3. Tes: `run_tests` hijau.
4. Build: `run_build` menghasilkan binary `halo-api`.
5. Deploy uji: `run_server` + `http_test GET /healthz` dari dalam aplikasi.
6. Verifikasi luar (script, bukan kursi): build ulang binary dari folder proyek, jalankan di port 3206, `GET /healthz` membalas `{"status":"ok"}`.

## UI/UX frontend VPS (Chromium) + log VPS

Tes baca-saja ke https://msgo.just-wrapper.my.id dengan Chromium (Playwright). Chromium di VM tidak bisa CONNECT lewat proxy egress (ERR_TUNNEL_CONNECTION_FAILED), jadi UI dites lewat tunnel SSH ke port internal VPS (3002) — aplikasi yang sama persis. Jalur publik diverifikasi terpisah: `GET /healthz` publik 200, `GET /api/state` tanpa PIN 401. Login memakai PIN yang diberikan Arman untuk tes ini (tidak ditulis di laporan/file/commit mana pun). Tidak ada data produksi VPS yang diubah (tidak mengirim pesan, tidak menyimpan pengaturan).

Screenshot: `docs/screenshots-2026-12-06/` — `vps-login-desktop.png`, `vps-main-desktop.png`, `vps-main-mobile.png`, `vps-settings-desktop.png`, `vps-workpanel-desktop.png`, `vps-gitpanel-desktop.png`.

Hasil:

- Login PIN bekerja; halaman utama tampil sesudah login (desktop 1280×800 dan mobile 390×844).
- Kecepatan: DOM login ±0,94 dtk, sesudah login sampai composer tampil ±0,87 dtk (lewat tunnel SSH).
- Desktop dan mobile tanpa overflow horizontal.
- Mobile: 7 target sentuh terukur < 28 px (ikon kecil di baris aksi pesan); baris tombol composer bisa digeser horizontal (tombol terakhir terpotong sebagian, sesuai desain geser).
- Panel Pengaturan terbuka; Panel Git terbuka lewat "Kerja ruang" → "Buka panel Git" (dialog menampilkan proyek `default`, branch, daftar file).
- Error konsol browser: 5× 401 dari permintaan sebelum login (wajar: halaman memuat state sebelum PIN dimasukkan). Tidak ada error JS lain.
- Di riwayat ruang Review (mobile) terlihat gelembung error lama dari 05:27 (HTTP 502 relay + circuit breaker) — sisa kejadian pagi itu, bukan error baru.

Log VPS (`/var/lib/musehood-go/logs/events-*.jsonl` + journal):

- healthz internal 3002 ok, service active, v1.12.23, NRestarts=0, aktif sejak 5 Des 08:26 UTC.
- 173 peristiwa (2–5 Des): tool 58, seat 34, provider 22, message 17, approval 15, system 13, provider_retry 10, backup 4.
- 27 peristiwa error-ish, terkonsentrasi 3–4 Des saat skenario uji: retry ke 9Router (503/koneksi gagal) dan 2 tool gagal lama (`delete_file`, `http_test` — sudah diperbaiki sesudahnya).
- Journal 6 Des: 115× WARN "gateway gagal sementara; reconnect" ke `https://9router.just-wrapper.my.id/v1/models` (context deadline exceeded), 0 ERROR, 0 panic sejak 1 Des.
- State VPS: 3 ruang (Utama/Coding/Review), 7 kursi, 55 pesan, 30 job; provider tunggal 9r; MUSE `9r/ocv/deepseek-v4.1-flash-free`, M10 `9r/rs/glm-5.3-flash`, M01–M05 model kosong; PIN aktif.
- Pola: tidak ada crash/panic. Kegagalan berulang hanya jalur VPS→9Router publik yang lambat/timeout pada health check.

## Celah tersisa

1. `github_push` + push nyata Panel Git: menunggu Arman mengisi token GitHub lewat Pengaturan Musehood (jangan lewat chat) + repo uji non-produksi.
2. W6: balasan akhir kursi gagal stream provider sesudah semua tool berhasil — tidak bisa diperbaiki dari sisi aplikasi; bukti file lengkap.
3. R3-GIT-B: satu `git_stash pop` gagal "No stash entries found" — push tidak men-stash perubahan saat itu; kursi memulihkan dengan verifikasi ulang. Layak ditelusuri bila stash dipakai nyata.
4. Wrapper agy lokal mengiklankan model yang ditolak ACP ("Unknown model ID") — daftar model wrapper perlu diselaraskan; di luar repo Musehood Go.
5. Provider rs menyusut dan berubah cepat (model OK pagi hari bisa 400 sore harinya) — kesehatan per model berkala (sudah ada sejak v1.12.23) tetap perlu dipantau; kursi M01 sudah dua kali diganti hari ini.
6. Service produksi VM restart beberapa kali selama tes (VM berganti 2× + restart service berkala) — watchdog memulihkan otomatis; beberapa tes model gagal karena koneksi terputus dan dites ulang.

## Status produksi sesudah tes

- VM: healthz ok v1.12.23; 1 ruang, 7 kursi, 319 pesan; provider aktif rs; M01 kini `rs/kimi-k3.1-pro`.
- VPS: https://msgo.just-wrapper.my.id healthz ok v1.12.23; API tanpa PIN 401; data tidak diubah.
- Instance uji (3199/3203) + mock sudah dimatikan. Tidak ada push/rilis/deploy. Commit lokal saja.

## Update 7 Des 2026 — M01 diganti lagi (rs mati total)

Arman memerintahkan M01 diganti ke model lain (7 Des 16:09 WIB). Penyebab: `rs/kimi-k3.1-pro` mati di upstream (403 `subscription_required`), lalu tes segar hari ini menunjukkan rs mati di semua jalur: via 9Router ketiga model rs 503 (~20 dtk), via gateway aplikasi (api.samp.team) ketiga model 522 (~20 dtk). `rs/gpt-6-luna` bahkan hilang dari `/v1/models` 9Router (83 model: rs tinggal 3, hc 21, htfxid 10, fp 3, agy 9, ocv 11).

Tes kandidat satu per satu (prompt "2+2=?", max_tokens 200, isi balasan diperiksa — bukan hanya status):

| Model | Hasil |
|---|---|
| rs/kimi-k3.1-pro | 503 via 9Router; 522 via samp.team — mati |
| rs/minimax-m3.1-flash | 503 via 9Router; 522 via samp.team — mati |
| rs/deepseek-v4.1-flash-1017 | 503 via 9Router; 522 via samp.team — mati |
| hc/DeepSeek-V4.1-Flash | 200, 10,2 dtk, jawab "2+2=4." — OK |
| hc/glm-5.3-flash | 200, 5,0 dtk, jawab "4." — OK |
| hc/spark-x2.5 | 200, 3,5 dtk, jawab "2+2=4" — OK |
| hc/Qwen3.8-Flash-Next | 200, 5,2 dtk, jawab "4" — OK |
| hc/kimi-k3 | 200, 21,0 dtk (sekali timeout 60 dtk) — lambat |
| fp/deepseek-v4.1-flash | 200, 36,6 dtk — lambat |

Catatan tes: max_tokens 30 membuat model reasoning kehabisan token sebelum isi keluar (`finish_reason: length`, content null) — tes diulang dengan max_tokens 200. Semua model hc sehat kecuali kimi-k3 yang lambat.

Pilihan: **M01 kini `hc/DeepSeek-V4.1-Flash`**. Alasan: sudah terbukti menjawab lewat jalur kursi aplikasi saat verifikasi rilis v1.12.24 (M04 memakai model yang sama dan menjawab "TL;DR — 2+2 = 4."). Alternatif lain juga sudah dipakai kursi lain (Qwen3.8 = M02, spark-x2.5 = M05, kimi-k3 = M10) atau punya catatan mengulang langkah di skenario panjang (glm-5.3-flash, 6 Des) — jadi duplikasi model dengan M04 tidak bisa dihindari bila memakai hc yang sehat. Provider aktif tetap rs (tidak diubah; rs tidak mati total sebagai provider, hanya modelnya yang sedang tidak menjawab — bila rs pulih, M01 bisa kembali ke rs).

Cara ganti: backup `data.json`, `systemctl stop musehood-go`, ubah `seats[code=M01].model`, `systemctl start` (API butuh PIN, jadi edit file langsung). Backup: `backups/data.json.bak-20261207-091712-pre-m01-change`.

Verifikasi: instance uji port 3201 (salinan data.json, PIN/Telegram/GitHub dikosongkan, produksi tidak disentuh) — `@M01 Jawab singkat: 2+2=?` dijawab "TL;DR: 2 + 2 = 4." dalam satu balasan, status completed (~20 dtk). Produksi VM sesudahnya: healthz v1.12.24, `/api/state` tanpa auth 401, M01 = `hc/DeepSeek-V4.1-Flash` di data.json. VPS tidak diubah: M01 VPS memang kosong sejak 6 Des, healthz v1.12.24, `/api/state` 401.

Insiden: perintah `pkill -f "musehood-go-v1.12.24"` untuk mematikan instance uji ikut mematikan service produksi (pola nama sama) — service hidup lagi sendiri via `Restart=always` (~1 menit mati). Jangan pakai pkill dengan pola nama binary; matikan instance uji dengan PID-nya.
