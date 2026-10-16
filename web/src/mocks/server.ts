import { setupServer } from "msw/node";
import { handlers } from "@/mocks/handlers";

/** Server MSW untuk Vitest (lihat src/test/setup.ts). */
export const server = setupServer(...handlers);
