import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { HttpResponse, http } from "msw/http";
import { createMemoryRouter, RouterProvider } from "react-router";
import { beforeAll, beforeEach, describe, expect, it } from "vitest";
import { ApiError, errorMessage } from "@/api/client";
import { authStore } from "@/auth/store";
import { problemText } from "@/features/panel/event/errors";
import {
  allowedRolesText,
  ORG_ROLES,
  type OrgAction,
  permissions,
  roleCan,
} from "@/features/panel/roles";
import { server } from "@/mocks/server";
import { panelRoutes } from "@/pages/panel/routes";

/* BL-60: peta izin peran, navigasi panel per peran, halaman Anggota, dan galat FORBIDDEN_ROLE. */

const ORG = "11111111-1111-4111-8111-111111111111";
const api = (path: string) => `*/api/v1${path}`;

const KETUA_ID = "20000000-0000-4000-8000-000000000001";
const BENDAHARA_ID = "20000000-0000-4000-8000-000000000002";

function me(role: string | undefined, isAdmin = false) {
  return {
    id: KETUA_ID,
    email: "panitia.bem@example.com",
    full_name: "Panitia BEM Demo",
    is_admin: isAdmin,
    is_demo: true,
    memberships: isAdmin
      ? []
      : [
          {
            org_id: ORG,
            org_slug: "bem-unipi",
            org_name: "BEM UNIPI",
            ...(role ? { role } : {}),
            added_at: "2026-10-01T00:00:00Z",
          },
        ],
  };
}

type Row = {
  org_id: string;
  user_id: string;
  email: string;
  full_name: string;
  role: string;
  added_by: string | null;
  added_at: string;
};

let rows: Row[] = [];

function useMembersMock() {
  rows = [
    {
      org_id: ORG,
      user_id: KETUA_ID,
      email: "panitia.bem@example.com",
      full_name: "Panitia BEM Demo",
      role: "ketua",
      added_by: null,
      added_at: "2026-10-01T00:00:00Z",
    },
    {
      org_id: ORG,
      user_id: BENDAHARA_ID,
      email: "bendahara@example.com",
      full_name: "Bendahara Contoh",
      role: "bendahara",
      added_by: KETUA_ID,
      added_at: "2026-10-02T00:00:00Z",
    },
  ];
  server.use(
    http.get(api(`/orgs/${ORG}/members`), () =>
      HttpResponse.json({ items: rows, pagination: { next_cursor: null, limit: 200 } }),
    ),
    http.patch(api(`/orgs/${ORG}/members/:userId`), async ({ params, request }) => {
      const { role } = (await request.json()) as { role: string };
      const m = rows.find((r) => r.user_id === params.userId);
      if (!m) return HttpResponse.json({ code: "NOT_FOUND" }, { status: 404 });
      if (m.role === "ketua" && role !== "ketua") {
        return HttpResponse.json(
          { code: "LAST_KETUA", detail: "Org wajib punya ketua.", status: 409 },
          { status: 409, headers: { "Content-Type": "application/problem+json" } },
        );
      }
      m.role = role;
      return HttpResponse.json(m);
    }),
    http.post(api(`/orgs/${ORG}/members`), async ({ request }) => {
      const { email, role } = (await request.json()) as { email: string; role: string };
      if (email === "belum@example.com") {
        return HttpResponse.json(
          { code: "USER_NOT_ELIGIBLE", detail: "x", status: 422 },
          { status: 422, headers: { "Content-Type": "application/problem+json" } },
        );
      }
      const m: Row = {
        org_id: ORG,
        user_id: "20000000-0000-4000-8000-000000000003",
        email,
        full_name: "Sekretaris Baru",
        role,
        added_by: KETUA_ID,
        added_at: "2026-10-03T00:00:00Z",
      };
      rows.push(m);
      return HttpResponse.json(m, { status: 201 });
    }),
  );
}

function setRole(role: string | undefined, isAdmin = false) {
  server.use(http.get(api("/me"), () => HttpResponse.json(me(role, isAdmin))));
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
}

