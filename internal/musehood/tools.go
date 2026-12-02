package musehood

import (
	"cmp"
	"context"
	"encoding/base64"
	"fmt"
	"html"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Tool-calling untuk kursi gateway memakai protokol teks agar bekerja di
// semua provider/protokol (termasuk jembatan CLI yang hanya mengembalikan
// teks): model menulis blok <<TOOL:nama>>argumen<</TOOL>>, server
// menjalankan tool-nya, lalu hasil tool dikirim kembali sebagai pesan
// lanjutan. Batas putaran tool per balasan bisa diatur lewat
// Settings.MaxToolRounds; 0/kosong memakai defaultMaxToolRounds dan
// nilai di atas maxToolRoundsLimit dipotong ke batas aman itu.
const defaultMaxToolRounds = 12
const maxToolRoundsLimit = 25
const maxToolResultChars = 4000
const maxSandboxFileBytes = 100 * 1024

var toolBlockPattern = regexp.MustCompile(`(?s)<<TOOL:([a-z_]+)>>\s*(.*?)\s*<</TOOL>>`)

// Varian longgar: sebagian model (mis. GLM via jembatan CLI) keliru
// menulis pembuka bergaya penutup "<</TOOL:nama>>arg<</TOOL>>".
var toolBlockPatternLoose = regexp.MustCompile(`(?s)<</TOOL:([a-z_]+)>>\s*(.*?)\s*<</TOOL>>`)

// Varian tanpa penutup: model kadang hanya menulis pembuka + argumen
// tanpa "<</TOOL>>" (teramati pada Deepseek via cmc, heavy test 4).
// Hanya diterima bila seluruh teks adalah blok itu sendiri (sesudah
// trim), agar prosa yang menyebut sintaks blok tidak ikut terparse.
var toolBlockPatternUnclosed = regexp.MustCompile(`(?s)^<<TOOL:([a-z_]+)>>\s*(.*?)\s*$`)

// Varian tanpa penutup di akhir teks: model menulis prosa lalu blok
// pembuka di awal baris sebagai elemen terakhir balasan, tanpa argumen
// dan/atau tanpa penutup (teramati di ruang Coding VPS 30 Nov 2026:
// "...Cek struktur dulu.\n\n<<TOOL:list_tree>>" — blok mentah tampil ke
// pengguna dan tool tidak pernah dijalankan). Tag wajib di awal baris
// agar prosa yang menyebut sintaks blok di tengah kalimat tidak ikut
// terparse; sisa teks sesudah tag adalah argumen (boleh kosong).
var toolBlockPatternTrailingUnclosed = regexp.MustCompile(`(?m)^<<TOOL:([a-z_]+)>>[ \t]*\n?(?s:(.*?))\s*\z`)
var toolBlockPatternTrailingUnclosedLoose = regexp.MustCompile(`(?m)^<</TOOL:([a-z_]+)>>[ \t]*\n?(?s:(.*?))\s*\z`)

const toolInstructions = `

Kamu dapat memakai tool berikut. Untuk memakai tool, tulis blok persis seperti ini (satu tool per balasan, tanpa teks lain di luar blok):
<<TOOL:nama_tool>>
argumen
<</TOOL>>
Setelah itu kamu akan menerima hasil tool sebagai pesan berikutnya.

Cara bekerja dengan tool:
- Teruskan memakai tool sampai tugas pengguna benar-benar tuntas dalam balasan ini; jangan berhenti hanya karena satu tool selesai. Bila masih ada langkah berikutnya, langsung pakai tool berikutnya.
- Untuk tugas membuat/mengubah program: tulis kodenya, jalankan atau uji hasilnya, perbaiki error yang muncul, lalu jalankan lagi untuk memastikan outputnya benar sebelum melaporkan selesai.
- Bila tugas tidak bisa dituntaskan (mis. error berulang atau butuh persetujuan pemilik), katakan dengan jujur bagian mana yang belum selesai; jangan mengklaim beres.
- Bila permintaan pengguna tidak membutuhkan tool, jawab langsung tanpa tool dan tetap ringkas.
- Untuk tool koding, argumen boleh ditulis sebagai JSON objek dengan nama field standar (path, content, oldString, newString, replaceAll, offset, limit, pattern, include, command, language, code, project) — format ini paling tidak rawan salah. Contoh: <<TOOL:edit_file>>{"path":"main.py","oldString":"teks lama","newString":"teks baru"}<</TOOL>>. Bila hasil tool berisi "Error: ... Contoh benar: ...", perbaiki panggilanmu persis seperti contoh itu lalu coba lagi.
- Nama tool gaya OpenCode/oh-my-pi juga diterima sebagai alias: read (=read_file), write (=write_file), edit (=edit_file), bash/shell (=run_shell), grep (=search_code), glob (=find_files), ls (=list_tree), patch (=apply_patch), multi_edit (=edit_many). Rentang baris read boleh inline di path, mis. "main.py:10-20".
- Selalu baca file (read_file) sebelum mengeditnya; oldString harus cocok tepat satu kali — tambahkan konteks unik bila ambigu, atau pakai replaceAll:true untuk mengganti semua kemunculan.

Tool yang tersedia:
- web_search: cari informasi di web. Argumen: kata kunci pencarian.
- fetch_url: ambil isi teks halaman web. Argumen: URL lengkap (http/https).
- list_files: daftar file di folder kerja bersama. Argumen: kosongkan.
- read_file: baca isi file. JSON: {"path":"main.py"} untuk folder kerja; {"project":"default","path":"src/main.py","offset":1,"limit":100} untuk file proyek (hasil bernomor baris). Bentuk lama: nama file saja.
- write_file: tulis file (buat/timpa). JSON: {"path":"main.py","content":"isi file"}; tambahkan "project":"<nama>" untuk file proyek (path boleh mengandung "/"). Bentuk lama: baris pertama nama file, baris berikutnya isi file.
- append_file: tambahkan teks ke akhir file (dibuat bila belum ada). JSON: {"path":"catatan.txt","content":"teks tambahan"} (boleh "project"). Bentuk lama: baris pertama nama file, baris berikutnya teks tambahan.
- edit_file: ganti teks persis di file (baca file dulu; oldString harus unik kecuali replaceAll). JSON: {"path":"main.py","oldString":"teks lama","newString":"teks baru","replaceAll":false} (boleh "project"). Bentuk lama: baris pertama nama file, lalu <<<OLD>>>, teks lama, <<<NEW>>>, teks baru.
- delete_file: hapus file di folder kerja. Argumen: nama file. Memerlukan persetujuan pemilik.
- download_file: unduh file dari URL ke folder kerja (maks 10 MB). Baris pertama argumen: URL; baris kedua (opsional): nama file tujuan.
- zip_files: kompres file ke zip. Baris pertama argumen: nama zip keluaran; baris berikutnya: nama file yang dimasukkan.
- unzip_file: ekstrak zip di folder kerja. Argumen: nama file zip.
- file_hash: hitung SHA-256 file. Argumen: nama file.
- image_info: info gambar (format, dimensi, ukuran). Argumen: nama file gambar.
- resize_image: perkecil gambar. Baris 1: nama file; baris 2: lebar maksimum (px); baris 3 (opsional): nama keluaran.
- convert_image: ubah format gambar. Baris 1: nama file; baris 2: format tujuan (png atau jpeg).
- pdf_text: ekstrak teks dari PDF. Argumen: nama file PDF.
- csv_json: konversi CSV↔JSON. Baris 1: nama file; baris 2: arah (csv2json atau json2csv); baris 3 (opsional): nama keluaran.
- generate_image: buat gambar dari deskripsi teks; gambar terlampir pada balasanmu. Argumen: deskripsi gambar.
- memory_save: simpan catatan penting ke memori kursimu (akan kamu ingat di percakapan berikutnya). Argumen: catatan singkat.
- current_time: tanggal dan waktu sekarang. Argumen: kosongkan.
- git: perintah git baca-saja di folder kerja. Argumen: subperintah, mis. "status", "diff", "log --oneline -5", "show HEAD".
- screenshot_url: ambil screenshot halaman web; gambar terlampir pada balasanmu. Argumen: URL lengkap (http/https).
- summarize_url: ambil isi halaman web untuk kamu ringkas. Argumen: URL lengkap (http/https).
- pdf_from_markdown: buat file PDF dari teks Markdown di folder kerja. Baris pertama argumen (opsional): nama file .pdf; baris berikutnya: isi Markdown.
- translate_text: terjemahkan teks antar bahasa. Baris pertama argumen: pasangan bahasa sumber>tujuan (mis. id>en, en>id, id>ja); baris berikutnya: teks yang diterjemahkan (maks 500 karakter).
- ocr_image: baca teks dari gambar di folder kerja (OCR). Argumen: nama file gambar.
- image_caption: jelaskan isi gambar di folder kerja memakai model vision. Baris pertama argumen: nama file gambar; baris kedua (opsional): pertanyaan khusus tentang gambar.
- qr_code: buat QR code dari teks/URL; gambar QR terlampir pada balasanmu. Argumen: teks atau URL (maks 500 karakter).
- rss_feed: baca feed RSS/Atom. Baris pertama argumen: URL feed; baris kedua (opsional): jumlah item (1-10, bawaan 5).
- youtube_transcript: ambil transkrip/caption video YouTube. Argumen: URL video atau ID video.
- currency_convert: konversi mata uang dengan kurs terkini. Argumen: jumlah dan kode mata uang, mis. "100 USD IDR" (jumlah boleh dikosongkan = 1).
- text_to_speech: ubah teks menjadi file audio WAV di folder kerja. Baris pertama argumen (opsional): lang=id atau lang=en; baris berikutnya: teks (maks 1000 karakter).
- http_post: kirim permintaan POST JSON ke URL. Baris pertama argumen: URL; baris berikutnya: isi JSON. Memerlukan persetujuan pemilik.
- password_gen: buat password acak kuat. Argumen (opsional): panjang 8-128 (bawaan 16), tambahkan "nosymbol" untuk tanpa simbol.
- ask_question: berhenti dan bertanya kepada pemilik dengan pilihan jawaban; jawaban pemilik menjadi hasil tool. Baris pertama argumen: pertanyaan; baris berikutnya: pilihan jawaban (maks 6). Pemilik juga dapat menjawab bebas.
- spawn_subagent: mulai sesi anak di ruang baru untuk kursi lain (atau kursimu sendiri) dan lanjutkan pekerjaanmu; hasilnya dibaca dengan check_subagent. Baris pertama argumen (opsional): "seat:<kode kursi>"; baris berikutnya: prompt untuk sesi anak.
- check_subagent: baca status/hasil sesi anak. Argumen: id ruang atau id pekerjaan dari hasil spawn_subagent.
- wait_subagent: tunggu sesi anak sampai selesai (maks timeout), lalu baca hasilnya. Argumen: id ruang/id pekerjaan, atau JSON {"id": "...", "timeoutSeconds": 60} (5–300 detik, bawaan 60).
- send_input: kirim masukan ke sesi anak yang sedang berjalan. Argumen JSON {"id": "<id ruang/pekerjaan>", "input": "<teks>", "interrupt": false}; interrupt=false mengantrekan masukan sampai pekerjaan saat ini selesai, interrupt=true membatalkan pekerjaan lama dan langsung menjalankan masukan baru.
- browser_open: render halaman web dengan browser Chromium headless (termasuk konten JavaScript) dan kembalikan teksnya. Argumen: URL lengkap (http/https).
- browser_screenshot: ambil screenshot halaman ter-render; gambar terlampir pada balasanmu. Argumen: URL lengkap (http/https).
- browser_links: daftar tautan dari halaman ter-render. Argumen: URL lengkap (http/https).

Tool proyek coding bekerja pada proyek bernama. Awali argumen dengan baris "project:<nama>" untuk memilih proyek (tanpa itu dipakai proyek "default"). Path selalu relatif terhadap folder proyek.
- create_project: buat proyek baru. Baris 1: nama proyek; baris 2: template (go, node, python, web).
- list_tree: pohon folder proyek (kedalaman maks 6). JSON: {"project":"default"} atau {"path":"src"} untuk subfolder. Bentuk lama: kosongkan.
- read_file_lines: baca rentang baris file proyek (hasil bernomor baris, maks 2000 baris). JSON: {"path":"main.py","offset":1,"limit":100} atau selektor inline "main.py:10-20". Bentuk lama: baris 1 path, baris 2 (opsional) baris awal, baris 3 (opsional) baris akhir.
- move_file: pindah/ganti nama file (tidak menimpa). JSON: {"source":"lama.py","destination":"baru.py"}. Bentuk lama: baris 1 path sumber, baris 2 path tujuan.
- copy_file: salin file (tidak menimpa). JSON: {"source":"a.py","destination":"b.py"}. Bentuk lama: baris 1 path sumber, baris 2 path tujuan.
- mkdir: buat folder proyek. JSON: {"path":"src/lib"}. Bentuk lama: path folder.
- search_code: cari regex (RE2) lintas proyek dengan 2 baris konteks. JSON: {"pattern":"func main","include":"**/*.go","limit":50} (opsional: "path", "literal":true, "caseSensitive":false atau "case":false, "skip":N untuk halaman berikutnya). Bentuk lama: pola regex saja.
- find_files: cari file dengan pola glob. JSON: {"pattern":"**/*.go","limit":100} (opsional: "path", "hidden":true untuk menyertakan file tersembunyi). Bentuk lama: pola glob saja.
- apply_patch: terapkan patch secara atomik (snapshot otomatis dibuat dulu; gagal = tidak ada file berubah). JSON: {"patchText":"*** Begin Patch\n*** Update File: main.py\n@@\n-print('halo')\n+print('halo dunia')\n*** End Patch"} — format amplop "*** Begin Patch" (Add/Delete/Update File, Move to) atau unified diff git. Bentuk lama: isi patch.
- edit_many: banyak edit sekaligus (snapshot otomatis dulu). JSON: {"path":"main.py","edits":[{"oldString":"a","newString":"b"}]}. Bentuk lama: blok per file diawali "file:<path>", lalu pasangan <<<OLD>>>/<<<NEW>>>.
- project_snapshot: kelola snapshot proyek. Argumen: "create [label]", "list", "restore <id>" (persetujuan pemilik), atau "delete <id>".
- git_commit: commit semua perubahan proyek. Argumen: pesan commit. Memerlukan persetujuan pemilik.
- git_branch: kelola branch proyek. Argumen: "list", "create <nama>", atau "checkout <nama>".
- git_stash: stash proyek. Argumen: "push", "pop" (persetujuan pemilik), atau "list".
- outline: daftar fungsi/kelas dalam file (Go/Python/JS/TS). Argumen: path file.
- find_references: cari semua pemakaian simbol lintas proyek. Argumen: nama simbol.
- dependency_graph: peta import proyek (internal vs eksternal). Argumen: kosongkan.
- todo_scan: daftar TODO/FIXME/HACK/XXX proyek. Argumen: kosongkan.
- complexity_report: LOC per file dan fungsi terpanjang. Argumen: kosongkan.
- generate_tests: buat file tes kerangka untuk file sumber. Argumen: path file sumber.
- export_project: ekspor proyek sebagai zip yang bisa diunduh. Argumen: kosongkan.
- import_project: impor proyek dari zip di folder uploads. Argumen: nama file zip. Menimpa proyek lama memerlukan persetujuan pemilik.
- env_file: kelola file .env proyek. Argumen: "list", "get <KUNCI>" (nilai ter-mask), "set <KUNCI>=<nilai>", atau "delete <KUNCI>".
- worktree_create: buat git worktree proyek pada branch "wt-<nama>" di folder <proyek>-wt/<nama> (proyek harus sudah punya commit). Argumen: nama worktree.
- worktree_list: daftar worktree proyek. Argumen: kosongkan.
- worktree_remove: hapus worktree proyek. Argumen: nama worktree; tambahkan "force" untuk menghapus worktree kotor (persetujuan pemilik).
- ast_grep: cari pola sintaks (AST) lintas proyek dengan ast-grep, mis. "fmt.Println($$$)" atau "func $NAME() { $$$ }". Baris 1 argumen: pola; baris 2 (opsional): bahasa (go, python, javascript, typescript, rust, java, c, cpp, html, css, json, yaml); baris 3 (opsional): glob file.
- ast_edit: codemod struktural ast-grep. Baris 1: pola lama; baris 2: pola baru; baris 3 (opsional): bahasa; baris 4 (opsional): "apply" untuk menerapkan (tanpa apply hanya pratinjau diff; apply memerlukan persetujuan pemilik).
- lsp_definition: cari definisi simbol memakai language server. Baris 1: path file; baris 2: baris (1-based); baris 3: kolom (1-based).
- lsp_references: cari semua referensi simbol memakai language server. Baris 1: path file; baris 2: baris; baris 3: kolom.
- lsp_diagnostics: diagnostik (error/peringatan) file dari language server. Argumen: path file.
- lsp_rename: ganti nama simbol secara semantik memakai language server. Baris 1: path file; baris 2: baris; baris 3: kolom; baris 4: nama baru. Memerlukan persetujuan pemilik.
- browser_click: klik elemen halaman di browser interaktif (CDP). Baris 1: URL (buka tab baru bila belum ada); baris 2: selector CSS elemen.
- browser_type: ketik teks ke elemen halaman di browser interaktif. Baris 1: URL; baris 2: selector CSS; baris 3: teks yang diketik.
- browser_snapshot: ringkasan teks/DOM halaman aktif di browser interaktif. Argumen: URL (atau kosongkan untuk tab aktif).
- browser_capture: screenshot PNG tab browser interaktif (CDP); gambar terlampir pada balasanmu. Argumen: baris pertama URL (opsional; kosong = tab aktif), baris kedua "full" untuk seluruh halaman.
- browser_tabs: kelola tab browser interaktif. Argumen: "list", "open <url>", "close <id>", atau "activate <id>".
- github_read: baca repo/file/issue/PR/diff GitHub. Argumen: "repo <owner>/<repo>", "file <owner>/<repo> <path> [ref]", "issue <owner>/<repo> <nomor>", "pr <owner>/<repo> <nomor>", "issues <owner>/<repo> [open|closed|all]", "prs <owner>/<repo> [open|closed|all]", atau "diff <owner>/<repo> <nomor-pr>".
- github_search: cari di GitHub. Baris 1: jenis (repos, code, issues); baris 2: kata kunci.
- github_actions: status GitHub Actions. Argumen: "runs <owner>/<repo>" atau "run <owner>/<repo> <id>".
- github_push: push proyek lokal ke remote GitHub-nya. Argumen: kosongkan (atau awalan project:<nama>). Memerlukan persetujuan pemilik dan token GitHub di Pengaturan.
- hub_message: kirim pesan ke kursi lain (sebagai pesan sistem di ruang ini; juga masuk antrean persisten hub_inbox). Baris 1: kode kursi tujuan; baris berikutnya: isi pesan.
- hub_inbox: baca pesan hub yang ditujukan ke kursimu (ditandai terkirim). Argumen: kosong (atau "all" untuk semua).
- hub_delegate: delegasikan sub-tugas ke kursi lain secara asinkron; hasilnya diposting ke ruang. Baris 1: kode kursi tujuan; baris berikutnya: tugas.
- hub_delegation: cek status delegasi. Argumen: id delegasi (atau kosong untuk 10 terakhir).
- hub_processes: daftar proses latar yang hidup (dev server, sesi eval, sesi debug, browser). Argumen: kosongkan.
- hub_stop: hentikan proses latar. Argumen: id proses dari hub_processes (mis. "server:<proyek>", "eval:<kunci>", "debug:<id>", "browser").
- checkpoint: tandai titik balik percakapan ruang ini. Argumen (opsional): label checkpoint.
- rewind: kembali ke checkpoint (memotong pesan sesudahnya). Argumen: id atau label checkpoint. Memerlukan persetujuan pemilik.
- memory_recall: cari memori durable (semantik + kata kunci; hanya memori bersama + memori pribadimu). Argumen: kata kunci atau kalimat.
- memory_retain: simpan fakta/pelajaran ke memori durable. Baris 1: teks (awalan "pribadi:" = hanya untuk kursimu); baris 2 (opsional): tag dipisah koma.
- memory_reflect: ambil memori terkait untuk kamu sintesis. Argumen: topik.
- memory_edit: ubah/hapus memori durable. Argumen: "delete <id>" atau "update <id>\n<teks baru>".
- learn: simpan pelajaran reusable; opsional jadikan skill. Baris 1: judul pelajaran; baris berikutnya: isi; awali baris pertama dengan "skill:<nama>" untuk juga membuat skill terkelola.
- skill: muat instruksi utuh satu skill terpasang ke percakapan ini bila tugas cocok dengan deskripsinya di katalog available_skills, lalu ikuti langkah-langkahnya sampai tuntas. JSON: {"name":"nama-skill"}. Bentuk lama: nama skill saja.
- manage_skill: kelola skill terkelola. Argumen: "list", "create <nama>\n<deskripsi>\n<isi>", "update <nama>\n<isi baru>", atau "retire <nama>".
- todo_add: tambah item checklist ruang. Argumen: teks item.
- todo_update: ubah status item checklist. Baris 1: id atau nomor item; baris 2: status (pending, active, done, blocked).
- todo_list: daftar checklist ruang ini. Argumen: kosongkan.
- tool_info: deskripsi lengkap satu tool. Argumen: nama tool.

Gunakan tool hanya bila benar-benar perlu (mis. butuh info terkini dari web atau isi file). Bila tidak perlu, jawab langsung tanpa blok tool.`

const codeToolInstruction = `
- run_code: jalankan kode di sandbox terisolasi (tanpa jaringan, maks 10 detik). JSON: {"language":"python","code":"print(1+1)"}. Bentuk lama: baris pertama bahasa (python/javascript), baris berikutnya kode. Hasil stdout/stderr dikembalikan kepadamu. Kode yang terdeteksi berbahaya memerlukan persetujuan pemilik sebelum dijalankan.
- run_shell: jalankan perintah shell sederhana di sandbox yang sama (mis. ls, cat, grep). JSON: {"command":"ls -la","description":"daftar file","timeout":120,"workdir":"subfolder"} (timeout detik bawaan 120 maks 600; workdir subfolder di dalam folder kerja). Bentuk lama: perintah shell saja. Selalu memerlukan persetujuan pemilik.
- run_build: build proyek di sandbox (go build / npm run build / compileall Python, maks 120 detik). Argumen: kosongkan (atau awalan project:<nama>).
- run_tests: jalankan tes proyek di sandbox (go test / npm test / node --test untuk file *.test.mjs|js|cjs atau di folder test/ / pytest, maks 180 detik). Argumen: kosongkan (atau awalan project:<nama>).
- run_lint: lint proyek (go vet + gofmt -l, py_compile + ruff, eslint bila terpasang). Argumen: kosongkan (atau awalan project:<nama>).
- format_code: format kode proyek (gofmt, black/prettier bila tersedia). Argumen: kosongkan (atau awalan project:<nama>).
- run_server: jalankan dev server proyek sebagai proses latar di 127.0.0.1. Argumen: perintah server (mis. "go run .", "npm start", "python3 -m http.server"), atau "status"/"stop". Satu server per proyek.
- http_test: uji HTTP ke server proyek yang sedang berjalan (dari run_server). Argumen: baris pertama "[METODE] /path" (mis. "GET /", "POST /api/echo"), baris berikutnya isi body bila ada; awalan project:<nama> bila perlu. JSON: {"method":"GET","path":"/","body":""}. Pakai tool ini untuk menguji server lokal — curl dari run_shell dan fetch_url tidak bisa menjangkau 127.0.0.1 server (sandbox tanpa jaringan; fetch_url menolak alamat privat). Alur uji server: run_server mulai → http_test → run_server "stop".
- allowlist_shell: jalankan perintah aman tanpa persetujuan (ls, cat, head, tail, wc, pwd, echo, grep, find tanpa -exec, du, df, go/node/python3 --version, git status/log/diff) di folder proyek. Tanpa metakarakter shell. JSON: {"command":"ls -la"}.
- execute: jalankan JavaScript di sandbox yang sama (maks 30 detik) dengan fungsi tool(nama, argumen) untuk memanggil tool lain dari dalam kode (maks 20 panggilan; setiap panggilan melewati cek izin/persetujuan yang sama). JSON: {"code":"console.log(await tool('current_time',''))"}. Bentuk lama: kode JavaScript saja; gunakan await tool("web_search", "...") dan console.log/return untuk hasil. Kode berbahaya memerlukan persetujuan pemilik.
- eval: kernel persisten Python/JavaScript di sandbox (state bertahan antar-panggilan untuk ruang+kursi+bahasa yang sama, maks 30 detik per panggilan). JSON: {"language":"python","code":"print(1+1)"}. Bentuk lama: baris pertama bahasa, baris berikutnya kode; kode khusus "reset" mengosongkan state. Kode berbahaya memerlukan persetujuan pemilik.
- debug_launch: mulai sesi debug DAP (delve) untuk proyek Go. Baris 1: path program (mis. "." atau "./cmd/app"); baris 2 (opsional): argumen program.
- debug_breakpoint: pasang breakpoint pada sesi debug aktif. Baris 1: path file; baris 2: nomor baris; baris 3 (opsional): kondisi "if <ekspresi>".
- debug_step: lanjutkan eksekusi debug. Argumen: "continue", "next", "stepIn", atau "stepOut".
- debug_inspect: periksa stack trace + variabel sesi debug saat berhenti. Argumen: kosongkan.
- debug_stop: hentikan sesi debug aktif. Argumen: kosongkan.
- security_scan: pindai keamanan proyek (govulncheck/go vet untuk Go, npm audit untuk Node, pola secret untuk semua). Argumen: kosongkan (atau awalan project:<nama>).`

func (a *App) buildToolInstructions(code bool, s seat, mcpServers []mcpServerConfig, onDemand bool) string {
	text := toolInstructions
	if code {
		text += codeToolInstruction
	}
	if len(s.DisabledTools) > 0 {
		lines := strings.Split(text, "\n")
		kept := lines[:0]
		for _, line := range lines {
			disabled := false
			for _, name := range s.DisabledTools {
				if strings.HasPrefix(line, "- "+name+":") {
					disabled = true
					break
				}
			}
			if !disabled {
				kept = append(kept, line)
			}
		}
		text = strings.Join(kept, "\n")
	}
	if onDemand {
		text = onDemandToolText(text)
	}
	for _, tool := range a.loadCustomTools() {
		if (tool.Type == "shell" || tool.Type == "javascript") && !code {
			continue
		}
		if s.toolDisabled(tool.Name) {
			continue
		}
		hint := tool.ArgHint
		if hint == "" {
			hint = "sesuai deskripsi"
		}
		extra := ""
		if tool.Type == "http_post" {
			extra = " Memerlukan persetujuan pemilik."
		}
		text += fmt.Sprintf("\n- %s: %s. Argumen: %s.%s", tool.Name, tool.Description, hint, extra)
	}
	text += a.mcpInstructionLines(s, mcpServers)
	return text
}

func parseToolBlock(text string) (name, arg string, found bool) {
	match := toolBlockPattern.FindStringSubmatch(text)
	if match == nil {
		match = toolBlockPatternLoose.FindStringSubmatch(text)
	}
	if match == nil {
		match = toolBlockPatternUnclosed.FindStringSubmatch(strings.TrimSpace(text))
	}
	if match == nil {
		match = toolBlockPatternTrailingUnclosed.FindStringSubmatch(text)
	}
	if match == nil {
		match = toolBlockPatternTrailingUnclosedLoose.FindStringSubmatch(text)
	}
	if match == nil {
		return "", "", false
	}
	return match[1], strings.TrimSpace(match[2]), true
}

func stripToolBlocks(text string) string {
	text = toolBlockPattern.ReplaceAllString(text, "")
	text = toolBlockPatternLoose.ReplaceAllString(text, "")
	text = toolBlockPatternUnclosed.ReplaceAllString(strings.TrimSpace(text), "")
	text = toolBlockPatternTrailingUnclosed.ReplaceAllString(text, "")
	text = toolBlockPatternTrailingUnclosedLoose.ReplaceAllString(text, "")
	return strings.TrimSpace(text)
}

func truncateToolResult(s string) string {
	if len(s) > maxToolResultChars {
		return s[:maxToolResultChars] + "\n…(dipotong)"
	}
	return s
}

// windowRange menghitung jendela 1-based [lo, hi] dari total item
// untuk offset/limit gaya read OpenCode: start negatif berarti dari
// akhir (selektor ":-N" oh-my-pi), end -1 berarti sampai akhir, dan
// jendela dibatasi 2000 item per panggilan.
func windowRange(start, end, total int) (int, int) {
	if start < 0 {
		start = total + start + 1
	}
	if start < 1 {
		start = 1
	}
	if start > total {
		start = total + 1
	}
	if end == -1 || end > total {
		end = total
	}
	if end < start {
		end = start - 1
	}
	if end-start+1 > 2000 {
		end = start + 1999
	}
	return start, end
}

// truncateRunes memotong s ke maksimal max rune (aman UTF-8),
// menambahkan "…" bila terpotong.
func truncateRunes(s string, max int) string {
	runes := []rune(s)
	if len(runes) > max {
		return string(runes[:max]) + "…"
	}
	return s
}

func toolResultOK(result string) bool {
	return !strings.HasPrefix(result, "Error") && !strings.HasPrefix(result, "Gagal") &&
		!strings.Contains(result, "dinonaktifkan untuk kursi ini")
}

// chatWithTools menjalankan chat gateway dengan loop tool: bila balasan
// model memuat blok tool, tool dijalankan dan hasilnya dikirim kembali
// sebagai pesan lanjutan (maksimal cfg.maxToolRounds() putaran). Bila
// putaran lanjutan gagal, teks terakhir yang berhasil dipakai (error
// dicatat ke log). Bila batas putaran tercapai selagi model masih ingin
// memakai tool, balasan akhir diberi catatan jujur bahwa tugas mungkin
// belum tuntas.
func (a *App) chatWithTools(ctx context.Context, cfg settings, s seat, history []gatewayMessage, tools, code, stream bool, onActivity func(toolName string), onDelta func(partial string)) (workerReply, error) {
	// Tool-calling native (fitur 10): untuk protokol openai, kirim
	// tools[] dan parse tool_calls — jalur utama seperti
	// opencode/oh-my-pi, termasuk saat streaming (tool_calls
	// diakumulasi dari delta SSE). Bila provider menolak, jatuh ke
	// protokol teks di bawah.
	if tools && protocolOf(cfg) == protoOpenAI && a.nativeToolsEnabled() {
		if reply, ok, err := a.chatWithNativeTools(ctx, cfg, s, history, code, stream, onActivity, onDelta); ok {
			return reply, err
		}
	}
	chatFn := a.chat
	if stream {
		chatFn = func(ctx context.Context, cfg settings, s seat, history []gatewayMessage) (string, error) {
			return a.chatStream(ctx, cfg, s, history, onDelta)
		}
	}
	rolloutStart := time.Now()
	// State lintas-putaran (Book 1 opsi 5): satu struct membawa tugas,
	// tool dipakai, file diubah, dan status verifikasi antar-putaran.
	state := &turnState{}
	if len(history) > 0 {
		state.Task = history[len(history)-1].Content
	}
	summarize := func(sctx context.Context, input []gatewayMessage) (string, error) {
		return chatFn(sctx, cfg, s, input)
	}
	text, err := chatFn(ctx, cfg, s, history)
	if err != nil && isContextTooLongError(err) && !state.ContextCompactTried {
		// Pemulihan reaktif prompt-too-long (Book 1 bab 6 + opsi 1):
		// ringkas riwayat lama (reactive compact penuh), bukan hanya
		// memotong; pemotongan adalah fallback bila ringkas gagal.
		// Penjaga anti-loop: hanya satu percobaan pemulihan.
		state.ContextCompactTried = true
		state.Recoveries++
		log.Printf("konteks terlalu panjang untuk kursi %s; reactive compact dan mencoba sekali lagi", s.Code)
		compacted := reactiveCompactHistory(ctx, history, summarize)
		if retry, rerr := chatFn(ctx, cfg, s, compacted); rerr == nil {
			text, err = retry, nil
			history = compacted
		}
	}
	if err != nil && tools && strings.Contains(err.Error(), "tidak berisi teks") {
		// Provider membalas 200 tanpa teks sama sekali
		// (konten kosong): coba sekali lagi sebelum menyerah.
		if retry, rerr := chatFn(ctx, cfg, s, history); rerr == nil {
			text, err = retry, nil
		}
	}
	if err != nil {
		return workerReply{}, err
	}
	if !tools {
		return workerReply{Text: text, Rollout: newRolloutRecord(s, seatModelName(s), state, "completed", rolloutStart)}, nil
	}
	if strings.TrimSpace(text) == "" {
		// Balasan kosong tanpa error (provider/proxy
		// mengembalikan konten kosong): coba sekali lagi
		// sebelum menyerah.
		if retry, rerr := chatFn(ctx, cfg, s, history); rerr == nil && strings.TrimSpace(retry) != "" {
			text = retry
		}
	}
	var calls []toolCallRecord
	var imageURL string
	limit := cfg.maxToolRounds()
	exhausted := true
	for round := 0; round < limit; round++ {
		state.Round = round + 1
		name, arg, found := parseToolBlock(text)
		if !found {
			if len(state.ToolsUsed) > 0 && state.Nudges < 2 && round < limit-1 && announcesContinuation(text) {
				// Model berhenti di tengah tugas sambil
				// mengumumkan langkah berikutnya tanpa
				// memanggil tool: beri dorongan kelanjutan
				// terbatas agar tugas tuntas dalam balasan
				// yang sama.
				history = append(history,
					gatewayMessage{"assistant", text},
					gatewayMessage{"user", continuationNudgePrompt},
				)
				next, nerr := chatFn(ctx, cfg, s, history)
				if nerr != nil {
					log.Printf("dorongan kelanjutan kursi %s gagal: %v", s.Code, nerr)
					exhausted = false
					break
				}
				text = next
				state.Nudges++
				continue
			}
			exhausted = false
			break
		}
		if onActivity != nil {
			onActivity(name)
		}
		result, image := a.runTool(ctx, cfg, s, name, arg, code)
		if image != "" {
			imageURL = image
		}
		state.recordTool(name, arg, result)
		calls = append(calls, toolCallRecord{
			Name:   name,
			Arg:    truncateRunes(redactToolArg(name, arg), 300),
			Result: truncateRunes(result, 600),
			OK:     toolResultOK(result),
		})
		history = append(history,
			gatewayMessage{"assistant", text},
			gatewayMessage{"user", toolContinuationPromptWithState(name, result, round == limit-1, state)},
		)
		next, err := chatFn(ctx, cfg, s, history)
		if err != nil && isContextTooLongError(err) && !state.ContextCompactTried {
			// Pemulihan reaktif di tengah loop (Book 1 bab 6 + opsi 1):
			// riwayat tumbuh tiap putaran; ringkas riwayat lama
			// (reactive compact, fallback potong) dan coba sekali lagi
			// sebelum menyerah ke degradasi anggun.
			state.ContextCompactTried = true
			state.Recoveries++
			log.Printf("konteks terlalu panjang di putaran lanjutan kursi %s; reactive compact dan mencoba sekali lagi", s.Code)
			compacted := reactiveCompactHistory(ctx, history, summarize)
			if retry, rerr := chatFn(ctx, cfg, s, compacted); rerr == nil {
				next, err = retry, nil
				history = compacted
			}
		}
		if err != nil {
			// Degradasi anggun: pakai teks terakhir yang berhasil,
			// tapi jangan telan errornya diam-diam.
			log.Printf("putaran lanjutan tool kursi %s gagal: %v", s.Code, err)
			exhausted = false
			break
		}
		text = next
	}
	// Fase verifikasi terpisah yang wajib untuk tugas kode (Book 1
	// bab 7 + opsi 4): dibangun di atas gerbang verifikasi lama, kini
	// menjadi fase eksplisit sesudah loop utama — maksimal
	// verificationPhaseMaxRounds putaran. Bila kode ditulis tetapi
	// belum diverifikasi, fase ini mewajibkan verifikasi; bila
	// verifikasi jalan tetapi belum OK, satu putaran perbaikan +
	// verifikasi ulang. Bila fase berakhir tanpa verifikasi, catatan
	// jujur ditempel di bawah (appendVerificationNote).
	if !exhausted && code && state.WroteCode {
		if _, _, wantsTool := parseToolBlock(text); !wantsTool {
			verifyHistory := append([]gatewayMessage{}, history...)
			for phase := 0; phase < verificationPhaseMaxRounds; phase++ {
				needsVerify := needsVerificationNudge(state.ToolsUsed, state.WroteCode)
				needsFix := state.Verified && !state.VerifyOK
				if !needsVerify && !needsFix {
					break
				}
				prompt := verificationPhasePrompt(state)
				if needsFix {
					prompt = verificationFixPrompt
				}
				state.VerifyNudges++
				verifyHistory = append(verifyHistory,
					gatewayMessage{"assistant", text},
					gatewayMessage{"user", prompt},
				)
				vtext, verr := chatFn(ctx, cfg, s, verifyHistory)
				if verr != nil {
					log.Printf("fase verifikasi kursi %s gagal: %v", s.Code, verr)
					break
				}
				vname, varg, vfound := parseToolBlock(vtext)
				if !vfound {
					if strings.TrimSpace(stripToolBlocks(vtext)) != "" {
						text = vtext
					}
					break
				}
				if onActivity != nil {
					onActivity(vname)
				}
				vresult, vimage := a.runTool(ctx, cfg, s, vname, varg, code)
				if vimage != "" {
					imageURL = vimage
				}
				state.recordTool(vname, varg, vresult)
				calls = append(calls, toolCallRecord{
					Name:   vname,
					Arg:    truncateRunes(redactToolArg(vname, varg), 300),
					Result: truncateRunes(vresult, 600),
					OK:     toolResultOK(vresult),
				})
				verifyHistory = append(verifyHistory,
					gatewayMessage{"assistant", vtext},
					gatewayMessage{"user", toolContinuationPromptWithState(vname, vresult, true, state)},
				)
				if final, ferr := chatFn(ctx, cfg, s, verifyHistory); ferr == nil && strings.TrimSpace(stripToolBlocks(final)) != "" {
					text = final
				} else {
					text = vtext
				}
			}
		}
	}
	finalText := stripToolBlocks(text)
	if _, _, stillWantsTool := parseToolBlock(text); exhausted && stillWantsTool {
		// Batas putaran habis selagi model masih ingin memakai
		// tool: satu putaran ringkasan akhir tanpa tool (pola
		// MAX_STEPS_PROMPT opencode); bila gagal, catatan jujur.
		summaryHistory := append(append([]gatewayMessage{}, history...),
			gatewayMessage{"assistant", text},
			gatewayMessage{"user", maxStepsPrompt},
		)
		if summary, err := chatFn(ctx, cfg, s, summaryHistory); err == nil && strings.TrimSpace(stripToolBlocks(summary)) != "" {
			finalText = stripToolBlocks(summary)
		} else {
			if err != nil {
				log.Printf("putaran ringkasan akhir kursi %s gagal: %v", s.Code, err)
			}
			finalText = strings.TrimSpace(finalText + "\n\n" + toolLimitNote(limit))
		}
	}
	// Kejujuran verifikasi: kode yang ditulis tanpa verifikasi tidak
	// ditutup sebagai selesai (fase verifikasi, Book 1 opsi 4).
	if code {
		finalText = appendVerificationNote(finalText, state)
	}
	stopReason := "completed"
	if _, _, stillWantsTool := parseToolBlock(text); exhausted && stillWantsTool {
		stopReason = "round-limit"
	}
	return workerReply{Text: finalText, ImageURL: imageURL, ToolsUsed: state.ToolsUsed, ToolCalls: calls, Rollout: newRolloutRecord(s, seatModelName(s), state, stopReason, rolloutStart)}, nil
}

// toolContinuationPrompt adalah pesan lanjutan sesudah hasil tool:
// meminta model meneruskan tugas sampai tuntas (bukan sekadar
// melanjutkan jawaban). Pada putaran terakhir model diberi tahu bahwa
// tidak ada putaran tool lagi sesudah ini.
func toolContinuationPrompt(name, result string, lastRound bool) string {
	prompt := fmt.Sprintf("Hasil tool %s:\n%s\n\nLanjutkan tugasmu sampai selesai berdasarkan hasil di atas. Bila tugas belum tuntas, pakai tool berikutnya. Untuk tugas kode: jalankan/uji hasilnya dan perbaiki error sebelum melapor selesai. Bila sudah tuntas, periksa hasilnya lalu jawab pengguna.", name, result)
	if lastRound {
		prompt += " Ini putaran tool terakhir yang tersedia dalam balasan ini: selesaikan sekarang bila bisa; bila belum tuntas, jelaskan dengan jujur bagian yang belum selesai."
	}
	return prompt
}

// toolLimitNote adalah catatan jujur yang ditambahkan server bila batas
// putaran tool tercapai sebelum model selesai memakai tool.
func toolLimitNote(limit int) string {
	return fmt.Sprintf("(Catatan: batas %d putaran tool per balasan tercapai, jadi tugas di atas mungkin belum sepenuhnya tuntas. Balas lagi untuk melanjutkannya, atau naikkan batas putaran tool di Pengaturan.)", limit)
}

// maxStepsPrompt adalah instruksi putaran ringkasan akhir saat batas
// putaran tool tercapai (pola MAX_STEPS_PROMPT opencode): tool
// dimatikan, model wajib menjawab teks saja berisi ringkasan pekerjaan
// dan sisa tugas.
const maxStepsPrompt = "PENTING - BATAS PUTARAN TOOL TERCAPAI\n\nBatas maksimum putaran tool untuk balasan ini sudah tercapai. Tool dimatikan sampai pesan pengguna berikutnya. Jawab dengan teks saja.\n\nWAJIB:\n1. JANGAN memanggil tool apa pun\n2. Berikan ringkasan teks pekerjaan yang sudah dilakukan sejauh ini\n3. Sebutkan bagian tugas yang belum selesai (bila ada) dan rekomendasi langkah berikutnya\n\nJawaban teks saja, tanpa blok tool."

// lengthContinuationPrompt adalah pesan sintetik sesudah balasan
// terpotong batas token output (pola CONTINUE_AFTER_OUTPUT_LIMIT
// opencode): model melanjutkan sisa pekerjaan dalam potongan yang
// lebih kecil tanpa mengulang dari awal.
const lengthContinuationPrompt = "Balasan terakhirmu terpotong karena batas token output (finish_reason: length). Jangan minta maaf, jangan merangkum ulang, dan jangan mengulang yang sudah selesai. Pecah sisa pekerjaan menjadi bagian yang lebih kecil dan lanjutkan sampai tuntas."

// continuationNudgePrompt adalah dorongan kelanjutan terbatas saat
// model berhenti di tengah tugas sambil mengumumkan langkah
// berikutnya tanpa memanggil tool.
const continuationNudgePrompt = "Kamu tadi menyatakan akan melanjutkan langkah berikutnya, tetapi belum memakai tool apa pun. Lanjutkan SEKARANG dengan tool yang sesuai sampai tugas benar-benar tuntas dan hasilnya terverifikasi. Jangan hanya menjelaskan rencana; kerjakan sekarang."

// announcesContinuation mendeteksi teks akhir yang mengumumkan niat
// melanjutkan langkah berikutnya (tanpa tool call) — pola berhenti
// di tengah tugas. Konservatif: hanya frasa niat yang jelas di
// ekor teks, dan bukan bila teks menandai tugas selesai.
func announcesContinuation(text string) bool {
	tail := strings.ToLower(strings.TrimSpace(text))
	if len(tail) > 400 {
		tail = tail[len(tail)-400:]
	}
	for _, done := range []string{"tugas selesai", "telah selesai", "sudah selesai", "selesai dikerjakan", "task complete", "task completed", "all done"} {
		if strings.Contains(tail, done) {
			return false
		}
	}
	for _, intent := range []string{
		"saya lanjut", "saya akan lanjut", "selanjutnya saya", "berikutnya saya",
		"sekarang saya akan", "saya kerjakan sekarang", "saya jalankan sekarang",
		"saya cek dulu", "saya periksa dulu", "lanjut ke langkah",
		"i'll now", "i will now", "next, i'll", "next i'll", "now i'll",
		"let me now", "i'll continue", "i will continue", "moving on to",
	} {
		if strings.Contains(tail, intent) {
			return true
		}
	}
	return false
}

func (a *App) sandboxDir() string {
	return filepath.Join(a.dir, "sandbox")
}

// sandboxPath memvalidasi nama file agar tetap di dalam folder sandbox.
func (a *App) sandboxPath(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || strings.Contains(name, "/") || strings.Contains(name, "\\") || strings.Contains(name, "..") {
		return "", fmt.Errorf("nama file tidak valid: folder kerja hanya menerima nama file tanpa path; untuk file di subfolder proyek gunakan awalan project:<nama> lalu path relatif, mis. {\"project\":\"default\",\"path\":\"src/main.py\"}")
	}
	dir := a.sandboxDir()
	full := filepath.Join(dir, name)
	if filepath.Dir(full) != dir || !withinDir(dir, full) {
		return "", fmt.Errorf("nama file tidak valid: folder kerja hanya menerima nama file tanpa path; untuk file di subfolder proyek gunakan awalan project:<nama> lalu path relatif")
	}
	return full, nil
}

// runTool menjalankan satu tool dan mencatatnya ke log audit tool; nilai
// kedua adalah URL gambar bila tool menghasilkan gambar, selain itu kosong.
func (a *App) runTool(ctx context.Context, cfg settings, s seat, name, arg string, code bool) (string, string) {
	start := time.Now()
	a.fireToolHook(cfg, "tool.pre", s, name, arg, "", 0)
	result, image := a.runToolInner(ctx, cfg, s, name, arg, code)
	a.fireToolHook(cfg, "tool.post", s, name, arg, result, time.Since(start))
	a.recordToolLog(ctx, s, name, arg, result, time.Since(start))
	return result, image
}

// fireToolHook mengirim peristiwa webhook tool.pre/tool.post bila
// settings.ToolHooks + webhook aktif (fire-and-forget).
func (a *App) fireToolHook(cfg settings, event string, s seat, name, arg, result string, duration time.Duration) {
	if cfg.ToolHooks == nil || !*cfg.ToolHooks {
		return
	}
	if cfg.WebhookEnabled == nil || !*cfg.WebhookEnabled || cfg.WebhookURL == "" {
		return
	}
	payload := map[string]any{
		"event": event,
		"seat":  s.Code,
		"tool":  name,
		"arg":   truncateRunes(arg, 1000),
		"time":  now(),
	}
	if event == "tool.post" {
		payload["result"] = truncateRunes(result, 1000)
		payload["durationMs"] = duration.Milliseconds()
	}
	url := cfg.WebhookURL
	a.wg.Go(func() { a.fireWebhook(url, payload) })
}

const maxToolLogEntries = 5000

// recordToolLog menambahkan satu entri audit pemakaian tool (maks 5.000, FIFO).
func (a *App) recordToolLog(ctx context.Context, s seat, name, arg, result string, duration time.Duration) {
	a.mu.Lock()
	defer a.mu.Unlock()
	room := ""
	if r := a.data.findRoom(toolRunInfoFrom(ctx).RoomID); r != nil {
		room = r.Name
	}
	ok := toolResultOK(result)
	a.data.ToolLog = append(a.data.ToolLog, toolLogEntry{
		Time: now(), SeatCode: s.Code, SeatName: s.Name, Room: room, Tool: name,
		Arg: truncateRunes(redactToolArg(name, arg), 200), OK: ok,
		DurationMs: duration.Milliseconds(),
	})
	if len(a.data.ToolLog) > maxToolLogEntries {
		a.data.ToolLog = a.data.ToolLog[len(a.data.ToolLog)-maxToolLogEntries:]
	}
	a.logEvent(eventLogEntry{
		Kind: "tool", SeatCode: s.Code, SeatName: s.Name, Room: room,
		Summary: "tool " + name + ": " + truncateRunes(redactToolArg(name, arg), 200),
		OK:      boolPtr(ok), DurationMs: duration.Milliseconds(),
		Detail: map[string]any{"tool": name},
	})
}

func (a *App) runToolInner(ctx context.Context, cfg settings, s seat, name, arg string, code bool) (string, string) {
	// Normalisasi pola OpenCode/oh-my-pi: alias nama tool + argumen JSON
	// terstruktur diterjemahkan ke format posisional lama; argumen JSON yang tidak lengkap mengembalikan pesan error agar model memperbaikinya sendiri.
	var normErr string
	name, arg, normErr = normalizeToolCall(name, arg)
	if normErr != "" {
		return normErr, ""
	}
	if s.toolDisabled(name) {
		return fmt.Sprintf("Tool %s dinonaktifkan untuk kursi ini oleh pemilik.", name), ""
	}
	// Kebijakan per tool (fitur omp 13): deny menolak, prompt meminta
	// persetujuan pemilik (kind "tool") sebelum tool dijalankan.
	if blocked := a.enforceToolPolicy(ctx, cfg, s, name, arg); blocked != "" {
		return blocked, ""
	}
	// Plan mode (fitur omp 12): selama aktif di ruang ini, hanya tool
	// kelas Read yang boleh dipakai.
	if blocked := a.enforcePlanMode(ctx, name, arg); blocked != "" {
		return blocked, ""
	}
	switch name {
	case "web_search":
		return a.toolWebSearch(ctx, arg), ""
	case "fetch_url":
		return a.toolFetchURL(ctx, arg), ""
	case "list_files":
		return a.toolListFiles(), ""
	case "read_file":
		return a.toolReadFile(arg), ""
	case "write_file":
		return a.toolWriteFile(arg), ""
	case "append_file":
		return a.toolAppendFile(arg), ""
	case "edit_file":
		return a.toolEditFile(arg), ""
	case "delete_file":
		return a.toolDeleteFile(ctx, s, arg), ""
	case "download_file":
		return a.toolDownloadFile(ctx, arg), ""
	case "zip_files":
		return a.toolZipFiles(arg), ""
	case "unzip_file":
		return a.toolUnzipFile(arg), ""
	case "file_hash":
		return a.toolFileHash(arg), ""
	case "image_info":
		return a.toolImageInfo(arg), ""
	case "resize_image":
		return a.toolResizeImage(arg), ""
	case "convert_image":
		return a.toolConvertImage(arg), ""
	case "pdf_text":
		return a.toolPDFText(ctx, arg), ""
	case "csv_json":
		return a.toolCSVJSON(arg), ""
	case "generate_image":
		return a.toolGenerateImage(ctx, cfg, s, arg)
	case "memory_save":
		return a.toolMemorySave(s, arg), ""
	case "current_time":
		return toolCurrentTime(), ""
	case "git":
		return a.toolGit(ctx, arg), ""
	case "screenshot_url":
		return a.toolScreenshotURL(ctx, arg)
	case "summarize_url":
		return a.toolSummarizeURL(ctx, arg), ""
	case "pdf_from_markdown":
		return a.toolPDFFromMarkdown(arg), ""
	case "translate_text":
		return a.toolTranslateText(ctx, arg), ""
	case "ocr_image":
		return a.toolOCRImage(ctx, arg), ""
	case "image_caption":
		return a.toolImageCaption(ctx, cfg, s, arg), ""
	case "qr_code":
		return a.toolQRCode(ctx, arg)
	case "rss_feed":
		return a.toolRSSFeed(ctx, arg), ""
	case "youtube_transcript":
		return a.toolYouTubeTranscript(ctx, arg), ""
	case "currency_convert":
		return a.toolCurrencyConvert(ctx, arg), ""
	case "text_to_speech":
		return a.toolTextToSpeech(ctx, arg), ""
	case "http_post":
		return a.toolHTTPPost(ctx, s, arg), ""
	case "password_gen":
		return toolPasswordGen(arg), ""
	case "ask_question":
		return a.toolAskQuestion(ctx, s, arg), ""
	case "spawn_subagent":
		return a.toolSpawnSubagent(ctx, s, arg), ""
	case "check_subagent":
		return a.toolCheckSubagent(arg), ""
	case "wait_subagent":
		return a.toolWaitSubagent(ctx, arg), ""
	case "send_input":
		return a.toolSendInput(ctx, s, arg), ""
	case "browser_open":
		return a.toolBrowserOpen(ctx, arg), ""
	case "browser_screenshot":
		return a.toolBrowserScreenshot(ctx, arg)
	case "browser_links":
		return a.toolBrowserLinks(ctx, arg), ""
	case "execute":
		if !code {
			return "Error: tool coding dimatikan di Pengaturan.", ""
		}
		return a.toolExecute(ctx, cfg, s, arg, code), ""
	case "run_code":
		if !code {
			return "Error: tool coding dimatikan di Pengaturan.", ""
		}
		return a.toolRunCode(ctx, s, arg), ""
	case "run_shell":
		if !code {
			return "Error: tool coding dimatikan di Pengaturan.", ""
		}
		return a.toolRunShell(ctx, s, arg), ""
	case "create_project":
		return a.toolCreateProject(arg), ""
	case "list_tree":
		return a.toolListTree(arg), ""
	case "read_file_lines":
		return a.toolReadFileLines(arg), ""
	case "move_file":
		return a.toolMoveFile(arg), ""
	case "copy_file":
		return a.toolCopyFile(arg), ""
	case "mkdir":
		return a.toolMkdir(arg), ""
	case "search_code":
		return a.toolSearchCode(arg), ""
	case "find_files":
		return a.toolFindFiles(arg), ""
	case "apply_patch":
		return a.toolApplyPatch(arg), ""
	case "edit_many":
		return a.toolEditMany(arg), ""
	case "project_snapshot":
		return a.toolProjectSnapshot(ctx, s, arg), ""
	case "run_build", "run_tests", "run_lint", "format_code":
		if !code {
			return "Error: tool coding dimatikan di Pengaturan.", ""
		}
		switch name {
		case "run_build":
			return a.withSandboxNote(a.toolRunBuild(ctx, arg)), ""
		case "run_tests":
			return a.withSandboxNote(a.toolRunTests(ctx, arg)), ""
		case "run_lint":
			return a.withSandboxNote(a.toolRunLint(ctx, arg)), ""
		default:
			return a.withSandboxNote(a.toolFormatCode(ctx, arg)), ""
		}
	case "run_server", "http_test":
		if !code {
			return "Error: tool coding dimatikan di Pengaturan.", ""
		}
		if name == "http_test" {
			return a.toolHTTPTest(ctx, arg), ""
		}
		return a.toolRunServer(ctx, s, arg), ""
	case "allowlist_shell":
		if !code {
			return "Error: tool coding dimatikan di Pengaturan.", ""
		}
		return a.withSandboxNote(a.toolAllowlistShell(ctx, arg)), ""
	case "git_commit":
		return a.toolGitCommit(ctx, s, arg), ""
	case "git_branch":
		return a.toolGitBranch(ctx, s, arg), ""
	case "git_stash":
		return a.toolGitStash(ctx, s, arg), ""
	case "outline":
		return a.toolOutline(arg), ""
	case "find_references":
		return a.toolFindReferences(arg), ""
	case "dependency_graph":
		return a.toolDependencyGraph(arg), ""
	case "todo_scan":
		return a.toolTodoScan(arg), ""
	case "complexity_report":
		return a.toolComplexityReport(arg), ""
	case "generate_tests":
		return a.toolGenerateTests(arg), ""
	case "export_project":
		return a.toolExportProject(arg), ""
	case "import_project":
		return a.toolImportProject(ctx, s, arg), ""
	case "env_file":
		return a.toolEnvFile(arg), ""
	case "worktree_create":
		return a.toolWorktreeCreate(ctx, arg), ""
	case "worktree_list":
		return a.toolWorktreeList(ctx, arg), ""
	case "worktree_remove":
		return a.toolWorktreeRemove(ctx, s, arg), ""
	case "ast_grep":
		return a.toolASTGrep(ctx, arg), ""
	case "ast_edit":
		return a.toolASTEdit(ctx, s, arg), ""
	case "lsp_definition":
		return a.toolLSPDefinition(ctx, arg), ""
	case "lsp_references":
		return a.toolLSPReferences(ctx, arg), ""
	case "lsp_diagnostics":
		return a.toolLSPDiagnostics(ctx, arg), ""
	case "lsp_rename":
		return a.toolLSPRename(ctx, s, arg), ""
	case "eval":
		if !code {
			return "Error: tool coding dimatikan di Pengaturan.", ""
		}
		return a.toolEval(ctx, s, arg), ""
	case "debug_launch":
		if !code {
			return "Error: tool coding dimatikan di Pengaturan.", ""
		}
		return a.toolDebugLaunch(ctx, arg), ""
	case "debug_breakpoint":
		if !code {
			return "Error: tool coding dimatikan di Pengaturan.", ""
		}
		return a.toolDebugBreakpoint(ctx, arg), ""
	case "debug_step":
		if !code {
			return "Error: tool coding dimatikan di Pengaturan.", ""
		}
		return a.toolDebugStep(ctx, arg), ""
	case "debug_inspect":
		if !code {
			return "Error: tool coding dimatikan di Pengaturan.", ""
		}
		return a.toolDebugInspect(ctx, arg), ""
	case "debug_stop":
		if !code {
			return "Error: tool coding dimatikan di Pengaturan.", ""
		}
		return a.toolDebugStop(ctx, arg), ""
	case "browser_click":
		return a.toolBrowserClick(ctx, arg), ""
	case "browser_type":
		return a.toolBrowserType(ctx, arg), ""
	case "browser_snapshot":
		return a.toolBrowserSnapshot(ctx, arg), ""
	case "browser_tabs":
		return a.toolBrowserTabs(ctx, arg), ""
	case "browser_capture":
		return a.toolBrowserCapture(ctx, arg)
	case "github_read":
		return a.toolGitHubRead(ctx, cfg, arg), ""
	case "github_search":
		return a.toolGitHubSearch(ctx, cfg, arg), ""
	case "github_actions":
		return a.toolGitHubActions(ctx, cfg, arg), ""
	case "github_push":
		return a.toolGitHubPush(ctx, cfg, s, arg), ""
	case "security_scan":
		if !code {
			return "Error: tool coding dimatikan di Pengaturan.", ""
		}
		return a.toolSecurityScan(ctx, arg), ""
	case "hub_message":
		return a.toolHubMessage(ctx, s, arg), ""
	case "hub_inbox":
		return a.toolHubInbox(s), ""
	case "hub_delegate":
		return a.toolHubDelegate(ctx, s, arg), ""
	case "hub_delegation":
		return a.toolHubDelegation(arg), ""
	case "hub_processes":
		return a.toolHubProcesses(), ""
	case "hub_stop":
		return a.toolHubStop(arg), ""
	case "checkpoint":
		return a.toolCheckpoint(ctx, arg), ""
	case "rewind":
		return a.toolRewind(ctx, s, arg), ""
	case "memory_recall":
		return a.toolMemoryRecall(cfg, s, arg), ""
	case "memory_retain":
		return a.toolMemoryRetain(cfg, s, arg), ""
	case "memory_reflect":
		return a.toolMemoryReflect(cfg, s, arg), ""
	case "memory_edit":
		return a.toolMemoryEdit(cfg, arg), ""
	case "learn":
		return a.toolLearn(cfg, s, arg), ""
	case "skill":
		return a.toolSkillLoad(arg), ""
	case "manage_skill":
		return a.toolManageSkill(arg), ""
	case "todo_add":
		return a.toolTodoAdd(ctx, arg), ""
	case "todo_update":
		return a.toolTodoUpdate(ctx, arg), ""
	case "todo_list":
		return a.toolTodoList(ctx), ""
	case "tool_info":
		return a.toolToolInfo(cfg, s, arg, code), ""
	default:
		if strings.HasPrefix(name, "mcp_") {
			return a.runMCPTool(ctx, cfg, s, name, arg), ""
		}
		if tool, ok := a.findCustomTool(name); ok {
			return a.runCustomToolCfg(ctx, cfg, s, tool, arg, code), ""
		}
		return fmt.Sprintf("Tool %q tidak dikenal.", name), ""
	}
}

func toolCurrentTime() string {
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		loc = time.Local
	}
	return time.Now().In(loc).Format("Monday, 2 January 2006 15:04 MST")
}

