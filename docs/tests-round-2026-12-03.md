# Ronde tes backend + frontend — 3 Desember 2026

TL;DR: 11 tes backend + 3 benchmark baru, 6 unit + 6 component
frontend baru, 1 bug validasi diperbaiki. Coverage total 82,7% →
83,0%. Semua suite yang dijalankan hijau kecuali flake visual lama
yang terbukti sama di binary produksi. Tiga commit lokal, tanpa
push/rilis/deploy. Produksi v1.12.20 tidak disentuh.

Perintah Arman: "Tambah atau ubah tests backend dan frontend banyak
test dilakukan. Baca sebelumnya. Kerjakan."

## Yang dibaca dulu

AGENTS.md, TESTS.md, docs/review-antigravity-2026-12-03.md,
docs/review-2026-12-01.md, docs/review-2026-12-02.md,
docs/testing-round-2026-12-01.md, stlc-audit-20261126.md, skill
skill-combos §1, software-testing-lifecycle (STLC 7 fase),
golang-testing, svelte-core-bestpractices, webapp-testing,
verification-before-completion.

## Fase 1–3: inventaris dan celah

Awal ronde: 120 file tes Go, 657 fungsi Test (652 internal + 5
main), 23 benchmark, 2 fuzz; frontend unit 151, component 60.
Coverage diukur dulu (`go test ./... -coverprofile`): internal
82,6%, total 82,7%. Fungsi 0%: `telegramSend`, `mcpHTTPSession.close`,
`mcpSchemaProps`, `defaultRestartProcess` (tidak aman diuji),
`activeTarget` jalur CDP nyata (butuh Chromium hidup), `run`/`main`.
Fungsi rendah lain: `runNpmAudit` 11,1%, `checkDailySummaryLocked`
28,6%, `subagentSeatForRoomLocked` 28,6%, `crossVerifyVerdict`
30,0%, `pdfEscape` 38,5%. Celah dari review lama: `computeNextAt`
menerima jam `12abc`/`12:30x` (review 2 Des). Tes baru hanya untuk
celah itu, bukan duplikasi.

## Tes backend baru (file tests_round_20261203_test.go)

| Kategori | Tes |
|---|---|
| Unit | TestMCPSchemaPropsSortedAndEmpty, TestPDFEscapeAllBranches, TestCrossVerifyVerdictPrecedence (+label), TestSubagentSeatForRoomLockedPriority, TestCheckDailySummaryLockedNoopWhenClosedOrOff |
| Contract/API | TestComputeNextAtRejectsLooseTimeOfDay (unit + POST /api/scheduled 400) |
| Security | TestRunNpmAuditFakeNpmReportsCounts (npm palsu: hitungan + keluaran rusak jujur) |
| Database | TestBackupJSONLockedRedactsEverySecret (semua kunci dikosongkan, nama kunci MCP tetap, data hidup tidak termutasi) |
| Integration/E2E service | TestMCPHTTPSessionCallAndClose (server MCP HTTP palsu), TestTelegramSendPlainViaMock, TestMCPInstructionLinesEmptyAndDisabled |
| Performance | BenchmarkPDFEscape 9.176 ns/op, BenchmarkMCPSchemaProps 3.292 ns/op, BenchmarkCrossVerifyVerdict 115 ns/op (1000x) |

## Defect ditemukan dan diperbaiki

`computeNextAt` (`schedule.go`) memakai `fmt.Sscanf`, sehingga
`12:30x` dan `1a:2b` diterima sebagai jam sah. Tes regresi ditulis
dulu dan gagal pada dua kasus itu, lalu parse diganti pemeriksaan
ketat 1–2 digit per bagian. Nilai sah (`07:30`, zona +7) tetap
jalan. Commit `62891dd`.

## Tes frontend baru

