# Sistem Desain Eventbemhim (MASTER)

Status: M1-a, sumber kebenaran visual untuk `web/` dan UI scanner `absensi/`. Salinan teks ada di `docs/design/MICROCOPY.md`. Bila bertentangan dengan `docs/PLAN.md` §7, PLAN menang dan berkas ini diperbarui.

Konteks pemakai: peserta mahasiswa (mayoritas HP, sinyal kampus tidak stabil), panitia BEM/HIMA (laptop dan HP), petugas gerbang (HP, cahaya luar ruang), dosen penguji (demo di proyektor).

## 1. Arah visual: modern light editorial

"Buletin kampus yang rapi." Identitas dipikul tipografi display besar (Bricolage Grotesque), bukan dekorasi. Permukaan terang, garis rambut, satu aksen teal UNIPI `#0A6370`. Konten dulu: tanggal, tempat, harga, status.

Motif identitas (hanya dua, dipakai terbatas):
1. **Sampul tipografis**: poster default event berupa judul event Bricolage 800 di atas blok `accent`, dengan blok tanggal (angka tanggal besar + singkatan bulan). Tanpa foto stok, tanpa ilustrasi.
2. **Sobekan tiket**: garis putus-putus + dua takik setengah lingkaran, hanya pada kartu tiket QR (memisahkan info dan QR).

Dial: DENSITY publik 3/10, peserta 4/10, panel/admin 6/10. RHYTHM 3 (bagian beranda bervariasi sesuai konten). MOTION 2 (hover, transisi status, tanpa loop).

Bukan arah ini: gradien biru-ungu, glassmorphism, glow, latar grid/titik, hero SaaS (judul + 2 CTA + screenshot), bento, dark mode (kecuali scanner).

## 2. Token warna

Kontras dihitung dengan rumus luminans relatif WCAG 2.2 (skrip) dan dicek silang dengan tool `antislop-contrast check_contrast` (6 pasangan, hasil identik: 4,73; 6,06; 6,80; 11,70; 2,19; 3,27). Syarat: teks 4,5:1, teks besar 3:1, non-teks 3:1.

### 2.1 Token inti (PLAN §7)

| Token | Hex | Peran | Kontras terverifikasi |
|---|---|---|---|
| `--background` | `#F4F6F6` | latar halaman | |
| `--card` | `#FCFDFD` | kartu, input, dialog, popover | |
| `--foreground` | `#0E1B1D` | teks utama | 16,23 (bg), 17,27 (card), 15,03 (muted) |
| `--muted` | `#E9EEEE` | permukaan sekunder, header tabel, chip netral, skeleton | |
| `--muted-foreground` | `#4B5B5E` | teks sekunder, placeholder | 6,55 (bg), 6,97 (card), 6,06 (muted) |
| `--primary` | `#0A6370` | aksen tunggal (lihat 2.4) | teks primary 6,39 (bg), 6,80 (card) |
| `--primary-foreground` | `#FCFDFD` | teks di atas primary | 6,80 |
| `--ring` | `#058A9E` | cincin fokus | 3,77 (bg), 4,01 (card), 3,49 (muted) |
| `--border` | `#DCE3E4` | garis pemisah dekoratif | 1,28 (dekoratif, tidak pernah satu-satunya batas kontrol) |
| `--input` | `#7A8B8F` | batas kontrol form, lingkar stepper "belum" | 3,48 (card), 3,27 (bg) |
| `--destructive` | `#B42318` | galat, aksi merusak | 6,45 (card), 6,06 (bg); teks `#FCFDFD` di atasnya 6,45 |
| `--success` / `--success-subtle` | `#3A7A0C` / `#EDF5E4` | berhasil, hadir, sertifikat | 4,73 (di subtle), 5,19 (card), 4,88 (bg) |
| `--warning` / `--warning-subtle` | `#8A5300` / `#FDF0D5` | menunggu bayar, tertunda | 5,61 (di subtle), 6,21 (card), 5,83 (bg) |
| `--radius` | `.625rem` | radius dasar | |

### 2.2 Token turunan (keputusan M1-a, terverifikasi)

| Token | Hex | Peran | Kontras |
|---|---|---|---|
| `--primary-hover` | `#08525D` | hover tombol primary | 8,68 dengan `#FCFDFD` |
| `--primary-strong` | `#07464F` | active, judul di sampul tipografis | 10,31 dengan `#FCFDFD`; 9,01 di accent |
| `--accent` | `#E3F0F1` | latar terpilih, hover ghost, sampul tipografis | primary 5,94; foreground 15,09 |
| `--accent-foreground` | `#07464F` | teks di atas accent | 9,01 |
| `--info` / `--info-subtle` | `#0A6370` / `#E6F2F3` | info memakai keluarga primary + ikon | 6,06 |
| `--destructive-hover` | `#921C13` | hover tombol destructive | 8,59 dengan `#FCFDFD` |
| `--destructive-subtle` | `#FDECEA` | latar galat inline | destructive 5,75 |
| `--warning-strong` | `#5C3800` | teks banner sandbox | 9,21 di warning-subtle |
| `--qr-dark` / `--qr-light` | `#0E1B1D` / `#FFFFFF` | modul QR dan quiet zone | 17,60 |

Pemetaan shadcn: `--popover` = card, `--secondary` = muted, `--secondary-foreground` = foreground, `--sidebar*` mengikuti card/foreground/primary/accent/border/ring. Blok `.dark` bawaan shadcn dihapus; `:root { color-scheme: light }`.

