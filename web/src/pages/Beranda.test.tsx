import { render, screen } from "@testing-library/react";
import { createMemoryRouter, RouterProvider } from "react-router";
import { describe, expect, it } from "vitest";
import { SANDBOX_BANNER_TEXT } from "@/components/SandboxBanner";
import { routes } from "@/router";

function renderAt(path: string) {
  const router = createMemoryRouter(routes, { initialEntries: [path] });
  return render(<RouterProvider router={router} />);
}

describe("Beranda", () => {
  it("menampilkan hero, banner prototipe, dan logo UNIPI", async () => {
    renderAt("/");

    expect(
      await screen.findByRole("heading", { level: 1, name: "EventBEMHIM" }),
    ).toBeInTheDocument();
    expect(screen.getByText(SANDBOX_BANNER_TEXT)).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Lihat event" })).toHaveAttribute("href", "/events");
    expect(screen.getAllByAltText("Logo UNIPI").length).toBeGreaterThanOrEqual(2);
    expect(document.title).toBe("EventBEMHIM");
  });

  it("menampilkan halaman 404 untuk alamat yang tidak dikenal", async () => {
    renderAt("/tidak-ada");

    expect(
      await screen.findByRole("heading", { level: 1, name: "Halaman tidak ditemukan" }),
    ).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Kembali ke beranda" })).toHaveAttribute("href", "/");
  });
});
