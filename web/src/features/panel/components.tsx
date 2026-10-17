import {
  ArrowsClockwiseIcon,
  BroadcastIcon,
  BrowserIcon,
  CalendarXIcon,
  CheckCircleIcon,
  CheckIcon,
  CpuIcon,
  CreditCardIcon,
  GearSixIcon,
  HourglassHighIcon,
  HourglassLowIcon,
  type Icon,
  InfoIcon,
  LockSimpleIcon,
  MapPinIcon,
  PencilSimpleLineIcon,
  ProhibitIcon,
  QrCodeIcon,
  QuestionIcon,
  WarningCircleIcon,
  WarningIcon,
  WifiSlashIcon,
  XCircleIcon,
} from "@phosphor-icons/react";
import { useQueryClient } from "@tanstack/react-query";
import { QRCodeSVG } from "qrcode.react";
import { useEffect, useRef, useState } from "react";
import { streamUrl } from "@/api/sse";
import { CopyButton } from "@/components/CopyButton";
import { EmptyState, ErrorState, LoadingBlock } from "@/components/States";
import { DemoChip, StatusBadge } from "@/components/StatusBadge";
import { t } from "@/copy/id";
import { pt } from "@/copy/panel";
import type { Tone } from "@/features/journey/journey";
import {
  pk,
  requestOrgStreamTicket,
  useAttendanceSummary,
  useRecentScans,
} from "@/features/panel/api";
import {
  deviceStatusView,
  entryMethodLabel,
  eventStatusView,
  funnelRows,
  type SourceKind,
  scanResultView,
  sourceView,
} from "@/features/panel/format";
import type { DeviceCreated, FunnelStep } from "@/features/panel/types";
import { Card, cardClass, cardTitleClass, Disclosure, Meter } from "@/features/panel/ui";
import { formatClock, formatDateShort, formatNumber, formatPercent, formatTime } from "@/lib/idfmt";
import { cn } from "@/lib/utils";

/*
 * Widget khusus panel panitia (badge status, funnel, hadir langsung, pemindaian, pemasangan
 * perangkat). Primitif tampilan generik ada di features/panel/ui agar bisa dipakai admin.
 */

const toneIcon: Record<Tone, Icon> = {
  success: CheckCircleIcon,
  warning: WarningCircleIcon,
  info: InfoIcon,
  danger: XCircleIcon,
  neutral: InfoIcon,
};

export function ToneBadge({
  tone,
  label,
  size,
  icon,
  className,
}: {
  tone: Tone;
  label: string;
  size?: "sm" | "md";
  icon?: Icon;
  className?: string;
}) {
  return (
    <StatusBadge
      tone={tone}
      label={label}
      icon={icon ?? toneIcon[tone]}
      size={size}
      className={className}
    />
  );
}

const eventStatusIcon: Partial<Record<string, Icon>> = {
  draft: PencilSimpleLineIcon,
  published: CheckCircleIcon,
  closed: LockSimpleIcon,
  cancelled: ProhibitIcon,
};

export function EventStatusBadge({ status }: { status: string }) {
  const v = eventStatusView(status);
  return <ToneBadge tone={v.tone} label={v.label} icon={eventStatusIcon[status]} size="sm" />;
}

const deviceStatusIcon: Partial<Record<string, Icon>> = {
  pending_enroll: HourglassHighIcon,
  active: CheckCircleIcon,
  revoked: ProhibitIcon,
  expired: CalendarXIcon,
};

export function DeviceStatusBadge({ status }: { status: string }) {
  const v = deviceStatusView(status);
  return <ToneBadge tone={v.tone} label={v.label} icon={deviceStatusIcon[status]} size="sm" />;
}

const scanIcon: Partial<Record<string, Icon>> = {
  VALID: CheckIcon,
  ALREADY_RECORDED: ArrowsClockwiseIcon,
  DUPLIKAT: WarningIcon,
  SALAH_EVENT: CalendarXIcon,
  DICABUT: ProhibitIcon,
  BELUM_DIBUKA: HourglassHighIcon,
  KEDALUWARSA: HourglassLowIcon,
  TIDAK_DIKENAL: QuestionIcon,
  INVALID_FORMAT: XCircleIcon,
};

