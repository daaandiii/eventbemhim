import { DownloadSimpleIcon, InfoIcon, PrinterIcon } from "@phosphor-icons/react";
import { QRCodeCanvas, QRCodeSVG } from "qrcode.react";
import { type ReactNode, useEffect, useRef, useState } from "react";
import type { Journey } from "@/api/types";
import { CopyButton } from "@/components/CopyButton";
import { ct } from "@/components/copy";
import { Perforation } from "@/components/Perforation";
import { JourneyBadge } from "@/components/StatusBadge";
import { Button } from "@/components/ui/button";
import { toast } from "@/components/ui/toast";
import { APP_NAME, t } from "@/copy/id";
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
  /**
   * Slug event: bila diisi dan QR tampil, kartu memuat tombol "Simpan tiket" (PNG dari canvas,
   * nama berkas tiket-<slug>.png) dan "Cetak" (window.print hanya untuk kartu ini) beserta anjuran
   * menyimpan sebelum hari-H (BL-54).
   */
  saveSlug?: string;
  className?: string;
};

/**
 * CSS cetak: saat sebuah kartu ditandai data-ticket-printing, semua elemen lain disembunyikan
 * (display none, jadi tidak ada halaman kosong) dan leluhurnya dibuat polos.
 */
const PRINT_CSS = `@media print {
  @page { margin: 12mm; }
  html, body { background: #fff !important; }
  body:has([data-ticket-printing]) *:not(:has([data-ticket-printing])):not([data-ticket-printing]):not([data-ticket-printing] *) { display: none !important; }
  body:has([data-ticket-printing]) *:has([data-ticket-printing]) { margin: 0 !important; padding: 0 !important; min-height: 0 !important; transform: none !important; box-shadow: none !important; background: none !important; position: static !important; overflow: visible !important; }
  [data-ticket-printing] { margin: 0 auto !important; box-shadow: none !important; border: 1px solid #d5e3e0; break-inside: avoid; -webkit-print-color-adjust: exact; print-color-adjust: exact; }
  [data-ticket-printing] [data-print-hide] { display: none !important; }
}`;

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
  saveSlug,
  className,
}: TicketCardProps) {
  const showQr = journey.code === "ticket_issued" && Boolean(code);
  const actions = showQr && Boolean(saveSlug);
  const articleRef = useRef<HTMLElement>(null);
  const dt = "text-xs leading-4 font-semibold text-muted-foreground";
  const dd = "mt-0.5 text-sm leading-5 font-bold text-foreground";
  return (
    <article
      ref={articleRef}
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
            <p className="text-center text-sm text-muted-foreground" data-print-hide="">
              {t("ticket.brightness")}
            </p>
            {actions && saveSlug ? (
              <TicketSaveActions
                articleRef={articleRef}
                slug={saveSlug}
                code={code}
                eventTitle={eventTitle}
                startsAt={startsAt}
                venue={venue}
                holderName={holderName}
                shortCode={shortCode}
                orgName={orgName}
              />
            ) : null}
          </>
        ) : (
          (statusSlot ?? null)
        )}
      </div>
    </article>
  );
}

type SaveProps = {
  articleRef: React.RefObject<HTMLElement | null>;
  slug: string;
  code: string;
  eventTitle: string;
  startsAt: string;
  venue?: string | null;
  holderName: string;
  shortCode?: string;
  orgName?: string;
};

/**
 * Tombol Simpan tiket dan Cetak. QR untuk PNG digambar oleh QRCodeCanvas tersembunyi dari kode
 * yang sama (dirender hanya selama proses simpan); modul canvas dimuat lazy. Kode tiket tidak
 * dikirim ke mana pun dan tidak dicatat.
 */
