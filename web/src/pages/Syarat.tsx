import type { ReactNode } from "react";
import { Link } from "react-router";
import { PageHeading } from "@/components/PageHeading";
import { TERMS_EFFECTIVE, TERMS_VERSION } from "@/config";
import { syarat, type TermsItem, type TermsSection, termsVersionLabel } from "@/copy/syarat";
import { formatDateLong } from "@/lib/idfmt";
import { usePageTitle } from "@/lib/usePageTitle";
import { RingPattern } from "@/pages/Beranda";

export const termsSectionClass = "flex flex-col gap-3 py-8 first:pt-0 last:pb-0";
export const termsHeadingClass =
  "font-display text-2xl leading-tight font-extrabold tracking-[-0.02em]";
const listClass =
  "flex list-disc flex-col gap-2 pl-6 text-base leading-relaxed marker:text-primary";
const inlineLinkClass =
  "font-bold text-primary underline decoration-2 underline-offset-4 hover:text-primary-hover";

/** "Versi 1.0, berlaku sejak Sabtu, 17 Oktober 2026." dari TERMS_VERSION dan TERMS_EFFECTIVE. */
export function termsVersionText(): string {
  return termsVersionLabel
    .replace("{versi}", TERMS_VERSION)
    .replace("{tanggal}", formatDateLong(`${TERMS_EFFECTIVE}T00:00:00+07:00`));
}

/** Teks satu butir; placeholder {tautan} diganti tautan internal yang bergaris bawah. */
function TermsItemText({ item }: { item: TermsItem }) {
  if (typeof item === "string") return item;
  const [before, after = ""] = item.text.split("{tautan}");
  return (
    <>
      {before}
      <Link to={item.link.to} className={inlineLinkClass}>
        {item.link.label}
      </Link>
      {after}
    </>
  );
}

export function TermsList({ items }: { items: readonly TermsItem[] }) {
  return (
    <ul className={listClass}>
      {items.map((item) => (
        <li key={typeof item === "string" ? item : item.text}>
          <TermsItemText item={item} />
        </li>
      ))}
    </ul>
  );
}

export function TermsSectionBlock({ section }: { section: TermsSection }) {
  return (
    <section aria-labelledby={section.id} className={termsSectionClass}>
      <h2 id={section.id} className={termsHeadingClass}>
        {section.title}
      </h2>
      <TermsList items={section.items} />
    </section>
  );
}

/**
 * Kerangka dokumen arah B, sama dengan /privasi: pita teal berisi judul, ringkasan, dan versi;
 * isi dalam satu kartu putih yang menumpang tepi pita. Dipakai /syarat dan /kebijakan-refund.
 */
export function TermsDocument({
  title,
  lead,
  children,
}: {
  title: string;
  lead: string;
  children: ReactNode;
}) {
  usePageTitle(title);
  return (
    <article className="pb-16 md:pb-20">
      <header className="surface-inverse relative overflow-hidden bg-primary text-primary-foreground">
        <RingPattern corner className="lg:size-56" />
        <div className="relative mx-auto flex w-full max-w-[48rem] flex-col gap-4 px-4 pt-8 pb-20 sm:px-6 md:pt-12 md:pb-24">
          <PageHeading className="text-white">{title}</PageHeading>
          <p className="text-lg leading-relaxed text-ink-muted">{lead}</p>
          <p className="text-sm font-semibold text-ink-muted">{termsVersionText()}</p>
        </div>
      </header>
      <div className="relative z-10 mx-auto -mt-14 w-full max-w-[48rem] px-4 sm:px-6">
        <div className="flex flex-col divide-y divide-border rounded-3xl bg-card px-5 py-7 text-card-foreground shadow-raised sm:px-8 md:px-10 md:py-10">
          {children}
        </div>
      </div>
    </article>
  );
}

/** /syarat: Syarat dan Ketentuan (BL-07). Teks di copy/syarat.ts, draf yang ditinjau user (BL-23). */
export default function Syarat() {
  return (
    <TermsDocument title={syarat.title} lead={syarat.lead}>
      {syarat.sections.map((section) => (
        <TermsSectionBlock key={section.id} section={section} />
      ))}
    </TermsDocument>
  );
}