func (a *App) toolListFiles() string {
	entries, err := os.ReadDir(a.sandboxDir())
	if err != nil {
		return "Folder kerja kosong."
	}
	var lines []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		lines = append(lines, fmt.Sprintf("%s (%d byte)", entry.Name(), info.Size()))
	}
	if len(lines) == 0 {
		return "Folder kerja kosong."
	}
	slices.Sort(lines)
	return truncateToolResult(strings.Join(lines, "\n"))
}

// fileToolTarget menentukan apakah argumen file tool menunjuk file
// proyek (awalan "project:<nama>" atau path mengandung "/") atau file
// folder kerja (nama file saja, perilaku lama).
func fileToolTarget(arg string) (project string, isProject bool, rest string) {
	project, rest = parseProjectArg(arg)
	if strings.HasPrefix(strings.TrimSpace(arg), "project:") {
		return project, true, rest
	}
	first, _, _ := strings.Cut(rest, "\n")
	if strings.Contains(strings.TrimSpace(first), "/") {
		return project, true, rest
	}
	return project, false, rest
}

func (a *App) toolReadFile(arg string) string {
	project, isProject, rest := fileToolTarget(arg)
	lines := splitArgLines(rest)
	if len(lines) == 0 {
		return "Error: path file kosong. Contoh benar: {\"path\":\"main.py\"} atau nama file saja untuk folder kerja."
	}
	if !isProject {
		full, err := a.sandboxPath(lines[0])
		if err != nil {
			return "Error: " + err.Error()
		}
		raw, err := os.ReadFile(full)
		if err != nil {
			return fmt.Sprintf("Error: file %q tidak ditemukan di folder kerja. Daftar isi folder dengan list_files, atau baca file proyek dengan awalan project:<nama>.", lines[0])
		}
		return truncateToolResult(string(raw))
	}
	// Mode proyek: keluaran bernomor baris dengan offset/limit
	// (pola read OpenCode/oh-my-pi), maks 2000 baris per panggilan.
	// Direktori dibaca sebagai daftar entri (pola read OpenCode).
	full, err := a.projectPath(project, lines[0])
	if err != nil {
		return "Error: " + err.Error()
	}
	start, end := 1, 2000
	if len(lines) >= 2 {
		if n, err := strconv.Atoi(lines[1]); err == nil && n != 0 {
			start = n
		}
	}
	if len(lines) >= 3 {
		if n, err := strconv.Atoi(lines[2]); err == nil && (n == -1 || n >= start) {
			end = n
		}
	}
	if info, err := os.Stat(full); err == nil && info.IsDir() {
		entries, err := os.ReadDir(full)
		if err != nil {
			return fmt.Sprintf("Error: direktori %q tidak dapat dibaca.", lines[0])
		}
		names := make([]string, 0, len(entries))
		for _, entry := range entries {
			name := entry.Name()
			if entry.IsDir() {
				name += "/"
			}
			names = append(names, name)
		}
		slices.Sort(names)
		if len(names) == 0 {
			return fmt.Sprintf("Direktori %s (proyek %q) kosong.", lines[0], project)
		}
		lo, hi := windowRange(start, end, len(names))
		header := fmt.Sprintf("Direktori %s (proyek %q) entri %d-%d dari %d:", lines[0], project, lo, hi, len(names))
		result := header + "\n" + strings.Join(names[max(0, lo-1):hi], "\n")
		if hi < len(names) {
			result += fmt.Sprintf("\n…(lanjutkan dengan offset=%d untuk entri berikutnya)", hi+1)
		}
		return truncateToolResult(result)
	}
	raw, err := os.ReadFile(full)
	if err != nil {
		return fmt.Sprintf("Error: file %q tidak ditemukan di proyek %q. Lihat pohon proyek dengan list_tree atau cari file dengan find_files.", lines[0], project)
	}
	if isBinaryContent(raw) {
		return fmt.Sprintf("Error: file %q biner; read_file hanya untuk teks.", lines[0])
	}
	all := strings.Split(string(raw), "\n")
	if start < 0 {
		start = len(all) + start + 1
	}
	if start < 1 {
		start = 1
	}
	if start > len(all) {
		return fmt.Sprintf("Error: offset %d melebihi jumlah baris file (%d).", start, len(all))
	}
	if end == -1 || end > len(all) {
		end = len(all)
	}
	if end-start+1 > 2000 {
		end = start + 1999
	}
	var out []string
	for i := start; i <= end; i++ {
		out = append(out, fmt.Sprintf("%d: %s", i, all[i-1]))
	}
	header := fmt.Sprintf("File %s (proyek %q) baris %d-%d dari %d:", lines[0], project, start, end, len(all))
	result := header + "\n" + strings.Join(out, "\n")
	if end < len(all) {
		result += fmt.Sprintf("\n…(lanjutkan dengan offset=%d untuk baris berikutnya)", end+1)
	}
	return truncateToolResult(result)
}

