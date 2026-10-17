# MICROCOPY Eventbemhim

Sumber tunggal salinan UI Bahasa Indonesia. Diturunkan ke `web/src/copy/id.ts` (kunci = jalur bertitik di kolom "Kunci") dan formatter `idfmt`; salinan panel dan admin ada di `web/src/copy/panel.ts`, halaman privasi di `web/src/copy/privasi.ts`. Redesain arah B "Teal Berani" (2026-10-17) menambah modul salinan per wilayah yang tercatat di §6a, §12a, dan §16a: `web/src/components/copy.ts` (fungsi `ct`), `web/src/pages/app/copy.ts` (fungsi `at`), `homeCopy` di `web/src/pages/Beranda.tsx`, dan `eventsCopy` di `web/src/pages/Events.tsx`. UI scanner absensi memakai §18. Variabel ditulis `{nama}`. Komponen tidak boleh menulis teks sendiri.

## 1. Suara dan aturan

- Sapaan "Anda" (A kapital). Kalimat aktif, pendek, satu gagasan per kalimat.
- Sentence case untuk judul, tombol, dan label. Tanpa huruf kapital semua, kecuali judul hasil pindai (layar scanner dan badge hasil pindai di panel) yang dikapitalkan lewat CSS; teks DOM tetap sentence case.
- Tanpa em-dash (U+2014), tanpa pemisah titik tengah (U+00B7) antara dua frasa, tanpa emoji, tanpa tanda seru di pesan galat.
- Tanpa jargon teknis di UI peserta ("error 500", "token", "webhook", "callback"). Istilah teknis boleh di panel admin.
- Pesan galat: apa yang terjadi, lalu apa yang bisa dilakukan. Tidak menyalahkan pengguna.
- Tombol: kata kerja + objek ("Unduh sertifikat"), bukan "OK" atau "Kirim" polos bila objek jelas.

## 2. Format (idfmt)

| Jenis | Format | Contoh |
|---|---|---|
| Rupiah | `Rp` + titik ribuan, tanpa spasi (buang U+00A0 dari Intl); 0 = "Gratis" | Rp25.000 |
| Tanggal panjang | hari, tanggal bulan tahun | Sabtu, 24 Oktober 2026 |
| Tanggal pendek | tanggal bulan-singkat tahun | 24 Okt 2026 |
| Jam | HH.mm + zona | 09.12 WIB |
| Tanggal + jam | hari-singkat, tanggal, jam | Sab, 24 Okt 2026, 09.00 WIB |
| Rentang jam | "{mulai} sampai {selesai} WIB" | 09.00 sampai 12.00 WIB |
| Relatif | baru saja, {n} menit lalu, {n} jam lalu, kemarin, lalu tanggal pendek | 3 menit lalu |
| Angka | titik ribuan | 1.250 |
| Persen | tanpa spasi | 79% |
| Kode tiket | dikelompokkan 4-4 | 7KQ2 9MXA |
| Nomor VA | dikelompokkan per 4 digit | 8808 1234 5678 9012 |

Bulan singkat: Jan, Feb, Mar, Apr, Mei, Jun, Jul, Agu, Sep, Okt, Nov, Des. Hari singkat: Min, Sen, Sel, Rab, Kam, Jum, Sab. Semua waktu ditampilkan dalam Asia/Jakarta dengan akhiran "WIB"; input `datetime-local` ditafsirkan Asia/Jakarta dan dikirim ISO `+07:00`.

## 3. Istilah baku

| Pakai | Jangan pakai | Catatan |
|---|---|---|
| Masuk | Login, Log in, Sign in | |
| Keluar | Logout | |
| Buat akun | Daftar akun, Sign up, Register | |
| Daftar event | Beli tiket, Register | aksi mendaftar event berbayar |
| Daftar gratis | Ambil tiket | aksi mendaftar event gratis |
| Pendaftaran | Registrasi | |
| Peserta | Partisipan, User | |
| Panitia | Admin event, Organizer | pengguna yang mengelola event |
| Penyelenggara | Organisasi, Org | BEM atau HIMA pemilik event |
| NPM | NIM | |
| Event | Acara (boleh di prosa) | |
| Kode QR, Kode tiket | Barcode, Short code | kode tiket = kode pendek di bawah QR |
| Pindai, Pemindaian | Scan | |
| Perangkat pemindai | Device | |
| Gerbang | Gate | |
| Hadir, Kehadiran | Check-in, Absen | |
| Sertifikat | e-Certificate | |
| Kode verifikasi | OTP | |
| Kata sandi | Password, Sandi | |
| Email | Surel, E-mail | |
| Metode pembayaran | Kanal, Channel | |
| Total bayar | Grand total | |
| Batas waktu bayar | Expired time | |
| Kedaluwarsa | Kadaluarsa, Expired | ejaan KBBI |
| Pengembalian dana | Refund | di panel boleh "Refund" dalam kurung |
| Data contoh | Dummy, Seed | |
| Mode sandbox | Testing | |
| Pemberitahuan Privasi | Privacy policy | |
| Persetujuan | Consent | |

## 4. Navigasi dan kerangka

| Kunci | Teks |
|---|---|
| nav.skip | Lewati ke konten utama |
| nav.events | Event |
| nav.login | Masuk |
| nav.register | Buat akun |
| nav.myTickets | Tiket saya |
| nav.panel | Panel panitia |
| nav.admin | Admin |
| nav.logout | Keluar |
| nav.menu | Buka menu |
| nav.app.registrations | Pendaftaran |
| nav.app.tickets | Tiket |
| nav.app.certificates | Sertifikat |
| nav.app.activity | Aktivitas |
| nav.app.profile | Profil |
| nav.panel.overview | Ringkasan |
| nav.panel.events | Event |
| nav.panel.participants | Peserta |
| nav.panel.gates | Gerbang & perangkat |
| nav.panel.funds | Dana & sponsor |
| nav.panel.audit | Audit |
| nav.panel.refunds | Pengembalian dana |
| nav.panel.orgPicker | Pilih penyelenggara |
| nav.admin.users | Pengguna |
| nav.admin.orgs | Penyelenggara |
| nav.admin.integration | Integrasi |
| nav.admin.auditVerify | Verifikasi audit |
| footer.privacy | Privasi |
| footer.about | Tentang prototipe |
| footer.controller | Data pribadi dikelola oleh {PDP_CONTROLLER_NAME}. |
| title.pattern | {judul halaman} \| {APP_NAME} |

## 5. Label tombol umum

| Kunci | Teks | Saat memproses |
|---|---|---|
| btn.save | Simpan perubahan | Menyimpan… |
| btn.cancel | Batal | |
| btn.close | Tutup | |
| btn.back | Kembali | |
| btn.next | Lanjut | |
| btn.retry | Coba lagi | Mencoba lagi… |
| btn.copy | Salin | Tersalin |
| btn.copyCode | Salin kode | Tersalin |
| btn.copyNumber | Salin nomor | Tersalin |
| btn.copyLink | Salin tautan | Tautan tersalin |
| btn.download | Unduh | Mengunduh… |
| btn.downloadCsv | Unduh CSV | Mengunduh… |
| btn.seeAll | Lihat semua event | |
| btn.seeEvents | Lihat event lain | |
| btn.refresh | Muat ulang | Memuat… |
| btn.prev | Sebelumnya | |
| btn.nextPage | Berikutnya | |
| btn.showPassword | Tampilkan | |
| btn.hidePassword | Sembunyikan | |
| btn.clearFilter | Hapus filter | |
| loading.generic | Memuat… | |
| loading.processing | Memproses… | |
| table.position | Baris {awal} sampai {akhir} dari {total} | |
| table.scrollHint | Geser ke samping untuk melihat kolom lain | |

## 6. Halaman publik

| Kunci | Teks |
|---|---|
| home.title | Event BEM dan HIMA UNIPI |
| home.lead | Daftar, bayar, tunjukkan kode QR di gerbang, lalu unduh sertifikat dari satu akun. |
| home.nearest | Event terdekat |
| home.upcoming | Event berikutnya |
| home.how.title | Cara ikut event |
| home.how.1 | Pilih event, lalu daftar dan setujui pemrosesan data. |
| home.how.2 | Bayar lewat QRIS, Virtual Account, atau e-wallet. Event gratis langsung mendapat tiket. |
| home.how.3 | Tunjukkan kode QR tiket di gerbang. |
| home.how.4 | Unduh sertifikat setelah event ditutup. |
| home.empty | Belum ada event yang dibuka. Cek lagi nanti. |
| events.title | Semua event |
| events.search | Cari event |
| events.searchPlaceholder | Judul atau penyelenggara |
| events.filter.all | Semua |
| events.filter.free | Gratis |
| events.filter.paid | Berbayar |
| events.filter.org | Penyelenggara |
| events.count | {n} event |
| events.emptyFiltered | Tidak ada event yang cocok dengan pencarian Anda. Hapus filter untuk melihat semua event. |
| event.when | Waktu |
| event.where | Tempat |
| event.org | Penyelenggara |
| event.price | Harga |
| event.free | Gratis |
| event.quota | Kuota {n} kursi |
| event.seatsLeft | Sisa {n} kursi |
| event.about | Tentang event |
| event.posterAlt | Poster {judul} |
| event.regCloses | Pendaftaran ditutup {tanggal_jam} |

### 6a. Tambahan arah B: beranda, daftar event, kartu event

| Kunci | Teks | Modul |
|---|---|---|
| homeCopy.eyebrow | Portal event kampus | `pages/Beranda.tsx` |
| homeCopy.ctaEvents | Lihat event | `pages/Beranda.tsx` |
| homeCopy.payWith | Bayar lewat | `pages/Beranda.tsx` |
| homeCopy.flowNote | Lima langkah dalam satu akun | `pages/Beranda.tsx` |
| homeCopy.stepTicket | Tiket QR terbit di akun Anda. | `pages/Beranda.tsx` |
| homeCopy.nearestLead | Pilih event, daftar, lalu simpan tiket QR Anda. | `pages/Beranda.tsx` |
| homeCopy.pastTitle | Sudah selesai | `pages/Beranda.tsx` |
| homeCopy.sampleTicket | Contoh tiket | `pages/Beranda.tsx` |
| eventsCopy.lead | Seminar, workshop, lomba, dan kegiatan lain dari BEM dan HIMA UNIPI. | `pages/Events.tsx` |
| card.live | Sedang berlangsung | `components/copy.ts` |
| card.ended | Selesai | `components/copy.ts` |
| card.price | Harga tiket | `components/copy.ts` |
| card.register | Daftar | `components/copy.ts` |
| card.registerLabel | Daftar {judul} | `components/copy.ts` |
| card.view | Lihat detail | `components/copy.ts` |
| card.viewLabel | Lihat detail {judul} | `components/copy.ts` |

`card.registerLabel` dan `card.viewLabel` adalah `aria-label` tautan CTA kartu event agar nama event ikut terbaca.

## 7. Akun dan autentikasi

| Kunci | Teks |
|---|---|
| auth.login.title | Masuk |
| auth.login.email | Email |
| auth.login.password | Kata sandi |
| auth.login.submit | Masuk |
| auth.login.forgot | Lupa kata sandi? |
| auth.login.noAccount | Belum punya akun? Buat akun |
| auth.login.privacy | Baca Pemberitahuan Privasi |
| auth.google | Lanjutkan dengan Google |
| auth.or | atau |
| auth.inApp.title | Buka di Chrome/Safari |
| auth.inApp.body | Masuk dengan Google tidak bisa dilakukan dari peramban di dalam aplikasi ini. Salin tautan, lalu buka di Chrome atau Safari. |
| auth.inApp.copy | Salin tautan |
| auth.register.title | Buat akun |
| auth.register.name | Nama lengkap |
| auth.register.nameHelp | Ditulis seperti yang ingin tercantum di sertifikat. |
| auth.register.email | Email |
| auth.register.password | Kata sandi |
| auth.register.passwordHelp | Minimal {min} karakter. |
| auth.register.submit | Buat akun |
| auth.register.hasAccount | Sudah punya akun? Masuk |
| auth.register.sent | Kami mengirim kode verifikasi ke {email}. Masukkan kode itu untuk mengaktifkan akun. |
| auth.verify.title | Verifikasi email |
| auth.verify.body | Masukkan 6 digit kode yang kami kirim ke {email}. |
| auth.verify.code | Kode verifikasi |
| auth.verify.expiry | Kode berlaku sampai {jam} WIB. |
| auth.verify.submit | Verifikasi |
| auth.verify.resend | Kirim ulang kode |
| auth.verify.resendIn | Kirim ulang dalam {detik} detik |
| auth.verify.success | Email terverifikasi. Silakan masuk. |
| auth.forgot.title | Lupa kata sandi |
| auth.forgot.body | Masukkan email akun Anda. Bila terdaftar, kami kirim kode untuk mengatur ulang kata sandi. |
| auth.forgot.submit | Kirim kode |
| auth.forgot.sent | Bila {email} terdaftar, kode sudah dikirim. Periksa juga folder spam. |
| auth.reset.title | Atur ulang kata sandi |
| auth.reset.code | Kode dari email |
| auth.reset.newPassword | Kata sandi baru |
| auth.reset.submit | Simpan kata sandi baru |
| auth.reset.success | Kata sandi diganti. Semua sesi lama sudah diakhiri, silakan masuk lagi. |
| auth.logoutAll | Keluar dari semua perangkat |

## 8. CTA halaman event menurut keadaan

| Keadaan | Kunci | CTA | Baris bantu | Aktif |
|---|---|---|---|---|
| Tamu, pendaftaran dibuka | cta.loginToRegister | Masuk untuk mendaftar | Belum punya akun? Buat akun gratis. | ya |
| Masuk, belum daftar, berbayar | cta.register | Daftar event | Biaya layanan pembayaran ditampilkan sebelum Anda membayar. | ya |
| Masuk, belum daftar, gratis | cta.registerFree | Daftar gratis | Tiket langsung terbit setelah Anda mendaftar. | ya |
| awaiting_payment | cta.continuePayment | Lanjutkan pembayaran | Bayar sebelum {jam} WIB | ya |
| ticket_pending | cta.ticketStatus | Lihat status tiket | Tiket sedang diterbitkan. | ya |
| ticket_issued, checked_in | cta.viewTicket | Lihat tiket | (checked_in) Kehadiran Anda sudah tercatat. | ya |
| certificate_issued | cta.downloadCertificate | Unduh sertifikat | | ya |
| expired, cancelled oleh peserta | cta.registerAgain | Daftar lagi | Pendaftaran sebelumnya {kedaluwarsa/dibatalkan}. | ya |
| absent, refunded | cta.registrationStatus | Lihat status pendaftaran | | ya |
| Kuota penuh | cta.full | Kuota penuh | Semua kursi sudah terisi. | tidak |
| Pendaftaran belum dibuka | cta.notOpen | Pendaftaran belum dibuka | Dibuka {tanggal_jam}. | tidak |
| Pendaftaran ditutup | cta.closed | Pendaftaran ditutup | | tidak |
| Event selesai | cta.ended | Event sudah selesai | | tidak |
| Event dibatalkan | cta.eventCancelled | Event dibatalkan | | tidak |

