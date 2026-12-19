# Rilis v1.12.28 — 19 Des 2026

Patch dari v1.12.27. Isi: 15 perbaikan audit pstack +
softeng-principle 19 Des 2026, penutupan sisa terbuka audit
yang masuk akal, dan pembersihan sisa fitur terhapus. Tanpa
fitur baru. Atas perintah Arman 19 Des 2026 16:13 WIB.

## Keamanan

- **Rate limit PIN tidak bisa dipalsukan** (`44282de`): kunci
  rate limit memakai hop terakhir `X-Forwarded-For`, bukan
  hop pertama yang bisa ditulis penyerang.
- **Login bersamaan ikut dihitung** (`b52aaf3`): percobaan
  login yang sedang berjalan masuk ambang rate limit, jadi
  30 login serentak tidak lagi lolos sebelum kegagalan
  pertama tercatat.
- **Hash PIN PBKDF2** (`e0b05bd`): PBKDF2-HMAC-SHA256
  600.000 iterasi menggantikan SHA-256 satu putaran; format
  lama naik sendiri saat login berhasil.
- **Penjaga SSRF menolak alamat non-publik** (`8331276`):
  termasuk CGNAT, NAT64, dan 6to4, bukan hanya alamat privat
  RFC1918.
- **Rahasia tetap tersensor sesudah restart** (`aaaaf9c`):
  token GitHub, secret TOTP, dan header MCP didaftarkan ke
  redactor dari satu daftar saat server mulai.
- **Restore mempertahankan token lokal** (`90c7589`):
  memulihkan cadangan tidak lagi menghapus token API dan
  Telegram yang terpasang di mesin ini.
- **Ekspor CSV menetralkan rumus** (`bbaa9cc`): sel yang
  diawali `=`, `+`, `-`, `@` tidak lagi dieksekusi sebagai
  rumus spreadsheet.
- **Auto-update menolak unduhan tidak utuh dan penurunan
  versi** (`f08f637`): ukuran unduhan diverifikasi, restart
  yang gagal mengembalikan binary lama, rilis sama/lebih tua
  diabaikan.

## Perbaikan lain

- **Jadwal tidak hilang saat simpan gagal sesaat**
  (`4045186`), edit teks jadwal tidak mengulang timer
  interval, dan `tzOffsetMinutes` divalidasi rentangnya
  (`02e53d2`).
- **DSN SQLite di-escape** (`4d3b715`): direktori data
  bertanda tanya tidak lagi membuka berkas yang salah.
- **`Release` kunci direktori idempoten** (`6427e79`).
- **Pesan error badan `null`** (`9d213fa`): `apiDelete`/XHR
  tidak lagi meledak pada JSON `null`; sisa rantai prompt di
  frontend dibuang.
- **`/api/state` dipangkas** (`3081c07`): hanya field yang
  dibaca frontend yang dikirim. Field internal (`jobs`,
  `scheduled`, `memories`, `hubMessages`, `delegations`,
  `skillUsage`, `dailyUsage`, `workerToken`, `toolLog`,
  `documents`, dan kawan-kawannya) tidak lagi ikut; jadwal,
  memori, log tool, dan dokumen tetap lewat endpoint sendiri.
- **Skrip tes basi dibetulkan** (`3782dd9`): skrip browser
  yang masih memanggil `/api/chains`, dialog A/B dan debat,
  voting, peserta ruang, pipeline `Tugas:`/`Gambar:`, dan
  Tanya Progres dialihkan ke alur yang masih ada; baseline
  visual dibuat ulang; ratchet menolak rujukan fitur
  terhapus. Kontras kode kursi dialog mention tema gelap
  diperbaiki (temuan axe).
- **Sisa pesan lokal `/bantu` dibuang** (`22b60df`).

## Validasi rilis

- 15 tes regresi audit dijalankan ulang satu per satu:
  semua lolos, ditambah `TestStateViewOmitsInternalFields`.
- `go test ./... -count=1` hijau (2 paket ok; paket internal
  427 dtk). `go vet ./...` bersih, `gofmt -l` bersih,
  `govulncheck ./...` tanpa kerentanan,
  `scripts/ratchet.sh --lines-only` OK.
- Frontend: `npm run check` 0 error 0 peringatan, unit 169
  lulus, component 65 lulus.
- Suite browser yang disentuh hijau: live-e2e 46, e2e 21,
  e2e-heavy 29, e2e-depth 22, heavy3 6, heavy-stress 16,
  mobile-ui 22, a11y-heavy 16, a11y-depth 18, perf 34,
  visual 12, visual-heavy 8, binary Chromium 1.
- Build multi-arch + arsip terverifikasi skrip rilis
  (`VERSION=v1.12.28 ./build-release.sh`); hash di
  `SHA256SUMS.txt` rilis GitHub.
- Sesudah deploy: healthz VM + publik msgo 200 versi
  v1.12.28, `/api/state` tanpa auth tetap 401, provider
  aktif tetap rs.

## Yang masih menunggu Arman

Empat pertanyaan fondasi di `docs/decisions.md`. Verifikasi
tanda tangan asset auto-update menunggu keputusan kunci.
Usulan ablasi `AGENTS.md` tidak dikerjakan (tidak sebanding).
