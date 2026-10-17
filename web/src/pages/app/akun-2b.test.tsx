import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { HttpResponse, http } from "msw/http";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiError } from "@/api/client";
import { authStore } from "@/auth/store";
import {
  chromeIntentUrl,
  InAppBrowserNotice,
  inAppPlatform,
  isInAppBrowser,
} from "@/components/GoogleButton";
import { focusHashTarget } from "@/components/RootLayout";
import { akunMock, resetAkunMock } from "@/mocks/2b/akun";
import { db, resetMockDb } from "@/mocks/handlers";
import { server } from "@/mocks/server";
import { activityIcon, activityTitle } from "@/pages/app/Aktivitas";
import { needsConsent } from "@/pages/app/AppLayout";
import { consentGateHref, safeReturnTo } from "@/pages/auth/returnTo";
import { authErrorMessage, compactSize, parseRetryAfter } from "@/pages/auth/turnstile";
import { renderApp } from "@/test/render";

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

function problem(status: number, code: string, detail: string, headers: HeadersInit = {}) {
  return HttpResponse.json(
    { type: "about:blank", title: code, status, code, detail, request_id: "req-test" },
    { status, headers: { "Content-Type": "application/problem+json", ...headers } },
  );
}

afterEach(() => {
  resetAkunMock();
  delete window.turnstile;
});

describe("safeReturnTo (gerbang persetujuan)", () => {
  it.each([
    ["/app/tiket", "/app/tiket"],
    ["/events/seminar?x=1", "/events/seminar?x=1"],
    ["/panel/org-1/events", "/panel/org-1/events"],
    ["/app", "/app"],
    [null, "/app"],
    ["", "/app"],
    ["//evil.example", "/app"],
    ["/app//evil.example", "/app"],
    ["/app\\evil", "/app"],
    ["/app/\u0000x", "/app"],
    ["/app/\nx", "/app"],
    ["https://evil.example/app", "/app"],
    ["/admin", "/app"],
    ["/application", "/app"],
    ["/app/persetujuan", "/app"],
    ["/app/persetujuan?return_to=%2Fapp", "/app"],
    [`/app/${"a".repeat(520)}`, "/app"],
  ])("%j -> %s", (raw, expected) => {
    expect(safeReturnTo(raw)).toBe(expected);
  });

  it("consentGateHref menyandikan return_to dan membuang tujuan tidak sah", () => {
    expect(consentGateHref("/app/tiket?x=1")).toBe(
      "/app/persetujuan?return_to=%2Fapp%2Ftiket%3Fx%3D1",
    );
    expect(consentGateHref("//evil")).toBe("/app/persetujuan");
  });

  it("needsConsent membaca dua bendera Me", () => {
    expect(needsConsent(null)).toBe(false);
    expect(needsConsent({ privacy_consent_required: true })).toBe(true);
    expect(needsConsent({ adult_confirmation_required: true })).toBe(true);
    expect(needsConsent({ privacy_consent_required: false })).toBe(false);
  });
});

