# Rilis v1.12.26 — 8 Des 2026

Patch dari v1.12.25. Isi: sembilan perbaikan dari laporan
`/reframe` 8 Des 2026, atas pilihan Arman ("semuanya"), plus satu
perbaikan integrasi. Tanpa fitur baru dan tanpa perubahan perilaku
selain yang disebut di bawah. Dashboard biaya tidak termasuk —
Arman mengecualikannya secara eksplisit dari "semuanya".

## Sembilan perbaikan

- **Verifikasi jalur native di batas putaran** (`302ca79`):
  menutup celah yang ditunda di v1.12.25 — di batas 12 putaran,
  jalur native langsung ke ringkasan akhir tanpa dorongan
  verifikasi. Kini fase verifikasi jalan juga sesudah batas habis,
  seperti di jalur utama. Tes regresi baru
  `TestNativeVerifiesAfterRoundLimit` dan
  `TestNativeVerifiesAfterRoundLimitTextReply`.
- **Kontrak antrean file + nomor urut SSE** (`4e175d8`):
  perjanjian pengiriman kini tertulis di
  `docs/queue-sse-contract.md`. Balasan antrean dipakai sekali:
  balasan utuh pertama dipindah ke arsip `queue/consumed/`
  sebelum dikembalikan ke mesin langkah; balasan kedua untuk
  kunci yang sama ditolak. JSON yang belum valid dibaca ulang
  paling banyak 40 kali berturut-turut tanpa perubahan, lalu
  masuk dead-letter; request yang tak pernah dibalas kedaluwarsa
  sesudah 6 × `museWait` (bawaan 60 menit) dan masuk dead-letter
  juga. Tiap event `state` di `/api/events` membawa nomor urut
  monotonik; klien refetch `/api/state` bila nomor lompat, dan
  pelanggan SSE yang lambat ditandai `missed: true` pada event
  berikutnya. Tes baru 7 buah.
- **Kunci DATA_DIR agar satu proses saja yang menulis**
  (`c14c460`): dua proses server dengan `DATA_DIR` yang sama
  tidak lagi berjalan bersamaan tanpa sadar — proses kedua gagal
  dengan pesan jelas, bukan merusak state bersama. Kunci dilepas
  saat proses mati atau restart. Tes baru 5 buah.
- **Rotasi token pekerja + audit ambient authority** (`ce6d653`):
  endpoint `POST /api/worker-token/regenerate` + tombol di
  Pengaturan memutar token pekerja; token lama langsung tidak
  berlaku dan `worker-token.txt` ditulis ulang. Audit baca-saja
  di `docs/ambient-authority-audit-2026-12-08.md` menemukan:
  tool membaca env/file di luar proyek, server MCP mewarisi
  seluruh env proses server (termasuk kredensial proxy), dan satu
  token global tanpa ikatan kursi bisa menjawab job kursi mana
  pun. Yang diperbaiki rilis ini: rotasi token. Masa berlaku
  page-session sengaja tetap 7 hari — tidak ada mekanisme refresh
  berjalan, jadi masa lebih pendek memaksa pemilik masuk ulang di
  tengah kerja. Tes baru `TestWorkerTokenRegenerate`.
- **Ukur blob state + nomor urut simpan** (`5d20721`): tiap
  simpan `data.json` kini bernomor urut monotonik; tulis basi
  dari proses lain terdeteksi dan diadopsi dengan aman; ukuran
  blob dan durasi simpan dicatat berkala ke log. Tes baru 7 buah.
  Perbaikan integrasi sesudahnya (`f57b780`): fsync dihapus dari
  tulis berkas nomor urut — fsync tambahan di bawah mutex global
  membuat `TestCircuitBreakerOpensAndCloses` lebih sering gagal;
  `data.json` sendiri tetap difsync.
- **Arsip ToolLog sebelum FIFO memotong** (`781a299`): entri
  ToolLog yang terpotong dari FIFO 5.000 kini diarsipkan ke
  `logs/`, bukan hilang; arsip disapu sesudah masa retensi.
  Tes baru 3 buah.