### 2.3 Chart ramp

| Token | Hex | Kontras non-teks di card | Aturan |
|---|---|---|---|
| `--chart-1` | `#6FB9C3` | 2,19 **GAGAL** | tidak boleh jadi satu-satunya penanda data; bila dipakai sebagai isi bar/area wajib garis tepi 1px `--chart-3` + label nilai langsung (teks foreground di atasnya 7,88). Dipakai terakhir. |
| `--chart-2` | `#3C9DAA` | 3,12 | lulus |
| `--chart-3` | `#13808F` | 4,57 | lulus; teks `#FCFDFD` di atasnya 4,57 |
| `--chart-4` | `#0A6370` | 6,80 | warna seri tunggal (funnel, tren hadir) |
| `--chart-5` | `#07464F` | 10,31 | lulus |

Urutan seri: 4, 2, 5, 3, lalu 1. Setiap chart punya judul berupa pertanyaan, label nilai langsung, dan tabel data alternatif (`<details>` "Lihat data").

### 2.4 Disiplin aksen

Primary hanya untuk: (1) satu aksi utama per layar atau kartu, (2) tautan, (3) langkah aktif/terpilih, (4) seri chart utama. Fokus memakai `--ring`. Primary tidak dipakai untuk ikon dekoratif, latar section, atau garis hiasan.

### 2.5 Tone status

| Tone | Latar | Teks + ikon | Kontras |
|---|---|---|---|
| success | `#EDF5E4` | `#3A7A0C` | 4,73 |
| warning | `#FDF0D5` | `#8A5300` | 5,61 |
| info | `#E6F2F3` | `#0A6370` | 6,06 |
| danger | `#FDECEA` | `#B42318` | 5,75 |
| neutral | `#E9EEEE` | `#4B5B5E` | 6,06 |

## 3. Tipografi

Self-host lewat Fontsource (versi dipin eksplisit oleh agen web, subset latin, `font-display: swap`):
- `@fontsource/bricolage-grotesque` 700, 800: display, h1 sampai h3, angka KPI, sampul tipografis, blok tanggal. Tidak untuk teks isi, label, atau tombol.
- `@fontsource/atkinson-hyperlegible-next` 400, 700: semua teks lain termasuk tombol (700) dan label. Hanya 400 latin yang di-preload.
- `@fontsource/atkinson-hyperlegible-mono` 400: hanya diimpor di chunk halaman tiket dan VA (kode tiket pendek, nomor VA, referensi pembayaran). ID teknis di panel (request_id, correlation_id) memakai stack sistem `ui-monospace`, tanpa unduhan font.

Stack:
- display: `"Bricolage Grotesque", ui-sans-serif, system-ui, sans-serif`
- sans: `"Atkinson Hyperlegible Next", ui-sans-serif, system-ui, -apple-system, "Segoe UI", Roboto, sans-serif`
- code: `"Atkinson Hyperlegible Mono", ui-monospace, SFMono-Regular, Menlo, Consolas, monospace`
- mono (sistem): `ui-monospace, SFMono-Regular, Menlo, Consolas, monospace`

### Skala (mobile, lalu md ke atas)

| Token | Ukuran/tinggi baris | Berat | Font | Pakai |
|---|---|---|---|---|
| display | 40/44, md 56/60 (`clamp(2.5rem, 1.6rem + 3.2vw, 3.5rem)`) | 800, tracking -0.02em | Bricolage | judul beranda, sampul poster besar |
| h1 | 32/38, md 40/46 | 800, tracking -0.015em | Bricolage | satu per halaman, target fokus rute |
| h2 | 24/30, md 28/34 | 700 | Bricolage | judul bagian, judul kartu tiket |
| h3 | 20/26, md 22/28 | 700 | Bricolage | judul kartu event, judul dialog |
| kpi | 32/36, md 36/40 | 800, `tabular-nums` | Bricolage | angka KPI, "Total bayar" |
| body-lg | 18/28 | 400 | Atkinson | paragraf pembuka, deskripsi event |
| body | 16/24 | 400 | Atkinson | teks dasar; input selalu 16px agar iOS tidak zoom |
| body-strong | 16/24 | 700 | Atkinson | label tombol, penekanan, judul status |
| sm | 14/20 | 400/700 | Atkinson | teks bantu, label form, sel tabel, badge |
| xs | 13/18 | 400/700 | Atkinson | metadata, label bottom nav. Tidak ada teks di bawah 13px |
| code-lg | 22/28, tracking .12em | 400 | Atkinson Mono | kode tiket pendek, nomor VA (dikelompokkan per 4) |
| code-sm | 14/20 | 400 | Atkinson Mono | referensi pembayaran di halaman tiket/VA |

Aturan: sentence case untuk judul dan tombol; prosa maksimal 68ch; angka di tabel, KPI, dan harga memakai `tabular-nums`; tanpa label huruf kapital bertracking lebar (eyebrow); tanpa heading monospace.

## 4. Spasi dan grid

Basis 4px, memakai skala bawaan Tailwind (`1` = 4px).

