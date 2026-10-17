import { CopySimpleIcon, type Icon, ProhibitIcon, XCircleIcon } from "@phosphor-icons/react";
import { kebijakanRefund, type RefundCaseId } from "@/copy/syarat";
import {
  TermsDocument,
  TermsList,
  TermsSectionBlock,
  termsHeadingClass,
  termsSectionClass,
} from "@/pages/Syarat";

/** Ikon dekoratif tiap pengecualian; maknanya dibawa judul dan teks. */
const caseIcons: Record<RefundCaseId, Icon> = {
  ganda: CopySimpleIcon,
  "kuota-penuh": ProhibitIcon,
  "event-batal": XCircleIcon,
};

/**
 * /kebijakan-refund (BL-07): tiket lunas tidak dapat di-refund atas permintaan peserta; tiga
 * pengecualian dicatat sistem dan diputuskan manual oleh panitia (keputusan user 17-10).
 */
export default function KebijakanRefund() {
  const doc = kebijakanRefund;
  const ex = doc.exceptions;
  return (
    <TermsDocument title={doc.title} lead={doc.lead}>
      <TermsSectionBlock section={doc.paid} />
      <section aria-labelledby={ex.id} className={termsSectionClass}>
        <h2 id={ex.id} className={termsHeadingClass}>
          {ex.title}
        </h2>
        <p className="text-base leading-relaxed">{ex.intro}</p>
        <ul className="flex flex-col gap-3">
          {ex.cases.map((item) => {
            const CaseIcon = caseIcons[item.id];
            return (
              <li
                key={item.id}
                className="flex items-start gap-4 rounded-2xl bg-background p-4 sm:p-5"
              >
                <span
                  aria-hidden="true"
                  className="inline-flex size-11 shrink-0 items-center justify-center rounded-[14px] bg-card text-primary"
                >
                  <CaseIcon weight="bold" className="size-[22px]" />
                </span>
                <div className="min-w-0">
                  <h3 className="font-display text-lg leading-snug font-bold">{item.title}</h3>
                  <p className="mt-1 text-base leading-relaxed">{item.body}</p>
                </div>
              </li>
            );
          })}
        </ul>
        <h3 className="mt-3 font-display text-lg leading-snug font-bold">{ex.handlingTitle}</h3>
        <TermsList items={ex.handling} />
      </section>
      {doc.sections.map((section) => (
        <TermsSectionBlock key={section.id} section={section} />
      ))}
    </TermsDocument>
  );
}
