# Audit UI — Musehood Go

## Taste baseline (30 Nov 2026, skill design-tips: UI/UX audit as a senior designer)

- Produk: ruang chat multi-kursi AI untuk satu pemilik (Arman) + tamu terbatas. Karakter: alat kerja yang tenang dan fungsional, bukan editorial/playful.
- Yang harus terasa: cepat, terbaca, semua aksi terjangkau di HP maupun laptop; dekorasi minimal; warna hijau tenang yang sudah ada dipertahankan.

## Diperbaiki (L1)

- Target sentuh tombol aksi komposer ≥44px di perangkat sentuh (`@media (hover:none) and (pointer:coarse)`).
- Angka tabular pada jam pesan + status mengetik agar tidak menggeser teks.

## Baris terbuka (menunggu keputusan Arman)

- ~~30 aturan `:hover` belum dibungkus `(hover:hover) and (pointer:fine)`~~ — **selesai 30 Nov 2026** (disetujui Arman): 25 aturan `:hover` yang belum terbungkus kini di dalam `@media(hover:hover) and (pointer:fine)`; perilaku desktop tidak berubah (suite mobile-ui/desktop hijau).
- Audit visual penuh desktop/tablet/HP dengan screenshot sebelum/sesudah (L2) belum dilakukan pada ronde ini.
- Perubahan L3 (model navigasi, bahasa desain) tidak diusulkan — tidak ada temuan yang membutuhkannya.

## Tambahan ui-ux-pro-max (30 Nov 2026)

- Kontras terverifikasi hitung: semua pasangan teks utama ≥4,5:1 di terang (5,33–6,90) dan gelap (muted 5,31; hijau 6,56).
- `prefers-reduced-motion` sudah ditangani global. Fokus terlihat (`:focus-visible`). Target sentuh diperbaiki pada ronde design-tips di atas.
- Data lokal skill menyarankan palet teal (#0D9488) + Plus Jakarta Sans untuk alat produktivitas; sistem hijau Musehood Go yang ada sudah setara karakternya. Mengganti font/palet = keputusan bahasa desain — menunggu Arman, tidak diubah sepihak.
- **Diterapkan 30 Nov 2026 atas persetujuan Arman**: variabel warna kini keluarga teal (terang: `--green:#0f766e`, `--green-dark:#115e59`, `--mint:#ccfbf1`, `--ink:#134e4a`, `--muted:#475569`, `--paper:#f0fdfa`, `--red:#b91c1c`; gelap: `--green:#2dd4bf`, `--green-dark:#5eead4`, `--mint:#123b37`, `--ink:#e6fffa`, `--muted:#9fb8b2`, `--paper:#102e2b`, `--red:#fca5a5`) — semua pasangan teks ≥4,5:1 terverifikasi hitung + suite a11y. Font Plus Jakarta Sans (variabel 400–800, latin + latin-ext) di-self-host di `frontend/static/fonts/` (woff2, OFL) dengan `@font-face` + fallback Inter/sistem; `theme-color` manifest + meta = `#0f766e`. Warna komponen yang ditulis langsung (bukan variabel) tidak diubah — masih keluarga hijau-teal yang berdekatan. Baseline visual 12 + 8 + 8 diperbarui.
- Pencarian stack Svelte di data skill: tidak ada hasil yang cocok (dinyatakan apa adanya).
- Pola "Product Demo + Features" dari `--design-system` adalah pola landing page, tidak cocok untuk UI aplikasi ini — tidak dipakai, tidak disimpan.
