# Keputusan agen docs-m10: alat dokumen, isi laporan, slide, dan demo

Tanggal: 2026-10-17, sekitar 05:55-06:45 WIB. Wilayah tulis: `docs/tools/**`, `docs/laporan/**`, `docs/slides/**`, `docs/demo/**`, dan berkas ini. Tanpa commit/push; `.env` tidak dibaca; stack compose tidak disentuh (hanya GET halaman publik 127.0.0.1:3017 untuk uji ukuran PDF, hasilnya dihapus).

## Alat (docs/tools)

1. **Dependensi dipin eksak**: docx 9.11.0, pptxgenjs 4.0.1, marked 18.0.14 (rilis 2026-09-22; 18.1.x baru berumur < 2 minggu), yaml 2.9.1 (untuk klaim.yaml, risiko.yaml, OpenAPI), playwright-core 1.64.1 dengan `channel: 'chrome'` (Chrome 155 terpasang, tanpa unduhan peramban). `npm audit` melaporkan temuan pada dependensi transitif; tidak di-`audit fix` agar versi tetap sesuai PLAN.
2. **Satu model blok untuk dua renderer.** Markdown -> blok (marked lexer) -> DOCX (docx-js) dan HTML cetak -> PDF (Chrome). Konvensi penanda `<!-- GAMBAR ... -->` dari draf M10a dipertahankan, ditambah `GAMBAR GRID` dan `GEN:*`.
3. **Spasi 1,5 meniru Word**: `line-height` 20,7 pt (1,5 x baris tunggal TNR 1,15 em), bukan CSS 1,5 (18 pt), agar jumlah halaman PDF mendekati hasil Word. Estimasi `layoutDocument` docx untuk DOCX: 21 halaman (PDF 19); selisih karena DOCX tidak memakai penempatan gambar manual. PDF Chrome adalah keluaran pengumpulan; DOCX = sumber yang bisa disunting dan perlu dirender ulang di Word (PLAN §10.8) bila dipakai.
4. **Isi sel tabel 10 pt spasi tunggal** (badan 12 pt, judul 12 pt). Ketentuan dosen "Times New Roman 12 pt" ditafsirkan untuk teks badan; tabel 12 pt membuat laporan > 20 halaman. Lebar kolom tabel dihitung sama untuk DOCX dan HTML (minimal selebar token terpanjang).
5. **Daftar Isi PDF dua lintasan**: render pertama dicari halamannya dengan `pdftotext`, render kedua menulis nomor. Nomor halaman di kaki (kecuali cover) memakai `@page @bottom-center` Chrome.
6. **Gambar**: diagram tetap selebar 14 cm (aturan huruf ≥ 8 pt), di-*resample* ke 1.100 px (~200 dpi) dengan `sips`; cuplikan layar dikonversi ke JPEG q80 (uji coba dengan cuplikan sementara: PDF 4,78 MB sebelum perbaikan jalur gambar, 2,35 MB tanpa cuplikan setelahnya). Logo kampus disalin dari `~/Downloads/unipi.png` ke `docs/laporan/img/unipi.png` (rencana slide sudah menyebut berkas ini).
7. **Penempatan gambar manual (meniru float)**: urutan blok di Bab III dan IV diatur agar gambar jatuh di awal halaman; Chrome tidak punya *float* lintas halaman. Setelah naskah berubah, ulangi `build:laporan` + `check:report`.
8. **check-report**: batas 19 halaman bila produsen PDF bukan Word (Skia/PDF), 20 bila Word. Nomor tabel/gambar dicek dari model naskah, bukan dari teks PDF (menghindari positif palsu). `--final` menjadikan `[[ISI` dan "belum diukur" galat.
9. **check-claims**: angka mentah dicari setelah membuang pola sah (placeholder, sitasi, ID, nomor bab/tabel/gambar/pasal, nama versi standar, kode, URL, kolom tabel "No"/"Pasal"). `constants.json` memuat pola `cek` ke berkas sumber (go.mod, compose, Dockerfile, kode Go) sehingga *drift* nilai terdeteksi. Klaim yang menyebut Google/Tripay wajib memakai label persis PLAN §10.5.
10. **check-refs**: kutipan yang tidak ditemukan = PERINGATAN (GALAT dengan `--strict`) karena sebagian halaman dirender JavaScript; titik di akhir kutipan diabaikan saat mencocokkan (kutipan Standard Webhooks di referensi.json berakhir titik, sumbernya berlanjut "(e.g. ...)"). Tumpang-tindih 10 kata yang merupakan judul sumber (nama UU) dikecualikan.
11. **metrics**: uji integrasi (`-tags integration`) ikut menjalankan uji unit; yang dihitung sebagai integrasi hanya uji yang tidak ada di artefak unit. Cakupan unit (`go_coverage_pct`) dipisah dari cakupan gabungan (`go_coverage_pct_with_integration`). Metrik tanpa artefak = `null` dan dirender "belum diukur" (tidak ada angka karangan).

## Isi laporan

