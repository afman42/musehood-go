# Ronde fitur pilihan Arman — 4 Desember 2026 (malam)

Arman memilih lima nomor dari daftar ide fitur: **10, 11, 9, 3, 1**,
dikerjakan berurutan dengan commit lokal terpisah per nomor. Tanpa
push, rilis, atau deploy — produksi tetap v1.12.22 di VM dan VPS.

## 10. Proxy tepercaya untuk X-Forwarded-For/Proto — `bb52c96`

Header `X-Forwarded-For` dan `X-Forwarded-Proto` kini hanya dipercaya
bila `RemoteAddr` ada di daftar proxy tepercaya: flag
`-trusted-proxies`, env `TRUSTED_PROXIES`, atau `trustedProxies` di
file config (IP/CIDR dipisah koma). Daftar kosong berarti hanya
loopback (`127.0.0.0/8`, `::1`) yang dipercaya — nginx VPS dan tunnel
lokal sama-sama loopback, jadi produksi tidak berubah. IP klien hasil
resolusi dipakai untuk rate-limit login, audit, dan flag `Secure`
cookie. Tes regresi: spoof dari IP tak tepercaya diabaikan, dari
loopback dipercaya (`trusted_proxy_test.go`). Dokumentasi di
`docs/deployment.md`.

## 11. Kurangi time.Sleep di tes — `21fa1b4`

61 titik `time.Sleep` di tes Go menjadi 20. Loop tunggu diganti
helper `waitFor`/`waitForTimeout` bersama (`testhelpers_test.go`):
tes lanjut begitu keadaan tercapai. Sleep yang tersisa hanya yang
memang menguji waktu (latensi gateway palsu, jeda half-open circuit
breaker, asersi negatif) dan diberi komentar alasan. Suite penuh:
386 → 371 detik pada pengukuran ronde ini.

## 9. Ekspor PDF + per topik — `395f342`

Format `pdf` baru ditulis murni Go (`pdf_export.go`): halaman A4,
font bawaan Helvetica/Helvetica-Bold (Type1, tidak ditanam), aliran
isi tanpa kompresi; tidak ada dependensi baru. Teks di luar WinAnsi
diganti `?`, tanda baca tipografis dipetakan ke ASCII. Hasil
terbukti terbaca `pdftotext` dari binary uji.

Ekspor per topik: parameter pencarian yang sama dengan `/api/search`
(`q`, `seat`, `from`, `to`, `hasImage`, `tag`) menyaring ekspor di
semua format; tanpa parameter ruang, topik dicari di semua ruang.
Logika saring dipakai bersama lewat `filterMessagesLocked`. UI:
tombol PDF di Pengaturan dan tombol "Ekspor hasil" (PDF/Markdown) di
bilah pencarian.

## 3. Kesehatan provider otomatis (per model) — `bafcb71`

Loop baru (`modelHealthLoop`) fetch daftar model lalu tes completion
kecil untuk model yang dipakai kursi lebih dulu, lalu model lain di
daftar gateway — serial, berjeda 200 ms, maks 20 model per provider,
timeout 30 detik per tes. Interval diatur lewat `modelHealthMinutes`
(bawaan 30 menit, 0 = mati) di Pengaturan. Model yang dipakai kursi
tetapi tidak ada di daftar gateway ditandai mati tanpa tes.

Hasilnya menimpa titik kesehatan kursi (`seatHealthLocked`), tampil
di tampilan provider (`modelHealth`) dan sebagai peringatan di
editor kursi. Fallback kursi melewati model yang diketahui mati dan
mencatat pemakaian model cadangan ke log proses. Sesuai aturan
Arman, model error ditandai, tidak dihapus dari kursi. Tes dengan
provider palsu lokal: model mati terdeteksi, kursi terlihat tidak
sehat (`model_health_test.go`).

## 1. Panel Git tuntas — `a31b466`

Endpoint baru `POST /api/git/push`: mendorong HEAD proyek ke remote
origin sesudah persetujuan pemilik (pola yang sama dengan commit
panel dan tool `github_push`). Remote GitHub HTTPS memakai token
GitHub Pengaturan yang sama, disalurkan lewat env `GIT_CONFIG`
header Authorization — token tidak pernah masuk argv atau log;
token kosong memberi pesan jelas. Remote lain (file://, SSH, HTTPS
non-GitHub) didorong apa adanya. Kebijakan `github_push: deny`
dihormati. Status panel kini memuat remote origin.

E2E khusus panel (`tests/frontend-e2e-git.mjs`, 8/8 lulus): status →
diff → stage → commit (persetujuan) → log → push ke repo bare lokal
(persetujuan), terverifikasi dari isi bare. E2E menemukan cacat UX
nyata: dialog modal memblokir banner persetujuan, sehingga panel
kini dibuka dengan `show()` agar banner tetap bisa diklik selagi
panel terbuka. Push ke GitHub produksi tidak diuji dari tes.

## Validasi

- Suite backend penuh: hijau, 0 gagal (paket internal 343 detik;
  coverage 83,0% ≥ baseline 81,8%, ratchet lolos). Dua tes lama yang
  mengharapkan `format=pdf` ditolak diperbarui ke `docx` (`2aa661d`).
  Suite sempat terputus sekali oleh pergantian VM di tengah jalan
  dan diulang dari awal.
- Frontend: `svelte-check` 0 error; unit 158, component 66 lulus;
  E2E Panel Git 8/8 lulus.
- Produksi tidak disentuh: healthz VM dan VPS tetap v1.12.22.

Catatan pemulihan: build E2E menimpa binary repo `./musehood-go`
yang dipakai service produksi VM; sesudah pergantian VM, binary
v1.12.22 asli dipulihkan dari `dist/linux-amd64/` dan healthz
terverifikasi kembali `v1.12.22` (unit dipulihkan + Telegram
terkirim sesuai HEARTBEAT).

## Celah tersisa

- Token GitHub di Pengaturan masih kosong — push nyata Panel Git dan
  tool `github_push` menunggu Arman mengisinya (jangan ditempel di
  chat).
- Terima Telegram live oleh Arman sendiri belum terbukti (tidak
  berubah dari ronde sebelumnya).
