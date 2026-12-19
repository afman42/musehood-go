---
name: verify-musehood-go
description: "Verifikasi runtime Musehood Go: jalankan instance uji terpisah dari data kosong, kemudikan UI asli di Chromium dengan mock gateway lokal, dan simpan bukti screenshot/log. Pakai untuk /verify-musehood-go, membuktikan perubahan perilaku UI/kursi/ruang/pencarian/pengaturan/persetujuan tool, atau sebelum rilis. Jangan pakai untuk menyentuh instance produksi port 3001."
---

# Verify Musehood Go

Buktikan perilaku dari sisi pengguna: jalankan binary asli, kemudikan UI
asli, simpan bukti. Tes unit membuktikan kode; skill ini membuktikan
aplikasi yang berjalan. Peta fitur di `features/` adalah sumber resepnya —
baca indeksnya sebelum mengemudi, pakai file fitur yang cocok.

Permukaan utama: UI web SvelteKit tertanam di binary Go (port bawaan
3001). Permukaan lain (jembatan Telegram, endpoint pekerja Muse) di luar
cakupan skill ini; sebut sebagai belum terverifikasi bila relevan.

Aturan keras:

- **Jangan pernah mengemudikan instance produksi** (port 3001, data asli).
  Skill ini selalu membuat instance uji sendiri: port bebas, direktori
  data kosong, `HOME` terisolasi. CLI kontrol menolak port 3001.
- **Bunuh hanya PID yang dicatat launch**, tidak pernah berdasarkan nama
  proses — binary produksi bernama sama.
- Mock hanya di batas yang memang terisolasi di produksi: gateway
  provider (`tests/mock-gateway.mjs`). UI, API, dan penyimpanan asli.

## Launch

Satu perintah penuh (launch → doctor → drive semua fitur → cleanup):

```sh
.agents/skills/verify-musehood-go/control-musehood-go.mjs all
```

Atau bertahap, untuk mengemudikan satu fitur (`chat-kursi`, `ruang`,
`pencarian`, `pengaturan`, `persetujuan-tool`):

```sh
.agents/skills/verify-musehood-go/control-musehood-go.mjs launch
# catat baris STATE <file> dan EVIDENCE <dir> dari keluaran
.agents/skills/verify-musehood-go/control-musehood-go.mjs doctor  --state <file>
.agents/skills/verify-musehood-go/control-musehood-go.mjs drive   --state <file> --feature chat-kursi
.agents/skills/verify-musehood-go/control-musehood-go.mjs cleanup --state <file>
```

Launch memilih binary dari `VERIFY_BINARY`, lalu `dist/dev/musehood-go`,
lalu `musehood-go-v<versi>` terbaru di root repo. Belum ada binary:
`./build.sh` dulu (frontend dibangun sebelum `go build`; binary tanpa
`frontend/build` segar menyajikan UI lama). Launch mulai dari direktori
data kosong di `/tmp/musehood-verify-*/` dan siap hanya bila
`GET /api/state` menjawab 200 — proses yang menjawab belum tentu bisa
dipakai. Tanpa PIN: data kosong berarti belum ada PIN, jadi tidak ada
login yang perlu dilewati.

Dua instance bisa jalan berdampingan (port dan data terpisah), termasuk
di samping produksi. Tetap jalankan satu drive browser pada satu waktu:
RAM VM terbatas.

## Doctor

Jalankan pertama kali bila ada yang terlihat salah, dan sebelum drive
pertama pada instance bertahap:

```sh
.agents/skills/verify-musehood-go/control-musehood-go.mjs doctor --state <file>
```

Doctor bersifat read-only dan menjawab "instance ini layak dikemudikan?":
port bukan 3001, PID tercatat hidup, cmdline PID memuat data-dir run
ini, `GET /healthz` = `{status:"ok", version:…}`, dan `/api/state`
memuat minimal 7 kursi. Hasilnya tersimpan sebagai `doctor.json` di
direktori bukti. Doctor gagal berarti berhenti dan perbaiki launch —
jangan mengemudikan instance yang tidak sehat atau bukan milik run ini.