## 9. Status journey (dua baris: judul + bantuan)

Langkah stepper: `step.register` Daftar, `step.pay` Bayar, `step.ticket` Tiket, `step.attend` Hadir, `step.certificate` Sertifikat. Keadaan sr-only: selesai, sedang berlangsung, belum, berhenti. Label stepper: "Tahapan pendaftaran".

| journey.code | Judul | Bantuan | CTA next_action |
|---|---|---|---|
| awaiting_payment | Menunggu pembayaran | Selesaikan pembayaran sebelum {jam} WIB. Kursi Anda ditahan sampai batas itu. | Lanjutkan pembayaran |
| awaiting_payment (belum pilih metode) | Pilih metode pembayaran | Pilih metode sebelum {jam} WIB agar kursi Anda tetap tersimpan. | Pilih metode pembayaran |
| ticket_pending | Pembayaran diterima | Tiket Anda sedang diterbitkan. Biasanya selesai dalam satu menit. | (tanpa CTA) |
| ticket_pending + delayed | Penerbitan tiket tertunda | Pembayaran Anda sudah tercatat aman, tidak perlu membayar lagi. Tiket muncul di sini begitu siap. | (tanpa CTA) |
| ticket_issued | Tiket siap | Tunjukkan kode QR di gerbang pada {tanggal}. | Lihat tiket |
| ticket_issued + ready_to_scan | Tiket siap dipindai | Gerbang sudah dibuka. Tunjukkan kode QR kepada panitia di pintu masuk. | Lihat tiket |
| checked_in | Sudah hadir | Kehadiran Anda tercatat pukul {jam} WIB. Sertifikat terbit otomatis setelah event ditutup. | Periksa nama sertifikat |
| certificate_issued | Sertifikat terbit | Sertifikat Anda siap diunduh. Siapa pun bisa memeriksa keasliannya lewat kode verifikasi. | Unduh sertifikat |
| absent | Tidak hadir | Tidak ada catatan kehadiran untuk tiket ini, jadi sertifikat tidak diterbitkan. Hubungi panitia bila Anda sebenarnya hadir. | (tanpa CTA) |
| expired | Pembayaran kedaluwarsa | Batas waktu bayar sudah lewat dan kursi Anda dilepas. Anda bisa mendaftar lagi selama kuota masih ada. | Daftar lagi |
| expired + bayar setelah kuota penuh | Pembayaran masuk setelah kuota penuh | Pembayaran Anda tercatat, tetapi kursi sudah habis sehingga tiket tidak dapat diterbitkan. Panitia akan menghubungi Anda untuk menyampaikan keputusan pengembalian dana. | (tanpa CTA) |
| cancelled, reason=participant | Pendaftaran dibatalkan | Anda membatalkan pendaftaran ini. Anda bisa mendaftar lagi selama kuota masih ada. | Daftar lagi |
| cancelled, reason=event_cancelled | Pendaftaran dibatalkan | Penyelenggara membatalkan event ini. Bila Anda sudah membayar, panitia akan menghubungi Anda untuk menyampaikan keputusan pengembalian dana. | Lihat event lain |
| cancelled, reason lain | Pendaftaran dibatalkan | Pendaftaran ini tidak aktif lagi. Hubungi panitia bila ada pertanyaan. | Lihat event lain |
| refunded | Dana dikembalikan | Pembayaran {jumlah} sudah dikembalikan dan tiket Anda tidak berlaku lagi. | Lihat event lain |

Pemberitahuan tambahan:
- `notice.duplicatePayment`: Kami menerima dua pembayaran untuk pendaftaran ini. Panitia akan menghubungi Anda untuk menyampaikan keputusan atas pembayaran kedua.
- `notice.lateAccepted`: Pembayaran Anda masuk setelah batas waktu, tetapi kursi masih tersedia. Tiket Anda tetap diterbitkan.
- `notice.updated`: Diperbarui {n} detik lalu
- `toast.ticketReady`: Tiket Anda sudah terbit.
- `toast.paymentReceived`: Pembayaran diterima.

## 10. Status lain (panel dan admin)

| Domain | Kode | Label | Tone |
|---|---|---|---|
| payment | CREATING | Membuat tagihan | info |
| payment | UNPAID | Belum dibayar | warning |
| payment | PAID | Lunas | success |
| payment | EXPIRED | Kedaluwarsa | neutral |
| payment | FAILED | Gagal | danger |
| payment | CREATE_FAILED | Gagal dibuat | danger |
| payment | REFUND | Dikembalikan | neutral |
| payment | simulated | Simulasi | neutral |
| payment | needs_review | Perlu ditinjau | warning |
| event | draft | Draf | neutral |
| event | published | Terbit | success |
| event | closed | Ditutup | neutral |
| event | cancelled | Dibatalkan | neutral |
| refund | pending | Menunggu dikembalikan | warning |
| refund | completed | Sudah dikembalikan | success |
| refund reason | event_cancelled | Event dibatalkan | |
| refund reason | late_payment_full | Bayar setelah kuota penuh | |
| refund reason | duplicate_payment | Pembayaran ganda | |
| device | active | Aktif | success |
| device | revoked | Dicabut | neutral |
| webhook | pending | Menunggu | info |
| webhook | delivered | Terkirim | success |
| webhook | retrying | Mencoba ulang | warning |
| webhook | failed | Gagal | danger |
| health | ok | Sehat | success |
| health | degraded | Terganggu | warning |
| health | down | Mati | danger |
| certificate | issued | Terbit | success |
| certificate | reissued | Diterbitkan ulang | info |

## 11. Checkout dan pembayaran

| Kunci | Teks |
|---|---|
| pay.choose.title | Pilih metode pembayaran |
| pay.group.qris | QRIS |
| pay.group.va | Virtual Account |
| pay.group.ewallet | E-wallet |
| pay.feeNote | Biaya layanan pembayaran ditanggung peserta dan sudah termasuk dalam total bayar. |
| pay.ticketPrice | Harga tiket |
| pay.fee | Biaya layanan |
| pay.total | Total bayar |
| pay.continue | Lanjutkan |
| pay.confirm.title | Konfirmasi pembayaran |
| pay.confirm.body | Total bayar {total} lewat {metode}. Kode pembayaran berlaku sampai {jam} WIB. |
| pay.confirm.ok | Buat kode pembayaran |
| pay.confirm.change | Ubah metode |
| pay.detail.title | Selesaikan pembayaran |
| pay.detail.vaNumber | Nomor Virtual Account |
| pay.detail.validUntil | Berlaku sampai {jam} WIB |
| pay.detail.remaining | Sisa waktu {n} menit |
| pay.detail.howTo | Cara membayar |
| pay.detail.openTripay | Buka halaman pembayaran Tripay |
| pay.detail.checkStatus | Cek status |
| pay.detail.checkIn | Cek lagi dalam {detik} detik |
| pay.detail.auto | Status diperbarui otomatis. Anda boleh menutup halaman ini. |
| pay.detail.checking | Kami sedang memeriksa pembayaran Anda… |
| pay.change.btn | Ganti metode |
| pay.change.title | Ganti metode pembayaran? |
| pay.change.body | Kode pembayaran lama tetap aktif sampai {jam} WIB. Jangan membayar dengan kode lama dan kode baru sekaligus. |
| pay.change.ok | Ganti metode |
| reg.cancel.btn | Batalkan pendaftaran |
| reg.cancel.title | Batalkan pendaftaran ini? |
| reg.cancel.body | Kursi Anda dilepas untuk peserta lain. Anda bisa mendaftar lagi selama kuota masih ada. |
| reg.cancel.ok | Ya, batalkan |
| reg.cancel.keep | Tetap terdaftar |
| reg.cancel.blocked | Pendaftaran tidak bisa dibatalkan selama ada kode pembayaran aktif. Tunggu sampai kode itu kedaluwarsa. |

## 12. Tiket dan sertifikat

| Kunci | Teks |
|---|---|
| ticket.title | Tiket saya |
| ticket.holder | Atas nama |
| ticket.code | Kode tiket |
| ticket.qrAlt | Kode QR tiket {event} |
| ticket.show | Tunjukkan kode QR ini kepada panitia di gerbang. |
| ticket.brightness | Naikkan kecerahan layar saat dipindai. |
| ticket.manual | Bila QR sulit terbaca, panitia bisa mengetik kode tiket. |
| ticket.used | Sudah hadir pukul {jam} WIB |
| ticket.empty | Tiket muncul di sini setelah pendaftaran Anda terkonfirmasi. |
| cert.title | Sertifikat saya |
| cert.number | Nomor sertifikat |
| cert.download | Unduh sertifikat |
| cert.copyVerify | Salin tautan verifikasi |
| cert.name | Nama di sertifikat |
| cert.nameHelp | Bisa diubah sampai event ditutup. |
| cert.editName | Ubah nama |
| cert.requestFix | Ajukan perbaikan nama |
| cert.requestFixBody | Event sudah ditutup. Ajukan perbaikan dan panitia akan menanggapi paling lambat 72 jam. |
| cert.warn.lower | Nama Anda semuanya huruf kecil. Periksa huruf kapital sebelum sertifikat terbit. |
| cert.warn.upper | Nama Anda semuanya huruf kapital. Periksa penulisannya sebelum sertifikat terbit. |
| cert.warn.oneWord | Nama Anda hanya satu kata. Pastikan sudah sesuai dengan yang ingin tertulis di sertifikat. |
| cert.empty | Sertifikat muncul di sini setelah event yang Anda hadiri ditutup. |
| verify.valid | Sertifikat valid |
| verify.notFound | Sertifikat tidak ditemukan |
| verify.notFoundBody | Periksa kembali kode verifikasi pada sertifikat. |
| verify.unavailable | Sertifikat tidak tersedia |
| verify.unavailableBody | Data sertifikat ini sudah tidak tersedia. |
| app.next | Langkah berikutnya |
| app.empty | Anda belum mendaftar ke event apa pun. |
| app.emptyCta | Lihat event |
| activity.empty | Belum ada aktivitas. Aktivitas muncul setelah Anda mendaftar ke event. |
| activity.registered | Anda mendaftar ke {event} |
| activity.paid | Pembayaran {jumlah} untuk {event} diterima |
| activity.ticket | Tiket {event} terbit |
| activity.checkedIn | Kehadiran di {event} tercatat ({label}) |
| activity.cert | Sertifikat {event} terbit |
| activity.expired | Pembayaran untuk {event} kedaluwarsa |
| activity.refunded | Dana {jumlah} dikembalikan |
| activity.googleLinked | Akun Google ditautkan |
| activity.passwordReset | Kata sandi diganti |
| activity.exported | Data Anda diunduh |

### 12a. Tambahan arah B: tiket dan perjalanan peserta

| Kunci | Teks | Modul |
|---|---|---|
| ticket.date | Tanggal | `components/copy.ts` |
| journey.heading | Perjalanan Anda | `pages/app/copy.ts` |
| journey.next | Berikutnya: {langkah} | `pages/app/copy.ts` |
| journey.done | Semua langkah selesai | `pages/app/copy.ts` |
| ticket.seeAll | Lihat semua tiket | `pages/app/copy.ts` |

## 13. Profil dan hak atas data

| Kunci | Teks |
|---|---|
| profile.title | Profil |
| profile.name | Nama lengkap |
| profile.email | Email |
| profile.npm | NPM (opsional) |
| profile.npmHelp | Diminta oleh penyelenggara untuk mencatat kehadiran mahasiswa. |
| profile.google | Akun Google |
| profile.googleLinked | Tertaut sebagai {email} |
| profile.googleLink | Tautkan akun Google |
| profile.googleNeedPassword | Masuk dengan kata sandi dulu sebelum menautkan akun Google. |
| rights.title | Hak atas data |
| rights.export | Unduh data saya |
| rights.exportBody | Berkas JSON berisi data akun dan riwayat pemrosesan data Anda. |
| rights.erase | Hapus akun dan data |
| rights.erase.title | Hapus akun dan data pribadi? |
| rights.erase.body | Nama, email, dan NPM Anda dihapus atau dianonimkan. Tiket yang belum dipakai dibatalkan, berkas sertifikat dihapus, dan tautan verifikasinya menampilkan "tidak tersedia". Catatan keuangan dan audit tetap disimpan tanpa data pribadi. Tindakan ini tidak dapat dibatalkan. |
| rights.erase.relogin | Demi keamanan, masuk ulang sebelum menghapus akun. |
| rights.erase.ok | Hapus akun saya |
| rights.erase.done | Akun Anda sudah dihapus. Konfirmasi dikirim ke email Anda. |
| consents.title | Persetujuan |
| consents.withdraw | Tarik persetujuan |
| consents.withdraw.title | Tarik persetujuan {tujuan}? |
| consents.withdraw.body | Penarikan berlaku mulai sekarang dan tidak memengaruhi pemrosesan yang sudah dilakukan sebelumnya. |

## 14. Persetujuan PDP (form pendaftaran event)

- `consent.title`: Persetujuan pemrosesan data pribadi
- `consent.body`: Untuk pendaftaran ini, {PDP_CONTROLLER_NAME} memproses nama lengkap, email{, NPM}{, nomor HP}. Data dipakai untuk mengelola pendaftaran, pembayaran, tiket, kehadiran, dan sertifikat event ini. Data dibagikan seperlunya kepada Tripay (pembayaran), mitra absensi (validasi tiket, tanpa nama dan email), dan layanan email kami.
- `consent.required` (checkbox wajib, tidak tercentang): Saya menyetujui pemrosesan data pribadi saya untuk keperluan di atas sesuai Pemberitahuan Privasi versi {versi} tanggal {tanggal}.
- `consent.age` (checkbox wajib): Saya berusia 18 tahun atau lebih, atau sudah menikah.
- `consent.promo` (checkbox opsional, terpisah): Kirimi saya informasi event lain dari {penyelenggara} lewat email (opsional).
- `consent.link`: Baca Pemberitahuan Privasi
- `consent.note`: Anda bisa menarik persetujuan kapan saja dari halaman Profil.
- `consent.phoneHelp`: Nomor HP hanya diminta karena metode pembayaran ini mewajibkannya.
- `consent.error.required`: Centang persetujuan pemrosesan data untuk melanjutkan.
- `consent.error.age`: Konfirmasi usia diperlukan untuk mendaftar.

## 15. Banner sandbox, Data contoh, watermark

| Kunci | Teks |
|---|---|
| banner.sandbox | Prototipe tugas kuliah, pembayaran mode sandbox. |
| banner.sandboxCheckout | Mode sandbox: tidak ada uang sungguhan yang ditarik. Pembayaran hanya disimulasikan. |
| demo.chip | Data contoh |
| demo.tooltip | Data ini dibuat untuk demonstrasi, bukan data peserta sungguhan. |
| cert.watermark | SPESIMEN, PROTOTIPE TUGAS KULIAH AIS |
| cert.previewWatermark | PRATINJAU |
| cert.defaultTitle | Sertifikat Peserta |

## 16. Panel panitia

