# Sistem Desain Eventbemhim (MASTER)

Status: arah B "Teal Berani", berlaku sejak 2026-10-17 untuk `web/`. Berkas ini sumber kebenaran visual web; salinan teks ada di `docs/design/MICROCOPY.md`; nilai token hidup di `web/src/index.css` (`:root` dan `@theme inline`, salinannya di §14). Token diubah di kedua tempat sekaligus, dan setiap pasangan warna baru dihitung ulang kontrasnya.

**Asal keputusan.** User memilih arah B dari delapan opsi pada kanvas desain "Pilihan Tampilan EventBEMHIM": A Editorial Kampus, B Teal Berani, C Bento Ceria, D Festival Tiket, E Swiss Minimal, F Malam Premium, G Neo-Brutal Kampus, dan H Nusantara. Setiap opsi berisi dua papan, yaitu beranda dan "Tiket dan panel" (tiket di layar HP dan cuplikan panel panitia). Acuan arah B adalah papan **B1 Beranda** dan **B2 Tiket dan panel**: mockup HTML ber-style inline yang diterjemahkan ke React, Tailwind v4, dan token, bukan disalin mentah. Arah B menggantikan arah M1-a "modern light editorial" (Bricolage dan Atkinson, satu aksen teal, radius 10px, kartu bergaris tepi).

**Hubungan dengan PLAN §7.** Tabel token, daftar font, dan aturan "satu aksen warna" di PLAN §7 ditulis sebelum pilihan user. Untuk `web/`, arah B yang berlaku; PLAN §7 perlu diselaraskan oleh orkestrator. Yang tidak berubah oleh arah B: palet dan font UI scanner absensi (§11), PDF sertifikat (TTF Bricolage Grotesque dan Atkinson Hyperlegible di backend), dan slide (Calibri/Arial, aksen teal).

Konteks pemakai: peserta mahasiswa (mayoritas HP, sinyal kampus tidak stabil), panitia BEM/HIMA (laptop dan HP), petugas gerbang (HP, cahaya luar ruang), dosen penguji (demo di proyektor).

## 1. Arah visual: Teal Berani

"Portal event kampus yang percaya diri." Teal UNIPI `#0A6370` dipakai sebagai permukaan besar (header, hero, pita judul halaman, KPI sorotan), bukan sekadar aksen. Lime `#D4F06A` (token `spark`) menjadi sorotan tindakan: CTA utama, badge siap atau valid, angka sorotan di atas ink. Ink `#0F2A22` (hijau-teal sangat gelap) dipakai untuk teks, bilah sandbox, footer, dan kartu sorotan gelap. Kartu putih membulat besar dengan bayangan lembut tanpa garis tepi, di atas latar tint `#F2F6F5`. Judul dan angka memakai Bricolage Grotesque, isi memakai Plus Jakarta Sans, kode memakai JetBrains Mono.

Motif identitas (dipakai terbatas, semuanya dekoratif):
1. **Motif tiket (perforasi)**: garis putus-putus 2px dan dua takik setengah lingkaran berwarna permukaan di luar kartu (komponen `Perforation`, §9.13). Dipakai di kartu tiket QR, kaki kartu event, potongan tiket di `/app`, kartu "Langkah berikutnya", kartu status view 360, rincian event di panel, kartu auth, dan hasil `/verify`.
2. **Ubin tanggal**: hari, angka tanggal Bricolage 800 besar, lalu bulan dan tahun. Teal (bawaan), lime (Sedang berlangsung), abu bergaris putus (selesai atau batal), putih (di atas teal). Tanggal lengkap selalu tertulis juga sebagai teks.
3. **Pita teal**: header teal bersambung ke pita judul halaman (h1 putih, sudut bawah membulat), lalu kartu pertama naik menimpa tepi bawah pita, meniru tiket di mockup HP.
4. **Pola cincin**: lingkaran luar bertitik dan lingkaran dalam bergaris dengan opasitas rendah, hanya di permukaan teal (hero beranda, pojok pita).
5. **Tumpukan tiket mini miring** di hero desktop: kartu ink, kartu lime, dan tiket putih berpola mirip QR yang sengaja tidak bisa dipindai; isinya event dari API.

Dial: DENSITY publik 3/10, peserta 4/10, panel/admin 5/10. RHYTHM 4 (bagian beranda bervariasi sesuai konten). MOTION 2 (hover, transisi status, tanpa loop).

Bukan arah ini: gradien (termasuk *gradient wash*), glassmorphism, glow, `backdrop-filter`, latar grid atau titik, bento, foto atau ilustrasi stok, emoji, dark mode (kecuali scanner).

## 2. Token warna

Kontras dihitung dengan rumus luminans relatif WCAG 2.2 (skrip, 71 pasangan) dan delapan pasangan kunci dicek silang dengan tool `antislop-contrast check_contrast` (hasil identik: 11,98; 5,43; 1,27; 5,30; 5,54; 3,74; 8,64; 3,55). Syarat: teks 4,5:1, teks besar (24px ke atas, atau 18,66px tebal) 3:1, non-teks 3:1.

### 2.1 Dasar dan merek

| Token (kelas) | Hex | Peran | Kontras terverifikasi |
|---|---|---|---|
| `--background` (`bg-background`) | `#F2F6F5` | latar halaman (tint) | |
| `--card`, `--popover` (`bg-card`) | `#FFFFFF` | kartu, input, dialog, menu | |
| `--foreground` = `--ink` (`text-foreground`, `text-ink`) | `#0F2A22` | teks utama | 14,02 (background), 15,28 (card), 12,98 (muted), 12,83 (accent) |
| `--primary` (`bg-primary`, `text-primary`) | `#0A6370` | warna merek: header, hero, pita, KPI teal, tombol `teal`, tautan, langkah aktif | sebagai teks 6,36 (background), 6,93 (card), 5,88 (muted), 5,82 (accent) |
| `--primary-foreground` | `#FFFFFF` | teks di atas teal | 6,93 |
| `--primary-hover` | `#08525D` | hover tombol teal dan tautan | putih 8,84; sebagai teks di card 8,84 |
| `--primary-strong` | `#07464F` | keadaan active, teks pil putih aktif di pita | putih 10,51; di card 10,51 |
| `--spark` (`bg-spark`) | `#D4F06A` | lime: CTA utama, badge success, sorotan | sebagai teks hanya di teal 5,43 atau ink 11,98 |
| `--spark-foreground` | `#0F2A22` | teks di atas lime (selalu ink) | 11,98 |
| `--spark-hover` | `#C6E352` | hover tombol lime | ink 10,56 |
| `--ink` (`bg-ink`) | `#0F2A22` | bilah sandbox, footer, KPI ink, kartu "Total bayar", chip live | |
| `--ink-foreground` | `#FFFFFF` | teks di atas ink | 15,28 |
| `--ink-muted` (`text-ink-muted`) | `#CFE6E3` | teks redup di atas teal atau ink | 5,30 (primary), 11,70 (ink) |
| `--ink-subtle` (`text-ink-subtle`) | `#A9C4BF` | teks paling redup, **hanya di atas ink** | 8,25 (ink); di teal 3,74 GAGAL, dilarang |

### 2.2 Tint, teks sekunder, garis

| Token (kelas) | Hex | Peran | Kontras terverifikasi |
|---|---|---|---|
| `--muted` = `--secondary` (`bg-muted`) | `#E3EFED` | permukaan sekunder, jalur tab, header tabel, skeleton, ubin ikon | |
| `--accent` (`bg-accent`) | `#DDEFEC` | hover tombol outline, badge info, sorotan menu | |
| `--accent-foreground` | `#07464F` | teks di atas accent | 8,82 |
| `--muted-foreground` | `#4D625C` | teks sekunder, label, placeholder | 5,99 (background), 6,53 (card), 5,54 (muted), 5,48 (accent) |
| `--meta` (`text-meta`) | `#33463F` | baris meta kartu event, header tabel, tab tidak aktif | 9,23 (background), 10,05 (card), 8,54 (muted) |
| `--border` | `#D5E3E0` | garis pemisah dan perforasi (dekoratif) | 1,32, tidak pernah satu-satunya batas kontrol |
| `--input` | `#7A8B8F` | garis kontrol form | 3,55 (card), 3,26 (background) |
| `--ring` | `#0A6370` | cincin fokus di permukaan terang | 6,36 (background), 6,93 (card), 5,88 (muted) |
| `--ring-inverse` | `#FFFFFF` | cincin fokus di teal/ink (utilitas `surface-inverse`) | 6,93 (primary), 15,28 (ink) |
| `--radius` | `1.25rem` | radius dasar (§5) | |

