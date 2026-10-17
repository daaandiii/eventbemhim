/// <reference types="vitest/config" />
import { fileURLToPath, URL } from "node:url";
import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { msw } from "msw/vite";
import { defineConfig, loadEnv, type Plugin } from "vite";

// Saat dev, /api dan /absensi diteruskan ke gateway lokal (compose, port 3017).
const gateway = "http://127.0.0.1:3017";

/** Domain publik bawaan untuk URL absolut di index.html (og:url, og:image). */
const DEFAULT_PUBLIC_BASE_URL = "https://bemhim.dandi.biz.id";

/**
 * VITE_PUBLIC_BASE_URL (variabel build, opsional) menimpa domain bawaan. Hanya http(s) absolut;
 * nilai lain menggagalkan build agar og:url tidak diam-diam salah. Tanpa garis miring penutup.
 */
function resolvePublicBaseUrl(raw: string | undefined): string {
  const value = raw?.trim();
  if (!value) return DEFAULT_PUBLIC_BASE_URL;
  let url: URL;
  try {
    url = new URL(value);
  } catch {
    throw new Error("VITE_PUBLIC_BASE_URL harus URL absolut, misalnya https://bemhim.dandi.biz.id");
  }
  if (url.protocol !== "https:" && url.protocol !== "http:") {
    throw new Error("VITE_PUBLIC_BASE_URL harus memakai http atau https");
  }
  return `${url.origin}${url.pathname}`.replace(/\/+$/, "");
}

/** Mengganti placeholder %PUBLIC_BASE_URL% di index.html (dev dan build). */
function publicBaseUrl(base: string): Plugin {
  return {
    name: "ebh-public-base-url",
    transformIndexHtml: {
      order: "pre",
      handler: (html) => html.replaceAll("%PUBLIC_BASE_URL%", base),
    },
  };
}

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

const root = fileURLToPath(new URL(".", import.meta.url));

export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, root, "VITE_");
  return {
    plugins: [
      react(),
      tailwindcss(),
      publicBaseUrl(resolvePublicBaseUrl(env.VITE_PUBLIC_BASE_URL)),
      preloadBodyFont(),
      mswDevWorker,
    ],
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
      rolldownOptions: {
        output: {
          // Tanpa grup ini Rolldown memecah modul yang dipakai bersama bundle awal dan chunk lazy
          // menjadi banyak chunk kecil yang tetap dimuat di awal; tiap berkas dikompres sendiri,
          // jadi total gzip awal naik sekitar 6 KiB (BL-82). Modul awal disatukan menjadi dua
          // chunk: vendor (node_modules, jarang berubah sehingga tetap ter-cache antar-deploy)
          // dan kode aplikasi di chunk entri. Chunk lazy tetap dibuat otomatis.
          codeSplitting: {
            groups: [
              { name: "vendor", test: /node_modules[\\/]/, tags: ["$initial"], priority: 2 },
              { name: "index", tags: ["$initial"], priority: 1 },
            ],
          },
        },
      },
    },
    test: {
      environment: "jsdom",
      setupFiles: ["./src/test/setup.ts"],
      include: ["src/**/*.test.{ts,tsx}"],
      restoreMocks: true,
    },
  };
});
