# Book 2 — dua filosofi harness: peta ke Musehood Go

Sumber: *The Harness Design Philosophies of Claude Code and Codex*
(wquguru/harness-books, Book 2). Book 2 membandingkan dua jalan:
Claude Code menaruh kendali di loop runtime (disiplin runtime), Codex
menaruh kendali di struktur eksplisit (fragmen instruksi, skema tool,
bahasa policy, thread/rollout/state, peristiwa hook).

Musehood Go lahir di jalan pertama: loop teks + native dengan
pemulihan di dalam loop (Book 1). Dokumen ini menilai gagasan jalan
kedua satu per satu: mana yang sudah ada, mana yang ditambah dari
Book 2, mana yang tidak cocok untuk harness kursi chat. Status per
30 Nov 2026. Catatan 2 Des 2026: tool ke-119 `http_test`
ditambahkan (v1.12.16) dan review 2 Des menutup 11 temuan
(v1.12.17); pemetaan di bawah tidak berubah.

## 1. Control plane: rakitan dinamis vs fragmen terstruktur (bab 2)

- **Sudah (jalan Claude Code):** system prompt dirakit per pekerjaan
  dari lapisan berurutan di `prompts.go` (`systemPrompt` +
  `gatewayMessages`), dengan budget token per lapisan
  (`harness_book1_ext.go: layerBudgets`). Precedence tertulis di
  `AGENTS.md`.
- **Ditambah (jalan Codex):** tiap lapisan konteks kini dibungkus
  penanda fragmen eksplisit (`harness_book2.go: wrapFragment`):
  `<context-fragment source="memory" precedence="3">…</context-fragment>`.
  Lapisan yang ditandai: memory (3), skills (4), role-preset (5),
  documents (6), tools (7), skill-catalog (8), room-mode (9).
  Model tidak perlu menebak asal aturan; lapisan dikenali program.
- **Tidak diambil:** tipe fragmen penuh ala `ContextualUserFragmentDefinition`
  dengan serialisasi pesan terpisah per fragmen. Untuk harness chat,
  penanda di dalam satu pesan sistem memberi manfaat yang sama
  (sumber + precedence terbaca) tanpa mengubah bentuk pesan ke
  provider.

## 2. Kontinuitas: loop vs thread/rollout/state (bab 3)

- **Sudah:** kedaulatan kontinuitas ada di loop, seperti Claude Code:
  `turnState` (`harness_book1_ext.go`) membawa tugas, putaran, tool,
  file diubah, status verifikasi, dan penghitung pemulihan antar
  putaran di kedua loop. Pemulihan prompt-too-long, kelanjutan
  `length`, dan ringkasan akhir semua terjadi di dalam loop.
- **Sebagian (sisi Codex):** catatan persisten ada di level ruang:
  pesan + panggilan tool tersimpan di `data.json` (ruang = thread,
  pesan = rollout). Pekerjaan yatim pasca-restart ditandai error
  jujur, bukan hilang diam-diam.
- **Ditambah (30 Nov 2026, opsi lanjutan):** rollout persisten per
  balasan (`harness_book2_ext.go: rolloutRecord`, disimpan di
  `message.Rollout`): ringkasan terstruktur dari `turnState`
  (putaran, tool, file diubah, pemulihan, verifikasi, alasan
  berhenti) tanpa menduplikasi detail tool yang sudah ada di
  `message.ToolCalls`. Diperiksa lewat `GET /api/rollout?messageId=`
  (catatan + teks replay urutan kejadian) dan `GET /api/rollouts`
  (daftar). Replay berarti membaca ulang catatan, bukan menjalankan
  ulang tool — tool punya efek samping dan tidak aman diulang.
  State DB bridge terpisah tetap tidak diambil: satu file data
  cukup untuk satu biner.

## 3. Tool, sandbox, dan bahasa policy (bab 4)

- **Sudah:** tool native schema-first (`depth2_gateway.go:
  nativeToolDefinitions`, termasuk `inputSchema` asli server MCP);
  kebijakan per tool sebagai data (`settings.ToolPolicies`:
  allow/prompt/deny, ditegakkan `tools_policy.go:
  enforceToolPolicy` untuk tool bawaan, kustom, dan MCP); sandbox
  bubblewrap + mode fallback dengan persetujuan pemilik
  (`sandbox.go`); parameter eksekusi eksplisit (timeout/workdir
  shell, batas hasil tool).
