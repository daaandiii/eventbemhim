# Persiapan Tanya Jawab Presentasi Kelompok 3 (final G4)

Pemilik jawaban mengikuti pembagian slide di PLAN.md §10.6 dan berstatus USULAN pembagian presentasi, bukan klaim siapa menulis kode atau teks. Angka hanya dari `{{m.*}}`, `{{c.*}}`, atau `[@id]`; nilai terkini ada di slide 12 dan Tabel 4.3 laporan (dibangkitkan dari `docs/laporan/metrics.json`). Isian tim ditulis `[[ISI: ...]]`. Nomor tabel dan gambar mengikuti PDF final. Jawab ringkas, lalu tunjuk slide atau gambar yang relevan.

| Pemilik | Topik |
|---|---|
| Muhamad Dandi Aulia | latar, tujuan, kesimpulan, pertanyaan umum |
| Rayhan Nur Fauzan | *current state*, *pain points*, kebutuhan |
| Haykal Dipanka | 3.1 *blueprint*, 3.2 *bounded context*, ACL |
| Eka Wibawa | 3.3 *stack* dan Tripay, 3.4 pola integrasi |
| Muhamad Sobirin | 3.5 keamanan dan UU PDP, 3.6 *observability* |
| Muhamad Bustomi | demo dan bukti implementasi |
| Muhammad Ihza Fendriyani | *roadmap* dan risiko |

## A. Masalah dan kebutuhan

**Q1. Mengapa kasus ini butuh integrasi, bukan cukup Google Form yang dirapikan?** (Rayhan Nur Fauzan)
- Data pendaftaran, bukti bayar, kehadiran, dan sertifikat berada di kanal berbeda tanpa pengenal peserta bersama (*silo* data [@p3]).
- PP1, PP3, dan PP4 berakar pada tidak adanya pemicu otomatis antarsistem; formulir yang lebih rapi tidak menghubungkan pembayaran ke tiket atau kehadiran ke sertifikat.
- Lihat Tabel 2.4: setiap *pain point* dipetakan ke FR/NFR.

**Q2. Dari mana data kondisi saat ini? Apakah sudah diuji pada kegiatan nyata?** (Rayhan Nur Fauzan, didukung Muhamad Dandi Aulia)
- Sumber: uraian studi kasus pada dokumen tugas dan [[ISI: wawancara panitia]]; langkah yang belum terkonfirmasi ditandai "asumsi".
- Sistem belum diujicobakan pada kegiatan nyata; BEM UNIPI dan HIMA Teknologi Informasi hanya contoh penyelenggara.

## B. Arsitektur dan komponen

**Q3. Mengapa sistem inti berbentuk *modular monolith*, bukan *microservices*?** (Haykal Dipanka)
- P4: *monolith* tidak selalu salah untuk tim kecil dan produk yang belum stabil; prinsip *monolith-first* [@p4].
- *Bounded context* sudah tegas per paket Go, sehingga konteks bisa dipisah kelak dengan Strangler Fig.
- Yang terpisah secara fisik adalah sistem mitra absensi dan Tripay, sesuai syarat "sistem mitra, bukan seed di DB yang sama".

**Q4. api dan *worker* berbagi basis data. Bukankah itu *anti-pattern*?** (Haykal Dipanka)
- Berbagi DB (L1) hanya terjadi di dalam satu sistem inti yang dikelola satu tim; antarsistem tidak pernah berbagi DB.
- Setiap tabel dimiliki satu *bounded context*; konteks lain membaca lewat *event* atau *view*.
- Kelemahan L1 menurut P5 (*tight coupling*, sulit diskalakan) dibatasi pada lingkup internal [@p5].

