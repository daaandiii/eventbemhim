# SOP gerbang hari-H

Dokumen ini untuk petugas gerbang, petugas meja bantuan, dan kepala gerbang. Ringkasan satu halaman untuk dicetak ada di [kartu-gerbang.html](kartu-gerbang.html) (buka di Chrome, lalu Cetak, kertas A4). Linimasa hari-H, matriks cadangan, dan eskalasi ada di [hari-h.md](hari-h.md). Cara memakai panel untuk seluruh siklus event ada di [panduan-panitia.md](panduan-panitia.md).

Prinsip gerbang: **antrean tetap jalan, data kehadiran tetap lengkap**. Bila ragu, peserta diarahkan ke meja bantuan, bukan ditahan di jalur pindai.

## 1. Peran

| Peran | Tugas | Pegangan |
|---|---|---|
| Petugas gerbang (satu orang per HP pemindai) | memindai tiket dan bertindak sesuai tabel bagian 4 | HP terpasang sebagai perangkat, powerbank, kartu gerbang |
| Petugas meja bantuan | peserta lupa HP, tiket bermasalah, pembayaran, pendaftaran di tempat | laptop atau HP yang sudah masuk panel (menu **Kehadiran**), daftar hadir cetak, lembar catatan gerbang |
| Kepala gerbang | memutuskan kasus di luar tabel, mengaktifkan mode cadangan, menghubungi penanggung jawab teknis | lembar kontak, daftar hadir cetak, kartu gerbang |

Nama dan nomor HP tidak ditulis di repo. Isi lembar kontak ([hari-h.md](hari-h.md) bagian 2), lalu tulis tangan di kartu cetak.

## 2. Sebelum gerbang dibuka

### Pasang perangkat (H-1 sore atau pagi hari-H)

1. Panitia membuka panel, pilih event, menu **Gerbang & perangkat**, lalu **Tambah perangkat**. Buat satu perangkat per HP dengan label yang jelas, misalnya "Gerbang A1", "Gerbang A2", "Meja bantuan", ditambah satu "Cadangan". Kosongkan masa berlaku agar mengikuti jadwal event (bawaan: mulai 3 jam sebelum acara sampai 2 jam setelah acara selesai).
2. Kode pemasangan hanya tampil sekali dan berlaku **15 menit**. Di HP petugas, buka `https://bemhim.dandi.biz.id/absensi/` di **Chrome (Android) atau Safari (iPhone)**. Jangan dari dalam WhatsApp atau Instagram: pemindai menampilkan peringatan kuning "Buka di Chrome atau Safari" karena kamera dan penyimpanan kunci perangkat bisa gagal di sana. Pindai QR pemasangan di layar panel, atau ketik kode 8 karakter.
3. Di beranda pemindai, periksa **Status perangkat**: Perangkat (label benar), Berlaku, Kamera, Pembaca QR, Layar tetap menyala, Suara hasil pindai, Antrean "Kosong", dan Daftar offline "N tiket, diperbarui HH.MM WIB".
4. iPhone yang memakai "Tambahkan ke Layar Utama": pasang perangkat dari ikon itu, karena penyimpanannya terpisah dari Safari.
5. Uji tanpa memakai tiket: lebih dari 3 jam sebelum acara, pindai satu tiket asli. Hasil yang benar **Belum berlaku**, dan tiket tidak terpakai. Setelah tiket berlaku (3 jam sebelum mulai), uji dengan tiket milik panitia sendiri: hasilnya **Valid**, dan angka **Hadir** di panel Kehadiran bertambah.

Perangkat tetap terpasang walau tab ditutup, sampai masa tugasnya berakhir. Bila HP dipasang ulang, kode pemasangan baru diminta dari panel.

### 30 menit sebelum dibuka

- Baterai minimal 80%, powerbank tersambung, kecerahan layar tinggi, mode hemat daya mati.
- HP tersambung ke **hotspot khusus petugas**, bukan Wi-Fi peserta. Muat ulang beranda pemindai; semua status hijau.
- Ikon suara tidak dicoret (bunyi hasil pindai membantu di gerbang ramai).
- Daftar offline diperbarui kurang dari 30 menit lalu. Lewat 30 menit, statusnya kuning: sambungkan ke hotspot dan tunggu sebentar.
- Kepala gerbang memegang daftar hadir cetak dan lembar catatan gerbang ([hari-h.md](hari-h.md) langkah T-2 jam).

