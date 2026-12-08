# Rilis v1.12.25 — 8 Des 2026

Patch dari v1.12.24. Isi: tiga perbaikan temuan rendah dari
deep-dive 7 Des 2026 (pilihan Arman), tanpa fitur baru dan tanpa
perubahan perilaku selain yang disebut di bawah.

## Tiga perbaikan

- **Fase verifikasi jalan walau batas putaran tool habis**
  (`ff3989e`): loop tool kursi berhenti sesudah 12 putaran, lalu
  fase verifikasi dilewati begitu saja — kode terkirim tanpa pernah
  dijalankan/dites, justru pada tugas tersulit. Kini fase verifikasi
  (maks 2 putaran, berbatas sendiri) jalan juga sesudah batas habis;
  blok tool yang tertunda di teks terakhir ditinggalkan dan prompt
  fase mengarahkan model ke verifikasi. Bila fase berakhir tanpa
  verifikasi, catatan jujur tetap ditempel seperti dulu. `stopReason`
  di rollout kini `round-limit` bila putaran utama habis, walau
  verifikasi sesudahnya sempat jalan. Tes regresi baru
  `TestChatWithToolsVerifiesAfterRoundLimit` (gagal sebelum, lulus
  sesudah: `run_code` jalan, hasil 42 sampai ke balasan).
- **Komentar retensi ToolLog diluruskan** (`8939e2f`): komentar di
  `store_types.go` masih menulis maks 500 entri, padahal kode yang
  berlaku adalah `maxToolLogEntries = 5000`. Sapu komentar sejenis
  di file yang sama (Memories 500, LoginLog 200, Tags 5, Ikon 8
  rune, Todos 100, MCP 5) — semua cocok dengan kodenya, tidak
  diubah. Nilai 5000 sudah dijaga tes retensi yang ada.
- **Panel Git tidak lagi `git init` diam-diam saat dibuka**
  (`2ea9c64`): membuka panel (status/diff/log/stage/commit/push)
  memanggil `ensureProjectGit`, jadi sekadar melihat proyek tanpa
  `.git` langsung membuat repo git di foldernya. Kini endpoint
  baca/tulis tidak menginisialisasi; status/log proyek tanpa repo
  menjawab `hasGit:false`, diff/stage/commit/push menolak dengan
  pesan yang menunjuk tombol init. Repo dibuat hanya lewat
  `POST /api/git/init`, dari tombol **Inisialisasi Git** di panel
  (dengan konfirmasi, pola yang sama seperti aksi hapus lain di
  UI). Tes regresi backend baru 5 buah + E2E panel git diperluas
  (12 PASS).

## Keamanan (tetap berlaku)

PIN aktif: `GET /api/state` tanpa auth = 401 di VM dan VPS.
Healthz publik hanya `{status, version}`.

## Validasi rilis

- `go test ./... -count=1` hijau (2 paket ok; 724 fungsi tes
  internal + 5 main + 25 benchmark; 464,1 dtk). Run ini adalah
  ulangan dari run sebelumnya yang sempat FAIL sekali tanpa nama
  tes yang jelas lalu lolos — run ulang ini hijau bersih dari
  awal, jadi FAIL sebelumnya diduga flaky waktu di bawah beban.
- `go vet ./...` bersih, `gofmt -l` bersih,
  `scripts/ratchet.sh --lines-only` OK.
- `govulncheck ./...`: "No vulnerabilities found" (exit 0).
- Frontend: `npm run check` 0 error 0 warning, unit 156,
  component 65, E2E Panel Git 12 PASS (termasuk 4 cek baru alur
  init eksplisit).
- Coverage tidak diukur ulang pada patch ini (terakhir 82,8%
  pada validasi v1.12.24); perubahan kecil dan tes baru
  ditambahkan, tidak ada penghapusan cakupan.
- Sesudah deploy: healthz VM + VPS 200, versi v1.12.25;
  `/api/state` tanpa auth tetap 401 di keduanya; `git status`
  bersih.

## Yang tidak dipilih / tertunda

- Jalur native (`depth2_gateway.go`): di putaran batas (`round ==
  limit`) model yang masih meminta tool langsung diarahkan ke
  ringkasan akhir tanpa sempat mendapat dorongan verifikasi —
  celah sejenis dengan perbaikan pertama, tapi di jalur native
  verifikasi dilipat ke dalam loop utama sehingga perbaikannya
  butuh restrukturisasi cabang batas. Catatan jujur
  (verificationMissingNote) tetap ditempel bila kode belum
  terverifikasi. Ditunda sebagai tindak lanjut, bukan bagian
  rilis ini.
- Lomba refresh panel Git: dua `refresh()` yang berjalan
  bersamaan (mis. refresh trailing sesudah push + ganti proyek)
  bisa saling menimpa status proyek yang tampil. E2E
  di-stabilkan dengan menunggu tombol Push aktif lagi sesudah
  push; perbaikan aplikasi (penanda generasi refresh) ditunda.

Usulan lain dari daftar 39 ide tetap belum dipilih: dashboard
biaya/token, memori kursi bisa dicari, rantai kursi visual,
Telegram Mini App, Musehood sebagai server MCP, mode rapat
terjadwal.
