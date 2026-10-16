import { describe, expect, it } from "vitest";
import type { EventDetail, Journey, JourneyCode } from "@/api/types";
import { id } from "@/copy/id";
import {
  eventCta,
  journeySteps,
  journeyView,
  nextStepPriority,
  pollInterval,
} from "@/features/journey/journey";
import { formatDateTime } from "@/lib/idfmt";

function journey(code: JourneyCode, extra: Partial<Journey> = {}): Journey {
  return {
    code,
    flags: [],
    reason: null,
    next_action: { kind: "none", deadline_at: null },
    ...extra,
  };
}

describe("journeyView: label dua baris per journey (MICROCOPY §9)", () => {
  const cases: [string, Journey, string, string | undefined][] = [
    [
      "awaiting_payment",
      journey("awaiting_payment", {
        next_action: { kind: "pay", deadline_at: "2026-10-24T03:30:00Z" },
      }),
      "Menunggu pembayaran",
      "Lanjutkan pembayaran",
    ],
    ["ticket_pending", journey("ticket_pending"), "Pembayaran diterima", undefined],
    [
      "ticket_pending+delayed",
      journey("ticket_pending", { flags: ["delayed"] }),
      "Penerbitan tiket tertunda",
      undefined,
    ],
    ["ticket_issued", journey("ticket_issued"), "Tiket siap", "Lihat tiket"],
    [
      "ticket_issued+ready",
      journey("ticket_issued", { flags: ["ready_to_scan"] }),
      "Tiket siap dipindai",
      "Lihat tiket",
    ],
    ["checked_in", journey("checked_in"), "Sudah hadir", "Periksa nama sertifikat"],
    ["certificate_issued", journey("certificate_issued"), "Sertifikat terbit", "Unduh sertifikat"],
    ["absent", journey("absent"), "Tidak hadir", undefined],
    ["expired", journey("expired"), "Pembayaran kedaluwarsa", "Daftar lagi"],
    [
      "expired+refund",
      journey("expired", { reason: "late_payment_full" }),
      "Pembayaran masuk setelah kuota penuh",
      undefined,
    ],
    [
      "cancelled participant",
      journey("cancelled", { reason: "participant" }),
      "Pendaftaran dibatalkan",
      "Daftar lagi",
    ],
    [
      "cancelled event",
      journey("cancelled", { reason: "event_cancelled" }),
      "Pendaftaran dibatalkan",
      "Lihat event lain",
    ],
    ["refunded", journey("refunded"), "Dana dikembalikan", "Lihat event lain"],
  ];

  it.each(cases)("%s", (_name, j, title, cta) => {
    const view = journeyView(j);
    expect(view.title).toBe(title);
    expect(view.help.length).toBeGreaterThan(10);
    expect(view.cta?.label).toBe(cta);
  });

  it("varian delayed menenangkan peserta bahwa pembayaran aman", () => {
    expect(journeyView(journey("ticket_pending", { flags: ["delayed"] })).help).toContain(
      "tidak perlu membayar lagi",
    );
  });

  it("tenggat bayar ditulis sebagai jam absolut WIB", () => {
    const view = journeyView(
      journey("awaiting_payment", {
        next_action: { kind: "pay", deadline_at: "2026-10-24T03:30:00Z" },
      }),
    );
    expect(view.help).toBe(
      "Selesaikan pembayaran sebelum 10.30 WIB. Kursi Anda ditahan sampai batas itu.",
    );
  });

  it("belum memilih metode memakai label Pilih metode pembayaran", () => {
    const view = journeyView(journey("awaiting_payment"), {
      registration: {
        hold_until: "2026-10-24T03:30:00Z",
        amount_idr: 25000,
        payment: null,
        ticket: null,
      },
    });
    expect(view.title).toBe("Pilih metode pembayaran");
    expect(view.cta?.kind).toBe("choose_method");
  });

  it("status selalu punya ikon dan tone", () => {
    for (const code of [
      "awaiting_payment",
      "ticket_pending",
      "ticket_issued",
      "checked_in",
      "certificate_issued",
      "absent",
      "expired",
      "cancelled",
      "refunded",
    ] as const) {
      const view = journeyView(journey(code));
      expect(view.icon).toBeTruthy();
      expect(view.tone).toBeTruthy();
    }
  });

  it("salinan tanpa em-dash dan titik tengah", () => {
    for (const value of Object.values(id)) {
      expect(value).not.toContain(String.fromCharCode(0x2014));
      expect(value).not.toContain(String.fromCharCode(0x00b7));
    }
  });
});

describe("journeySteps", () => {
  it("berbayar: lima langkah, Bayar aktif saat menunggu pembayaran", () => {
    const steps = journeySteps("awaiting_payment", false);
    expect(steps.map((s) => s.label)).toEqual(["Daftar", "Bayar", "Tiket", "Hadir", "Sertifikat"]);
    expect(steps.map((s) => s.state)).toEqual(["done", "current", "todo", "todo", "todo"]);
  });

  it("gratis: empat langkah tanpa Bayar", () => {
    const steps = journeySteps("ticket_issued", true);
    expect(steps.map((s) => s.key)).toEqual(["register", "ticket", "attend", "certificate"]);
    expect(steps.find((s) => s.state === "current")?.key).toBe("attend");
  });

  it("sertifikat terbit: semua selesai; absen berhenti di Hadir; kedaluwarsa berhenti di Bayar", () => {
    expect(journeySteps("certificate_issued", false).every((s) => s.state === "done")).toBe(true);
    expect(journeySteps("absent", false).find((s) => s.state === "stopped")?.key).toBe("attend");
    expect(journeySteps("expired", false).find((s) => s.state === "stopped")?.key).toBe("pay");
  });
});

