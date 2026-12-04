# Ronde semua-tool: 120 tool dalam skenario gabungan (4 Des 2026)

Perintah Arman 4 Des 2026 08:02 WIB: "Gunakan semua tools, gabungkan
semua skenario selain koding. Tambah atau update terbaru." Urutan
non-koding dulu, lalu kelompok koding. Tiap tool dipakai nyata oleh
kursi minimal sekali; bukti dari tool-log + file/output, bukan klaim
kursi.

## Ringkasan

- **116/120 tool terbukti OK** (entri tool-log `ok=true` pada
  2026-12-04 dari kursi uji C01/C02, gabungan produksi VM +
  instance uji terpisah).
- **4 tool gagal karena batas layanan luar** (bukan bug Musehood):
  `generate_image`, `github_push`, `translate_text`,
  `youtube_transcript` — error persis di bagian Celah.
- **2 bug diperbaiki** (commit lokal, tanpa push/rilis/deploy):
  parser blok tool menerima tanda kutip liar sesudah nama tool
  (`1df82b8`), dan `lsp_rename` mengulang sekali pada error gopls
  "no views" (commit ronde ini).
- Model kursi uji: produksi VM memakai `rs/minimax-m3.1-flash` +
  `rs/kimi-k3.1-pro` (dites ulang 08:04 WIB; hc 521, ht 429,
  xi 403 saat itu). Sesudah perintah Arman 10:48 WIB provider rs
  jadi aktif dengan 2 model hasil fetch ulang —
  `rs/deepseek-v4.1-flash-1017` (utama, tes 2,3 dtk) +
  `rs/minimax-m3.1-flash` (kedua, 43,3 dtk) — dan fallback
  `agy/gemini-4-hydrogen-medium` (10:50 WIB, tes 2,9 dtk) disiapkan
  tetapi tidak perlu dipakai: batch instance uji selesai dengan
  deepseek tanpa error gateway.

## Metode

- Katalog live dari `GET /api/tools`: 119 builtin + 1 custom
  `cuaca` = 120.
- Driver Python (`~/workspace/alltools/driver.py`, di luar repo):
  kursi sementara C01/C02, ruang segar per skenario, persetujuan
  otomatis, jawaban pertanyaan otomatis, tunggu job terminal +
  idle (menangkap job kelanjutan), bukti dari tool-log per kursi.
- 33 skenario: non-koding N01–N14 (dengan sub-bagian a/b),
  koding C01–C06, destruktif/berisiko di instance uji terpisah
  (binary HEAD, port 3199, data salinan): R01–R04, D01, P01–P06.
- Satu balasan per skenario; job yang error di gateway sering
  dilanjutkan aplikasi sebagai job baru — tool tetap tereksekusi
  dan tercatat di tool-log, jadi status job ≠ status tool.

## Hasil per skenario

