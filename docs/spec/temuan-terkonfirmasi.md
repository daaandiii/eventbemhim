# Temuan review terkonfirmasi (43)

## RD01 (rubrik-dosen) [high]

Ketentuan di [T hal.1, hal.8]: 'Kerja mandiri; plagiarisme bernilai 0', 'setiap anggota berkontribusi aktif', 'cantumkan semua referensi', dan 'Kontribusi: peer evaluation dipakai menilai kontribusi individual'. Di plan, aplikasi, laporan, dan slide dibuat agen AI semalaman. §12 menjadwalkan skill `humanizer` untuk prosa laporan, padahal tujuan skill itu adalah 'Remove signs of AI-generated writing ... make it not obviously AI generated' (/Users/dandi/.claude/skills/humanizer/SKILL.md). Semua commit atas nama satu orang (§2). Tidak ada pernyataan penggunaan alat bantu dan tidak ada pembagian kontribusi untuk 7 anggota. Catatan kecil: `antislop-human` yang ditaruh di §12 adalah skill aksesibilitas UI, bukan skill prosa (/Users/dandi/.claude/plugins/marketplaces/anti-slop/skills/antislop-human/SKILL.md).

**Perbaikan:** Inti perbaikannya tetap, dengan koreksi berikut.

1) §12 Dokumen (berlaku sekarang, tanpa menunggu user):
- Hapus "humanizer/antislop-human". Ganti dengan pedoman gaya EYD V + "bahasa Indonesia yang baik dan benar" [T hal.1], ditambah review manusia per bab oleh anggota penanggung jawab.
- Jangan menggantinya dengan pass anti-deteksi lain (stop-slop, atau aturan anti-AI-writing di antislop-copywriting) untuk laporan/slide. Catat di daftar "sengaja tidak dipakai" beserta alasannya.
- Tambahkan antislop-human ke baris UI/UX §12. Di M1 skill ini sudah tercakup lewat antislop-*.

2) Pernyataan alat bantu (M10):
- Buat docs/laporan/pernyataan-alat-bantu.md berisi 1 paragraf: alat apa dipakai untuk bagian apa, dan apa yang sudah diverifikasi kelompok.
- Tambahkan flag di skrip build laporan untuk menyertakan atau tidak.
- Default bila user belum menjawab: disertakan di Lampiran. Gerbang ≤20 halaman tetap dicek.
- MORNING_REPORT menandai ini sebagai keputusan wajib sebelum pengumpulan, dengan saran konsultasi ke dosen [T hal.8].

3) docs/TEAM.md:
- Pakai format RACI dari P1 hal.18.
- Baris = aktivitas: bounded context yang dikuasai, bab/subbab yang direview, ±2 slide yang dibawakan, topik tanya jawab. Kolom = 7 anggota. Dandi = A/integrator.
- Isi dengan aktivitas nyata (review, uji, presentasi), bukan klaim siapa yang menulis kode.
- Lampiran memuat tabel ringkas, maksimal ½ halaman.
- Pisahkan dari tabel RACI stakeholder sistem di Bab 2/3.

4) docs/presentasi/paket-anggota/<nama>.md untuk tiap anggota, berisi: konsep wajib, path kode terkait, langkah demo bagiannya, dan 5 soal latihan beserta jawaban.

5) §14 langkah manual:
- Undang 6 anggota sebagai collaborator repo privat. Dosen juga perlu akses, karena link repo wajib dicantumkan di laporan [T hal.6].
- Tiap anggota mereview dan memperbaiki bagiannya lewat akun dan PR masing-masing sebelum pengumpulan.
- Langkah ini mengubah keputusan "commit atas nama user saja", jadi butuh keputusan user. Pilihan commit agen tanpa Co-Authored-By tetap hak user.

6) Referensi: perkuat baris yang sudah ada. Setiap kutipan atau parafrase harus punya entri Daftar Pustaka APA/IEEE [T hal.6], diambil dari source_url hasil riset. Kutipan verbatim pendek saja.

7) Tambahan di plan:
- §15: risiko "Integritas akademik & peer evaluation" dengan mitigasi poin 1–6.
- §13 DoD: TEAM.md dan paket-anggota sudah ada, humanizer tidak dipakai di laporan/slide, dan keputusan soal pernyataan alat bantu tercatat di DECISIONS.md.

## RD02 (rubrik-dosen) [high]

Bagian Teknologi di [T hal.6] menulis 'Payment sandbox: Midtrans/Xendit mode sandbox (Kelompok 1 dan 3)'. Plan §2 memakai Tripay sandbox tanpa menyebut bahwa ini penyimpangan, tanpa ADR, dan tanpa justifikasi untuk laporan maupun slide.

**Perbaikan:** Semua langkah di bawah adalah default dan tidak perlu menunggu user (user sudah memilih Tripay). Severity: medium.

(1) §2, baris Payment: tambahkan catatan bahwa dokumen tugas hal. 6 mencontohkan Midtrans/Xendit, user memilih Tripay pada 2026-10-16, dan alasannya dicatat di docs/adr/000x-payment-gateway.md dan DECISIONS.md.

(2) ADR (M0/M3):
- Konteks: kutip hal. 6, ditambah butir Tugas Kelompok 3 di hal. 3 yang hanya meminta "payment gateway sandbox", serta "Teknologi: Bebas".
- Keputusan: Tripay sandbox.
- Alasan, ditulis jujur:
  - Merchant sandbox sudah aktif, sehingga uji sandbox nyata bisa dilakukan tanpa mendaftar akun baru.
  - Tripay adalah gateway lokal dengan kanal setara Midtrans/Xendit.
  - Pola integrasinya sama: REST create-transaction dan webhook bertanda tangan HMAC-SHA256 atas raw body.
- Konsekuensi dan cara beralih vendor.

(3) Port: definisikan interface netral di internal/payment, misalnya Provider dengan metode ListChannels, CreateTransaction, GetTransaction, VerifyCallback.
- Tipe khusus Tripay hanya boleh ada di internal/payment/tripay.
- Tes kontrak ditulis terhadap interface, memakai fake server yang sudah ada di M8.
- Malam ini JANGAN membangun adapter Midtrans/Xendit (belum ada kredensial dan tidak bisa diuji nyata).
- Di Bab 3.4/4.1, sebut desain ini sebagai ACL + Branch by Abstraction [P4 hal. 20].

(4) Bab 3.3 dan 1 slide: tulis kalimat "Dokumen tugas mencontohkan Midtrans/Xendit; kami memakai Tripay sandbox karena …", lalu tambahkan tabel 3 baris:

| | Tripay | Midtrans | Xendit |
|---|---|---|---|
| Sandbox | merchant sudah aktif | perlu akun MAP | secret key Test Mode harus digenerate |
| Auth | Bearer API key + signature HMAC per transaksi | Basic Auth Server Key | Basic Auth secret key |
| Verifikasi callback | header X-Callback-Signature = HMAC-SHA256 raw body | signature_key = SHA512(order_id+status_code+gross_amount+ServerKey) | header x-callback-token |

Sumber tabel:
- https://docs.midtrans.com/docs/snap-preparation
- https://docs.midtrans.com/docs/api-authorization-headers
- https://docs.midtrans.com/docs/https-notification-webhooks
- https://docs.xendit.co/docs/api-keys
- https://docs.xendit.co/docs/handling-webhooks
- https://tripay.co.id/developer?tab=callback

(5) §14: tambahkan langkah konfirmasi ke dosen sebelum tenggat Minggu ke-9 bahwa Tripay sandbox diterima. Jika ditolak: siapkan akun sandbox Midtrans (MAP) atau secret key Xendit Test Mode, lalu tambah adapter di balik interface yang sama.

(6) §15: tambahkan risiko "Dosen mempersoalkan Tripay", dengan mitigasi berupa langkah 2–5.

## RD03 (rubrik-dosen) [high]

Wajib 1 di [T hal.6]: 'Kode dikumpulkan via repositori Git (link GitHub/GitLab pada laporan)'. Kriteria Dokumentasi 15% di [T hal.7]: '... link repositori kode'. Plan §1 menetapkan repo `daaandiii/eventbemhim` sebagai privat, tanpa langkah memberi akses ke dosen. Selain itu, salinan plan di `docs/PLAN.md` (§11a) memuat email admin pribadi dan NPM, dan `docs/laporan/` nantinya memuat nama serta NPM 7 anggota.

**Perbaikan:** Tambahkan ke §14 dan M11/DoD. Keputusan diambil sebelum Minggu ke-9 (hal.8). Tanggal kalendernya belum diketahui (confidence low).

(a) DEFAULT, tetap privat sesuai keputusan user di baris 29:
- Minta username atau email GitHub dosen, lalu kirim undangan kolaborator. Undangan bisa dikirim lewat username maupun email (https://docs.github.com/en/repositories/managing-your-repositorys-settings-and-features/repository-access-and-collaboration/inviting-collaborators-to-a-personal-repository).
- Kolaborator di repo akun pribadi selalu mendapat akses write.
- Karena itu kredensial nyata (Tripay, SMTP, Google) jangan disimpan di Actions secrets. Alasannya, "Any user with write access to your repository has read access to all secrets configured in your repository" (https://docs.github.com/en/actions/reference/security/secure-use). CI cukup memakai fake sesuai M8.
- Jika dosen harus read-only, transfer repo ke organisasi GitHub, lalu tambahkan dosen sebagai outside collaborator dengan peran Read. Setelah itu perbarui remote dan link di laporan.
- Sebelum email dikirim, pastikan `gh api repos/<owner>/eventbemhim/collaborators/<user-dosen>` mengembalikan 204. Undangan yang belum diterima belum dihitung.

(b) CADANGAN jika dosen tidak memakai GitHub: repo dibuat publik.
- Jangan langsung membalik visibilitas repo lama, karena history-nya ikut terbuka dan force push dilarang.
- Pilih salah satu: buat mirror publik baru berisi satu commit orphan dari tree yang sudah diredaksi, atau pastikan sejak M0 PII tidak pernah ikut ter-commit.
- Publikasikan paling cepat pada hari pengumpulan. Tugasnya seragam untuk Kelompok 1-6 dan plagiarisme bernilai 0 (hal.6 dan hal.8).

Pencegahan untuk kedua opsi, berlaku sejak M0:
- docs/PLAN.md menulis "ADMIN_EMAILS (lihat .env)", bukan email aslinya.
- Generator laporan membaca nama dan NPM anggota dari file lokal yang di-gitignore. Yang di-commit hanya versi placeholder.
- PDF, PPTX, dan video hasil render tidak di-track oleh git. GitHub memblokir file di atas 100 MiB dan menganjurkan Releases untuk file besar (https://docs.github.com/en/repositories/working-with-files/managing-large-files/about-large-files-on-github). Ketiganya diunggah sebagai aset Release pada tag v1.0-pengumpulan dan juga dikirim lewat email.
- Cek di M11: `git grep -nE '<email-admin>|<NPM>' $(git rev-list --all)` harus kosong. Gitleaks tidak mendeteksi PII.

Isi dokumen:
- Link repo wajib ada di Lampiran (hal.7) dan di slide penutup. QR boleh ditambahkan.
- Cover cukup mengikuti format hal.6.
- README dalam Bahasa Indonesia, berisi masalah, arsitektur, `docker compose up`, cara uji, serta link Release dan video.

Tambahan DoD:
- URL di Lampiran sama dengan `git remote get-url origin`.
- Tag v1.0-pengumpulan ada.
- Akses dosen sudah terverifikasi untuk opsi (a), atau link bisa dibuka dari browser tanpa login untuk opsi (b).

## RD04 (rubrik-dosen) [high]

Menurut bobot di [T hal.7], Analisis 15 + Arsitektur 20 + Presentasi 15 + Dokumentasi 15 = 65% nilai bertumpu pada dokumen dan presentasi. Plan §10 menaruh seluruh dokumen di M10 (setelah M9), dan DoD §13.6 hanya mengecek format (jumlah halaman, diagram ter-render), bukan isi per kriteria.

**Perbaikan:** (a) Tidak perlu track baru. Cukup perjelas Track D di baris 142:
- Setelah M0: salin rubrik per kriteria dan struktur bab format dosen dari dokumen tugas ke docs/laporan/KETENTUAN.md, lalu masukkan file itu ke daftar sumber kebenaran §11a. Tulis juga Bab 1–3 beserta diagram dari §3–§4, outline slide, dan pembagian 7 pembicara.
- Setelah tiap commit milestone: Track D memperbarui dan me-render snapshot DOCX/PDF/PPTX, jadi selalu ada draf terbaru kalau loop macet.
- Data contoh hanya boleh ditulis dengan penanda eksplisit [[DATA: ...]].
- Setiap klaim fitur wajib punya bukti. Fitur yang BLOCKED ditulis sebagai rencana, bukan fitur jadi.

(b) Perluas DoD §13.6 dengan empat cek:
- Video demo ada dan durasinya ≤300 detik: `ffprobe -v error -show_entries format=duration -of default=nw=1:nk=1`.
- Nama berkas sesuai Tugas_Kelompok3_<Nama>.pdf/.pptx.
- Semua judul bab dan sub-bab wajib dari KETENTUAN.md ditemukan di keluaran `pdftotext` PDF final.
- Tidak ada penanda [[ yang tersisa, kecuali NPM dan nama kelompok yang memang diisi user (§14.4).

(c) Tambah DoD §13 butir 8: docs/laporan/RUBRIK.md sebagai matriks keterlacakan.
- Isinya 8 baris: 6 kriteria dan 2 nilai tambah. Kolomnya: bobot, bukti, celah.
- Kolom bukti tidak boleh kosong dan harus bisa dicek mesin: halaman PDF (diperiksa via pdftotext), path berkas yang benar-benar ada, nama tes yang lulus, atau endpoint.
- Skrip scripts/check-rubrik mencetak PASS/FAIL ke transkrip supaya terbaca oleh evaluator /goal.
- Skor perkiraan jangan ditaruh di file yang di-commit, karena repo ikut dinilai dosen. Simpan di .agent/ (gitignored) atau di ringkasan akhir.

(d) Tambah cut-line di §11:
- P0 = semua butir DoD, termasuk laporan, slide, dan video.
- P1 = profil observability, dark mode, perf lanjutan, polish UI.
- Begitu e2e M7 lulus, rekam video dan render draf final laporan serta slide sebelum mengerjakan P1. Render ulang di M11.
- Setelah pukul 05.00 waktu lokal, atau setelah pernah menunggu reset kuota, P1 tidak diluncurkan lagi.

File kritis: plan §10 baris 142, §11, §11a, §13; docs/laporan/KETENTUAN.md; docs/laporan/RUBRIK.md; scripts/check-rubrik. pdftotext 26.06.0 dan ffprobe sudah terpasang (dicek lokal).

## RD05 (rubrik-dosen) [high]

[T hal.6–7] menetapkan isi laporan: Cover (nama kelompok, anggota + NIM, studi kasus, tanggal), Daftar Isi, Bab 1–5 dengan subbab 3.1–3.6 dan 4.1–4.3, Daftar Pustaka (APA/IEEE), dan Lampiran (link repositori kode, diagram detail), maksimal 20 halaman. Plan hanya menyebut 'draf laporan Bab 1–5' dan format kertas (§13.6). Belum ada outline, isi per subbab, daftar diagram, maupun anggaran halaman. Dengan margin 4/3/3/3 cm, TNR 12, dan spasi 1,5, satu halaman kira-kira memuat 350–400 kata (estimasi).

**Perbaikan:** Tambahkan bagian "Outline & anggaran laporan" ke §10 M10, §13.6, dan generator docs/tools/build-laporan.mjs. Salin format dosen VERBATIM dari PDF tugas hal. 6–7 ke plan, karena file aslinya ada di folder tmp WhatsApp dan tidak dirujuk plan.

Aturan halaman:
- Semua halaman fisik dihitung, dari cover sampai lampiran, maksimal 20.
- Setiap BAB, Daftar Pustaka, dan Lampiran dimulai di halaman baru. Karena itu anggaran per BAB harus bilangan bulat.

Anggaran 20 halaman:
- **Cover (1):** judul; studi kasus "Event BEM/HIM: Pendaftaran, Tiket, dan Absensi QR"; Kelompok 3 + nama kelompok; 7 anggota + NPM (keputusan user, PDF menulis NIM); MK, dosen, prodi, fakultas, UNIPI + logo; tanggal.
- **Daftar Isi (1).**
- **BAB I Pendahuluan (1):** 1.1 Latar Belakang; 1.2 Tujuan (boleh ditambah 1.3 Metodologi ringkas berupa peta TOGAF ADM).
- **BAB II Analisis Masalah (3):** 2.1 Current State (BPMN as-is); 2.2 Pain Points (tabel); 2.3 Kebutuhan fungsional/nonfungsional (rubrik: "Analisis Masalah dan Kebutuhan").
- **BAB III Arsitektur Integrasi (6),** judul subbab persis seperti di PDF: 3.1 High-Level Diagram (1); 3.2 Component Design (1,25); 3.3 Technology Stack (0,75); 3.4 Integration Patterns (1,5, termasuk justifikasi pola); 3.5 Security Framework (1, termasuk UU PDP); 3.6 Monitoring and Observability (0,5).
- **BAB IV Implementasi dan Migrasi (5):** 4.1 Roadmap (1); 4.2 Bukti Implementasi berisi screenshot demo, skema API, dan hasil uji (3); 4.3 Risk Assessment (1, matriks risiko).
- **BAB V Kesimpulan dan Rekomendasi (1):** 5.1 Kesimpulan; 5.2 Rekomendasi.
- **Daftar Pustaka (1):** pakai satu gaya secara konsisten (disarankan IEEE numerik karena hemat ruang); hanya referensi terverifikasi, sekitar 10–14 entri.
- **Lampiran (1):** link + QR repositori; link video demo; minimal satu diagram detail (misalnya ERD lengkap); daftar file .drawio lainnya.
- Total: 1+1+1+3+6+5+1+1+1 = 20.

Repo saat ini privat. Tambahkan ke langkah manual §14: undang akun dosen atau jadikan repo publik saat pengumpulan.

Kapasitas teks (TNR 12, spasi 1,5, lebar 14 cm): sekitar 280–310 kata per halaman teks penuh. Kurangi bila ada gambar atau tabel.

Gambar dibuat dengan draw.io, diberi caption "Gambar X.Y", dan dirujuk di teks:
- high-level/blueprint (3.1)
- BPMN as-is (2.1)
- sequence to-be bayar→sertifikat (3.4)
- context map / dekomposisi bounded context (3.2)
- ERD ringkas (3.2)
- deployment compose + gateway (3.3)
- roadmap / arsitektur transisi (4.1)

Gerbang:
1. **KERAS:** PDF final (dirender Word, cadangan LibreOffice) diukur dengan pdfinfo, harus ≤20 halaman. Estimasi docx/layout saat build harus ≤19 sebagai margin.
2. **KERAS:** lint struktur. Semua judul wajib di atas ada dengan teks persis. Setiap gambar punya caption dan dirujuk di teks. 4.2 memuat minimal satu screenshot, tabel endpoint API, dan ringkasan hasil uji. Daftar Pustaka tidak kosong, dan Lampiran memuat link repo.
3. **LUNAK:** jumlah halaman per BAB (dihitung dari halaman awal tiap "BAB" di PDF lewat pdftotext) dibandingkan dengan anggaran. Selisih hanya memicu peringatan dan saran pangkas/tambah, bukan build gagal.

## RD06 (rubrik-dosen) [high]

Kriteria di [T hal.7]: 'Analisis Masalah dan Kebutuhan 15%: Kelengkapan dan kedalaman analisis current state'. Plan §1 hanya memuat satu kalimat tentang masalah. Belum ada model proses as-is, stakeholder, akar masalah, maupun daftar kebutuhan. Padahal materi dosen sudah menyediakan alatnya: baseline/target dan gap analysis (Phase B, [P2]), functional silos beserta dampaknya ([P3]), tantangan silo/heterogenitas/legacy serta stakeholder dan RACI ([P1]), dan BPMN ([P5]).

**Perbaikan:** Tambahkan kerangka Bab 2 "Analisis Masalah dan Kebutuhan" (±3 hlm, masuk anggaran 20 hlm) ke baris M10. Tambahkan juga pemeriksaan isinya ke DoD §13.6.

2.1 Satu tabel per 4 domain EA [P2] (Business/Data/Application/Technology) dengan kolom Baseline (as-is) | Target (to-be) | Gap, mengikuti gap analysis Phase B [P2]. Isi baseline dari teks kasus [T hal.3]: Google Form, transfer manual, grup WA, rekap peserta/tiket/dana sponsor manual, sertifikat manual. Detail yang tidak ada di teks kasus (Word/Canva, spreadsheet sponsor, cek mutasi rekening) ditulis "[asumsi – validasi wawancara]".

2.2 BPMN as-is di draw.io:
- Pool "Panitia BEM/HIMA" berisi lane per divisi: Divisi Registrasi, Bendahara, Divisi Acara/Gate, Sekretaris.
- Pool terpisah "Peserta", opsional juga "Bank/e-wallet", dihubungkan dengan message flow.
- Setiap manual handoff diberi anotasi.
- GForm, spreadsheet, dan chat WA digambar sebagai data object.
Dasarnya [P5]: "Pool, Lane (per departemen)".

2.3 Tabel pain point → dampak (kategori [P3]: manual handoff, bottleneck, tanpa visibility, error & rework, risiko compliance) → akar masalah (functional silos, heterogenitas alat [P1/P3]; "legacy" hanya bila bisa dibenarkan) → ID kebutuhan.

2.4 Stakeholder menurut kategori [P1]:
- Executive sponsor: Ketua BEM/HIMA atau Ketua Pelaksana.
- End users: peserta, panitia (Bendahara, Sekretaris, Registrasi/Acara), dan petugas gate.
- Vendor/partner: Tripay dan penyedia absensi (mitra mock).
- Tambahan: sponsor eksternal (kepentingannya transparansi dana, dilayani audit trail pendanaan) dan kemahasiswaan kampus (penerima LPJ).
- Kelompok 3 dipetakan ke peran SA/BA/DevOps/Data Eng.
Buat RACI dengan format [P1] untuk aktivitas: buat event, verifikasi bayar, terbitkan tiket, absensi, sertifikat, laporan dana/LPJ, kelola data pribadi.

2.5 FR-xx/NFR-xx yang terukur dan bisa ditelusuri ke Tugas K3 [T hal.3] dan Wajib 1–3 [T hal.6]. Contoh: tiket terbit ≤30 dtk (p95, kondisi normal) setelah PAID, validasi scan ≤1 dtk, sertifikat ≤5 mnt setelah event ditutup. Angka to-be diambil dari hasil uji M8.

Jangan mengarang angka as-is. Pakai placeholder "[data wawancara]", buat instrumen 5 pertanyaan di docs/laporan/instrumen-wawancara.md, dan tambahkan langkah manual di §14: wawancara 1–2 panitia BEM/HIMA sebelum tenggat minggu ke-9. MORNING_REPORT mencantumkan placeholder yang masih terbuka.

Pemeriksaan DoD §13.6: Bab 2 memuat 2.1–2.5, dan setiap FR/NFR punya ID yang bisa ditelusuri ke pain point dan ke bukti di Bab 4.2.

## RD07 (rubrik-dosen) [high]

Plan belum memakai kerangka inti dari dosen: (1) 'blueprint' dan 4 domain Business/Data/Application/Technology ([P1], [P2]); (2) TOGAF ADM fase A–H dengan baseline–target–gap ([P2]); (3) Zachman 6×6, yaitu Planner/Owner/Designer/Builder/Implementer/User × What/How/Where/Who/When/Why ([P1], [P2]); (4) Functional Decomposition 5 langkah: identifikasi fungsi utama, pecah sub-fungsi, definisikan interface, evaluasi kohesi & coupling, validasi & ulang ([P3]); (5) taksonomi coupling/cohesion, Integration Layer, dan data governance ([P3]). Di §3, 9 bounded context langsung muncul tanpa diturunkan dari fungsi bisnis.

**Perbaikan:** Turunkan severity ke medium. Perubahan cukup di dokumen (Track D/M10) ditambah 1 baris di §3. Tambahan maksimal sekitar 2,5 halaman dari batas 20 halaman.

Prioritas:
- Wajib: (0), (b), (c)
- Sebaiknya: (a), (d), (e)
- Opsional: Zachman, tes impor Go

(0) Persistensi
- Tambahkan bagian "Kerangka dosen P1–P5" di docs/PLAN.md. Isinya ringkasan konsep beserta halaman slide:
  - P1: blueprint, 4 domain, audit trail = Regulatory Compliance, TOGAF, Zachman, RACI
  - P2: Four Domain, ADM A–H + Requirements Management, baseline–target–gap, Zachman 6×6
  - P3: Layered Architecture, Functional Decomposition 5 langkah, coupling/cohesion, Integration Layer, data governance
  - P4: Monolith-First, DDD, Context Map
  - P5: L1–L4
- Catat juga struktur bab resmi:
  - Bab 1: latar belakang, tujuan
  - Bab 2: current state, pain points
  - Bab 3: 3.1 High-Level Diagram, 3.2 Component Design, 3.3 Technology Stack, 3.4 Integration Patterns, 3.5 Security Framework, 3.6 Monitoring & Observability
  - Bab 4: 4.1 Roadmap, 4.2 Bukti Implementasi, 4.3 Risk Assessment
  - Bab 5
- Saat M0, salin PDF tugas dan P1–P5 dari folder tmp WhatsApp ke ~/.eventbemhim/materi/ (di luar repo). Slide tidak di-commit; cukup dikutip sebagai materi kuliah di Daftar Pustaka.

(a) Subbab tambahan "1.3 Metodologi" (maksimal ⅓ halaman)
- Isinya tabel pemetaan fase ADM ke bab:
  - A Vision → Bab 1
  - B Business: baseline = current state, gap = pain points (Bab 2); target → 3.1
  - C Data + Application → 3.2
  - D Technology → 3.3
  - E Opportunities & Solutions (pemilihan dan justifikasi pola) → 3.4
  - F Migration Planning → 4.1, dengan prioritas value/risk di 4.3
  - G Implementation Governance → 4.2 (CI hijau dan hasil uji sebagai conformance check)
  - H Change Management → Bab 5 (jalur evolusi Monolith-First, lalu Strangler/microservices)
  - Requirements Management → tabel traceability pain point → kebutuhan → komponen → tes
- Tulis: "ADM sesuai materi P2 (TOGAF 9.2); fasenya tetap sama di TOGAF Standard 10th Edition (The Open Group, 25 Apr 2022, https://www.opengroup.org/open-group-announces-launch-togaf-standard-10th-edition)".

(b) 3.1 High-Level Diagram
- Satu diagram draw.io "blueprint target" dengan 4 lajur domain:
  - Business: aktor dan proses to-be
  - Data: entitas inti / SSoT
  - Application: web, api, worker, absensi, Tripay, Google OIDC, SMTP
  - Technology: compose, gateway nginx, Postgres, RabbitMQ
- Beri label layer (P3) dan level integrasi L1–L4 (P5).
- Zachman ringkas 3×6 (baris Owner/Designer/Builder) hanya dimasukkan jika halaman cukup. Isi selnya artefak nyata, contohnya Owner-How = BPMN to-be, Designer-What = ERD logis, Builder-Where = compose + nginx.

(c) 3.2 Component Design
- Sajikan Functional Decomposition 5 langkah sebagai pohon: fungsi utama → sub-fungsi → 9 bounded context.
  - Langkah 3: OpenAPI + skema event.
  - Langkah 4: tabel singkat per konteks. Targetnya data coupling lewat ID/event dan functional cohesion. Content coupling tidak boleh ada, artinya tidak ada akses ke tabel milik konteks atau sistem lain; absensi punya DB sendiri.
  - Langkah 5: divalidasi oleh tes.
- Tambahkan context map ringkas (P4) dengan ACL ke Tripay dan Absensi (sudah ada di §3), plus glosarium maksimal 8 istilah.
- Opsional: tes batas impor paket Go di CI.

(d) Matriks data governance (di 3.2, atau Lampiran bila halaman ketat)
- Kolom: entitas → pemilik konteks/sistem → SSoT → konsumen → klasifikasi (publik/internal/PII) → retensi.
- Selaraskan dengan bagian UU PDP di §8.

(e) Audit trail
- Satu kalimat di Bab 1 atau 3.5: audit trail adalah Regulatory Compliance (P1 hlm 8), dipakai untuk LPJ dana/sponsor dan akuntabilitas UU PDP.

Tambahan di §3 plan:
- "Bounded context diturunkan dengan Functional Decomposition P3 (docs/architecture/decomposition.md)".

## RD08 (rubrik-dosen) [high]

Plan §4 hanya mendaftar pola. Yang belum ada: (1) posisi solusi pada evolusi Point-to-Point → Shared Database → ESB/EAI → API-First → Event-Driven → Serverless ([P1]); (2) perbandingan point-to-point / hub-and-spoke / ESB / event-driven ([P2]); (3) contoh pola sesuai kriteria dosen, 'API, event, SSO, CQRS, MDM' ([T hal.7]); (4) 'Matriks pemilihan level integrasi' ([P5]). Pemetaan level di §3 juga kurang presisi menurut [P5]. L1 'ledger, view 360' bukan pendekatan L1 (yang termasuk L1: Shared Database, Data Replication, ETL/ELT). L3 'UI scanner mitra' adalah UI terpisah, bukan 'satu portal, tidak perlu login ke banyak aplikasi'. L4 tidak disertai BPMN. Yang paling penting: tabel [P5] menulis orkestrasi 'Best For: proses kompleks, audit trail penting' dan koreografi 'Visibility: sulit dilacak'. Plan memilih koreografi untuk kasus yang justru menuntut audit trail, tanpa membahas konflik ini.

**Perbaikan:** 0) Di M0, salin PDF P1–P5 dan Tugas v2 dari folder tmp WhatsApp ke ~/.eventbemhim/referensi/ (di luar git). Di M10, Bab 3.4 wajib mengutip file-file ini beserta nomor halamannya.

1) Di §3, ganti baris "Level integrasi" dengan matriks per titik integrasi yang memakai kriteria P5 hlm.19:
- core→Tripay: L2, API sinkron (create/detail) ditambah callback webhook async ber-HMAC.
- worker→absensi: L2, REST dipicu event internal ticket.issued, idempoten per ticket_ref.
- absensi→core: L2, webhook HMAC bertimestamp, async dengan retry.
- api↔worker: L1 Shared Database yang HANYA dipakai di dalam sistem inti, ditambah L2 MQ (outbox→RabbitMQ). Antar-sistem sengaja tidak memakai shared DB karena tight coupling dan SPOF (P5 hlm.5).
- panel: L3 gaya portlet (P5 hlm.12). Berupa widget "Pemindaian terbaru, sumber: Absensi" yang diambil lewat endpoint core baru `admin/events/{id}/gates/scans`. Endpoint ini memproksi `scans/recent` milik absensi memakai API key org, tanpa PII dan tanpa iframe; nama peserta di-resolve oleh core dari ticket_ref. Ditambah provisioning device dari panel (sudah ada di §2/§6), sehingga panitia tidak perlu login ke absensi. UI scanner /absensi/ tetap dianggap UI milik mitra dan TIDAK diklaim sebagai L3.
- alur bayar→sertifikat: L4 dengan BPMN.
Hapus "ledger" dari L1. Impor Google Form/CSV (ETL) hanya dicantumkan jika benar-benar dibangun dan dites; statusnya opsional, sebagai alat migrasi di Bab 4.1.

2) Di §4, tambahkan bagian "Justifikasi":
- Isi tabel P5 hlm.17 dengan konteks kasus ini.
- Keputusan hybrid ditulis apa adanya. Terhadap Tripay dan absensi, core berperan sebagai koordinator lewat ACL; mitra tidak berlangganan event core. Langkah-langkah internal dikoreografikan lewat event RabbitMQ. Tidak memakai engine orkestrasi (Temporal/Camunda, P5 hlm.16) karena menambah layanan dan SPOF, serta terlalu berat untuk compose 1 port.
- Visibilitas: buat VIEW `v_registration_lifecycle` dengan status pending_payment→paid→ticket_issued→pass_synced→attended→certified | expired | refunded. VIEW dibentuk dari timestamp tabel yang sudah ada, ditambah kolom baru `tickets.absensi_synced_at`.
- correlation_id = registration_id; untuk event.closed memakai event_id, lalu diturunkan per registrasi. Nilai ini dibawa di header AMQP, log, dan audit. X-Request-ID hanya dipakai sebagai id per-hop. Ini mengoreksi aturan "CorrelationId=X-Request-ID" dari riset rabbitmq.
- Job di worker menandai alur macet dengan ambang per transisi yang diatur lewat env, di atas tangga retry 10 dtk→1 mnt→10 mnt:
  - paid→ticket_issued dan ticket_issued→pass_synced: kuning jika >2 mnt, merah jika >15 mnt atau pesan ada di DLQ.
  - event_closed→certified: merah jika >30 mnt.
  - ticket_issued→attended tidak dipantau.
  Hasilnya tampil di view 360 dan panel Integrasi. Sweeper kedaluwarsa dan auto-close berfungsi sebagai penangan timeout.
- Penolakan ESB mengacu ke P4 hlm.12. Siapkan jawaban untuk pertanyaan "RabbitMQ juga terpusat?": broker hanya merutekan, tanpa transformasi atau logika bisnis. Dengan quorum queue ditambah outbox, broker yang mati hanya menunda event, tidak menghilangkannya.
- Serverless tidak diperlukan karena hosting lokal sudah cukup (T hlm.6).

3) Bab 3.4 maksimal 2,5 halaman. Rincian monitoring dipindah ke 3.6. Anggap Lampiran ikut dihitung dalam batas halaman. Isinya:
a. Paragraf posisi solusi pada evolusi integrasi P1 hlm.7 (API-first + event-driven), ditambah tabel mini 4 topologi dari P2 hlm.8.
b. Tabel maksimal 8 pola dengan 4 kolom: pola dan kategori dosen | pain point | alternatif yang ditolak dan alasannya | bukti (file/endpoint/tes).
   - Mulai dari 3 pola kunci K3 di T hlm.2: event/webhook chain, 360-degree view (CQRS-lite), dan otomatisasi sertifikat.
   - Lalu: API Gateway + API-first (OpenAPI); RabbitMQ pub-sub dibandingkan Redis (T hlm.6), dengan klaim competing consumers hanya jika ada minimal 2 consumer per antrean yang teruji; outbox + idempotent consumer + retry/DLQ; webhook HMAC; ACL ≈ wrapper/API facade (P1 hlm.12), termasuk alasan memilih Tripay dibanding Midtrans/Xendit yang dianjurkan T hlm.6.
   - SSO dan MDM opsional, dan harus dibingkai jujur: "federated login OIDC (Google IdP) + satu portal" dan "MDM-lite: core adalah system of record untuk identitas dan master event; mitra hanya menerima event_id + ticket_ref pseudonim".
c. Matriks level dari poin 1.
d. Tabel orkestrasi vs koreografi beserta keputusan dari poin 2.
e. BPMN to-be di draw.io dengan pool Peserta, Sistem Inti, Tripay, Absensi, dan Panitia; message flow menandai titik integrasi. Masukkan ke daftar diagram M10. Jika halaman sempit, gunakan untuk menggantikan satu diagram sequence.

4) DoD:
- M6 mencakup VIEW lifecycle, deteksi alur macet, dan widget absensi, masing-masing dengan tesnya.
- Checklist M10 mewajibkan Bab 3.4 memuat a–e dengan sitasi P1/P2/P4/P5/T.

