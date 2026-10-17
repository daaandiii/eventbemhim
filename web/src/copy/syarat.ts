/**
 * Isi halaman /syarat (Syarat dan Ketentuan) dan /kebijakan-refund (BL-07). Teks ini DRAF yang
 * masih harus ditinjau user (BL-23, lihat docs/decisions/web-2a-rute.md). Kebijakan refund
 * mengikuti keputusan user 17-10 (docs/DECISIONS.md). Isi hanya menyebut perilaku yang dijalankan
 * sistem: tidak ada janji tenggat atau nominal pengembalian. Versi dan tanggal berlaku ada di
 * TERMS_VERSION dan TERMS_EFFECTIVE (src/config.ts).
 */

/** Tujuan tautan internal di dalam teks dokumen. */
export type TermsRoute = "/syarat" | "/kebijakan-refund" | "/privasi";

/** Butir teks biasa, atau teks berisi satu tautan internal di posisi {tautan}. */
export type TermsItem = string | { text: string; link: { to: TermsRoute; label: string } };

export type TermsSection = { id: string; title: string; items: readonly TermsItem[] };

export type TermsDoc = { title: string; lead: string; sections: readonly TermsSection[] };

export type RefundCaseId = "ganda" | "kuota-penuh" | "event-batal";

export type RefundCase = { id: RefundCaseId; title: string; body: string };

/** Label versi, dipakai kedua halaman. */
export const termsVersionLabel = "Versi {versi}, berlaku sejak {tanggal}.";

const linkRefund = { to: "/kebijakan-refund", label: "Kebijakan Refund" } as const;
const linkPrivasi = { to: "/privasi", label: "Pemberitahuan Privasi" } as const;
const linkSyarat = { to: "/syarat", label: "Syarat dan Ketentuan" } as const;

export const syarat: TermsDoc = {
  title: "Syarat dan Ketentuan",
  lead: "Ketentuan ini mengatur pemakaian EventBEMHIM untuk mendaftar event BEM dan HIMA UNIPI, membayar tiket, hadir, dan menerima sertifikat. Mohon dibaca sebelum Anda mendaftar.",
  sections: [
    {
      id: "ruang-lingkup",
      title: "Ruang lingkup",
      items: [
        "Ketentuan ini berlaku saat Anda membuat akun, mendaftar event, membayar tiket, hadir di event, dan menerima sertifikat lewat EventBEMHIM.",
        "Event diselenggarakan oleh BEM atau HIMA di lingkungan UNIPI (penyelenggara). Tim pelaksana event dari penyelenggara disebut panitia.",
        {
          text: "Aturan pembatalan dan pengembalian dana ada di {tautan}, yang merupakan bagian dari ketentuan ini.",
          link: linkRefund,
        },
      ],
    },
    {
      id: "akun",
      title: "Akun dan data Anda",
      items: [
        "Isi nama lengkap dan alamat email yang benar dan masih aktif. Email dipakai untuk kode verifikasi, tiket, status pembayaran, dan sertifikat.",
        "Satu akun hanya untuk satu orang. Jaga kerahasiaan kata sandi Anda dan jangan memberikan akses akun kepada orang lain.",
        "Bila penyelenggara meminta NPM, isi sesuai NPM Anda.",
        { text: "Pemrosesan data pribadi Anda dijelaskan di {tautan}.", link: linkPrivasi },
      ],
    },
    {
      id: "tiket",
      title: "Tiket dan kode QR",
      items: [
        "Tiket terbit setelah pendaftaran Anda terkonfirmasi.",
        "Tiket terikat pada akun yang mendaftar. Tiket tidak dapat dipindahtangankan, dijual kembali, atau diatasnamakan orang lain.",
        "Kode QR dan kode tiket bersifat pribadi. Jangan membagikannya kepada siapa pun, termasuk lewat tangkapan layar di media sosial.",
        "Setiap tiket hanya berlaku untuk satu pindaian valid. Setelah dipindai panitia di lokasi event, tiket tercatat sudah dipakai dan pindaian berikutnya ditolak, siapa pun yang menunjukkannya.",
      ],
    },
    {
      id: "pembayaran",
      title: "Pembayaran",
      items: [
        "Pembayaran tiket berbayar diproses oleh Tripay sebagai penyedia layanan pembayaran (payment gateway), lewat metode yang tersedia saat Anda membayar, misalnya QRIS, Virtual Account, atau e-wallet.",
        'Biaya layanan kanal pembayaran ditanggung peserta. Harga tiket ditambah biaya layanan ditampilkan sebagai "Total bayar" sebelum Anda membuat kode pembayaran.',
        'Bila Anda membayar di gerai ritel, kasir dapat mengenakan biaya tambahan di luar "Total bayar".',
        "Kode pembayaran memiliki batas waktu yang tertera di halaman pembayaran. Bila belum dibayar sampai batas itu, kode dan pendaftaran Anda kedaluwarsa, lalu kursinya dilepas untuk peserta lain.",
        'Bayar dengan satu kode pembayaran yang masih aktif, sesuai "Total bayar". Jangan membayar dengan kode lama dan kode baru sekaligus.',
      ],
    },
    {
      id: "pembatalan",
      title: "Pembatalan dan refund",
      items: [
        {
          text: "Tiket yang sudah dibayar tidak dapat dibatalkan atau di-refund atas permintaan peserta. Pengecualian dan cara penanganannya dijelaskan di {tautan}.",
          link: linkRefund,
        },
        "Pendaftaran yang belum dibayar boleh Anda batalkan sendiri dari halaman pendaftaran.",
      ],
    },
    {
      id: "perubahan-event",
      title: "Perubahan jadwal atau lokasi",
      items: [
        "Penyelenggara dapat mengubah jadwal atau lokasi event. Perubahan diberitahukan lewat email ke alamat akun Anda dan tampil di halaman event.",
        "Tiket Anda tetap berlaku untuk jadwal atau lokasi yang baru.",
        {
          text: "Bila event dibatalkan penyelenggara, berlaku pengecualian di {tautan}.",
          link: linkRefund,
        },
      ],
    },
    {
      id: "sertifikat",
      title: "Kehadiran dan sertifikat",
      items: [
        "Kehadiran Anda tercatat saat tiket dipindai panitia di lokasi event.",
        "Sertifikat terbit untuk peserta yang tercatat hadir, setelah penyelenggara menutup event.",
        "Nama di sertifikat mengikuti data peserta pada pendaftaran Anda. Periksa penulisannya sebelum event ditutup.",
        "Keaslian sertifikat dapat diperiksa siapa saja lewat tautan verifikasi yang tercantum di sertifikat.",
      ],
    },
    {
      id: "kontak",
      title: "Kontak",
      items: [
        "Pertanyaan tentang event, misalnya jadwal, lokasi, kehadiran, atau pengembalian dana, disampaikan kepada panitia lewat kontak yang tercantum di halaman event.",
        {
          text: "Pertanyaan atau permintaan terkait data pribadi disampaikan lewat kontak di {tautan}.",
          link: linkPrivasi,
        },
      ],
    },
    {
      id: "perubahan-ketentuan",
      title: "Perubahan ketentuan",
      items: [
        "Ketentuan ini dapat diperbarui. Versi dan tanggal berlakunya tertulis di bagian atas halaman ini.",
      ],
    },
  ],
};

