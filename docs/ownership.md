# Kepemilikan: produk satu pemilik

Musehood Go adalah produk satu pemilik. Satu orang memakai aplikasi
ini, satu orang memegang kunci, satu orang memutuskan. Keputusan ini
tetap sampai pemilik memerintahkan lain secara eksplisit.

Artinya:

- Satu PIN membuka seluruh API. Tidak ada akun kedua, tidak ada
  peran, tidak ada catatan "siapa melakukan apa".
- Satu chat Telegram terdaftar sebagai satu-satunya saluran bot.
  Grup Telegram tidak didaftarkan.
- "Ruang" memisahkan topik kerja satu orang. "Kursi" memisahkan
  peran AI dalam kerja itu. Keduanya adalah organisasi kerja,
  bukan tenancy dan bukan ruang kerja tim.
- Fitur ruang multi-pengguna sudah dihapus 7 Des 2026 (lihat
  [features.md](features.md), bagian v1.12.24).

Di luar cakupan — ditolak, bukan ditunda:

- Undang anggota.
- Peran editor/pembaca, atau pembagian akses per pengguna.
- Kuota, batas, atau penagihan per pengguna.
- Mode rapat atau kolaborasi multi-pengguna.

Alasannya: tiap lapisan tenancy menambah permukaan serangan dan
biaya rawat, untuk pengguna yang hanya satu orang. Fitur
multi-pengguna bukan satu fitur — ia menuntut tenancy di auth,
state, memori, antrean, dan backup sekaligus.