## RD09 (rubrik-dosen) [high]

Judul Bab 4 di [T hal.6] adalah 'Implementasi dan Migrasi: 4.1 Roadmap ...'. Plan hanya berisi milestone pengembangan M0–M11 (satu malam) dan frasa 'Strangler/Monolith-First sebagai jalur evolusi' (§4), tanpa rencana migrasi dari Google Form, transfer manual, grup WA, dan sertifikat manual. Materi dosen yang relevan: legacy ditangani dengan Wrapper, API facade, Strangler Fig ([P1]); roadmap 5 fase Assessment → Design → Integrasi Data → Integrasi Aplikasi → Optimization ([P3]); Strangler Fig, Branch by Abstraction, Parallel Run, Database per Service ([P4]); Phase F Migration Planning ([P2]).

**Perbaikan:** 1) Kerangka laporan. Tambahkan bagian "Kerangka laporan" ke plan, lalu salin ke docs/PLAN.md saat M0. Isinya FORMAT LAPORAN dari hal. 6 dokumen tugas: Bab 1–5 dengan sub-bab 3.1–3.6 dan 4.1 Roadmap / 4.2 Bukti Implementasi / 4.3 Risk Assessment. Sertakan juga path PDF tugas dan slide P1–P5. Opsional: salin file-file itu ke folder gitignored seperti .agent/ref/, karena folder tmp WhatsApp bisa terhapus.

2) Isi 4.1 Roadmap: sekitar 1 halaman plus 1 diagram draw.io yang menunjukkan as-is → transisi → to-be. Pakai 5 fase dari P3, diskalakan ke minggu.
- F1 Assessment: inventaris silo (Google Form, transfer manual + rekap bendahara, grup WA, sertifikat manual), stakeholder, dan RACI [P1].
- F2 Design: target, gap analysis, ADR. Prioritaskan berdasarkan value & risk seperti TOGAF Phase F [P2].
- F3 Integrasi Data: ETL impor CSV dari Google Form, plus data governance (kamus data, aturan dedupe, retensi).
- F4 Integrasi Aplikasi bertahap dengan gaya Strangler Fig per kapabilitas. Facade-nya adalah satu tautan pendaftaran per event di kanal publik; tautan itu dialihkan dari Google Form ke sistem baru, event demi event. Urutannya: pembayaran + tiket lebih dulu (data pendaftaran lama diimpor), lalu absensi QR menggantikan grup WA, lalu sertifikat otomatis. Sebelum cutover, lakukan Parallel Run [P4] pada 1 event pilot: bandingkan rekap manual dengan hasil sistem (jumlah daftar, bayar, hadir, sertifikat, dan saldo dana).
- F5 Optimization: monitoring, retensi PDP, dan ekstraksi layanan dari modular monolith dimulai dari modul paling terisolasi. Notification dipilih sesuai studi kasus P4; Certificate disebut sebagai kandidat berikutnya atas usulan kelompok. Pemisahan skema per bounded context menjadi langkah menuju database per service.
- Tulis tegas bahwa prototipe sudah mewujudkan state target, sedangkan roadmap adalah rencana adopsi oleh BEM/HIMA.

3) Bukti untuk F3. Kerjakan di M6 dengan timebox, setelah alur inti hijau. Endpoint: POST /api/v1/admin/events/{id}/registrations/import, menerima multipart CSV dari "Download responses (.csv)".
- Pemetaan kolom: Timestamp dan judul pertanyaan dipetakan ke nama, email, dan NPM (opsional).
- Validasi input: batas ukuran file dan jumlah baris, encoding UTF-8 dengan BOM.
- ?dry_run=true tidak menulis ke DB; responsnya berupa ringkasan dan daftar baris yang ditolak beserta alasannya.
- Dedupe berdasarkan email yang dinormalisasi + event, sehingga impor ulang idempoten. Cek kapasitas event.
- Audit registration.imported dengan source_system=google-form-csv, actor, jumlah, dan request_id, tanpa PII.
- PDP: impor sudah termasuk pemrosesan (Pasal 16(1) UU 27/2022). Karena itu, simpan field minimal saja dengan status imported_pending_consent. Jangan terbitkan tiket, sinkron ke absensi, atau tagih pembayaran sampai peserta mengonfirmasi consent versi baru. Konfirmasi dilakukan lewat satu email pemberitahuan (outbox → notification). Di tes pakai fake SMTP, untuk demo pakai data sintetis. Data yang tidak dikonfirmasi dihapus setelah N hari.
- Peserta hasil impor tidak dibuatkan password. Tandai sumbernya agar tidak ikut terhapus oleh sweeper akun belum terverifikasi, dan agar akun bisa diklaim lewat login Google atau verifikasi email.
- Opsional: peserta yang sudah transfer tidak ditagih ulang. Panitia menandainya lunas manual, yang menghasilkan entri ledger dan audit dengan source_system=manual-transfer.
- Laporan baris yang ditolak, bila diekspor sebagai CSV, disanitasi dari formula injection (=, +, -, @).
- Tambahkan 1 tes integrasi (dry-run tanpa efek; commit; impor ulang menghasilkan 0 baris baru; audit tercatat) dan 1 screenshot untuk 4.2.

4) Risk Assessment. Tandai tabel §15 sebagai risiko eksekusi build yang tidak dipakai di laporan. Buat 4.3 secara terpisah sebagai matriks kemungkinan × dampak untuk risiko migrasi dan operasi:
- adopsi oleh panitia/peserta;
- kualitas data hasil impor;
- peralihan payment gateway dari sandbox ke produksi;
- internet/kamera di gate, dengan mitigasi input kode manual;
- kebocoran data / UU PDP;
- SPOF satu server, dengan mitigasi backup dan uji pemulihan;
- login Google diblokir di in-app browser IG/WA.
Setiap mitigasi ditautkan ke bukti di 4.2.

File kritis: /Users/dandi/.claude/plans/pasted-content-id-7cce-kelompok-matkul-synthetic-turing.md (§4, §10 M6/M10, §15, dan bagian kerangka laporan yang baru); docs/PLAN.md; backend/internal/registration/ (importer); docs/api/openapi.yaml; docs/laporan/ dan docs/diagrams/ (diagram transisi .drawio).

## ARS-01 (arsitektur-integrasi) [high]

§4 langkah 1–3 dan M3 ('sweeper kedaluwarsa') hanya menggambarkan jalur bahagia. Belum ada aturan untuk empat kasus. (a) PAID tiba setelah sweeper melepas kursi. Callback Tripay di-retry tiap 2 menit, maksimal 3x (https://tripay.co.id/developer?tab=callback), jadi bisa datang beberapa menit setelah expires_at. (b) Peserta ganti kanal sehingga ada dua percobaan bayar aktif, lalu keduanya dibayar. Dokumentasi publik Tripay tidak memuat endpoint cancel atau refund; bagian yang ada hanya channel, fee-calculator, transaction create/detail/check-status, payment-instruction, merchant/transactions, dan open-payment (dicek 2026-10-16 di https://tripay.co.id/developer). Akibatnya VA/QRIS lama tetap bisa dibayar sampai kedaluwarsa. (c) Callback EXPIRED/FAILED dari percobaan lama ikut mengedaluwarsakan registrasi, padahal percobaan baru masih aktif. (d) Refund, pembatalan oleh peserta, dan event dibatalkan panitia belum punya alur, padahal ledger punya kind refund dan Tripay mengirim status REFUND. Dampaknya: peserta sudah bayar tapi tidak dapat tiket/kursi, terjadi overbooking diam-diam, dan pembayaran ganda tidak tercatat.

**Perbaikan:** Tambah §4a 'Mesin status pembayaran & kursi' (MUST di M3, diuji di M8):

1) **expired_time wajib dikirim**, berupa unix timestamp absolut.
   - Nilainya = clamp(PAYMENT_EXPIRY_MIN, default 30 menit, ke min/max kanal). Ambil dari tabel statis kanal: QRIS/QRIS_SHOPEEPAY 10–60; DANA/SHOPEEPAY 15–60; BRIVA/MANDIRIVA/PERMATAVA 60–4320; BCAVA 15–4320; BNIVA 15–1440; MUAMALATVA 60–180 (https://tripay.co.id/developer?tab=channels).
   - Simpan `payments.expires_at` dari respons create.

2) **registrations.status**: pending_payment → confirmed | expired | cancelled; confirmed → refund_requested → refunded (jika ditolak, kembali ke confirmed).
   - Kursi terpakai bila status pending_payment, confirmed, atau refund_requested.
   - Satu pintu: `seats.Acquire(tx, eventID)` = `SELECT events FOR UPDATE`, lalu cek status event masih buka, lalu `COUNT < capacity`.
   - Pintu ini dipakai saat daftar, event gratis (langsung confirmed + outbox), dan late-accept.

3) **payments.status**: CREATING → UNPAID → PAID | EXPIRED | FAILED; PAID → REFUND.
   - CREATING → CREATE_FAILED hanya setelah `GET merchant/transactions?merchant_ref=` kosong (https://tripay.co.id/developer?tab=merchant-transactions). CREATING yang lebih tua dari 2 menit juga dicek dengan cara ini.
   - Unique partial index `payments(registration_id) WHERE status IN ('CREATING','UNPAID')`.
   - Ganti metode hanya boleh setelah percobaan aktif EXPIRED/FAILED. UI memperingatkan agar instruksi lama tidak dibayar.
   - Callback dicocokkan lewat merchant_ref. Bila provider_ref masih NULL, callback tetap diterima lalu provider_ref diisi.

4) **Hold**:
   - Saat daftar: `now() + 15 menit`.
   - Saat percobaan dibuat: `expires_at + 15 menit`, lebih panjang dari jendela retry callback ±6 menit (2 menit × 3; https://tripay.co.id/developer?tab=callback).

5) **Sweeper** (di worker, tiap 1 menit, `pg_try_advisory_lock`):
   - Tx pendek: pilih registrasi pending yang lewat hold (`SKIP LOCKED`, `LIMIT 50`), lalu COMMIT.
   - Panggil `transaction/detail` di LUAR transaksi, timeout ≤10 detik.
   - Tx baru: kunci registrations → payments, cek ulang status, lalu terapkan hasilnya:
     - PAID: jalankan fungsi yang sama dengan callback.
     - EXPIRED/FAILED: tandai payment-nya saja.
     - Masih UNPAID: perpanjang 5 menit, maksimal sampai `expires_at + 60 menit`, lalu set `needs_review` dan tampilkan alert di panel.
     - Error dari Tripay: lewati, coba lagi di siklus berikutnya.
   - Registrasi menjadi expired HANYA bila tidak ada percobaan CREATING/UNPAID.

6) **Callback**:
   - EXPIRED/FAILED hanya mengubah payment terkait.
   - PAID (urutan kunci registrations → payments → events):
     - pending → confirmed.
     - expired/cancelled → `seats.Acquire`. Berhasil: confirmed + audit `payment.late_accepted`. Penuh atau event batal: `refunds(late_payment_full | event_cancelled)`.
     - Registrasi sudah confirmed oleh percobaan lain → `refunds(duplicate_payment)`.
   - Balasan:
     - Semua hasil di atas dan duplikat: 200 `{"success":true}`.
     - Error transien DB: 5xx `{"success":false}` supaya Tripay retry. Sweeper menjadi jaring pengaman.
   - REFUND:
     - payment → REFUND, reversal ledger, `refunds` completed (buat baris baru bila belum ada).
     - Tiket void dan outbox `ticket.revoked`, lalu absensi-sync memanggil `DELETE /absensi/api/v1/passes/{ticket_ref}` (endpoint yang sudah ada).
     - Sertifikat dicabut; /verify menampilkan status 'dicabut'.

7) **Tabel refunds**: (payment_id, amount, reason, status requested|completed|rejected, method manual|tripay, evidence_ref, decided_by, completed_at).
   - Diselesaikan manual oleh admin, atau ditutup otomatis oleh callback REFUND.
   - Setiap transisi masuk audit. Saat completed, buat reversal ledger.
   - Default: tidak ada refund setelah check-in (bisa diubah lewat config).
   - Panel Integrasi menampilkan antrean refunds dan needs_review.

8) **Aturan kunci**: urutan baku registrations → payments → events, dan jangan memegang lock DB selama I/O jaringan.

9) **Tes**:
   - PAID setelah expired, saat kursi masih ada dan saat kursi penuh.
   - Dua PAID untuk satu registrasi.
   - EXPIRED dari percobaan lama saat percobaan baru aktif.
   - Create timeout lalu datang callback PAID.
   - Callback REFUND.
   - Sweeper berjalan saat Tripay down.

**SHOULD** (M6, bila waktu cukup; tidak memblokir DoD):
- Pembatalan oleh peserta: sebelum bayar → cancelled; sesudah bayar → refund_requested.
- Event dibatalkan panitia: tx1 `UPDATE events SET status='cancelled'` + outbox `event.cancelled`. Consumer memproses per batch: confirmed → refund_requested + tiket void lewat `ticket.revoked`; pending → cancelled; kirim email.
- Tidak perlu endpoint absensi baru.

## ARS-02 (arsitektur-integrasi) [high]

Di §4 langkah 1–2, kursi dijaga dengan FOR UPDATE, API memanggil transaction/create, lalu menyimpan payments(UNPAID). Ada dua cara mengimplementasikannya, dan keduanya bermasalah. Jika semuanya dalam satu transaksi, kunci baris event tertahan selama panggilan HTTP, karena kunci baris baru lepas di akhir transaksi (https://www.postgresql.org/docs/current/explicit-locking.html). Akibatnya semua pendaftar event itu mengantre di belakang latensi/timeout Tripay. Jika baris payment baru disimpan setelah respons Tripay: (a) crash/timeout setelah Tripay membuat transaksi menghasilkan transaksi yatim yang tetap bisa dibayar; (b) callback (QRIS dibayar cepat, atau simulator) bisa tiba sebelum INSERT commit sehingga merchant_ref tidak dikenal; (c) UPDATE ke UNPAID tanpa syarat yang jalan setelah callback memproses PAID menurunkan status, lalu sweeper mengedaluwarsakannya.

**Perbaikan:** §8, aturan desain (tidak absolut): handler request dan consumer tidak boleh memanggil layanan eksternal (Tripay, absensi, SMTP, Google) sambil memegang transaksi atau lock baris DB. Transaksi dibuat sependek mungkin. Pengecualian yang dicatat: outbox relay boleh publish AMQP selama hanya memegang lock baris outbox (leader tunggal lewat advisory lock), atau memakai pola baca → publish → tandai.

§4 langkah 2 + M3: alur percobaan bayar (`POST registrations/{id}/payments`).

1) tx1 (pendek)
   - `SELECT registrations ... FOR UPDATE`.
   - Validasi status pending_payment dan hold. Kalau hold habis, ambil ulang kursi di tx1.
   - Kalau sudah ada attempt aktif (CREATING, atau UNPAID yang belum lewat expires_at), kembalikan attempt itu. Ini membuat double-click idempoten.
   - INSERT payments(status='CREATING', merchant_ref ASCII unik per attempt mis. `EBH-<uuidv7 attempt>`, amount, method, expires_at=rencana).
   - Perpanjang hold sampai ≥ expired_time + grace, tulis audit, lalu COMMIT.

2) Di luar transaksi: panggil transaction/create (timeout 10–15 dtk, expired_time eksplisit).

3) Tangani hasilnya:
   - a) 2xx + success:true + parse OK → tx2: `UPDATE payments SET provider_ref, pay_code, pay_url, checkout_url, qr_string, qr_url, raw_create (teredaksi), expires_at=to_timestamp(expired_time), status = CASE WHEN status='CREATING' THEN 'UNPAID' ELSE status END WHERE id=$1`.
   - b) Ditolak pasti (4xx atau success:false) → `status='CREATE_FAILED' WHERE status='CREATING'`.
   - c) Timeout, 5xx, galat jaringan, atau galat parse setelah 2xx → biarkan CREATING. UI menampilkan "Menunggu konfirmasi Tripay". Jangan pernah mengulang merchant_ref yang sama.

4) Rekonsiliasi di worker (attempt CREATING berumur >30 dtk, tiap ±1 mnt):
   - Panggil `GET merchant/transactions?merchant_ref=`.
   - Kalau ditemukan: isi provider_ref, pay_code, pay_url, checkout_url, status, dan expires_at dari expired_at. Endpoint ini tidak mengembalikan qr_*, jadi untuk QRIS tampilkan checkout_url.
   - Kalau tetap tidak ditemukan setelah 10 mnt: tandai CREATE_FAILED dan izinkan attempt baru.
   - Sweeper tidak boleh mengedaluwarsakan attempt CREATING. Attempt UNPAID direkonsiliasi lewat transaction/detail sebelum diberi status EXPIRED.

5) Callback
   - Cari berdasarkan merchant_ref, lalu `FOR UPDATE`.
   - provider_ref masih NULL → isi dari reference callback.
   - provider_ref sudah terisi tapi berbeda → catat sebagai anomali, jangan ubah status.
   - Transisi yang diizinkan: CREATING|UNPAID → PAID|EXPIRED|FAILED, dan PAID → REFUND.
   - PAID untuk attempt berstatus CREATE_FAILED/EXPIRED masuk jalur "PAID terlambat": konfirmasi kalau kursi masih ada; kalau tidak, tandai refund manual dan tulis audit.
   - merchant_ref tidak dikenal tapi signature valid → simpan di payment_callbacks (payment_id NULL, status orphan), balas {"success":true}, dan tampilkan di panel Integrasi.

Tes:
- Double-submit hanya menghasilkan 1 transaksi Tripay.
- Fake Tripay membuat transaksi lalu timeout → rekonsiliasi mengadopsi transaksi itu.
- Callback untuk attempt CREATING → status menjadi PAID.
- tx2 yang terlambat setelah PAID tidak menurunkan status.
- Callback EXPIRED dengan merchant_ref tidak dikenal → dibalas success:true dan disimpan sebagai orphan.
- Reference berbeda untuk merchant_ref yang sama → ditolak.

