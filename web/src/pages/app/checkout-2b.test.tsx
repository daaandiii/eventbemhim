import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { HttpResponse, http } from "msw/http";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiError } from "@/api/client";
import type { Registration } from "@/api/types";
import { authStore } from "@/auth/store";
import { TERMS_VERSION } from "@/config";
import {
  checkoutErrorView,
  normalizePhone,
  phoneError,
  refundReasonLabel,
  refundState,
} from "@/features/checkout/rules";
import { makePayment } from "@/mocks/data";
import { db, resetMockDb } from "@/mocks/handlers";
import { server } from "@/mocks/server";
import { renderApp } from "@/test/render";

const AWAITING_ID = "40000000-0000-4000-8000-000000000001";
const ISSUED_ID = "40000000-0000-4000-8000-000000000002";
const SANDBOX_TEXT = "Prototipe tugas kuliah, pembayaran mode sandbox.";

function login() {
  resetMockDb({ loggedIn: true });
  authStore.reset({
    status: "authenticated",
    token: db.token,
    user: db.me,
    expiresAt: Date.now() + 900_000,
  });
}

function reg(id: string): Registration {
  const r = db.registrations.find((x) => x.id === id);
  if (!r) throw new Error("data contoh pendaftaran tidak ada");
  return r;
}

function problem(status: number, code: string, detail = "Galat") {
  return HttpResponse.json(
    { type: "about:blank", title: code, status, code, detail },
    { status, headers: { "Content-Type": "application/problem+json" } },
  );
}

function findPicker(): Promise<HTMLElement> {
  return waitFor(
    () => {
      const el = document.querySelector<HTMLElement>('section[aria-labelledby="pilih-metode"]');
      expect(el).not.toBeNull();
      return el as HTMLElement;
    },
    { timeout: 3000 },
  );
}

async function openPicker(): Promise<HTMLElement> {
  reg(AWAITING_ID).payment = null;
  renderApp(`/app/pendaftaran/${AWAITING_ID}`);
  return findPicker();
}

/** Pilih kanal, centang S&K, Lanjutkan, lalu konfirmasi di dialog. */
async function payWith(picker: HTMLElement, channel: RegExp) {
  fireEvent.click(within(picker).getByRole("radio", { name: channel }));
  const terms = within(picker).getByRole("checkbox", { name: /Syarat dan Ketentuan/ });
  if (!(terms as HTMLInputElement).checked) fireEvent.click(terms);
  fireEvent.click(within(picker).getByRole("button", { name: "Lanjutkan" }));
  const dialog = await screen.findByRole("dialog");
  fireEvent.click(within(dialog).getByRole("button", { name: "Buat kode pembayaran" }));
}

afterEach(() => {
  vi.restoreAllMocks();
});

describe("aturan checkout", () => {
  it("normalizePhone mengikuti backend", () => {
    expect(normalizePhone("0812-3456-7890")).toBe("081234567890");
    expect(normalizePhone("+62 812 3456 7890")).toBe("081234567890");
    expect(normalizePhone("62812345678")).toBe("0812345678");
    expect(normalizePhone("0712345678")).toBeNull();
    expect(normalizePhone("0812")).toBeNull();
    expect(normalizePhone("08123456789012")).toBeNull();
    expect(normalizePhone("0812a345678")).toBeNull();
    expect(phoneError("")).toBe("checkout.phone.required");
    expect(phoneError("123")).toBe("checkout.phone.invalid");
    expect(phoneError("081234567890")).toBeNull();
  });

  it("status kasus dan alasan tak dikenal dirender netral", () => {
    expect(refundState("pending")).toBe("pending");
    expect(refundState("completed")).toBe("completed");
    expect(refundState("declined")).toBe("declined");
    expect(refundState("keputusan_baru")).toBe("unknown");
    expect(refundState(undefined)).toBe("unknown");
    expect(refundReasonLabel("duplicate_payment")).toBe("Pembayaran ganda");
    expect(refundReasonLabel("alasan_baru")).toBe("Pengecualian kebijakan");
  });

  it("checkoutErrorView memberi langkah lanjut", () => {
    const view = (code: string, status = 409) => checkoutErrorView(new ApiError(status, { code }));
    expect(view("PAYMENT_ATTEMPTS_EXCEEDED").limitReached).toBe(true);
    expect(view("PAYMENT_WINDOW_TOO_SHORT").next).toMatch(/QRIS/);
    expect(view("PAYMENT_UNDER_REVIEW").underReview).toBe(true);
    expect(view("INVALID_PHONE", 422).field).toBe("phone");
    expect(view("INVALID_TERMS_VERSION", 422).reload).toBe(true);
    expect(view("IDEMPOTENCY_KEY_REUSED").message).toMatch(/sekali lagi/);
    expect(view("PAYMENT_BUSY", 503).message).toMatch(/30 detik/);
  });
});

