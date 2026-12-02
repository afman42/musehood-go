# Audit performa & ketahanan operasi — 30 Nov 2026

Skill long-run-tips (slow-computer audit), dry-run: tidak ada yang diubah tanpa persetujuan per item.

## Baseline (08:50 UTC, VM up 38 menit)

- Load average 1,18 / 1,32 / 0,96; RAM tersedia ±738 MB (host balloon — diketahui); swap terpakai 301 MB.
- Lokal http://127.0.0.1:3001/ = 200. Keenam unit aktif: musehood-go, lhr-tunnel, tunnlgg-tunnel, agentrouter-proxy, commandcode-proxy, free-pi-proxy.
- Proses Musehood Go: RSS ±11 MB (ramping). Terbesar milik kita: agentrouter-proxy ±89 MB (Python venv).

## Tabel dry-run (keuntungan terbesar dulu)

| Item | Bukti | Label | Rekomendasi | Risiko |
|---|---|---|---|---|
| 18 binary cadangan di repo (±414 MB dari total repo 668 MB) | `musehood-go.bak-*` 18 berkas × ±23 MB | idle (cadangan lama) | Simpan 3 terbaru, sisanya ke trash (bisa dipulihkan) — seperti pembersihan 30 Nov sebelumnya | Rendah; rollback lama hilang |
| frontend/ 139 MB | node_modules + build | aktif & dibutuhkan | Biarkan | — |
| projects/ 64 MB | proyek sandbox kursi | aktif | Biarkan; tinjau berkala | — |
| RAM tersedia ±738 MB + swap 301 MB | free -m | lingkungan (host balloon) | Tidak bisa diubah dari dalam VM; aturan satu proses berat tetap berlaku | — |
| Tunnel localhost.run berotasi ±10–25 menit | runner + trusted-hosts.env | aktif, diketahui | Biarkan (keputusan Arman: perbaikan gratis dipilih, URL stabil berbayar ditolak) | — |
| Pemulihan VM | restore-units.sh + watchdog heartbeat 30 menit | aktif | Biarkan; teruji berulang | — |

## Pembaruan 2 Des 2026

- `commandcode-proxy` dihapus 1 Des 2026 atas perintah Arman (bersama Hermes + Bridge). Unit yang dipulihkan `restore-units.sh` kini lima: musehood-go, agentrouter-proxy, lhr-tunnel, free-pi-proxy, tunnlgg-tunnel.
- Pemulihan sesudah VM berganti kini diperiksa watchdog tiap 5 menit (bukan heartbeat 30 menit): menjalankan `restore-units.sh`, memverifikasi `GET /healthz` dan `getMe` bot Telegram, diam bila sehat. Teruji memulihkan kelima unit sesudah VM berganti.

## Menunggu persetujuan Arman

- ~~Pembersihan 15 binary cadangan lama (±345 MB) ke trash.~~ — **selesai 30 Nov 2026** (disetujui Arman): 16 binary cadangan lama (377.540.686 byte) dipindah ke trash Muse sebagai satu entri `old-binary-backups-20261130/` (trash_id `20261130-094847-f1e8ad7226bb4f069dd0c8f97ff17da8`, bisa dipulihkan sampai 30 Des 2026); 3 cadangan terbaru disimpan di repo. Ruang repo bebas ±361 MB; ruang disk fisik bebas sesudah entri trash kedaluwarsa/dihapus permanen.
