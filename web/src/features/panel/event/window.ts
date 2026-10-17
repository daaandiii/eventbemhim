import { pt } from "@/copy/panel";
import type { Tone } from "@/features/journey/journey";
import type { OrgEvent } from "@/features/panel/types";
import { formatDateTime } from "@/lib/idfmt";

export type WindowState = "draft" | "not_yet" | "open" | "full" | "closed" | "inactive";

export type WindowView = { state: WindowState; tone: Tone; label: string };

/**
 * Status jendela pendaftaran (BL-30) seperti seats.go: dibuka mulai registration_opens_at (kosong
 * = begitu terbit), ditutup registration_closes_at atau ends_at bila kosong.
 */
export function registrationWindow(event: OrgEvent, now: Date = new Date()): WindowView {
  const closesAt = event.registration_closes_at ?? event.ends_at;
  if (event.status === "draft") {
    return { state: "draft", tone: "neutral", label: pt("event.window.draft") };
  }
  if (event.status !== "published") {
    return { state: "inactive", tone: "neutral", label: pt("event.window.inactive") };
  }
  const t = now.getTime();
  if (event.registration_opens_at && new Date(event.registration_opens_at).getTime() > t) {
    return {
      state: "not_yet",
      tone: "info",
      label: pt("event.window.notYet", { waktu: formatDateTime(event.registration_opens_at) }),
    };
  }
  if (new Date(closesAt).getTime() <= t) {
    return {
      state: "closed",
      tone: "neutral",
      label: pt("event.window.closed", { waktu: formatDateTime(closesAt) }),
    };
  }
  if (event.seats_available <= 0) {
    return { state: "full", tone: "warning", label: pt("event.window.full") };
  }
  return {
    state: "open",
    tone: "success",
    label: pt("event.window.open", { waktu: formatDateTime(closesAt) }),
  };
}
