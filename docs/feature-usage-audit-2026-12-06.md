# Audit pemakaian fitur — 6 Des 2026

Perintah Arman: cek semua fitur, mana yang tidak penting atau sangat jarang dipakai. Laporan ini hanya menilai. Tidak ada fitur yang dihapus atau dimatikan.

## Cara membaca angka

Data produksi VM per 6 Des 2026: 319 pesan, 774 entri log tool, 124 job, 1 ruang, 7 kursi. Angka ini tidak murni pemakaian harian Arman. Ronde tes kita sendiri mengotori hampir semua statistik:

- 398 dari 774 entri log tool terjadi pada 4 Des (ronde semua-tool). Kursi uji C01 menyumbang 413 entri. Kursi itu sudah dihapus.
- 303 entri lain terjadi 29–30 Nov (tes berat ronde 2 dan 3).
- Pesan pemilik hanya 124 sejak 26 Nov. Puncak pesan (175 pada 30 Nov) adalah hari tes, bukan hari kerja biasa.
- VPS lebih bersih sebagai pembanding: 55 pesan, 136 entri log tool, 30 job — dan isinya juga skenario uji 3–4 Des.

Artinya: fitur yang hanya muncul di angka tes belum tentu pernah dipakai Arman untuk kerja nyata. Penilaian di bawah membedakan keduanya.

## Fitur yang tidak pernah terlihat dipakai

Bukti nol di data produksi VM dan VPS:

| Fitur | Bukti |
|---|---|
| Pesan terjadwal | 0 jadwal aktif (`/api/scheduled` kosong), 1 peristiwa `schedule` di log peristiwa |
| Template diskusi | 0 template (`/api/templates` kosong); 1 job `template` adalah tes |
| Rantai prompt (chains) | 0 rantai (`/api/chains` kosong) |
| Server MCP | 0 server terkonfigurasi; server `uji` yang muncul di log tool adalah server tes |
| Dokumen ruang (RAG) | 0 dokumen di ruang Utama |
| Uji A/B model | tidak ada kunci statistik A/B |
| Mode debat | 0 pesan debat |
| Perintah /slash | 0 pesan diawali `/` |
| Awalan `Tugas:` dan `Gambar:` | 0 pesan memakai kedua awalan itu |
| Lampiran file | folder `uploads/` kosong, 0 pesan ber-lampiran |
| Reaksi, rating, tag pesan | 0 dari 319 pesan |
| Ringkasan harian terjadwal | tidak diaktifkan di pengaturan |
| Webhook keluar | tidak dikonfigurasi |
| API eksternal ber-token | token eksternal tidak ada |
| Ruang multi-pengguna (participants) | hanya pemilik; 1 ruang di VM |
| Branching percakapan | hanya cabang `main` |
| Checkpoint/rewind (ruang) | 0 checkpoint tersimpan |
| Deteksi Ollama | tidak ada provider Ollama |
| Skill per kursi | tidak ada kursi yang ditempeli skill; `skillUsage` hanya berisi skill tes (`uji-tuntas`, `uji-skill-tuntas`) |
| `autoresearch`, `commit-workflow`, `review` (workflow API) | tidak ada bukti pemakaian di log |
| Ekspor per topik dan PDF | baru rilis 5 Des; belum ada bukti pemakaian nyata (wajar) |

## Tool yang tidak pernah dipakai kursi

Dari 119 tool bawaan, 17 tidak pernah muncul di log tool (774 entri, termasuk ronde semua-tool yang memang memaksa semua tool dipakai — jadi 17 ini bahkan tidak tersentuh ronde itu, atau hanya di instance uji terpisah):

`checkpoint`, `rewind`, `debug_inspect`, `debug_step`, `debug_stop`, `env_file`, `export_project`, `import_project`, `git`, `git_branch`, `git_commit`, `git_stash`, `github_push`, `project_snapshot`, `worktree_create`, `worktree_list`, `worktree_remove`.

Catatan per kelompok:

