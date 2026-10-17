import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { HttpResponse, http } from "msw/http";
import { createMemoryRouter, RouterProvider } from "react-router";
import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiError } from "@/api/client";
import { authStore } from "@/auth/store";
import { Toaster } from "@/components/ui/toast";
import {
  canReverse,
  financeError,
  financeKindLabel,
  refundStatusView,
} from "@/features/panel/finance/format";
import { keuanganDb, resetPanelKeuanganDb } from "@/mocks/2b/panel-keuangan";
import { server } from "@/mocks/server";
import { panelRoutes } from "@/pages/panel/routes";

const ORG = "11111111-1111-4111-8111-111111111111";
const EVENT = "22222222-2222-4222-8222-222222222222";
const api = (path: string) => `*/api/v1${path}`;

function me() {
  return {
    id: "u1",
    email: "panitia.bem@example.com",
    full_name: "Panitia BEM Demo",
    is_admin: false,
    is_demo: true,
    memberships: [
      {
        org_id: ORG,
        org_slug: "bem-unipi",
        org_name: "BEM UNIPI",
        added_at: "2026-10-01T00:00:00Z",
      },
    ],
  };
}

function event() {
  return {
    id: EVENT,
    org: { id: ORG, slug: "bem-unipi", name: "BEM UNIPI", short_code: "BEM" },
    slug: "seminar",
    title: "Seminar Nasional Kepemimpinan",
    status: "published",
    starts_at: "2026-10-24T01:00:00Z",
    ends_at: "2026-10-24T10:00:00Z",
    timezone: "Asia/Jakarta",
    capacity: 150,
    seats_taken: 12,
    seats_available: 138,
    price_idr: 25000,
    is_free: false,
    summary: null,
    description: null,
    venue: "Aula",
    registration_opens_at: null,
    registration_closes_at: null,
    close_grace_minutes: 60,
    cert_title: "",
    cert_signatories: [],
    requires_npm: false,
    allow_minors: false,
    version: 3,
    created_at: "2026-10-01T00:00:00Z",
    updated_at: "2026-10-01T00:00:00Z",
    closed_at: null,
  };
}

function renderPanel(path: string, opts: { retry?: number | false } = {}) {
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: { retry: opts.retry ?? false, retryDelay: 1, gcTime: Infinity },
      mutations: { retry: false },
    },
  });
  const router = createMemoryRouter(
    [
      { path: "/panel", children: panelRoutes },
      { path: "/login", element: <h1>Masuk</h1> },
      { path: "/kebijakan-refund", element: <h1>Kebijakan Refund</h1> },
    ],
    { initialEntries: [path] },
  );
  render(
    <QueryClientProvider client={queryClient}>
      <RouterProvider router={router} />
      <Toaster />
    </QueryClientProvider>,
  );
  return { router };
}

beforeAll(async () => {
  await Promise.all([
    import("@/pages/panel/PanelLayout"),
    import("@/pages/panel/EventLayout"),
    import("@/pages/panel/Refunds"),
    import("@/pages/panel/Funds"),
    import("@/pages/panel/PaymentReview"),
    import("@/pages/panel/EventFinance"),
    import("@/pages/panel/Receipt"),
  ]);
}, 30_000);

beforeEach(() => {
  resetPanelKeuanganDb();
  authStore.reset({ status: "authenticated", token: "token-uji", expiresAt: Date.now() + 600_000 });
  server.use(
    http.get(api("/me"), () => HttpResponse.json(me())),
    http.post(api(`/orgs/${ORG}/stream/ticket`), () =>
      HttpResponse.json({ code: "STREAM_UNAVAILABLE" }, { status: 503 }),
    ),
    http.get(api(`/orgs/${ORG}/events`), () =>
      HttpResponse.json({ items: [event()], pagination: { next_cursor: null, limit: 200 } }),
    ),
    http.get(api(`/orgs/${ORG}/events/${EVENT}`), () => HttpResponse.json(event())),
  );
});

