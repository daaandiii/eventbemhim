import { CheckCircleIcon } from "@phosphor-icons/react";
import { type ReactNode, useEffect, useRef, useState } from "react";
import type { Journey } from "@/api/types";
import { journeyIcons, toneClass } from "@/components/StatusBadge";
import { t } from "@/copy/id";
import { type JourneyView, journeySteps, type StepState } from "@/features/journey/journey";
import { cn } from "@/lib/utils";

const stateText: Record<StepState, string> = {
  done: t("step.state.done"),
  current: t("step.state.current"),
  todo: t("step.state.todo"),
  stopped: t("step.state.stopped"),
};

/** Stepper journey (MASTER §9.5): vertikal di mobile, horizontal md+, keadaan dibawa teks. */
export function JourneyStepper({ journey, isFree }: { journey: Journey; isFree: boolean }) {
  const steps = journeySteps(journey.code, isFree);
  const StopIcon = journeyIcons[stoppedIcon(journey)];
  return (
    <ol aria-label={t("step.label")} className="flex flex-col gap-3 md:flex-row md:gap-0">
      {steps.map((step, i) => {
        const last = i === steps.length - 1;
        return (
          <li
            key={step.key}
            aria-current={step.state === "current" ? "step" : undefined}
            className="relative flex items-center gap-3 md:flex-1 md:flex-col md:items-start md:gap-2"
          >
            <span
              className={cn(
                "relative z-10 inline-flex size-8 shrink-0 items-center justify-center rounded-full",
                step.state === "done" && "bg-success-subtle text-success",
                step.state === "current" && "border-2 border-primary bg-card text-primary",
                step.state === "todo" && "border border-input bg-card text-muted-foreground",
                step.state === "stopped" && "bg-muted text-muted-foreground",
              )}
            >
              {step.state === "done" ? (
                <CheckCircleIcon aria-hidden="true" weight="bold" className="size-5" />
              ) : step.state === "stopped" ? (
                <StopIcon aria-hidden="true" weight="bold" className="size-5" />
              ) : (
                <span aria-hidden="true" className="text-sm font-bold tabular-nums">
                  {i + 1}
                </span>
              )}
            </span>
            {!last ? (
              <span
                aria-hidden="true"
                className={cn(
                  "absolute top-8 left-[15px] h-3 w-0.5 md:top-[15px] md:left-8 md:h-0.5 md:w-[calc(100%-2rem)]",
                  step.state === "done" ? "bg-success" : "bg-border",
                )}
              />
            ) : null}
            <span
              className={cn(
                "text-sm",
                step.state === "current" ? "font-bold text-foreground" : "text-muted-foreground",
                step.state === "done" && "text-foreground",
              )}
            >
              {step.label}
              <span className="sr-only">, {stateText[step.state]}</span>
            </span>
          </li>
        );
      })}
    </ol>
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
    <section
      className="rounded-lg border border-border bg-card p-4 md:p-6"
      aria-labelledby="status-title"
    >
      <div className="flex items-start gap-3">
        <span
          className={cn(
            "inline-flex size-10 shrink-0 items-center justify-center rounded-md",
            toneClass[view.tone],
          )}
        >
          <Icon aria-hidden="true" className="size-6" />
        </span>
        <div className="flex min-w-0 flex-1 flex-col gap-1">
          <h2 id="status-title" className="text-lg font-bold leading-7">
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
      {action ? <div className="mt-4">{action}</div> : null}
      <p className="sr-only" aria-live="polite">
        {announce}
      </p>
    </section>
  );
}