Severity: medium. File kritis:
- backend/internal/payment/service.go
- backend/internal/payment/callback.go
- backend/internal/payment/reconcile.go
- backend/internal/payment/tripay/client.go
- backend/migrations/core/*_payments.sql

## ARS-03 (arsitektur-integrasi) [high]

Pada langkah 4–5, consumer notification dan absensi-sync sama-sama memproses ticket.issued secara paralel. Email QR bisa sampai sebelum absensi mengenal pass. Bila absensi down, pesan di-retry 10 dtk → 1 mnt → 10 mnt lalu masuk DLQ, dan peserta sah ditolak 'tidak dikenal' di gerbang. Untuk void/refund, plan hanya punya DELETE passes. Pesan create yang sempat gagal dan masuk antrean retry bisa diproses SETELAH DELETE, karena redelivery dan antrean retry mengubah urutan (https://www.rabbitmq.com/docs/queues). Akibatnya pass yang sudah dicabut dibuat ulang, dan tiket yang sudah di-refund tetap valid. Absensi juga tidak punya endpoint daftar pass untuk rekonsiliasi, dan metadata event (untuk cek salah event/kedaluwarsa) tidak dijamin tiba sebelum pass.

**Perbaikan:** Lakukan sebelum openapi.yaml dibekukan di M0/M1.

1. **Kontrak absensi.** Ganti POST/DELETE passes dengan `PUT /absensi/api/v1/passes/{ticket_ref}`, body `{event_ref, pass_code, status: active|revoked, version}`.
   - Perilakunya upsert: perubahan diterapkan hanya jika `version` > versi tersimpan. Jika tidak, balas 200 beserta versi tersimpan (idempoten, RFC 9110 §9.2.2).
   - Revoke disimpan sebagai tombstone: baris dipertahankan berisi ticket_ref, event_ref, status=revoked, version, revoked_at, dan pass_code_hash. Tombstone tetap dibuat walaupun ticket_ref belum pernah dikenal. Inilah yang mencegah create basi menghidupkan pass lagi, dan sekaligus memenuhi minimisasi PDP.
   - Hapus DELETE dari kontrak. Kalau tetap dipertahankan, jadikan alias revoke yang mewajibkan `version`.

2. **Binding event tanpa sinkronisasi terpisah.**
   - Pass membawa `event_ref`.
   - Device dibuat per event secara sinkron dari panel: `admin/events/{id}/gates` memanggil `POST /absensi/api/v1/devices {event_ref, valid_from, valid_until}`.
   - "Salah event" berarti pass.event_ref ≠ device.event_ref. "Kedaluwarsa" berarti waktu scan di luar jendela device.
   - Tidak perlu tabel events atau mekanisme ensure-parent di absensi.

3. **Model core.**
   - Tambah `tickets.version`, yang naik hanya untuk perubahan yang relevan bagi gerbang: terbit, rotasi kode, dan void.
   - Tambah `tickets.absensi_synced_version`.
   - Hapus `absensi_pass_id`. Korelasi lintas sistem, termasuk payload webhook scan, memakai `ticket_ref`.

4. **Consumer absensi-sync berbasis state.**
   - Bind ke ticket.issued, ticket.revoked, registration.cancelled, dan erase.
   - Setiap pesan hanya berfungsi sebagai pemicu: baca state tiket terkini, lalu kirim PUT.
   - Dalam satu tx: `absensi_synced_version = GREATEST(stored, versi dari respons)`, catat processed_messages, dan tulis outbox pass.registered atau pass.revoked.
   - Pemetaan status: active/used → active, void → revoked.
   - Dengan cara ini requeue DLQ dari panel menjadi aman.

5. **Pemulihan otomatis.**
   - Sweeper di worker berjalan tiap 1–5 menit dan saat health absensi kembali up. Ia mengambil `tickets WHERE absensi_synced_version < version` lalu memicu sinkronisasi, tanpa bergantung pada DLQ.
   - Tambah `GET /absensi/api/v1/passes?event_ref=&cursor=` yang mengembalikan ticket_ref, version, dan status. Endpoint ini dipakai untuk mendeteksi drift lewat tombol "Sinkronkan ulang gerbang", saat gate dibuat, dan pada H-1.
   - Panel menampilkan jumlah tiket yang belum tersinkron.

6. **Opsional (keputusan UX).**
   - Email atau notifikasi in-app "tiket siap" diikat ke pass.registered, dan /app menampilkan label "sedang diaktifkan".
   - Jika dipakai, beri fallback: email tetap dikirim setelah N menit.
   - Tanpa langkah ini pun gerbang tetap benar berkat sweeper.

7. **Tes.**
   - Revoke lalu create basi, dan requeue DLQ setelah void, tidak menghidupkan pass.
   - Dua push bersamaan diselesaikan berdasarkan version.
   - Absensi mati 30 menit, lalu sweeper menyinkronkan tanpa requeue manual.
   - Webhook scan dipetakan lewat ticket_ref.
   - Erase menghasilkan tombstone tanpa PII.

## ARS-04 (arsitektur-integrasi) [high]

§5 hanya menyebut prev_hash/hash, trigger yang menolak UPDATE/DELETE, dan endpoint verifikasi. Callback, webhook, dan consumer worker menulis audit bersamaan. Dua transaksi READ COMMITTED bisa membaca head yang sama sehingga lahir dua baris dengan prev_hash sama (fork). Urutan id bigserial juga tidak sama dengan urutan commit, karena nilai sequence dialokasikan saat INSERT dan tidak di-rollback (https://www.postgresql.org/docs/current/functions-sequence.html). Bila hash dihitung di Go, hasil hitung ulang tidak akan cocok: time.Time berpresisi nanodetik (https://pkg.go.dev/time#Time) sedangkan timestamptz mikrodetik (https://www.postgresql.org/docs/current/datatype-datetime.html), dan jsonb tidak mempertahankan urutan key maupun spasi (https://www.postgresql.org/docs/current/datatype-json.html). Selain itu TRUNCATE tidak memicu trigger ON DELETE (https://www.postgresql.org/docs/current/sql-truncate.html), dan pemilik tabel selalu bisa mengubah atau menonaktifkan trigger (https://www.postgresql.org/docs/current/ddl-priv.html).

**Perbaikan:** Desain audit M2 (usulan ARS-04 dengan koreksi):

1) Tabel public.audit_log
- Kolom:
  - seq bigint PRIMARY KEY: gapless, diisi oleh fungsi, BUKAN bigserial.
  - ts timestamptz NOT NULL.
  - actor_type, actor_id, source_system, action, entity_type, entity_id, subject_user_id, event_id, request_id, ip_trunc.
  - details jsonb tanpa PII, supaya erase UU PDP tidak perlu menyentuh audit.
  - prev_hash text NOT NULL UNIQUE.
  - hash text NOT NULL.
- TANPA foreign key ke tabel bisnis. FK memicu FOR KEY SHARE yang bisa deadlock dengan FOR UPDATE untuk kapasitas, dan juga menghalangi anonimisasi.
- UNIQUE(seq) dan UNIQUE(prev_hash) menjadi jaring pengaman: fork tidak bisa ter-commit dan berubah menjadi error.

2) Helper tunggal audit_row_hash(prev_hash, seq, ts, actor_type, …, details)
- LANGUAGE sql STABLE.
- Isinya: encode(sha256(convert_to(prev_hash || jsonb_build_array(seq, to_char(ts AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"'), actor_type, actor_id, source_system, action, entity_type, entity_id, subject_user_id, event_id, request_id, ip_trunc, details)::text,'UTF8')),'hex').
- Dipakai oleh append DAN verify.

3) Fungsi audit_append(...)
- plpgsql VOLATILE SECURITY DEFINER, pemilik eventbem_owner.
- SET search_path = pg_catalog, public, pg_temp, dan semua nama tabel ditulis lengkap sebagai public.*.
- Urutan langkah:
  - RAISE bila current_setting('transaction_isolation') <> 'read committed'.
  - PERFORM pg_advisory_xact_lock(<konstanta audit unik, dicatat di internal/platform/pglock.go; tidak sama dengan goose 4097083626 atau lock leader outbox>).
  - SELECT seq, hash FROM public.audit_log ORDER BY seq DESC LIMIT 1.
  - seq := coalesce(head_seq,0)+1.
  - prev := coalesce(head_hash,'GENESIS').
  - ts := clock_timestamp().
  - INSERT dengan hash := audit_row_hash(...).
- Boleh menerima array entri.
- Dalam transaksi migrasi yang sama: REVOKE ALL ON FUNCTION audit_append(...) FROM PUBLIC; GRANT EXECUTE ... TO eventbem_app.

4) Dilarang
- Menghitung hash di Go.
- Memakai SELECT … FOR UPDATE pada baris head.
- Memakai urutan id bigserial sebagai urutan rantai.

5) Pemanggilan dari Go
- audit.Append mengumpulkan entri selama transaksi berjalan.
- audit_append dipanggil sebagai pernyataan TERAKHIR sebelum COMMIT, dalam isolasi READ COMMITTED (default PostgreSQL).
- Hasilnya lock tertahan singkat, dan urutan rantai sama dengan urutan commit.

6) Peran database
- Skrip /docker-entrypoint-initdb.d membuat eventbem_owner (NOSUPERUSER, pemilik skema dan tabel, dipakai goose lewat DATABASE_URL_MIGRATE) dan eventbem_app (dipakai api dan worker lewat DATABASE_URL). Skrip ini hanya berjalan di volume kosong (https://github.com/docker-library/docs/blob/master/postgres/content.md).
- POSTGRES_USER, yang berstatus superuser, tidak dipakai aplikasi.
- Untuk audit_log, eventbem_app hanya mendapat SELECT dan EXECUTE audit_append. Tidak ada INSERT, UPDATE, DELETE, atau TRUNCATE.
- Pasang trigger BEFORE UPDATE OR DELETE FOR EACH ROW dan BEFORE TRUNCATE FOR EACH STATEMENT yang menjalankan RAISE EXCEPTION.

7) Verifikasi
- Satu query window ORDER BY seq yang mengembalikan seq pertama yang rusak, yaitu bila salah satu berlaku:
  - hash ≠ audit_row_hash(...).
  - prev_hash ≠ lag(hash).
  - seq − lag(seq) ≠ 1.
  - Baris pertama bukan (seq 1, 'GENESIS'), atau tidak cocok dengan checkpoint bila segmen lama sudah dipangkas sesuai retensi.
- Opsional: audit_checkpoints harian berisi (seq, hash head) yang juga dikirim ke log atau email admin, untuk mendeteksi ekor rantai yang dipotong.
- Di laporan disebut tamper-evident, bukan tamper-proof terhadap superuser atau owner.

8) Tambahan DoD M2
- 50 goroutine menjalankan append bersamaan, lalu verify OK dan seq berurutan 1..N tanpa celah.
- audit_append dipanggil di transaksi REPEATABLE READ menghasilkan error.
- eventbem_app mencoba UPDATE/DELETE/TRUNCATE dan mendapat permission denied.
- Owner menjalankan TRUNCATE dan trigger melakukan RAISE.
- Superuser meng-UPDATE satu baris dan verify menunjuk seq baris itu.
- Registrasi (dengan FOR UPDATE kapasitas) berjalan paralel dengan callback tanpa deadlock.

File kritis:
- backend/migrations/core/<nnn>_audit_log.sql
- backend/internal/audit/{append.go,verify.go,audit_test.go}
- backend/internal/platform/pglock.go
- skrip initdb untuk peran postgres
- docker-compose.yml (DSN owner terpisah dari DSN app)

## SEC-01 (keamanan-pdp) [high]

Peran `committee` bersifat global. Tidak ada entitas organisasi/keanggotaan, padahal demo punya dua penyelenggara. Akibatnya panitia HIMA bisa membuka peserta, view 360°, ledger, dan audit event BEM, begitu pula sebaliknya. Rute panitia dan admin bercampur di `/admin/*` tanpa matriks peran per rute. Seed admin dari `ADMIN_EMAILS` juga belum menetapkan kapan peran admin mulai aktif.

**Perbaikan:** (1) Model data, dikerjakan di migrasi M2 sebelum ada data audit atau ledger:
- `organizations(id, slug citext unique, name, logo?)`.
- `org_members(org_id, user_id, role CHECK (role='committee'), added_by, added_at, PRIMARY KEY(org_id,user_id))`. Hanya akun yang emailnya sudah terverifikasi yang bisa menjadi anggota.
- `events.org_id NOT NULL` ditambah `UNIQUE(id, org_id)`.
- `ledger_entries.org_id NOT NULL` dengan FK komposit `(event_id, org_id) → events(id, org_id)`. Untuk entri sponsor atau biaya tingkat organisasi, `event_id` dibiarkan NULL (MATCH SIMPLE).
- `audit_log.org_id` boleh NULL (NULL berarti aksi sistem atau admin) dan ikut dihitung dalam hash.
- `users.role` hanya berisi `participant|admin`. Status panitia ditentukan oleh keanggotaan organisasi.
- Seed: dua organisasi (BEM UNIPI dan HIMA TI), masing-masing dengan satu akun panitia sintetis dan event-nya sendiri, supaya isolasi bisa didemokan.

(2) API:
- Kelompok "panitia/admin" dipecah menjadi dua prefix.
- `/api/v1/orgs/{orgId}/{events,dashboard,participants,participants/{id}/360,ledger,audit,events/{id}/gates,exports}`:
  - Dijaga middleware `RequireOrgMember`, yang mengecek `org_members` di DB setiap request. JWT hanya membawa `sub` dan peran global.
  - Semua query memakai `WHERE ... AND org_id=$org`, dan objek milik organisasi lain dibalas 404.
  - Admin yang bukan anggota boleh lewat, tetapi setiap aksesnya dicatat sebagai audit `admin.cross_org_access`.
- `/api/v1/admin/{users,orgs,orgs/{id}/members,system/health,queues,queues/{q}/requeue,audit,audit/verify}` hanya untuk admin.
- Proyeksi 360 tidak menyalin nama atau email. Data itu diambil dengan join ke `users` saat dibaca.
- SSE `stream` menyaring event berdasarkan keanggotaan organisasi.
- Device key gate hanya bisa dibuat oleh panitia organisasi pemilik event, dan terikat ke `event_id`.

(3) Admin:
- Peran admin hanya berlaku bila `lower(email)` ada di `ADMIN_EMAILS` DAN `email_verified_at IS NOT NULL`.
- Status ini dicocokkan ulang saat start dan saat login/refresh. Setiap promote atau demote dicatat di audit `auth.admin_granted`/`auth.admin_revoked` dengan `source_system=config`. Demote juga mencabut refresh token family.
- Rute admin membaca peran dari DB, bukan dari JWT.
- Seed tidak membuat password. Akun password yang belum terverifikasi tidak bisa login.
- `admin/users` tidak bisa memberi peran admin; endpoint ini hanya mengelola keanggotaan organisasi dan suspend. Dengan begitu tidak ada jalur eskalasi lewat panel.

(4) Konsistensi lintas track:
- Perbarui §5, §6, §7, §10 M2, dan §13 DoD-5.
- Di §7, menu Integrasi/health/queue/DLQ dipindah ke bagian Admin, dan panel panitia diberi pemilih organisasi.
- Tulis kebijakan per operasi di `docs/api/openapi.yaml` (`security` + `x-authz: public|participant|org-committee|admin|hmac|device`) dan jadikan itu satu-satunya tabel kebijakan.

(5) Tes:
- `chi.Walk` mengenumerasi rute di router `api` dan `absensi`. Setiap kombinasi METHOD+pola wajib punya entri `x-authz` di OpenAPI; rute tanpa entri membuat tes gagal.
- Kebijakan diverifikasi lewat perilaku: tiap rute dipanggil sebagai anonim, peserta, panitia org A, panitia org B, dan admin, lalu hasilnya (401/403/404/2xx) dicocokkan dengan tabel.
- Tes IDOR: QR tiket, PDF sertifikat, pembayaran, `me/export`.
- Tes lintas organisasi: peserta, 360, ledger, audit, ekspor CSV, gates, SSE.
- Tes BFLA: panitia memanggil `admin/users` dan requeue harus dapat 403.
- Tes `ADMIN_EMAILS`: signup dengan email admin yang belum terverifikasi tidak menjadi admin; email dihapus dari env lalu restart membuat peran turun dan tercatat di audit.

## SEC-02 (keamanan-pdp) [high]

Kontrak auth hanya punya `verify-email`. Jika tautan di email berupa GET yang langsung mengonsumsi token, pemindai tautan seperti Outlook Safe Links akan membukanya sebelum manusia. Kasus semacam ini sudah dilaporkan untuk magic link (https://forum.ghost.org/t/magic-links-don-t-work-when-outlook-safe-links-are-enabled/18033 , https://ideasbugs.featurebase.app/p/outlook-safe-links-breaks-photoai-magic-login-links-with-invalid ; confidence medium). Rantai serangannya: (a) penyerang mendaftar dengan email korban dan password miliknya; (b) pemindai membuka tautan sehingga akun terverifikasi; (c) ketika korban kemudian login dengan Google, kebijakan riset google-oauth kasus (c) (user terverifikasi + Google authoritative → auto-link) menautkan Google korban ke akun yang password-nya dipegang penyerang. Masalah lain: tidak ada endpoint forgot/reset-password maupun logout-all; token di query string ikut tercatat di log nginx existing dan Cloudflare; respons register/login berpotensi membocorkan email mana yang terdaftar. `http.CrossOriginProtection` selalu meloloskan GET (https://raw.githubusercontent.com/golang/go/master/src/net/http/csrf.go), jadi GET yang mengubah state tidak terlindungi.

**Perbaikan:** Pakai usulan (1)–(6) dengan koreksi dan tambahan berikut.

(1) Tautan konfirmasi
- Format tautan: `${PUBLIC_BASE_URL}/verifikasi-email#t=<token>` dan `${PUBLIC_BASE_URL}/reset-password#t=<token>`. Tambahkan kedua halaman ini ke daftar halaman §7.
- Halaman membaca fragmen lalu langsung menghapusnya dengan `history.replaceState`.
- Halaman TIDAK PERNAH memanggil API saat dimuat, karena sandbox pemindai bisa menjalankan JS. Aksi baru terjadi setelah tombol "Konfirmasi" diklik. Opsional: tombol "Bukan saya" yang menghapus akun yang belum terverifikasi.
- `POST /api/v1/auth/verify-email` dan `POST /api/v1/auth/reset-password` hanya menerima POST; GET/HEAD dibalas 405. GET/HEAD ke rute SPA tidak boleh punya efek samping.
- Verify dan reset TIDAK membuat sesi; cukup arahkan pengguna ke `/login`. Ini sesuai OWASP dan mencegah login-CSRF yang memakai token milik penyerang.

(2) Token
Sesuai usulan: 32 byte dari crypto/rand, disimpan sebagai SHA-256, sekali pakai, terikat ke user_id + email + purpose, berlaku 24 jam untuk verifikasi dan 30 menit untuk reset. Menerbitkan token baru membatalkan token lama dengan purpose yang sama.

(3) Endpoint baru
- Tambah `auth/forgot-password`, `auth/reset-password`, `auth/resend-verification`, dan `auth/logout-all`.
- Reset password: respons seragam, cabut semua refresh family, naikkan `users.token_version`, batalkan token lain yang masih aktif, kirim email notifikasi, dan tampilkan identitas Google yang tertaut beserta tombol "Putuskan".
- Endpoint yang mengirim email (register, forgot, resend) dibatasi per alamat tujuan (mis. 3 per jam), selain limit per IP.

(4)–(6) Sesuai usulan, dengan dua catatan:
- Throttling per akun memakai jeda eksponensial, bukan kunci permanen, karena OWASP memperingatkan risiko DoS.
- Klaim `tv` dicek di setiap request lewat lookup primary key.

(7) Pertahanan berlapis di titik penggabungan akun
- Ini menggantikan aturan "link akun hanya jika email_verified" di §8 dan memperketat kasus riset (c).
- Jika login Google cocok dengan akun yang punya `password_hash` dan belum punya identitas Google, jangan auto-link. Minta pengguna login dengan password atau melakukan reset lewat email dulu, baru tautkan (Sudhodanan & Paverd, USENIX Security 2022).
- Setelah tertaut: cabut semua refresh family, naikkan `token_version`, kirim notifikasi, dan catat audit `auth.google.linked`.
- Akun yang hanya memakai Google (tanpa password) tidak terpengaruh.

Tes yang perlu ditambahkan
- GET/HEAD ke tautan maupun ke API tidak mengubah status apa pun.
- Halaman tidak memanggil API sebelum tombol diklik.
- Token yang dipakai ulang atau sudah kedaluwarsa ditolak.
- Verify dan reset tidak mengeluarkan cookie sesi.
- Respons register, forgot, dan resend identik untuk email baru maupun yang sudah terdaftar.
- Setelah reset, refresh token lama dan access token lama (karena `tv` berubah) ditolak.
- Login Google ke akun yang punya password meminta password atau reset.
- Limit per alamat email berlaku.

## SEC-03 (keamanan-pdp) [high]

Plan tidak mendefinisikan role Postgres, sehingga jalan pintas yang paling mungkin diambil adalah satu `POSTGRES_USER` (superuser) untuk api, worker, dan absensi. Akibatnya 'sistem mitra dengan DB sendiri' hanya berlaku di atas kertas, karena absensi bisa membaca dan mengubah DB inti, dan sifat append-only audit/ledger bisa dilewati (lihat SEC-04). Secara default PUBLIC memegang CONNECT ke semua database (https://www.postgresql.org/docs/current/ddl-priv.html). Selain itu, riset go-libs menyarankan migrasi dijalankan saat startup api, artinya role runtime api harus menjadi pemilik skema (punya hak DDL).

**Perbaikan:** Tambahkan subbagian "Least-privilege PostgreSQL" di §3, §5, §8, dan §9. Kerjakan di M0, lalu uji di M2, M5, dan M8. Severity: medium.

1) Buat ops/postgres/initdb/01-roles.sh (bash, executable).
- Pakai set -euo pipefail dan psql -v ON_ERROR_STOP=1.
- Password dioper lewat psql -v dan ditulis sebagai :'var' di heredoc ber-quote. Jangan interpolasi lewat shell.
- CREATE ROLE eventbem_owner, eventbem_app, absensi_owner, absensi_app. Semuanya LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE.
- Buat DB secara idempoten: SELECT 'CREATE DATABASE eventbem' WHERE NOT EXISTS (SELECT 1 FROM pg_database WHERE datname='eventbem') \gexec. Setelah itu, SELALU jalankan ALTER DATABASE eventbem OWNER TO eventbem_owner. Lakukan hal yang sama untuk absensi dengan absensi_owner.
- REVOKE ALL ON DATABASE eventbem, absensi FROM PUBLIC.
- GRANT CONNECT ON DATABASE eventbem TO eventbem_app, dan GRANT CONNECT ON DATABASE absensi TO absensi_app.

Pengaturan compose:
- POSTGRES_USER=postgres, POSTGRES_DB tidak di-set.
- Healthcheck: pg_isready -h 127.0.0.1 -U postgres -d postgres.
- Password superuser hanya ada di env service postgres.
- POSTGRES_HOST_AUTH_METHOD=trust dilarang.
- Password role berupa hex acak supaya aman ditaruh di URL DSN.
- Tambahkan ke .env.example: CORE_DB_URL / CORE_MIGRATE_DB_URL dan ABSENSI_DB_URL / ABSENSI_MIGRATE_DB_URL.

2) Migrasi 00001 untuk tiap DB, dijalankan sebagai owner:
- ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO <db>_app, plus GRANT USAGE, SELECT ON SEQUENCES TO <db>_app. Tabel goose_db_version sudah dibuat sebelum 00001, jadi tidak ikut ter-grant.
- Setelah tabelnya dibuat: REVOKE UPDATE, DELETE ON audit_log, ledger_entries (ditambah tabel checkpoint SEC-04 kalau ada) FROM eventbem_app.
- TRUNCATE, TRIGGER, dan REFERENCES tidak pernah diberikan.

Aturan desain yang wajib menyertainya:
- Append rantai hash: di transaksi READ COMMITTED, panggil SELECT pg_advisory_xact_lock(<konstanta>) sebagai statement terpisah. Baru setelah itu baca hash terakhir lalu INSERT. Jangan pakai FOR UPDATE atau LOCK TABLE, karena keduanya butuh hak UPDATE dan rawan membuat rantai bercabang.
- Koreksi ledger dicatat sebagai baris reversal baru, bukan UPDATE.
- audit_log ditulis sudah minimal: IP dipotong dan tanpa PII di details.
- Pemangkasan retensi audit/ledger hanya lewat subcommand maintenance yang memakai DSN owner, bukan lewat sweeper di worker.

3) Hapus "goose saat startup api/absensi" dari plan. Ganti dengan dua service one-shot, tanpa profile, dengan restart: "no":
- migrate-core: biner backend dengan subcommand migrate, memakai DSN eventbem_owner.
- migrate-absensi: biner absensi dengan subcommand migrate, memakai DSN absensi_owner. Dengan begitu sistem mitra mengelola skemanya sendiri.

Dependensi: api dan worker depends_on migrate-core (condition: service_completed_successfully, plus postgres healthy). absensi depends_on migrate-absensi. Service runtime hanya memegang DSN app.

DoD §13.1 diubah: semua service long-running healthy dan kedua migrate berstatus Exited(0), dicek dengan docker compose ps -a.

4) Jaringan:
- core: api, worker, postgres, rabbitmq.
- absensi_db: absensi, postgres.
- partner: api, worker, absensi. Untuk REST passes/devices dan webhook.
- edge: gateway, web, api, absensi.

Hasilnya absensi tidak bisa menjangkau RabbitMQ. Opsi isolasi yang lebih kuat: container postgres-absensi terpisah dari image yang sama.

5) Koneksi:
- Set pool_max_conns secara eksplisit, misalnya api 10 dan worker 6, ditambah koneksi dedicated untuk LISTEN dan leader.
- CONNECTION LIMIT role diisi total tersebut ditambah cadangan, misalnya 30.
- Alternatif: buat role login eventbem_api dan eventbem_worker sebagai anggota group NOLOGIN eventbem_app.

6) Tes dengan testcontainers, memakai skrip init yang sama ditambah env password role:
- Sebagai eventbem_app: UPDATE, DELETE, dan TRUNCATE pada audit_log, ALTER TABLE audit_log DISABLE TRIGGER ALL, dan SET session_replication_role=replica harus gagal dengan SQLSTATE 42501.
- Connect absensi_app ke eventbem dan eventbem_app ke absensi harus gagal dengan FATAL 42501.
- Insert audit secara paralel tidak boleh membuat rantai bercabang.
- Kalau memakai Snapshot/Restore (butuh WithDatabase("eventbem"), aman karena init idempoten): setelah setiap Restore, ulangi ALTER DATABASE … OWNER TO, REVOKE dari PUBLIC, dan GRANT CONNECT. Atau jalankan tes ACL di kontainer segar.

7) Catat di DECISIONS.md dan laporan Bab 3.5 sebagai kontrol least privilege.

## SEC-04 (keamanan-pdp) [high]

Desain 'prev_hash/hash + trigger menolak UPDATE/DELETE' belum cukup, karena lima hal:
(1) api dan worker menulis audit bersamaan. Di READ COMMITTED, dua transaksi bisa membaca ekor rantai yang sama sehingga muncul dua baris dengan prev_hash sama, dan `audit/verify` gagal secara acak (tes paralel dan demo jadi flaky).
(2) Pemilik tabel bisa menjalankan `ALTER TABLE ... DISABLE TRIGGER USER` tanpa superuser (https://www.postgresql.org/docs/current/sql-altertable.html). Superuser atau role dengan hak SET bisa memakai `session_replication_role=replica` (https://www.postgresql.org/docs/current/runtime-config-client.html). TRUNCATE tidak memicu trigger ON DELETE (https://www.postgresql.org/docs/current/sql-truncate.html).
(3) SHA-256 polos bisa dihitung ulang oleh siapa pun yang punya akses tulis ke DB.
(4) Penghapusan N baris terakhir tidak terdeteksi tanpa jangkar eksternal.
(5) jsonb menormalkan urutan key dan spasi (lihat riset tripay-crosscheck), dan timestamptz beresolusi mikrodetik (https://www.postgresql.org/docs/current/datatype-datetime.html) sementara Go bekerja dalam nanodetik, sehingga hash yang dihitung ulang bisa tidak cocok.

**Perbaikan:** (1) Serialisasi penulis
- Buat tabel `audit_head(id smallint PK CHECK(id=1), seq bigint NOT NULL, last_mac bytea NOT NULL)`, di-seed oleh migrasi dengan seq=0 dan last_mac=32 byte nol.
- Append dilakukan di akhir setiap tx bisnis, di READ COMMITTED, untuk semua entri tx itu sekaligus: `UPDATE audit_head SET seq=seq+$n WHERE id=1 RETURNING seq,last_mac`, lalu hitung MAC berurutan, lalu INSERT, lalu `UPDATE audit_head SET last_mac=$1`.
- Alternatif yang setara: `pg_advisory_xact_lock(k)`, lalu statement BARU `SELECT seq,mac FROM audit_log ORDER BY seq DESC LIMIT 1`.
- Dilarang: `FOR UPDATE` pada baris ekor, dan urutan rantai berbasis bigserial.
- `audit_log.seq` dijadikan PRIMARY KEY tanpa FK ke tabel lain. Tujuannya menghindari lock coupling dengan baris panas, dan supaya log tetap utuh saat data dianonimkan.
- Tx yang memakai RR/SERIALIZABLE di-retry saat mendapat 40001.

(2) MAC dan kanonisasi
- `mac = HMAC-SHA256(key[kid], json.Marshal([seq, ts, actor_type, actor_id, source_system, action, entity_type, entity_id, request_id, ip_trunc, details_text, hex(prev_mac)]))`. Simpan `kid` di setiap baris.
- Kunci 32 byte dibuat lokal saat M0, hanya ada di env api dan worker, tidak pernah disimpan di DB.
- `ts = time.Now().UTC().Truncate(time.Microsecond)` dibuat SETELAH lock didapat. Saat verifikasi, normalkan dengan `.UTC()` (atau set pgx ScanLocation=UTC), dan petakan NULL ke null secara konsisten.
- `details_text TEXT` di-MAC apa adanya. Tambahkan `details jsonb GENERATED ALWAYS AS (details_text::jsonb) STORED` untuk keperluan query.
- Isi audit hanya ID dan nama field, tanpa nilai PII maupun karakter kontrol. IP disimpan terpotong (/24 untuk IPv4, /48 untuk IPv6). Alasannya, baris yang sudah ber-MAC tidak bisa dianonimkan belakangan (sejalan dengan §8 "audit tetap utuh").

(3) Imutabilitas
- Trigger RAISE `BEFORE UPDATE OR DELETE FOR EACH ROW` dan `BEFORE TRUNCATE FOR EACH STATEMENT` pada audit_log dan audit_checkpoints.
- Pada audit_head, hanya DELETE dan TRUNCATE yang diblok.
- Privilege (SEC-03): owner adalah role migrasi. Role runtime api dan worker hanya mendapat INSERT/SELECT, ditambah UPDATE pada audit_head. Runtime tidak pernah memakai POSTGRES_USER (superuser).

(4) Jangkar
- (a) Setiap append mencatat `audit.append seq mac` ke log stdout. Ini jangkar di luar DB yang berjalan terus.
- (b) Worker menulis `audit_checkpoints(cp_seq, audit_seq, audit_mac, at, cp_mac)` setiap 1 menit atau setiap 50 entri (diatur lewat env). Checkpoint dirantai dengan HMAC dan dilindungi trigger serta privilege yang sama.
- (c) Opsional `AUDIT_ANCHOR_EMAIL`. Head seq+MAC juga dicatat di MORNING_REPORT dan naskah demo.
- `audit/verify` mengembalikan valid_until_seq, first_broken_seq, head_seq, head_mac, dan last_checkpoint, ditambah metrik `audit_chain_valid`.
- Klaim di laporan:
  - Modifikasi dan penyisipan terdeteksi bila pelakunya tidak memegang kunci.
  - Potong ekor oleh role aplikasi terdeteksi lewat checkpoint.
  - Potong ekor oleh owner/superuser hanya terdeteksi dengan membandingkan head ke jangkar di luar DB.

(5) Provenance actor
- actor dan source_system diturunkan dari kredensial yang sudah terautentikasi: JWT sub, key-id webhook absensi, device id, 'tripay' setelah HMAC callback valid, atau nama consumer worker. Tidak pernah dari body atau header yang dikirim klien.

Tes M2/M8 (jalankan juga di kontainer Linux/CI, bukan hanya di host Mac)
- 2 pool koneksi × 50 goroutine append paralel: verify valid dan seq tanpa celah.
- Owner menjalankan DISABLE TRIGGER lalu UPDATE: first_broken_seq menunjuk baris yang tepat.
- UPDATE, DELETE, dan TRUNCATE sebagai role app: semuanya ditolak.
- Hapus ekor melewati checkpoint terakhir: terdeteksi.
- Host dengan TZ=Asia/Jakarta: round-trip ts tetap valid.

## SEC-05 (keamanan-pdp) [high]

UI scanner mitra (HTML/JS yang di-embed di Go dan merender hasil scan) berjalan di origin yang sama dengan SPA inti. Path cookie bukan batas keamanan; MDN menyebut 'The only way to protect the cookie is by using a different domain or subdomain' (https://developer.mozilla.org/en-US/docs/Web/API/Document/cookie). Skrip di `/absensi/` bisa memanggil `fetch('/api/v1/auth/refresh',{credentials:'include'})` lalu membaca access token dari responsnya. Request seperti ini membawa `Sec-Fetch-Site: same-origin`, yang tetap diloloskan `http.CrossOriginProtection` (csrf.go), dan localStorage pun dipakai bersama. Asumsi riset nginx-gateway bahwa Path=/api/v1/auth 'cocok karena /absensi/ berada di origin yang sama' keliru. Akibatnya, satu XSS di mock mitra (misalnya nama peserta dirender lewat innerHTML) sama dengan pengambilalihan akun panitia/admin yang login di browser yang sama.

**Perbaikan:** 0) Severity diturunkan ke medium. Ganti contoh "nama peserta" dengan vektor yang realistis:
- isi QR atau input manual yang dikontrol penyerang;
- pesan error yang memantulkan input itu;
- kode vendor scanner yang berjalan dengan hak origin inti.

1) Mode deployment:
- Default tetap path-mode, tanpa bertanya ke user. Butir 2 DoD §13 tidak berubah.
- Host-mode bersifat opt-in lewat `ABSENSI_PUBLIC_HOST`. Saran namanya `bemhim-absensi.dandi.biz.id`, satu tingkat di bawah `dandi.biz.id` supaya tercakup Universal SSL.
- Gateway: kalau memakai `NGINX_ENVSUBST_FILTER=^GW_`, teruskan sebagai `GW_ABSENSI_HOST`. Server block host-mode hanya dirender (lewat `/docker-entrypoint.d/*.envsh`) bila variabelnya terisi. Nilai kosong menghasilkan `server_name ;` dan nginx gagal start.
- Host absensi HANYA meneruskan `/absensi/`. `/` dibalas redirect relatif ke `/absensi/`, path lain termasuk `/api/` dibalas 404.
- Host utama memakai `location /absensi/ { return 404; }`.
- CSP dan Permissions-Policy diatur per server block, dengan `camera=(self)` hanya di host absensi.
- Panel memakai `ABSENSI_PUBLIC_URL` untuk tautan scanner dan menyerahkan device key lewat fragmen `#`, bukan query string.

2) Isolasi di host-mode. Karena kedua host same-site (`biz.id` ada di PSL), isolasi bergantung pada hal-hal berikut:
- API inti tidak memasang CORS untuk origin absensi.
- Host absensi TIDAK dimasukkan ke `AddTrustedOrigin` di `http.CrossOriginProtection`. Dengan begitu `Sec-Fetch-Site: same-site` ditolak untuk POST.
- Refresh dan logout hanya menerima POST.
- Cookie refresh diberi prefix `__Host-` (Secure, Path=/, tanpa Domain). Ini menggantikan saran riset `__Secure-` dengan `Path=/api/v1/auth`. Alasannya: skrip di subdomain saudara, baik absensi maupun subdomain lain seperti `mail.dandi.biz.id`, tidak bisa menanam cookie bernama sama untuk session fixation.
- Nama cookie tetap bisa dikonfigurasi untuk dev di http://localhost.
- Karena Path=/, di path-mode gateway menghapus header Cookie di `location /absensi/` (semua `proxy_set_header` disertakan ulang). Tujuannya agar backend mitra tidak pernah menerima kredensial inti.

3) Hardening UI absensi, berlaku di kedua mode:
- DOM hanya dibangun dengan `textContent`/`createElement`.
- Isi QR dan input manual divalidasi format serta panjangnya. Pesan error selalu ditampilkan sebagai teks.
- Trusted Types dipasang sebagai Report-Only dulu, lalu enforce. Ponyfill `barcode-detector@3.2.2` tidak memakai sink Trusted Types, dan dukungannya ada di Chrome 83, Firefox 148, dan Safari 26.
- Skrip vendor di-host lokal, tanpa CDN.
- Device key disimpan di sessionStorage.
- Access token inti hanya di memori (SEC-07).

4) Risiko residual path-mode dicatat di `DECISIONS.md`, Bab keamanan, dan `manual-steps`:
- Perangkat gate memakai profil browser atau jendela privat terpisah, dan tidak login /panel di profil yang sama.
- Tuliskan langkah aktivasi host-mode: record DNS proxied, `server_name` di nginx existing, dan sertifikat origin yang mencakup nama baru.

5) Tes:
- Unit test Set-Cookie: prefix `__Host-`, tanpa Domain, Path=/.
- E2E host-mode di `absensi.localhost:3017`: POST ke `localhost:3017/api/v1/auth/refresh` dengan `credentials:'include'` harus 403 dan responsnya tidak terbaca. `/absensi/` di host utama harus 404.
- Catatan: setup lokal ini tidak mereproduksi kondisi same-site produksi. Perlindungan terhadap cookie tossing dibuktikan lewat unit test cookie.

## DEVOPS-01 (devops-otonomi) [critical]

Plan hanya MENYARANKAN bypass, dan allow-rule disiapkan sebagai cadangan kalau tetap di auto mode. Fakta yang membuat cadangan itu tidak cukup:
(1) Di auto mode, kalau classifier memblokir 3x berturut-turut atau 20x total dalam satu sesi, sesi kembali ke prompt manual. Ambang ini tidak bisa diubah (https://code.claude.com/docs/en/permission-modes.md, bagian Repeated-block thresholds).
(2) Prompt yang dikirim script workflow ke agen tidak dihitung sebagai permintaan user oleh classifier (https://code.claude.com/docs/en/workflows.md). Akibatnya agen workflow mudah diblokir saat git push, brew install, curl ke luar, atau menulis ke .git/.claude (protected path, diputuskan classifier).
(3) Run workflow berhenti menunggu kalau ada prompt izin agen (workflows.md, Behavior and limits). Cron hanya menyala saat REPL idle (deskripsi tool CronCreate), jadi tidak ada yang bisa melepasnya.
(4) Daftar blokir bawaan classifier memuat 'Launching an autonomous agent loop ... --dangerously-skip-permissions' (permission-modes.md). Artinya pemasangan dead-man switch dari auto mode akan ditolak.
(5) Di bypass pun, AskUserQuestion tetap memunculkan prompt (permission-modes.md, Actions no mode auto-approves). Selain itu, skill superpowers:finishing-a-development-branch selalu menyodorkan 3 opsi ke user, dan implementer-prompt subagent-driven-development berisi 'Commit your work' (local-cmd: grep ~/.claude/plugins/cache/claude-plugins-official/superpowers/7.0.0/skills/*).
Bukti lokal: orkestrator berjalan sebagai `claude --dangerously-skip-permissions` dengan cwd proyek (local-cmd: ps; lsof -d cwd).

**Perbaikan:** 1) Ubah §11 "Mode izin": bypass menjadi PRASYARAT, bukan saran. Keputusan ada di tangan user, yaitu memilih opsi pertama dialog persetujuan: "Yes, and switch to BYPASS PERMISSIONS (no further prompts) for this session". Agen tidak bisa mengganti mode sendiri. Hapus kalimat "cadangan bila tetap di mode auto" beserta langkah allow-rule, karena allow-rule tidak berefek di bypass dan sebagian dibuang di auto.

2) Tambahkan gerbang pra-tidur di awal M0, selagi user masih di depan layar. Mode tidak bisa ditanyakan langsung, jadi gunakan probe. Lakukan tiga hal berikut; ketiganya harus jalan tanpa prompt:
   - tulis .claude/settings.local.json (protected path);
   - jalankan satu Edit;
   - jalankan satu perintah Bash non-read-only (mis. `docker compose version`).
   Bila muncul prompt, user menekan Shift+Tab sampai bypass aktif (bypass ada di siklus karena flag peluncuran), lalu ulangi probe.

3) Isi .claude/settings.local.json dengan DENY, bukan allow:
   "AskUserQuestion", "EnterPlanMode", "Bash(sudo *)", "Bash(git push --force*)", "Bash(git push -f*)", "Bash(git push *--force*)", "Bash(git push * -f)", "Bash(git push * -f *)", "Bash(git push *+*)", "Bash(docker volume prune*)", "Bash(docker system prune*)", "Read(~/.ssh/**)".
   - Uji di gerbang: `docker volume prune --help` harus ditolak.
   - Bila uji gagal, mulai ulang dengan `claude --dangerously-skip-permissions --continue` sebelum tidur.
   - Catat di docs/RESUME.md bahwa deny AskUserQuestion dan EnterPlanMode harus dihapus pagi hari.
   - Hindari tool MCP yang bertanda requiresUserInteraction di jalur kerja malam.

4) Pasang dead-man switch (plist + launchctl) di gerbang yang sama, setelah bypass terkonfirmasi.

5) CLAUDE.md proyek (ikut dimuat ke subagen) dan prompt agen workflow memuat aturan berikut:
   - ini mode otonom semalam;
   - dilarang bertanya atau masuk plan mode;
   - agen workflow tidak boleh git commit/push. Timpa instruksi "4. Commit your work" dari subagent-driven-development, atau jangan pakai skill itu untuk track paralel.
   Keluarkan finishing-a-development-branch dari §12 untuk malam ini, karena plan commit langsung ke main.

6) Push, brew install, launchctl, serta panggilan Tripay/SMTP nyata hanya dijalankan di giliran orkestrator. Alasannya membatasi dampak dan menjaga jejak audit, bukan classifier, karena di bypass subagen ikut berjalan dalam bypass.

## DEVOPS-02 (devops-otonomi) [critical]

Menurut docs /goal (https://code.claude.com/docs/en/goal.md):
(1) Evaluator bisa memvonis 'Impossible'. Goal lalu dihapus dan loop berhenti. Padahal DoD §13 #3/#4 bergantung pada pihak luar: channel sandbox Tripay harus diaktifkan user (https://tripay.co.id/developer), SMTP, dan kuota CI. Jadi satu blocker eksternal bisa mengakhiri malam, atau sebaliknya membuat loop memutar sampai 400 giliran.
(2) Goal berstatus 'paused' setelah API rate limit atau 'a hook that ended the turn', dan tidak lanjut sendiri. Yang lanjut otomatis hanya usage limit.
(3) Idle check-in maksimal 3 kali per goal tanpa prompt dari user.
(4) Kalau context overflow tidak teratasi oleh auto-compaction, goal dihapus. Hasil workflow riset ini saja sudah sangat besar di konteks orkestrator.
(5) Cron `*/20` jatuh di menit :00, padahal deskripsi CronCreate menyarankan menghindari :00/:30. Jitter-nya bisa sampai 50% periode.

**Perbaikan:** 1) Ganti kondisi /goal (diketik user sekali, maksimal 4.000 karakter) menjadi:
"/goal Setiap butir DoD docs/PLAN.md §13 berstatus TERPENUHI (bukti: output perintah verifikasi di transkrip) atau BLOCKED-EXTERNAL. BLOCKED-EXTERNAL hanya sah untuk dependensi yang tercantum di §13a (Tripay sandbox: kredensial/aktivasi channel; SMTP mail.dandi.biz.id; GitHub remote/Actions; registry image), dan wajib disertai pesan galat asli, ≥3 percobaan dengan pendekatan berbeda, serta verifikasi pengganti lokal yang hijau. docs/PROGRESS.md dan docs/MORNING_REPORT.md harus mutakhir. Blocker eksternal bukan alasan vonis impossible. Tampilkan `date` setiap giliran. Berhenti setelah 300 giliran atau setelah pukul 06:45 WIB."

2) Tambah §13a dan perbarui §14:
- Pecah DoD #3 menjadi 3a (E2E dengan fake Tripay + tripaysim + fake SMTP, wajib) dan 3b (transaksi sandbox nyata + email nyata, boleh BLOCKED-EXTERNAL).
- Butir kode, tes, dan dokumen internal tidak boleh diberi status BLOCKED-EXTERNAL.
- Tambahkan ke §14: aktifkan channel pembayaran di merchant Simulator Tripay.

3) Koreksi fakta /goal di §11/§11a:
- Verdict Impossible dan 4 galat (autentikasi, saldo kredit habis, overflow konteks yang tidak teratasi kompaksi, model tidak tersedia) MENGHAPUS goal. Goal itu tidak bisa dipasang ulang secara otonom di sesi interaktif.
- API rate limit, 3x retry gagal, dan hook yang mengakhiri giliran membuat goal paused sampai ada prompt berikutnya.
- Hanya usage limit yang lanjut sendiri (dengan autoContinueAtUsageLimit=true).
- Idle check-in maksimal 3 kali per goal (30 mnt, lalu 1 jam, lalu 2 jam).

4) Watchdog:
- CronCreate dengan cron `7,27,47 * * * *`. Delay per job tetap, 0–10 mnt. Catat "next run" dari hasil CronCreate/CronList ke PROGRESS.md.
- Prompt ditulis dalam bahasa alami, BUKAN "/goal …", karena perintah built-in yang terjadwal hanya masuk sebagai teks.
- Isi prompt: baca PLAN, PROGRESS, dan DECISIONS. Giliran watchdog itu sendiri sudah memulai giliran baru, jadi goal yang paused ikut jalan lagi.
- Bila transkrip menunjukkan goal sudah terhapus: catat GOAL-CLEARED beserta alasannya di PROGRESS.md, lalu watchdog mengambil peran sebagai driver.
- Logika macet tetap seperti di plan, termasuk tidak meluncurkan ulang workflow yang belum memberi notifikasi selesai/gagal.
- Kondisi selesai diganti menjadi: semua DoD TERPENUHI, atau sisanya BLOCKED-EXTERNAL dengan bukti. Setelah itu tulis MORNING_REPORT.md, buat docs/DONE, lalu PushNotification dan CronDelete.

5) Disiplin konteks:
- Setiap Workflow memakai `schema` dengan ringkasan ≤2 KB berisi runId, status, file yang berubah, perintah verifikasi + exit code, dan blocker.
- Detail ditulis agen ke `.agent/runs/<runId>.md` (gitignored). Kutipan bukti disalin ke PROGRESS.md.
- Orkestrator tidak menempel log mentah. Pakai Monitor dengan filter.

6) Dead-man switch:
- Bila ada proses claude interaktif TETAPI heartbeat sudah basi >90 mnt (sesi macet, misalnya karena overflow), jangan langsung keluar. Tulis `.agent/STALLED` dan kirim notifikasi macOS lewat osascript.
- Takeover dengan sesi headless `claude -p "/goal …"` (satu-satunya cara otonom memasang ulang goal) hanya bila heartbeat basi >120 mnt. Gunakan `.agent/lock` berisi identitas pemilik, dan cek lock ini sebelum setiap commit/push.

7) Ganti "uji /goal 3 giliran di M0":
- Lakukan inventaris read-only hook Stop dan PreToolUse, lalu catat di DECISIONS.md. Hasil saat ini: tidak ada yang mengeluarkan continue:false. security-guidance hanya memblok maksimal 3x per giliran, dan itu memaksa lanjut.
- Tambahkan guard: `.claude/ralph-loop.local.md` tidak boleh ada selama loop berjalan.

## DEVOPS-03 (devops-otonomi) [critical]

Sisa disk nyata 14 GiB, bukan ±18 GB, dan volume Data sudah 97% (local-cmd: df -h).
Swap sudah terpakai 6,4 dari 7,2 GB, berupa 7 swapfile 1 GB di disk yang sama (local-cmd: sysctl vm.swapusage; ls /System/Volumes/VM). Tekanan RAM semalaman akan menambah swapfile.
Time Machine membuat local snapshot setiap jam (local-cmd: tmutil listlocalsnapshots /), jadi ruang yang dihapus tidak selalu langsung kembali.
Builder GC Docker diset `defaultKeepStorage: 20GB` (local-cmd: cat ~/.docker/daemon.json), lebih besar dari sisa disk. Isi Docker sekarang ±30,6 GB (local-cmd: docker system df).
Ambang prune di plan (<5 GB) terlalu rendah untuk macOS.
Ruang yang AMAN dibersihkan: go-build cache 20 GB, ~/.npm 7,6 GB, Homebrew 994 MB, build cache Docker 2,87 GB (local-cmd: du -sh; docker system df).
Jebakan: 'Local Volumes 21,96 GB, 12,13 GB reclaimable' itu milik proyek lain (uji-zetset, zetpod-local, zetchat, oltgo; local-cmd: docker volume ls). Stack uji-zetset bahkan sedang berjalan.

**Perbaikan:** Tambah scripts/agent/disk-guard.sh. Isinya hanya pengukuran dan tuas aman. Panggil sebelum `docker compose build`, sebelum `make test`/`make e2e`, sebelum `brew install` (LibreOffice/draw.io), dan di setiap tick watchdog.

1) Ukur tiga angka, log ke .agent/logs/disk.log, dan catat ke PROGRESS setiap milestone:
   - FREE = kolom Avail dari `df -k /System/Volumes/Data`. Jangan pakai kolom Capacity `df /`.
   - IMPORTANT = NSURLVolumeAvailableCapacityForImportantUsageKey lewat `osascript -l JavaScript` (free + purgeable).
   - SWAP = `sysctl vm.swapusage`.

2) Gerbang pra-tidur, saat user masih bangun (FREE sekarang 12 GiB, sudah di ambang peringatan):
   a. Minta izin user sekali untuk `tmutil thinlocalsnapshots / 40000000000 4`. Ini mekanisme purge bawaan macOS dan tidak menyentuh backup TM eksternal. man tmutil tidak menandai verb ini butuh root. Pastikan FREE naik ke ≥30 GiB, lalu catat izin dan hasilnya di DECISIONS.md.
   b. Jangan ubah defaultKeepStorage. Restart engine akan memutus stack uji-zetset. Gantinya, pakai prune eksplisit di langkah 4a.

3) Ambang berdasarkan FREE:
   - Di bawah 15 GiB: peringatan.
   - Di bawah 10 GiB: jalankan tuas di langkah 4.
   - Di bawah 6 GiB setelah semua tuas dicoba: jeda build, e2e, testcontainers, dan install.
     - Kalau thinning tidak diizinkan, tunggu purge otomatis macOS. Cek ulang tiap 5 menit, maksimal 30 menit. Lanjut bila FREE ≥8 GiB. Kalau tidak pulih, tandai BLOCKED.
   - Kalau SWAP naik lebih dari 2 GiB atau memory_pressure kritis, kurangi workflow paralel dari 4 ke 2.

4) Tuas, dijalankan berurutan. Ukur ulang setiap langkah, karena FREE bisa tertunda naik selama snapshot masih memegang blok:
   a. `docker buildx prune -f --max-used-space 3GB` dan `docker image prune -f --filter label=org.opencontainers.image.vendor=eventbemhim`. Pasang LABEL ini di semua Dockerfile.
   b. `go clean -cache`, hanya bila tidak ada go build/test yang sedang jalan.
   c. `npm cache clean --force`, sekitar 1,7 GB. Jangan pernah menghapus ~/.npm/_npx.
   d. `brew cleanup -s`, sekitar 1 GB. Opsional: `pnpm store prune`.
   e. `tmutil thinlocalsnapshots / <bytes> 4`, hanya bila sudah diizinkan di 2a.

5) Deny rule di .claude/settings.local.json, ditambah teks guardrail:
   - `docker volume prune`, `docker system prune`, `docker volume rm`, `docker image prune -a`.
   - `docker rm/stop/kill/compose` untuk proyek selain eventbemhim. Pengecualian: `docker compose -p eventbemhim(-test) down -v`.
   - `rm -rf ~/.npm/_npx`.
   - `tmutil deletelocalsnapshots/disable` dan perubahan daemon.json tanpa izin user.
   Angka 'reclaimable 12,13 GB' di `docker system df` adalah volume milik proyek lain.

6) Higiene:
   - Terminate testcontainers ikut menghapus volume.
   - Profil observability tetap off.
   - Jangan pull image Playwright; jalankan e2e dari host.

## DEVOPS-04 (devops-otonomi) [critical]

Batas concurrency min(16, CPU−2) berlaku PER WORKFLOW (skill workflow-authoring; https://code.claude.com/docs/en/workflows.md). Docs tidak menyebut batas gabungan antar-workflow. Jadi 4 workflow = 32 agen, dan saran plan menaikkan ke 16 berarti 64 agen.
Kondisi mesin: MacBookPro18,4, 10 CPU, 32 GB RAM. Docker Desktop dialokasikan 16 GiB + swap 4 GiB. Stack uji-zetset (8 kontainer; ClickHouse 2,66 GiB, ±0,5 core) sudah berjalan 7 jam (local-cmd: sysctl; settings-store.json; docker stats).
Masalah di satu working tree:
- Satu modul Go dipakai bersama core dan absensi, ditambah GOFLAGS global `-mod=mod` (local-cmd: go env). Akibatnya go build/test dari agen mana pun bisa menulis go.mod/go.sum bersamaan.
- `go test ./...` milik agen A rusak gara-gara kode setengah jadi agen B.
- Semua agen berbagi satu project compose dan port 3017.
- Agen yang stall diulang dari awal, tetapi perubahan file dari percobaan sebelumnya tetap tertinggal (workflows.md, When an agent stalls).
- Implementer subagent-driven-development melakukan commit sendiri.

**Perbaikan:** 1) Batasi total agen aktif di semua workflow maksimal 10, misalnya A=4, B=2, C=3, D=1.
- Pembatasannya dilakukan di dalam skrip dengan batching: item dipotong per N, lalu tiap potongan dijalankan dengan `await parallel(...)` secara berurutan. Ini perlu karena CLAUDE_CODE_WORKFLOW_MAX_CONCURRENT_AGENTS berlaku per run dan hanya dibaca saat start.
- Hapus nilai =16 di §11a dan hapus saran "16". Untuk sesi headless boleh diset 3.
- Tahap yang bersifat mekanis pakai effort:'low'.
- Sebelum meluncurkan run baru, cek `sysctl vm.swapusage`, `docker stats --no-stream`, dan `df -h`. Tunda peluncuran kalau swap host di atas 90%, memori VM Docker di atas 80%, atau disk bebas di bawah 8 GiB.

2) Kurangi ketergantungan antar-track di modul Go. Ada dua pilihan:
- Track B baru mulai setelah internal/platform dari M2 di-merge.
- Atau jadikan absensi modul Go sendiri (absensi/go.mod). Ini sekaligus memperkuat posisinya sebagai sistem mitra yang terpisah.

3) Isolasi per track.
- Setelah scaffold M0 di-commit, orkestrator menjalankan `git worktree add .claude/worktrees/<track> -b track/<track>` untuk track A, B, dan C.
- Tambahkan `.claude/worktrees/` ke .gitignore, `.claude/` ke .dockerignore root, dan kecualikan juga dari lint dan graphify.
- Di settings lokal set `"worktree":{"baseRef":"head"}`.
- Setiap agen track di-spawn dengan `isolation:'worktree'` supaya direktori kerjanya terkunci. Langkah pertama agen: `EnterWorktree({path:'<path absolut>/.claude/worktrees/<track>'})`, yang hanya memindahkan agen itu sendiri.
- Jangan menyuruh agen yang direktorinya tidak terkunci memanggil EnterWorktree lewat CLAUDE.md.
- Uji pola ini di M0 dengan workflow kecil berisi 2 agen. Pastikan direktori kerja sesi orkestrator tidak berubah dan main tetap bersih. Kalau uji ini gagal, ada dua cadangan: isolation:'worktree' murni per agen (orkestrator yang commit dan merge; pakai worktree.symlinkDirectories untuk web/node_modules), atau jalankan track secara berurutan.

4) File bersama hanya boleh diubah orkestrator: docker-compose*.yml, Makefile, ci.yml, openapi.yaml, go.mod/go.sum, .gitignore, dan .dockerignore.
- Di M0, isi go.mod dengan semua dependensi yang sudah dipin, lewat file ber-tag `//go:build tools` yang berisi blank import.
- Lalu set `"env":{"GOFLAGS":"-mod=readonly"}` di .claude/settings.local.json. Variabel lingkungan ini menimpa -mod=mod dari file go env. Jangan pakai `go env -w`, karena itu ikut mengubah proyek lain milik user.
- Kalau agen butuh dependensi baru, agen melapor dan orkestrator yang menambahkannya di sela run.