afterEach(() => {
  vi.restoreAllMocks();
});

describe("format keuangan", () => {
  it("financeError memakai detail server untuk kode keuangan, bukan salinan checkout", () => {
    const err = new ApiError(422, {
      code: "INVALID_METHOD",
      detail: "Metode pengembalian maksimal 50 karakter.",
    });
    expect(financeError(err)).toBe("Metode pengembalian maksimal 50 karakter.");
  });

  it("status tak dikenal dirender netral dengan label server", () => {
    const v = refundStatusView("future_status", "Status baru");
    expect(v.tone).toBe("neutral");
    expect(v.label).toBe("Status baru");
    expect(refundStatusView("declined").label).toBe("Tidak dikembalikan");
  });

  it("payout berlabel Setor ke bendahara dan hanya entri manual yang bisa dibalik", () => {
    expect(financeKindLabel("payout")).toBe("Setor ke bendahara");
    expect(canReverse({ kind: "payout", reversed_by: null, reverses_entry_id: null })).toBe(true);
    expect(canReverse({ kind: "ticket_income", reversed_by: null, reverses_entry_id: null })).toBe(
      false,
    );
    expect(canReverse({ kind: "payout", reversed_by: "x", reverses_entry_id: null })).toBe(false);
  });
});

describe("Kasus refund", () => {
  it("menampilkan kebijakan, tautan kebijakan, data kasus, dan lencana jumlah", async () => {
    renderPanel(`/panel/${ORG}/refund`);
    expect(
      await screen.findByRole("heading", { level: 1, name: "Kasus refund" }),
    ).toBeInTheDocument();
    expect(screen.getByText("Tiket berbayar tidak dapat di-refund")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Baca kebijakan refund" })).toHaveAttribute(
      "href",
      "/kebijakan-refund",
    );
    expect(screen.getByRole("link", { name: "Kasus refund" })).toBeInTheDocument();
    expect((await screen.findAllByText("Rani Peserta Contoh")).length).toBeGreaterThan(0);
    expect(screen.getAllByText("r***@example.com").length).toBeGreaterThan(0);
    expect(screen.getAllByText("Pembayaran ganda").length).toBeGreaterThan(0);
    expect(screen.getAllByText("EBH-DEMO-0001").length).toBeGreaterThan(0);
    expect(screen.getAllByText("Peserta masih memegang tiket.").length).toBeGreaterThan(0);
    const pendingTab = screen.getByRole("button", { name: /Menunggu/ });
    expect(pendingTab).toHaveAttribute("aria-pressed", "true");
    expect(screen.getByRole("group", { name: "Kasus refund" })).toBeInTheDocument();
    expect(screen.queryByRole("tablist")).not.toBeInTheDocument();
    await waitFor(() => expect(pendingTab).toHaveTextContent("1"));
    expect(screen.getAllByRole("link", { name: /^Kuitansi/ })[0]).toHaveAttribute(
      "href",
      `/panel/${ORG}/pembayaran/pay-0001/kuitansi`,
    );
  });

  it("tidak dikembalikan: alasan wajib, metode tidak dikirim", async () => {
    let sent: unknown;
    server.use(
      http.post(api(`/orgs/${ORG}/refunds/rf-0001/decide`), async ({ request }) => {
        sent = await request.json();
        return HttpResponse.json({
          id: "rf-0001",
          status: "declined",
          decision: "not_refunded",
          ledger_entry_id: null,
        });
      }),
    );
    renderPanel(`/panel/${ORG}/refund`);
    fireEvent.click((await screen.findAllByRole("button", { name: "Putuskan" }))[0]);
    const dialog = await screen.findByRole("dialog");
    fireEvent.click(within(dialog).getByRole("button", { name: "Simpan keputusan" }));
    expect(await within(dialog).findByText("Pilih keputusan.")).toBeInTheDocument();
    fireEvent.click(within(dialog).getByRole("radio", { name: /Tidak dikembalikan/ }));
    expect(within(dialog).queryByLabelText(/Metode pengembalian/)).toBeNull();
    expect(within(dialog).getByText(/Alasan ini dapat dibaca peserta/)).toBeInTheDocument();
    fireEvent.click(within(dialog).getByRole("button", { name: "Simpan keputusan" }));
    expect(await within(dialog).findByText("Alasan wajib diisi.")).toBeInTheDocument();
    expect(sent).toBeUndefined();
    fireEvent.change(within(dialog).getByLabelText(/Alasan tidak dikembalikan/), {
      target: { value: "Peserta setuju dana menjadi donasi." },
    });
    fireEvent.click(within(dialog).getByRole("button", { name: "Simpan keputusan" }));
    await waitFor(() =>
      expect(sent).toEqual({
        decision: "not_refunded",
        note: "Peserta setuju dana menjadi donasi.",
      }),
    );
  });

  it("dikembalikan: metode wajib (maks 50), galat ALREADY_COMPLETED memakai detail server", async () => {
    let sent: unknown;
    server.use(
      http.post(api(`/orgs/${ORG}/refunds/rf-0001/decide`), async ({ request }) => {
        sent = await request.json();
        return HttpResponse.json(
          {
            code: "ALREADY_COMPLETED",
            detail: "Refund ini sudah ditandai dikembalikan.",
            status: 409,
          },
          { status: 409 },
        );
      }),
    );
    renderPanel(`/panel/${ORG}/refund`);
    fireEvent.click((await screen.findAllByRole("button", { name: "Putuskan" }))[0]);
    const dialog = await screen.findByRole("dialog");
    fireEvent.click(within(dialog).getByRole("radio", { name: /Dana dikembalikan/ }));
    const method = within(dialog).getByLabelText(/Metode pengembalian/);
    expect(method).toHaveAttribute("maxLength", "50");
    expect(within(dialog).getByText(/dikirim ke peserta lewat email/)).toBeInTheDocument();
    fireEvent.change(within(dialog).getByLabelText(/Catatan pengembalian/), {
      target: { value: "Transfer 17 Okt" },
    });
    fireEvent.click(within(dialog).getByRole("button", { name: "Simpan keputusan" }));
    expect(await within(dialog).findByText("Metode pengembalian wajib diisi.")).toBeInTheDocument();
    fireEvent.change(method, { target: { value: "Transfer BCA" } });
    fireEvent.click(within(dialog).getByRole("button", { name: "Simpan keputusan" }));
    expect(
      await within(dialog).findByText(/Refund ini sudah ditandai dikembalikan\./),
    ).toBeInTheDocument();
    expect(sent).toEqual({ decision: "refunded", note: "Transfer 17 Okt", method: "Transfer BCA" });
  });

  it("tab Tidak dikembalikan meminta status=declined dan menampilkan alasan", async () => {
    const seen: string[] = [];
    server.events.on("request:start", ({ request }) => {
      const u = new URL(request.url);
      if (u.pathname.endsWith("/refunds") && u.searchParams.get("limit") !== "1") {
        seen.push(u.searchParams.get("status") ?? "");
      }
    });
    renderPanel(`/panel/${ORG}/refund`);
    fireEvent.click(await screen.findByRole("button", { name: "Tidak dikembalikan" }));
    expect((await screen.findAllByText("Bima Peserta Contoh")).length).toBeGreaterThan(0);
    expect(screen.getAllByText(/Alasan: Peserta sudah dihubungi/).length).toBeGreaterThan(0);
    expect(seen).toContain("declined");
    server.events.removeAllListeners();
  });
});