describe("gerbang persetujuan /app/persetujuan", () => {
  it("mengalihkan /app ke halaman persetujuan lalu kembali ke return_to setelah setuju", async () => {
    login({ privacy_consent_required: true, active_privacy_notice_version: "1.0" });
    let sent: unknown;
    server.events.on("request:start", async ({ request }) => {
      if (request.method === "POST" && request.url.endsWith("/api/v1/me/consents")) {
        sent = await request.clone().json();
      }
    });
    const { router } = renderApp("/app/tiket");
    expect(
      await screen.findByRole("heading", { level: 1, name: "Persetujuan privasi" }),
    ).toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/app/persetujuan");
    expect(router.state.location.search).toBe("?return_to=%2Fapp%2Ftiket");
    expect(
      screen.getByRole("link", { name: "Baca Pemberitahuan Privasi lengkap" }),
    ).toHaveAttribute("href", "/privasi");
    // Usia tidak diminta bila adult_confirmation_required false.
    expect(screen.queryByLabelText(/18 tahun/)).not.toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "Setujui dan lanjutkan" }));
    expect(
      await screen.findByText("Centang persetujuan pemrosesan data untuk melanjutkan."),
    ).toBeInTheDocument();

    fireEvent.click(screen.getByLabelText("Saya menyetujui Pemberitahuan Privasi versi 1.0."));
    fireEvent.click(screen.getByRole("button", { name: "Setujui dan lanjutkan" }));
    await waitFor(() => expect(router.state.location.pathname).toBe("/app/tiket"));
    expect(sent).toMatchObject({ privacy_notice_version: "1.0" });
    expect(authStore.getState().user?.privacy_consent_required).toBe(false);
    server.events.removeAllListeners();
  });

  it("konfirmasi usia wajib bila diminta", async () => {
    login({
      privacy_consent_required: true,
      adult_confirmation_required: true,
      active_privacy_notice_version: "1.0",
    });
    renderApp("/app/persetujuan?return_to=%2Fapp");
    fireEvent.click(
      await screen.findByLabelText("Saya menyetujui Pemberitahuan Privasi versi 1.0."),
    );
    fireEvent.click(screen.getByRole("button", { name: "Setujui dan lanjutkan" }));
    expect(
      await screen.findByText("Konfirmasi usia diperlukan untuk melanjutkan."),
    ).toBeInTheDocument();
    fireEvent.click(screen.getByLabelText(/18 tahun atau lebih/));
    fireEvent.click(screen.getByRole("button", { name: "Setujui dan lanjutkan" }));
    await waitFor(() => expect(db.me.adult_confirmation_required).toBe(false));
  });

  it("NOTICE_OUTDATED memuat ulang versi dan meminta persetujuan ulang", async () => {
    login({ privacy_consent_required: true, active_privacy_notice_version: "1.0" });
    server.use(
      http.post(
        "*/api/v1/me/consents",
        () => {
          akunMock.activeNotice = "1.1";
          db.me.active_privacy_notice_version = "1.1";
          return problem(422, "NOTICE_OUTDATED", "Pemberitahuan privasi telah diperbarui.");
        },
        { once: true },
      ),
    );
    renderApp("/app/persetujuan");
    fireEvent.click(
      await screen.findByLabelText("Saya menyetujui Pemberitahuan Privasi versi 1.0."),
    );
    fireEvent.click(screen.getByRole("button", { name: "Setujui dan lanjutkan" }));
    expect(await screen.findByText(/diperbarui ke versi 1\.1/)).toBeInTheDocument();
    const box = screen.getByLabelText("Saya menyetujui Pemberitahuan Privasi versi 1.1.");
    expect(box).not.toBeChecked();
  });

  it("return_to tidak sah jatuh ke /app", async () => {
    login({ privacy_consent_required: true, active_privacy_notice_version: "1.0" });
    const { router } = renderApp("/app/persetujuan?return_to=%2F%2Fevil.example");
    fireEvent.click(
      await screen.findByLabelText("Saya menyetujui Pemberitahuan Privasi versi 1.0."),
    );
    fireEvent.click(screen.getByRole("button", { name: "Setujui dan lanjutkan" }));
    await waitFor(() => expect(router.state.location.pathname).toBe("/app"));
  });

  it("Profil tetap terbuka saat persetujuan diminta (keluar dan hapus akun)", async () => {
    login({ privacy_consent_required: true, active_privacy_notice_version: "1.0" });
    const { router } = renderApp("/app/profil");
    expect(await screen.findByRole("heading", { level: 1, name: "Profil" })).toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/app/profil");
    expect(await screen.findByRole("link", { name: "Persetujuan privasi" })).toHaveAttribute(
      "href",
      "/app/persetujuan?return_to=%2Fapp",
    );
  });

  it("tanpa bendera: halaman persetujuan menampilkan status tercatat", async () => {
    login();
    renderApp("/app/persetujuan");
    expect(await screen.findByText("Persetujuan privasi Anda sudah tercatat.")).toBeInTheDocument();
  });
});

