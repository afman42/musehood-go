# Chat kursi

Chat kursi adalah alur inti: pemilik me-mention satu kursi, mengirim
pesan, dan balasan kursi itu tampil di ruang yang sama.

## Sub-features

- `chat-mention` — dialog `@ Kursi` mengisi composer dengan mention.
- `chat-kirim` — Enter mengirim pesan pemilik.
- `chat-balasan` — balasan kursi yang di-mention tampil sebagai pesan baru.

## How to get to it (user POV)

- Tombol `@ Kursi` di komposer, lalu pilih kursi di dialog.
- Ketik `@NamaKursi pesan` langsung di kotak "Pesan untuk grup", Enter.

## Driving it with control-musehood-go

Preconditions:

- Doctor lolos; halaman utama termuat (teks `Pemilik Arman - Admin Muse - Hadir …/8`).
- M01/Plamo memakai model mock `plain`.

- **Mention.** Jalankan `control-musehood-go.mjs drive --state <file> --feature chat-kursi`. Di dalamnya: klik tombol `@ Kursi`, klik `[data-seat=M01]`; composer berisi `@Plamo `.
- **Kirim.** Isi composer `@Plamo halo verifikasi`, tekan Enter; pesan pemilik tampil.
- **Balasan.** Tunggu teks persis `Balasan polos`; screenshot `chat-kursi.png` di bukti menunjukkan pesan dan balasan.

## Gotchas

- Tanpa mention, pesan tidak memanggil kursi mana pun — tidak ada
  balasan yang ditunggu. Selalu mention kursi yang modelnya terpasang.
- Model mock menentukan teks balasan persis (`plain` → `Balasan polos`).
  Balasan kosong/error berarti provider mock belum aktif, bukan UI rusak:
  periksa doctor dan log aplikasi di bukti.
- Fitur ruang dan pencarian bergantung pada pesan `halo verifikasi`
  dari fitur ini bila dijalankan dalam urutan `all`.