func (a *App) toolWriteFile(arg string) string {
	project, isProject, rest := fileToolTarget(arg)
	name, content, _ := strings.Cut(rest, "\n")
	name = strings.TrimSpace(name)
	if isProject {
		if len(content) > maxProjectFileBytes {
			return "Error: isi file terlalu besar (maks 1 MB per file proyek)."
		}
		full, err := a.projectPath(project, name)
		if err != nil {
			return "Error: " + err.Error()
		}
		if _, err := a.ensureProject(project); err != nil {
			return "Error: " + err.Error()
		}
		if err := writeProjectFile(full, []byte(content)); err != nil {
			return "Error: gagal menulis file proyek."
		}
		return fmt.Sprintf("File %s tersimpan di proyek %q (%d byte).", name, project, len(content))
	}
	full, err := a.sandboxPath(name)
	if err != nil {
		return "Error: " + err.Error()
	}
	if len(content) > maxSandboxFileBytes {
		return "Error: isi file terlalu besar (maks 100 KB)."
	}
	if err := os.MkdirAll(a.sandboxDir(), 0o755); err != nil {
		return "Error: gagal membuat folder kerja."
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		return "Error: gagal menulis file."
	}
	return fmt.Sprintf("File %s tersimpan (%d byte).", filepath.Base(full), len(content))
}

const browserUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"

var toolHTTPClient = &http.Client{Timeout: 25 * time.Second, CheckRedirect: checkRedirectPublic}

// downloadHTTPClient dipakai unduhan file (batas lebih longgar); var agar
// tes dapat menggantinya dengan transport palsu.
var downloadHTTPClient = &http.Client{Timeout: 60 * time.Second, CheckRedirect: checkRedirectPublic}

func toolGet(ctx context.Context, rawURL string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", browserUserAgent)
	resp, err := toolHTTPClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

var (
	scriptStylePattern = regexp.MustCompile(`(?is)<(script|style)[^>]*>.*?</(script|style)>`)
	tagPattern         = regexp.MustCompile(`(?s)<[^>]+>`)
	spacePattern       = regexp.MustCompile(`[ \t]+`)
	blankLinePattern   = regexp.MustCompile(`\n{3,}`)
)

func htmlToText(raw string) string {
	text := scriptStylePattern.ReplaceAllString(raw, " ")
	text = tagPattern.ReplaceAllString(text, "\n")
	text = html.UnescapeString(text)
	text = spacePattern.ReplaceAllString(text, " ")
	text = blankLinePattern.ReplaceAllString(text, "\n\n")
	return strings.TrimSpace(text)
}

// checkPublicURL menolak URL ke alamat privat/loopback (anti-SSRF).
// Catatan: permintaan keluar lewat proxy egress; pemeriksaan DNS di sini
// memblokir target privat yang jelas sebelum permintaan dibuat.
// lookupIP dapat diganti dalam tes agar jalur sukses tool jaringan bisa
// diuji dengan server lokal tanpa melemahkan penjaga SSRF di produksi.
var lookupIP = func(ctx context.Context, host string) ([]net.IP, error) {
	return net.DefaultResolver.LookupIP(ctx, "ip", host)
}

func checkPublicURL(ctx context.Context, raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return fmt.Errorf("URL harus http/https yang valid")
	}
	host := u.Hostname()
	if host == "" || strings.EqualFold(host, "localhost") {
		return fmt.Errorf("host tidak valid")
	}
	ips, err := lookupIP(ctx, host)
	if err != nil || len(ips) == 0 {
		return fmt.Errorf("host tidak dapat dijangkau")
	}
	for _, ip := range ips {
		if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() {
			return fmt.Errorf("alamat privat tidak diizinkan")
		}
	}
	return nil
}

