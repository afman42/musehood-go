# Cek rilis (launch) — Musehood Go

Pemeriksaan 30 Nov 2026 (skill launch-tips: 25 item di balik halaman, disesuaikan — grup pembayaran tidak berlaku, tidak ada pembayaran/Stripe; tidak ada pendaftaran publik, hanya PIN pemilik).

## Sudah benar (terverifikasi dari kode)

- Cookie sesi: HttpOnly + SameSite=Lax; rate-limit login per IP + log audit (`TestLoginRateLimitAndAudit`).
- Batas ukuran unggahan di semua endpoint (MaxBytesReader: dokumen, avatar, unggahan, badan JSON).
- Tidak ada kunci/token di log; kunci provider hanya di server (backup mengosongkannya); frontend hanya mengirim kunci yang diketik pemilik.
- Tidak ada mode debug menyala; govulncheck 0 kerentanan (ronde tes 30 Nov).

## Diperbaiki pada ronde ini

- Flag `Secure` pada cookie sesi kini aktif saat HTTPS (langsung atau `X-Forwarded-Proto: https`), tanpa merusak login HTTP lokal. Tes regresi `TestAPICookieSecureOnlyOnHTTPS`.

## Menunggu Arman (tidak bisa dari kode)

- Batas belanja/alert di provider AI berbayar (dashboard masing-masing provider).
- 2FA untuk akun GitHub/hosting (dashboard).
- Auto-renew domain + sertifikat: sertifikat Let's Encrypt VPS sudah auto-renew via certbot timer (teruji dry-run); auto-renew domain di panel Rumahweb — cek manual.
- Monitoring uptime eksternal + notifikasi job gagal: belum ada layanan eksternal; watchdog lokal (heartbeat restore-units) sudah berjalan. Opsi layanan eksternal menunggu pilihan Arman (berbayar/gratis).
- Backup terjadwal otomatis + uji restore berkala: backup manual via API sudah ada; penjadwalan otomatis belum diperintah.
