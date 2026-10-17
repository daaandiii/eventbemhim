import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { HttpResponse, http } from "msw/http";
import { createMemoryRouter, RouterProvider } from "react-router";
import { beforeAll, beforeEach, describe, expect, it } from "vitest";
import { authStore } from "@/auth/store";
import { initialValues, validateEvent } from "@/features/panel/EventForm";
import { resolveContact } from "@/features/panel/event/contact";
import { posterFileError } from "@/features/panel/event/PosterCard";
import type { OrgEventX } from "@/features/panel/event/types";
import { eventWarnings } from "@/features/panel/event/warnings";
import { registrationWindow } from "@/features/panel/event/window";
import { server } from "@/mocks/server";
import { panelRoutes } from "@/pages/panel/routes";

/*
 * Tes jalur panel-event fase 2b: form event (kontak, harga, slug terkunci, jendela pendaftaran),
 * peringatan setelah simpan, tutup lebih awal, batalkan beralasan, Pengaturan org, poster, dan
 * tab Sertifikat. Bentuk respons mengikuti openapi worktree prod-ready dan handler Go.
 */

const ORG = "11111111-1111-4111-8111-111111111111";
const EVENT = "22222222-2222-4222-8222-222222222222";
const orgRef = { id: ORG, slug: "bem-unipi", name: "BEM UNIPI", short_code: "BEM" };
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

function event(over: Partial<OrgEventX> = {}): OrgEventX {
  return {
    id: EVENT,
    org: orgRef,
    slug: "seminar-nasional-bem",
    title: "Seminar Nasional Kepemimpinan",
    status: "published",
    starts_at: "2030-10-17T01:00:00Z",
    ends_at: "2030-10-17T10:00:00Z",
    timezone: "Asia/Jakarta",
    capacity: 150,
    seats_taken: 12,
    seats_available: 138,
    price_idr: 25000,
    is_free: false,
    summary: null,
    description: null,
    venue: "Aula Utama UNIPI",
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
    contact_name: null,
    contact_whatsapp: null,
    contact_email: null,
    group_link: null,
    contact: null,
    poster: null,
    ...over,
  };
}

const orgContact = {
  contact_name: "Sekretariat BEM",
  contact_whatsapp: "+6281234567890",
  contact_email: "bem@example.com",
  group_link: null,
  updated_at: "2026-10-10T03:00:00Z",
};

function problem(status: number, code: string, detail: string) {
  return HttpResponse.json(
    { type: "about:blank", title: "Galat", status, code, detail },
    { status, headers: { "Content-Type": "application/problem+json" } },
  );
}

let current: OrgEventX = event();

function baseHandlers() {
  return [
    http.get(api("/me"), () => HttpResponse.json(me())),
    http.post(api(`/orgs/${ORG}/stream/ticket`), () =>
      HttpResponse.json({ code: "STREAM_UNAVAILABLE" }, { status: 503 }),
    ),
    http.get(api(`/orgs/${ORG}/events/${EVENT}`), () => HttpResponse.json(current)),
    http.get(api(`/orgs/${ORG}/contact`), () => HttpResponse.json(orgContact)),
  ];
}

function renderPanel(path: string) {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false, gcTime: Infinity }, mutations: { retry: false } },
  });
  const router = createMemoryRouter([{ path: "/panel", children: panelRoutes }], {
    initialEntries: [path],
  });
  render(
    <QueryClientProvider client={queryClient}>
      <RouterProvider router={router} />
    </QueryClientProvider>,
  );
  return { router };
}

beforeAll(async () => {
  await Promise.all([
    import("@/pages/panel/PanelLayout"),
    import("@/pages/panel/EventLayout"),
    import("@/pages/panel/EventOverview"),
    import("@/pages/panel/EventCertificates"),
    import("@/pages/panel/OrgSettings"),
  ]);
}, 30_000);

beforeEach(() => {
  current = event();
  authStore.reset({ status: "authenticated", token: "token-uji", expiresAt: Date.now() + 600_000 });
  server.use(...baseHandlers());
});

async function openEdit() {
  renderPanel(`/panel/${ORG}/events/${EVENT}`);
  fireEvent.click(await screen.findByRole("button", { name: "Ubah event" }));
  return screen.findByRole("dialog");
}