- Keluarga git (`git`, `git_commit`, `git_branch`, `git_stash`, worktree) tumpang tindih dengan Panel Git di UI. Panel Git terbukti dipakai di E2E, tool git-nya tidak. `github_push` belum bisa dipakai karena token GitHub di Pengaturan masih kosong.
- Debugger DAP: `debug_launch` 3× dan `debug_breakpoint` 2× (semua dari ronde tes), tetapi inspect/step/stop tidak pernah. Sesi debug tidak pernah dituntaskan kursi.
- `checkpoint`/`rewind` sebagai tool tidak pernah dipakai; checkpoint ruang juga kosong.
- `env_file`, `export_project`, `import_project`, `project_snapshot`: tidak pernah.

Tool yang hanya dipakai 1–2 kali dan hampir pasti dari ronde tes: `ask_question`, `http_post`, `learn`, `memory_reflect`, `memory_edit`, `todo_update`, `hub_message`, `complexity_report`, `security_scan`, `ast_grep`, `lsp_diagnostics`, `github_read`, `github_actions`, `edit_many`, `outline`, `find_references`, `run_lint`, `format_code`, `todo_scan`.

## Fitur yang sudah mati secara de facto

- Provider `cm-cli` masih menyumbang 221 permintaan di statistik, tetapi providernya sudah dihapus 1 Des. Statistiknya sisa sejarah.
- Model `rs/gemini-3.8-flash` (242 permintaan) adalah model Plamo lama; kursi kini memakai model lain.
- Dari 10 provider terdaftar di VM, hanya `rs` yang aktif dan `hc` yang dipakai kursi. `xi`, `as`, `ag`, `ht`, `fp`, `agy`, `9r`, `atmorouter` tidak dipakai kursi mana pun saat ini (atmorouter memang dilarang Arman).
- Di VPS, kursi M01–M05 bermodel kosong. Hanya MUSE dan M10 yang bisa menjawab.
- Folder `projects/` berisi 189 MB, sebagian besar proyek tes (`uji-baseline-tool`, `uji-sesudah-*`, `demo-live`). Proyek nyata yang terlihat: `hello-api`.
- Memori durable berisi 7 entri, semuanya kode uji (BIRU-7429, UNGU-9137, MELATI-7341, dan sejenisnya). Tidak ada memori kerja nyata.

## Tumpang tindih

- Tiga mekanisme pipeline: awalan `Tugas:`, template diskusi, dan rantai prompt (chains). Ketiganya menjalankan urutan kursi. Tidak satu pun dipakai nyata (0 pesan `Tugas:`, 0 template, 0 rantai).
- Tiga jalur screenshot: `screenshot_url`, `browser_screenshot`, `browser_capture`.
- Dua memori kursi: `memory_save` (per kursi, 8×) dan memori durable (`memory_retain` 7×, `memory_recall` 14×) plus `learn` (1×). Isinya sampai sekarang hanya kode uji.
- `hub_message` (1×) vs mention biasa, yang dipakai 110 dari 124 pesan pemilik.
- Ekspor empat format (JSON, Markdown, HTML, PDF) untuk kebutuhan yang sama.

## Yang jarang terlihat tetapi sebaiknya dipertahankan

- **Backup/restore**: hanya 4 peristiwa backup. Ini jaring pengaman, bukan fitur harian. Menghapusnya menghilangkan jalan pulang saat data rusak.
- **Persetujuan pemilik**: 28 peristiwa approval. Jarang karena memang hanya untuk tindakan berisiko. Ini inti keamanan.
- **Telegram**: 92 peristiwa telegram di log. Notifikasi dan menu bot dipakai nyata; yang belum terbukti hanya penerimaan live oleh Arman sendiri.
- **Kompaksi/ringkasan**: `summaryCount` 301 dan 4 job `roomsum`. Bekerja diam-diam di latar; ruang panjang bergantung padanya.
- **Pesan tersemat (pin)**: 4 pesan. Kecil, murah, tidak mengganggu.
- **Kesehatan model berkala, circuit breaker, reconnect gateway**: tidak terlihat di UI, tetapi statistik menunjukkan 64 pesan error dari 319 — jalur pemulihan ini yang membuat kursi tetap menjawab.
- **Pencarian**: tidak tercatat di log tool (itu aksi pemilik di UI), jadi ketiadaan angka bukan bukti tidak dipakai. Hal yang sama berlaku untuk ekspor, Panel Git, dan pengaturan: log tool hanya mencatat tool kursi.

