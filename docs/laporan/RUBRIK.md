# Rubrik: Kriteria Dosen ke Bukti yang Bisa Dicek Mesin

Sumber deskriptor: dokumen tugas dosen (Tugas_AIS_v2, bagian Kriteria Penilaian, Output Tugas, Format Laporan, Catatan Penting, blok Kelompok 3). Status M10a: semua bukti masih **rencana**. Status final G4 (render 17 Okt 2026) ada di bagian D, diisi dari metrics.json, klaim.yaml, `artifacts/dod.json`, dan hasil gerbang `check-*`.

Kolom "Celah" bernilai `celah: tim` atau `celah: user` bila pemenuhan bergantung pada manusia dan tidak bisa dibuktikan mesin.

## A. Kriteria penilaian berbobot

| # | Komponen (bobot) | Deskriptor dosen | Bukti mesin (artefak/perintah) | Lokasi laporan | Celah |
|---|---|---|---|---|---|
| A1 | Analisis Masalah dan Kebutuhan (15%) | "Kelengkapan dan kedalaman analisis current state" | `check-report`: 2.1 memuat Tabel 2.1 dengan 4 baris domain (Bisnis, Data, Aplikasi, Teknologi) berkolom baseline/target/gap | 2.1 | |
| A2 | | | `docs/diagrams/G2.1.drawio` + PNG ada dan lolos `xmllint` (BPMN as-is) | 2.1, Gambar 2.1 | |
| A3 | | | Tabel stakeholder kategori P1 dan RACI ringkas ada (grep judul Tabel 2.2 dan 2.3) | 2.1 | |
| A4 | | | Setiap PP di Tabel 2.4 menunjuk ID FR/NFR yang ada di Tabel 2.5/2.6; setiap FR/NFR punya klaim di `klaim.yaml` (`check-claims`) | 2.2, 4.2 | |
| A5 | | | Tidak ada `[[ISI` tersisa di PDF final (grep) | seluruh laporan | celah: user (data wawancara panitia, jumlah peserta nyata, konfirmasi langkah "asumsi") |
| B1 | Arsitektur dan Ketepatan Pola Integrasi (20%) | "Pemilihan pola (API, event, SSO, CQRS, MDM, dsb.) dan justifikasinya" | 3.4 dibuka dengan 3 pola kunci K3 (*event/webhook chain*, *360-degree view*, otomatisasi sertifikat), total pola ≤8 (`check-report` heading + hitung baris tabel) | 3.4 | |
| B2 | | | Diagram G3.1-G3.4 ada dan valid; PNG terpasang di 3.1, 3.2, 3.4 | Bab III | |
| B3 | | | ADR di `docs/adr/` (ADR-0001 monolith-first modular, ADR-0002 payment netral vendor, ADR-0003 waktu UTC, ADR-0004 audit HMAC) ada dan dirujuk | 3.2-3.4 | |
| B4 | | | Tabel stack 3.3 memuat Midtrans/Xendit sebagai alternatif anjuran dosen dan justifikasi Tripay (grep "Midtrans" dan "Xendit") | 3.3 | celah: user (penerimaan dosen atas Tripay) |
| B5 | | | SSO: tes Google OIDC dengan fake provider lulus (label "diuji dengan fake OIDC") | 3.5, 4.2 | celah: user (Google Console untuk login live) |
| B6 | | | Tabel orkestrasi vs koreografi dan matriks level L1-L4 (P5) ada | 3.1, 3.4 | celah: tim (mempertahankan justifikasi saat tanya jawab) |
| C1 | Aplikasi Output dan Demo (25%) | "Prototype berjalan, minimal 2 sistem terintegrasi, audit trail berfungsi" | `docker compose up` sehat: semua service healthy; `GET /gw-healthz` dan `GET /api/healthz` 200 lewat port gateway | 4.2 | |
| C2 | | | Sistem mitra absensi = service `absensi` + DB `absensi-db` terpisah (bukan seed di DB yang sama); dicek dari compose config | 3.1, 4.2 | |
| C3 | | | Tripay: "transaksi sandbox nyata + callback ditandatangani tripaysim" tercatat di `klaim.yaml` dengan tes lulus | 4.2 | celah: user (kredensial sandbox aktif saat demo) |
| C4 | | | Tes e2e alur bayar -> tiket -> pindai -> hadir -> sertifikat lulus (`{{m.e2e_passed}}`) | 4.2 | |
| C5 | | | Audit trail berfungsi: tes verifikasi rantai HMAC lulus; entri memuat pelaku, waktu, aksi, sistem asal | 3.5, 4.2 | |
| C6 | | | Video demo ≤270 detik (`ffprobe`), maksimal 5 menit sesuai ketentuan | Lampiran | celah: tim (demo live di kelas) |
| D1 | Security dan Compliance (10%) | "Autentikasi, proteksi data, kesesuaian prinsip UU PDP" | Status TestSecurity_* di metrics.json (`{{m.security_tests_passed}}`/`{{m.security_tests_total}}`) | 3.5, 4.2 | |
| D2 | | | Setiap operasi OpenAPI punya `security` + `x-authz` (lint OpenAPI) | 4.2 | |
| D3 | | | `gitleaks` bersih pada FREEZE_SHA | 4.2 | |
| D4 | | | Tabel pasal UU PDP -> fitur: setiap baris menunjuk klaim + tes (consent, `/privasi`, masking, ekspor, hapus, retensi) | 3.5 | celah: tim (tafsir hukum; PP 33/2026 belum ada di JDIH resmi) |
| D5 | | | Tabel enam fungsi NIST CSF 2.0 ada [@nist-csf2] | 3.5 | |
| E1 | Presentasi dan Tanya Jawab (15%) | "Kejelasan, pembagian topik, kualitas jawaban" | `build-slides` DoD: ≤15 slide, tanpa slide tersembunyi, durasi total ≤840 detik; notes berisi nama pembicara | slide | celah: tim (kejelasan penyampaian) |
| E2 | | | `docs/slides/QA.md` berisi 20-25 pertanyaan dengan pemilik jawaban | slide | celah: tim (kualitas jawaban, kehadiran seluruh anggota) |
| E3 | | | Pembagian 15 slide ke 7 pembicara (TEAM.md, status USULAN) | slide | celah: tim (pembagian topik merata disepakati) |
| F1 | Dokumentasi (15%) | "Kualitas dan kerapian dokumen, link repositori kode" | `check-report`: ≤20 halaman (target ≤19), struktur dan judul berurutan, tanpa bagian terlarang, cover ≥4 unsur, URL repo ada | seluruh laporan | |
| F2 | | | `check-format`: A4, margin kiri 4 cm, kanan/atas/bawah 3 cm, Times New Roman 12 pt, spasi 1,5 | seluruh laporan | |
| F3 | | | `check-refs`: IEEE, URL 2xx, kutipan ditemukan di sumber, tanpa tumpang-tindih ≥10 kata | Daftar Pustaka | |
| F4 | | | Diagram dibuat dengan draw.io (`*.drawio`, sesuai anjuran draw.io/Lucidchart/Visio) | Bab II-IV, Lampiran | |
| F5 | | | Berkas `Tugas_Kelompok3_<Nama>.pdf` dan `.pptx` terbentuk (PDF ≤5 MB, PPTX ≤15 MB) | pengumpulan | celah: user (nama kelompok final, NPM di identitas.local.json) |
| F6 | | | Repo `daaandiii/eventbemhim` dapat dibuka dosen | Lampiran | celah: user (repo privat: undang dosen atau ubah akses) |
| F7 | | | Gaya mengikuti PEDOMAN_GAYA.md (grep "saya", "kami", "kita"; istilah asing miring) | seluruh laporan | celah: tim (baca ulang bahasa Indonesia baik dan benar) |
| G1 | Nilai tambah pengujian otomatis (+3) | "Bukti kode teruji" | metrics.json: go test -json + coverprofile (`{{m.go_tests_passed}}`, `{{m.go_coverage_pct}}`), vitest, Playwright | 4.2 | |
| G2 | Nilai tambah inovasi/usability (+2) | "Di luar kewajiban minimum" | Tabel "di luar kewajiban minimum" di 4.2; setiap baris punya klaim berstatus implemented | 4.2 | celah: tim (penilaian inovasi subjektif) |