// checkRedirectPublic memvalidasi setiap hop redirect dengan penjaga
// SSRF yang sama seperti URL awal. Tanpa ini, URL publik yang
// me-redirect ke alamat privat (127.0.0.1, metadata cloud) lolos dari
// pemeriksaan awal karena klien HTTP mengikuti redirect secara diam-diam.
func checkRedirectPublic(req *http.Request, via []*http.Request) error {
	if len(via) >= 5 {
		return fmt.Errorf("terlalu banyak redirect")
	}
	return checkPublicURL(req.Context(), req.URL.String())
}

func (a *App) toolFetchURL(ctx context.Context, raw string) string {
	if err := checkPublicURL(ctx, raw); err != nil {
		return "Error: " + err.Error()
	}
	body, err := toolGet(ctx, strings.TrimSpace(raw))
	if err != nil {
		return "Error: gagal mengambil halaman (" + err.Error() + ")."
	}
	return truncateToolResult(htmlToText(body))
}

var (
	ddgLinkPattern    = regexp.MustCompile(`(?is)<a[^>]+class=['"]result-link['"][^>]+href=['"]([^'"]+)['"][^>]*>(.*?)</a>`)
	ddgSnippetPattern = regexp.MustCompile(`(?is)<td[^>]+class=['"]result-snippet['"][^>]*>(.*?)</td>`)
)

