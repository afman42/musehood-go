# Audit UI — Musehood Go

## Taste baseline (30 Nov 2026, skill design-tips: UI/UX audit as a senior designer)

- Produk: ruang chat multi-kursi AI untuk satu pemilik (Arman) + tamu terbatas. Karakter: alat kerja yang tenang dan fungsional, bukan editorial/playful.
- Yang harus terasa: cepat, terbaca, semua aksi terjangkau di HP maupun laptop; dekorasi minimal; warna hijau tenang yang sudah ada dipertahankan.

## Diperbaiki (L1)

- Target sentuh tombol aksi komposer ≥44px di perangkat sentuh (`@media (hover:none) and (pointer:coarse)`).
- Angka tabular pada jam pesan + status mengetik agar tidak menggeser teks.

## Baris terbuka (menunggu keputusan Arman)

- 30 aturan `:hover` belum dibungkus `(hover:hover) and (pointer:fine)` — efek hover bisa "lengket" sesudah tap di HP. Perbaikan penuh menyentuh banyak aturan; diusulkan sebagai satu commit terpisah.
- Audit visual penuh desktop/tablet/HP dengan screenshot sebelum/sesudah (L2) belum dilakukan pada ronde ini.
- Perubahan L3 (model navigasi, bahasa desain) tidak diusulkan — tidak ada temuan yang membutuhkannya.

## Tambahan ui-ux-pro-max (30 Nov 2026)

- Kontras terverifikasi hitung: semua pasangan teks utama ≥4,5:1 di terang (5,33–6,90) dan gelap (muted 5,31; hijau 6,56).
- `prefers-reduced-motion` sudah ditangani global. Fokus terlihat (`:focus-visible`). Target sentuh diperbaiki pada ronde design-tips di atas.
- Data lokal skill menyarankan palet teal (#0D9488) + Plus Jakarta Sans untuk alat produktivitas; sistem hijau Musehood Go yang ada sudah setara karakternya. Mengganti font/palet = keputusan bahasa desain — menunggu Arman, tidak diubah sepihak.
- Pencarian stack Svelte di data skill: tidak ada hasil yang cocok (dinyatakan apa adanya).
- Pola "Product Demo + Features" dari `--design-system` adalah pola landing page, tidak cocok untuk UI aplikasi ini — tidak dipakai, tidak disimpan.