## B. Kewajiban output (Wajib 1-3) dan blok Kelompok 3

| # | Ketentuan dosen | Bukti mesin | Celah |
|---|---|---|---|
| W1.1 | 1 layanan utama (API + database) | service `api` + `worker` + `postgres` di compose; `/readyz` 200 | |
| W1.2 | 1-2 sistem mitra (mock), "bukan sekadar data seed di DB yang sama" | service `absensi` + `absensi-db`; Tripay sandbox sebagai sistem eksternal | |
| W1.3 | 1 dashboard web pengguna dan/atau admin | service `web`; tes Playwright halaman peserta dan panitia | |
| W1.4 | Kode via repositori Git, link di laporan | URL repo di cover/Lampiran (`check-report`) | celah: user (akses dosen) |
| W2.1 | REST API dengan autentikasi (API key, OAuth2, atau JWT) | OpenAPI `x-authz`; tes 401/403 | |
| W2.2 | Event/webhook antarlayanan memakai queue | tes outbox -> RabbitMQ -> tiket; tes webhook absensi -> core | |
| W2.3 | Audit trail lintas sistem (siapa, kapan, apa, dari sistem mana) | kolom aktor, waktu, aksi, `source_system`; tes verifikasi rantai | |
| W3.1 | Laporan maksimal 20 halaman | `check-report` (pdfinfo) | |
| W3.2 | Slide maksimal 15 | DoD `build-slides` | |
| W3.3 | Demo live atau video maksimal 5 menit | `ffprobe` ≤270 detik | celah: tim (demo live) |
| K3.1 | Layanan event utama (pendaftaran + tiket) | tes pendaftaran dan penerbitan tiket | |
| K3.2 | Payment gateway sandbox + absensi QR via event/webhook | klaim Tripay berlabel; tes webhook Standard Webhooks | celah: user (Tripay sebagai ganti Midtrans/Xendit) |
| K3.3 | Alur bayar -> tiket terbit -> scan QR -> tercatat hadir -> sertifikat otomatis | tes e2e alur penuh | |
| K3.4 | 360-degree view peserta untuk panitia | tes endpoint/halaman 360 | |
| K3.5 | Audit trail pendanaan | tes ledger (sponsor, pengeluaran, pembalikan) + verifikasi rantai | |

