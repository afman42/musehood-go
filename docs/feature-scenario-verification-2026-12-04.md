# Verifikasi fitur + skenario gabungan — 4 Desember 2026

TL;DR: semua suite otomatis hijau. Suite skenario kursi gabungan
S1–S16 di VM: 14 lulus dengan bukti luar, 1 celah live (kompaksi,
tercakup unit test), 1 sudah tercakup ronde instance uji (S14).
Satu bug ditemukan dan diperbaiki: `delete_file` tidak mengenal
proyek, sehingga folder proyek tidak bisa dihapus kursi. Perbaikan
masuk commit lokal `c0b12ff` dengan tes regresi, tanpa push, rilis,
atau deploy. Produksi v1.12.20 tidak berubah di VM dan VPS.

Perintah Arman: "Aku ingin semua fitur bekerja dengan lancar. Dan
gabungkan semua skenario terkait apapun."

## Keadaan awal

Produksi v1.12.20 hidup di VM (127.0.0.1:3001, tanpa PIN) dan VPS
(https://msgo.just-wrapper.my.id, PIN, port internal 3002). Repo di
HEAD `4b1bc99`, enam commit lokal belum push. RAM available 580 MiB
saat mulai, naik ke ±2,9 GiB di tengah ronde. Semua pekerjaan
serial.

## Fase A — Matriks fitur

Sumber: `docs/features.md`, `docs/api.md`, kode `internal/musehood`.
Jalur verifikasi: U = unit/integration Go, F = frontend
unit/component, E = E2E browser, L = cek live API, S = skenario
kursi nyata, V = baca VPS.

| Fitur | Jalur | Status ronde ini |
|---|---|---|
| Auth PIN + sesi halaman + kunci refresh | U, E (pin-lock 11), L | Lulus. Instance uji: PIN set, login salah 401, sesi tanpa cookie 401 |
| TOTP faktor kedua + anti-replay | U, L | Lulus. Setup/enable/login PIN+TOTP; login tanpa kode 401; replay kode 401 |
| Ruang: buat/ubah/hapus/aktif/arsip/pin/badge | U, E, L | Lulus. CRUD ruang di instance uji |
| Kursi + model + persona + kloning + kursi custom | U, E, L, S | Lulus. Kursi custom buat/hapus di instance uji dan VM |
| Provider: CRUD, fetch/test models, health, latency, circuit breaker, retry | U, E, L | Lulus. Tes model live: hc 521, ht kuota habis, rs sebagian 400 — semua dilaporkan apa adanya |
| Katalog tool 119 + sandbox bubblewrap/fallback | U, L | Lulus. `/api/tools` = 119 builtin, sandbox `bubblewrap` available |
| Persetujuan tool (allow/prompt/deny, banner, API) | U, E, S | Lulus. S12: ditolak → kursi berhenti jujur, tidak mengklaim selesai |
| Loop agen satu balasan (putaran, kelanjutan, ringkasan akhir) | U, S | Lulus. S1–S13, S16 tuntas satu balasan |
| Memori kursi + memori durable + recall semantik | U, S | Lulus. S4 simpan→ingat MELATI-7341 |
| Skill per kursi + katalog + tool `skill` | U, E, L | Lulus. `/api/skills` 200 |
| Jadwal pesan (sekali/berulang/cron) + ringkasan harian | U, L, S | Lulus. Jam longgar ditolak 400; jadwal terkirim; S13 memicu kursi |
| Telegram: notifikasi + menu bot | U | Tercakup unit test. Terima live butuh Arman — celah, tidak dipaksa |
| Panel Git (status/diff/log/stage/commit) | U, E, L, S | Lulus. S16: proyek tampil, status 200 |
| Audit log tool + event log proses | U, L, S | Lulus. `/api/tool-log`, `/api/event-log` 200; S10/S16 terbukti di log |
| Backup/restore + backup otomatis | U, L | Lulus. S14: backup mengosongkan API key, restore mempertahankan key lama per ID |
| MCP stdio + HTTP + resources/prompts | U | Lulus di suite (server palsu) |
| API eksternal ber-token | U, L | Lulus. Token benar 202, token salah 401 |
| http_test / run_server | U, S | Lulus. S10: entri `http_test` di tool-log |
| Rantai kursi (chains, hub delegate, subagent) | U, E, S | Lulus. S6 rantai 2 kursi |
| Kompaksi konteks + ringkasan ruang | U | Unit test lulus. Live di instance uji tidak selesai: integrator MUSE tanpa pekerja antrean di instance uji — celah live |
| Checkpoint/rewind, todo, mode goal/plan/vibe | U, E | Lulus di suite |
| HUMANS.md preferensi | U | Lulus di suite |
| Antrean pekerja Muse | U, E (live-e2e 49) | Lulus di suite |
| Pencarian lintas ruang, ekspor, template, voting, debat, A/B | U, E, L | Lulus. `/api/search` 200 |
| Upload file/gambar, dokumen RAG | U, E | Lulus di suite |
| SSE `/api/events` + polling fallback | U, E | Lulus di suite |
| Update dari rilis GitHub | U | Lulus di suite. Tidak dijalankan live (butuh perintah) |

## Fase B — Suite otomatis

- `gofmt -l .` bersih, `go vet ./...` bersih.
- `go test ./... -count=1` PASS dua kali (293,9 dtk sebelum
  perbaikan, 304,1 dtk sesudah). Coverage total 83,0%, ratchet OK
  (baseline 81,8%).
- Subset `-race` area berubah (jadwal, MCP, TOTP, backup, Telegram,
  delete_file): PASS.
- `govulncheck ./...`: tidak ada kerentanan.
- Frontend: `npm run check` 0 error, unit 157/0, component 66/0.
- E2E browser (binary uji dari HEAD, binary produksi dipulihkan
  persis sesudahnya, sha256 `25b1fff1…`): live-e2e 49, inti 21,
  Markdown 11, Pengaturan 20, Aksi 10, Health 10, PIN Lock 11,
  Chains 10, Depth 23, Depth Settings 10, Mobile UI 26, Mobile
  Input 15, Heavy 26, Heavy Stress 16, Heavy2 Stress 18, Heavy3 6 —
  semua PASS. A11y axe 20+18+16+11 PASS. Perf 34 + buttons 10 PASS.
- Visual: 5 kegagalan yang sama persis dengan ronde 3 Des
  (`pengaturan-log-tool` 1,591%, `heavy-rantai-light` 0,316%, 3×
  heavy2-settings). Flake lama, baseline tidak diubah.
- `tests/binary.test.mjs` tidak dijalankan: port 3001 dipakai
  produksi (batasan lama).

Di tengah ronde VM berganti sekali; service dipulihkan dan binary
produksi dikembalikan persis dari `dist/linux-amd64/musehood-go`.

## Fase C — Cek fitur live

VM produksi (baca + kursi/ruang sementara yang dibersihkan):
`/api/tools` 119 builtin, sandbox bubblewrap, `/api/skills`,
`/api/stats`, `/api/tool-log`, `/api/event-log`, `/api/git/projects`,
`/api/personas`, `/api/roles`, `/api/memories`, `/api/mcp-servers`,
`/api/chains`, `/api/templates`, `/api/scheduled`, `/api/presets`,
`/api/search` semua 200. `/api/backup`: 8 provider, semua API key
kosong.

Instance uji terpisah (port 3199, data-dir sementara, binary HEAD):
PIN set → state tanpa sesi 401 → login salah 401 → login benar +
`pageSession` → TOTP setup/enable → login tanpa kode 401 → login
PIN+TOTP 200 → replay 401. Provider tambah → backup mengosongkan
key → restore 200 → key lama tetap ada per ID. Ruang dan kursi
custom buat/hapus. Jadwal jam `12:30x` ditolak 400 (regresi
`62891dd`); jadwal `sendAt` terkirim dan terhapus dari daftar.
Token eksternal: regenerate 200, token benar 202, token salah 401.

Tes model live 4 Des (VM, `/api/test-model`): hc semua model 521
(origin down, circuit breaker terbuka), ht 429 kuota harian habis,
rs `glm-5.3-flash`/`kimi-k3.1-pro` 400 tidak tersedia, xi 403
`client_not_allowed`, fp/particle lolos 18 dtk tetapi tidak
menjalankan tool (proxy mengabaikan `tools[]`, model menjawab
prosa). Yang lolos dan menjalankan tool: `rs/minimax-m3.1-flash`
(1,1 dtk) dan `rs/deepseek-v4.1-flash-1017` (1,5 dtk). Keduanya
dipakai untuk Fase D. Atmorouter dan agentrouter tidak dipakai.

## Fase D — Skenario kursi gabungan (VM, kursi sementara)

Kursi sementara C01 (`rs/minimax-m3.1-flash`) dan C02
(`rs/deepseek-v4.1-flash-1017`) di ruang sementara. Tiap skenario
satu pesan, persetujuan disetujui via API kecuali S12. Bukti
diverifikasi dari luar: file di sandbox/proyek, tool-log, API Git.

| Skenario | Hasil | Bukti luar |
|---|---|---|
| S1 prima | Lulus (100 dtk) | Output 2 3 5 7 11 13 17 19 23 29 di balasan |
| S2 faktorial+file | Lulus (50 dtk) | `hasil.txt` = 3628800 |
| S3 CSV agregat | Lulus (110 dtk) | `data.csv` ada, total 400 rata-rata 80 |
| S4 memori | Lulus | MELATI-7341 diingat dari memori durable |
| S5 error recovery | Lulus (40 dtk) | Output akhir "pulih" sesudah gagal dulu |
| S6 rantai 2 kursi | Lulus | `fizz.txt` baris 3 Fizz, baris 15 FizzBuzz; C02 memverifikasi |
| S7 paralel+kondisi | Lulus dengan catatan | `branch.txt` berisi BESAR (model mengganti nama file dari `cabang.txt`); ulang di instance uji: `cabang.txt` = BESAR |
| S8 riset web | Lulus | Canberra + sumber |
| S9 file ops | Gagal di produksi, lulus sesudah perbaikan | Lihat bug di bawah |
| S10 http_test | Lulus | Entri `http_test` di tool-log |
| S11 campuran ≥3 tool | Lulus | `puncak.txt` = 4884 (web→file→run) |
| S12 persetujuan ditolak | Lulus | 1 penolakan; kursi menyatakan perintah tidak dijalankan |
| S13 jadwal memicu kursi | Lulus | Balasan "42" dari pesan terjadwal |
| S14 backup→restore | Lulus (Fase C) | Key kosong di backup, key lama utuh sesudah restore |
| S15 kompaksi konteks | Celah live | 85 pesan terkirim, ringkasan tidak selesai di instance uji (integrator MUSE tanpa pekerja). Tercakup `TestSummarizeRoomAndCompaction` dll. di suite |
| S16 Panel Git + audit | Lulus | Proyek uji tampil di `/api/git/projects`, status 200, tool-log mencatat tool skenario |

### Bug ditemukan dan diperbaiki: delete_file tidak mengenal proyek

S9 di produksi: kursi membuat folder `uji-vm` di proyek `default`
dengan `mkdir` + `write_file`, menghapus file dengan `apply_patch`,
lalu gagal menghapus folder. `delete_file` hanya menerima nama
file di folder kerja, `run_shell` hanya menjangkau sandbox, dan
tidak ada tool hapus folder proyek. Kursi berhenti jujur
("Belum terverifikasi") — perilaku benar, tool-nya yang kurang.

Perbaikan (commit `c0b12ff`): `toolDeleteFile` kini memakai
`fileToolTarget` yang sama dengan `write_file`/`read_file`
(`project:<nama>` + path relatif), menolak folder tidak kosong
dengan pesan jelas sebelum persetujuan diminta, dan skema native
membawa field `project`. Tes regresi `TestDeleteFileProject`
gagal dulu, hijau sesudah perbaikan; suite penuh hijau lagi.
S9 diulang di instance uji dengan binary perbaikan: folder
terhapus, terverifikasi dari luar. Perbaikan belum dideploy —
produksi tetap v1.12.20 sampai Arman memerintahkan rilis/deploy.

## Fase E — VPS baca-saja

Healthz publik dan internal v1.12.20, service aktif. Ruang:
Utama, Coding, Review, "Uji Skenario VPS 2026-12-03" (aktif:
Utama). Kursi: MUSE/M10 `9r/rs/glm-5.3-flash`, M01–M05 kosong,
C01/C02 sensenova (sisa ronde kemarin). Pesan 81. Tidak ada
perubahan di VPS.

## Pembersihan

Kursi dan ruang sementara di VM dan instance uji dihapus. File
uji di sandbox VM dan proyek `uji-verif-20261204` dihapus.
Instance uji port 3199 dimatikan. Binary produksi VM persis
seperti awal (sha256 `25b1fff1…`, healthz v1.12.20). Keadaan VM
akhir: 1 ruang (Utama), 7 kursi asli, 303 pesan — sama seperti
awal ronde.

## Celah yang butuh Arman

1. Terima Telegram live (menu bot + notifikasi) — tercakup unit
   test, belum terbukti live oleh Arman.
2. Kompaksi live (S15) — butuh integrator gateway aktif; di VM
   produksi integrator MUSE bergantung pekerja antrean.
3. C01/C02 + ruang uji di VPS masih ada — hapus manual lewat
   Pengaturan grup (dialog konfirmasi memblokir otomasi). Jangan
   hapus Utama/Coding/Review.
4. Perbaikan `delete_file` (`c0b12ff`) menunggu perintah rilis/
   deploy untuk sampai ke VM dan VPS.
5. Baseline visual flake lama dibiarkan; cross-browser tetap
   Chromium saja; Escape pemilih emoji menunggu keputusan Arman
   (dari ronde 3 Des).

## Commit lokal (belum push)

- `c0b12ff` delete_file: sadar-proyek dan bisa hapus folder kosong
- Commit docs laporan ini menyusul.