**Q5. Apa itu ACL dan di mana dipakai?** (Haykal Dipanka)
- *Anti-Corruption Layer* menerjemahkan model sistem luar ke model domain sendiri.
- `payment/tripay`: status Tripay menjadi status pembayaran internal. `absensiclient`: tiket menjadi pass mitra, *webhook* pindai menjadi kehadiran.
- Manfaat: perubahan API vendor atau mitra tidak merembes ke domain (Gambar 3.2).

**Q6. Mengapa absensi dihitung sebagai sistem mitra?** (Haykal Dipanka)
- Modul Go terpisah, kontainer dan basis data `absensi` sendiri, autentikasi API key, kontrak REST dan *webhook*.
- Inti dan mitra hanya bertukar `ticket_ref`, kode pass, dan hasil pindai (*data coupling* [@p3]).

**Q7. Mengapa hanya satu port yang dibuka?** (Haykal Dipanka, didukung Muhamad Sobirin)
- *Gateway* nginx menjadi satu pintu masuk: *rate limit*, header keamanan, dan blokir *endpoint* internal dari publik.
- PostgreSQL, RabbitMQ, dan basis data mitra hanya di jaringan internal; port publik {{c.gateway_port}} (diagram topologi G3.4 di slide 9; berkasnya tercantum di Lampiran).

## C. Teknologi dan pola integrasi

**Q8. Dosen menganjurkan Midtrans/Xendit. Mengapa Tripay?** (Eka Wibawa)
- Keputusan pengguna: merchant Tripay *sandbox* sudah tersedia (ADR-0002).
- Pola integrasinya setara: buat transaksi lewat REST, status kembali lewat *callback* asinkron [@tripay-dev].
- Antarmuka `payment.Provider` membuat Midtrans atau Xendit cukup ditambahkan sebagai adaptor (*Branch by Abstraction* [@p4]); adaptor Midtrans tidak dibangun di prototipe.
- Label klaim: "transaksi sandbox nyata + callback ditandatangani tripaysim".

**Q9. RabbitMQ juga terpusat. Apa bedanya dengan ESB yang ditolak?** (Eka Wibawa)
- *Broker* hanya merutekan pesan; tidak ada logika bisnis, transformasi, atau orkestrasi di dalamnya.
- Dengan *transactional outbox* dan *quorum queue* (Tabel 3.3 baris 4 dan 6), *broker* mati hanya menunda proses, tidak menghilangkan pesan.
- ESB ditolak karena titik gagal tunggal, beban tata kelola, dan biaya [@p4].

**Q10. P5 menyebut orkestrasi cocok bila *audit trail* penting. Mengapa memilih koreografi?** (Eka Wibawa)
- Hibrida: *event* internal dikoreografikan, sedangkan inti menjadi koordinator terhadap Tripay dan absensi lewat ACL.
- Keterlacakan dipenuhi tanpa mesin orkestrasi: `correlation_id = registration_id`, `v_registration_lifecycle`, deteksi alur macet, dan rantai audit HMAC (baris Keterlacakan pada Tabel 3.5).
- Temporal atau Camunda terlalu berat untuk satu *host* dan menambah titik gagal tunggal.

**Q11. Bagaimana mencegah *callback* ganda atau pembayaran dobel?** (Eka Wibawa)
- Satu fungsi penerap status dipakai bersama oleh *callback*, *sweeper*, dan tombol cek status; status hanya maju.
- Indeks unik parsial untuk transaksi aktif, header `Idempotency-Key`, dan *ledger* unik per sumber mencegah efek ganda.
- Uji: *callback* yang sama dikirim berulang tidak menggandakan tiket atau *ledger* (FR-02).

**Q12. Bagaimana mencegah kursi melebihi kapasitas saat pendaftaran bersamaan?** (Eka Wibawa)
- Kursi diambil dalam transaksi dengan `SELECT ... FOR UPDATE` pada baris *event*, lalu jumlah aktif dibandingkan kapasitas.
- Kursi ditahan sementara (`hold_until`) selama pembayaran berjalan; kedaluwarsa dilepas oleh *sweeper*.

