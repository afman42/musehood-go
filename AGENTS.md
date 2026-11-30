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

## Laporan kemajuan

Kalimat biasa: apa yang berubah, apa yang gagal, apa berikutnya. Mulai dari tiga baris; tambah detail hanya bila mengubah tindakan berikutnya.
