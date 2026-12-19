# AGENTS.md — Musehood Go

## Aturan menulis (dari Orwell, 1946)

Aturan ini mengatur prosa: docs, pesan commit, laporan. Jangan ubah kode atau istilah teknis; pakai kata sehari-hari hanya bila ketepatan tidak hilang.

1. Jangan pakai metafora atau ungkapan yang sudah usang.
2. Jangan pakai kata panjang bila kata pendek cukup.
3. Bila satu kata bisa dibuang, buang.
4. Pakai kalimat aktif, bukan pasif.
5. Jangan pakai kata asing/jargon bila ada padanan sehari-hari.
6. Langgar aturan mana pun daripada menulis sesuatu yang buruk.

Periksa setiap keluaran prosa terhadap aturan ini sebelum dikirim.

## Pesan commit

Nyatakan apa yang berubah dan mengapa, dengan kata biasa. Tanpa bahasa pencapaian ("comprehensive", "robust", "seamless"). Pembaca harus paham dalam sekali baca.

## Institusi harness

Aturan runtime yang berlaku untuk semua kursi dan semua pekerjaan.
Peta lengkapnya ada di `docs/harness-book1.md`.

- **Batas persetujuan.** Tool berisiko (shell, eksekusi kode, git
  commit, HTTP POST, rewind, hapus file) butuh persetujuan pemilik.
  Kebijakan per tool: `allow / prompt / deny` di Pengaturan. Prompt
  tidak pernah menaikkan izin; hanya runtime dan pemilik yang bisa.
- **Definisi verifikasi.** Tugas kode selesai hanya bila hasilnya
  dijalankan atau dites dan keluarannya terlihat. "Sudah ditulis"
  bukan selesai. Runtime menegakkan ini dengan gerbang verifikasi:
  balasan yang menulis file tanpa menjalankan apa pun mendapat satu
  dorongan verifikasi sebelum ditutup.
- **Precedence prompt.** Identitas dan peran kursi, lalu memori dan
  skill, lalu dokumen dan instruksi tool, lalu mode ruang, lalu
  riwayat, lalu permintaan pemilik. Lapisan yang lebih khusus tidak
  membatalkan batas persetujuan atau definisi verifikasi.
- **Pemulihan.** Error konteks-terlalu-panjang dipotong dan dicoba
  sekali. Balasan terpotong dilanjutkan, bukan direkap. Kompaksi yang
  gagal tiga kali berurutan berhenti mencoba. Tidak ada pemulihan
  tanpa batas percobaan.
- **Kejujuran berhenti.** Bila batas putaran tercapai atau pemulihan
  gagal, balasan menyatakan bagian yang belum selesai. Tidak ada
  klaim selesai untuk pekerjaan yang belum terbukti.

## Validasi per jenis perubahan

Tiap jenis perubahan punya validasi wajib sendiri. Jangan jalankan
semua suite untuk perubahan kecil, dan jangan lewati validasi yang
sesuai jenisnya.

| Jenis perubahan | Validasi wajib | Tidak dicakup |
|---|---|---|
| Backend Go (`internal/musehood`, `main.go`) | `go test ./...`, `go vet ./...`, `gofmt -l .` bersih, `govulncheck ./...` | Perilaku browser nyata; latensi gateway eksternal |
| Frontend (`frontend/src`, `frontend/static`) | `cd frontend && npm run check`, `npm run test:unit`, `npm run test:component`, suite `node tests/frontend-e2e*.mjs` yang terkait | Kebenaran backend; suite browser butuh Chromium terpasang |
| Docs saja (`*.md`) | Baca ulang hasilnya; pastikan file yang disebut benar-benar ada | — |
| Rilis | Semua di atas + build multi-arch + verifikasi hash aset | Deploy dan update VPS tetap butuh perintah pemilik |

`go test ./...` default tidak menjalankan benchmark (`-bench`), fuzz
lama, tes browser frontend, dan skenario kursi nyata terhadap
gateway eksternal. Perubahan pada loop agen, tool, atau MCP wajib
ditambah skenario kursi nyata, bukan hanya unit test.

## Budget konteks

Tiap lapisan prompt punya pemilik dan cap token (estimasi 4 rune per
token). Nilai yang berlaku ada di `layerBudgets`
(`internal/musehood/harness_book1_ext.go`) dan `contextBudgetChars`
(`internal/musehood/harness_book1.go`):