## 3. Aturan umum

- **Jangan menutup tab pemindai.** Jangan memakai mode penyamaran, "Hapus data situs", atau aplikasi pembersih memori. Pemindaian yang belum terkirim tersimpan di HP ini dan baru dikirim saat halaman pemindai terbuka.
- Satu HP untuk satu event dalam satu waktu. Jangan memasang HP ke event lain sebelum antreannya kosong.
- HP pinjaman: setelah tugas, ketuk **Lepas perangkat dari HP ini**, lalu minta panitia mencabut perangkatnya di panel.
- Jangan memotret layar panel atau daftar hadir, dan jangan mengirim daftar hadir lewat grup chat. Isinya data pribadi peserta.
- Satu tiket untuk satu orang. Tangkapan layar tiket tetap bisa dipindai, tetapi pemakaian kedua selalu tampil **Sudah dipakai**.

## 4. Arti layar dan tindakan

| Layar (warna) | Arti | Tindakan petugas gerbang |
|---|---|---|
| **Valid** (hijau) | tiket diterima server | persilakan masuk |
| **Lolos offline** (centang putus-putus) | tiket cocok dengan daftar offline di HP ini; server memeriksa saat sinyal kembali | persilakan masuk |
| **Sudah tercatat** (netral) | pemindaian yang sama baru saja diterima perangkat ini | peserta sudah tercatat; persilakan masuk, tidak perlu pindai ulang |
| **Sudah dipakai** (oranye), dengan jam dan nama perangkat | tiket sudah dipakai sebelumnya | jangan diloloskan; arahkan ke meja bantuan (bagian 6.2) |
| **Ditolak**: tiket untuk event lain, atau tiket sudah dicabut | tiket bukan untuk event ini atau sudah tidak berlaku (batal, event batal) | arahkan ke meja bantuan |
| **Belum berlaku** | jam sekarang di luar masa berlaku tiket (mulai 3 jam sebelum acara) | minta menunggu; bila acara sudah dekat tetapi tetap muncul, hubungi kepala gerbang |
| **Kedaluwarsa** | masa berlaku tiket sudah lewat | arahkan ke meja bantuan |
| **Tidak dikenal** | kode tidak terdaftar | pindai ulang sekali atau ketik kode pendek di bawah QR; tetap tidak dikenal: meja bantuan |
| **Tidak ada di daftar** (saat offline) | kode tidak ada di daftar offline HP ini | arahkan ke meja bantuan |
| **Format salah** | yang dipindai bukan kode tiket (QR lain, gambar terpotong) | minta peserta membuka QR tiket yang benar, atau ketik kode pendek |
| **Menunggu sinyal** (kuning) | HP tidak mendapat jawaban sama sekali; tiket belum diperiksa | ikuti kebijakan bagian 5 |
| **Belum terverifikasi** (kuning) | ada jawaban, tetapi bukan dari sistem absensi (gangguan server, CDN, atau proxy) | ikuti kebijakan bagian 5 dan laporkan ke kepala gerbang bila berulang |
| **Tidak bisa diperiksa** | sistem absensi menolak memeriksa pindaian ini | arahkan ke meja bantuan |
| **Input manual dikunci** | terlalu banyak kode salah diketik dari HP ini | tunggu hitung mundur, pakai kamera; kode yang terakhir diketik belum diperiksa |
| **Perangkat dicabut** atau "Masa tugas perangkat ... sudah berakhir" | HP ini tidak bisa memindai lagi | berhenti memindai, lapor kepala gerbang (bagian 7) |

Pemindaian yang tertunda dikirim otomatis. Lencana "N pemindaian menunggu dikirim" di bilah pemindai menunjukkan jumlahnya.

## 5. Kebijakan MENUNGGU SINYAL

Status kuning **Menunggu sinyal** atau **Belum terverifikasi** muncul bila HP tidak bisa memeriksa tiket ke server dan tidak ada daftar offline yang bisa dipakai. Bila daftar offline tersedia, HP memutuskan sendiri: **Lolos offline** atau **Tidak ada di daftar**.