| Pemakaian | Nilai |
|---|---|
| Gutter halaman | 16px (< 640), 24px (640+), 32px (1024+) |
| Kontainer publik | maks 72rem; teks baca maks 40rem; form auth maks 26rem |
| Kontainer peserta | maks 48rem (satu kolom fokus) |
| Kontainer panel/admin | cair, maks 90rem |
| Padding kartu | 16px mobile, 24px md+ |
| Jarak elemen terkait | 8 sampai 12px |
| Jarak antar grup | 24 sampai 32px |
| Jarak antar section publik | 48px mobile, 80px desktop, boleh bervariasi menurut konten |
| Tinggi kontrol utama | 44px (minimum mutlak target 24 x 24 px) |

Breakpoint Tailwind bawaan: sm 640, md 768, lg 1024, xl 1280. Desain mulai dari 360px dan diuji di 320px tanpa scroll horizontal.

## 5. Radius

| Token | Nilai | Dipakai untuk |
|---|---|---|
| `--radius-sm` | `calc(var(--radius) - 4px)` = 6px | badge, chip (bukan pill) |
| `--radius-md` | `calc(var(--radius) - 2px)` = 8px | tombol, input, panel QR putih |
| `--radius-lg` | `var(--radius)` = 10px | kartu, toast, banner inline, tabel |
| `--radius-xl` | `calc(var(--radius) + 4px)` = 14px | dialog, sheet, kartu tiket |
| full | 9999px | avatar, switch, lingkar stepper saja |

Larangan: bentuk pill pada tombol, input, kartu, atau badge.

## 6. Bayangan dan elevasi

Default datar: kartu = `--card` + border 1px `--border`, tanpa bayangan.

| Token | Nilai | Dipakai untuk |
|---|---|---|
| `--shadow-1` | `0 1px 2px rgb(14 27 29 / 0.06)` | header lengket saat digulir, bar CTA lengket, kartu tiket QR |
| `--shadow-2` | `0 8px 24px -8px rgb(14 27 29 / 0.18), 0 2px 4px rgb(14 27 29 / 0.06)` | popover, dropdown, toast |
| `--shadow-3` | `0 24px 48px -12px rgb(14 27 29 / 0.28)` | dialog, sheet; overlay `rgb(14 27 29 / 0.48)` |

Tanpa glow, tanpa `backdrop-filter`.

## 7. Gerak

- Durasi: 120ms (hover, tekan), 180ms (popover, toast, cross-fade status), 240ms (dialog, sheet, stepper berganti langkah).
- Easing masuk `cubic-bezier(0.2, 0, 0, 1)`, keluar `cubic-bezier(0.4, 0, 1, 1)`.
- Boleh: cross-fade kartu status saat journey berubah, toast bergeser 8px, dialog fade + scale 0.98 ke 1, spinner di dalam tombol selama request berjalan (berhenti saat selesai).
- Dilarang: pulse/loop dekoratif, parallax, fade-up per elemen saat scroll, skeleton shimmer (skeleton statis warna muted).
- `prefers-reduced-motion: reduce`: semua transform dimatikan, transisi hanya opacity maksimal 120ms, spinner diganti ikon statis + teks, `scroll-behavior: auto`.

## 8. Ikon

Phosphor (`npx shadcn migrate icons`), weight regular 20px di tombol/nav, 24px di kartu status, bold 16px di StatusBadge. Ikon dekoratif `aria-hidden="true"`; tombol ikon wajib `aria-label`. Tanpa ikon sparkle/magic/robot, tanpa emoji. Tombol Google memakai logo G resmi (SVG asli, tidak diwarnai ulang). Panah hanya pada tombol yang meninggalkan situs (ke Tripay): `ArrowSquareOut` di kanan.

Pemetaan journey (label di MICROCOPY §9):

| journey.code | Tone | Ikon Phosphor | Langkah stepper |
|---|---|---|---|
| awaiting_payment | warning | ClockCountdown | Bayar aktif |
| ticket_pending | info | HourglassHigh | Tiket aktif |
| ticket_pending + delayed | warning | WarningCircle | Tiket aktif (tertunda) |
| ticket_issued | info | Ticket | Hadir aktif |
| ticket_issued + ready_to_scan | info | QrCode | Hadir aktif |
| checked_in | success | CheckCircle | Sertifikat aktif |
| certificate_issued | success | Certificate | semua selesai |
| absent | neutral | MinusCircle | berhenti di Hadir |
| expired | neutral | CalendarX | berhenti di Bayar |
| cancelled | neutral | XCircle | berhenti di langkah terakhir |
| refunded | neutral | ArrowUUpLeft | berhenti |

## 9. Komponen

### 9.1 Button

| Varian | Latar | Teks | Hover | Pakai |
|---|---|---|---|---|
| primary | primary | `#FCFDFD` | primary-hover, active primary-strong | satu aksi utama per layar/kartu |
| secondary | muted | foreground | `#DCE3E4` | aksi pendamping |
| outline | card + border 1px input | foreground | muted | aksi netral di kartu (Salin, Unduh) |
| ghost | transparan | foreground | accent | aksi baris tabel, toolbar |
| destructive | destructive | `#FCFDFD` | destructive-hover | hanya di dialog konfirmasi |
| link | transparan | primary, garis bawah offset 3px | garis bawah tebal | navigasi inline |

Ukuran: sm 36px (px 12, 14/700, hanya desktop padat), md 44px (px 16, 16/700, default), lg 52px (px 20, CTA halaman event dan checkout), icon 44 x 44 (sm 36 x 36). Tombol primary di form dan bar CTA lengket full width di mobile.