### 2.3 Status

| Token | Hex | Peran | Kontras terverifikasi |
|---|---|---|---|
| `--success` / `--success-subtle` | `#3F5F0A` / `#EEF6CF` | teks sukses; badge success memakai lime (§2.6) | 7,36 (card), 6,56 (di subtle); putih di success 7,36 |
| `--warning` / `--warning-subtle` | `#6B4A00` / `#FFF1CC` | menunggu bayar, sisa kursi sedikit, banner checkout, tenggat | 7,18 (di subtle), 8,06 (card) |
| `--warning-strong` | `#563B00` | teks peringatan tegas | 9,25 (di warning-subtle) |
| `--info` / `--info-subtle` | `#0A6370` / `#DDEFEC` | info memakai keluarga teal dan ikon | 5,82 |
| `--destructive` (alias `rust`, `danger`) | `#8A2B0B` | SUDAH DIPAKAI, galat, aksi berisiko | putih di atasnya 8,64; sebagai teks di card 8,64 |
| `--destructive-hover` | `#6E2209` | hover tombol rust | putih 11,08 |
| `--destructive-subtle` | `#FBEAE3` | latar galat form | destructive 7,40 |
| `--neutral` / `--neutral-foreground` | `#ECEFEE` / `#555B59` | Kedaluwarsa, Selesai, Event dibatalkan, Pendaftaran dibatalkan, Draf | 6,00 (di neutral), 6,94 (card) |
| `--neutral-border` | `#8C9592` | garis putus badge netral dan chip Data contoh | 3,08 (card); 2,66 di neutral, dekoratif karena keadaan dibawa ikon dan teks |
| `--qr-dark` / `--qr-light` | `#0F2A22` / `#FFFFFF` | modul QR dan zona tenang | 15,28 |

Pemetaan shadcn: `--popover` = card, `--secondary` = muted, `--secondary-foreground` = ink, `--sidebar*` mengikuti card, ink, primary, accent, border, dan ring. Tidak ada blok `.dark`; `:root { color-scheme: light }`. Token scanner `--sc-*` (§11) ikut disimpan di `index.css` agar token tetap satu sumber.

### 2.4 Chart ramp (cadangan)

Token `--chart-1` sampai `--chart-5` (`#6FB9C3`, `#3C9DAA`, `#13808F`, `#0A6370`, `#07464F`; non-teks di card 2,23 GAGAL, 3,18, 4,65, 6,93, 10,51) dipertahankan tetapi saat ini tidak dipakai. Funnel memakai batang CSS teal di jalur tint (5,88:1) dengan angka dan persen tertulis, dan Recharts tidak diimpor. Bila chart dipakai lagi: urutan seri 4, 2, 5, 3, lalu 1; chart-1 hanya dengan garis tepi chart-3 dan label nilai langsung; judul berupa pertanyaan dan ada tabel data alternatif ("Lihat data").

### 2.5 Disiplin warna: teal, lime, ink

Arah B sengaja memakai dua warna merek, teal dan lime, menggantikan aturan "satu aksen" M1-a. Disiplinnya:
- **Teal** = identitas dan navigasi: permukaan header, hero, dan pita; tautan; langkah aktif; tombol `teal`; batang funnel; KPI teal (paling banyak satu per baris KPI); cincin fokus.
- **Lime** = sorotan tindakan dan keadaan baik: satu CTA utama per layar atau kartu (tombol `primary`), badge success (VALID, Tiket siap dipindai), nomor langkah di beranda, angka sorotan di kartu ink, titik live, garis bawah nav aktif di header, warna `::selection`.
- **Ink** = penutup dan sorotan gelap: bilah sandbox, footer, KPI ink (saldo), kartu "Total bayar", chip "Sedang berlangsung", badge "Sertifikat terbit".
- **Lime TIDAK PERNAH jadi warna teks di latar terang** (1,17:1 di background, 1,27:1 di card). Teks di atas lime selalu ink `#0F2A22` (11,98:1). Lime sebagai teks hanya di atas teal (5,43:1) atau ink (11,98:1). Wordmark di latar terang memakai "BEMHIM" teal, bukan lime.
- Batas isian lime terhadap putih hanya 1,27:1, jadi lime tidak pernah menjadi satu-satunya pembeda: tombol lime dikenali dari labelnya, badge lime selalu membawa ikon dan teks ink, dan fokusnya memakai cincin teal. Di atas teal, isian lime terbaca jelas (5,43:1).
- Tanpa warna merek ketiga. Kuning, rust, dan abu hanya untuk status.

### 2.6 Tone status (StatusBadge)

Status dibedakan ikon, teks, dan kecerahan latar (terang, sedang, gelap), bukan rona saja.

| Tone | Latar | Teks dan ikon | Kontras | Contoh |
|---|---|---|---|---|
| success | lime `#D4F06A` | ink, 800 | 11,98 | Tiket siap dipindai, hasil pindai Valid, event Terbit, perangkat Aktif, Langsung |
| info | accent `#DDEFEC` | teal | 5,82 | Tiket siap, Pembayaran diterima, Ditutup (event), Pendaftaran belum dibuka, sisa kursi, badge sumber audit |
| warning | `#FFF1CC` | `#6B4A00` | 7,18 | Menunggu pembayaran, Sisa 2 kursi, Menunggu dipasang, hasil pindai Belum dibuka dan Kedaluwarsa |
| danger | rust `#8A2B0B` | putih, 800 | 8,64 | Sudah dipakai (tampil SUDAH DIPAKAI), Dibatalkan (event), Dicabut |
| neutral | `#ECEFEE` dan garis putus 1,5px `#8C9592` | `#555B59` | 6,00 | Kedaluwarsa, Selesai, Draf, Tidak hadir, Event dibatalkan (kartu event), Pendaftaran dibatalkan, Kuota penuh |
| teal | teal | putih | 6,93 | Sudah hadir |
| ink | ink | lime, 800 | 11,98 | Sertifikat terbit |
| live | ink dan titik lime 8px pengganti ikon | putih | 15,28 | Sedang berlangsung |
| demo | putih dan garis putus `#8C9592` | `#4D625C` | 6,53 | Data contoh (versi inverse: transparan, teks ink-muted, garis putih 60%) |

## 3. Tipografi

Self-host lewat Fontsource 5.3.0 (subset latin, diimpor di `index.css`; berkas woff2 hanya diunduh saat glyph-nya dipakai):
- `@fontsource/plus-jakarta-sans` 400, 500, 600, 700, 800: isi, label, tombol (700, lime 800), angka di tabel. Hanya 400 latin yang di-preload (plugin `preloadBodyFont` di `web/vite.config.ts`).
- `@fontsource/bricolage-grotesque` 700, 800: h1 sampai h3 (bawaan `@layer base`, tracking -0.015em), angka KPI, harga, "Total bayar", angka ubin tanggal, wordmark. Tidak untuk teks isi, label, atau tombol.
- `@fontsource/jetbrains-mono` 500, 700: kode tiket pendek, nomor VA, kode perangkat, input kode verifikasi, jam pindai, ID teknis (`request_id`, `correlation_id`), email tersamar, referensi pembayaran.
- Atkinson Hyperlegible tidak lagi dipakai di `web/` (sudah dihapus dari `package.json`); masih dipakai scanner absensi dan PDF sertifikat.

Stack:
- display (`font-display`, `font-heading`): `"Bricolage Grotesque", ui-sans-serif, system-ui, sans-serif`
- sans (`font-sans`): `"Plus Jakarta Sans", ui-sans-serif, system-ui, -apple-system, "Segoe UI", Roboto, sans-serif`
- mono (`font-mono`; `font-code` alias lama dengan isi sama): `"JetBrains Mono", ui-monospace, SFMono-Regular, Menlo, Consolas, monospace`

### Skala