describe("Tinjauan pembayaran", () => {
  it("aksi mengikuti allowed_actions, terima butuh catatan, cek ulang tanpa catatan", async () => {
    const bodies: unknown[] = [];
    server.use(
      http.post(api(`/orgs/${ORG}/payments/:pid/review`), async ({ request, params }) => {
        const body = (await request.json()) as { action: string };
        bodies.push(body);
        const item = keuanganDb.reviews.find((r) => r.payment_id === params.pid);
        return HttpResponse.json({
          payment_id: params.pid,
          action: body.action,
          provider_status: "PAID",
          review_open: body.action === "recheck",
          item,
        });
      }),
    );
    renderPanel(`/panel/${ORG}/tinjauan-pembayaran`);
    expect(
      await screen.findByRole("heading", { level: 1, name: "Tinjauan pembayaran" }),
    ).toBeInTheDocument();
    expect((await screen.findAllByText("Nominal dari Tripay tidak cocok")).length).toBeGreaterThan(
      0,
    );
    expect(screen.getAllByText("d***@example.com").length).toBeGreaterThan(0);
    expect(screen.getAllByText("Rp29.000").length).toBeGreaterThan(0);
    // Baris kedua hanya punya recheck + dismiss.
    expect(screen.getAllByRole("button", { name: "Terima sebagai lunas" })).toHaveLength(2);
    fireEvent.click(screen.getAllByRole("button", { name: "Cek ulang ke Tripay" })[0]);
    await waitFor(() => expect(bodies).toContainEqual({ action: "recheck" }));
    // Kode status Tripay dirender sebagai label, bukan kode mentah.
    expect(await screen.findByText(/Status di Tripay: Lunas\./)).toBeInTheDocument();
    fireEvent.click(screen.getAllByRole("button", { name: "Terima sebagai lunas" })[0]);
    const dialog = await screen.findByRole("dialog");
    fireEvent.click(within(dialog).getByRole("button", { name: "Terima sebagai lunas" }));
    expect(await within(dialog).findByText("Catatan keputusan wajib diisi.")).toBeInTheDocument();
    fireEvent.change(within(dialog).getByLabelText(/Catatan keputusan/), {
      target: { value: "Selisih biaya kanal sudah dicek." },
    });
    fireEvent.click(within(dialog).getByRole("button", { name: "Terima sebagai lunas" }));
    await waitFor(() =>
      expect(bodies).toContainEqual({ action: "accept", note: "Selisih biaya kanal sudah dicek." }),
    );
  });

  it("menampilkan detail REVIEW_NOT_OPEN dan tautan ke Kasus refund setelah aksi refund", async () => {
    renderPanel(`/panel/${ORG}/tinjauan-pembayaran`);
    fireEvent.click((await screen.findAllByRole("button", { name: "Catat sebagai refund" }))[0]);
    const dialog = await screen.findByRole("dialog");
    fireEvent.change(within(dialog).getByLabelText(/Catatan keputusan/), {
      target: { value: "Nominal lebih, dikembalikan lewat kasus refund." },
    });
    fireEvent.click(within(dialog).getByRole("button", { name: "Catat sebagai refund" }));
    expect(await screen.findByText("Kasus refund dicatat")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Buka Kasus refund" })).toHaveAttribute(
      "href",
      `/panel/${ORG}/refund`,
    );
    expect(keuanganDb.refunds[0]?.reason).toBe("manual");

    server.use(
      http.post(api(`/orgs/${ORG}/payments/:pid/review`), () =>
        HttpResponse.json(
          {
            code: "REVIEW_NOT_OPEN",
            status: 409,
            detail: "Pembayaran ini tidak sedang menunggu tinjauan. Muat ulang daftar.",
          },
          { status: 409 },
        ),
      ),
    );
    // Tunggu daftar dimuat ulang: baris yang sudah dicatat refund keluar dari antrean terbuka.
    await waitFor(() =>
      expect(screen.queryAllByRole("button", { name: "Catat sebagai refund" })).toHaveLength(0),
    );
    fireEvent.click(screen.getAllByRole("button", { name: "Tandai selesai ditinjau" })[0]);
    const dialog2 = await screen.findByRole("dialog");
    fireEvent.change(within(dialog2).getByLabelText(/Catatan keputusan/), {
      target: { value: "Sudah dicek." },
    });
    fireEvent.click(within(dialog2).getByRole("button", { name: "Tandai selesai ditinjau" }));
    expect(await within(dialog2).findByText(/tidak sedang menunggu tinjauan/)).toBeInTheDocument();
  });
});