Keadaan: fokus = ring 2px `--ring` + offset 2px warna latar. Nonaktif = latar muted, teks muted-foreground; pakai `aria-disabled` bila alasan perlu tetap terbaca (mis. "Kuota penuh"). Loading = spinner 16px menggantikan ikon depan, label berganti sesuai MICROCOPY ("Memproses…"), lebar dikunci, `aria-busy="true"`, klik ganda diblok (pembayaran memakai Idempotency-Key).

### 9.2 Input dan form

- Label 14/700 di atas field, selalu terlihat; field opsional ditandai "(opsional)". Placeholder hanya contoh format jujur (`nama@email.com`), warna muted-foreground (6,97:1).
- Field: tinggi 44px, px 12, latar card, border 1px input, radius md, teks 16px. Fokus: ring 2px + border primary.
- Teks bantu 14px muted-foreground di bawah, ditautkan `aria-describedby`.
- Galat: border 2px destructive + ikon WarningCircle + pesan 14px destructive di bawah field, `aria-invalid="true"`. Form lebih dari 3 field menampilkan ringkasan galat di atas (tautan ke tiap field) dan fokus pindah ke ringkasan.
- Nonaktif: latar muted, teks muted-foreground. Read-only: latar muted, border `--border`.
- Checkbox/radio: kotak 20px dalam area klik 44px (label ikut bisa diklik), border input, tercentang latar primary + centang `#FCFDFD`. Checkbox consent tidak pernah tercentang di awal.
- OTP: satu input, `autocomplete="one-time-code" inputmode="numeric" pattern="[0-9]*" maxlength="6"`, 24px/700 tabular, tracking .4em, rata tengah. Tempel 6 digit diizinkan, kirim lewat tombol (tidak auto-submit). Di bawahnya jam berlaku absolut dan tombol kirim ulang dengan hitung mundur.
- Kata sandi: tombol "Tampilkan"/"Sembunyikan" dengan `aria-pressed`; paste dan password manager tidak diblok.
- `datetime-local`: teks bantu "Waktu dalam WIB"; ditafsirkan Asia/Jakarta, dikirim ISO `+07:00`.
- Metode pembayaran: grup kartu radio (QRIS, lalu Virtual Account, lalu E-wallet), tiap kartu min 56px: ikon kanal (cache lokal), nama kanal; total bayar muncul setelah dipilih.

### 9.3 Card event

1. **Sampul** rasio 3:2: poster (`object-fit: cover`, alt "Poster {judul}") atau sampul tipografis: latar accent, judul Bricolage 800 warna primary-strong (9,01:1) maks 3 baris, blok tanggal kiri atas (angka Bricolage 800 32px + bulan 14/700 sentence case, mis. "Okt"). Sampul tipografis `aria-hidden` karena judul sudah ada sebagai teks.
2. **Isi**: judul h3 (clamp 2 baris); baris meta masing-masing satu baris dengan ikon (CalendarBlank waktu, MapPin tempat, UsersThree penyelenggara). Tanpa pemisah titik tengah.
3. **Kaki**: harga kiri ("Gratis" atau "Rp25.000", 16/700); kanan sisa kuota (tone warning bila sisa 10 kursi atau kurang) atau StatusBadge bila pengguna sudah terdaftar.

Seluruh kartu satu tautan (stretched link `a::after { inset: 0 }`), tanpa elemen interaktif bersarang. Hover: border jadi warna input + judul bergaris bawah. Fokus: ring di kartu. Data seed: chip "Data contoh" di pojok kanan atas sampul. Grid: 1 kolom mobile, 2 kolom md, 3 kolom lg; di beranda event terdekat tampil sebagai kartu unggulan horizontal (sampul kiri, detail kanan).

### 9.4 StatusBadge

`inline-flex`, gap 6px, px 8, py 2, radius sm, teks 14/700 (varian sm 13/700), ikon bold 16px `aria-hidden`, latar dan teks dari tabel tone §2.5. Selalu ikon + label teks; label dari MICROCOPY. Tidak interaktif, tanpa titik, tanpa pulse.

### 9.5 Stepper journey

- Langkah berbayar: Daftar, Bayar, Tiket, Hadir, Sertifikat. Gratis: Daftar, Tiket, Hadir, Sertifikat.
- Markup `<ol aria-label="Tahapan pendaftaran">`; langkah aktif `aria-current="step"`; tiap langkah punya teks sr-only keadaan ("selesai", "sedang berlangsung", "belum", "berhenti").
- Visual: vertikal di mobile, horizontal md+. Lingkar 32px, ikon 20px, penghubung 2px.
  - Selesai: lingkar success-subtle + CheckCircle success; penghubung success.
  - Aktif: border 2px primary, ikon primary, label 700.
  - Belum: border 1px input (3,48:1), label muted-foreground; penghubung `--border` (dekoratif, keadaan dibawa teks).
  - Berhenti (expired, cancelled, refunded, absent): lingkar muted + ikon keadaan (§8) muted-foreground + label status.
- Di bawahnya **kartu status**: judul 18/700 + teks bantu 16px muted-foreground (dua baris, MICROCOPY §9), baris tenggat bila ada, CTA dari `next_action`. Kontainer `aria-live="polite"`, hanya mengumumkan saat judul berubah (bukan tiap polling). Teks "Diperbarui {n} detik lalu" muted 13px.
- Varian ringkas di daftar `/app`: StatusBadge + teks bantu saja.

### 9.6 KPI card

