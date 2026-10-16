import { Link } from "react-router";
import { PageHeading } from "@/components/PageHeading";
import { usePageTitle } from "@/lib/usePageTitle";

export default function Beranda() {
  usePageTitle();
  return (
    <section className="mx-auto w-full max-w-6xl px-4 py-16 sm:px-6 sm:py-24">
      <div className="max-w-3xl">
        <PageHeading>EventBEMHIM</PageHeading>
        <p className="mt-4 font-display text-xl font-bold text-primary sm:text-2xl">
          Pendaftaran, tiket, dan absensi QR untuk event BEM dan HIM UNIPI.
        </p>
        <p className="mt-6 text-lg leading-relaxed text-muted-foreground">
          Temukan event kampus, daftar dalam beberapa langkah, lalu tunjukkan tiket QR Anda di pintu
          masuk. Sertifikat diterbitkan otomatis setelah event ditutup.
        </p>
        <div className="mt-10 flex flex-wrap gap-3">
          <Link
            to="/events"
            className="inline-flex min-h-11 items-center rounded-lg bg-primary px-5 font-semibold text-primary-foreground transition-colors hover:bg-chart-5"
          >
            Lihat event
          </Link>
          <Link
            to="/login"
            className="inline-flex min-h-11 items-center rounded-lg border border-input bg-card px-5 font-semibold text-foreground transition-colors hover:bg-muted"
          >
            Masuk
          </Link>
        </div>
      </div>
    </section>
  );
}