| Lapisan | Pemilik | Cap |
|---|---|---|
| Sistem (identitas + peran) | `prompts.go` | 6.000 token |
| Instruksi tool | `prompts.go` / skema tool | 8.000 token |
| Skill aktif | pemuat skill | 3.000 token |
| Katalog skill | pemuat skill | 2.000 token |
| Dokumen | pemuat dokumen | 2.000 token |
| Memori | pemuat memori | 1.500 token |
| Mode ruang | pengaturan ruang | 1.000 token |
| Preferensi HUMANS | pemuat `~/.humans/HUMANS.md` | 500 token |
| Riwayat (total) | `applyContextBudget` | 100.000 karakter |

Lapisan yang lewat cap dipangkas dengan penanda jujur dan dicatat ke
log. Menaikkan cap mana pun butuh review ekstra: sebut alasannya,
lapisan mana yang dikurangi sebagai gantinya, dan bukti skenario
tidak regresi.

## File generated

File berikut hasil build. Jangan edit langsung; edit sumbernya lalu
build ulang.

- `frontend/build/` — hasil `cd frontend && npm run build` dari
  `frontend/src/` dan `frontend/static/`. Di-embed ke binary lewat
  `//go:embed all:frontend/build` di `main.go`.
- `frontend/.svelte-kit/` — hasil `svelte-kit sync`.
- `dist/` — hasil build rilis multi-arch.
- Binary dev `dist/dev/musehood-go` — hasil `go build` dari
  `build.sh`, dipakai tes E2E.
- Binary produksi `musehood-go-v<versi>` di root repo — salinan
  `dist/linux-amd64/musehood-go` yang dipakai service; jangan
  ditimpa build dev atau tes. Cadangan lama ada di
  `~/workspace/musehood-go-backups/`.

Urutan build: build frontend dulu, baru `go build`. Binary yang
dibangun tanpa `frontend/build` segar akan menyajikan UI lama.

## Larangan ("never")

- Never tampilkan nilai API key, token, password, atau cookie sesi
  di chat, log, atau commit. Alternatif: sebut nama file
  penyimpannya (mode 600) tanpa nilainya.
- Never rilis versi baru, deploy, atau update VPS tanpa perintah
  pemilik. Alternatif: build lokal dan laporkan siap.
- Never jalankan `makefun claim` tanpa perintah pemilik dan tanpa
  entry yang menang.
- Never edit file generated (lihat bagian di atas). Alternatif:
  edit sumbernya, build ulang.
- Never naikkan izin tool dari prompt. Alternatif: minta pemilik
  mengubah kebijakan di Pengaturan.
- Never jalankan dua proses berat bersamaan di VM (build pi, suite
  penuh, ffmpeg). Alternatif: antrekan satu per satu.
- Never pakai provider yang sedang dilarang pemilik untuk agent
  (atmorouter; agentrouter di pi). Alternatif: pakai urutan
  provider yang berlaku dan tes model dulu.

## Ratchet

Baseline hanya boleh membaik:

- Coverage backend: minimal 81,8% (baseline di
  `scripts/ratchet-baseline.txt`).
- File Go di atas 1.900 baris: hanya yang tercatat di baseline, dan
  jumlah barisnya tidak boleh naik.

Jalankan `bash scripts/ratchet.sh` untuk memeriksa. Skrip gagal
(exit bukan 0) bila ada file baru melewati 1.900 baris, file
baseline bertambah baris, atau coverage yang diberikan
(`bash scripts/ratchet.sh coverage.txt`) berada di bawah baseline.
Menurunkan baseline butuh alasan tertulis di commit; menaikkan
baseline karena membaik selalu boleh.

## Menghapus fitur

Hapusan fitur wajib menyapu rujukannya dalam commit yang sama:
grep nama fitur, rute API, dan id dialog/tombolnya di `frontend/src`,
`tests/`, dan baseline visual. Skrip tes yang menguji fitur itu
dihapus atau dialihkan ke alur yang masih ada, baseline visualnya
dihapus atau dibuat ulang, dan pola rujukannya ditambah ke cek
fitur terhapus di `scripts/ratchet.sh`. Audit 19 Des 2026 menemukan
rantai prompt, uji A/B, debat, voting, peserta ruang, dan Tanya
Progres masih dirujuk skrip tes lama sesudah fiturnya dihapus.

## Laporan kemajuan

Kalimat biasa: apa yang berubah, apa yang gagal, apa berikutnya. Mulai dari tiga baris; tambah detail hanya bila mengubah tindakan berikutnya.
