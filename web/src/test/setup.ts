import "@testing-library/jest-dom/vitest";
import { cleanup } from "@testing-library/react";
import { afterEach } from "vitest";

// Vitest tanpa globals: cleanup DOM manual setelah tiap tes.
afterEach(() => {
  cleanup();
});