beforeAll(async () => {
  await Promise.all([
    import("@/pages/panel/PanelLayout"),
    import("@/pages/panel/Members"),
    import("@/pages/panel/Audit"),
    import("@/pages/panel/Events"),
  ]);
}, 30_000);

beforeEach(() => {
  authStore.reset({ status: "authenticated", token: "token-uji", expiresAt: Date.now() + 600_000 });
  server.use(
    http.post(api(`/orgs/${ORG}/stream/ticket`), () =>
      HttpResponse.json({ code: "STREAM_UNAVAILABLE" }, { status: 503 }),
    ),
    http.get(api(`/orgs/${ORG}/events`), () =>
      HttpResponse.json({ items: [], pagination: { next_cursor: null, limit: 200 } }),
    ),
  );
  useMembersMock();
});

describe("peta izin peran (cermin docs/decisions/bl-60-rbac.md)", () => {
  const expected: Record<OrgAction, string[]> = {
    view: ["ketua", "bendahara", "sekretaris", "gerbang", "anggota"],
    manageEvent: ["ketua", "sekretaris"],
    announce: ["ketua", "sekretaris"],
    exportParticipants: ["ketua", "sekretaris"],
    finance: ["ketua", "bendahara"],
    paymentReview: ["ketua", "bendahara"],
    receipt: ["ketua", "bendahara"],
    gate: ["ketua", "gerbang"],
    walkin: ["ketua", "bendahara", "gerbang"],
    closeCancel: ["ketua"],
    viewAudit: ["ketua"],
    manageMembers: ["ketua"],
  };

  it("setiap tindakan sesuai matriks, admin boleh semua, tanpa peran tidak boleh apa pun", () => {
    for (const [action, roles] of Object.entries(expected) as [OrgAction, string[]][]) {
      expect([...permissions[action]]).toEqual(roles);
      for (const r of ORG_ROLES) expect(roleCan(r, action)).toBe(roles.includes(r));
      expect(roleCan("admin", action)).toBe(true);
      expect(roleCan(null, action)).toBe(false);
    }
  });

  it("teks peran yang diizinkan ditulis alami", () => {
    expect(allowedRolesText("viewAudit")).toBe("Ketua");
    expect(allowedRolesText("finance")).toBe("Ketua atau Bendahara");
    expect(allowedRolesText("walkin")).toBe("Ketua, Bendahara, atau Gerbang");
  });

  it("FORBIDDEN_ROLE memakai salinan baku, juga di problemText yang mengutamakan detail", () => {
    const err = new ApiError(403, { code: "FORBIDDEN_ROLE", detail: "detail server" });
    const copy =
      "Peran Anda di organisasi ini tidak mengizinkan tindakan ini. Hubungi ketua organisasi.";
    expect(errorMessage(err)).toBe(copy);
    expect(problemText(err)).toBe(copy);
  });
});

describe("navigasi panel per peran", () => {
  it("anggota: lencana peran, Anggota tampil, Audit dan Tinjauan pembayaran disembunyikan", async () => {
    setRole("anggota");
    renderPanel(`/panel/${ORG}/anggota`);
    expect(await screen.findByTestId("org-role-badge")).toHaveTextContent("Peran Anda: Anggota");
    const nav = screen.getByRole("navigation", { name: "Navigasi panel panitia" });
    expect(within(nav).getByRole("link", { name: /Anggota/ })).toHaveAttribute(
      "href",
      `/panel/${ORG}/anggota`,
    );
    expect(within(nav).queryByRole("link", { name: /Audit/ })).not.toBeInTheDocument();
    expect(
      within(nav).queryByRole("link", { name: /Tinjauan pembayaran/ }),
    ).not.toBeInTheDocument();
  });

  it("ketua dan admin melihat semua item navigasi", async () => {
    setRole("ketua");
    renderPanel(`/panel/${ORG}/anggota`);
    const nav = await screen.findByRole("navigation", { name: "Navigasi panel panitia" });
    expect(await within(nav).findByRole("link", { name: /Audit/ })).toBeInTheDocument();
    expect(within(nav).getByRole("link", { name: /Tinjauan pembayaran/ })).toBeInTheDocument();
  });

  it("bendahara membuka Audit lewat URL: keadaan tanpa akses, bukan galat fetch", async () => {
    setRole("bendahara");
    renderPanel(`/panel/${ORG}/audit`);
    expect(await screen.findByText("Peran Anda tidak memiliki akses")).toBeInTheDocument();
    expect(screen.getByText(/Halaman ini hanya untuk Ketua/)).toBeInTheDocument();
  });

  it("gerbang: tombol buat event disembunyikan dengan penjelasan", async () => {
    setRole("gerbang");
    renderPanel(`/panel/${ORG}/events`);
    expect(await screen.findByTestId("role-notice-manageEvent")).toHaveTextContent(
      "Membuat dan mengubah event hanya dapat dilakukan oleh Ketua atau Sekretaris. Peran Anda: Gerbang.",
    );
    expect(screen.queryByRole("button", { name: /Event baru|Buat event/ })).not.toBeInTheDocument();
  });

  it("keanggotaan tanpa field role (respons lama) diperlakukan sebagai ketua", async () => {
    setRole(undefined);
    renderPanel(`/panel/${ORG}/anggota`);
    expect(await screen.findByTestId("org-role-badge")).toHaveTextContent("Ketua");
  });
});

