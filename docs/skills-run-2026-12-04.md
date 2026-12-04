# Menjalankan 16 skill baru satu per satu (4 Des 2026)

Perintah Arman 16:56 WIB: muat ulang semua skill, jalankan satu per
satu enam belas skill katalog baru terhadap Musehood Go. Tiap skill
dibaca utuh (SKILL.md + rujukan yang relevan), checklist-nya
diterapkan ke kode nyata, dan temuannya diverifikasi ke kode sebelum
dipercaya. Bug nyata diperbaiki dengan tes regresi. Saran yang
mengubah perilaku atau menambah fitur tidak diterapkan; saran itu
dicatat sebagai usulan di bawah.

Catatan tentang skill-nya sendiri: tujuh skill punya `SKILL.md`
kosong 0 byte (mcp-builder, mcp-integration, fastmcp-server,
senior-frontend, senior-backend, senior-qa, senior-security); isinya
ada di `references/`. Rujukan senior-backend, senior-qa, dan
senior-security adalah templat kosong (pola "Scenario 1/2/3"), dan
script pendampingnya stub yang hanya menulis JSON. Script tidak ada
yang dijalankan. Skill lain (golang-pro, sveltekit, telegram-*,
agent-memory-mcp, test-detect, software-architecture,
api-security-best-practices, web-performance-optimization, plus
rujukan mcp-*, fastmcp, senior-frontend) berisi checklist nyata.

## Hasil per skill

### 1. golang-pro — audit backend Go

- `go vet` dan `gofmt` bersih. Semua `http.Client` punya timeout atau
  konteks ber-timeout (termasuk klien MCP HTTP dan GitHub). Ticker
  semua di-Stop. Body permintaan dibatasi `MaxBytesReader`
  (256 KB API, 32 MB restore, batas unggah per jenis). Tidak ada
  `panic`/`recover` di jalur produksi, tidak ada `math/rand`.
- 101 `fmt.Errorf` tanpa `%w`: sebagian besar pesan untuk pengguna
  (memang tidak perlu dibungkus). Tidak ditemukan jalur yang
  memeriksa error dengan `errors.Is` lalu gagal karena tidak
  dibungkus.
- Tidak ada perbaikan. Usulan: ganti `log.Printf` dengan `slog`
  terstruktur bila log mau diproses mesin; sekarang log dibaca
  manusia, jadi tidak mendesak.

### 2. sveltekit — audit frontend

- Frontend adalah SPA statis (adapter-static, fallback index.html)
  yang di-embed ke binary Go. Pola SSR, `load` server, dan form
  actions dari skill tidak cocok dengan desain ini dan tidak
  diterapkan.
- Svelte 5 runes dipakai penuh (49 file `$props/$state/$derived`,
  nol `export let`, nol `on:` lama, nol `<slot>`).
- Markdown dirender sebagai elemen Svelte, bukan HTML mentah;
  `SAFE_HREF`/`SAFE_SRC` menolak `javascript:` dan sejenisnya, dan
  ada tes unit untuk itu.
- `svelte-check`: 0 error, 1 peringatan yang sudah dicatat di kode
  sebagai false positive terverifikasi (`messages` di +page.svelte).
- Tidak ada perbaikan.

### 3. telegram-bot-builder — audit jembatan Telegram

- Chat selain yang terdaftar diabaikan di semua jalur (pesan teks,
  lampiran, callback tombol). Token tidak pernah tampil di state API
  (hanya boolean `hasTelegramToken`).
- Pesan panjang dipotong per 4000 rune menjadi beberapa pesan
  (batas Telegram 4096), MarkdownV2 di-escape dan jatuh ke teks
  polos bila Telegram menolak format. Indikator mengetik ada.
- Tidak ada perbaikan. Bagian monetisasi skill tidak relevan
  (bot pribadi satu pengguna).

### 4. telegram-mini-app — tidak dibangun