5) Agen hanya menguji paket miliknya sendiri, misalnya `go test ./internal/payment/...`.
- `go test ./...`, tes e2e, dan stack di :3017 hanya dijalankan orkestrator di checkout utama, setelah merge.
- Agen tidak menjalankan docker compose; tes integrasi pakai testcontainers dengan port acak.
- Kalau terpaksa memakai compose: set `COMPOSE_PROJECT_NAME=ebh-<track>` dan file override berisi `ports: !reset []`. Larang `down -v` pada project lain, dan jangan sentuh project uji-zetset.

6) Docker build dan suite integrasi dijalankan bergiliran dengan `lockf -k -t 1500 "$HOME/.eventbemhim/locks/docker.lock" <cmd>`.
- Path lock harus absolut dan sama untuk semua worktree.
- Nilai -t harus lebih kecil dari timeout perintah.
- Suite integrasi dijalankan dengan `go test -p 2 -tags integration`, satu Postgres/RabbitMQ per paket lewat TestMain.

7) Prompt setiap agen dimulai dengan `git status --short` di worktree-nya, untuk menangani file sisa dari percobaan yang stall. Orkestrator memeriksa diff sebelum merge.

8) Jangan pakai subagent-driven-development di dalam agen workflow. Kalau tetap dipakai, commit hanya boleh di branch track/*.
- Orkestrator yang me-merge ke main dengan identitas user, tanpa Co-Authored-By. Hanya main yang di-push.
- Perbarui §10, §11, §11a, §12, dan §15 sesuai poin-poin di atas.

## DEVOPS-05 (devops-otonomi) [high]

Harness menyuntikkan instruksi atribusi ke SETIAP agen. Buktinya, agen workflow ini sendiri menerima system-reminder 'End git commit messages with: Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>'. Instruksi user di CLAUDE.md/memory memang lebih diutamakan, tetapi agen workflow dan sesi headless tidak melihat percakapan.
Di ~/.claude/settings.json, `attribution` dan `includeCoAuthoredBy` bernilai null (local-cmd: jq).
Kunci `attribution.commit`/`attribution.pr` bisa dipakai untuk 'change or hide' trailer (https://code.claude.com/docs/en/settings-reference).
Subagen menerima CLAUDE.md yang sama (skill workflow-authoring).
Skill superpowers yang dipakai plan melakukan commit per task (implementer-prompt.md: 'Commit your work').

**Perbaikan:** Kerjakan di awal M0, sebelum commit pertama dan sebelum workflow pertama, selagi user masih ada.

1) Di .claude/settings.local.json (file yang sama dengan allow-rule M0, sudah gitignored) tambahkan `"attribution":{"commit":"","pr":"","sessionUrl":false}`. Gunakan bentuk objek, bukan `false`: menurut docs, versi di bawah 2.1.281 menolak nilai `false` lalu melewati seluruh file, termasuk allow-rule. Pastikan reminder pada giliran berikutnya berubah menjadi "From here on, do not add attribution lines…". Kalau belum berubah, jalankan `claude --continue` sebelum commit pertama.

2) Dead-man switch: `cd` ke folder proyek, lalu tambahkan `--settings '{"attribution":{"commit":"","pr":"","sessionUrl":false}}'` ke perintah `claude -p`.

3) Tulis aturan di CLAUDE.md proyek, atau di CLAUDE.local.md yang dimasukkan ke .gitignore bila artefak AI tidak ingin ikut ter-commit. Isinya:
- tanpa baris Co-Authored-By, Claude-Session, atau "Generated with Claude Code";
- agen workflow dilarang `git commit`, `git push`, dan `--no-verify`;
- SDD dan worktree dipakai tanpa langkah commit; agen cukup melaporkan path yang diubah ke orkestrator.
Sebutkan aturan "jangan commit" secara eksplisit di prompt setiap tahap implementasi.

4) Pasang `.git/hooks/commit-msg` yang MEMBUANG baris atribusi, bukan menolak commit: `grep -viE '^[[:space:]]*(co-authored-by|claude-session):|noreply@anthropic\.com|generated with \[?claude code'` ke file sementara, lalu `mv` kembali. Hook ini selalu exit 0, jadi agen tidak punya alasan memakai `--no-verify`. Opsional: `pre-commit` yang menolak bila `$EBH_ORCH_COMMIT` bukan 1, dan orkestrator commit dengan `EBH_ORCH_COMMIT=1 git commit -- <path track>`. Variabel lingkungan dipilih karena tidak punya jendela race seperti token file.

5) Jalankan gate sebelum SETIAP push lewat skrip orkestrator; pasang juga sebagai pre-push dan gabungkan dengan cek gitleaks di §11.
- Tentukan R: `origin/main..HEAD` bila `git rev-parse -q --verify origin/main` berhasil, selain itu `HEAD` (push pertama).
- Simpan output `git log` ke variabel dan hentikan gate bila git error. Jangan langsung di-pipe, karena kegagalan git akan terbaca sebagai "bersih".
- `git log $R --format='%an <%ae>%n%cn <%ce>' | sort -u` harus kosong atau tepat satu baris: nama user dengan email dari git config.
- Isi `git log $R --format=%B` tidak boleh cocok dengan pola di langkah 4. Jangan grep kata "claude" polos.
- Bila gate gagal, perbaiki commit yang belum dipush secara non-interaktif: `git commit --amend`, atau `git reset --soft origin/main` lalu commit ulang bila upstream sudah ada. Setelah itu jalankan gate lagi.

6) Identitas git lokal hanya pin opsional, karena identitas global sudah benar.

## DEVOPS-06 (devops-otonomi) [high]

Menulis .env sebagai langkah pertama sudah ada di plan. Celahnya:
(1) Agen workflow tidak melihat percakapan. Jadi .env harus ditulis INLINE oleh orkestrator di giliran pertama setelah approve, sebelum workflow apa pun.
(2) Output riset dan review yang sangat besar sedang masuk ke konteks orkestrator, sehingga kompaksi bisa terjadi bahkan sebelum approve.
(3) Tidak ada validasi selagi user masih bangun. Contoh: Tripay butuh channel sandbox yang diaktifkan user di dashboard (https://tripay.co.id/developer). Push lewat helper osxkeychain (local-cmd: git config --show-origin) bisa memunculkan dialog. Izin TCC Word dan Gatekeeper untuk alat baru hanya bisa dijawab manusia.
(4) Transkrip disimpan tanpa batas waktu (cleanupPeriodDays 36500; local-cmd: jq). Jadi `cat .env` oleh agen mana pun akan menyalin rahasia ke ~/.claude/projects.

**Perbaikan:** Tambah §10 "M0a Gerbang pra-tidur" (≤45 mnt). Dikerjakan INLINE oleh orkestrator tepat setelah plan disetujui, sebelum user mengetik /goal dan sebelum Workflow apa pun.

**(a) Kredensial**
- Tulis `.env` dan `~/.eventbemhim/env.backup` (chmod 600) dari chat.
- Kompaksi otomatis sudah terjadi, jadi jangan merekonstruksi nilai dari ringkasan atau transkrip. Jika ada yang ragu, atau uji live gagal karena auth, minta user menempel ulang sekarang.
- Jangan pernah memasukkan nilai rahasia ke teks task atau skrip Workflow.
- `scripts/env-check.sh` hanya mencetak nama kunci dan panjang nilainya.

**(b) Smoke test** (output disanitasi, jangan tampilkan nilai atau respons mentah)
1. **Tripay:** `GET https://tripay.co.id/api-sandbox/merchant/payment-channel` dengan header Bearer dari .env. Cetak status HTTP dan daftar `code` yang `active=true`.
   - Jika tidak ada yang aktif: user mengaktifkannya di dashboard.tripay.co.id > Simulator > Merchant > Channel Pembayaran, lalu ulangi.
   - Opsional: satu `transaction/create` sandbox (nominal ≥ Rp10.000) untuk memvalidasi merchant code dan private key lewat signature. Ini masih dalam izin guardrail §11.
2. **SMTP tanpa kirim email:** pakai Python stdlib `smtplib`, kredensial dibaca dari env (bukan argv).
   - Coba `SMTP_SSL(host,465)` lalu `login()` dan `quit()`.
   - Jika koneksi gagal, coba `SMTP(host,587)` lalu `starttls()`, `login()`, `quit()`.
   - Catat mode yang lolos di DECISIONS.md.
3. **GitHub:**
   - `gh auth status` (pastikan ada scope `repo`).
   - Buat repo privat `daaandiii/eventbemhim`.
   - Dengan persetujuan user, jalankan `gh auth setup-git` agar push HTTPS memakai token gh, bukan osxkeychain.
   - Push commit pertama atas nama user, tanpa Co-Authored-By.
4. **Docker:** `docker info` dan `docker compose version`.
5. **Word: ganti `get version`.**
   - Pakai perintah yang benar-benar mengirim Apple Event, misalnya `osascript -e 'tell application "Microsoft Word" to count documents'`.
   - Lebih baik lagi: konversi uji DOCX kecil ke PDF memakai skrip M10 di `~/Library/Containers/com.microsoft.Word/Data/Documents/`. Ini memicu sekaligus izin Automation, dialog akses file, dan dialog first-run.
   - Lakukan hal yang sama untuk PowerPoint bila dipakai.
   - Jalankan dari aplikasi terminal yang sama dengan sesi malam. Sesi headless launchd tidak boleh menjalankan langkah Office.
6. **Tools:**
   - `export HOMEBREW_NO_AUTO_UPDATE=1 HOMEBREW_NO_INSTALL_UPGRADE=1`
   - `brew install gitleaks`
   - `brew install --cask drawio`
   - `drawio --version`
   - `gitleaks version`
   - Jika LibreOffice akan jadi cadangan malam ini, pasang sekarang lalu jalankan `soffice --version`.

**(c) Tabel PASS/FAIL**
- Setiap FAIL diperbaiki sekarang, atau fallback-nya dicatat di DECISIONS.md. Contoh fallback: Tripay pakai fake server dan ditandai BLOCKED; push diganti commit lokal; Word diganti estimasi docx/layout atau LibreOffice.
- Setelah itu user mengetik /goal lalu tidur.
- Pindahkan "aktifkan channel sandbox Tripay" dari §14 ke gerbang ini.

**(d) Larangan mencetak .env**
- Buat CLAUDE.md proyek yang melarang `cat`/`echo`/mencetak isi .env. Satu-satunya jalur adalah env-check.sh.
- Tambahkan `permissions.deny` untuk `Read(./.env)` dan `Read(./.env.*)` di `.claude/settings.local.json` sebagai lapisan tambahan. Menurut docs, aturan Bash bukan batas keamanan, jadi instruksi CLAUDE.md tetap diperlukan.
- Rotasi kredensial di §14.4 tetap wajib, karena rahasia sudah tersimpan di transkrip dengan retensi 36500 hari.

## DEVOPS-07 (devops-otonomi) [high]

Sekarang sudah ±23.25 WIB (local-cmd: pmset -g assertions) dan riset/review belum selesai. Jendela kerja efektif sekitar 6–7 jam, dan masih terpotong jeda limit:
- Ultracode menghabiskan limit sesi dan mingguan lebih cepat.
- Run workflow hanya mau menunggu limit 2 kali, dan tidak menunggu limit mingguan yang reset lebih dari 24 jam lagi (https://code.claude.com/docs/en/workflows.md).
Script workflow tidak bisa membaca jam (Date.now/new Date melempar error; workflows.md), jadi timebox harus dipegang orkestrator.
Lingkup M0–M11 sangat besar, sementara plan hanya menyebut 'timebox per milestone' tanpa angka.

**Perbaikan:** Tambahkan §10a "Prioritas & gate waktu" ke plan, dan rujuk bagian ini dari §11 dan §15. docs/PROGRESS.md menjadi sumber jam.

1. Saat approve, minta dua keputusan dari user:
   (a) HARD_STOP H, yaitu jam bangun (default 07:00 WIB).
   (b) Izin menurunkan Google OIDC dan SMTP auto 465/587 ke SHOULD. Bila ditolak, versi happy-path keduanya tetap MUST.
   T0 adalah output `date` saat approve. Semua gate ditulis sebagai jam absolut. Gate tidak pernah digeser; yang dipotong selalu item dengan prioritas terendah. Bila H−T0 kurang dari 4,5 jam, beri tahu user saat approve dan tawarkan dua opsi: mundurkan H, atau buang semua SHOULD sejak awal.

2. Gate dihitung dari H, kecuali G1:
   - G1 = T0+0:40. M0 hijau: compose dengan 1 port, /api/healthz mengembalikan 200, lalu push.
   - G2 = H−2:30. Irisan vertikal hijau lewat API+CLI, urutannya:
     - daftar (dengan consent)
     - Tripay sandbox create
     - callback tripaysim (HMAC, replay 3× menghasilkan 1 efek)
     - outbox → RabbitMQ → tiket
     - pass di absensi → scan manual atau kamera → webhook HMAC → hadir
     - tutup event → sertifikat PDF → /verify
     Audit hash-chain dan ledger ikut tercatat.
   - G3 = H−1:30, FEATURE FREEZE. UI minimal untuk irisan, dikerjakan paralel sejak G1 terhadap OpenAPI yang dibekukan di M0:
     - peserta: daftar, bayar, tiket QR, sertifikat
     - panitia: view 360, audit, ledger, hitungan hadir live
     Ditambah tes inti (HMAC, idempotensi, IDOR, rantai hash) dan satu skrip e2e untuk irisan.
   - G4 = H−0:30. BAB 4–5, screenshot, dan slide dibuat dari kondisi nyata. PDF ≤20 halaman dan PPTX ≤15 slide terverifikasi.
   - G5 = H−0:10. M11-lite: clone bersih → compose up → e2e irisan, gitleaks, push, tag demo-ready, lalu MORNING_REPORT berisi daftar DEFERRED. Sesudah itu loop boleh lanjut ke SHOULD/COULD, dengan syarat main selalu bisa didemokan.

3. Track dokumen berjalan paralel sejak T0 dengan konkurensi kecil: BAB 1–3, diagram draw.io, kerangka slide, dan naskah demo. Semuanya bersumber dari plan, jadi tidak bergantung pada kode. Jangan ditumpuk setelah freeze.

4. Prioritas:
   - MUST: semua yang "Wajib" dari dosen dan alur otomatis di §1. Rinciannya: irisan G2, absensi sebagai sistem mitra terpisah, REST ber-auth (JWT + RBAC), queue, audit, ledger, view 360, consent dan halaman privasi dasar, compose 1 port, Tripay sandbox nyata, tes inti, laporan, slide, naskah demo.
   - SHOULD: Google OIDC dan SMTP auto (bila user setuju diturunkan), panel Integrasi/DLQ dengan requeue, Playwright e2e penuh, CI, rekaman video demo.
   - COULD: Lighthouse ≥95, profil observability, dark mode, PDP lanjutan (DSR, insiden, retensi), putaran kritik desain, menjalankan ulang ui-ux-pro-max (token sudah tersedia dari riset design-direction), dan skill §12 di luar yang esensial.

5. Penegakan gate. Script workflow tidak bisa membaca jam, jadi penegakan ada di orkestrator:
   (a) Orkestrator membuat CronCreate one-shot (recurring:false, menit tidak bulat) untuk setiap gate. Cron menyala saat REPL idle, termasuk ketika orkestrator menunggu workflow background. Saat cron menyala:
       - cek `date`
       - hentikan run yang lewat gate (TaskStop dengan ID run dari PROGRESS.md, atau stop di /workflows)
       - commit hanya bagian yang sudah hijau
       - tandai sisanya DEFERRED
       - luncurkan tahap MUST berikutnya
       Run yang dihentikan bisa di-relaunch nanti; agen yang sudah selesai diambil dari cache.
   (b) Setiap workflow dibatasi 45–60 menit. `deadline` dikirim lewat args hanya supaya agen bisa mengecek `date` lewat Bash dan berhenti dengan rapi.
   (c) Watchdog */20 di §11 ditambah pengecekan lewat-gate.

