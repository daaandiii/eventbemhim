import { PrinterIcon, XIcon } from "@phosphor-icons/react";
import { useEffect, useRef } from "react";
import { createPortal } from "react-dom";
import { LoadingBlock } from "@/components/States";
import { Button } from "@/components/ui/button";
import { t } from "@/copy/id";
import { pt } from "@/copy/panel";
import { type ParticipantExport, usePrintExport } from "@/features/panel/participants/api";
import { exportErrorMessage } from "@/features/panel/participants/format";
import { Card, FormError } from "@/features/panel/ui";
import { formatDateLong, formatDateTime, formatTimeRange } from "@/lib/idfmt";

/**
 * CSS cetak daftar hadir: hanya .pp-print-root yang tercetak (A4, garis hitam, header tabel
 * diulang per halaman lewat table-header-group). Di layar, salinan cetak disembunyikan; pratinjau
 * memakai tabel yang sama di dalam kartu.
 */
const PRINT_CSS = `
.pp-print-root { display: none; }
@media print {
  @page { size: A4 portrait; margin: 14mm 12mm; }
  html, body { background: #fff !important; }
  body > *:not(.pp-print-root) { display: none !important; }
  .pp-print-root { display: block !important; color: #000; font-size: 11pt; line-height: 1.35; }
  .pp-print-root h1 { font-size: 16pt; font-weight: 700; margin: 0 0 2mm; }
  .pp-print-root p { margin: 0 0 1mm; }
  .pp-print-root table { width: 100%; border-collapse: collapse; margin-top: 4mm; }
  .pp-print-root thead { display: table-header-group; }
  .pp-print-root tr { break-inside: avoid; page-break-inside: avoid; }
  .pp-print-root th, .pp-print-root td { border: 0.6pt solid #000; padding: 2mm 2.5mm; text-align: left; vertical-align: top; }
  .pp-print-root th { font-weight: 700; background: #eee; -webkit-print-color-adjust: exact; print-color-adjust: exact; }
  .pp-print-root td.pp-sign { width: 34%; height: 9mm; }
}
`;

function SheetHeader({ data }: { data: ParticipantExport }) {
  return (
    <>
      <h1 className="font-display text-xl leading-7 font-extrabold">
        {pt("pp.print.title")}: {data.event.title}
      </h1>
      <p className="text-sm text-muted-foreground">
        {pt("pp.print.eventTime", {
          tanggal: formatDateLong(data.event.starts_at),
          jam: formatTimeRange(data.event.starts_at, data.event.ends_at),
        })}
      </p>
      <p className="text-sm text-muted-foreground">
        {pt("pp.print.generated", {
          waktu: formatDateTime(data.generated_at),
          n: data.items.length,
        })}
      </p>
    </>
  );
}

const thClass = "border border-border bg-muted px-3 py-2 text-left text-[13px] font-bold";
const tdClass = "border border-border px-3 py-2 align-top text-sm";

/**
 * Tabel daftar hadir: No, Nama, NPM (bila disertakan), Tanda tangan kosong.
 * Kode tiket sengaja tidak dicetak: lembar ini berpindah tangan antarpeserta, sedangkan
 * kode tiket adalah kredensial masuk gerbang. Kode penuh hanya ada di unduhan CSV/JSON panitia.
 */
export function AttendanceSheetTable({ data }: { data: ParticipantExport }) {
  return (
    <table className="w-full min-w-[34rem] border-collapse">
      <caption className="sr-only">{pt("pp.print.caption", { judul: data.event.title })}</caption>
      <thead>
        <tr>
          <th scope="col" className={thClass}>
            {pt("pp.print.col.no")}
          </th>
          <th scope="col" className={thClass}>
            {pt("pp.print.col.name")}
          </th>
          {data.npm_included ? (
            <th scope="col" className={thClass}>
              {pt("pp.print.col.npm")}
            </th>
          ) : null}
          <th scope="col" className={thClass}>
            {pt("pp.print.col.sign")}
          </th>
        </tr>
      </thead>
      <tbody>
        {data.items.map((row) => (
          <tr key={row.registration_id}>
            <td className={`${tdClass} tabular-nums`}>{row.no}</td>
            <td className={`${tdClass} font-semibold`}>{row.name}</td>
            {data.npm_included ? <td className={tdClass}>{row.npm ?? ""}</td> : null}
            <td className={`${tdClass} pp-sign w-1/3`} />
          </tr>
        ))}
      </tbody>
    </table>
  );
}

/**
 * Pratinjau + cetak daftar hadir dari ekspor JSON (GET .../participants/export?format=json,
 * status confirmed). Salinan cetak dipasang langsung di body agar tata letak panel tidak ikut.
 */
export function PrintAttendance({
  orgId,
  eventId,
  attended,
  onClose,
}: {
  orgId: string;
  eventId: string;
  attended?: "true" | "false";
  onClose: () => void;
}) {
  const query = usePrintExport(orgId, eventId, { status: "confirmed", attended }, true);
  const headingRef = useRef<HTMLHeadingElement>(null);
  const data = query.data;

  useEffect(() => {
    headingRef.current?.focus();
  }, []);

  return (
    <Card className="gap-4">
      <style>{PRINT_CSS}</style>
      <div className="flex flex-wrap items-start justify-between gap-3">
        <h2 ref={headingRef} tabIndex={-1} className="font-display text-lg font-bold outline-none">
          {pt("pp.print.preview")}
        </h2>
        <div className="flex flex-wrap gap-2">
          <Button
            variant="teal"
            size="sm"
            disabled={!data || data.items.length === 0}
            onClick={() => window.print()}
          >
            <PrinterIcon aria-hidden="true" />
            {pt("pp.print.go")}
          </Button>
          <Button variant="secondary" size="sm" onClick={onClose}>
            <XIcon aria-hidden="true" />
            {pt("pp.print.close")}
          </Button>
        </div>
      </div>
      <p className="max-w-[68ch] text-sm text-muted-foreground">{pt("pp.print.previewBody")}</p>
      {query.isPending ? (
        <LoadingBlock rows={2} />
      ) : query.isError ? (
        <div className="flex flex-col items-start gap-3">
          <FormError>{exportErrorMessage(query.error)}</FormError>
          <Button variant="secondary" size="sm" onClick={() => void query.refetch()}>
            {t("btn.retry")}
          </Button>
        </div>
      ) : data ? (
        <>
          <div className="flex flex-col gap-1">
            <SheetHeader data={data} />
          </div>
          {data.items.length === 0 ? (
            <p className="text-base font-semibold">{pt("pp.print.empty")}</p>
          ) : (
            // Gulir horizontal hanya di dalam kartu pratinjau, bukan halaman.
            <div className="-mx-1 overflow-x-auto px-1">
              <AttendanceSheetTable data={data} />
            </div>
          )}
          {typeof document !== "undefined"
            ? createPortal(
                <div className="pp-print-root" aria-hidden="true">
                  <SheetHeader data={data} />
                  <AttendanceSheetTable data={data} />
                </div>,
                document.body,
              )
            : null}
        </>
      ) : null}
    </Card>
  );
}
