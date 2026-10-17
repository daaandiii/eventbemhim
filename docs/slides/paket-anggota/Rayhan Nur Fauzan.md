# Paket Presentasi: Rayhan Nur Fauzan (USULAN)

Dibangkitkan `docs/tools/build-paket.mjs` dari `docs/slides/outline.json` dan `docs/slides/QA.md`; jangan disunting manual. Pembagian pembicara berstatus USULAN pembagian presentasi, bukan klaim siapa menulis kode atau teks.

Slide 3, 4; durasi 90 detik (1:30).

## Slide 3: Kondisi saat ini (as-is)

Durasi 45 detik; bab 2.1.

- Lajur peserta, panitia, bendahara, sekretaris
- Pencocokan transfer dan rekap hadir manual
- Setiap pihak menyimpan datanya sendiri

Naskah: Telusuri BPMN as-is dari tautan Google Form sampai sertifikat berdasarkan uraian studi kasus pada dokumen tugas. Tunjukkan baris silo data di bawah diagram. Langkah bertanda asumsi tidak disebut dokumen tugas.

## Slide 4: Pain points dan kebutuhan

Durasi 45 detik; bab 2.2.

- PP1 pencocokan bayar manual → FR-02
- PP3 absensi WhatsApp mudah dititipkan → FR-04
- PP4 sertifikat satu per satu → FR-05
- PP6 data pribadi tanpa tata kelola → NFR-05

Naskah: Bacakan rantai pain, dampak, akar masalah, dan ID kebutuhan dari Tabel 2.4. Sebutkan bahwa FR dan NFR punya kriteria terukur di Tabel 2.5 dan 2.6.

## Tanya jawab

**Q1. Mengapa kasus ini butuh integrasi, bukan cukup Google Form yang dirapikan?** (pemilik)

- Data pendaftaran, bukti bayar, kehadiran, dan sertifikat berada di kanal berbeda tanpa pengenal peserta bersama (*silo* data [2]).
- PP1, PP3, dan PP4 berakar pada tidak adanya pemicu otomatis antarsistem; formulir yang lebih rapi tidak menghubungkan pembayaran ke tiket atau kehadiran ke sertifikat.
- Lihat Tabel 2.4: setiap *pain point* dipetakan ke FR/NFR.

**Q2. Dari mana data kondisi saat ini? Apakah sudah diuji pada kegiatan nyata?** (pemilik)

- Sumber: uraian studi kasus pada dokumen tugas dan [[ISI: wawancara panitia]]; langkah yang belum terkonfirmasi ditandai "asumsi".
- Sistem belum diujicobakan pada kegiatan nyata; BEM UNIPI dan HIMA Teknologi Informasi hanya contoh penyelenggara.

## Cek sebelum tampil

- Baca label wajib: Tripay "transaksi sandbox nyata + callback ditandatangani tripaysim"; Google "diuji dengan fake OIDC; login live diverifikasi setelah Console dikonfigurasi".
- Angka hanya dari slide (sumber `metrics.json`); jangan menyebut angka lain.
- Jangan menampilkan sandi, token, isi `.env`, atau alamat surel asli di layar.
