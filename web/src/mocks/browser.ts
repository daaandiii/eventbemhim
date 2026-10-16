import { setupWorker } from "msw/browser";
import { handlers } from "@/mocks/handlers";

/** Mock API untuk `vite dev` tanpa backend (aktif bila VITE_MSW=on). */
export async function startMockWorker(): Promise<void> {
  const worker = setupWorker(...handlers);
  await worker.start({ onUnhandledFrame: "bypass", quiet: true });
}
