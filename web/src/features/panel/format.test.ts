import { describe, expect, it } from "vitest";
import {
  canCancelEvent,
  deviceStatusView,
  eventStatusView,
  funnelRows,
  ledgerKindLabel,
  normalizeAction,
  SLUG_RE,
  scanResultView,
  slugify,
  sourceView,
} from "@/features/panel/format";

describe("funnelRows", () => {
  it("melengkapi 5 tahap berurutan dengan rasio terhadap pendaftar", () => {
    const rows = funnelRows([
      { milestone: "registered", count: 10 },
      { milestone: "paid", count: 8 },
      { milestone: "ticket_issued", count: 8 },
      { milestone: "checked_in", count: 5 },
    ]);
    expect(rows.map((r) => r.label)).toEqual([
      "Daftar",
      "Lunas",
      "Tiket terbit",
      "Hadir",
      "Sertifikat",
    ]);
    expect(rows.map((r) => r.count)).toEqual([10, 8, 8, 5, 0]);
    expect(rows[3].ratio).toBeCloseTo(0.5);
  });

  it("tidak pernah lebih besar dari tahap sebelumnya dan aman untuk nol/null", () => {
    const rows = funnelRows([
      { milestone: "registered", count: 3 },
      { milestone: "paid", count: 5 },
    ]);
    expect(rows[1].count).toBe(3);
    expect(funnelRows(null).every((r) => r.count === 0 && r.ratio === 0)).toBe(true);
  });
});

describe("label status", () => {
  it("status event, perangkat, hasil scan, sumber", () => {
    expect(eventStatusView("published")).toEqual({ tone: "success", label: "Terbit" });
    expect(eventStatusView("cancelled").tone).toBe("danger");
    expect(deviceStatusView("pending_enroll").label).toBe("Menunggu dipasang");
    expect(scanResultView("VALID")).toEqual({ tone: "success", label: "Valid" });
    // Arah B: SUDAH DIPAKAI memakai rust (danger), sama dengan kontrak token.
    expect(scanResultView("DUPLIKAT")).toEqual({ tone: "danger", label: "Sudah dipakai" });
    expect(scanResultView("ANEH").label).toBe("ANEH");
    expect(sourceView("absensi").label).toBe("Absensi");
    expect(sourceView("tripay").label).toBe("Tripay");
    expect(sourceView("worker-certificates")).toEqual({ kind: "worker", label: "Sistem" });
    expect(sourceView("core").label).toBe("Core");
    expect(sourceView("api").kind).toBe("core");
    expect(sourceView("lain")).toEqual({ kind: "other", label: "lain" });
    expect(ledgerKindLabel("sponsor")).toBe("Sponsor");
    expect(ledgerKindLabel("expense", true)).toBe("Pembalik");
  });
});

describe("aturan event", () => {
  it("batal hanya bila belum ada peserta lunas dan event belum ditutup", () => {
    expect(canCancelEvent("published", 0)).toBe(true);
    expect(canCancelEvent("draft", 0)).toBe(true);
    expect(canCancelEvent("published", 1)).toBe(false);
    expect(canCancelEvent("closed", 0)).toBe(false);
  });

  it("slug dari judul memenuhi pola backend", () => {
    const s = slugify("Seminar Nasional: Kepemimpinan Mahasiswa 2026!");
    expect(s).toBe("seminar-nasional-kepemimpinan-mahasiswa-2026");
    expect(SLUG_RE.test(s)).toBe(true);
    expect(SLUG_RE.test("ab")).toBe(false);
    expect(SLUG_RE.test("Huruf-Besar")).toBe(false);
    expect(slugify("Café Ünïcode")).toBe("cafe-unicode");
  });

  it("normalisasi kode aksi audit", () => {
    expect(normalizeAction("  Event.Closed ")).toBe("event.closed");
    expect(normalizeAction("drop table;")).toBe("droptable");
  });
});