| Skenario | Tempat | Status job | Tool OK (bukti tool-log) |
|---|---|---|---|
| N01 | VM produksi | completed (157 dtk) | `cuaca`, `currency_convert`, `current_time`, `password_gen`, `text_to_speech`, `tool_info` |
| N02a | VM produksi | completed (85 dtk) | `fetch_url`, `summarize_url`, `web_search` |
| N03 | VM produksi | completed (100 dtk) | `browser_links`, `browser_open`, `browser_screenshot`, `rss_feed`, `screenshot_url` |
| N04 | VM produksi | completed (254 dtk) | `browser_capture`, `browser_click`, `browser_open`, `browser_snapshot`, `browser_tabs`, `browser_type`, `fetch_url` |
| N05 | VM produksi | completed (270 dtk) | `convert_image`, `image_caption`, `image_info`, `ocr_image`, `qr_code`, `resize_image`, `run_code`, `write_file`; gagal: `generate_image` |
| N06a | VM produksi | completed (106 dtk) | `csv_json`, `pdf_from_markdown`, `pdf_text`, `read_file`, `write_file` |
| N06b | VM produksi | completed (178 dtk) | `download_file`, `file_hash`, `list_files`, `unzip_file`, `zip_files` |
| N07 | VM produksi | completed (286 dtk) | `append_file`, `delete_file`, `edit_file`, `list_files`, `read_file`, `write_file` |
| N09 | VM produksi | error (206 dtk) | `copy_file`, `find_files`, `list_tree`, `memory_recall`, `memory_retain`, `memory_save`, `move_file`, `search_code` |
| N10 | VM produksi | completed (265 dtk) | `memory_edit`, `memory_recall`, `memory_reflect`, `memory_retain`, `memory_save`, `todo_add`, `todo_list`, `todo_scan`, `todo_update` |
| N11 | VM produksi | completed (94 dtk) | `hub_delegate`, `hub_delegation`, `hub_message`, `hub_processes` |
| N11b | VM produksi | error(msg) (5 dtk) | — |
| N12 | VM produksi | completed (84 dtk) | `check_subagent`, `hub_inbox`, `hub_processes`, `send_input`, `spawn_subagent`, `wait_subagent` |
| N13a | VM produksi | error (53 dtk) | — |
| N13b | VM produksi | completed (112 dtk) | `ask_question`, `learn`, `manage_skill`, `skill` |
| N14 | VM produksi | completed (241 dtk) | `http_post`, `hub_processes`, `run_server`, `run_shell`; gagal: `http_test` |
| C01 | VM produksi | completed (215 dtk) | `create_project`, `format_code`, `list_tree`, `run_build`, `run_lint`, `run_tests` |
| C02a | VM produksi | completed (162 dtk) | `dependency_graph`, `find_references`, `outline`, `read_file_lines`, `run_build`, `run_tests` |
| C02b | VM produksi | completed (422 dtk) | `allowlist_shell`, `complexity_report`, `list_tree`, `security_scan`; gagal: `generate_tests` |
| C03a | VM produksi | error (46 dtk) | — |
| C03b | VM produksi | error (113 dtk) | — |
| C03c | VM produksi | completed (64 dtk) | `ast_edit`, `ast_grep`, `lsp_definition`, `lsp_diagnostics`, `read_file_lines`; gagal: `lsp_rename` |
| C05 | VM produksi | completed (181 dtk) | `allowlist_shell`, `debug_breakpoint`, `github_actions`, `github_read`, `github_search`, `read_file_lines` |
| C06a | VM produksi | completed (419 dtk) | `allowlist_shell`, `eval`, `run_code`, `run_shell` |
| C06b | VM produksi | error(msg) (213 dtk) | `current_time`, `eval`, `execute`, `hub_processes`, `hub_stop` |
| N02b | VM produksi | completed (169 dtk) | `rss_feed`; gagal: `translate_text`, `youtube_transcript` |
| N08a | VM produksi | error (133 dtk) | — |
| N08b | VM produksi | error (365 dtk) | — |
| C04 | VM produksi | error (181 dtk) | — |
| P01 | VM produksi | completed (269 dtk) | `apply_patch`, `edit_many`, `generate_tests`, `list_tree`, `mkdir`, `read_file`, `read_file_lines`, `run_tests`, `write_file` |
| P02 | VM produksi | completed (134 dtk) | `copy_file`, `read_file_lines`, `tool_info`; gagal: `lsp_rename` |
| P03 | VM produksi | completed (186 dtk) | `run_server`; gagal: `http_test` |
| D01 | instance uji | completed (114 dtk) | `create_project`, `debug_breakpoint`, `debug_inspect`, `debug_launch`, `debug_step`, `debug_stop`, `read_file` |
| R01 | instance uji | completed (53 dtk) | `append_file`, `create_project`, `git`, `git_branch`, `git_commit`, `git_stash`, `write_file` |
| R02a | instance uji | completed (32 dtk) | `export_project`, `project_snapshot`, `worktree_create`, `worktree_list`, `worktree_remove`; gagal: `import_project` |
| R02b | instance uji | completed (28 dtk) | `delete_file`, `env_file`, `list_tree`, `mkdir` |
| R03a | instance uji | completed (12 dtk) | `checkpoint` |
| R03b | instance uji | completed (16 dtk) | `rewind` |
| R04 | instance uji | completed (36 dtk) | `list_tree`, `run_shell`; gagal: `allowlist_shell`, `github_push` |
| C01 | instance uji | completed (24 dtk) | `create_project`, `format_code`, `list_tree`, `run_build`, `run_lint`, `run_tests` |
| P01 | instance uji | completed (24 dtk) | `generate_tests`, `read_file`, `run_tests`, `write_file` |
| P02 | instance uji | completed (37 dtk) | `lsp_rename`, `read_file_lines` |
| P04 | instance uji | completed (21 dtk) | `http_test`, `run_server` |
| P05 | instance uji | completed (26 dtk) | `import_project`, `list_tree` |
| P06 | instance uji | completed (21 dtk) | —; gagal: `translate_text`, `youtube_transcript` |
Catatan atribusi: tool dari job kelanjutan bisa tercatat pada
jendela skenario berikutnya; angka ok/gagal per tool di matriks
bawah dihitung dari seluruh tool-log kursi uji hari itu, bukan
per jendela skenario.

