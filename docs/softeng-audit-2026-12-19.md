# Audit softeng-principle Musehood Go, 19 Des 2026

Audit ini menjalankan skill `softeng-principle` mode AUDIT ke Musehood
Go sesudah audit pstack pada hari yang sama (`docs/pstack-audit-2026-12-19.md`,
10 bug diperbaiki, belum rilis). Lensa yang dipakai: Correctness &
failure, Security, Contracts, Operability. Prinsip pstack yang
digabungkan: prove-it-works, fix-root-causes, boundary-discipline,
test-behavior-not-implementation, subtract-before-you-add.

Batasnya sama seperti audit pstack. Arman menolak fitur baru. Tidak
ada rilis atau deploy; v1.12.27 tetap live. Perbaikan masuk sebagai
commit terpisah di `main` lokal dan menunggu perintah rilis Arman.

## Temuan dan perbaikan

### [MAJOR] Restore cadangan menghapus token API dan Telegram lokal — `internal/musehood/backup.go`

Prinsip: Correctness & failure; satu daftar rahasia harus diperlakukan
sama di semua jalur (encode-lessons-in-structure).

Bukti: cadangan mengosongkan `APIToken` dan `TelegramBotToken`, tetapi
restore hanya mengisi kembali token GitHub, PIN, TOTP, dan token
pekerja dari data lokal. Tes
`TestRestoreKeepsLocalAPIAndTelegramTokens` gagal sebelum perbaikan
(`token API lokal hilang setelah restore: ""`) dan lolos sesudahnya.

Perbaikan: `90c7589`. Restore mempertahankan kedua token lokal bila
cadangan tidak membawanya.

### [MINOR] Ekspor CSV bisa menjalankan rumus spreadsheet — `internal/musehood/eventlog.go`, `tools_file.go`

Prinsip: Security (OWASP injection); data tidak tepercaya harus
di-encode untuk konteks tujuannya.

Bukti: ringkasan log `=2+5` keluar apa adanya sebagai sel CSV pada
`GET /api/event-log/export?format=csv`, dan konversi `json2csv` sama.
Tes `TestCSVExportNeutralizesFormulas` gagal sebelum perbaikan dan
lolos sesudahnya. Angka negatif sah (`-5`) tidak diubah.

Perbaikan: `bbaa9cc`. Satu fungsi `csvSafeCell` memberi awalan
apostrof pada sel berawalan `=`, `+`, `-`, atau `@` yang bukan angka.

### [MAJOR] Auto-update menerima unduhan tidak utuh dan menawarkan penurunan versi — `internal/musehood/depth2_integrations.go`

Prinsip: Patterns (integritas unduhan, rollback); Contracts
(perbandingan versi adalah kontrak yang terlihat pengguna).

Bukti: tiga tes gagal sebelum perbaikan.
`TestUpdateApplyRejectsSizeMismatch`: aset berukuran 999 byte yang
terunduh 6 byte tetap mengganti binary dan menjawab 200.
`TestUpdateApplyRollsBackOnRestartFailure`: restart gagal
meninggalkan binary baru yang belum terbukti bisa jalan.
`TestUpdateCheckIgnoresSameOrOlderRelease`: versi berjalan v10.0.0
ditawari "update" ke v9.9.9 karena perbandingan hanya `!=`.

Perbaikan: `f08f637`. Ukuran unduhan dicocokkan dengan ukuran aset
rilis GitHub, unduhan di atas 512 MB ditolak, berkas di-fsync sebelum
rename, binary lama dikembalikan bila restart gagal, dan versi
dibandingkan numerik per bagian.

Sisa risiko yang tidak ditutup: tidak ada verifikasi tanda tangan
aset. Ukuran dari API GitHub lewat TLS menutup unduhan terpotong,
bukan rilis yang disusupi di sumbernya. Menambah tanda tangan butuh
keputusan kunci penandatanganan dari Arman.

### [MINOR] Hash PIN SHA-256 satu putaran — `internal/musehood/auth.go`

Prinsip: Security (Saltzer-Schroeder, OWASP A04: hash kata sandi
memakai KDF lambat); Chesterton diperiksa dulu — keputusan lama
tercatat di `docs/skills-run-2026-12-04.md` (PIN pendek + rate limit
+ TOTP). Rate limit hanya menjaga tebakan online; hash yang bocor
membuat PIN pendek murah ditebak offline.

