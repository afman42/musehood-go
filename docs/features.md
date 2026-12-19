# Fitur & Referensi Tool

Bagian dari dokumentasi [Musehood Go](../README.md): fitur percakapan dan ruang, katalog lengkap 112 tool bawaan, dan catatan pendalaman fitur.

**Kepemilikan:** Musehood Go adalah produk satu pemilik — lihat [ownership.md](ownership.md).

## Percakapan

- Chat biasa mengikuti urutan tabel saat **Diskusi Bergilir** aktif, atau menuju kursi integrator saja saat toggle mati.
- Sebut kursi dengan `@Opus` atau kode seperti `@M10`. Beberapa mention akan ditangani sesuai urutan kursi. Gunakan **@ Kursi** atau tekan avatar untuk menyisipkan mention. Mention di dalam bubble pesan tampil sebagai tombol — tekan untuk membuka modal **Info kursi** (avatar, peran, provider/model, status hadir, skill aktif, memori) lengkap dengan tombol **Mention @Nama** untuk langsung menyebut kursi itu.
- **Buat gambar**: tombol **Buat Gambar** di composer menyebut kursi visual (@M03) dan memintanya membuat gambar lewat tool `generate_image`.
- **Markdown di bubble**: teks pesan dirender sebagai Markdown sintaks dasar lengkap (paragraf, heading ATX + setext, **bold**, *italic*, ~~coret~~, `kode` termasuk backtick ganda, blok kode fence + indentasi, blockquote, daftar berurut/tak berurut bersarang + checkbox, tabel GFM, tautan termasuk autolink URL polos, gambar, garis horizontal) oleh parser aman di frontend — HTML mentah tidak pernah diteruskan, dan mention di dalam teks tetap bisa ditekan. Blok kode ber-bahasa diberi **syntax highlighting** (@speed-highlight/core, 34 bahasa) yang dimuat malas per bahasa dan warnanya mengikuti tema terang/gelap aplikasi.
- **Status kirim & progres unggah**: selama pesan dikirim, tombol kirim menampilkan "Mengirim… N dtk" dengan penghitung detik berjalan. Komposer menunggu semua unggahan selesai sebelum mengaktifkan tombol kirim. Lampiran siap tetap di ruang asal selama halaman terbuka. Jika Anda pindah ruang saat unggahan berjalan, komposer mengabaikan hasilnya. Pilih lagi berkas itu saat kembali.
- **Regenerate**: tombol ↻ pada balasan kursi menjalankan ulang jawaban kursi itu (pesan lama diganti; langkah gambar menghasilkan gambar baru).
- **Pesan terjadwal**: tombol ⏰ **Jadwalkan** di composer mengirim pesan sekali pada waktu tertentu, atau berulang harian/mingguan/tiap N menit/tiap N jam/pola cron (zona waktu mengikuti browser). Jadwal dikelola dari dialog yang sama atau dari bagian **Pesan Terjadwal** di Pengaturan. Server menyimpan pesan dan perubahan jadwal sekaligus agar restart tidak menggandakan pesan. Jika pengiriman gagal karena validasi permanen, server mencatat kegagalan lalu menghapus jadwal sekali kirim atau memajukan jadwal berulang. Jika simpan gagal sesaat, jadwal tetap ada dan dicoba lagi pada tick berikutnya, jadi pesan tidak hilang tanpa terkirim. Jika server gagal menyimpan penghapusan jadwal atau dokumen, daftar lama tetap utuh.
- **Draft otomatis**: teks composer yang belum terkirim tersimpan per ruang di browser dan pulih saat kembali ke ruang itu.
- **Notifikasi browser**: bila diaktifkan di Pengaturan (saklar, bawaan mati), banner + bunyi muncul saat kursi selesai membalas, kursi error, atau persetujuan menunggu — hanya bila tab aplikasi sedang tidak dilihat. Nada bunyi beda tiap kejadian (selesai naik, error turun, persetujuan dua ketuk). Pilihan disimpan di localStorage perangkat ini, bukan di settings server, karena izin Notification bersifat per-browser.
- **Bersihkan chat** menghapus riwayat dan antrean aktif setelah konfirmasi. Pengaturan tetap tersimpan.

## Ruang, pencarian, dan ekspor

- **Multi-ruang**: setiap ruang punya riwayat dan susunan kursi sendiri. Ruang bawaan "Utama" menampung data lama. Pengalih ruang ada di header; ruang dikelola dari Pengaturan. Daftar kursi kosong pada ruang berarti semua kursi ikut. Ruang dapat **disematkan** (📌, naik ke urutan teratas) dan menampilkan **badge belum dibaca** berdasarkan jumlah pesan yang sudah dilihat di browser.
- **Pencarian dalam ruang** kembali ke hasil pertama saat kata kunci berubah. Jika hasil berkurang, penunjuk berhenti paling jauh di hasil terakhir.
- **Pencarian lanjutan** mencari teks di semua ruang (`GET /api/search?q=…`) dengan filter pengirim (pemilik/kursi), ruang, rentang tanggal, dan ada gambar; kata kunci boleh kosong bila filter aktif.
- **Pesan tersemat (pin)**: pesan dapat disematkan dan tampil di bar tersemat di atas chat.
- **Ekspor**: chat dapat diekspor sebagai JSON, Markdown, HTML siap cetak, atau **PDF langsung dari server** (ditulis murni Go dengan font bawaan Helvetica, tanpa dependensi baru), sadar ruang aktif. **Ekspor per topik**: parameter pencarian yang sama dengan `/api/search` (`q`, `seat`, `from`, `to`, `hasImage`, `tag`) menyaring ekspor di semua format; tanpa parameter ruang, topik dicari di semua ruang. Tombol ekspor hasil ada di bilah pencarian.
- **Cadangan & pulihkan**: `GET /api/backup` mengunduh seluruh data dengan semua API key dikosongkan; `POST /api/restore` memulihkan cadangan sambil mempertahankan API key lama per ID provider.

## Ringkasan dan kompaksi konteks

- **Ringkasan diskusi**: tombol 📝 **Ringkas** di baris ruang meminta kursi integrator merangkum ruang aktif; hasil tersemat sebagai pesan berlabel "Ringkasan diskusi".
- **Kompaksi konteks otomatis**: ruang yang bertambah 80 pesan sejak ringkasan terakhir diringkas otomatis. Konteks yang dikirim ke kursi menjadi ringkasan + 40 pesan terakhir, sehingga diskusi panjang tetap ringan.

## Lampiran file

Tombol **Lampirkan File** di composer mengunggah satu file (maksimal 10 MB) ke server (`POST /api/upload-file`, multipart field `file`). File disimpan di direktori `uploads/` dengan nama `<uuid>-<nama-asli-disani>` dan izin `0600`. Pesan dapat berisi teks, lampiran, atau keduanya. Gambar (PNG/JPEG/GIF/WebP) tampil inline di bubble chat; file lain tampil sebagai tautan unduh dengan nama dan ukuran file. Pesan lampiran disimpan sebagai `attachment: {url, name, size, mime}` dan ikut diekspor bersama chat. File lampiran TIDAK dihapus saat "Bersihkan chat" (sama seperti gambar di `images/` dan avatar di `avatars/` — yang dihapus hanya pesan dan antreannya).

API: `POST /api/upload-file` (→ `{url, name, size, mime}`), `GET /uploads/<file>` (penyajian file tersimpan; bila PIN aktif butuh cookie sesi + sesi halaman, seperti API — gambar/lampiran di chat memakai `?ps=`), `POST /api/message` menerima `attachment` opsional.

## Tool untuk kursi gateway

Kursi gateway dapat bertindak memakai tool saat menjawab. Batas putaran tool per balasan bisa diatur di Pengaturan (**"Putaran tool maksimum per balasan"**, bawaan 12, rentang 1–25; setting `maxToolRounds`, 0 = bawaan) — berlaku untuk jalur teks maupun tool-calling native. Kursi diinstruksikan meneruskan memakai tool sampai tugas tuntas dalam satu balasan (untuk tugas kode: tulis → jalankan/uji → perbaiki error → jalankan lagi untuk verifikasi), dan bila batas putaran tercapai sebelum tuntas, server menjalankan satu putaran ringkasan akhir tanpa tool (pola MAX_STEPS_PROMPT OpenCode: model merangkum pekerjaan + sisa tugas); bila putaran itu gagal, balasan akhir memuat catatan jujur bahwa tugas mungkin belum selesai. Balasan yang terpotong batas token output (`finish_reason: length`, jalur native) dilanjutkan otomatis dengan prompt sintetik (pola CONTINUE_AFTER_OUTPUT_LIMIT OpenCode, maks 2 kali; tool call yang ikut terpotong tidak dijalankan), balasan kosong tanpa error dicoba sekali lagi, dan model yang berhenti di tengah tugas sambil mengumumkan langkah berikutnya diberi dorongan kelanjutan terbatas (maks 2) agar tugas tuntas dalam balasan yang sama. Untuk provider berprotokol OpenAI, jalur utamanya adalah **tool-calling native** (`tools[]` + `tool_calls`, termasuk akumulasi delta saat streaming — pola OpenCode/oh-my-pi; toggle "Tool-calling native" di Pengaturan, bawaan aktif). Argumen `arguments` berbentuk objek JSON diterima (bukan hanya string), dan `tool_call.id` yang kosong dibuatkan id lokal yang konsisten agar hasil tool tetap diterima provider ketat. Provider yang menolak atau mengabaikan `tools[]` (mis. jembatan CLI yang hanya mengembalikan teks) tetap bekerja lewat protokol teks — model menulis blok `<<TOOL:nama>>argumen<</TOOL>>`, server menjalankan tool-nya, lalu hasil tool dikirim kembali sebagai pesan lanjutan — sehingga tool bekerja di semua provider/protokol; instruksi blok teks juga dipertahankan di jalur native agar jembatan semacam itu tidak kehilangan tool. Parser blok teks menerima blok tanpa penutup di akhir balasan (sesudah prosa, di awal baris — sisa teks sesudah tag menjadi argumennya) selain varian `<</TOOL:nama>>`. Selama tool berjalan, status mengetik menampilkan aktivitasnya ("Plamo menjalankan web_search…"); hasilnya tampil sebagai **kartu tool** di bawah balasan (klik untuk melihat argumen + hasil). Toggle **"Tool untuk kursi gateway"** di Pengaturan mengendalikan semuanya (bawaan aktif), dan tiap kursi dapat menonaktifkan tool tertentu (allowlist per kursi). Total **112 tool bawaan** (36 tool umum + 26 tool coding proyek + 9 tool gaya OpenCode + 41 tool gaya omp; empat yang terakhir ditambahkan sesudah v1.12.0: `skill`, `wait_subagent`, `send_input`, dan `http_test`):

