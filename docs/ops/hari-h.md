# Runbook hari-H

Dokumen ini untuk ketua panitia, kepala gerbang, dan penanggung jawab teknis (on-call) pada event nyata. Isinya: peran dan eskalasi, linimasa T-7 sampai pasca acara, freeze deploy, matriks cadangan, dan cara mencatat ulang kehadiran (backfill) setelah gangguan. Dokumen terkait:

- [sop-gerbang.md](sop-gerbang.md) dan kartu cetaknya [kartu-gerbang.html](kartu-gerbang.html): tindakan petugas gerbang dan meja bantuan;
- [panduan-panitia.md](panduan-panitia.md): cara memakai panel dari persiapan sampai LPJ;
- [runbook.md](runbook.md): operasi teknis (kesehatan, DLQ, deploy, rollback, rotasi);
- [backup.md](backup.md) dan [pdp-incident.md](pdp-incident.md): restore dan insiden data pribadi.

Semua jam dalam WIB. Repo produksi ada di `/home/dandi/eventbemhim` (server bersama `speedtest`).

## 1. Ringkasan waktu penting

| Hal | Aturan |
|---|---|
| Freeze deploy | otomatis 00:00 hari H-1 sampai 24:00 hari H+1 (zona event); `scripts/ops/deploy.sh` menolak deploy (bagian 4) |
| Backup | otomatis tiap jam selama masa sibuk (pendaftaran dibuka, H-1 sampai H+1), harian di luar itu ([backup.md](backup.md)) |
| Tiket dan perangkat gerbang berlaku | mulai 3 jam sebelum jadwal mulai sampai 2 jam setelah jadwal selesai (bawaan `close_grace` 2 jam) |
| Event tertutup otomatis | 2 jam setelah jadwal selesai. Saat event ditutup, sertifikat terbit untuk peserta hadir dan perangkat gerbang dicabut otomatis |
| Check-in manual | boleh selama event terbit dan setelah ditutup; kehadiran yang dicatat setelah ditutup tetap mendapat sertifikat |
| Kode pemasangan perangkat | berlaku 15 menit, sekali pakai |

## 2. Peran, kontak, dan eskalasi

| Peran | Tanggung jawab saat hari-H |
|---|---|
| Ketua panitia | keputusan besar: menunda atau membatalkan event, pengumuman ke peserta, persetujuan freeze darurat |
| Penanggung jawab teknis (on-call) | memantau alert dan kesehatan sistem, menangani server, Cloudflare, dan backup, menjalankan jalur cadangan teknis (bagian 8) |
| Kepala gerbang | memimpin petugas gerbang, memilih mode MENUNGGU SINYAL, mengaktifkan daftar hadir cetak |
| Koordinator meja bantuan | lupa HP, tiket bermasalah, pendaftaran di tempat, check-in manual |
| Bendahara | gangguan pembayaran, pembayaran tunai di tempat, pengecualian pengembalian dana |
| Pengendali data (PDP) | insiden data pribadi, misalnya daftar hadir cetak atau HP petugas hilang ([pdp-incident.md](pdp-incident.md)) |
| Pencatat | lembar catatan gerbang dan kronologi gangguan |

Satu orang boleh memegang lebih dari satu peran, kecuali penanggung jawab teknis dan kepala gerbang: keduanya harus orang berbeda yang sama-sama bisa dihubungi selama acara.

### Lembar kontak (diisi di luar repo)

Nama dan nomor HP tidak ditulis di repo. Salin tabel ini ke dokumen tim atau kertas, isi, lalu bagikan hanya ke panitia inti. Tulis tangan nomor yang perlu di kartu gerbang.

| Peran | Nama | WhatsApp/telepon | Cadangan |
|---|---|---|---|
| Ketua panitia | | | |
| Penanggung jawab teknis | | | |
| Kepala gerbang | | | |
| Koordinator meja bantuan | | | |
| Bendahara | | | |
| Pengendali data | | | |
| Hotspot petugas (nama jaringan) | | | |
| Mode MENUNGGU SINYAL yang berlaku | longgar / ketat | | |

### Tangga eskalasi