| Peran | Ukuran/tinggi baris | Berat | Font | Pakai |
|---|---|---|---|---|
| display | 38 sampai 56px (`clamp(2.375rem, 1.5rem + 3.4vw, 3.5rem)`), tinggi baris 1,04, tracking -0.03em | 800 | Bricolage | h1 hero beranda |
| h1 | 32/38, md 40/46, tracking -0.025em | 800 | Bricolage | satu per halaman (`PageHeading`), target fokus rute |
| h2 bagian publik | 30px, md 42px, tinggi baris 1,05, tracking -0.025em | 800 | Bricolage | "Event terdekat" di beranda |
| h2 | 20/28, md 22px, tracking -0.015em | 800 | Bricolage | judul bagian panel, judul dialog; judul kartu tiket 22/28 |
| judul kartu | 18/24, md 19px (panel); 22/28 (kartu event; unggulan 24/30, md 34/38) | 700 | Bricolage | judul di dalam kartu |
| kpi | maks 52px, mengecil mengikuti lebar kartu (unit `cqi`), tracking -0.04em, `tabular-nums` | 800 | Bricolage | angka KPI, penghitung hadir |
| harga | 26px (kartu), 28 sampai 32px (unggulan), 32/36 sampai md 36/40 ("Total bayar") | 800 | Bricolage | harga tiket, total bayar |
| tanggal | 40px (unggulan md 48px), tracking -0.03em, `tabular-nums` | 800 | Bricolage | angka ubin tanggal |
| body-lg | 18px, tinggi baris longgar | 400 | Jakarta | lead hero, deskripsi event |
| body | 16/24 | 400 | Jakarta | teks dasar; input selalu 16px agar iOS tidak zoom |
| tombol | 14px (sm), 15px (md), 16px (lg) | 700, lime 800 | Jakarta | label tombol |
| sm | 14/20 | 400 sampai 700 | Jakarta | label form (700), sel tabel, teks bantu |
| meta | 13/18 sampai 13/20 | 600 sampai 700 | Jakarta | label KPI, badge md |
| xs | 12/16 (ubin tanggal 12,5px) | 600 sampai 700 | Jakarta | badge sm, label `dt` tiket, banner sandbox di HP |
| code-lg | 22/28, tracking .18em (kode perangkat 26/32) | 700 | JetBrains Mono | kode tiket dikelompokkan 4-4 |
| code-va | 19px, mulai lebar 400px 22px, tracking .06em sampai .12em | 700 | JetBrains Mono | nomor VA per 4 digit |
| otp | 24px, tracking .4em, `tabular-nums` | 700 | JetBrains Mono | input kode verifikasi |
| code-sm | 14/20 | 500 sampai 700 | JetBrains Mono | jam pindai, ID teknis, email tersamar, referensi pembayaran |

Aturan: sentence case untuk judul dan tombol; prosa maksimal 68ch; angka di tabel, KPI, harga, dan tanggal memakai `tabular-nums`; tanpa eyebrow kapital bertracking lebar dan tanpa heading monospace. Satu-satunya teks kapital adalah judul hasil pindai (scanner dan badge hasil pindai di panel), dikapitalkan lewat CSS sementara teks DOM tetap sentence case. Teks fungsional minimal 12px; ukuran 11 sampai 11,5px hanya ada di tumpukan tiket hero yang `aria-hidden`.

## 4. Spasi dan grid

Basis 4px dengan skala bawaan Tailwind (`1` = 4px).

| Pemakaian | Nilai |
|---|---|
| Gutter halaman | 16px (< 640), 24px (640+), 32px (1024+) |
| Kontainer publik | maks 72rem; teks baca maks 68ch; kartu auth maks 28rem |
| Kontainer peserta | maks 48rem (satu kolom fokus); kolom tiket 24rem |
| Kontainer panel / admin | maks 72rem / maks 80rem (admin: nav kolom di md ke atas) |
| Padding kartu | 20px HP, 24px md+ (kartu event unggulan md 28px) |
| Jarak antarkartu dalam halaman | 16 sampai 24px |
| Jarak antarbagian beranda | 48px HP, 56px md; strip alur naik 64px menimpa hero |
| Tinggi kontrol | tombol 44, 48, 56px; input 48px; OTP 56px; kartu radio metode bayar min 56px |

Breakpoint Tailwind bawaan: sm 640, md 768, lg 1024, xl 1280, ditambah `min-[360px]` untuk stepper horizontal. Grid kartu event: 1 kolom, md 2 kolom, xl 3 kolom (baru 3 kolom di xl agar baris harga dan CTA tidak berdesakan di 1024px). Desain mulai dari 360px dan diuji di 320px tanpa scroll horizontal.

## 5. Radius

Skala monoton dari `--radius` 20px.

| Token | Nilai | Dipakai untuk |
|---|---|---|
| `--radius-sm` | `calc(var(--radius) * 0.5)` = 10px | ubin ikon KPI 32px |
| `--radius-md` | `calc(var(--radius) * 0.7)` = 14px | input, select, ubin logo, panel QR putih, ubin ikon kartu status 48px |
| `--radius-lg` | `var(--radius)` = 20px | ubin tanggal, input OTP |
| `--radius-xl` | `calc(var(--radius) + 2px)` = 22px | sudut bidik QR, kartu mini hero |
| `--radius-2xl` | `calc(var(--radius) + 4px)` = 24px | kartu KPI, tabel, kartu daftar HP, toast, menu, banner, kartu "Total bayar", kartu radio metode bayar |
| `--radius-3xl` | `calc(var(--radius) + 8px)` = 28px | kartu besar: kartu event, kartu tiket, kartu panel, kartu status, dialog, strip alur beranda, kartu auth |
| pita | 32px, md 44px (sudut bawah) | pita judul peserta |
| full | 9999px | tombol, chip dan badge, nav pil, jalur tab, lingkar stepper, takik perforasi |

Bentuk pil (`rounded-full`) wajib untuk tombol, chip, badge, dan navigasi. Input, select, kartu, dan dialog tidak berbentuk pil.

## 6. Bayangan dan elevasi

Kartu putih tanpa garis tepi; elevasi dibawa bayangan bernuansa ink yang lembut.

| Token | Nilai | Dipakai untuk |
|---|---|---|
| `--shadow-card` (= `--shadow-2`) | `0 1px 2px rgb(15 42 34 / 0.06), 0 12px 32px rgb(15 42 34 / 0.07)` | kartu bawaan: kartu event, kartu panel, KPI putih, tabel, kartu status |
| `--shadow-raised` | `0 2px 4px rgb(15 42 34 / 0.05), 0 20px 44px rgb(15 42 34 / 0.12)` | kartu yang menumpang pita atau hero (strip alur, kartu tiket, "Langkah berikutnya", aside halaman event), hover kartu event, KPI teal dan ink |
| `--shadow-overlay` (= `--shadow-3`) | `0 24px 48px -12px rgb(15 42 34 / 0.3)` | dialog, toast, menu HP, tumpukan tiket hero |
| `--shadow-1` | `0 1px 2px rgb(15 42 34 / 0.06)` | pil nav panel dan item jalur tab aktif |

Overlay dialog: ink 55% (`bg-ink/55`). Bar CTA lengket di HP memakai bayangan ke atas. Tanpa glow, tanpa `backdrop-filter`.

## 7. Gerak

- Durasi: 150ms (warna tombol, nav, caret), 200ms (bayangan kartu saat hover), 240ms (dialog). Easing masuk `cubic-bezier(0.2, 0, 0, 1)` (`--ease-out`), keluar `cubic-bezier(0.4, 0, 1, 1)` (`--ease-in`).
- Boleh: bayangan kartu naik saat hover, toast masuk dari bawah 8px dengan fade, dialog fade dan skala 0,98 ke 1, caret disclosure berputar, spinner di dalam tombol selama request berjalan.
- Kemiringan tiket mini di hero bersifat statis, bukan animasi.
- Dilarang: pulse atau loop dekoratif, parallax, fade-up per elemen saat scroll, skeleton shimmer (skeleton statis tint teal).
- `prefers-reduced-motion: reduce`: semua animasi dan transisi dipangkas menjadi 1ms dengan satu iterasi, `scroll-behavior: auto`, spinner berhenti berputar (`motion-reduce:animate-none`).

## 8. Ikon