6. Kuota:
   - Sebelum G2, jangan luncurkan pekerjaan SHOULD/COULD, misalnya M1 design-system penuh dengan banyak skill, Lighthouse, atau observability. Semua agen dipakai untuk irisan MUST dan track dokumen.
   - Jeda karena limit tidak menggeser gate. Setelah limit reset, rencanakan ulang ke MUST yang tersisa.
   - Cek /usage sebelum tahap besar. Limit mingguan yang baru reset lebih dari 24 jam lagi membuat agen workflow gagal, dan sesi tidak menunggu sendiri.

7. Ganti "timebox per milestone" di §15 dengan rujukan ke §10a. Pecah DoD §13 menjadi dua: DoD-MUST (target G5) dan DoD-lanjutan (dikerjakan setelah G5).

File kritis:
- /Users/dandi/.claude/plans/pasted-content-id-7cce-kelompok-matkul-synthetic-turing.md (§10a baru, §11, §13, §15)
- /Users/dandi/dev/eventbemhim/docs/PROGRESS.md (tabel gate dan DEFERRED)
- /Users/dandi/dev/eventbemhim/docs/MORNING_REPORT.md

## DEVOPS-08 (devops-otonomi) [high]

(1) launchctl getenv PATH kosong, jadi job launchd memakai PATH minimal. Padahal claude ada di ~/.local/bin, docker di /usr/local/bin, git/go/node di /opt/homebrew/bin (local-cmd: which), sehingga skrip gagal diam-diam.
(2) Cek 'sesi hidup' lewat pgrep rawan salah. Ada banyak proses claude yang bukan sesi interaktif: `claude daemon run` (cwd proyek lain), bg-pty-host/bg-spare, --chrome-native-host, `claude attach` (local-cmd: ps).
(3) Di mode -p, agen workflow yang kena usage limit langsung gagal, tidak menunggu (workflows.md). Check-in /goal juga hanya terjadi di akhir giliran (goal.md).
(4) Pagi hari, `claude --continue` membuka percakapan terbaru di folder itu, yang bisa jadi transkrip headless (confidence medium).
(5) Ini loop agen bypass yang persisten di Mac pribadi yang juga menyimpan kunci SSH dan tunnel cloudflared (local-cmd: ls ~/.ssh ~/Library/LaunchAgents). Pola seperti ini diblokir classifier secara bawaan (permission-modes.md).
(6) Claude Code bisa auto-update di tengah malam; versi 2.1.291 dan 2.1.301 sama-sama terpasang.

**Perbaikan:** 1) Plist com.eventbemhim.resume:
- EnvironmentVariables PATH=/Users/dandi/.local/bin:/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin
- StandardOutPath/StandardErrorPath ke .agent/logs/launchd.log
- Skrip juga menjalankan `export PATH=…` dan memanggil `"$HOME/.local/bin/claude"` dengan path absolut.
- `DISABLE_AUTOUPDATER=1` khusus untuk proses headless (opsional).

2) Liveness tetap memakai pgrep + lsof seperti di plan, tetapi dipersempit:
- Kandidat diambil dengan `pgrep -x claude`, bukan `-f`.
- Syarat cwd == repo, dicek lewat `lsof -a -d cwd -p <pid>`.
- Buang proses yang args-nya cocok dengan `daemon|attach|bg-pty-host|bg-spare|--chrome-native-host`.
- Opsional: orkestrator menulis .agent/orchestrator.pid, lalu cek `kill -0` ditambah kecocokan cwd untuk mencegah PID dipakai ulang.

3) Lock dan waktu tunggu:
- File lock berisi PID. Kalau PID itu sudah mati, lock dianggap basi lalu dihapus.
- Ganti `CLAUDE_CODE_PRINT_BG_WAIT_CEILING_MS=0` dengan nilai terbatas, misalnya 3600000.

4) Batas keras:
- Env `DEADMAN_UNTIL` dalam epoch. Usulan default 2026-10-17 12:00 WIB, boleh diubah user.
- Counter `.agent/headless_runs` dengan maksimal 6 run.
- Kalau batas tercapai, atau ada docs/DONE atau docs/STOP, jalankan `launchctl bootout gui/$(id -u)/com.eventbemhim.resume; exit 0`.
- Tegaskan di §11 bahwa orkestrator/watchdog yang menulis docs/DONE saat DoD terpenuhi.

