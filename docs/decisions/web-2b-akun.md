# Keputusan jalur web 2b: akun

Tanggal: 2026-10-17. Sumber kontrak: worktree `eventbemhim-prod` (openapi.yaml, `backend/internal/auth/{consent,abuse,password_flow}.go`, `registration/journey/journey.go`, `registration/timeline.go`).

## a. Gerbang persetujuan (BL-80)

- AppLayout mengarahkan ke `/app/persetujuan?return_to=<path+search+hash>` bila sesi (`authStore.user`, dari TokenResponse.user atau Me) punya `privacy_consent_required` atau `adult_confirmation_required`.
- Pengecualian: `/app/persetujuan` (mencegah putaran) dan `/app/profil`. BL-80 meminta logout dan hapus akun tidak terhalang, jadi Profil tetap terbuka dan menampilkan peringatan dengan tautan ke gerbang. `/privasi` dan `/syarat` di luar `/app`, jadi tidak terhalang.
- Validasi `return_to` ada di `web/src/pages/auth/returnTo.ts` (`safeReturnTo`). Hanya `/app`, `/events`, `/panel`. Ditolak: `//` di mana pun, backslash, karakter kontrol, lebih dari 512 karakter, dan halaman persetujuan itu sendiri. Nilai yang tidak sah jatuh ke `/app`.
- Halaman berisi ringkasan tiga butir, tautan `/privasi`, versi aktif (`Me.active_privacy_notice_version`), checkbox wajib "Saya menyetujui Pemberitahuan Privasi versi X.", checkbox usia (hanya bila diminta, atau setelah server membalas ADULT_CONFIRMATION_REQUIRED), dan checkbox promosi opsional (disembunyikan bila persetujuan promosi sudah aktif).
- Galat 422: CONSENT_REQUIRED dan ADULT_CONFIRMATION_REQUIRED menjadi galat di field; NOTICE_OUTDATED memuat ulang `/me`, memperbarui sesi, mengosongkan centang, dan menampilkan versi baru; NOTICE_VERSION_UNKNOWN menampilkan peringatan. Bila `active_privacy_notice_version` null, formulir disembunyikan (server pasti menolak).
- Setelah sukses: `setQueryData(qk.me)` dan `setUser(me)`, lalu toast dan `navigate(return_to, { replace: true })`.
- Gerbang di `/panel` (BL-80 menyebut /panel juga) TIDAK dipasang karena PanelLayout bukan wilayah jalur ini. Lihat bagian Ops followups di akhir berkas.

## b. Turnstile dan batas permintaan (BL-40)

- `useAuthConfig()` memanggil GET `/api/v1/auth/config` (staleTime 10 menit, tanpa retry). Bila gagal, Turnstile dianggap mati dan Google tetap tampil, sesuai followup A-w2 ("on failure: treat as Turnstile off").
- Skrip `https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit` dimuat dinamis sekali per halaman, hanya bila `turnstile_site_key` terisi, dan hanya di Register serta Lupa password. Tidak ada penyalinan nonce: nonce CSP gateway (`$request_id`) tidak pernah diekspos ke JS (tidak ada `__webpack_nonce__` atau meta nonce di SPA), jadi skrip hanya bisa dimuat bila host Cloudflare diizinkan di CSP. Lihat Ops followups.
- Ukuran widget dipilih dari lebar wadah saat render: di bawah 300px (batas minimum ukuran `flexible`) dipakai `compact` (150x140) dengan `min-h-[140px]`. Di layar 320px, isi AuthCard hanya sekitar 240px, sehingga `flexible` akan terpotong oleh overflow kartu. Lebar 0 (belum ada tata letak) tetap `flexible`.
- Kirim ulang verifikasi TIDAK memuat widget. Kontrak (`EmailOnly.turnstile_token`: "diabaikan di resend-verification") dan `password_flow.go` (tanpa `checkTurnstile` di resend) menunjukkan server tidak memeriksanya. Rute ini hanya menangani 429.
- Tombol kirim tidak dinonaktifkan selama token belum ada. Validasi dilakukan saat kirim dengan pesan "Selesaikan verifikasi keamanan dulu." (lebih mudah diakses daripada tombol mati tanpa penjelasan). Widget direset setelah setiap respons karena token hanya sekali pakai. TURNSTILE_FAILED menampilkan `detail` server.
- 429 RATE_LIMITED: `unwrapWithRetry` membaca header Retry-After (detik atau tanggal HTTP, maksimal 3600) ke `problem.retry_after_seconds`. Pesan: "Coba lagi dalam N menit" (dibulatkan ke atas). Tombol terkunci dan berlabel sisa menit sampai waktunya habis. Berlaku di Register, Lupa password, dan kirim ulang verifikasi.
- `google_enabled=false` menyembunyikan tombol Google dan pemisah "atau" di Login, dan menyembunyikan bagian tautkan Google di Profil (status yang sudah tertaut tetap tampil). Beranda juga memakai GoogleButton tetapi bukan wilayah jalur ini.