| Tool | Fungsi |
| --- | --- |
| `web_search` | Pencarian web (DuckDuckGo, fallback Bing bila DDG memblokir/kosong), 5 hasil teratas |
| `fetch_url` | Ambil isi teks halaman web (alamat privat/localhost diblokir) |
| `list_files` / `read_file` / `write_file` | Folder kerja bersama `sandbox/` (maks 100 KB per file) |
| `append_file` / `edit_file` | Tambah teks ke akhir file; ganti sebagian isi file (penanda `<<<OLD>>>`/`<<<NEW>>>`) |
| `delete_file` | Hapus file di sandbox atau di proyek (`project` + path relatif, sama seperti `write_file`) — **memerlukan persetujuan pemilik**. Folder kosong juga bisa dihapus; folder tidak kosong ditolak dengan pesan jelas |
| `download_file` | Unduh URL ke sandbox (maks 10 MB, penjaga SSRF) |
| `zip_files` | Kompres file sandbox ke zip (maks 50 MB) |
| `unzip_file` | Ekstrak zip di sandbox (rata, anti zip-slip, maks 100 entri/50 MB) |
| `file_hash` | SHA-256 sebuah file |
| `image_info` | Format, dimensi, dan ukuran gambar (PNG/JPEG/GIF) |
| `resize_image` | Perkecil gambar ke lebar maksimum (bilinear, rasio dipertahankan) |
| `convert_image` | Ubah format gambar PNG ↔ JPEG |
| `pdf_text` | Ekstrak teks PDF (memakai `pdftotext` bila tersedia) |
| `csv_json` | Konversi CSV ↔ JSON (baris pertama CSV = nama kolom) |
| `generate_image` | Buat gambar lewat endpoint `images/generations` provider; gambar terlampir pada balasan |
| `memory_save` | Simpan catatan ke memori per kursi (maks 500 char/catatan, total 4000 char) |
| `current_time` | Tanggal dan waktu sekarang (Asia/Jakarta) |
| `screenshot_url` | Screenshot halaman web (Chromium headless); gambar terlampir pada balasan |
| `summarize_url` | Ambil isi halaman web untuk diringkas kursi |
| `pdf_from_markdown` | Buat PDF A4 dari teks Markdown ke sandbox |
| `translate_text` | Terjemahan antar bahasa via MyMemory (baris pertama: pasangan `id>en`) |
| `ocr_image` | Baca teks dari gambar sandbox (memakai `tesseract` bila tersedia) |
| `image_caption` | Jelaskan isi gambar sandbox memakai model vision kursi (semua protokol) |
| `qr_code` | QR code PNG dari teks/URL; gambar terlampir pada balasan |
| `rss_feed` | Baca feed RSS 2.0 / Atom (item terbaru) |
| `youtube_transcript` | Transkrip/caption video YouTube tanpa kunci API |
| `currency_convert` | Konversi mata uang, kurs ECB via frankfurter.app (mis. `100 USD IDR`) |
| `text_to_speech` | Teks menjadi WAV di sandbox (memakai `espeak-ng` bila tersedia; `lang=id`/`lang=en`) |
| `http_post` | POST JSON ke URL publik — **memerlukan persetujuan pemilik** |
| `password_gen` | Password acak kuat (8–128 karakter, opsi `nosymbol`) |
| `run_code` | Jalankan Python/JavaScript di sandbox terisolasi |
| `run_shell` | Jalankan perintah shell di sandbox yang sama |
| `ask_question` | Kursi bertanya ke pemilik (baris pertama = pertanyaan, baris berikutnya = pilihan jawaban maks 6); pekerjaan menunggu jawaban (timeout 180 dtk), jawaban bebas selalu bisa lewat banner pertanyaan di chat atau `POST /api/questions/{id}` |
| `spawn_subagent` | Mulai sesi anak di ruang baru "Sub: …" (baris pertama opsional `seat:<kode>`, lalu prompt); kursi di ruang sub tidak boleh spawn lagi (kedalaman maks 1); ringkasan anak diposting ke ruang induk saat selesai |
| `check_subagent` | Baca balasan terakhir sesi anak dari id yang diberikan `spawn_subagent` (atau status masih berjalan) |
| `wait_subagent` | Tunggu sesi anak sampai selesai dengan timeout terparameter (5–300 detik, bawaan 60), lalu baca hasilnya |
| `send_input` | Kirim masukan ke sesi anak yang sedang berjalan: diantrekan sampai pekerjaan selesai, atau menyela (`interrupt:true`) pekerjaan lama dan langsung menjalankan masukan baru |
| `execute` | Code Mode: jalankan JavaScript di sandbox dengan jembatan RPC — kode memanggil `await tool("nama", "argumen")` dan host menjalankan tool itu dengan cek izin/allowlist/audit/persetujuan yang sama (maks 20 panggilan, timeout 30 dtk; `execute` bersarang dilarang) |
| `browser_open` | Render halaman web dengan Chromium headless lalu ekstrak teks DOM hasil render (penjaga SSRF, timeout 45 dtk) |
| `browser_screenshot` | Screenshot PNG halaman ter-render; gambar terlampir pada balasan |
| `browser_links` | Daftar tautan dari DOM ter-render (maks 50, tanpa duplikat) |

### Tool gaya omp

