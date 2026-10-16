/**
 * Isi halaman /privasi (PLAN §8.4). Teks prosa panjang disimpan di sini agar komponen tidak
 * menulis teks sendiri. Tanpa klaim kepatuhan; pasal merujuk UU 27/2022 tentang Pelindungan
 * Data Pribadi (PP turunan belum tersedia di JDIH resmi).
 */

export type PrivacyProcessor = {
  name: string;
  role: string;
  data: string;
  location: string;
};

export const privasi = {
  lead: "Pemberitahuan ini menjelaskan data pribadi apa yang diproses EventBEMHIM, untuk apa, berapa lama, kepada siapa data dibagikan, dan bagaimana Anda memakai hak Anda sebagai subjek data menurut Undang-Undang Nomor 27 Tahun 2022 tentang Pelindungan Data Pribadi (UU PDP).",
  versionLabel: "Versi {versi}, berlaku sejak {tanggal}.",
  sections: {
    controller: "Pengendali data",
    data: "Data yang kami proses",
    purposes: "Tujuan dan dasar pemrosesan",
    processors: "Pihak yang menerima data (prosesor)",
    retention: "Masa simpan",
    rights: "Hak Anda",
    security: "Keamanan dan insiden",
    prototype: "Tentang prototipe",
    contact: "Kontak",
  },
  controller: [
    "Pengendali data: {PDP_CONTROLLER_NAME}.",
    "Penyelenggara event (contoh): BEM dan HIMA di lingkungan UNIPI yang membuat event di aplikasi ini. Penyelenggara hanya melihat data peserta event miliknya.",
    "Operator prototipe: Kelompok 3 mata kuliah Arsitektur dan Integrasi Sistem, yang menjalankan server dan basis data aplikasi ini.",
  ],
  data: [
    "Wajib: nama lengkap dan alamat email, untuk akun, tiket, dan sertifikat.",
    "Bila diminta penyelenggara: NPM, untuk mencatat kehadiran mahasiswa.",
    "Hanya bila metode pembayaran mewajibkan: nomor HP.",
    "Catatan pendaftaran, pembayaran (tanpa data kartu atau rekening), tiket, kehadiran, dan sertifikat.",
    "Catatan teknis: alamat IP dan waktu akses di log keamanan, dengan data pribadi dimasking.",
    "Kami tidak mengumpulkan agama, data kesehatan, foto, atau tanggal lahir. Pemindai gerbang tidak menyimpan gambar.",
  ],
  purposes: [
    "Mengelola akun, pendaftaran event, pembayaran, tiket, kehadiran, dan sertifikat. Dasar: persetujuan Anda dan pelaksanaan pendaftaran yang Anda minta (Pasal 20 UU PDP).",
    "Mengirim email layanan: kode verifikasi, tiket, status pembayaran, sertifikat. Dasar: pelaksanaan pendaftaran.",
    "Mengirim informasi event lain, hanya bila Anda mencentang persetujuan promosi yang terpisah dan opsional. Dasar: persetujuan, bisa ditarik kapan saja.",
    "Menjaga keamanan dan jejak audit (catatan siapa mengubah apa). Dasar: kepentingan sah untuk mencegah penyalahgunaan.",
  ],
  processors: [
    {
      name: "Tripay",
      role: "Pemrosesan pembayaran (mode sandbox di prototipe ini)",
      data: "Nama dan email, ditambah nomor HP bila metode pembayaran mewajibkan; nominal dan referensi transaksi.",
      location: "Indonesia",
    },
    {
      name: "Google",
      role: "Masuk dengan akun Google, hanya bila Anda memilihnya",
      data: "Alamat email, nama, dan ID akun Google Anda.",
      location: "Dapat diproses di luar Indonesia (transfer lintas negara, Pasal 56 UU PDP)",
    },
    {
      name: "Layanan email (SMTP mail.dandi.biz.id)",
      role: "Pengiriman email layanan",
      data: "Alamat email, nama, dan isi notifikasi.",
      location: "Server operator prototipe",
    },
    {
      name: "Cloudflare",
      role: "Jaringan pengiriman dan perlindungan situs (proxy, TLS)",
      data: "Alamat IP, data permintaan HTTP, dan isi lalu lintas yang melewati jaringannya.",
      location:
        "Jaringan global, dapat diproses di luar Indonesia (transfer lintas negara, Pasal 56 UU PDP)",
    },
    {
      name: "Sistem absensi mitra",
      role: "Validasi tiket di gerbang dan pencatatan kehadiran",
      data: "Hanya referensi tiket, kode tiket, dan referensi event. Tanpa nama dan email.",
      location: "Server operator prototipe (kontainer dan basis data terpisah)",
    },
  ] satisfies PrivacyProcessor[],
  processorColumns: {
    name: "Penerima",
    role: "Peran",
    data: "Data",
    location: "Lokasi pemrosesan",
  },
  retention: [
    "Akun yang tidak diverifikasi dihapus otomatis setelah 7 hari.",
    "Data akun dan pendaftaran disimpan selama akun Anda aktif.",
    "Setelah Anda menghapus akun, nama, email, dan NPM dihapus atau dianonimkan. Catatan keuangan dan jejak audit tetap disimpan tanpa data pribadi.",
    "Rincian masa simpan per jenis data didokumentasikan oleh operator prototipe.",
  ],
  rights: [
    "Mendapat informasi tentang pemrosesan data Anda (Pasal 5), yaitu isi halaman ini.",
    "Memperbaiki dan memperbarui data (Pasal 6): ubah nama dan NPM di halaman Profil.",
    'Mengakses dan mendapat salinan data (Pasal 7) serta memindahkannya (Pasal 13): tombol "Unduh data saya" di Profil menghasilkan berkas JSON berisi data akun dan riwayat pemrosesan.',
    'Menghapus data dan mengakhiri pemrosesan (Pasal 8): tombol "Hapus akun dan data" di Profil. Tiket yang belum dipakai dibatalkan, termasuk di sistem absensi mitra, dan tautan verifikasi sertifikat menampilkan "tidak tersedia".',
    "Menarik persetujuan (Pasal 9): dari bagian Persetujuan di Profil. Penarikan tidak memengaruhi pemrosesan yang sudah dilakukan sebelumnya.",
    "Mengajukan keberatan, meminta pembatasan pemrosesan, dan menuntut ganti rugi sesuai Pasal 10 sampai 12 lewat kontak di bawah.",
  ],
  security: [
    "Kata sandi disimpan dalam bentuk hash; sesi memakai cookie HttpOnly dan token akses berumur pendek di memori peramban.",
    "Jejak audit berantai dipakai untuk mendeteksi perubahan data yang tidak sah.",
    "Bila terjadi kegagalan pelindungan data pribadi, kami memberi tahu Anda paling lambat 3 x 24 jam (Pasal 46 UU PDP).",
  ],
  prototype: [
    "EventBEMHIM adalah prototipe tugas kuliah. Pembayaran berjalan dalam mode sandbox: tidak ada uang sungguhan yang ditarik.",
    'Data yang ditandai "Data contoh" adalah data sintetis untuk demonstrasi, bukan data peserta sungguhan.',
  ],
  contact: "Pertanyaan atau permintaan terkait data pribadi: {PDP_CONTACT_EMAIL}.",
  contactFallback:
    "Pertanyaan atau permintaan terkait data pribadi dapat disampaikan kepada pengendali data di atas.",
} as const;