5) Run headless memakai `--settings .agent/headless-settings.json` berisi deny rules. Deny rules tetap berlaku di mode bypass. Yang perlu ditolak:
- Read/Edit pada ~/.ssh/**, ~/.cloudflared/**, ~/Library/LaunchAgents/**
- Bash: `launchctl bootstrap*`, `git push --force*`, `sudo*`, `rm -rf` di luar repo

6) Uji di konteks launchd sebelum tidur:
- Mode `DEADMAN_DRYRUN=1` menjalankan langkah 1 sampai 4, tetapi di langkah 4 hanya menjalankan `"$HOME/.local/bin/claude" --version && "$HOME/.local/bin/claude" auth status --text`. Ini membuktikan PATH dan akses Keychain berfungsi dari launchd.
- Picu dengan `launchctl kickstart -k gui/$(id -u)/com.eventbemhim.resume`.
- Uji kedua saat sesi interaktif hidup: skrip harus keluar di langkah 2.
- Periksa log dari kedua uji.

7) RESUME.md:
- Tetap memakai `claude --continue`, karena perintah ini melewati sesi `-p`.
- Tambahkan langkah pertama: bootout dead-man dan hentikan run headless yang masih berjalan (PID dari .agent/lock), supaya tidak ada dua orkestrator yang commit bersamaan.
- Hapus usulan `--resume <session-id>` dan klaim tentang versi 2.1.291.

## UX-01 (ux-produk-demo) [high]

Tiket terbit secara asinkron: callback → outbox → worker → ticket.issued → absensi pass.registered. Namun §7 hanya menyebut 'status bayar' dan 'QR besar'. Akibatnya:
- Belum ada keadaan 'pembayaran diterima, tiket sedang diterbitkan'.
- CTA di halaman event tidak mengikuti keadaan pengguna.
- Riset desain memicu animasi 'kartu tiket naik' saat PAID, padahal tiketnya belum ada.
- Saat worker mati atau antre (justru skenario kegagalan yang ingin didemokan), peserta melihat layar kosong atau QR rusak.
- Tidak ada halaman sukses yang mengingatkan peserta menyimpan tiket untuk berjaga-jaga bila sinyal di venue lemah.

**Perbaikan:** **P0 (M4/M6/M7)**

1. **Backend.** Buat fungsi murni `DeriveJourney(reg, payment, ticket, attendance, cert)` yang menghasilkan `journey_status`:
   - Status utama: menunggu_pembayaran → pembayaran_diterima → tiket_terbit → hadir → sertifikat_terbit.
   - Cabang: kedaluwarsa, gagal, dibatalkan, refund, perlu_tinjauan (PAID setelah EXPIRED lokal, atau kursi habis).
   - Flag `siap_dipindai` bernilai true bila `tickets.absensi_pass_id` sudah terisi.
   - Flag `tertunda` bernilai true bila status pembayaran_diterima sudah lebih dari 2 menit tanpa tiket, atau `ticket.requested` masuk DLQ.
   - Kirim lewat `GET /api/v1/me/registrations/{id}` dan daftar registrasi per event, bersama `next_action{kind,deadline_at}`.
   - Enum yang sama dipakai untuk funnel panel dan timeline 360.
   - Tambahkan tes tabel untuk semua kombinasi.

2. **Teks UI.** Format dua baris (judul + teks bantu), tanpa pemisah "·":
   - Menunggu pembayaran / Bayar sebelum 10.45 WIB
   - Pembayaran diterima / Tiket sedang diterbitkan. Halaman ini diperbarui otomatis, tiket juga dikirim ke email.
   - Bila tertunda: Penerbitan tiket tertunda / Pembayaran Anda aman dan tercatat. Panitia sudah diberi tahu.
   - Tiket terbit / Siap dipindai di gerbang (bila belum `siap_dipindai`: Sedang disiapkan untuk gerbang)
   - Hadir pukul 09.12 WIB
   - Sertifikat terbit

   QR hanya dirender bila tiket sudah ada. Jangan pernah merender QR dari nilai kosong.

3. **Animasi.** Kartu tiket dipicu oleh transisi ke tiket_terbit, bukan PAID. Bila reduced-motion aktif, ganti dengan crossfade. Perbarui MASTER.md di M1.

4. **Pembaruan status.** Polling menjadi jalur utama, SSE hanya mempercepat:
   - TanStack Query: `refetchInterval: q => ['menunggu_pembayaran','pembayaran_diterima'].includes(q.state.data?.journey_status) ? 4000 : false`
   - Tambahkan `staleTime: 0` dan `refetchOnWindowFocus: 'always'` untuk query ini.
   - Event SSE (`ticket.issued`, `pass.registered`, `attendance.recorded`, `certificate.issued`, dipetakan per user) cukup memanggil `invalidateQueries`.

5. **E2E.**
   - Skenario worker mati: `docker compose stop worker` → bayar via tripaysim → UI menampilkan "Pembayaran diterima…" → `docker compose start worker` → tiket muncul tanpa reload dalam 15 detik atau kurang.
   - Skenario DLQ: status menjadi "tertunda" → requeue dari panel → tiket muncul.

**P1: CTA halaman event dari `next_action`**
- Daftar sekarang (Rp25.000)
- Lanjutkan pembayaran (dengan tenggat)
- Lihat tiket
- Kuota penuh (tambahkan jam pelepasan kursi bila ada hold)
- Pendaftaran ditutup
- Unduh sertifikat

Tambahkan penjaga di backend: unique parsial (event_id, user_id) untuk registrasi aktif, dan POST registrasi yang idempoten (mengembalikan registrasi yang sudah ada) supaya peserta tidak membayar dua kali.

**P2: halaman sukses (opsional)**
- Kartu tiket dan kode pendek
- "Simpan gambar tiket" lewat `tickets/{id}/qr` (§6)
- File .ics
- Alamat email yang dimasking
- Catatan bahwa gambar tiket bisa ditunjukkan tanpa internet

**File kritis (akan dibuat):**
- /Users/dandi/dev/eventbemhim/backend/internal/registration/journey.go
- /Users/dandi/dev/eventbemhim/docs/api/openapi.yaml
- /Users/dandi/dev/eventbemhim/web/src/features/registration/useRegistrationStatus.ts
- /Users/dandi/dev/eventbemhim/web/e2e/bayar-ke-tiket.spec.ts
- /Users/dandi/dev/eventbemhim/docs/design/MASTER.md

## UX-02 (ux-produk-demo) [high]

Plan belum punya fitur ganti metode, bayar ulang setelah kedaluwarsa, maupun batal daftar. TTL penahanan kursi sebelum transaksi dibuat juga belum ada, dan return_url belum ditentukan.

Dokumentasi Tripay hanya memuat 7 endpoint (payment-channel, fee-calculator, create, detail, check-status, instruction, transactions) dan tidak ada endpoint pembatalan (https://tripay.co.id/developer). Artinya kode bayar lama tetap bisa dibayar sampai expired_time: QRIS paling lama 60 mnt, VA hingga 4.320 mnt (https://tripay.co.id/developer?tab=channels).

Akibatnya peserta yang salah memilih VA terkunci, kursinya tertahan, dan risiko bayar ganda tidak tertangani. Riset tripay juga menyarankan transisi status yang usang diabaikan; itu berbahaya untuk kasus ini karena uangnya sudah masuk.

**Perbaikan:** 1. Model data:
   - registrations.status (pending_payment|confirmed|expired|cancelled), ditambah hold_expires_at, cancelled_by, dan cancel_reason.
   - payments.attempt_no, expired_time, local_state (active|superseded), dan refund_state (none|needs_refund|refunded).
   - UNIQUE(tickets.registration_id).
   - Partial unique index: maksimal satu payment berstatus active per registrasi.

2. POST /registrations/{id}/payments:
   - Wajib Idempotency-Key. Maksimal 3 percobaan terbuka per registrasi.
   - merchant_ref = REG-<id>-<n>.
   - expired_time diisi eksplisit: 45 mnt untuk QRIS, QRIS_SHOPEEPAY, DANA, dan SHOPEEPAY; 120 mnt untuk channel lain.
   - Panggilan baru menandai payment lama sebagai superseded. Kode lama tetap bisa dibayar karena tidak ada API batal.
   - Bila create timeout, cek dulu GET merchant/transactions?merchant_ref= sebelum membuat ulang.
   - Bila create gagal, registrasi tetap ada dan UI menampilkan "Metode ini sedang tidak tersedia. Pilih metode lain."

3. Tahan kursi:
   - Sebelum ada transaksi: hold_expires_at = sekarang + 15 mnt.
   - Setelah ada transaksi: MAX(expired_time dari semua payment UNPAID, termasuk yang superseded) + 5 mnt.
   - Sweeper melepas registrasi tanpa payment setelah 15 mnt.
   - Sebelum menandai EXPIRED, sweeper merekonsiliasi lewat transaction/detail.

4. Callback PAID untuk payment mana pun:
   - Cek nominal per baris payment. Selalu balas {"success":true}.
   - Proses dalam satu transaksi database dengan SELECT registrasi FOR UPDATE.
   - Aturan per status registrasi:
     a. pending_payment: jadi confirmed (yang dibayar lebih dulu menang). Payment lain yang masih UNPAID menjadi superseded, dan UI menyembunyikan kodenya.
     b. Sudah confirmed oleh payment lain: needs_refund.
     c. cancelled: needs_refund. Jangan dihidupkan lagi.
     d. expired: ambil ulang kursi bila masih ada (dengan FOR UPDATE pada kapasitas), lalu jadi confirmed. Bila kursi sudah penuh: needs_refund.
   - Semua uang masuk dicatat di ledger:
     - Pembayaran yang menang: ticket_income + fee.
     - Pembayaran duplikat: catat penerimaan dan kewajiban refund. Saat refund manual selesai, catat entri refund/reversal.
     - Dengan begitu ledger cocok dengan settlement Tripay.
   - Tambah panel "Perlu refund manual" dan catat semuanya di audit.

5. Bayar ulang: tombol di halaman registrasi yang expired, tersedia selama kursi masih ada. Mengambil ulang hold tanpa mengisi data lagi.

6. POST /registrations/{id}/cancel:
   - Peserta boleh membatalkan saat pending_payment, atau untuk event gratis.
   - Panitia boleh membatalkan semua status dengan alasan wajib. Registrasi lunas yang dibatalkan panitia menjadi needs_refund.
   - Efek: registration.cancelled, ticket.revoked, lalu DELETE /absensi/api/v1/passes/{ticket_ref}, dan kursi dilepas.
   - UI memperingatkan agar kode bayar yang sudah terbit tidak dibayar.

7. return_url = PUBLIC_BASE_URL + /app/pendaftaran/{id}, dipakai untuk channel REDIRECT dan checkout_url. Halaman ini juga memuat tombol ganti metode, bayar ulang, dan batal, plus status via SSE.

8. Tes:
   - Ganti metode, lalu PAID untuk transaksi lama: 1 tiket dan 1 income.
   - Kedua transaksi PAID: 1 tiket, status needs_refund, ledger seimbang.
   - PAID setelah batal: needs_refund.
   - PAID setelah expired dengan kursi penuh: needs_refund.
   - POST payments ganda dengan Idempotency-Key yang sama: hanya 1 transaksi Tripay.

## UX-03 (ux-produk-demo) [high]

Sertifikat dibuat otomatis untuk semua peserta hadir, memakai data profil. Plan belum punya:
- field nama khusus sertifikat,
- penandatangan,
- format nomor,
- pratinjau,
- terbit ulang.

Nama dari akun Google sering berupa nama panggilan atau huruf kecil semua. Kesalahan itu akan tercetak massal dan langsung terkirim ke semua peserta saat event ditutup. Momen tutup event ini juga klimaks demo.

**Perbaikan:** **1) Data (migrations/core)**
- `registrations.certificate_name text NOT NULL`.
  - Diisi otomatis dari nama profil. Kalau klaim `name` Google kosong, field wajib diisi peserta.
  - Validasi di server: trim, rapatkan spasi, normalisasi NFC, panjang 3–80 karakter, huruf Latin (termasuk diakritik) plus spasi dan tanda . ' -. Tolak emoji dan angka.
  - Nama huruf kecil semua, kapital semua, atau hanya satu kata cukup memicu peringatan lunak. Jangan diubah otomatis.
- `events`: `cert_title` (default "Sertifikat Peserta"), `cert_org_code` (mis. BEM-UNIPI), `cert_signatories jsonb` berisi 1–2 item {nama, jabatan}, teks saja tanpa gambar tanda tangan.
- `certificates`: `registration_id` UNIQUE, `serial_no` UNIQUE, `verify_code` acak (tetap seperti plan), `recipient_name` (snapshot nama yang dicetak), `current_version`.
- `certificate_files(certificate_id, version, pdf bytea, sha256, reason_code, created_at)`. Hanya versi terbaru yang menyimpan bytea. Versi lama cukup menyimpan sha256, waktu, dan kode alasan (minimisasi data).
- `certificate_counters(org_code, year, last_seq)`.

**2) Nomor seri**
- Format tetap `{seq:03}/SERT/{ORG}/{bulan_romawi}/{tahun}`, bukan template bebas.
- `seq` dihitung per (org_code, tahun) lewat `UPDATE certificate_counters … RETURNING`, dalam transaksi yang sama dengan INSERT certificates.
- Bulan dan tahun diambil dari waktu terbit dalam zona Asia/Jakarta.
- Nomor hanya dialokasikan saat insert pertama, jadi retry certificate.requested dan terbit ulang tidak memakan nomor baru.
- /verify tetap memakai `verify_code` acak, bukan `serial_no`, karena nomor seri berurutan dan bisa ditebak.

**3) Peserta**
- Form daftar punya field "Nama lengkap untuk sertifikat" dengan pratinjau langsung baris nama memakai font sertifikat.
- Di /app nama bisa diubah sampai event berstatus closed lewat `PATCH /api/v1/me/registrations/{id}`. Setelah closed, endpoint ini mengembalikan 409.
- Setelah terkunci, tampil tombol "Ajukan perbaikan nama". Tombol ini membuat permohonan tercatat (pakai `dsr_requests` type=rectification bila modul UU PDP diadopsi) dengan tenggat 72 jam di panel, sesuai UU 27/2022 Pasal 30.
- Setelah attendance.recorded, kirim notifikasi in-app "Periksa nama di sertifikat".

**4) Panel, form event, blok "Sertifikat"**
- Isinya: judul, kode penyelenggara, maksimal 2 penandatangan.
- Tombol "Pratinjau PDF" memanggil `POST /api/v1/admin/events/{id}/certificates/preview`.
  - Render memakai nama contoh dan nama peserta terlebar menurut MeasureTextWidth.
  - Diberi watermark "PRATINJAU - TIDAK SAH", nomor placeholder, dan QR contoh.
  - Tidak membuat baris DB, tidak menaikkan counter, dan dikirim dengan `Cache-Control: no-store`.

**5) Tutup event**
- Tutup manual menampilkan AlertDialog, satu fakta per baris, tanpa pemisah "·":
  - "88 peserta hadir akan menerima sertifikat"
  - "12 tidak hadir"
  - "5 nama perlu dicek" (dari heuristik di poin 1, dengan tautan ke daftarnya)
  - "Lihat pratinjau"
- Dialog ini hanya informatif dan tidak memblokir.
- Tutup otomatis lewat ends_at+grace tetap menerbitkan sertifikat secara otomatis, karena dosen mensyaratkan "sertifikat otomatis".
- Nama terkunci begitu status menjadi closed.

**6) Terbit ulang**
- Tombol "Terbitkan ulang" ada di panel peserta/360.
- Panitia boleh mengoreksi `certificate_name`. `reason_code` wajib diisi (salah_nama, salah_data, atau lainnya), catatan opsional.
- Alurnya lewat worker: outbox `certificate.reissue_requested`, lalu consumer certificates merender versi n+1 dengan `serial_no` dan `verify_code` yang sama, lalu `certificate.reissued` memicu email dan notifikasi in-app ke peserta.
- Audit `certificate.reissued` mencatat aktor, certificate_id, versi, dan reason_code, tanpa nilai nama lama maupun baru.
- /verify menampilkan `recipient_name` versi terbaru plus keterangan "diterbitkan ulang {tanggal WIB}".

**7) UU PDP**
- `certificate_name`, `recipient_name`, dan riwayat versi ikut diekspor lewat `me/export` dan dianonimkan oleh `me/erase`.

**8) Tes**
- Nama 60 karakter dan nama dengan glyph terlebar muat dalam maksimal 2 baris dengan font tidak kurang dari ukuran minimum.
- PATCH setelah event closed mengembalikan 409.
- Terbit ulang: `serial_no` dan `verify_code` tetap, versi naik, audit tanpa PII, ada baris outbox untuk email.
- Replay certificate.requested tidak membuat nomor baru.
- Dua event dari penyelenggara yang sama di bulan yang sama mendapat nomor berbeda.
- Event yang ditutup 1 Nov pukul 00.30 WIB mendapat bulan XI.
- Pratinjau tidak menambah baris DB maupun counter.

## UX-04 (ux-produk-demo) [high]

Mitigasi di §15 dan langkah 6 di §4 mengandalkan 'input manual kode' bila kamera gagal atau izinnya ditolak. Padahal kode tiket 160-bit berarti 32 karakter base32 (atau 27 karakter base64url). Mengetik kode sepanjang itu di gerbang yang ramai praktis mustahil, jadi cadangan ini sebenarnya tidak berfungsi.

**Perbaikan:** - Core: tambah `tickets.short_code char(8) NOT NULL UNIQUE`. UNIQUE-nya global, bukan per event. Nilainya dibangkitkan dari 40 bit `crypto/rand` lalu di-encode Crockford base32 (0-9 dan A-Z tanpa I L O U, huruf besar), disimpan tanpa tanda hubung. Bila kena unique violation, bangkitkan ulang. QR tetap memuat kode penuh 160-bit sebagai jalur utama.
- Tampilan: tulis `K7Q2-9MXA` dengan font mono sekitar 20px di bawah QR di /app, di email tiket (versi HTML dan teks), dan di PDF tiket bila ada.
- Absensi: `POST /absensi/api/v1/passes` ikut mengirim short_code. Tambah `passes.short_code char(8) NOT NULL UNIQUE` (global), di samping event_id. Dengan begitu kode pendek dari event lain tetap menghasilkan "salah event", sesuai §4 langkah 6 dan DoD M5.
- `POST /absensi/api/v1/scans` menerima `code` dan `entry_method` ('kamera' atau 'manual'). Normalisasi Crockford dilakukan di klien dan di server: jadikan huruf besar, buang spasi dan strip, ubah O jadi 0 dan I/L jadi 1, tolak U dan karakter lain. Bila panjangnya 8, cari di short_code. Bila sepanjang kode penuh, cari di pass_code. Setelah itu jalur validasinya sama: valid, duplikat, salah event, atau kedaluwarsa.
- UI input: satu field dengan `autocapitalize="characters" autocomplete="off" autocorrect="off" spellcheck="false" enterkeyhint="go"`. Strip disisipkan otomatis setelah 4 karakter. Panjang 8 dan alfabet divalidasi sebelum dikirim. Opsional: check symbol mod 37 Crockford sebagai karakter ke-9 untuk menangkap salah ketik di klien.
- Rate limit hanya untuk percobaan manual yang GAGAL (hasil "tidak ditemukan"). Contohnya 10 kali per menit per device, lalu jeda 60 detik, dicatat sebagai event audit, dan muncul peringatan di panel. Input manual yang berhasil tidak dibatasi, karena saat kamera mati semua peserta masuk lewat jalur ini. Limit gateway untuk /absensi/ tetap berlaku.
- `scans.entry_method` ikut dikirim di payload webhook HMAC. Core menyimpannya di `attendances.entry_method` dan `audit_log.details`, dan view 360 menampilkan badge "manual".
- Ubah §15 menjadi "fallback: input manual kode pendek 8 karakter yang tercetak di bawah QR". Tambah ke DoD M5: input manual kode pendek menghasilkan valid/duplikat/salah-event dengan benar, ditambah uji normalisasi (huruf kecil, strip, O/0, I/L/1, tolak U, panjang salah), uji lockout, dan uji retry saat short_code bentrok.

## UX-05 (ux-produk-demo) [high]

Setiap scan butuh perjalanan HP → Cloudflare → nginx → gateway → absensi, tetapi timeout, retry, dan antreannya belum ditetapkan.

- Bila respons pertama hilang lalu petugas memindai ulang, tabel `scans(result, webhook_status)` yang tidak menyimpan ID scan dari klien akan menjawab 'SUDAH DIPAKAI' untuk peserta yang sah. Ini memicu sengketa di pintu.
- Layar HP petugas meredup atau terkunci di sela kedatangan peserta.
- iPhone tidak punya BarcodeDetector (https://caniuse.com/mdn-api_barcodedetector), jadi perlu decoder wasm sekitar 1 MB (https://github.com/Sec-ant/zxing-wasm). Bila baru diunduh di venue bersinyal lemah, pemindai belum siap saat dibutuhkan.

**Perbaikan:** P0 (wajib, M5):

- **Tabel `scans` di absensi.** Tambahkan kolom `device_id`, `client_scan_id uuid`, `scanned_at` (jam klien) dan `received_at`, plus constraint `UNIQUE(device_id, client_scan_id)`. Handler POST /scans berjalan dalam satu transaksi:
  - Jalankan `INSERT … ON CONFLICT (device_id, client_scan_id) DO NOTHING`. Kalau konflik, kembalikan hasil tersimpan apa adanya dengan `replayed:true`.
  - Kalau scan baru: kunci pass dengan `FOR UPDATE`, ambil keputusan, simpan scan, update pass, lalu isi webhook_outbox (webhook tetap async).
- **Pindai ulang di perangkat yang sama.** Kalau pass sudah used dan scan VALID-nya berasal dari device yang sama ≤30 dtk lalu, balas `ALREADY_RECORDED` dengan tampilan netral ("Sudah tercatat 8 dtk lalu di perangkat ini"), bukan sebagai galat. Kalau dari device lain atau di luar jendela 30 dtk: tampilkan "SUDAH DIPAKAI pukul 09.12 di {devices.label}" (kolom label ditambahkan ke `devices`).
- **Alur scanner di klien.** Gunakan state machine: scanning → submitting (deteksi DIJEDA) → hasil → scanning.
  - Kode yang sama terdeteksi lagi saat masih pending: jangan buat kiriman baru, cukup tampilkan status kiriman yang sudah ada.
  - Retry otomatis selalu memakai client_scan_id yang sama.
  - Deteksi baru setelah hasil tampil: buat ID baru, lalu server menjawab ALREADY_RECORDED atau DUPLIKAT.
- **Timeout dan antrean.**
  - fetch diberi timeout 5 dtk lewat AbortController.
  - Bisa diulang: timeout, galat jaringan, 5xx, 408, 429. Status 4xx lain bersifat final.
  - Saat gagal: tampilkan status kuning "Belum terkirim (sinyal lemah)" dan simpan `{client_scan_id, pass_code, scanned_at}` ke localStorage atau IndexedDB.
  - Kirim ulang berurutan dengan backoff plus jitter, juga saat event `online` muncul. Hormati header Retry-After.
  - Tampilkan lencana "N scan menunggu sinyal". Hapus entri setelah server mengonfirmasi.
- **Layar hasil.** VALID kembali ke kamera setelah ±1,5 dtk. Galat dan duplikat harus diketuk dulu. Pakai `role="alert"`.

P1:

- **Screen Wake Lock** aktif selama mode scan, terutama untuk iPhone (Chrome Android sudah menahan layar selama preview kamera terlihat).
  - Ambil ulang wake lock saat `visibilitychange`, lepaskan saat jeda.
  - Saat kembali ke tab, periksa track kamera dan panggil ulang getUserMedia kalau track sudah ended.
  - Di layar "Cek perangkat", minta petugas mengatur Auto-Lock iOS ke "Tidak Pernah" untuk iOS <16.4 atau web app Home Screen di iOS <18.4.
- **Aset pemindai** (ponyfill + zxing_reader.wasm 3.1.3):
  - Nama file berversi dengan `Cache-Control: public, max-age=31536000, immutable`.
  - Tambahkan `application/wasm` ke gzip_types gateway (1,09 MB menjadi ±457 KB).
  - Panggil prepareZXingModule di layar "Cek perangkat" sebelum gerbang dibuka (UX-12).
- **Izin kamera ditolak:** tampilkan instruksi cara mengaktifkannya, plus input kode pendek (UX-04).
- **Rate limit** POST /absensi/api/v1/scans dikunci per device key, bukan per IP. Tujuannya agar banyak HP di satu NAT tidak saling memicu 429.

Jika antrean offline diterapkan, poin berikut wajib ikut:

- Validasi kedaluwarsa memakai `scanned_at` yang dibatasi: tidak lebih dari 1 menit di masa depan dan tidak sebelum gerbang dibuka. Attendance di core mencatat waktu scan dan waktu terima.
- **Menutup event:** tampilkan peringatan kalau ada perangkat yang scan-nya belum tersinkron (absensi melaporkan last_sync per device). Attendance yang tiba setelah `event.closed` memicu penerbitan sertifikat per orang.
- Keputusan "boleh masuk lewat cek visual" dicatat sebagai `manual_override`. Duplikat yang baru ketahuan saat sinkron ditandai sebagai konflik di panel, bukan ditimpa diam-diam.
- Validasi offline dengan daftar hash pass tetap opsional.

Tes yang perlu ada:

- Kirim ulang dengan client_scan_id yang sama → hasil VALID asli dan hanya 1 attendance.
- Dua request identik bersamaan → hanya 1 efek.
- Pindai ulang di device yang sama ≤30 dtk → ALREADY_RECORDED.
- Scan dari device lain → DUPLIKAT beserta waktu dan nama gerbang.
- Antrean tersinkron setelah event ditutup → kehadiran tercatat dan sertifikat terbit.

## UX-07 (ux-produk-demo) [high]

Plan belum punya storyboard, spesifikasi seed, maupun akun demo.
- Seed bertanggal tetap akan basi: event yang sudah lewat membuat pendaftaran tertutup, sedangkan event mendatang membuat gate menolak scan.
- INSERT langsung ke DB merusak rantai hash audit dan membuat view 360 serta ledger kosong.
- Alur nyata (bayar → worker → email) tidak muat dalam 5 menit tanpa data latar.
- Bila usulan riset `TRIPAY_VERIFY_CALLBACK=true` diadopsi, callback dari tripaysim akan ditolak karena status di Tripay masih UNPAID.

**Perbaikan:** Tambahkan §10a "Paket demo" (dikerjakan M6–M10) beserta DoD-nya.

1. `cmd/seed --demo`
   - Dijalankan lewat `docker compose --profile tools run --rm seed`. Menolak jalan kecuali `DEMO_MODE=true`.
   - Memanggil service/domain layer, bukan SQL mentah, dengan port tersuntik:
     - `Clock` relatif terhadap now, zona Asia/Jakarta.
     - `PaymentGateway` palsu. Pembayaran ditandai `provider='seed'` dengan merchant_ref `SEED-…`, dan sweeper/rekonsiliasi tidak pernah memanggil Tripay untuk provider ini.
     - `Mailer` sink yang mencatat status `suppressed` di email_log.
   - Worker dibiarkan memproses outbox (tiket, sinkronisasi pass ke absensi). Seed baru selesai setelah `outbox_pending=0`.
   - Kehadiran Event A dicatat lewat API scan absensi memakai device hasil seed, supaya data dua sistem konsisten. Kehadiran dan sertifikat Event D (sudah lewat) dibuat lewat service core dengan Clock.
   - Seed dijalankan berurutan secara kronologis. Entri audit memakai `source_system='seed'`, actor `seed:demo`, dan `ts` jam nyata; waktu bisnis disimpan di kolom domain. Dengan begitu `admin/audit/verify` tetap valid dan asal data tercatat jujur.

2. Isi seed (sintetis, email `@peserta.test`, berlabel "Data contoh")
   - Event A: berbayar Rp25.000, sedang berlangsung (now−15 mnt sampai now+3 jam), pendaftaran dibuka sampai selesai, kapasitas 150.
     - Sekitar 120 registrasi: 95 PAID, 87 hadir, 10 UNPAID, 15 EXPIRED.
     - Ledger: pemasukan tiket, fee, 2 sponsor, 3 pengeluaran, 1 reversal.
   - Event B: gratis, minggu depan.
   - Event C: sisa ≤3 kursi.
   - Event D: selesai 14 hari lalu, ≤20 sertifikat sudah terbit.
   - 1 device gate untuk Event A.
   - 1 tiket Event A sengaja belum tersinkron. Pesan `ticket.issued`-nya diterbitkan ke DLX dengan routing key `absensi-sync`, sehingga requeue berhasil secara idempoten.
   - Akun:
     - Admin memakai akun ADMIN_EMAILS yang sudah ada; tidak ada admin sintetis.
     - 1 panitia demo, dibatasi ke Event A hanya bila keanggotaan per event (UX-15) diadopsi.
     - 1 peserta demo dengan `email_verified_at` terisi dan belum punya tiket Event A.
   - Sandi acak ≥20 karakter dan device key ditulis ke `docs/demo/akun-demo.local.md`. Tambahkan `*.local.md` ke `.gitignore` (L123) dan ke pemeriksaan gitleaks.

3. Pengaman runtime
   Mailer di worker men-sink penerima dengan `is_synthetic=true` atau ber-TLD `.test/.example/.invalid`. Tujuannya agar menutup Event A secara live tidak memicu email massal, bounce, maupun DLQ.

4. `make demo-reset`
   - Hanya jalan bila `DEMO_MODE=true`. Target ≤60 dtk, diukur di M10.
   - Langkah:
     - hentikan api/worker/absensi;
     - drop dan migrate DB `eventbem` serta `absensi`;
     - purge semua antrean `eventbem.*` (work, retry, DLQ, unroutable);
     - start ulang, lalu jalankan seed;
     - pastikan jumlah baris sesuai dan audit verify hijau.
   - Dijalankan sebelum merekam dan sebelum presentasi.

5. `docs/demo/STORYBOARD.md` dan naskah, alur inti ≤4:30 (cadangan waktu 30 dtk)
   - Masalah dan arsitektur, ≤25 dtk.
   - Peserta demo mendaftar Event A, memilih QRIS, banner sandbox terlihat.
   - Bayar: tripaysim saat lokal, simulator Tripay saat di domain publik.
   - Status berubah live, tiket terbit.
   - Scan VALID, lalu scan ulang muncul "Sudah dipakai", penghitung naik.
   - Panitia menutup event, sertifikat terbit, buka /verify.
   - View 360 dengan request_id.
   - Dana/sponsor beserta reversal.
   - Audit verify, lalu penutup.
   - Segmen ketahanan hanya cadangan: hentikan worker, bayar registrasi live kedua, outbox lag naik, hidupkan worker, lalu requeue DLQ.

6. Tripay
   Bila `TRIPAY_VERIFY_CALLBACK` diadopsi, nilainya false untuk rekaman lokal dan untuk DoD §13.3. Bila true, status transaksi harus diubah dulu ke PAID di simulator Tripay. Catat keputusan ini di DECISIONS.md.

7. Opsional: profil `demo-offline`
   Fake Tripay dari tes kontrak berjalan sebagai service terpisah dengan badge "Tripay tiruan". Biner api tetap tanpa endpoint simulasi, konsisten dengan §2.

8. DoD M10/§13
   - `make demo-reset`, lalu skrip demo Playwright (recordVideo) lulus 2 kali berturut-turut.
   - Durasi video ≤300 dtk, dicek dengan `ffprobe`.
   - Setelah demo: DLQ hanya berisi pesan yang disengaja, `email_log` tanpa kiriman ke penerima sintetis, audit verify valid.
   - Langkah manual §14: uji di 2 HP (Android + iPhone) dari tautan WhatsApp. Daftar dengan email dan sandi, atau pakai "Buka di Chrome/Safari", karena login Google bisa diblokir di in-app browser (https://developers.google.com/identity/protocols/oauth2/policies). Lalu bayar via simulator, scan dengan HP kedua, dan unduh sertifikat.

File kritis:
- /Users/dandi/dev/eventbemhim/backend/cmd/seed/main.go
- /Users/dandi/dev/eventbemhim/backend/internal/mailer/
- /Users/dandi/dev/eventbemhim/backend/internal/payment/
- /Users/dandi/dev/eventbemhim/Makefile
- /Users/dandi/dev/eventbemhim/docs/demo/STORYBOARD.md
- /Users/dandi/dev/eventbemhim/.gitignore

## UX-08 (ux-produk-demo) [high]

Menutup event seed akan memicu puluhan email sertifikat lewat SMTP asli mail.dandi.biz.id, misalnya 87 email untuk peserta hadir di seed usulan UX-07. Ditambah lagi email tiket saat seed dan e2e. Ini otomatis melanggar guardrail §11 yang membatasi 'maks 2 email uji'.

Alamat fiktif di domain sungguhan akan memicu bounce dan merusak reputasi domain. Domain dandi.biz.id memasang SPF -all, DKIM, dan DMARC p=quarantine (https://dns.google/resolve?name=dandi.biz.id&type=TXT, https://dns.google/resolve?name=_dmarc.dandi.biz.id&type=TXT).

**Perbaikan:** 1. **Mode pengiriman.** Tambahkan env `MAIL_MODE=log|sink|smtp` dengan default `log`, berlaku di kode, `.env.example`, dan `.env` selama loop semalaman. Mode `log` menyimpan pesan lengkap ke `email_log` (status `logged`) tanpa membuka koneksi SMTP.

2. **Hard cap.** Tambahkan `MAIL_SMTP_MAX_SENDS` (default 0). Batas ini dicek secara atomik (advisory lock atau baris counter) terhadap jumlah `email_log` dengan transport=smtp dan status=sent. Pengiriman yang melewati batas dicatat `suppressed` (reason=cap).

3. **Uji SMTP M11 dipisah dari e2e.** Jalankan perintah tersendiri, misalnya `cmd/mailtest --to <ADMIN_EMAILS[0]>`, dengan `MAIL_MODE=smtp` dan `MAIL_SMTP_MAX_SENDS=2`.
   - Kirim 1 email. Email ke-2 hanya dipakai bila 465 gagal, untuk menguji fallback ke 587.
   - Setelah itu kembalikan ke `log`.
   - e2e di M7, M8, dan M11 serta rekaman demo M10 tetap memakai `log` atau `sink`.
   - Ubah §13.3 dari 'email uji terkirim' menjadi 'email tercatat di email_log/sink'.

4. **Sink untuk e2e.** Pasang Mailpit (`axllent/mailpit:v1.31.6`, SMTP 1025, REST API 8025; https://github.com/axllent/mailpit) di `docker-compose.test.yml`.
   - API Mailpit hanya di-bind ke 127.0.0.1 pada override test, tidak ada di compose produksi.
   - Dengan begitu Playwright bisa membaca tautan verifikasi dan QR.
   - Alternatifnya, baca `email_log` lewat `docker compose exec postgres psql`.
   - Jangan membuat endpoint publik yang mengekspos token.

5. **Lapisan kedua saat mode `smtp`.**
   - Sebelum dial, supresi domain cadangan RFC 2606 (.test, .example, .invalid, .localhost, example.com/.net/.org).
   - Sediakan `MAIL_ALLOWLIST` opsional untuk produksi setelah demo.
   - Pesan yang terkena supresi, allowlist, atau cap dicatat `suppressed` lalu di-Ack sebagai sukses (bukan error), supaya tidak masuk retry atau DLQ.

6. **Seed.**
   - Pakai alamat `@peserta.test` atau `@example.com`.
   - Data historis (kehadiran dan sertifikat event lampau) di-insert langsung, dengan event yang sudah berstatus `closed`, supaya auto-close `ends_at + grace` tidak memancarkan `event.closed`.

7. **Tes.**
   - Seed, lalu tutup event, lalu jalankan e2e terhadap listener fake SMTP: harus 0 koneksi.
   - Mode `smtp` dengan cap 2: email ke-3 harus berstatus `suppressed`.
   - Alamat .test: harus `suppressed` tanpa dial.
   - Opsional: panel Integrasi menampilkan jumlah sent, logged, suppressed, dan failed.

## AKD-01 (dokumen-akademik) [high]

Ketentuan resmi dosen hanya ada di dua tempat: PDF tugas (8 hlm, author Nana Supiana, dibuat 12-10-2026) dan slide Pertemuan 1–5. Keduanya berada di folder sementara WhatsApp: /Users/dandi/Library/Containers/net.whatsapp.WhatsApp/Data/tmp/documents/C8259EEB-8E05-4E12-A53F-2C2506F9B873/Tugas_Kelompok_Arsitektur_Integrasi_Sistem_v2.pdf. Banyak subfolder lain di direktori itu sudah kosong (dicek dengan ls), tanda WhatsApp rutin membersihkan tmp, jadi file bisa hilang di tengah loop.

Plan juga tidak menyalin isi yang menentukan nilai:
- daftar subbab wajib (plan hanya menyebut “Bab 3.5 & 3.6”);
- isi cover (nama kelompok, anggota + NIM, studi kasus, tanggal);
- urutan margin (kiri 4, kanan 3, atas 3, bawah 3);
- aturan presentasi (15 menit + 5 menit tanya jawab; demo ≤5 menit TERMASUK dalam 15 menit; setiap anggota tampil merata);
- jadwal (pengumpulan via email minggu ke-9; presentasi Kel. 3 minggu ke-11–12);
- “Pola Integrasi Kunci” Kel. 3.

**Perbaikan:** M0 langkah 0 (dikerjakan paling awal, di sesi interaktif, sebelum .env):

1. Buat ~/.eventbemhim/dosen dengan chmod 700. Salin file berikut lalu verifikasi md5-nya. Sumber utama: M=~/Library/Group Containers/group.net.whatsapp.WhatsApp.shared/Message/Media/[grup-whatsapp]. Sumber cadangan: ~/Library/Containers/net.whatsapp.WhatsApp/Data/tmp/documents/*/<nama asli>.
   - Tugas_Kelompok_Arsitektur_Integrasi_Sistem_v2.pdf ← M/f/0/f05b5341-6cb9-408b-875c-c441e62dc38a.pdf (a431636a757cd71f5eed56fdba0360db)
   - Pertemuan 1 ← M/e/6/e6307d1a-e02f-4d10-82d1-b25384cba5cb.pdf (0a360d6046e5675c924f9e5c8dbb50d8)
   - P2 ← M/2/1/21680b82-16cb-4251-91f5-deb1c9655fd1.pdf (9ec71216d82d527f78016f8e6745184c)
   - P3 ← M/1/e/1ee93ee5-bccd-4e04-b217-026aacf256f6.pdf (dc701358df1703dad75da856444a9b28)
   - P4 ← M/a/d/ad9d748f-7ede-48ea-b9d3-13112fa9d922.pdf (5901e0116f720dd366a3ee2067e99431)
   - P5 ← M/3/2/32f2e9ae-5e79-4ebb-adf0-0f92c10529d6.pdf (c38de910338d07ced0046142ba055b7b)
   Jalankan `pdftotext -layout` atas PDF tugas ke tugas.txt, lalu buat MANIFEST.md5. Folder ini tidak di-commit. Catat semua path di docs/PROGRESS.md bagian "Sumber dosen".

