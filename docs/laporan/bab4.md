<!-- Bab IV. Anggaran: 4 halaman. Angka hanya dari {{m.*}}, {{c.*}}, [@id]. Tabel bertanda GEN dibangkitkan build-laporan dari openapi.yaml, metrics.json, klaim.yaml, dan risiko.yaml. -->

# BAB IV IMPLEMENTASI DAN MIGRASI

## 4.1 Roadmap

Peta jalan adopsi mengikuti lima fase integrasi pada materi kuliah [@p3] dan dipetakan ke Fase F *Migration Planning* pada TOGAF ADM [@togaf10]. Peralihan dari Google Form, transfer manual, dan grup WhatsApp tidak dilakukan sekaligus. Strategi *Strangler Fig* [@p4] mengganti satu kapabilitas per tahap, sedangkan *Parallel Run* menjalankan proses lama dan sistem baru bersamaan pada satu *event* sebelum proses lama dihentikan (Tabel 4.1 dan Gambar 4.1). Assessment dan Design selesai (Bab II dan III); kapabilitas tiga fase berikutnya sudah berjalan dalam mode produksi di https://bemhim.dandi.biz.id, tetapi tautannya belum dibagikan sehingga *Parallel Run* belum dilakukan.

<!-- GAMBAR G4.1: docs/diagrams/png/G4.1.png -->
Gambar 4.1 *Roadmap* lima fase, TOGAF Fase F, dan *Strangler Fig* (G4.1)

Tabel 4.1 Fase adopsi dan arsitektur transisi

| Fase [@p3] | Kegiatan utama | Kapabilitas dialihkan | Kriteria keluar |
|---|---|---|---|
| Assessment | analisis studi kasus, inventaris data | - | *baseline* dan *gap* disepakati |
| Design | *blueprint*, *bounded context*, kontrak API, ADR | - | arsitektur target disetujui |
| Integrasi Data | identitas peserta, tiket, *ledger*, persetujuan | pendaftaran | Google Form hanya cadangan |
| Integrasi Aplikasi | Tripay, *outbox*, RabbitMQ, mitra absensi | pembayaran, absensi | *Parallel Run* tanpa selisih rekap |
| Optimization | sertifikat otomatis, panel Integrasi, *alert* | sertifikat, rekap dana | proses lama dihentikan |

## 4.2 Bukti Implementasi

Prototipe berjalan sebagai tumpukan Docker Compose di balik satu *gateway* pada port {{c.gateway_port}}; tumpukan yang sama berjalan di server produksi. Kontrak OpenAPI memuat {{m.openapi_ops_total}} operasi, yaitu {{m.openapi_ops_core}} pada layanan inti dan {{m.openapi_ops_absensi}} pada sistem mitra absensi. Tabel 4.2 memuat {{m.openapi_report_ops}} operasi kunci bertanda `x-report`; awalan `/api/v1` (inti) dan `/absensi/api/v1` (absensi) tidak ditulis.

Tabel 4.2 Operasi API kunci (`x-report`)

<!-- GEN:endpoint-table -->

Gambar 4.2 memperlihatkan alur utama pada antarmuka peserta, panitia, dan sistem mitra absensi.

<!-- GAMBAR GRID: img/e2e-01-beranda.png | img/e2e-02-checkout-event.png | img/e2e-03-tiket-qr.png | img/e2e-04-panel-dashboard.png | img/e2e-05-view-360.png | img/e2e-06-scanner-valid.png -->
Gambar 4.2 Cuplikan: (a) beranda, (b) instruksi pembayaran *sandbox*, (c) tiket QR, (d) dasbor panitia, (e) *360-degree view*, (f) pindai VALID

Tabel 4.3 diambil dari artefak uji pada *commit* laporan; {{m.tests_failed_all}} uji gagal dan {{m.tests_skipped_all}} uji khusus HP dilewati. Uji integrasi memakai PostgreSQL dan RabbitMQ sungguhan di kontainer uji, sehingga *outbox*, *dead letter*, *webhook*, dan alur sampai sertifikat diuji tanpa tiruan basis data.

Tabel 4.3 Hasil uji otomatis

<!-- GEN:test-table -->

Status kebutuhan Tabel 2.5 dan 2.6 menurut klaim yang dipetakan ke uji lulus adalah sebagai berikut. <!-- GEN:claims-summary --> Di luar kewajiban minimum tersedia SSE, kirim ulang DLQ, `/verify`, ekspor dan hapus data, kuitansi, dan pemindai luring.

## 4.3 Risk Assessment

Penilaian risiko kualitatif mengikuti NIST SP 800-30 Rev. 1 [@nist-800-30r1]: tingkat risiko pada Tabel 4.4 dihitung dari kemungkinan (K) dan dampak (D). Mitigasi berlabel Terimplementasi (ada beserta ujinya) atau Rencana (pekerjaan adopsi).

Tabel 4.4 Penilaian risiko solusi

<!-- GEN:risk-table -->