export const kebijakanRefund = {
  title: "Kebijakan Refund",
  lead: "Tiket yang sudah dibayar tidak dapat dibatalkan atau di-refund atas permintaan peserta. Halaman ini menjelaskan tiga pengecualian yang ditangani panitia dan cara membatalkan pendaftaran yang belum dibayar.",
  paid: {
    id: "tiket-dibayar",
    title: "Tiket yang sudah dibayar",
    items: [
      "Tiket yang sudah dibayar tidak dapat dibatalkan atau di-refund (dikembalikan dananya) atas permintaan peserta, termasuk bila Anda berhalangan hadir.",
      'Karena itu, periksa jadwal, lokasi, dan "Total bayar" sebelum Anda membuat kode pembayaran.',
    ],
  } satisfies TermsSection,
  exceptions: {
    id: "pengecualian",
    title: "Pengecualian yang ditangani panitia",
    intro:
      "Tiga keadaan berikut bukan kesalahan peserta. Ketiganya dicatat oleh sistem dan ditindaklanjuti panitia penyelenggara.",
    cases: [
      {
        id: "ganda",
        title: "Pembayaran ganda",
        body: "Anda membayar lebih dari satu kali untuk pendaftaran yang sama, misalnya dengan kode pembayaran lama dan kode baru.",
      },
      {
        id: "kuota-penuh",
        title: "Pembayaran masuk setelah kuota penuh",
        body: "Pembayaran Anda baru diterima setelah pendaftaran Anda kedaluwarsa dan kursinya sudah terisi peserta lain, sehingga tiket tidak dapat diterbitkan.",
      },
      {
        id: "event-batal",
        title: "Event dibatalkan penyelenggara",
        body: "Penyelenggara membatalkan event setelah Anda membayar tiket.",
      },
    ] satisfies RefundCase[],
    handlingTitle: "Cara penanganannya",
    handling: [
      "Panitia memeriksa setiap catatan pengecualian, lalu memutuskan apakah dana dikembalikan di luar sistem, misalnya lewat transfer, atau tidak dikembalikan. Setiap keputusan disertai alasan.",
      "Panitia akan menghubungi Anda lewat email atau kontak yang terdaftar di akun Anda untuk menyampaikan keputusan itu dan, bila dana dikembalikan, meminta data yang diperlukan untuk pengembaliannya.",
    ] satisfies TermsItem[],
  },
  sections: [
    {
      id: "tanpa-otomatis",
      title: "Tidak ada pengembalian otomatis",
      items: [
        "Penyedia layanan pembayaran yang kami pakai, Tripay, tidak menyediakan fitur refund. Sistem tidak dapat mengembalikan dana secara otomatis ke rekening, e-wallet, atau kanal pembayaran yang Anda pakai.",
        "Karena itu, pengembalian dana yang disetujui panitia selalu dilakukan di luar sistem.",
      ],
    },
    {
      id: "belum-dibayar",
      title: "Membatalkan pendaftaran yang belum dibayar",
      items: [
        "Pendaftaran yang belum dibayar boleh Anda batalkan sendiri dari halaman pendaftaran, tanpa biaya.",
        "Selama kode pembayaran masih aktif, pembatalan belum bisa dilakukan. Tunggu sampai kode itu kedaluwarsa lalu batalkan, dan jangan membayar kode tersebut.",
        "Pendaftaran event gratis dapat dibatalkan sebelum event dimulai.",
        "Pembatalan melepas kursi Anda untuk peserta lain. Anda bisa mendaftar lagi selama kuota masih ada.",
      ],
    },
    {
      id: "pertanyaan",
      title: "Pertanyaan",
      items: [
        "Pertanyaan tentang pengembalian dana disampaikan kepada panitia lewat kontak yang tercantum di halaman event.",
        {
          text: "Ketentuan lain tentang akun, tiket, dan pembayaran ada di {tautan}.",
          link: linkSyarat,
        },
      ],
    },
  ] satisfies TermsSection[],
};