describe("banner sandbox (BL-06)", () => {
  it("tampil hanya bila payment_mode=sandbox", async () => {
    login();
    renderApp(`/app/pendaftaran/${AWAITING_ID}`);
    expect(await screen.findByText(SANDBOX_TEXT, {}, { timeout: 3000 })).toBeInTheDocument();
  });

  it("tidak tampil di mode produksi, termasuk banner checkout", async () => {
    login();
    server.use(
      http.get("*/api/v1/payments/mode", () => HttpResponse.json({ payment_mode: "production" })),
      http.get("*/api/v1/payments/channels", () =>
        HttpResponse.json({ items: [], payment_mode: "production" }),
      ),
    );
    reg(AWAITING_ID).payment = null;
    renderApp(`/app/pendaftaran/${AWAITING_ID}`);
    await screen.findByText(/Metode pembayaran belum tersedia/, {}, { timeout: 3000 });
    expect(screen.queryByText(SANDBOX_TEXT)).toBeNull();
    expect(screen.queryByText(/tidak ada uang sungguhan/)).toBeNull();
  });

  it("tidak tampil saat mode gagal dimuat", async () => {
    login();
    server.use(http.get("*/api/v1/payments/mode", () => problem(500, "INTERNAL")));
    renderApp(`/app/pendaftaran/${AWAITING_ID}`);
    await screen.findByRole("heading", { name: "Selesaikan pembayaran" }, { timeout: 3000 });
    await new Promise((r) => setTimeout(r, 50));
    expect(screen.queryByText(SANDBOX_TEXT)).toBeNull();
  });
});