describe("halaman Anggota", () => {
  it("anggota hanya melihat: tanpa form tambah, tanpa pilihan peran, tanpa tombol keluarkan", async () => {
    setRole("anggota");
    renderPanel(`/panel/${ORG}/anggota`);
    expect(
      (await screen.findAllByText("Bendahara Contoh", {}, { timeout: 5000 })).length,
    ).toBeGreaterThan(0);
    expect(screen.queryByRole("heading", { name: "Tambah anggota" })).not.toBeInTheDocument();
    expect(screen.queryAllByRole("combobox")).toHaveLength(0);
    expect(screen.queryAllByRole("button", { name: /Keluarkan/ })).toHaveLength(0);
    expect(screen.getByTestId("role-notice-manageMembers")).toBeInTheDocument();
  });

  it("ketua menurunkan ketua terakhir: 409 LAST_KETUA ditampilkan dengan salinan jelas", async () => {
    setRole("ketua");
    renderPanel(`/panel/${ORG}/anggota`);
    const selects = await screen.findAllByRole(
      "combobox",
      { name: "Peran Panitia BEM Demo" },
      { timeout: 5000 },
    );
    fireEvent.change(selects[0] as HTMLElement, { target: { value: "anggota" } });
    expect(
      await screen.findByText(
        "Organisasi wajib punya minimal satu ketua. Jadikan anggota lain ketua dulu, lalu ulangi.",
      ),
    ).toBeInTheDocument();
  });

  it("ketua mengubah peran bendahara menjadi sekretaris", async () => {
    setRole("ketua");
    renderPanel(`/panel/${ORG}/anggota`);
    const selects = await screen.findAllByRole(
      "combobox",
      { name: "Peran Bendahara Contoh" },
      { timeout: 5000 },
    );
    fireEvent.change(selects[0] as HTMLElement, { target: { value: "sekretaris" } });
    await waitFor(() =>
      expect(rows.find((r) => r.user_id === BENDAHARA_ID)?.role).toBe("sekretaris"),
    );
  });

  it("ketua menambah anggota; email belum terverifikasi ditolak dengan salinan jelas", async () => {
    setRole("ketua");
    renderPanel(`/panel/${ORG}/anggota`);
    const email = await screen.findByLabelText("Email akun", {}, { timeout: 5000 });
    fireEvent.change(email, { target: { value: "belum@example.com" } });
    fireEvent.click(screen.getByRole("button", { name: "Tambahkan" }));
    expect(
      await screen.findByText(/Email ini belum terdaftar atau belum diverifikasi/),
    ).toBeInTheDocument();

    fireEvent.change(email, { target: { value: "sekretaris@example.com" } });
    fireEvent.change(screen.getByLabelText("Peran"), { target: { value: "sekretaris" } });
    fireEvent.click(screen.getByRole("button", { name: "Tambahkan" }));
    await waitFor(() =>
      expect(rows.find((r) => r.email === "sekretaris@example.com")?.role).toBe("sekretaris"),
    );
  });
});
