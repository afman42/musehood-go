# Book 1 — Harness Engineering: peta prinsip ke Musehood Go

Sumber: *Harness Engineering: A Design Guide to Claude Code*
(wquguru/harness-books, Book 1). Dokumen ini memetakan 10 prinsip
(bab 9) dan checklist (Appendix A) ke kode Musehood Go: yang sudah
ada, yang sebagian, yang belum. Status per 30 Nov 2026. Catatan
2 Des 2026: tool ke-119 `http_test` ditambahkan (v1.12.16) dan
review 2 Des menutup 11 temuan (v1.12.17); pemetaan prinsip di
bawah tidak berubah.

## 1. Model adalah komponen tidak stabil, bukan rekan tim — SUDAH

- Circuit breaker per host provider + retry backoff:
  `internal/musehood/depth2_gateway.go`, `protocols.go`
  (`runGatewayAttempts`).
- Cek kesehatan provider berkala + titik sehat kursi: `health.go`.
- Kursi cadangan (fallback) saat gateway gagal: `depth2_parallel.go`.
- Pekerjaan yatim pasca-restart ditandai error jujur, tidak menggantung.

## 2. Prompt adalah bagian control plane — SUDAH (precedence kini tertulis)

Lapisan prompt, urutan dari yang paling umum ke paling khusus
(`prompts.go: systemPrompt` + `gatewayMessages`):

1. Identitas kursi + nama grup/pemilik + bahasa.
2. Instruksi peran kursi (bawaan `duties` atau prompt custom kursi).
3. Level review (kursi M02), memori kursi, skill aktif, preset peran.
4. Kutipan dokumen terlampir yang relevan.
5. Instruksi tool (skema + protokol teks).
6. Katalog skill (progressive disclosure; badan dimuat via tool `skill`).
7. Mode ruang (goal/plan/vibe).
8. Riwayat percakapan (ringkasan + pesan terakhir, lihat prinsip 5).
9. Permintaan pemilik untuk pekerjaan ini.

Aturan: hal yang harus ditegakkan (izin, batas, verifikasi) tidak boleh
hanya hidup di prompt; runtime yang menegakkan (prinsip 4, 6, 9).

## 3. Query loop adalah detak jantung — SUDAH

- Loop teks: `tools.go: chatWithTools`. Loop native:
  `depth2_gateway.go: chatWithNativeTools` (termasuk streaming).
- Batas putaran: `Settings.MaxToolRounds` (`store_types.go`, bawaan 12,
  rentang 1–25).
- Semantik berhenti berbeda: selesai wajar; batas tercapai → satu
  putaran ringkasan akhir tanpa tool; gagal → catatan jujur, bukan
  klaim selesai.
- Penghitung pemulihan per balasan: kelanjutan `length` maks 2,
  dorongan kelanjutan maks 2, retry balasan kosong maks 1.
- **Baru (opsi 5):** objek state lintas-putaran `turnState`
  (`harness_book1_ext.go`): tugas, putaran, tool dipakai, file kode
  yang diubah, status verifikasi, dan semua penghitung pemulihan
  dalam satu struct yang dipakai loop teks dan native. Baris status
  state disisipkan ke pesan lanjutan antar-putaran
  (`toolContinuationPromptWithState`).

## 4. Tool adalah antarmuka eksekusi terkelola — SUDAH

- Kebijakan per tool `allow / prompt / deny`: `tools_policy.go`.
- Persetujuan pemilik untuk tool berisiko (shell, git commit, HTTP POST,
  rewind, eksekusi kode di mode sandbox fallback).
- Sandbox bubblewrap + mode fallback jujur: `sandbox.go`.
- Log audit tool + hook `tool.pre`/`tool.post`: `tools.go: runTool`.
- Ledger native tidak menggantung: hasil tiap tool call ditulis sebelum
  putaran berikutnya dikirim; abort membatalkan konteks dan menutup
  balasan sebagai error, bukan meninggalkan `tool_use` tanpa hasil.

## 5. Konteks adalah working memory — SEBAGIAN (budget ditambah)

- Berlapis: ringkasan ruang + 40 pesan terakhir (80 tanpa ringkasan)
  di `prompts.go: contextFor`; memori kursi; katalog skill.
- Kompaksi otomatis pada 80 pesan baru sejak ringkasan terakhir:
  `templates.go: autoCompactLocked`.
- **Baru:** budget karakter (rune, sama seperti budget per lapisan)
  sebelum kirim (`harness_book1.go:
  applyContextBudget`, batas `contextBudgetChars`): pesan non-sistem
  tertua dibuang lebih dulu; sistem + 10 pesan terakhir selalu utuh.
  Ringkasan ruang dilipat ke pesan sistem (`prompts.go: gatewayMessages`)
  agar tidak dibuang diam-diam saat riwayat melewati budget.
- **Baru (opsi 2):** budget token per lapisan
  (`harness_book1_ext.go: layerBudgets` + `trimToTokenBudget`,
  estimasi ~4 rune/token): sistem 6.000, memori 1.500, skill aktif
  3.000, dokumen 2.000, instruksi tool 8.000, katalog skill 2.000,
  mode ruang 1.000 token. Lapisan yang lewat dipangkas dari ekor
  dengan penanda jujur dan dicatat ke log; riwayat tetap diatur
  budget karakter total.

## 6. Jalur error adalah jalur utama — SEBAGIAN (pemulihan ditambah)