| Kategori | Tes |
|---|---|
| Unit | `focus.test.mjs` +4 (keepMessageFocus: area non-interaktif, elemen interaktif, fokus lain, target null); `markdown.test.mjs` +2 (pipa dalam `` ``a|b`` `` dan `` `x|y` `` tidak membelah sel — regresi `8fb7528`; pipa ter-escape) |
| Component & integration | `round20261203-components.test.mjs` +6 (CodeBlock polos SSR + escape + kosong, MentionDialog daftar kursi + label tutup, lampiran gambar lazy/alt, lampiran PDF tautan unduh, pemilih reaksi tombol asli role menuitem) |
| E2E, a11y, visual, perf | Tidak ada skrip baru; semua suite yang ada dijalankan ulang (angka di bawah) |

Dua asersi tes komponen sempat salah terhadap keluaran SSR nyata
(komentar Svelte, `>` tidak di-escape) — diperbaiki di tes, bukan
di produk.

## Hasil eksekusi (serial)

Backend:

- `gofmt -l .` bersih; `go vet ./...` bersih.
- `go test ./... -count=1` PASS dua kali (sebelum 305,9 dtk,
  sesudah 301,9 dtk). Coverage sesudah: internal 83,0%, total
  83,0%. `bash scripts/ratchet.sh` OK (83,0% ≥ 81,8%).
- Subset `-race` area berubah (schedule, MCP, cross-verify,
  subagent, ringkasan, backup, Telegram, npm audit, TOTP): PASS.
- Fuzz 30 dtk: `FuzzParseToolBlock` 62.536 eksekusi PASS;
  `FuzzRepairLooseJSON` 60.728 eksekusi PASS.
- `govulncheck ./...` (~/go/bin/govulncheck): tidak ada kerentanan.

Frontend:

- `npm run check` 0 error (1 peringatan lama); unit 157/0;
  component 66/0.
- E2E: inti 21, Markdown 11, Pengaturan 20, Aksi 10, Health 10,
  PIN Lock 11, Mobile UI 26, Mobile Input 15, Depth 23, Depth
  Settings 10, Chains 10, live-e2e 49, Heavy 26, Heavy Stress 16,
  Heavy2 Stress 18, Heavy3 6 — semua PASS.
- A11y axe: 20 + 18 + 16 + 11 PASS.
- Perf: frontend-perf 34 PASS, buttons-perf 10 PASS.
- Visual: `frontend-visual` 11 PASS 1 FAIL (`pengaturan-log-tool`
  1,589%), `visual-heavy` 7 PASS 1 FAIL (`heavy-rantai-light`
  0,316%), `heavy2-visual` 5 PASS 3 FAIL (pengaturan omp/mcp).
  Suite yang sama dijalankan terhadap binary produksi v1.12.20
  memberi kegagalan yang sama (1,588%, 0,316%, 3 yang sama) —
  flake isi dinamis + drift lingkungan lama, bukan regresi ronde
  ini (frontend src tidak berubah). Baseline tidak diubah.
- `tests/binary.test.mjs`: gagal hanya karena port 3001 dipakai
  produksi (batasan lama); perilaku binary tercakup live-e2e 49.

Binary uji dibangun dari HEAD ronde ini untuk E2E, lalu binary
produksi dipulihkan persis (sha256 `25b1fff1…` sama dengan sebelum
ronde); healthz terverifikasi v1.12.20. Di tengah ronde VM berganti
dan 5 unit dipulihkan via `restore-units.sh`; produksi 200 sesudahnya.

## Commit lokal (belum push)

- `62891dd` schedule: tolak jam jadwal dengan sisa huruf
- `c4b05d3` tests backend: tutup celah coverage ronde 3 Des
- `ffba77f` tests frontend: focus, tabel backtick ganda, komponen celah

## Belum teruji (jujur)

- Skenario kursi nyata ke gateway eksternal tidak dijalankan (tidak
  ada perubahan loop agen; perubahan backend hanya validasi jadwal).
- Cross-browser tetap Chromium saja (unduhan browser lain diblokir
  di VM).
- `defaultRestartProcess` dan `activeTarget` CDP nyata tetap 0%
  (tidak aman/butuh Chromium hidup; jalur plumbing CDP sudah teruji).
- Baseline visual flake di atas dibiarkan terbuka.
- Escape pada pemilih emoji belum ada (tombolnya tombol asli, jadi
  Tab/Enter jalan); perubahan perilaku menunggu keputusan Arman.