Label 14/700 muted-foreground, nilai Bricolage 800 32/36 tabular, konteks 14px muted-foreground ("dari 120 kursi"), bar progres opsional (tinggi 6px, track muted, isi primary, `aria-hidden` karena angka sudah tertulis). Tanpa delta kecuali periode pembanding nyata dan disebut. Data seed diberi chip "Data contoh". Grid 2 kolom mobile, 4 kolom lg.

Penghitung "Hadir sekarang": angka diperbarui lewat refetch (bukan increment klien). Penanda live = teks "Langsung" + titik solid success 8px, hanya selama koneksi SSE hidup, tanpa pulse; saat terputus berganti teks fallback polling. Pengumuman pembaca layar dibatasi maksimal sekali per 30 detik.

### 9.7 Table

- Di dalam kartu ber-border, radius lg. Header latar muted, 14/700, sticky di kontainer scroll. Sel 14/20, py 12, px 12, tinggi baris min 48px, pemisah `--border`, hover baris latar background, baris terpilih accent.
- Angka dan uang rata kanan, `tabular-nums`. Tanggal "24 Okt 2026, 09.12 WIB". ID panjang dipotong tengah + tombol salin. Nama panjang membungkus.
- Sortir: tombol di header dengan `aria-sort`. `<th scope="col">`, caption sr-only.
- Kolom dipilih dari keputusan pengguna (peserta: Nama, Status, Pembayaran, Kehadiran, Sertifikat, aksi "Lihat 360"), field penentu di kiri.
- Di bawah md tabel menjadi daftar kartu: field utama sebagai judul, 2 sampai 3 pasangan label: nilai, aksi full width. Tabel lebar yang tak terhindarkan (audit, admin) scroll horizontal di dalam kontainer `role="region" tabindex="0"` ber-label.
- Keadaan: loading (5 baris skeleton statis), kosong (penyebab + satu aksi), filter kosong, galat ("Coba lagi"). Paginasi "Sebelumnya"/"Berikutnya" + teks posisi (MICROCOPY).

### 9.8 Toast

Bawah tengah di mobile (di atas bar CTA/bottom nav, ikut safe area), kanan bawah di desktop; lebar maks 24rem; latar card + border + shadow-2, ikon tone + teks 14/20. Tombol tutup target 32px. Sukses/info hilang 5 detik, peringatan 8 detik, galat bertahan sampai ditutup; jeda saat hover/fokus. Maks 3 bertumpuk. `role="status"` untuk sukses/info, `role="alert"` untuk galat. Info yang butuh tindakan memakai banner inline atau dialog, bukan toast.

### 9.9 Dialog

Radix Dialog/AlertDialog. Lebar maks 28rem (konfirmasi) atau 40rem (form), mobile selebar layar dikurangi 32px; form panjang memakai sheet bawah. Padding 24, judul h3, deskripsi body muted-foreground. Aksi: desktop rata kanan [Batal (outline)] [Aksi utama]; mobile bertumpuk full width, aksi utama di atas. Fokus terkunci; fokus awal ke field pertama, atau ke "Batal" pada dialog merusak; Esc menutup dialog non-merusak; fokus kembali ke pemicu. Dialog merusak memakai AlertDialog dengan tombol destructive.

### 9.10 Banner sandbox dan banner inline

- **Banner sandbox global**: strip full width paling atas (di atas header), tidak bisa ditutup, tampil di semua halaman selama `CERT_OFFICIAL=false` dan selalu di checkout. Latar warning-subtle `#FDF0D5`, teks warning-strong `#5C3800` (9,21:1) 14/20, ikon Flask 20px `#8A5300`, py 8, min tinggi 40px, membungkus di mobile (tidak dipotong). `role="note"`, `aria-label="Pemberitahuan prototipe"`. Teks di MICROCOPY §15.
- **Banner inline (Alert)**: tone info/success/warning/danger, radius lg, padding 12/16, ikon + judul 16/700 + isi 14/20 + tautan aksi opsional. Tanpa garis warna di tepi kiri; tone dibawa latar + ikon + judul.

### 9.11 Kartu tiket QR

- Maks 24rem, rata tengah, radius xl, border + shadow-1 (satu-satunya kartu terangkat di halaman tiket).
- Bagian info: judul event h2, waktu, tempat, "Atas nama" + nama 16/700, StatusBadge.
- Sobekan: garis putus-putus 2px `--border` + dua takik setengah lingkaran warna latar, `aria-hidden`.
- Bagian QR: panel `#FFFFFF` radius md; `QRCodeSVG` level M, `marginSize` 4, 264px di mobile (minimal 240px), fg `#0E1B1D`; `role="img"` + `aria-label` "Kode QR tiket {event}". Di bawahnya kode pendek Atkinson Mono 22/28 tracking .12em dikelompokkan 4-4, bisa diseleksi, tombol outline "Salin kode", teks bantu kecerahan layar.
- QR hanya dirender saat journey `ticket_issued`. Keadaan lain menampilkan kartu status di tempat QR (checked_in: "Sudah hadir pukul {jam} WIB").
- Tanpa efek holografis, shimmer, atau animasi kecerahan.

**Kartu pembayaran (VA/QRIS)**: "Total bayar" gaya kpi; nama kanal; nomor VA Atkinson Mono 22px per 4 digit + "Salin nomor"; QRIS dirender di panel putih min 240px; "Berlaku sampai {jam} WIB" + sisa waktu relatif; instruksi Tripay sebagai `<ol>` teks biasa (`allow_html=0`); tombol "Cek status" (throttle 30 detik, label hitung mundur).