func (a *App) toolWebSearch(ctx context.Context, query string) string {
	query = strings.TrimSpace(query)
	if query == "" {
		return "Error: kata kunci kosong."
	}
	// DuckDuckGo Lite lebih dulu; sebagian IP egress diblokir halaman
	// bot-check (HTTP 202 tanpa hasil) — dalam kasus itu jatuh ke Bing.
	body, err := toolGet(ctx, "https://lite.duckduckgo.com/lite/?q="+url.QueryEscape(query))
	if err == nil && ddgLinkPattern.MatchString(body) {
		return parseDDGResults(body)
	}
	bingBody, bingErr := toolGet(ctx, "https://www.bing.com/search?q="+url.QueryEscape(query))
	if bingErr != nil {
		if err != nil {
			return "Error: pencarian gagal (" + err.Error() + ")."
		}
		return "Tidak ada hasil."
	}
	if results := parseBingResults(bingBody); results != "" {
		return results
	}
	return "Tidak ada hasil."
}

var (
	bingBlockPattern   = regexp.MustCompile(`(?is)<li class="b_algo".*?</li>`)
	bingTitlePattern   = regexp.MustCompile(`(?is)<h2[^>]*>\s*<a[^>]+href="([^"]+)"[^>]*>(.*?)</a>`)
	bingSnippetPattern = regexp.MustCompile(`(?is)<p[^>]*>(.*?)</p>`)
)

// parseBingResults mengubah HTML hasil Bing menjadi daftar bernomor
// (judul, cuplikan, URL tujuan setelah membuka redirect ck/a).
func parseBingResults(body string) string {
	blocks := bingBlockPattern.FindAllString(body, 5)
	if len(blocks) == 0 {
		return ""
	}
	var lines []string
	for _, block := range blocks {
		m := bingTitlePattern.FindStringSubmatch(block)
		if m == nil {
			continue
		}
		title := strings.TrimSpace(htmlToText(m[2]))
		href := html.UnescapeString(m[1])
		if parsed, err := url.Parse(href); err == nil {
			if u := parsed.Query().Get("u"); strings.HasPrefix(u, "a1") {
				// u="a1" tanpa muatan ter-decode menjadi string kosong;
				// jangan hapus href asli dalam kasus itu.
				if decoded, err := base64.RawURLEncoding.DecodeString(u[2:]); err == nil && len(decoded) > 0 {
					href = string(decoded)
				}
			}
		}
		snippet := ""
		if p := bingSnippetPattern.FindStringSubmatch(block); p != nil {
			snippet = strings.TrimSpace(htmlToText(p[1]))
		}
		lines = append(lines, fmt.Sprintf("%d. %s\n%s\n%s", len(lines)+1, title, snippet, href))
	}
	if len(lines) == 0 {
		return ""
	}
	return truncateToolResult(strings.Join(lines, "\n\n"))
}

// parseDDGResults mengubah HTML DuckDuckGo Lite menjadi daftar hasil
// bernomor (judul, cuplikan, URL tujuan setelah membuka redirect uddg).
func parseDDGResults(body string) string {
	links := ddgLinkPattern.FindAllStringSubmatch(body, 5)
	snippets := ddgSnippetPattern.FindAllStringSubmatch(body, 5)
	if len(links) == 0 {
		text := htmlToText(body)
		if text == "" {
			return "Tidak ada hasil."
		}
		return truncateToolResult(text)
	}
	var lines []string
	for i, link := range links {
		title := strings.TrimSpace(htmlToText(link[2]))
		href := html.UnescapeString(link[1])
		if parsed, err := url.Parse(href); err == nil {
			if target := parsed.Query().Get("uddg"); target != "" {
				href = target
			}
		}
		snippet := ""
		if i < len(snippets) {
			snippet = strings.TrimSpace(htmlToText(snippets[i][1]))
		}
		lines = append(lines, fmt.Sprintf("%d. %s\n%s\n%s", i+1, title, snippet, href))
	}
	return truncateToolResult(strings.Join(lines, "\n\n"))
}

// --- Tool coding (run_code) dengan sandbox + persetujuan pemilik ---

const codeTimeout = 10 * time.Second

// approvalTimeout adalah batas menunggu persetujuan pemilik; var agar tes
// dapat memperpendeknya.
var approvalTimeout = 180 * time.Second