## C. Format dan ketentuan administratif

| # | Ketentuan dosen | Bukti mesin | Celah |
|---|---|---|---|
| X1 | Cover: nama kelompok, anggota + NIM, studi kasus, tanggal | `check-report` cover ≥4 unsur; laporan memakai NPM sesuai keputusan user | celah: user (NPM asli, tanggal di identitas.local.json) |
| X2 | Daftar Isi | TOC level 1-2 berakhir dengan nomor halaman | |
| X3 | Bab 1-5, Daftar Pustaka (APA/IEEE), Lampiran (link repo, diagram detail) | `check-report` urutan judul | |
| X4 | Kumpulkan PDF + PPTX, penamaan `Tugas_Kelompok[N]_[NamaKelompok].pdf` | nama berkas hasil `make laporan slides` | celah: user (kirim via email Minggu ke-9) |
| X5 | Kelompok 4-5 orang | identitas memuat 7 anggota | celah: user (konfirmasi ke dosen) |
| X6 | Gunakan referensi valid; plagiarisme bernilai 0 | `check-refs` (sumber terverifikasi, kutipan ≤1 kalimat bertanda kutip) | celah: tim (orisinalitas pembahasan) |
| X7 | Kontribusi dinilai lewat peer evaluation | tidak ada bukti mesin | celah: tim |
| X8 | Bahasa Indonesia yang baik dan benar | PEDOMAN_GAYA.md + grep pola terlarang | celah: tim |