describe("Keuangan event", () => {
  it("menampilkan ringkasan, mode sandbox, dan ekspor CSV memanggil format=csv", async () => {
    const urls: string[] = [];
    server.events.on("request:start", ({ request }) => {
      if (request.url.includes("/payments/export")) urls.push(request.url);
    });
    const createUrl = vi.fn(() => "blob:uji");
    Object.defineProperty(URL, "createObjectURL", { value: createUrl, configurable: true });
    Object.defineProperty(URL, "revokeObjectURL", { value: vi.fn(), configurable: true });
    vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(() => {});
    renderPanel(`/panel/${ORG}/events/${EVENT}/keuangan`);
    expect(
      await screen.findByRole("heading", { level: 2, name: "Keuangan event" }),
    ).toBeInTheDocument();
    expect(await screen.findByText("Mode sandbox")).toBeInTheDocument();
    expect(screen.getAllByText("Saldo kas (belum disetor)").length).toBeGreaterThan(0);
    expect(screen.getByText(/1 kasus refund menunggu keputusan/)).toBeInTheDocument();
    expect(screen.getAllByText("Setor ke bendahara BEM (contoh)").length).toBeGreaterThan(0);
    fireEvent.click(screen.getByRole("button", { name: "Ekspor pembayaran (CSV)" }));
    await waitFor(() => expect(urls.some((u) => u.includes("format=csv"))).toBe(true));
    await waitFor(() => expect(createUrl).toHaveBeenCalled());
    server.events.removeAllListeners();
  });
});

