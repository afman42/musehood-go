# Rilis v1.12.27 — 18 Des 2026

Patch dari v1.12.26. Isi: perbaikan review 15 Des 2026
(pesan/draf, jadwal, lampiran, pencarian, port) yang sudah
ter-push tetapi belum dirilis, atas perintah Arman 18 Des 2026.
Tanpa fitur baru.

## Perbaikan

- **Draf aman saat pengiriman gagal, pesan tidak ganda**
  (`090ade1`): draf dipertahankan bila kirim gagal dan pesan
  memakai ID tetap, jadi kirim ulang tidak membuat pesan dobel.
- **Jadwal disimpan bersama pesan** (`fd3daee`): restart server
  tidak menggandakan kiriman terjadwal.
- **Lampiran dipisah per ruang, pencarian dibatasi posisi**
  (`977c345`): lampiran tidak bocor antar-ruang dan hasil
  pencarian sesuai posisi yang diminta.
- **Port dipilih satu kali** (`1fa07f6`): flag `-port`
  mengalahkan env `PORT`, dan `-version` tetap jalan tanpa
  membuka port.
- **Docs** (`bc0a767`): lomba refresh Panel Git ditandai
  selesai, domain publik dibetulkan.

## Rekonsiliasi riwayat

Riwayat lokal (5 commit bersih di atas `481153d`) dan
`origin/main` (26 commit berpesan sama di atas basis yang sama)
divergen, tetapi isi pohonnya identik (tree hash sama,
`git diff` kosong). Keduanya digabung dengan merge commit
agar tidak ada riwayat yang hilang; tidak ada force-push dan
tidak ada perubahan isi dari penggabungan ini. Push memakai
Git Data API (token git lama mati), jadi SHA commit di remote
berbeda dari lokal karena zona waktu dinormalkan GitHub;
pohon tiap commit terverifikasi sama.

## Keamanan (tetap berlaku)

PIN aktif: `GET /api/state` tanpa auth = 401 di VM dan VPS.
Healthz publik hanya `{status, version}`.

## Validasi rilis

- `go test ./... -count=1` hijau (2 paket ok; paket internal
  411,6 dtk). `go vet ./...` bersih, `gofmt -l` bersih,
  `govulncheck ./...`: "No vulnerabilities found",
  `scripts/ratchet.sh --lines-only` OK.
- Frontend: `npm run check` 0 error 0 peringatan, unit 168
  lulus, component 65 lulus.
- Build multi-arch + arsip terverifikasi skrip rilis
  (`VERSION=v1.12.27 ./build-release.sh`); hash di
  `SHA256SUMS.txt` rilis GitHub.
- Sesudah deploy: healthz VM + VPS 200 versi v1.12.27,
  `/api/state` tanpa auth tetap 401, provider aktif tetap rs.

## Yang tertunda

Empat pertanyaan fondasi di `docs/decisions.md` tetap menunggu
jawaban Arman. Usulan yang belum dipilih tidak berubah.
