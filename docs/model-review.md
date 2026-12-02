# Tinjauan model/provider/kursi — 30 Nov 2026

Skill model-tips (setup review), disesuaikan ke Musehood Go. Tidak ada perubahan pemetaan kursi tanpa perintah Arman.

## Keadaan produksi (terverifikasi live)

| Kursi | Model | Kesehatan |
|---|---|---|
| Muse | antrean Muse | — |
| Plamo | rs/deepseek-v4.1-flash-1017 | OK (diganti 1 Des — lihat pembaruan di bawah) |
| Deepseek | hc/DeepSeek-V4.1-Flash | OK |
| GLM | hc/Qwen3.8-Flash-Next | OK |
| Opus | hc/kimi-k3 | OK |
| Argon | hc/auto | OK |
| Fable | hc/spark-x2.5 | OK |

- `MaxToolRounds` tidak diatur → bawaan 12 (disengaja: penjaga biaya/loop; ada putaran ringkasan akhir saat batas tercapai).
- Provider aktif: htfxid (ht, 10/11 model lolos tes 30 Nov). Provider `as` nonaktif. Jembatan free-pi (fp/particle) tersedia.
- Penghemat token yang sudah ada: hasil tool dibatasi 4.000 karakter, katalog skill maks 40 entri relevan, kompaksi konteks (ringkasan + 40 pesan terakhir), badan skill dimuat hanya saat diminta lewat tool `skill`.

## Pembaruan 2 Des 2026

- Kursi Plamo kini `rs/deepseek-v4.1-flash-1017`: model sebelumnya (`rs/gemini-3.8-flash`, lalu `rs/glm-5.3-flash`) mulai error 400 dari provider rs; model pengganti lolos tes ulang dan semua kursi gateway lolos tes live.
- Provider **cm** (Command Code) dihapus dari aplikasi 1 Des 2026 atas perintah Arman (kredit habis); kursi-kursi yang dulu di cm sudah lama pindah ke hc seperti tabel di atas.
- Provider aktif tetap htfxid; provider `as` (xingchiapi) tetap nonaktif. Model rs yang error saat dites dihapus dari kursi sesuai aturan Arman.

## Temuan

1. **Konsentrasi provider**: 5 dari 6 kursi gateway di hc. Bila gateway hc tumbang, hampir semua kursi ikut tumbang (sudah terlihat: timeout hc kambuh-kambuhan 30 Nov). Opsi: pindahkan 1–2 kursi ke ht (mis. grok-4.6 yang lolos tes) untuk diversifikasi — menunggu pilihan Arman.
   - **Dicoba 30 Nov 2026 atas persetujuan Arman, lalu dikembalikan**: Argon + Fable dipindah ke `ht/grok-4.6` (fetch + tes model lolos, 5,1 dtk). Skenario nyata koding prima: Argon menulis file yang benar lalu gateway ht timeout saat membaca respons (`context deadline exceeded`, ±12 menit, balasan error); Fable menggantung >5 menit tanpa file. Keduanya tidak tuntas dalam satu balasan → kursi dikembalikan ke hc (`hc/auto`, `hc/spark-x2.5`, tes ulang OK). Diversifikasi ke ht menunggu gateway ht stabil untuk alur tool multi-putaran.
2. **Verifikasi kerja sudah kuat**: skenario kursi wajib verifikasi kode (run_tests/run_code) — sesuai urutan panduan model (verifikasi dulu, baru naikkan effort/model).
3. **Effort**: tidak ada pengaturan effort per kursi di Musehood Go; yang ada MaxToolRounds. Menaikkan batas putaran hanya untuk tugas besar tertentu lebih murah daripada mengganti model — sudah bisa diatur di Pengaturan (1–25).

## Jenis kerja → model yang cocok (dari tes nyata 30 Nov)

| Kerja | Kursi/model teruji |
|---|---|
| Koding multi-langkah + tool | Plamo (rs native), Deepseek (hc) |
| MCP + delegasi hub | Deepseek (hc) |
| Skill multi-langkah | Plamo, Deepseek |
| Chat ringan/cepat | GLM, Argon, Fable (hc) |
| Cadangan saat hc/rs timeout | ht/grok-4.6 (belum dipasang ke kursi) |
