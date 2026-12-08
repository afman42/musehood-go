# Audit ambient authority — Musehood Go

Tanggal: 2026-12-08. Repo HEAD `3729709` (v1.12.25). Audit read-only:
hanya baca kode, tidak ada perilaku diubah. Rujukan `berkas:baris` memakai
HEAD itu. "Ambient authority" di sini berarti hak yang didapat komponen
dari tempatnya berjalan, bukan dari yang diserahkan kepadanya. Yang tidak
bisa dipastikan dari kode ditandai **GAP**.

## Ringkasan

1. Tool membaca env/file di luar proyek: **ya** — lihat §1.
2. Server MCP membawa env berisi rahasia: **ya** — lihat §2.
3. Pekerja bisa menulis respons untuk job kursi lain: **ya** — lihat §3.
4. Satu kursi nakal bisa merusak kursi lain: **sebagian ya** — lihat §4.
   Sekat yang sudah ada: persetujuan pemilik, `DisabledTools` per kursi,
   scope memori, penjaga SSRF, dan sandbox bwrap bila tersedia. Celah yang
   tersisa: proyek tidak terikat ke kursi, dan semua kursi berbagi satu
   proses, satu mutex, dan satu blob state.

## 1. Tool yang membaca env/file di luar proyek

### 1.1 Variabel lingkungan proses server

| Tool / kode | Yang dibaca | Catatan |
|---|---|---|
| `browser_open`, `browser_screenshot`, `browser_links` (`tools_browser.go:45,145`) | `HTTPS_PROXY`, `https_proxy`, `HTTP_PROXY`, `http_proxy` — termasuk user/pass proxy | Kredensial proxy diteruskan ke Chromium lewat forwarder lokal / auth CDP. Bila server jalan tanpa proxy, tidak ada yang bocor. |
| `screenshot_url`, `pdf` (`tools_extra.go:19`) | `MUSEHOOD_CHROMIUM`, `CHROME_BIN` | Hanya path binary; dipakai bila ada. |
| `ast_grep` (`tools_ast.go:30,72-74`) | `MUSEHOOD_AST_GREP` (path binary) | Proses anak jalan dengan env bersih: `PATH`, `HOME=/tmp`, `NO_COLOR=1`. |
| `debug` DAP (`tools_debug.go:130,560`) | `MUSEHOOD_DLV` (path delve) | Delve mendengarkan di `127.0.0.1` dengan port acak. |
| `execute` (`tools_eval.go:215-217`) | — (tidak membaca env host) | Proses anak jalan dengan env bersih: `PATH`, `HOME=/tmp`, `NO_COLOR=1`. |
| `run_code`, `run_shell`, `run_build`, `run_tests` (`sandbox.go:101-120`) | — (tidak membaca env host) | Tanpa bwrap, env disusun ulang: `PATH` minimal, `HOME=<folder proyek>`, `GOPROXY=off`, `CGO_ENABLED=0`. Env host (termasuk API key) tidak diteruskan. |
| Profil pemilik (`humans.go:42-45`) | `MUSEHOOD_HUMANS_PATH`, bila tidak ada: `~/.humans/HUMANS.md` | File di luar proyek, sengaja dibaca sebagai lapisan preferensi. |
| Saklar server (`sandbox.go:33`, `storage.go:33`, `tools_github.go:30`) | `MUSEHOOD_NO_BWRAP`, `MUSEHOOD_STORAGE`, `MUSEHOOD_GITHUB_API` | Bukan tool kursi; dibaca saat server jalan. |

### 1.2 File di luar folder proyek

- **Folder proyek terkunci oleh nama.** `ensureProject`
  (`tools_code.go:57-60`) hanya menerima nama proyek huruf kecil, angka,
  `-`, `_`, maks 41 karakter — `projectDir` (`tools_code.go:35-37`)
  menempel nama itu di bawah `<data>/projects/`, jadi `../` tidak bisa
  lolos lewat nama proyek.
- **`.env` proyek bisa dibaca dan ditulis kursi** lewat tool `env_file`
  (`tools_code_ops.go:182`): membaca `<proyek>/.env`. Nilai ditampilkan
  tersamar (`maskEnvValue`, `tools_code_ops.go:169-173`), tapi kursi yang
  memegang tool itu tetap melihat isi mentah lewat hasil tool lain
  (mis. `read_file` pada `.env` — **GAP**: tidak diperiksa apakah
  `read_file` menolak `.env`; pola berbahaya di `tools_sandbox.go:36`
  hanya memicu persetujuan, bukan penolakan).