describe("logika murni panel-event", () => {
  it("resolveContact: narahubung utuh dari event bila ada, selain itu org; grup event lalu org", () => {
    expect(resolveContact({ contact_name: "Rina" }, orgContact)).toMatchObject({
      name: "Rina",
      whatsapp: null,
      personSource: "event",
    });
    expect(resolveContact({ group_link: "https://chat.whatsapp.com/x" }, orgContact)).toMatchObject(
      { name: "Sekretariat BEM", group_link: "https://chat.whatsapp.com/x", groupSource: "event" },
    );
    expect(resolveContact({}, null)).toBeNull();
  });

  it("validateEvent: harga 1 sampai 999 ditolak hanya bila diubah", () => {
    const v = { ...initialValues(event({ price_idr: 500 })), price: "500" };
    expect(validateEvent(v, 500).price).toBeUndefined();
    expect(validateEvent({ ...v, price: "700" }, 500).price).toBe(
      "Harga harus Rp0 (gratis) atau minimal Rp1.000.",
    );
    expect(
      validateEvent({ ...v, regOpens: "2030-10-10T10:00", regCloses: "2030-10-09T10:00" }, 500)
        .regCloses,
    ).toBe("Penutupan pendaftaran harus setelah pembukaan.");
  });

  it("registrationWindow mengikuti seats.go", () => {
    const now = new Date("2030-10-01T00:00:00Z");
    expect(registrationWindow(event(), now).state).toBe("open");
    expect(
      registrationWindow(event({ registration_opens_at: "2030-10-05T00:00:00Z" }), now).state,
    ).toBe("not_yet");
    expect(
      registrationWindow(event({ registration_closes_at: "2030-09-30T00:00:00Z" }), now).state,
    ).toBe("closed");
    expect(registrationWindow(event({ seats_available: 0 }), now).state).toBe("full");
    expect(registrationWindow(event({ status: "draft" }), now).state).toBe("draft");
  });

  it("eventWarnings dan cek berkas poster di klien", () => {
    expect(eventWarnings({ warnings: [{ code: "X", message: "m" }, { nope: 1 }] })).toEqual([
      { code: "X", message: "m" },
    ]);
    expect(eventWarnings({})).toEqual([]);
    const big = new File([new Uint8Array(2 * 1024 * 1024 + 1)], "a.png", { type: "image/png" });
    expect(posterFileError(big)).toBe("Ukuran poster maksimal 2 MB.");
    const gif = new File(["x"], "a.gif", { type: "image/gif" });
    expect(posterFileError(gif)).toBe("Format poster harus JPEG atau PNG.");
    expect(posterFileError(new File(["x"], "a.jpg", { type: "image/jpeg" }))).toBeNull();
  });
});