### 9.12 Pendukung

- Chip "Data contoh": badge neutral + ikon Database, tooltip penjelasan (MICROCOPY §15).
- Empty state: ikon relevan 32px muted-foreground, judul 18/700, isi 16px muted-foreground, satu aksi.
- Skeleton: blok muted statis.
- Pemilih org (panel): combobox di header, nama penyelenggara + peran.
- Bottom nav peserta: 5 item, tinggi 56px + safe area, ikon 24 + label 13px, aktif = primary + ikon weight fill, `aria-current="page"`.
- Hitung mundur: teks diperbarui tiap menit (tiap detik hanya di menit terakhir), `aria-live="off"`; pengumuman polite saat sisa 5 menit dan 1 menit.
- Tombol salin: label berganti "Tersalin" 2 detik + ikon Check, diumumkan polite.

## 10. Pola layout (mobile-first)

### Kerangka global
Banner sandbox, header (56px mobile, 64px desktop: logo UNIPI tinggi 32px + nama aplikasi Bricolage 700 18px di kiri, nav di kanan), lalu `<main id="konten">`. Skip link "Lewati ke konten utama" jadi elemen fokus pertama. `scroll-padding-top: 96px; scroll-padding-bottom: 88px` agar fokus tidak tertutup header atau bar lengket.

### Publik
- `/`: bukan hero SaaS. (1) h1 display + satu kalimat + tautan "Lihat semua event"; (2) "Event terdekat" sebagai kartu unggulan; (3) daftar event berikutnya; (4) "Cara ikut event" sebagai daftar bernomor 4 langkah nyata (bukan ikon bulat); kaki satu baris tautan (Privasi, Tentang prototipe) + nama pengendali data.
- `/events`: input cari + filter (Semua, Gratis, Berbayar, Penyelenggara), daftar Card event.
- `/events/:slug`: mobile satu kolom (sampul, judul, meta, deskripsi, lokasi, penyelenggara) + bar CTA lengket bawah (latar card, border atas, shadow-1, padding 12 + safe area: harga + CTA sesuai keadaan + baris tenggat). lg: 2 kolom (konten 8/12, aside 4/12 lengket top 96px berisi kartu CTA).
- Auth (`/login`, `/register`, `/lupa-password`, `/reset-password`, `/verifikasi-email`): satu kartu maks 26rem di tengah; tautan Privasi di `/login`.
- `/verify/:code`: satu kartu: StatusBadge, nama, event, tanggal, nomor sertifikat.

### Peserta `/app`
- Mobile: header + bottom nav (Pendaftaran, Tiket, Sertifikat, Aktivitas, Profil). md+: tab di bawah header, konten maks 48rem.
- `/app`: kartu "Langkah berikutnya" untuk pendaftaran paling mendesak (tenggat bayar, lalu tiket siap, lalu sertifikat), lalu daftar pendaftaran (StatusBadge + teks bantu).
- `/app/pendaftaran/:id` (return_url Tripay): stepper + kartu status + kartu pembayaran + aksi.
- Tiket: kartu tiket QR sebagai objek utama layar.
- Profil: data diri, akun Google tertaut, hak atas data (unduh, hapus), persetujuan.

### Panel `/panel/:org`
- Header dengan pemilih org; lg+: sidebar 256px (Ringkasan, Event, Peserta, Gerbang & perangkat, Dana & sponsor, Audit, Pengembalian dana); di bawah lg: tombol menu membuka sheet kiri. Pemilih event di atas halaman per event.
- Ringkasan event disusun dari keputusan panitia: "Perlu tindakan" dulu (hanya bila ada isinya), lalu KPI (Pendaftar, Lunas, Hadir sekarang, Sertifikat terbit), funnel bar horizontal satu warna chart-4 dengan label langsung, lalu widget "Pemindaian terbaru, sumber: Absensi".
- Peserta: tabel + filter status journey + cari; baris membuka view 360 (sheet kanan di lg+, halaman sendiri di mobile): kartu status + timeline audit dengan badge source_system dan ID permintaan (mono sistem) + tombol "Cek sinkron mitra".
- Form CRUD event: satu kolom maks 40rem, fieldset bergrup, bar simpan lengket di mobile.

### Admin `/admin`
Kerangka sama dengan panel, nav: Pengguna, Organisasi, Integrasi, Verifikasi audit. Integrasi mengurutkan yang bermasalah dulu: jumlah DLQ + "Kirim ulang", tabel webhook gagal + coba ulang, baru grid kesehatan layanan (StatusBadge + waktu cek terakhir).

## 11. Palet scanner (gelap, terpisah)

Hanya untuk UI scanner dan halaman pasang perangkat milik absensi (`color-scheme: dark` di halaman itu saja).