## Matriks 120 tool

| Tool | Hasil | Skenario (atribusi jendela) | Tool-log hari ini |
|---|---|---|---|
| `allowlist_shell` | OK | C02b, C05, C06a | 20 ok / 5 gagal |
| `append_file` | OK | N07, R01 | 7 ok / 0 gagal |
| `apply_patch` | OK | P01 | 3 ok / 2 gagal |
| `ask_question` | OK | N13b | 2 ok / 0 gagal |
| `ast_edit` | OK | C03c | 4 ok / 0 gagal |
| `ast_grep` | OK | C03c | 2 ok / 0 gagal |
| `browser_capture` | OK | N04 | 4 ok / 0 gagal |
| `browser_click` | OK | N04 | 4 ok / 0 gagal |
| `browser_links` | OK | N03 | 4 ok / 0 gagal |
| `browser_open` | OK | N03, N04 | 12 ok / 0 gagal |
| `browser_screenshot` | OK | N03 | 4 ok / 0 gagal |
| `browser_snapshot` | OK | N04 | 8 ok / 0 gagal |
| `browser_tabs` | OK | N04 | 8 ok / 0 gagal |
| `browser_type` | OK | N04 | 8 ok / 0 gagal |
| `check_subagent` | OK | N12 | 8 ok / 0 gagal |
| `checkpoint` | OK | R03a | 1 ok / 0 gagal |
| `complexity_report` | OK | C02b | 2 ok / 0 gagal |
| `convert_image` | OK | N05 | 4 ok / 0 gagal |
| `copy_file` | OK | N09, P02 | 7 ok / 0 gagal |
| `create_project` | OK | C01, D01, R01, C01 | 7 ok / 2 gagal |
| `csv_json` | OK | N06a | 8 ok / 0 gagal |
| `currency_convert` | OK | N01 | 4 ok / 0 gagal |
| `current_time` | OK | N01, C06b | 6 ok / 0 gagal |
| `debug_breakpoint` | OK | C05, D01 | 3 ok / 2 gagal |
| `debug_inspect` | OK | D01 | 1 ok / 0 gagal |
| `debug_launch` | OK | D01 | 1 ok / 5 gagal |
| `debug_step` | OK | D01 | 1 ok / 0 gagal |
| `debug_stop` | OK | D01 | 1 ok / 0 gagal |
| `delete_file` | OK | N07, R02b | 5 ok / 12 gagal |
| `dependency_graph` | OK | C02a | 4 ok / 0 gagal |
| `download_file` | OK | N06b | 4 ok / 0 gagal |
| `edit_file` | OK | N07 | 4 ok / 0 gagal |
| `edit_many` | OK | P01 | 1 ok / 0 gagal |
| `env_file` | OK | R02b | 5 ok / 0 gagal |
| `eval` | OK | C06a, C06b | 6 ok / 0 gagal |
| `execute` | OK | C06b | 2 ok / 1 gagal |
| `export_project` | OK | R02a | 1 ok / 0 gagal |
| `fetch_url` | OK | N02a, N04 | 16 ok / 2 gagal |
| `file_hash` | OK | N06b | 4 ok / 0 gagal |
| `find_files` | OK | N09 | 14 ok / 0 gagal |
| `find_references` | OK | C02a | 2 ok / 0 gagal |
| `format_code` | OK | C01, C01 | 3 ok / 0 gagal |
| `generate_image` | gagal (layanan luar) | — | 0 ok / 6 gagal |
| `generate_tests` | OK | P01, P01 | 2 ok / 2 gagal |
| `git` | OK | R01 | 1 ok / 1 gagal |
| `git_branch` | OK | R01 | 4 ok / 0 gagal |
| `git_commit` | OK | R01 | 2 ok / 0 gagal |
| `git_stash` | OK | R01 | 1 ok / 0 gagal |
| `github_actions` | OK | C05 | 2 ok / 0 gagal |
| `github_push` | gagal (layanan luar) | — | 0 ok / 2 gagal |
| `github_read` | OK | C05 | 2 ok / 0 gagal |
| `github_search` | OK | C05 | 2 ok / 2 gagal |
| `http_post` | OK | N14 | 2 ok / 0 gagal |
| `http_test` | OK | P04 | 3 ok / 7 gagal |
| `hub_delegate` | OK | N11 | 2 ok / 0 gagal |
| `hub_delegation` | OK | N11 | 2 ok / 0 gagal |
| `hub_inbox` | OK | N12 | 4 ok / 0 gagal |
| `hub_message` | OK | N11 | 2 ok / 0 gagal |
| `hub_processes` | OK | N11, N12, N14, C06b | 10 ok / 0 gagal |
| `hub_stop` | OK | C06b | 4 ok / 0 gagal |
| `image_caption` | OK | N05 | 4 ok / 0 gagal |
| `image_info` | OK | N05 | 4 ok / 0 gagal |
| `import_project` | OK | P05 | 1 ok / 1 gagal |
| `learn` | OK | N13b | 2 ok / 0 gagal |
| `list_files` | OK | N06b, N07 | 22 ok / 0 gagal |
| `list_tree` | OK | N09, C01, C02b, P01, R02b, R04, C01, P05 | 28 ok / 0 gagal |
| `lsp_definition` | OK | C03c | 4 ok / 0 gagal |
| `lsp_diagnostics` | OK | C03c | 2 ok / 0 gagal |
| `lsp_references` | OK | — | 4 ok / 0 gagal |
| `lsp_rename` | OK | P02 | 2 ok / 4 gagal |
| `manage_skill` | OK | N13b | 10 ok / 4 gagal |
| `memory_edit` | OK | N10 | 2 ok / 0 gagal |
| `memory_recall` | OK | N09, N10 | 8 ok / 0 gagal |
| `memory_reflect` | OK | N10 | 2 ok / 0 gagal |
| `memory_retain` | OK | N09, N10 | 6 ok / 0 gagal |
| `memory_save` | OK | N09, N10 | 4 ok / 0 gagal |
| `mkdir` | OK | P01, R02b | 12 ok / 0 gagal |
| `move_file` | OK | N09 | 4 ok / 3 gagal |
| `ocr_image` | OK | N05 | 4 ok / 0 gagal |
| `outline` | OK | C02a | 2 ok / 0 gagal |
| `password_gen` | OK | N01 | 4 ok / 0 gagal |
| `pdf_from_markdown` | OK | N06a | 6 ok / 0 gagal |
| `pdf_text` | OK | N06a | 4 ok / 0 gagal |
| `project_snapshot` | OK | R02a | 2 ok / 0 gagal |
| `qr_code` | OK | N05 | 4 ok / 0 gagal |
| `read_file` | OK | N06a, N07, P01, D01, P01 | 37 ok / 0 gagal |
| `read_file_lines` | OK | C02a, C03c, C05, P01, P02, P02 | 25 ok / 4 gagal |
| `resize_image` | OK | N05 | 4 ok / 0 gagal |
| `rewind` | OK | R03b | 1 ok / 0 gagal |
| `rss_feed` | OK | N03, N02b | 10 ok / 8 gagal |
| `run_build` | OK | C01, C02a, C01 | 5 ok / 0 gagal |
| `run_code` | OK | N05, C06a | 38 ok / 2 gagal |
| `run_lint` | OK | C01, C01 | 3 ok / 0 gagal |
| `run_server` | OK | N14, P03, P04 | 22 ok / 0 gagal |
| `run_shell` | OK | N14, C06a, R04 | 24 ok / 0 gagal |
| `run_tests` | OK | C01, C02a, P01, C01, P01 | 7 ok / 0 gagal |
| `screenshot_url` | OK | N03 | 4 ok / 0 gagal |
| `search_code` | OK | N09 | 6 ok / 0 gagal |
| `security_scan` | OK | C02b | 2 ok / 0 gagal |
| `send_input` | OK | N12 | 2 ok / 0 gagal |
| `skill` | OK | N13b | 8 ok / 0 gagal |
| `spawn_subagent` | OK | N12 | 4 ok / 0 gagal |
| `summarize_url` | OK | N02a | 8 ok / 0 gagal |
| `text_to_speech` | OK | N01 | 4 ok / 0 gagal |
| `todo_add` | OK | N10 | 4 ok / 0 gagal |
| `todo_list` | OK | N10 | 4 ok / 0 gagal |
| `todo_scan` | OK | N10 | 2 ok / 0 gagal |
| `todo_update` | OK | N10 | 2 ok / 0 gagal |
| `tool_info` | OK | N01, P02 | 9 ok / 0 gagal |
| `translate_text` | gagal (layanan luar) | — | 0 ok / 20 gagal |
| `unzip_file` | OK | N06b | 4 ok / 0 gagal |
| `wait_subagent` | OK | N12 | 4 ok / 0 gagal |
| `web_search` | OK | N02a | 10 ok / 0 gagal |
| `worktree_create` | OK | R02a | 1 ok / 0 gagal |
| `worktree_list` | OK | R02a | 1 ok / 0 gagal |
| `worktree_remove` | OK | R02a | 1 ok / 0 gagal |
| `write_file` | OK | N05, N06a, N07, P01, R01, P01 | 48 ok / 0 gagal |
| `youtube_transcript` | gagal (layanan luar) | — | 0 ok / 14 gagal |
| `zip_files` | OK | N06b | 4 ok / 0 gagal |
| `cuaca` | OK | N01 | 4 ok / 0 gagal |
## Bug diperbaiki

