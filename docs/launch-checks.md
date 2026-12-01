# Cek rilis (launch) — Musehood Go

Pemeriksaan 30 Nov 2026 (skill launch-tips: 25 item di balik halaman, disesuaikan — grup pembayaran tidak berlaku, tidak ada pembayaran/Stripe; tidak ada pendaftaran publik, hanya PIN pemilik).

## Sudah benar (terverifikasi dari kode)

- Cookie sesi: HttpOnly + SameSite=Lax; rate-limit login per IP + log audit (`TestLoginRateLimitAndAudit`).
- Batas ukuran unggahan di semua endpoint (MaxBytesReader: dokumen, avatar, unggahan, badan JSON).
- Tidak ada kunci/token di log; kunci provider hanya di server (backup mengosongkannya); frontend hanya mengirim kunci yang diketik pemilik.
- Tidak ada mode debug menyala; govulncheck 0 kerentanan (ronde tes 30 Nov).

## Diperbaiki pada ronde ini

- Flag `Secure` pada cookie sesi kini aktif saat HTTPS (langsung atau `X-Forwarded-Proto: https`), tanpa merusak login HTTP lokal. Tes regresi `TestAPICookieSecureOnlyOnHTTPS`.

## Diperbaiki 1 Des 2026 (tindak lanjut review, atas persetujuan Arman; dirilis di v1.12.8)

- **Batas belanja provider**: kini di aplikasi — tiap provider terdaftar punya `dailyLimitUsd` (form provider di Pengaturan); biaya hari ini dihitung dari token tercatat × harga token provider dan panggilan model baru ditolak bila batas tercapai (`spendlimit.go`). Jujur: panggilan streaming tidak mencatat token, jadi biayanya tidak ikut terhitung; alert di dashboard provider tetap pilihan Arman.
- **2FA aplikasi**: TOTP RFC 6238 sebagai faktor kedua di atas PIN (Pengaturan → Keamanan; secret ditampilkan sekali untuk entri manual, tanpa QR). 2FA akun GitHub/hosting tetap di dashboard masing-masing.
- **Monitoring eksternal**: endpoint publik `GET /healthz` (hanya `{status, version}`, tanpa PIN) siap di-ping layanan uptime mana pun; pilihan layanannya tetap di Arman. Watchdog lokal (heartbeat restore-units) tetap berjalan.
- **Backup terjadwal**: otomatis harian ke folder `backups/` di samping data (isi sama dengan `GET /api/backup`, rahasia dikosongkan), 7 berkas terakhir dipertahankan; saklar di Pengaturan → Cadangan (`autoBackupEnabled`, bawaan aktif). Uji restore berkala tetap manual.

## Menunggu Arman (tidak bisa dari kode)

- 2FA untuk akun GitHub/hosting (dashboard).
- Auto-renew domain + sertifikat: sertifikat Let's Encrypt VPS sudah auto-renew via certbot timer (teruji dry-run); auto-renew domain di panel Rumahweb — cek manual.
- Pilihan layanan monitoring uptime eksternal (endpoint `/healthz` sudah siap).
- Uji restore berkala dari berkas `backups/` (manual).
