import { useId } from "react";
import type { Registration } from "@/api/types";
import { JourneyStepper } from "@/components/JourneyStepper";
import { journeySteps } from "@/features/journey/journey";
import { cn } from "@/lib/utils";
import { at } from "@/pages/app/copy";

type JourneyReg = Pick<Registration, "journey" | "amount_idr">;

/**
 * Catatan di samping judul "Perjalanan Anda" (mockup B-Kit): langkah aktif ("Berikutnya: Hadir"),
 * "Semua langkah selesai" bila tuntas, null bila perjalanan berhenti (kedaluwarsa, batal).
 */
export function journeyNote(reg: JourneyReg): string | null {
  const steps = journeySteps(reg.journey.code, reg.amount_idr === 0);
  const current = steps.find((step) => step.state === "current");
  if (current) return at("journey.next", { langkah: current.label });
  return steps.every((step) => step.state === "done") ? at("journey.done") : null;
}

type JourneyPanelProps = {
  reg: JourneyReg;
  /** h2/h3 untuk kartu mandiri; p bila kartu induk sudah punya judul bagian. */
  headingAs?: "h2" | "h3" | "p";
  headingId?: string;
  /** Konteks sr-only setelah judul, mis. nama event saat beberapa tiket tampil sekaligus. */
  srContext?: string;
  className?: string;
};

/** Judul "Perjalanan Anda", catatan langkah berikutnya (teal), lalu stepper journey. */
export function JourneyPanel({
  reg,
  headingAs: Heading = "p",
  headingId,
  srContext,
  className,
}: JourneyPanelProps) {
  const note = journeyNote(reg);
  return (
    <div className={cn("flex flex-col gap-4", className)}>
      <div className="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-1">
        <Heading
          id={headingId}
          className="font-display text-base leading-6 font-bold tracking-[-0.01em] md:text-lg"
        >
          {at("journey.heading")}
          {srContext ? <span className="sr-only">, {srContext}</span> : null}
        </Heading>
        {note ? <p className="text-[13px] leading-5 font-bold text-primary">{note}</p> : null}
      </div>
      <JourneyStepper journey={reg.journey} isFree={reg.amount_idr === 0} />
    </div>
  );
}

/** Kartu putih mandiri berisi JourneyPanel, berlabel judulnya sendiri. */
export function JourneyCard({
  reg,
  headingLevel = "h2",
  srContext,
  className,
}: {
  reg: JourneyReg;
  headingLevel?: "h2" | "h3";
  srContext?: string;
  className?: string;
}) {
  const id = useId();
  return (
    <section
      aria-labelledby={id}
      className={cn(
        "surface-default rounded-3xl bg-card p-5 text-card-foreground shadow-card md:p-6",
        className,
      )}
    >
      <JourneyPanel reg={reg} headingAs={headingLevel} headingId={id} srContext={srContext} />
    </section>
  );
}