- **Ditambah (30 Nov 2026, opsi lanjutan):** aturan awalan perintah
  shell ala execpolicy (`settings.ShellRules`, dievaluasi
  `shellRuleDecision`): pencocokan token utuh dari awal perintah
  (token pertama per nama dasar), deny menang atas aturan lain,
  awalan terpanjang menang di antara allow/prompt (seri → prompt).
  Berlaku untuk `run_shell` dan perintah server mode cadangan.
  Default aman tidak berubah: tanpa aturan cocok, shell selalu
  minta persetujuan pemilik seperti sebelumnya. Aturan allow hanya
  melewati persetujuan untuk perintah sederhana tanpa metakarakter
  rantai shell dan tanpa pola berbahaya — perintah kompleks selalu
  kembali ke prompt, jadi awalan allow tidak bisa dipakai
  menyelundupkan perintah kedua. Keputusan allow/deny dicatat ke
  log. Diatur di Pengaturan → Tool agen (satu baris
  `awalan=allow|prompt|deny`).
- **Tidak diambil:** `additional_properties=false` untuk protokol
  teks. Argumen protokol teks memang string posisional yang
  dinormalisasi (`normalizeToolCall`); penolakan argumen asing
  sudah terjadi di parser tiap tool dengan pesan yang mengarahkan
  model memperbaiki diri.

## 4. Skill, hook, dan aturan lokal (bab 5)

- **Sudah:** skill sebagai aset terkelola (direktori berprioritas,
  katalog progressive disclosure, tool `skill`, cache dibatalkan
  saat skill berubah); hook `tool.pre`/`tool.post` via webhook;
  aturan lokal di `AGENTS.md` repo + memori kursi.
- **Ditambah:** peristiwa siklus hidup hook mengikuti pola Codex
  (`session_start`, `user_prompt_submit`, `pre_tool_use`,
  `post_tool_use`, `stop`):
  - `message.submit` — pesan pemilik diterima (`engine.go:
    submitLocked`), padanan `user_prompt_submit`.
  - `message.completed` — sudah ada (fitur 41).
  - `message.error` — balasan kursi berakhir error
    (`harness_book2.go: notifyErrorLocked`, dipanggil dari
    `finishStepLocked` dan `parallelFinishLocked`), agar jalur
    berhenti selalu punya peristiwa, seperti `stop` Codex.
- **Ditambah:** fingerprint skill (`skillDef.Fingerprint`, 12 hex
  pertama SHA-256 badan, diisi `parseSkill`): klien dan katalog
  bisa mendeteksi skill yang isinya berubah tanpa membaca badan.
- **Tidak diambil:** `preview_*` hook (melihat handler mana yang
  akan menyala sebelum dijalankan) dan pemasangan ulang skill
  berbasis marker. Hook Musehood Go adalah webhook keluar
  fire-and-forget, bukan handler lokal yang bisa memblokir;
  pratinjau tidak punya makna di sana.

## 5. Delegasi, verifikasi, dan state persisten (bab 6)

- **Sudah:** delegasi sebagai tool eksplisit (`spawn_subagent`,
  `check_subagent`), kedalaman maksimum 1, ringkasan anak diposting
  ke ruang induk, abort induk membatalkan anak
  (`cancelSubagentsOfLocked`, Book 1 opsi 3). Fase verifikasi wajib
  sesudah tugas kode (Book 1 opsi 4).
- **Ditambah:** `wait_subagent` — padanan `wait_agent` Codex:
  menunggu sesi anak sampai selesai dengan timeout terparameter
  (JSON `{"id": "...", "timeoutSeconds": N}`, dijepit 5–300 detik,
  bawaan 60), lalu mengembalikan hasil yang sama dengan
  `check_subagent`. Kursi induk tidak perlu polling antar-putaran.
  Tool ke-117; kelas Read (boleh di plan mode).
