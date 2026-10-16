# DECISIONS — Eventbemhim

Keputusan yang diambil selama eksekusi (keputusan besar ada di docs/PLAN.md §2 dan ADR di docs/adr/).

## M0a — hasil gerbang pra-tidur (2026-10-17 04:10–04:30 WIB)

| Cek | Hasil | Catatan |
|---|---|---|
| Mode izin bypass | PASS | Write/Edit/Bash tanpa prompt; deny `docker volume prune` ditolak |
| `.env` + backup | PASS | ditulis dari jawaban asli di transkrip; 6 kredensial konsisten (1 nilai per kunci); mode 600 |
| Tripay sandbox `payment-channel` | PASS | 21 kanal, semua aktif |
| Tripay `transaction/create` (FALLBACK) | PASS | PERMATAVA Rp10.000 → ref `DEV-T38300411992NQGRU`, UNPAID; `customer_email @example.com` diterima |
| Tripay `transaction/detail` | PASS | status UNPAID, `paid_at` null |
| SMTP AUTH | PASS | 465 SSL dan 587 STARTTLS keduanya berhasil (tanpa kirim email) |
| Google discovery + format client_id | PASS | issuer `https://accounts.google.com` |
| Docker | PASS | Engine 29.8.2, VM 16,7 GB / 10 CPU |
| Git/GitHub | PASS | repo privat & kosong; gh scope repo+workflow; hooks via `core.hooksPath` |
| gitleaks | PASS | 8.30.1 |
| draw.io CLI | PASS | 32.4.1 |
| Toolchain Go 1.27.2 | PASS | diunduh via GOTOOLCHAIN |
| ffmpeg Playwright rev 1013 | PASS | |
| Word otomasi (FALLBACK) | lihat log | percobaan pertama: AppleEvent timeout (-1712); dicoba ulang |

## Keputusan teknis

- **Biaya Tripay ditanggung pelanggan** pada konfigurasi merchant sandbox T38300: respons create `amount` = harga + `fee_customer` (contoh 10.000 + 4.250 = 14.250; `fee_merchant` = 0). UI wajib menampilkan "Total bayar" = `amount` respons; ledger mencatat `ticket_income` = harga tiket, biaya pelanggan tidak menjadi pemasukan panitia. Cek nominal callback: `total_amount − fee_customer == harga tiket`.
- **`--effort` CLI** hanya menerima low|medium|high|xhigh|max (bukan "ultracode"); sesi headless dead-man switch memakai `--effort max` dan meminta workflow secara eksplisit di prompt.
- **Biner `claude`** adalah symlink berversi (auto-update ke 2.1.302 pukul 04:10; sesi berjalan tetap 2.1.301). Deteksi sesi hidup memakai PID + lstart, bukan `pgrep -x`.
- **Disk** 13 GiB bebas saat T0 (snapshot TM bertambah ke 11). Tidak ada yang dihapus (keputusan user); disk-guard aktif.
