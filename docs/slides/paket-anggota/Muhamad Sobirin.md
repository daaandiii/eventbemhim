# Paket Presentasi: Muhamad Sobirin (USULAN)

Dibangkitkan `docs/tools/build-paket.mjs` dari `docs/slides/outline.json` dan `docs/slides/QA.md`; jangan disunting manual. Pembagian pembicara berstatus USULAN pembagian presentasi, bukan klaim siapa menulis kode atau teks.

Slide 9, 10; durasi 90 detik (1:30).

## Slide 9: Security framework

Durasi 45 detik; bab 3.5.

- NIST CSF 2.0: GOVERN sampai RECOVER
- RBAC peran panitia, least privilege
- CSP, Turnstile opsional, audit rantai HMAC
- UU PDP: persetujuan privasi dan syarat, ekspor, hapus

Naskah: Petakan enam fungsi NIST CSF 2.0 [11] ke kontrol. Jelaskan peran ketua, bendahara, sekretaris, gerbang, dan anggota: setiap rute organisasi wajib berkebijakan peran dan peran yang tidak cukup ditolak. Tunjukkan segmentasi jaringan pada diagram deployment dan tabel pasal UU PDP [5], termasuk persetujuan privasi serta syarat dan ketentuan saat mendaftar.

## Slide 10: Monitoring and observability

Durasi 45 detik; bab 3.6.

- Log JSON dengan request_id dan correlation_id
- Metrik outbox, antrean, webhook gagal, alur macet
- /api/readyz dan alert monitor lewat webhook atau email

Naskah: Jelaskan tiga pilar log, metrik, dan tracing-lite. Contoh: satu pendaftaran macet dilacak lewat correlation_id sampai webhook mitra. Di produksi, /api/readyz melaporkan kesiapan basis data dan monitor, sedangkan monitor worker mengirim alert dengan histeresis dan dedupe agar tidak membanjiri panitia.

## Tanya jawab

**Q13. Bagaimana *audit trail* dibuat tahan ubah?** (pemilik)

- Rantai HMAC: setiap entri menyimpan MAC entri sebelumnya; mengubah satu entri memutus rantai saat verifikasi.
- Kunci HMAC di variabel lingkungan, terpisah dari basis data; status rantai dipantau lewat metrik `audit_chain_valid`.
- Keterbatasan: pihak yang memegang kunci dan akses tulis DB secara bersamaan masih bisa membangun ulang rantai; kunci dipisahkan dari kredensial DB.

**Q14. Bagaimana panitia organisasi A dicegah membuka data organisasi B (API1 BOLA)?** (pemilik)

- Setiap kueri dibatasi organisasi (`events.org_id`), keanggotaan dicek per permintaan, dan admin hanya dari `ADMIN_EMAILS` terverifikasi.
- Suite `TestSecurity_*` [7] menguji API1 (`TestSecurity_BOLA_IDORLintasUser`, `TestSecurity_PanelLintasOrg404`: lintas organisasi dijawab 404), API3 (`TestSecurity_MassAssignmentDitolak`), dan API5 (`TestSecurity_BFLAAdmin`); hasil 13 dari 13 lulus.
- Catatan jujur: CI GitHub baru menjalankan uji unit; uji integrasi termasuk `TestSecurity_*` dijalankan lewat `make test-integration` dan pemeriksaan DoD (rekomendasi 5.2).

**Q15. Bagaimana *webhook* absensi diamankan?** (pemilik)

- Standard Webhooks [9]: tanda tangan HMAC, `webhook-id` untuk deduplikasi, dan toleransi waktu 5 menit.
- *Endpoint* *webhook* tidak dirutekan ke publik oleh *gateway*; panggilan berjalan di jaringan internal `partner`.

**Q16. Apa saja penerapan UU PDP?** (pemilik)

- Persetujuan terpisah dan tercatat (Pasal 20 dan 22), halaman `/privasi` (Pasal 21), ekspor (Pasal 7 dan 13), hapus beserta pemberitahuan (Pasal 8, 43, 45), tarik persetujuan (Pasal 9) [5].
- Akun belum terverifikasi dihapus setelah 7 hari; templat pemberitahuan insiden (Pasal 46); Cloudflare dicantumkan sebagai prosesor (Pasal 56).

**Q17. *View* 360 menggabungkan banyak data peserta. Apakah tidak melanggar privasi?** (pemilik)

- Hanya panitia organisasi penyelenggara yang dapat membuka; data dimasking di tampilan.
- Penggabungan data menjadi pemicu DPIA (Pasal 34) [5]; data demo selalu sintetis.

**Q18. Bagaimana menemukan pendaftaran yang macet?** (pemilik)

- Metrik `registrations_stuck{stage}` dan `v_registration_lifecycle` menunjukkan tahap yang tertahan.
- `correlation_id` dan `request_id` dipakai mencari jejak di *log* api, *worker*, dan *webhook* mitra; panel Integrasi menampilkan DLQ untuk dikirim ulang.

Pendukung untuk: Q7 (pemilik Haykal Dipanka).

## Cek sebelum tampil

- Baca label wajib: Tripay "transaksi sandbox nyata + callback ditandatangani tripaysim"; Google "diuji dengan fake OIDC; login live diverifikasi setelah Console dikonfigurasi".
- Angka hanya dari slide (sumber `metrics.json`); jangan menyebut angka lain.
- Jangan menampilkan sandi, token, isi `.env`, atau alamat surel asli di layar.