Kebijakan bawaan berikut berlaku sampai penanggung jawab event menetapkan lain di lembar kontak ([manual-steps.md](manual-steps.md) langkah 16):

1. **Pulihkan sinyal lebih dulu.** Pindahkan HP ke hotspot petugas. Satu HP cadangan yang tersambung ke jaringan lain dipakai bergantian bila perlu.
2. **Mode longgar (bawaan).** Kode yang terbaca (bukan "Format salah") di layar kuning: persilakan masuk, lalu ketuk **Pindai berikutnya**. Antrean tidak ditahan. Pemindaian disimpan dan dikirim saat sinyal kembali.
3. **Mode ketat (pilihan kepala gerbang).** Dipakai untuk event berbayar yang kapasitas ruangnya penuh. Peserta di layar kuning diarahkan ke meja bantuan: namanya dicari di daftar hadir cetak dan identitasnya dicek. Kepala gerbang mengumumkan peralihan mode ke semua petugas.
4. **Setelah sinyal kembali.** Kepala gerbang memeriksa beranda tiap HP: kartu **Hasil sinkron offline perlu dicek** dan **Pemindaian gagal kirim**. Di panel, periksa angka **Ditolak** di menu Kehadiran dan widget **Pemindaian terbaru** di menu Gerbang & perangkat. Hasil "Sudah dipakai" yang muncul setelah sinkron berarti satu tiket dipakai dua kali. Catat kode tiket dan jamnya di lembar catatan gerbang sebagai insiden gerbang (tanpa nama peserta). Pengejaran ke dalam ruangan hanya bila diputuskan kepala gerbang.

Alasan memilih mode longgar sebagai bawaan: menahan semua peserta saat sinyal jenuh membuat antrean macet, sedangkan risiko tiket dipakai dua kali tetap terdeteksi setelah sinkron dan dibatasi oleh daftar offline.

## 6. Meja bantuan

Check-in manual di panel: menu **Kehadiran**, bagian **Check-in manual**. Alasan wajib 5 sampai 200 karakter dan dicatat di audit, jadi **jangan menulis nama, NPM, nomor HP, atau email di kolom alasan**. Contoh alasan yang baik: "Lupa HP, identitas dicek di meja" atau "Daftar cetak Gerbang A saat server mati".

Catatan: pencarian nama, email, dan kode tiket di Check-in manual memerlukan panel versi terbaru. Bila panel Anda masih menampilkan daftar pilihan (hanya 50 pendaftar terbaru), minta penanggung jawab teknis memakai jalur cadangan ([hari-h.md](hari-h.md) bagian 8).

### 6.1 Peserta lupa HP atau tiket tidak bisa dibuka

1. Tanyakan nama dan email yang dipakai mendaftar. Minta kartu identitas (KTM, KTP, atau kartu pelajar).
2. Cari di Check-in manual (nama, email, atau kode tiket bila peserta punya cetakannya).
3. Ditemukan, status terkonfirmasi, dan belum hadir: cocokkan nama dengan kartu identitas (dan NPM bila event mewajibkan NPM; NPM lengkap ada di daftar hadir cetak). Cocok: **Catat hadir** dengan alasan "Lupa HP, identitas dicek di meja". Persilakan masuk.
4. Ditemukan tetapi **sudah hadir**: kemungkinan tiketnya sudah dipakai orang lain. Serahkan ke kepala gerbang dan catat di lembar catatan (kode tiket dan jam, tanpa nama).
5. Tidak ditemukan: periksa ejaan dan kemungkinan email lain. Masih tidak ada: lihat bagian 6.4 (belum bayar) atau 6.5 (pendaftaran di tempat).

Peserta yang memegang HP tetapi tidak bisa masuk akun bisa membuka email "Tiket Anda untuk ... sudah siap" yang memuat QR dan kode tiket. Jangan meminjamkan HP panitia untuk peserta masuk ke akunnya.

### 6.2 Tiket "Sudah dipakai"

Layar menunjukkan jam dan perangkat pemakaian pertama.

- Peserta keluar-masuk: bila panitia memakai gelang atau cap tangan, peserta yang bertanda boleh masuk tanpa dipindai ulang. Tanpa tanda, cocokkan identitas dengan nama di tiket (cari kode tiketnya di panel atau daftar cetak). Cocok: persilakan masuk.
- Identitas tidak cocok (tiket dipakai orang lain): jangan diloloskan. Pemegang tiket asli yang datang belakangan dibantu lewat 6.1 dan diputuskan kepala gerbang. Catat insiden tanpa nama.