- **Ditambah (30 Nov 2026, opsi lanjutan):** tool `send_input`
  (tool ke-118) — padanan `send_input` Codex. Masukan ke sesi anak
  yang sedang berjalan diantrekan (`room.PendingInputs`, maks 10)
  dan dijalankan sebagai pekerjaan lanjutan sesudah pekerjaan saat
  ini selesai; dengan `interrupt:true` pekerjaan lama dibatalkan
  (konteks dibatalkan, pesan typing ditandai error jujur "Disela
  oleh masukan baru dari kursi induk") dan masukan baru langsung
  dijalankan. Sesi yang sedang diam langsung menerima pekerjaan
  baru. Hanya untuk ruang subagent.
- **Ditambah (30 Nov 2026, opsi lanjutan):** verifikasi wajib oleh
  kursi pemeriksa terpisah (`crossVerifyReply`, Book 2 bab 6:
  verifier ≠ implementer). Sesudah fase verifikasi kursi penulis,
  balasan tugas kode diperiksa kursi lain (urutan pilihan:
  `settings.VerifierSeat` → `ReviewerSeat` → integrator; harus
  gateway dan bukan penulis) yang menjalankan verifikasi sendiri
  lewat loop tool dan memberi putusan `PUTUSAN: OK/GAGAL`. Hasil
  dicatat di rollout (`crossVerify`) dan ditempel sebagai catatan
  pada balasan. Bila tidak ada kursi pemeriksa yang bisa dipakai,
  verifikasi kursi penulis berlaku dengan catatan jujur; bila
  panggilan pemeriksa gagal, catatan jujur juga ditempel (tidak
  diklaim terverifikasi lintas-kursi). Saklar
  `settings.CrossVerifyEnabled` (bawaan aktif). Catatan biaya:
  verifikasi lintas-kursi menambah satu panggilan model per balasan
  tugas kode.

## 6. Konvergensi dan pilihan jalan (bab 7–8)

Kesimpulan Book 2: kedua jalan bertemu di satu pengakuan — model
tidak bisa dipercaya menjalankan apa pun tanpa batas — dan berbeda
di letak kendali. Saran bab 8 untuk harness yang sudah berjalan:
perkuat sisi yang lemah, jangan menyalin kedua sisi penuh.

Musehood Go kuat di sisi runtime (loop, pemulihan, verifikasi di
tempat). Yang ditambah dari Book 2 adalah sisi eksplisit yang
murah dan langsung berguna: fragmen teridentifikasi, peristiwa
siklus hidup, protokol tunggu, fingerprint aset. Empat opsi
lanjutan yang semula dicatat sebagai "tidak diambil" — rollout
persisten, aturan awalan perintah, `send_input`, verifikasi
lintas-kursi — dikerjakan 30 Nov 2026 atas persetujuan pemilik
dengan syarat fitur berjalan sempurna (verifikasi menyeluruh:
suite penuh + skenario kursi nyata). Yang tetap tidak diambil:
tipe fragmen penuh per pesan dan state DB bridge terpisah, karena
harness kursi chat tidak membutuhkannya untuk menutup risiko yang
sama.

## Tes

`harness_book2_test.go` (4 tes): penanda fragmen di system prompt
dan gateway messages; `wait_subagent` mengembalikan hasil anak dan
timeout jujur pada anak yang masih berjalan; fingerprint stabil
untuk isi sama dan berubah untuk isi beda; peristiwa
`message.submit` diterima webhook saat pesan pemilik masuk.

`harness_book2_ext_test.go` (6 tes): keputusan aturan awalan
(token utuh, deny menang, terpanjang menang, default prompt);
perintah sederhana vs kompleks/berbahaya; skenario `run_shell`
(allow jalan tanpa persetujuan, deny ditolak, allow kompleks
kembali ke persetujuan, validasi pengaturan); skenario
`send_input` (antre → pekerjaan lanjutan sesudah selesai,
interrupt membatalkan + catatan jujur, error id/ruang/kosong);
skenario rollout + verifikasi lintas-kursi lewat gateway skrip
(penulis menulis + menjalankan, pemeriksa membaca + PUTUSAN: OK,
endpoint `/api/rollout` + `/api/rollouts`, 404 jujur); jalur
pemeriksa tidak tersedia dan fitur dimatikan.