| Tingkat | Siapa | Kapan naik ke tingkat berikutnya | Target tanggap |
|---|---|---|---|
| 0 | petugas gerbang | kasus di luar tabel [sop-gerbang.md](sop-gerbang.md) bagian 4, atau layar kuning beruntun | segera |
| 1 | kepala gerbang | gangguan lebih dari 5 menit, banyak HP sekaligus bermasalah, atau dugaan tiket palsu | 2 menit |
| 2 | penanggung jawab teknis | server, panel, atau pembayaran tidak bisa dipulihkan dalam 10 menit | 5 menit (alert atau panggilan) |
| 3 | ketua panitia dan pengendali data | event perlu ditunda atau dibatalkan, pengumuman publik, insiden data pribadi | 15 menit |

Kontak luar: dasbor merchant Tripay (menu bantuan) untuk gangguan pembayaran, status Cloudflare `https://www.cloudflarestatus.com`, pengelola server bersama untuk listrik atau jaringan host, penyedia email `mail.dandi.biz.id`, dan IT kampus untuk Wi-Fi venue.

## 3. Linimasa

Kolom "Siapa" memakai peran di bagian 2. Centang di salinan cetak.

### T-7 (seminggu sebelum)

| Siapa | Langkah | Selesai bila |
|---|---|---|
| Panitia | data event final: jadwal, tempat, kuota, harga, wajib NPM atau tidak, kontak narahubung, judul dan penandatangan sertifikat | pratinjau sertifikat di panel benar; halaman publik event sesuai |
| Teknis | konfigurasi produksi aktif ([manual-steps.md](manual-steps.md) langkah 11 sampai 13): mode pembayaran produksi, `TRIPAY_CALLBACK_VERIFY=detail`, email terbuka (`*`) | `/api/v1/admin/system/health` semua `ok`; `GET /api/v1/payments/mode` = `production` |
| Teknis | backup terjadwal berjalan, uji restore dalam 30 hari terakhir | `cat ~/eventbemhim-backups/.last-run` sukses; baris terbaru di [backup.md](backup.md) bagian 7 |
| Teknis | monitor luar dan kanal alert aktif ([manual-steps.md](manual-steps.md) langkah 15) | minimal dua anggota menerima notifikasi uji |
| Teknis | kuota email sesuai perkiraan: `MAIL_GLOBAL_PER_HOUR` di bawah limit penyedia, cukup untuk OTP dan tiket di jam puncak | nilai dicatat; perubahan `.env` dilakukan sebelum H-1 |
| Teknis | bila peserta akan mendaftar di lokasi lewat satu Wi-Fi kampus: naikkan `AUTH_RATE_REGISTER_PER_HOUR` (bawaan 60 per jaringan per jam) dan pastikan `limit_conn` nginx-proxy sudah dilonggarkan ([manual-steps.md](manual-steps.md) langkah 4) | perubahan diterapkan sebelum H-1 |
| Ketua | peran hari-H ditetapkan dan lembar kontak terisi; mode MENUNGGU SINYAL diputuskan | lembar kontak dibagikan ke panitia inti |
| Kepala gerbang | HP petugas diuji di HP fisik (iPhone Safari dan Android murah): pasang perangkat, pindai, mode pesawat, kode pendek ([manual-steps.md](manual-steps.md) langkah 17) | hasil uji dicatat |
| Kepala gerbang | hotspot khusus petugas disiapkan, sinyal di titik gerbang dicek | nama jaringan tercatat di lembar kontak |
| Teknis | pemilik layanan lain di server bersama diberi tahu jendela freeze (bagian 4) | konfirmasi tertulis diterima |
| Panitia | fitur panel yang dibutuhkan hari-H tersedia: pencarian di Check-in manual, unduh/cetak daftar hadir, pendaftaran di tempat bila dipakai ([panduan-panitia.md](panduan-panitia.md) bagian 2) | bila belum, jalur cadangan teknis bagian 8 disiapkan dan diuji |

### T-1 (sehari sebelum)

