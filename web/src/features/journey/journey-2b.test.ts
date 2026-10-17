import { describe, expect, it } from "vitest";
import type { EventDetail, Journey, Registration } from "@/api/types";
import { eventCta, journeyView } from "@/features/journey/journey";
import { formatDateTime } from "@/lib/idfmt";

function journey(code: Journey["code"], extra: Partial<Journey> = {}): Journey {
  return {
    code,
    flags: [],
    reason: null,
    next_action: { kind: "none", deadline_at: null },
    ...extra,
  };
}

const refund = (over: Partial<NonNullable<Registration["refunds"]>[number]> = {}) => ({
  id: "r1",
  payment_id: "p1",
  merchant_ref: "EBH-1",
  status: "completed",
  reason: "late_payment_full",
  amount_idr: 50000,
  payment_total_idr: 54000,
  created_at: "2026-10-10T03:00:00Z",
  completed_at: "2026-10-12T03:00:00Z",
  ...over,
});

const reg = (refunds: ReturnType<typeof refund>[]) => ({
  hold_until: null,
  amount_idr: 50000,
  payment: null,
  ticket: null,
  refunds,
});

describe("journeyView: alasan pengembalian dana BL-44", () => {
  const cases: [string, Journey, string, string, string | undefined][] = [
    [
      "expired refund_pending",
      journey("expired", { reason: "refund_pending" }),
      "refund_pending",
      "Ditinjau panitia",
      undefined,
    ],
    [
      "cancelled refund_pending",
      journey("cancelled", { reason: "refund_pending" }),
      "refund_pending",
      "Ditinjau panitia",
      undefined,
    ],
    [
      "expired refund_declined",
      journey("expired", { reason: "refund_declined" }),
      "refund_declined",
      "Dana tidak dikembalikan",
      undefined,
    ],
    [
      "cancelled refund_declined",
      journey("cancelled", { reason: "refund_declined" }),
      "refund_declined",
      "Dana tidak dikembalikan",
      undefined,
    ],
    [
      "expired refund_completed, pendaftaran tutup",
      journey("expired", { reason: "refund_completed" }),
      "refund_completed",
      "Dana dikembalikan",
      "Lihat event lain",
    ],
    [
      "cancelled refund_completed, pendaftaran buka",
      journey("cancelled", {
        reason: "refund_completed",
        next_action: { kind: "register_again", deadline_at: null },
      }),
      "refund_completed",
      "Dana dikembalikan",
      "Daftar lagi",
    ],
  ];

  it.each(cases)("%s", (_name, j, variant, title, cta) => {
    const view = journeyView(j);
    expect(view.variant).toBe(variant);
    expect(view.title).toBe(title);
    expect(view.cta?.label).toBe(cta);
    expect(view.help).not.toMatch(/[—·]/);
    // Tidak menjanjikan pengembalian dana di masa depan.
    expect(view.help).not.toMatch(/akan (mengembalikan|dikembalikan)/);
  });

  it("refund_completed memakai nominal dan tanggal dari refunds[] yang selesai", () => {
    const view = journeyView(journey("expired", { reason: "refund_completed" }), {
      registration: reg([refund({ status: "pending", completed_at: null }), refund()]),
    });
    expect(view.help).toContain("Rp50.000");
    expect(view.help).toContain("12 Oktober 2026");
  });

  it("refund_completed tanpa rincian refunds tetap menampilkan bantuan netral", () => {
    const view = journeyView(journey("expired", { reason: "refund_completed" }), {
      registration: reg([]),
    });
    expect(view.help).toContain("sudah dikembalikan");
    expect(view.help).not.toContain("{");
  });

  it("alasan lama late_payment_full tetap dikenali; event_cancelled tidak memakai varian refund", () => {
    expect(journeyView(journey("expired", { reason: "late_payment_full" })).variant).toBe(
      "expired_refund",
    );
    expect(journeyView(journey("cancelled", { reason: "event_cancelled" })).variant).toBe(
      "cancelled_event",
    );
  });

  describe("event_cancelled mengikuti keputusan di refunds[]", () => {
    const view = (refunds: ReturnType<typeof refund>[]) =>
      journeyView(journey("cancelled", { reason: "event_cancelled" }), {
        registration: reg(refunds),
      });

    it("tanpa kasus atau masih pending: panitia akan menghubungi", () => {
      expect(view([]).help).toContain("akan menghubungi Anda");
      expect(view([refund({ status: "pending", completed_at: null })]).help).toContain(
        "akan menghubungi Anda",
      );
    });

    it("completed: nominal dan tanggal pengembalian", () => {
      const v = view([refund({ reason: "event_cancelled" })]);
      expect(v.variant).toBe("cancelled_event");
      expect(v.help).toContain("sudah dikembalikan");
      expect(v.help).toContain("50.000");
      expect(v.help).not.toContain("akan menghubungi");
    });

    it("declined: dana tidak dikembalikan", () => {
      const v = view([refund({ status: "declined", completed_at: null })]);
      expect(v.help).toContain("Panitia memutuskan dana tidak dikembalikan");
    });
  });

  it("alasan tak dikenal jatuh ke tampilan netral bawaan", () => {
    expect(journeyView(journey("expired", { reason: "alasan_baru" })).variant).toBe("expired");
    expect(journeyView(journey("cancelled", { reason: "alasan_baru" })).variant).toBe(
      "cancelled_other",
    );
  });
});

describe("eventCta: kasus refund tidak mengajak daftar ulang", () => {
  const now = new Date("2026-10-17T03:00:00Z");
  const base: Parameters<typeof eventCta>[0] = {
    status: "published",
    is_free: false,
    seats_available: 10,
    registration_opens_at: "2026-10-01T00:00:00Z",
    registration_closes_at: "2026-10-30T00:00:00Z",
    ends_at: "2026-11-01T00:00:00Z",
    viewer: null,
  };
  const withJourney = (j: Journey): Parameters<typeof eventCta>[0] => ({
    ...base,
    viewer: { registration_id: "reg-1", journey: j } as EventDetail["viewer"],
  });
  const opts = { authenticated: true, now, formatDateTime };

  it.each(["refund_pending", "refund_declined"])("%s: Lihat status pendaftaran", (reason) => {
    for (const code of ["expired", "cancelled"] as const) {
      const cta = eventCta(withJourney(journey(code, { reason })), opts);
      expect(cta.key).toBe("cta.registrationStatus");
      expect(cta.action).toEqual({ type: "registration", registrationId: "reg-1" });
    }
  });

  it("refund_completed boleh daftar lagi selama pendaftaran dibuka", () => {
    const cta = eventCta(
      withJourney(
        journey("cancelled", {
          reason: "refund_completed",
          next_action: { kind: "register_again", deadline_at: null },
        }),
      ),
      opts,
    );
    expect(cta.key).toBe("cta.registerAgain");
  });
});
