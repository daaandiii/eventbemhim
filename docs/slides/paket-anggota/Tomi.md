# Paket Presentasi: Muhamad Bustomi (USULAN)

Dibangkitkan `docs/tools/build-paket.mjs` dari `docs/slides/outline.json` dan `docs/slides/QA.md`; jangan disunting manual. Pembagian pembicara berstatus USULAN pembagian presentasi, bukan klaim siapa menulis kode atau teks.

Slide 11, 12; durasi 280 detik (4:40).

## Slide 11: Demo alur utama

Durasi 240 detik; bab 4.2.

- Daftar dan bayar sandbox → tiket terbit
- Pindai VALID, lalu pindai ulang SUDAH DIPAKAI
- Tutup event → sertifikat → /verify

Naskah: Putar video demo (berkas MP4 terpisah dari PPTX) atau jalankan live mengikuti docs/demo/STORYBOARD.md: tiga sistem, daftar dan consent, bayar dengan caption callback disimulasikan (CLI bertanda tangan HMAC), tiket terbit, pindai VALID lalu SUDAH DIPAKAI, tutup event dan sertifikat, view 360 dengan request_id, audit dan DLQ, URL. Batas demo empat menit tiga puluh detik.

## Slide 12: Bukti implementasi

Durasi 40 detik; bab 4.2.

- Uji otomatis lulus: 417 dari 417
- End-to-end API 20 dari 20, Playwright 20 dari 20
- TestSecurity_* lulus: 10 dari 10
- Cakupan Go: unit 27,4%, gabungan 54,3%

Naskah: Semua angka diambil dari metrics.json pada commit laporan. Jelaskan label Google: diuji dengan fake OIDC; login live diverifikasi setelah Console dikonfigurasi. Label Tripay: transaksi sandbox nyata + callback ditandatangani tripaysim. Uji keamanan TestSecurity_* menguji BOLA, BFLA, mass assignment, serta replay callback dan webhook; CI GitHub saat ini baru menjalankan uji unit, uji integrasi dijalankan lewat make dan pemeriksaan DoD.

## Tanya jawab

**Q19. Apa yang terjadi bila *worker* atau RabbitMQ mati saat acara?** (pemilik)

- *Event* tetap tersimpan di tabel *outbox* dan dikirim setelah layanan pulih.
- Pesan yang gagal melewati batas 5 kali masuk DLQ dan dapat dikirim ulang dari panel Integrasi (intip isi termasking, lalu kirim ulang dengan konfirmasi).

**Q20. Bila sistem absensi mati, bagaimana pemindaian di gerbang?** (pemilik)

- Validasi gerbang *offline* penuh berada di luar cakupan prototipe; kesehatan absensi terlihat di panel Integrasi.
- Bila yang mati sistem inti, mitra mengirim ulang *webhook* (*retry*) sehingga kehadiran tetap sampai.
- Mode *offline* masuk rekomendasi pengembangan.

**Q21. Apakah pembayaran dan login Google benar-benar berjalan?** (pemilik)

- Pembayaran: "transaksi sandbox nyata + callback ditandatangani tripaysim"; mode produksi diuji pengguna secara terpisah.
- Google: "diuji dengan fake OIDC; login live diverifikasi setelah Console dikonfigurasi".

**Q22. Berapa hasil uji dan cakupannya?** (pemilik)

- Total 417 dari 417 uji otomatis lulus: unit Go 226 (cakupan 27,4%), integrasi 44 dari 44 (cakupan gabungan 54,3%; 1 uji *flaky*, `TestDLQPeekAndRequeue`, lulus saat diulang dan tercatat di `metrics.json`), Vitest 127, Playwright 20; *end-to-end* API 20 dari 20; keamanan 10 dari 10.
- Semua angka dibangkitkan dari `metrics.json` (artefak `go test -json`, coverprofile, Vitest, Playwright, log `vertical-slice.sh`), bukan diketik manual.
- Bila ditanya cakupan unit yang rendah: logika lintas sistem (outbox, webhook, DLQ, sertifikat) diuji di uji integrasi dengan PostgreSQL dan RabbitMQ sungguhan, sehingga cakupan gabungan lebih tinggi.

**Q23. Bagaimana keaslian sertifikat diverifikasi?** (pemilik)

- Sertifikat memuat nomor seri dan QR menuju halaman publik `/verify`; berkas PDF disimpan beserta *hash*-nya.
- Selama prototipe, sertifikat diberi *watermark* spesimen.

## Cek sebelum tampil

- Baca label wajib: Tripay "transaksi sandbox nyata + callback ditandatangani tripaysim"; Google "diuji dengan fake OIDC; login live diverifikasi setelah Console dikonfigurasi".
- Angka hanya dari slide (sumber `metrics.json`); jangan menyebut angka lain.
- Jangan menampilkan sandi, token, isi `.env`, atau alamat surel asli di layar.