| Kunci | Teks |
|---|---|
| panel.attention | Perlu tindakan |
| panel.attention.review | {n} pembayaran perlu ditinjau |
| panel.attention.names | {n} nama sertifikat perlu dicek |
| panel.attention.unsynced | {n} tiket belum tersinkron ke absensi |
| panel.attention.nameFix | {n} permintaan perbaikan nama, tenggat {tanggal_jam} |
| panel.attention.refunds | {n} pengembalian dana menunggu |
| kpi.registrants | Pendaftar |
| kpi.paid | Lunas |
| kpi.attending | Hadir |
| kpi.attendingNow | Hadir sekarang |
| kpi.certificates | Sertifikat terbit |
| kpi.income | Pemasukan tiket |
| kpi.ofCapacity | dari {n} kursi |
| live.on | Langsung |
| live.off | Koneksi langsung terputus. Data diperbarui tiap 15 detik. |
| funnel.title | Berapa pendaftar yang sampai ke tiap tahap? |
| funnel.steps | Daftar, Lunas, Tiket terbit, Hadir, Sertifikat |
| funnel.label | {n} ({persen}) |
| chart.data | Lihat data |
| scans.widget | Pemindaian terbaru, sumber: Absensi |
| p360.open | Lihat 360 |
| p360.status | Status |
| p360.timeline | Riwayat |
| p360.sync | Cek sinkron mitra |
| p360.requestId | ID permintaan |
| p360.correlationId | ID korelasi |
| source.core | Core |
| source.absensi | Absensi |
| source.tripay | Tripay |
| source.system | Sistem |
| device.add | Tambah perangkat |
| device.label | Label perangkat |
| device.labelHelp | Contoh: Gerbang utara |
| device.validFrom | Berlaku mulai |
| device.validUntil | Berlaku sampai |
| device.enroll | Pindai QR ini dengan HP pemindai, atau buka tautan dan masukkan kode {kode}. Kode berlaku 15 menit. |
| device.revoke | Cabut perangkat |
| device.revoke.title | Cabut {label}? |
| device.revoke.body | Perangkat ini langsung tidak bisa memindai tiket. |
| event.form.title | Judul event |
| event.form.slug | Alamat halaman |
| event.form.description | Deskripsi |
| event.form.start | Mulai |
| event.form.end | Selesai |
| event.form.tzHelp | Waktu dalam WIB |
| event.form.location | Tempat |
| event.form.capacity | Kuota |
| event.form.price | Harga |
| event.form.priceHelp | Isi 0 untuk event gratis. |
| event.form.requiresNpm | Wajibkan NPM |
| event.form.allowMinors | Izinkan peserta di bawah 18 tahun |
| event.form.certTitle | Judul sertifikat |
| event.form.signatories | Penandatangan (maksimal 2) |
| event.form.saveDraft | Simpan draf |
| event.form.publish | Terbitkan event |
| event.close.btn | Tutup event |
| event.close.title | Tutup event {event}? |
| event.close.attended | {n} peserta hadir akan menerima sertifikat |
| event.close.absent | {n} peserta tidak hadir |
| event.close.names | {n} nama perlu dicek |
| event.close.unsynced | {n} tiket belum tersinkron |
| event.close.note | Sertifikat terbit otomatis setelah event ditutup. Kehadiran yang tercatat setelahnya tetap mendapat sertifikat. |
| event.close.preview | Pratinjau sertifikat |
| event.cancel.btn | Batalkan event |
| event.cancel.blocked | Event yang sudah punya peserta lunas tidak bisa dibatalkan. |
| refund.mark | Tandai sudah dikembalikan |
| refund.mark.title | Tandai dana sudah dikembalikan? |
| refund.method | Metode pengembalian |
| refund.note | Catatan |
| refund.noteHelp | Wajib. Contoh: transfer ke rekening peserta, 17 Okt 2026. |
| audit.verify | Verifikasi rantai audit |
| audit.ok | Rantai audit utuh. {n} entri diperiksa. |
| audit.broken | Rantai audit putus di entri #{id}. |

### 16a. Tambahan arah B: dashboard panitia

Kunci di `web/src/copy/panel.ts`.

| Kunci | Teks |
|---|---|
| kpi.registrantsContext | Semua status |
| kpi.ofRegistrants | {persen} dari pendaftar |
| kpi.netContext | Pemasukan dikurangi pengeluaran |
| funnel.base | Basis {n} pendaftar |
| upcoming.active | {n} event aktif |

## 17. Admin

| Kunci | Teks |
|---|---|
| admin.integration.title | Integrasi |
| admin.queue | Antrean |
| admin.queue.ready | Pesan menunggu |
| admin.dlq | Pesan gagal (DLQ) |
| admin.dlq.retryAll | Kirim ulang semua |
| admin.dlq.retry | Kirim ulang |
| admin.webhooks | Pengiriman webhook absensi |
| admin.health | Kesehatan layanan |
| admin.lastCheck | Dicek {relatif} |

## 18. Hasil scan (UI scanner absensi)

Judul hasil ditulis sentence case di DOM dan ditampilkan kapital lewat CSS. Mitra hanya menerima ticket_ref, kode, dan event_ref, jadi hasil tidak memuat nama peserta.

| result | Judul | Detail | Warna |
|---|---|---|---|
| VALID | Valid | Tiket diterima. Silakan masuk. | valid |
| ALREADY_RECORDED | Sudah tercatat | Pemindaian ini sudah diterima perangkat ini barusan. Tidak perlu memindai ulang. | neutral |
| DUPLIKAT | Sudah dipakai | Sudah dipakai pukul {jam} WIB di {label}. | used |
| SALAH_EVENT | Ditolak | Tiket ini untuk event lain. | rejected |
| DICABUT | Ditolak | Tiket ini sudah dicabut. Arahkan ke meja panitia. | rejected |
| BELUM_DIBUKA | Belum berlaku | Tiket baru berlaku mulai {jam} WIB. | rejected |
| KEDALUWARSA | Kedaluwarsa | Masa berlaku tiket berakhir pukul {jam} WIB. | rejected |
| TIDAK_DIKENAL | Tidak dikenal | Kode tidak terdaftar. Arahkan ke meja panitia. | rejected |
| INVALID_FORMAT | Format salah | Ini bukan kode tiket. Pindai ulang atau ketik kode tiket. | rejected |
| (antrean offline) | Menunggu sinyal | Belum terverifikasi. Pemindaian disimpan dan dikirim otomatis saat sinyal kembali. | pending |

| Kunci | Teks |
|---|---|
| scan.next | Pindai berikutnya |
| scan.manual | Ketik kode manual |
| scan.manualLabel | Kode tiket (8 karakter) |
| scan.manualSubmit | Periksa kode |
| scan.backToCamera | Kembali ke kamera |
| scan.repeatToast | Kode ini baru saja dipindai. |
| scan.queue | {n} pemindaian menunggu sinyal |
| scan.rateLimited | Terlalu banyak kode salah. Tunggu 1 menit sebelum mengetik lagi. |
| scan.cameraDenied | Izin kamera ditolak. Izinkan kamera di pengaturan peramban, atau ketik kode tiket di bawah. |
| scan.cameraError | Kamera tidak bisa dibuka. Muat ulang halaman, atau ketik kode tiket di bawah. |
| scan.device | Perangkat: {label} |
| enroll.title | Pasang perangkat pemindai |
| enroll.body | Masukkan kode 8 karakter dari panel panitia. |
| enroll.code | Kode pemasangan |
| enroll.submit | Pasang perangkat |
| enroll.success | Perangkat terpasang untuk {event}. |
| enroll.expired | Kode pemasangan kedaluwarsa. Minta kode baru di panel panitia. |
| enroll.revoked | Perangkat ini sudah dicabut. Minta panitia memasang ulang. |

## 19. Pesan galat dan validasi

| Kunci | Teks |
|---|---|
| err.offline | Koneksi terputus. Periksa internet Anda, lalu coba lagi. |
| err.timeout | Server terlalu lama merespons. Coba lagi sebentar lagi. |
| err.401 | Sesi Anda berakhir. Silakan masuk lagi. |
| err.403 | Anda tidak punya akses ke halaman ini. |
| err.404.title | Halaman tidak ditemukan |
| err.404.body | Periksa alamatnya, atau kembali ke beranda. |
| err.409 | Data ini baru saja berubah. Muat ulang untuk melihat versi terbaru. |
| err.409.certName | Event sudah ditutup, jadi nama sertifikat tidak bisa diubah lagi. Ajukan perbaikan nama bila ada kesalahan. |
| err.422 | Periksa kembali isian yang ditandai. |
| err.429 | Terlalu banyak percobaan. Coba lagi dalam {n} menit. |
| err.500 | Terjadi kesalahan di sistem kami. Coba lagi beberapa saat lagi. |
| err.ref | Kode referensi: {request_id} |
| err.503 | Layanan sedang sibuk. Coba lagi beberapa saat lagi. |
| err.payment.down | Layanan pembayaran sedang tidak bisa dihubungi. Pendaftaran Anda tetap tersimpan. Coba lagi beberapa saat lagi. |
| err.payment.createFailed | Kode pembayaran gagal dibuat. Pilih metode lain atau coba lagi. |
| err.login | Email atau kata sandi salah. |
| err.login.locked | Terlalu banyak percobaan masuk. Coba lagi dalam 15 menit. |
| err.login.unverified | Email Anda belum diverifikasi. Kami sudah mengirim kode baru. |
| err.otp.wrong | Kode salah. Sisa {n} percobaan. |
| err.otp.expired | Kode sudah kedaluwarsa. Minta kode baru. |
| err.otp.tooMany | Terlalu banyak percobaan. Minta kode baru. |
| err.otp.resendLimit | Batas kirim ulang tercapai. Coba lagi dalam {n} menit. |
| err.google.unverified | Email akun Google Anda belum terverifikasi. Gunakan akun Google lain atau buat akun dengan email. |
| err.google.needPassword | Email ini sudah terdaftar dengan kata sandi. Masuk dengan kata sandi dulu, lalu tautkan Google dari halaman Profil. |
| err.google.failed | Proses masuk dengan Google gagal atau kedaluwarsa. Silakan coba lagi. |
| err.google.cancelled | Masuk dengan Google dibatalkan. |
| val.required | {label} wajib diisi. |
| val.email | Masukkan alamat email yang valid, misalnya nama@email.com. |
| val.passwordMin | Kata sandi minimal {min} karakter. |
| val.passwordMatch | Kata sandi tidak sama. |
| val.otp | Masukkan 6 digit angka. |
| val.npm | NPM hanya boleh berisi angka. |
| val.certName | Nama harus 3 sampai 80 karakter. |
| val.endAfterStart | Waktu selesai harus setelah waktu mulai. |
| val.capacity | Kuota minimal 1. |
| val.priceMin | Harga event berbayar minimal {min}. |
| val.summary | Ada {n} isian yang perlu diperbaiki. |

Toast umum: `toast.saved` Perubahan disimpan. `toast.copied` Tersalin. `toast.codeSent` Kode baru sudah dikirim ke {email}. `toast.regCancelled` Pendaftaran dibatalkan. `toast.deviceRevoked` Perangkat dicabut. `toast.eventPublished` Event diterbitkan. `toast.eventClosed` Event ditutup. Sertifikat sedang diterbitkan. `toast.saveFailed` Gagal menyimpan. Coba lagi.

Empty state tabel panel: `empty.participants` Belum ada peserta. Bagikan tautan event agar peserta bisa mendaftar. `empty.filtered` Tidak ada data yang cocok dengan filter. Hapus filter. `empty.devices` Belum ada perangkat pemindai. Tambah perangkat sebelum gerbang dibuka.

## 20. Email (subjek + isi singkat)

Semua email teks biasa + HTML sederhana, tanpa em-dash. Salam: "Halo {nama}," (tanpa nama bila data sudah dihapus). Kaki semua email (`mail.footer`):

> Email ini dikirim otomatis oleh {APP_NAME}, prototipe tugas kuliah dengan pembayaran mode sandbox. Jangan membalas email ini. Pertanyaan tentang data pribadi: {PDP_CONTACT_EMAIL}.

### 20.1 OTP verifikasi email (`mail.verify`)
Subjek: Kode verifikasi email {APP_NAME}

> Halo {nama},
> Masukkan kode berikut untuk memverifikasi email Anda:
> **{kode}**
> Kode berlaku 10 menit, sampai {jam} WIB. Jangan berikan kode ini kepada siapa pun, termasuk panitia.
> Bila Anda tidak membuat akun di {APP_NAME}, abaikan email ini. Akun yang tidak diverifikasi dihapus otomatis setelah 7 hari.

### 20.2 OTP atur ulang kata sandi (`mail.reset`)
Subjek: Kode atur ulang kata sandi {APP_NAME}

> Halo {nama},
> Kami menerima permintaan untuk mengatur ulang kata sandi akun {email}. Masukkan kode berikut di halaman atur ulang kata sandi:
> **{kode}**
> Kode berlaku 10 menit, sampai {jam} WIB. Setelah kata sandi diganti, semua sesi Anda di perangkat lain diakhiri.
> Bila Anda tidak meminta ini, abaikan email ini. Kata sandi Anda tidak berubah.

### 20.3 Akun sudah ada (`mail.accountExists`)
Subjek: Anda sudah punya akun {APP_NAME}

> Halo,
> Ada yang mencoba membuat akun baru dengan email {email}. Email ini sudah terdaftar, jadi tidak ada akun baru yang dibuat dan akun Anda tidak berubah.
> Masuk di {url_masuk}. Lupa kata sandi? Atur ulang di {url_lupa}. Bila biasanya Anda masuk dengan Google, pilih "Lanjutkan dengan Google".
> Bila bukan Anda yang mencoba, abaikan email ini.

### 20.4 Akun Google tertaut (`mail.googleLinked`)
Subjek: Akun Google ditautkan ke {APP_NAME}

> Halo {nama},
> Akun Google {email_google} sekarang tertaut ke akun {APP_NAME} Anda sejak {tanggal_jam} WIB. Mulai sekarang Anda bisa masuk dengan Google.
> Bila bukan Anda yang menautkan, segera atur ulang kata sandi di {url_lupa} dan hubungi {PDP_CONTACT_EMAIL}.

### 20.5 Tiket siap (`mail.ticketReady`)
Subjek: Tiket Anda untuk {event} sudah siap

> Halo {nama},
> Pendaftaran Anda sudah terkonfirmasi dan tiket sudah terbit.
> Event: {event}
> Waktu: {tanggal}, {jam_mulai} WIB
> Tempat: {lokasi}
> Kode tiket: {kode_tiket}
> Buka tiket dan kode QR Anda di {url_tiket}, lalu tunjukkan di gerbang. Bila QR sulit terbaca, panitia bisa mengetik kode tiket di atas.

### 20.6 Pembayaran kedaluwarsa (`mail.paymentExpired`)
Subjek: Batas waktu pembayaran {event} sudah lewat

> Halo {nama},
> Pembayaran untuk {event} tidak kami terima sampai {tanggal_jam} WIB, jadi pendaftaran Anda kedaluwarsa dan kursi dilepas. Kode pembayaran lama tidak berlaku lagi.
> Masih ingin ikut? Daftar lagi selama kuota masih ada: {url_event}.
> Bila Anda sudah membayar, jangan bayar ulang. Pembayaran yang masuk terlambat tetap tercatat: tiket diterbitkan bila kursi masih ada, atau dana dikembalikan bila kuota sudah penuh.

