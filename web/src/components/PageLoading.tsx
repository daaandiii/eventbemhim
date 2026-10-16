import { t } from "@/copy/id";

/** Fallback Suspense untuk chunk rute lazy. */
export function PageLoading() {
  return (
    <p role="status" className="mx-auto max-w-3xl px-4 py-12 text-muted-foreground sm:px-6">
      {t("loading.page")}
    </p>
  );
}