- Circuit breaker provider, retry terbatas, anti-loop pada kelanjutan
  dan dorongan (prinsip 3).
- **Baru:** pemulihan reaktif prompt-too-long (`harness_book1.go:
  isContextTooLongError` + `trimHistoryForRetry`): bila provider
  menolak karena konteks terlalu panjang, riwayat dipotong ke sistem +
  8 pesan terakhir dan dicoba sekali lagi — di loop teks (panggilan
  pertama dan putaran lanjutan) dan loop native. Satu percobaan saja.
- **Baru:** circuit breaker kompaksi otomatis: 3 kegagalan ringkasan
  berurutan menghentikan kompaksi otomatis untuk ruang itu sampai
  ringkasan berhasil lagi (`http.go: compactFailures`,
  `engine.go: finishStepLocked`, `templates.go: autoCompactLocked`).
- **Baru (opsi 1):** reactive compact penuh
  (`harness_book1_ext.go: reactiveCompactHistory`): saat
  prompt-too-long, riwayat lama (semua kecuali sistem + 10 terakhir)
  diringkas lewat satu panggilan model (masukan dibatasi 48.000
  karakter), lalu percobaan diulang dengan sistem + ringkasan + 10
  terakhir. Bila ringkas gagal/kosong, fallback ke pemotongan
  `trimHistoryForRetry`. Berlaku di loop teks (panggilan pertama +
  putaran lanjutan) dan loop native; satu percobaan per balasan
  (`turnState.ContextCompactTried`).

## 7. Pemulihan mengoptimalkan kelanjutan — SUDAH

- `finish_reason: length` → kelanjutan sintetik tanpa rekap
  (`lengthContinuationPrompt`), maks 2 kali.
- Batas putaran tercapai → ringkasan akhir + sisa tugas, bukan diam.
- Putaran lanjutan gagal → teks terakhir yang berhasil dipakai, error
  dicatat di log (degradasi anggun, bukan ditelan).

## 8. Multi-agent mempartisi ketidakpastian — SUDAH (abort sebagian)

- Peran terpisah: M10 perencana, M01 pelaksana, M02 peninjau,
  MUSE integrator (`prompts.go: duties`).
- Subagent: `tools_subagent.go` — ruang anak terisolasi, kedalaman
  maks 1, hasil dibaca via `check_subagent`, ringkasan diposting ke
  ruang induk saat selesai.
- Delegasi antar-kursi: hub tools + chains.
- **Baru (opsi 3):** propagasi abort induk ke subagent
  (`harness_book1_ext.go: cancelSubagentsOfLocked`): membatalkan
  pekerjaan induk (clear ruang, hapus ruang, regenerasi pesan) ikut
  membatalkan konteks pekerjaan anak di ruang `SubagentOf` induk,
  menandai pekerjaan + langkah + pesan typing/waiting sebagai error
  dengan catatan "Dibatalkan karena pekerjaan induk dihentikan."

## 9. Verifikasi harus independen — SEBAGIAN (gerbang ditambah)

- Kursi peninjau M02 + koreksi otomatis oleh kursi lain
  (`autoreview.go`): peninjau tidak pernah kursi penulis sendiri.
- **Baru:** gerbang verifikasi runtime (`harness_book1.go:
  needsVerificationNudge`): bila balasan menulis/mengubah file tetapi
  tidak menjalankan tool verifikasi apa pun (run_code, run_tests,
  run_shell, execute, eval, run_build, run_lint), runtime memberi satu
  dorongan verifikasi sebelum balasan ditutup — di loop teks dan native.
- **Baru (opsi 4):** fase verifikasi terpisah yang wajib untuk tugas
  kode (`harness_book1_ext.go: verificationPhasePrompt`,
  `verificationPhaseMaxRounds` = 2): sesudah loop utama, fase
  eksplisit mewajibkan verifikasi file yang diubah (disebut namanya);
  bila verifikasi jalan tetapi belum OK, satu putaran perbaikan +
  verifikasi ulang (`verificationFixPrompt`). Bila fase berakhir
  tanpa verifikasi, runtime menempel catatan jujur
  (`appendVerificationNote`) — balasan tidak mengklaim selesai untuk
  kode yang belum terbukti. Berlaku di loop teks dan native.

## 10. Institusi tim mengalahkan trik pribadi — SEBAGIAN (ditulis)

- Skill yang bisa dieksekusi + katalog (`skills.go`), hook tool,
  transkrip persisten (semua pesan tersimpan), log audit tool.
- **Baru:** bagian "Institusi harness" di `AGENTS.md` repo: batas
  persetujuan, definisi verifikasi, precedence prompt, aturan
  pemulihan. Aturan menulis Orwell tetap berlaku untuk prosa.
- Belum: kebijakan pemeliharaan memori/skill basi yang terjadwal.

## Opsi lanjutan — selesai diimplementasikan (30 Nov 2026)

Kelima opsi di bawah disetujui pemilik ("Boleh", 30 Nov 18:10 WIB)
dan sudah diimplementasikan di `harness_book1_ext.go` (detail per
prinsip di atas):

1. Reactive compact penuh saat overflow — **selesai** (prinsip 6).
2. Budget token per lapisan konteks — **selesai** (prinsip 5).
3. Propagasi abort induk ke pekerjaan subagent — **selesai**
   (prinsip 8).
4. Fase verifikasi terpisah yang wajib untuk tugas kode —
   **selesai** (prinsip 9).
5. Objek state lintas-putaran terstruktur — **selesai** (prinsip 3).
