import { QRCodeSVG } from "qrcode.react";
import type { ReactNode } from "react";
import type { Journey } from "@/api/types";
import { CopyButton } from "@/components/CopyButton";
import { ct } from "@/components/copy";
import { Perforation } from "@/components/Perforation";
import { JourneyBadge } from "@/components/StatusBadge";
import { t } from "@/copy/id";
import { formatDateLong, formatTime, groupTicketCode } from "@/lib/idfmt";
import { cn } from "@/lib/utils";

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
  /** Nama penyelenggara di pojok kanan atas (opsional). */
  orgName?: string;
  /** Warna takik perforasi = warna permukaan di luar kartu (bawaan bg-background). */
  notchClassName?: string;
  className?: string;
};

/** Sudut bidik teal di luar zona tenang QR (dekoratif, bukan SVG agar QR tetap svg pertama). */
function QrCorners() {
  const base = "pointer-events-none absolute size-7 border-primary";
  return (
    <>
      <span
        aria-hidden="true"
        className={cn(base, "top-0 left-0 rounded-tl-xl border-t-[3px] border-l-[3px]")}
      />
      <span
        aria-hidden="true"
        className={cn(base, "top-0 right-0 rounded-tr-xl border-t-[3px] border-r-[3px]")}
      />
      <span
        aria-hidden="true"
        className={cn(base, "bottom-0 left-0 rounded-bl-xl border-b-[3px] border-l-[3px]")}
      />
      <span
        aria-hidden="true"
        className={cn(base, "right-0 bottom-0 rounded-br-xl border-r-[3px] border-b-[3px]")}
      />
    </>
  );
}

/**
 * Kartu tiket arah B: kepala berisi status, judul, dan rincian; perforasi bertakik; area QR putih
 * dengan zona tenang 4 modul (QRCodeSVG level M, 264px, minimal 240px) dan sudut bidik teal;
 * kode pendek JetBrains Mono dikelompokkan 4-4. QR hanya dirender saat ticket_issued.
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
  orgName,
  notchClassName,
  className,
}: TicketCardProps) {
  const showQr = journey.code === "ticket_issued" && Boolean(code);
  const dt = "text-xs leading-4 font-semibold text-muted-foreground";
  const dd = "mt-0.5 text-sm leading-5 font-bold text-foreground";
  return (
    <article
      className={cn(
        "surface-default mx-auto w-full max-w-[24rem] overflow-hidden rounded-3xl bg-card text-card-foreground shadow-raised",
        className,
      )}
    >
      <div className="flex flex-col gap-3 px-5 pt-5 pb-4">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <JourneyBadge journey={journey} />
          {orgName ? (
            <span className="text-xs font-bold text-muted-foreground">{orgName}</span>
          ) : null}
        </div>
        <h2 className="font-display text-[22px] leading-7 font-extrabold tracking-[-0.015em]">
          {eventTitle}
        </h2>
        <dl className="grid grid-cols-2 gap-x-4 gap-y-2.5">
          <div>
            <dt className={dt}>{ct("ticket.date")}</dt>
            <dd className={dd}>{formatDateLong(startsAt)}</dd>
          </div>
          <div>
            <dt className={dt}>{t("event.when")}</dt>
            <dd className={dd}>{formatTime(startsAt)}</dd>
          </div>
          {venue ? (
            <div>
              <dt className={dt}>{t("event.where")}</dt>
              <dd className={dd}>{venue}</dd>
            </div>
          ) : null}
          <div>
            <dt className={dt}>{t("ticket.holder")}</dt>
            <dd className={dd}>{holderName}</dd>
          </div>
        </dl>
      </div>
      <Perforation notchClassName={notchClassName} />
      <div className="flex flex-col items-center gap-3 px-5 pt-4 pb-5">
        {showQr && code ? (
          <>
            <div
              role="img"
              aria-label={t("ticket.qrAlt", { event: eventTitle })}
              className="relative rounded-md bg-qr-light p-3"
            >
              <QrCorners />
              <QRCodeSVG
                value={code}
                level="M"
                marginSize={4}
                size={264}
                fgColor="#0F2A22"
                bgColor="#FFFFFF"
                className="relative block h-auto w-[min(264px,72vw)] min-w-[240px]"
                aria-hidden="true"
              />
            </div>
            {shortCode ? (
              <>
                <p className="text-sm font-semibold text-muted-foreground">{t("ticket.code")}</p>
                <p className="pl-[0.18em] font-mono text-[22px] leading-7 font-bold tracking-[0.18em] select-all">
                  {groupTicketCode(shortCode)}
                </p>
                <CopyButton value={shortCode} label={t("btn.copyCode")} size="sm" />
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
