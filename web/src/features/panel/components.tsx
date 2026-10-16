import {
  BroadcastIcon,
  CheckCircleIcon,
  type Icon,
  InfoIcon,
  QrCodeIcon,
  WarningCircleIcon,
  WifiSlashIcon,
  XCircleIcon,
} from "@phosphor-icons/react";
import { useQueryClient } from "@tanstack/react-query";
import { QRCodeSVG } from "qrcode.react";
import { type ReactNode, useEffect, useRef, useState } from "react";
import { streamUrl } from "@/api/sse";
import { CopyButton } from "@/components/CopyButton";
import { KpiCard } from "@/components/KpiCard";
import { EmptyState, ErrorState, LoadingBlock } from "@/components/States";
import { StatusBadge } from "@/components/StatusBadge";
import { pt } from "@/copy/panel";
import type { Tone } from "@/features/journey/journey";
import {
  pk,
  requestOrgStreamTicket,
  useAttendanceSummary,
  useRecentScans,
} from "@/features/panel/api";
import {
  entryMethodLabel,
  eventStatusView,
  funnelRows,
  scanResultView,
  sourceView,
} from "@/features/panel/format";
import type { DeviceCreated, FunnelStep } from "@/features/panel/types";
import { formatClock, formatDateTime, formatNumber, formatPercent } from "@/lib/idfmt";
import { cn } from "@/lib/utils";

const toneIcon: Record<Tone, Icon> = {
  success: CheckCircleIcon,
  warning: WarningCircleIcon,
  info: InfoIcon,
  danger: XCircleIcon,
  neutral: InfoIcon,
};

/** Bagian halaman panel: judul h2 + aksi opsional. */
export function Section({
  title,
  actions,
  children,
  className,
}: {
  title: string;
  actions?: ReactNode;
  children: ReactNode;
  className?: string;
}) {
  return (
    <section className={cn("flex flex-col gap-4", className)}>
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h2 className="font-display text-xl font-bold md:text-[22px]">{title}</h2>
        {actions ? <div className="flex flex-wrap gap-2">{actions}</div> : null}
      </div>
      {children}
    </section>
  );
}

export function ToneBadge({
  tone,
  label,
  size,
}: {
  tone: Tone;
  label: string;
  size?: "sm" | "md";
}) {
  return <StatusBadge tone={tone} label={label} icon={toneIcon[tone]} size={size} />;
}

export function EventStatusBadge({ status }: { status: string }) {
  const v = eventStatusView(status);
  return <ToneBadge tone={v.tone} label={v.label} size="sm" />;
}

/** Badge source_system (Core/Absensi/Tripay/Sistem) untuk timeline dan audit. */
export function SourceBadge({ source }: { source: string }) {
  const v = sourceView(source);
  return <StatusBadge tone={v.tone} label={v.label} icon={BroadcastIcon} size="sm" />;
}

/**
 * Funnel kumulatif Daftar, Lunas, Tiket terbit, Hadir, Sertifikat. Bar CSS (bukan chart
 * library) dengan angka + persen tertulis; tabel data tersedia lewat "Lihat data".
 */