## D. Keamanan, privasi, dan observability

**Q13. Bagaimana *audit trail* dibuat tahan ubah?** (Muhamad Sobirin)
- Rantai HMAC: setiap entri menyimpan MAC entri sebelumnya; mengubah satu entri memutus rantai saat verifikasi.
- Kunci HMAC di variabel lingkungan, terpisah dari basis data; status rantai dipantau lewat metrik `audit_chain_valid`.
- Keterbatasan: pihak yang memegang kunci dan akses tulis DB secara bersamaan masih bisa membangun ulang rantai; kunci dipisahkan dari kredensial DB.

**Q14. Bagaimana panitia organisasi A dicegah membuka data organisasi B (API1 BOLA)?** (Muhamad Sobirin)
- Setiap kueri dibatasi organisasi (`events.org_id`), keanggotaan dicek per permintaan, dan admin hanya dari `ADMIN_EMAILS` terverifikasi.
- Suite `TestSecurity_*` [@owasp-api-2023] menguji API1 (`TestSecurity_BOLA_IDORLintasUser`, `TestSecurity_PanelLintasOrg404`: lintas organisasi dijawab 404), API3 (`TestSecurity_MassAssignmentDitolak`), dan API5 (`TestSecurity_BFLAAdmin`); hasil {{m.security_tests_passed}} dari {{m.security_tests_total}} lulus.
- Catatan jujur: CI GitHub baru menjalankan uji unit; uji integrasi termasuk `TestSecurity_*` dijalankan lewat `make test-integration` dan pemeriksaan DoD (rekomendasi 5.2).

**Q15. Bagaimana *webhook* absensi diamankan?** (Muhamad Sobirin)
- Standard Webhooks [@standard-webhooks]: tanda tangan HMAC, `webhook-id` untuk deduplikasi, dan toleransi waktu {{c.webhook_tolerance_min}} menit.
- *Endpoint* *webhook* tidak dirutekan ke publik oleh *gateway*; panggilan berjalan di jaringan internal `partner`.

**Q16. Apa saja penerapan UU PDP?** (Muhamad Sobirin)
- Persetujuan terpisah dan tercatat (Pasal 20 dan 22), halaman `/privasi` (Pasal 21), ekspor (Pasal 7 dan 13), hapus beserta pemberitahuan (Pasal 8, 43, 45), tarik persetujuan (Pasal 9) [@uu-pdp].
- Akun belum terverifikasi dihapus setelah {{c.unverified_retention_days}} hari; templat pemberitahuan insiden (Pasal 46); Cloudflare dicantumkan sebagai prosesor (Pasal 56).

**Q17. *View* 360 menggabungkan banyak data peserta. Apakah tidak melanggar privasi?** (Muhamad Sobirin, didukung Haykal Dipanka)
- Hanya panitia organisasi penyelenggara yang dapat membuka; data dimasking di tampilan.
- Penggabungan data menjadi pemicu DPIA (Pasal 34) [@uu-pdp]; data demo selalu sintetis.

**Q18. Bagaimana menemukan pendaftaran yang macet?** (Muhamad Sobirin)
- Metrik `registrations_stuck{stage}` dan `v_registration_lifecycle` menunjukkan tahap yang tertahan.
- `correlation_id` dan `request_id` dipakai mencari jejak di *log* api, *worker*, dan *webhook* mitra; panel Integrasi menampilkan DLQ untuk dikirim ulang.

## E. Demo, bukti, roadmap, dan risiko

**Q19. Apa yang terjadi bila *worker* atau RabbitMQ mati saat acara?** (Muhamad Bustomi, didukung Eka Wibawa)
- *Event* tetap tersimpan di tabel *outbox* dan dikirim setelah layanan pulih.
- Pesan yang gagal melewati batas {{c.rabbit_delivery_limit}} kali masuk DLQ dan dapat dikirim ulang dari panel Integrasi (intip isi termasking, lalu kirim ulang dengan konfirmasi).

