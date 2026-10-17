# Paket Presentasi: Eka Wibawa (USULAN)

Dibangkitkan `docs/tools/build-paket.mjs` dari `docs/slides/outline.json` dan `docs/slides/QA.md`; jangan disunting manual. Pembagian pembicara berstatus USULAN pembagian presentasi, bukan klaim siapa menulis kode atau teks.

Slide 7, 8; durasi 100 detik (1:40).

## Slide 7: Technology stack: Tripay vs Midtrans/Xendit

Durasi 50 detik; bab 3.3.

- Go, React, PostgreSQL, RabbitMQ, nginx, Docker Compose
- Tripay: merchant sandbox sudah tersedia
- Midtrans/Xendit cukup adaptor baru lewat payment.Provider

Naskah: Bandingkan pilihan dengan anjuran dosen (Node.js/Express, Python/FastAPI, PHP, SQLite, HTMX). Jelaskan ADR-0002 dan Branch by Abstraction [10]. Label: transaksi sandbox nyata + callback ditandatangani tripaysim.

## Slide 8: Integration patterns

Durasi 50 detik; bab 3.4.

- Pola kunci: event/webhook chain, 360-degree view, sertifikat otomatis
- Outbox, Standard Webhooks, quorum queue + DLQ
- Rekonsiliasi harian, email berkuota, pemindai luring

Naskah: Ikuti sequence langkah 5 sampai 11. Jelaskan alasan koreografi dan cara menutup kelemahannya: correlation_id, v_registration_lifecycle, deteksi alur macet, audit berantai [6]. Tambahkan tiga mekanisme produksi: rekonsiliasi harian menutup callback yang hilang, email melebihi kuota ditunda bukan dibuang, dan pemindai luring menyimpan antrean pindai sampai jaringan pulih (store-and-forward).

## Tanya jawab

**Q8. Dosen menganjurkan Midtrans/Xendit. Mengapa Tripay?** (pemilik)

- Keputusan pengguna: merchant Tripay *sandbox* sudah tersedia (ADR-0002).
- Pola integrasinya setara: buat transaksi lewat REST, status kembali lewat *callback* asinkron [8].
- Antarmuka `payment.Provider` membuat Midtrans atau Xendit cukup ditambahkan sebagai adaptor (*Branch by Abstraction* [10]); adaptor Midtrans tidak dibangun di prototipe.
- Label klaim: "transaksi sandbox nyata + callback ditandatangani tripaysim".

**Q9. RabbitMQ juga terpusat. Apa bedanya dengan ESB yang ditolak?** (pemilik)

- *Broker* hanya merutekan pesan; tidak ada logika bisnis, transformasi, atau orkestrasi di dalamnya.
- Dengan *transactional outbox* dan *quorum queue* (Tabel 3.3 baris 4 dan 6), *broker* mati hanya menunda proses, tidak menghilangkan pesan.
- ESB ditolak karena titik gagal tunggal, beban tata kelola, dan biaya [10].

**Q10. P5 menyebut orkestrasi cocok bila *audit trail* penting. Mengapa memilih koreografi?** (pemilik)

- Hibrida: *event* internal dikoreografikan, sedangkan inti menjadi koordinator terhadap Tripay dan absensi lewat ACL.
- Keterlacakan dipenuhi tanpa mesin orkestrasi: `correlation_id = registration_id`, `v_registration_lifecycle`, deteksi alur macet, dan rantai audit HMAC (baris Keterlacakan pada Tabel 3.5).
- Temporal atau Camunda terlalu berat untuk satu *host* dan menambah titik gagal tunggal.

**Q11. Bagaimana mencegah *callback* ganda atau pembayaran dobel?** (pemilik)

- Satu fungsi penerap status dipakai bersama oleh *callback*, *sweeper*, dan tombol cek status; status hanya maju.
- Indeks unik parsial untuk transaksi aktif, header `Idempotency-Key`, dan *ledger* unik per sumber mencegah efek ganda.
- Uji: *callback* yang sama dikirim berulang tidak menggandakan tiket atau *ledger* (FR-02).

**Q12. Bagaimana mencegah kursi melebihi kapasitas saat pendaftaran bersamaan?** (pemilik)

- Kursi diambil dalam transaksi dengan `SELECT ... FOR UPDATE` pada baris *event*, lalu jumlah aktif dibandingkan kapasitas.
- Kursi ditahan sementara (`hold_until`) selama pembayaran berjalan; kedaluwarsa dilepas oleh *sweeper*.

Pendukung untuk: Q19 (pemilik Muhamad Bustomi).

## Cek sebelum tampil

- Baca label wajib: Tripay "transaksi sandbox nyata + callback ditandatangani tripaysim"; Google "diuji dengan fake OIDC; login live diverifikasi setelah Console dikonfigurasi".
- Angka hanya dari slide (sumber `metrics.json`); jangan menyebut angka lain.
- Jangan menampilkan sandi, token, isi `.env`, atau alamat surel asli di layar.
