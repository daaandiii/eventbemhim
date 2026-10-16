import { HttpResponse, http } from "msw/http";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiError, errorMessage, requestJson } from "@/api/client";
import { googleLoginError } from "@/api/errors";
import { connectLive, type LiveSignal, participantKeysFor, streamUrl } from "@/api/sse";
import { authStore, bootstrapAuth } from "@/auth/store";
import { t } from "@/copy/id";
import { resetMockDb } from "@/mocks/handlers";
import { server } from "@/mocks/server";

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("pemetaan kode galat backend", () => {
  it("kode auth, payment, registration, admin memakai salinan Indonesia", () => {
    const cases: [number, string, string][] = [
      [401, "INVALID_CREDENTIALS", t("err.login")],
      [429, "LOGIN_THROTTLED", t("err.login.locked")],
      [403, "EMAIL_NOT_VERIFIED", t("err.login.unverified")],
      [429, "CODE_LOCKED", t("err.otp.tooMany")],
      [502, "PAYMENT_CREATE_FAILED", t("err.payment.createFailed")],
      [503, "PAYMENT_UNAVAILABLE", t("err.payment.down")],
      [409, "EVENT_FULL", t("err.reg.full")],
      [422, "NOTICE_OUTDATED", t("err.reg.notice")],
      [409, "ORG_EXISTS", t("err.admin.orgExists")],
      [503, "AUDIT_NOT_CONFIGURED", t("err.admin.auditKey")],
    ];
    for (const [status, code, expected] of cases) {
      expect(errorMessage(new ApiError(status, { code, detail: "detail server" }))).toBe(expected);
    }
  });

  it("kode detail-first memakai detail server (mis. sisa percobaan)", () => {
    const err = new ApiError(422, {
      code: "CODE_INVALID",
      detail: "Kode salah. Sisa 2 percobaan.",
    });
    expect(errorMessage(err)).toBe("Kode salah. Sisa 2 percobaan.");
    expect(errorMessage(new ApiError(422, { code: "CODE_INVALID" }))).toBe(
      t("err.otp.wrongGeneric"),
    );
  });

  it("kode tak dikenal: detail server, lalu pesan status; 5xx tanpa kode tetap generik", () => {
    expect(errorMessage(new ApiError(400, { code: "INVALID_LIMIT", detail: "Limit salah." }))).toBe(
      "Limit salah.",
    );
    expect(errorMessage(new ApiError(500, { detail: "stack trace" }))).toBe(t("err.500"));
    expect(errorMessage(new ApiError(429, { code: "RATE_LIMITED", retry_after_minutes: 3 }))).toBe(
      t("err.429", { n: 3 }),
    );
  });

  it("galat Google di /login?error= dari backend", () => {
    expect(googleLoginError("google_cancelled")).toBe("err.google.cancelled");
    expect(googleLoginError("google_email_unverified")).toBe("err.google.unverified");
    expect(googleLoginError("google_link_requires_password")).toBe("err.google.needPassword");
    expect(googleLoginError("google_other_account")).toBe("err.google.otherAccount");
    expect(googleLoginError("account_unavailable")).toBe("err.google.accountUnavailable");
    expect(googleLoginError("google_state")).toBe("err.google.failed");
    expect(googleLoginError("acak")).toBe("err.google.failed");
  });
});

describe("requestJson", () => {
  it("mengirim Bearer dan query, melempar ApiError berkode", async () => {
    authStore.reset({
      status: "authenticated",
      token: "tok-1",
      user: null,
      expiresAt: Date.now() + 60_000,
    });
    let seen = "";
    server.use(
      http.get("*/api/v1/contoh", ({ request }) => {
        seen = `${request.headers.get("Authorization")} ${new URL(request.url).search}`;
        return HttpResponse.json(
          { code: "ORG_EXISTS", detail: "x", status: 409 },
          { status: 409, headers: { "Content-Type": "application/problem+json" } },
        );
      }),
    );
    await expect(
      requestJson("/api/v1/contoh", { query: { q: "a b", kosong: "" } }),
    ).rejects.toMatchObject({
      status: 409,
      code: "ORG_EXISTS",
    });
    expect(seen).toBe("Bearer tok-1 ?q=a+b");
  });
});

describe("sesi setelah callback Google", () => {
  it("bootstrap memanggil /auth/refresh (cookie dari callback) lalu sesi aktif", async () => {
    resetMockDb({ loggedIn: true });
    let refreshed = 0;
    server.events.on("request:start", ({ request }) => {
      if (new URL(request.url).pathname === "/api/v1/auth/refresh") refreshed += 1;
    });
    const token = await bootstrapAuth();
    expect(token).toBeTruthy();
    expect(refreshed).toBe(1);
    expect(authStore.getState().status).toBe("authenticated");
    server.events.removeAllListeners();
  });
});