export function Funnel({ steps }: { steps: FunnelStep[] | null | undefined }) {
  const rows = funnelRows(steps);
  return (
    <figure className="flex flex-col gap-3 rounded-lg border border-border bg-card p-4 md:p-6">
      <figcaption className="font-bold">{pt("funnel.title")}</figcaption>
      <ol className="flex flex-col gap-3" aria-label={pt("funnel.caption")}>
        {rows.map((row) => (
          <li
            key={row.milestone}
            className="grid grid-cols-[7.5rem_1fr] items-center gap-3 sm:grid-cols-[9rem_1fr]"
          >
            <span className="text-sm font-bold">{row.label}</span>
            <div className="flex items-center gap-3">
              <div aria-hidden="true" className="h-6 flex-1 overflow-hidden rounded-sm bg-muted">
                <div
                  className="h-full rounded-sm bg-primary"
                  style={{ width: `${Math.max(row.count > 0 ? 2 : 0, row.ratio * 100)}%` }}
                />
              </div>
              <span className="min-w-[6.5rem] text-right text-sm tabular-nums">
                {pt("funnel.label", {
                  n: formatNumber(row.count),
                  persen: formatPercent(row.ratio),
                })}
              </span>
            </div>
          </li>
        ))}
      </ol>
      <details className="text-sm">
        <summary className="cursor-pointer font-bold text-primary">{pt("chart.data")}</summary>
        <table className="mt-2 w-full text-left">
          <caption className="sr-only">{pt("funnel.caption")}</caption>
          <tbody>
            {rows.map((row) => (
              <tr key={row.milestone} className="border-t border-border">
                <th scope="row" className="py-1 pr-3 font-normal">
                  {row.label}
                </th>
                <td className="py-1 text-right tabular-nums">{formatNumber(row.count)}</td>
                <td className="py-1 text-right tabular-nums">{formatPercent(row.ratio)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </details>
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

/** Penghitung hadir langsung: polling attendance-summary (jalur utama) + SSE (akselerator). */
export function LiveAttendance({
  orgId,
  eventId,
  demo,
  stream = true,
}: {
  orgId: string;
  eventId: string;
  demo?: boolean;
  stream?: boolean;
}) {
  const streamState = useOrgStream(stream ? orgId : "", eventId);
  const live = streamState === "open";
  const summary = useAttendanceSummary(orgId, eventId, live ? 30_000 : 15_000);
  if (summary.isPending) return <LoadingBlock rows={1} />;
  if (summary.isError)
    return <ErrorState error={summary.error} onRetry={() => void summary.refetch()} />;
  const s = summary.data;
  return (
    <div className="flex flex-col gap-2">
      <KpiCard
        label={pt("kpi.attendingNow")}
        value={s.attended}
        context={pt("kpi.ofConfirmed", { n: formatNumber(s.confirmed) })}
        progress={s.confirmed > 0 ? s.attended / s.confirmed : 0}
        demo={demo}
      />
      <p
        className="flex flex-wrap items-center gap-2 text-sm text-muted-foreground"
        aria-live="polite"
      >
        {live ? (
          <StatusBadge tone="success" label={pt("live.on")} icon={BroadcastIcon} size="sm" />
        ) : (
          <span className="inline-flex items-center gap-1.5">
            <WifiSlashIcon aria-hidden="true" className="size-4" />
            {pt("live.off")}
          </span>
        )}
        <span>{pt("live.updated", { jam: formatClock(s.generated_at) })}</span>
      </p>
    </div>
  );
}

/** Widget "Pemindaian terbaru, sumber: Absensi" (dibaca lewat core, polling 10 dtk). */
export function ScanFeed({ orgId, eventId }: { orgId: string; eventId: string }) {
  const scans = useRecentScans(orgId, eventId);
  return (
    <Section title={pt("scans.widget")}>
      {scans.isPending ? (
        <LoadingBlock rows={2} />
      ) : scans.isError ? (
        <ErrorState error={scans.error} onRetry={() => void scans.refetch()} />
      ) : scans.data.items.length === 0 ? (
        <EmptyState icon={QrCodeIcon} body={pt("scans.empty")} />
      ) : (
        <ul className="flex flex-col divide-y divide-border rounded-lg border border-border bg-card">
          {scans.data.items.map((scan) => {
            const v = scanResultView(scan.result);
            return (
              <li
                key={scan.scan_id}
                className="flex flex-wrap items-center justify-between gap-2 px-4 py-3"
              >
                <div className="flex flex-col">
                  <span className="text-sm font-bold">{scan.device_label}</span>
                  <span className="text-sm text-muted-foreground">
                    {formatDateTime(scan.scanned_at)}, {entryMethodLabel(scan.entry_method)}
                  </span>
                </div>
                <ToneBadge tone={v.tone} label={v.label} size="sm" />
              </li>
            );
          })}
        </ul>
      )}
      <p className="text-sm text-muted-foreground">{pt("scans.refresh")}</p>
    </Section>
  );
}

/** Hasil pembuatan perangkat: QR enroll + tautan /absensi/pasang#t= + kode 8 karakter. */
export function EnrollPanel({ created }: { created: DeviceCreated }) {
  return (
    <div className="flex flex-col items-start gap-4">
      <p className="text-base">{pt("device.enroll", { kode: created.enroll_code })}</p>
      <div className="self-center rounded-lg border border-border bg-white p-3">
        <QRCodeSVG
          value={created.enroll_url}
          size={240}
          level="M"
          marginSize={4}
          title={pt("device.enroll.link")}
        />
      </div>
      <div className="flex w-full flex-col gap-1">
        <span className="text-sm font-bold">{pt("device.enroll.code")}</span>
        <div className="flex flex-wrap items-center gap-3">
          <code data-testid="enroll-code" className="font-mono text-2xl font-bold tracking-[0.2em]">
            {created.enroll_code}
          </code>
          <CopyButton value={created.enroll_code} size="sm" />
        </div>
      </div>
      <div className="flex w-full flex-col gap-1">
        <span className="text-sm font-bold">{pt("device.enroll.link")}</span>
        <a
          href={created.enroll_url}
          target="_blank"
          rel="noreferrer noopener"
          className="break-all text-sm text-primary underline"
        >
          {created.enroll_url}
        </a>
        <CopyButton value={created.enroll_url} size="sm" />
      </div>
      <p className="text-sm text-muted-foreground">
        {pt("device.enroll.expires", { jam: formatClock(created.enroll_expires_at) })}.{" "}
        {pt("device.enroll.once")}
      </p>
    </div>
  );
}
