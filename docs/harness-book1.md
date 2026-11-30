# Book 1 — Harness Engineering: peta prinsip ke Musehood Go

Sumber: *Harness Engineering: A Design Guide to Claude Code*
(wquguru/harness-books, Book 1). Dokumen ini memetakan 10 prinsip
(bab 9) dan checklist (Appendix A) ke kode Musehood Go: yang sudah
ada, yang sebagian, yang belum. Status per 30 Nov 2026.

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
- Batas putaran: `Settings.MaxToolRounds` (`store.go`, bawaan 12,
  rentang 1–25).
- Semantik berhenti berbeda: selesai wajar; batas tercapai → satu
  putaran ringkasan akhir tanpa tool; gagal → catatan jujur, bukan
  klaim selesai.
- Penghitung pemulihan per balasan: kelanjutan `length` maks 2,
  dorongan kelanjutan maks 2, retry balasan kosong maks 1.
- Sebagian: belum ada objek state lintas-putaran terstruktur
  (recovery/budget/turn counter dalam satu struct).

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
- **Baru:** budget karakter sebelum kirim (`harness_book1.go:
  applyContextBudget`, batas `contextBudgetChars`): pesan non-sistem
  tertua dibuang lebih dulu; sistem + 10 pesan terakhir selalu utuh.
- Belum: budget token per lapisan (memori/skill/dokumen), ruang
  keluaran kompaksi yang dicadangkan di muka.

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
- Belum: reactive compact penuh (meringkas saat overflow, bukan
  memotong). Pemotongan adalah langkah pertama yang lebih murah.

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
- Sebagian: abort pekerjaan induk tidak otomatis membatalkan pekerjaan
  anak (anak adalah pekerjaan terpisah di ruangnya sendiri).

## 9. Verifikasi harus independen — SEBAGIAN (gerbang ditambah)

- Kursi peninjau M02 + koreksi otomatis oleh kursi lain
  (`autoreview.go`): peninjau tidak pernah kursi penulis sendiri.
- **Baru:** gerbang verifikasi runtime (`harness_book1.go:
  needsVerificationNudge`): bila balasan menulis/mengubah file tetapi
  tidak menjalankan tool verifikasi apa pun (run_code, run_tests,
  run_shell, execute, eval, run_build, run_lint), runtime memberi satu
  dorongan verifikasi sebelum balasan ditutup — di loop teks dan native.
- Belum: fase verifikasi terpisah yang wajib untuk semua tugas kode
  (keputusan arsitektur; menunggu pemilik).

## 10. Institusi tim mengalahkan trik pribadi — SEBAGIAN (ditulis)

- Skill yang bisa dieksekusi + katalog (`skills.go`), hook tool,
  transkrip persisten (semua pesan tersimpan), log audit tool.
- **Baru:** bagian "Institusi harness" di `AGENTS.md` repo: batas
  persetujuan, definisi verifikasi, precedence prompt, aturan
  pemulihan. Aturan menulis Orwell tetap berlaku untuk prosa.
- Belum: kebijakan pemeliharaan memori/skill basi yang terjadwal.

## Opsi yang menunggu keputusan pemilik

1. Reactive compact penuh saat overflow (ringkas, bukan potong).
2. Budget token per lapisan konteks (memori, skill, dokumen).
3. Propagasi abort induk ke pekerjaan subagent.
4. Fase verifikasi terpisah yang wajib untuk tugas kode.
5. Objek state lintas-putaran terstruktur (recovery, budget,
   penghitung putaran dalam satu struct per balasan).
