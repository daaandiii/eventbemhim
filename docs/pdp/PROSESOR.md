# Daftar prosesor dan transfer data pribadi

Dokumen ini mendaftar pihak yang menerima data pribadi dari EventBEMHIM atas nama pengendali, data apa yang mereka terima, kontrol teknis yang membatasinya, dan status dokumen perjanjiannya. Rujukan: Pasal 51 sampai 52 UU 27/2022 (prosesor bertindak berdasarkan perintah pengendali, termasuk soal pelibatan prosesor lain) dan Pasal 56 (transfer data pribadi ke luar wilayah hukum Indonesia). Daftar yang sama tampil untuk subjek di halaman `/privasi` (`web/src/copy/privasi.ts`).

## 1. Ringkasan

| Prosesor | Peran | Data yang diterima | Lokasi | Transfer lintas negara | Perjanjian |
|---|---|---|---|---|---|
| Tripay | Payment gateway (sandbox di prototipe) | nama, email, nominal, item (nama event), referensi transaksi | Indonesia | Tidak | Syarat layanan merchant; belum ada perjanjian pemrosesan data khusus |
| Google (Google Identity, OAuth 2.0 / OIDC) | Login dengan akun Google, hanya bila subjek memilihnya | email, nama, ID akun Google (`sub`); aplikasi mengirim permintaan otorisasi, Google mengembalikan ID token | Global | Ya (Pasal 56) | Ketentuan Google API Services; aplikasi OAuth tipe External |
| SMTP `mail.dandi.biz.id` | Pengiriman email layanan | alamat email, nama, isi notifikasi (OTP, tiket, status, sertifikat) | Server milik operator | Bergantung lokasi server mail (dicatat di manual-steps butir 1 dan 6) | Server dikelola operator sendiri (bukan pihak ketiga) |
| Cloudflare | Proxy, CDN, terminasi TLS untuk `bemhim.dandi.biz.id` | alamat IP, header dan isi permintaan HTTP yang melewati edge (termasuk data formulir dan token, karena TLS diterminasi di edge) | Jaringan global | Ya (Pasal 56) | Cloudflare Customer DPA (berlaku lewat syarat layanan akun) |
| Sistem absensi mitra | Validasi tiket di gerbang dan pencatatan kehadiran | `ticket_ref`, kode tiket (disimpan sebagai hash), `event_ref`; tidak ada nama atau email | Kontainer dan DB terpisah di server operator | Tidak | Kontrak API (`absensi/api/openapi.yaml`); dalam skenario nyata mitra adalah badan terpisah dan perlu perjanjian pemrosesan |
| Penyedia VPS (bila server produksi berupa VPS sewaan) | Hosting seluruh stack dan basis data | seluruh data di DB `eventbem` dan `absensi`, log, backup | **Belum diketahui** (manual-steps butir 1) | Bergantung lokasi | Perlu dicek |

Bukan prosesor data pribadi: GitHub (hanya kode dan data demo sintetis; berkas yang memuat identitas mahasiswa tidak di-commit), registry image Docker (hanya mengunduh image).

## 2. Rincian per prosesor

### Tripay