Phosphor (`@phosphor-icons/react`). Bobot `bold` untuk ikon UI (badge, baris meta, nav, kartu status); ikon tab aktif berganti `fill`; bilah bawah HP memakai `regular` dan berganti `fill` saat aktif. Ukuran: 14px (badge sm), 16px (badge md, stepper), 18px (baris meta kartu event), 20px (tombol md dan lg, nav), 22px (bilah bawah HP), 24px (kartu status, strip alur beranda). Ikon dekoratif `aria-hidden="true"`; tombol ikon wajib `aria-label`. Tanpa ikon sparkle, magic, robot, dan tanpa emoji. Tombol Google memakai logo G resmi (SVG asli dalam lingkaran putih, tidak diwarnai ulang). `ArrowRight` dipakai pada CTA yang membawa maju di dalam situs (Lihat event, Daftar, Lihat detail, Lihat semua event); `ArrowSquareOut` untuk tautan yang membuka tab atau situs lain (Tripay, pratinjau sertifikat).

Pemetaan journey (label di MICROCOPY §9; ikon dari `features/journey/journey.ts`, tone badge dari `journeyBadgeTone`):

| journey.code | Tone badge (B) | Ikon Phosphor | Langkah stepper |
|---|---|---|---|
| awaiting_payment | warning | ClockCountdown | Bayar aktif |
| ticket_pending | info | HourglassHigh | Tiket aktif |
| ticket_pending + delayed | warning | WarningCircle | Tiket aktif (tertunda) |
| ticket_issued | info | Ticket | Hadir aktif |
| ticket_issued + ready_to_scan | success (lime) | QrCode | Hadir aktif |
| checked_in | teal | CheckCircle | Sertifikat aktif |
| certificate_issued | ink (teks lime) | Certificate | semua selesai |
| absent | neutral | MinusCircle | berhenti di Hadir |
| expired | neutral | CalendarX | berhenti di Bayar |
| cancelled | neutral | XCircle | berhenti di langkah terakhir |
| refunded | neutral | ArrowUUpLeft | berhenti |

Ikon langkah stepper: Daftar UserPlus, Bayar CreditCard, Tiket Ticket, Hadir Scan, Sertifikat Certificate; langkah selesai berganti Check.

## 9. Komponen

### 9.1 Button (`components/ui/button.tsx`)

| Varian | Latar | Teks | Hover / active | Pakai |
|---|---|---|---|---|
| primary (bawaan) | lime | ink, 800 | spark-hover | satu CTA utama per layar atau kartu: Lihat event, Daftar, Bayar, Buat event |
| teal | teal | putih | primary-hover / primary-strong | aksi utama alternatif di konteks terang bila lime sudah dipakai |
| secondary | putih, garis 2px `--border` | ink | garis input, latar background | aksi pendamping: Lihat detail, Ganti penyelenggara |
| outline | putih, garis 2px teal | teal | accent | aksi netral di kartu: Salin kode, Salin nomor |
| ghost | transparan | ink | muted | aksi baris tabel, toolbar |
| destructive | putih, garis 2px `--border` | rust | garis rust, latar destructive-subtle | pemicu aksi berisiko: Tutup event, Batalkan event, Cabut perangkat, Hapus akun |
| destructive-solid | rust | putih | destructive-hover | konfirmasi akhir di AlertDialog |
| inverse | putih | ink | muted | cadangan untuk aksi di atas teal atau ink selain lime (belum dipakai) |
| inverse-outline | transparan, garis 2px putih | putih | putih 12% | CTA sekunder di atas teal atau ink: Masuk, Tiket saya |
| link | transparan | teal, garis bawah 2px offset 4px | primary-hover | tautan inline |

Ukuran: sm 44px (px 16, 14px), md 48px (px 20, 15px, bawaan), lg 56px (px 28, 16px; CTA hero, halaman event, checkout), icon 48 x 48, icon-sm 44 x 44. Semua berbentuk pil dengan garis 2px (transparan bila varian tak bergaris) agar tinggi seragam. `block`: penuh, atau `mobile` (penuh di HP, lebar otomatis mulai sm).

Keadaan: fokus = outline 2px `--ring` offset 2px (putih di dalam `surface-inverse`). Nonaktif dan `aria-disabled`: latar muted, teks muted-foreground (5,54:1); `aria-disabled` dipakai bila alasan perlu tetap terbaca (mis. "Kuota penuh"). Loading: spinner CircleNotch menggantikan isi depan, label proses dari MICROCOPY ("Memproses…"), `aria-busy="true"`, klik ganda diblok (pembayaran memakai Idempotency-Key).

### 9.2 Input dan form (`components/ui/input.tsx`, `otp-input.tsx`)

- Label 14/700 di atas field, selalu terlihat; field opsional ditandai "(opsional)" berbobot normal warna muted-foreground. Placeholder hanya contoh format jujur (`nama@email.com`), warna muted-foreground (6,53:1).
- Field: tinggi 48px, px 16, latar putih, garis 1px `--input` (3,55:1), radius md 14px, teks 16px. Fokus: garis teal dan outline 2px ring offset 2px. Select bawaan peramban disamakan (`selectClass`).
- Teks bantu 14px muted-foreground di bawah field, ditautkan `aria-describedby`.
- Galat: garis 2px rust, ikon WarningCircle, pesan 14px rust (8,64:1) di bawah field, `aria-invalid="true"`. Galat tingkat form memakai `FormError`: `role="alert"`, latar destructive-subtle, ikon dan teks tebal rust (7,40:1), radius 2xl. Form lebih dari 3 field menampilkan ringkasan galat di atas dengan tautan ke tiap field.
- Nonaktif: latar muted, teks muted-foreground. Read-only: latar muted, garis `--border`.
- Checkbox persetujuan tidak pernah tercentang di awal; area klik termasuk label.
- OTP: satu input 56px, radius lg, JetBrains Mono 24/700 `tabular-nums` tracking .4em, rata tengah; `autocomplete="one-time-code" inputmode="numeric" pattern="[0-9]*" maxlength="6"`. Tempel 6 digit diizinkan, kirim lewat tombol (tidak auto-submit).
- Kata sandi: tombol "Tampilkan"/"Sembunyikan" dengan `aria-pressed`; paste dan password manager tidak diblok.
- `datetime-local`: teks bantu "Waktu dalam WIB"; ditafsirkan Asia/Jakarta, dikirim ISO `+07:00`.
- Metode pembayaran: grup kartu radio (QRIS, lalu Virtual Account, lalu E-wallet), tiap kartu min 56px, radius 2xl, garis 2px; ikon grup dekoratif, nama kanal tertulis; total bayar muncul setelah kanal dipilih.

### 9.3 Card event (`components/EventCard.tsx`)

1. **Kepala**: ubin tanggal 86px (unggulan md 104px) di kiri atas, chip "Data contoh" di kanan untuk data seed.
2. **Chip keadaan** (satu): Sedang berlangsung (live), Dibatalkan atau Selesai (neutral), JourneyBadge bila pengguna sudah terdaftar, "Pendaftaran belum dibuka" (info), "Pendaftaran ditutup" atau "Kuota penuh" (neutral), "Sisa {n} kursi" (warning dengan ikon Warning bila 10 kursi atau kurang, selain itu info dengan ikon UsersThree).
3. **Judul** Bricolage 700 22/28, maks 2 baris (unggulan 24/30, md 34/38); hover memberi garis bawah.
4. **Meta**: ikon teal bold 18px dan teks meta 14/20 (10,05:1) per baris: penyelenggara (Flag), jam (Clock, tanggal lengkap sebagai teks sr-only), tempat (MapPin). Tanpa pemisah titik tengah.
5. **Perforasi** melintang; kartu unggulan di md ke atas memakai perforasi tegak antara isi dan kaki.
6. **Kaki**: "Harga tiket" 12/600 muted dan harga Bricolage 800 26px ("Gratis" atau "Rp25.000"); CTA pil "Daftar" (lime) bila pendaftaran terbuka, selain itu "Lihat detail" (secondary), keduanya dengan ArrowRight. `aria-label` CTA menyebut judul event. Baris kaki `flex-wrap` agar tombol turun ke baris baru di kartu sempit.

Kartu putih radius 3xl, `shadow-card`, hover `shadow-raised`. Satu titik fokus: CTA direntangkan menutup kartu (`after:absolute after:inset-0`), tanpa elemen interaktif bersarang.

### 9.4 StatusBadge (`components/StatusBadge.tsx`)

