import {
  CertificateIcon,
  CheckIcon,
  CreditCardIcon,
  type Icon,
  ScanIcon,
  TicketIcon,
  UserPlusIcon,
} from "@phosphor-icons/react";
import { type ReactNode, useEffect, useRef, useState } from "react";
import type { Journey } from "@/api/types";
import { badgeToneClass, journeyBadgeTone, journeyIcons } from "@/components/StatusBadge";
import { t } from "@/copy/id";
import {
  type JourneyView,
  journeySteps,
  type StepKey,
  type StepState,
} from "@/features/journey/journey";
import { cn } from "@/lib/utils";

const stateText: Record<StepState, string> = {
  done: t("step.state.done"),
  current: t("step.state.current"),
  todo: t("step.state.todo"),
  stopped: t("step.state.stopped"),
};

const stepIcons: Record<StepKey, Icon> = {
  register: UserPlusIcon,
  pay: CreditCardIcon,
  ticket: TicketIcon,
  attend: ScanIcon,
  certificate: CertificateIcon,
};

/** Garis penghubung ke langkah berikutnya: teal padat (selesai), teal putus (menuju aktif), abu putus. */
function connectorClass(state: StepState, next: StepState): string {
  if (state === "done" && next === "done") return "border-solid border-primary";
  if (state === "done") return "border-dashed border-primary";
  return "border-dashed border-input/50";
}

/**
 * Stepper journey arah B: simpul selesai teal dengan centang, simpul aktif bercincin teal,
 * simpul belum abu dengan ikon langkah. Keadaan dibawa teks (sr-only) dan aria-current="step",
 * bukan warna saja.
 *
 * Susunan mengikuti lebar wadah stepper sendiri (container query dalam rem, jadi ikut membesar
 * bila pengguna memperbesar teks), bukan lebar layar: horizontal mulai 17,5rem (280 px, setara
 * layar 360 px dengan padding kartu) karena di situ tiap kolom sudah muat label terpanjang
 * "Sertifikat" 12 px tebal (13 px mulai wadah 20rem); di bawahnya vertikal dengan label di samping
 * simpul. Label tidak pernah dipecah di tengah kata (whitespace-nowrap, break-normal); bila jarak
 * huruf diperbesar, label boleh sedikit melewati kolomnya ke ruang kosong di sisi label tetangga
 * yang lebih pendek.
 */
export function JourneyStepper({ journey, isFree }: { journey: Journey; isFree: boolean }) {
  const steps = journeySteps(journey.code, isFree);
  const StopIcon = journeyIcons[stoppedIcon(journey)];
  return (
    <div className="w-full @container">
      <ol
        aria-label={t("step.label")}
        className="flex flex-col gap-3 @min-[17.5rem]:flex-row @min-[17.5rem]:gap-0"
      >
        {steps.map((step, i) => {
          const next = steps[i + 1];
          const StepIcon = stepIcons[step.key];
          return (
            <li
              key={step.key}
              aria-current={step.state === "current" ? "step" : undefined}
              className="relative flex items-center gap-3 @min-[17.5rem]:min-w-0 @min-[17.5rem]:flex-1 @min-[17.5rem]:flex-col @min-[17.5rem]:gap-2"
            >
              {next ? (
                <span
                  aria-hidden="true"
                  className={cn(
                    "absolute top-8 bottom-[-12px] left-[14.5px] border-l-[3px]",
                    "@min-[17.5rem]:top-[14.5px] @min-[17.5rem]:right-[calc(-50%+18px)] @min-[17.5rem]:bottom-auto @min-[17.5rem]:left-[calc(50%+18px)] @min-[17.5rem]:border-t-[3px] @min-[17.5rem]:border-l-0",
                    connectorClass(step.state, next.state),
                  )}
                />
              ) : null}
              <span
                className={cn(
                  "relative z-10 inline-flex size-8 shrink-0 items-center justify-center rounded-full",
                  step.state === "done" && "bg-primary text-primary-foreground",
                  step.state === "current" && "border-[3px] border-primary bg-card text-primary",
                  step.state === "todo" && "bg-muted text-muted-foreground",
                  step.state === "stopped" &&
                    "border-[1.5px] border-dashed border-neutral-border bg-neutral text-neutral-foreground",
                )}
              >
                {step.state === "done" ? (
                  <CheckIcon aria-hidden="true" weight="bold" className="size-4" />
                ) : step.state === "stopped" ? (
                  <StopIcon aria-hidden="true" weight="bold" className="size-4" />
                ) : (
                  <StepIcon aria-hidden="true" weight="bold" className="size-4" />
                )}
              </span>
              <span
                className={cn(
                  "text-[13px] leading-tight break-normal whitespace-nowrap @min-[17.5rem]:text-center @min-[17.5rem]:text-xs @min-[20rem]:text-[13px]",
                  step.state === "done" && "font-bold text-foreground",
                  step.state === "current" && "font-extrabold text-primary",
                  step.state === "todo" && "font-semibold text-muted-foreground",
                  step.state === "stopped" && "font-semibold text-neutral-foreground",
                )}
              >
                {step.label}
                <span className="sr-only">, {stateText[step.state]}</span>
              </span>
            </li>
          );
        })}
      </ol>
    </div>
  );
}

function stoppedIcon(journey: Journey) {
  switch (journey.code) {
    case "absent":
      return "MinusCircle" as const;
    case "expired":
      return "CalendarX" as const;
    case "refunded":
      return "ArrowUUpLeft" as const;
    default:
      return "XCircle" as const;
  }
}

type StatusCardProps = {
  view: JourneyView;
  deadline?: string;
  updatedAt?: number;
  action?: ReactNode;
};

/**
 * Kartu status di bawah stepper: judul + teks bantu, tenggat, CTA. aria-live polite hanya
 * mengumumkan saat judul berubah (bukan tiap polling).
 */
export function JourneyStatusCard({ view, deadline, updatedAt, action }: StatusCardProps) {
  const Icon = journeyIcons[view.icon];
  const [announce, setAnnounce] = useState("");
  const lastTitle = useRef<string | null>(null);
  useEffect(() => {
    if (lastTitle.current !== null && lastTitle.current !== view.title) {
      setAnnounce(`${view.title}. ${view.help}`);
    }
    lastTitle.current = view.title;
  }, [view.title, view.help]);
  const seconds = updatedAt ? Math.max(0, Math.round((Date.now() - updatedAt) / 1000)) : null;
  return (
    <section className="rounded-3xl bg-card p-5 shadow-card md:p-6" aria-labelledby="status-title">
      <div className="flex items-start gap-4">
        <span
          className={cn(
            "inline-flex size-12 shrink-0 items-center justify-center rounded-md",
            badgeToneClass[journeyBadgeTone(view)],
          )}
        >
          <Icon aria-hidden="true" weight="bold" className="size-6" />
        </span>
        <div className="flex min-w-0 flex-1 flex-col gap-1">
          <h2 id="status-title" className="font-display text-xl leading-7 font-bold">
            {view.title}
          </h2>
          <p className="text-base text-muted-foreground">{view.help}</p>
          {deadline ? <p className="text-sm font-bold text-foreground">{deadline}</p> : null}
          {seconds !== null ? (
            <p className="text-[13px] leading-[18px] text-muted-foreground">
              {t("notice.updated", { n: seconds })}
            </p>
          ) : null}
        </div>
      </div>
      {action ? <div className="mt-5">{action}</div> : null}
      <p className="sr-only" aria-live="polite">
        {announce}
      </p>
    </section>
  );
}