## D. Status final (render ulang kondisi akhir siap produksi, 17 Okt 2026 malam)

Dasar: `metrics.json` (artefak `docs/laporan/build/artifacts-final/`: `make test`, `make test-integration` lewat heavy.sh, ulangan `TestSecurity_RBACCancelViaPatch` pada commit `e96ad77` yang berubah saat run berjalan, `vertical-slice.sh`, Playwright project `chrome`; `source_commit` = `e96ad77`), `klaim.yaml` (27 klaim, `check:claims` LULUS), `check:report` LULUS (19 halaman, PDF 2,79 MB), `check:format` LULUS, `check:refs` LULUS, PPTX 15 slide 2,64 MB, durasi 830 detik. Nilai angka di bawah adalah salinan saat render; sumber kebenaran tetap `metrics.json`. Status: Terpenuhi, Sebagian, atau Celah (menunggu manusia).

| # | Status | Bukti saat ini |
|---|---|---|
| A1 | Terpenuhi | Tabel 2.1 empat domain; struktur judul lolos `check:report` |
| A2 | Terpenuhi | `G2.1.drawio` + PNG; DoD D6 "diagram ter-render" |
| A3 | Terpenuhi | Tabel 2.2 (kategori P1) dan Tabel 2.3 (RACI) |
| A4 | Terpenuhi | `check:claims`: FR-01 sampai NFR-07 terpetakan ke klaim dengan uji lulus |
| A5 | Terpenuhi kecuali video | hanya `[[ISI]]` URL video (Lampiran, slide 15) tersisa; wawancara tidak dipakai (konsultasi dosen), NPM dan tanggal "Oktober 2026" terisi |
| B1 | Terpenuhi | Tabel 3.3: tiga pola kunci + lima pola pendukung |
| B2 | Terpenuhi | Gambar 3.1-3.3 disisipkan; G3.4 di daftar berkas Lampiran dan slide 9 |
| B3 | Terpenuhi | `docs/adr/0001` sampai `0004`; ADR-0002 dirujuk di 3.3 |
| B4 | Terpenuhi | Tabel 3.2 memuat Midtrans/Xendit sebagai alternatif; penggantian oleh Tripay disetujui dosen dan disebut di 1.1 |
| B5 | Sebagian | K-NFR01b `pending_manual`: `TestGoogleLinkingPolicy`, `TestGoogleAuthoritative` lulus (fake OIDC); login live menunggu Google Console |
| B6 | Terpenuhi | Tabel 3.4 (L1-L4) dan Tabel 3.5 (orkestrasi vs koreografi) |
| C1 | Terpenuhi | DoD D1: 8 service healthy, hanya 127.0.0.1:3017; D2 endpoint publik 200, internal 404 |
| C2 | Terpenuhi | service `absensi` + `absensi-db` terpisah |
| C3 | Terpenuhi; celah: user | K-FR02a berlabel wajib; `TestPaymentIntegration` lulus; D3b bukti transaksi Tripay *sandbox*; transaksi produksi menunggu IP server di *whitelist* Tripay (R6) |
| C4 | Terpenuhi | `vertical-slice.sh` 20 dari 20 (bayar, tiket, pindai VALID dan DUPLIKAT, hadir, tutup, sertifikat, `/verify`, audit, *ledger*) |
| C5 | Terpenuhi | `TestVerifyIntactChain`, `TestAuditChainConcurrentTwoPools` lulus; irisan vertikal "audit chain valid" |
| C6 | Celah: orkestrator | video diunggah user (YouTube *unlisted*); URL belum diisi di `identitas.local.json` |
| D1 | Terpenuhi | `TestSecurity_*` 13 dari 13 (BOLA, lintas org, BFLA, RBAC, *mass assignment*, tanda tangan dan *replay* Tripay/Standard Webhooks, rantai audit); uji integrasi juga di CI `integration.yml` dan syarat tag rilis |
| D2 | Terpenuhi | 141 operasi OpenAPI (127 inti, 14 absensi) |
| D3 | Terpenuhi | gitleaks 0 temuan (DoD D5) |
| D4 | Terpenuhi; celah: tim | Tabel 3.7 pasal UU PDP ke fitur; dokumen `docs/pdp/` |
| D5 | Terpenuhi | Tabel 3.6 enam fungsi NIST CSF 2.0 |
| E1 | Terpenuhi; celah: tim | 15 slide, tanpa slide tersembunyi, durasi 830 detik, notes berisi pembicara usulan (nama lengkap) |
| E2 | Terpenuhi | `docs/slides/QA.md` 25 pertanyaan berpemilik (final G4) |
| E3 | Sebagian | pembicara per slide di `outline.json` dan paket per anggota (nama lengkap) di `docs/slides/paket-anggota/` (USULAN) |
| F1 | Terpenuhi | `check:report` LULUS: 19 halaman, urutan judul, cover, URL repo |
| F2 | Terpenuhi | `check:format` LULUS (A4, margin 4/3/3/3 cm, TNR 12, spasi 1,5) |
| F3 | Terpenuhi | `check:refs` LULUS: 12 entri IEEE, 7 URL 200 dengan kutipan ditemukan, 5 materi kuliah luring |
| F4 | Terpenuhi | 7 berkas `.drawio` di `docs/diagrams/` |
| F5 | Terpenuhi | `Tugas_Kelompok3.pdf` 2,79 MB dan `Tugas_Kelompok3.pptx` 2,64 MB (kelompok tanpa nama); render lama di `final/arsip-pra-produksi/` |
| F6 | Celah: user | akses dosen ke repo |
| F7 | Terpenuhi; celah: tim | tanpa "saya/kami/kita"; uji naskah menolak tanda pisah panjang dan titik tengah |
| G1 | Terpenuhi | 938 dari 939 uji otomatis lulus, 0 gagal, 1 uji khusus HP dilewati (unit Go 455, integrasi 86 dengan 1 uji lulus saat diulang, Vitest 379, Playwright 18 + 1 dilewati); cakupan unit 32,5%, gabungan 64,6% |
| G2 | Sebagian | kalimat "di luar kewajiban minimum" di 4.2 (SSE, kirim ulang DLQ, `/verify`, ekspor dan hapus data, kuitansi, pemindai luring) berklaim `implemented`; bukan tabel tersendiri |
| W1.1-W1.3 | Terpenuhi | api + worker + postgres; absensi + absensi-db; Playwright peserta dan panitia 18 lulus + 1 dilewati |
| W1.4 | Terpenuhi; celah: user | URL repo di Lampiran |
| W2.1-W2.3 | Terpenuhi | JWT + `x-authz`; outbox -> RabbitMQ -> tiket dan *webhook* absensi (`TestTicketToPassToEmailFlow`, `TestIntegrationWebhookDeliveryRetry`); audit lintas sistem |
| W3.1-W3.2 | Terpenuhi | 19 halaman; 15 slide |
| W3.3 | Celah: tim | video atau demo live |
| K3.1-K3.5 | Terpenuhi | klaim K-FR01, K-FR02a, K-FR03, K-FR04, K-FR05, K-FR06, K-FR07 berstatus `implemented` dengan uji lulus |
| X1, X4, X5 | Terpenuhi; celah: user | NPM dan "Oktober 2026" terisi; 7 anggota disetujui dosen; kirim PDF + PPTX |
| X2, X3, X6 | Terpenuhi | Daftar Isi level 1-2; urutan bab; `check:refs` |
| X7, X8 | Celah: tim | *peer evaluation*; baca ulang bahasa |