| Siapa | Langkah | Selesai bila |
|---|---|---|
| Teknis | freeze aktif dan tidak ada perubahan yang menunggu: `scripts/ops/deploy.sh --status` | baris freeze menyebut event ini |
| Teknis | backup manual: `scripts/ops/backup.sh --reason pra-acara` | baris terakhir `BACKUP_SET=...` |
| Teknis | kesehatan: panel admin **Integrasi** semua tahap 0 (tidak ada pembayaran tanpa tiket, tiket belum tersinkron, DLQ, webhook gagal, masalah email); `/api/readyz` 200 | dicek dan dicatat jamnya |
| Teknis | satu email uji ke alamat panitia: `docker compose exec worker /app/worker mailtest -to <alamat>` | email masuk kotak utama |
| Panitia | perangkat gerbang dibuat dan dipasang di HP petugas ([sop-gerbang.md](sop-gerbang.md) bagian 2), termasuk satu cadangan | semua perangkat berstatus **Aktif** di menu Gerbang & perangkat |
| Panitia | menu Kehadiran: **Tiket belum tersinkron** = 0. Bila tidak 0: **Sinkronkan ulang gerbang** di menu Gerbang & perangkat, tunggu, cek lagi | angka 0 |
| Kepala gerbang | uji pindai satu tiket asli: hasilnya **Belum berlaku** (tiket belum terpakai) | semua HP menjawab, bukan layar kuning |
| Kepala gerbang | briefing petugas memakai kartu gerbang; HP dan powerbank diisi penuh | kartu tercetak sejumlah petugas plus cadangan |
| Bendahara | bila pembayaran tunai di tempat dibuka: kuitansi bernomor dan uang kembalian siap | disepakati dengan ketua |

### T-2 jam

| Siapa | Langkah | Selesai bila |
|---|---|---|
| Panitia atau teknis | **unduh daftar hadir cadangan**: peserta terkonfirmasi, urut nama, dengan kode tiket. Dari panel bila tombolnya tersedia, atau `scripts/ops/hari-h.sh ekspor` (bagian 8) | dua salinan tercetak (kepala gerbang dan meja bantuan); berkas tersimpan di satu laptop panitia |
| Kepala gerbang | tandai daftar cetak "RAHASIA, data pribadi", catat jumlah salinan | jumlah salinan tercatat |
| Petugas | HP pemindai: beranda hijau, Antrean "Kosong", Daftar offline diperbarui, suara aktif, baterai minimal 80% | dicek kepala gerbang per HP |
| Kepala gerbang | setelah tiket berlaku (3 jam sebelum mulai): pindai tiket milik panitia | **Valid**, dan angka Hadir di panel bertambah |
| Teknis | `/api/readyz` 200, alert sepi, on-call siaga dengan laptop dan akses server | dicatat |
| Meja bantuan | laptop masuk panel (menu Kehadiran), daftar cetak, lembar catatan gerbang, pulpen | siap |

### Saat acara

- Kepala gerbang memantau panjang antrean dan layar petugas. Tiap 30 menit: angka Hadir di panel naik sesuai arus masuk, **Tiket belum tersinkron** tetap 0, dan tidak ada HP dengan antrean menumpuk.
- Penanggung jawab teknis memantau alert dan panel admin **Integrasi**. Tidak ada deploy dan tidak ada perubahan `.env` kecuali darurat (bagian 4).
- Semua kejadian di luar alur normal dicatat pencatat: jam, gerbang, jenis kejadian, tindakan. Kode tiket boleh dicatat; nama, NPM, dan nomor HP tidak.
- Gangguan ditangani sesuai matriks bagian 5.

### Pasca acara (hari-H sampai H+7)

| Kapan | Siapa | Langkah |
|---|---|---|
| sebelum event ditutup | kepala gerbang | setiap HP: Antrean "Kosong"; kartu **Pemindaian gagal kirim** dan **Hasil sinkron offline perlu dicek** sudah dicatat ([sop-gerbang.md](sop-gerbang.md) bagian 8) |
| sebelum event ditutup | meja bantuan | backfill daftar cetak (bagian 6) |
| saat menutup | panitia | **Tutup event**: dialog menampilkan jumlah hadir, tidak hadir, nama perlu dicek, dan tiket belum tersinkron. Penutupan sebelum jadwal selesai butuh konfirmasi di dialog panel versi baru; bila tombol ditolak, tunggu jadwal selesai atau biarkan tertutup otomatis 2 jam setelahnya |
| hari-H | panitia | sertifikat: jumlah **Sertifikat terbit** sama dengan Hadir; perbaiki nama yang perlu dicek lewat terbit ulang ([panduan-panitia.md](panduan-panitia.md) bagian 6) |
| hari-H | teknis | `scripts/ops/backup.sh --reason pasca-acara`; panel Integrasi: `certificate_missing` 0 |
| H+1 sampai H+3 | panitia | klaim hadir susulan dari peserta yang tidak tercatat (bagian 6) |
| H+1 sampai H+7 | bendahara | antrean pembayaran perlu ditinjau kosong; setiap pengecualian pengembalian dana diputuskan dengan alasan; setoran ke bendahara dicatat; ringkasan LPJ diunduh ([panduan-panitia.md](panduan-panitia.md) bagian 7) |
| paling lambat H+7 | kepala gerbang dan pengendali data | daftar hadir cetak dikumpulkan dan dihancurkan, berkas unduhan dihapus dari laptop, pemusnahan dicatat (tanggal, jumlah salinan, siapa) |
| H+7 | ketua | evaluasi: kronologi gangguan, waktu antre, jumlah check-in manual, throughput tiket per menit; perbarui dokumen ini bila ada pelajaran |