### 20.7 Sertifikat terbit (`mail.certificateIssued`)
Subjek: Sertifikat {event} sudah terbit

> Halo {nama},
> Terima kasih sudah hadir di {event}. Sertifikat Anda sudah terbit.
> Nomor sertifikat: {nomor_seri}
> Unduh sertifikat di {url_sertifikat}. Siapa pun bisa memeriksa keasliannya di {url_verifikasi}.

Varian terbit ulang (`mail.certificateReissued`), subjek: Sertifikat {event} diterbitkan ulang. Isi: "Sertifikat Anda diterbitkan ulang karena {alasan}. Nomor sertifikat dan kode verifikasi tetap sama. Unduh versi terbaru di {url_sertifikat}."

### 20.8 Data dihapus (`mail.erased`)
Subjek: Akun dan data pribadi Anda di {APP_NAME} sudah dihapus

> Halo,
> Sesuai permintaan Anda pada {tanggal_jam} WIB, akun {APP_NAME} untuk alamat ini sudah dihapus:
> 1. Nama, email, dan NPM dihapus atau dianonimkan.
> 2. Tiket yang belum dipakai dibatalkan, termasuk di sistem absensi mitra.
> 3. Berkas sertifikat dihapus dan tautan verifikasinya kini menampilkan "tidak tersedia".
> Catatan keuangan dan jejak audit tetap disimpan tanpa data pribadi. Ini email terakhir dari kami ke alamat ini.
> Bila Anda tidak meminta penghapusan ini, hubungi {PDP_CONTACT_EMAIL}.

## 21. Daftar periksa salinan

- [ ] Tidak ada em-dash (U+2014), titik tengah (U+00B7), atau emoji di string UI, email, dan PDF.
- [ ] Sapaan "Anda" konsisten; istilah sesuai §3.
- [ ] Rupiah, tanggal, dan jam lewat idfmt (Rp25.000, 09.12 WIB).
- [ ] Setiap journey.code punya judul + bantuan; status selalu ikon + label.
- [ ] Pesan galat menyebut penyebab + tindakan.

## 22. Tambahan fase 2b

Bagian ini ditambahkan integrator web fase 2b (17 Okt 2026). Sumber kebenaran tetap berkas salinan di `web/src` (blok `// >>> 2b:<jalur>`); tabel di bawah dibangkitkan dari blok itu saat integrasi. Bila berbeda, kode yang berlaku.

### 22.1 Prinsip salinan refund (DECISIONS 17-10)

- Tiket berbayar tidak dapat di-refund atas permintaan peserta. Salinan tidak pernah menjanjikan dana pasti kembali.
- Tiga pengecualian (pembayaran ganda, bayar setelah kuota penuh, event dibatalkan) disebut "kasus refund" di panel dan "kasus pembayaran" di sisi peserta. Statusnya: menunggu keputusan panitia, dikembalikan (di luar sistem), atau tidak dikembalikan (dengan alasan).
- Tripay tidak punya fitur refund, jadi salinan panel selalu menyebut dana dikembalikan "di luar sistem".
- Nama halaman panel: "Kasus refund" (`nav.panel.refundCases`, `nav.panel.refunds`, panel `nav.refunds`).

### 22.2 Kunci lama yang teksnya diubah

| Kunci | Teks lama | Teks baru |
|---|---|---|
| nav.panel.refunds (§4) | Pengembalian dana | Kasus refund |
| panel `nav.refunds` | Pengembalian dana | Kasus refund |
| status.refund.pending (§10) | Menunggu dikembalikan | Menunggu keputusan panitia |
| panel.attention.refunds (§16) | {n} pengembalian dana menunggu | {n} kasus refund menunggu keputusan |

Catatan: §20.6 (`mail.paymentExpired`) masih menulis "atau dana dikembalikan bila kuota sudah penuh". Kalimat itu sudah tidak sesuai kebijakan; teks email ada di backend dan perlu diganti menjadi "atau dicatat sebagai kasus yang diputuskan panitia bila kuota sudah penuh". Kunci panel lama `refund.*` (§16, `copy/panel.ts`) tidak dipakai lagi oleh halaman mana pun; penggantinya `fin.*`.

### 22.3 Kode galat baru (`api/errors.ts`)

| Kode | Kunci salinan |
|---|---|
| IDEMPOTENCY_KEY_REUSED | checkout.err.keyReused |
| PAYMENT_ATTEMPTS_EXCEEDED | checkout.err.attemptsExceeded |
| PAYMENT_WINDOW_TOO_SHORT | checkout.err.windowShort |
| PAYMENT_WINDOW_ENDED | checkout.err.windowEnded |
| PAYMENT_UNDER_REVIEW | checkout.err.underReview |
| PAYMENT_BUSY | checkout.err.busy |
| PHONE_REQUIRED | checkout.phone.required |
| INVALID_PHONE | checkout.phone.invalid |
| INVALID_TERMS_VERSION | checkout.err.terms |
| TURNSTILE_FAILED | auth.turnstile.failed |
| DSR_CLOSED | admin.err.dsrClosed |
| DSR_KIND_MISMATCH | admin.err.dsrKind |
| SUBJECT_UNAVAILABLE | admin.err.subjectUnavailable |
| SUBJECT_NOT_FOUND | admin.err.subjectNotFound |
| RECONCILE_RUNNING | admin.err.reconcileRunning |

Kode panel peserta dan keuangan dipetakan lokal di `features/panel/participants/format.ts` dan `features/panel/finance/` (lihat `docs/decisions/web-2b-panel-peserta.md` dan `web-2b-panel-keuangan.md`).

### 22.4 Kunci baru per jalur

#### Checkout, kuitansi, dan kasus pembayaran peserta (`copy/id.ts`, t(), blok `2b:checkout`)

| Kunci | Teks |
|---|---|
| checkout.terms.before | Saya sudah membaca  |
| checkout.terms.link | Syarat dan Ketentuan |
| checkout.terms.after |  dan memahami bahwa tiket yang sudah dibayar tidak dapat di-refund. |
| checkout.terms.policy | Tiga pengecualian (pembayaran ganda, bayar setelah kuota penuh, event dibatalkan) dicatat sistem dan diputuskan panitia. Rinciannya ada di |
| checkout.terms.policyLink | Kebijakan Refund |
| checkout.terms.required | Centang persetujuan ini untuk melanjutkan. |
| checkout.newTab | (tab baru) |
| checkout.phone.label | Nomor HP |
| checkout.phone.help | Contoh: 0812 3456 7890 atau +62 812 3456 7890. Metode ini mewajibkan nomor HP. Nomor hanya diteruskan ke Tripay untuk pembayaran ini dan tidak kami simpan. |
| checkout.phone.required | Isi nomor HP untuk metode pembayaran ini. |
| checkout.phone.invalid | Nomor HP tidak valid. Gunakan format 08xx atau +62 dengan 9 sampai 13 digit. |
| checkout.totalPending | Menghitung total… |
| checkout.totalPendingHelp | Biaya layanan sedang dihitung. Total bayar muncul otomatis dalam beberapa saat. |
| checkout.err.keyReused | Permintaan sebelumnya tidak bisa dipakai ulang. Tekan Buat kode pembayaran sekali lagi untuk mencoba dengan permintaan baru. |
| checkout.err.attemptsExceeded | Anda sudah mencapai batas pembuatan kode bayar untuk pendaftaran ini. |
| checkout.err.attemptsExceeded.next | Selesaikan pembayaran dengan kode yang masih aktif. Bila kode itu kedaluwarsa, Anda bisa mendaftar ulang selama kuota masih tersedia. |
| checkout.err.windowShort | Sisa waktu pembayaran tidak cukup untuk metode ini. |
| checkout.err.windowShort.next | Pilih metode yang lebih cepat, misalnya QRIS. |
| checkout.err.windowEnded | Batas waktu pembayaran pendaftaran ini sudah habis. |
| checkout.err.windowEnded.next | Selesaikan kode bayar yang masih aktif, atau batalkan pendaftaran lalu daftar ulang bila kuota masih tersedia. |
| checkout.err.underReview | Pembayaran Anda sebelumnya sedang diperiksa panitia. |
| checkout.err.underReview.next | Jangan membayar lagi. Panitia akan menghubungi Anda setelah pemeriksaan selesai. |
| checkout.err.terms | Versi Syarat dan Ketentuan sudah diperbarui. |
| checkout.err.terms.next | Muat ulang halaman, baca Syarat dan Ketentuan terbaru, lalu centang persetujuan lagi. |
| checkout.err.busy | Layanan pembayaran sedang sibuk. Coba lagi dalam 30 detik. |
| checkout.backToActive | Kembali ke kode pembayaran aktif |
| checkout.reload | Muat ulang halaman |
| checkout.review.title | Pembayaran sedang diperiksa panitia |
| checkout.review.badge | Sedang diperiksa |
| checkout.review.body | Kami menerima laporan pembayaran untuk pendaftaran ini dan panitia sedang memastikannya. Anda tidak perlu membayar lagi. |
| checkout.review.next | Halaman ini diperbarui otomatis. Bila ada pertanyaan, hubungi panitia dan sebutkan referensi pembayaran di bawah. |
| checkout.refund.heading | Kasus pembayaran |
| checkout.refund.duplicateTitle | Kami menerima dua pembayaran |
| checkout.refund.caseTitle | Kasus pembayaran: {alasan} |
| checkout.refund.pending.badge | Sedang ditinjau panitia |
| checkout.refund.pending.body | Panitia sedang meninjau pembayaran ini dan akan memutuskan apakah dananya dikembalikan. Panitia akan menghubungi Anda. |
| checkout.refund.completed.badge | Dana dikembalikan |
| checkout.refund.completed.body | Dana {jumlah} dikembalikan pada {tanggal}. |
| checkout.refund.completed.bodyNoDate | Dana {jumlah} sudah dikembalikan. |
| checkout.refund.declined.badge | Tidak dikembalikan |
| checkout.refund.declined.body | Panitia memutuskan dana tidak dikembalikan. |
| checkout.refund.declined.reason | Alasan panitia: {alasan} |
| checkout.refund.declined.contact | Hubungi panitia bila Anda memerlukan penjelasan. |
| checkout.refund.amount | Nominal {jumlah}. |
| checkout.refund.total | Total dibayar {total}, termasuk biaya layanan. |
| checkout.refund.reference | Referensi pembayaran |
| checkout.refund.policy | Baca Kebijakan Refund |
| checkout.refund.reason.manual | Keputusan panitia |
| checkout.refund.reason.provider_refund | Pengembalian dari penyedia pembayaran |
| checkout.refund.reason.other | Pengecualian kebijakan |
| checkout.receipt.link | Lihat kuitansi |
| checkout.receipt.heading | Bukti pembayaran |
| checkout.receipt.body | Pembayaran Anda sudah lunas. Kuitansi bisa dicetak atau disimpan sebagai PDF. |
| checkout.receipt.bodyRefund | Dana pembayaran ini sudah dikembalikan. Kuitansi tetap bisa dicetak sebagai catatan. |
| checkout.refund.unknown.badge | Sedang diproses panitia |
| checkout.refund.unknown.body | Hubungi panitia untuk informasi terbaru tentang kasus ini. |

#### Akun, persetujuan, Turnstile, aktivitas (`copy/id.ts`, t(), blok `2b:akun`)

| Kunci | Teks |
|---|---|
| journey.refund_pending.title | Ditinjau panitia |
| journey.refund_pending.help | Pembayaran Anda tercatat, tetapi tiket tidak dapat diterbitkan. Panitia sedang meninjaunya dan akan menghubungi Anda untuk menyampaikan keputusan. |
| journey.refund_completed.title | Dana dikembalikan |
| journey.refund_completed.help | Panitia mencatat dana {jumlah} sudah dikembalikan pada {tanggal}. Pendaftaran ini tidak aktif lagi. |
| journey.refund_completed.helpNoDate | Panitia mencatat dana Anda sudah dikembalikan. Pendaftaran ini tidak aktif lagi. |
| journey.refund_declined.title | Dana tidak dikembalikan |
| journey.refund_declined.help | Panitia memutuskan dana tidak dikembalikan. Hubungi panitia untuk penjelasan. |
| activity.generic | Aktivitas tercatat |
| activity.refund.created | Kasus pengembalian dana dicatat |
| activity.refund.completed | Dana sudah dikembalikan |
| activity.refund.declined | Panitia memutuskan dana tidak dikembalikan |
| activity.consent.terms_accepted | Syarat dan Ketentuan disetujui |
| auth.inApp.reasonLogin | Masuk dengan Google tidak bisa dilakukan dari peramban di dalam aplikasi ini. |
| auth.inApp.reasonLink | Menautkan akun Google tidak bisa dilakukan dari peramban di dalam aplikasi ini. |
| auth.inApp.stepAndroid | Buka halaman ini di Chrome untuk melanjutkan. |
| auth.inApp.stepIos | Salin tautan, lalu tempel di Safari. |
| auth.inApp.stepOther | Salin tautan, lalu buka di Chrome atau Safari. |
| auth.inApp.openChrome | Buka di Chrome |
| auth.turnstile.label | Verifikasi keamanan |
| auth.turnstile.loading | Memuat verifikasi keamanan. |
| auth.turnstile.required | Selesaikan verifikasi keamanan dulu. |
| auth.turnstile.loadFailed | Verifikasi keamanan gagal dimuat. Periksa koneksi Anda, lalu muat ulang halaman. |
| auth.turnstile.failed | Verifikasi keamanan gagal atau sudah kedaluwarsa. Ulangi verifikasi lalu kirim kembali. |
| auth.rateLimited | Terlalu banyak permintaan dari jaringan Anda. Coba lagi dalam {n} menit. |
| auth.rateLimited.button | Coba lagi dalam {n} menit |

#### Halaman publik dan tiket (`copy/id.ts`, t(), blok `2b:publik`)

