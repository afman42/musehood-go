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
- **Monitoring eksternal**: endpoint publik `GET /healthz` (hanya `{status, version}`, tanpa PIN) siap di-ping layanan uptime mana pun; pilihan layanannya tetap di Arman. Watchdog lokal tetap berjalan (kini pemeriksaan tiap 5 menit — lihat catatan 2 Des di bawah).
- **Backup terjadwal**: otomatis harian ke folder `backups/` di samping data (isi sama dengan `GET /api/backup`, rahasia dikosongkan), 7 berkas terakhir dipertahankan; saklar di Pengaturan → Cadangan (`autoBackupEnabled`, bawaan aktif). Uji restore berkala tetap manual.

## Diperbarui 18 Des 2026 (perbaikan review 15 Des + rilis v1.12.27)

- **Rilis v1.12.27** (18 Des 2026): perbaikan review 15 Des 2026 — draf aman saat kirim gagal + ID pesan tetap, jadwal disimpan bersama pesan, lampiran dipisah per ruang + posisi pencarian dibatasi, port dipilih satu kali (flag mengalahkan `PORT`, `-version` tetap jalan). Riwayat lokal dan remote yang divergen tetapi isinya identik digabung dengan merge commit, tanpa force-push. Catatan rilis di `docs/release-v1.12.27-2026-12-18.md`.

## Diperbarui 8 Des 2026 (9 perbaikan + rilis v1.12.26)

- **Rilis v1.12.26** (8 Des 2026): sembilan perbaikan dari laporan `/reframe` — verifikasi jalur native di batas putaran (celah yang ditunda di v1.12.25 kini ditutup), kontrak antrean file + nomor urut SSE, kunci DATA_DIR, rotasi token pekerja + audit ambient authority, ukur blob state + nomor urut simpan, arsip ToolLog sebelum FIFO memotong, token streaming dicatat + biaya tes kesehatan dipisah, produk satu pemilik di docs, dan `docs/decisions.md`. Catatan rilis di `docs/release-v1.12.26-2026-12-08.md`. Suite backend hijau; frontend tidak berubah di rilis ini. Yang ditunda: lomba refresh panel Git.

## Diperbarui 8 Des 2026 (3 perbaikan temuan rendah + rilis v1.12.25)

- **Rilis v1.12.25** (8 Des 2026): tiga perbaikan temuan rendah dari deep-dive 7 Des 2026 — fase verifikasi jalan walau batas 12 putaran tool habis (sebelumnya kode terkirim tanpa verifikasi justru pada tugas tersulit), komentar retensi ToolLog diluruskan 500 → 5.000 entri, dan Panel Git tidak lagi `git init` diam-diam saat dibuka (repo hanya dari tombol Inisialisasi Git dengan konfirmasi; endpoint baca/tulis menjawab `hasGit:false` atau menolak dengan pesan jelas). Catatan rilis di `docs/release-v1.12.25-2026-12-08.md`. Suite backend hijau (2 paket ok, 464 dtk); frontend check 0 error, unit 156, component 65; E2E Panel Git 12 PASS. Yang ditunda: dorongan verifikasi di putaran batas jalur native, dan lomba refresh panel Git.

## Diperbarui 7 Des 2026 (5 fitur pilihan Arman + perbaikan audit + rilis v1.12.24)

- **Rilis v1.12.24** (7 Des 2026): lima fitur pilihan Arman — target sentuh pesan minimal 28px di mobile, log proses (cari teks, filter level, ekspor JSONL/CSV, halaman), notifikasi desktop (banner + bunyi saat kursi selesai, error, atau persetujuan menunggu; bawaan mati), RAG diperdalam (potongan berlabel sitasi, chip sumber bisa diklik, penampil + cari potongan), dan Panel Debug di UI (breakpoint, launch, step, variabel, watch). Perbaikan audit softeng-principle: 11 fitur tak terpakai dihapus (tool 119 → 112), binary produksi dipisah dari build dev (path berversi `musehood-go-v<versi>`, `ExecStart` menunjuk ke sana), dan `restore-units.sh` memeriksa versi di `/healthz` (alarm bila bukan `EXPECTED_VERSION`). Laporan fitur di `docs/features-8-24-33-39-34-2026-12-07.md`, catatan rilis di `docs/release-v1.12.24-2026-12-07.md`. Suite backend hijau; frontend check 0 error, unit 165, component 69; E2E baru: target sentuh 12, log proses 10, notifikasi desktop 12, panel debug 12 PASS. Usulan yang tidak dipilih Arman: dashboard biaya/token, memori kursi bisa dicari, rantai kursi visual, Telegram Mini App, Musehood sebagai server MCP, mode rapat terjadwal.