describe("checkout berbayar fase 2b", () => {
  it("S&K wajib dicentang, tautan tab baru, terms_version terkirim", async () => {
    login();
    let body: Record<string, unknown> | undefined;
    server.use(
      http.post("*/api/v1/registrations/:id/payments", async ({ request }) => {
        body = (await request.clone().json()) as Record<string, unknown>;
        return undefined;
      }),
    );
    const picker = await openPicker();
    const terms = within(picker).getByRole("checkbox", { name: /Syarat dan Ketentuan/ });
    expect(terms).not.toBeChecked();
    expect(terms).toHaveAccessibleName(/tiket yang sudah dibayar tidak dapat di-refund\./);
    const syarat = within(picker).getByRole("link", { name: /Syarat dan Ketentuan \(tab baru\)/ });
    expect(syarat).toHaveAttribute("href", "/syarat");
    expect(syarat).toHaveAttribute("target", "_blank");
    const refund = within(picker).getByRole("link", { name: /Kebijakan Refund \(tab baru\)/ });
    expect(refund).toHaveAttribute("href", "/kebijakan-refund");

    fireEvent.click(within(picker).getByRole("radio", { name: /BRI Virtual Account/ }));
    fireEvent.click(within(picker).getByRole("button", { name: "Lanjutkan" }));
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(within(picker).getByText("Centang persetujuan ini untuk melanjutkan.")).toBeVisible();
    expect(terms).toHaveFocus();

    await payWith(picker, /BRI Virtual Account/);
    await screen.findByRole("heading", { name: "Selesaikan pembayaran" }, { timeout: 3000 });
    expect(body).toMatchObject({ method: "BRIVA", terms_version: TERMS_VERSION });
    expect(body).not.toHaveProperty("customer_phone");
  });

  it("kanal requires_phone: isian HP, galat lokal dan galat server di field", async () => {
    login();
    let sentPhone: unknown;
    server.use(
      http.post("*/api/v1/registrations/:id/payments", async ({ request }) => {
        sentPhone = ((await request.clone().json()) as { customer_phone?: string }).customer_phone;
        return problem(422, "INVALID_PHONE", "Nomor HP tidak valid.");
      }),
    );
    const picker = await openPicker();
    // E-wallet tanpa requires_phone tidak meminta HP (bukan tebakan grup).
    fireEvent.click(within(picker).getByRole("radio", { name: /DANA/ }));
    expect(within(picker).queryByLabelText(/Nomor HP/)).toBeNull();

    fireEvent.click(within(picker).getByRole("radio", { name: /OVO/ }));
    const phone = within(picker).getByLabelText(/Nomor HP/);
    expect(phone).toHaveAttribute("inputmode", "tel");
    expect(phone).toHaveAttribute("autocomplete", "tel");
    expect(within(picker).getByText(/Contoh: 0812 3456 7890/)).toBeInTheDocument();

    fireEvent.click(within(picker).getByRole("checkbox", { name: /Syarat dan Ketentuan/ }));
    fireEvent.click(within(picker).getByRole("button", { name: "Lanjutkan" }));
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(phone).toHaveAttribute("aria-invalid", "true");
    expect(within(picker).getByText("Isi nomor HP untuk metode pembayaran ini.")).toBeVisible();

    fireEvent.change(phone, { target: { value: "0812 3456 7890" } });
    fireEvent.click(within(picker).getByRole("button", { name: "Lanjutkan" }));
    const dialog = await screen.findByRole("dialog");
    fireEvent.click(within(dialog).getByRole("button", { name: "Buat kode pembayaran" }));
    expect(
      await within(picker).findByText(/Nomor HP tidak valid\. Gunakan format 08xx/),
    ).toBeVisible();
    expect(sentPhone).toBe("0812 3456 7890");
    expect(within(picker).getByLabelText(/Nomor HP/)).toHaveAttribute("aria-invalid", "true");
  });

  it("galat: kunci idempotensi baru setiap galat, jendela pendek menyarankan QRIS", async () => {
    login();
    const keys: (string | null)[] = [];
    let call = 0;
    server.use(
      http.post("*/api/v1/registrations/:id/payments", ({ request }) => {
        keys.push(request.headers.get("Idempotency-Key"));
        call++;
        return call === 1
          ? problem(409, "IDEMPOTENCY_KEY_REUSED")
          : problem(409, "PAYMENT_WINDOW_TOO_SHORT");
      }),
    );
    const picker = await openPicker();
    await payWith(picker, /BCA Virtual Account/);
    expect(await within(picker).findByText(/Tekan Buat kode pembayaran sekali lagi/)).toBeVisible();
    await payWith(picker, /BCA Virtual Account/);
    expect(
      await within(picker).findByText("Sisa waktu pembayaran tidak cukup untuk metode ini."),
    ).toBeVisible();
    expect(within(picker).getByText(/misalnya QRIS/)).toBeVisible();
    expect(keys).toHaveLength(2);
    expect(keys[0]).not.toEqual(keys[1]);
  });

  it("batas kode bayar: langkah lanjut, kembali ke kode aktif tanpa Ganti metode", async () => {
    login();
    server.use(
      http.post("*/api/v1/registrations/:id/payments", () =>
        problem(409, "PAYMENT_ATTEMPTS_EXCEEDED"),
      ),
    );
    renderApp(`/app/pendaftaran/${AWAITING_ID}`);
    await screen.findByRole("heading", { name: "Selesaikan pembayaran" }, { timeout: 3000 });
    fireEvent.click(screen.getByRole("button", { name: "Ganti metode" }));
    const confirm = await screen.findByRole("dialog");
    fireEvent.click(within(confirm).getByRole("button", { name: "Ganti metode" }));
    const picker = await findPicker();
    await payWith(picker, /QRIS/);
    expect(
      await within(picker).findByText(/batas pembuatan kode bayar untuk pendaftaran ini/),
    ).toBeVisible();
    fireEvent.click(
      within(picker).getByRole("button", { name: "Kembali ke kode pembayaran aktif" }),
    );
    await screen.findByRole("heading", { name: "Selesaikan pembayaran" });
    expect(screen.queryByRole("button", { name: "Ganti metode" })).toBeNull();
  });

  it("409 PAYMENT_UNDER_REVIEW: pesan jangan membayar lagi", async () => {
    login();
    server.use(
      http.post("*/api/v1/registrations/:id/payments", () => problem(409, "PAYMENT_UNDER_REVIEW")),
    );
    const picker = await openPicker();
    await payWith(picker, /QRIS/);
    expect(await screen.findByText(/Jangan membayar lagi/)).toBeVisible();
  });

  it("flag under_review: diperiksa panitia tanpa ajakan bayar atau batal", async () => {
    login();
    reg(AWAITING_ID).payment = makePayment(AWAITING_ID, { under_review: true, status: "EXPIRED" });
    renderApp(`/app/pendaftaran/${AWAITING_ID}`);
    expect(
      await screen.findByRole(
        "heading",
        { name: "Pembayaran sedang diperiksa panitia" },
        { timeout: 3000 },
      ),
    ).toBeInTheDocument();
    expect(screen.getByText("Sedang diperiksa")).toBeInTheDocument();
    expect(screen.queryByRole("heading", { name: "Pilih metode pembayaran" })).toBeNull();
    expect(document.querySelector('section[aria-labelledby="bayar"]')).toBeNull();
    expect(screen.queryByRole("button", { name: "Batalkan pendaftaran" })).toBeNull();
    expect(screen.queryByRole("link", { name: "Lanjutkan pembayaran" })).toBeNull();
  });

  it("flag payment_under_review tingkat pendaftaran: attempt lain UNPAID tidak diajak dibayar", async () => {
    login();
    const r = reg(AWAITING_ID) as Registration & { payment_under_review?: boolean };
    r.payment = makePayment(AWAITING_ID, { status: "UNPAID", under_review: false });
    r.payment_under_review = true;
    renderApp(`/app/pendaftaran/${AWAITING_ID}`);
    expect(
      await screen.findByRole(
        "heading",
        { name: "Pembayaran sedang diperiksa panitia" },
        { timeout: 3000 },
      ),
    ).toBeInTheDocument();
    expect(document.querySelector('section[aria-labelledby="bayar"]')).toBeNull();
    expect(screen.queryByRole("heading", { name: "Selesaikan pembayaran" })).toBeNull();
    expect(screen.queryByText(r.payment.merchant_ref)).toBeNull();
    expect(screen.queryByRole("button", { name: "Batalkan pendaftaran" })).toBeNull();
  });

  it("batas kode bayar tanpa kode aktif: Lanjutkan disembunyikan, batal jadi langkah lanjut", async () => {
    login();
    server.use(
      http.post("*/api/v1/registrations/:id/payments", () =>
        problem(409, "PAYMENT_ATTEMPTS_EXCEEDED"),
      ),
    );
    const picker = await openPicker();
    await payWith(picker, /QRIS/);
    expect(
      await within(picker).findByText(/batas pembuatan kode bayar untuk pendaftaran ini/),
    ).toBeVisible();
    expect(within(picker).queryByRole("button", { name: "Lanjutkan" })).toBeNull();
    expect(screen.getByRole("button", { name: "Batalkan pendaftaran" })).toBeInTheDocument();
  });

  it("total_pending: total ditampilkan sebagai sedang dihitung", async () => {
    login();
    reg(AWAITING_ID).payment = makePayment(AWAITING_ID, {
      status: "CREATING",
      total_pending: true,
      total_idr: 25000,
      fee_customer_idr: 0,
    });
    renderApp(`/app/pendaftaran/${AWAITING_ID}`);
    expect(await screen.findByText("Menghitung total…", {}, { timeout: 3000 })).toBeVisible();
    expect(screen.queryByText("Rp25.000")).toBeNull();
  });

  it("biaya layanan dari fee_customer_idr server", async () => {
    login();
    const picker = await openPicker();
    expect(within(picker).getByRole("radio", { name: /OVO/ }).closest("label")).toHaveTextContent(
      "+Rp750",
    );
  });
});