describe("Dana org", () => {
  it("setoran ke bendahara mengirim funds_source, buku kas menampilkan payout dan sumber", async () => {
    let posted: unknown;
    server.use(
      http.post(api(`/orgs/${ORG}/ledger/payout`), async ({ request }) => {
        posted = await request.json();
        return HttpResponse.json(
          { id: "l9", kind: "payout", direction: "out", amount: 100000, funds_source: "manual" },
          { status: 201 },
        );
      }),
    );
    renderPanel(`/panel/${ORG}/dana`);
    expect((await screen.findAllByText("Setor ke bendahara BEM (contoh)")).length).toBeGreaterThan(
      0,
    );
    expect(screen.getAllByText("Sumber: Saldo Tripay").length).toBeGreaterThan(0);
    expect(await screen.findByText("Masih di saldo Tripay")).toBeInTheDocument();
    expect(screen.getByText("Masih dipegang panitia")).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Setor ke bendahara" }));
    const dialog = await screen.findByRole("dialog");
    fireEvent.change(within(dialog).getByLabelText("Nominal (Rp)"), {
      target: { value: "100000" },
    });
    fireEvent.change(within(dialog).getByLabelText("Keterangan"), {
      target: { value: "Setor tunai ke bendahara" },
    });
    fireEvent.click(within(dialog).getByRole("radio", { name: /Dana yang dipegang panitia/ }));
    fireEvent.click(within(dialog).getByRole("button", { name: "Catat setoran" }));
    await waitFor(() =>
      expect(posted).toEqual({
        amount: 100000,
        description: "Setor tunai ke bendahara",
        funds_source: "manual",
      }),
    );
  });

  it("balik setoran butuh alasan lalu memanggil /reverse", async () => {
    let sent: unknown;
    server.use(
      http.post(api(`/orgs/${ORG}/ledger/led-0004/reverse`), async ({ request }) => {
        sent = await request.json();
        return HttpResponse.json({ id: "r1", reverses_entry_id: "led-0004" }, { status: 201 });
      }),
    );
    renderPanel(`/panel/${ORG}/dana`);
    fireEvent.click(
      (await screen.findAllByRole("button", { name: "Balik Setor ke bendahara BEM (contoh)" }))[0],
    );
    const dialog = await screen.findByRole("dialog");
    fireEvent.click(within(dialog).getByRole("button", { name: "Balik entri" }));
    expect(await within(dialog).findByText("Alasan pembalikan wajib diisi.")).toBeInTheDocument();
    fireEvent.change(within(dialog).getByLabelText(/Alasan pembalikan/), {
      target: { value: "Salah nominal" },
    });
    fireEvent.click(within(dialog).getByRole("button", { name: "Balik entri" }));
    await waitFor(() => expect(sent).toEqual({ note: "Salah nominal" }));
  });
});

