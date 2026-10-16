# Pedoman Gaya Laporan Eventbemhim

Berlaku untuk laporan, slide, dan naskah demo. Dasar: Ejaan yang Disempurnakan Edisi V (EYD V) dan KBBI. Humanizer, stop-slop, dan pass anti-deteksi AI tidak dipakai.

## 1. Istilah asing dan huruf miring

- Kata atau ungkapan bahasa asing dicetak miring (EYD V, huruf miring kaidah 3): *webhook*, *callback*, *outbox*, *dead letter*, *gateway*, *sandbox*, *audit trail*, *360-degree view*, *baseline*, *gap*, *bounded context*.
- Tidak dimiringkan (EYD V, catatan a: nama diri dan merek dagang):
  - merek dan produk: Tripay, Midtrans, Xendit, RabbitMQ, PostgreSQL, Docker, Go, React, Google Form, WhatsApp, nginx;
  - nama standar dan lembaga: TOGAF Standard, 10th Edition; NIST CSF 2.0; OWASP; Standard Webhooks; The Open Group;
  - singkatan dan akronim: API, REST, JWT, OIDC, HMAC, QR, PDF, BPMN, RACI, ADM, SSE.
- Nama berkas, perintah, kolom, dan *endpoint* ditulis `monospace`, tidak miring: `docker compose up`, `request_id`, `/api/v1/...`.
- Bila padanan baku tersedia, padanan dipakai lebih dulu: pindai (*scan*), unggah, unduh, tautan, basis data, antrean, peramban, dasbor, pemangku kepentingan (*stakeholder*), jejak audit (*audit trail*). Istilah dosen tetap ditulis seperti pada materi kuliah pada penyebutan pertama, lalu boleh diikuti padanannya.

## 2. Imbuhan dan kata asing

- Imbuhan bahasa Indonesia yang melekat pada kata asing dirangkai dengan tanda hubung (EYD V, tanda hubung kaidah 7), dan hanya unsur asingnya yang dimiringkan: di-*deploy*, di-*hash*, me-*redeliver*.
- Lebih baik memakai kata kerja Indonesia bila ada: dipasang, diberi *hash*, dikirim ulang, dipindai.

## 3. Sudut pandang dan kalimat

- Tanpa "saya", "kami", atau "kita". Subjek kalimat: tim, kelompok, prototipe, sistem, layanan, atau laporan ini.
- Kalimat aktif dan ringkas: satu gagasan per kalimat, sasaran rata-rata 15-25 kata.
- Hindari: "adalah merupakan", "di mana" sebagai kata sambung relatif (pakai "yang" atau "tempat"), "sangat", "berbagai macam", "tentunya", "di era digital", "tidak dapat dipungkiri", "canggih", "mulus", "solusi terbaik".
- Tanpa klaim superlatif atau klaim uji coba lapangan. Kalimat wajib di 1.1: "BEM UNIPI dan HIMA Teknologi Informasi dipakai sebagai contoh penyelenggara dalam studi kasus; sistem belum diujicobakan pada kegiatan nyata."
- Tanda pisah (—) tidak dipakai sebagai pengganti koma atau titik dua. Rentang ID ditulis "T1 sampai T5" atau "T1–T5". Kutipan verbatim dari sumber dibiarkan apa adanya.
- Istilah identitas mahasiswa: NPM (bukan NIM).

## 4. Angka dan klaim

- Setiap angka empiris atau nilai konfigurasi hanya boleh berasal dari:
  - `{{m.*}}`: metrics.json hasil `make report-metrics` (hasil uji, cakupan, jumlah operasi API);
  - `{{c.*}}`: constants.json yang diturunkan dari konfigurasi atau ADR (port, TTL, batas);
  - `[@id]`: sumber di referensi.json.
- Data yang hanya dimiliki tim atau user ditulis `[[ISI: ...]]`, misalnya hasil wawancara panitia, jumlah peserta nyata, tanggal.
- Bukan angka empiris, boleh ditulis langsung: nomor bab, subbab, tabel, dan gambar; ID (T1, K1, FR-01, NFR-01, PP1, G2.1); nomor dan tahun peraturan beserta [@id]; nama versi standar (CSF 2.0, 10th Edition).
- Status klaim mengikuti klaim.yaml: terimplementasi, sebagian, disimulasikan, menunggu langkah manual, belum diimplementasikan. Label wajib:
  - Google: "diuji dengan fake OIDC; login live diverifikasi setelah Console dikonfigurasi";
  - Tripay: "transaksi sandbox nyata + callback ditandatangani tripaysim".
- Laporan tidak menyebut siapa menulis kode atau teks, dan tidak memuat pernyataan AI.

## 5. Kutipan dan sitasi

- Gaya IEEE. Naskah menulis `[@id]`; generator mengganti dengan nomor [n] sesuai urutan kemunculan.
- Kutipan verbatim maksimal satu kalimat, selalu bertanda kutip dan diikuti `[@id]`.
- Parafrase tidak boleh tumpang-tindih 10 kata atau lebih dengan sumber.
- Peraturan hanya dikutip dari JDIH resmi. TOGAF selalu disebut 10th Edition. Materi kuliah P1-P5 ikut dirujuk ([@p1] sampai [@p5]).

## 6. Tabel, gambar, dan format

- Judul tabel di atas tabel ("Tabel 2.1 ..."), judul gambar di bawah gambar ("Gambar 2.1 ...").
- Gambar diagram memakai nomor draw.io: G2.1 = Gambar 2.1, G3.1-G3.4 = Gambar 3.1-3.4, G4.1 = Gambar 4.1.
- Isi sel tabel berupa frasa ringkas, bukan paragraf.
- Judul bab dan subbab persis seperti format dosen. Tanpa Kata Pengantar, Abstrak, maupun Daftar Gambar/Tabel/Singkatan.
- Mata uang ditulis Rp tanpa spasi (Rp25.000), desimal memakai koma, satuan waktu ditulis lengkap (menit, detik, hari).

## 7. Glosarium istilah tetap

| Istilah | Pemakaian |
|---|---|
| peserta | orang yang mendaftar *event* |
| panitia | anggota organisasi penyelenggara yang mengelola *event* |
| penyelenggara | organisasi (BEM UNIPI, HIMA Teknologi Informasi) |
| layanan inti | layanan *event* utama (API dan *worker*) |
| sistem mitra absensi | layanan absensi QR terpisah dengan basis data sendiri |
| tiket | bukti pendaftaran lunas berisi kode QR dan kode pendek |
| *ledger* pendanaan | catatan sponsor, pengeluaran, dan pembalikan per *event* |
| *audit trail* | jejak audit lintas sistem: siapa, kapan, apa, dari sistem mana |
| *360-degree view* peserta | tampilan terpadu status satu peserta untuk panitia |