- **Tool kustom dan skill dimuat dari disk.** Tool kustom dibaca dari
  `<data>/tools/` (`tools_custom.go:139-154`); skill dimuat dari folder
  skill lokal. Isi file itu adalah kode yang dijalankan server — siapa
  bisa menulis ke folder itu bisa menambah tool. **GAP**: tidak diperiksa
  siapa (selain pemilik lewat API) bisa menulis ke folder itu; folder
  `<data>` sendiri berizin 0700 dan dimiliki user server.
- **Tool file (`read_file`, `write_file`, `edit_file`, `delete_file`,
  `download_file`, `zip_files`, `unzip_file`) bekerja pada proyek atau
  jalur sandbox** (`tools_files.go:429-441`, `sandboxPath`). Apakah
  `sandboxPath` menolak jalur absolut di luar data dir tidak diverifikasi
  dalam audit ini — **GAP**.
- **Git.** Tool `git_push`, `commit`, dan alur commit (`tools_code_git.go:73`)
  menjalankan `git` di folder proyek. Remote dan kredensial git berasal
  dari konfigurasi git proyek/user server, bukan dari kursi — tapi kursi
  yang boleh `git_push` bisa mendorong ke remote apa pun yang sudah
  terkonfigurasi di proyek itu.
- **Browser/Chromium.** Tool browser menjalankan Chromium headless dengan
  `--ignore-certificate-errors` (`tools_browser.go:155-158`) dan profil
  sementara; ia bisa membuka URL publik apa pun (penjaga SSRF di §4.3).

### 1.3 Yang tidak ditemukan

- Tidak ada tool kursi yang membaca `data.json`, `worker-token.txt`,
  atau file rahasia di `<data>` secara langsung — tapi lihat §4.1: shell
  tanpa sandbox berjalan sebagai user server dan bisa membaca apa pun
  yang bisa dibaca user itu, termasuk `<data>`, bila pemilik menyetujui
  perintahnya.

## 2. Server MCP dan env berisi rahasia

