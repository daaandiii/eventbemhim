import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { createBrowserRouter, RouterProvider } from "react-router";
import { bootstrapAuth } from "@/auth/store";
import { routes } from "@/router";
import "@/index.css";

const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 30_000,
      retry: 1,
      refetchOnWindowFocus: false,
    },
  },
});

async function start(): Promise<void> {
  // Mock API hanya di `vite dev` dengan VITE_MSW=on; cabang ini hilang dari build produksi.
  if (import.meta.env.DEV && import.meta.env.VITE_MSW === "on") {
    const { startMockWorker } = await import("@/mocks/browser");
    await startMockWorker();
  }
  // Pulihkan sesi dari cookie refresh tanpa menahan render pertama.
  void bootstrapAuth();

  const router = createBrowserRouter(routes);
  const rootElement = document.getElementById("root");
  if (!rootElement) {
    throw new Error("Elemen #root tidak ditemukan");
  }
  createRoot(rootElement).render(
    <StrictMode>
      <QueryClientProvider client={queryClient}>
        <RouterProvider router={router} />
      </QueryClientProvider>
    </StrictMode>,
  );
}

void start();
