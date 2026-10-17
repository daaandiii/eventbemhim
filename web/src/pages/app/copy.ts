/**
 * Salinan tambahan area peserta arah B yang belum ada di src/copy/id.ts. Sapaan "Anda",
 * tanpa em-dash dan tanpa pemisah titik tengah. Variabel {nama} diisi lewat at().
 */
export const appCopy = {
  "journey.heading": "Perjalanan Anda",
  "journey.next": "Berikutnya: {langkah}",
  "journey.done": "Semua langkah selesai",
  // Tautan kembali ke semua tiket (sebelumnya memakai "Lihat semua event" yang salah tujuan).
  "ticket.seeAll": "Lihat semua tiket",

  // Judul halaman fase 2b.
  "receipt.title": "Kuitansi pembayaran",
  "consent.title": "Persetujuan",

  // Blok fase 2b (satu jalur per blok; ubah hanya di dalam blok milik Anda).
  // >>> 2b:checkout
  "kuitansi.print": "Cetak atau simpan PDF",
  "kuitansi.printHelp": "Pilih Simpan sebagai PDF di jendela cetak untuk menyimpan berkasnya.",
  "kuitansi.back": "Kembali ke pendaftaran",
  "kuitansi.toApp": "Ke Pendaftaran saya",
  "kuitansi.number": "Nomor kuitansi",
  "kuitansi.issuedBy": "Penyelenggara",
  "kuitansi.event": "Event",
  "kuitansi.venue": "Tempat",
  "kuitansi.schedule": "Waktu event",
  "kuitansi.participant": "Nama peserta",
  "kuitansi.price": "Harga tiket",
  "kuitansi.fee": "Biaya layanan",
  "kuitansi.total": "Total dibayar",
  "kuitansi.method": "Metode pembayaran",
  "kuitansi.source": "Sumber pembayaran",
  "kuitansi.reference": "Referensi pembayaran",
  "kuitansi.providerRef": "Referensi Tripay",
  "kuitansi.paidAt": "Waktu bayar",
  "kuitansi.notRecorded": "Belum tercatat",
  "kuitansi.issuedAt": "Kuitansi dibuat {waktu}.",
  "kuitansi.status": "Status",
  "kuitansi.refund.title": "Pengecualian pengembalian dana",
  "kuitansi.refund.reason": "Alasan",
  "kuitansi.refund.amount": "Nominal",
  "kuitansi.refund.decidedAt": "Diputuskan",
  "kuitansi.notProof": "Bukan bukti pembayaran sah",
  "kuitansi.notAvailable.title": "Kuitansi belum tersedia",
  "kuitansi.notAvailable.body":
    "Kuitansi hanya tersedia untuk pembayaran yang sudah lunas. Selesaikan pembayaran dulu, lalu buka halaman ini lagi.",
  "kuitansi.notFound": "Pembayaran tidak ditemukan atau bukan milik akun Anda.",
  // <<< 2b:checkout
  // >>> 2b:akun
  // Gerbang persetujuan privasi (BL-80): /app/persetujuan.
  "consentGate.title": "Persetujuan privasi",
  "consentGate.lead":
    "Sebelum melanjutkan, baca ringkasan cara kami memproses data Anda, lalu berikan persetujuan.",
  "consentGate.summaryTitle": "Ringkasan Pemberitahuan Privasi",
  "consentGate.version": "Versi {versi}",
  "consentGate.summary1":
    "{pengendali} memproses nama, email, dan NPM (bila diisi) untuk mengelola akun, pendaftaran, pembayaran, tiket, kehadiran, dan sertifikat.",
  "consentGate.summary2":
    "Data dibagikan seperlunya kepada Tripay (pembayaran), mitra absensi (validasi tiket, tanpa nama dan email), dan layanan email kami.",
  "consentGate.summary3":
    "Anda bisa mengunduh atau menghapus data dan menarik persetujuan kapan saja dari halaman Profil.",
  "consentGate.readFull": "Baca Pemberitahuan Privasi lengkap",
  "consentGate.legend": "Persetujuan Anda",
  "consentGate.privacy": "Saya menyetujui Pemberitahuan Privasi versi {versi}.",
  "consentGate.submit": "Setujui dan lanjutkan",
  "consentGate.errAdult": "Konfirmasi usia diperlukan untuk melanjutkan.",
  "consentGate.outdated":
    "Pemberitahuan Privasi baru saja diperbarui ke versi {versi}. Baca versi terbaru, lalu centang ulang persetujuan.",
  "consentGate.unknown": "Pemberitahuan Privasi belum tersedia. Coba lagi beberapa saat lagi.",
  "consentGate.done": "Persetujuan Anda tersimpan.",
  "consentGate.notRequired": "Persetujuan privasi Anda sudah tercatat.",
  "consentGate.continue": "Lanjutkan",
  "consentGate.profileNote":
    "Tidak ingin melanjutkan? Anda tetap bisa keluar atau menghapus akun dari halaman Profil.",
  "consentGate.profileLink": "Buka Profil",
  // <<< 2b:akun
  // >>> 2b:publik
  // <<< 2b:publik
} as const;

export type AppCopyKey = keyof typeof appCopy;

export function at(key: AppCopyKey, vars?: Record<string, string | number>): string {
  const template: string = appCopy[key];
  if (!vars) return template;
  return template.replace(/\{([A-Za-z_]+)\}/g, (whole, name: string) =>
    name in vars ? String(vars[name]) : whole,
  );
}