12. **Sumber kanonis** sekarang `docs/laporan/bab1.md` sampai `bab5.md` + `lampiran.md`; `draft/` dibiarkan sebagai arsip.
13. **Pemangkasan agar 19 halaman** (render awal 33): kalimat dan sel tabel diringkas; Tabel 3.2 tata kelola draf D1 dilebur menjadi satu kalimat di 3.2; Tabel 3.9 tiga pilar menjadi paragraf; status klaim di 4.2 berupa kalimat yang dibangkitkan dari klaim.yaml (bukan tabel 14 baris); BPMN *to-be* tetap diwakili G3.3 (keputusan D1).
14. **G3.4 (topologi deployment) tidak disisipkan** di PDF: Bab III dengan empat diagram tidak muat 6 halaman dan Lampiran hanya muat satu diagram (L.1 ERD sesuai tugas). G3.4 dirujuk di 3.5, tercantum di daftar berkas Lampiran, dan tetap tampil di slide 9.
15. **Daftar Pustaka 12 entri**: `outbox` (microservices.io), `rabbitmq-quorum`, dan `rabbitmq-dlx` tidak disitasi lagi karena batas 12 dan P1-P5 wajib dirujuk. Pola *outbox* dan *quorum queue* tetap dibahas sebagai fakta implementasi yang dibuktikan uji.
16. **Risiko 4.3**: delapan risiko di `risiko.yaml`; tingkat risiko tidak ditulis manual, dihitung dari matriks Tabel I-2 NIST SP 800-30 Rev. 1 (skala lima tingkat). Setiap mitigasi "Terimplementasi" wajib merujuk ID klaim (dicek `check-claims`).
17. **Tabel pasal UU PDP** diringkas menjadi lima baris (20-22, 7-9, 25, 31/34, 46). Catatan D1 tetap berlaku: nomor pasal selain 34, 46, 56 berasal dari pengetahuan teks UU dan perlu dicek terhadap PDF JDIH sebelum final. Batas pemberitahuan "3 × 24 jam" ditaruh di `constants.json` (`c.pdp_breach_notice`).
18. **Tabel endpoint** dibangkitkan dari operasi `x-report: true` di kedua OpenAPI (12 operasi); awalan `/api/v1` dan `/absensi/api/v1` tidak ditulis agar baris ringkas (disebut di teks).
19. Paket `ticket` di Tabel 3.1 draf D1 dikoreksi menjadi `ticketing` sesuai `backend/internal/`.
20. Tanpa pernyataan AI, tanpa humanizer/stop-slop/anti-deteksi, tanpa klaim kepengarangan; pembagian pembicara tetap berlabel USULAN.

## Metrik interim

21. Artefak dibuat agen ini di scratchpad sesi (bukan `artifacts/` root, di luar wilayah): uji unit Go backend + absensi, uji integrasi Go lewat `scripts/agent/heavy.sh` (Testcontainers), Vitest. Hasil di metrics.json: 214/214 unit, 33/33 integrasi, 68/68 Vitest, cakupan unit 27,4%, gabungan 51,6%, 86 operasi OpenAPI (12 `x-report`). `vertical-slice.sh` tidak dijalankan karena membuat transaksi Tripay *sandbox* nyata di stack bersama; metrik e2e, Playwright, dan `TestSecurity_*` (suite belum ada) = belum diukur. `metrics.json.artifacts_dir` menunjuk scratchpad; jalankan ulang dari `artifacts/` pada FREEZE_SHA.

## Slide dan demo

22. `outline.json`: pemisah "·" dihapus; identitas lewat `{{i.*}}`; slide 12 memakai metrik yang sudah terukur; slide 14 diselaraskan dengan R1, R3, R7; gambar slide 10-12 menunggu `report-shots` (kotak placeholder bila belum ada). Validasi otomatis: 15 slide, ≤ 30 kata, notes + pembicara, durasi 830 detik.
23. `docs/demo/STORYBOARD.md` (9 adegan, 4:30) dan `naskah.md` (narasi sekitar 500 kata) mengikuti PLAN §10.6; caption *callback* lokal persis "callback disimulasikan (CLI bertanda tangan HMAC)".

## Uji

24. `npm test` di `docs/tools`: 31 uji `node:test` (parser metrik, substitusi/sitasi, matriks risiko, pemindai angka, klaim, gerbang laporan/format, refs, validasi slide, perakitan naskah nyata, DOCX nyata lolos `checkDocxXml`). Semua lulus.
25. `graphify update .` tidak dijalankan (tugas orkestrator).

## Hasil interim (06:44 WIB)

26. `build:laporan`: PDF 19 halaman, 2,35 MB (Cover 1, Daftar Isi 1, Bab I 1, Bab II 3, Bab III 6, Bab IV 4, Bab V 1, Daftar Pustaka 1, Lampiran 1); estimasi layout DOCX 19 halaman. `build:slides`: 15 slide, 2,2 MB, durasi 830 detik. `check:report` LULUS (peringatan: placeholder cover, 3 `[[ISI`, 3 metrik belum diukur); `check:claims` LULUS (peringatan e2e belum diukur); `check:format` LULUS; `check:refs` LULUS (12 URL 2xx, kutipan ditemukan); `npm test` 31/31.
27. Identitas memakai `identitas.example.json` (NPM dan tanggal placeholder) karena `identitas.local.json` belum ada.
28. Cuplikan `report-shots` muncul di `docs/laporan/img/` pada 06:39 dengan nama `e2e-01-beranda.png` sampai `e2e-06-scanner-valid.png` (bukan nama placeholder `shot-*`). Gambar 4.2 dan slide 10-12 dipindah ke berkas tersebut; keterangan (a)-(f) disesuaikan dengan isi cuplikan (tanpa panel Integrasi dan verifikasi audit). Cuplikan disematkan sebagai JPEG q80 1.000 px. Hasil akhir: PDF 19 halaman, 2,71 MB; PPTX 2,6 MB tanpa placeholder gambar.
