import { Link } from "react-router";
import { PageHeading } from "@/components/PageHeading";
import { usePageTitle } from "@/lib/usePageTitle";

/** Ditampilkan bila terjadi galat tak terduga saat merender rute. */
export function RouteError() {
  usePageTitle("Terjadi kesalahan");
  return (
    <main className="mx-auto w-full max-w-3xl px-4 py-16 sm:px-6">
      <PageHeading>Terjadi kesalahan</PageHeading>
      <p className="mt-4 text-lg leading-relaxed text-muted-foreground">
        Maaf, halaman ini gagal dimuat. Muat ulang halaman atau kembali ke beranda.
      </p>
      <Link
        to="/"
        className="mt-8 inline-flex min-h-11 items-center rounded-lg bg-primary px-5 font-semibold text-primary-foreground"
      >
        Kembali ke beranda
      </Link>
    </main>
  );
}