- Mini App berarti permukaan baru: validasi `initData`, tombol
  utama Telegram, dan alur auth terpisah dari PIN. Itu fitur baru,
  bukan perbaikan. Tidak dibangun tanpa perintah.
- Usulan untuk Arman: bila mau, Mini App bisa membuka UI yang sama
  dari dalam Telegram (HTTPS publik sudah ada di VPS). Perlu
  keputusan soal auth: `initData` Telegram menggantikan PIN, atau
  PIN tetap dipakai di dalam Mini App.

### 5. mcp-builder — audit dari sudut server MCP

- Musehood Go adalah klien MCP, bukan server. Bagian membangun
  server dari skill tidak cocok.
- Yang relevan dan sudah benar: nama tool pseudo memakai awalan
  server (`mcp_<server>_...`), pagination `tools/list` diikuti
  sampai habis dengan batas maksimum, respons dibatasi 8 MB.
- Usulan: hormati `annotations` tool dari server
  (`readOnlyHint`/`destructiveHint`) sebagai petunjuk kebijakan
  persetujuan. Sekarang klien mengabaikannya. Ini mengubah perilaku
  persetujuan, jadi menunggu keputusan Arman.

### 6. mcp-integration — audit klien MCP

- Dua transport: stdio (proses per panggilan, dimatikan sesudahnya)
  dan streamable HTTP (JSON atau SSE, `Mcp-Session-Id` diteruskan).
  Keduanya ber-timeout lewat konteks (`listTimeout`/`callTimeout`).
- `initialize` tidak memeriksa `protocolVersion` pada respons
  server. Spesifikasi menyarankan klien berhenti bila versi tidak
  didukung. Risiko rendah (server yang tidak cocok biasanya gagal
  di langkah berikutnya dengan pesan jelas). Dicatat sebagai usulan
  kecil, tidak diubah.
- Env untuk proses stdio mewarisi `os.Environ()` ditambah env
  konfigurasi server. Konfigurasi ditulis pemilik sendiri, jadi ini
  diterima.

### 7. agent-memory-mcp — audit memori — DIPERBAIKI

- Sistem memori yang ada sudah melampaui skill ini: pencarian
  semantik TF-IDF lokal, scope per kursi, ringkasan otomatis, batas
  jumlah, dan HUMANS.md sebagai lapisan preferensi.
- Celah nyata: `memory_save`, `memory_retain`, `learn`, dan
  `memory_edit update` menyimpan teks dari kursi apa adanya. Memori
  masuk lagi ke prompt, jadi kunci API yang sempat terlihat kursi
  bisa tersimpan mentah dan bocor ke kursi lain (untuk `learn`,
  juga ke file skill yang dibuatnya).
- Perbaikan: keempat jalur melewati redaktor yang sama seperti
  keluaran lain (`redactLocked`). Tes regresi
  `TestMemorySaveRedactsSecrets` (gagal dulu, hijau sesudah).
  Commit `436d3cc`.

### 8. fastmcp-server — perbandingan pola

- FastMCP adalah framework Python; Musehood memakai Go tanpa
  framework MCP. Pola yang bisa dibandingkan: middleware (di sini
  persetujuan + redaksi + log tool sudah menjadi lapisan yang sama),
  pagination (sudah), progress/logging dari server (klien melewati
  notifikasi yang tidak dikenal — benar), OAuth untuk server remote
  (klien mendukung header kustom per server; OAuth penuh tidak ada).
- Tidak ada celah yang relevan untuk diperbaiki. Usulan OAuth MCP
  dicatat bila nanti ada server remote yang membutuhkannya.

### 9. test-detect — celah tes — TES BARU

- Framework terdeteksi: Go test (backend), `node --test` (unit +
  component frontend), Playwright (E2E).
- Coverage per fungsi: hanya 3 fungsi di 0% dari ±700 fungsi —
  `mcpHTTPSession.close` (kosong), `defaultRestartProcess`
  (`syscall.Exec`, tidak bisa dites tanpa mengganti proses tes), dan
  `cdpBrowser.activeTarget`.
