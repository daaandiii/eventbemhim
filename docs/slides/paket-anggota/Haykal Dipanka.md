# Paket Presentasi: Haykal Dipanka (USULAN)

Dibangkitkan `docs/tools/build-paket.mjs` dari `docs/slides/outline.json` dan `docs/slides/QA.md`; jangan disunting manual. Pembagian pembicara berstatus USULAN pembagian presentasi, bukan klaim siapa menulis kode atau teks.

Slide 5, 6; durasi 100 detik (1:40).

## Slide 5: High-level diagram

Durasi 50 detik; bab 3.1.

- Empat domain EA dan lapisan aplikasi
- Level integrasi L1–L4 per titik
- Inti modular monolith, mitra absensi terpisah, Tripay eksternal

Naskah: Jelaskan blueprint dari atas ke bawah: bisnis, aplikasi, data, teknologi [4]. Tunjuk lencana L1 sampai L4 dan artinya [6].

## Slide 6: Component design dan context map

Durasi 50 detik; bab 3.2.

- Bounded context dari functional decomposition
- ACL menjaga batas ke Tripay dan absensi
- Mitra tanpa akses DB inti (data coupling)
- Peran panitia per organisasi

Naskah: Jelaskan dekomposisi lima langkah [2] menjadi bounded context [10]. Tunjukkan rantai event lunas, tiket terbit, hadir, sertifikat, serta dua ACL.

## Tanya jawab

**Q3. Mengapa sistem inti berbentuk *modular monolith*, bukan *microservices*?** (pemilik)

- P4: *monolith* tidak selalu salah untuk tim kecil dan produk yang belum stabil; prinsip *monolith-first* [10].
- *Bounded context* sudah tegas per paket Go, sehingga konteks bisa dipisah kelak dengan Strangler Fig.
- Yang terpisah secara fisik adalah sistem mitra absensi dan Tripay, sesuai syarat "sistem mitra, bukan seed di DB yang sama".

**Q4. api dan *worker* berbagi basis data. Bukankah itu *anti-pattern*?** (pemilik)

- Berbagi DB (L1) hanya terjadi di dalam satu sistem inti yang dikelola satu tim; antarsistem tidak pernah berbagi DB.
- Setiap tabel dimiliki satu *bounded context*; konteks lain membaca lewat *event* atau *view*.
- Kelemahan L1 menurut P5 (*tight coupling*, sulit diskalakan) dibatasi pada lingkup internal [6].

**Q5. Apa itu ACL dan di mana dipakai?** (pemilik)

- *Anti-Corruption Layer* menerjemahkan model sistem luar ke model domain sendiri.
- `payment/tripay`: status Tripay menjadi status pembayaran internal. `absensiclient`: tiket menjadi pass mitra, *webhook* pindai menjadi kehadiran.
- Manfaat: perubahan API vendor atau mitra tidak merembes ke domain (Gambar 3.2).

**Q6. Mengapa absensi dihitung sebagai sistem mitra?** (pemilik)

- Modul Go terpisah, kontainer dan basis data `absensi` sendiri, autentikasi API key, kontrak REST dan *webhook*.
- Inti dan mitra hanya bertukar `ticket_ref`, kode pass, dan hasil pindai (*data coupling* [2]).

**Q7. Mengapa hanya satu port yang dibuka?** (pemilik)

- *Gateway* nginx menjadi satu pintu masuk: *rate limit*, header keamanan, dan blokir *endpoint* internal dari publik.
- PostgreSQL, RabbitMQ, dan basis data mitra hanya di jaringan internal; port publik 3017 (diagram topologi G3.4 di slide 9; berkasnya tercantum di Lampiran).

Pendukung untuk: Q17 (pemilik Muhamad Sobirin).

## Cek sebelum tampil

- Baca label wajib: Tripay "transaksi sandbox nyata + callback ditandatangani tripaysim"; Google "diuji dengan fake OIDC; login live diverifikasi setelah Console dikonfigurasi".
- Angka hanya dari slide (sumber `metrics.json`); jangan menyebut angka lain.
- Jangan menampilkan sandi, token, isi `.env`, atau alamat surel asli di layar.
