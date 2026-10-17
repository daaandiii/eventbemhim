import { describe, expect, it } from "vitest";
import {
  CHANNEL_GROUP_ORDER,
  type CheckoutChannel,
  channelFee,
  channelGroup,
  groupChannels,
  methodGroup,
} from "@/features/checkout/channels";

/** Kanal contoh berbentuk respons GET /payments/channels; group_key hanya ada di backend baru. */
function ch(code: string, group: string, extra: Partial<CheckoutChannel> = {}): CheckoutChannel {
  return {
    code,
    name: code,
    group,
    type: "direct",
    fee_flat_idr: 0,
    fee_percent: 0,
    minimum_amount_idr: 10000,
    maximum_amount_idr: null,
    icon_url: null,
    ...extra,
  };
}

const keys = (groups: { key: string }[]) => groups.map((g) => g.key);
const codes = (items: { code: string }[]) => items.map((c) => c.code);

describe("channelGroup tanpa group_key (respons lama): turunan dari group dan kode", () => {
  it("Convenience Store dan kode ALFAMART, ALFAMIDI, INDOMARET menjadi gerai ritel", () => {
    expect(channelGroup(ch("ALFAMART", "Convenience Store"))).toBe("retail");
    expect(channelGroup(ch("ALFAMIDI", "Convenience Store"))).toBe("retail");
    expect(channelGroup(ch("INDOMARET", "Convenience Store"))).toBe("retail");
    // Kode ritel dikenal walau nama grup Tripay berubah atau kosong.
    expect(channelGroup(ch("INDOMARET", ""))).toBe("retail");
    expect(channelGroup(ch("alfamart", "Gerai"))).toBe("retail");
    // Grup ritel dengan kode baru tetap dikenali dari teks grup.
    expect(channelGroup(ch("GERAIBARU", "Convenience Store"))).toBe("retail");
  });

  it("QRIS, Virtual Account, dan E-wallet seperti sebelumnya; kode QRIS* selalu qris", () => {
    expect(channelGroup(ch("QRIS", "QRIS"))).toBe("qris");
    expect(channelGroup(ch("QRIS2", "E-Wallet"))).toBe("qris");
    expect(channelGroup(ch("BRIVA", "Virtual Account"))).toBe("va");
    expect(channelGroup(ch("DANA", "E-Wallet"))).toBe("ewallet");
  });

  it("grup tak dikenal menjadi other (Lainnya), tidak disembunyikan", () => {
    expect(channelGroup(ch("CONTOH", "Kategori baru"))).toBe("other");
  });
});

describe("channelGroup dengan group_key (backend baru)", () => {
  it("group_key yang dikenal menang atas teks group", () => {
    expect(channelGroup(ch("GERAI_CONTOH", "Minimarket", { group_key: "retail" }))).toBe("retail");
    expect(channelGroup(ch("CONTOH", "Virtual Account", { group_key: "other" }))).toBe("other");
    expect(channelGroup(ch("QRIS2", "E-Wallet", { group_key: "qris" }))).toBe("qris");
    expect(channelGroup(ch("BRIVA", "Virtual Account", { group_key: "VA" }))).toBe("va");
  });

  it("group_key kosong atau tak dikenal kembali ke turunan dari group", () => {
    expect(channelGroup(ch("ALFAMART", "Convenience Store", { group_key: null }))).toBe("retail");
    expect(channelGroup(ch("BRIVA", "Virtual Account", { group_key: "bank" }))).toBe("va");
  });
});