2. Buat docs/KETENTUAN_DOSEN.md (di-commit; hanya teks ketentuan, tanpa slide). Kutip apa adanya dari tugas.txt bagian berikut: Panduan Umum, OUTPUT TUGAS (Wajib 1–3 + Teknologi), FORMAT LAPORAN, KRITERIA PENILAIAN beserta kolom deskripsinya, JADWAL, Ketentuan Presentasi, CATATAN PENTING, serta baris tabel dan bagian KELOMPOK 3. Transkrip di temuan sudah akurat dan boleh dipakai sebagai ringkasan. Tambahkan blok "Keputusan user yang mengalahkan teks dosen":
   - cover memakai NPM (di PDF tertulis NIM);
   - payment memakai Tripay (PDF menyebut Midtrans/Xendit untuk Kel. 1 & 3); justifikasinya wajib ditulis di DECISIONS.md dan Bab 3.3.
   Plan §1 dan §11a harus merujuk file ini sebagai bacaan wajib setiap kali sesi bangun dan bagi semua agen dokumen.

3. Perbaiki teks plan:
   - §13.6 menjadi "margin kiri 4, kanan 3, atas 3, bawah 3 cm";
   - §14.4: ganti NIM menjadi NPM;
   - M10 merujuk ke daftar subbab lengkap.

4. Jadikan M10 bisa diuji. Build gagal bila DOCX tidak memuat persis:
   - heading Bab 1–5, subbab 3.1–3.6 dan 4.1–4.3;
   - Daftar Isi, Daftar Pustaka (satu gaya: IEEE), dan Lampiran (link repo + diagram detail);
   - isian cover: nama kelompok, anggota + NPM, studi kasus, tanggal.
   Isi wajib per bab:
   - 4.2 berisi screenshot demo (Playwright), cuplikan openapi.yaml, dan ringkasan hasil `make test`;
   - 3.4 memuat tabel yang memetakan Pola Integrasi Kunci Kel. 3 ke komponen: event/webhook chain → outbox + RabbitMQ + webhook HMAC; 360-degree view → proyeksi participants/{id}/360; otomatisasi sertifikat → event.closed → consumer certificates.
   Naskah slide: paling banyak 15 slide, 7 pembicara dengan topik merata, tabel waktu total ≤15 menit termasuk demo ≤5 menit, ditambah 5 menit tanya jawab.

5. Catat di MORNING_REPORT dan manual-steps sebagai keputusan user, jangan diubah otomatis:
   - repo privat, padahal laporan wajib memuat link repositori (undang dosen sebagai collaborator atau publikasikan saat pengumpulan);
   - 7 anggota, padahal ketentuannya "4-5 orang per kelompok";
   - konfirmasi pemakaian Tripay ke dosen bila perlu.

## AKD-02 (dokumen-akademik) [high]

Plan tidak punya anggaran halaman per bab dan tidak mengunci struktur.

Batas 20 halaman harus dihitung atas seluruh PDF. Alasannya: dosen menaruh Cover, Daftar Isi, Bab 1–5, Daftar Pustaka, dan Lampiran di bawah satu judul “FORMAT LAPORAN” dengan batas “maksimal 20 halaman”.

Generator AI cenderung menambah bagian yang tidak diminta (Kata Pengantar, Abstrak, Daftar Gambar/Tabel/Singkatan) dan heading level-3 di daftar isi. Semua itu memakan 2–4 halaman.

Kapasitas (estimasi, dikalibrasi lewat gerbang halaman): margin 4/3/3/3 pada A4 menyisakan bidang teks 14 × 23,7 cm. Dengan TNR 12 spasi 1,5, satu halaman muat ±32 baris atau ±300–330 kata teks penuh.

**Perbaikan:** Tambahkan §10a 'Struktur & anggaran laporan' ke plan (ikut tersalin ke docs/PLAN.md). Salin teks FORMAT LAPORAN dosen ke bagian itu beserta path sumbernya, supaya tidak bergantung pada folder tmp WhatsApp.

A. Aturan hitung
- 20 halaman = seluruh halaman PDF yang dikumpulkan, dari Cover sampai Lampiran.
- Target ≤19 halaman pada render final.
- Sisakan 1 halaman cadangan untuk selisih antar-renderer (Word vs LibreOffice/estimasi) dan untuk suntingan user (NPM, nama kelompok).

B. Kunci struktur, persis sesuai dosen
- Cover: judul 'Event BEM/HIM - Pendaftaran, Tiket, dan Absensi QR', nama kelompok, 7 anggota + NPM, MK, dosen, Prodi TI/FIK/UNIPI, logo, tanggal.
- Daftar Isi: field TOC \o "1-2".
- BAB I: 1.1 Latar Belakang, 1.2 Tujuan.
- BAB II: 2.1 Current State, 2.2 Pain Points dan Kebutuhan.
- BAB III: 3.1–3.6 dengan judul persis dari dosen.
- BAB IV Implementasi dan Migrasi: 4.1 Roadmap, 4.2 Bukti Implementasi, 4.3 Risk Assessment.
- BAB V Kesimpulan dan Rekomendasi: 5.1, 5.2.
- Daftar Pustaka: format IEEE.
- Lampiran: URL repo + QR, tabel tautan .drawio, diagram detail.
- Dilarang: Kata Pengantar, Abstrak, Daftar Gambar, Daftar Tabel, Daftar Singkatan.
- Heading 3 boleh dipakai di isi, tetapi tidak masuk TOC.
- Setiap Heading 1 (BAB, DAFTAR PUSTAKA, LAMPIRAN) memakai pageBreakBefore.

C. Anggaran halaman (dihitung dalam halaman utuh; target jumlah kata menjadi batas tulis Track D)
- Cover = 1, Daftar Isi = 1.
- Bab 1 = 1 (±260 kata).
- Bab 2 = 2 (±400 kata + 1 gambar + 1 tabel).
- Bab 3 = 6 (±1.100–1.200 kata + 3 gambar + 3 tabel).
- Bab 4 = 5, total ±600 kata: 4.1 ±1 halaman; 4.2 ±3 halaman (4 screenshot, skema API, hasil uji); 4.3 ±1 halaman.
- Bab 5 = 1 (±250 kata).
- Daftar Pustaka = 1, maksimal 12 entri IEEE. Jika butuh 13–16 entri, Daftar Pustaka = 2 halaman dengan memakai cadangan, tetapi hanya jika render final tetap ≤20 halaman dan gerbang lain lolos.
- Lampiran = 1.
- Total 19 halaman + 1 cadangan.

D. Skrip check-report (mis. docs/tools/check-report.mjs)
Jalankan di setiap build draf dengan estimator yang tersedia (docx/layout atau LibreOffice). Wajib juga dijalankan pada PDF final yang dikumpulkan; utamakan render Word dan catat renderer yang dipakai.
1. Gagal keras bila `pdfinfo X.pdf` menunjukkan Pages >20.
2. Deteksi awal bagian:
   - Ekstrak teks per halaman dengan `pdftotext -layout -f N -l N X.pdf -`, atau sekali jalan lalu pisahkan di \f.
   - Abaikan baris kosong dan baris yang hanya berisi nomor halaman (^[0-9ivxlc]+$).
   - Ambil baris pertama tiap halaman. Lewati halaman 1 dan halaman yang baris pertamanya 'DAFTAR ISI'.
   - Sebuah halaman adalah awal bagian bila baris pertamanya cocok dengan ^BAB (I|II|III|IV|V)(\s|$), ^DAFTAR PUSTAKA$, atau ^LAMPIRAN$.
   - Jumlah halaman per bagian = halaman awal bagian berikutnya − halaman awal bagian ini.
3. Gagal keras bila salah satu syarat ini tidak terpenuhi:
   - Urutan BAB I sampai BAB V, lalu DAFTAR PUSTAKA, lalu LAMPIRAN, masing-masing muncul tepat sekali sebagai baris pertama halaman.
   - Semua subbab wajib ada di luar halaman TOC: ^3\.[1-6]\s, ^4\.[1-3]\s, serta 1.1–1.2, 2.1–2.2, 5.1–5.2.
   - Tidak ada judul KATA PENGANTAR, ABSTRAK, ABSTRACT, DAFTAR GAMBAR, DAFTAR TABEL, atau DAFTAR SINGKATAN.
   - Halaman 1 memuat judul studi kasus, nama kelompok, 7 nama anggota, dan tanggal.
   - Lampiran memuat URL repo.
4. Peringatan saja, tidak menggagalkan build: selisih halaman per bab terhadap anggaran. Halaman boleh digeser ±1 antarbab selama total tetap ≤19 dan tidak ada subbab wajib yang dibuang.
5. Tulis tabel hasil (bagian | anggaran | aktual | status) ke PROGRESS.md dan MORNING_REPORT.md. Tambahkan `make report-check` di manual-steps.md agar user bisa mengecek ulang setelah mengisi NPM dan nama kelompok.

E. Perbarui plan
- DoD 6 menjadi: 'PDF final lolos check-report (total ≤20 seluruh halaman, struktur persis format dosen, tanpa bagian terlarang)'.
- Mitigasi §15 menjadi: 'anggaran per bab + kunci struktur + check-report di setiap build dan pada PDF final'.

## AKD-03 (dokumen-akademik) [high]

Ada lima masalah pada pipeline laporan:

1. Cadangan “cetak PDF via Chrome headless” bukan cadangan. Chrome/Playwright `page.pdf()` hanya mencetak halaman HTML dengan CSS print dan tidak bisa membaca DOCX (https://github.com/microsoft/playwright/blob/v1.64.1/docs/src/api/class-page.md).
2. Langkah “Verify the output” di skill docx memanggil scripts/office/soffice.py (LibreOffice), padahal `command -v soffice` kosong di mesin ini.
3. Renderer yang tersedia adalah Word 16.114. Kamus AppleScript-nya (/Applications/Microsoft Word.app/Contents/Resources/Word.sdef) memuat `compute statistics` dengan parameter statistic (hasil integer, baris 2103), `save as … file format` (baris 3017), `update` / `update field` / `update page numbers` (baris 3211–3221), dan `display alerts` (baris 3460), serta enumerator `format PDF`, `statistic pages`, dan `alerts none`. Kendalanya, otomasi pertama memicu prompt izin Automation (TCC) macOS, dan Word yang ber-sandbox memunculkan dialog “Grant File Access” untuk path di luar container (https://github.com/kklimuk/docx-cli/blob/main/src/core/render/engines/word-mac.ts). Dalam loop tanpa manusia, kedua dialog itu menggantung run.
4. docx-js 9.11.0 secara default membuat Heading1/2 biru 2E74B5 dengan ukuran 16/13 pt (https://raw.githubusercontent.com/dolanmiu/docx/9.11.0/src/file/styles/factory.ts). Tanpa override, ini melanggar ketentuan TNR 12.
5. §14.4 menyuruh user mengisi NIM dan nama kelompok langsung di dokumen. Cara ini merusak verifikasi format dan penamaan file.

**Perbaikan:** 1) Revisi teks plan.
- §11 "Alat yang belum ada": hapus "cetak PDF via Chrome headless". Ganti dengan urutan renderer:
  (a) Word 16.114 via osascript sebagai render final, hanya di sesi interaktif yang sudah lolos preflight;
  (b) estimasi docx/layout sebagai gerbang cepat di setiap build;
  (c) LibreOffice cask (±1,1 GB; disk 12 GiB per 2026-10-17) hanya bila preflight Word gagal.
- Tambahkan catatan: PDF yang dikonversi LibreOffice dari DOCX docx-js tidak punya nomor halaman TOC kecuali pageNumbers diisi.
- Larangan: otomasi Word/PowerPoint tidak boleh dijalankan dari sesi headless launchd (claude -p), karena atribusi TCC-nya berbeda. Di sesi itu cukup hasilkan DOCX + estimasi, lalu tandai "render Word final" sebagai langkah pagi di MORNING_REPORT.

2) Preflight segera setelah plan disetujui, sebelum user tidur (≤5 menit). Satu pesan ke user: "klik OK pada prompt izin dalam 2 menit". Langkahnya:
- `brew install --cask drawio`, lalu `drawio --version` dan ekspor 1 diagram uji (untuk menangkap kemungkinan dialog Gatekeeper).
- `osascript -e 'tell application "Microsoft Word" to get version'` dan perintah yang sama untuk PowerPoint, guna memicu prompt Automation untuk terminal yang menjalankan Claude Code.
- Buat folder ~/Library/Containers/com.microsoft.Word/Data/Documents/ebh/. Konversi uji satu DOCX kecil ke PDF, cek dengan pdfinfo. Lakukan juga uji ekspor PPTX ke PDF.
- Catat hasilnya di DECISIONS.md: lulus/gagal, versi, status lisensi.
- Bila gagal: pakai LibreOffice atau estimasi, lalu masukkan render Word ke daftar langkah pagi.

3) Generator docs/tools/build-laporan.mjs (`npm i -E docx@9.11.0`):
- Halaman 11906×16838 twip. Margin kiri 2268, kanan/atas/bawah 1701.
- styles.default.document: run {font:'Times New Roman', size:24}; paragraph {spacing:{line:360, lineRule:'auto', before:0, after:0}}.
- Override eksplisit styles.default.heading1..heading3: font TNR, color '000000', bold, keepNext, keepLines.
- Heading1: rata tengah, pageBreakBefore, satu baris "BAB I PENDAHULUAN".
- Ukuran heading: default 12 pt (pembacaan ketat "TNR 12"). Judul bab 14 pt hanya bila diputuskan dan dicatat di DECISIONS.md, dan check-format disesuaikan.
- Nomor bab, subbab, dan caption ditulis literal.
- Caption gambar di bawah gambar; caption tabel di atas tabel.
- Badan teks justify, inden baris pertama 1,25 cm.
- Isi tabel spasi 1,0 (dicatat di DECISIONS.md).
- Bullet memakai font TNR. Tanpa teks monospace.
- TOC: pageNumbers: estimatePageNumbersWith({guess:true}), tanpa features.updateFields.
- Gerbang build: layoutDocument(doc).pages.length ≤ 19.

4) Render final dengan word2pdf.applescript, dipanggil lewat Node execFile dengan timeout 180000 ms (perintah timeout/gtimeout tidak ada). Urutannya:
- set display alerts to alerts none (hanya bila Word belum berjalan);
- open dari folder staging di container;
- update field untuk semua field; update dan update page numbers untuk TOC;
- compute statistics d statistic statistic pages;
- save;
- save as d file name … file format format PDF;
- close d saving no;
- salin hasil keluar dari container.

5) DoD dokumen (§13 butir 6 dan M10):
- pdfinfo: Pages ≤ 20, dan baris Page size berlabel "(A4)" (jangan cocokkan angka persis).
- pdffonts: semua font berkeluarga TimesNewRoman*; tidak ada Symbol, Courier, atau Calibri.
- check-format.mjs pada DOCX final: pgSz, pgMar, rFonts TNR, serta sz=24 dan line=360 untuk paragraf body. Heading, tabel, dan caption punya aturan sendiri.
- pdftotext pada halaman Daftar Isi: setiap entri berakhir dengan angka.
- pdftoppm -r 60, lalu periksa visual: heading yatim, heading tidak hitam, gambar terpotong, halaman kosong.

6) Identitas: buat docs/laporan/identitas.json, prefill dari §2 plan: UNIPI, Fakultas Ilmu Komputer, Prodi Teknologi Informasi, kelas TI5, MK Arsitektur dan Integrasi Sistem, dosen, 7 nama + NPM (yang belum diketahui berisi [NPM]), nama kelompok, tanggal.
- `make laporan slides` merender ulang dan menamai file Tugas_Kelompok3_<NamaKelompokTanpaSpasi>.pdf/.pptx.
- §14 butir 4 diganti menjadi: "isi identitas.json lalu jalankan make laporan slides; jangan edit DOCX/PDF manual". Istilah NIM diganti NPM.

File kritis:
- /Users/dandi/.claude/plans/pasted-content-id-7cce-kelompok-matkul-synthetic-turing.md (§11, §13.6, §14.4, §15)
- docs/tools/build-laporan.mjs
- docs/tools/word2pdf.applescript
- docs/tools/check-format.mjs
- docs/laporan/identitas.json
- Makefile

## AKD-04 (dokumen-akademik) [high]

Plan hanya menulis “slide ≤15 (7 pembicara)”. Aturan dosen lebih ketat: “15 menit presentasi + 5 menit tanya jawab; demo live atau video maksimal 5 menit termasuk dalam durasi”, ditambah “setiap anggota presentasi dengan pembagian topik merata”. Artinya 7 orang berbagi ±10 menit untuk slide.

Belum ada struktur slide, pembagian pembicara, anggaran waktu, maupun aturan font.

Dua risiko teknis:
- pptxgenjs tidak bisa menanam font. Jika deck memakai font UI dari design direction (Bricolage/Atkinson) lalu dibuka di laptop kampus, font diganti dan tata letak rusak.
- Slide tersembunyi atau backup tetap terhitung sebagai slide di file.

**Perbaikan:** Yang diubah adalah plan (nanti disalin ke docs/PLAN.md di M0), bukan file baru.

1. Di §1, kutip kata per kata "Ketentuan Presentasi" dari PDF tugas:
   - "15 menit presentasi + 5 menit tanya jawab; demo live atau video maksimal 5 menit termasuk dalam durasi"
   - "Setiap anggota presentasi dengan pembagian topik merata"
   - "Slide maksimal 15"
   Lalu ganti "demo ≤5 menit" menjadi "demo ≤5 menit, termasuk dalam 15 menit presentasi".

2. Tambahkan §10a "Slide & Presentasi" yang dirujuk dari M10 dan DoD 6. Isinya tabel 15 slide usulan AKD-04 (13:50 ditambah cadangan 1:10 = 15:00; demo video ≤4:00 dipandu Tomi), dengan penyesuaian berikut:
   - Slide 12: "hasil uji dari metrics.json (AKD-06). Jika AKD-06 tidak diterima, pakai ringkasan output `make test`/e2e yang benar-benar dijalankan."
   - Slide 15: URL/QR repo hanya ditampilkan bila repo bisa diakses dosen (repo publik atau dosen diundang, lihat AKD-09).
   - Pembagian pembicara berstatus default. Tambahkan ke §14: "konfirmasi pembagian pembicara dengan kelompok, lalu gladi dengan stopwatch".
   - Opsional: narasi demo dibagi ke masing-masing pemilik topik supaya porsi bicara lebih merata.