## 4. Freeze deploy dan perubahan

- **Otomatis:** `scripts/ops/deploy.sh` menolak deploy (exit 5) bila ada event terbit atau tertutup dalam jendela 00:00 H-1 sampai 24:00 H+1. Bila DB tidak terbaca, deploy juga ditolak.
- **Server bersama:** selama jendela yang sama, minta pemilik layanan lain di server menunda build Jenkins, deploy proyek lain, `docker system prune`, pembaruan paket host, dan reboot. Server ini menjalankan banyak kontainer lain, dan beban atau restart mereka ikut memengaruhi event.
- **Perubahan `.env`:** juga dibekukan, karena `docker compose up -d` setelah mengubah `.env` membuat ulang kontainer. Ubah sebelum H-1, termasuk kuota email dan batas per IP.
- **Freeze tambahan:** misalnya saat puncak pendaftaran, `echo "<alasan>" > ~/.local/state/eventbemhim/FREEZE`; hapus berkas itu untuk mengakhiri.
- **Darurat** (bug kritis yang menghentikan gerbang atau pembayaran): `scripts/ops/deploy.sh <tag> --allow-freeze "<alasan>"` atas persetujuan ketua panitia dan penanggung jawab teknis. Alasan tercatat di riwayat deploy. Rollback (`scripts/ops/deploy.sh --rollback`) tidak diblokir freeze.

## 5. Matriks cadangan