## c. Journey refund (BL-44, W5/W7)

- Alasan `refund_pending`, `refund_completed`, dan `refund_declined` dikenali untuk code `expired` DAN `cancelled`, dan diperiksa sebelum logika lama.
  - `refund_pending`: "Ditinjau panitia". Nada warning, ikon jam pasir, tanpa CTA. Teks tidak menjanjikan pengembalian, hanya "panitia akan menghubungi Anda untuk menyampaikan keputusan".
  - `refund_declined`: "Dana tidak dikembalikan". Netral, tanpa CTA, dan meminta peserta menghubungi panitia untuk penjelasan.
  - `refund_completed`: "Dana dikembalikan". Nominal dan tanggal diambil dari `refunds[]` terakhir yang `completed`; bila tidak ada, dipakai teks netral tanpa angka. CTA "Daftar lagi" hanya bila `next_action.kind === "register_again"`, selain itu "Lihat event lain".
- `refund_pending` dihapus dari set lama EXPIRED_REFUND. `late_payment_full` dan `paid_after_full` tetap dikenali sebagai cadangan.
- `eventCta`: untuk refund_pending atau refund_declined, CTA menjadi "Lihat status pendaftaran" agar peserta tidak membayar dua kali (W7). refund_completed diperlakukan seperti batal oleh peserta, jadi boleh "Daftar lagi" bila pendaftaran masih dibuka.
- Varian baru memakai nama ikon yang sudah ada (HourglassHigh, XCircle, ArrowUUpLeft), jadi StatusBadge tidak perlu diubah.
- Salinan lama di luar blok akun (`journey.expired_refund.help`, `journey.cancelled_event.help`, `notice.duplicatePayment`) sudah netral dan tidak diubah, karena berada di luar blok milik jalur ini.
- Event dibatalkan: backend tetap memakai reason `event_cancelled` dan menaruh keputusan panitia hanya di `registration.refunds` (journey.go Derive). Varian tetap `cancelled_event`, tetapi teks bantuan mengikuti `refunds[]`: ada yang `completed` maka dipakai teks `refund_completed` (nominal dan tanggal bila ada `completed_at`), lalu bila ada yang `declined` dipakai teks `refund_declined`. Teks lama "panitia akan menghubungi Anda" hanya muncul bila kasus masih `pending` atau belum ada kasus. Bila ada campuran, `completed` didahulukan.

## d. In-app browser (BL-71)

- `isInAppBrowser` menambah pola `; wv)` untuk Android WebView generik.
- Komponen baru `InAppBrowserNotice` di GoogleButton.tsx. Di Android ada tombol "Buka di Chrome" (`intent://...#Intent;scheme=...;package=com.android.chrome;S.browser_fallback_url=...;end`) plus salin tautan. Di iOS dan platform lain hanya salin tautan, dengan petunjuk sesuai platform. iPadOS yang melapor sebagai Macintosh+Mobile dianggap iOS.
- Dipakai di Login (konteks masuk) dan Profil (konteks tautkan Google; tombol Google di Profil dinonaktifkan di in-app browser).

