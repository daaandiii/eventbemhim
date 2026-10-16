import type { ReactNode } from "react";
import { PageHeading } from "@/components/PageHeading";
import { usePageTitle } from "@/lib/usePageTitle";

type PlaceholderPageProps = {
  title: string;
  description: ReactNode;
  children?: ReactNode;
};

/** Kerangka halaman sementara untuk area yang dibangun agen lain (panel, admin). */
export function PlaceholderPage({ title, description, children }: PlaceholderPageProps) {
  usePageTitle(title);
  return (
    <section className="mx-auto w-full max-w-[72rem] px-4 py-12 sm:px-6 lg:px-8">
      <PageHeading>{title}</PageHeading>
      <p className="mt-4 max-w-[68ch] text-lg text-muted-foreground">{description}</p>
      {children}
    </section>
  );
}
