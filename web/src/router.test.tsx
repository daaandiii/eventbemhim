import { fireEvent, screen, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { authStore } from "@/auth/store";
import { t } from "@/copy/id";
import { renderApp } from "@/test/render";

// Chunk halaman masuk dibuat lambat (1,3 detik), lebih lama dari jendela ±1 detik RootLayout
// mencari h1 setelah ganti rute, untuk menguji pemindahan fokus saat halaman lazy tiba.
vi.mock("@/pages/auth/Login", async (importOriginal) => {
  await new Promise((resolve) => setTimeout(resolve, 1300));
  return importOriginal();
});

describe("rute lazy (BL-82)", () => {
  it("chunk lambat: fallback tampil, lalu fokus pindah ke h1 begitu halaman tiba", async () => {
    authStore.reset({ status: "anonymous" });
    renderApp("/");
    await screen.findByRole("heading", { level: 1, name: t("home.title") });
    fireEvent.click(screen.getByRole("link", { name: t("nav.login") }));
    expect(await screen.findByText(t("loading.page"))).toBeInTheDocument();
    const h1 = await screen.findByRole(
      "heading",
      { level: 1, name: t("auth.login.title") },
      { timeout: 4000 },
    );
    await waitFor(() => expect(h1).toHaveFocus());
    expect(document.title).toBe(`${t("auth.login.title")} | EventBEMHIM`);
    expect(screen.queryByText(t("loading.page"))).toBeNull();
  });

  it("muatan pertama halaman lazy tidak memindah fokus", async () => {
    authStore.reset({ status: "anonymous" });
    renderApp("/login");
    const h1 = await screen.findByRole(
      "heading",
      { level: 1, name: t("auth.login.title") },
      { timeout: 4000 },
    );
    expect(h1).not.toHaveFocus();
  });

  it.each([
    ["/register", t("auth.register.title")],
    ["/lupa-password", t("auth.forgot.title")],
    ["/reset-password", t("auth.reset.title")],
    ["/verifikasi-email", t("auth.verify.title")],
    ["/privasi", t("privacy.title")],
  ])("%s tetap merender h1 dan judul tab", async (path, title) => {
    authStore.reset({ status: "anonymous" });
    renderApp(path);
    expect(await screen.findByRole("heading", { level: 1, name: title })).toBeInTheDocument();
    expect(document.title).toBe(`${title} | EventBEMHIM`);
  });
});
