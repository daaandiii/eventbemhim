import { describe, expect, it } from "vitest";
import {
  datetimeLocalToIso,
  formatDateLong,
  formatDateShort,
  formatDateTime,
  formatNumber,
  formatPercent,
  formatRelative,
  formatRupiah,
  formatTime,
  formatTimeRange,
  groupTicketCode,
  groupVa,
  isoToDatetimeLocal,
} from "@/lib/idfmt";

describe("idfmt", () => {
  it("memformat Rupiah tanpa spasi dan 0 sebagai Gratis", () => {
    expect(formatRupiah(25000)).toBe("Rp25.000");
    expect(formatRupiah(1250000)).toBe("Rp1.250.000");
    expect(formatRupiah(0)).toBe("Gratis");
    expect(formatRupiah(0, { zeroAsFree: false })).toBe("Rp0");
    expect(formatRupiah(25000)).not.toMatch(/\s/);
  });

  it("memformat angka dan persen", () => {
    expect(formatNumber(1250)).toBe("1.250");
    expect(formatPercent(0.79)).toBe("79%");
  });

  it("menampilkan waktu dalam WIB (UTC+7)", () => {
    // 2026-10-24 02:00 UTC = Sabtu 24 Oktober 2026 09.00 WIB
    const iso = "2026-10-24T02:00:00Z";
    expect(formatDateLong(iso)).toBe("Sabtu, 24 Oktober 2026");
    expect(formatDateShort(iso)).toBe("24 Okt 2026");
    expect(formatTime(iso)).toBe("09.00 WIB");
    expect(formatDateTime(iso)).toBe("Sab, 24 Okt 2026, 09.00 WIB");
    expect(formatTimeRange(iso, "2026-10-24T05:00:00Z")).toBe("09.00 sampai 12.00 WIB");
  });

  it("menggeser tanggal melewati tengah malam WIB", () => {
    // 2026-10-31 17:30 UTC = 1 November 2026 00.30 WIB
    expect(formatDateShort("2026-10-31T17:30:00Z")).toBe("1 Nov 2026");
  });

  it("menghitung waktu relatif", () => {
    const now = new Date("2026-10-24T05:00:00Z");
    expect(formatRelative("2026-10-24T04:59:30Z", now)).toBe("baru saja");
    expect(formatRelative("2026-10-24T04:57:00Z", now)).toBe("3 menit lalu");
    expect(formatRelative("2026-10-24T02:00:00Z", now)).toBe("3 jam lalu");
    expect(formatRelative("2026-10-23T05:00:00Z", now)).toBe("kemarin");
    expect(formatRelative("2026-10-10T05:00:00Z", now)).toBe("10 Okt 2026");
  });

  it("mengelompokkan kode tiket dan nomor VA per 4", () => {
    expect(groupTicketCode("7kq29mxa")).toBe("7KQ2 9MXA");
    expect(groupVa("8808123456789012")).toBe("8808 1234 5678 9012");
  });

  it("menafsirkan datetime-local sebagai Asia/Jakarta dan mengirim +07:00", () => {
    expect(datetimeLocalToIso("2026-10-24T09:00")).toBe("2026-10-24T09:00:00+07:00");
    expect(isoToDatetimeLocal("2026-10-24T02:00:00Z")).toBe("2026-10-24T09:00");
    expect(() => datetimeLocalToIso("24/10/2026")).toThrow();
  });
});