**Q20. Bila sistem absensi mati, bagaimana pemindaian di gerbang?** (Muhamad Bustomi)
- Validasi gerbang *offline* penuh berada di luar cakupan prototipe; kesehatan absensi terlihat di panel Integrasi.
- Bila yang mati sistem inti, mitra mengirim ulang *webhook* (*retry*) sehingga kehadiran tetap sampai.
- Mode *offline* masuk rekomendasi pengembangan.

**Q21. Apakah pembayaran dan login Google benar-benar berjalan?** (Muhamad Bustomi)
- Pembayaran: "transaksi sandbox nyata + callback ditandatangani tripaysim"; mode produksi diuji pengguna secara terpisah.
- Google: "diuji dengan fake OIDC; login live diverifikasi setelah Console dikonfigurasi".

**Q22. Berapa hasil uji dan cakupannya?** (Muhamad Bustomi)
- Total {{m.tests_passed_all}} dari {{m.tests_total_all}} uji otomatis lulus: unit Go {{m.go_tests_passed}} (cakupan {{m.go_coverage_pct}}%), integrasi {{m.go_integration_tests_passed}} dari {{m.go_integration_tests_total}} (cakupan gabungan {{m.go_coverage_pct_with_integration}}%; {{m.go_integration_flaky}} uji *flaky*, `TestDLQPeekAndRequeue`, lulus saat diulang dan tercatat di `metrics.json`), Vitest {{m.web_tests_passed}}, Playwright {{m.playwright_passed}}; *end-to-end* API {{m.e2e_passed}} dari {{m.e2e_total}}; keamanan {{m.security_tests_passed}} dari {{m.security_tests_total}}.
- Semua angka dibangkitkan dari `metrics.json` (artefak `go test -json`, coverprofile, Vitest, Playwright, log `vertical-slice.sh`), bukan diketik manual.
- Bila ditanya cakupan unit yang rendah: logika lintas sistem (outbox, webhook, DLQ, sertifikat) diuji di uji integrasi dengan PostgreSQL dan RabbitMQ sungguhan, sehingga cakupan gabungan lebih tinggi.

**Q23. Bagaimana keaslian sertifikat diverifikasi?** (Muhamad Bustomi)
- Sertifikat memuat nomor seri dan QR menuju halaman publik `/verify`; berkas PDF disimpan beserta *hash*-nya.
- Selama prototipe, sertifikat diberi *watermark* spesimen.

**Q24. Bagaimana rencana migrasi dari Google Form ke sistem ini?** (Muhammad Ihza Fendriyani)
- Lima fase P3 [@p3] dipetakan ke TOGAF ADM Fase F [@togaf10] (Gambar 4.1).
- Strangler Fig [@p4]: mulai dari pendaftaran dan pembayaran pada satu *event* pilot, Parallel Run dengan Google Form, lalu absensi dan sertifikat, terakhir proses manual dimatikan.

**Q25. Apa risiko terbesar dan mitigasinya?** (Muhammad Ihza Fendriyani)
- Penilaian kualitatif mengikuti NIST SP 800-30 Rev. 1 [@nist-800-30r1]; tingkat risiko dihitung dari matriks kemungkinan dan dampak, bukan ditulis manual (Tabel 4.4).
- Delapan risiko: enam bertingkat Sedang (R1 *callback* palsu, R3 pesan hilang, R4 tiket dititipkan, R6 API Tripay berubah, R7 jaringan lokasi putus, R8 akun panitia diambil alih) dan dua Rendah (R2 kebocoran data pribadi, R5 audit diubah orang dalam).
- Setiap risiko punya mitigasi Terimplementasi yang dirujuk ke klaim teruji; R4, R7, dan R8 masih butuh mitigasi Rencana (cek identitas di gerbang, validasi gerbang luring, autentikasi multifaktor) sebelum uji coba nyata.