| Token | Hex | Pakai | Kontras |
|---|---|---|---|
| `--sc-chrome` | `#0B1416` | latar, bingkai kamera | |
| `--sc-surface` | `#15232A` | panel input manual, sheet | |
| `--sc-text` | `#F2F6F6` | teks utama | 17,13 (chrome), 14,77 (surface) |
| `--sc-text-muted` | `#A7B6B9` | teks bantu | 8,91 (chrome), 7,69 (surface) |
| `--sc-valid` | `#2F6B0A` | VALID, teks `#FFFFFF` | 6,50 |
| `--sc-used` | `#FFC21A` | SUDAH DIPAKAI (DUPLIKAT), teks `#141100` | 11,70 |
| `--sc-rejected` | `#A8201A` | DITOLAK (semua penolakan), teks `#FFFFFF` | 7,28 |
| `--sc-pending` | `#3E5468` | MENUNGGU SINYAL (biru-abu netral), teks `#FFFFFF` | 7,86 |
| `--sc-neutral` | `#33464B` | ALREADY_RECORDED, toast netral, teks `#FFFFFF` | 9,91 |
| `--sc-ring` | `#7FD3DF` | fokus | 10,91 (chrome), 9,41 (surface) |
| `--sc-viewfinder` | `#FFFFFF` | sudut bidik | 18,65 |

Catatan kontras: VALID (2,87:1) dan DITOLAK (2,56:1) terhadap chrome gagal 3:1 sebagai non-teks, jadi panel hasil wajib menutupi seluruh viewport (`position: fixed; inset: 0`) sehingga batas dengan chrome tidak membawa makna; keadaan dibawa ikon besar + teks (minimal 6,50:1), bukan warna.

Tata letak: kamera full-bleed, bidik persegi 70vmin, bar atas (label event, label perangkat, jumlah antrean), tombol bawah "Ketik kode manual" 56px. Judul hasil 40/44 700 (teks DOM sentence case, tampil kapital lewat CSS `text-transform: uppercase` agar pembaca layar membaca kata biasa; ini judul status untuk dibaca dari jauh, bukan eyebrow), detail 20/28, tombol 56px full width. VALID kembali ke kamera setelah 1,5 detik; hasil lain harus diketuk ("Pindai berikutnya"). Region hasil `aria-live="assertive"`. Hasil offline tidak pernah tampil sebagai VALID. Reduced motion: hasil muncul tanpa animasi kilat.

Font scanner: Atkinson Hyperlegible Next woff2 400/700 di-embed di aset absensi (tanpa CDN), cadangan system-ui.

## 12. Aturan antislop (diperiksa saat review UI)

1. Satu aksen: primary `#0A6370` hanya di tempat §2.4. Tanpa warna merek kedua.
2. Tanpa em-dash di teks UI, email, dan PDF; pakai koma, titik, atau titik dua. Tanpa pemisah titik tengah (U+00B7) antara dua frasa (tulis per baris atau dengan koma). Tanpa eyebrow kapital.
3. Status selalu ikon + label teks; warna hanya penguat. Titik hanya untuk keadaan live nyata, tanpa pulse.
4. Data seed selalu berchip "Data contoh" (kartu event, KPI, tabel, feed). Angka tidak dikarang, tanpa delta palsu.
5. Tanpa dark mode, kecuali chrome scanner.
6. Tanpa gradien dekoratif, glassmorphism, glow, latar grid/titik, orb blur, ilustrasi stok, emoji, ikon sparkle/robot, panah dekoratif di tiap tombol, garis warna kiri dekoratif, badge kapsul "Baru".
7. Bayangan hanya untuk elevasi §6; radius sesuai §5.
8. Struktur mengikuti konten: tanpa logo bar, testimoni, atau pricing; beranda tanpa pola hero SaaS.
9. Setiap kontrol berfungsi; tanpa tautan mati; fitur yang belum ada tidak ditampilkan.
10. Empty, loading, dan error state menyebut penyebab + satu tindakan.
11. Placeholder jujur (`nama@email.com`), bukan data palsu yang tampak nyata.
12. Teks UI hanya dari `web/src/copy/id.ts` (turunan MICROCOPY.md); angka dan tanggal hanya lewat idfmt.

## 13. Aksesibilitas (WCAG 2.2 AA)

- `<html lang="id">`. Kontras sesuai §2 dan §11.
- Fokus: `:focus-visible` ring 2px `--ring` + offset 2px; tidak pernah `outline: none` tanpa pengganti; fokus tidak tertutup elemen lengket (2.4.11).
- Target sentuh minimal 24 x 24 px (2.5.8), kontrol utama 44px, jarak antar target kecil minimal 8px.
- Gerak: hormati `prefers-reduced-motion` (§7); tidak ada kedipan lebih dari 3 kali per detik.
- Ganti rute: fokus ke h1 (`tabindex="-1"`), `document.title` = "{judul halaman} | {APP_NAME}" (pipa hanya di judul tab, bukan di UI).
- Form: label terlihat, `autocomplete` tepat (name, email, current-password, new-password, one-time-code), galat teks + ikon, ringkasan galat; tenggat ditulis sebagai jam absolut WIB; OTP bisa ditempel (3.3.8).
- Live region: kartu status journey polite (saat judul berubah), hasil scanner assertive, toast galat alert, penghitung hadir dibatasi.
- Reflow 320px dan zoom 200% tanpa kehilangan konten; ukuran teks dalam rem.
- Ikon tanpa teks ber-`aria-label`; ikon dekoratif `aria-hidden`; poster ber-alt; sampul tipografis `aria-hidden`.
- Axe (`@axe-core/playwright`) di 6 layar kunci: `/`, `/events/:slug`, `/login`, `/app/pendaftaran/:id`, tiket, ringkasan panel.

## 14. Implementasi untuk agen web

