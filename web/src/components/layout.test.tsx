import { act, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { HttpResponse, http } from "msw/http";
import { describe, expect, it } from "vitest";
import { authStore } from "@/auth/store";
import { makeMe } from "@/mocks/data";
import { server } from "@/mocks/server";
import { renderApp } from "@/test/render";

/*
 * Kerangka global (RootLayout): menu ringkas header di HP dan tautan footer.
 */

function loginWithPanel() {
  authStore.reset({
    status: "authenticated",
    token: "token-uji",
    user: {
      ...makeMe(),
      memberships: [
        {
          org_id: "11111111-1111-4111-8111-111111111111",
          org_slug: "bem-unipi",
          org_name: "BEM UNIPI",
          role: "ketua",
          added_at: "2026-10-01T00:00:00Z",
        },
      ],
    },
    expiresAt: Date.now() + 600_000,
  });
}

async function openMenu() {
  const summary = await screen.findByLabelText("Menu lainnya");
  const details = summary.closest("details") as HTMLDetailsElement;
  expect(summary).toHaveAttribute("aria-expanded", "false");
  fireEvent.click(summary);
  await waitFor(() => expect(summary).toHaveAttribute("aria-expanded", "true"));
  expect(details.open).toBe(true);
  return { summary, details };
}

describe("kerangka global", () => {
  it("menu HP: aria-expanded akurat, Escape menutup dan mengembalikan fokus ke tombol menu", async () => {
    loginWithPanel();
    renderApp("/events");
    const { summary, details } = await openMenu();
    const panelLink = within(details).getByRole("link", { name: "Panel panitia" });
    panelLink.focus();
    expect(panelLink).toHaveFocus();
    fireEvent.keyDown(panelLink, { key: "Escape" });
    await waitFor(() => expect(summary).toHaveAttribute("aria-expanded", "false"));
    expect(details.open).toBe(false);
    expect(summary).toHaveFocus();
  });

  it("menu HP tertutup saat pindah rute dan saat ketuk di luar menu", async () => {
    loginWithPanel();
    const { router } = renderApp("/events");
    const { summary, details } = await openMenu();
    await act(() => router.navigate("/privasi"));
    await waitFor(() => expect(summary).toHaveAttribute("aria-expanded", "false"));
    expect(details.open).toBe(false);

    fireEvent.click(summary);
    await waitFor(() => expect(summary).toHaveAttribute("aria-expanded", "true"));
    fireEvent.pointerDown(document.body);
    await waitFor(() => expect(summary).toHaveAttribute("aria-expanded", "false"));
    expect(details.open).toBe(false);
  });

  it("memilih item menu menutup menu", async () => {
    loginWithPanel();
    // Area panel membaca /me; jawab dengan pengguna yang sama agar sesi tidak berakhir saat pindah.
    server.use(http.get("*/api/v1/me", () => HttpResponse.json(authStore.getState().user)));
    const { router } = renderApp("/events");
    const { summary, details } = await openMenu();
    fireEvent.click(within(details).getByRole("link", { name: "Panel panitia" }));
    expect(details.open).toBe(false);
    await waitFor(() => expect(summary).toHaveAttribute("aria-expanded", "false"));
    expect(router.state.location.pathname).not.toBe("/events");
  });

  it("footer memuat Syarat & Ketentuan dan Kebijakan Refund tepat setelah Privasi", async () => {
    renderApp("/privasi");
    const footer = await screen.findByRole("contentinfo");
    expect(within(footer).getByRole("link", { name: "Syarat & Ketentuan" })).toHaveAttribute(
      "href",
      "/syarat",
    );
    expect(within(footer).getByRole("link", { name: "Kebijakan Refund" })).toHaveAttribute(
      "href",
      "/kebijakan-refund",
    );
    const names = within(footer)
      .getAllByRole("link")
      .map((link) => link.textContent);
    expect(names).toEqual([
      "Privasi",
      "Syarat & Ketentuan",
      "Kebijakan Refund",
      "Tentang prototipe",
    ]);
  });
});