- Tes baru `TestActiveTarget` dengan server CDP palsu lokal
  (tab cocok, fallback tab pertama, daftar kosong). Commit
  `689dd3c`.
- File dengan rata-rata coverage fungsi terendah: tools_ast 68,7%,
  dailysummary 70,4%, tools_code_intel 70,8%, tools_github 72,6%.
  Tidak ada yang di bawah 65%; tidak ditambah tes lain ronde ini.

### 10. senior-frontend — review UI

- Checklist `ui-checklist.md` (Vercel + WCAG 2.2) diterapkan:
  tidak ada `div onclick`, semua `img` punya `alt`, 147
  `aria-label`, tidak ada `outline: none`, gambar pesan
  `loading="lazy"`, `prefers-reduced-motion` dihormati di skeleton.
- Suite axe yang ada (65 pemeriksaan) hijau di ronde sebelumnya.
- Tidak ada perbaikan. Script `check_ui.mjs` tidak dijalankan
  (butuh Chromium + RAM; checklist-nya sudah diterapkan lewat kode
  dan suite axe yang ada).

### 11. senior-backend — review backend

- Rujukan skill adalah templat kosong; review memakai lensa
  backend senior langsung ke kode.
- Persistensi: tulis atomik (file sementara + fsync + rename).
  Kunci: satu mutex utama `a.mu` plus `mcpMu` terpisah untuk cache
  MCP; tidak ditemukan urutan kunci terbalik.
- Tidak ada perbaikan.

### 12. software-architecture — review arsitektur

- Sesudah refactor 4 Des: satu package, file per fungsi, tidak ada
  file `utils`/`helpers` penampung umum, hanya 3 dependensi
  langsung (brotli, go-telegram/bot, modernc sqlite).
- Fungsi terpanjang: `api()` 1027 baris (tabel dispatch endpoint —
  panjang karena jumlah endpoint, bukan karena logika bercampur)
  dan `updateSettingsLocked` 506 baris. Memecahnya lagi adalah
  refactor berisiko tanpa bug yang diperbaiki; tidak dilakukan.
- Saran skill soal library-first (Auth0, Redux, dll.) tidak cocok:
  aplikasi satu pemilik, stdlib-first adalah keputusan yang sudah
  berjalan.

### 13. senior-qa — review QA

- Rujukan skill adalah templat kosong; review memakai keadaan tes
  nyata: 682 fungsi tes Go + 26 benchmark + 2 fuzz, frontend unit
  158 + component 66, E2E Playwright banyak suite.
- 61 `time.Sleep` di tes Go: sumber flake yang dikenal. Flake yang
  sudah tercatat (5 visual, sesekali beban) tidak berubah ronde ini.
- Tidak ada perbaikan. Usulan: kurangi `time.Sleep` di tes yang
  paling sering flake bila suite mulai mengganggu; sekarang masih
  dalam batas yang diterima.

### 14. senior-security — review keamanan

- Rujukan skill adalah templat kosong; review memakai lensa
  keamanan langsung: PIN + TOTP dengan anti-replay, rate limit
  login per IP (5 gagal / 5 menit), perbandingan token constant-time
  di semua jalur (PIN, sesi, pekerja, TOTP, webhook), cookie
  HttpOnly + SameSite Lax + Secure di HTTPS, sesi halaman wajib
  selain cookie.
- Penjaga SSRF: DNS diperiksa sebelum permintaan dan di setiap hop
  redirect. Sisa risiko TOCTOU DNS-rebinding dicatat di kode
  (egress lewat proxy); diterima.
- Hash PIN SHA-256 bergaram adalah keputusan lama yang disengaja
  (PIN pendek + rate limit + TOTP); tidak diubah.
- `X-Forwarded-For` dipercaya untuk IP rate limit. Di belakang
  nginx/tunnel ini benar; bila server diekspos langsung, header itu
  bisa dipalsukan untuk menghindari rate limit per IP. Keputusan
  lama yang disengaja (review 3 Des). Usulan untuk Arman: tambahkan
  daftar proxy tepercaya bila suatu saat binary diekspos tanpa
  proxy di depan.