- **Env MCP disimpan di state.** Tiap server MCP punya `Env
  map[string]string` (`mcp.go:51`) yang ditulis ke `data.json`
  (pengaturan). Nilai env tidak pernah keluar lewat API: `stateLocked`
  mengosongkan nilainya (`store_state.go`, komentar "Nilai env server
  MCP tidak pernah keluar lewat state"), tampilan server hanya membawa
  nama kunci (`mcpServerViewsLocked`, `mcp.go:219-248`), dan cadangan
  juga mengosongkan nilainya (`backup.go:32-37`).
- **Tapi proses MCP mewarisi semua env server.** `startMCPSession`
  (`mcp_transport.go:38-42`) menjalankan `cmd.Env = os.Environ()` lalu
  menimpa/menambah `cfg.Env`. Akibatnya tiap server MCP lokal melihat
  seluruh variabel lingkungan proses server — termasuk kredensial proxy
  (`HTTPS_PROXY` ber-userinfo) dan apa pun yang diwariskan service
  systemd ke proses itu.
- **Perintah MCP bebas.** `Command`/`Args`/`Cwd` ditentukan pemilik saat
  menambah server (`mcp.go:44-51`, `upsertMCPServerLocked`,
  `mcp.go:250-290`). Server MCP berjalan sebagai user server, tanpa
  sandbox. Tool MCP (`mcp_<server>_<tool>`, `tools.go:1015-1017`) bisa
  dipakai kursi mana pun yang tidak menonaktifkannya — tidak ada batas
  per kursi untuk server MCP tertentu (**GAP**: tidak diverifikasi
  apakah `DisabledTools` per kursi berlaku untuk nama `mcp_*`; daftar
  `DisabledTools` sendiri hanya berisi nama tool, jadi secara teori bisa
  dipakai untuk itu, tapi tidak ada yang menegakkannya per server).
- **Nilai env MCP didaftarkan sebagai rahasia redaksi**
  (`http.go:303-307`, `upsertMCPServerLocked`): bila nilai itu muncul di
  keluaran tool, ia disamarkan. Ini melindungi dari bocor lewat teks,
  bukan dari dibaca proses MCP itu sendiri.

## 3. Pekerja Muse dan antrean

- **Satu token global, tanpa masa berlaku, tanpa ikatan kursi.**
  `WorkerToken` dibuat sekali saat server pertama jalan
  (`http.go:222-227`, 32 byte acak hex), disimpan di `data.json`
  (`store_types.go:656-658`) dan ditulis ke `worker-token.txt` (0600,
  `http.go:310-313`). Token tidak kedaluwarsa dan tidak terikat ke
  pekerja atau kursi mana pun. Sebelum item ini, tidak ada cara
  memutarnya tanpa mengedit state manual.
- **Pekerja melihat semua permintaan.** `GET /api/queue/muse`
  mengembalikan semua request yang menunggu (`pendingLocked`,
  `queue.go:58-75`) — dari semua kursi dan semua ruang — kepada siapa
  pun yang memegang token. Tiap request berisi prompt lengkap dan
  `chatContext` (ringkasan ruang + sampai 80 pesan terakhir,
  `prompts.go:75-80,82-95`).
- **Pekerja bisa menjawab job kursi mana pun.** `POST
  /api/queue/muse/<id>` (`http_api.go:1000-1026`, `workerRespond`)
  hanya memeriksa: token sah, id antrean aktif, dan belum ada respons
  (409 bila sudah ada). `validateWorker` (`queue.go:98-124`) hanya
  memeriksa bentuk: batas 100.000 karakter, `imageUrl` wajib untuk
  gambar, teks tidak kosong. Tidak ada pemeriksaan "pekerja ini memang
  ditugasi id ini" atau "id ini milik kursi X". Jadi pemegang token bisa:
  - menjawab request kursi lain dengan teks apa pun (teks itu masuk
    sebagai balasan kursi itu),
  - mengarang `toolCalls` dan `rollout` (`workerReply`,
    `queue.go:17-24` — kedua field itu diteruskan tanpa verifikasi),
  - melaporkan `error` palsu sehingga langkah kursi lain gagal.
  Respons pertama menang; respons kedua ditolak 409 — tidak ada cara
  membedakan respons sah dari respons penyerobot.
- **Pekerja tidak bisa memakai token untuk API pemilik.**
  `authorizeAPI` (`auth.go:144-181`) memisah jalur: token pekerja hanya
  berlaku untuk `/api/queue/muse*`, dan cookie sesi tidak berlaku untuk
  antrean (diuji `depth_security_test.go:80-113`). Token pekerja juga
  tidak pernah keluar lewat `/api/state` (`store_state.go:144`,
  diuji `depth_a_test.go:128-131`).
- **Batas kepercayaan token.** Token hanya kredensial jaringan. Pekerja
  yang berjalan di mesin yang sama sebagai user server yang sama sudah
  bisa membaca `data.json`/`worker-token.txt` langsung dari disk —
  token tidak menambah atau mengurangi hak itu. Ancaman yang ditutup
  rotasi token adalah bocor lewat jaringan/log, bukan akses disk lokal.

## 4. Bisakah satu kursi nakal merusak kursi lain?

Jawaban: **ya, sebagian — lewat proyek bersama dan lewat state bersama;
tidak lewat memori atau lewat jaringan privat.**

### 4.1 Yang bisa dilakukan kursi nakal

- **Menulis/menghapus file proyek kursi lain.** Tool file menerima
  `project:<nama>` dari argumen kursi (`parseProjectArg`,
  `tools_code.go:40-54`). Tidak ada ikatan proyek-ke-kursi: kursi mana
  pun bisa menyebut proyek mana pun. `write_file`/`edit_file`/
  `delete_file`/`apply_patch` pada proyek lain tidak dicegah di tingkat
  tool. `delete_file` dan `rewind` butuh persetujuan pemilik
  (`tools_files.go:455`, `tools_checkpoint.go:149`) — jadi kerusakan
  butuh pemilik menekan "setuju" (atau pemilik tidak menjawab 180 detik
  dan aksi batal, `tools_sandbox.go:20,95-113`). `write_file`/
  `edit_file` **tidak** butuh persetujuan — **GAP**: tidak diverifikasi
  apakah ada kebijakan `allow/prompt/deny` per tool yang menahan tulis
  file; dokumen menyebut kebijakan itu ada di Pengaturan (AGENTS.md),
  tapi penegakannya tidak ditelusuri dalam audit ini.
- **Memotong riwayat ruang bersama.** Tool `rewind`
  (`tools_checkpoint.go:125-168`) memotong pesan sesudah checkpoint di
  ruang tempat kursi bekerja — ruang itu dipakai semua kursi di
  dalamnya. Butuh persetujuan pemilik.
- **Menghabiskan anggaran bersama.** Semua kursi berbagi satu proses,
  satu mutex global (`http.go:72`), satu ticker 750 ms, dan satu blob
  `data.json`. Satu job boros tool (12 ronde) menahan giliran job lain;
  tidak ada jatah per kursi. Biaya provider dan `dailyLimitUsd`
  (`store_types.go:356,375`) dicatat per kursi, tapi penegakan batas
  harian tidak ditelusuri di sini — **GAP**.
- **Shell tanpa sandbox.** Bila bubblewrap tidak tersedia, perintah
  proyek berjalan langsung sebagai user server
  (`tools_code_exec.go:111-121`, `projectDirectEnv`,
  `sandbox.go:101-120`) dan butuh persetujuan pemilik
  (`projectExecFallbackBlocked`, `tools_sandbox.go:104-122`). Sekali
  disetujui, shell itu bisa membaca/menulis apa pun yang bisa diakses
  user server — termasuk proyek kursi lain dan `<data>`. Pola berbahaya
  (`dangerousCodePatterns`, `tools_sandbox.go:28-44`) hanya memicu
  persetujuan, bukan penolakan: pola yang tidak dikenal lolos tanpa
  persetujuan tambahan. Dengan bwrap tersedia, perintah terkurung di
  folder proyek (`projectSandboxArgs`, `tools_code_exec.go:43-88`).
  `run_shell` selalu butuh persetujuan pemilik (`tools.go:167`).

### 4.2 Yang sudah tersekat

- **Memori.** `memoryVisible` (`memory_semantic.go:189-191`): memori
  scope `seat` hanya terlihat kursi pemiliknya; `memory_edit`
  menegakkan scope itu (perbaikan `9c11f50`). Memori scope umum tetap
  terlihat semua kursi — itu disengaja.
- **Jaringan privat.** `http_post`, `fetch_url`, dan tool browser
  memakai `checkPublicURL` (`tools_web.go:74-93`): loopback, privat,
  link-local, dan multicast ditolak, termasuk lewat redirect
  (`checkRedirectPublic`, `tools_web.go:99-104`). Jadi kursi tidak bisa
  memanggil `127.0.0.1:20128` (9Router) atau service lokal lain lewat
  tool HTTP. Pengecualian: `http_test` sengaja boleh menjangkau server
  proyek lokal yang dijalankan `run_server` (`tools.go:173`).
- **Perkakas per kursi.** `DisabledTools` per kursi dan per ruang
  (`depth2_parallel.go:16-37`, `personas.go:10,51,85`) membatasi tool
  yang bisa dipanggil kursi itu. Ini daftar nama — penegakannya ada di
  jalur pemanggilan tool, bukan di tiap tool.
- **Aksi merusak butuh pemilik.** `run_shell`, `delete_file`, `rewind`,
  `http_post`, dan kode berbahaya butuh persetujuan pemilik dengan
  batas 180 detik (`requestApproval`, `tools_sandbox.go:72-113`).
  Persetujuan adalah satu-satunya attenuation yang benar-benar ada
  (sesuai Bingkai 3 laporan reframe).
- **Jejak audit.** `ToolLog` 5.000 entri FIFO (`tools.go:660`) dan
  `eventlog` JSONL append-only mencatat aksi tool — tapi FIFO memotong
  bukti lama, dan tidak ada ekspor otomatis sebelum terpotong.

### 4.3 GAP (belum dipastikan)

1. Apakah `sandboxPath` menolak jalur absolut di luar `<data>` untuk
   tool file non-proyek.
2. Apakah `read_file` menolak `.env` atau file rahasia lain.
3. Apakah kebijakan `allow/prompt/deny` per tool di Pengaturan menahan
   `write_file`/`edit_file` tanpa persetujuan.
4. Apakah `DisabledTools` berlaku untuk tool `mcp_*`.
5. Apakah `dailyLimitUsd` menolak panggilan baru dari kursi yang sudah
   melewati batas (khususnya jalur streaming).
6. Apakah satu kursi bisa membaca pesan/memori ruang lain lewat tool
   (mis. `search` lintas ruang) — konteks job hanya berisi ruangnya
   sendiri, tapi tool pencari tidak ditelusuri.
7. Apakah dua proses server dengan `DATA_DIR` sama bisa jalan bersamaan
   tanpa file lock (disebut di laporan reframe §4 butir 2 sebagai fakta
   deep-dive storage; tidak diverifikasi ulang di sini).

## 5. Yang berubah oleh item ini (rotasi token pekerja)

- Endpoint `POST /api/worker-token/regenerate` + tombol di Pengaturan
  (mengikuti pola `external-token/regenerate`, `http_api.go:140`).
  Token lama langsung tidak berlaku; `worker-token.txt` ditulis ulang.
- Masa berlaku page-session **tidak** diubah dari 7 hari — lihat
  `docs/` atau laporan item: tidak ada mekanisme refresh berjalan
  (sliding refresh), jadi masa lebih pendek memaksa pemilik masuk ulang
  di tengah kerja dan bisa memutus SSE yang sedang berjalan; manfaatnya
  kecil karena `?ps=` hanya dipakai SSE dan konten pengguna, dan
  page-session sudah hilang tiap refresh halaman.