| Situasi | Tanda | Tindakan segera | Siapa | Pemulihan dan catatan |
|---|---|---|---|---|
| Sinyal venue lemah | layar kuning **Menunggu sinyal**, atau **Lolos offline** dari daftar offline | pindahkan HP ke hotspot petugas; kebijakan MENUNGGU SINYAL ([sop-gerbang.md](sop-gerbang.md) bagian 5) | petugas, kepala gerbang | antrean HP terkirim otomatis saat sinyal kembali; periksa kartu **Hasil sinkron offline perlu dicek** |
| Server atau aplikasi bermasalah | alert, `/api/readyz` 503 atau gateway 502, layar **Belum terverifikasi**, panel tidak terbuka | on-call: `docker compose ps -a`, log service yang tidak sehat, `docker compose restart <service>` atau `up -d`; deploy terakhir penyebabnya: `scripts/ops/deploy.sh --rollback` ([runbook.md](runbook.md)) | teknis | lebih dari 10 menit belum pulih: kepala gerbang mengaktifkan daftar hadir cetak. HP tetap memindai; antrean terkirim setelah server pulih. Backfill bagian 6 |
| Situs tidak terjangkau dari luar, server sehat | `curl http://127.0.0.1:3017/gw-healthz` dari server sukses, URL publik gagal | cek status Cloudflare, DNS, dan nginx-proxy host; jangan mengubah stack aplikasi | teknis | sama dengan baris di atas dari sisi gerbang |
| Sistem absensi mitra mati | panel terbuka tetapi HP **Belum terverifikasi**; health `absensi` tidak `ok` | `docker compose logs --tail=200 absensi absensi-db`; `docker compose up -d absensi` | teknis | check-in manual di panel tetap bisa (sinkron ke mitra dicoba ulang). Antrean HP terkirim setelah absensi pulih |
| Tiket tidak terbit setelah bayar | peserta lunas tanpa tiket; Integrasi `confirmed_no_ticket` atau `dlq` lebih dari 0 | ikuti bagian DLQ di [runbook.md](runbook.md); jangan purge DLQ | teknis | setelah tiket terbit, peserta dipindai biasa atau check-in manual |
| HP pemindai rusak, hilang, atau baterai habis | HP mati, kamera rusak | pakai HP cadangan; HP hilang: **Cabut perangkat** di panel | kepala gerbang | antrean di HP rusak terkirim bila HP bisa dibuka lagi di tempat bersinyal; HP hilang ditangani sebagai insiden data pribadi bila daftar atau panel terbuka di HP itu |
| Perangkat tercabut atau kedaluwarsa | layar **Perangkat dicabut** | buat perangkat baru di panel, pasang ulang | panitia | pemindaian tertahan pindah ke **Pemindaian gagal kirim**; kode pendeknya dicatat hadir lewat check-in manual |
| Jadwal atau lokasi berubah mendadak | panitia mengubah event di panel | peserta otomatis diberi email; periksa peringatan perangkat gerbang yang kedaluwarsa lebih awal dan buat perangkat baru bila muncul | panitia | tiket ikut disinkronkan ulang otomatis |
| Peserta lupa HP | peserta di meja bantuan | [sop-gerbang.md](sop-gerbang.md) bagian 6.1 | meja bantuan | alasan check-in tanpa data pribadi |
| Gangguan pembayaran Tripay | peserta tidak bisa membayar, atau sudah bayar tetapi status menunggu | [sop-gerbang.md](sop-gerbang.md) bagian 6.4; bendahara memeriksa dasbor Tripay dan antrean pembayaran perlu ditinjau | bendahara | jangan mencatat pembayaran manual untuk uang yang dibayar lewat Tripay (menjadi pembayaran ganda) |
| Email tidak sampai | OTP atau tiket tidak diterima | peserta membuka tiket di aplikasi (menu Tiket) atau minta panitia kirim ulang email tiket; teknis memeriksa health `email` dan email tertunda di panel Integrasi | teknis | kuota terlewati: email ditunda, bukan dibuang; jangan menaikkan kuota di atas limit penyedia |
| Panitia tidak bisa masuk panel | sesi habis, lupa sandi | masuk ulang atau "Lupa kata sandi" (OTP ke email); akun cadangan panitia lain | panitia | sesi admin berumur 12 jam sejak masuk; masuk ulang sebelum gerbang dibuka |
| Antrean gerbang panjang | waktu tunggu lebih dari 5 menit | buka jalur tambahan dengan HP cadangan; satu petugas khusus mengetik kode pendek | kepala gerbang | catat jam dan panjang antrean untuk evaluasi |
| Listrik venue padam | HP dan laptop hanya dari baterai | powerbank; daftar hadir cetak bila laptop meja bantuan mati | kepala gerbang | backfill bagian 6 |
| Daftar hadir cetak atau HP petugas hilang | salinan tidak kembali | laporkan ke pengendali data saat itu juga | pengendali data | [pdp-incident.md](pdp-incident.md); T0 dihitung sejak diketahui |
| Event harus ditunda atau dibatalkan | keputusan ketua | ubah jadwal, atau batalkan event dengan alasan di panel; peserta diberi email otomatis | ketua | pembayaran peserta lunas pada event batal otomatis dicatat sebagai pengecualian pengembalian dana untuk diputuskan panitia ([panduan-panitia.md](panduan-panitia.md) bagian 7) |

## 6. Backfill kehadiran setelah gangguan

Backfill mencatat hadir peserta yang masuk lewat daftar hadir cetak, atau yang pemindaiannya gagal terkirim.

