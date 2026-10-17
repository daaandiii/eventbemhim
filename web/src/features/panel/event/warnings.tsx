import {
  ArrowsClockwiseIcon,
  CreditCardIcon,
  DeviceMobileIcon,
  type Icon,
  InfoIcon,
  WarningCircleIcon,
} from "@phosphor-icons/react";
import { Button } from "@/components/ui/button";
import { type PanelCopyKey, pt } from "@/copy/panel";
import type { EventWarning } from "@/features/panel/event/types";

const KNOWN: Record<string, { icon: Icon; title: PanelCopyKey }> = {
  PRICE_NO_VIRTUAL_ACCOUNT: { icon: CreditCardIcon, title: "event.warn.PRICE_NO_VIRTUAL_ACCOUNT" },
  PRICE_BELOW_MINIMUM: { icon: WarningCircleIcon, title: "event.warn.PRICE_BELOW_MINIMUM" },
  TICKET_WINDOWS_RESYNC: { icon: ArrowsClockwiseIcon, title: "event.warn.TICKET_WINDOWS_RESYNC" },
  GATE_DEVICES_EXPIRE_EARLY: {
    icon: DeviceMobileIcon,
    title: "event.warn.GATE_DEVICES_EXPIRE_EARLY",
  },
  GATE_DEVICES_UNCHECKED: { icon: DeviceMobileIcon, title: "event.warn.GATE_DEVICES_UNCHECKED" },
};

/** Saring respons POST/PATCH: hanya entri berbentuk {code, message} yang dipakai. */
export function eventWarnings(data: unknown): EventWarning[] {
  const list = (data as { warnings?: unknown } | null | undefined)?.warnings;
  if (!Array.isArray(list)) return [];
  return list.filter(
    (w): w is EventWarning =>
      Boolean(w) && typeof w.code === "string" && typeof w.message === "string",
  );
}

/**
 * Panel peringatan non-blokir setelah simpan (PRICE_*, TICKET_WINDOWS_RESYNC, GATE_DEVICES_*).
 * Kode dikenal mendapat judul dan ikon; kode baru dirender netral dengan pesan server.
 */
export function WarningsPanel({
  warnings,
  onDismiss,
}: {
  warnings: EventWarning[];
  onDismiss?: () => void;
}) {
  if (warnings.length === 0) return null;
  return (
    <section
      role="status"
      aria-labelledby="event-warnings-title"
      className="flex flex-col gap-3 rounded-2xl bg-warning-subtle p-4 md:p-5"
    >
      <div className="flex flex-wrap items-start justify-between gap-2">
        <div className="flex flex-col gap-1">
          <h3 id="event-warnings-title" className="text-base font-bold text-warning">
            {pt("event.warn.title")}
          </h3>
          <p className="text-sm text-foreground">{pt("event.warn.lead")}</p>
        </div>
        {onDismiss ? (
          <Button variant="ghost" size="sm" onClick={onDismiss}>
            {pt("event.warn.dismiss")}
          </Button>
        ) : null}
      </div>
      <ul className="flex flex-col gap-2">
        {warnings.map((w, i) => {
          const known = KNOWN[w.code];
          const WIcon = known?.icon ?? InfoIcon;
          return (
            <li
              // biome-ignore lint/suspicious/noArrayIndexKey: kode bisa berulang; urutan tetap dari server.
              key={`${w.code}-${i}`}
              data-code={w.code}
              className="flex items-start gap-3 rounded-2xl bg-card px-3 py-2.5"
            >
              <WIcon
                aria-hidden="true"
                weight="bold"
                className={
                  known ? "mt-0.5 size-5 shrink-0 text-warning" : "mt-0.5 size-5 shrink-0 text-meta"
                }
              />
              <div className="flex flex-col gap-0.5">
                <p className="text-sm font-bold">
                  {known ? pt(known.title) : pt("event.warn.other")}
                </p>
                <p className="text-sm text-foreground">{w.message}</p>
              </div>
            </li>
          );
        })}
      </ul>
    </section>
  );
}
