# Review Musehood Go — Antigravity medium, 3 Desember 2026

TL;DR: review selesai. Empat perbaikan kecil masuk commit lokal
(`1fbc8b0`, `8fb7528`), suite backend dan frontend hijau. Tidak ada
push, rilis, atau deploy. Produksi v1.12.20 tidak disentuh.

Perintah Arman: "Gunakan provider antigravity model thinking medium,
cek dan review semua files. Dan gabungkan semua skill yang
berhubungan apapun maupun testing."

## Model dan bukti

- Antigravity dikunci ke `gemini-4-hydrogen-medium` di
  `~/.acp-cli/config.json`. Bukti: `agy --model
  gemini-4-hydrogen-medium --effort medium -p "2+2"` menjawab "4";
  wrapper lokal 127.0.0.1:8080 mencantumkan model medium.
- `acp-cli antigravity exec` dua kali berhenti di izin tool shell
  ("Permission denied") tanpa hasil review, jadi review dijalankan
  lewat wrapper Antigravity yang sama dengan model medium. Keluaran
  mentah tersimpan di `/tmp/musehood-review-agy/agy-api-review.txt`.
- Setiap temuan Antigravity diverifikasi ulang ke kode sebelum
  diterima. Temuan yang tidak terbukti dibuang.

## Skill yang digabungkan

Dipakai nyata ronde ini: `software-testing-lifecycle` (STLC 7 fase
sebagai kerangka), `skill-combos` §1 (urutan project code),
`acp-cli` (Antigravity medium), `golang-security` dan
`golang-concurrency` (verifikasi temuan auth/TOTP),
`golang-testing` (tes regresi), `svelte-core-bestpractices` dan
`webapp-testing` (suite frontend), `code-review-skill` (format
temuan per severity), `verification-before-completion` (suite penuh
sebelum lapor). `property-based-testing`, `mutation-testing`, dan
`constant-time-testing` tidak dipakai: tidak ada target baru yang
membutuhkannya ronde ini; perbandingan PIN/token sudah
konstan-waktu dari ronde sebelumnya.

## Rencana review (STLC fase 1–2)

Scope: 432 file tracked (`git ls-files`) — backend Go
`internal/musehood` + `main.go`, frontend `frontend/src`, tes,
`docs/*.md`, skrip. File generated dikecualikan. Kriteria masuk:
HEAD `fd2b88a`, status bersih kecuali `logs/`. Kriteria keluar:
suite backend + frontend hijau, ratchet lolos, temuan terverifikasi
dengan bukti file:baris. Review lama 1–2 Des dibaca dulu agar
temuan lama tidak diulang sebagai temuan baru.

## Temuan terverifikasi dan diperbaiki

1. **Replay TOTP paralel (sedang)** — `auth.go` `login`: counter
   dibaca di awal, diperiksa tanpa kunci, disimpan di akhir. Dua
   login bersamaan dengan kode sama bisa sama-sama lolos. Ini sisa
   risiko yang sudah dicatat review 2 Des, kini ditutup: counter
   diperiksa ulang di bawah `a.mu` sebelum disimpan. Tes regresi
   `TestTOTPReplayConcurrent` (4 login paralel, tepat 1 sukses).
   Commit `1fbc8b0`.
2. **Peta `loginFails` tumbuh tanpa batas (sedang)** — `auth.go`
   `recordLoginFailure`: entri IP hanya dihapus saat login sukses.
   Kini entri kedaluwarsa dibuang saat kegagalan baru dicatat. Tes
   regresi `TestLoginFailsPruned`. Commit `1fbc8b0`.
3. **Percobaan tanpa kode TOTP tidak tercatat (rendah)** — PIN benar
   + kode TOTP kosong langsung 401 tanpa entri log audit. Kini
   dicatat sebagai percobaan gagal. Commit `1fbc8b0`.
4. **Pipa dalam kode backtick ganda membelah sel tabel (rendah)** —
   `markdown.ts` `splitTableRow` hanya mencari satu backtick
   penutup. Kini penutup dicari sepanjang run pembuka. Commit
   `8fb7528`.

## Temuan yang dinilai bukan defect baru

- `clientIP` mempercayai `X-Forwarded-For` dan `requestIsHTTPS`
  mempercayai `X-Forwarded-Proto`: keputusan lama yang disengaja
  (aplikasi di belakang tunnel/proxy), sudah dicatat review 1–2
  Des. Tidak diubah.
- Hash PIN SHA-256 satu putaran bergaram: keputusan lama,
  rate-limited. Tidak diubah.
- Versi di `/healthz`: dipakai watchdog dan monitoring; disengaja.
- Token sesi halaman di query `?ps=` untuk SSE: EventSource tidak
  bisa memasang header; risiko log sudah dikenal.

## Hasil tes (STLC fase 5–6, serial)

- `gofmt -l .` bersih; `go vet ./...` bersih.
- Tes terarah: `TestTOTPLoginFlow`, `TestTOTPReplayRejected`,
  `TestTOTPReplayConcurrent`, `TestLoginFailsPruned` — PASS.
- `go test ./... -count=1` — PASS (`internal/musehood` 293,5 dtk).
- `bash scripts/ratchet.sh` — OK.
- Frontend: `npm run check` 0 error (1 peringatan lama), unit
  **151 pass / 0 fail**, component **60 pass / 0 fail**.
- `govulncheck` tidak terpasang di VM ronde ini — tidak dijalankan,
  dinyatakan jujur. Suite E2E browser tidak dijalankan ulang:
  perubahan frontend hanya logika parser dan sudah tercakup unit;
  RAM VM ketat (~694 MiB available saat mulai).

## Status akhir

HEAD lokal `8fb7528`, dua commit perbaikan di atas `fd2b88a`, belum
di-push. `git status` bersih kecuali `logs/`. Laporan ini file
baru, belum di-commit. Belum teruji ronde ini: govulncheck, E2E
browser, skenario kursi nyata terhadap gateway eksternal.