1. **Tunggu antrean HP terkirim dulu.** Pastikan semua HP pemindai sudah tersambung dan Antrean "Kosong". Pemindaian dari antrean dicatat dengan jam pindai aslinya, jadi tidak perlu diketik ulang.
2. Kumpulkan sumber: baris yang dicentang di daftar hadir cetak, kode pendek di kartu **Pemindaian gagal kirim**, dan catatan meja bantuan.
3. Catat hadir satu per satu lewat Check-in manual dengan alasan baku tanpa data pribadi, misalnya "Daftar cetak Gerbang A, server mati 08.10 sampai 08.40". Peserta yang ternyata sudah tercatat dijawab "Peserta ini sudah tercatat hadir"; lewati saja.
4. Jumlah banyak atau panel belum punya pencarian: penanggung jawab teknis memakai `scripts/ops/hari-h.sh hadir` dengan berkas daftar yang sama dengan yang dicetak (bagian 8).
5. Jam hadir yang tercatat adalah jam input, bukan jam masuk sebenarnya. Jam sebenarnya tetap ada di daftar cetak yang diarsipkan sampai dimusnahkan.
6. Cocokkan jumlah: Hadir di panel = pindaian ditambah check-in manual. Selisih dicatat di evaluasi.
7. Backfill boleh setelah event ditutup; sertifikat tetap terbit untuk kehadiran yang dicatat belakangan.

**Klaim hadir susulan.** Peserta yang hadir tetapi tidak tercatat (misalnya HP petugas mati sebelum antreannya terkirim) menghubungi kontak panitia paling lambat H+3. Panitia memverifikasi dengan daftar cetak, lembar catatan gerbang, atau kesaksian petugas, lalu mencatat hadir dengan alasan "Klaim susulan, diverifikasi daftar cetak". Klaim tanpa bukti diputuskan ketua panitia.

## 7. Gangguan pembayaran

| Kasus | Tindakan |
|---|---|
| Kanal Tripay tertentu gangguan saat pendaftaran | peserta memilih kanal lain; umumkan di kanal resmi bila semua kanal mati. Kode bayar yang sudah dibuat tetap berlaku sampai batas waktunya |
| Sudah bayar, status masih menunggu | peserta mengetuk **Cek status** di halaman pendaftarannya; worker juga merekonsiliasi otomatis. Bendahara memeriksa dasbor Tripay dengan nomor referensi `EBH-...` dan antrean pembayaran perlu ditinjau |
| Nominal tidak cocok atau status di Tripay tidak pasti | pembayaran masuk antrean perlu ditinjau; bendahara memilih cek ulang, terima, catat sebagai pengecualian, atau tutup tanpa efek uang |
| Bayar setelah batas waktu | diterima otomatis bila kursi masih ada; bila kuota penuh, dicatat sebagai pengecualian pengembalian dana |
| Pembayaran ganda | dicatat otomatis sebagai pengecualian pengembalian dana |
| Pembayaran tunai di tempat | hanya bila diputuskan panitia; kuitansi bernomor; dicatat lewat konfirmasi pembayaran manual atau pendaftaran di tempat. Tidak pernah untuk uang yang dibayar lewat Tripay |

Tripay tidak punya API pengembalian dana. Pengecualian diputuskan panitia setelah acara dan transfernya dilakukan di luar sistem ([panduan-panitia.md](panduan-panitia.md) bagian 7).

## 8. Lampiran teknis untuk penanggung jawab teknis

Semua perintah dijalankan di server, dari `/home/dandi/eventbemhim`.

### 8.1 Cek cepat

```bash
scripts/ops/deploy.sh --status          # versi berjalan, freeze, backup terakhir
scripts/ops/deploy.sh --smoke           # gw-healthz, healthz, readyz, readyz internal, /, /absensi/, /metrics 404
docker compose ps -a                    # service sehat, one-shot Exited (0)
curl -fsS http://127.0.0.1:3017/api/readyz && echo
docker compose logs --since 15m --tail=200 api worker absensi gateway
```

Kesehatan per sistem dan tahap alur macet butuh token admin ([runbook.md](runbook.md) bagian "Token admin dari terminal"): `GET /api/v1/admin/system/health` dan `GET /api/v1/admin/integrations/flows`.

### 8.2 Jalur cadangan: `scripts/ops/hari-h.sh`

Dipakai bila panel belum punya tombol unduh/cetak daftar hadir atau pencarian di Check-in manual, atau untuk backfill dalam jumlah banyak. Skrip meminta email dan sandi akun panitia (anggota org event itu) di terminal; sandi dan token tidak pernah muncul di argumen proses atau berkas. Akun admin tanpa keanggotaan org tidak bisa dipakai bila `ADMIN_REQUIRE_GOOGLE=true`, jadi siapkan akun panitia bersandi sebelum hari-H.