| Kunci | Teks |
|---|---|
| pub.newTab | (tab baru) |
| pub.contact.title | Kontak panitia |
| pub.contact.lead | Tanyakan hal seputar event ini langsung kepada panitia. |
| pub.contact.whatsapp | Chat WhatsApp |
| pub.contact.email | Kirim email |
| pub.contact.group | Gabung grup peserta |
| pub.share.btn | Bagikan |
| pub.share.label | Bagikan event {judul} |
| pub.share.text | {judul}: {waktu} |
| pub.share.textVenue | {judul}: {waktu} di {tempat} |
| pub.share.copied | Tautan event disalin. |
| pub.share.failed | Tautan tidak bisa disalin otomatis. Salin dari bilah alamat browser. |
| pub.cancelled.title | Event dibatalkan penyelenggara |
| pub.cancelled.when | Dibatalkan pada {tanggal_jam}. |
| pub.cancelled.reason | Alasan dari panitia |
| pub.cancelled.help | Pendaftaran ditutup. Bila Anda sudah membayar, pembayaran Anda dicatat sebagai pengecualian dan panitia akan menghubungi Anda untuk penanganannya. |
| pub.cancelled.seeRegistration | Lihat status pendaftaran Anda |
| pub.poster.open | Buka poster ukuran penuh |
| pub.consent.requiredNoDate | Saya menyetujui pemrosesan data pribadi saya untuk keperluan di atas sesuai Pemberitahuan Privasi versi {versi}. |
| pub.consent.title | Lengkapi persetujuan dulu |
| pub.consent.body | Sebelum mendaftar, setujui Pemberitahuan Privasi versi terbaru di akun Anda. Setelah selesai, Anda kembali ke halaman event ini. |
| pub.consent.bodyAdult | Sebelum mendaftar, setujui Pemberitahuan Privasi versi terbaru dan nyatakan bahwa Anda berusia minimal 18 tahun atau sudah menikah. Setelah selesai, Anda kembali ke halaman event ini. |
| pub.consent.cta | Lengkapi persetujuan |
| pub.ticket.save | Simpan tiket |
| pub.ticket.saveLabel | Simpan tiket {judul} sebagai gambar |
| pub.ticket.saving | Menyiapkan gambar |
| pub.ticket.saved | Gambar tiket tersimpan. Buka dari folder unduhan saat hari-H. |
| pub.ticket.saveFailed | Gambar tiket gagal dibuat. Coba lagi atau pakai Cetak. |
| pub.ticket.print | Cetak |
| pub.ticket.printLabel | Cetak tiket {judul} |
| pub.ticket.saveHint | Simpan tiket sebelum hari-H agar tetap bisa ditunjukkan saat sinyal lemah. |
| pub.ticket.imageFooter | Tunjukkan kode QR ini kepada panitia di gerbang. |

#### Navigasi kasus refund (`copy/id.ts`, t(), blok `2b:panel-keuangan-nav`)

| Kunci | Teks |
|---|---|
| nav.panel.refundCases | Kasus refund |

#### Admin (`copy/id.ts`, t(), blok `2b:admin`)

| Kunci | Teks |
|---|---|
| nav.admin.dsr | Hak subjek data |
| nav.admin.paymentReview | Tinjauan pembayaran |
| nav.admin.reconcile | Rekonsiliasi |
| admin.nav.dsrCount | {n} permintaan terbuka |
| admin.nav.dsrOverdue | {n} terbuka, {m} lewat tenggat |
| admin.requiresGoogle.title | Akses admin memerlukan masuk dengan Google |
| admin.requiresGoogle.body | Email Anda terdaftar sebagai admin, tetapi akses admin hanya aktif saat Anda masuk dengan Google. Keluar, lalu masuk lagi dengan Google memakai email yang sama. |
| admin.requiresGoogle.logout | Keluar dari sesi ini |
| admin.health.name.privacy_notice | Pemberitahuan privasi |
| admin.health.name.payment_mode | Mode pembayaran |
| admin.health.name.email | Mode email |
| admin.health.name.payment_review | Tinjauan pembayaran |
| admin.health.openReview | Lihat tinjauan pembayaran |
| admin.emails.status.deferred | Ditunda (kuota) |
| admin.emails.status.sending | Sedang dikirim |
| admin.emails.warnings | Peringatan email |
| admin.emails.warningCount | {n} email |
| admin.emails.breakdown | Rincian per alasan |
| admin.emails.col.status | Status |
| admin.emails.col.label | Keterangan |
| admin.emails.col.reason | Kode alasan |
| admin.emails.col.count | Jumlah |
| admin.flows.blocked | {n} tertahan konfigurasi |
| admin.queue.label.notifications-auth | Notifikasi akun (OTP) |
| admin.queue.label.notifications | Notifikasi |
| admin.queue.label.ticketing | Penerbitan tiket |
| admin.queue.label.absensi-sync | Sinkron ke gerbang absensi |
| admin.queue.label.certificates | Penerbitan sertifikat |
| admin.dsr.title | Hak subjek data |
| admin.dsr.lead | Permintaan subjek data (UU PDP) yang masuk di luar fitur mandiri, misalnya lewat email. Tenggat penanganan 3 x 24 jam sejak diterima. |
| admin.dsr.add | Catat permintaan |
| admin.dsr.filter.status | Status |
| admin.dsr.filter.open | Terbuka (diterima dan diproses) |
| admin.dsr.filter.all | Semua status |
| admin.dsr.summary.open | {n} terbuka |
| admin.dsr.summary.overdue | {n} lewat tenggat |
| admin.dsr.summary.onTime | Tidak ada yang lewat tenggat |
| admin.dsr.col.subject | Subjek |
| admin.dsr.col.kind | Jenis |
| admin.dsr.col.status | Status |
| admin.dsr.col.received | Diterima |
| admin.dsr.col.due | Tenggat |
| admin.dsr.col.action | Tindakan |
| admin.dsr.open | Buka |
| admin.dsr.openLabel | Buka permintaan {subjek} |
| admin.dsr.subjectErased | Akun terhapus |
| admin.dsr.empty | Belum ada permintaan hak subjek yang tercatat. |
| admin.dsr.emptyOpen | Tidak ada permintaan yang masih terbuka. |
| admin.dsr.kind.access | Akses atau salinan data |
| admin.dsr.kind.rectification | Pembetulan data |
| admin.dsr.kind.erasure | Penghapusan data |
| admin.dsr.kind.restriction | Pembatasan pemrosesan |
| admin.dsr.kind.consent_withdrawal | Penarikan persetujuan |
| admin.dsr.kind.objection | Keberatan |
| admin.dsr.kind.other | Lainnya |
| admin.dsr.status.received | Diterima |
| admin.dsr.status.in_progress | Diproses |
| admin.dsr.status.completed | Selesai |
| admin.dsr.status.rejected | Ditolak |
| admin.dsr.due.left | Sisa {waktu} |
| admin.dsr.due.overdue | Lewat {waktu} |
| admin.dsr.dur.days | {d} hari {h} jam |
| admin.dsr.dur.hours | {h} jam {m} menit |
| admin.dsr.dur.minutes | {m} menit |
| admin.dsr.form.subjectBy | Cari subjek lewat |
| admin.dsr.form.byEmail | Email |
| admin.dsr.form.byId | ID pengguna |
| admin.dsr.form.email | Email subjek |
| admin.dsr.form.emailHelp | Email akun subjek yang terdaftar. |
| admin.dsr.form.userId | ID pengguna subjek |
| admin.dsr.form.userIdHelp | UUID akun, misalnya untuk akun yang emailnya sudah berubah. |
| admin.dsr.form.kind | Jenis permintaan |
| admin.dsr.form.receivedAt | Waktu diterima (WIB) |
| admin.dsr.form.receivedAtHelp | Kosongkan bila permintaan diterima sekarang. Paling lama 90 hari lalu. Tenggat dihitung 72 jam dari waktu ini. |
| admin.dsr.form.note | Catatan |
| admin.dsr.form.noteHelp | Jangan tulis data pribadi yang tidak perlu. Maksimal 1000 karakter. Catatan tidak disalin ke audit. |
| admin.dsr.val.email | Masukkan email yang valid, misalnya nama@contoh.ac.id. |
| admin.dsr.val.userId | ID pengguna harus berformat UUID. |
| admin.dsr.val.receivedFuture | Waktu diterima tidak boleh di masa depan. |
| admin.dsr.val.receivedOld | Waktu diterima paling lama 90 hari lalu. |
| admin.dsr.val.note | Catatan maksimal 1000 karakter. |
| admin.dsr.val.rejectNote | Tulis alasan penolakan di catatan. |
| admin.dsr.created | Permintaan dicatat. Tenggat {tanggal}. |
| admin.dsr.detail.title | Permintaan hak subjek |
| admin.dsr.back | Kembali ke daftar permintaan |
| admin.dsr.detail.subject | Subjek |
| admin.dsr.detail.email | Email |
| admin.dsr.detail.userId | ID pengguna |
| admin.dsr.detail.handledBy | Ditangani oleh |
| admin.dsr.detail.resolvedAt | Diselesaikan |
| admin.dsr.detail.createdAt | Dicatat |
| admin.dsr.detail.note | Catatan |
| admin.dsr.detail.noNote | Tidak ada catatan. |
| admin.dsr.update.title | Ubah status |
| admin.dsr.update.status | Status |
| admin.dsr.update.note | Catatan |
| admin.dsr.update.noteHelp | Wajib berisi alasan bila status Ditolak. Kosongkan untuk menghapus catatan. Jangan tulis data pribadi yang tidak perlu. |
| admin.dsr.update.save | Simpan perubahan |
| admin.dsr.updated | Permintaan diperbarui. |
| admin.dsr.closedInfo | Permintaan ini sudah {status} sehingga tidak bisa diubah lagi. |
| admin.dsr.export.title | Ekspor data subjek |
| admin.dsr.export.body | Unduh salinan data pribadi subjek dalam format JSON, sama dengan ekspor mandiri di Profil. Unduhan dicatat di audit atas nama Anda dan muncul di aktivitas subjek. |
| admin.dsr.export.btn | Unduh data subjek (JSON) |
| admin.dsr.exported | Data subjek diunduh: {berkas} |
| admin.dsr.erase.title | Hapus akun subjek |
| admin.dsr.erase.body | Menghapus akun dan menganonimkan data pribadi subjek secara permanen, sama dengan hapus akun mandiri. Permintaan ini otomatis ditandai Selesai. |
| admin.dsr.erase.btn | Hapus akun subjek |
| admin.dsr.erase.confirmTitle | Hapus akun {nama} secara permanen? |
| admin.dsr.erase.confirmBody | Data pribadi subjek dianonimkan dan tidak bisa dipulihkan. Ketik HAPUS untuk melanjutkan. |
| admin.dsr.erase.confirmLabel | Ketik HAPUS |
| admin.dsr.erase.confirm | Hapus permanen |
| admin.dsr.erased | Akun subjek dihapus dan permintaan ditandai selesai. |
| admin.dsr.erase.onlyErasure | Penghapusan akun hanya tersedia untuk permintaan berjenis Penghapusan data. |
| admin.dsr.actions.closed | Ekspor dan penghapusan hanya tersedia untuk permintaan yang masih terbuka. |
| admin.dsr.actions.gone | Akun subjek sudah tidak ada, jadi tidak ada data yang bisa diekspor atau dihapus. |
| admin.err.dsrClosed | Permintaan ini sudah selesai atau ditolak sehingga tidak bisa diubah. Muat ulang halaman. |
| admin.err.dsrKind | Penghapusan akun hanya untuk permintaan berjenis Penghapusan data. |
| admin.err.subjectUnavailable | Akun subjek sudah tidak ada, jadi tidak ada data yang bisa diproses. |
| admin.err.subjectNotFound | Akun subjek tidak ditemukan. Periksa email atau ID pengguna. Bila memang tidak ada akun, tidak ada data yang perlu diproses. |
| admin.err.reconcileRunning | Rekonsiliasi lain sedang berjalan. Tunggu beberapa menit lalu muat ulang daftar. |
| admin.err.dsrPayment | Subjek masih punya pembayaran yang berjalan. Tunggu hingga selesai atau kedaluwarsa, lalu ulangi. |
| admin.err.alreadyErased | Akun subjek sudah dihapus. Tandai permintaan ini Selesai bila sudah ditindaklanjuti. |
| admin.err.transition | Perubahan status tidak valid. Muat ulang halaman lalu coba lagi. |
| admin.reviews.title | Tinjauan pembayaran |
| admin.reviews.lead | Pembayaran dari semua penyelenggara yang ditandai perlu ditinjau, misalnya selisih nominal atau status Tripay yang belum pasti. Keputusan diambil panitia di panel penyelenggara. |
| admin.reviews.filter.org | Penyelenggara |
| admin.reviews.filter.orgAll | Semua penyelenggara |
| admin.reviews.filter.state | Keadaan |
| admin.reviews.state.open | Menunggu keputusan |
| admin.reviews.state.resolved | Sudah diputuskan |
| admin.reviews.filter.event | ID event |
| admin.reviews.filter.eventHelp | Opsional. UUID event untuk mempersempit daftar. |
| admin.reviews.val.eventId | ID event harus berformat UUID. |
| admin.reviews.total | {n} pembayaran |
| admin.reviews.col.payment | Peserta |
| admin.reviews.col.org | Penyelenggara dan event |
| admin.reviews.col.amount | Nominal |
| admin.reviews.col.reason | Alasan |
| admin.reviews.col.status | Status Tripay |
| admin.reviews.col.flagged | Ditandai |
| admin.reviews.col.action | Tindakan |
| admin.reviews.open | Buka di panel |
| admin.reviews.openLabel | Buka tinjauan {org} di panel |
| admin.reviews.sandbox | Sandbox |
| admin.reviews.waiting | Menunggu keputusan |
| admin.reviews.empty | Tidak ada pembayaran yang menunggu keputusan. |
| admin.reviews.emptyResolved | Belum ada tinjauan yang sudah diputuskan. |
| admin.recon.title | Rekonsiliasi Tripay |
| admin.recon.lead | Pencocokan transaksi lunas di Tripay dengan catatan sistem, otomatis setiap hari. Selisih yang aman diterapkan otomatis, sisanya ditandai untuk ditinjau panitia. |
| admin.recon.run | Jalankan rekonsiliasi sekarang |
| admin.recon.days | Rentang hari ke belakang |
| admin.recon.daysHelp | 1 sampai 14 hari. |
| admin.recon.daysHint | 1 sampai 14 hari. Kosongkan untuk memakai bawaan server. |
| admin.recon.started | Rekonsiliasi dimulai untuk {n} hari terakhir. Hasilnya muncul di daftar dalam beberapa saat. |
| admin.recon.unavailable | Pembayaran online belum dikonfigurasi, jadi rekonsiliasi belum bisa dijalankan. |
| admin.recon.empty | Belum ada laporan rekonsiliasi. |
| admin.recon.history | Laporan terbaru |
| admin.recon.status.ok | Cocok |
| admin.recon.status.differences | Ada selisih |
| admin.recon.status.partial | Sebagian |
| admin.recon.status.failed | Gagal |
| admin.recon.window | {dari} sampai {sampai} |
| admin.recon.source.schedule | Terjadwal |
| admin.recon.source.manual | Dijalankan admin |
| admin.recon.mode.sandbox | Mode sandbox |
| admin.recon.mode.production | Mode produksi |
| admin.recon.finished | Selesai {waktu} |
| admin.recon.sum.provider_paid | Lunas di Tripay |
| admin.recon.sum.local_paid | Lunas di sistem |
| admin.recon.sum.matched | Cocok |
| admin.recon.sum.differences | Selisih |
| admin.recon.sum.applied | Diterapkan otomatis |
| admin.recon.sum.flagged | Ditandai ditinjau |
| admin.recon.truncated | Daftar Tripay tidak terbaca sampai ujung rentang. Jalankan ulang dengan rentang lebih pendek. |
| admin.recon.itemsTruncated | Rincian dipotong, hanya sebagian yang ditampilkan. |
| admin.recon.partial.title | Sebagian transaksi tidak dicek penuh |
| admin.recon.partial.unverified | {n} transaksi belum dicek (batas per putaran) |
| admin.recon.partial.verifyErrors | {n} cek detail gagal |
| admin.recon.partial.undecodable | {n} transaksi tidak terbaca |
| admin.recon.partial.otherMode | {n} dari mode Tripay lain, tidak dicek |
| admin.health.openRecon | Lihat rekonsiliasi |
| admin.recon.error | Galat: {pesan} |
| admin.recon.items | Rincian ({n}) |
| admin.recon.noItems | Tidak ada selisih atau catatan. |
| admin.recon.col.kind | Jenis |
| admin.recon.col.action | Tindak lanjut |
| admin.recon.col.ref | Referensi |
| admin.recon.col.detail | Keterangan |
| admin.recon.severity.difference | Selisih |
| admin.recon.severity.info | Catatan |
| admin.recon.action.applied | Diterapkan |
| admin.recon.action.flagged | Ditandai |
| admin.recon.action.held | Ditahan |
| admin.recon.action.reported | Dilaporkan |