describe("eventCta (MICROCOPY §8)", () => {
  const now = new Date("2026-10-20T00:00:00Z");
  const base: Pick<
    EventDetail,
    | "status"
    | "is_free"
    | "seats_available"
    | "registration_opens_at"
    | "registration_closes_at"
    | "ends_at"
    | "viewer"
  > = {
    status: "published",
    is_free: false,
    seats_available: 10,
    registration_opens_at: "2026-10-01T00:00:00Z",
    registration_closes_at: "2026-10-23T00:00:00Z",
    ends_at: "2026-10-24T05:00:00Z",
    viewer: null,
  };
  const opts = (authenticated: boolean) => ({ authenticated, now, formatDateTime });
  const viewer = (j: Journey) => ({ registration_id: "r1", journey: j });

  it.each([
    ["tamu", base, false, "Masuk untuk mendaftar", true],
    ["masuk berbayar", base, true, "Daftar event", true],
    ["masuk gratis", { ...base, is_free: true }, true, "Daftar gratis", true],
    ["kuota penuh", { ...base, seats_available: 0 }, true, "Kuota penuh", false],
    [
      "belum dibuka",
      { ...base, registration_opens_at: "2026-10-22T00:00:00Z" },
      true,
      "Pendaftaran belum dibuka",
      false,
    ],
    [
      "ditutup",
      { ...base, registration_closes_at: "2026-10-19T00:00:00Z" },
      true,
      "Pendaftaran ditutup",
      false,
    ],
    ["selesai", { ...base, status: "closed" as const }, true, "Event sudah selesai", false],
    ["dibatalkan", { ...base, status: "cancelled" as const }, true, "Event dibatalkan", false],
    [
      "menunggu bayar",
      {
        ...base,
        viewer: viewer(
          journey("awaiting_payment", {
            next_action: { kind: "pay", deadline_at: "2026-10-20T03:00:00Z" },
          }),
        ),
      },
      true,
      "Lanjutkan pembayaran",
      true,
    ],
    [
      "tiket diproses",
      { ...base, viewer: viewer(journey("ticket_pending")) },
      true,
      "Lihat status tiket",
      true,
    ],
    [
      "tiket terbit",
      { ...base, viewer: viewer(journey("ticket_issued")) },
      true,
      "Lihat tiket",
      true,
    ],
    [
      "sertifikat",
      { ...base, viewer: viewer(journey("certificate_issued")) },
      true,
      "Unduh sertifikat",
      true,
    ],
    ["kedaluwarsa", { ...base, viewer: viewer(journey("expired")) }, true, "Daftar lagi", true],
    [
      "dikembalikan",
      { ...base, viewer: viewer(journey("refunded")) },
      true,
      "Lihat status pendaftaran",
      true,
    ],
  ] as const)("%s", (_name, event, authed, label, enabled) => {
    const cta = eventCta(event, opts(authed));
    expect(cta.label).toBe(label);
    expect(cta.enabled).toBe(enabled);
  });

  it("menunggu bayar menampilkan tenggat jam WIB", () => {
    const cta = eventCta(
      {
        ...base,
        viewer: viewer(
          journey("awaiting_payment", {
            next_action: { kind: "pay", deadline_at: "2026-10-20T03:00:00Z" },
          }),
        ),
      },
      opts(true),
    );
    expect(cta.help).toBe("Bayar sebelum 10.00 WIB");
  });
});

describe("polling dan prioritas", () => {
  it("5 dtk menunggu bayar, 2 dtk tiket diproses, 15 dtk setelah 3 menit, mati untuk keadaan lain", () => {
    expect(pollInterval("awaiting_payment", 0)).toBe(5000);
    expect(pollInterval("ticket_pending", 0)).toBe(2000);
    expect(pollInterval("ticket_pending", 4 * 60_000)).toBe(15000);
    expect(pollInterval("ticket_issued", 0)).toBe(false);
  });

  it("tenggat bayar paling mendesak", () => {
    expect(nextStepPriority("awaiting_payment")).toBeLessThan(nextStepPriority("ticket_issued"));
    expect(nextStepPriority("ticket_issued")).toBeLessThan(nextStepPriority("certificate_issued"));
  });
});

describe("kanal checkout: bentuk respons lama dan baru", () => {
  it("biaya memakai fee_flat lama bila fee_flat_idr tidak ada (tanpa NaN)", async () => {
    const { channelFee, groupChannels } = await import("@/features/checkout/channels");
    const legacy = {
      code: "BRIVA",
      name: "BRI Virtual Account",
      group: "Virtual Account",
      fee_flat: 4250,
      fee_percent: 0,
      min_amount: 10000,
      max_amount: 0,
    } as unknown as Parameters<typeof channelFee>[0];
    expect(channelFee(legacy, 25000)).toBe(4250);
    expect(groupChannels([legacy], 25000)[0]?.items).toHaveLength(1);
    expect(groupChannels([legacy], 5000)).toHaveLength(0);
  });
});
