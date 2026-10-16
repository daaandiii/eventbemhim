import { Link } from "react-router";
import { PageHeading } from "@/components/PageHeading";
import { usePageTitle } from "@/lib/usePageTitle";

export default function NotFound() {
  usePageTitle("Halaman tidak ditemukan");
  return (
    <section className="mx-auto w-full max-w-3xl px-4 py-16 sm:px-6">
      <p className="text-sm font-semibold text-muted-foreground">Kode 404</p>
      <div className="mt-2">
        <PageHeading>Halaman tidak ditemukan</PageHeading>
      </div>
      <p className="mt-4 text-lg leading-relaxed text-muted-foreground">
        Alamat yang Anda buka tidak ada atau sudah dipindahkan.
      </p>
      <Link
        to="/"
        className="mt-8 inline-flex min-h-11 items-center rounded-lg bg-primary px-5 font-semibold text-primary-foreground transition-colors hover:bg-chart-5"
      >
        Kembali ke beranda
      </Link>
    </section>
  );
}