describe("Kuitansi panel", () => {
  it("pembayaran sandbox diberi tanda air BUKAN BUKTI PEMBAYARAN SAH dan tombol cetak", async () => {
    const print = vi.fn();
    vi.stubGlobal("print", print);
    renderPanel(`/panel/${ORG}/pembayaran/pay-0001/kuitansi`);
    expect(await screen.findByRole("heading", { name: "Bukti pembayaran" })).toBeInTheDocument();
    expect(screen.getByText("BUKAN BUKTI PEMBAYARAN SAH")).toBeInTheDocument();
    expect(screen.getAllByText("EBH-DEMO-0001").length).toBeGreaterThan(0);
    expect(screen.getByText("Pengecualian refund")).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Cetak atau simpan PDF" }));
    expect(print).toHaveBeenCalled();
    vi.unstubAllGlobals();
  });

  it("RECEIPT_NOT_AVAILABLE menampilkan pesan server", async () => {
    renderPanel(`/panel/${ORG}/pembayaran/pay-0102/kuitansi`);
    expect(
      await screen.findByText("Bukti pembayaran hanya tersedia untuk pembayaran yang sudah lunas."),
    ).toBeInTheDocument();
  });
});

describe("Perbaikan review keuangan", () => {
  it("kuitansi tidak diulang otomatis walau retry global aktif", async () => {
    let hits = 0;
    server.events.on("request:start", ({ request }) => {
      if (new URL(request.url).pathname.endsWith("/pay-0102/receipt")) hits += 1;
    });
    renderPanel(`/panel/${ORG}/pembayaran/pay-0102/kuitansi`, { retry: 1 });
    expect(
      await screen.findByText("Bukti pembayaran hanya tersedia untuk pembayaran yang sudah lunas."),
    ).toBeInTheDocument();
    await new Promise((r) => setTimeout(r, 50));
    expect(hits).toBe(1);
    server.events.removeAllListeners();
  });

  it("kuitansi yang dibuka langsung kembali ke Kasus refund", async () => {
    const { router } = renderPanel(`/panel/${ORG}/pembayaran/pay-0001/kuitansi`);
    fireEvent.click(await screen.findByRole("button", { name: "Kembali ke Kasus refund" }));
    await waitFor(() => expect(router.state.location.pathname).toBe(`/panel/${ORG}/refund`));
  });

  it("nominal di atas Rp1.000.000.000 ditolak di klien", async () => {
    let posted = false;
    server.use(
      http.post(api(`/orgs/${ORG}/ledger/payout`), () => {
        posted = true;
        return HttpResponse.json({}, { status: 201 });
      }),
    );
    renderPanel(`/panel/${ORG}/dana`);
    fireEvent.click(await screen.findByRole("button", { name: "Setor ke bendahara" }));
    const dialog = await screen.findByRole("dialog");
    fireEvent.change(within(dialog).getByLabelText("Nominal (Rp)"), {
      target: { value: "1000000001" },
    });
    fireEvent.change(within(dialog).getByLabelText("Keterangan"), {
      target: { value: "Setor" },
    });
    fireEvent.click(within(dialog).getByRole("button", { name: "Catat setoran" }));
    expect(
      await within(dialog).findByText("Nominal maksimal Rp1.000.000.000."),
    ).toBeInTheDocument();
    expect(posted).toBe(false);
  });
});