36 tool tambahan meniru katalog [omp](https://omp.sh/docs/tools). Tool yang butuh binary eksternal (ast-grep, gopls/dlv/govulncheck, Chromium) **degradasi anggun** dengan pesan instalasi bahasa Indonesia bila binary tidak ada — tidak pernah mengarang hasil.

| Tool | Fungsi |
| --- | --- |
| `ast_grep` | Cari pola sintaks (AST) di proyek via ast-grep (`project:<nama>` lalu pola, opsional `lang:<bahasa>`) |
| `ast_edit` | Codemod struktural ast-grep: tanpa `apply` hanya pratinjau diff; `apply` mengubah file setelah **persetujuan pemilik** (kind `edit`) + snapshot proyek otomatis |
| `lsp_definition` / `lsp_references` | Definisi/rujukan simbol via language server stdio (JSON-RPC); server per bahasa dari `settings.lspServers`, bawaan Go → `gopls` |
| `lsp_diagnostics` | Diagnostik file dari language server (`publishDiagnostics`) |
| `lsp_rename` | Ganti nama simbol via LSP `rename` — menerapkan WorkspaceEdit setelah **persetujuan pemilik** + snapshot |
| `eval` | Kernel persisten Python/JavaScript per (ruang+kursi+bahasa) di sandbox yang sama dengan `run_code`: state bertahan antar-panggilan, timeout 30 dtk/panggilan, maks 8 sesi, sesi idle >10 menit dimatikan, argumen `reset` untuk sesi baru; pola berbahaya = persetujuan |
| `debug_launch` / `debug_breakpoint` / `debug_step` / `debug_inspect` / `debug_stop` | Debugger DAP untuk Go via `dlv dap` (satu sesi per ruang): launch program proyek, breakpoint file:baris, continue/next/stepIn/stepOut, stackTrace+variabel, terminate. **Panel Debug di UI** (Kerja ruang → Buka panel Debug, API `/api/debug/*`): daftar breakpoint (tambah/hapus, aktif/nonaktif, kondisi, status terverifikasi — bisa dipasang sebelum launch), launch/stop dengan persetujuan pemilik, step over/into/out + lanjutkan, variabel lokal, stack, dan watch expression (DAP `evaluate`) |
| `browser_click` / `browser_type` | Klik / isi elemen via Chromium CDP (selector CSS); `browser_type` mengisi lalu menekan Enter |
| `browser_snapshot` | Teks DOM ringkas halaman aktif (judul + teks terlihat) via CDP |
| `browser_tabs` | Daftar / buka (`new <url>`) / tutup (`close <id>`) tab Chromium CDP; satu browser per aplikasi, penjaga SSRF tetap berlaku |
| `github_read` | Baca repo/file/issue/PR/diff GitHub via REST API (`repo`, `file`, `issue`, `pr`, `diff`); tanpa token hanya publik |
| `github_search` | Pencarian kode/issue GitHub via REST API |
| `github_actions` | Status run GitHub Actions sebuah repo |
| `github_push` | `git push` proyek lokal ke remote GitHub — **persetujuan pemilik** (kind `git`); token dari `settings.githubToken` (dikosongkan di backup) |
| `security_scan` | Pindai keamanan proyek: Go → `govulncheck` bila ada, selain itu `go vet` di sandbox; Node → `npm audit --json`; semua → pola secret (nilai tidak pernah ditampilkan). Pemindai yang hilang dilaporkan jujur |
| `hub_message` | Kirim pesan ke kursi lain di ruang yang sama (tampil sebagai pesan sistem `[hub → …]`) |
| `hub_processes` / `hub_stop` | Daftar / hentikan proses latar terpusat (dev server proyek, kernel eval, sesi debug, browser CDP) |
| `checkpoint` / `rewind` | Tandai titik di ruang / potong pesan sesudah checkpoint (rewind via tool = **persetujuan pemilik**; API/UI pemilik adalah konfirmasinya sendiri) |
| `memory_recall` / `memory_retain` / `memory_reflect` / `memory_edit` | Memori durable bersama (`data.memories`, maks 500): cari kata kunci, simpan (tag opsional), kumpulkan memori terkait untuk disintesis kursi, ubah/hapus; toggle `settings.memoryEnabled` |
| `learn` | Simpan pelajaran ke memori durable; opsional `skill:<nama>` menjadikannya skill terkelola di `<dataDir>/skills/<nama>/SKILL.md` |
| `skill` | Muat instruksi utuh satu skill terpasang (badan utuh maks 30.000 karakter, dibungkus `<skill_content>`) bila tugas cocok dengan deskripsinya di katalog `available_skills`, lalu ikuti sampai tuntas |
| `manage_skill` | Daftar/buat/ubah/pensiunkan skill lokal terkelola (skill skills.sh/claude hanya dihitung, tidak diubah) |
| `todo_add` / `todo_update` / `todo_list` | Checklist per ruang (pending/active/done/blocked, maks 100); terlihat di panel ruang + API pemilik |
| `tool_info` | Deskripsi satu tool (dipakai katalog on-demand: `settings.onDemandTools` membuat system prompt hanya memuat deskripsi penuh tool inti + daftar nama) |

**Kebijakan per tool**: `settings.toolPolicies` memetakan nama tool → `allow`/`prompt`/`deny`, ditegakkan di dispatch (`deny` = ditolak dengan pesan jelas, `prompt` = persetujuan pemilik kind `tool`). Diatur lewat panel "Tool omp & memori" di Pengaturan, bersama token GitHub, server LSP per bahasa, toggle memori/on-demand, dan daftar memori durable.

**Workflow**: `POST /api/review` {project} menyuruh kursi meninjau diff proyek (perubahan belum commit atau commit terakhir) sebagai pekerjaan biasa; `POST /api/commit-workflow` {project} mengusulkan grup commit konvensional per scope — kirim ulang dengan `approve:true` untuk menjalankan commit (push terpisah via `github_push`). Mode ruang: **goal** (`room.goal` disuntik ke system prompt kursi), **plan** (`room.planMode`: hanya tool kelas baca yang boleh sampai pemilik menyetujui rencana), **vibe** (`room.vibeMode`: kursi integrator menjadi direktur yang memakai `spawn_subagent` + hub — batas jujur: bukan runtime pekerja persisten baru). Panel "Panel kerja ruang" di UI mengatur goal/plan/vibe, todo, dan checkpoint/rewind. API pendukung: `POST /api/rooms/{id}/checkpoint` + `/rewind`, `POST /api/rooms/{id}/todos` (+ `/{todoId}/status`, `DELETE /{todoId}`), `GET /api/memories` + `DELETE /api/memories/{id}`.

### Tool coding proyek

Tool coding bekerja pada **proyek bernama** di folder `projects/<nama>/` di direktori data. Awali argumen dengan baris `project:<nama>` untuk memilih proyek (tanpa itu dipakai proyek `default`); path selalu relatif terhadap folder proyek dan tidak boleh keluar dari folder itu. Semua tool tunduk pada saklar tool utama serta allowlist per kursi dan per ruang; tool eksekusi (`run_build`, `run_tests`, `run_lint`, `format_code`, `run_server`, `http_test`, `allowlist_shell`) juga tunduk pada toggle tool coding.

| Tool | Fungsi |
| --- | --- |
| `create_project` | Buat proyek baru dari template `go`/`node`/`python`/`web` (menolak bila sudah ada) |
| `list_tree` | Pohon folder proyek (kedalaman maks 6, 500 entri; `node_modules`/`.git`/`vendor`/`dist` diabaikan) |
| `read_file_lines` | Baca rentang baris file (1-based, maks 2000 baris; selektor inline `path:A-B`/`:-N` diterima) |
| `move_file` / `copy_file` / `mkdir` | Pindah/salin file (tidak menimpa), buat folder bersarang |
| `search_code` | Grep regex RE2 lintas proyek dengan 2 baris konteks (bawaan 100 hasil; `skip` untuk halaman berikut) |
| `find_files` | Cari file dengan pola glob termasuk `**` (bawaan 200 hasil; `hidden` untuk file tersembunyi) |
| `apply_patch` | Terapkan patch secara atomik (snapshot otomatis dulu): format amplop `*** Begin Patch` (Add/Delete/Update File, Move to) atau unified diff git |
| `edit_many` | Banyak edit `<<<OLD>>>`/`<<<NEW>>>` per file dalam satu panggilan (atomik per file, snapshot otomatis) |
| `project_snapshot` | Snapshot folder proyek: `create [label]`/`list`/`restore <id>`/`delete <id>` (maks 10, FIFO; restore = persetujuan pemilik) |
| `run_build` | Build proyek di sandbox tanpa jaringan (go build / npm run build / compileall; timeout 120 dtk) |
| `run_tests` | Jalankan tes proyek di sandbox (go test / npm test / pytest; timeout 180 dtk) |
| `run_lint` | Lint proyek (go vet + gofmt -l; py_compile + ruff bila ada; eslint hanya bila terpasang di proyek) |
| `format_code` | Format kode proyek (gofmt; black/prettier bila tersedia) |
| `run_server` | Dev server proyek sebagai proses latar di 127.0.0.1 (port 4100–4199, satu per proyek; `status`/`stop`) |
| `http_test` | Uji HTTP ke server proyek yang berjalan dari `run_server`: proses aplikasi mengirim permintaan langsung ke 127.0.0.1 pada port terdaftar proyek itu (metode + path + body opsional, status dan body dikembalikan). Satu-satunya jalur kursi menguji server lokalnya — sandbox `run_shell`/`run_code` tidak punya jaringan ke loopback host dan `fetch_url` menolak alamat privat |
| `allowlist_shell` | Perintah aman tanpa persetujuan (ls/cat/grep/find tanpa -exec, versi tool, git baca-saja); metakarakter shell ditolak |
| Panel Git (UI) | Dari **Kerja ruang → Buka panel Git**: pilih proyek, lihat file berubah + diff per file, stage terpilih, commit dengan pesan (tetap menunggu persetujuan pemilik, kebijakan `git_commit` deny menolak), dan log commit. Proyek tanpa repo git tidak dibuatkan repo saat panel dibuka — tombol **Inisialisasi Git** (dengan konfirmasi) yang membuatnya. Endpoint: `/api/git/projects`, `/api/git/status`, `/api/git/diff`, `/api/git/log`, `/api/git/stage`, `/api/git/commit`, `/api/git/init` |
| `outline` | Daftar fungsi/kelas per file (Go/Python/JS/TS) dengan nomor baris |
| `find_references` | Semua pemakaian simbol (word-boundary) lintas proyek (maks 100) |
| `dependency_graph` | Peta import proyek (internal ditandai, eksternal diringkas) |
| `todo_scan` | TODO/FIXME/HACK/XXX dengan file:baris (maks 100) |
| `complexity_report` | LOC per file, 10 file terbesar, fungsi terpanjang |
| `generate_tests` | File tes kerangka dari file sumber (Go `_test.go`, Python `test_*.py`, JS `*.test.js`) |
| `export_project` | Zip proyek ke `exports/` dan kembalikan URL unduhan `/exports/<nama>.zip` |
| `import_project` | Impor zip dari `uploads/` menjadi proyek (penjaga zip-slip; menimpa proyek lama = persetujuan) |
| `env_file` | Kelola `.env` proyek: `list`/`get` (nilai ter-mask)/`set`/`delete`; nilai tidak masuk log audit tool |

Tool eksekusi proyek memakai sandbox bubblewrap yang sama dengan `run_code` (user `nobody`, tanpa jaringan, folder proyek ter-bind rw, toolchain Go ter-bind read-only di `/goroot`), dengan batas cgroup lebih longgar (1 GB memori) dan timeout 120–180 detik. `run_server` adalah pengecualian: namespace jaringan tidak diputus agar server bisa dijangkau di 127.0.0.1, tetapi filesystem tetap terisolasi dan `HOST=127.0.0.1` dipaksakan. Panel Git menjalankan `git` langsung di folder proyek dengan identitas `musehood-go <musehood@local>`.

Beberapa tool memakai binary sistem bila tersedia dan gagal dengan pesan jelas bila tidak ada: `ocr_image` → `tesseract-ocr`, `text_to_speech` → `espeak-ng`, `pdf_text` → `pdftotext` (poppler-utils), `screenshot_url` dan tool `browser_*` → Chromium. Di Debian/Ubuntu: `apt install tesseract-ocr espeak-ng poppler-utils`. Binary Chromium dicari dari env `MUSEHOOD_CHROMIUM`/`CHROME_BIN`, PATH, lalu cache Playwright (`~/.cache/ms-playwright/chromium-*/`); pasang dengan `npx playwright install chromium` bila belum ada. Tool `browser_open`/`screenshot`/`links` memakai CLI Chromium sekali jalan; tool CDP (`browser_click`/`type`/`snapshot`/`tabs`) memakai Chromium headless persisten dengan `--remote-debugging-port` + client WebSocket RFC6455 bawaan (tanpa dependensi baru). Batasan jujur: tidak ada Lighthouse, dan snapshot adalah teks DOM ringkas (bukan pohon aksesibilitas penuh). Bila egress hanya lewat proxy berkredensial (env `HTTPS_PROXY`/`HTTP_PROXY` ber-userinfo), Chromium diarahkan ke **proxy penerus lokal** bawaan aplikasi (127.0.0.1, port acak) yang menambahkan `Proxy-Authorization` ke proxy egress — Chromium menolak URL proxy ber-userinfo dan tidak punya cara CLI lain untuk kredensial proxy; jalur CDP juga menjawab `Fetch.authRequired` sebagai cadangan. Screenshot (`browser_screenshot`/`screenshot_url`) dan render DOM (`browser_open`/`browser_links`) mengutamakan jalur CDP, dengan fallback CLI sekali jalan.

### Sandbox kode dan persetujuan pemilik

`run_code` dan `run_shell` berjalan di sandbox bubblewrap sebagai user `nobody`: filesystem di luar folder `sandbox/` tidak terlihat sama sekali, tanpa jaringan, dengan batas CPU/memori/proses (cgroup lewat `systemd-run --scope`), dan output dibatasi 4.000 karakter. `run_code` ber-timeout 10 detik; `run_shell` menerima `timeout` (detik, bawaan 120, dibatasi 1–600) dan `workdir` (subfolder di dalam folder sandbox) gaya shell OpenCode/bash oh-my-pi. Keduanya dikendalikan toggle terpisah **"Tool coding (run_code & run_shell)"** (bawaan aktif).

Bila bubblewrap tidak bisa jalan di server (user namespace dimatikan host, mis. sebagian VPS/container), Musehood Go mendeteksinya otomatis dan beralih ke **mode cadangan**: eksekusi berjalan langsung tanpa bwrap dengan batas waktu/direktori/env yang sama, `run_code`/`eval`/`execute`/`run_server` selalu memerlukan persetujuan pemilik, dan hasil tool diberi catatan bahwa sandbox tidak tersedia (status di `GET /api/tools` → `sandbox`; paksa dengan env `MUSEHOOD_NO_BWRAP=1`). Cara mengaktifkan user namespace di VPS: lihat [deployment.md](deployment.md#sandbox-kode-bubblewrap--mode-cadangan).

Seperti mode approval pada agent terminal (mis. Hermes), tindakan berisiko menunggu persetujuan pemilik lewat banner **Setujui / Tolak** di chat (timeout 180 detik, lalu otomatis ditolak):

- Kode yang terdeteksi pola berbahaya (`os.system`, subprocess, akses jaringan, baca path absolut, `rm -rf`, loop tak berujung, dll.) — deteksi berbasis pola, bukan jaminan.
- Semua perintah `run_shell`.
- Semua `delete_file`.
- Semua `http_post` (URL + isi JSON ditampilkan pada banner).

API: `POST /api/approvals/{id}` dengan `{approved: bool}`; permintaan yang menunggu muncul sebagai `pendingApprovals` di `/api/state` (kind `code`/`shell`/`delete`/`http`/`git`/`mcp`). Pertanyaan kursi yang menunggu jawaban muncul sebagai `pendingQuestions` di `/api/state` dan dijawab lewat `POST /api/questions/{id}` dengan `{answer}`.

### Docker

Image multi-stage tersedia lewat `Dockerfile` + `docker-compose.yml` (build lokal saja, tidak di-push ke registry mana pun):

```sh
docker compose up -d --build
```

Tahap pertama membangun frontend dengan Node, tahap kedua membangun binary Go (`CGO_ENABLED=0`, versi dari build arg `VERSION`), tahap runtime memakai Alpine berisi `git`, `nodejs`, `python3`, `tesseract-ocr`, `espeak-ng`, `poppler-utils`, `bubblewrap`, dan `ca-certificates`. Container berjalan sebagai user non-root, data di volume `/data`, port 3001. Catatan jujur: sandbox bubblewrap untuk tool kode butuh `--privileged` di dalam container (ada komentar opsional di `docker-compose.yml`); tanpa itu tool kode jatuh ke **mode cadangan** (eksekusi tanpa isolasi bwrap, selalu butuh persetujuan pemilik) sedangkan fitur chat tetap berjalan.

### Skill per kursi

Kursi dapat diberi **skill**: instruksi tambahan dalam format `SKILL.md` yang sama dengan skill pi (frontmatter `name`/`description` + badan Markdown). Kompatibel dengan ekosistem **skills.sh**: selain folder lokal `skills/<nama>/SKILL.md` (atau file `skills/<nama>.md`) di direktori data, aplikasi juga memindai direktori standar skills.sh — `~/.agents/skills/` (target universal `npx skills add -g`) dan `~/.claude/skills/` (biasanya symlink ke sana) — jadi skill yang terpasang via `npx skills` langsung bisa dipilih tanpa disalin. Bila nama sama, skill lokal menang. Pilih skill untuk kursi lewat Pengaturan: pada **Skill aktif** cari nama skill lalu tekan untuk menempelkannya sebagai chip (bisa banyak; nama manual juga bisa; label sumber `lokal`/`skills.sh`/`claude` ditampilkan). Saklar utama **Skill kursi** di bagian paling atas Pengaturan mengaktifkan/menonaktifkan semua skill sekaligus (`settings.skillsEnabled`, bawaan aktif). Badan skill yang dipilih untuk kursi disisipkan ke system prompt kursi setiap kali menjawab (maks 6.000 karakter per skill, 12.000 total; daftar dipindai ulang maks tiap 30 detik). Selain itu, mengikuti pola progressive disclosure OpenCode/pi, system prompt memuat katalog `<available_skills>` (nama + deskripsi skill yang paling relevan dengan permintaan saat ini, maks 40 entri): kursi memuat badan utuh skill yang cocok dengan tool `skill` (maks 30.000 karakter, tidak dipotong batas hasil tool 4.000) lalu mengikuti langkah-langkahnya sampai tuntas dalam satu balasan. Daftar skill yang tersedia: `GET /api/skills`. Contoh ada di `skills/contoh/SKILL.md`.

### Tool kustom

Selain tool bawaan, tambahkan tool sendiri lewat definisi JSON di `tools/<nama>.json` (dimuat ulang otomatis, tanpa restart):

```json
{
  "name": "cuaca",
  "description": "Cuaca saat ini sebuah kota (wttr.in)",
  "argHint": "nama kota, contoh: Pontianak",
  "type": "http_get",
  "url": "https://wttr.in/{{kota}}?format=3&m",
  "params": ["kota"]
}
```

Tipe yang tersedia: `http_get` (GET ke URL template; `{{param}}` diganti dari baris argumen berurutan, `{{arg}}` = seluruh argumen; melewati penjaga SSRF; field opsional `userAgent` dan `headers` template), `http_post` (POST JSON dari template body — **persetujuan pemilik**), `shell` (perintah template dijalankan di sandbox yang sama dengan `run_shell` — selalu memerlukan persetujuan pemilik dan toggle tool coding aktif), `javascript` (field `code` dijalankan via sandbox node, argumen JSON via stdin, stdout = hasil), dan `pipeline` (field `steps`, maks 5 tool berantai, tanpa pipeline bersarang). Parameter boleh berupa string (legacy) atau objek `{name, type: string|number|bool, required, hint}` yang divalidasi sebelum jalan. Nama tool harus huruf kecil/angka/underscore dan tidak boleh menabrak tool bawaan. Daftar tool kustom: `GET /api/tools`. Contoh siap pakai ada di `tools/cuaca.json`.

### Server MCP (Model Context Protocol)

Kursi dapat memakai tool dari server MCP eksternal, dua transport (mengikuti opencode): **lokal stdio** (perintah/argumen/env/`cwd`) dan **remote streamable HTTP** (`url` + `headers`). Kelola server lewat Pengaturan → **Server MCP** (maks 5 server) atau API `GET/POST /api/mcp-servers` + `POST /api/mcp-servers/{name}/delete`. Nilai env dan header tidak pernah ditampilkan kembali (hanya nama kuncinya) dan dikosongkan di file backup, sama seperti API key provider. Server dapat **dinonaktifkan** (`disabled`) tanpa dihapus dan diberi **timeout** sendiri (`timeoutSec`, 0 = bawaan 15 dtk daftar / 60 dtk panggilan, maks 600).

Setiap panggilan membuka sesi server sekali (initialize → permintaan → sesi ditutup; proses stdio dimatikan, sesi HTTP memakai `Mcp-Session-Id`) agar sederhana dan aman. Daftar tool di-cache 60 detik dan di-refresh di latar belakang (jalur panggilan selalu mengambil daftar segar bila cache kosong), mengikuti pagination `nextCursor`. Tool terekspos ke kursi sebagai `mcp_<server>_<tool>` (maks 50 tool per server, nama disanitasi), muncul di `GET /api/tools` dengan sumber `mcp` **beserta `inputSchema` asli server**, tercatat di log audit, dan **setiap panggilan memerlukan persetujuan pemilik** (kind `mcp`). Definisi native `tools[]` memakai `inputSchema` asli itu (bukan skema generik), dan baris instruksi teks menyebut nama properti argumennya. Argumen tool = JSON objek argumen tool; teks bebas dibungkus sebagai `{"arg": …}`.

Bila server mengiklankan kapabilitasnya di `initialize`, **resources** dan **prompts** ikut terekspos sebagai pseudo-tool: `mcp_<server>_list_resources`, `mcp_<server>_read_resource` (`{"uri":…}`), `mcp_<server>_list_prompts`, `mcp_<server>_get_prompt` (`{"name":…,"arguments":{}}`) — semuanya juga dengan persetujuan pemilik.

Batasan jujur: tanpa sampling/roots MCP dan tanpa OAuth untuk server remote (header statis saja); server MCP lokal tidak terisolasi sandbox — perintah server berjalan sebagai user yang menjalankan aplikasi, jadi hanya pasang server yang kamu percaya.

## Pendalaman fitur

Selain fitur inti di atas, aplikasi punya lapisan pendalaman (semua dapat diatur dari Pengaturan):

- **Keamanan**: PIN aplikasi (hash + sesi cookie HMAC 7 hari; endpoint pekerja Muse memakai token pekerja terpisah; `/api/pin` menerbitkan cookie sesi seperti login sehingga sesi tidak langsung terkunci sesudah PIN dipasang), audit login (maks 200, FIFO) + rate limit PIN (5 gagal/IP/5 menit → 429 selama 5 menit), log audit tool (maks 5.000, FIFO — mencatat waktu, kursi, ruang, tool, ringkasan argumen yang disensor pola rahasianya, status, durasi; bisa difilter per kursi/tool lewat `GET /api/tool-log?seat=&tool=` dan bagian **Log Audit Tool** di Pengaturan). **Kunci saat refresh**: selain cookie, login menerbitkan id sesi halaman (`pageSession`) yang hanya hidup di memori JS halaman dan dikirim sebagai header `X-Page-Session` (SSE memakai query `?ps=`); refresh/muat ulang penuh menghilangkan id itu sehingga API kembali 401 dan layar PIN tampil lagi, sedangkan navigasi di dalam aplikasi tetap terbuka. Tombol **Kunci** di header (hanya tampil bila PIN diatur) memanggil `/api/logout` (alias `/api/lock`) yang menggugurkan sesi halaman pemanggil. Berkas konten pengguna (`/uploads/`, `/exports/`, `/avatars/`, `/images/` di direktori data) ikut terkunci PIN yang sama — cookie sesi + sesi halaman (`?ps=` untuk `<img>`); avatar bawaan dari aset frontend dan SPA tetap publik. Tanpa PIN, akses tetap langsung seperti sebelumnya.
- **Kursi**: persona preset (6 bawaan: reviewer ketat, penulis santai, analis data, programmer, penerjemah, tutor sabar), kloning kursi, memori otomatis dari ringkasan ruang, budget harian per kursi (kursi dilewati + catatan sekali per job bila habis), model per jenis tugas (chat/tools/summary), urutan bicara per ruang.
- **Gateway**: circuit breaker per provider (5 gagal berurutan → buka 60 detik → half-open), reconnect otomatis saat 429/5xx/timeout/koneksi putus (maks 4× percobaan ulang, jeda naik 2/5/15/30 detik, `Retry-After` dihormati maks 60 detik; jalur streaming mencoba ulang hanya sebelum baris pertama terkirim), cache respons (TTL 10 menit, non-streaming tanpa tool), health check provider berkala (5 menit) + uji latency berperingkat, load balancing antar provider bermodel sama, tool-calling native OpenAI (fallback protokol teks).
- **Percakapan**: edit pesan + regenerasi dari pesan pemilik, branching dalam ruang (cabang aktif dipilih via chip), mode paralel (kursi menjawab bersamaan, integrator terakhir), tag pesan (maks 5) + filter pencarian, jadwal berulang mini-cron (5 field), balasan berantai antar kursi, fork pesan ke ruang baru, ekspor satu diskusi, statistik reaksi emoji.
- **Ruang**: ikon + warna aksen per ruang, arsip ruang (tersembunyi dari baris ruang + pencarian), izin tool per ruang.
- **Tool kustom lanjutan**: tipe `http_post` (berpersetujuan), parameter ber-tipe (string/number/bool + wajib), header auth template `{{param}}` (tidak masuk log audit), tipe `javascript` (sandbox node, argumen JSON via stdin), tipe `pipeline` (maks 5 langkah berantai).
- **Skill**: pasang skill dari URL SKILL.md, repo git, atau arsip .zip/.tar/.tar.gz (`POST /api/skills/install`, dari bagian **Kursi AI** di Pengaturan; arsip menolak path traversal dan tautan), statistik pemakaian skill.
- **Integrasi**: webhook keluar `message.completed`, API eksternal ber-token (`POST /api/external/message`, bebas gerbang PIN), jembatan Telegram (long-poll; butuh token bot + chat ID dari pemilik) yang juga mengirim notifikasi saat kursi selesai menjawab, kursi error, dan permintaan persetujuan menunggu (detail persetujuan disensor pola rahasianya), auto-update dari rilis GitHub (`/api/update/check` + `/api/update/apply` dengan `.bak`).
- **Pencarian**: indeks full-text in-memory (AND multi-kata + fallback substring).
- **Penyimpanan**: backend SQLite opsional (kv-blob `data.db`, migrasi otomatis dari `data.json` yang dipertahankan sebagai cadangan) via env `MUSEHOOD_STORAGE=sqlite|json`; tanpa env, SQLite hanya dipakai bila `data.db` sudah ada — produksi bawaan tetap JSON.
- **UI**: shortcut keyboard (Ctrl/Cmd+K cari, Ctrl/Cmd+Enter kirim, Alt+1–9 ruang, `?` bantuan), mode kompak.

### Pendalaman fitur gelombang 3 (v1.9.0)

- **Preset peran kursi**: 6 preset peran siap pakai (`seat.RolePreset`, `GET /api/roles`) yang mengisi peran + prompt kursi sekali klik.
- **Koreksi otomatis balasan**: bila diaktifkan (`settings.AutoReview` + `settings.ReviewerSeat`), balasan kursi ditinjau kursi peninjau sebelum tampil; teks asli tersimpan (`message.OriginalText`).
- **Lampiran dokumen (RAG)**: unggah dokumen per ruang (multipart, maks 5 MB; PDF diekstrak via `pdftotext` bila tersedia), dipecah menjadi chunk 1200/200 karakter, dan 3 chunk paling relevan disisipkan ke prompt kursi. Tiap potongan berlabel `[nama-dokumen#nomor]` agar kursi bisa menyitasi sumbernya; balasan menyimpan sumber yang terverifikasi (sitasi tertulis yang cocok dengan potongan yang disisipkan, atau kutipan kata per kata) sebagai chip yang bisa diklik untuk melihat potongannya. API: `POST/GET/DELETE /api/rooms/{id}/documents`, `GET /api/rooms/{id}/documents/{docId}` (detail potongan), `GET /api/rooms/{id}/documents/search?q=` (potongan berskor).
- **Ringkasan harian terjadwal**: ringkasan ruang dikirim tiap hari pada jam yang diatur (`DailySummaryEnabled/Time/Channel`, zona WIB) ke inbox aplikasi, webhook, atau Telegram.
- **Antrean lokal**. Jika koneksi putus atau server menjawab 429 atau 5xx, browser menyimpan pesan lalu mencoba lagi hingga tiga kali dengan ID yang sama. Server mengenali ID selama pekerjaan asal masih tersimpan. Jika server menolak pesan dengan 4xx lain atau percobaan habis, aplikasi menampilkan kesalahan dan menghentikan percobaan. Pesan antrean yang gagal tetap ada di `localStorage`. Jika browser gagal menyimpan pesan, komposer mempertahankan teks dan lampiran. Respons terlambat tidak menghapus draf baru.
- **Ekspor Markdown**: `GET /api/export?format=markdown` menghasilkan Markdown ber-frontmatter YAML yang siap dibuka di Notion/Obsidian.
- **Rating balasan**: pemilik memberi 👍/👎 pada balasan kursi (`POST /api/message/{id}/rate`); statistik per kursi/model tampil di Pengaturan.

Responsivitas tombol juga diperbaiki di v1.9.0: ganti tema kini optimistis (tampilan berubah seketika, penyimpanan menyusul — terukur 5–23 ms, sebelumnya 1,2–1,9 detik), dialog yang dimuat malas (Pengaturan + 7 dialog) menampilkan spinner "Memuat…" bila butuh >150 ms dan chunk-nya di-prefetch saat aplikasi idle, aksi rating/pin/reaksi/hapus bersifat optimistis, dan ganti ruang menampilkan indikator "Memuat ruang…" bila lambat. Code splitting membuat muatan awal turun menjadi **229 KB** (JS+CSS yang benar-benar diunduh); panel Pengaturan (82 KB) baru diunduh saat pertama dibuka.

### Tool gaya OpenCode + omp (v1.10.0)

Rilis v1.10.0 (28 Nov 2026) menambahkan 10 tool gaya OpenCode (`ask_question`, `spawn_subagent`/`check_subagent`, Code Mode `execute`, worktree git, browser headless, server MCP stdio) dan 36 tool gaya omp (AST, LSP, kernel `eval` persisten, debugger DAP, browser CDP, GitHub, `security_scan`, hub, checkpoint/rewind, memori durable + `learn`, todo, workflow `/review`/commit/goal/plan/vibe/autoresearch, katalog on-demand + kebijakan per tool) — total **111 tool bawaan**, dijelaskan di bagian Tool di atas. Batas jujur: snapshot browser adalah teks DOM ringkas (bukan pohon aksesibilitas penuh) dan tidak ada Lighthouse; LSP/debug nyata untuk Go (`gopls`/`dlv`), bahasa lain butuh language server/debug adapter terpasang + diatur di `settings.lspServers`; vibe mode adalah flag + instruksi direktur untuk kursi integrator, bukan runtime pekerja persisten baru; server MCP hanya transport stdio dan berjalan tanpa sandbox sebagai user aplikasi. Binary eksternal yang dipakai beberapa tool (`ast-grep`, `gopls`, `dlv`, `govulncheck`, `tesseract`, `espeak-ng`, `pdftotext`, Chromium) **tidak ikut dalam binary rilis** — pasang di mesin yang menjalankan aplikasi; tanpa binary itu tool terkait memberi pesan instalasi bahasa Indonesia dan tidak mengarang hasil.

### Audit skill, tes berat ronde 2, dan percepatan akses (v1.11.0)

Rilis v1.11.0 (28 Nov 2026) tidak menambah tool — isinya audit menyeluruh + pengetesan berat + percepatan:

- **Audit 18 skill Go** diterapkan satu per satu ke backend (benchmark, CLI, code-style/gofmt, concurrency, context, database, design-patterns, documentation, error-handling, gopls, lint/staticcheck, modernize `sort`→`slices`, naming, performance, safety, refactoring, security, testing). Temuan nyata diperbaiki: timeout 5 dtk pada DNS `validateWebhookURL`, `projectDiff`/`proposeCommitGroups` kini ber-`CommandContext` + timeout, SQLite `busy_timeout` + WAL, `writeJSONFile` fsync sebelum rename, transport gateway dengan `MaxIdleConnsPerHost`, dan **SSRF via redirect** pada semua client HTTP tool (kini `checkRedirectPublic` memvalidasi setiap hop + batas 5 hop). `govulncheck` bersih.
- **Audit 2 skill Svelte** (`svelte-code-writer`, `svelte-core-bestpractices`) ke frontend: key pada `each`, pola clsx, guard `$state` read-own-write di `$effect` diganti `let` polos, `serverResults` → `$state.raw`, kebocoran listener polling diperbaiki, label aksesibel pada select kebijakan.
- **Tes berat ronde 2**: 30 tes Go + 3 benchmark baru (konkurensi tool omp, keamanan plan-mode menyapu 111 tool, skala 200 ruang, ketahanan kernel/LSP/CDP) + 3 skrip frontend berat (stress/a11y/visual panel baru). **8 bug ditemukan + diperbaiki + dites ulang 8/8 lulus** (data race kernel eval, kernel mati tidak dievakuasi, hang shutdown LSP, rewind checkpoint timestamp sama, SSRF redirect GitHub, balapan CDP/debug, lost update kebijakan UI, axe select todo). Total kini **389 fungsi tes Go + 15 benchmark**.
- **Perbaikan layout Pengaturan**: aturan CSS field bersama kini mencakup `textarea` (sebelumnya textarea di panel Rantai prompt, Template diskusi, dan MCP tampil sebaris menimpa label di layar sempit).
- **Percepatan akses pertama**: gzip aset statis + ETag (revalidasi 304, 0 byte) membuat initial load turun 161 KB → **54,7 KB (-66%)**; skeleton loading tampil di ±250 ms pada jaringan lambat (sebelumnya halaman putih sampai konten asli ±2,9 dtk); gzip respons API JSON (`/api/state` -72%, `/api/backup` -77%).

### Pendalaman tool, memori semantik, hub persisten, SSE, dan tes berat ronde 3 (v1.12.0)

Rilis v1.12.0 (29 Nov 2026) menambahkan 4 tool baru (total **115 tool bawaan**) dan enam pendalaman:

- **Tool**: `browser_capture` (tangkapan layar PNG ditempel ke balasan kursi), LSP multi-server per bahasa (dipisah `;` di `settings.lspServers`), eval streaming (keluaran parsial), breakpoint bersyarat DAP (baris ketiga `if <expr>`), `github_read` kini mendukung `issues`/`prs`.
- **Memori semantik lokal**: recall TF-IDF (vektor hash 1024 dimensi, stemming ID+EN + trigram karakter, kosinus — bukan embedding neural), cakupan pribadi per kursi (awalan `pribadi:`), ringkasan otomatis entri lama (ambang 300, simpan 200 segar).
- **Workflow/rantai**: fan-out/fan-in paralel, kondisi per langkah (`contains:`/`notcontains:`/`equals:`/`notempty`/`empty`), retry 0–3 dengan backoff linear, jadwal cron 5-field dalam aplikasi (ticker Asia/Jakarta).
- **Hub**: antrean pesan persisten (maks 200, bertahan lintas restart) + `hub_inbox`, delegasi asinkron `hub_delegate` + status `hub_delegation`.
- **Kompresi**: brotli untuk JSON API + aset statis (negosiasi q, fallback gzip, ETag per encoding + 304) dan HTTP/2 cleartext (h2c) via `http.Server.Protocols` stdlib — dependensi x/net dibuang, `govulncheck` 0 kerentanan. Terukur: `/api/state` polos 40.743 B → brotli 10.482 B (−74%).
- **SSE `/api/events`**: event state generik dari hook persist (throttle ±5/dtk + flush), heartbeat 20 dtk, batas 64 pelanggan; frontend EventSource memicu refetch (debounce 150 ms), polling melambat 700 ms → 5 dtk saat SSE sehat dan menyambung ulang otomatis sesudah login PIN.

Audit ulang 18 skill Go + 2 skill Svelte terhadap kode baru (temuan diperbaiki: 5 kerentanan x/net → 0, pesan langkah rantai yang dibatalkan tidak lagi tersangkut "typing", recall semantik 14,9 → 10,2 ms/op, SSE kini menyambung ulang sesudah login PIN). Pendalaman tes 8 kategori backend + 6 kategori frontend dan tes berat ronde 3: total kini **464 fungsi tes Go (`internal/musehood`) + 5 `main` + 20 benchmark**, frontend unit **80**, component **45**, ±350 cek browser PASS.

### Akses via domain/IP + port (v1.12.1)

Rilis v1.12.1 (29 Nov 2026) menambahkan akses langsung lewat domain+port atau IP+port, tanpa bergantung hostname tunnel:

- `TRUSTED_HOSTS` kini mendukung pola wildcard selain entri persis: `*.contoh.com` (subdomain mana pun; domain telanjang tidak ikut) dan `*` (host apa pun). Hostname + IP literal (v4/v6) tetap jalan seperti sebelumnya.
- Port pada entri maupun permintaan diabaikan — satu entri domain/IP berlaku di port berapa pun, jadi `http://contoh.com:3001` dan `http://203.0.113.7:3001` langsung berfungsi.
- Pesan 403 kini menyebut `TRUSTED_HOSTS`; bantuan flag `-trusted-hosts` diperbarui.
- Frontend memakai URL relatif (`/api/...`, `EventSource('/api/events')`) — API/SSE mengikuti host+port yang dipakai browser.

Cara pakai: jalankan server dengan `-host 0.0.0.0` dan tambahkan host ke `TRUSTED_HOSTS` (mis. `TRUSTED_HOSTS=contoh.com,203.0.113.7`), buka firewall untuk port-nya, lalu akses `http://contoh.com:3001` atau `http://203.0.113.7:3001`. Default tetap aman (loopback saja); `*` menerima Host apa pun tetapi cek Origin tetap ketat (Origin harus sama dengan Host) dan PIN login tetap melindungi. Untuk pemakaian publik disarankan reverse proxy HTTPS di depan.

### Loop agen & ketahanan tool (v1.12.2)

Rilis v1.12.2 (29 Nov 2026) menuntaskan skenario agen dalam satu balasan dan memperkeras jalur tool:

- **Loop agen**: batas putaran tool per balasan kini setting `maxToolRounds` (bawaan 12, rentang 1–25, bisa diubah di Pengaturan), berlaku di jalur teks maupun tool-calling native. Kursi diinstruksikan meneruskan memakai tool sampai tugas tuntas — untuk tugas kode: tulis → jalankan/uji → perbaiki → jalankan lagi untuk verifikasi — dan bila batas tercapai sebelum tuntas, balasan akhir memuat catatan jujur. Setting kursi beralias (`alias/model`) kini dipertahankan saat routing provider (sebelumnya batas selalu jatuh ke bawaan).
- **Parser blok tool lebih toleran**: varian `<</TOOL:nama>>` dan blok tanpa penutup diterima, sehingga model yang tidak konsisten formatnya tidak lagi menghentikan tugas di tengah.
- **`web_search` fallback Bing**: bila DuckDuckGo memblokir atau tidak memberi hasil, pencarian jatuh ke Bing.
- **TRUSTED_HOSTS titik akhir**: FQDN dengan titik di akhir (`contoh.com.`) kini setara dengan `contoh.com` untuk entri maupun header Host.
- **install.sh**: template `trusted-hosts.env` dibuat otomatis di direktori data bila belum ada (tidak menimpa yang sudah ada).

### Mode cadangan sandbox (v1.12.3)

Rilis v1.12.3 (29 Nov 2026) membuat eksekusi kode tetap jalan di server tanpa user namespace (mis. VPS/container LXC yang mengunci kernel host):

- **Deteksi otomatis**: ketersediaan bubblewrap diuji sekali (`bwrap --unshare-user --ro-bind / / true`, timeout 5 dtk) dan hasilnya di-cache; status tampil di `GET /api/tools` → field `sandbox` (`available`, `mode: bubblewrap|fallback`, `reason`). Env `MUSEHOOD_NO_BWRAP=1` memaksa mode cadangan.
- **Mode cadangan**: `run_code`, `run_shell`, `eval`, `execute`, dan tool proyek (`run_build`, `run_tests`, `run_lint`, `format_code`, `allowlist_shell`, `run_server`, workflow) berjalan langsung tanpa bwrap — direktori kerja, env minimal (tanpa env sensitif server), dan timeout sama; batas cgroup `systemd-run --scope` tetap dipakai bila tersedia. Hasil tool menyertakan catatan bahwa sandbox tidak tersedia.
- **Persetujuan diperketat**: dalam mode cadangan, `run_code`/`eval`/`execute`/`run_server` selalu memerlukan persetujuan pemilik untuk semua eksekusi (kode berjalan sebagai user server tanpa isolasi). Tool proyek ber-argv tetap dan `allowlist_shell` tidak berubah; persetujuan yang sudah ada tidak dilemahkan.
- Cara mengaktifkan sandbox penuh di VPS Ubuntu (sysctl user namespace; pada LXC/OpenVZ kernel dikunci host): lihat [deployment.md](deployment.md#sandbox-kode-bubblewrap--mode-cadangan).

### Pola tool koding OpenCode/oh-my-pi

Tool koding kini mengikuti pola argumen yang sama dengan OpenCode (`anomalyco/opencode`) dan oh-my-pi (`can1357/oh-my-pi`) agar model apa pun bisa memakainya tanpa menebak format:

- **Skema JSON terstruktur** di jalur tool-calling native: tool koding mengirim `tools[]` dengan field standar (`path`, `content`, `oldString`/`newString`/`replaceAll`, `offset`/`limit`, `pattern`/`include`/`literal`/`caseSensitive`, `command`, `language`/`code`, `project`, …), bukan lagi satu field generik `arg`. Di jalur teks, argumen di dalam blok `<<TOOL:nama>>` juga boleh JSON objek dengan field yang sama; server menerjemahkannya ke format internal. Bentuk posisional lama tetap diterima.
- **Alias nama tool**: `read`/`view` → `read_file`, `write` → `write_file`, `edit` → `edit_file`, `bash`/`shell` → `run_shell`, `grep` → `search_code`, `glob` → `find_files`, `ls` → `list_tree`, `patch` → `apply_patch`, `multi_edit` → `edit_many`.
- **File tool sadar-proyek**: `read_file`/`write_file`/`append_file`/`edit_file` menerima `project` + path relatif (boleh subfolder); `read_file` mode proyek mengembalikan baris bernomor dengan `offset`/`limit` (maks 2000 baris + petunjuk kelanjutan) dan membaca direktori sebagai daftar entri. Rentang baris boleh inline di path gaya oh-my-pi (`main.py:10-20`, `:7`, `:7-`, `:-5`, `:7+10`, akhiran `:raw`). Tanpa proyek, perilaku folder kerja lama tidak berubah.
- **Edit unik + fuzzy**: `oldString` harus cocok tepat satu kali (kecuali `replaceAll:true`); bila cocok persis gagal, dicoba pencocokan per baris yang dinormalkan (spasi akhir baris, kutip melengkung, dash Unicode). Akhir baris file (CRLF/LF) dipertahankan. Error menyebut jumlah kemunculan dan cara memperbaikinya; bila `oldString` tidak ditemukan, error menyertakan petunjuk "sudah diterapkan" atau baris-baris terdekat di file.
- **Error yang mengarahkan**: argumen JSON yang tidak lengkap ditolak dengan pesan berisi field yang hilang + contoh panggilan yang benar, sehingga model memperbaiki sendiri dalam putaran berikutnya.
- **Pencarian terarah**: `search_code` menerima `path`, `include` (glob), `literal`, `caseSensitive` (alias `case`), `limit`, `skip` (pagination), pratinjau baris maks 2000 karakter + catatan bila hasil dipotong; `find_files` menerima `path`/`limit`/`hidden` (bawaan false) dan glob boleh ditulis di `path`; `list_tree` menerima subpath/`limit`.
- **Patch amplop**: `apply_patch` menerima format `*** Begin Patch` OpenCode/oh-my-pi (`*** Add File`, `*** Delete File`, `*** Update File` + `*** Move to`, hunk `@@`) selain unified diff git; pencocokan konteks bertingkat (persis → spasi akhir dipangkas → kedua ujung dipangkas → normalisasi Unicode) dan atomik.
- **Shell**: `run_shell` menerima `timeout` detik (bawaan 120, dibatasi 1–600; 0 = bawaan, tidak pernah tanpa batas) dan `workdir` subfolder sandbox.
- **Deskripsi skema**: deskripsi field tool koding pada `tools[]` native mengikuti teks OpenCode (mis. "Exact text to find and replace", "The maximum number of lines or directory entries to read (defaults to and capped at 2000)").
- Keamanan tidak berubah: persetujuan pemilik, sandbox/mode cadangan, dan allowlist tetap berlaku persis seperti sebelumnya.

### Titik kesehatan kursi (hijau/merah/abu)

Titik pada avatar kursi kini indikator nyata dari kesehatan provider+model kursi itu, bukan hiasan:

- **Hijau** — cek terakhir OK. **Merah** — cek terakhir error atau circuit breaker provider terbuka. **Abu** — belum pernah dicek.
- Provider kursi ditentukan dari awalan alias pada model (`alias/model`), selain itu provider aktif. Provider yang dinonaktifkan (`disabled`) dilewati resolusi alias dan cek kesehatan, dan tidak bisa dijadikan provider aktif. Kursi Muse dinilai dari kesegaran poll pekerja antrean (`GET /api/queue/muse`): poll dalam 2 menit terakhir = sehat, lebih tua = bermasalah, belum pernah = abu.
- Cek otomatis: semua provider diperiksa segera sesudah server start lalu tiap 5 menit (satu cek per provider, bukan per kursi); kegagalan gateway yang terhitung (429/5xx) memicu cek ulang provider itu, dibatasi sekali per 30 detik. Tombol **Cek Kesehatan** manual di Pengaturan → Provider memperbarui titik juga.
- Status dikirim di payload state sebagai `seat.health` (`ok`, `latencyMs`, `checkedAt`, `error`, `circuit`) dan hanya hidup di memori (tidak disimpan ke data.json). Hitungan **Hadir x/y** di header = pemilik + kursi hijau. Judul titik jujur: "Sehat — dicek HH:MM", "Bermasalah: <error>", atau "Belum dicek".

### Skill, MCP, dan ketahanan (v1.12.6)

Rilis v1.12.6 (30 Nov 2026) menyamakan sistem skill dan MCP dengan OpenCode/pi serta memperkeras ketahanan server:

- **Katalog skill + tool `skill`** (total **118 tool bawaan**): system prompt kursi memuat katalog `<available_skills>` (maks 40 entri paling relevan); tool `skill` memuat badan utuh satu skill (maks 30.000 karakter, dibungkus `<skill_content>`, dikecualikan dari batas hasil tool 4.000 karakter) agar kursi mengikuti skill multi-langkah sampai tuntas dalam satu balasan. Nama yang salah dibalas error + saran nama terdekat.
- **MCP disamakan**: skema asli server (`inputSchema`) dipakai di `GET /api/tools`, definisi native `tools[]`, dan instruksi teks; transport **remote streamable HTTP** ditambahkan (POST JSON-RPC, respons JSON/SSE, `Mcp-Session-Id`, header statis yang tidak pernah ditampilkan); konfigurasi per server `disabled`/`timeoutSec`/`cwd`; pagination `nextCursor` diikuti; resources/prompts diekspos sebagai pseudo-tool `mcp_<srv>_list_resources`/`_read_resource`/`_list_prompts`/`_get_prompt`. Tanpa sampling/roots/OAuth MCP (keputusan sadar).
- **@file, !cmd, slash command, hooks tool**: token `@<berkas>` yang cocok dengan berkas sandbox diperluas isinya ke pesan (mention kursi tidak disentuh); pesan diawali `!` menjalankan allowlist shell dan keluarannya dilampirkan; `settings.toolHooks` mengirim webhook `tool.pre`/`tool.post` di sekitar setiap panggilan tool.
- **Flag `disabled` provider**: provider bisa dinonaktifkan tanpa dihapus — dilewati cek kesehatan otomatis dan resolusi `alias/model`, tidak bisa dijadikan provider aktif, dan provider aktif tidak bisa dinonaktifkan; API key tetap tersimpan. Di produksi VM dipakai untuk menonaktifkan provider xingchiapi (alias `as`); provider htfxid (alias `ht`) dijadikan provider aktif.
- **Pemulihan pekerjaan yatim**: pesan/job yang menggantung `typing`/`processing` sesudah service restart kini ditandai `error` ("Balasan terhenti karena server dimulai ulang.") alih-alih menggantung selamanya.
- **Jembatan free-pi** (eksternal, bukan bagian binary): proxy lokal OpenAI-compatible di VM pengembangan membungkus free-pi-cli menjadi provider kustom `fp` (model `particle`/Particle-1) — contoh bahwa CLI agen apa pun bisa dijadikan provider lewat proxy lokal; latensi ±10–60 dtk, satu model, tanpa streaming.

### Harness Book 2 — 4 opsi lanjutan (30 Nov 2026)

- **Rollout persisten per balasan**: tiap balasan kursi menyimpan catatan terstruktur (putaran, tool, file diubah, pemulihan, verifikasi, alasan berhenti) di `message.rollout`; detail tool tetap di `toolCalls`. Diperiksa lewat `GET /api/rollout?messageId=` (termasuk teks replay urutan kejadian) dan `GET /api/rollouts`; UI menampilkan ringkasan rollout di kartu pesan. Replay = membaca ulang catatan, bukan menjalankan ulang tool.
- **Aturan awalan perintah shell** (`settings.shellRules`, Pengaturan → Tool agen): aturan `awalan=allow|prompt|deny` ala execpolicy. Deny menang; awalan terpanjang menang di antara allow/prompt; tanpa aturan cocok shell selalu minta persetujuan seperti sebelumnya. Allow hanya melewati persetujuan untuk perintah sederhana tanpa metakarakter rantai dan tanpa pola berbahaya.
- **Tool `send_input`** (ke-118): masukan ke sesi subagent yang sedang berjalan — diantrekan sampai pekerjaan selesai, atau menyela (`interrupt:true`) pekerjaan lama dengan status jujur.
- **Verifikasi lintas-kursi** (`settings.crossVerifyEnabled` bawaan aktif, `settings.verifierSeat`): tugas kode diverifikasi kursi pemeriksa terpisah (putusan `PUTUSAN: OK/GAGAL`, dicatat di rollout + catatan pada balasan). Bila tidak ada pemeriksa yang bisa dipakai, verifikasi kursi penulis berlaku dengan catatan jujur.

### v1.12.7 (30 Nov 2026)

Rilis v1.12.7 merangkum pekerjaan sesudah v1.12.6 (detail di bagian-bagian di atas dan `docs/harness-book1.md`/`docs/harness-book2.md`):

- **UI mobile ringkas**: tombol aksi satu baris bisa digeser (target sentuh ≥44px), textarea pendek yang tumbuh terbatas, daftar pesan mendapat ruang terbesar; fokus input tidak melompat saat keyboard virtual terbuka dan tidak tertutup sesudah kirim; 25 aturan `:hover` dibungkus `@media(hover:hover)` agar tidak lengket di HP. Palet teal + font Plus Jakarta Sans (self-host, kontras ≥4,5:1 terang+gelap).
- **`run_tests` dengan fallback berjenjang**: deteksi berkas tes Node (`*.test.mjs|js|cjs`, folder `test/`/`tests/`/`__tests__/`) → `node --test`; skrip `test` tanpa npm → deteksi berkas; Node <18 → runner di `node_modules/.bin` atau jalankan berkas langsung; pytest tidak ada → `python3`. Error menyebut pola yang dicoba + versi Node terdeteksi.
- **Harness Book 1 + 5 opsi lanjutan**: budget konteks 100.000 karakter, budget token per lapisan prompt, reactive compact saat prompt-too-long (ringkas, potong sebagai fallback), circuit breaker kompaksi, fase verifikasi terpisah yang wajib untuk tugas kode, state `turnState` lintas-putaran, propagasi abort induk→subagent.
- **Harness Book 2 + 4 opsi lanjutan**: penanda fragmen konteks `<context-fragment source precedence>`, peristiwa webhook `message.submit`/`message.error`, fingerprint skill SHA-256, tool `wait_subagent` dan `send_input` (total **118 tool bawaan**), rollout persisten per balasan (`GET /api/rollout`, `GET /api/rollouts`), aturan awalan perintah shell (`settings.shellRules`), verifikasi lintas-kursi oleh kursi pemeriksa terpisah.
- **Render Markdown lengkap**: semua sintaks dasar ter-render di bubble chat — tabel GFM, daftar bersarang + checkbox, gambar, autolink, `__bold__`, backtick ganda, heading setext, blok kode indentasi, fence `~~~`; HTML mentah tetap teks dan skema berbahaya tetap ditolak.
- **Aturan ossrules**: `AGENTS.md` kini memuat tabel validasi per jenis perubahan, aturan budget konteks, daftar file generated + perintah rebuild, 7 larangan "never" dengan alternatif, dan ratchet (`scripts/ratchet.sh` + workflow CI: coverage ≥81,8% dan file >1.900 baris tidak boleh naik).
- **Cookie sesi `Secure`** saat HTTPS, dan banner pertanyaan tidak lagi menimpa composer di layar sempit.

### v1.12.8 (1 Des 2026)

Rilis v1.12.8 merangkum pekerjaan sesudah v1.12.7: tindak lanjut review 1 Des 2026 (bagian di bawah), lima fitur pilihan Arman, dan satu perbaikan lampiran:

- **Notifikasi Telegram**: jembatan Telegram kini juga mengirim pesan saat kursi selesai menjawab, kursi error, dan permintaan persetujuan menunggu (nama kursi + ruang; detail persetujuan disensor pola rahasianya). Token tidak tampil di `/api/state` dan cadangan.
- **Jadwal tugas bawaan**: pesan terjadwal kini mendukung interval menit langsung (1–10.080) dan dikelola dari bagian **Pesan Terjadwal** di Pengaturan (daftar, tambah 6 mode, aktif/nonaktif, hapus). Jadwal tidak terkirim dobel sesudah restart.
- **Skill installer dari arsip**: `POST /api/skills/install` menerima arsip .zip/.tar/.tar.gz/.tgz (maks 5 MB) selain URL SKILL.md dan repo git; ekstraksi menolak path traversal dan tautan simbolik/keras; file pendamping di folder skill ikut tersalin.
- **Panel Git**: dialog dari Kerja ruang untuk proyek aktif — file berubah, diff per file, stage terpilih, commit dengan pesan (selalu menunggu persetujuan pemilik; kebijakan `git_commit` deny menolak), dan log commit. Proyek tanpa repo git tidak dibuatkan repo saat panel dibuka; tombol Inisialisasi Git (dengan konfirmasi) yang membuatnya. Endpoint `/api/git/projects|status|diff|log|stage|commit|init`.
- **Audit log tool**: retensi naik 500 → 5.000 entri, nama ruang tercatat, sensor argumen diperluas ke semua tool (pola api_key/Bearer/sk-/JWT/token bot), filter per kursi/tool lewat `GET /api/tool-log?seat=&tool=`.
- **Perbaikan lampiran PIN**: unggahan file/gambar lewat XHR kini memasang header `X-Page-Session`; sebelumnya lampiran ditolak 401 "PIN diperlukan" walau chat biasa jalan.
- **Launch-checks 1 Des 2026** (lihat `docs/launch-checks.md`): batas belanja harian per provider, TOTP faktor kedua di atas PIN, endpoint publik `GET /healthz`, backup otomatis harian ke `backups/`, heading Markdown semantik `<h1>`–`<h6>`.

### v1.12.28 (19 Des 2026)

Perbaikan audit pstack + softeng 19 Des 2026 (catatan rilis di
`docs/release-v1.12.28-2026-12-19.md`): rate limit PIN tidak bisa
dipalsukan lewat `X-Forwarded-For` dan tidak bisa dilewati login
bersamaan; hash PIN naik ke PBKDF2; penjaga SSRF menolak alamat
non-publik; rahasia tersimpan tetap tersensor sesudah restart;
restore cadangan mempertahankan token API + Telegram lokal; ekspor
CSV menetralkan rumus spreadsheet; auto-update menolak unduhan
tidak utuh dan penurunan versi; jadwal tidak hilang saat simpan
gagal sesaat; `/api/state` dipangkas ke field yang dibaca frontend.

### v1.12.27 (18 Des 2026)

Perbaikan review 15 Des 2026 (catatan rilis di
`docs/release-v1.12.27-2026-12-18.md`): **draf aman saat
pengiriman gagal** dan pesan memakai ID tetap agar tidak
ganda; **jadwal disimpan bersama pesan** agar restart tidak
menggandakan kiriman; **lampiran dipisah per ruang** dan
posisi pencarian dibatasi agar sesuai hasil; **port dipilih
satu kali** — flag mengalahkan env `PORT` dan `-version`
tetap jalan.

### v1.12.26 (8 Des 2026)

Sembilan perbaikan dari laporan `/reframe` 8 Des 2026, atas
pilihan Arman ("semuanya"; catatan rilis di
`docs/release-v1.12.26-2026-12-08.md`): **verifikasi jalur
native di batas putaran** — celah yang ditunda di v1.12.25 kini
ditutup; **kontrak antrean file + nomor urut SSE** — balasan
antrean dipakai sekali, dead-letter, nomor urut monotonik;
**kunci DATA_DIR** — satu proses saja yang menulis; **rotasi
token pekerja + audit ambient authority** — token bisa diputar
dari Pengaturan; **ukur blob state + nomor urut simpan**;
**arsip ToolLog sebelum FIFO memotong**; **token streaming
dicatat + biaya tes kesehatan dipisah** — `/biaya` bukan lagi
batas bawah; **produk satu pemilik di docs**; **`docs/
decisions.md`** — catatan keputusan besar. Dashboard biaya
tidak termasuk (dikecualikan Arman secara eksplisit).

### v1.12.25 (8 Des 2026)

Tiga perbaikan temuan rendah dari deep-dive 7 Des 2026, atas
pilihan Arman (catatan rilis di
`docs/release-v1.12.25-2026-12-08.md`): **fase verifikasi jalan
walau batas putaran tool habis** — loop utama berhenti sesudah 12
putaran dan fase verifikasi dilewati begitu saja; kini fase
terpisah (maks 2 putaran) jalan juga sesudah batas habis;
**komentar retensi ToolLog diluruskan** — 500 → 5.000 entri;
**Panel Git tidak lagi `git init` diam-diam saat dibuka** — repo
dibuat hanya lewat tombol Inisialisasi Git (dengan konfirmasi);
status/log proyek tanpa repo menjawab `hasGit:false`.

### v1.12.24 (7 Des 2026)

Lima nomor dari daftar 39 ide, atas perintah Arman 7 Des 2026
(laporan di `docs/features-8-24-33-39-34-2026-12-07.md`, catatan
rilis di `docs/release-v1.12.24-2026-12-07.md`): **(39) target
sentuh pesan minimal 28px di mobile** — CSS saja; **(8) log proses**
— cari teks, filter level, ekspor JSONL/CSV, halaman; **(24)
notifikasi desktop** — banner Notification API + bunyi WebAudio
(tanpa file suara) saat kursi selesai, kursi error, atau persetujuan
menunggu, hanya bila tab tidak sedang dilihat; saklar di Pengaturan
minta izin sekali, bawaan mati, pilihan tersimpan lokal per perangkat
(lihat butir Notifikasi browser di atas). Pemicu ikut `refresh()`
yang sudah digerakkan SSE `/api/events` + polling fallback; tidak
ada polling baru. **(33) RAG diperdalam** — potongan berlabel
`[nama#nomor]`, balasan menyimpan sumber terverifikasi sebagai chip
yang bisa diklik, penampil potongan + cari potongan berskor (lihat
butir Lampiran dokumen di atas). **(34) Panel Debug di UI** —
breakpoint, launch, step, variabel, dan watch (lihat baris `debug_*`
di tabel tool di atas).

Audit pemakaian fitur 6 Des 2026 (laporan di
`docs/feature-usage-audit-2026-12-06.md`) ditindaklanjuti 7 Des
2026: **11 fitur tak terpakai dihapus** — ruang multi-pengguna, uji
A/B model, deteksi Ollama lokal, mode debat dan voting, autoresearch,
tool git/git_branch/git_stash/git_commit, tool worktree, template
diskusi, rantai prompt, perintah /slash, awalan `Tugas:`/`Gambar:`
beserta pipeline-nya. Tool bawaan 119 → **112**. **Binary produksi
dipisah dari build dev**: build dev dan tes menulis
`dist/dev/musehood-go`; binary produksi adalah salinan berversi
`musehood-go-v<versi>` di root repo dan `ExecStart` service menunjuk
ke sana; `restore-units.sh` memeriksa `version` di `/healthz` dan
alarm bila bukan `EXPECTED_VERSION`.

### v1.12.23 (5 Des 2026)

Lima nomor dari daftar ide dikerjakan berurutan (laporan di `docs/features-round-2026-12-04.md`): **(10) proxy tepercaya** — header `X-Forwarded-For`/`X-Forwarded-Proto` hanya dipercaya bila `RemoteAddr` ada di daftar proxy tepercaya (flag `-trusted-proxies` atau env `TRUSTED_PROXIES`; bawaan hanya loopback), dipakai untuk rate-limit login, audit, dan flag Secure cookie. **(11) tes tanpa tidur tetap** — 61 titik `time.Sleep` di tes Go menjadi 20 lewat helper `waitFor`; sisanya memang menguji waktu dan diberi komentar alasan; suite lebih cepat. **(9) ekspor PDF + per topik** (lihat bagian Ekspor di atas). **(3) kesehatan per model berkala** — fetch + tes model tiap interval (`modelHealthMinutes`, bawaan 30 menit, 0 = mati; maks 20 model per provider, serial berjeda); model mati menimpa titik kesehatan kursi, tampil di editor kursi, dan dilewati fallback kursi (pemakaian model cadangan dicatat ke log proses); model error ditandai, tidak dihapus dari kursi. **(1) Panel Git tuntas** — push dari panel (`POST /api/git/push`, persetujuan pemilik; remote GitHub HTTPS memakai token Pengaturan yang sama dengan `github_push`, token kosong memberi pesan jelas) dan E2E khusus panel (status → diff → stage → commit → log → push ke bare lokal); panel dibuka dengan `show()` agar banner persetujuan tetap bisa diklik.

Lima nomor dari daftar 39 ide yang dikerjakan sesudah v1.12.23 kini
rilis di v1.12.24 — lihat bagian di atas.

Review gabungan semua skill (5 Des 2026; laporan di `docs/review-combined-2026-12-05.md`) menutup temuan keamanan dan konkurensi: oracle PIN lewat TOTP kosong ditutup; eksekusi proyek, `debug_launch`, dan `run_server` kini wajib persetujuan pemilik di semua mode; semua pemanggilan git diperkeras (hooks/fsmonitor/ext-diff mati, tool git baca-saja dibatasi, kredensial remote disensor dari semua keluaran); nama berkas ekspor acak; restore mempertahankan TOTP; `data.db` berizin 0600. Di engine, job yang dibatalkan tidak jalan lagi, klien gateway tidak lagi memakai timeout total yang memotong balasan lambat, dan keluaran proses dibatasi 1 MB. Di frontend, ekspor memakai fetch berheader sesi (sebelumnya ditolak 401 saat PIN aktif) dan service worker tidak lagi meng-cache `/api/*`. Skrip rilis kini menulis `SHA256SUMS.txt`, menggagalkan platform wajib yang gagal dibangun, dan `install.sh` memverifikasi hash aset. Suite backend hijau (718 tes, coverage 83,3%, ratchet lolos, `govulncheck` 0); frontend unit 158, component 66, E2E inti 21 + aksi 10 + Panel Git 8 PASS.

### v1.12.22 (4 Des 2026)

Rilis refactor + dua usulan laporan 16 skill (laporan di `docs/refactor-2026-12-04.md` dan `docs/skills-run-2026-12-04.md`). Backend dipecah per fungsi tanpa perubahan perilaku: `store.go` 2.316→330, `tools.go` 2.096→1.056, `http.go` 1.989→519, plus `features.go`, `gateway.go`, `mcp.go`, `messages.go`; tidak ada lagi file di atas 1.900 baris. Klien MCP kini menghormati `annotations` tool server: tool `readOnlyHint: true` yang tidak destruktif berjalan tanpa persetujuan, `destructiveHint: true` dan tool tanpa annotations tetap wajib persetujuan; `protocolVersion` balasan `initialize` diperiksa dan versi yang tidak didukung (di luar 2024-11-05, 2025-03-26, 2025-06-18) ditolak dengan error jelas. Semua log backend pindah ke `log/slog` terstruktur (handler teks ke stderr). Nilai rahasia kini diredaksi sebelum disimpan ke memori kursi. Skrip rilis mengompres binary dengan UPX bila `upx` terpasang (hanya target yang lolos `upx -t`). Suite backend hijau (coverage 83,2%, ratchet lolos, `govulncheck` 0); frontend unit 158, component 66, E2E inti 21 + aksi 10 PASS.

### v1.12.21 (4 Des 2026)

Rilis perbaikan dari review Antigravity, ronde tes, verifikasi fitur, dan dua ronde semua-tool (3–4 Des 2026; laporan di `docs/review-antigravity-2026-12-03.md`, `docs/tests-round-2026-12-03.md`, `docs/feature-scenario-verification-2026-12-04.md`, `docs/all-tools-scenarios-2026-12-04.md`, `docs/fixes-2026-12-04.md`, `docs/all-tools-rerun-2026-12-04.md`). Perbaikan: kode TOTP tidak bisa dipakai ulang lewat login paralel dan peta percobaan login dipangkas; pipa di dalam kode backtick ganda tidak lagi membelah sel tabel Markdown; jam jadwal berhuruf sisa (`12:30x`) ditolak; `delete_file` kini sadar-proyek seperti `write_file` (folder proyek bisa dihapus kursi, folder tidak kosong ditolak dengan pesan jelas); parser blok tool menerima tanda kutip liar sesudah nama tool; `lsp_rename` menunggu gopls siap dan mengulang sekali pada error "no views"; `translate_text` jatuh ke model kursi bila MyMemory gagal atau kena batas; `youtube_transcript` jatuh ke yt-dlp dan membedakan video tanpa caption dari penolakan YouTube; `generate_image` memakai pengaturan provider/model gambar terpisah dan jatuh ke Pollinations bila provider tidak punya endpoint gambar; kompaksi konteks jatuh ke kursi gateway bila integrator antrean tidak tersedia; `git` baca-saja jalan di sandbox dan proyek tanpa repo awal; profil browser CDP basi di `/tmp` dibersihkan saat browser mulai. Di frontend, tombol Escape kini menutup pemilih emoji. Suite backend hijau (coverage 83,0%, ratchet lolos, `govulncheck` 0); frontend unit 157, component 66, E2E semua PASS. Pengulangan semua-tool: 117 dari 120 tool terbukti jalan; sisanya `github_push` (butuh token GitHub di Pengaturan) serta `ocr_image`/`text_to_speech` yang butuh binary tesseract/espeak-ng di mesin (keduanya terpasang dan terverifikasi di VM + VPS 4 Des 2026; di VM paket apt tidak persisten saat mesin berganti, skrip restore memasangnya lagi).

### v1.12.20 (2 Des 2026)

Rilis refactor frontend; tidak ada fitur baru dan tampilan serta perilaku tidak berubah. Halaman utama chat (`+page.svelte`) dipecah dari 837 menjadi 584 baris: layar login PIN, header grup, bilah branch, overlay muatan, dan daftar pesan menjadi komponen sendiri di `frontend/src/lib/`; keputusan kirim pesan pindah ke `lib/send.ts`; urutan buka delapan dialog malas disatukan ke `openLazyDialog`; pemilihan ruang Alt+1..9 pindah ke `shortcuts.ts`; dan keadaan draft per ruang, unggahan komposer, serta pencarian pesan menjadi composable (`draft.svelte.ts`, `uploads.svelte.ts`, `search.svelte.ts`). Logika yang dipindah kini tertutup tes unit dan komponen: unit naik 108 → 151 tes, komponen 52 → 60 tes. Semua suite E2E tetap PASS.

### v1.12.19 (2 Des 2026)

**Log proses**: semua proses aplikasi kini dicatat sebagai file JSONL harian di folder `logs/` dalam direktori data (`-data-dir`): pemakaian tool, kursi mulai/selesai, panggilan provider dan reconnect-nya, pesan diterima, jadwal terkirim/gagal, notifikasi dan balasan menu Telegram, git stage/commit dari panel, keputusan persetujuan, backup otomatis, dan server mulai/berhenti. Satu file per hari (`events-YYYY-MM-DD.jsonl`); sesudah 10 MB tulisan lanjut ke bagian berikutnya (`.1`, `.2`, …) dan file lebih tua dari 14 hari dihapus. Tiap entri memuat waktu, jenis, kursi, ruang, ringkasan, status, durasi, dan detail — disensor dari pola rahasia dan dipotong, sama seperti log audit tool. File bisa dibaca langsung dari disk (`grep`/`jq`) dan lewat panel **Log Proses** di Pengaturan (filter jenis/kursi, saklar `eventLogEnabled`, bawaan aktif) atau endpoint `GET /api/event-log`. Log audit tool di `data.json` tetap ada untuk 5.000 pemakaian tool terakhir; log proses adalah catatan file jangka lebih panjang untuk semua jenis proses.

### v1.12.18 (2 Des 2026)

Dua perbaikan dari laporan pemakaian. **Log Audit Tool di layar mobile**: tabel tujuh kolom tidak punya gaya sel dan wadah gulirnya tidak punya aturan, sehingga dialog Pengaturan meluber ke samping dan teks terpotong. Kini wadah tabel menahan geser di dalam kotaknya, sel tabel diberi gaya yang sama dengan baris div, dan di layar sempit tiap baris menjadi kartu bertumpuk berlabel dengan argumen panjang yang membungkus; bentuk desktop tidak berubah. **Reconnect provider**: panggilan gateway yang gagal karena 429, 5xx, timeout, atau koneksi putus kini dicoba ulang otomatis dengan jeda naik 2 → 5 → 15 → 30 detik (maksimal empat kali percobaan ulang, di dalam balasan yang sama). Header `Retry-After` dihormati — bentuk detik dan tanggal HTTP — dibatasi 60 detik dan tidak pernah memendekkan jeda bawaan. Jalur streaming ikut mencoba ulang, hanya sebelum baris pertama terkirim agar teks tidak dobel. Error permanen (400/401/404 dan 4xx lain) tidak diulang, dan pesan error provider tetap diteruskan apa adanya.

### v1.12.17 (2 Des 2026)

Rilis perbaikan dari review menyeluruh 2 Desember 2026 (lihat `docs/review-2026-12-02.md`). Sebelas temuan diperbaiki, masing-masing dengan tes regresi: data race pada variabel Telegram (kini atomics); arsip skill yang bisa mengembang tanpa batas total saat diekstrak (kini dibatasi 5 MB); clone repo skill tanpa penjaga SSRF; `http_test` dan `run_server` yang bisa diarahkan ke port aplikasi sendiri (kini ditolak); kode TOTP yang bisa dipakai ulang dalam jendela waktu yang sama; backup otomatis yang ditulis tidak atomik (kini lewat berkas sementara lalu rename); diff panel Git yang dipotong per byte dan merusak UTF-8; indeks langkah Telegram tanpa batas bawah; daftar notifikasi frontend yang tumbuh tanpa batas; dan dua perbaikan tes (jumlah pemilih kebijakan yang basi dan batas tunggu tes konkuren di mode race). Baseline visual diperbarui terhadap binary produksi. Tidak ada fitur baru dan tidak ada perubahan tampilan.

### v1.12.16 (2 Des 2026)

Kursi kini bisa menguji HTTP server yang ia jalankan sendiri. Tool baru `http_test` (total **119 tool bawaan**) mengirim permintaan HTTP langsung dari proses aplikasi ke `127.0.0.1` — hanya pada port yang terdaftar `run_server` untuk proyek itu; host lain, port lain, dan URL penuh ditolak. Sebelumnya tidak ada jalur uji sama sekali: `run_shell`/`run_code` berjalan di bubblewrap dengan `--unshare-net` sehingga loopback sandbox bukan loopback host, dan `fetch_url` menolak alamat privat lewat penjaga SSRF. Penjaga SSRF dan isolasi jaringan sandbox tidak diubah. Alur uji server kursi: `run_server` mulai → `http_test` → `run_server stop`.

### v1.12.15 (2 Des 2026)

Rilis dokumentasi dan operasi; tidak ada perubahan kode dari v1.12.14. Dokumentasi kini menyatakan dengan jelas bahwa bot Telegram tergabung dalam binary Musehood Go yang sama — bukan program terpisah — sehingga bot hidup dan mati bersama service `musehood-go`. Panduan deployment menambah bagian watchdog autostart: `restore-units.sh` memulihkan unit systemd sesudah mesin diganti, dan pemeriksaan berkala tiap 5 menit memverifikasi `GET /healthz` serta `getMe` bot Telegram.

### v1.12.14 (1 Des 2026)

Menu bot Telegram bertambah sepuluh fitur. **Percakapan Baru** (`/baru`) membuat ruang bersih dan menjadikannya ruang aktif chat. **Riwayat** (`/riwayat`) mendaftar ruang menurut pesan terakhir; ketuk untuk melanjutkan. **Hentikan pekerjaan**: layar Status punya tombol ⏹ per pekerjaan yang berjalan, dan `/stop` menghentikan pekerjaan terbaru di ruang chat. **Persetujuan**: notifikasi persetujuan kini membawa tombol **Setujui/Tolak** yang diteruskan ke mekanisme persetujuan yang sama dengan web. **Lampiran**: foto dan file yang dikirim ke bot diunduh lewat `getFile` (maks 10 MB; ekstensi program seperti .exe/.bat/.sh ditolak) dan diteruskan sebagai lampiran ke kursi terpilih, lengkap dengan caption. **Mode Senyap** (`/senyap`) menyalakan/mematikan notifikasi per jenis (selesai, error, persetujuan) per chat. **Biaya** (`/biaya`) menampilkan token dan estimasi biaya per kursi hari ini (sebelum v1.12.26, panggilan streaming tidak mencatat token, jadi angka ini batas bawah; kini streaming juga dicatat). **Jadwal** (`/jadwal`) mendaftar tugas terjadwal bawaan dengan tombol jalankan sekarang. **Skill** (`/skill`) mendaftar skill terpasang. **Git** (`/git`) menampilkan proyek, file berubah, dan commit terakhir — baca-saja, tanpa stage/commit dari Telegram.

### v1.12.13 (1 Des 2026)

Pesan yang masuk dari Telegram kini menampilkan indikator "mengetik…" selama kursi bekerja: bot mengirim `sendChatAction` typing saat pekerjaan dimulai dan mengulanginya tiap ±4 detik (indikator Telegram kedaluwarsa ±5 detik), sama seperti animasi "sedang bekerja" di chat web. Indikator berhenti saat balasan terkirim atau pekerjaan error.

Jembatan Telegram juga punya menu tombol inline: `/start` dan tombol **Menu** membuka menu utama berisi **Pilih Kursi** (tombol per kursi; pilihan tersimpan per chat dan dipakai pesan berikutnya), **Status** (kursi dan pekerjaan yang berjalan), **Ganti Ruang** (tombol per ruang), dan **Bantuan**. Navigasi memakai `callback_query`; hanya chat terdaftar yang diproses.

### v1.12.12 (1 Des 2026)

Tabel Markdown dalam balasan kursi kini tampil terbaca di Telegram (Bot API tidak mendukung tabel di parse_mode mana pun): tabel sempit dirender sebagai blok kode monospace dengan kolom diratakan spasi; tabel yang lebih lebar dari 40 karakter diubah menjadi daftar per baris `Kolom: nilai`.

### v1.12.11 (1 Des 2026)

Balasan kursi yang ditulis model dalam Markdown biasa kini dikonversi ke MarkdownV2 Telegram sebelum dikirim sebagai notifikasi: **tebal** → `*tebal*`, miring → `_miring_`, coret → `~coret~`, kode sebaris/blok dipertahankan, tautan dan kutipan didukung; judul (`#`) menjadi baris tebal dan daftar menjadi baris `•` / nomor polos (Telegram tidak punya judul/daftar/tabel). Teks di luar entitas di-escape 18 karakter khusus lewat helper library.

### v1.12.10 (1 Des 2026)

Jembatan Telegram dipindahkan ke library `github.com/go-telegram/bot` v1.31.0 (zero-dependencies, MIT, mengikuti dokumentasi resmi Bot API): kirim memakai `SendMessage` + `ParseMode` MarkdownV2 + helper `EscapeMarkdown`, terima memakai long-polling `getUpdates` library dengan handler sinkron dan dedup offset persisten. Perilaku luar sama dengan v1.12.9.

### v1.12.9 (1 Des 2026)

Rilis kecil sesudah v1.12.8: dukungan HUMANS.md (bagian di bawah) dan notifikasi Telegram yang me-render MarkdownV2 (judul peristiwa tebal; teks dinamis di-escape; bila Telegram menolak formatnya, pesan dikirim ulang sebagai teks polos).

### Dukungan HUMANS.md (dirilis di v1.12.9)

Profil pemilik di `~/.humans/HUMANS.md` (draft 0.3, https://humansmd.dev/) dimuat sebagai lapisan preferensi bentuk komunikasi di system prompt kursi (fragmen `humans`, precedence 10 — paling akhir di system prompt, paling khusus bentuknya, budget 500 token): awali TL;DR, batas kata, utamakan tabel/contoh, pilihan yang mudah dibatalkan diputuskan lalu dilaporkan, pertanyaan non-pemblokir di akhir tugas dengan rekomendasi, interupsi hanya bila terblokir, plus catatan pemilik. Bentuk saja, bukan izin: aturan repo (`AGENTS.md`) dan batas persetujuan tool tetap menang. Parser frontmatter YAML sederhana (`humans.go`); field tak dikenal diabaikan; file tidak ada/tidak valid = perilaku lama. Path bisa diganti lewat env `MUSEHOOD_HUMANS_PATH` (untuk tes). Ekstensi pi `~/.pi/agent/extensions/humans-md.ts` melakukan hal yang sama untuk sesi pi.

### Tindak lanjut review 1 Des 2026 (dirilis di v1.12.8)

Perbaikan celah terbuka dari `docs/review-2026-12-01.md`, disetujui Arman 1 Des 2026; commit lokal terpisah per item, dirilis di v1.12.8:

- **Heading Markdown semantik**: heading kini dirender sebagai elemen `<h1>`–`<h6>` asli (sebelumnya `<p class="md-h">`) dengan class yang sama persis, sehingga pembaca layar mendapat struktur heading dan tampilan tidak bergeser (`.md-h` mengatur margin/berat/ukuran; reset global dilengkapi h4–h6).
- **Batas belanja harian per provider** (`dailyLimitUsd`): biaya hari ini dari token tercatat × harga provider; panggilan model baru ditolak bila batas tercapai (chat, streaming, tool native). Streaming tidak tercatat tokennya — jujur tidak ikut terhitung.
- **TOTP faktor kedua** (RFC 6238, stdlib saja): login PIN + kode 6 digit; setup/enable/disable via Pengaturan → Keamanan; secret tidak keluar lewat state/backup. Tanpa QR (entri manual).
- **`GET /healthz`** publik untuk monitoring uptime eksternal (hanya status + versi).
- **Backup otomatis harian** ke `backups/` (7 terakhir, isi sama dengan cadangan manual), saklar `autoBackupEnabled` bawaan aktif. Bila `data.json` (atau blob `data.db`) korup saat start, server pulih otomatis dari cadangan terbaru: berkas korup dikarantina (`data.json.corrupt-<waktu>` / `data.db.corrupt-<waktu>.json`), rahasia diselamatkan dari berkas korup bila masih terbaca, dan data pulih langsung ditulis kembali — tanpa cadangan yang valid server tetap menolak start seperti sebelumnya.

## PWA, tema, dan bahasa

- **PWA**: aplikasi dapat di-install (manifest + ikon 192/512 + service worker `musehood-v2`). Service worker meng-cache shell aplikasi, menyimpan snapshot `/api/state` untuk mode offline, dan memakai network-first untuk `/api/` sehingga data selalu segar; browser mencoba mengirim antrean lokal saat koneksi kembali.
- **Tema**: Terang / Gelap / **Otomatis** (mengikuti sistem) dan ukuran font Kecil/Sedang/Besar — diatur di Pengaturan → Diskusi, tersimpan sebagai `settings.theme`/`settings.fontSize`.
- **Bahasa antarmuka**: Indonesia / English untuk chrome utama (composer, baris ruang, pencarian, dialog jadwal, label pengaturan); balasan kursi tidak diterjemahkan. Pilihan tersimpan di browser.
- **Aksesibilitas**: menghormati `prefers-reduced-motion` dan mengumumkan balasan kursi baru lewat region `aria-live` untuk pembaca layar.
