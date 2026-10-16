import "@testing-library/jest-dom/vitest";
import { cleanup } from "@testing-library/react";
import { afterAll, afterEach, beforeAll } from "vitest";
import { authStore } from "@/auth/store";
import { resetMockDb } from "@/mocks/handlers";
import { server } from "@/mocks/server";

beforeAll(() => {
  server.listen({ onUnhandledFrame: "error" });
});

// Vitest tanpa globals: cleanup DOM manual setelah tiap tes, lalu reset mock dan sesi.
afterEach(() => {
  cleanup();
  server.resetHandlers();
  resetMockDb();
  authStore.reset();
});

afterAll(() => {
  server.close();
});