// dangerousCodePatterns mendeteksi kode yang memerlukan persetujuan
// pemilik sebelum dijalankan (pola seperti deteksi perintah berbahaya
// pada agent terminal; berbasis pola, bukan jaminan).
var dangerousCodePatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)\brm\s+-[a-z]*[rf]`),
	regexp.MustCompile(`(?i)\b(sudo|su\s+-|doas)\b`),
	regexp.MustCompile(`(?i)\b(curl|wget|nc|netcat|ssh|scp|ftp)\b`),
	regexp.MustCompile(`(?i)\b(socket|urllib|axios|XMLHttpRequest)\b|\b(requests\.|http\.client|fetch\s*\()`),
	regexp.MustCompile(`(?i)\b(os\.system|subprocess|child_process|__import__)\b|\b(exec|eval|compile)\s*\(`),
	regexp.MustCompile(`(?i)(/etc/(passwd|shadow)|muse-secrets|\.ssh|id_rsa|credentials)`),
	regexp.MustCompile(`(?i)\b(shutil\.rmtree|os\.remove|os\.unlink|fs\.rm|unlinkSync|rmdir)\b`),
	regexp.MustCompile(`(?i)\b(chmod|chown|mkfs|dd\s+if=|shutdown|reboot|killall|pkill)\b`),
	regexp.MustCompile(`(?i)\bwhile\s+(True|1)\b|for\s*\(\s*;\s*;`),
	regexp.MustCompile(`(?i)\b(open|readFileSync|createReadStream)\s*\(\s*['"]/`), // baca path absolut
}

func dangerousCode(code string) (string, bool) {
	for _, pattern := range dangerousCodePatterns {
		if match := pattern.FindString(code); match != "" {
			return match, true
		}
	}
	return "", false
}

// approval adalah permintaan persetujuan pemilik untuk tindakan kursi
// yang berisiko: menjalankan kode berbahaya (kind "code"), perintah
// shell (kind "shell"), atau menghapus file (kind "delete"). Detail
// berisi kode/perintah/nama file yang akan dijalankan; Language hanya
// untuk kind "code".
type approval struct {
	ID        string `json:"id"`
	SeatCode  string `json:"seatCode"`
	SeatName  string `json:"seatName"`
	Kind      string `json:"kind"`
	Language  string `json:"language,omitempty"`
	Detail    string `json:"detail"`
	CreatedAt string `json:"createdAt"`
	done      chan bool
}

func (a *App) requestApproval(ctx context.Context, s seat, kind, language, detail string) bool {
	req := &approval{
		ID: uuid(), SeatCode: s.Code, SeatName: s.Name,
		Kind: kind, Language: language, Detail: detail, CreatedAt: now(),
		done: make(chan bool, 1),
	}
	a.approvalMu.Lock()
	if a.approvals == nil {
		a.approvals = map[string]*approval{}
	}
	a.approvals[req.ID] = req
	a.approvalMu.Unlock()
	a.notifyApprovalTelegram(s, req.ID, kind, detail)
	defer func() {
		a.approvalMu.Lock()
		delete(a.approvals, req.ID)
		a.approvalMu.Unlock()
	}()
	select {
	case approved := <-req.done:
		return approved
	case <-time.After(approvalTimeout):
		return false
	case <-ctx.Done():
		return false
	}
}

func (a *App) pendingApprovals() []approval {
	a.approvalMu.Lock()
	defer a.approvalMu.Unlock()
	out := make([]approval, 0, len(a.approvals))
	for _, req := range a.approvals {
		out = append(out, *req)
	}
	slices.SortFunc(out, func(a, b approval) int { return cmp.Compare(a.CreatedAt, b.CreatedAt) })
	return out
}

func (a *App) decideApproval(id string, approved bool) bool {
	a.approvalMu.Lock()
	defer a.approvalMu.Unlock()
	approval, ok := a.approvals[id]
	if !ok {
		return false
	}
	select {
	case approval.done <- approved:
	default:
	}
	verdict := "ditolak"
	if approved {
		verdict = "disetujui"
	}
	a.logEvent(eventLogEntry{
		Kind: "approval", SeatCode: approval.SeatCode, SeatName: approval.SeatName, OK: boolPtr(approved),
		Summary: "persetujuan " + approval.Kind + " untuk " + approval.SeatName + ": " + verdict,
		Detail:  map[string]any{"approvalKind": approval.Kind, "detail": truncateRunes(approval.Detail, 300)},
	})
	return true
}

func (a *App) toolRunCode(ctx context.Context, s seat, arg string) string {
	language, code, found := strings.Cut(arg, "\n")
	language = strings.ToLower(strings.TrimSpace(language))
	if !found || strings.TrimSpace(code) == "" {
		return "Error: format run_code adalah baris pertama bahasa (python/javascript), baris berikutnya kode."
	}
	var ext, interpreter string
	switch language {
	case "python", "py":
		language, ext, interpreter = "python", "py", "python3"
	case "javascript", "js", "node":
		language, ext, interpreter = "javascript", "js", "node"
	default:
		return "Error: bahasa harus python atau javascript."
	}
	if len(code) > maxSandboxFileBytes {
		return "Error: kode terlalu besar (maks 100 KB)."
	}
	if !a.sandboxAvailable() {
		// Mode cadangan tanpa isolasi bwrap: kode berjalan sebagai
		// user server, jadi SEMUA eksekusi memerlukan persetujuan
		// pemilik (pola yang sama dengan run_shell).
		if !a.requestApproval(ctx, s, "code", language, code) {
			return fmt.Sprintf("Kode TIDAK dijalankan: sandbox bubblewrap tidak tersedia di server ini sehingga semua kode memerlukan persetujuan pemilik, dan pemilik menolak atau tidak menyetujui dalam %d detik.", int(approvalTimeout.Seconds()))
		}
	} else if match, dangerous := dangerousCode(code); dangerous {
		if !a.requestApproval(ctx, s, "code", language, code) {
			return fmt.Sprintf("Kode TIDAK dijalankan: terdeteksi pola berbahaya (%q) dan pemilik menolak atau tidak menyetujui dalam %d detik. Tulis ulang kode yang lebih aman atau jelaskan kebutuhanmu.", match, int(approvalTimeout.Seconds()))
		}
	}
	return a.executeCode(ctx, interpreter, ext, code)
}

// executeCode menjalankan kode di sandbox bubblewrap sebagai user nobody:
// filesystem di luar folder kerja tidak terlihat, tanpa jaringan, dengan
// batas CPU/memori/proses lewat cgroup systemd-run --scope.
func (a *App) executeCode(ctx context.Context, interpreter, ext, code string) string {
	return a.executeCodeStdin(ctx, interpreter, ext, code, "")
}

// sandboxBwrapArgs menyusun argumen bubblewrap untuk menjalankan
// interpreter di folder kerja sandbox: filesystem di luar folder kerja
// tidak terlihat, tanpa jaringan, sebagai user nobody.
func sandboxBwrapArgs(dir, interpreter, name string, timeout time.Duration) []string {
	return sandboxBwrapArgsWorkdir(dir, interpreter, name, timeout, "")
}

// sandboxBwrapArgsWorkdir seperti sandboxBwrapArgs, tetapi proses
// dimulai di subfolder subdir di dalam folder kerja (workdir shell
// gaya OpenCode). Subdir kosong = akar folder kerja.
func sandboxBwrapArgsWorkdir(dir, interpreter, name string, timeout time.Duration, subdir string) []string {
	workdir := "/work"
	if subdir != "" {
		workdir = "/work/" + filepath.ToSlash(subdir)
	}
	return []string{
		"--ro-bind", "/usr", "/usr",
		"--ro-bind", "/lib", "/lib",
		"--ro-bind", "/lib64", "/lib64",
		"--ro-bind", "/bin", "/bin",
		"--ro-bind", "/etc/alternatives", "/etc/alternatives",
		"--dev", "/dev",
		"--tmpfs", "/tmp",
		"--bind", dir, "/work",
		"--chdir", workdir,
		"--unshare-user", "--unshare-ipc", "--unshare-net", "--unshare-uts", "--unshare-cgroup",
		"--die-with-parent",
		"--uid", "65534", "--gid", "65534",
		"--clearenv", "--setenv", "PATH", "/usr/bin:/bin",
		"timeout", fmt.Sprint(int(timeout.Seconds())), interpreter, name,
	}
}

// formatCodeOutput memformat hasil eksekusi kode (jalur bwrap maupun
// mode cadangan) menjadi teks hasil tool.
func formatCodeOutput(out []byte, err error, timedOut bool, note string) string {
	text := strings.TrimSpace(string(out))
	if err != nil {
		if timedOut {
			return truncateToolResult("Error: kode melebihi batas waktu.\n" + text + note)
		}
		if text == "" {
			text = err.Error()
		}
		return truncateToolResult("Kode selesai dengan error:\n" + text + note)
	}
	if text == "" {
		text = "(tidak ada output)"
	}
	return truncateToolResult(text + note)
}

// executeCodeDirectTimeout menjalankan kode langsung tanpa bubblewrap (mode
// cadangan saat user namespace tidak tersedia): direktori kerja folder
// sandbox, env minimal, batas waktu yang dapat diatur pemanggil (timeout
// shell gaya OpenCode / bash oh-my-pi), dan batas cgroup lewat
// systemd-run --scope bila tersedia.
func (a *App) executeCodeDirectTimeout(ctx context.Context, dir, name, interpreter, stdin string, timeout time.Duration) string {
	runCtx, cancel := context.WithTimeout(ctx, timeout+15*time.Second)
	defer cancel()

	argv := []string{"timeout", fmt.Sprint(int(timeout.Seconds())), interpreter, name}
	scopeArgs := append([]string{"--quiet", "--scope", "-p", "MemoryMax=256M", "-p", "TasksMax=64", "-p", "CPUQuota=50%"}, argv...)
	cmd := exec.CommandContext(runCtx, "systemd-run", scopeArgs...)
	cmd.Dir = dir
	cmd.Env = directCodeEnv(dir)
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	out, err := cmd.CombinedOutput()
	if err != nil && systemdRunUnavailable(out) {
		// systemd-run tidak tersedia: jalankan langsung.
		cmd = exec.CommandContext(runCtx, argv[0], argv[1:]...)
		cmd.Dir = dir
		cmd.Env = directCodeEnv(dir)
		if stdin != "" {
			cmd.Stdin = strings.NewReader(stdin)
		}
		out, err = cmd.CombinedOutput()
	}
	return formatCodeOutput(out, err, runCtx.Err() == context.DeadlineExceeded, a.sandboxNote())
}

// systemdRunUnavailable melaporkan apakah keluaran gabungan menunjukkan
// systemd-run gagal memulai scope (perintahnya sendiri tidak pernah
// berjalan), sehingga aman mengulang perintah tanpa systemd-run. Hanya
// pesan kegagalan khas systemd-run yang dikenali; keluaran program yang
// sekadar memuat frasa "Failed to" tidak boleh memicu eksekusi ulang.
func systemdRunUnavailable(out []byte) bool {
	text := strings.TrimSpace(string(out))
	for _, marker := range []string{
		"Failed to connect to bus",
		"Failed to start transient scope",
		"Failed to start unit",
		"Failed to create control group",
		"Failed to set unit properties",
		"Failed to allocate",
	} {
		if strings.HasPrefix(text, marker) {
			return true
		}
	}
	return false
}

// executeCodeStdin seperti executeCode, tetapi memberi stdin ke proses
// (dipakai tool kustom javascript, fitur 23).
func (a *App) executeCodeStdin(ctx context.Context, interpreter, ext, code, stdin string) string {
	return a.executeCodeStdinOpts(ctx, interpreter, ext, code, stdin, codeTimeout, "")
}

// executeCodeStdinOpts seperti executeCodeStdin dengan batas waktu
// dan subfolder kerja yang dapat diatur (timeout/workdir shell gaya
// OpenCode / bash oh-my-pi). Subdir selalu di dalam folder sandbox.
func (a *App) executeCodeStdinOpts(ctx context.Context, interpreter, ext, code, stdin string, timeout time.Duration, subdir string) string {
	dir := a.sandboxDir()
	if err := os.MkdirAll(dir, 0o777); err != nil {
		return "Error: gagal membuat folder kerja."
	}
	workDir := dir
	if subdir != "" {
		workDir = filepath.Join(dir, subdir)
		if err := os.MkdirAll(workDir, 0o777); err != nil {
			return "Error: gagal membuat folder kerja."
		}
		_ = os.Chmod(workDir, 0o777)
	}
	name := "run-" + uuid() + "." + ext
	full := filepath.Join(workDir, name)
	if err := os.WriteFile(full, []byte(code), 0o644); err != nil {
		return "Error: gagal menulis berkas kode."
	}
	defer os.Remove(full)

	if !a.sandboxAvailable() {
		return a.executeCodeDirectTimeout(ctx, workDir, name, interpreter, stdin, timeout)
	}

	bwrapArgs := sandboxBwrapArgsWorkdir(dir, interpreter, name, timeout, subdir)
	runCtx, cancel := context.WithTimeout(ctx, timeout+15*time.Second)
	defer cancel()

	args := append([]string{"--quiet", "--scope", "-p", "MemoryMax=256M", "-p", "TasksMax=64", "-p", "CPUQuota=50%", "bwrap"}, bwrapArgs...)
	cmd := exec.CommandContext(runCtx, "systemd-run", args...)
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	out, err := cmd.CombinedOutput()
	if err != nil && systemdRunUnavailable(out) {
		// systemd-run tidak tersedia di lingkungan ini: jalankan bwrap langsung.
		cmd = exec.CommandContext(runCtx, "bwrap", bwrapArgs...)
		if stdin != "" {
			cmd.Stdin = strings.NewReader(stdin)
		}
		out, err = cmd.CombinedOutput()
	}
	return formatCodeOutput(out, err, runCtx.Err() == context.DeadlineExceeded, "")
}

// --- Tool tambahan: edit/append/delete/download file, shell, gambar, memori ---

func (a *App) toolAppendFile(arg string) string {
	project, isProject, rest := fileToolTarget(arg)
	name, content, _ := strings.Cut(rest, "\n")
	name = strings.TrimSpace(name)
	if isProject {
		full, err := a.projectPath(project, name)
		if err != nil {
			return "Error: " + err.Error()
		}
		if _, err := a.ensureProject(project); err != nil {
			return "Error: " + err.Error()
		}
		existing, _ := os.ReadFile(full)
		if len(existing)+len(content) > maxProjectFileBytes {
			return "Error: isi file akan melebihi batas 1 MB per file proyek."
		}
		if err := writeProjectFile(full, append(existing, content...)); err != nil {
			return "Error: gagal menulis file proyek."
		}
		return fmt.Sprintf("Teks ditambahkan ke %s di proyek %q (sekarang %d byte).", name, project, len(existing)+len(content))
	}
	full, err := a.sandboxPath(name)
	if err != nil {
		return "Error: " + err.Error()
	}
	if err := os.MkdirAll(a.sandboxDir(), 0o755); err != nil {
		return "Error: gagal membuat folder kerja."
	}
	existing, _ := os.ReadFile(full)
	if len(existing)+len(content) > maxSandboxFileBytes {
		return "Error: isi file akan melebihi batas 100 KB."
	}
	file, err := os.OpenFile(full, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return "Error: gagal membuka file."
	}
	defer file.Close()
	if _, err := file.WriteString(content); err != nil {
		return "Error: gagal menulis file."
	}
	return fmt.Sprintf("Teks ditambahkan ke %s (sekarang %d byte).", filepath.Base(full), len(existing)+len(content))
}

// editLineReplacer menormalkan kutip melengkung, tanda hubung, dan
// spasi Unicode ke bentuk ASCII untuk pencocokan fuzzy edit_file
// (pola Pi/oh-my-pi). Dibangun sekali di level paket: applyTextEdit
// memanggilnya per baris.
var editLineReplacer = strings.NewReplacer(
	"\u201c", "\"", "\u201d", "\"", "\u2018", "'", "\u2019", "'",
	"\u2013", "-", "\u2014", "-", "\u2212", "-",
	"\u00a0", " ", "\u2009", " ", "\u202f", " ",
)

// normalizeEditLine menormalkan satu baris untuk pencocokan fuzzy
// edit: spasi akhir baris dibuang, tanda kutip melengkung dan dash
// Unicode disamakan dengan ASCII.
func normalizeEditLine(line string) string {
	return editLineReplacer.Replace(strings.TrimRight(line, " \t\r"))
}

// applyTextEdit mengganti oldText dengan newText di content mengikuti
// pola edit OpenCode/Pi: cocok persis lebih dulu; bila tidak ada, coba
// pencocokan per baris yang dinormalkan; oldText harus unik kecuali
// replaceAll. Mengembalikan isi baru, jumlah penggantian, dan pesan
// error yang mengarahkan perbaikan (kosong = sukses).
//
// Akhir baris file dipertahankan (pola OpenCode): bila file memakai
// CRLF, pencocokan dilakukan pada tampilan LF lalu hasil dikembalikan
// ke CRLF. Bila oldText tidak ditemukan, pesan error menyertakan
// petunjuk "sudah diterapkan" (newText sudah ada di file) atau baris
// terdekat di file agar model bisa memperbaiki oldString-nya.
func applyTextEdit(content, oldText, newText string, replaceAll bool) (string, int, string) {
	crlf := strings.Contains(content, "\r\n") && !strings.Contains(oldText, "\r\n")
	work := content
	if crlf {
		work = strings.ReplaceAll(content, "\r\n", "\n")
	}
	updated, count, errMsg := applyTextEditLF(work, oldText, newText, replaceAll)
	if errMsg != "" {
		if strings.Contains(errMsg, "tidak ditemukan") {
			errMsg += editNotFoundHint(work, oldText, newText)
		}
		return "", 0, errMsg
	}
	if crlf {
		updated = strings.ReplaceAll(updated, "\n", "\r\n")
	}
	return updated, count, ""
}

// editNotFoundHint menyusun petunjuk tambahan untuk edit yang gagal
// karena oldString tidak ditemukan (pola OpenCode): bila newString
// sudah ada di file, edit mungkin sudah diterapkan; selain itu
// tampilkan baris-baris terdekat dengan baris pertama oldString.
func editNotFoundHint(content, oldText, newText string) string {
	if newText != "" && strings.Contains(content, newText) {
		return " newString sudah ada di file, jadi edit ini mungkin sudah diterapkan."
	}
	firstOld := normalizeEditLine(strings.Split(strings.Trim(oldText, "\n"), "\n")[0])
	if firstOld == "" {
		return ""
	}
	lines := strings.Split(content, "\n")
	best, bestScore := -1, 0.0
	for i, line := range lines {
		norm := normalizeEditLine(line)
		if norm == "" {
			continue
		}
		// Skor: rasio awalan bersama terhadap baris terpanjang.
		common := 0
		for common < len(norm) && common < len(firstOld) && norm[common] == firstOld[common] {
			common++
		}
		score := float64(common) / float64(max(len(norm), len(firstOld)))
		if score > bestScore {
			best, bestScore = i, score
		}
	}
	if best < 0 || bestScore < 0.4 {
		return ""
	}
	start := max(0, best-2)
	end := min(len(lines), best+10)
	var shown []string
	for i := start; i < end && len(shown) < 12; i++ {
		shown = append(shown, fmt.Sprintf("%d: %s", i+1, truncateRunes(lines[i], 200)))
	}
	return " Baris terdekat di file:\n" + strings.Join(shown, "\n")
}

func applyTextEditLF(content, oldText, newText string, replaceAll bool) (string, int, string) {
	if oldText == "" {
		return "", 0, "teks lama (oldString) kosong"
	}
	if oldText == newText {
		return "", 0, "oldString dan newString sama; tidak ada perubahan"
	}
	count := strings.Count(content, oldText)
	if count > 0 {
		if count > 1 && !replaceAll {
			return "", 0, fmt.Sprintf("oldString ditemukan %d kali sehingga ambigu; tambahkan konteks unik di sekitarnya agar cocok tepat satu kali, atau kirim replaceAll:true untuk mengganti semuanya", count)
		}
		if replaceAll {
			return strings.ReplaceAll(content, oldText, newText), count, ""
		}
		return strings.Replace(content, oldText, newText, 1), 1, ""
	}
	// Pencocokan fuzzy per baris.
	contentLines := strings.Split(content, "\n")
	oldLines := strings.Split(strings.Trim(oldText, "\n"), "\n")
	normOld := make([]string, len(oldLines))
	for i, l := range oldLines {
		normOld[i] = normalizeEditLine(l)
	}
	var starts []int
	for i := 0; i+len(normOld) <= len(contentLines); i++ {
		match := true
		for j := range normOld {
			if normalizeEditLine(contentLines[i+j]) != normOld[j] {
				match = false
				break
			}
		}
		if match {
			starts = append(starts, i)
		}
	}
	if len(starts) == 0 {
		return "", 0, "oldString tidak ditemukan di file; baca dulu isi file dengan read_file lalu salin teks persisnya (termasuk indentasi) sebagai oldString"
	}
	if len(starts) > 1 && !replaceAll {
		return "", 0, fmt.Sprintf("oldString cocok di %d tempat (sesudah normalisasi spasi/kutip) sehingga ambigu; tambahkan konteks unik atau kirim replaceAll:true", len(starts))
	}
	newLines := strings.Split(newText, "\n")
	// Terapkan dari belakang agar indeks awal tidak bergeser.
	for k := len(starts) - 1; k >= 0; k-- {
		s := starts[k]
		merged := make([]string, 0, len(contentLines)-len(normOld)+len(newLines))
		merged = append(merged, contentLines[:s]...)
		merged = append(merged, newLines...)
		merged = append(merged, contentLines[s+len(normOld):]...)
		contentLines = merged
	}
	return strings.Join(contentLines, "\n"), len(starts), ""
}

func (a *App) toolEditFile(arg string) string {
	project, isProject, rest := fileToolTarget(arg)
	name, body, found := strings.Cut(rest, "\n")
	if !found {
		return "Error: format edit_file tidak lengkap. Contoh benar (JSON): {\"path\":\"main.py\",\"oldString\":\"teks lama\",\"newString\":\"teks baru\"}. Bentuk posisional: baris pertama path, lalu <<<OLD>>>, teks lama, <<<NEW>>>, teks baru."
	}
	name = strings.TrimSpace(name)
	replaceAll := false
	if strings.HasPrefix(strings.TrimSpace(body), "<<<REPLACE_ALL>>>") {
		replaceAll = true
		body = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(body), "<<<REPLACE_ALL>>>"))
	}
	oldPart, newPart, found := strings.Cut(body, "<<<NEW>>>")
	if !found {
		return "Error: penanda <<<NEW>>> tidak ditemukan. Contoh benar (JSON): {\"path\":\"main.py\",\"oldString\":\"teks lama\",\"newString\":\"teks baru\"}."
	}
	oldText := strings.TrimPrefix(strings.TrimSpace(oldPart), "<<<OLD>>>")
	oldText = strings.Trim(oldText, "\n")
	newText := strings.Trim(newPart, "\n")
	if oldText == "" {
		return "Error: teks lama (oldString) kosong. Contoh benar (JSON): {\"path\":\"main.py\",\"oldString\":\"teks lama\",\"newString\":\"teks baru\"}."
	}
	var full string
	var err error
	limit := maxSandboxFileBytes
	if isProject {
		full, err = a.projectPath(project, name)
		limit = maxProjectFileBytes
	} else {
		full, err = a.sandboxPath(name)
	}
	if err != nil {
		return "Error: " + err.Error()
	}
	raw, err := os.ReadFile(full)
	if err != nil {
		if isProject {
			return fmt.Sprintf("Error: file %q tidak ditemukan di proyek %q. Lihat pohon proyek dengan list_tree.", name, project)
		}
		return fmt.Sprintf("Error: file %q tidak ditemukan di folder kerja. Daftar isi folder dengan list_files.", name)
	}
	updated, count, errMsg := applyTextEdit(string(raw), oldText, newText, replaceAll)
	if errMsg != "" {
		return "Error: " + errMsg + "."
	}
	if len(updated) > limit {
		return fmt.Sprintf("Error: isi file akan melebihi batas %d KB.", limit/1024)
	}
	if isProject {
		if err := writeProjectFile(full, []byte(updated)); err != nil {
			return "Error: gagal menulis file proyek."
		}
		return fmt.Sprintf("File %s di proyek %q diubah (%d penggantian, sekarang %d byte).", name, project, count, len(updated))
	}
	if err := os.WriteFile(full, []byte(updated), 0o644); err != nil {
		return "Error: gagal menulis file."
	}
	return fmt.Sprintf("File %s diubah (%d penggantian, sekarang %d byte).", filepath.Base(full), count, len(updated))
}

func (a *App) toolDeleteFile(ctx context.Context, s seat, arg string) string {
	full, err := a.sandboxPath(arg)
	if err != nil {
		return "Error: " + err.Error()
	}
	if _, err := os.Stat(full); err != nil {
		return "Error: file tidak ditemukan."
	}
	if !a.requestApproval(ctx, s, "delete", "", filepath.Base(full)) {
		return fmt.Sprintf("File TIDAK dihapus: pemilik menolak atau tidak menyetujui dalam %d detik.", int(approvalTimeout.Seconds()))
	}
	if err := os.Remove(full); err != nil {
		return "Error: gagal menghapus file."
	}
	return fmt.Sprintf("File %s terhapus.", filepath.Base(full))
}

const maxDownloadBytes = 10 * 1024 * 1024

func (a *App) toolDownloadFile(ctx context.Context, arg string) string {
	rawURL, name, _ := strings.Cut(arg, "\n")
	rawURL = strings.TrimSpace(rawURL)
	name = strings.TrimSpace(name)
	if err := checkPublicURL(ctx, rawURL); err != nil {
		return "Error: " + err.Error()
	}
	if name == "" {
		parsed, err := url.Parse(rawURL)
		if err != nil {
			return "Error: URL tidak valid."
		}
		name = path.Base(parsed.Path)
	}
	return a.downloadToSandbox(ctx, rawURL, name)
}

func (a *App) downloadToSandbox(ctx context.Context, rawURL, name string) string {
	full, err := a.sandboxPath(name)
	if err != nil {
		return "Error: nama file tujuan tidak valid; tentukan nama file di baris kedua."
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "Error: URL tidak valid."
	}
	req.Header.Set("User-Agent", browserUserAgent)
	resp, err := downloadHTTPClient.Do(req)
	if err != nil {
		return "Error: unduhan gagal: " + err.Error()
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Sprintf("Error: unduhan gagal (HTTP %d).", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxDownloadBytes+1))
	if err != nil {
		return "Error: unduhan gagal: " + err.Error()
	}
	if len(raw) > maxDownloadBytes {
		return "Error: file melebihi batas 10 MB."
	}
	if err := os.MkdirAll(a.sandboxDir(), 0o755); err != nil {
		return "Error: gagal membuat folder kerja."
	}
	if err := os.WriteFile(full, raw, 0o644); err != nil {
		return "Error: gagal menyimpan file."
	}
	return fmt.Sprintf("File %s terunduh (%d byte).", filepath.Base(full), len(raw))
}

// parseShellDirectives memisahkan baris direktif awalan run_shell
// ("project:<nama>" diabaikan — shell selalu di folder sandbox,
// "timeout:<detik>", "workdir:<subfolder>") dari perintahnya. Gaya
// parameter shell OpenCode / bash oh-my-pi.
func parseShellDirectives(arg string) (command string, timeoutSec int, workdir string) {
	timeoutSec = 120
	rest := arg
	for {
		first, remainder, found := strings.Cut(rest, "\n")
		line := strings.TrimSpace(first)
		switch {
		case strings.HasPrefix(line, "project:"):
		case strings.HasPrefix(line, "timeout:"):
			if n, err := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(line, "timeout:"))); err == nil {
				timeoutSec = n
			}
		case strings.HasPrefix(line, "workdir:"):
			workdir = strings.TrimSpace(strings.TrimPrefix(line, "workdir:"))
		default:
			return rest, timeoutSec, workdir
		}
		if !found {
			return "", timeoutSec, workdir
		}
		rest = remainder
	}
}

