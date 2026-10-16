# Kerangka Laporan Kelompok 3 (draf M10a)

Sumber aturan: docs/PLAN.md §10.4-§10.5 dan docs/spec/plan-delta.md §10b-§10c. Batas 20 halaman untuk seluruh PDF, target ≤19. Kapasitas teks ±280-310 kata per halaman penuh. Judul bab dan subbab persis seperti format dosen; TOC hanya level 1-2. Tanpa Kata Pengantar, Abstrak, maupun Daftar Gambar/Tabel/Singkatan. Setiap BAB, Daftar Pustaka, dan Lampiran mulai di halaman baru.

## 1. Anggaran halaman

| Bagian | Hlm | Kata (perkiraan) | Status draf |
|---|---|---|---|
| Cover | 1 | - | data dari identitas.local.json (contoh: identitas.example.json) |
| Daftar Isi | 1 | - | dibangkitkan generator |
| BAB I Pendahuluan | 1 | ±300 | draft/bab1.md |
| BAB II Analisis Masalah | 3 | ±900 termasuk tabel | draft/bab2.md |
| BAB III Arsitektur Integrasi | 6 | ±1.300 + 4 diagram | belum |
| BAB IV Implementasi dan Migrasi | 4 | ±800 + ≤6 screenshot | belum (M10b, dari kondisi nyata) |
| BAB V Kesimpulan dan Rekomendasi | 1 | ±300 | belum |
| Daftar Pustaka | 1 | IEEE, ≤12 entri | kandidat di referensi.json |
| Lampiran | 1 | - | belum |
| **Total** | **19** | | |

## 2. Struktur dan isi

**Cover**: nama kelompok, anggota + NPM, studi kasus, tanggal, logo UNIPI, MK, dosen, prodi, kelas TI5.

**Daftar Isi**: level 1-2.

**BAB I PENDAHULUAN** (1 hlm)
- 1.1 Latar Belakang: kasus Google Form, transfer manual, grup WhatsApp; *silo* data [@p1] [@p3]; ringkas solusi; catatan Tripay vs anjuran Midtrans/Xendit; kalimat wajib "BEM UNIPI dan HIMA Teknologi Informasi dipakai sebagai contoh penyelenggara dalam studi kasus; sistem belum diujicobakan pada kegiatan nyata."; ADM TOGAF Standard, 10th Edition [@togaf10] [@p2].
- 1.2 Tujuan: T1-T5 (dijawab K1-K5 di Bab V).
- Opsional metodologi (peta TOGAF ADM ke bab) tidak dibuat sebagai subbab agar judul tetap sesuai format dosen; cukup satu kalimat di 1.1.

**BAB II ANALISIS MASALAH** (3 hlm)
- 2.1 Current State: sumber data (dokumen tugas + [[ISI: wawancara]]); narasi BPMN as-is (Gambar 2.1 = G2.1) [@p5]; Tabel 2.1 empat domain EA baseline/target/gap [@p2]; Tabel 2.2 pemangku kepentingan kategori P1 [@p1]; Tabel 2.3 RACI ringkas.
- 2.2 Pain Points: Tabel 2.4 pain -> dampak [@p3] -> akar -> ID kebutuhan; subjudul level 3 "Kebutuhan terukur": Tabel 2.5 FR-01..FR-07 dan Tabel 2.6 NFR-01..NFR-07.

**BAB III ARSITEKTUR INTEGRASI** (6 hlm)
- 3.1 High-Level Diagram: blueprint 4 domain + layer + level integrasi L1-L4 [@p5]; Gambar 3.1 (G3.1).
- 3.2 Component Design: dekomposisi -> *bounded context* [@p4], *context map* + ACL (Gambar 3.2 = G3.2), ERD ringkas, *coupling/cohesion* [@p3], governance ≤9 baris.
- 3.3 Technology Stack: tabel stack + alternatif termasuk anjuran dosen (Node.js/Express, Python/FastAPI, PHP; Midtrans/Xendit) + justifikasi Tripay [@tripay-dev]; versi dari `{{c.*}}`.
- 3.4 Integration Patterns: posisi evolusi arsitektur [@p4]; ≤8 pola diawali 3 pola kunci K3 (*event/webhook chain*, *360-degree view*, otomatisasi sertifikat); *transactional outbox* [@outbox]; Standard Webhooks [@standard-webhooks]; *quorum queue* + *dead letter* [@rabbitmq-quorum]; matriks level; tabel orkestrasi vs koreografi + keputusan [@p5]; sequence alur utama (Gambar 3.3 = G3.3); BPMN to-be (Gambar 3.4 = G3.4).
- 3.5 Security Framework: enam fungsi NIST CSF 2.0 [@nist-csf2]; OWASP API1/API5 [@owasp-api-2023]; tabel pasal UU PDP -> fitur [@uu-pdp]; audit HMAC *tamper-evident*.
- 3.6 Monitoring and Observability: tiga pilar (log terstruktur + `request_id`, metrik Prometheus, jejak/korelasi), panel Integrasi, DLQ.