## e. Tautan ber-hash

- Fungsi baru `focusHashTarget(hash)` di RootLayout menggulir ke target lalu memfokusnya. Target yang tidak bisa difokus diberi `tabindex=-1`.
- `useFocusHeadingOnNavigate` sekarang bereaksi pada pathname DAN hash: ganti hash di halaman yang sama juga ditangani, dan muatan pertama ber-hash ikut digulir. Fungsi ini mencoba sampai sekitar 2 detik karena konten bisa datang dari chunk lazy. Bila target hash tidak pernah muncul, fokus jatuh ke h1 (kecuali pada muatan pertama).
- `FocusHeadingOnReveal` (router.tsx) memfokus target hash bila ada, dan h1 bila tidak ada.

## f. Aktivitas

- Ikon: `refund.created` dan `refund.completed` memakai ArrowUUpLeft, `refund.declined` memakai XCircle, `consent.*` memakai ShieldCheck.
- Judul cadangan lokal dipakai bila server mengirim judul umum ("Aktivitas tercatat") untuk aksi yang dikenal. Saat ini `timeline.go` belum memetakan `refund.declined` dan `consent.terms_accepted`. Aksi tak dikenal tetap memakai judul server dengan ikon lonceng (netral).

## Lain-lain

- Profil: hanya persetujuan yang bisa ditarik (`privacy_notice`, `promotion`) yang ditampilkan. Ini pengganti cast `as` dari scaffold untuk `adult_confirmation`.
- Mock `web/src/mocks/2b/akun.ts`: GET `/auth/config` (bawaan Turnstile mati) dan POST `/me/consents` dengan urutan validasi yang sama seperti `handleGrantConsent`. `akunMock` dan `resetAkunMock()` disediakan untuk tes.
- Kunci stub scaffold `consent.title` dan `consent.stub` di `pages/app/copy.ts` (di luar blok akun) tidak dipakai lagi. Kunci ini sengaja dibiarkan untuk dibersihkan orkestrator.

## Ops followups (untuk orkestrator)

1. **CSP Turnstile (wajib sebelum atau bersamaan dengan mengisi `TURNSTILE_SITE_KEY`).** Di `gateway/templates/default.conf.template`, entri `default` pada map `$gw_csp` saat ini berisi `script-src 'self' 'nonce-$request_id'` dan `frame-src blob:`. Ini memblokir `https://challenges.cloudflare.com/turnstile/v0/api.js` dan iframe Turnstile. Ubah menjadi `script-src 'self' 'nonce-$request_id' https://challenges.cloudflare.com` dan `frame-src blob: https://challenges.cloudflare.com` (pertahankan `'nonce-$request_id'`). `connect-src` tidak perlu diubah karena widget berjalan di iframe. Tanpa perubahan ini, begitu site key diisi, widget di Register dan Lupa password menampilkan "gagal dimuat", tidak ada token, server membalas 400 TURNSTILE_FAILED setiap kali, dan pendaftaran baru tidak mungkin. SPA tidak bisa memakai nonce karena nonce tidak diekspos ke JS; allowlist host adalah satu-satunya jalan.
2. **Gerbang persetujuan di `/panel` (BL-80).** Pasang pemeriksaan yang sama dengan AppLayout di PanelLayout: bila `needsConsent(authStore.user)` (diekspor dari `web/src/pages/app/AppLayout.tsx`), arahkan ke `consentGateHref(pathname + search + hash)` dari `web/src/pages/auth/returnTo.ts`. `safeReturnTo` sudah menerima `/panel`, jadi panitia kembali ke halaman semula setelah menyetujui.
3. Kunci stub `consent.title` dan `consent.stub` di `pages/app/copy.ts` (di luar blok akun) boleh dihapus.