// clampShellTimeout membatasi timeout shell ke 1-600 detik; nilai
// <= 0 memakai bawaan 120 detik (tidak pernah tanpa batas, demi
// keamanan sandbox — berbeda dari oh-my-pi yang mengizinkan 0 =
// tanpa deadline).
func clampShellTimeout(sec int) time.Duration {
	if sec <= 0 {
		sec = 120
	}
	if sec > 600 {
		sec = 600
	}
	return time.Duration(sec) * time.Second
}

// cleanShellWorkdir memvalidasi workdir shell: harus path relatif
// yang tetap di dalam folder sandbox. Mengembalikan "" untuk akar.
func cleanShellWorkdir(workdir string) (string, error) {
	workdir = strings.TrimSpace(workdir)
	if workdir == "" || workdir == "." {
		return "", nil
	}
	if filepath.IsAbs(workdir) || strings.HasPrefix(workdir, "/") || strings.HasPrefix(workdir, "\\") {
		return "", fmt.Errorf("workdir harus relatif terhadap folder kerja sandbox")
	}
	clean := filepath.Clean(workdir)
	if clean == ".." || strings.HasPrefix(clean, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("workdir keluar dari folder kerja sandbox")
	}
	return clean, nil
}

func (a *App) toolRunShell(ctx context.Context, s seat, arg string) string {
	command, timeoutSec, workdirRaw := parseShellDirectives(arg)
	command = strings.TrimSpace(command)
	if command == "" {
		return "Error: perintah shell kosong."
	}
	if len(command) > maxSandboxFileBytes {
		return "Error: perintah terlalu besar (maks 100 KB)."
	}
	workdir, err := cleanShellWorkdir(workdirRaw)
	if err != nil {
		return "Error: " + err.Error() + "."
	}
	if blocked := a.shellApprovalBlocked(ctx, a.settingsSnapshot(), s, command, "Perintah"); blocked != "" {
		return blocked
	}
	return a.executeCodeStdinOpts(ctx, "sh", "sh", command+"\n", "", clampShellTimeout(timeoutSec), workdir)
}

func (a *App) toolGenerateImage(ctx context.Context, cfg settings, s seat, arg string) (string, string) {
	prompt := strings.TrimSpace(arg)
	if prompt == "" {
		return "Error: deskripsi gambar kosong.", ""
	}
	image, err := a.generateImage(ctx, cfg, s, prompt)
	if err != nil {
		return "Error: pembuatan gambar gagal: " + err.Error(), ""
	}
	return "Gambar berhasil dibuat dan terlampir pada balasanmu. Sampaikan kepada pengguna bahwa gambarnya sudah jadi.", image
}

const maxSeatMemoryChars = 4000

func (a *App) toolMemorySave(s seat, arg string) string {
	note := strings.TrimSpace(arg)
	if note == "" {
		return "Error: catatan kosong."
	}
	if len(note) > 500 {
		note = note[:500]
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	seat := a.data.findSeat(s.Code)
	if seat == nil {
		return "Error: kursi tidak ditemukan."
	}
	entry := "- " + note
	if seat.Memory != "" {
		seat.Memory += "\n"
	}
	seat.Memory += entry
	// Bila melebihi batas, buang catatan tertua (baris teratas).
	for len(seat.Memory) > maxSeatMemoryChars {
		_, rest, found := strings.Cut(seat.Memory, "\n")
		if !found {
			seat.Memory = seat.Memory[len(seat.Memory)-maxSeatMemoryChars:]
			break
		}
		seat.Memory = rest
	}
	if err := a.saveLocked(); err != nil {
		return "Error: gagal menyimpan memori."
	}
	return "Catatan tersimpan ke memorimu."
}
