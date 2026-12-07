# Rilis v1.12.24 — 7 Des 2026

Patch dari v1.12.23. Isi: lima fitur pilihan Arman dari daftar 39 ide
(#8, #24, #33, #39, #34) dan semua perbaikan audit softeng-principle
7 Des 2026 (lanjutan audit pemakaian fitur 6 Des 2026,
`docs/feature-usage-audit-2026-12-06.md`).

## Lima fitur pilihan Arman

Laporan tiap fitur: `docs/features-8-24-33-39-34-2026-12-07.md`.

- **#39 — Target sentuh mobile minimal 28px** (`f2a657b`): delapan
  target di pesan (tombol nilai, pil reaksi, tautan sebutan, ringkasan
  kartu tool, item tersemat, pin ruang, tombol Batal mode ubah) naik
  ke tinggi minimal 28px; hanya CSS. Tes E2E baru
  `tests/frontend-e2e-touch-targets.mjs` 12 PASS.
- **#8 — Log viewer di UI** (`1bf3b01`): cari teks bebas (`?q=`),
  filter level (`?level=`), ekspor log terfilter JSONL/CSV
  (`/api/event-log/export`), paginasi (`?limit=`/`?offset=`, jawaban
  membawa `total`). Tes backend `TestEventLog*` 9/9; E2E baru
  `tests/frontend-e2e-event-log.mjs` 10 PASS.
- **#24 — Notifikasi desktop** (`c75ce47`): banner Notification API +
  bunyi WebAudio (tanpa file suara) saat kursi selesai, kursi error,
  atau persetujuan menunggu; hanya bila tab tidak sedang dilihat.
  Saklar di Pengaturan, bawaan mati, pilihan tersimpan lokal per
  perangkat. E2E baru `tests/frontend-e2e-desktop-notify.mjs` 12 PASS.
- **#33 — RAG diperdalam** (`e4b8cd5`, `d06897e`): potongan berlabel
  `[nama#nomor]`, balasan menyimpan sumber terverifikasi sebagai chip
  yang bisa diklik, penampil potongan + cari potongan berskor
  (`/api/rooms/{id}/documents/{docId}`,
  `/api/rooms/{id}/documents/search?q=`). Skenario kursi nyata lulus:
  jawaban memakai sitasi `[kucing.txt#1]` dengan 1 sumber tepat.
- **#34 — Panel Debug di UI** (`13fb034`): breakpoint (tambah/hapus/
  aktif-nonaktif, tertunda per ruang), launch, step over/into/out,
  variabel lokal, stack trace, watch (`/api/debug/*`). Jumlah tool
  kursi tetap 119 (sengaja). E2E baru `tests/frontend-e2e-debug.mjs`
  12 PASS (delve asli: berhenti di breakpoint, `x = 40`, `y = 2`,
  watch `x + y = 42`).

## Perbaikan audit softeng-principle (7 Des 2026)

- **11 fitur tak terpakai dihapus** (commit terpisah per fitur):
  ruang multi-pengguna, uji A/B model, deteksi Ollama lokal, mode
  debat dan voting, autoresearch, tool git/git_branch/git_stash/
  git_commit, tool worktree, template diskusi, rantai prompt,
  perintah /slash, awalan `Tugas:`/`Gambar:` beserta pipeline-nya.
  Tool bawaan 119 → **112**. Docs diperbarui mengikuti hapusan.
- **Binary produksi dipisah dari build dev**: build dev dan tes
  menulis `dist/dev/musehood-go`; binary produksi adalah salinan
  berversi `musehood-go-v1.12.24` di root repo; `ExecStart` service
  menunjuk ke sana; binary berversi masuk `.gitignore`. Ini menutup
  insiden 7 Des 2026 saat build dev sempat menimpa binary produksi
  dan healthz menjawab `dev`.
- **Watchdog memeriksa versi**: `restore-units.sh` membaca `version`
  di `/healthz` dan alarm bila bukan `EXPECTED_VERSION`
  (kini v1.12.24).
- Rujukan Ollama yang tertinggal di tes keamanan dihapus; warning
  `svelte-check` non_reactive_update di `+page.svelte` dihilangkan.

## Keamanan (sudah live di v1.12.23, tetap berlaku)

PIN aktif: `GET /api/state` tanpa auth = 401 di VM dan VPS.
Healthz publik hanya `{status, version}`.

## Validasi rilis

- `go test ./... -count=1` hijau (lihat `TESTS.md`, bagian
  "Rilis v1.12.24").
- `npm run check` 0 error 0 warning; frontend unit 165, component 69.
- Build multi-arch + UPX lewat `build-release.sh`; arsip
  terverifikasi bisa dibuka; SHA256SUMS di rilis GitHub.
- Sesudah deploy: healthz VM + VPS 200, versi v1.12.24;
  `/api/state` tanpa auth tetap 401 di keduanya; skenario kursi
  cepat (M01) jalan; `git status` bersih.

## Yang tidak dipilih / tertunda

Usulan lain dari daftar 39 ide tetap belum dipilih: dashboard
biaya/token, memori kursi bisa dicari, rantai kursi visual,
Telegram Mini App, Musehood sebagai server MCP, mode rapat
terjadwal.
