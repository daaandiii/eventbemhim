import { screen, waitFor } from "@testing-library/react";
import { HttpResponse, http } from "msw/http";
import { describe, expect, it } from "vitest";
import { authStore } from "@/auth/store";
import { t } from "@/copy/id";
import { pt } from "@/copy/panel";
import { db, resetMockDb } from "@/mocks/handlers";
import { server } from "@/mocks/server";
import { renderApp } from "@/test/render";

/** Tes integrasi akhir fase 2b: perbaikan benturan antarjalur. */

function login(patch: Partial<typeof db.me> = {}) {
  resetMockDb({ loggedIn: true });
  Object.assign(db.me, patch);
  authStore.reset({
    status: "authenticated",
    token: db.token,
    user: { ...db.me },
    expiresAt: Date.now() + 900_000,
  });
}

describe("gerbang persetujuan di /panel (BL-80)", () => {
  it("panitia yang belum menyetujui dialihkan ke /app/persetujuan dengan return_to panel", async () => {
    login({ privacy_consent_required: true, active_privacy_notice_version: "1.0" });
    const { router } = renderApp("/panel/org-1/events?tab=aktif");
    await waitFor(() => expect(router.state.location.pathname).toBe("/app/persetujuan"));
    expect(router.state.location.search).toBe(
      `?return_to=${encodeURIComponent("/panel/org-1/events?tab=aktif")}`,
    );
  });

  it("pemilih organisasi /panel juga terlindungi gerbang", async () => {
    login({ adult_confirmation_required: true });
    const { router } = renderApp("/panel");
    await waitFor(() => expect(router.state.location.pathname).toBe("/app/persetujuan"));
  });

  it("tanpa bendera persetujuan, /panel tidak dialihkan", async () => {
    login({ privacy_consent_required: false, adult_confirmation_required: false });
    const { router } = renderApp("/panel");
    await screen.findByRole("heading", { level: 1 });
    expect(router.state.location.pathname).toBe("/panel");
  });
});

describe("banner sandbox global", () => {
  it("tampil bila server melaporkan payment_mode=sandbox", async () => {
    resetMockDb();
    authStore.reset({ status: "anonymous" });
    server.use(
      http.get("*/api/v1/payments/mode", () => HttpResponse.json({ payment_mode: "sandbox" })),
    );
    renderApp("/");
    expect(await screen.findByText(t("banner.sandbox"))).toBeInTheDocument();
  });

  it("tidak tampil di mode produksi", async () => {
    resetMockDb();
    authStore.reset({ status: "anonymous" });
    server.use(
      http.get("*/api/v1/payments/mode", () => HttpResponse.json({ payment_mode: "production" })),
    );
    renderApp("/");
    await screen.findByRole("heading", { level: 1 });
    await new Promise((r) => setTimeout(r, 50));
    expect(screen.queryByText(t("banner.sandbox"))).not.toBeInTheDocument();
  });
});

describe("salinan refund konsisten", () => {
  it("label halaman refund panel sama di nav dan tautan pembatalan event", () => {
    expect(pt("nav.refunds")).toBe(t("nav.panel.refundCases"));
    expect(t("nav.panel.refunds")).toBe(t("nav.panel.refundCases"));
  });

  it("tidak ada salinan status yang menjanjikan dana pasti dikembalikan", () => {
    expect(t("status.refund.pending")).not.toMatch(/dikembalikan/i);
    expect(t("panel.attention.refunds", { n: 2 })).toBe("2 kasus refund menunggu keputusan");
  });
});