Pil `inline-flex`: md tinggi 32px, px 12, teks 13/18; sm tinggi 28px, px 10, teks 12/16. Gap 6px, ikon bold 16px (sm 14px) `aria-hidden`, label terpotong rapi bila sempit, latar dan teks dari tabel tone §2.6. Selalu ikon dan label teks; tone live memakai titik lime 8px sebagai penanda. Tidak interaktif, tanpa pulse. `ScanResultBadge` panel menampilkan label kapital lewat CSS (tracking .04em) seperti layar scanner. `DemoChip` = tone demo ukuran sm, ikon Database, tooltip, dan teks sr-only penjelasan (MICROCOPY §15).

### 9.5 Stepper journey (`components/JourneyStepper.tsx`)

- Langkah berbayar: Daftar, Bayar, Tiket, Hadir, Sertifikat. Gratis: Daftar, Tiket, Hadir, Sertifikat.
- Markup `<ol aria-label="Tahapan pendaftaran">`; langkah aktif `aria-current="step"`; tiap langkah punya teks sr-only keadaan ("selesai", "sedang berlangsung", "belum", "berhenti").
- Horizontal mulai lebar 360px, vertikal di bawahnya. Simpul 32px, ikon bold 16px, penghubung 3px.
  - Selesai: lingkar teal padat dan Check putih; penghubung teal padat ke langkah selesai, teal putus-putus menuju langkah aktif.
  - Aktif: cincin 3px teal, latar putih, ikon langkah teal, label 800 teal.
  - Belum: lingkar muted, ikon langkah muted-foreground, label 600 muted-foreground; penghubung abu putus-putus (dekoratif, keadaan dibawa teks).
  - Berhenti (expired, cancelled, refunded, absent): lingkar neutral bergaris putus dan ikon keadaan (§8), label neutral-foreground.
- Kartu **"Perjalanan Anda"** (`pages/app/JourneyCard.tsx`): judul, catatan teal "Berikutnya: {langkah}" atau "Semua langkah selesai", lalu stepper.
- **Kartu status** (`JourneyStatusCard`): ubin ikon 48px radius md bertone badge, judul Bricolage 20/28 700, teks bantu 16px muted-foreground, tenggat 14/700, "Diperbarui {n} detik lalu" 13px, lalu CTA dari `next_action`. Region `aria-live="polite"` hanya mengumumkan saat judul berubah (bukan tiap polling).

### 9.6 KPI card (`components/KpiCard.tsx`)

- Varian: default (putih, `shadow-card`), teal (teal padat; label dan konteks ink-muted 5,30:1, angka putih 6,93:1), ink (ink padat; label ink-muted 11,70:1, angka lime 11,98:1, konteks ink-subtle 8,25:1). Teal dan ink paling banyak satu per baris KPI; keduanya memakai `surface-inverse`.
- Label 13/20 700; ikon dekoratif 32px radius sm (tint teal, putih 15%, atau putih 10% dengan ikon lime) yang disembunyikan bila lebar baris label di bawah 8rem (container query), agar label satu kata tidak terpotong di grid 2 kolom HP.
- Angka Bricolage 800 `tabular-nums`, maks 52px, mengecil mengikuti lebar kartu (`cqi`) agar Rupiah panjang tetap satu baris.
- Konteks 13/20 600 ("80% dari pendaftar", "Pemasukan dikurangi pengeluaran"). Bar progres opsional 8px berbentuk pil, `aria-hidden` karena angka sudah tertulis.
- Data seed diberi `DemoChip` (inverse di teal atau ink). Tanpa delta kecuali periode pembanding nyata dan disebut.
- Dashboard org: Pendaftar dan Lunas (putih), Hadir (teal), Saldo bersih (ink, angka lime). Grid 2 kolom di HP, 4 kolom di lg.
- **Hadir sekarang** (`LiveAttendance`): angka Bricolage 800 52px diperbarui lewat refetch ringkasan kehadiran (15 detik saat polling, 30 detik saat SSE hidup), bukan increment klien; batang 12px (teal di kartu putih, lime di kartu teal). Badge "Langsung" (success, ikon Broadcast) hanya selama koneksi SSE hidup; saat terputus berganti ikon WifiSlash dan teks fallback polling. Pengumuman pembaca layar dibatasi maksimal sekali per 30 detik (lihat celah §13).

### 9.7 Table (`components/ui/table.tsx`)

- Tabel di dalam kartu putih radius 2xl dan `shadow-card` (tanpa garis tepi). Header latar muted, teks meta 14/700, sticky di kontainer scroll. Sel 14/20, py 12, px 12, tinggi baris min 48px, pemisah `--border`, hover baris latar background.
- Angka dan uang rata kanan, `tabular-nums`. Tanggal "24 Okt 2026, 09.12 WIB". ID panjang dipotong tengah dengan tombol salin, memakai JetBrains Mono. Nama panjang membungkus.
- `<th scope="col">`, caption sr-only. Tabel lebar yang tak terhindarkan (audit, admin) scroll horizontal di dalam kontainer `role="region" tabindex="0"` ber-label.
- Di bawah md tabel menjadi daftar kartu (radius 2xl, p 16, `shadow-card`): field utama sebagai judul, pasangan `dt`/`dd` (label muted), aksi full width; token panjang dipecah (`wrap-break-word`).
- Keadaan: loading (skeleton statis), kosong (penyebab dan satu aksi), filter kosong, galat ("Coba lagi"). Paginasi "Sebelumnya"/"Berikutnya" dan teks posisi (MICROCOPY).

### 9.8 Toast (`components/ui/toast.tsx`)

Bawah tengah di HP (di atas bilah bawah, ikut safe area), kanan bawah di desktop; lebar maks 24rem; kartu putih radius 2xl dan `shadow-overlay`, ikon tone 20px, teks 14/20 500. Tombol tutup 44px berbentuk pil. Sukses dan info hilang 5 detik, peringatan 8 detik, galat bertahan sampai ditutup; jeda saat hover atau fokus. Maks 3 bertumpuk. `role="status"` untuk sukses dan info, `role="alert"` untuk galat. Info yang butuh tindakan memakai banner inline atau dialog, bukan toast.

### 9.9 Dialog (`components/ui/dialog.tsx`)

Radix Dialog dan AlertDialog. Kartu putih radius 3xl, padding 24 (md 28), `shadow-overlay`, overlay ink 55%. Lebar maks 28rem (konfirmasi) atau 40rem (form); di HP selebar layar dikurangi 32px dan tinggi maks layar dikurangi 32px dengan gulir. Judul Bricolage 800 20/28 (md 22px), deskripsi 16px muted-foreground. Aksi: desktop rata kanan [Batal] [Aksi utama]; HP bertumpuk full width dengan aksi utama di atas. Fokus terkunci; fokus awal ke field pertama, atau ke "Batal" pada dialog merusak; Esc menutup dialog non-merusak; fokus kembali ke pemicu. Dialog merusak memakai AlertDialog dengan tombol `destructive-solid`. `surface-default` menjaga cincin fokus teal di dalam dialog.

### 9.10 Banner sandbox dan banner inline

- **Banner sandbox global** (`SandboxBanner`): bilah ink tipis paling atas di semua halaman selama `CERT_OFFICIAL=false`, min tinggi 32px, rata tengah, tidak bisa ditutup. Teks ink-muted 12px (sm 13px) berat 500 (11,70:1), ikon Flask lime 16px. `role="note"`, `aria-label="Pemberitahuan prototipe"`. Teks di MICROCOPY §15.
- **Banner sandbox checkout**: kotak warning-subtle radius 2xl, teks warning 14/20 500 (7,18:1), ikon Flask 20px, teks khusus checkout.
- **Banner inline (Alert, `States.tsx`)**: tone dibawa latar, ikon, dan judul berwarna tone (kontras minimal 5,82:1), isi berwarna ink. Tanpa garis warna di tepi kiri.

### 9.11 Kartu tiket QR (`components/TicketCard.tsx`)