/**
 * Hasil pindai seperti layar pemindai: huruf kapital (VALID, SUDAH DIPAKAI), ikon per hasil.
 * Kapital lewat CSS saja; teks DOM tetap label MICROCOPY ("Valid", "Sudah dipakai").
 */
export function ScanResultBadge({ result }: { result: string }) {
  const v = scanResultView(result);
  return (
    <ToneBadge
      tone={v.tone}
      label={v.label}
      icon={scanIcon[result]}
      size="sm"
      className="tracking-[0.04em] uppercase"
    />
  );
}

const sourceIcon: Record<SourceKind, Icon> = {
  core: CpuIcon,
  absensi: QrCodeIcon,
  tripay: CreditCardIcon,
  panel: BrowserIcon,
  worker: GearSixIcon,
  other: InfoIcon,
};

/** Badge source_system (Core/Absensi/Tripay/Panel/Sistem): satu gaya kategori, ikon per sumber. */
export function SourceBadge({ source }: { source: string }) {
  const v = sourceView(source);
  return <StatusBadge tone="info" label={v.label} icon={sourceIcon[v.kind]} size="sm" />;
}

/**
 * "20 (100%)": angka Bricolage tebal + persen redup. Teks utuh tetap ada (sr-only) untuk pembaca
 * layar dan pencarian teks; bagian visual aria-hidden. Bila template tidak diawali angka,
 * label ditampilkan apa adanya.
 */
function CountShare({ count, ratio }: { count: number; ratio: number }) {
  const n = formatNumber(count);
  const label = pt("funnel.label", { n, persen: formatPercent(ratio) });
  if (!label.startsWith(n)) {
    return <span className="text-sm font-bold whitespace-nowrap tabular-nums">{label}</span>;
  }
  return (
    <span className="whitespace-nowrap tabular-nums">
      <span className="sr-only">{label}</span>
      <span aria-hidden="true">
        <span className="font-display text-base font-extrabold">{n}</span>
        <span className="text-sm font-semibold text-muted-foreground">{label.slice(n.length)}</span>
      </span>
    </span>
  );
}

/**
 * Funnel kumulatif Daftar, Lunas, Tiket terbit, Hadir, Sertifikat. Bar CSS teal di jalur tint
 * (bukan chart library) dengan angka + persen tertulis; tabel data lewat "Lihat data".
 */
