import type { ReactNode } from "react";
import { PageHeading } from "@/components/PageHeading";
import { usePageTitle } from "@/lib/usePageTitle";

type PlaceholderPageProps = {
  title: string;
  description: ReactNode;
  children?: ReactNode;
};

/** Kerangka halaman sementara (M0). Isi sebenarnya dibangun di milestone berikutnya. */
export function PlaceholderPage({ title, description, children }: PlaceholderPageProps) {
  usePageTitle(title);
  return (
    <section className="mx-auto w-full max-w-3xl px-4 py-12 sm:px-6">
      <PageHeading>{title}</PageHeading>
      <p className="mt-4 text-lg leading-relaxed text-muted-foreground">{description}</p>
      <div className="mt-8 rounded-lg border border-border bg-card p-6 text-card-foreground">
        <p className="text-base">Halaman ini sedang disiapkan.</p>
        {children}
      </div>
    </section>
  );
}