**BAB IV IMPLEMENTASI DAN MIGRASI** (4 hlm)
- 4.1 Roadmap: 5 fase P3 [@p3] + TOGAF Fase F [@togaf10] + Strangler Fig/Parallel Run [@p4] sebagai rencana adopsi; Gambar 4.1 (G4.1); tanpa label milestone internal M0-M11.
- 4.2 Bukti Implementasi: ≤6 screenshot (`report-shots`), tabel endpoint `x-report`, tabel uji dan uji keamanan dari metrics.json (`{{m.*}}`), tabel "di luar kewajiban minimum", status FR/NFR dari klaim.yaml.
- 4.3 Risk Assessment: NIST SP 800-30 Rev. 1 kualitatif [@nist-800-30r1], 6-8 risiko solusi, mitigasi berlabel Terimplementasi atau Rencana.

**BAB V KESIMPULAN DAN REKOMENDASI** (1 hlm)
- 5.1 Kesimpulan K1-K5 menjawab T1-T5.
- 5.2 Rekomendasi (termasuk langkah manual: Google Console, Tripay produksi, uji coba pada kegiatan nyata).

**DAFTAR PUSTAKA** (1 hlm): IEEE, ≤12 entri dari referensi.json, urut kemunculan.

**LAMPIRAN** (1 hlm): URL repo, URL video, 1 diagram detail, daftar berkas .drawio, tabel peran bila diisi.

## 3. Daftar diagram (draw.io)

| Kode | Gambar | Subbab | Isi |
|---|---|---|---|
| G2.1 | Gambar 2.1 | 2.1 | BPMN *as-is*: Google Form, transfer manual, WhatsApp, rekap, sertifikat manual; lane peserta, panitia, bendahara, sekretaris |
| G3.1 | Gambar 3.1 | 3.1 | *High-level diagram*: gateway, web, api, worker, absensi, PostgreSQL x2, RabbitMQ, Tripay; anotasi domain EA dan level L1-L4 |
| G3.2 | Gambar 3.2 | 3.2 | *Context map*: *bounded context* inti (identitas, event, pendaftaran/pembayaran, tiket, sertifikat, audit/ledger) + ACL ke Tripay dan sistem mitra absensi |
| G3.3 | Gambar 3.3 | 3.4 | *Sequence* alur utama: bayar -> *callback* -> *outbox* -> RabbitMQ -> tiket -> pass mitra -> pindai -> *webhook* -> hadir -> sertifikat |
| G3.4 | Gambar 3.4 | 3.4 | BPMN *to-be* lintas sistem |
| G4.1 | Gambar 4.1 | 4.1 | *Roadmap*: 5 fase P3 dipetakan ke TOGAF Fase F dan Strangler Fig/Parallel Run |
| Lampiran | Gambar L.1 | Lampiran | Usulan: topologi *deployment* (compose, jaringan, satu port gateway) |

Aturan: ukuran font di kanvas x (397 / lebar kanvas px) ≥ 8 pt; ekspor `drawio -x -f png -s 2 -b 16 -e`; XML tidak dikompresi.

## 4. Placeholder yang dipakai draf

Kunci `{{c.*}}` yang dirujuk draf Bab II (nilai diambil M10b dari konfigurasi/ADR ke constants.json; acuan nilai di PLAN.md):

| Kunci | Acuan di PLAN.md |
|---|---|
| `c.short_code_len` | §2 Data dan format (kode pendek tiket) |
| `c.access_token_ttl_min` | §8.1 AuthN (masa berlaku access token) |
| `c.webhook_tolerance_min` | §4e (toleransi waktu webhook di core) |
| `c.rabbit_delivery_limit` | §4h (`x-delivery-limit`) |
| `c.unverified_retention_days` | §8.4 (retensi akun belum terverifikasi) |
| `c.gateway_port` | kontrak M0 compose (port publish gateway) |

Kunci `{{m.*}}` (usulan nama; selaraskan dengan generator metrics.json): `m.security_tests_passed`, `m.security_tests_total`, `m.e2e_passed`, `m.go_tests_passed`, `m.go_coverage_pct`.

`[[ISI: ...]]` yang menunggu tim/user: hasil wawancara panitia (2.1), konfirmasi langkah "asumsi" dan RACI (2.1), tanggal, NPM, URL video, logo (cover/Lampiran), tanggal pertemuan P1-P5 (referensi.json).

Penanda gambar di draf: komentar `<!-- GAMBAR Gx.y: path -->` diikuti baris judul gambar; generator M10b menggantinya dengan gambar.