- Maks 24rem, rata tengah, kartu putih radius 3xl, `shadow-raised`, `overflow-hidden`. Di halaman Tiket kartu naik jauh menimpa pita teal (overlap lg).
- Kepala (px 20, pt 20, pb 16): JourneyBadge dan nama penyelenggara 12/700 muted; judul event h2 Bricolage 800 22/28; daftar `dl` dua kolom (`dt` 12/600 muted, `dd` 14/700): Tanggal, Waktu, Tempat, Atas nama.
- Perforasi melintang bertakik (§9.13); warna takik = warna permukaan di luar kartu.
- Area QR: panel `#FFFFFF` radius md dengan padding 12px dan sudut bidik teal 3px (28px) di luar zona tenang; `QRCodeSVG` level M, `marginSize` 4, 264px (minimal 240px, maks 72vw), fg `#0F2A22`, bg `#FFFFFF`; pembungkus `role="img"` dengan `aria-label` "Kode QR tiket {event}". Di bawahnya "Kode tiket", kode pendek JetBrains Mono 700 22/28 tracking .18em dikelompokkan 4-4 (bisa diseleksi), tombol outline "Salin kode", teks tunjukkan ke panitia dan teks kecerahan layar.
- QR hanya dirender saat journey `ticket_issued`. Keadaan lain menampilkan kartu status di tempat QR (checked_in: "Sudah hadir pukul {jam} WIB").
- Tanpa efek holografis, shimmer, atau animasi kecerahan.

**Kartu pembayaran (VA/QRIS)**: "Total bayar" di kartu ink radius 2xl dengan angka Bricolage 800 32/36 (md 36/40) lime (11,98:1) dan nama kanal putih; nomor VA JetBrains Mono 700 19px (22px mulai lebar 400px) per 4 digit dan "Salin nomor"; QRIS di panel putih min 240px dengan sudut bidik teal; "Berlaku sampai {jam} WIB" dan sisa waktu relatif di kotak warning-subtle; referensi merchant JetBrains Mono; instruksi Tripay sebagai `<ol>` teks biasa (`allow_html=0`); tombol "Cek status" (throttle 30 detik, label hitung mundur); tautan ke Tripay dengan ArrowSquareOut.

### 9.12 Pendukung

- Empty state: ubin ikon tint teal, judul Bricolage, isi muted-foreground, satu aksi. Skeleton: blok tint teal statis. Error state: penyebab, tombol "Coba lagi", dan kode referensi bila galat server.
- Logo UNIPI: di atas teal atau ink wajib dibungkus ubin putih radius md (`Logo tile`).
- Wordmark "EventBEMHIM" Bricolage 800: tone inverse ("Event" putih, "BEMHIM" lime) di atas teal atau ink; tone default ("Event" ink, "BEMHIM" teal) di latar terang.
- Tombol Google: pil 48px, logo G resmi; tone inverse (garis putih, logo dalam lingkaran putih) di atas teal; dinonaktifkan di in-app browser (Instagram, Facebook, Line, TikTok, WhatsApp).
- Identitas panel: ubin teal 48px radius md dengan ikon, "Panel panitia" dan nama penyelenggara, tautan "Ganti penyelenggara" (secondary sm).
- Bilah bawah peserta: lihat §10.
- Hitung mundur: teks diperbarui tiap menit (tiap detik hanya di menit terakhir), `aria-live="off"`; pengumuman polite saat sisa 5 menit dan 1 menit.
- Tombol salin: label berganti "Tersalin" selama 2 detik dengan ikon Check, diumumkan polite.

### 9.13 Motif tiket dan hiasan

- **Perforation** (`components/Perforation.tsx`): horizontal (garis putus 2px `--border`, inset 20px, takik 24px di kiri dan kanan) atau vertical (takik di atas dan bawah). Takik berwarna permukaan di luar kartu: `bg-background` (bawaan), `bg-primary` untuk kartu di atas teal, `bg-ink` di atas ink. Kartu induk wajib `overflow-hidden`; komponen `aria-hidden` dan tidak menangkap klik.
- **DateTile** (`EventCard.tsx`): tone primary (teal, teks redup ink-muted 5,30:1), spark (lime, teks ink), neutral (abu bergaris putus), card (putih, angka primary-strong). Selalu `aria-hidden`; tanggal lengkap tertulis di dekatnya.
- **RingPattern** (`pages/Beranda.tsx`): lingkaran bertitik (opasitas 30%) dan bergaris (18%) mengikuti `currentColor`; varian pojok berupa busur di pojok kanan atas wadah agar tidak menimpa header atau judul.
- **AppPage** (`pages/app/AppPage.tsx`): pita teal peserta dengan sudut bawah 32px (md 44px); `overlap` none, md, atau lg. Anak pertama yang menumpang pita wajib berlatar sendiri (kartu, skeleton, galat) sehingga teks tidak pernah jatuh di atas teal.

## 10. Pola layout (mobile-first)

### Kerangka global
Banner sandbox ink (bila `CERT_OFFICIAL=false`), header teal (min 64px HP, 76px md: ubin logo dan wordmark di kiri, nav pil putih di kanan; tautan aktif berlatar putih 12% dengan garis bawah lime; tamu melihat tombol "Masuk" bergaris putih; di bawah md Panel, Admin, dan Keluar masuk menu `<details>`), lalu `<main id="konten">`, lalu footer ink (ubin logo, wordmark, tagline ink-muted, tautan lime bergaris bawah: Privasi, Tentang prototipe; catatan pengendali data ink-subtle). Skip link "Lewati ke konten utama" berupa pil lime teks ink dan menjadi elemen fokus pertama. `scroll-padding-top: 96px; scroll-padding-bottom: 88px` agar fokus tidak tertutup header atau bar lengket.

### Publik
- `/` (B1 Beranda): hero teal penuh berisi chip ink "Portal event kampus" dengan titik lime; h1 display putih "Event" dan baris lime "BEM dan HIMA UNIPI"; lead ink-muted 18px; CTA lime "Lihat event" (lg); CTA sekunder bergaris putih (tamu: tombol Google tone inverse; in-app browser: tautan "Masuk"; sudah masuk: "Tiket saya"); baris "Bayar lewat" dengan chip QRIS, Virtual Account, E-wallet bergaris putih 45%; di lg tumpukan tiket mini miring di atas pola cincin. Lalu strip "Cara ikut event" (kartu putih menumpang tepi hero, lima langkah bernomor lime), "Event terdekat" (judul 30/42px dan tautan "Lihat semua event", grid kartu event), dan "Sudah selesai" (baris event lewat dengan ubin ikon ink; disembunyikan bila kosong).
- `/events`: pita judul teal, kartu pencarian putih menumpang tepi pita (cari, filter Semua, Gratis, Berbayar, Penyelenggara), lalu grid kartu event.
- `/events/:slug`: pita teal (tautan kembali, judul, meta), lalu konten satu kolom; bar CTA lengket bawah di HP (kartu putih bersudut atas 28px, bayangan ke atas, padding safe area: harga, CTA sesuai keadaan, tenggat). lg: grid 12 kolom dengan aside lengket berisi kartu CTA yang naik menimpa pita (`shadow-raised`).
- Auth (`/login`, `/register`, `/lupa-password`, `/reset-password`, `/verifikasi-email`): satu kartu tiket putih maks 28rem: kepala teal dengan ubin ikon lime dan judul putih, takik di batas kepala dan isi, potongan bawah opsional dipisah perforasi untuk tautan sekunder; tautan Privasi di `/login`.
- `/verify/:code`: pita teal berisi judul dan kode yang diperiksa, lalu satu kartu hasil; sertifikat valid tampil sebagai kartu tiket (nama penerima, perforasi, rincian event).
- `/privasi`: pita teal (judul, ringkasan, versi), isi dalam satu kartu putih yang menumpang pita.
- 404: pita teal dengan judul, penjelasan, CTA lime ke beranda dan tautan ke daftar event; potongan tiket "404" miring di layar lebar (hiasan).

### Peserta `/app`
- md ke atas: tab pil di pita teal yang menyambung header (aktif = pil putih, teks primary-strong, ikon fill). HP: bilah bawah putih 64px dan safe area, 5 item (Pendaftaran, Tiket, Sertifikat, Aktivitas, Profil); aktif = ikon fill ink di pil lime dan label tebal ink, sehingga keadaan tidak dibawa warna saja; `aria-current="page"`.
- Tiap halaman memakai AppPage: pita teal dengan h1 putih, konten maks 48rem, kartu pertama menumpang pita.
- `/app`: kartu "Langkah berikutnya" (`shadow-raised`: judul event, perforasi, perjalanan) dan kartu status dengan CTA lime untuk pendaftaran paling mendesak (tenggat bayar, lalu tiket siap, lalu sertifikat); lalu daftar pendaftaran sebagai potongan tiket (ubin tanggal, perforasi tegak, isi; seluruh kartu satu tautan).
- `/app/pendaftaran/:id` (return_url Tripay): pita (tautan kembali ink-muted, judul event, meta), kartu "Perjalanan Anda", kartu status, banner sandbox checkout, kartu pembayaran, aksi.
- Tiket: kartu tiket QR sebagai objek utama layar, naik jauh ke pita (overlap lg), kartu "Perjalanan Anda" di bawahnya, kolom 24rem.
- Profil: data diri, akun Google tertaut, hak atas data (unduh, hapus), persetujuan.