### 6.3 "Tidak dikenal", "Ditolak", "Kedaluwarsa", atau "Tidak ada di daftar"

1. Ketik kode pendek dari tiket peserta di panel (pencarian kode tiket) untuk melihat statusnya.
2. Status **Dibatalkan** atau tiket dicabut (misalnya pendaftaran batal, event batal): peserta tidak memegang tiket berlaku. Jelaskan dengan sopan dan arahkan ke kontak panitia untuk urusan pembayaran.
3. Status **Menunggu pembayaran** atau **Kedaluwarsa**: lanjut ke 6.4.
4. Kode tidak ditemukan sama sekali: tiket palsu atau salah event. Serahkan ke kepala gerbang.
5. "Tidak ada di daftar" saat offline tetapi panel menunjukkan peserta terkonfirmasi: daftar offline HP itu belum diperbarui. Check-in manual di panel, lalu minta petugas memperbarui daftar (sambungkan ke hotspot).

### 6.4 Belum bayar, sudah bayar tetapi belum lunas, atau gangguan pembayaran

- **Menunggu pembayaran dan kode bayar masih berlaku**: peserta membayar dari aplikasinya. Setelah lunas, tiket terbit dalam 1 sampai 2 menit, lalu dipindai seperti biasa.
- **Mengaku sudah bayar lewat Tripay, status masih menunggu**: minta peserta membuka halaman pendaftarannya di aplikasi dan mengetuk **Cek status** pada pembayaran (paling sering sekali per 30 detik). Bendahara memeriksa antrean pembayaran perlu ditinjau di panel (bila sudah tersedia) atau dasbor Tripay, memakai nomor referensi di bukti bayar peserta.
- **Jangan pernah mencatat "pembayaran manual" untuk uang yang dibayar lewat Tripay.** Pembayaran manual hanya untuk uang tunai atau transfer yang diterima langsung oleh panitia. Mencatatnya untuk pembayaran Tripay membuat pembayaran ganda.
- **Status kedaluwarsa padahal sudah bayar** (bayar setelah batas waktu): sistem menerima otomatis bila kursi masih ada. Bila kuota penuh, pembayaran dicatat sebagai pengecualian untuk diputuskan bendahara setelah acara. Keputusan masuk atau tidaknya peserta di gerbang diambil kepala gerbang bersama bendahara. Catat kasusnya di lembar catatan dengan nomor referensi pembayaran, tanpa nama.
- **Kanal pembayaran Tripay sedang gangguan**: bila panitia membuka pembayaran tunai di tempat, terima uang dengan kuitansi bernomor lalu catat lewat konfirmasi pembayaran manual atau pendaftaran di tempat (6.5). Tanpa keputusan itu, peserta tidak bisa masuk sebagai peserta terdaftar.

Jangan menjanjikan pengembalian dana. Pembayaran ganda, pembayaran terlambat saat kuota penuh, dan event yang dibatalkan penyelenggara dicatat sistem dan ditinjau panitia; kasus lain diarahkan ke kontak panitia ([panduan-panitia.md](panduan-panitia.md) bagian 7).

### 6.5 Pendaftaran di tempat (hanya bila dibuka panitia)

Syarat: event terbit dan belum selesai, kuota masih ada, dan fitur pendaftaran di tempat sudah tersedia di panel versi Anda. Bila belum tersedia, jangan membuka pendaftaran di tempat.

1. Peserta membaca pemberitahuan privasi (`/privasi`, tunjukkan di layar atau cetakan) lebih dulu. Panitia menyatakan peserta sudah membacanya saat mengisi formulir.
2. Isi email (atau NPM akun yang sudah ada) dan nama lengkap. Email baru dibuatkan akun tamu; peserta bisa memakainya nanti lewat "Lupa kata sandi" dengan email yang sama.
3. Event berbayar: terima tunai atau transfer, isi nomor kuitansi atau referensi transfer sebagai bukti.
4. Tunggu tiket terbit (beberapa detik), lalu Check-in manual dengan alasan "Pendaftaran di tempat".

