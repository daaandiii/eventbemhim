import { Link } from "react-router";
import { PageHeading } from "@/components/PageHeading";
import { t } from "@/copy/id";
import { usePageTitle } from "@/lib/usePageTitle";

/** Ditampilkan bila terjadi galat tak terduga saat merender rute. */
export function RouteError() {
  usePageTitle(t("err.title"));
  return (
    <main className="mx-auto w-full max-w-3xl px-4 py-16 sm:px-6">
      <PageHeading>{t("err.title")}</PageHeading>
      <p className="mt-4 text-lg text-muted-foreground">{t("err.page")}</p>
      <Link
        to="/"
        className="mt-8 inline-flex min-h-11 items-center rounded-md bg-primary px-5 font-bold text-primary-foreground hover:bg-primary-hover"
      >
        {t("btn.home")}
      </Link>
    </main>
  );
}