```css
:root {
  color-scheme: light;
  --radius: 0.625rem;
  --background: #F4F6F6;  --foreground: #0E1B1D;
  --card: #FCFDFD;        --card-foreground: #0E1B1D;
  --popover: #FCFDFD;     --popover-foreground: #0E1B1D;
  --primary: #0A6370;     --primary-foreground: #FCFDFD;
  --primary-hover: #08525D; --primary-strong: #07464F;
  --secondary: #E9EEEE;   --secondary-foreground: #0E1B1D;
  --muted: #E9EEEE;       --muted-foreground: #4B5B5E;
  --accent: #E3F0F1;      --accent-foreground: #07464F;
  --destructive: #B42318; --destructive-foreground: #FCFDFD;
  --destructive-hover: #921C13; --destructive-subtle: #FDECEA;
  --success: #3A7A0C;     --success-subtle: #EDF5E4;
  --warning: #8A5300;     --warning-subtle: #FDF0D5; --warning-strong: #5C3800;
  --info: #0A6370;        --info-subtle: #E6F2F3;
  --border: #DCE3E4;      --input: #7A8B8F;          --ring: #058A9E;
  --chart-1: #6FB9C3; --chart-2: #3C9DAA; --chart-3: #13808F; --chart-4: #0A6370; --chart-5: #07464F;
  --sidebar: #FCFDFD; --sidebar-foreground: #0E1B1D; --sidebar-primary: #0A6370;
  --sidebar-primary-foreground: #FCFDFD; --sidebar-accent: #E3F0F1;
  --sidebar-accent-foreground: #07464F; --sidebar-border: #DCE3E4; --sidebar-ring: #058A9E;
}
@theme inline {
  --color-background: var(--background); --color-foreground: var(--foreground);
  --color-card: var(--card); --color-card-foreground: var(--card-foreground);
  --color-popover: var(--popover); --color-popover-foreground: var(--popover-foreground);
  --color-primary: var(--primary); --color-primary-foreground: var(--primary-foreground);
  --color-primary-hover: var(--primary-hover); --color-primary-strong: var(--primary-strong);
  --color-secondary: var(--secondary); --color-secondary-foreground: var(--secondary-foreground);
  --color-muted: var(--muted); --color-muted-foreground: var(--muted-foreground);
  --color-accent: var(--accent); --color-accent-foreground: var(--accent-foreground);
  --color-destructive: var(--destructive); --color-destructive-foreground: var(--destructive-foreground);
  --color-destructive-hover: var(--destructive-hover); --color-destructive-subtle: var(--destructive-subtle);
  --color-success: var(--success); --color-success-subtle: var(--success-subtle);
  --color-warning: var(--warning); --color-warning-subtle: var(--warning-subtle); --color-warning-strong: var(--warning-strong);
  --color-info: var(--info); --color-info-subtle: var(--info-subtle);
  --color-border: var(--border); --color-input: var(--input); --color-ring: var(--ring);
  --color-chart-1: var(--chart-1); --color-chart-2: var(--chart-2); --color-chart-3: var(--chart-3);
  --color-chart-4: var(--chart-4); --color-chart-5: var(--chart-5);
  --radius-sm: calc(var(--radius) - 4px); --radius-md: calc(var(--radius) - 2px);
  --radius-lg: var(--radius); --radius-xl: calc(var(--radius) + 4px);
  --font-display: "Bricolage Grotesque", ui-sans-serif, system-ui, sans-serif;
  --font-sans: "Atkinson Hyperlegible Next", ui-sans-serif, system-ui, -apple-system, "Segoe UI", Roboto, sans-serif;
  --font-code: "Atkinson Hyperlegible Mono", ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  --font-mono: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  --shadow-1: 0 1px 2px rgb(14 27 29 / 0.06);
  --shadow-2: 0 8px 24px -8px rgb(14 27 29 / 0.18), 0 2px 4px rgb(14 27 29 / 0.06);
  --shadow-3: 0 24px 48px -12px rgb(14 27 29 / 0.28);
  --ease-out: cubic-bezier(0.2, 0, 0, 1); --ease-in: cubic-bezier(0.4, 0, 1, 1);
}
@media (prefers-reduced-motion: reduce) {
  *, *::before, *::after { animation-duration: 1ms !important; animation-iteration-count: 1 !important;
    transition-duration: 1ms !important; scroll-behavior: auto !important; }
}
```

Catatan: shadcn v4 menulis nilai oklch; ganti dengan hex di atas. `font-code` hanya dipakai di route chunk tiket/VA (impor CSS Fontsource mono di chunk itu).

## 15. Checklist review UI

- [ ] Semua warna dari token §2/§11; pasangan baru dicek kontrasnya dan ditambahkan ke tabel.
- [ ] Primary hanya di tempat §2.4; satu aksi utama per layar.
- [ ] Status = ikon + label; tidak ada makna yang hanya lewat warna.
- [ ] Tidak ada em-dash (U+2014), titik tengah (U+00B7), emoji, eyebrow kapital di teks UI.
- [ ] Data seed berchip "Data contoh"; tidak ada angka atau delta karangan.
- [ ] Empty/loading/error menyebut penyebab + satu tindakan.
- [ ] Fokus terlihat, target minimal 24px, lolos keyboard-only, reduced motion dihormati.
- [ ] 320px tanpa scroll horizontal; tabel jadi daftar kartu di bawah md.
- [ ] Teks berasal dari `web/src/copy/id.ts`.