3. Aturan build-slides.mjs (pptxgenjs 4.0.1):
   - Rasio 16:9.
   - Font hanya Calibri/Arial, karena pptxgenjs tidak bisa menanam font (versi 4.0.1 tidak menulis `embeddedFontLst`, dan PR #1302 belum di-merge). Token warna boleh diambil dari MASTER.md, font tidak.
   - Aksen #0A6370.
   - Maksimal sekitar 30 kata per slide.
   - Gambar draw.io sama dengan yang dipakai di laporan.
   - `addNotes` berisi nama pembicara dan naskah maksimal 2 kata × durasi slot dalam detik. Ini asumsi laju bicara ±120 kata/menit dan dikalibrasi saat gladi.
   - Dilarang memakai `slide.hidden` atau slide cadangan. Materi cadangan untuk tanya jawab ditaruh di dokumen terpisah (AKD-18).

4. DoD 6 untuk slide:
   - (a) `unzip -l deck.pptx | grep -c 'ppt/slides/slide[0-9]*.xml'` ≤15.
   - (b) `unzip -p deck.pptx 'ppt/slides/slide*.xml' | grep -c 'show="0"'` = 0. Ini mendeteksi slide tersembunyi secara langsung, tanpa bergantung pada kecocokan jumlah halaman PDF.
   - (c) Total waktu di docs/slides/timing.md ≤15:00, dan durasi video menurut `ffprobe` ≤240 detik.
   - (d) Ekspor PDF lewat PowerPoint AppleScript (`save as PDF`, PowerPoint.sdef baris 2805), lalu jumlah Pages dari `pdfinfo` harus sama dengan jumlah slide, lalu QA visual dengan `pdftoppm`.
   Jika otomasi PowerPoint terhalang izin TCC atau timeout saat berjalan tanpa pengawasan, (a) sampai (c) tetap menjadi gerbang wajib, sedangkan (d) dicatat sebagai pengecekan manual di MORNING_REPORT dan tidak membuat milestone berstatus BLOCKED.

## AKD-06 (dokumen-akademik) [high]

Subbab 4.2 wajib berisi “screenshot demo, skema API, hasil uji”, dan bonus +3 menuntut “bukti kode teruji”. Plan belum menentukan dari mana bukti dan angka diambil.

Tanpa aturan, agen penulis cenderung menulis angka yang tidak pernah diukur: cakupan uji, latensi, atau “waktu rekap turun 80%”. Itu melanggar prinsip integritas “tidak ada angka yang tidak diukur”.

Screenshot desktop 1280 px CSS yang diperkecil ke lebar 13,5 cm (±382 pt) membuat teks UI 14 px tinggal ±4 pt sehingga tidak terbaca.

**Perbaikan:** 1. Target `make report-metrics` dijalankan setelah M8 hijau dan diulang di M11 sebelum render final. Hasilnya `docs/laporan/metrics.json` plus artefak mentah di `docs/laporan/artifacts/`. Isinya:
- Go: `go test -json -count=1 -coverprofile=artifacts/cover.out -coverpkg=./... ./...`. Catat flag `integration: true/false` sesuai apakah tes testcontainers ikut jalan. Jumlah tes lulus/gagal/dilewati per paket dihitung dari event test2json yang field `Test`-nya terisi. Cakupan total diambil dari baris `total:` keluaran `go tool cover -func=artifacts/cover.out`.
- Playwright: reporter json (outputFile), ambil `stats.expected/unexpected/flaky/skipped` per project.
- Uji keamanan: pakai konvensi nama `TestSecurity_IDOR*`, `TestSecurity_HMAC*`, `TestSecurity_Replay*`, dan `TestSecurity_RateLimit*`. Statusnya diambil dari JSON yang sama.
- Jumlah operasi (paths × methods) dari `docs/api/openapi.yaml`.
- Skor Lighthouse a11y hanya dicatat bila benar-benar dijalankan. Angka latensi/kinerja hanya boleh ada bila ada artefak benchmark; kalau tidak ada, jangan ditulis.
- `source_commit` (HEAD sebelum metrics di-commit), `measured_at` (WIB), dan versi go/node/chrome.

2. Angka di laporan dan slide hanya boleh berasal dari tiga sumber:
- `{{m.*}}`: diambil dari metrics.json (hasil ukur).
- `{{c.*}}`: diambil dari `docs/laporan/constants.json`, yang diekstrak dari konfigurasi/ADR (port, TTL, tier retry, replay window, panjang kode QR).
- Referensi bernomor [n].
Placeholder yang tidak dikenal membuat build gagal.

3. `check-claims.mjs` hanya menyasar klaim empiris. Angka ditandai bila menempel pada `%`, pada satuan waktu dalam konteks hasil/kinerja, atau pada kata hasil/pembanding (turun, naik, lebih cepat, hemat, rata-rata, cakupan, lulus, gagal), dan angka itu bukan placeholder serta tanpa [n].
Pengecualian:
- nomor bab/gambar/tabel/lampiran;
- tahun dan tanggal;
- versi perangkat lunak/protokol;
- nama algoritma;
- kode HTTP;
- sitasi hukum ber-[n];
- data rubrik dari PDF tugas ber-[n].
Gerbangnya: 0 pelanggaran.

4. Dua tabel dibuat otomatis:
- "Hasil Uji": Suite | Perintah | Jumlah | Lulus | Gagal | Dilewati | Cakupan | Diukur | Commit.
- "Uji Keamanan": IDOR, HMAC, replay, dan rate limit beserta statusnya.

5. Tabel "Skema API" berisi 10–12 operasi inti yang ditandai `x-report: true` di openapi.yaml, dengan kolom Metode | Path | Autentikasi (dari `security`) | Fungsi (dari `summary`). Spesifikasi lengkap ditaruh di Lampiran atau tautan repo.

6. Screenshot dibuat oleh `web/e2e/report-shots.spec.ts` sebagai project Playwright terpisah (`make report-shots`, tidak ikut `make e2e`).
- Pengaturan: channel chrome, `deviceScaleFactor: 2`, terhadap stack compose final di :3017 dengan seed sintetis.
- Keluaran: file png plus `shots.json` berisi {file, cssWidth, minFontPx}. `minFontPx` diukur via getComputedStyle.
- Desktop: `locator.screenshot()` dengan lebar CSS ≤760 px untuk lebar penuh 14 cm.
- Mobile: viewport 390 px, dua gambar berdampingan masing-masing ±6,9 cm.
- Generator DOCX menghitung huruf efektif = (lebar tempel dalam pt ÷ cssWidth) × minFontPx, dengan lebar tempel = transformation px docx-js × 0,75. Build gagal bila hasilnya < 6 pt.
- Gambar minimal: event, status bayar (VA/QRIS dari respons sandbox), tiket QR, scanner dengan hasil VALID, view 360°, audit explorer beserta verifikasi rantai hash, dan panel antrean/DLQ.
- Keterangan gambar menyebut "data contoh (sintetis)". Pakai opsi `mask` untuk email dan kunci.
- Tangkapan checkout tripay.co.id bersifat opsional. Bila tertahan Cloudflare, jangan blokir loop; pindahkan langkah ini ke manual-steps.

7. Bab 2 ditulis kualitatif. Pain point bersumber dari studi kasus di PDF tugas [n]. Manfaat ditulis sebagai target yang belum diukur.

8. M10 "Selesai bila" dan DoD 6 ditambah syarat berikut:
- Bab 4.2 memuat kedua tabel hasil generator dengan commit sumber tercantum.
- Minimal 6 screenshot lolos cek huruf ≥6 pt.
- check-claims 0 pelanggaran.
Di M11 setelah e2e final, ulangi urutan metrics → shots → render Word.

## AKD-07 (dokumen-akademik) [high]

Track D menulis dokumen paralel sejak M0, dan M10 (render dokumen) dijadwalkan sebelum M11 (e2e clean-clone dan perbaikan akhir). Akibatnya, kalau sebuah fitur berakhir BLOCKED atau berubah di M9/M11, laporan, slide, dan video tetap mengklaim versi lama.

Plan juga memakai BEM UNIPI dan HIMA Teknologi Informasi sebagai penyelenggara contoh. Laporan tidak boleh menyiratkan bahwa sistem sudah dipakai atau diuji oleh organisasi itu.

**Perbaikan:** **Urutan baru milestone**
1. **M10a (draf, paralel di Track D):** diagram, prosa Bab 1–3, kerangka Bab 4–5, kerangka slide, naskah demo. Belum ada angka uji, screenshot, atau video final.
2. **M11a:** clone bersih → compose up → `make test` + `make e2e` dengan keluaran JSON (`go test -json` dan reporter JSON Playwright). Menutup DoD §13.1–13.5.
3. **M10b (final).**
4. **M11b:** gitleaks/scan rahasia, push, MORNING_REPORT, notifikasi. Menutup DoD §13.6–13.7.

DoD §13.6 dipindah dari M11 ke M11b supaya tidak melingkar.

**Langkah M10b**
1. Catat `git rev-parse HEAD` sebagai FREEZE_SHA.
2. Buat `docs/laporan/metrics.json` dari keluaran M11a: jumlah tes, yang lulus, cakupan, dan daftar BLOCKED dari PROGRESS.md.
3. Buat `docs/laporan/klaim.yaml`. Isinya per klaim: id, kalimat, bab, minimal satu bukti otomatis (nama tes atau langkah e2e yang lulus), plus opsional path kode, screenshot, atau nama adegan demo. Status tiap klaim diturunkan dari metrics.json.
4. Rekam screenshot dan video dengan skrip Playwright. Adegannya hanya diambil dari klaim yang lulus.
5. Generator laporan dan slide membaca klaim.yaml.
   - Bab 4.2 dan slide demo hanya memuat klaim yang lulus.
   - Klaim yang merah atau BLOCKED otomatis masuk 4.1 Roadmap, 4.3 Risk Assessment, atau Rekomendasi Bab 5, dengan label "belum diimplementasikan".
6. `check-claims` gagal bila salah satu terjadi:
   - ada klaim tanpa bukti;
   - buktinya merah atau BLOCKED;
   - FREEZE_SHA ≠ HEAD (ada commit kode setelah freeze, jadi M10b diulang dari langkah 1);
   - nama fitur yang BLOCKED muncul di Bab 3–4.2 atau di slide tanpa label.
7. Render DOCX ke PDF dan PPTX ke PDF.
   - Word dijalankan lewat osascript dengan timeout.
   - Bila sesi headless atau izin TCC tidak tersedia, pakai LibreOffice dan tandai "perlu render ulang Word" di MORNING_REPORT.
8. Setelah rekonsiliasi, periksa dengan pdfinfo: laporan ≤20 halaman dan PPTX ≤15 slide.

**Bila waktu atau giliran habis sebelum M10b**
- Serahkan draf M10a dengan banner "DRAF – klaim belum direkonsiliasi".
- Tulis daftar klaim yang belum terverifikasi di MORNING_REPORT.

**Integritas studi kasus**
- Kalimat wajib di Bab 1 (kecuali user menyatakan lain): "BEM UNIPI dan HIMA Teknologi Informasi dipakai sebagai contoh penyelenggara dalam studi kasus; sistem belum diujicobakan pada kegiatan nyata."
- Kondisi saat ini di Bab 2 bersumber dari deskripsi kasus di dokumen tugas dan referensi yang terverifikasi. Dilarang mengarang statistik, wawancara, atau kutipan tentang organisasi tersebut, kecuali user menyediakan datanya.
- Data seed dan sertifikat demo diberi penanda "Data contoh".

## AKD-08 (dokumen-akademik) [high]

Dosen meminta “Gunakan referensi dan literatur valid”, Daftar Pustaka APA/IEEE, dan “cantumkan semua referensi”. Plan hanya menyebut “referensi hanya yang terverifikasi” di daftar skill, tanpa mekanisme.

Risiko yang belum ditangani:
- jurnal halusinasi;
- edisi yang salah. Contoh: slide P2 menyebut TOGAF 9.2 sebagai versi terbaru, padahal The Open Group kini menerbitkan The TOGAF Standard, 10th Edition (https://www.opengroup.org/togaf);
- peraturan dari situs pihak ketiga. Per 16-10-2026 PP 33/2026 baru ditemukan di mirror https://legaltrans.id/downloads/pp-33-tahun-2026-pelindungan-data-pribadi.pdf dan belum ada di JDIH resmi;
- kutipan verbatim dari dokumentasi vendor tanpa tanda kutip.

**Perbaikan:** 1) Penempatan di plan:
- Tambahkan sub-langkah 'gerbang referensi' di M10, sebelum render PDF final. M10b terpisah tidak diperlukan.
- Tambahkan butir DoD §13.6: 'Daftar Pustaka IEEE lolos check-refs'.
- Tambahkan risiko §15: 'referensi fiktif atau salah edisi berujung plagiarisme bernilai 0'.

2) Buat docs/laporan/referensi.json. Field per entri:
- id (kunci sitasi)
- jenis: buku | web | rfc | standar | regulasi | prosiding | materi_kuliah
- penulis/organisasi, judul, tahun/edisi, penerbit
- url beserta url_final (setelah redirect), ATAU path_lokal + sha256 untuk materi kuliah dari PDF slide
- diakses (diisi otomatis saat pengecekan, WIB)
- kutipan_pendukung (potongan verbatim dari sumber)
- http_status

3) Naskah memakai kunci [@id]. Generator laporan (docx-js):
- memberi nomor [n] sesuai urutan kemunculan pertama;
- menyusun Daftar Pustaka gaya IEEE menurut IEEE Reference Style Guide for Authors (https://docs.google.com/document/d/1j1L96U2NagwWI9MEVDNVKt9pXxRzTH7h3krI3Mb6wZE/edit): rentang ditulis [1], [2], [3], dan sumber web memakai format 'Accessed: <tgl>. [Online]. Available: URL'.
Kunci yang tidak dikenal membuat build gagal.

4) scripts/check-refs.mjs dijalankan di setiap build laporan dan wajib hijau sebelum render final:
- (a) fetch dengan ikut redirect, UA browser, dan 1 retry. Hasil final 2xx dianggap lolos dan url_final disimpan. Hasil 401/403/429 ditandai 'perlu verifikasi manual', dicatat di MORNING_REPORT, dan tidak dihitung lolos. Hasil 404, 5xx, atau timeout dianggap gagal.
- (b) Entri materi_kuliah: berkas lokal harus ada dan sha256 cocok.
- (c) kutipan_pendukung harus ditemukan (spasi dinormalisasi) di teks sumber: HTML diubah ke teks, PDF diambil teksnya dengan pdftotext.
- (d) Setiap [@id] punya entri, dan setiap entri dipakai di naskah.

5) Aturan menulis:
- Hanya sumber yang benar-benar dibuka dan lolos cek.
- Buku (mis. Hohpe & Woolf 2003) hanya untuk klaim umum, tanpa nomor halaman yang tidak bisa dicek.
- Dilarang mengutip artikel jurnal/prosiding yang tidak diunduh.
- Setiap kutipan verbatim, berapa pun panjangnya, wajib bertanda kutip + [n] dan dibatasi maksimal 1 kalimat. Selebihnya diparafrasakan + [n].
- Versi/edisi standar diambil dari sumber primer. Contoh: TOGAF dirujuk sebagai The TOGAF Standard, 10th Edition (The Open Group, 2022); jangan mengulang klaim '9.2 terbaru' dari slide P2.

6) Regulasi:
- UU 27/2022 dirujuk dari JDIH BPK.
- Pasal PP 33/2026 hanya dikutip bila naskahnya sudah ada di JDIH resmi (peraturan.go.id, JDIH BPK, atau JDIH Setneg) saat M10. Bila belum, cukup UU 27/2022.
- Opsional: sebut keberadaan PP 33/2026 (diundangkan 16-07-2026, berlaku 16-01-2027) dengan sumber sekunder bereputasi, diberi label 'naskah resmi belum tersedia di JDIH per tanggal akses', tanpa nomor pasal.

7) Isi awal referensi.json:
- 18 URL kandidat dari temuan (semuanya berakhir di 200 per 17-10-2026);
- materi kuliah P2–P5: N. Supiana, materi kuliah Arsitektur dan Integrasi Sistem, Prodi TI, UNIPI, 2026.

## AKD-09 (dokumen-akademik) [high]

Dosen mewajibkan “Kode dikumpulkan via repositori Git (link GitHub/GitLab pada laporan)”, dan komponen Dokumentasi 15% menilai “link repositori kode”. Plan membuat daaandiii/eventbemhim privat, sehingga dosen akan mendapat 404 saat membuka tautan.

Mengundang dosen sebagai kolaborator juga punya batasan. Pada repo privat milik akun personal, pemilik hanya bisa memberi akses tulis; akses baca-saja tidak tersedia (https://docs.github.com/en/account-and-profile/reference/permission-levels-for-a-personal-account-repository).

Tautan video demo menghadapi masalah yang sama.

**Perbaikan:** Minta keputusan user saat plan disetujui, karena loop melarang bertanya. Jika user tidak menjawab, defaultnya repo tetap privat sampai pengumpulan dan checklist dicatat di manual-steps. Catat pilihannya di docs/DECISIONS.md:
- (A) Jadikan repo publik sebelum laporan dikirim via email (minggu ke-9). Syaratnya:
  - `gitleaks git -v --log-opts="--all" .` memberi 0 temuan atas seluruh riwayat.
  - Cek PII di file yang ter-track. Contohnya email admin asli di docs/PLAN.md: ganti dengan placeholder, nilai asli cukup di .env.
  - Pastikan log GitHub Actions tidak mencetak rahasia, karena log ikut publik.
  - Jika ada temuan: rotasi kredensial, lalu pakai opsi D.
- (B) Transfer repo ke organisasi GitHub gratis dan undang dosen sebagai outside collaborator dengan peran Read. URL lama otomatis di-redirect.
- (C) Tetap privat dan undang dosen sebagai kolaborator. Aksesnya hanya bisa tulis (push), butuh username GitHub dosen, dan tautan tetap 404 sampai undangan diterima.
- (D) Buat repo publik terpisah khusus pengumpulan dari snapshot yang sudah diaudit (riwayat baru). Repo pengembangan tetap privat.

Apa pun pilihannya:
- Lampiran laporan memuat URL repo final (QR opsional).
- README berbahasa Indonesia untuk penilai: ringkasan arsitektur, `docker compose up`, akun demo sintetis, peta folder, tautan laporan.
- Video demo tidak wajib dikumpulkan. Hanya jika tautannya dicantumkan di laporan, simpan di tempat yang bisa dibuka tanpa login: Release di repo publik, atau Google Drive dengan akses "siapa pun yang memiliki link".

DoD:
1. Pilihan tercatat di DECISIONS.md, manual-steps.md, dan MORNING_REPORT.
2. Audit pra-publikasi (gitleaks seluruh riwayat + cek PII) lulus.
3. Masukkan ke §14 langkah verifikasi saat pengumpulan:
   - Opsi A/D: `curl -s -o /dev/null -w '%{http_code}' https://github.com/<owner>/<repo>` harus 200, lalu dibuka juga di jendela incognito.
   - Opsi B/C: `gh api repos/<owner>/<repo>/collaborators/<username-dosen>` harus 204 setelah undangan diterima.

## AKD-10 (dokumen-akademik) [high]

Seluruh kode dan prosa akan dihasilkan agen AI dalam semalam, dan §12 memakai humanizer/antislop-human untuk prosa laporan.

Ketentuan dosen yang relevan: “Kerja mandiri; plagiarisme bernilai 0”, “setiap anggota berkontribusi aktif”, dan “peer evaluation dipakai menilai kontribusi individual”. Kebijakan penggunaan AI tidak ditemukan, baik di dokumen tugas maupun di slide P1–P5 (confidence rendah bahwa kebijakan memang tidak ada).

Repo yang diserahkan juga memuat jejak otomasi: scripts/agent/, docs/PROGRESS.md, MORNING_REPORT.md. Laporan yang tidak menyinggung bantuan AI jadi tidak konsisten dengan isi repo itu.

**Perbaikan:** Tambahkan satu keputusan di §2 yang harus dijawab user saat menyetujui plan, sebelum loop berjalan: "Pengungkapan alat bantu AI di laporan".

(A) Disarankan:
- Tambahkan Lampiran "Pernyataan Penggunaan Alat Bantu" sepanjang 2–3 kalimat. Contoh: "Kelompok menggunakan alat bantu kecerdasan buatan (Claude Code, Anthropic) untuk membantu pembuatan kode, pengujian, diagram, dan draf dokumen. Analisis kasus, keputusan desain, verifikasi, dan isi akhir telah ditinjau dan menjadi tanggung jawab kelompok."
- Opsional: cantumkan entri alat itu di Daftar Pustaka (APA), sejalan dengan ketentuan "cantumkan semua referensi".
- Tanyakan kebijakan AI ke dosen lewat konsultasi sebelum tenggat (diizinkan oleh dokumen tugas).
- Commit tetap tanpa Co-Authored-By sesuai keputusan user, karena pernyataan di laporan sudah cukup.

(B) Tanpa pernyataan. Risiko ditanggung user, dan user diberi tahu bahwa repo yang link-nya wajib dicantumkan akan memperlihatkan docs/PLAN.md, PROGRESS.md, DECISIONS.md, MORNING_REPORT.md, RESUME.md, dan scripts/agent/.

Apa pun pilihannya:
1. §12: hapus "antislop-human" dari baris Dokumen dan pindahkan ke UI/aksesibilitas. Batasi tugas humanizer menjadi penyuntingan Bahasa Indonesia baku (kejelasan dan konsistensi istilah, sesuai ketentuan "bahasa Indonesia yang baik dan benar"). Larang langkah "final anti-AI pass" dan target "lolos detektor AI", terutama di opsi B.
2. Agen tidak boleh menghapus atau menyembunyikan jejak otomasi secara otomatis demi menyelaraskan dengan opsi B. Isi repo diputuskan user secara sadar.
3. Jangan membuat tabel kontribusi, data peer evaluation, atau commit atas nama anggota lain. Pembagian pembicara di slide hanya boleh diberi label "usulan".
4. Siapkan bank tanya-jawab per bagian (AKD-18) untuk 7 anggota, mengacu kriteria "Presentasi dan Tanya Jawab 15% ... kualitas jawaban".
5. Default bila user belum menjawab: sisipkan draf pernyataan sebagai blok bertanda [KEPUTUSAN USER] yang mudah dihapus di Lampiran, jangan jalankan anti-AI pass, catat di DECISIONS.md, dan angkat di MORNING_REPORT.md bagian "Perlu keputusan".

## AKD-11 (dokumen-akademik) [high]

Subbab wajib 4.1 Roadmap dan 4.3 Risk Assessment belum punya sumber isi yang tepat:
- Tabel M0–M11 adalah jadwal build semalam, bukan roadmap implementasi dan migrasi.
- §15 berisi risiko pengembangan (disk, Mac tidur, loop liar), bukan risiko solusi.
- Bab 4 berjudul “Implementasi dan Migrasi”, tetapi plan tidak membahas migrasi dari proses manual (Google Form, transfer, grup WA) ke sistem baru.

**Perbaikan:** Tambahkan ke docs/PLAN.md bagian "Sumber isi Bab 4 (Implementasi dan Migrasi)" untuk Track D/M10.

4.1 Roadmap
Panjang maksimal 1 halaman: 1 gambar timeline draw.io (lebar maksimal 14 cm) dan sekitar 150 kata. Tulis sebagai rencana ke depan bagi BEM/HIMA, bukan klaim capaian.
- Kerangka: 5 fase dari P3 (Assessment → Design → Integrasi Data → Integrasi Aplikasi → Optimization), dibingkai TOGAF ADM Fase F Migration Planning (P2) sebagai arsitektur transisi: T1 pilot → T2 adopsi penuh → Target.
- Isi tiap fase:
  1. Assessment: inventaris silo as-is, yaitu Google Form, mutasi rekening, grup WA, dan sertifikat manual (selaras dengan Bab 2).
  2. Design: arsitektur target dari Bab 3, ditambah alasan memilih monolith-first (P4).
  3. Integrasi Data: migrasi data peserta lama. Opsional: fitur impor CSV hasil ekspor Google Form, dengan dry-run dan laporan duplikat. Demo hanya memakai data sintetis. Baris hasil impor berstatus "belum consent" sampai peserta menyetujui pemberitahuan privasi.
  4. Integrasi Aplikasi: pilot satu event dengan Parallel Run sesuai definisi P4. Proses manual lama (cek mutasi rekening, daftar hadir cadangan) tetap berjalan, lalu hasilnya direkonsiliasi dengan rekap sistem (jumlah peserta, dana, kehadiran) sebelum cutover. Jangan membuka dua kanal pendaftaran tanpa impor dan dedup. Setelah itu cutover, lalu alur Google Form/WA dipensiunkan.
  5. Optimization: evaluasi lewat /metrics dan panel Integrasi. Evolusi arsitektur memakai Strangler Fig (P4; Fowler): Notification diekstraksi lebih dulu, lalu Payment, masing-masing menjadi layanan sendiri.
- Durasi disesuaikan dengan siklus event atau semester. Jangan salin estimasi bulan dari P3. Indikator ditulis sebagai "akan diukur", tanpa angka karangan.
- M0–M11 tidak dipakai di 4.1 karena salah konsep: jadwal build bukan roadmap implementasi atau migrasi. Hapus alasan "menutupi cerita dibuat semalam"; laporan tidak disusun untuk menyamarkan proses pengerjaan.

4.3 Risk Assessment
Panjang 1 halaman sesuai anggaran AKD-02, atau 1,5 halaman bila 4.2 dipangkas setengah halaman.
- Metode: skala kualitatif 5 tingkat dari NIST SP 800-30 Rev.1, yaitu Appendix G (likelihood), H (impact), dan I (level risiko, Tabel I-2): https://csrc.nist.gov/pubs/sp/800/30/r1/final
- Tabel ringkas 6–8 baris, 5 kolom: Risiko [kategori] | L | I | Level | Mitigasi → residual (pemilik). Register lengkap 8–10 baris disimpan di docs/laporan/risk-register.md dan ditautkan dari Lampiran.
- Cakupan minimal:
  - Teknis: callback Tripay gagal atau terlambat, perbedaan sandbox dengan produksi, antrean/DLQ menumpuk.
  - Keamanan/PDP: kebocoran data peserta, QR palsu atau dipakai ulang, replay webhook.
  - Operasional: internet dan kamera di lokasi acara.
  - Organisasi: pergantian pengurus, adopsi oleh panitia.
  - Vendor: ketergantungan pada Tripay. Mitigasinya ACL Payment, sehingga pindah ke Midtrans/Xendit (yang dianjurkan dosen) cukup dengan mengganti adapter.
- Setiap mitigasi diberi label jujur. "✓ terimplementasi" hanya dipakai bila ada bukti berupa nama tes atau path kode; rujuk klaim.yaml bila ledger klaim dari temuan lain diadopsi. Selain itu pakai "◻ rencana", misalnya untuk SOP serah terima, pelatihan panitia, dan uji di produksi.
- §15 tetap menjadi dokumen internal dan tidak masuk laporan.

Pustaka
- NIST SP 800-30r1.
- Fowler, "Strangler Fig": https://martinfowler.com/bliki/StranglerFigApplication.html
- TOGAF Standard (The Open Group). Dokumen online-nya kini di balik login, jadi dikutip sebagai publikasi, ditambah slide P2.
- Slide P2, P3, dan P4.

Gerbang M10
Build gagal bila teks 4.1 memuat "M0" sampai "M11", bila tabel 4.3 tidak memiliki kolom L/I/Level, atau bila ada tanda "✓" tanpa bukti.

