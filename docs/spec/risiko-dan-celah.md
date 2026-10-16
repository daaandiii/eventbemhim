# Risiko sisa & celah cakupan (hasil verifikasi)

## Risiko sisa

- Waktu efektif hanya sekitar 5 jam (T0 ±01:45–02:00 WIB, H default 07:00), padahal daftar MUST masih besar. Irisan vertikal dan dokumen final bisa saja belum selesai. MORNING_REPORT yang diperbarui terus dan gate waktu hanya membatasi kerugian, tidak menjamin selesai.
- Kuota: limit mingguan yang baru reset lebih dari 24 jam lagi membuat agen workflow gagal, dan sesi tidak menunggu sendiri. Mode ultracode mempercepat pemakaian kuota.
- Disk 11 GiB, swap hampir penuh, dan 11 snapshot TM. Tidak ada jaminan macOS membebaskan ruang tepat waktu. VM Docker 16 GiB juga dipakai stack uji-zetset, jadi bisa terjadi OOM atau Docker hang.
- Tripay sandbox T38300: aktivasi kanal dan keabsahan kunci baru akan diuji di gerbang. Beberapa perilaku tidak terdokumentasi: expired_time di luar rentang, merchant_ref ganda, amount yang tidak sama dengan Σ item, dan qr_string di sandbox.
- Callback asli Tripay tidak bisa diuji malam ini karena origin belum dikonfigurasi. Bot Fight Mode Cloudflare bisa men-challenge callback, dan IP pengirim sandbox tidak terdokumentasi.
- Otomasi Word/PowerPoint bergantung pada izin TCC dan lisensi. Bila gagal, PDF final hanya berupa estimasi docx/layout (bisa meleset ±1 halaman) dan harus dirender ulang pagi hari. Fitur docx/layout baru berumur 9 hari.
- Path-mode /absensi/ berbagi origin dengan SPA. Satu XSS di UI mitra sama dengan akses ke sesi core di browser yang sama. Mitigasinya (CSP, Trusted Types, pembuangan cookie) hanya mengurangi peluang, tidak menghilangkan risiko.
- Klaim tamper-evident pada audit bergantung pada kerahasiaan AUDIT_HMAC_KEY di .env lokal. Pemilik kunci yang juga superuser DB tetap bisa memalsukan rantai.
- Recovery bawaan amqp091-go masih eksperimental. Ketahanan bergantung pada supervisor reconnect manual yang ditulis malam ini.
- Login Google diblokir di in-app browser Instagram/Facebook (kemungkinan juga WhatsApp). Peserta yang membuka tautan dari media sosial harus memakai email + sandi atau membukanya di browser.
- Dosen belum mengonfirmasi empat hal: Tripay (dosen menganjurkan Midtrans/Xendit), penggunaan alat bantu AI, kelompok 7 orang (aturannya 4–5), dan apakah batas 20 halaman mencakup cover/lampiran. Semuanya bisa memengaruhi nilai.
- Integritas akademik dan peer evaluation: hampir seluruh pekerjaan dibuat agen. Anggota harus menguasai bagiannya untuk sesi tanya jawab, dan repo privat harus dibuka untuk dosen sebelum Minggu ke-9.
- Kredensial yang ditempel di chat sudah tersimpan di transkrip (cleanupPeriodDays 36500). Kredensial wajib dirotasi sebelum URL dibagikan.
- Auto-update Claude Code atau macOS bisa memutus sesi di tengah malam. Dead-man switch hanya menangani proses yang mati, bukan restart sistem sebelum user login.
- Digest image bisa bergeser (nginx-unprivileged dibangun ulang mingguan, distroless memakai tag bergulir), sehingga pin digest bisa usang sebelum freeze.
- PP 33/2026 belum ada di JDIH resmi. Rincian kewajiban PDP bisa berubah mulai 16-01-2027.
- make demo-reset menjalankan DROP DATABASE. Kalau dijalankan di lingkungan yang salah, data hilang. Penjaga yang ada hanya DEMO_MODE dan CONFIRM.

## Celah cakupan

- Server produksi bemhim.dandi.biz.id belum dicek sama sekali: OS/arsitektur, Docker terpasang atau tidak, nginx existing berjalan di host atau di kontainer (mis. Nginx Proxy Manager), versi nginx, port 3017 bebas atau tidak, dan lokasi negara VPS (penting untuk transfer data PDP). Plan juga belum punya langkah deploy ke server, misalnya git pull + compose up di sana.
- Kredensial live belum diuji karena fase ini read-only tanpa kredensial: kunci Tripay, SMTP 465/587 (mekanisme AUTH, sertifikat TLS), OAuth client Google (sudah dibuat atau belum, redirect URI), token GitHub (scope), dan sisa kuota Actions bulan ini.
- Setelan zona Cloudflare saat ini (SSL mode, Always Use HTTPS, Bot Fight Mode, Rocket Loader, RUM, HSTS edge, Response Body Buffering untuk SSE) dan metode sertifikat origin untuk subdomain lain.
- Status izin Automation/TCC terminal ke Word dan PowerPoint, status lisensi Microsoft 365, serta dialog first-run.
- Konsumsi RAM/CPU nyata untuk stack penuh (9 service + 2 one-shot) ditambah ≤10 agen dan uji-zetset di VM Docker 16 GiB. Footprint RabbitMQ 4.3 dengan ±14 quorum queue juga belum diukur.
- Overhead hook plugin (ruflo-core, hindsight, security-guidance, pixel-agents) per tool call, serta perilaku /goal dan ultracode dalam mode -p.
- Perilaku EnterWorktree dari agen workflow (worktree hanya disiapkan sebagai cadangan) dan apakah settings env (GOFLAGS) langsung terbaca di subproses tanpa restart.
- Akurasi docx/layout dibanding render Word untuk laporan yang penuh tabel dan gambar. Kualitas kerning Bricolage/Atkinson di gopdf. Apakah subset latin Fontsource cukup untuk nama berdiakritik.
- Perilaku upstream 'resolve' di nginx 1.30.6 saat nama upstream belum ter-resolve ketika start (error atau emerg).
- Perangkat gate sungguhan (iPhone, Android, laptop) dan performa ponyfill zxing-wasm di HP kelas bawah.
- Kebijakan AI dan RPS dosen, apakah dosen punya akun GitHub (username), dan tanggal kalender pasti Minggu ke-9 serta Minggu ke-11–12.
- Hak pakai logo UNIPI (merek) di aplikasi publik dan sertifikat.
- Belum ada rencana uji beban atau performa API, juga belum ada prosedur backup/restore PostgreSQL yang diuji (aspek ketahanan menurut PP 33 Pasal 123).
- Aksesibilitas PDF (tagged PDF) untuk sertifikat dan laporan tidak tercakup.
- Apakah callback dari simulator/Callback Tester sandbox Tripay masih tersedia setelah dashboard pindah, dan dari IP mana callback itu dikirim.
- Isi lisensi pihak ketiga yang ikut dibundel (zxing_reader.wasm, ponyfill barcode-detector, font OFL) untuk THIRD_PARTY_NOTICES belum diperiksa.