## Diperbarui 5 Des 2026 (5 fitur pilihan Arman + review gabungan + rilis v1.12.23)

- **Rilis v1.12.23** (5 Des 2026): lima fitur pilihan Arman — proxy tepercaya untuk `X-Forwarded-For`/`X-Forwarded-Proto` (hanya dari daftar proxy tepercaya, bawaan loopback), tes tanpa tidur tetap (61 → 20 titik `time.Sleep`), ekspor PDF langsung + ekspor per topik, kesehatan per model berkala (fetch + tes tiap 30 menit, model mati ditandai dan dilewati fallback), dan Panel Git tuntas (push dari panel + E2E khusus). Review gabungan semua skill menutup oracle PIN lewat TOTP kosong dan eksekusi tanpa persetujuan, memperkeras semua pemanggilan git, dan membatasi keluaran proses ke 1 MB. Suite backend hijau (718 tes, coverage 83,3%, ratchet lolos, `govulncheck` 0); frontend unit 158, component 66, E2E inti 21 + aksi 10 + Panel Git 8 PASS. Usulan yang tidak dipilih Arman: dashboard biaya/token, memori kursi bisa dicari, rantai kursi visual, Telegram Mini App, Musehood sebagai server MCP, mode rapat terjadwal.

## Diperbarui 4 Des 2026 (refactor + MCP annotations + slog + rilis v1.12.22)

- **Rilis v1.12.22** (4 Des 2026): refactor `internal/musehood` per fungsi (tidak ada file >1.900 baris), MCP menghormati `annotations` tool (read-only tanpa persetujuan, destruktif wajib persetujuan) + pemeriksaan `protocolVersion`, log backend terstruktur `slog`, redaksi rahasia sebelum simpan memori kursi, UPX di skrip rilis. Suite backend hijau (coverage 83,2%, ratchet lolos, govulncheck 0); frontend unit 158, component 66, E2E inti 21 + aksi 10 PASS. Usulan yang tidak dipilih Arman: Telegram Mini App, daftar proxy tepercaya X-Forwarded-For, kurangi `time.Sleep` di tes.

## Diperbarui 4 Des 2026 (review + tes + semua-tool + rilis v1.12.21)

- **Rilis v1.12.21** (4 Des 2026): perbaikan dari review Antigravity, ronde tes, verifikasi fitur, dan dua ronde semua-tool — replay TOTP paralel ditutup, jam jadwal berhuruf ditolak, `delete_file` sadar-proyek, parser blok tool menerima tanda kutip liar, `lsp_rename` menunggu gopls, fallback `translate_text`/`youtube_transcript`/`generate_image`, kompaksi jatuh ke kursi gateway, `git` baca-saja di sandbox, pembersihan profil CDP basi, Escape menutup pemilih emoji. Suite backend hijau (coverage 83,0%, ratchet lolos, govulncheck 0); frontend unit 157, component 66, E2E semua PASS. Pengulangan semua-tool: 117/120 tool terbukti; celah tersisa `github_push` (token GitHub belum diisi). `ocr_image`/`text_to_speech` hidup lagi sesudah tesseract + espeak-ng dipasang ulang di VM (4 Des 2026; VPS sudah punya keduanya); paket apt VM tidak persisten saat mesin berganti — `restore-services.sh` memasangnya lagi bila binary hilang.