describe("kasus pembayaran dan kuitansi", () => {
  const base = {
    payment_id: "30000000-0000-4000-8000-0000000000aa",
    merchant_ref: "EBH-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
    amount_idr: 25000,
    payment_total_idr: 29250,
    created_at: "2026-10-16T03:00:00Z",
    completed_at: null,
  };

  it("pembayaran ganda pada registrasi confirmed: kartu info, referensi, kebijakan", async () => {
    login();
    reg(ISSUED_ID).refunds = [
      { ...base, id: "r1", status: "pending", reason: "duplicate_payment" },
    ];
    renderApp(`/app/pendaftaran/${ISSUED_ID}`);
    const card = await screen.findByRole(
      "article",
      { name: "Kami menerima dua pembayaran" },
      { timeout: 3000 },
    );
    expect(within(card).getByText("Sedang ditinjau panitia")).toBeInTheDocument();
    expect(within(card).getByText(/akan memutuskan apakah dananya dikembalikan/)).toBeVisible();
    expect(within(card).getByText(/Total dibayar Rp29.250, termasuk biaya layanan/)).toBeVisible();
    expect(within(card).getByText(base.merchant_ref)).toBeInTheDocument();
    expect(
      within(card).getByRole("link", { name: /Kebijakan Refund \(tab baru\)/ }),
    ).toHaveAttribute("href", "/kebijakan-refund");
  });

  it("completed dan declined", async () => {
    login();
    const r = reg(AWAITING_ID);
    r.status = "expired";
    r.journey = {
      code: "expired",
      flags: [],
      reason: "refund_completed",
      next_action: { kind: "none", deadline_at: null },
    };
    r.payment = makePayment(AWAITING_ID, { status: "PAID", paid_at: "2026-10-16T03:00:00Z" });
    r.refunds = [
      {
        ...base,
        id: "r1",
        status: "completed",
        reason: "late_payment_full",
        completed_at: "2026-10-17T02:30:00Z",
      },
      { ...base, id: "r2", status: "declined", reason: "event_cancelled" },
    ];
    renderApp(`/app/pendaftaran/${AWAITING_ID}`);
    const done = await screen.findByRole(
      "article",
      { name: "Kasus pembayaran: Bayar setelah kuota penuh" },
      { timeout: 3000 },
    );
    expect(
      within(done).getByText("Dana Rp25.000 dikembalikan pada Sab, 17 Okt 2026, 09.30 WIB."),
    ).toBeVisible();
    const declined = screen.getByRole("article", { name: "Kasus pembayaran: Event dibatalkan" });
    expect(within(declined).getByText("Panitia memutuskan dana tidak dikembalikan.")).toBeVisible();
    expect(within(declined).getByText("Tidak dikembalikan")).toBeInTheDocument();
    // Pembayaran PAID: tautan kuitansi.
    const section = screen.getByRole("heading", { name: "Bukti pembayaran" }).closest("section");
    expect(
      within(section as HTMLElement).getByRole("link", { name: "Lihat kuitansi" }),
    ).toHaveAttribute("href", `/app/pembayaran/${r.payment.id}/kuitansi`);
  });

  it("status kasus tak dikenal netral, kuitansi REFUND tidak menyebut lunas", async () => {
    login();
    const r = reg(AWAITING_ID);
    r.status = "expired";
    r.journey = {
      code: "expired",
      flags: [],
      reason: "refund_completed",
      next_action: { kind: "none", deadline_at: null },
    };
    r.payment = makePayment(AWAITING_ID, { status: "REFUND", paid_at: "2026-10-16T03:00:00Z" });
    r.refunds = [{ ...base, id: "r3", status: "keputusan_baru", reason: "duplicate_payment" }];
    renderApp(`/app/pendaftaran/${AWAITING_ID}`);
    const card = await screen.findByRole(
      "article",
      { name: "Kasus pembayaran: Pembayaran ganda" },
      { timeout: 3000 },
    );
    expect(within(card).getByText("Sedang diproses panitia")).toBeInTheDocument();
    expect(within(card).queryByText("Tidak dikembalikan")).toBeNull();
    expect(within(card).queryByText(/memutuskan dana tidak dikembalikan/)).toBeNull();
    expect(screen.getByText(/Dana pembayaran ini sudah dikembalikan/)).toBeVisible();
    expect(screen.queryByText(/Pembayaran Anda sudah lunas/)).toBeNull();
  });

  it("kuitansi: data, label bukan bukti sah, tombol cetak", async () => {
    login();
    const r = reg(AWAITING_ID);
    r.payment = makePayment(AWAITING_ID, { status: "PAID", paid_at: "2026-10-16T03:00:00Z" });
    const print = vi.spyOn(window, "print").mockImplementation(() => {});
    renderApp(`/app/pembayaran/${r.payment.id}/kuitansi`);
    expect(
      await screen.findByRole("heading", { level: 1, name: "Kuitansi pembayaran" }),
    ).toBeInTheDocument();
    const receipt = await screen.findByRole(
      "article",
      { name: "Nomor kuitansi" },
      { timeout: 3000 },
    );
    expect(within(receipt).getByText("Lunas")).toBeInTheDocument();
    expect(within(receipt).getByText("Bukan bukti pembayaran sah")).toBeVisible();
    expect(within(receipt).getByText("Rp29.250")).toBeInTheDocument();
    expect(within(receipt).getByText("Rp4.250")).toBeInTheDocument();
    expect(within(receipt).getByRole("link", { name: "Kembali ke pendaftaran" })).toHaveAttribute(
      "href",
      `/app/pendaftaran/${AWAITING_ID}`,
    );
    fireEvent.click(within(receipt).getByRole("button", { name: "Cetak atau simpan PDF" }));
    expect(print).toHaveBeenCalledTimes(1);
  });

  it("kuitansi 409 RECEIPT_NOT_AVAILABLE", async () => {
    login();
    const id = reg(AWAITING_ID).payment?.id ?? "";
    renderApp(`/app/pembayaran/${id}/kuitansi`);
    expect(await screen.findByText("Kuitansi belum tersedia", {}, { timeout: 3000 })).toBeVisible();
    expect(screen.getAllByRole("link", { name: "Ke Pendaftaran saya" }).length).toBeGreaterThan(0);
  });
});