### Panel `/panel/:org`
- Identitas penyelenggara dan tautan ganti org, lalu nav pil (aktif teal padat teks putih 6,93:1; lainnya pil putih teks ink dengan `shadow-1`), gulir horizontal di HP. Konten maks 72rem. Tab tingkat dua (tab event, tab refund) berupa jalur tint berbentuk pil: aktif teal (5,88:1 terhadap jalur), lainnya teks meta (8,54:1).
- Dashboard org: h1 nama org dengan chip Data contoh; baris 4 KPI (§9.6); kartu funnel "Berapa pendaftar yang sampai ke tiap tahap?" dengan "Basis {n} pendaftar", batang teal 18px di jalur tint, angka dan persen tertulis, tabel "Lihat data"; kartu "Hadir sekarang" (pilih event yang dipantau); lalu "Perlu tindakan" (hanya bila ada isinya) dan "Event terdekat".
- Ringkasan event: rincian bermotif tiket (jadwal, kursi, harga di atas; alamat halaman di sobekan bawah), aksi (ubah, terbitkan, batalkan bila 0 lunas, tutup, pratinjau sertifikat), widget "Pemindaian terbaru, sumber: Absensi" (jam JetBrains Mono, lokasi gerbang, ScanResultBadge kapital).
- Peserta: tabel, filter status journey, dan cari; baris membuka view 360: kartu status bermotif tiket per pendaftaran (event dan journey, perforasi, rincian sumber) dan timeline audit dengan badge `source_system` (tone info) serta ID permintaan JetBrains Mono, tombol "Cek sinkron mitra".
- Form CRUD event: di dalam dialog ukuran form (maks 40rem), satu kolom, fieldset bergrup berupa blok tint radius 2xl.

### Admin `/admin`
Kartu dan nav pil yang sama dengan panel; nav berupa baris geser di HP dan kolom di md ke atas, konten maks 80rem. Menu: Pengguna, Penyelenggara, Integrasi, Verifikasi audit. Integrasi berurutan: kesehatan layanan per sistem (StatusBadge dan waktu cek terakhir), antrean dan DLQ dengan intip dan "Kirim ulang", lalu alur macet dan status pengiriman email.

## 11. Palet scanner (gelap, terpisah)

Tidak diubah oleh arah B. Hanya untuk UI scanner dan halaman pasang perangkat milik absensi (`absensi/web/static`, `color-scheme: dark` di halaman itu saja). Token `--sc-*` juga disalin di `web/src/index.css`.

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

Catatan kontras: VALID (2,87:1) dan DITOLAK (2,56:1) terhadap chrome gagal 3:1 sebagai non-teks, jadi panel hasil wajib menutupi seluruh viewport (`position: fixed; inset: 0`) sehingga batas dengan chrome tidak membawa makna; keadaan dibawa ikon besar dan teks (minimal 6,50:1), bukan warna.

Tata letak: kamera full-bleed, bidik persegi 70vmin, bar atas (label event, label perangkat, jumlah antrean), tombol bawah "Ketik kode manual" 56px. Judul hasil 40/44 700 (teks DOM sentence case, tampil kapital lewat CSS `text-transform: uppercase` agar pembaca layar membaca kata biasa; ini judul status untuk dibaca dari jauh, bukan eyebrow), detail 20/28, tombol 56px full width. VALID kembali ke kamera setelah 1,5 detik; hasil lain harus diketuk ("Pindai berikutnya"). Region hasil `aria-live="assertive"`. Hasil offline tidak pernah tampil sebagai VALID. Reduced motion: hasil muncul tanpa animasi kilat.

Font scanner: Atkinson Hyperlegible Next woff2 400/700 di-embed di aset absensi (tanpa CDN), cadangan system-ui. Badge hasil pindai di panel web (`ScanResultBadge`) meniru judul kapital scanner tetapi memakai tone web §2.6 (Valid lime, Sudah dipakai rust, Belum dibuka dan Kedaluwarsa kuning, Sudah tercatat netral, penolakan lain rust).

## 12. Aturan antislop (diperiksa saat review UI)

1. Dua warna merek dengan disiplin §2.5: teal untuk identitas dan navigasi, lime untuk satu sorotan tindakan per layar atau kartu. Lime tidak pernah menjadi warna teks di latar terang; teks di atas lime selalu ink. Tanpa warna merek ketiga.
2. Tanpa em-dash di teks UI, email, dan PDF; pakai koma, titik, atau titik dua. Tanpa pemisah titik tengah (U+00B7) antara dua frasa. Tanpa eyebrow kapital; chip "Portal event kampus" di hero adalah label sentence case di dalam pil.
3. Status selalu ikon, label teks, dan kecerahan latar; warna hanya penguat. Titik hanya untuk keadaan live nyata (chip "Sedang berlangsung") dan chip hero, tanpa pulse.
4. Data seed selalu berchip "Data contoh" (kartu event, KPI, tabel, feed). Angka tidak dikarang, tanpa delta palsu. Tumpukan tiket hero memakai event dari API; pola QR-nya sengaja tidak bisa dipindai dan berlabel "Contoh tiket".
5. Tanpa dark mode, kecuali chrome scanner. Teal dan ink hanya muncul sebagai blok permukaan di halaman terang.
6. Tanpa gradien (termasuk gradient wash), glassmorphism, glow, `backdrop-filter`, latar grid atau titik, orb blur, ilustrasi atau foto stok, emoji, ikon sparkle atau robot, garis warna kiri dekoratif, badge kapsul "Baru".
7. Bayangan hanya sesuai §6 dan radius sesuai §5; kartu tanpa garis tepi.
8. Struktur mengikuti konten: tanpa logo bar, testimoni, atau pricing. Hero beranda memakai dua CTA (lime dan bergaris putih) sesuai mockup B1; ilustrasinya tumpukan tiket dari data event, bukan screenshot produk.
9. Setiap kontrol berfungsi; tanpa tautan mati; fitur yang belum ada tidak ditampilkan.
10. Empty, loading, dan error state menyebut penyebab dan satu tindakan.
11. Placeholder jujur (`nama@email.com`), bukan data palsu yang tampak nyata.
12. Teks UI hanya dari modul salinan yang tercatat di MICROCOPY.md: `web/src/copy/id.ts`, `web/src/copy/panel.ts`, `web/src/copy/privasi.ts`, dan modul tambahan arah B (`components/copy.ts`, `pages/app/copy.ts`, `homeCopy` di `pages/Beranda.tsx`, `eventsCopy` di `pages/Events.tsx`). Angka dan tanggal hanya lewat idfmt.

## 13. Aksesibilitas (WCAG 2.2 AA)

- `<html lang="id">`. Kontras sesuai §2 dan §11: teks 4,5:1, teks besar 3:1, non-teks 3:1; aturan lime §2.5.
- Fokus: `:focus-visible` outline 2px `--ring` offset 2px; tidak pernah `outline: none` tanpa pengganti. Di permukaan teal atau ink, utilitas `surface-inverse` mengubah cincin menjadi putih (6,93:1 di teal, 15,28:1 di ink); kartu putih di dalamnya memakai `surface-default` agar cincin kembali teal. h1 menerima fokus programatik saat ganti rute tanpa cincin karena bukan kontrol. Fokus tidak tertutup elemen lengket (2.4.11).
- Target sentuh: semua tombol minimal 44px (sm 44, md 48, lg 56), input 48px, tautan nav dan tautan teks berdiri sendiri minimal 44px tinggi, tombol tutup toast 44px, item bilah bawah 64px.
- Gerak: hormati `prefers-reduced-motion` (§7); tidak ada kedipan lebih dari 3 kali per detik.
- Ganti rute: fokus ke h1 (`tabindex="-1"`), `document.title` = "{judul halaman} | {APP_NAME}" (pipa hanya di judul tab, bukan di UI).
- Form: label terlihat, `autocomplete` tepat (name, email, current-password, new-password, one-time-code), galat berupa teks dan ikon, ringkasan galat; tenggat ditulis sebagai jam absolut WIB; kode verifikasi bisa ditempel (3.3.8).
- Live region: kartu status journey polite (saat judul berubah), hasil scanner assertive, toast galat alert, penghitung hadir polite dan dibatasi.
- Reflow 320px dan zoom 200% tanpa kehilangan konten; ukuran teks dalam rem; teks fungsional minimal 12px.
- Ikon tanpa teks ber-`aria-label`. Hiasan `aria-hidden` dan informasinya tetap tersedia sebagai teks: ubin tanggal, perforasi, pola cincin, tumpukan tiket hero, sudut bidik QR, ikon KPI.
- Axe (`@axe-core/playwright`) di 6 layar kunci: `/`, `/events/:slug`, `/login`, `/app/pendaftaran/:id`, tiket, ringkasan panel. Run Playwright arah B (2026-10-17): 20 dari 20 lulus, 0 pelanggaran serious atau critical.