export function Funnel({ steps }: { steps: FunnelStep[] | null | undefined }) {
  const rows = funnelRows(steps);
  const base = rows[0]?.count ?? 0;
  return (
    <figure className={cn(cardClass, "gap-5")}>
      <figcaption className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
        <h2 className={cardTitleClass}>{pt("funnel.title")}</h2>
        <span className="text-[13px] leading-5 font-semibold text-muted-foreground">
          {pt("funnel.base", { n: formatNumber(base) })}
        </span>
      </figcaption>
      <ol className="flex flex-col gap-3.5" aria-label={pt("funnel.caption")}>
        {rows.map((row) => (
          <li key={row.milestone} className="flex flex-col gap-1.5">
            <div className="flex items-baseline justify-between gap-3">
              <span className="text-sm font-bold">{row.label}</span>
              <CountShare count={row.count} ratio={row.ratio} />
            </div>
            <Meter ratio={row.ratio} min={row.count > 0 ? 0.02 : 0} className="h-[18px]" />
          </li>
        ))}
      </ol>
      <Disclosure summary={pt("chart.data")} className="-mb-2">
        <table className="mt-1 mb-2 w-full text-left text-sm">
          <caption className="sr-only">{pt("funnel.caption")}</caption>
          <tbody>
            {rows.map((row) => (
              <tr key={row.milestone} className="border-t border-border">
                <th scope="row" className="py-2 pr-3 font-normal">
                  {row.label}
                </th>
                <td className="py-2 text-right tabular-nums">{formatNumber(row.count)}</td>
                <td className="py-2 pl-3 text-right tabular-nums">{formatPercent(row.ratio)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </Disclosure>
    </figure>
  );
}

export type StreamState = "connecting" | "open" | "closed";

/**
 * SSE org sebagai akselerator (PLAN §4g): tiket sekali pakai lalu EventSource; setiap sinyal
 * "invalidate" memicu refetch ringkasan kehadiran dan dashboard. Gagal = polling saja.
 */
export function useOrgStream(orgId: string, eventId: string | undefined): StreamState {
  const qc = useQueryClient();
  const [state, setState] = useState<StreamState>("connecting");
  const retries = useRef(0);
  useEffect(() => {
    if (!orgId || typeof EventSource === "undefined") {
      setState("closed");
      return;
    }
    let source: EventSource | undefined;
    let timer: ReturnType<typeof setTimeout> | undefined;
    let cancelled = false;
    const connect = async () => {
      setState("connecting");
      try {
        const ticket = await requestOrgStreamTicket(orgId);
        if (cancelled) return;
        // streamUrl hanya menerima URL stream same-origin; URL lain dari server diabaikan.
        source = new EventSource(streamUrl(ticket));
        source.onopen = () => {
          retries.current = 0;
          setState("open");
        };
        source.addEventListener("invalidate", () => {
          if (eventId) void qc.invalidateQueries({ queryKey: pk.summary(orgId, eventId) });
          void qc.invalidateQueries({ queryKey: pk.dashboard(orgId) });
        });
        source.onerror = () => {
          source?.close();
          setState("closed");
          schedule();
        };
      } catch {
        if (!cancelled) {
          setState("closed");
          schedule();
        }
      }
    };
    const schedule = () => {
      if (cancelled || retries.current >= 5) return;
      retries.current += 1;
      const delay = Math.min(60_000, 2_000 * 2 ** retries.current) + Math.random() * 1_000;
      timer = setTimeout(() => void connect(), delay);
    };
    void connect();
    return () => {
      cancelled = true;
      if (timer) clearTimeout(timer);
      source?.close();
    };
  }, [orgId, eventId, qc]);
  return state;
}

/** Jeda minimum antarpengumuman pembaca layar penghitung hadir (MASTER §9.6). */
const ATTENDANCE_ANNOUNCE_GAP_MS = 30_000;

/**
 * Teks wilayah live penghitung hadir. Hanya berubah saat angka hadir berubah: refetch dengan angka
 * sama (jam "Diperbarui" baru, status koneksi) tidak diumumkan. Paling sering sekali per 30 detik;
 * perubahan di dalam jeda digabung lalu diumumkan dengan angka terbaru saat jeda habis. Angka awal
 * tidak diumumkan karena sudah terbaca bersama isi halaman.
 */
function useAttendanceAnnouncement(attended?: number, confirmed?: number): string {
  const [message, setMessage] = useState("");
  const latest = useRef({ attended, confirmed });
  const announced = useRef<number | undefined>(undefined);
  const lastAt = useRef(Number.NEGATIVE_INFINITY);
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  useEffect(() => {
    latest.current = { attended, confirmed };
  });
  useEffect(() => {
    if (attended === undefined) return;
    if (announced.current === undefined) {
      announced.current = attended;
      return;
    }
    if (attended === announced.current || timer.current !== undefined) return;
    const flush = () => {
      timer.current = undefined;
      const current = latest.current;
      if (current.attended === undefined || current.attended === announced.current) return;
      announced.current = current.attended;
      lastAt.current = Date.now();
      setMessage(
        t("live.announce", {
          n: formatNumber(current.attended),
          total: formatNumber(current.confirmed ?? 0),
        }),
      );
    };
    const wait = lastAt.current + ATTENDANCE_ANNOUNCE_GAP_MS - Date.now();
    if (wait <= 0) flush();
    else timer.current = setTimeout(flush, wait);
  }, [attended]);
  useEffect(
    () => () => {
      clearTimeout(timer.current);
      timer.current = undefined;
    },
    [],
  );
  return message;
}

/**
 * Penghitung hadir langsung: polling attendance-summary (jalur utama) + SSE (akselerator).
 * Hanya isi (angka, konteks, batang, status koneksi); kartu pembungkus dari pemanggil.
 * tone "teal" untuk kartu teal (angka putih, batang lime), "light" untuk kartu putih.
 * Pembaca layar hanya diberi tahu perubahan angka hadir (useAttendanceAnnouncement); status
 * koneksi dan jam "Diperbarui" tetap terlihat tetapi di luar wilayah live.
 */
export function LiveAttendance({
  orgId,
  eventId,
  demo,
  stream = true,
  tone = "light",
}: {
  orgId: string;
  eventId: string;
  demo?: boolean;
  stream?: boolean;
  tone?: "light" | "teal";
}) {
  const streamState = useOrgStream(stream ? orgId : "", eventId);
  const live = streamState === "open";
  const summary = useAttendanceSummary(orgId, eventId, live ? 30_000 : 15_000);
  const announcement = useAttendanceAnnouncement(summary.data?.attended, summary.data?.confirmed);
  if (summary.isPending) return <LoadingBlock rows={1} />;
  if (summary.isError) {
    // Kotak galat berlatar terang: cincin fokus kembali teal walau kartunya teal.
    return (
      <div className="surface-default">
        <ErrorState error={summary.error} onRetry={() => void summary.refetch()} />
      </div>
    );
  }
  const s = summary.data;
  const onTeal = tone === "teal";
  // flex-1 + status mt-auto: di kartu yang ditarik setinggi barisnya, status koneksi turun ke dasar.
  return (
    <div className="flex flex-1 flex-col gap-3">
      {demo ? <DemoChip inverse={onTeal} className="self-start" /> : null}
      <div>
        <p
          className={cn(
            "font-display text-[52px] leading-none font-extrabold tracking-[-0.04em] tabular-nums",
            onTeal ? "text-primary-foreground" : "text-foreground",
          )}
        >
          {formatNumber(s.attended)}
        </p>
        <p
          className={cn(
            "mt-2 text-[13px] leading-5 font-semibold",
            onTeal ? "text-ink-muted" : "text-muted-foreground",
          )}
        >
          {pt("kpi.ofConfirmed", { n: formatNumber(s.confirmed) })}
        </p>
      </div>
      <Meter
        ratio={s.confirmed > 0 ? s.attended / s.confirmed : 0}
        className="h-3"
        trackClassName={onTeal ? "bg-white/20" : "bg-muted"}
        fillClassName={onTeal ? "bg-spark" : "bg-primary"}
      />
      <p
        className={cn(
          "mt-auto flex flex-wrap items-center gap-x-3 gap-y-2 pt-1 text-sm",
          onTeal ? "text-ink-muted" : "text-muted-foreground",
        )}
      >
        {live ? (
          <StatusBadge tone="success" label={pt("live.on")} icon={BroadcastIcon} size="sm" />
        ) : (
          <span className="inline-flex items-center gap-1.5">
            <WifiSlashIcon aria-hidden="true" weight="bold" className="size-4 shrink-0" />
            {pt("live.off")}
          </span>
        )}
        <span>{pt("live.updated", { jam: formatClock(s.generated_at) })}</span>
      </p>
      <p className="sr-only" aria-live="polite" aria-atomic="true">
        {announcement}
      </p>
    </div>
  );
}

/**
 * Widget "Pemindaian terbaru, sumber: Absensi" (dibaca lewat core, polling 10 dtk): jam pindai
 * JetBrains Mono, lokasi gerbang, badge hasil seperti layar pemindai.
 */
export function ScanFeed({ orgId, eventId }: { orgId: string; eventId: string }) {
  const scans = useRecentScans(orgId, eventId);
  return (
    <Card title={pt("scans.widget")}>
      {scans.isPending ? (
        <LoadingBlock rows={2} />
      ) : scans.isError ? (
        <ErrorState error={scans.error} onRetry={() => void scans.refetch()} />
      ) : scans.data.items.length === 0 ? (
        <EmptyState
          icon={QrCodeIcon}
          body={pt("scans.empty")}
          className="rounded-none bg-transparent p-0 shadow-none md:p-0"
        />
      ) : (
        <ul className="flex flex-col divide-y divide-border">
          {scans.data.items.map((scan) => (
            <li
              key={scan.scan_id}
              className="flex items-center justify-between gap-3 py-3 first:pt-0 last:pb-0"
            >
              <div className="flex min-w-0 flex-col gap-0.5">
                <time
                  dateTime={scan.scanned_at}
                  className="font-mono text-sm leading-5 font-bold text-foreground"
                >
                  {formatTime(scan.scanned_at)}
                </time>
                <div className="flex flex-wrap items-center gap-x-3 gap-y-0.5 text-[13px] leading-5 text-muted-foreground">
                  <span className="inline-flex min-w-0 items-center gap-1.5">
                    <MapPinIcon aria-hidden="true" weight="bold" className="size-3.5 shrink-0" />
                    <span className="truncate">{scan.device_label}</span>
                  </span>
                  <span>
                    {entryMethodLabel(scan.entry_method)}, {formatDateShort(scan.scanned_at)}
                  </span>
                </div>
              </div>
              <ScanResultBadge result={scan.result} />
            </li>
          ))}
        </ul>
      )}
      <p className="text-[13px] leading-5 text-muted-foreground">{pt("scans.refresh")}</p>
    </Card>
  );
}

/** Sudut bidik teal di luar zona tenang QR (dekoratif), sama dengan kartu tiket peserta. */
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

/** Kode 8 karakter dikelompokkan 4-4 secara visual saja; teks DOM tetap utuh tanpa spasi. */
function GroupedCode({ code }: { code: string }) {
  if (code.length !== 8) return <>{code}</>;
  return (
    <>
      <span>{code.slice(0, 4)}</span>
      <span className="ml-[0.5em]">{code.slice(4)}</span>
    </>
  );
}

/** Hasil pembuatan perangkat: QR enroll + tautan /absensi/pasang#t= + kode 8 karakter. */
export function EnrollPanel({ created }: { created: DeviceCreated }) {
  return (
    <div className="flex flex-col gap-5">
      <p className="text-base">{pt("device.enroll", { kode: created.enroll_code })}</p>
      <div className="flex flex-col items-center gap-5 sm:flex-row sm:items-start">
        <div className="relative shrink-0 rounded-md bg-qr-light p-3">
          <QrCorners />
          <QRCodeSVG
            value={created.enroll_url}
            size={232}
            level="M"
            marginSize={4}
            fgColor="#0F2A22"
            bgColor="#FFFFFF"
            title={pt("device.enroll.link")}
            className="relative block h-auto w-[min(232px,64vw)]"
          />
        </div>
        <div className="flex w-full min-w-0 flex-col gap-4">
          <div className="flex flex-col gap-1.5">
            <span className="text-sm font-bold text-muted-foreground">
              {pt("device.enroll.code")}
            </span>
            <code
              data-testid="enroll-code"
              className="pl-[0.18em] font-mono text-[26px] leading-8 font-bold tracking-[0.18em] text-foreground select-all"
            >
              <GroupedCode code={created.enroll_code} />
            </code>
            <CopyButton value={created.enroll_code} size="sm" className="w-fit" />
          </div>
          <div className="flex flex-col gap-1.5">
            <span className="text-sm font-bold text-muted-foreground">
              {pt("device.enroll.link")}
            </span>
            <a
              href={created.enroll_url}
              target="_blank"
              rel="noreferrer noopener"
              className="inline-flex min-h-11 items-center text-sm font-bold break-all text-primary underline underline-offset-[3px] hover:text-primary-hover"
            >
              {created.enroll_url}
            </a>
            <CopyButton value={created.enroll_url} size="sm" className="w-fit" />
          </div>
        </div>
      </div>
      <p className="rounded-2xl bg-muted px-4 py-3 text-sm text-meta">
        {pt("device.enroll.expires", { jam: formatClock(created.enroll_expires_at) })}.{" "}
        {pt("device.enroll.once")}
      </p>
    </div>
  );
}
