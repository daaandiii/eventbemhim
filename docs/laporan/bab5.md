<!-- Bab V. Anggaran: 1 halaman. K1-K5 menjawab T1-T5. Angka hanya dari {{m.*}}, {{c.*}}, [@id]. -->

# BAB V KESIMPULAN DAN REKOMENDASI

## 5.1 Kesimpulan

- K1 (T1). *Pain point* PP1 sampai PP6 berakar pada *silo* data tanpa pengenal peserta bersama dan diturunkan menjadi FR-01 sampai FR-07 serta NFR-01 sampai NFR-07 yang terukur.
- K2 (T2). Arsitektur berupa *modular monolith* dengan sistem mitra absensi terpisah. Tiga pola kunci (*event/webhook chain*, *360-degree view*, otomatisasi sertifikat) ditopang *outbox*, Standard Webhooks, *quorum queue* dengan *dead letter*, dan ACL.
- K3 (T3). Prototipe berjalan dengan REST API berautentikasi JWT dan pesan asinkron RabbitMQ; {{m.tests_passed_all}} dari {{m.tests_total_all}} uji otomatis lulus, termasuk uji integrasi alur bayar sampai sertifikat, `TestSecurity_*`, dan Playwright.
- K4 (T4). *Audit trail* dan *ledger* pendanaan tercatat dalam rantai HMAC yang *tamper-evident*; prinsip UU PDP diwujudkan lewat persetujuan, *masking*, ekspor, hapus data, dan retensi. Login Google diuji dengan fake OIDC; login live diverifikasi setelah Console dikonfigurasi.
- K5 (T5). Adopsi disusun dalam lima fase dengan *Strangler Fig* dan *Parallel Run*; risiko integrasi sudah dimitigasi, sedangkan risiko perilaku pengguna dan kondisi lokasi masih membutuhkan mitigasi berlabel Rencana.

## 5.2 Rekomendasi

- Menjalankan *Parallel Run* pada satu kegiatan nyata dan membandingkan waktu rekap serta selisih data dengan proses lama.
- Mengonfigurasi Google Cloud Console untuk login live dan mengonsultasikan pemakaian Tripay kepada dosen; adaptor Midtrans atau Xendit dapat ditambahkan lewat `payment.Provider`.
- Menjalankan uji integrasi, termasuk `TestSecurity_*`, di CI pada setiap perubahan, serta menambahkan autentikasi multifaktor panitia.
- Menyusun DPIA formal, menunjuk pengelola data pribadi, dan menyiapkan validasi gerbang luring sebelum memproses data nyata.
