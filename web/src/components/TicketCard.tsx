import "@fontsource/atkinson-hyperlegible-mono/latin-400.css";
import { CalendarBlankIcon, MapPinIcon } from "@phosphor-icons/react";
import { QRCodeSVG } from "qrcode.react";
import type { ReactNode } from "react";
import type { Journey } from "@/api/types";
import { CopyButton } from "@/components/CopyButton";
import { JourneyBadge } from "@/components/StatusBadge";
import { t } from "@/copy/id";
import { formatDateTime, groupTicketCode } from "@/lib/idfmt";

type TicketCardProps = {
  eventTitle: string;
  startsAt: string;
  venue?: string | null;
  holderName: string;
  journey: Journey;
  /** Isi QR; hanya diberikan saat journey ticket_issued. */
  code?: string;
  shortCode?: string;
  /** Pengganti panel QR untuk keadaan lain (mis. "Sudah hadir pukul …"). */
  statusSlot?: ReactNode;
};

/**
 * Kartu tiket QR (MASTER §9.11): QRCodeSVG level M, marginSize 4, 264px (min 240px),
 * kode pendek Atkinson Mono dikelompokkan 4-4. QR hanya dirender saat ticket_issued.
 */
export function TicketCard({
  eventTitle,
  startsAt,
  venue,
  holderName,
  journey,
  code,
  shortCode,
  statusSlot,
}: TicketCardProps) {
  const showQr = journey.code === "ticket_issued" && Boolean(code);
  return (
    <article className="mx-auto w-full max-w-[24rem] overflow-hidden rounded-xl border border-border bg-card shadow-(--shadow-1)">
      <div className="flex flex-col gap-3 p-5">
        <h2 className="font-display text-2xl leading-[30px] font-bold">{eventTitle}</h2>
        <ul className="flex flex-col gap-1.5 text-sm text-muted-foreground">
          <li className="flex items-center gap-2">
            <CalendarBlankIcon aria-hidden="true" className="size-5 shrink-0" />
            {formatDateTime(startsAt)}
          </li>
          {venue ? (
            <li className="flex items-center gap-2">
              <MapPinIcon aria-hidden="true" className="size-5 shrink-0" />
              {venue}
            </li>
          ) : null}
        </ul>
        <div>
          <p className="text-sm text-muted-foreground">{t("ticket.holder")}</p>
          <p className="text-base font-bold">{holderName}</p>
        </div>
        <JourneyBadge journey={journey} />
      </div>
      <div aria-hidden="true" className="relative h-6">
        <span className="absolute top-1/2 -left-3 size-6 -translate-y-1/2 rounded-full border border-border bg-background" />
        <span className="absolute top-1/2 right-6 left-6 border-t-2 border-dashed border-border" />
        <span className="absolute top-1/2 -right-3 size-6 -translate-y-1/2 rounded-full border border-border bg-background" />
      </div>
      <div className="flex flex-col items-center gap-3 p-5">
        {showQr && code ? (
          <>
            <div
              role="img"
              aria-label={t("ticket.qrAlt", { event: eventTitle })}
              className="rounded-md bg-qr-light p-2"
            >
              <QRCodeSVG
                value={code}
                level="M"
                marginSize={4}
                size={264}
                fgColor="#0E1B1D"
                bgColor="#FFFFFF"
                className="h-auto w-[min(264px,72vw)] min-w-[240px]"
                aria-hidden="true"
              />
            </div>
            {shortCode ? (
              <>
                <p className="text-sm text-muted-foreground">{t("ticket.code")}</p>
                <p className="font-code text-[22px] leading-7 tracking-[0.12em] select-all">
                  {groupTicketCode(shortCode)}
                </p>
                <CopyButton value={shortCode} label={t("btn.copyCode")} />
              </>
            ) : null}
            <p className="text-center text-sm text-muted-foreground">{t("ticket.show")}</p>
            <p className="text-center text-sm text-muted-foreground">{t("ticket.brightness")}</p>
          </>
        ) : (
          (statusSlot ?? null)
        )}
      </div>
    </article>
  );
}