## Drive

Drive memakai Playwright Chromium dari `frontend/node_modules`
(`PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH` untuk Chromium lain) pada
viewport 1280×800, sesudah memasang provider mock dan model kursi lewat
API (`POST /api/providers`, `…/activate`, `POST /api/settings` — model
`plain` untuk M01/Plamo, `sse` untuk M02). Resep tiap fitur, dengan
handle stabil (peran ARIA, label, `data-seat`, id dialog), ada di
`features/<fitur>.md`. Urutan `all`: chat-kursi → ruang → pencarian →
pengaturan → persetujuan-tool; pencarian dan ruang bergantung pada
pesan yang dibuat chat-kursi, jadi drive satu fitur di luar urutan itu
harus membuat pesannya sendiri dulu (lihat Gotchas tiap fitur).

## Evidence

Bukti tinggal di `$VERIFY_EVIDENCE/<run-id>/`, bawaan
`/tmp/musehood-verify-evidence/<run-id>/` — di luar direktori run, jadi
cleanup tidak menghapusnya. Isi satu run penuh: `launch.json`,
`doctor.json`, `drive.json` (hasil per fitur), screenshot per fitur
(`chat-kursi.png`, `ruang.png`, `pencarian.png`, `pengaturan.png`,
`persetujuan-tool.png`, `akhir.png`), `akhir.aria.txt`, dan `app.log`.

Standar bukti:

- Jalur pengguna asli, bukan setter internal atau endpoint khusus tes.
  Satu-satunya mock adalah gateway provider.
- Tangkap aksi dan keadaan hasilnya, bukan hanya layar akhir.
- Periksa efek samping di server (`/api/state`) di samping yang terlihat.
- Fitur yang tidak terjangkau dilaporkan dengan perintah yang dicoba dan
  prasyarat yang tidak terpenuhi — tidak pernah dilemahkan agar lolos,
  dan tidak dilaporkan terverifikasi lewat jalur lain.

## Cleanup

```sh
.agents/skills/verify-musehood-go/control-musehood-go.mjs cleanup --state <file>
```

Cleanup menyalin `app.log` ke bukti, mengirim SIGTERM ke PID tercatat
(SIGKILL sesudah 10 detik), menghapus direktori run, lalu memastikan
direktori bukti masih ada dan tidak kosong. Jalankan cleanup sesudah
setiap iterasi gagal juga, agar proses dan port tidak tertinggal.
`all` menjalankannya otomatis di `finally`. Cleanup menghapus instance
dan state sementara, tidak pernah bukti.

## Helpers

- `control-musehood-go.mjs` (executable, di direktori skill ini) —
  lever-nya: `all|launch|doctor|drive|cleanup` seperti di atas. Ini
  satu-satunya cara yang didukung untuk launch/drive/cleanup verifikasi;
  jangan merakit perintah spawn/kill sendiri.
- `tests/mock-gateway.mjs` — gateway provider palsu yang dipakai drive
  (model `plain` → "Balasan polos", `sse` → "Balasan SSE",
  `toolcode` → meminta `run_code` berbahaya). Kunci fixture-nya hanya
  untuk tes lokal.
- `tests/frontend-harness.mjs` + `tests/frontend-e2e*.mjs` — suite E2E
  yang lebih dalam; skill ini tidak menggantikannya. Perubahan frontend
  tetap wajib suite terkait menurut `AGENTS.md` repo.

## Pemeliharaan

Jalankan `/maintain-verification-skill` berkala dan sesudah perubahan UI
yang mengubah label, dialog, atau alur: audit peta fitur dari sumber,
kemudikan tiap fitur sekali, perbaiki hanya direktori skill ini.
Perilaku aplikasi yang rusak dilaporkan sebagai temuan produk, bukan
ditutupi di peta.