### 6.6 Bila panel tidak bisa dibuka: daftar hadir cetak

Dipakai saat server, internet venue, atau akun panitia bermasalah. Kepala gerbang yang mengaktifkan mode ini.

1. Cari nama peserta di daftar hadir cetak (urut abjad). Daftar memuat kode tiket dan status.
2. Cocokkan identitas. Status harus "Terkonfirmasi".
3. Isi kolom tanda di baris itu: centang, jam masuk, dan paraf petugas.
4. Peserta yang tidak ada di daftar: tolak dengan sopan atau catat di lembar pengecualian untuk diputuskan kepala gerbang.
5. Setelah sistem pulih, baris yang dicentang dicatat hadir lewat Check-in manual (backfill, [hari-h.md](hari-h.md) bagian 6). Jam yang tercatat di sistem adalah jam input; jam masuk sebenarnya tetap ada di daftar cetak.

Daftar hadir cetak adalah data pribadi: hanya kepala gerbang dan meja bantuan yang memegangnya, tidak ditinggal di meja, dan dikumpulkan kembali setelah acara.

## 7. Masalah perangkat

| Masalah | Tindakan |
|---|---|
| Kamera tidak bisa dipakai | ikuti petunjuk izin kamera di layar, lalu **Coba lagi**. Sementara itu pakai **Ketik kode manual** (kode 8 karakter di bawah QR; huruf O dibaca 0, I dan L dibaca 1) |
| Layar "Perangkat dicabut" atau masa tugas berakhir | berhenti memindai. Kepala gerbang meminta panitia membuat perangkat baru di panel, lalu HP dipasang ulang. Pemindaian yang belum terkirim pindah ke kartu **Pemindaian gagal kirim**; kode pendeknya dicatat untuk check-in manual |
| HP mati, rusak, atau hilang | pakai HP cadangan dengan perangkat "Cadangan". HP hilang: panitia segera **Cabut perangkat** di panel. Bila HP rusak masih bisa dinyalakan nanti, buka halaman pemindai di tempat bersinyal agar antreannya terkirim |
| Antrean tidak berkurang padahal ada sinyal | ketuk **Kirim sekarang** di kartu Pemindaian tertunda. Masih tertahan: lapor kepala gerbang (kemungkinan gangguan server, [hari-h.md](hari-h.md) bagian 5) |
| Daftar offline "Belum diunduh" atau "Event terlalu besar, hanya daring" | HP tidak bisa memutuskan saat offline; kebijakan bagian 5 berlaku penuh untuk HP ini |
| Peringatan "Buka di Chrome atau Safari" | salin tautan dan buka di Chrome atau Safari sebelum memasang. Kode pemasangan hanya bisa dipakai sekali |
| Antrean peserta panjang (lebih dari 5 menit menunggu) | kepala gerbang membuka jalur tambahan dengan HP cadangan, atau satu petugas khusus mengetik kode pendek |

## 8. Menutup gerbang

1. Setiap HP: status **Antrean "Kosong"**. Bila belum, sambungkan ke hotspot dan ketuk **Kirim sekarang**.
2. Laporkan ke kepala gerbang isi kartu **Pemindaian gagal kirim** dan **Hasil sinkron offline perlu dicek**. Kode pendek di kartu itu dipakai untuk check-in manual atau ditinjau. Setelah dicatat, daftar itu boleh dihapus dengan **Hapus daftar**.
3. Kepala gerbang menyerahkan daftar hadir cetak dan lembar catatan gerbang kepada penanggung jawab backfill.
4. Event ditutup panitia (atau otomatis 2 jam setelah jadwal selesai). Saat event ditutup, perangkat gerbang dicabut otomatis, jadi langkah 1 dan 2 wajib selesai lebih dulu. Kehadiran yang dicatat lewat check-in manual setelah event ditutup tetap mendapat sertifikat.
5. HP pinjaman: **Lepas perangkat dari HP ini**.

## 9. Kartu gerbang

Kartu satu halaman ([kartu-gerbang.html](kartu-gerbang.html)) merangkum bagian 2 sampai 5 dan 7, ditambah kolom kontak yang diisi tangan. Bila tabel di dokumen ini berubah, ubah kartunya juga.