## Kandidat hapus/nonaktifkan, dari paling aman

1. **Awalan `Tugas:` dan `Gambar:`** — 0 pemakaian. Menghapusnya tidak menghilangkan kemampuan apa pun: mention kursi dan tool `generate_image` tetap ada. Risiko: tidak ada yang diketahui.
2. **Perintah /slash** — 0 pemakaian; lima perintahnya meniru hal yang bisa diketik biasa. Risiko: kecil.
3. **Rantai prompt (chains)** — 0 rantai dibuat. Fungsinya tumpang tindih dengan template dan `Tugas:`. Risiko: kehilangan jadwal cron internal rantai (juga tidak dipakai).
4. **Template diskusi** — 0 template. Risiko: sama seperti di atas; satu dari tiga pipeline cukup.
5. **Tool worktree (`worktree_create/list/remove`)** — tidak pernah dipakai; kursi tidak pernah butuh worktree. Risiko: kecil.
6. **Tool `git`, `git_branch`, `git_stash`** — tidak pernah dipakai; Panel Git dan `allowlist_shell` menutup kebutuhan yang sama. `git_commit` sebagai tool juga 0, tetapi Panel Git memakai endpoint commit sendiri, jadi menghapus tool tidak menyentuh panel. Risiko: kecil.
7. **Debugger DAP (`debug_*`)** — 632 baris kode + ketergantungan `dlv`; sesi tidak pernah dituntaskan kursi. Risiko: kehilangan kemampuan debug interaktif yang belum pernah terbukti berguna.
8. **Mode debat dan voting** — debat 0, voting 1 sebutan. Risiko: kecil; keduanya hanya jalur prompt tambahan.
9. **Ruang multi-pengguna (participants)** — hanya pemilik yang memakai aplikasi ini. Risiko: menghapusnya menutup pintu kolaborasi yang belum pernah dibuka.
10. **Uji A/B model** — tidak ada bukti pemakaian. Risiko: kecil.
11. **Dokumen ruang (RAG)** — 0 dokumen. Risiko: kehilangan jalur konteks dokumen; lampiran file biasa tetap ada.
12. **Deteksi Ollama** — tidak ada provider Ollama. Risiko: kecil selama Arman tidak menjalankan Ollama lokal.
13. **`autoresearch`** — tidak ada bukti pemakaian; menjalankan skrip benchmark berulang adalah fitur paling khusus di katalog. Risiko: kecil.
14. **Provider tak terpakai di daftar VM** (`xi`, `as`, `ag`, `ht`, `fp`, `agy`, `9r`) — bukan fitur kode, hanya entri konfigurasi. Menghapus entri tidak menghapus kemampuan; bisa ditambah lagi. `agy` adalah fallback yang disiapkan Arman, jadi jangan hapus yang itu tanpa keputusan khusus.
15. **Proyek tes di `projects/`** — bukan fitur, hanya data. `uji-*` dan `demo-live` memakan sebagian besar 189 MB.

Yang tidak masuk daftar kandidat walau angkanya kecil: backup/restore, persetujuan, Telegram, kompaksi, kesehatan model, pencarian, ekspor (baru rilis), Panel Git (baru dituntaskan 4 Des dan E2E-nya hijau).

## Inti

Fitur yang benar-benar dipakai Arman dan kursi sehari-hari sempit: chat dengan mention, tool file/kode dasar (`write_file`, `run_code`, `read_file`, `web_search`, `fetch_url`, `run_shell`), persetujuan, Telegram, dan ringkasan otomatis. Sisanya — sekitar separuh katalog fitur dan 17 tool — belum pernah terbukti dipakai di luar ronde tes kita sendiri. Keputusan menghapus tetap di Arman; laporan ini tidak mengubah apa pun.