1. **Parser blok tool** (`1df82b8`): model kadang menulis tanda
   kutip liar sesudah nama tool (`<<TOOL:nama">>`) sehingga blok
   tidak tereksekusi. Lima pola regex di `tools.go` kini menerima
   `"` opsional sesudah nama; kasus regresi ditambah ke
   `TestParseToolBlock` (gagal dulu, hijau sesudah). Binary
   produksi v1.12.20 belum memuat perbaikan ini.
2. **`lsp_rename` "no views"**: gopls menolak rename bila
   permintaan datang sebelum workspace selesai dimuat sesudah
   `didOpen`. `toolLSPRename` kini menunggu muatan
   (`drainDiagnostics`) dan mengulang sekali pada error
   "no views". Tes regresi `TestLSPRenameRetryNoViews` dengan
   server LSP palsu (gagal dulu, hijau sesudah); terbukti live
   di instance uji (P02: rename Tambah→Jumlah→Tambah OK).
3. **Probe debug asli** `TestDebugLaunchRealProbe` (terjaga
   `DEEPCHECK=1`): delve asli lewat `runTool` — launch,
   breakpoint, step, inspect, stop semua jalan; membuktikan
   kegagalan `debug_launch` di produksi adalah argumen kursi
   yang salah format (JSON/teks `path:`), bukan bug tool.

