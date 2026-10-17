# Keputusan jalur web 2b: publik

Tanggal: 2026-10-17. Wilayah: halaman detail event, daftar event, EventCard, TicketCard, Tiket, mock MSW publik.

## Detail event

- **Kontak panitia** dari `Event.contact` saja (server sudah memilih narahubung event atau kontak org). Tautan dibangun ulang di klien, tidak memakai `whatsapp_url` mentah:
  - WhatsApp: hanya nomor E.164 (`^\+[1-9]\d{7,14}$`) yang menjadi `https://wa.me/<digit>`.
  - Email: `mailto:` untuk alamat yang berbentuk wajar.
  - `group_link`: hanya `https:` tanpa kredensial.
  Saluran yang tidak valid tidak ditampilkan. Bagian ini disembunyikan bila `contact` null atau tidak ada saluran yang valid. Tautan luar memakai target _blank, `rel="noopener noreferrer"` dan teks sr-only "(tab baru)".
- **Poster**: hanya path relatif same-origin (`/...`, bukan `//`) yang dirender. Atribut `width`/`height` diisi dari API untuk mencegah CLS, dengan alt `event.posterAlt` ("Poster {judul}"). Gambar dibungkus tautan ke ukuran penuh (tab baru). Lebar maksimal 26rem agar poster potret tidak setinggi layar.
- **Sampul tipografis** (event tanpa poster) bersifat dekoratif (`aria-hidden`) dan hanya tampil mulai `sm`. Di HP sampul ini cuma mengulang judul yang baru saja tampil di pita teal dan mendorong rincian ke bawah. Pengecekan visual 320px menunjukkan hal itu.
- **Bagikan**: memakai `navigator.share({title, text, url})` dan mengabaikan AbortError. Galat lain, atau browser tanpa Web Share, jatuh ke `clipboard.writeText(url)` dengan toast "Tautan event disalin." (atau toast peringatan bila salin gagal).
  - URL kanonik: `${origin}/events/<slug>`.
  - Teks: "{judul}: {tanggal}, {jam} di {tempat}", tanpa em-dash.
  - Menu "Bagikan ke WhatsApp" (W-D11) tidak dibuat karena tugas jalur hanya meminta salin tautan.
- **Event batal** dikenali dari `status === "cancelled"` atau `cancelled_at` terisi. Toleran bila salah satunya terlambat diisi.
  - CTA di-override menjadi "Event dibatalkan" yang nonaktif (`aria-disabled`).
  - Kartu pemberitahuan memuat waktu batal (WIB), alasan panitia (`whitespace-pre-line`), dan arahan yang tidak menjanjikan refund: "dicatat sebagai pengecualian dan panitia akan menghubungi Anda".
  - Bila viewer punya pendaftaran, ada tautan ke status pendaftarannya.
- **BL-68**: paragraf dipisah oleh baris kosong, dan baris tunggal dipertahankan dengan `whitespace-pre-line`.
  - Autolink hanya untuk http/https tanpa kredensial. Tanda baca penutup di ujung URL dibuang, dan ")" dibuang hanya bila tidak berpasangan.
  - Tautan memakai `rel="noopener noreferrer nofollow"`, target _blank dan sr-only "(tab baru)".
  - Tidak ada HTML atau Markdown yang ditafsirkan.

## Dialog daftar

- Dipindah ke `pages/event/RegisterDialog.tsx` dan dimuat dengan `React.lazy` dan `Suspense fallback={null}` saat dibuka. Chunk diprefetch saat pointer atau fokus mengenai CTA "Daftar" agar tidak ada jeda.
- Bila `Me.privacy_consent_required` atau `adult_confirmation_required` bernilai true, dialog hanya berisi penjelasan dan CTA "Lengkapi persetujuan" ke `/app/persetujuan?return_to=%2Fevents%2F<slug>`. Halaman persetujuan milik jalur akun.
- Form biasa sekarang mengirim `Me.active_privacy_notice_version` bila ada, dengan konstanta build sebagai cadangan.
- **Anggaran bundle**: JS awal terukur 181,38 KiB gzip. Diukur dari build ke direktori sementara karena `npm run build` (tsc) sedang gagal oleh pekerjaan jalur lain, bukan berkas jalur ini. `BUDGET_KIB` diturunkan dari 202 ke 200 (ukuran terukur + 10%, dibulatkan ke atas).
  - Penghematan dari dialog lazy kecil (sekitar 1,7 KiB gzip), karena teks salinan tetap ada di objek `copy/id.ts` bersama.
  - Angka terukur ikut memuat perubahan WIP jalur lain. Orkestrator sebaiknya mengukur ulang setelah semua jalur digabung.

## Kartu event

- Thumbnail poster hanya tampil bila poster ada. Rasio tetap 16:9 dengan `object-cover`, memakai `og_url` (maks 1200 px), `loading="lazy"` dan alt kosong karena judul sudah menjadi heading kartu. Tanpa poster, desain kartu tidak berubah.
- `/events` memakai `headingLevel="h2"` (h1 lalu h2). Beranda tidak diubah karena kartu di sana sudah berada di bawah h2 "Event terdekat".