describe("Turnstile dan RATE_LIMITED", () => {
  function fakeTurnstile() {
    const api = {
      callback: undefined as ((token: string) => void) | undefined,
      render: vi.fn((_el: HTMLElement, opts: { callback?: (token: string) => void }) => {
        api.callback = opts.callback;
        return "w1";
      }),
      reset: vi.fn(),
      remove: vi.fn(),
    };
    window.turnstile = api;
    return api;
  }

  async function fillRegister() {
    fireEvent.change(await screen.findByLabelText("Nama lengkap"), {
      target: { value: "Rani Contoh" },
    });
    fireEvent.change(screen.getByLabelText("Email"), { target: { value: "rani@example.com" } });
    fireEvent.change(screen.getByLabelText(/^Kata sandi/), {
      target: { value: "rahasia-panjang-1" },
    });
    fireEvent.click(screen.getByLabelText(/Saya menyetujui pemrosesan data pribadi/));
    fireEvent.click(screen.getByLabelText(/18 tahun atau lebih/));
  }

  it("Register: widget wajib, token terkirim, TURNSTILE_FAILED mereset widget", async () => {
    akunMock.authConfig = { turnstile_site_key: "site-key-uji", google_enabled: true };
    const ts = fakeTurnstile();
    const bodies: Record<string, unknown>[] = [];
    server.use(
      http.post("*/api/v1/auth/register", async ({ request }) => {
        bodies.push((await request.json()) as Record<string, unknown>);
        return problem(
          400,
          "TURNSTILE_FAILED",
          "Verifikasi keamanan gagal atau sudah kedaluwarsa.",
        );
      }),
    );
    renderApp("/register");
    await fillRegister();
    await waitFor(() => expect(ts.render).toHaveBeenCalled());
    expect(ts.render.mock.calls[0]?.[1]).toMatchObject({ sitekey: "site-key-uji" });

    fireEvent.click(screen.getByRole("button", { name: "Buat akun" }));
    expect(
      (await screen.findAllByText("Selesaikan verifikasi keamanan dulu.")).length,
    ).toBeGreaterThan(0);
    expect(bodies).toHaveLength(0);

    act(() => ts.callback?.("token-uji"));
    fireEvent.click(screen.getByRole("button", { name: "Buat akun" }));
    expect(
      await screen.findByText("Verifikasi keamanan gagal atau sudah kedaluwarsa."),
    ).toBeInTheDocument();
    expect(bodies[0]).toMatchObject({ turnstile_token: "token-uji" });
    expect(ts.reset).toHaveBeenCalledWith("w1");
  });

  it("compactSize: wadah di bawah 300px memakai compact (layar 320px)", () => {
    expect(compactSize(240)).toBe("compact");
    expect(compactSize(300)).toBe("flexible");
    expect(compactSize(420)).toBe("flexible");
    expect(compactSize(0)).toBe("flexible");
  });

  it("Lupa password di wadah sempit: widget dirender compact dan tinggi tidak terpotong", async () => {
    akunMock.authConfig = { turnstile_site_key: "site-key-uji", google_enabled: true };
    const ts = fakeTurnstile();
    const spy = vi.spyOn(HTMLElement.prototype, "clientWidth", "get").mockReturnValue(240);
    try {
      renderApp("/lupa-password");
      await waitFor(() => expect(ts.render).toHaveBeenCalled());
      expect(ts.render.mock.calls[0]?.[1]).toMatchObject({ size: "compact" });
      await waitFor(() => expect(screen.getByTestId("turnstile")).toHaveClass("min-h-[140px]"));
    } finally {
      spy.mockRestore();
    }
  });

  it("Register tanpa site key: tanpa widget dan tanpa turnstile_token", async () => {
    const bodies: Record<string, unknown>[] = [];
    server.use(
      http.post("*/api/v1/auth/register", async ({ request }) => {
        bodies.push((await request.json()) as Record<string, unknown>);
        return HttpResponse.json({ status: "accepted" }, { status: 202 });
      }),
    );
    const { router } = renderApp("/register");
    await fillRegister();
    expect(screen.queryByTestId("turnstile")).not.toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Buat akun" }));
    await waitFor(() => expect(router.state.location.pathname).toBe("/verifikasi-email"));
    expect(bodies[0]).not.toHaveProperty("turnstile_token");
  });

  it("Lupa password: 429 RATE_LIMITED menampilkan sisa menit dan mengunci tombol", async () => {
    server.use(
      http.post("*/api/v1/auth/forgot-password", () =>
        problem(429, "RATE_LIMITED", "Terlalu banyak permintaan.", { "Retry-After": "1740" }),
      ),
    );
    renderApp("/lupa-password");
    fireEvent.change(await screen.findByLabelText("Email"), {
      target: { value: "rani@example.com" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Kirim kode" }));
    expect(
      await screen.findByText(
        "Terlalu banyak permintaan dari jaringan Anda. Coba lagi dalam 29 menit.",
      ),
    ).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Coba lagi dalam 29 menit" })).toBeDisabled();
  });

  it("Login: google_enabled=false menyembunyikan tombol Google", async () => {
    akunMock.authConfig = { turnstile_site_key: null, google_enabled: false };
    renderApp("/login");
    expect(await screen.findByLabelText("Email")).toBeInTheDocument();
    await waitFor(() =>
      expect(screen.queryByText("Lanjutkan dengan Google")).not.toBeInTheDocument(),
    );
  });

  it("parseRetryAfter: detik, tanggal HTTP, batas 3600, nilai buruk", () => {
    expect(parseRetryAfter("120")).toBe(120);
    expect(parseRetryAfter("99999")).toBe(3600);
    expect(parseRetryAfter(null)).toBeNull();
    expect(parseRetryAfter("abc")).toBeNull();
    const now = Date.parse("2026-10-17T03:00:00Z");
    expect(parseRetryAfter("Sat, 17 Oct 2026 03:10:00 GMT", now)).toBe(600);
  });

  it("authErrorMessage membulatkan menit ke atas", () => {
    const err = new ApiError(429, { code: "RATE_LIMITED", retry_after_seconds: 61 });
    expect(authErrorMessage(err)).toContain("2 menit");
  });
});

describe("in-app browser (BL-71)", () => {
  const androidWebView =
    "Mozilla/5.0 (Linux; Android 14; Pixel 8; wv) AppleWebKit/537.36 (KHTML, like Gecko) Version/4.0 Chrome/140.0 Mobile Safari/537.36";

  it("mengenali Android WebView generik lewat '; wv)'", () => {
    expect(isInAppBrowser(androidWebView)).toBe(true);
    expect(
      isInAppBrowser(
        "Mozilla/5.0 (Linux; Android 14; Pixel 8) AppleWebKit/537.36 Chrome/140.0 Mobile Safari/537.36",
      ),
    ).toBe(false);
  });

  it("platform dan URL intent Chrome", () => {
    expect(inAppPlatform(androidWebView)).toBe("android");
    expect(inAppPlatform("Mozilla/5.0 (iPhone; CPU iPhone OS 18_0) Instagram")).toBe("ios");
    expect(inAppPlatform("Mozilla/5.0 (X11; Linux)")).toBe("other");
    expect(chromeIntentUrl("https://bemhim.example/login?next=%2Fapp")).toBe(
      "intent://bemhim.example/login?next=%2Fapp#Intent;scheme=https;package=com.android.chrome;S.browser_fallback_url=https%3A%2F%2Fbemhim.example%2Flogin%3Fnext%3D%252Fapp;end",
    );
  });

  it("Android: tombol Buka di Chrome; iOS: hanya salin tautan", () => {
    const { unmount } = render(
      <InAppBrowserNotice ua={androidWebView} href="https://bemhim.example/login" />,
    );
    expect(screen.getByRole("link", { name: "Buka di Chrome" })).toHaveAttribute(
      "href",
      expect.stringMatching(/^intent:\/\/bemhim\.example\/login#Intent;/),
    );
    expect(screen.getByRole("button", { name: "Salin tautan" })).toBeInTheDocument();
    unmount();
    render(
      <InAppBrowserNotice
        context="link"
        ua="Mozilla/5.0 (iPhone) Instagram 300.0"
        href="https://bemhim.example/app/profil"
      />,
    );
    expect(screen.queryByRole("link", { name: "Buka di Chrome" })).not.toBeInTheDocument();
    expect(screen.getByText(/Menautkan akun Google/)).toHaveTextContent("tempel di Safari");
  });
});

describe("tautan ber-hash dan aktivitas refund", () => {
  it("focusHashTarget memfokus target hash (tabindex -1 bila perlu)", () => {
    const section = document.createElement("section");
    section.id = "prototipe";
    document.body.appendChild(section);
    expect(focusHashTarget("#prototipe")).toBe(true);
    expect(document.activeElement).toBe(section);
    expect(section.getAttribute("tabindex")).toBe("-1");
    expect(focusHashTarget("#tidak-ada")).toBe(false);
    expect(focusHashTarget("")).toBe(false);
    section.remove();
  });

  it("navigasi ke /privasi#prototipe memfokus bagian prototipe, bukan h1", async () => {
    const { router } = renderApp("/events");
    await screen.findByRole("heading", { level: 1 });
    await router.navigate("/privasi#prototipe");
    await waitFor(() => expect(document.activeElement?.id).toBe("prototipe"), { timeout: 3000 });
  });

  it("aksi refund.* tampil dengan judul dan ikon wajar", () => {
    expect(activityTitle({ action: "refund.declined", title: "Aktivitas tercatat" })).toBe(
      "Panitia memutuskan dana tidak dikembalikan",
    );
    expect(
      activityTitle({ action: "refund.created", title: "Kasus pengembalian dana dicatat" }),
    ).toBe("Kasus pengembalian dana dicatat");
    expect(activityTitle({ action: "aksi.baru", title: "" })).toBe("Aktivitas tercatat");
    expect(activityIcon("refund.declined")).not.toBe(activityIcon("refund.completed"));
    expect(activityIcon("refund.created")).toBe(activityIcon("refund.completed"));
  });
});
