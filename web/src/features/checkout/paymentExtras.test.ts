import { describe, expect, it } from "vitest";
import { instructionView, plainStep } from "@/features/checkout/paymentExtras";

describe("plainStep: kode bayar Tripay", () => {
  it("placeholder {{pay_code}} diisi kode bayar, HTML tetap dibuang", () => {
    expect(plainStep("Berikan kode bayar (<b>{{pay_code}}</b>) ke kasir", "TP1234567890")).toBe(
      "Berikan kode bayar (TP1234567890) ke kasir",
    );
    expect(plainStep("Kode: {{ pay_code }}", "123")).toBe("Kode: 123");
  });

  it("tanpa kode bayar teks tidak diubah selain HTML", () => {
    expect(plainStep("Masukkan <b>{{pay_code}}</b>")).toBe("Masukkan {{pay_code}}");
    expect(plainStep("Datang ke gerai <b>Alfamart</b> terdekat", null)).toBe(
      "Datang ke gerai Alfamart terdekat",
    );
  });
});

describe("instructionView: instruksi siap tampil", () => {
  it("gerai ritel: judul dan langkah polos dengan kode bayar terisi", () => {
    const view = instructionView(
      [
        {
          title: "Pembayaran di <b>Alfamart</b>",
          steps: [
            "Datang ke gerai Alfamart terdekat.",
            "Sampaikan ke kasir ingin membayar <b>Tripay</b>.",
            "Berikan kode bayar (<b>{{pay_code}}</b>) ke kasir.",
          ],
        },
      ],
      "TP1234567890ABCD",
    );
    expect(view).toHaveLength(1);
    expect(view[0]?.title).toBe("Pembayaran di Alfamart");
    expect(view[0]?.steps.map((s) => s.text)).toEqual([
      "Datang ke gerai Alfamart terdekat.",
      "Sampaikan ke kasir ingin membayar Tripay.",
      "Berikan kode bayar (TP1234567890ABCD) ke kasir.",
    ]);
  });

  it("langkah atau judul yang berulang tetap tampil semua dengan kunci unik", () => {
    const view = instructionView([
      { title: "Aplikasi BRImo", steps: ["Pilih menu <b>BRIVA</b>", "Klik <b>Lanjut</b>"] },
      {
        title: "Aplikasi BRImo",
        steps: ["Klik <b>Lanjut</b>", "Klik <b>Konfirmasi</b>", "Klik <b>Lanjut</b>"],
      },
    ]);
    expect(view.map((ins) => ins.key)).toEqual(["Aplikasi BRImo", "Aplikasi BRImo#2"]);
    const second = view[1]?.steps ?? [];
    expect(second.map((s) => s.text)).toEqual(["Klik Lanjut", "Klik Konfirmasi", "Klik Lanjut"]);
    expect(new Set(second.map((s) => s.key)).size).toBe(3);
  });

  it("langkah yang bukan array tidak membuat tampilan gagal", () => {
    const broken = [{ title: "ATM", steps: null }] as unknown as Parameters<
      typeof instructionView
    >[0];
    expect(instructionView(broken)).toEqual([{ key: "ATM", title: "ATM", steps: [] }]);
  });
});