## Celah (layanan luar / butuh Arman)

- `generate_image`: provider rs menjawab HTTP 404
  `{"code":"not_found","message":"Неизвестный маршрут."}` —
  provider tidak punya endpoint gambar. Butuh provider dengan
  endpoint images.
- `github_push`: "token GitHub belum diisi di Pengaturan" —
  instance uji tidak punya token; push ke repo produksi memang
  dilarang untuk ronde ini. Butuh token + repo tujuan dari
  Arman bila ingin dibuktikan live.
- `translate_text`: MyMemory HTTP 429 (rate limit IP egress
  bersama), dicoba 3× di dua instance.
- `youtube_transcript`: "video ini tidak memiliki
  caption/transkrip" untuk 3 video berbeda (dQw4w9WgXcQ,
  M7lc1UVf-VE, aqz-KE-bpKQ) — scraper tidak mendapat caption
  dari IP VM ini.
- `http_test` di produksi gagal pada ronde pertama (server
  `go run .` di sandbox: `sh: 1: go: not found` karena PATH
  sandbox tidak memuat toolchain Go; server python tidak
  menjawab di port terdaftar). Di instance uji dengan
  `python3 -m http.server 4105` (P04) `http_test` OK.
- `debug_*` di produksi gagal karena format argumen kursi;
  di instance uji (D01) kelima tool debug OK.
- Lingkungan: symlink `go`/`gofmt` dibuat di `/usr/local/bin`
  agar dlv/gopls menemukan Go dari PATH service (setup
  lingkungan VM, bukan perubahan kode; bisa dicabut).
- `/tmp` tmpfs 512 MB sempat 88% penuh oleh sisa profil CDP
  (`/tmp/musehood-cdp-*`) sampai `git init` di tes sweep gagal
  "No space left on device"; dibersihkan, sweep hijau lagi.
  Bukan bug kode, tetapi direktori CDP sementara layak
  dibersihkan berkala.

## Validasi

- `go test ./...` hijau sesudah pembersihan /tmp (dua kegagalan
  awal: `TestHeavyAllBuiltinTools` karena /tmp penuh — terbukti
  gagal juga di HEAD tanpa perubahan ronde ini;
  `TestScheduleNoDuplicateAfterRestart` flake beban, hijau
  terisolasi), coverage total 83,2% (internal 83,1%), `go vet`/
  `gofmt` bersih, `govulncheck` 0. Ratchet sempat gagal karena
  `tools.go` tumbuh 2134→2155 baris oleh perbaikan `delete_file`
  ronde sebelumnya; helper direktif shell dipindah ke
  `tools_shell.go` (tools.go kini 2096 baris) — ratchet OK,
  tes area terdampak hijau ulang.
- Produksi VM tidak diubah selain kursi/ruang/proyek sementara
  yang dibersihkan; VPS hanya dibaca (healthz).
