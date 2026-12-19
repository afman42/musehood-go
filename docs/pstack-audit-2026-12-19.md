# Audit pstack Musehood Go, 19 Des 2026

Audit ini memakai 60 skill pstack di `~/.agents/skills` untuk Musehood
Go v1.12.27. Semua `SKILL.md` dibaca sebelum dipakai. Skill yang relevan
dijalankan. Skill yang tidak relevan dicatat alasannya di tabel akhir,
bukan dipaksakan.

Batasnya tegas. Arman menolak fitur baru pada 19 Des 2026 ("Tidak dulu
utk semuanya"). Jadi audit ini hanya memeriksa, memahami, dan
memperbaiki bug nyata yang terbukti dengan run. Tidak ada fitur baru.
Tidak ada rilis atau deploy. Perbaikan masuk sebagai commit terpisah di
`main` lokal dan menunggu perintah rilis Arman.

## Tujuan dalam kata sendiri

Musehood Go harus tetap aman dan bisa dipercaya untuk pemakaian harian
Arman. Audit mencari tempat di mana janji aplikasi bisa patah diam-diam:
batas keamanan yang bisa dilewati, jadwal yang hilang tanpa pesan,
rahasia yang tidak tersensor, dan sisa fitur terhapus yang menyesatkan
pembaca berikutnya. Perbaikan terkecil yang menutup akar masalah
menang. Bukti run menentukan, bukan dugaan.

Versi tajam tugas ini: mulai dari bahan mentah (kode, commit, status
live), bukan ringkasan lama. Pakai adversaries yang wajib membuktikan
temuan dengan run. Hasil benar bila tes regresi gagal sebelum perbaikan
dan lolos sesudahnya, suite terkait tetap hijau, dan tidak ada perilaku
baru yang tidak diminta.

## Recall: keadaan saat audit mulai

- HEAD `8968d4a`, pohon bersih, `main` lokal.
- Live lokal `http://127.0.0.1:3001/healthz` menjawab 200 dengan versi
  `v1.12.27`. Konten diperiksa, bukan hanya kode HTTP.
- RAM tersedia 1,6 GiB dan disk bebas 95 GB saat mulai. Proses berat
  dijalankan satu per satu.
- Rilis terakhir v1.12.27 pada 18 Des 2026. Empat pertanyaan fondasi di
  `docs/decisions.md` masih menunggu jawaban Arman.
- Tidak ada aturan `~/.cursor/rules/pstack-models.mdc`. Subagen berjalan
  di model parent yang sama. Keragaman lintas vendor tidak terjalin dan
  tidak diklaim.

## How: cara Musehood Go bekerja

Satu binary Go menyajikan frontend SvelteKit yang tertanam di binary.
Backend ada di `internal/musehood` (113 berkas non-tes, 145 berkas tes,
766 fungsi tes saat audit mulai). Frontend bicara ke backend lewat
`/api/*` JSON dan SSE `/api/events`. State utama datang dari
`GET /api/state`. Event SSE berurutan memicu refetch bila ada celah.

Satu `App` memegang seluruh state sebagai satu blob `data` di bawah
mutex. Setiap mutasi disimpan utuh. Backend JSON menulis lewat berkas
sementara, fsync, lalu rename. Backend SQLite menyimpan blob yang sama
sebagai satu baris kv. Snapshot `data.clone()` menjadi rollback bila
simpan gagal. Flock per direktori data mencegah dua proses saling
menimpa.

Pekerjaan adalah `job` berlangkah. Kursi gateway berjalan di goroutine.
Kursi Muse diantrekan sebagai berkas di `queue/requests/` dengan
semantik at-least-once. Pesan terjadwal dieksekusi tick yang sama lewat
`submitLocked`, jadi pesan dan perubahan jadwal tersimpan dalam satu
blob. Idempotensi kiriman HTTP dijaga `submissionId`.

Batas HTTP memasang header keamanan dan CSP, menolak Host di luar
`TRUSTED_HOSTS`, dan menolak `Sec-Fetch-Site: cross-site` untuk API.
Bila PIN aktif, API mewajibkan cookie sesi HMAC plus id sesi halaman di
memori JS. Header `X-Forwarded-For` dan `X-Forwarded-Proto` hanya
dipercaya dari proxy tepercaya. Tool melewati kebijakan
allow/prompt/deny dan mode rencana sebelum dispatch. URL tool diperiksa
penjaga SSRF di URL awal dan tiap hop redirect.

## Why: alasan bentuknya, dari catatan

- Satu binary Go dan frontend tertanam adalah pindahan dari Musehood
  Node, bukan rancangan baru. Commit pertama dan dokumen desainnya
  mencatat itu. Alasan meninggalkan Node tidak tercatat. Itu pertanyaan
  terbuka Q2 di `docs/decisions.md`.
- Provider dibuat agnostik lewat konfigurasi runtime. Tidak ada commit
  yang memutuskan 9Router. Itu pertanyaan terbuka Q1.
- Jembatan Telegram lahir dalam commit yang sama dengan webhook, di
  dalam binary yang sama, memakai long-poll. Alasan memilih long-poll
  tidak tercatat. Itu pertanyaan terbuka Q3.
- Inferensi diberi label inferensi di `docs/decisions.md`. Audit ini
  tidak mengubahnya menjadi fakta.

## Reframe: kata ahli untuk pola yang ditemukan

| Kata | Arti | Bagian Musehood Go yang dinamainya |
|---|---|---|
| Trust boundary | Garis tempat data luar mulai dipercaya | `validateHost`, `authorizeAPI`, proxy tepercaya |
| Append-only header | Header yang proxy tambahkan di belakang nilai klien | `X-Forwarded-For` dari nginx |
| Special-purpose address | Rentang IP yang bukan alamat publik biasa | CGNAT, NAT64, 6to4 di penjaga SSRF |
| At-least-once delivery | Kiriman bisa tiba lebih dari sekali, tidak boleh hilang | Antrean berkas kursi Muse |
| Idempotent operation | Menjalankan dua kali memberi hasil yang sama | `Release` kunci direktori, `submissionId` |
| Transient failure | Gagal sesaat yang layak dicoba lagi | Simpan jadwal gagal satu kali |
| Permanent failure | Gagal yang tidak akan berubah dengan mencoba lagi | Jadwal ke ruang yang sudah hilang |
| Dead code | Kode yang tidak pernah bisa jalan | Label rantai prompt di frontend |
| Redaction list | Daftar nilai yang harus disensor dari keluaran | `rememberAllSecretsLocked` |
| Ratchet | Batas mutu yang hanya boleh membaik | `scripts/ratchet.sh`, coverage 81,8% |

Bidang tetangga yang menyelesaikan bentuk masalah yang sama: keamanan
jaringan (daftar rentang khusus IANA), sistem antrean (at-least-once
dan dead-letter), dan desain API (validasi di batas, tipe di dalam).
Analoginya putus di satu titik. Musehood Go satu proses dan satu
pemilik, jadi solusi terdistribusi penuh tidak sebanding dengan
risikonya.

Deskripsi ulang dengan kata itu: Musehood Go adalah aplikasi lokal satu
pemilik dengan trust boundary di HTTP, antrean at-least-once untuk
kursi pekerja, dan satu blob state yang disimpan atomik. Risiko
utamanya bukan skala. Risiko utamanya adalah kegagalan diam-diam di
batas itu.

## Teach: ringkasan yang perlu dipegang

Musehood Go adalah grup chat lokal dengan tujuh kursi AI dan 112 tool.
Satu binary menjalankan semuanya. Data tinggal di direktori lokal.
Kursi bekerja dalam satu balasan sampai tugas tuntas atau batas putaran
tercapai.

Tiga hal menentukan apakah aplikasi ini bisa dipercaya. Pertama, batas
masuknya: PIN, host tepercaya, dan proxy tepercaya. Kedua, simpanannya:
satu blob yang ditulis atomik dengan rollback. Ketiga, antreannya:
pekerjaan tidak hilang dan tidak dobel saat restart.

Audit ini menemukan lubang di ketiga hal itu. Semuanya kecil dan
semuanya nyata. Rate limit PIN bisa dilewati di belakang nginx bawaan
repo. Penjaga SSRF meloloskan alamat non-publik. Jadwal bisa hilang
saat simpan gagal sesaat. Tiga rahasia tidak tersensor sesudah restart.
Perbaikannya ada di bawah, masing-masing dengan tes yang gagal dulu.

## Swarm dan interrogate: temuan dan nasibnya

Tiga adversaries read-only memeriksa tiga irisan: state backend, batas
HTTP, dan frontend/dokumen. Temuan hanya bertahan bila dibuktikan run.
Tidak ada temuan gaya atau dugaan yang masuk daftar.

| # | Temuan | Tingkat | Nasib |
|---|---|---|---|
| 1 | Rate limit PIN dilewati dengan memutar hop pertama `X-Forwarded-For` di belakang nginx `$proxy_add_x_forwarded_for` | Tinggi | Diperbaiki `44282de` |
| 2 | Penjaga SSRF meloloskan CGNAT, `0.0.0.0/8`, benchmarking, reserved, NAT64 dan 6to4 ber-IPv4 privat | Sedang | Diperbaiki `8331276` |
| 3 | Token GitHub, secret TOTP, header MCP tidak tersensor sesudah restart | Rendah-sedang | Diperbaiki `aaaaf9c` |
| 4 | Jadwal sekali-kirim hilang tanpa pesan bila simpan pertama gagal sesaat | Sedang | Diperbaiki `4045186` |
| 5 | Edit teks saja mengulang timer jadwal interval dari nol | Rendah | Diperbaiki `02e53d2` |
| 6 | `tzOffsetMinutes` diterima tanpa validasi rentang | Rendah | Diperbaiki `02e53d2` |
| 7 | DSN SQLite tidak di-escape. Direktori `a?1` dan `a?2` berbagi berkas database yang sama | Rendah-sedang | Diperbaiki `4d3b715` |
| 8 | `Release` kunci direktori tidak idempoten saat refs di atas 1 | Rendah | Diperbaiki `6427e79` |
| 9 | `apiDelete` dan unggahan XHR meledak `TypeError` pada badan JSON `null` | Rendah | Diperbaiki `9d213fa` |
| 10 | Sisa rantai prompt terhapus: tipe, label, CSS, komentar A/B basi | Rendah | Diperbaiki `9d213fa` |
| 11 | Skrip tes berat masih memanggil `/api/chains` dan dialog A/B yang sudah dihapus | Rendah | Terbuka, lihat di bawah |
| 12 | `/api/state` membawa field yang tidak dibaca frontend dan tidak dinyatakan di tipe `State` | Info | Terbuka, lihat di bawah |

Yang lolos pemeriksaan adversaries: guard Host dan Origin, bypass PIN,
auth konten pengguna, abuse unggahan, negosiasi kompresi, sweep mode
rencana semua tool, kebijakan tool semua jalur, matriks SSRF dasar,
guard redirect, drift tipe TypeScript ke Go, hitungan 112 tool, tujuh
kursi, versi dokumen, dan tautan relatif README/USAGE.

## Architect dan arena: bentuk perbaikan yang dipilih

Untuk `X-Forwarded-For` ada dua bentuk. Bentuk A memakai hop terakhir.
Bentuk B berjalan mundur melewati IP proxy tepercaya. Rubriknya:
tidak bisa dilewati, benar di banyak proxy, dan diff kecil. Bentuk A
menang untuk susunan repo ini. Proxy tepercaya menempel IP asli di
belakang, jadi hop terakhir adalah nilai yang ditambah proxy itu
sendiri. Di rantai dua proxy, hop terakhir adalah IP proxy kedua.
Rate limit jadi lebih ketat, bukan lebih longgar. Itu arah aman.
Bentuk B lebih tepat untuk rantai proxy panjang, tetapi menambah
ketergantungan pada daftar proxy yang harus lengkap. Script nginx
bawaan juga diubah menimpa header dengan `$remote_addr` sebagai lapis
kedua.

Untuk redactor, bentuk lama mendaftarkan rahasia di tiga tempat dengan
daftar yang berbeda. Bentuk baru satu fungsi
`rememberAllSecretsLocked` dipakai saat proses mulai dan saat cadangan
dipulihkan. Satu daftar berarti rahasia baru cukup ditambah sekali.

Untuk SSRF, saran awal memakai `netip.Addr.IsGlobalUnicast`. Run kecil
membuktikan itu tidak cukup. `IsGlobalUnicast` mengembalikan true
untuk CGNAT, `0.0.0.1`, benchmarking, dan reserved. Jadi penjaga
memakai daftar rentang khusus yang eksplisit, dan IPv4 tertanam di
NAT64 serta 6to4 diperiksa sebagai IPv4-nya.

Arena penuh dengan kandidat paralel tidak dijalankan. Perbaikannya
kecil dan bentuknya bisa diputuskan dengan rubrik di atas. Menjalankan
arena untuk diff satu baris melanggar laziness protocol.

## TDD: bukti gagal dulu, lolos kemudian

Setiap perbaikan punya tes regresi yang gagal sebelum perbaikan dan
lolos sesudahnya. Contoh keluaran gagal yang tercatat:

- `TestClientIPTrustedProxy`: `clientIP = "198.51.100.1", mau
  "203.0.113.9"`.
- `TestSecuritySSRFMatrix`: `URL harus ditolak:
  "http://100.64.0.1/"`.
- `TestRedactionAfterRestart`: tiga rahasia tidak tersensor sesudah
  restart.
- `TestScheduleTransientSaveFailure`: `scheduled=0 messages=0`.
  Jadwal hilang tanpa pesan.
- `TestScheduleIntervalTextEditKeepsNextAt`: NextAt bergeser satu jam
  karena edit teks.
- `TestScheduleTzOffsetRange`: offset -721, 841, dan 100000 diterima.
- `TestSQLiteStoreDirWithQueryChars`: `data.db` di direktori sendiri
  kosong.
- `TestDataDirLockDoubleRelease`: catatan kunci hilang padahal
  pegangan kedua masih memegang.
- Unit frontend `apiDelete`: `TypeError: Cannot read properties of
  null (reading 'error')`.

Sesudah perbaikan, tes yang sama lolos. Validasi penuh ada di bagian
verifikasi.

## Blast radius: yang bisa ikut patah

- `clientIP` dipakai rate limit login dan audit. Hop terakhir mengubah
  kunci rate limit hanya untuk header multi-hop. Header satu nilai tidak
  berubah. Tes login lama diperbarui ke semantik append nginx.
- `checkPublicURL` dipakai tool web, browser, CDP, skill install, dan
  tool kustom. URL publik biasa tidak berubah. Rentang dokumentasi
  TEST-NET kini ditolak. Rentang itu memang tidak bisa dijangkau.
- `rememberAllSecretsLocked` menambah sensor, tidak mengurangi. Satu
  pengecualian lama dipertahankan: `APIToken` tidak didaftarkan karena
  harus bisa ditampilkan sekali saat regenerate.
- Jadwal: kegagalan validasi permanen tetap menghabiskan giliran,
  sesuai tes lama `TestScheduleFailedOnceReload`. Hanya kegagalan
  simpan yang dicoba lagi di tick berikut.
- DSN SQLite: path tanpa `?`, `#`, `%` tidak berubah.
- Frontend: label rantai tidak pernah tampil karena backend tidak
  mengirim field-nya. Menghapusnya tidak mengubah tampilan.

Fakta keamanan yang menopang perbaikan pertama dibuktikan run:
sepuluh login salah dengan hop pertama berputar tidak pernah kena 429
sebelum perbaikan. Sesudah perbaikan, kunci rate limit adalah hop
terakhir yang tetap.

## Statechart: keadaan jadwal

Diagram ini deskriptif dari kode, bukan hasil model checker. Tidak ada
model TLA+ atau bukti Lean di repo, dan memasang TLC hanya untuk audit
ini tidak sebanding. Invarian yang dijaga tes: pesan dan perubahan
jadwal tersimpan dalam satu blob, dan gagal simpan sesaat tidak
menghabiskan jadwal.

```mermaid
stateDiagram-v2
    [*] --> Menunggu
    Menunggu --> JatuhTempo: NextAt lewat
    JatuhTempo --> Terkirim: submit dan simpan lolos
    JatuhTempo --> Menunggu: simpan gagal sesaat
    JatuhTempo --> Habis: validasi permanen gagal
    Terkirim --> Menunggu: jadwal berulang maju
    Terkirim --> Habis: sekali kirim
    Habis --> [*]
```

## Verifikasi

- Backend: `gofmt -l` bersih, `go vet ./...` bersih, `govulncheck ./...` tanpa kerentanan, `bash scripts/ratchet.sh` OK.
- Backend: `go test ./...` lolos penuh, paket internal 391 detik pada run serial ini.
- Frontend: `npm run check` 0 error dan 0 warning.
- Frontend: unit 169 lolos, component 65 lolos, `npm run build` lolos.
- Live sesudah audit: healthz tetap v1.12.27. Binary live tidak
  diganti. Perbaikan belum dirilis dan belum dideploy.

Angka di atas adalah hitungan tes, bukan klaim performa. Tidak ada
benchmark yang dijalankan dan tidak ada klaim kecepatan yang dibuat.
Satu run suite membuktikan tes itu lolos pada run itu. Itu saja.

## Yang masih terbuka

1. Skrip tes berat basi. `tests/frontend-e2e-chains.mjs`,
   `frontend-e2e-heavy.mjs`, `frontend-heavy3.mjs`,
   `frontend-a11y-heavy.mjs`, `frontend-visual-heavy.mjs`, dan
   `frontend-heavy-stress.mjs` masih memanggil `/api/chains` atau
   dialog A/B yang sudah dihapus. Baseline visual `heavy-ab-*`,
   `heavy-rantai-*`, dan `pengaturan-rantai` ikut basi. Memperbaikinya
   butuh menjalankan tiap suite browser untuk membuktikan hasil.
   Itu unit kerja tersendiri, bukan tambalan setengah.
2. Payload `/api/state` membawa field yang tidak dibaca frontend:
   `jobs`, `scheduled`, `memories`, `hubMessages`, `delegations`,
   `skillUsage`, dan kawan-kawannya. Rahasia sudah dikosongkan, jadi
   ini soal ukuran payload dan kejujuran tipe, bukan kebocoran.
   Memangkasnya mengubah kontrak wire dan butuh keputusan sendiri.
3. Empat pertanyaan fondasi di `docs/decisions.md` menunggu Arman.
4. Rilis dan deploy perbaikan ini menunggu perintah Arman.

Ditutup 19 Des 2026 sore atas perintah Arman (rilis v1.12.28):
butir 1 dan 2 selesai — skrip tes basi dialihkan ke alur yang
masih ada dan baseline visualnya dibuat ulang, `/api/state`
dipangkas ke field yang dibaca frontend. Butir 3 tetap menunggu
Arman. Butir 4 dijalankan sebagai rilis v1.12.28.

## Correct dan no-prose: pola kesalahan berulang

Kelas kesalahan yang muncul dua kali atau lebih:

- Fitur dihapus, sisanya tertinggal. Rantai prompt dan uji A/B
  meninggalkan tipe, label, CSS, komentar, skrip tes, dan baseline.
  Perbaikan strukturalnya: hapusan fitur harus menyapu grep nama fitur
  di frontend, tes, dan baseline dalam commit yang sama.
- Daftar yang sama ditulis di banyak tempat lalu menyimpang. Daftar
  rahasia redactor adalah contohnya. Sudah diganti satu fungsi.
- Pesan commit yang sama untuk 24 commit pada 15 Des 2026 membuat
  riwayat sulit dibaca. Commit audit ini masing-masing menyatakan
  perubahan dan alasannya.

`AGENTS.md` repo 6.730 byte. Isinya aturan operasional dan validasi
yang sebagian sudah ditegakkan tes dan ratchet. Audit ini tidak
menghapus prosa apa pun. Ablasi buta untuk membuktikan nilai tiap
aturan butuh sembilan run terisolasi dan tidak sebanding untuk audit
ini. Langkah berikutnya bila Arman mau: jalankan ablasi itu sebagai
unit tersendiri.

## Reflect dan automate-me: usulan, menunggu persetujuan

- Usulan: tambahkan aturan hapusan fitur ke `AGENTS.md` repo, atau
  lebih baik, cek grep di `scripts/ratchet.sh` untuk rute terhapus
  yang masih dirujuk skrip tes. Belum diterapkan. Menunggu persetujuan
  Arman.
- Aturan kerja Arman sudah tercatat di `AGENTS.md` dan memori. Membuat
  skill mode pribadi baru dari audit ini tidak menambah apa-apa dan
  butuh masukan Arman langsung. Tidak dibuat.

## Disposisi 36 skill workflow

| Skill | Dipakai bagaimana |
|---|---|
| poteto-mode | Kerangka kerja, prinsip, subagen, laporan ringkas |
| in-your-own-words | Bagian tujuan |
| sharpen | Versi tajam tugas di bagian tujuan |
| reframe | Tabel kata ahli |
| how | Bagian cara kerja |
| why | Bagian alasan dari catatan |
| teach | Ringkasan yang perlu dipegang |
| recall | Kapsul keadaan awal |
| ketchup | Ringkasan akhir untuk Arman, barang menunggu disebut |
| ketchup-video | Tidak dipakai. Tidak ada video yang diminta |
| blast-radius | Bagian dampak perbaikan |
| architect | Dua bentuk perbaikan XFF dan redactor |
| arena | Rubrik kandidat di bagian architect. Arena penuh tidak sebanding |
| swarm | Tiga irisan paralel read-only |
| interrogate | Adversaries wajib bukti run |
| tdd | Tes gagal dulu untuk tiap perbaikan |
| typescript-best-practices | Irisan frontend: cast, any, union, drift tipe |
| no-comments | Komentar basi A/B dihapus, komentar mengapa dipertahankan |
| unslop | Prosa laporan dan dokumen ini |
| technical-writing | Struktur dan kalimat dokumen ini |
| bro | Ringkasan akhir bahasa biasa |
| create-verification-skill | Tidak dibuat. Harness tes yang ada sudah jadi jalan verifikasi |
| maintain-verification-skill | Harness yang ada diperiksa. Skrip basi dicatat terbuka |
| create-formal-verification-skill | Tidak dibuat. Tes regresi dan fuzz yang ada menjangkau temuan ini |
| maintain-formal-verification-skill | Tidak ada skill verifikasi formal di repo untuk dirawat |
| statechart | Diagram keadaan jadwal, deskriptif, bukan model checker |
| benchmark-checklist | Tidak ada klaim performa. Angka tes dijelaskan batasnya |
| figure-it-out | Rencana fase audit ini |
| show-me-your-work | Log keputusan TSV di luar repo |
| setup-pstack | Diperiksa. Tidak ada aturan model. Konfigurasi tidak diubah tanpa pilihan Arman |
| automate-me | Tidak dibuat. Alasan di bagian reflect |
| reflect | Usulan di atas, menunggu persetujuan |
| correct | Kelas kesalahan berulang |
| no-prose | Inventaris `AGENTS.md`, ablasi tidak dijalankan |
| make-bot-ui | Tidak relevan. Tidak ada webhook Grok Bot di tugas ini |
| poteto-help | Peta 60 skill: 36 workflow dan 24 principle |

## Disposisi 24 principle

| Principle | Keputusan yang diubahnya |
|---|---|
| attack-the-premise | Premis `IsGlobalUnicast` cukup dibuktikan salah dengan run |
| boundary-discipline | Validasi tz dan SSRF di batas masuk |
| build-the-lever | Tes regresi sebagai alat bukti yang bisa dijalankan ulang |
| encode-lessons-in-structure | Satu daftar rahasia, bukan tiga daftar prosa |
| exhaust-the-design-space | Dua bentuk XFF dibandingkan, bukan tiga prototipe |
| experience-first | Tidak ada fitur baru. Pengalaman yang ada dijaga |
| explain-the-number | Hitungan tes tidak dijual sebagai klaim performa |
| fix-root-causes | Hop terakhir, bukan tambalan di rate limit |
| foundational-thinking | Bentuk data state dipahami sebelum mengubah jadwal |
| guard-the-context-window | Irisan swarm mengembalikan ringkasan, bukan dump mentah |
| laziness-protocol | Arena penuh dan video ditolak sebagai tidak sebanding |
| make-operations-idempotent | Release kunci dan jadwal coba lagi |
| migrate-callers-then-delete-legacy-apis | Pemanggil redactor lama diganti lalu dihapus |
| minimize-reader-load | Kode mati rantai prompt dihapus |
| model-the-domain | Keadaan jadwal digambar sebagai statechart |
| never-block-on-the-human | Perbaikan reversibel jalan tanpa menunggu. Rilis menunggu |
| outcome-oriented-execution | Keadaan akhir: bug tertutup, bukan tambalan sementara |
| prove-it-works | Tes gagal dulu, suite, healthz live |
| redesign-from-first-principles | Redactor dirancang sebagai satu daftar sejak awal |
| separate-before-serializing-shared-state | Irisan swarm read-only, satu penulis commit |
| sequence-verifiable-units | Satu bug, satu tes, satu commit |
| subtract-before-you-add | Sisa fitur terhapus dibuang sebelum menambah apa pun |
| test-behavior-not-implementation | Tes memeriksa perilaku terlihat, bukan isi fungsi |
| type-system-discipline | Drift tipe TS ke Go diperiksa mekanis |
