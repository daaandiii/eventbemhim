import { notifyManager, QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, render, screen } from "@testing-library/react";
import { HttpResponse, http } from "msw/http";
import { createMemoryRouter, RouterProvider } from "react-router";
import { afterEach, beforeAll, describe, expect, it, vi } from "vitest";
import { authStore } from "@/auth/store";
import { pk } from "@/features/panel/api";
import { LiveAttendance } from "@/features/panel/components";
import type { AttendanceSummary, OrgEvent } from "@/features/panel/types";
import { server } from "@/mocks/server";
import { panelRoutes } from "@/pages/panel/routes";

/*
 * Tes aksesibilitas panel (poles-a11y): label nav tab event dan wilayah live penghitung hadir.
 */

const ORG = "11111111-1111-4111-8111-111111111111";
const EVENT = "22222222-2222-4222-8222-222222222222";
const orgRef = { id: ORG, slug: "bem-unipi", name: "BEM UNIPI", short_code: "BEM" };
const api = (path: string) => `*/api/v1${path}`;

function event(): OrgEvent {
  return {
    id: EVENT,
    org: orgRef,
    slug: "seminar-nasional-bem",
    title: "Seminar Nasional Kepemimpinan",
    status: "published",
    starts_at: "2026-10-17T01:00:00Z",
    ends_at: "2026-10-17T10:00:00Z",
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
  };
}

function summary(over: Partial<AttendanceSummary> = {}): AttendanceSummary {
  return {
    event_id: EVENT,
    event_status: "published",
    confirmed: 10,
    attended: 7,
    not_attended: 3,
    rejections: 1,
    tickets_unsynced: 0,
    certificates: 0,
    last_scan_at: "2026-10-17T02:12:00Z",
    by_entry_method: { qr: 6, manual: 1 },
    generated_at: "2026-10-17T02:15:00Z",
    ...over,
  };
}

beforeAll(async () => {
  await Promise.all([
    import("@/pages/panel/PanelLayout"),
    import("@/pages/panel/EventLayout"),
    import("@/pages/panel/EventOverview"),
  ]);
}, 30_000);

afterEach(() => {
  vi.useRealTimers();
  notifyManager.setScheduler((cb) => setTimeout(cb, 0));
});

describe("aksesibilitas panel", () => {
  it("nav tab event berlabel khusus, bukan nama tab pertamanya", async () => {
    authStore.reset({
      status: "authenticated",
      token: "token-uji",
      expiresAt: Date.now() + 600_000,
    });
    server.use(
      http.get(api("/me"), () =>
        HttpResponse.json({
          id: "u1",
          email: "panitia.bem@example.com",
          full_name: "Panitia BEM Demo",
          is_admin: false,
          is_demo: false,
          memberships: [
            {
              org_id: ORG,
              org_slug: "bem-unipi",
              org_name: "BEM UNIPI",
              added_at: "2026-10-01T00:00:00Z",
            },
          ],
        }),
      ),
      http.post(api(`/orgs/${ORG}/stream/ticket`), () =>
        HttpResponse.json({ code: "STREAM_UNAVAILABLE" }, { status: 503 }),
      ),
      http.get(api(`/orgs/${ORG}/events/${EVENT}`), () => HttpResponse.json(event())),
      http.get(api(`/orgs/${ORG}/events/${EVENT}/attendance-summary`), () =>
        HttpResponse.json(summary()),
      ),
    );
    const queryClient = new QueryClient({
      defaultOptions: { queries: { retry: false, gcTime: Infinity }, mutations: { retry: false } },
    });
    const router = createMemoryRouter([{ path: "/panel", children: panelRoutes }], {
      initialEntries: [`/panel/${ORG}/events/${EVENT}`],
    });
    render(
      <QueryClientProvider client={queryClient}>
        <RouterProvider router={router} />
      </QueryClientProvider>,
    );
    const nav = await screen.findByRole("navigation", { name: "Bagian event" });
    expect(nav).toContainElement(screen.getByRole("link", { name: "Ringkasan", current: "page" }));
    expect(screen.queryByRole("navigation", { name: "Ringkasan" })).toBeNull();
  });

  it("penghitung hadir: wilayah live hanya mengumumkan perubahan angka hadir, maksimal sekali per 30 detik", () => {
    vi.useFakeTimers();
    vi.setSystemTime(new Date("2026-10-17T02:15:00Z"));
    // Notifikasi cache sinkron agar setQueryData langsung merender ulang di dalam act().
    notifyManager.setScheduler((cb) => cb());
    // Tamu: query tidak mengambil data sendiri, jadi isi cache yang menggerakkan komponen.
    authStore.reset({ status: "anonymous" });
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    const key = pk.summary(ORG, EVENT);
    const push = (over: Partial<AttendanceSummary>) =>
      act(() => {
        queryClient.setQueryData(key, summary(over));
      });
    queryClient.setQueryData(key, summary());
    const { container } = render(
      <QueryClientProvider client={queryClient}>
        <LiveAttendance orgId={ORG} eventId={EVENT} stream={false} />
      </QueryClientProvider>,
    );
    const regions = container.querySelectorAll("[aria-live]");
    expect(regions).toHaveLength(1);
    const region = regions[0] as HTMLElement;
    expect(region).toHaveAttribute("aria-live", "polite");
    expect(region).toBeEmptyDOMElement();
    // Jam "Diperbarui" dan status koneksi tetap terlihat, tetapi di luar wilayah live.
    expect(screen.getByText("Diperbarui 09.15 WIB").closest("[aria-live]")).toBeNull();
    expect(screen.getByText(/Koneksi langsung terputus/).closest("[aria-live]")).toBeNull();

    // Refetch dengan angka hadir sama: jam berubah, tidak ada pengumuman.
    push({ generated_at: "2026-10-17T02:15:15Z" });
    expect(screen.getByText("Diperbarui 09.15 WIB")).toBeInTheDocument();
    push({ generated_at: "2026-10-17T02:16:00Z", confirmed: 11 });
    expect(screen.getByText("Diperbarui 09.16 WIB")).toBeInTheDocument();
    expect(region).toBeEmptyDOMElement();

    // Angka hadir berubah: langsung diumumkan.
    push({ attended: 8, confirmed: 11 });
    expect(region).toHaveTextContent("Hadir sekarang: 8 dari 11 peserta lunas.");

    // Perubahan berikutnya di dalam jeda 30 detik ditunda, lalu diumumkan dengan angka terbaru.
    act(() => {
      vi.advanceTimersByTime(10_000);
    });
    push({ attended: 9, confirmed: 11 });
    push({ attended: 10, confirmed: 11 });
    expect(region).toHaveTextContent("Hadir sekarang: 8 dari 11 peserta lunas.");
    act(() => {
      vi.advanceTimersByTime(19_999);
    });
    expect(region).toHaveTextContent("Hadir sekarang: 8 dari 11 peserta lunas.");
    act(() => {
      vi.advanceTimersByTime(1);
    });
    expect(region).toHaveTextContent("Hadir sekarang: 10 dari 11 peserta lunas.");

    // Naik lalu kembali ke angka yang sudah diumumkan di dalam jeda: tidak diumumkan ulang.
    act(() => {
      vi.advanceTimersByTime(5_000);
    });
    push({ attended: 11, confirmed: 11 });
    push({ attended: 10, confirmed: 11 });
    act(() => {
      vi.advanceTimersByTime(30_000);
    });
    expect(region).toHaveTextContent("Hadir sekarang: 10 dari 11 peserta lunas.");
  });
});
