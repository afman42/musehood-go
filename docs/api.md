# API & Pekerja Muse

Bagian dari dokumentasi [Musehood Go](../README.md): protokol antrean pekerja Muse dan referensi endpoint HTTP.

## Pekerja Muse

Aplikasi terhubung ke model Muse melalui pekerja eksternal. Muse memakai antrean file untuk `chat`, `summary`, dan `progress`. Fallback gambar memakai antrean yang sama dengan `seat: "M03"` dan `kind: "image"`.

Permintaan ditulis ke `queue/requests/<id>.json`. Bentuknya sebagai berikut.

```json
{
  "id": "uuid",
  "seat": "MUSE",
  "kind": "chat",
  "prompt": "System prompt dan permintaan pemilik",
  "context": {"group": "Musehood", "owner": "Arman", "activeTask": null, "messages": [], "task": "Permintaan pemilik"},
  "createdAt": "2026-11-21T12:00:00.000Z"
}
```

Pekerja bisa menulis `queue/responses/<id>.json` berisi `{ "text": "jawaban model Muse" }`. Gunakan file sementara dan rename atomik. Pekerja juga bisa membaca `GET /api/queue/muse` dan mengirim hasil ke `POST /api/queue/muse/<id>`. Kirim `{ "error": "rincian kegagalan" }` jika model gagal. Untuk gambar, taruh PNG/JPEG/GIF/WebP di direktori `images/` runtime dan kirim `imageUrl` seperti `/images/hasil.png`. URL HTTP(S) atau data URL raster dapat disalin ke penyimpanan gambar lokal.

Backend memeriksa file setiap 750 ms. Selama menunggu, chat menampilkan indikator mengetik. Setelah 10 menit, status berubah menjadi **Muse belum menjawab — antrean masih menunggu**. Respons yang tiba kemudian tetap masuk ke chat. Job yang menunggu Muse memakai ID antrean yang sama setelah restart.

## API