#### Checkout, kuitansi, dan kasus pembayaran peserta (`pages/app/copy.ts`, at(), blok `2b:checkout`)

| Kunci | Teks |
|---|---|
| kuitansi.print | Cetak atau simpan PDF |
| kuitansi.printHelp | Pilih Simpan sebagai PDF di jendela cetak untuk menyimpan berkasnya. |
| kuitansi.back | Kembali ke pendaftaran |
| kuitansi.toApp | Ke Pendaftaran saya |
| kuitansi.number | Nomor kuitansi |
| kuitansi.issuedBy | Penyelenggara |
| kuitansi.event | Event |
| kuitansi.venue | Tempat |
| kuitansi.schedule | Waktu event |
| kuitansi.participant | Nama peserta |
| kuitansi.price | Harga tiket |
| kuitansi.fee | Biaya layanan |
| kuitansi.total | Total dibayar |
| kuitansi.method | Metode pembayaran |
| kuitansi.source | Sumber pembayaran |
| kuitansi.reference | Referensi pembayaran |
| kuitansi.providerRef | Referensi Tripay |
| kuitansi.paidAt | Waktu bayar |
| kuitansi.notRecorded | Belum tercatat |
| kuitansi.issuedAt | Kuitansi dibuat {waktu}. |
| kuitansi.status | Status |
| kuitansi.refund.title | Pengecualian pengembalian dana |
| kuitansi.refund.reason | Alasan |
| kuitansi.refund.amount | Nominal |
| kuitansi.refund.decidedAt | Diputuskan |
| kuitansi.notProof | Bukan bukti pembayaran sah |
| kuitansi.notAvailable.title | Kuitansi belum tersedia |
| kuitansi.notAvailable.body | Kuitansi hanya tersedia untuk pembayaran yang sudah lunas. Selesaikan pembayaran dulu, lalu buka halaman ini lagi. |
| kuitansi.notFound | Pembayaran tidak ditemukan atau bukan milik akun Anda. |

#### Akun, persetujuan, Turnstile, aktivitas (`pages/app/copy.ts`, at(), blok `2b:akun`)

| Kunci | Teks |
|---|---|
| consentGate.title | Persetujuan privasi |
| consentGate.lead | Sebelum melanjutkan, baca ringkasan cara kami memproses data Anda, lalu berikan persetujuan. |
| consentGate.summaryTitle | Ringkasan Pemberitahuan Privasi |
| consentGate.version | Versi {versi} |
| consentGate.summary1 | {pengendali} memproses nama, email, dan NPM (bila diisi) untuk mengelola akun, pendaftaran, pembayaran, tiket, kehadiran, dan sertifikat. |
| consentGate.summary2 | Data dibagikan seperlunya kepada Tripay (pembayaran), mitra absensi (validasi tiket, tanpa nama dan email), dan layanan email kami. |
| consentGate.summary3 | Anda bisa mengunduh atau menghapus data dan menarik persetujuan kapan saja dari halaman Profil. |
| consentGate.readFull | Baca Pemberitahuan Privasi lengkap |
| consentGate.legend | Persetujuan Anda |
| consentGate.privacy | Saya menyetujui Pemberitahuan Privasi versi {versi}. |
| consentGate.submit | Setujui dan lanjutkan |
| consentGate.errAdult | Konfirmasi usia diperlukan untuk melanjutkan. |
| consentGate.outdated | Pemberitahuan Privasi baru saja diperbarui ke versi {versi}. Baca versi terbaru, lalu centang ulang persetujuan. |
| consentGate.unknown | Pemberitahuan Privasi belum tersedia. Coba lagi beberapa saat lagi. |
| consentGate.done | Persetujuan Anda tersimpan. |
| consentGate.notRequired | Persetujuan privasi Anda sudah tercatat. |
| consentGate.continue | Lanjutkan |
| consentGate.profileNote | Tidak ingin melanjutkan? Anda tetap bisa keluar atau menghapus akun dari halaman Profil. |
| consentGate.profileLink | Buka Profil |

#### Panel: event, jendela pendaftaran, pembatalan, sertifikat (`copy/panel.ts`, pt(), blok `2b:panel-event`)

| Kunci | Teks |
|---|---|
| event.form.slugLocked | Alamat halaman tidak dapat diubah setelah event terbit agar tautan yang sudah dibagikan tetap berfungsi. |
| event.form.priceHelp2 | Isi 0 untuk event gratis. Event berbayar minimal Rp1.000. |
| event.form.priceMin | Harga harus Rp0 (gratis) atau minimal Rp1.000. |
| event.form.priceNoVa | Di bawah Rp10.000 kanal Virtual Account tidak tersedia. Peserta membayar lewat kanal lain seperti QRIS atau e-wallet. |
| event.form.checkFields | Periksa kembali isian yang ditandai. |
| event.window.legend | Jendela pendaftaran |
| event.window.opens | Pendaftaran dibuka |
| event.window.closes | Pendaftaran ditutup |
| event.window.opensHelp | Waktu dalam WIB. Kosongkan agar pendaftaran dibuka begitu event terbit. |
| event.window.closesHelp | Waktu dalam WIB. Kosongkan agar pendaftaran ditutup saat event selesai. |
| event.window.closeAfterOpen | Penutupan pendaftaran harus setelah pembukaan. |
| event.window.closeBeforeEnd | Pendaftaran harus ditutup paling lambat saat event selesai. |
| event.window.label | Pendaftaran |
| event.window.draft | Dibuka setelah event terbit |
| event.window.inactive | Tidak menerima pendaftaran |
| event.window.notYet | Belum dibuka, dibuka {waktu} |
| event.window.open | Dibuka sampai {waktu} |
| event.window.full | Kuota penuh |
| event.window.closed | Ditutup {waktu} |
| event.window.closeNow | Tutup pendaftaran sekarang |
| event.window.closeNow.title | Tutup pendaftaran sekarang? |
| event.window.closeNow.body | Peserta baru tidak bisa mendaftar lagi. Pendaftaran yang sudah ada tidak berubah. Anda bisa membukanya lagi dengan mengubah waktu penutupan di form event. |
| event.window.closedNow | Pendaftaran ditutup. |
| event.contact.legend | Kontak panitia |
| event.contact.note | Kontak ini tampil publik di halaman event. Kosongkan untuk memakai kontak organisasi. |
| event.contact.resolved | Kontak panitia |
| event.contact.none | Belum ada kontak |
| contact.name | Nama narahubung |
| contact.whatsapp | Nomor WhatsApp |
| contact.whatsappHelp | Nomor seluler Indonesia, misalnya 0812 3456 7890 atau +62 812 3456 7890. |
| contact.email | Email narahubung |
| contact.groupLink | Tautan grup |
| contact.groupLinkHelp | Alamat lengkap yang diawali https://, misalnya tautan grup WhatsApp atau Telegram. |
| contact.val.name | Nama narahubung 2 sampai 80 karakter. |
| contact.val.whatsapp | Nomor WhatsApp harus nomor seluler Indonesia, misalnya 0812 3456 7890 atau +62 812 3456 7890. |
| contact.val.email | Alamat email narahubung tidak valid. |
| contact.val.groupLink | Tautan grup harus alamat lengkap yang diawali https://, maksimal 300 karakter. |
| contact.preview.title | Pratinjau kontak di halaman publik |
| contact.preview.fromEvent | Narahubung dari isian event ini. |
| contact.preview.fromOrg | Narahubung dari pengaturan organisasi. |
| contact.preview.groupFromOrg | Tautan grup dari pengaturan organisasi. |
| contact.preview.none | Belum ada kontak. Halaman event tidak menampilkan bagian kontak. |
| orgSettings.lead | Kontak penyelenggara tampil di halaman setiap event yang tidak mengisi kontak sendiri. |
| orgSettings.contact.title | Kontak penyelenggara |
| orgSettings.contact.body | Semua isian disimpan bersamaan. Kosongkan isian untuk menghapusnya. |
| orgSettings.updatedAt | Terakhir diubah {waktu} |
| orgSettings.neverUpdated | Belum pernah diubah |
| orgSettings.save | Simpan kontak |
| orgSettings.saved | Kontak penyelenggara disimpan. |
| event.warn.title | Tersimpan, dengan catatan |
| event.warn.lead | Perubahan sudah tersimpan. Periksa catatan berikut. |
| event.warn.dismiss | Tutup catatan |
| event.warn.other | Catatan |
| event.warn.PRICE_NO_VIRTUAL_ACCOUNT | Virtual Account tidak tersedia |
| event.warn.PRICE_BELOW_MINIMUM | Harga belum bisa dibayar |
| event.warn.TICKET_WINDOWS_RESYNC | Tiket peserta disinkron ulang |
| event.warn.GATE_DEVICES_EXPIRE_EARLY | Perangkat gerbang perlu dipasang ulang |
| event.warn.GATE_DEVICES_UNCHECKED | Perangkat gerbang belum diperiksa |
| event.poster.title | Poster |
| event.poster.help | JPEG atau PNG, maksimal 2 MB, minimal 300 × 300 piksel, disarankan potret 1080 × 1350. Metadata foto seperti lokasi GPS dihapus otomatis. Poster tampil publik setelah event dipublikasikan. |
| event.poster.none | Belum ada poster |
| event.poster.choose | Pilih berkas poster |
| event.poster.replaceChoose | Pilih poster pengganti |
| event.poster.upload | Unggah poster |
| event.poster.uploading | Mengunggah poster |
| event.poster.cancelSelect | Batal pilih |
| event.poster.selected | Berkas terpilih: {nama} ({ukuran}) |
| event.poster.selectedAlt | Pratinjau berkas poster yang dipilih |
| event.poster.alt | Poster {event} |
| event.poster.dims | {w} × {h} piksel, {ukuran} |
| event.poster.loadFailed | Poster gagal dimuat. Muat ulang halaman untuk mencoba lagi. |
| event.poster.locked | Event sudah ditutup atau dibatalkan, jadi poster tidak bisa diganti. Anda masih bisa menghapusnya. |
| event.poster.remove | Hapus poster |
| event.poster.remove.title | Hapus poster? |
| event.poster.remove.body | Poster hilang dari panel dan halaman publik. Anda bisa mengunggah poster baru kapan saja. |
| event.poster.uploaded | Poster disimpan. |
| event.poster.removed | Poster dihapus. |
| event.poster.tooBig | Ukuran poster maksimal 2 MB. |
| event.poster.format | Format poster harus JPEG atau PNG. |
| event.poster.empty | Pilih berkas poster terlebih dahulu. |
| event.close.early.title | Event belum selesai |
| event.close.early.fallback | Event dijadwalkan selesai {waktu}. Menutup sekarang berarti penutupan lebih awal. |
| event.close.early.confirm | Saya mengerti perangkat gerbang langsung dicabut dan sertifikat hanya untuk yang sudah hadir. |
| event.close.early.required | Centang konfirmasi ini untuk menutup event lebih awal. |
| event.close.notStarted | Event belum dimulai sehingga belum dapat ditutup. |
| event.close.startsAt | Event dimulai {waktu}. |
| event.cancel2.hint | Pembatalan memberi tahu peserta lewat email beserta alasannya dan tidak dapat diurungkan. |
| event.cancel2.lead | Pembatalan tidak dapat diurungkan. Peserta diberi tahu lewat email beserta alasan yang Anda tulis. |
| event.cancel2.impact | Dampak pembatalan |
| event.cancel2.confirmed | {n} peserta terkonfirmasi |
| event.cancel2.pending | {n} pendaftar menunggu pembayaran |
| event.cancel2.tickets | {n} tiket aktif dibatalkan |
| event.cancel2.attempts | {n} kode bayar masih berlaku di Tripay; bila tetap dibayar, dicatat sebagai pengecualian refund |
| event.cancel2.paid | {n} pembayaran lunas, total {jumlah} |
| event.cancel2.attended | {n} peserta sudah tercatat hadir |
| event.cancel2.refundTitle | Tiket berbayar tidak dapat di-refund |
| event.cancel2.refundNote | Pembayaran lunas dicatat sistem sebagai pengecualian (event dibatalkan) dan muncul di halaman {halaman}. Panitia memutuskan setiap kasus: dana dikembalikan di luar sistem atau tidak, beserta alasannya. |
| event.cancel2.reason | Alasan pembatalan |
| event.cancel2.reasonHelp | Ditampilkan kepada peserta di halaman event dan email pemberitahuan. |
| event.cancel2.reasonCount | {n} dari 500 karakter. |
| event.cancel2.reasonInvalid | Alasan pembatalan wajib diisi, 5 sampai 500 karakter. |
| event.cancel2.attendedConfirm | Saya mengerti {n} peserta yang sudah hadir tidak akan menerima sertifikat. |
| event.cancel2.attendedRequired | Centang konfirmasi ini untuk melanjutkan. |
| event.cancel2.cannot | Event ini tidak dapat dibatalkan. |
| event.cancel2.submit | Batalkan event |
| event.cancel2.toast | Event dibatalkan. {n} pendaftaran ikut dibatalkan. |
| event.cancel2.done.title | Event dibatalkan |
| event.cancel2.done.regs | {n} pendaftaran dibatalkan: {c} terkonfirmasi dan {p} menunggu pembayaran. |
| event.cancel2.done.tickets | {n} tiket dibatalkan. |
| event.cancel2.done.refundsTitle | Pengecualian menunggu keputusan panitia |
| event.cancel2.done.refunds | {n} pembayaran ({jumlah}) dicatat sebagai pengecualian. Putuskan setiap kasus: dana dikembalikan di luar sistem atau tidak, beserta alasannya. |
| event.cancel2.done.link | Buka {halaman} |
| event.cancel2.done.noRefunds | Tidak ada pembayaran yang perlu diputuskan. |
| event.cancelledInfo | Event dibatalkan {waktu} |
| event.cancelledReason | Alasan: {alasan} |
| certs.lead | Sertifikat terbit otomatis untuk peserta yang hadir saat event ditutup. Perbaiki nama yang salah lalu terbitkan ulang; nomor seri dan tautan verifikasi tetap sama. |
| certs.tabs | Saring sertifikat |
| certs.tab.all | Semua ({n}) |
| certs.tab.allPlain | Semua |
| certs.tab.needsCheck | Nama perlu dicek ({n}) |
| certs.tab.needsCheckPlain | Nama perlu dicek |
| certs.search | Cari nama di sertifikat atau nama akun |
| certs.searchBtn | Cari |
| certs.empty | Belum ada sertifikat. Sertifikat terbit setelah event ditutup. |
| certs.emptyNeeds | Tidak ada nama yang perlu dicek. |
| certs.emptySearch | Tidak ada sertifikat yang cocok dengan pencarian. |
| certs.col.name | Nama di sertifikat |
| certs.col.account | Nama akun |
| certs.col.serial | Nomor seri |
| certs.col.status | Status |
| certs.col.version | Versi |
| certs.col.issued | Terbit |
| certs.col.actions | Aksi |
| certs.needsCheck | Perlu dicek |
| certs.status.valid | Berlaku |
| certs.status.revoked | Dicabut |
| certs.status.unavailable | Tidak tersedia |
| certs.download | Unduh PDF |
| certs.downloadName | Unduh PDF sertifikat {nama} |
| certs.fix | Perbaiki nama |
| certs.fixLabel | Perbaiki nama {nama} lalu terbitkan ulang |
| certs.reissue | Terbitkan ulang |
| certs.reissueLabel | Terbitkan ulang sertifikat {nama} |
| certs.serialLine | Nomor seri: {serial} |
| certs.fix.title | Perbaiki nama dan terbitkan ulang |
| certs.fix.body | Nama di sertifikat diganti, lalu PDF diterbitkan ulang sebagai versi baru. Nomor seri dan tautan verifikasi tetap sama. |
| certs.fix.name | Nama di sertifikat |
| certs.fix.nameHelp | 3 sampai 80 karakter, tanpa karakter khusus. |
| certs.fix.account | Nama akun peserta: {nama} |
| certs.reissue.title | Terbitkan ulang sertifikat |
| certs.reissue.body | PDF dibuat ulang sebagai versi baru dengan data saat ini. Nomor seri tetap sama. |
| certs.reissue.reason | Alasan penerbitan ulang |
| certs.reason.data_correction | Koreksi data |
| certs.reason.file_corrupt | Berkas rusak |
| certs.reason.other | Lainnya |
| certs.reissued | Sertifikat diterbitkan ulang (versi {v}). |
| certs.nameInvalid | Nama harus 3 sampai 80 karakter. |