describe("groupChannels: urutan QRIS, Virtual Account, E-wallet, Gerai ritel, Lainnya", () => {
  const amount = 25000;

  it("urutan grup tetap", () => {
    expect(CHANNEL_GROUP_ORDER).toEqual(["qris", "va", "ewallet", "retail", "other"]);
  });

  it("tanpa group_key: gerai ritel tampil sebagai grup sesudah e-wallet", () => {
    const groups = groupChannels(
      [
        ch("ALFAMART", "Convenience Store"),
        ch("DANA", "E-Wallet"),
        ch("BRIVA", "Virtual Account"),
        ch("INDOMARET", "Convenience Store"),
        ch("QRIS", "QRIS"),
      ],
      amount,
    );
    expect(keys(groups)).toEqual(["qris", "va", "ewallet", "retail"]);
    expect(groups.at(-1)?.key).toBe("retail");
    // Urutan server di dalam grup dipertahankan.
    expect(codes(groups.at(-1)?.items ?? [])).toEqual(["ALFAMART", "INDOMARET"]);
  });

  it("dengan group_key: kanal dikelompokkan menurut group_key, Lainnya paling akhir", () => {
    const groups = groupChannels(
      [
        ch("CONTOH_LAIN", "Kategori baru", { group_key: "other" }),
        ch("ALFAMART", "Convenience Store", { group_key: "retail" }),
        ch("GERAI_CONTOH", "Minimarket", { group_key: "retail" }),
        ch("SHOPEEPAY", "E-Wallet", { group_key: "ewallet" }),
        ch("QRIS2", "E-Wallet", { group_key: "qris" }),
        ch("BNIVA", "Virtual Account", { group_key: "va" }),
      ],
      amount,
    );
    expect(keys(groups)).toEqual(["qris", "va", "ewallet", "retail", "other"]);
    expect(codes(groups[0]?.items ?? [])).toEqual(["QRIS2"]);
    expect(codes(groups[3]?.items ?? [])).toEqual(["ALFAMART", "GERAI_CONTOH"]);
    expect(codes(groups[4]?.items ?? [])).toEqual(["CONTOH_LAIN"]);
  });

  it("tanpa group_key: grup tak dikenal tampil di Lainnya sesudah Gerai ritel", () => {
    const groups = groupChannels(
      [ch("CONTOH_LAIN", "Kategori baru"), ch("ALFAMIDI", "Convenience Store"), ch("QRIS", "QRIS")],
      amount,
    );
    expect(keys(groups)).toEqual(["qris", "retail", "other"]);
  });

  it("rentang nominal tetap berlaku untuk gerai ritel", () => {
    const retail = ch("ALFAMART", "Convenience Store", { maximum_amount_idr: 2_500_000 });
    expect(keys(groupChannels([retail, ch("BRIVA", "Virtual Account")], 3_000_000))).toEqual([
      "va",
    ]);
    expect(keys(groupChannels([retail], 5000))).toEqual([]);
  });

  it("biaya gerai ritel dihitung sama seperti kanal lain", () => {
    const fromServer = ch("ALFAMART", "Convenience Store", {
      fee_flat_idr: 3500,
      fee_customer_idr: 3500,
    });
    expect(channelFee(fromServer, amount)).toBe(3500);
    expect(channelFee(ch("INDOMARET", "Convenience Store", { fee_flat_idr: 3500 }), amount)).toBe(
      3500,
    );
  });
});

describe("methodGroup: grup metode sebuah pembayaran", () => {
  it("dari kode Tripay bila daftar kanal tidak tersedia", () => {
    expect(methodGroup("ALFAMART")).toBe("retail");
    expect(methodGroup("INDOMARET")).toBe("retail");
    expect(methodGroup("BRIVA")).toBe("va");
    expect(methodGroup("BCAVA")).toBe("va");
    expect(methodGroup("QRIS2")).toBe("qris");
    expect(methodGroup("DANA")).toBe("ewallet");
    expect(methodGroup("CONTOH")).toBe("other");
  });

  it("memakai kanal di daftar (group_key atau group) bila ada", () => {
    const list = [
      ch("GERAI_CONTOH", "Minimarket", { group_key: "retail" }),
      ch("BANKBARU", "Virtual Account"),
    ];
    expect(methodGroup("GERAI_CONTOH", list)).toBe("retail");
    expect(methodGroup("BANKBARU", list)).toBe("va");
    expect(methodGroup("ALFAMART", list)).toBe("retail");
  });
});