**Celah yang diketahui** (tindak lanjut agen B, belum diperbaiki karena di luar aturan "ubah tampilan, bukan perilaku"):
- Region `aria-live` penghitung hadir ikut mengumumkan baris "diperbarui pukul …" pada setiap refetch (15 detik saat polling), lebih sering dari batas sekali per 30 detik.
- Nav tab event di panel ber-`aria-label` "Ringkasan", sama dengan nama tab pertamanya; usul label khusus, mis. "Bagian event".
- Menu `<details>` di header HP tidak tertutup dengan tombol Escape.

## 14. Implementasi untuk agen web

Salinan token dari `web/src/index.css` (2026-10-17):

```css
:root {
  color-scheme: light;
  --radius: 1.25rem;
  --background: #f2f6f5;  --foreground: #0f2a22;
  --card: #ffffff;        --card-foreground: #0f2a22;
  --popover: #ffffff;     --popover-foreground: #0f2a22;
  --primary: #0a6370;     --primary-foreground: #ffffff;
  --primary-hover: #08525d; --primary-strong: #07464f;
  --spark: #d4f06a;       --spark-foreground: #0f2a22; --spark-hover: #c6e352;
  --ink: #0f2a22;         --ink-foreground: #ffffff;
  --ink-muted: #cfe6e3;   --ink-subtle: #a9c4bf;
  --secondary: #e3efed;   --secondary-foreground: #0f2a22;
  --muted: #e3efed;       --muted-foreground: #4d625c;
  --accent: #ddefec;      --accent-foreground: #07464f;
  --meta: #33463f;
  --success: #3f5f0a;     --success-foreground: #ffffff; --success-subtle: #eef6cf;
  --warning: #6b4a00;     --warning-foreground: #ffffff; --warning-subtle: #fff1cc;
  --warning-strong: #563b00;
  --info: #0a6370;        --info-subtle: #ddefec;
  --destructive: #8a2b0b; --destructive-foreground: #ffffff;
  --destructive-hover: #6e2209; --destructive-subtle: #fbeae3;
  --neutral: #ecefee;     --neutral-foreground: #555b59; --neutral-border: #8c9592;
  --border: #d5e3e0;      --input: #7a8b8f;
  --ring: #0a6370;        --ring-inverse: #ffffff;
  --qr-dark: #0f2a22;     --qr-light: #ffffff;
  --chart-1: #6fb9c3; --chart-2: #3c9daa; --chart-3: #13808f; --chart-4: #0a6370; --chart-5: #07464f;
  --sidebar: #ffffff; --sidebar-foreground: #0f2a22; --sidebar-primary: #0a6370;
  --sidebar-primary-foreground: #ffffff; --sidebar-accent: #ddefec;
  --sidebar-accent-foreground: #07464f; --sidebar-border: #d5e3e0; --sidebar-ring: #0a6370;
  --sc-chrome: #0b1416; --sc-valid: #2f6b0a; --sc-used: #ffc21a; --sc-used-foreground: #141100;
  --sc-rejected: #a8201a; --sc-pending: #3e5468;
}
@theme inline {
  /* Setiap token di atas dipetakan ke --color-<nama>, mis. --color-spark: var(--spark).
     Alias: --color-rust dan --color-danger = destructive. */
  --radius-sm: calc(var(--radius) * 0.5);  --radius-md: calc(var(--radius) * 0.7);
  --radius-lg: var(--radius);              --radius-xl: calc(var(--radius) + 2px);
  --radius-2xl: calc(var(--radius) + 4px); --radius-3xl: calc(var(--radius) + 8px);
  --font-display: "Bricolage Grotesque", ui-sans-serif, system-ui, sans-serif;
  --font-sans: "Plus Jakarta Sans", ui-sans-serif, system-ui, -apple-system, "Segoe UI", Roboto, sans-serif;
  --font-heading: var(--font-display);
  --font-mono: "JetBrains Mono", ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  --font-code: "JetBrains Mono", ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  --shadow-1: 0 1px 2px rgb(15 42 34 / 0.06);
  --shadow-card: 0 1px 2px rgb(15 42 34 / 0.06), 0 12px 32px rgb(15 42 34 / 0.07);
  --shadow-raised: 0 2px 4px rgb(15 42 34 / 0.05), 0 20px 44px rgb(15 42 34 / 0.12);
  --shadow-overlay: 0 24px 48px -12px rgb(15 42 34 / 0.3);
  --ease-out: cubic-bezier(0.2, 0, 0, 1); --ease-in: cubic-bezier(0.4, 0, 1, 1);
}
@utility surface-inverse { --ring: var(--ring-inverse); }  /* wadah teal atau ink */
@utility surface-default { --ring: var(--primary); }       /* kartu putih di dalamnya */
@media (prefers-reduced-motion: reduce) {
  *, *::before, *::after { animation-duration: 1ms !important; animation-iteration-count: 1 !important;
    transition-duration: 1ms !important; scroll-behavior: auto !important; }
}
```

Lapisan dasar: `h1, h2, h3` memakai `--font-display` dengan tracking -0.015em; `::selection` lime dengan teks ink; `:focus-visible` outline 2px `--ring` offset 2px.

Peta komponen:
- Primitif: `components/ui/` (`button`, `input` dengan `Field` dan `PasswordInput`, `otp-input`, `dialog`, `toast`, `table`).
- Bersama: `components/` (`StatusBadge` dengan `DemoChip` dan `JourneyBadge`, `Perforation`, `TicketCard`, `EventCard` dengan `DateTile`, `KpiCard`, `JourneyStepper` dengan `JourneyStatusCard`, `SandboxBanner`, `Logo` dengan `Wordmark`, `PageHeading`, `States`, `GoogleButton`, `RootLayout`).
- Peserta: `pages/app/AppPage.tsx`, `AppLayout.tsx`, `JourneyCard.tsx`. Panel dan admin: `features/panel/ui.tsx` (`cardClass`, `pillNavClass`, `segmentClass`, `PageHeader`, `Card`, `Section`, `FormError`, `Disclosure`, `Meter`) dan `features/panel/components.tsx`. Beranda: `pages/Beranda.tsx` (`RingPattern`, tumpukan tiket hero). Auth: `pages/auth/AuthCard.tsx`.

## 15. Checklist review UI

- [ ] Semua warna dari token §2 atau §11; pasangan baru dihitung kontrasnya dan ditambahkan ke tabel.
- [ ] Lime tidak pernah menjadi teks di latar terang; teks di atas lime selalu ink; satu CTA lime per layar atau kartu.
- [ ] Wadah teal atau ink memakai `surface-inverse`; kartu putih di dalamnya memakai `surface-default`.
- [ ] Status = ikon, label, dan kecerahan; tidak ada makna yang hanya lewat warna.
- [ ] Target sentuh minimal 44px; fokus terlihat; lolos keyboard-only; reduced motion dihormati.
- [ ] Tidak ada em-dash (U+2014), titik tengah (U+00B7), emoji, eyebrow kapital, atau gradien di UI.
- [ ] Data seed berchip "Data contoh"; tidak ada angka atau delta karangan.
- [ ] Empty, loading, dan error menyebut penyebab dan satu tindakan.
- [ ] Hiasan (perforasi, ubin tanggal, pola cincin, tiket hero) `aria-hidden`, informasinya tetap ada sebagai teks.
- [ ] 320px tanpa scroll horizontal; tabel menjadi daftar kartu di bawah md.
- [ ] Teks berasal dari modul salinan yang tercatat di MICROCOPY.md.