#### Panel: peserta, walk-in, ekspor, 360 (`copy/panel.ts`, pt(), blok `2b:panel-peserta`)

| Kunci | Teks |
|---|---|
| pp.search.placeholder | Cari nama, email, atau kode tiket |
| pp.search.label | Cari peserta |
| pp.search.help | Nama atau email boleh sebagian. Kode tiket harus 8 karakter utuh; spasi dan tanda hubung diabaikan. |
| pp.attendance.label | Kehadiran |
| pp.attendance.all | Semua |
| pp.attendance.present | Sudah hadir |
| pp.attendance.none | Belum hadir |
| pp.col.action | Tindakan |
| pp.export.title | Ekspor dan cetak |
| pp.export.body | Ekspor memakai filter status dan kehadiran yang sedang dipilih, urut nama, tanpa email. Setiap ekspor dicatat di audit. |
| pp.export.csv | Unduh CSV |
| pp.export.json | Unduh JSON |
| pp.export.print | Cetak daftar hadir |
| pp.export.hint | Buka di Google Sheets, atau di Excel lewat Data > Dari Teks/CSV. |
| pp.export.done | Berkas ekspor diunduh. |
| pp.export.auditFailed | Ekspor gagal dicatat. Silakan coba lagi. |
| pp.print.title | Daftar hadir |
| pp.print.preview | Pratinjau daftar hadir |
| pp.print.previewBody | Daftar ini berisi peserta lunas sesuai filter kehadiran. Tekan Cetak untuk mencetak atau menyimpan sebagai PDF (A4). |
| pp.print.go | Cetak |
| pp.print.close | Tutup pratinjau |
| pp.print.empty | Tidak ada peserta untuk dicetak dengan filter ini. |
| pp.print.eventTime | {tanggal}, {jam} |
| pp.print.generated | Dibuat {waktu}, {n} peserta. |
| pp.print.col.no | No |
| pp.print.col.name | Nama |
| pp.print.col.npm | NPM |
| pp.print.col.sign | Tanda tangan |
| pp.print.caption | Daftar hadir {judul} |
| pp.manual.open | Catat pembayaran manual |
| pp.manual.title | Catat pembayaran manual |
| pp.manual.body | Gunakan bila panitia menerima uang tunai atau transfer langsung dari {nama}. Pendaftaran langsung terkonfirmasi dan tiket diterbitkan. |
| pp.manual.method | Metode |
| pp.manual.cash | Tunai |
| pp.manual.transfer | Transfer ke panitia |
| pp.manual.proof | Bukti pembayaran |
| pp.manual.proofHelp | Nomor kuitansi atau referensi transfer, 3 sampai 100 karakter. |
| pp.manual.note | Catatan |
| pp.manual.noteHelp | Wajib, maksimal 500 karakter. Catatan tidak masuk audit, jadi jangan tulis data pribadi. |
| pp.manual.submit | Catat pembayaran |
| pp.manual.done | Pembayaran manual dicatat. Pendaftaran terkonfirmasi. |
| pp.manual.doneTitle | Pembayaran tercatat |
| pp.manual.doneBody | {metode} sebesar {jumlah} dicatat {waktu}. |
| pp.manual.superseded | {n} kode bayar Tripay peserta yang masih aktif sudah dibatalkan. Minta peserta tidak membayarnya. |
| pp.manual.val.proof | Isi bukti pembayaran 3 sampai 100 karakter. |
| pp.manual.val.note | Isi catatan, maksimal 500 karakter. |
| pp.method.MANUAL_CASH | Tunai |
| pp.method.MANUAL_TRANSFER | Transfer (manual) |
| pp.receipt.open | Lihat kuitansi |
| pp.email.title | Email ke peserta |
| pp.email.ticket | Email tiket |
| pp.email.certificate | Email sertifikat |
| pp.email.history | Riwayat email ({n}) |
| pp.email.historyEmpty | Belum ada email tercatat untuk pendaftaran ini. |
| pp.email.erased | Data peserta sudah dihapus, riwayat email tidak ditampilkan. |
| pp.email.resendTag | Kirim ulang |
| pp.email.to | Ke {alamat} |
| pp.email.createdAt | Dibuat {waktu} |
| pp.email.sentAt | terkirim {waktu} |
| pp.email.loading | Memuat status email |
| pp.resend.button | Kirim ulang email tiket |
| pp.resend.usage | {used} dari {limit} kali dalam 24 jam |
| pp.resend.nextAt | Bisa dikirim ulang lagi {waktu}. |
| pp.resend.done | Email tiket masuk antrean kirim ulang. Sisa {n} kali dalam 24 jam. |
| pp.resend.doneInline | Masuk antrean. Terpakai {used} kali, sisa {remaining} kali dalam 24 jam. |
| pp.retry.seconds | Coba lagi dalam {n} detik. |
| pp.retry.minutes | Coba lagi dalam {n} menit. |
| pp.err.NO_TICKET | Pendaftaran ini belum punya tiket, jadi belum ada email tiket untuk dikirim ulang. |
| pp.err.PARTICIPANT_ERASED | Data peserta sudah dihapus sehingga email tidak bisa dikirim. |
| pp.err.TICKET_NOT_ACTIVE | Tiket tidak aktif lagi, jadi email tiket tidak dikirim ulang. |
| pp.err.EVENT_NOT_ACTIVE | Event tidak sedang berjalan, jadi email tiket tidak dikirim ulang. |
| pp.err.TICKET_NOT_READY | Tiket belum siap di gerbang. Tunggu beberapa menit lalu coba lagi. |
| pp.err.EMAIL_IN_PROGRESS | Email tiket masih dalam antrean pengiriman. Tunggu hasilnya sebelum mengirim ulang. |
| pp.err.EMAIL_UNDELIVERABLE | Alamat email peserta tidak bisa menerima email. Minta peserta memperbarui emailnya. |
| pp.err.RESEND_LIMIT | Batas kirim ulang tercapai: 3 kali per tiket dalam 24 jam. |
| pp.err.RESEND_TOO_SOON | Kirim ulang terlalu cepat. Beri jeda 2 menit antarpengiriman. |
| pp.err.REGISTRATION_NOT_PENDING | Pendaftaran ini tidak sedang menunggu pembayaran. Muat ulang halaman untuk melihat status terbaru. |
| pp.err.FREE_EVENT | Event ini gratis, tidak perlu mencatat pembayaran. |
| pp.err.EVENT_NOT_OPEN | Event ini tidak lagi menerima pembayaran atau pendaftaran. |
| pp.err.INVALID_METHOD | Pilih metode Tunai atau Transfer. |
| pp.err.PROOF_REQUIRED | Bukti pembayaran wajib diisi: nomor kuitansi atau referensi transfer, 3 sampai 100 karakter. |
| pp.err.NOTE_REQUIRED | Catatan wajib diisi, maksimal 500 karakter. |
| pp.err.EXPORT_TOO_LARGE | Data terlalu besar untuk diekspor sekaligus. Persempit filter lalu coba lagi. |
| pp.walkin.cardTitle | Pendaftaran di tempat |
| pp.walkin.cardBody | Daftarkan peserta yang datang langsung tanpa mendaftar online. Kuota, syarat NPM, dan syarat usia tetap berlaku. |
| pp.walkin.open | Daftarkan peserta di tempat |
| pp.walkin.title | Daftarkan peserta di tempat |
| pp.walkin.intro | Akun dicari lewat email, atau NPM bila email kosong. Email yang belum punya akun dibuatkan akun tamu. |
| pp.walkin.email | Email peserta |
| pp.walkin.emailHelp | Wajib bila NPM kosong dan untuk membuat akun tamu. |
| pp.walkin.npm | NPM |
| pp.walkin.npmHelp | 4 sampai 20 karakter: huruf, angka, titik, atau tanda hubung. |
| pp.walkin.npmRequired | Event ini mewajibkan NPM. Boleh dikosongkan bila akun peserta sudah menyimpan NPM. |
| pp.walkin.fullName | Nama lengkap |
| pp.walkin.fullNameHelp | Wajib bila email belum punya akun. 2 sampai 120 karakter. |
| pp.walkin.certName | Nama di sertifikat |
| pp.walkin.certNameHelp | 3 sampai 80 karakter. Kosongkan untuk memakai nama akun. |
| pp.walkin.adult | Peserta berusia minimal 18 tahun atau sudah menikah |
| pp.walkin.privacy | Saya sudah menunjukkan Pemberitahuan Privasi versi {versi} kepada peserta |
| pp.walkin.privacyLink | Buka Pemberitahuan Privasi (tab baru) |
| pp.walkin.terms | Peserta menyetujui Syarat dan Ketentuan versi {versi}, termasuk tiket tidak dapat di-refund |
| pp.walkin.paymentTitle | Pembayaran {harga} |
| pp.walkin.paymentBody | Event berbayar: catat uang tunai atau transfer yang diterima panitia. |
| pp.walkin.submit | Daftarkan peserta |
| pp.walkin.val.identity | Isi email atau NPM peserta. |
| pp.walkin.val.email | Format email belum benar. |
| pp.walkin.val.npm | NPM 4 sampai 20 karakter: huruf, angka, titik, atau tanda hubung. |
| pp.walkin.val.fullName | Nama lengkap 2 sampai 120 karakter. |
| pp.walkin.val.certName | Nama di sertifikat 3 sampai 80 karakter. |
| pp.walkin.val.privacy | Tunjukkan Pemberitahuan Privasi kepada peserta lalu centang kotak ini. |
| pp.walkin.val.adult | Pastikan usia peserta lalu centang kotak ini. |
| pp.walkin.result.title | Peserta terdaftar |
| pp.walkin.result.confirmedPending | Pendaftaran online peserta yang menunggu pembayaran kini terkonfirmasi lewat pembayaran manual. |
| pp.walkin.result.existing | Memakai akun peserta yang sudah terverifikasi. |
| pp.walkin.result.guest_created | Akun tamu dibuat. Peserta dapat mengaktifkannya lewat Lupa kata sandi dengan email yang sama. |
| pp.walkin.result.guest_existing | Memakai akun tamu dari pendaftaran di tempat sebelumnya. Peserta dapat mengaktifkannya lewat Lupa kata sandi. |
| pp.walkin.result.unknown | Akun peserta sudah disiapkan. |
| pp.walkin.result.name | Nama |
| pp.walkin.result.email | Email |
| pp.walkin.result.payment | Pembayaran |
| pp.walkin.result.next | Langkah berikutnya |
| pp.walkin.result.nextBody | Tiket sedang dibuat. Catat kehadiran lewat Check-in manual di halaman ini, atau pindai kode tiket di gerbang setelah tiket siap. |
| pp.walkin.result.open360 | Lihat 360 peserta |
| pp.walkin.result.again | Daftarkan peserta lain |
| pp.walkin.done | Peserta di tempat terdaftar. |
| pp.err.ACCOUNT_UNVERIFIED | Email ini sudah terdaftar tetapi belum diverifikasi. Minta peserta memverifikasi email lewat tautan di kotak masuknya, atau gunakan email lain. |
| pp.err.ACCOUNT_UNAVAILABLE | Akun dengan email ini tidak dapat dipakai. Gunakan email lain. |
| pp.err.NPM_AMBIGUOUS | Ada lebih dari satu akun dengan NPM ini. Gunakan email peserta. |
| pp.err.ACCOUNT_NOT_FOUND | Akun dengan NPM ini tidak ditemukan. Isi email peserta untuk membuat akun tamu. |
| pp.err.FULL_NAME_REQUIRED | Email ini belum punya akun. Isi nama lengkap peserta untuk membuat akun tamu. |
| pp.err.ALREADY_REGISTERED | Peserta ini sudah terdaftar dan terkonfirmasi di event ini. |
| pp.err.REGISTRATION_PENDING | Peserta sudah mendaftar dan menunggu pembayaran. Isi pembayaran tunai atau transfer untuk mengonfirmasinya. |
| pp.err.PAYMENT_REQUIRED | Event berbayar: catat pembayaran tunai atau transfer peserta. |
| pp.err.PAYMENT_NOT_ALLOWED | Event ini gratis, tidak perlu mencatat pembayaran. |
| pp.err.EVENT_FULL | Kuota event sudah penuh, peserta tidak bisa didaftarkan. |
| pp.err.EVENT_ENDED | Event sudah selesai sehingga tidak bisa menerima pendaftaran di tempat. |
| pp.err.NOTICE_OUTDATED | Pemberitahuan privasi telah diperbarui. Muat ulang halaman lalu tunjukkan versi terbaru kepada peserta. |
| pp.err.NPM_REQUIRED | Event ini mewajibkan NPM. Isi NPM peserta. |
| pp.err.ADULT_CONFIRMATION_REQUIRED | Konfirmasi bahwa peserta berusia minimal 18 tahun atau sudah menikah. |
| pp.err.RATE_LIMITED | Terlalu banyak pendaftaran di tempat dalam satu menit. |