| Metode | Endpoint | Kontrak |
| --- | --- | --- |
| GET | `/api/state` | State grup, kursi, pengaturan termask, pesan ruang aktif, kehadiran, jobs, tugas aktif, provider, ruang, preset, statistik, `pendingApprovals` |
| POST | `/api/message` | `{text}` dan respons 202 `{jobId,status,messages,queue}`; opsional `replyTo`, `imageUrl`, `attachment` |
| POST | `/api/message/{id}/edit` | Ubah teks pesan |
| POST | `/api/message/{id}/delete` | Hapus pesan |
| POST | `/api/message/{id}/react` | Beri reaksi pada pesan |
| POST | `/api/message/{id}/pin` | Sematkan/lepas sematan pesan |
| POST | `/api/message/{id}/regenerate` | Jalankan ulang balasan kursi (202 `{jobId}`; pesan pemilik: 403) |
| GET/POST | `/api/scheduled` | Daftar pesan terjadwal; buat jadwal (sekali/harian/mingguan/interval) |
| POST/DELETE | `/api/scheduled/{id}` | Ubah/hapus jadwal |
| GET/POST | `/api/templates` | Daftar template diskusi; buat template `{name,seats,instruction}` |
| POST/DELETE | `/api/templates/{id}` | Ubah/hapus template |
| POST | `/api/rooms/{id}/summarize` | Ringkas ruang (202; 409 bila ringkasan sedang berjalan) |
| POST | `/api/upload-file` | Multipart field `file`, maksimal 10 MB, respons `{url,name,size,mime}` |
| POST | `/api/upload-image` | Multipart gambar untuk pesan |
| POST | `/api/seats` | `{name,role,model}` → 201 kursi custom baru |
| DELETE | `/api/seats/{code}` | Hapus kursi custom → `{ok:true}` (kursi bawaan: 400) |
| GET/POST | `/api/rooms` | Daftar ruang; buat ruang `{name, seatCodes?}` |
| POST | `/api/rooms/{id}` | Ubah ruang |
| DELETE | `/api/rooms/{id}` | Hapus ruang |
| POST | `/api/rooms/{id}/activate` | Jadikan ruang aktif |
| GET/POST | `/api/presets` | Daftar preset; simpan preset `{name}` |
| POST | `/api/presets/{id}/apply` | Terapkan preset |
| DELETE | `/api/presets/{id}` | Hapus preset |
| GET/POST | `/api/providers` | Daftar provider (tanpa key); tambah provider |
| POST/DELETE | `/api/providers/{id}` | Ubah/hapus provider |
| POST | `/api/providers/{id}/activate` | Jadikan provider aktif |
| GET | `/api/providers/{id}/models` | Daftar model provider |
| POST | `/api/providers/{id}/test-models` | Tes sampai 10 model; error gateway asli ditampilkan apa adanya (dipotong 300 karakter) |
| POST | `/api/approvals/{id}` | `{approved}` untuk persetujuan tool berisiko |
| POST | `/api/questions/{id}` | `{answer}` untuk menjawab pertanyaan kursi (`ask_question`) |
| GET/POST | `/api/mcp-servers` | Daftar server MCP (nilai env/header tidak ditampilkan) / tambah-ubah server (lokal stdio: `command`/`args`/`env`/`cwd`; remote streamable HTTP: `url`/`headers`; `disabled`, `timeoutSec`) |
| POST | `/api/mcp-servers/{name}/delete` | Hapus server MCP |
| POST | `/api/vote` | Voting jawaban terbaik diskusi terakhir |
| GET | `/api/stats` | Statistik pemakaian per kursi/model |
| GET | `/api/search?q=…` | Pencarian lintas ruang; filter `seat`, `room`, `from`, `to`, `hasImage=1` |
| GET | `/api/skills` | Daftar skill yang tersedia (nama, deskripsi, sumber: lokal/skills.sh/claude) |
| GET | `/api/tools` | `{tools, builtin, mcp, sandbox}` — tool kustom dari folder `tools/`, daftar tool bawaan, tool MCP terekspos (termasuk `annotations` tool dari server bila ada — `readOnlyHint`/`destructiveHint` menentukan perlu tidaknya persetujuan), dan status sandbox eksekusi kode (`sandbox.available`, `sandbox.mode`: `bubblewrap` atau `fallback`, `sandbox.reason`) |
| GET | `/api/backup` | Unduh cadangan (API key dikosongkan) |
| POST | `/api/restore` | Pulihkan cadangan (maks 32 MB, key lama dipertahankan) |
| GET | `/api/export` | Ekspor chat (JSON/Markdown/HTML/PDF, sadar ruang; parameter pencarian = ekspor per topik) |
| POST | `/api/progress` | Respons 202 seperti pesan. HTTP 409 bila belum ada tugas |
| POST | `/api/settings` | Patch `{owner,group,seats,settings}` dan state terbaru |
| POST | `/api/test-connection` | `{models,seats,testedAt}` dari gateway tersimpan |
| POST | `/api/test-model` | Tes satu model pada provider aktif |
| POST | `/api/clear` | `{ok:true}` |
| GET | `/api/queue/muse` | `{requests:[…]}` |
| POST | `/api/queue/muse/:id` | `{text,imageUrl?}` atau `{error}` |
| POST | `/api/upload-avatar` | Multipart dengan `target` dan `avatar`, raster maksimal 2 MB |
| POST | `/api/login` / `/api/logout` / `/api/lock` / `/api/pin` | Login PIN (respons membawa `pageSession` untuk header `X-Page-Session`; SSE memakai `?ps=`), keluar/kunci, atur/ubah PIN |
| GET | `/api/personas` | Daftar persona preset kursi |
| POST | `/api/seats/{code}/persona` / `/clone` | Terapkan persona; kloning kursi |
| POST | `/api/rooms/{id}/archive` | Arsipkan/pulihkan ruang |
| POST | `/api/message/{id}/rerun` / `/fork` / `/branch` / `/tags` | Ulangi dari pesan pemilik; fork ke ruang baru; cabang; tag pesan |
| POST | `/api/message/{id}/rate` | Beri rating 👍/👎 pada balasan kursi |
| POST/DELETE | `/api/rooms/{id}/participants` (+ `/remove`) | Kelola peserta ruang multi-pengguna |
| POST/GET/DELETE | `/api/rooms/{id}/documents` | Unggah/daftar/hapus dokumen RAG per ruang (multipart, maks 5 MB) |
| GET | `/api/roles` | Daftar preset peran kursi |
| POST | `/api/abtest` (+ `/pick`) | Uji A/B dua model/kursi; pilih pemenang |
| GET/POST/DELETE | `/api/chains` (+ `/run`) | Rantai prompt: daftar/buat/hapus; jalankan rantai |
| GET/POST | `/api/ollama/detect` / `/api/ollama/add` | Deteksi server Ollama lokal/LAN; tambahkan sebagai provider |
| POST | `/api/debate` | Debat dua kursi (pro/kontra/rebuttal/kesimpulan) |
| GET | `/api/export?message=…` | Ekspor satu diskusi (format: html/json/md/pdf; tanpa `message` = ekspor per topik/ruang dengan filter pencarian) |
| POST | `/api/git/push` | Push HEAD proyek ke origin dari panel Git (persetujuan pemilik) |
| GET | `/api/tool-log` | Log audit pemakaian tool (filter `?seat=`, `?tool=`, `?limit=`) |
| GET | `/api/event-log` | Log proses dari file JSONL di folder `logs/` direktori data: semua proses (tool, kursi, provider + reconnect, pesan, jadwal, Telegram, Git, persetujuan, backup, sistem), terbaru dulu (filter `?kind=`, `?seat=`, `?limit=` maks 1.000). Saklar: pengaturan `eventLogEnabled` (bawaan aktif) |
| GET | `/api/git/projects` `/api/git/status` `/api/git/diff` `/api/git/log` | Panel Git: daftar proyek; status file berubah; diff per file; log commit |
| POST | `/api/git/stage` `/api/git/commit` | Panel Git: stage file terpilih; commit dengan pesan (menunggu persetujuan pemilik) |
| GET | `/healthz` | Cek kesehatan publik untuk monitoring eksternal (hanya status + versi, tanpa PIN) |
| POST | `/api/skills/install` | Pasang skill dari URL SKILL.md, repo git, atau arsip .zip/.tar/.tar.gz |
| POST | `/api/providers/{id}/health` / `/latency-test` | Cek kesehatan provider; uji latency berperingkat |
| POST | `/api/external/message` | Pesan masuk via API eksternal (header `Authorization: Bearer <token>`) |
| POST | `/api/external-token/regenerate` | Buat ulang token API eksternal (tampil sekali) |
| GET/POST | `/api/update/check` / `/api/update/apply` | Cek rilis GitHub terbaru; terapkan update (dengan `.bak`) |
| POST | `/api/totp/setup` / `/api/totp/enable` / `/api/totp/disable` | TOTP faktor kedua: buat secret (tampil sekali); aktifkan `{secret, code}`; matikan `{pin}` |
| GET | `/api/events` | SSE sinkronisasi state: event `state` tiap state berubah + heartbeat 20 dtk; frontend memakainya untuk refetch, polling tetap jadi fallback |
| GET | `/api/rollout?messageId=…` / `/api/rollouts` | Rollout persisten per balasan kursi (putaran, tool, file diubah, verifikasi, alasan berhenti + teks replay); daftar rollout |
| GET/DELETE | `/api/memories` + `/api/memories/{id}` | Daftar/hapus memori durable bersama |
| POST | `/api/review` | `{project}` — buat job tinjauan diff proyek; hasil tampil sebagai pesan kursi |
| POST | `/api/commit-workflow` | `{project}` — usulkan grup commit konvensional; kirim ulang dengan `approve:true` untuk commit |
| POST | `/api/autoresearch` | `{project, script, iterations}` — benchmark sandbox N iterasi (maks 10) di branch `autoresearch/*`, metrik tercatat per iterasi |
| POST | `/api/rooms/{id}/checkpoint` + `/rewind` | `{label}` — tandai titik di ruang; `{checkpointId}` — potong pesan sesudah checkpoint |
| POST/DELETE | `/api/rooms/{id}/todos` (+ `/{todoId}/status`) | Kelola todo ruang: buat `{text}`; ubah status `{status}`; hapus todo |
| GET | `/exports/<nama>.zip` | Unduh hasil `export_project` |

