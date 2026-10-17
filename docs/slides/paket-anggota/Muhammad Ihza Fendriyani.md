# Paket Presentasi: Muhammad Ihza Fendriyani (USULAN)

Dibangkitkan `docs/tools/build-paket.mjs` dari `docs/slides/outline.json` dan `docs/slides/QA.md`; jangan disunting manual. Pembagian pembicara berstatus USULAN pembagian presentasi, bukan klaim siapa menulis kode atau teks.

Slide 13, 14; durasi 80 detik (1:20).

## Slide 13: Roadmap adopsi

Durasi 45 detik; bab 4.1.

- Fase P3 dipetakan ke TOGAF Fase F
- Strangler Fig dan Parallel Run
- Status: mode produksi aktif, tautan belum dibagikan

Naskah: Jelaskan lima fase P3 [2], posisi TOGAF Fase F [3], dan langkah Strangler Fig serta Parallel Run [10]. Status: Assessment dan Design selesai; kapabilitas fase berikutnya sudah berjalan dalam mode produksi di bemhim.dandi.biz.id, tetapi tautan belum dibagikan sehingga Parallel Run belum dilakukan.

## Slide 14: Risk assessment

Durasi 35 detik; bab 4.3.

- NIST SP 800-30 Rev. 1: penilaian kualitatif
- R6 ketergantungan Tripay, IP whitelist
- R7 jaringan putus: pemindai luring
- R9 tanpa refund: pengecualian diaudit

Naskah: Bacakan Tabel 4.4 [12]. Tingkat risiko dihitung dari matriks kemungkinan dan dampak. Sorot R6 (transaksi produksi menunggu IP server di whitelist Tripay; cadangan bayar manual), R7 (pemindai luring), dan R9 (tiket tanpa refund; pembayaran ganda, terlambat saat kuota penuh, dan event batal dicatat lalu diputuskan panitia). Sebut label Terimplementasi atau Rencana.

## Tanya jawab

**Q24. Bagaimana rencana migrasi dari Google Form ke sistem ini?** (pemilik)

- Lima fase P3 [2] dipetakan ke TOGAF ADM Fase F [3] (Gambar 4.1).
- Strangler Fig [10]: mulai dari pendaftaran dan pembayaran pada satu *event* pilot, Parallel Run dengan Google Form, lalu absensi dan sertifikat, terakhir proses manual dimatikan.

**Q25. Apa risiko terbesar dan mitigasinya?** (pemilik)

- Penilaian kualitatif mengikuti NIST SP 800-30 Rev. 1 [12]; tingkat risiko dihitung dari matriks kemungkinan dan dampak, bukan ditulis manual (Tabel 4.4).
- Delapan risiko: enam bertingkat Sedang (R1 *callback* palsu, R3 pesan hilang, R4 tiket dititipkan, R6 API Tripay berubah, R7 jaringan lokasi putus, R8 akun panitia diambil alih) dan dua Rendah (R2 kebocoran data pribadi, R5 audit diubah orang dalam).
- Setiap risiko punya mitigasi Terimplementasi yang dirujuk ke klaim teruji; R4, R7, dan R8 masih butuh mitigasi Rencana (cek identitas di gerbang, validasi gerbang luring, autentikasi multifaktor) sebelum uji coba nyata.

## Cek sebelum tampil

- Baca label wajib: Tripay "transaksi sandbox nyata + callback ditandatangani tripaysim"; Google "diuji dengan fake OIDC; login live diverifikasi setelah Console dikonfigurasi".
- Angka hanya dari slide (sumber `metrics.json`); jangan menyebut angka lain.
- Jangan menampilkan sandi, token, isi `.env`, atau alamat surel asli di layar.