#### Panel: keuangan, kasus refund, tinjauan pembayaran, rekonsiliasi (`copy/panel.ts`, pt(), blok `2b:panel-keuangan`)

| Kunci | Teks |
|---|---|
| fin.funds.amountMax | Nominal maksimal Rp1.000.000.000. |
| fin.receipt.backToRefunds | Kembali ke Kasus refund |
| fin.cancel | Batal |
| fin.copy | Salin |
| fin.copyLabel | Salin {label} |
| fin.count.sr | jumlah |
| fin.col.participant | Peserta |
| fin.col.case | Pengecualian |
| fin.col.amount | Nominal |
| fin.col.payment | Pembayaran |
| fin.col.status | Status |
| fin.col.actions | Aksi |
| fin.ref.merchant | No. ref |
| fin.ref.provider | Ref. Tripay |
| fin.paidAt | Lunas {waktu} |
| fin.generatedAt | Diperbarui {waktu} |
| fin.filter.event | Event |
| fin.note.counter | {n} dari {max} karakter |
| fin.note.tooLong | Maksimal 500 karakter. |
| fin.staleHint | Daftar sudah dimuat ulang. |
| fin.sandboxPayment | Mode sandbox, bukan uang sungguhan |
| fin.mode.sandbox.title | Mode sandbox |
| fin.mode.sandbox.body | Pembayaran online masih memakai Tripay sandbox. Nominal sandbox tercatat terpisah dan bukan uang sungguhan. |
| fin.method.cash | Tunai |
| fin.method.transfer | Transfer (manual) |
| fin.source.merchant | Saldo Tripay |
| fin.source.manual | Dana yang dipegang panitia |
| fin.kind.payout | Setor ke bendahara |
| fin.ledger.source | Sumber: {sumber} |
| fin.reason.event_cancelled | Event dibatalkan |
| fin.reason.late_payment_full | Bayar setelah kuota penuh |
| fin.reason.duplicate_payment | Pembayaran ganda |
| fin.reason.manual | Keputusan panitia |
| fin.reason.provider_refund | Refund dari Tripay |
| fin.status.pending | Menunggu keputusan |
| fin.status.completed | Dikembalikan |
| fin.status.declined | Tidak dikembalikan |
| fin.refunds.title | Kasus refund |
| fin.refunds.lead | Pembayaran yang dicatat sistem sebagai pengecualian. Panitia memutuskan setiap kasus dan keputusan diaudit. |
| fin.policy.title | Tiket berbayar tidak dapat di-refund |
| fin.policy.body | Peserta tidak bisa meminta refund. Sistem hanya mencatat tiga pengecualian: pembayaran ganda, pembayaran yang masuk setelah kuota penuh, dan event dibatalkan. Panitia memutuskan apakah dana dikembalikan atau tidak, dengan catatan atau alasan. |
| fin.policy.tripay | Tripay tidak menyediakan refund otomatis, jadi dana dikembalikan di luar sistem (mis. transfer bank), lalu dicatat di sini. |
| fin.policy.link | Baca kebijakan refund |
| fin.tab.pending | Menunggu |
| fin.tab.completed | Dikembalikan |
| fin.tab.declined | Tidak dikembalikan |
| fin.refunds.empty.pending | Tidak ada kasus yang menunggu keputusan. |
| fin.refunds.empty.completed | Belum ada kasus yang dananya dikembalikan. |
| fin.refunds.empty.declined | Belum ada kasus yang diputuskan tidak dikembalikan. |
| fin.refunds.total | {n} kasus pada daftar ini |
| fin.refunds.reasonNote | Catatan sistem: {catatan} |
| fin.refunds.stillHoldsTicket | Peserta masih memegang tiket. |
| fin.refunds.caseAmount | Nominal kasus |
| fin.refunds.paidTotal | Total dibayar |
| fin.refunds.feeCustomer | Biaya layanan peserta |
| fin.refunds.feeMerchant | Biaya Tripay penyelenggara |
| fin.refunds.decidedAt | Diputuskan {waktu} |
| fin.refunds.method | Metode: {metode} |
| fin.refunds.note | Catatan: {catatan} |
| fin.refunds.declineReason | Alasan: {alasan} |
| fin.decide.open | Putuskan |
| fin.decide.title | Putuskan kasus refund |
| fin.decide.body | {nama}, {alasan}, nominal {nominal}. |
| fin.decide.decision | Keputusan |
| fin.decide.decisionRequired | Pilih keputusan. |
| fin.decide.refunded | Dana dikembalikan |
| fin.decide.refundedHelp | Panitia sudah mengembalikan dana di luar sistem. Buku kas mencatat pembalik. |
| fin.decide.notRefunded | Tidak dikembalikan |
| fin.decide.notRefundedHelp | Dana tetap di penyelenggara. Alasan wajib diisi. |
| fin.decide.method | Metode pengembalian |
| fin.decide.methodHelp | Wajib, maksimal {max} karakter. Contoh: transfer BCA, tunai. |
| fin.decide.methodRequired | Metode pengembalian wajib diisi. |
| fin.decide.methodTooLong | Metode maksimal 50 karakter. |
| fin.decide.note | Catatan pengembalian |
| fin.decide.noteHelp | Catatan ini dikirim ke peserta lewat email. Jangan menulis nomor rekening atau data pribadi lain. |
| fin.decide.noteRequired | Catatan wajib diisi. |
| fin.decide.reason | Alasan tidak dikembalikan |
| fin.decide.reasonHelp | Alasan ini dapat dibaca peserta dan dikirim lewat email. Jangan menulis data pribadi. |
| fin.decide.reasonRequired | Alasan wajib diisi. |
| fin.decide.submit | Simpan keputusan |
| fin.decide.doneRefunded | Kasus dicatat sebagai dikembalikan. |
| fin.decide.doneDeclined | Kasus dicatat sebagai tidak dikembalikan. |
| fin.complete.open | Tandai sudah dikembalikan |
| fin.complete.title | Tandai dana sudah dikembalikan |
| fin.complete.submit | Tandai sudah dikembalikan |
| fin.review.lead | Pembayaran yang ditandai sistem perlu keputusan panitia, mis. nominal dari Tripay tidak cocok atau status akhirnya belum pasti. |
| fin.review.tab.open | Terbuka |
| fin.review.tab.resolved | Riwayat |
| fin.review.empty.open | Tidak ada pembayaran yang perlu ditinjau. |
| fin.review.empty.resolved | Belum ada tinjauan yang selesai. |
| fin.review.col.reason | Alasan ditandai |
| fin.review.col.decision | Keputusan |
| fin.review.flaggedAt | Ditandai {waktu} |
| fin.review.recheckCount | Dicek ulang otomatis {n} kali |
| fin.review.nextRecheck | Cek ulang berikutnya {waktu} |
| fin.review.price | Harga tiket |
| fin.review.tripayTotal | Total menurut Tripay |
| fin.review.received | Diterima merchant |
| fin.review.noActions | Tidak ada aksi yang tersedia. |
| fin.review.resolved | Selesai ditinjau |
| fin.review.action.recheck | Cek ulang ke Tripay |
| fin.review.action.accept | Terima sebagai lunas |
| fin.review.action.refund | Catat sebagai refund |
| fin.review.action.dismiss | Tandai selesai ditinjau |
| fin.review.recheck.stillOpen | Status di Tripay: {status}. Pembayaran masih perlu ditinjau. |
| fin.review.recheck.closed | Status di Tripay: {status}. Tinjauan ditutup. |
| fin.review.note | Catatan keputusan |
| fin.review.noteHelp | Wajib, maksimal 500 karakter. Catatan tidak masuk audit maupun email peserta. |
| fin.review.noteRequired | Catatan keputusan wajib diisi. |
| fin.review.confirm.accept.title | Terima sebagai lunas? |
| fin.review.confirm.accept.body | Pembayaran {nama} ({nominal}) dicatat lunas bila Tripay melaporkannya lunas saat ini. Pendaftaran dikonfirmasi bila kursi masih ada; bila kuota penuh, sistem mencatat kasus refund untuk diputuskan. |
| fin.review.confirm.refund.title | Catat sebagai refund? |
| fin.review.confirm.refund.body | Pembayaran {nama} ({nominal}) dicatat diterima tanpa mengonfirmasi pendaftaran, lalu dibuat kasus refund untuk diputuskan. |
| fin.review.confirm.dismiss.title | Tandai selesai ditinjau? |
| fin.review.confirm.dismiss.body | Pembayaran {nama} ({nominal}) dikeluarkan dari antrean tanpa mengubah status pembayaran. |
| fin.review.done.accept | Pembayaran diterima sebagai lunas. |
| fin.review.done.refund | Kasus refund dicatat. |
| fin.review.done.dismiss | Tinjauan ditandai selesai. |
| fin.review.refundCreated.title | Kasus refund dicatat |
| fin.review.refundCreated.body | Putuskan kasus {nama} di halaman Kasus refund. |
| fin.review.refundCreated.link | Buka Kasus refund |
| fin.event.exportCsv | Ekspor pembayaran (CSV) |
| fin.event.exportJson | Unduh JSON |
| fin.event.exportHelp | Laporan pembayaran berisi semua pembayaran lunas dan refund tanpa email atau NPM. Setiap ekspor diaudit. |
| fin.event.exportedCsv | Laporan pembayaran CSV diunduh. |
| fin.event.exportedJson | Laporan pembayaran JSON diunduh. |
| fin.event.ticketIncome | Pemasukan tiket |
| fin.event.sponsor | Sponsor |
| fin.event.expense | Pengeluaran |
| fin.event.balance | Saldo kas (belum disetor) |
| fin.event.financeDetail | Rincian keuangan |
| fin.event.incomeOnline | Tiket online |
| fin.event.incomeManual | Tiket manual (tunai/transfer) |
| fin.event.incomeSandbox | Tiket sandbox (bukan uang sungguhan) |
| fin.event.customerFee | Biaya layanan peserta |
| fin.event.tripayFee | Biaya Tripay |
| fin.event.refunded | Dana dikembalikan |
| fin.event.net | Saldo bersih |
| fin.event.payout | Disetor ke bendahara |
| fin.event.pendingCases | {n} kasus refund menunggu keputusan ({nominal}). |
| fin.event.declinedCases | {n} kasus diputuskan tidak dikembalikan. |
| fin.event.openCases | Buka Kasus refund |
| fin.event.participants | Peserta |
| fin.event.registrations | Semua pendaftaran |
| fin.event.confirmed | Terkonfirmasi |
| fin.event.pendingPayment | Menunggu pembayaran |
| fin.event.paidOnline | Bayar online |
| fin.event.paidManual | Bayar manual |
| fin.event.paidSandbox | Bayar sandbox |
| fin.event.free | Gratis |
| fin.event.cancelledExpired | Batal atau kedaluwarsa |
| fin.event.attended | Hadir |
| fin.event.attendedBy | Hadir lewat {metode} |
| fin.event.certIssued | Sertifikat terbit |
| fin.event.certRevoked | Sertifikat dicabut |
| fin.event.notes | Catatan laporan |
| fin.event.sponsors | Sponsor |
| fin.event.expenses | Pengeluaran |
| fin.event.payouts | Setoran ke bendahara |
| fin.event.noEntries | Belum ada entri. |
| fin.event.reversed | dibalik, tidak dihitung |
| fin.funds.outWithPayout | Pengeluaran dan setoran |
| fin.funds.netUndeposited | Saldo kas (belum disetor) |
| fin.payout.open | Setor ke bendahara |
| fin.payout.title | Catat setoran ke bendahara |
| fin.payout.lead | Catat setiap serah terima dana ke bendahara (LPJ). Setoran mengurangi saldo kas yang belum disetor, bukan biaya kegiatan. |
| fin.payout.descHelp | Maksimal 300 karakter. Contoh: Setor ke bendahara BEM, ref. transfer 1234 |
| fin.payout.source | Sumber dana |
| fin.payout.sourceMerchantHelp | Pencairan dari saldo merchant Tripay. |
| fin.payout.sourceManualHelp | Uang tunai atau transfer yang diterima langsung oleh panitia. |
| fin.payout.submit | Catat setoran |
| fin.payout.saved | Setoran dicatat. |
| fin.reverse.open | Balik |
| fin.reverse.openFor | Balik {keterangan} |
| fin.reverse.title | Balik entri buku kas |
| fin.reverse.body | Entri {keterangan} ({nominal}) tidak dihapus. Sistem menambah entri pembalik dengan nominal yang sama. |
| fin.reverse.note | Alasan pembalikan |
| fin.reverse.noteHelp | Wajib, maksimal 500 karakter. Contoh: salah input nominal. |
| fin.reverse.noteRequired | Alasan pembalikan wajib diisi. |
| fin.reverse.submit | Balik entri |
| fin.reverse.done | Entri dibalik. |
| fin.rec.title | Rekonsiliasi dana |
| fin.rec.heldMerchant | Masih di saldo Tripay |
| fin.rec.heldMerchantHelp | Diterima merchant dikurangi refund online dan setoran dari saldo Tripay. |
| fin.rec.heldManual | Masih dipegang panitia |
| fin.rec.heldManualHelp | Pembayaran manual dikurangi refund manual dan setoran dari dana panitia. |
| fin.rec.online | Diterima online ({n} pembayaran) |
| fin.rec.manualCash | Tunai ({n} pembayaran manual) |
| fin.rec.manualTransfer | Transfer manual |
| fin.rec.sandbox | Sandbox ({n}, bukan uang sungguhan) |
| fin.rec.payoutMerchant | Disetor dari saldo Tripay |
| fin.rec.payoutManual | Disetor dari dana panitia |
| fin.rec.refundsDone | Refund sudah dikembalikan |
| fin.rec.refundsPending | Kasus refund menunggu ({n}) |
| fin.rec.checks | Pemeriksaan buku kas |
| fin.rec.ok | Sesuai |
| fin.rec.notOk | Perlu dicek |
| fin.receipt.link | Kuitansi |
| fin.receipt.linkFor | Kuitansi {nama} |
| fin.receipt.lead | Data kuitansi diambil langsung dari server. Setiap tampilan dicatat di audit. |
| fin.receipt.print | Cetak atau simpan PDF |
| fin.receipt.heading | Bukti pembayaran |
| fin.receipt.number | Nomor bukti |
| fin.receipt.eventSection | Event |
| fin.receipt.participant | Peserta |
| fin.receipt.price | Harga tiket |
| fin.receipt.fee | Biaya layanan |
| fin.receipt.total | Total dibayar |
| fin.receipt.method | Metode |
| fin.receipt.source | Jenis pembayaran |
| fin.receipt.paidAt | Waktu lunas |
| fin.receipt.refundSection | Pengecualian refund |
| fin.receipt.decidedAt | Diputuskan |
| fin.receipt.issuedAt | Dicetak dari sistem {waktu} |
| fin.receipt.status.paid | Lunas |
| fin.receipt.watermark | BUKAN BUKTI PEMBAYARAN SAH |
| fin.receipt.invalid.title | Bukan bukti pembayaran sah |
| fin.receipt.invalid.body | Pembayaran ini dibuat dalam mode sandbox atau berupa data simulasi. Tidak ada uang yang ditarik. |