Tool koding kursi menerima argumen terstruktur pola OpenCode/oh-my-pi: di jalur tool-calling native, `tools[]` untuk tool koding memakai skema JSON per tool (`path`, `content`, `oldString`/`newString`/`replaceAll`, `offset`/`limit`, `pattern`/`include`, `command`, `language`/`code`, `project`); di jalur teks, argumen blok `<<TOOL:nama>>` boleh JSON objek dengan field yang sama (alias `filePath`, `oldText`, `old_string` diterima). Nama tool gaya referensi juga diterima sebagai alias (`read`, `write`, `edit`, `bash`, `grep`, `glob`, `ls`, `patch`, `multi_edit`). Argumen JSON yang tidak lengkap menghasilkan pesan error tool berisi field yang hilang + contoh panggilan yang benar. Bentuk argumen posisional lama tetap berlaku untuk semua tool. Jalur native berjalan juga saat streaming (delta `tool_calls` diakumulasi per index), menerima `arguments` berbentuk objek JSON, dan membuatkan id lokal bila provider tidak mengirim `tool_call.id`; provider yang menolak atau mengabaikan `tools[]` jatuh ke protokol teks.

Browser mengambil hasil job dari `/api/state`. Semua error API memakai `{error}`. Pengaturan mendukung `owner.name`, `group.name`, `seats[].{code,name,role,prompt,provider,model,fallbackModel,fallbackModels,disabledTools,memory,skills}`, dan `settings.{baseUrl,apiKey,clearApiKey,roundRobin,reviewLevel,demoFallback,integratorSeat,toolsEnabled,codeToolEnabled,skillsEnabled,streamingEnabled,theme,fontSize,maxToolRounds}` (`maxToolRounds`: batas putaran tool per balasan, bawaan 12, rentang 1–25, 0 = bawaan); provider mendukung `priceInputPer1M`/`priceOutputPer1M` dan `disabled` (provider nonaktif dilewati cek kesehatan + resolusi alias/model, tidak bisa diaktifkan, dan provider aktif tidak bisa dinonaktifkan). `POST /api/message` menerima `templateId` opsional. Avatar dapat diunggah untuk `group`, `owner`, atau kode kursi.