describe("klien SSE", () => {
  it("URL stream hanya path relatif yang dipercaya", () => {
    expect(streamUrl({ ticket: "abc", expires_at: "", url: "/api/v1/stream?ticket=abc" })).toBe(
      "/api/v1/stream?ticket=abc",
    );
    expect(streamUrl({ ticket: "a b", expires_at: "", url: "https://jahat.example/x" })).toBe(
      "/api/v1/stream?ticket=a%20b",
    );
  });

  it("kunci query per tipe sinyal", () => {
    const sig = (type: string): LiveSignal => ({ type, id: "1", v: 1 });
    expect(participantKeysFor(sig("certificate.issued"))).toContainEqual(["me", "certificates"]);
    expect(participantKeysFor(sig("ticket.issued"))).toContainEqual(["me", "tickets"]);
    expect(participantKeysFor(sig("payment.expired"))).toEqual([["me"]]);
  });

  it("POST tiket lalu EventSource; sinyal invalidate diteruskan, galat memutus sambungan", async () => {
    authStore.reset({
      status: "authenticated",
      token: "tok",
      user: null,
      expiresAt: Date.now() + 60_000,
    });
    server.use(
      http.post("*/api/v1/stream/ticket", () =>
        HttpResponse.json(
          { ticket: "tik", expires_at: new Date().toISOString(), url: "/api/v1/stream?ticket=tik" },
          { status: 201 },
        ),
      ),
    );
    const instances: FakeEventSource[] = [];
    class FakeEventSource {
      url: string;
      closed = false;
      listeners = new Map<string, ((ev: { data?: string }) => void)[]>();
      constructor(url: string) {
        this.url = url;
        instances.push(this);
      }
      addEventListener(name: string, fn: (ev: { data?: string }) => void) {
        this.listeners.set(name, [...(this.listeners.get(name) ?? []), fn]);
      }
      emit(name: string, data?: string) {
        for (const fn of this.listeners.get(name) ?? []) fn({ data });
      }
      close() {
        this.closed = true;
      }
    }
    vi.stubGlobal("EventSource", FakeEventSource);
    const signals: LiveSignal[] = [];
    const statuses: boolean[] = [];
    const stop = connectLive({
      onSignal: (s) => signals.push(s),
      onStatus: (s) => statuses.push(s),
      maxAttempts: 0,
    });
    await vi.waitFor(() => expect(instances).toHaveLength(1));
    const es = instances[0] as FakeEventSource;
    expect(es.url).toBe("/api/v1/stream?ticket=tik");
    es.emit("open");
    es.emit("invalidate", JSON.stringify({ type: "ticket.issued", id: "t1", v: 5 }));
    expect(signals).toEqual([{ type: "ticket.issued", id: "t1", v: 5 }]);
    es.emit("error");
    expect(es.closed).toBe(true);
    expect(statuses).toEqual([true, false]);
    stop();
  });
});

describe("sertifikat: bentuk respons lama tanpa field event", () => {
  it("certificateEvent memakai event_title/event_starts_at bila event tidak ada", async () => {
    const { certificateEvent } = await import("@/pages/app/Sertifikat");
    const flat = {
      id: "c1",
      serial: "S-1",
      verify_code: "ABCD1234",
      verify_url: "/verify/ABCD1234",
      issued_at: "2026-10-17T00:00:00Z",
      event_id: "e1",
      event_title: "Seminar Contoh",
      event_starts_at: "2026-10-16T02:00:00Z",
    } as unknown as Parameters<typeof certificateEvent>[0];
    expect(certificateEvent(flat)).toEqual({
      slug: "e1",
      title: "Seminar Contoh",
      starts_at: "2026-10-16T02:00:00Z",
    });
  });
});

describe("pelengkap tampilan pembayaran", () => {
  it("instruksi dari respons POST dipakai bila payment registrasi tidak membawanya", async () => {
    const { paymentDisplay, rememberPaymentExtras } = await import(
      "@/features/checkout/paymentExtras"
    );
    const payment = { id: "pay-1", method: "BRIVA" } as unknown as Parameters<
      typeof paymentDisplay
    >[0];
    expect(paymentDisplay(payment)).toEqual({ instructions: [], methodName: "BRIVA" });
    rememberPaymentExtras("pay-1", {
      instructions: [{ title: "ATM BRI", steps: ["Masukkan kartu"] }],
      method_name: "BRI Virtual Account",
    });
    expect(paymentDisplay(payment)).toEqual({
      instructions: [{ title: "ATM BRI", steps: ["Masukkan kartu"] }],
      methodName: "BRI Virtual Account",
    });
    sessionStorage.clear();
  });
});

describe("langkah Tripay sebagai teks", () => {
  it("tag HTML dibuang dan entitas didekode", async () => {
    const { plainStep } = await import("@/features/checkout/paymentExtras");
    expect(plainStep("Pilih menu <b>BRIVA</b> &amp; masukkan <b>kode</b>")).toBe(
      "Pilih menu BRIVA & masukkan kode",
    );
    expect(plainStep("<script>alert(1)</script>Teks")).toBe("alert(1)Teks");
  });
});
