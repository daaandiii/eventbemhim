/// <reference types="vitest/config" />
import { fileURLToPath, URL } from "node:url";
import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { msw } from "msw/vite";
import { defineConfig, type Plugin } from "vite";

// Saat dev, /api dan /absensi diteruskan ke gateway lokal (compose, port 3017).
const gateway = "http://127.0.0.1:3017";

/**
 * Preload hanya font isi Plus Jakarta Sans 400 latin (arah desain B, MASTER §3). Nama berkas
 * berhash baru diketahui setelah bundle jadi, jadi tag disisipkan di transformIndexHtml tahap build.
 */
function preloadBodyFont(): Plugin {
  return {
    name: "ebh-preload-body-font",
    apply: "build",
    transformIndexHtml: {
      order: "post",
      handler(_html, ctx) {
        const asset = Object.values(ctx.bundle ?? {}).find(
          (file) =>
            file.type === "asset" &&
            /plus-jakarta-sans-latin-400-normal[^/]*\.woff2$/.test(file.fileName),
        );
        if (!asset) return [];
        return [
          {
            tag: "link",
            attrs: {
              rel: "preload",
              as: "font",
              type: "font/woff2",
              href: `/${asset.fileName}`,
              crossorigin: "",
            },
            injectTo: "head-prepend",
          },
        ];
      },
    },
  };
}

// Worker MSW hanya disajikan saat `vite dev` (aktif bila VITE_MSW=on); tidak ikut build produksi.
const mswDevWorker: Plugin = { ...msw({ mode: "worker-only" }), apply: "serve" };

export default defineConfig({
  plugins: [react(), tailwindcss(), preloadBodyFont(), mswDevWorker],
  resolve: {
    alias: {
      "@": fileURLToPath(new URL("./src", import.meta.url)),
    },
  },
  server: {
    port: 5173,
    strictPort: true,
    proxy: {
      "/api": { target: gateway, changeOrigin: false },
      "/absensi": { target: gateway, changeOrigin: false },
    },
  },
  build: {
    sourcemap: false,
    assetsDir: "assets",
  },
  test: {
    environment: "jsdom",
    setupFiles: ["./src/test/setup.ts"],
    include: ["src/**/*.test.{ts,tsx}"],
    restoreMocks: true,
  },
});