Bukti: `TestPINHashUsesSlowKDFAndUpgradesOldFormat` gagal sebelum
perbaikan (format hash lama) dan lolos sesudahnya. PBKDF2-HMAC-SHA256
600.000 iterasi terukur ±189 ms di VM ini, jadi login bertambah
sekitar itu.

Perbaikan: `e0b05bd`. Hash baru PBKDF2-HMAC-SHA256 600.000 iterasi
(rekomendasi OWASP). Format lama tetap terverifikasi dan dinaikkan
diam-diam sesudah login berhasil; tidak ada pemilik yang terkunci.
Iterasi tersimpan dibatasi 1–2.000.000 agar hash rekayasa tidak bisa
memaksa kerja tanpa batas.

### [MAJOR] Rate limit login bisa dilewati login bersamaan — `internal/musehood/auth.go`

Prinsip: Correctness & failure (race read-check-write); ditemukan
oleh suite penuh sesudah perbaikan PBKDF2 di atas, bukan oleh
pembacaan kode.

Bukti: `TestHeavyConcurrentLoginAttempts` gagal dua kali pada suite
penuh (`rate limit tidak aktif pada brute force bersamaan`).
Pemeriksaan blokir berjalan sebelum verifikasi PIN, jadi 30 login
bersamaan semua lolos sebelum kegagalan pertama tercatat. Hash cepat
lama menyembunyikan balapan ini karena percobaan awal selesai dan
memblokir sisanya; verifikasi PBKDF2 yang lambat membuatnya terlihat.

Perbaikan: `b52aaf3`. Percobaan yang sedang diverifikasi memesan
slot terhadap ambang rate limit yang sama (`beginLoginAttempt`);
lima percobaan pertama berjalan, sisanya langsung 429. Tes yang sama
lolos dalam 0,86 detik sesudah perbaikan.

## Yang diperiksa dan tidak ditemukan masalah

- Klien HTTP keluar: semua punya timeout konteks atau klien;
  klien gateway tanpa timeout total memang disengaja untuk streaming
  dan dibatasi konteks pemanggil.
- `InsecureSkipVerify`: tidak ada. `math/rand`: tidak ada.
- Batas ukuran badan permintaan dan respons: terpasang di jalur yang
  diperiksa (`MaxBytesReader`/`LimitReader`).
- Pagination daftar: `limit` dibatasi di log tool, log proses,
  rollout, dan log Git.
- Peta `loginFails` dan cache respons: dipangkas/dibatasi.
- Izin 0777 folder proyek: disengaja agar proses sandbox (user
  nobody) bisa menulis; bukan temuan.

## Yang masih terbuka dari audit pstack

Tidak berubah oleh audit ini: skrip tes berat basi yang masih
memanggil `/api/chains`, payload `/api/state` membawa field yang
tidak dibaca frontend, dan empat pertanyaan fondasi di
`docs/decisions.md`.

Ditutup 19 Des 2026 sore atas perintah Arman (rilis v1.12.28):
skrip tes basi dan payload `/api/state` selesai; empat pertanyaan
fondasi tetap menunggu Arman. Sisa risiko tanda tangan asset
auto-update juga tetap menunggu keputusan kunci dari Arman.

## Verifikasi

- Setiap perbaikan punya tes regresi di
  `internal/musehood/softeng_audit_20261219_test.go` yang gagal
  sebelum perbaikan dan lolos sesudahnya (keluaran merah dikutip di
  tiap temuan di atas).
- `gofmt -l .` bersih, `go vet ./...` bersih,
  `govulncheck ./...` tanpa kerentanan, `bash scripts/ratchet.sh` OK.
- `go test ./...` penuh: gagal dua kali pada
  `TestHeavyConcurrentLoginAttempts` (temuan kelima di atas), lalu
  lolos penuh sesudah perbaikannya — paket internal 427 detik,
  exit 0.
- Frontend tidak diubah audit ini; validasi frontend terakhir ada di
  audit pstack hari yang sama.
- Live sesudah audit: healthz tetap v1.12.27. Binary live tidak
  diganti. Perbaikan belum dirilis dan belum dideploy; rilis
  v1.12.28 menunggu perintah Arman.