- Perbaikan memori di skill 7 juga menutup celah keamanan di sini.

### 15. api-security-best-practices — audit API

- Header: nosniff, no-referrer, X-Frame-Options DENY, CSP ketat
  (`default-src 'self'`, `object-src 'none'`, `frame-ancestors
  'none'`), `Cache-Control: no-store` untuk API. Tidak ada CORS
  (satu origin; pemeriksaan Origin untuk mutasi).
- Error tidak bocor: `publicError` mengembalikan pesan umum untuk
  error non-API, dan pesan error melewati redaktor.
- Validasi input: JSON harus objek, batas ukuran per endpoint,
  metode salah dijawab 405 dengan header Allow.
- Tidak ada perbaikan. Saran JWT/OAuth dari skill tidak cocok
  (auth PIN + token pekerja sudah sesuai kebutuhan satu pemilik).

### 16. web-performance-optimization — audit performa

- Aset statis: brotli + gzip dengan cache hasil per berkas, aset
  ber-hash `immutable` 1 tahun, ETag dengan 304. Respons API JSON
  di-gzip di atas 1 KB dengan writer pool. SSE heartbeat 20 detik
  dengan flush per peristiwa.
- Bundle frontend total 732 KB (chunk terbesar 111 KB).
- Tidak ada perbaikan. Saran CDN/Lighthouse dari skill tidak cocok
  untuk aplikasi self-hosted satu pengguna; suite perf yang ada
  (34 pemeriksaan) sudah menjaga anggaran.

## Validasi akhir

- `go test ./internal/musehood/ -count=1`: hijau (441,6 dtk),
  coverage 83,1% pernyataan; ratchet OK (83,3% ≥ 81,8%, tidak ada
  file >1.900 baris).
- `go vet` bersih, `gofmt -l` bersih, `govulncheck`: tidak ada
  kerentanan.
- Frontend: `npm run check` 0 error (1 peringatan false positive
  yang sudah dicatat), unit 158/0, component 66/0.
- Produksi tidak disentuh: healthz VM + VPS tetap v1.12.21.
- `restore-units.sh` yang termodifikasi pekerjaan paralel tidak
  disentuh dan tidak di-commit.

## Commit lokal ronde ini

- `436d3cc` — redaksi nilai rahasia sebelum disimpan ke memori
  kursi (skill 7).
- `689dd3c` — tes `activeTarget` CDP (skill 9).
- Commit docs laporan ini terpisah sesudahnya.

## Usulan yang menunggu Arman

1. Telegram Mini App: bangun atau tidak; bila ya, auth memakai
   `initData` Telegram atau PIN tetap.
2. MCP: hormati `annotations` tool server sebagai petunjuk
   persetujuan; periksa `protocolVersion` respons `initialize`.
   **SELESAI 4 Des 2026 17:30 WIB (pilihan Arman, rilis v1.12.22)**:
   tool `readOnlyHint: true` yang tidak destruktif berjalan tanpa
   persetujuan, `destructiveHint: true` dan tool tanpa annotations
   tetap wajib persetujuan; `protocolVersion` di luar 2024-11-05,
   2025-03-26, 2025-06-18 ditolak dengan error jelas. Tes regresi
   `TestMCPToolNeedsApproval`, `TestMCPInitializeProtocolVersion`,
   `TestMCPAnnotatedToolsApproval`.
3. Keamanan: daftar proxy tepercaya untuk `X-Forwarded-For` bila
   binary suatu saat diekspos tanpa proxy.
4. QA: kurangi `time.Sleep` di tes yang paling sering flake.
5. Log terstruktur `slog` bila log mau diproses mesin.
   **SELESAI 4 Des 2026 17:30 WIB (pilihan Arman, rilis v1.12.22)**:
   semua titik log backend pindah ke `log/slog` (handler teks ke
   stderr, level + atribut terstruktur; tes `TestLogHandlerFormat`).