## Simpan tiket (BL-54)

- Tombol "Simpan tiket" dan "Cetak" ada di TicketCard bila prop `saveSlug` diisi dan QR tampil, disertai anjuran simpan sebelum hari-H. Tiket.tsx mengisi `saveSlug` dengan `reg.event.slug`.
- PNG dibuat di perangkat. `QRCodeCanvas` tersembunyi menggambar QR dari kode yang sama, dan hanya dirender selama proses simpan. Modul `pages/event/ticketImage.ts` (lazy, sekitar 1,6 KiB gzip) menyusun kanvas 1080 px berisi:
  - judul event, tanggal dan jam WIB, lokasi, nama peserta
  - QR tanpa smoothing, kode pendek 4-4, dan merek
  Unduhan memakai blob: URL yang langsung dicabut, dengan nama berkas `tiket-<slug>.png`. Kode tiket tidak pernah masuk URL, log, atau permintaan jaringan. Warna kanvas sama dengan token MASTER, dan lime hanya muncul di atas teal.
- Lokasi tidak ada di `EventRef`. Tiket.tsx mengambil `GET /api/v1/events/{slug}` (`useQuery` dengan kunci `qk.event(slug, true)`, staleTime 5 menit) hanya untuk tiket `ticket_issued`. Lokasi lalu tampil di kartu dan di gambar.
- Cetak: kartu ditandai `data-ticket-printing`, lalu `window.print()`. CSS cetak disisipkan sebagai `<style href precedence>` (React 19 mengangkat dan menghapus duplikatnya). CSS ini memakai `:has()` untuk menyembunyikan semua elemen selain kartu tersebut (display none, sehingga tidak ada halaman kosong) dan membuat leluhurnya polos. Tombol dan anjuran ikut disembunyikan saat cetak.

## Mock MSW (`mocks/2b/publik.ts`)

- Menimpa `GET /events` dan `GET /events/{slug}` dengan logika yang sama dengan handler dasar, ditambah:
  - kontak untuk seminar dan workshop
  - poster untuk workshop
  - event contoh yang dibatalkan, `demo-malam-keakraban` (tidak tampil di daftar)
- `GET /posters/{id}` dan `/og` mengembalikan PNG berlabel "Poster contoh (data demo)", digambar dengan OffscreenCanvas. Tanpa OffscreenCanvas, mock memakai PNG 1x1.
- `db` dasar dimuat lewat `import()` dinamis di dalam handler untuk menghindari impor melingkar.

## Belum dikerjakan / catatan

- Kontak panitia di halaman Tiket (W-D4) belum ditampilkan. Data detail event sebenarnya sudah diambil, tetapi tugas jalur ini tidak memintanya.
- "Salin tautan publik" di panel (W-D11) ada di luar wilayah jalur ini.

## Perbaikan temuan review

- Cetak (medium): fallback `setTimeout(cleanup, 0)` dihapus karena di browser HP `print()` tidak memblok sehingga penanda `data-ticket-printing` lepas sebelum pratinjau diambil dan seluruh halaman ikut tercetak. Penanda kini dilepas pada `afterprint`, pada `matchMedia("print")` yang kembali ke layar (setelah sempat `matches`), pada `focus`/`pointerdown` di window yang baru dipasang setelah jeda 1 detik (agar fokus saat lembar cetak terbuka tidak memicunya), atau paling lambat 60 detik. Penanda juga dilepas saat kartu dilepas dan bila `print()` melempar galat. Tes memakai `print()` no-op dengan timer palsu.
- Bagikan: klik kedua saat lembar bagikan masih terbuka diabaikan lewat ref (state belum sempat ter-render). `InvalidStateError` diperlakukan seperti `AbortError` (tanpa salin diam-diam). `NotAllowedError` dan galat lain tetap jatuh ke salin tautan, dengan toast yang memberi tahu pengguna. Tombol diberi `aria-label` "Bagikan event {judul}" (teks terlihat tetap di awal nama aksesibel).
- Persetujuan PDP di dialog daftar: tanggal hanya ditampilkan bila versi pemberitahuan dari server sama dengan `config.privacyNotice.version`. Bila berbeda, label memakai kunci `pub.consent.requiredNoDate` (hanya versi), supaya bukti persetujuan tidak memasangkan versi baru dengan tanggal lama.
- Kunci salinan yang tidak terpakai (`pub.contact.whatsappLabel`, `pub.contact.emailLabel`, `pub.poster.cover`) dihapus dengan Edit di dalam blok 2b:publik. `pub.share.label` kini dipakai.
- Tiket.tsx: salinan query `GET /events/{slug}` untuk lokasi tetap dipertahankan. Rapinya adalah menambah opsi `enabled` pada `useEvent` di `api/queries.ts`, tetapi berkas itu di luar wilayah jalur ini. Tindak lanjut untuk orkestrator: tambah `useEvent(slug, { enabled })` lalu ganti `useQuery` inline di `TicketForRegistration`.