function TicketSaveActions({
  articleRef,
  slug,
  code,
  eventTitle,
  startsAt,
  venue,
  holderName,
  shortCode,
  orgName,
}: SaveProps) {
  const [saving, setSaving] = useState(false);
  const qrRef = useRef<HTMLCanvasElement>(null);

  // Efek induk berjalan setelah efek QRCodeCanvas (anak) menggambar, jadi canvas QR sudah terisi.
  useEffect(() => {
    if (!saving) return;
    let cancelled = false;
    (async () => {
      try {
        const qr = qrRef.current;
        if (!qr) throw new Error("qr-missing");
        const mod = await import("@/pages/event/ticketImage");
        const blob = await mod.renderTicketPng({
          eventTitle,
          dateText: formatDateLong(startsAt),
          timeText: formatTime(startsAt),
          venue,
          holderName,
          orgName,
          shortCodeGrouped: shortCode ? groupTicketCode(shortCode) : null,
          qr,
          labels: {
            brand: APP_NAME,
            date: ct("ticket.date"),
            venue: t("event.where"),
            holder: t("ticket.holder"),
            code: t("ticket.code"),
            footer: t("pub.ticket.imageFooter"),
          },
        });
        if (cancelled) return;
        mod.downloadBlob(blob, mod.ticketFilename(slug));
        toast(t("pub.ticket.saved"));
      } catch {
        if (!cancelled) toast(t("pub.ticket.saveFailed"), "warning");
      } finally {
        if (!cancelled) setSaving(false);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [saving, eventTitle, startsAt, venue, holderName, orgName, shortCode, slug]);

  // Pembersih cetak yang sedang aktif; dipanggil juga saat kartu dilepas.
  const printCleanupRef = useRef<(() => void) | null>(null);
  useEffect(() => () => printCleanupRef.current?.(), []);

  const onPrint = () => {
    const el = articleRef.current;
    if (!el) return;
    printCleanupRef.current?.();
    el.setAttribute("data-ticket-printing", "");
    // Di browser HP (iOS Safari, Chrome Android) print() tidak memblok: pratinjau diambil setelah
    // fungsi kembali. Penanda baru dilepas saat afterprint, saat media print kembali ke layar, atau
    // (cadangan) pada interaksi berikutnya di halaman, atau paling lambat 60 detik. Tidak pernah
    // langsung.
    const mql = typeof window.matchMedia === "function" ? window.matchMedia("print") : null;
    let sawPrint = false;
    const onMedia = (e: MediaQueryListEvent) => {
      if (e.matches) sawPrint = true;
      else if (sawPrint) cleanup();
    };
    const onInteract = () => cleanup();
    const armTimer = window.setTimeout(() => {
      window.addEventListener("focus", onInteract);
      window.addEventListener("pointerdown", onInteract);
    }, 1000);
    const hardTimer = window.setTimeout(() => cleanup(), 60_000);
    function cleanup() {
      el?.removeAttribute("data-ticket-printing");
      window.removeEventListener("afterprint", cleanup);
      window.removeEventListener("focus", onInteract);
      window.removeEventListener("pointerdown", onInteract);
      mql?.removeEventListener?.("change", onMedia);
      window.clearTimeout(armTimer);
      window.clearTimeout(hardTimer);
      if (printCleanupRef.current === cleanup) printCleanupRef.current = null;
    }
    printCleanupRef.current = cleanup;
    window.addEventListener("afterprint", cleanup);
    mql?.addEventListener?.("change", onMedia);
    try {
      window.print();
    } catch {
      cleanup();
    }
  };

  return (
    <div data-print-hide="" className="flex w-full flex-col gap-3 border-t border-border pt-4">
      <style href="eventbemhim-ticket-print" precedence="default">
        {PRINT_CSS}
      </style>
      <p className="flex items-start gap-2 rounded-2xl bg-accent p-3 text-sm leading-5 text-accent-foreground">
        <InfoIcon aria-hidden="true" weight="bold" className="mt-0.5 size-4 shrink-0" />
        {t("pub.ticket.saveHint")}
      </p>
      <div className="grid grid-cols-1 gap-2 min-[360px]:grid-cols-2">
        <Button
          variant="teal"
          size="sm"
          loading={saving}
          loadingText={t("pub.ticket.saving")}
          onClick={() => setSaving(true)}
          aria-label={t("pub.ticket.saveLabel", { judul: eventTitle })}
        >
          <DownloadSimpleIcon aria-hidden="true" weight="bold" />
          {t("pub.ticket.save")}
        </Button>
        <Button
          variant="outline"
          size="sm"
          onClick={onPrint}
          aria-label={t("pub.ticket.printLabel", { judul: eventTitle })}
        >
          <PrinterIcon aria-hidden="true" weight="bold" />
          {t("pub.ticket.print")}
        </Button>
      </div>
      {saving ? (
        <div hidden>
          <QRCodeCanvas
            ref={qrRef}
            value={code}
            level="M"
            marginSize={4}
            size={620}
            fgColor="#0F2A22"
            bgColor="#FFFFFF"
            aria-hidden="true"
          />
        </div>
      ) : null}
    </div>
  );
}