```bash
# T-2 jam: unduh daftar terkonfirmasi (satu ekspor, diaudit) -> JSON untuk backfill + HTML untuk dicetak
scripts/ops/hari-h.sh ekspor 'https://bemhim.dandi.biz.id/panel/<ORG_ID>/events/<EVENT_ID>/kehadiran'
#   berkas: ~/eventbemhim-hari-h/daftar-hadir-<EVENT_ID>-<UTC>.json dan .html (folder 700, berkas 600)
#   buka .html di peramban, Cetak (A4). Kolom Centang, Jam, dan Paraf diisi tangan di gerbang.

# Setelah gangguan: catat hadir nomor baris yang dicentang di daftar cetak (berkas JSON yang SAMA)
scripts/ops/hari-h.sh hadir --data ~/eventbemhim-hari-h/daftar-hadir-<EVENT_ID>-<UTC>.json \
  --no '3,15,27-31' --alasan 'Daftar cetak Gerbang A, server mati 08.10 sampai 08.40' --dry-run   # periksa dulu
scripts/ops/hari-h.sh hadir --data ~/eventbemhim-hari-h/daftar-hadir-<EVENT_ID>-<UTC>.json \
  --no '3,15,27-31' --alasan 'Daftar cetak Gerbang A, server mati 08.10 sampai 08.40'
#   alternatif: --kode 'AB12CD34,EF56GH78' (kode tiket dari kartu Pemindaian gagal kirim)
```

`ORG_ID` dan `EVENT_ID` terlihat di alamat halaman panel event (`/panel/<ORG_ID>/events/<EVENT_ID>/...`); `ORG_ID` ikut tersimpan di berkas JSON, jadi `hadir` tidak memerlukan `--org`. Bawaannya skrip memanggil `http://127.0.0.1:3017` (dari server, tanpa Cloudflare); dari laptop di venue pakai `--url https://bemhim.dandi.biz.id`. Butuh `curl` dan `jq`. Bantuan lengkap: `scripts/ops/hari-h.sh --help`. Paling praktis dijalankan dari laptop panitia yang tersambung ke printer (`--url https://bemhim.dandi.biz.id`); bila dijalankan di server, salin berkas `.html` ke laptop lewat `scp` lalu hapus salinan di server setelah dicetak. Berkas JSON yang sama harus tersedia di tempat backfill dijalankan.

Perilaku `hadir` yang perlu diketahui:

- Semua nomor atau kode harus ada di berkas; bila satu saja tidak ditemukan, tidak ada yang dicatat (exit 2).
- Baris yang tidak terkonfirmasi dilewati. Peserta yang ternyata sudah tercatat (dipindai sebelum server mati, atau antrean HP sudah terkirim) dihitung "sudah tercatat", bukan galat.
- Alasan wajib 5 sampai 200 karakter dan ditolak bila tampak memuat email atau deretan angka panjang (NPM, nomor HP), karena alasan masuk audit.
- Tanpa terminal (mis. lewat skrip) wajib `--yes`. Token yang kedaluwarsa di tengah backfill panjang diperbarui otomatis sekali.
- Keluaran hanya nomor baris dan kode tiket, tanpa nama. Kode keluar: 0 sukses, 1 ada baris gagal (ulangi perintah yang sama; yang sudah tercatat akan dilewati), 2 pemakaian salah, 3 login gagal.

Penomoran baris hanya berlaku untuk berkas JSON yang dipakai mencetak. Jangan mengekspor ulang lalu memakai nomor dari cetakan lama, karena pendaftaran baru bisa menggeser urutan. Hapus folder `~/eventbemhim-hari-h` setelah backfill selesai dan diverifikasi (paling lambat H+7).

### 8.3 Pemulihan lebih berat

- Rollback versi aplikasi: [runbook.md](runbook.md) bagian "Deploy dan rollback".
- Restore data: [backup.md](backup.md) bagian 8. Restore saat acara berjalan membuang data setelah waktu set backup (pendaftaran, pembayaran, kehadiran), jadi hanya dipakai bila data rusak, atas keputusan ketua panitia dan penanggung jawab teknis. Setelah restore, minta panitia menekan **Sinkronkan ulang gerbang**.
- Insiden data pribadi: [pdp-incident.md](pdp-incident.md).
