<!-- Bab V. Anggaran: 1 halaman. K1-K5 menjawab T1-T5. Angka hanya dari {{m.*}}, {{c.*}}, [@id]. -->

# BAB V KESIMPULAN DAN REKOMENDASI

## 5.1 Kesimpulan

- K1 (T1). *Pain point* PP1 sampai PP6 berakar pada *silo* data tanpa pengenal peserta bersama dan diturunkan menjadi FR-01 sampai FR-07 serta NFR-01 sampai NFR-07 yang terukur.
- K2 (T2). Arsitektur berupa *modular monolith* dengan sistem mitra absensi terpisah. Tiga pola kunci (*event/webhook chain*, *360-degree view*, otomatisasi sertifikat) ditopang *outbox*, Standard Webhooks, *quorum queue* dengan *dead letter*, ACL, rekonsiliasi, dan pemindai luring.
- K3 (T3). Prototipe berjalan dengan REST API berautentikasi JWT dan pesan asinkron RabbitMQ; {{m.tests_passed_all}} dari {{m.tests_total_all}} uji otomatis lulus tanpa kegagalan ({{m.tests_skipped_all}} uji khusus HP dilewati), termasuk uji integrasi alur bayar sampai sertifikat, `TestSecurity_*`, dan Playwright.
- K4 (T4). *Audit trail* dan *ledger* pendanaan tercatat dalam rantai HMAC yang *tamper-evident*; akses panitia dibatasi peran; prinsip UU PDP diwujudkan lewat persetujuan, *masking*, ekspor, hapus data, dan retensi. Login Google diuji dengan fake OIDC; login live diverifikasi setelah Console dikonfigurasi.
- K5 (T5). Adopsi disusun dalam lima fase dengan *Strangler Fig* dan *Parallel Run*; risiko integrasi dan jaringan sudah dimitigasi, sedangkan ketergantungan Tripay, kebijakan tanpa *refund*, dan perilaku pengguna masih bermitigasi Rencana.

## 5.2 Rekomendasi

- Menjalankan *Parallel Run* pada satu kegiatan nyata dan membandingkan waktu rekap serta selisih data dengan proses lama.
- Mendaftarkan IP server di *whitelist* Tripay produksi dan mengonfigurasi Google Cloud Console untuk login live.
- Menambahkan autentikasi multifaktor untuk ketua dan bendahara serta melatih panitia memakai pemindai luring.
- Menyusun DPIA formal, menunjuk pengelola data pribadi, dan menetapkan kebijakan tertulis pengecualian *refund*.