- **Data dikirim:** `customer_name` (dipotong 100 karakter), `customer_email`, `order_items` (SKU dan nama event, harga, jumlah 1), `merchant_ref` acak (`EBH-` + 32 hex), metode, nominal, `callback_url`, `return_url`. Field `customer_phone` tidak pernah diisi. Bukti: `backend/internal/payment/attempt.go`, `provider.go`, `tripay/client.go`.
- **Data diterima balik:** referensi Tripay, instruksi bayar (kode bayar, URL checkout, QR), status. Disimpan di `payments` tanpa data pelanggan. Callback bertanda tangan valid disimpan utuh di `payment_callbacks.payload`; menurut dokumentasi callback Tripay isinya status transaksi dan nominal, bukan data pelanggan. Callback dengan tanda tangan salah hanya disimpan sha256-nya.
- **Kontrol:** verifikasi HMAC-SHA256 callback, opsi `TRIPAY_CALLBACK_VERIFY=detail` (cek ulang status ke API), allowlist IP callback opsional, kredensial hanya di `api` dan `worker`.
- **Catatan:** kebijakan privasi Tripay (https://tripay.co.id/page/privacy-policy) tidak merujuk UU 27/2022. Sebelum produksi, minta konfirmasi tertulis tentang retensi dan keamanan data pelanggan.

### Google

- **Data:** saat subjek memilih login Google, aplikasi meminta scope `openid email profile` tanpa akses offline. Yang disimpan: `sub` (di `identities`), email, nama. Klaim foto tidak disimpan. Bukti: `backend/internal/auth/google.go`.
- **Transfer lintas negara:** Google memproses di luar Indonesia. Subjek memilih sendiri login Google (tombol terpisah dari login email); alternatif login email + sandi selalu tersedia.
- **Kontrol:** PKCE S256, `state` dan `nonce` di cookie terenkripsi AES-GCM, pengecekan `email_verified`, kebijakan penautan akun yang mencegah pengambilalihan, email notifikasi setiap penautan.
- **Catatan:** Google mensyaratkan halaman privasi di domain sendiri yang ditautkan dari beranda (https://support.google.com/cloud/answer/13806988); sudah dipenuhi oleh `/privasi`.

### SMTP `mail.dandi.biz.id`

- **Data:** alamat penerima, nama, isi email sesuai templat. `email_log` hanya menyimpan alamat dimasking dan hash.
- **Kontrol:** allowlist penerima `MAIL_SMTP_RECIPIENT_ALLOWLIST` dan batas `MAIL_SMTP_MAX_SENDS` selama uji; domain cadangan (`example.com` dan sejenisnya, RFC 2606) tidak pernah dikirimi; maksimal 3 email per penerima per 24 jam untuk templat yang dibatasi; kuota global 200 email per jam.
- **Catatan:** kredensial SMTP sempat ada di transkrip pengembangan, jadi wajib dirotasi sebelum peserta nyata (manual-steps butir 9). SPF dan DKIM diatur di DNS (butir 6).

### Cloudflare

- **Data:** semua lalu lintas ke `bemhim.dandi.biz.id` melewati edge Cloudflare; TLS diterminasi di edge sehingga Cloudflare secara teknis dapat melihat isi permintaan, termasuk data formulir pendaftaran.
- **Transfer lintas negara (Pasal 56):** Cloudflare memproses di jaringan global. Pemenuhan berjenjang Pasal 56: kesetaraan tingkat pelindungan negara penerima, atau pelindungan yang memadai dan mengikat (Cloudflare Customer DPA, https://www.cloudflare.com/cloudflare-customer-dpa/), atau persetujuan subjek. Transfer ini diungkapkan di `/privasi`.
- **Kontrol:** Rocket Loader, Email Obfuscation, dan RUM dimatikan untuk host ini (tidak ada skrip pihak ketiga yang disuntikkan); cache bypass untuk `/api/*`; origin hanya menerima dari nginx existing di loopback.

### Sistem absensi mitra

- **Data:** `PUT pass` dari core berisi `ticket_ref`, kode tiket, `event_ref`, status, versi, masa berlaku. Mitra menyimpan hash kode, bukan kodenya. Webhook balik ke core berisi `ticket_ref`, hasil pindai, waktu, dan perangkat.
- **Kontrol:** API key klien (disimpan sebagai hash di mitra), webhook bertanda tangan (Standard Webhooks) dengan dukungan secret sebelumnya untuk rotasi, jaringan Docker `partner` terpisah, endpoint mitra yang sensitif diblok di gateway publik.
- **Hapus akun:** core mengirim `PUT pass` berstatus `erased` dengan kode NULL (`backend/internal/absensisync`); tes `TestPutPassErasedSendsNullCodes`.

## 3. Tindakan sebelum produksi

1. Catat lokasi server produksi dan server mail; bila di luar Indonesia, tambahkan ke baris transfer lintas negara dan `/privasi`.
2. Simpan salinan syarat layanan atau DPA yang berlaku (Tripay, Google, Cloudflare, penyedia VPS) bersama dokumen ini, dengan tanggal akses.
3. Bila sistem absensi benar-benar dioperasikan pihak lain, buat perjanjian pemrosesan yang memuat instruksi, keamanan, larangan sub-prosesor tanpa izin, dan kewajiban menghapus pass.
4. Tinjau ulang daftar ini setiap ada integrasi baru, dan perbarui `/privasi` pada saat yang sama.