- **Token streaming dicatat + biaya tes kesehatan dipisah**
  (`ebfabc3`): panggilan streaming kini mencatat token — dulu
  `recordStat` menerima 0,0 di jalur stream, jadi biaya `/biaya`
  di Telegram adalah batas bawah. Biaya tes kesehatan model
  dicatat di bawah `__health__`, bukan kursi, dan tidak masuk
  `ProviderDailyUsage`. Dua baris dokumen/komentar yang masih
  menyebut streaming tidak dicatat diluruskan di rilis ini
  (`spendlimit.go`, `docs/features.md`). Tes baru 7 buah.
- **Produk satu pemilik di docs** (`6f9ae2e`):
  `docs/ownership.md` menetapkan Musehood Go sebagai produk satu
  pemilik: satu PIN membuka seluruh API, satu chat Telegram, ruang
  dan kursi sebagai organisasi kerja satu orang — bukan tenancy.
  Undang anggota, peran editor/pembaca, kuota per pengguna, dan
  mode rapat multi-pengguna di luar cakupan: ditolak, bukan
  ditunda.
- **`docs/decisions.md`** (`cb9ceb0`): catatan keputusan besar —
  18 keputusan yang berlaku, yang digantikan, yang dihapus 7 Des
  2026, yang tanpa jejak git, yang masih menggantung, dan angka
  tanpa alasan. Empat pertanyaan fondasi (kenapa 9Router, kenapa
  Go, kenapa Telegram satu binary, kenapa VPS) tetap menunggu
  jawaban Arman.

## Keamanan (tetap berlaku)

PIN aktif: `GET /api/state` tanpa auth = 401 di VM dan VPS.
Healthz publik hanya `{status, version}`. Token pekerja kini
bisa diputar dari Pengaturan bila bocor (butir 4); pekerja Muse
harus membaca ulang `worker-token.txt` sesudah rotasi.

## Validasi rilis

- `go test ./... -count=1` hijau (2 paket ok; 756 fungsi tes
  internal + 5 main + 25 benchmark; 757,8 dtk). Run pertama kena
  timeout 10 menit bawaan di bawah beban VM (load 8,98; ffmpeg
  jalan) — run ulang dengan `-timeout 20m` hijau bersih; tidak
  ada perubahan kode di antara keduanya.
- `go vet ./...` bersih; `gofmt -l` menemukan 1 file baru
  (`health_cost_test.go`, item 7) belum terformat — diformat
  ulang (hanya spasi), lalu bersih, dan dua tes terkait lolos
  sesudahnya. `scripts/ratchet.sh --lines-only` OK.
- `govulncheck ./...`: "No vulnerabilities found" (exit 0).
- Frontend tidak berubah di rilis ini (tidak ada file
  `frontend/` di 10 commit); check/unit/component/E2E tidak
  diulang — terakhir hijau pada validasi v1.12.25 (check 0
  error, unit 156, component 65, E2E Panel Git 12 PASS).
- Coverage tidak diukur ulang pada patch ini (terakhir 82,8%
  pada validasi v1.12.24); tes baru ditambahkan, tidak ada
  penghapusan cakupan.
- Sesudah deploy: healthz VM + VPS 200, versi v1.12.26;
  `/api/state` tanpa auth tetap 401 di keduanya; `git status`
  bersih.

## Yang tidak dipilih / tertunda

- Lomba `refresh()` di panel Git: dua `refresh()` yang berjalan
  bersamaan bisa saling menimpa status proyek yang tampil.
  E2E di-stabilkan dengan menunggu tombol Push aktif lagi sesudah
  push; perbaikan aplikasi (penanda generasi refresh) tetap
  ditunda — sudah ada sebelumnya, minor.
- Celah verifikasi jalur native (ditunda di v1.12.25) **sudah
  diperbaiki di rilis ini** (butir 1) — bukan lagi tertunda.
- Masa berlaku page-session 7 hari tidak diubah (butir 4):
  tidak ada mekanisme refresh berjalan; manfaatnya kecil karena
  `?ps=` hanya dipakai SSE dan konten pengguna.

Usulan lain dari daftar 39 ide tetap belum dipilih: dashboard
biaya/token (secara eksplisit dikecualikan Arman dari rilis
ini), memori kursi bisa dicari, rantai kursi visual, Telegram
Mini App, Musehood sebagai server MCP, mode rapat terjadwal.