describe("form event dan ringkasan", () => {
  it("slug hanya-baca setelah terbit, pratinjau kontak memakai kontak org", async () => {
    const dialog = await openEdit();
    const slug = within(dialog).getByLabelText("Alamat halaman");
    expect(slug).toHaveAttribute("readonly");
    expect(within(dialog).getByText(/tidak dapat diubah setelah event terbit/)).toBeInTheDocument();
    expect(await within(dialog).findByText("Sekretariat BEM")).toBeInTheDocument();
    expect(within(dialog).getByText("Narahubung dari pengaturan organisasi.")).toBeInTheDocument();
    fireEvent.change(within(dialog).getByLabelText(/Nama narahubung/), {
      target: { value: "Rina Panitia" },
    });
    expect(within(dialog).getByText("Rina Panitia")).toBeInTheDocument();
    expect(within(dialog).getByText("Narahubung dari isian event ini.")).toBeInTheDocument();
  });

  it("422 INVALID_CONTACT_EMAIL tampil di field email, kontak dikirim null bila kosong", async () => {
    let body: Record<string, unknown> = {};
    server.use(
      http.patch(api(`/orgs/${ORG}/events/${EVENT}`), async ({ request }) => {
        body = (await request.json()) as Record<string, unknown>;
        return problem(422, "INVALID_CONTACT_EMAIL", "Alamat email narahubung tidak valid.");
      }),
    );
    const dialog = await openEdit();
    const email = within(dialog).getByLabelText(/Email narahubung/);
    fireEvent.change(email, { target: { value: "panitia@contoh.id" } });
    fireEvent.click(within(dialog).getByRole("button", { name: "Simpan perubahan" }));
    await waitFor(() => expect(email).toHaveAttribute("aria-invalid", "true"));
    expect(within(dialog).getByText("Alamat email narahubung tidak valid.")).toBeInTheDocument();
    expect(within(dialog).getByText("Periksa kembali isian yang ditandai.")).toBeInTheDocument();
    expect(body).toMatchObject({
      contact_email: "panitia@contoh.id",
      contact_name: null,
      group_link: null,
      registration_opens_at: null,
      registration_closes_at: null,
      version: 3,
    });
  });

  it("422 INVALID_PRICE menampilkan rentang dari server di field harga", async () => {
    const detail =
      "Harga harus Rp0 (gratis) atau antara Rp1.000 dan Rp10.000.000 sesuai kanal pembayaran yang aktif.";
    server.use(
      http.patch(api(`/orgs/${ORG}/events/${EVENT}`), () => problem(422, "INVALID_PRICE", detail)),
    );
    const dialog = await openEdit();
    const price = within(dialog).getByLabelText("Harga (Rp)");
    fireEvent.change(price, { target: { value: "5000" } });
    expect(within(dialog).getByText(/kanal Virtual Account tidak tersedia/)).toBeInTheDocument();
    fireEvent.click(within(dialog).getByRole("button", { name: "Simpan perubahan" }));
    expect(await within(dialog).findByText(detail)).toBeInTheDocument();
    expect(price).toHaveAttribute("aria-invalid", "true");
  });

  it("409 SLUG_LOCKED ditempel ke field alamat halaman", async () => {
    server.use(
      http.patch(api(`/orgs/${ORG}/events/${EVENT}`), () =>
        problem(409, "SLUG_LOCKED", "Slug tidak dapat diubah setelah event dipublikasikan."),
      ),
    );
    const dialog = await openEdit();
    fireEvent.click(within(dialog).getByRole("button", { name: "Simpan perubahan" }));
    expect(
      await within(dialog).findByText("Slug tidak dapat diubah setelah event dipublikasikan."),
    ).toBeInTheDocument();
    expect(within(dialog).getByLabelText("Alamat halaman")).toHaveAttribute("aria-invalid", "true");
  });

  it("warnings[] setelah simpan tampil sebagai panel catatan, kode tak dikenal netral", async () => {
    server.use(
      http.patch(api(`/orgs/${ORG}/events/${EVENT}`), async ({ request }) => {
        const b = (await request.json()) as Partial<OrgEventX>;
        current = event({ ...b, version: 4 } as Partial<OrgEventX>);
        return HttpResponse.json({
          ...current,
          warnings: [
            { code: "PRICE_NO_VIRTUAL_ACCOUNT", message: "Harga di bawah Rp10.000: VA tidak ada." },
            { code: "KODE_BARU", message: "Pesan dari server." },
          ],
        });
      }),
    );
    const dialog = await openEdit();
    fireEvent.click(within(dialog).getByRole("button", { name: "Simpan perubahan" }));
    expect(await screen.findByText("Tersimpan, dengan catatan")).toBeInTheDocument();
    expect(screen.getByText("Virtual Account tidak tersedia")).toBeInTheDocument();
    expect(screen.getByText("Harga di bawah Rp10.000: VA tidak ada.")).toBeInTheDocument();
    expect(screen.getByText("Catatan")).toBeInTheDocument();
    expect(screen.getByText("Pesan dari server.")).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Tutup catatan" }));
    expect(screen.queryByText("Tersimpan, dengan catatan")).toBeNull();
  });

  it("status jendela pendaftaran dan tombol Tutup pendaftaran sekarang (PATCH closes_at)", async () => {
    let body: Record<string, unknown> = {};
    server.use(
      http.patch(api(`/orgs/${ORG}/events/${EVENT}`), async ({ request }) => {
        body = (await request.json()) as Record<string, unknown>;
        current = event({
          registration_closes_at: new Date(Date.now() - 1000).toISOString(),
          version: 4,
        });
        return HttpResponse.json(current);
      }),
    );
    renderPanel(`/panel/${ORG}/events/${EVENT}`);
    const box = await screen.findByTestId("registration-window");
    expect(within(box).getByText(/^Dibuka sampai/)).toBeInTheDocument();
    fireEvent.click(within(box).getByRole("button", { name: "Tutup pendaftaran sekarang" }));
    const dialog = await screen.findByRole("dialog");
    fireEvent.click(within(dialog).getByRole("button", { name: "Tutup pendaftaran sekarang" }));
    await waitFor(() => expect(body.version).toBe(3));
    expect(typeof body.registration_closes_at).toBe("string");
    expect(
      await within(await screen.findByTestId("registration-window")).findByText(/^Ditutup/),
    ).toBeInTheDocument();
  });

  it("event dibatalkan menampilkan waktu dan alasan", async () => {
    current = event({
      status: "cancelled",
      cancelled_at: "2030-10-01T02:00:00Z",
      cancel_reason: "Gedung tidak tersedia.",
    });
    renderPanel(`/panel/${ORG}/events/${EVENT}`);
    expect(await screen.findByText("Alasan: Gedung tidak tersedia.")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Batalkan event" })).toBeNull();
  });
});

describe("tutup dan batalkan event", () => {
  const closeInfo = {
    event_id: EVENT,
    status: "published",
    closed_at: null,
    starts_at: "2030-10-17T01:00:00Z",
    ends_at: "2030-10-17T10:00:00Z",
    auto_close_at: "2030-10-17T11:00:00Z",
    attended: 8,
    absent: 2,
    names_to_check: 0,
    tickets_unsynced: 0,
    certificates_issued: 0,
    can_close: true,
    early_close: true,
    messages: ["Event belum selesai (selesai Kam, 17 Okt 2030, 17.00 WIB)."],
  };

  it("penutupan lebih awal wajib centang konfirmasi lalu kirim confirm_early", async () => {
    let body: unknown;
    server.use(
      http.get(api(`/orgs/${ORG}/events/${EVENT}/close`), () => HttpResponse.json(closeInfo)),
      http.post(api(`/orgs/${ORG}/events/${EVENT}/close`), async ({ request }) => {
        body = await request.json();
        return HttpResponse.json({
          ...closeInfo,
          status: "closed",
          closed_at: "2030-10-17T05:00:00Z",
        });
      }),
    );
    renderPanel(`/panel/${ORG}/events/${EVENT}`);
    fireEvent.click(await screen.findByRole("button", { name: "Tutup event" }));
    const dialog = await screen.findByRole("dialog");
    expect(await within(dialog).findByText(closeInfo.messages[0])).toBeInTheDocument();
    fireEvent.click(within(dialog).getByRole("button", { name: "Tutup event" }));
    expect(
      await within(dialog).findByText("Centang konfirmasi ini untuk menutup event lebih awal."),
    ).toBeInTheDocument();
    expect(body).toBeUndefined();
    fireEvent.click(
      within(dialog).getByRole("checkbox", { name: /perangkat gerbang langsung dicabut/ }),
    );
    fireEvent.click(within(dialog).getByRole("button", { name: "Tutup event" }));
    await waitFor(() => expect(body).toEqual({ confirm_early: true }));
  });

  it("belum dimulai: tombol konfirmasi nonaktif; 409 dari server tampil di dialog", async () => {
    server.use(
      http.get(api(`/orgs/${ORG}/events/${EVENT}/close`), () =>
        HttpResponse.json({
          ...closeInfo,
          can_close: false,
          early_close: false,
          messages: ["Event belum dimulai sehingga belum dapat ditutup."],
        }),
      ),
    );
    renderPanel(`/panel/${ORG}/events/${EVENT}`);
    fireEvent.click(await screen.findByRole("button", { name: "Tutup event" }));
    const dialog = await screen.findByRole("dialog");
    expect(
      await within(dialog).findByText("Event belum dimulai sehingga belum dapat ditutup."),
    ).toBeInTheDocument();
    expect(within(dialog).getByRole("button", { name: "Tutup event" })).toBeDisabled();
  });

  it("batalkan: dampak, alasan 5-500, konfirmasi hadir, POST cancel, hasil dan catatan pengecualian", async () => {
    let body: Record<string, unknown> | undefined;
    server.use(
      http.get(api(`/orgs/${ORG}/events/${EVENT}/cancel`), () =>
        HttpResponse.json({
          event_id: EVENT,
          status: "published",
          version: 3,
          starts_at: current.starts_at,
          ends_at: current.ends_at,
          cancelled_at: null,
          cancel_reason: null,
          can_cancel: true,
          started: true,
          ended: false,
          confirmed: 10,
          pending_payment: 2,
          attended: 2,
          attended_confirmation_required: true,
          tickets_active: 10,
          attempts_active: 2,
          paid_payments: 3,
          paid_total_idr: 75000,
          messages: ["2 peserta sudah tercatat hadir."],
        }),
      ),
      http.post(api(`/orgs/${ORG}/events/${EVENT}/cancel`), async ({ request }) => {
        body = (await request.json()) as Record<string, unknown>;
        current = event({
          status: "cancelled",
          version: 4,
          cancel_reason: "Gedung tidak tersedia.",
        });
        return HttpResponse.json({
          event: current,
          registrations_cancelled: 12,
          confirmed_cancelled: 10,
          pending_cancelled: 2,
          attended: 2,
          tickets_voided: 10,
          attempts_superseded: 2,
          refunds_created: 3,
          refund_total_idr: 75000,
        });
      }),
    );
    renderPanel(`/panel/${ORG}/events/${EVENT}`);
    fireEvent.click(await screen.findByRole("button", { name: "Batalkan event" }));
    const dialog = await screen.findByRole("dialog");
    expect(await within(dialog).findByText("10 peserta terkonfirmasi")).toBeInTheDocument();
    expect(within(dialog).getByText("3 pembayaran lunas, total Rp75.000")).toBeInTheDocument();
    expect(within(dialog).getByText("Tiket berbayar tidak dapat di-refund")).toBeInTheDocument();
    const submit = within(dialog).getByRole("button", { name: "Batalkan event" });
    fireEvent.change(within(dialog).getByLabelText("Alasan pembatalan"), {
      target: { value: "abc" },
    });
    fireEvent.click(submit);
    expect(
      await within(dialog).findByText("Alasan pembatalan wajib diisi, 5 sampai 500 karakter."),
    ).toBeInTheDocument();
    expect(
      within(dialog).getByText("Centang konfirmasi ini untuk melanjutkan."),
    ).toBeInTheDocument();
    expect(body).toBeUndefined();
    fireEvent.change(within(dialog).getByLabelText("Alasan pembatalan"), {
      target: { value: "Gedung tidak tersedia." },
    });
    fireEvent.click(
      within(dialog).getByRole("checkbox", { name: /tidak akan menerima sertifikat/ }),
    );
    fireEvent.click(submit);
    await waitFor(() =>
      expect(body).toEqual({
        reason: "Gedung tidak tersedia.",
        version: 3,
        confirm_attended: true,
      }),
    );
    expect(
      await within(dialog).findByText(/3 pembayaran \(Rp75\.000\) dicatat sebagai pengecualian/),
    ).toBeInTheDocument();
    expect(within(dialog).getByRole("link", { name: "Buka Kasus refund" })).toHaveAttribute(
      "href",
      `/panel/${ORG}/refund`,
    );
  });

  it("batalkan: 422 INVALID_CANCEL_REASON jadi galat field; CANCEL_BUSY menawarkan Coba lagi", async () => {
    let calls = 0;
    server.use(
      http.get(api(`/orgs/${ORG}/events/${EVENT}/cancel`), () =>
        HttpResponse.json({
          event_id: EVENT,
          status: "draft",
          version: 3,
          starts_at: current.starts_at,
          ends_at: current.ends_at,
          cancelled_at: null,
          cancel_reason: null,
          can_cancel: true,
          started: false,
          ended: false,
          confirmed: 0,
          pending_payment: 0,
          attended: 0,
          attended_confirmation_required: false,
          tickets_active: 0,
          attempts_active: 0,
          paid_payments: 0,
          paid_total_idr: 0,
          messages: [],
        }),
      ),
      http.post(api(`/orgs/${ORG}/events/${EVENT}/cancel`), () => {
        calls++;
        return calls === 1
          ? problem(422, "INVALID_CANCEL_REASON", "Alasan dari server tidak valid.")
          : problem(409, "CANCEL_BUSY", "Sedang ada proses lain. Coba lagi sebentar.");
      }),
    );
    renderPanel(`/panel/${ORG}/events/${EVENT}`);
    fireEvent.click(await screen.findByRole("button", { name: "Batalkan event" }));
    const dialog = await screen.findByRole("dialog");
    const reason = await within(dialog).findByLabelText("Alasan pembatalan");
    fireEvent.change(reason, { target: { value: "Alasan yang cukup panjang" } });
    fireEvent.click(within(dialog).getByRole("button", { name: "Batalkan event" }));
    expect(await within(dialog).findByText("Alasan dari server tidak valid.")).toBeInTheDocument();
    expect(reason).toHaveAttribute("aria-invalid", "true");
    fireEvent.change(reason, { target: { value: "Alasan yang cukup panjang lagi" } });
    fireEvent.click(within(dialog).getByRole("button", { name: "Batalkan event" }));
    expect(
      await within(dialog).findByText("Sedang ada proses lain. Coba lagi sebentar."),
    ).toBeInTheDocument();
    expect(within(dialog).getByRole("button", { name: "Coba lagi" })).toBeEnabled();
  });
});

describe("poster", () => {
  it("unggah PUT berkas mentah, tampilkan galat dimensi dari server", async () => {
    let contentType = "";
    let n = 0;
    server.use(
      http.put(api(`/orgs/${ORG}/events/${EVENT}/poster`), ({ request }) => {
        contentType = request.headers.get("Content-Type") ?? "";
        n++;
        return problem(
          422,
          "POSTER_TOO_SMALL",
          "Poster terlalu kecil (200 × 200 piksel). Ukuran minimal 300 × 300 piksel.",
        );
      }),
    );
    URL.createObjectURL = () => "blob:lokal";
    URL.revokeObjectURL = () => undefined;
    renderPanel(`/panel/${ORG}/events/${EVENT}`);
    const input = await screen.findByLabelText("Pilih berkas poster");
    fireEvent.change(input, {
      target: { files: [new File(["x"], "a.gif", { type: "image/gif" })] },
    });
    expect(await screen.findByText("Format poster harus JPEG atau PNG.")).toBeInTheDocument();
    fireEvent.change(input, {
      target: { files: [new File(["xyz"], "poster.png", { type: "image/png" })] },
    });
    fireEvent.click(await screen.findByRole("button", { name: "Unggah poster" }));
    expect(await screen.findByText(/Poster terlalu kecil/)).toBeInTheDocument();
    expect(n).toBe(1);
    expect(contentType).toBe("image/png");
  });

  it("poster ada: pratinjau lewat GET panel dan hapus lewat DELETE; event ditutup tanpa unggah", async () => {
    let deleted = false;
    current = event({
      status: "closed",
      poster: {
        id: "p1",
        url: "/api/v1/posters/p1",
        og_url: "/api/v1/posters/p1/og",
        content_type: "image/jpeg",
        width: 1080,
        height: 1350,
        size_bytes: 345_000,
        updated_at: "2030-10-01T00:00:00Z",
      },
    });
    URL.createObjectURL = () => "blob:poster";
    URL.revokeObjectURL = () => undefined;
    server.use(
      http.get(api(`/orgs/${ORG}/events/${EVENT}/close`), () => HttpResponse.json({})),
      http.get(api(`/orgs/${ORG}/events/${EVENT}/poster`), () =>
        HttpResponse.arrayBuffer(new Uint8Array([1, 2, 3]).buffer, {
          headers: { "Content-Type": "image/jpeg" },
        }),
      ),
      http.delete(api(`/orgs/${ORG}/events/${EVENT}/poster`), () => {
        deleted = true;
        return new HttpResponse(null, { status: 204 });
      }),
    );
    renderPanel(`/panel/${ORG}/events/${EVENT}`);
    const img = await screen.findByRole("img", { name: "Poster Seminar Nasional Kepemimpinan" });
    expect(img).toHaveAttribute("src", "blob:poster");
    expect(img).toHaveAttribute("width", "1080");
    expect(screen.queryByLabelText("Pilih berkas poster")).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Hapus poster" }));
    const dialog = await screen.findByRole("alertdialog");
    fireEvent.click(within(dialog).getByRole("button", { name: "Hapus poster" }));
    await waitFor(() => expect(deleted).toBe(true));
  });
});

describe("pengaturan penyelenggara", () => {
  it("GET lalu PUT kontak org; INVALID_GROUP_LINK di field", async () => {
    let body: Record<string, unknown> | undefined;
    let calls = 0;
    server.use(
      http.put(api(`/orgs/${ORG}/contact`), async ({ request }) => {
        calls++;
        body = (await request.json()) as Record<string, unknown>;
        if (calls === 1) {
          return problem(422, "INVALID_GROUP_LINK", "Tautan grup dari server ditolak.");
        }
        return HttpResponse.json({ ...orgContact, ...body, updated_at: "2030-10-02T03:00:00Z" });
      }),
    );
    renderPanel(`/panel/${ORG}/pengaturan`);
    expect(
      await screen.findByRole("heading", { level: 1, name: "Pengaturan penyelenggara" }),
    ).toBeInTheDocument();
    const name = await screen.findByLabelText(/Nama narahubung/);
    expect(name).toHaveValue("Sekretariat BEM");
    const link = screen.getByLabelText(/Tautan grup/);
    fireEvent.change(link, { target: { value: "https://chat.whatsapp.com/abc" } });
    fireEvent.click(screen.getByRole("button", { name: "Simpan kontak" }));
    expect(await screen.findByText("Tautan grup dari server ditolak.")).toBeInTheDocument();
    expect(link).toHaveAttribute("aria-invalid", "true");
    fireEvent.change(screen.getByLabelText(/Email narahubung/), { target: { value: "" } });
    fireEvent.click(screen.getByRole("button", { name: "Simpan kontak" }));
    await waitFor(() => expect(calls).toBe(2));
    expect(body).toEqual({
      contact_name: "Sekretariat BEM",
      contact_whatsapp: "+6281234567890",
      contact_email: null,
      group_link: "https://chat.whatsapp.com/abc",
    });
    expect(await screen.findByText(/Terakhir diubah/)).toBeInTheDocument();
  });
});

describe("tab sertifikat", () => {
  const cert = {
    id: "c1",
    registration_id: "r1",
    user_id: "u2",
    serial: "EBH-2030-000001",
    recipient_name: "ANDI",
    account_name: "Andi Pratama",
    status: "valid",
    current_version: 1,
    name_needs_check: true,
    issued_at: "2030-10-17T11:00:00Z",
    revoked_at: null,
    updated_at: "2030-10-17T11:00:00Z",
    pdf_url: "/api/v1/certificates/c1/pdf",
  };

  it("filter perlu dicek dengan jumlah, perbaiki nama: 422 INVALID_CERTIFICATE_NAME lalu sukses", async () => {
    const seen: string[] = [];
    let body: unknown;
    let calls = 0;
    server.use(
      http.get(api(`/orgs/${ORG}/events/${EVENT}/certificates`), ({ request }) => {
        seen.push(new URL(request.url).search);
        return HttpResponse.json({
          items: [cert],
          pagination: { next_cursor: null, limit: 50 },
          total_count: 12,
          needs_check_count: 1,
        });
      }),
      http.post(api(`/orgs/${ORG}/certificates/c1/reissue`), async ({ request }) => {
        calls++;
        body = await request.json();
        if (calls === 1) {
          return problem(
            422,
            "INVALID_CERTIFICATE_NAME",
            "Nama di sertifikat harus 3 sampai 80 karakter tanpa karakter khusus.",
          );
        }
        return HttpResponse.json({
          certificate_id: "c1",
          version: 2,
          certificate: {
            ...cert,
            recipient_name: "Andi Pratama",
            current_version: 2,
            name_needs_check: false,
          },
        });
      }),
    );
    renderPanel(`/panel/${ORG}/events/${EVENT}/sertifikat`);
    const needs = await screen.findByRole("button", { name: "Nama perlu dicek (1)" });
    expect(screen.getByRole("button", { name: "Semua (12)" })).toHaveAttribute(
      "aria-pressed",
      "true",
    );
    fireEvent.click(needs);
    await waitFor(() => expect(seen.some((s) => s.includes("needs_check=true"))).toBe(true));
    fireEvent.change(screen.getByLabelText("Cari nama di sertifikat atau nama akun"), {
      target: { value: "andi" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Cari" }));
    await waitFor(() => expect(seen.some((s) => s.includes("q=andi"))).toBe(true));

    fireEvent.click(
      screen.getAllByRole("button", { name: "Perbaiki nama ANDI lalu terbitkan ulang" })[0],
    );
    const dialog = await screen.findByRole("dialog");
    const input = within(dialog).getByLabelText("Nama di sertifikat");
    expect(input).toHaveValue("ANDI");
    fireEvent.change(input, { target: { value: "  Andi   Pratama " } });
    fireEvent.click(within(dialog).getByRole("button", { name: "Terbitkan ulang" }));
    expect(
      await within(dialog).findByText(
        "Nama di sertifikat harus 3 sampai 80 karakter tanpa karakter khusus.",
      ),
    ).toBeInTheDocument();
    expect(body).toEqual({ reason_code: "name_correction", recipient_name: "Andi Pratama" });
    fireEvent.click(within(dialog).getByRole("button", { name: "Terbitkan ulang" }));
    await waitFor(() => expect(calls).toBe(2));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  });
});