## Diperbarui 2 Des 2026 (review menyeluruh + rilis v1.12.16–v1.12.20)

- **Watchdog autostart**: pemeriksaan tiap 5 menit menjalankan `restore-units.sh` lalu memverifikasi `GET /healthz` dan `getMe` bot Telegram; diam bila sehat, melapor hanya bila memulihkan sesuatu atau gagal (detail di `docs/deployment.md`). Teruji memulihkan service sesudah VM berganti.
- **Review menyeluruh 2 Des 2026** (`docs/review-2026-12-02.md`): 11 temuan diperbaiki + tes regresi dan dirilis di v1.12.17 — data race var Telegram, arsip skill tanpa batas total dekompresi (zip bomb), clone repo skill tanpa penjaga SSRF, `http_test`/`run_server` yang bisa diarahkan ke port aplikasi sendiri, pemakaian ulang kode TOTP, backup otomatis tidak atomik, diff panel Git merusak UTF-8, indeks langkah Telegram, daftar notifikasi frontend tanpa batas, dan 2 perbaikan tes. Suite penuh hijau sesudahnya (636 + 5 tes Go, coverage 82,5%, govulncheck 0, unit 108, component 52, E2E semua PASS).
- **Tool `http_test`** (v1.12.16): kursi menguji server proyeknya sendiri hanya pada port terdaftar `run_server`; penjaga SSRF dan isolasi sandbox tidak berubah.
- **Rilis v1.12.18** (2 Des 2026): Log Audit Tool tidak lagi meluber di layar mobile (kartu bertumpuk berlabel di layar sempit, desktop tidak berubah); gateway reconnect otomatis saat 429/5xx/timeout/koneksi putus dengan jeda naik 2/5/15/30 detik dan `Retry-After` dihormati maks 60 detik (maks 4× percobaan ulang; streaming hanya sebelum baris pertama). Suite backend hijau sesudahnya (643 + 5 tes Go, coverage 82,6%, ratchet lolos, govulncheck 0); frontend unit 108, component 52, E2E mobile semua PASS.
- **Rilis v1.12.19** (2 Des 2026): log proses — semua proses aplikasi (tool, kursi, provider + reconnect, pesan, jadwal, Telegram, Git, persetujuan, backup, sistem) ditulis sebagai JSONL harian di folder `logs/` dalam direktori data (`-data-dir`), satu file per hari, bagian baru sesudah 10 MB, file lebih tua dari 14 hari dihapus; ringkasan dan detail disensor dari pola rahasia sebelum ditulis. Dibaca dari disk, panel **Log Proses** di Pengaturan (filter jenis/kursi, saklar `eventLogEnabled`), atau `GET /api/event-log`. Suite backend hijau sesudahnya (650 + 5 tes Go, coverage 82,7%, ratchet lolos, govulncheck 0); frontend unit 108, component 52, E2E semua PASS.
- **Rilis v1.12.20** (2 Des 2026): refactor halaman utama frontend — `+page.svelte` dipecah 837 → 584 baris menjadi komponen `lib/` (`LoginScreen`, `GroupHeader`, `BranchBar`, `LoadingOverlay`, `MessageList`), modul `send.ts`/`shortcuts.ts`/`dialogs.svelte.ts`, dan composable draft/unggahan/pencarian; tidak ada fitur baru, tampilan dan perilaku tidak berubah. Suite backend hijau sesudahnya (650 + 5 tes Go, coverage 82,6%, ratchet lolos, govulncheck 0); frontend unit 151, component 60, E2E semua PASS.

## Menunggu Arman (tidak bisa dari kode)

- 2FA untuk akun GitHub/hosting (dashboard).
- Auto-renew domain + sertifikat: sertifikat Let's Encrypt VPS sudah auto-renew via certbot timer (teruji dry-run); auto-renew domain di panel Rumahweb — cek manual.
- Pilihan layanan monitoring uptime eksternal (endpoint `/healthz` sudah siap).
- Uji restore berkala dari berkas `backups/` (manual).
