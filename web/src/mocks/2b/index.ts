import type { HttpHandler } from "msw";
import { handlers as akun } from "@/mocks/2b/akun";
import { handlers as checkout } from "@/mocks/2b/checkout";
import { handlers as panelEvent } from "@/mocks/2b/panel-event";
import { handlers as panelKeuangan } from "@/mocks/2b/panel-keuangan";
import { handlers as panelPeserta } from "@/mocks/2b/panel-peserta";
import { handlers as pengumuman } from "@/mocks/2b/pengumuman";
import { handlers as publik } from "@/mocks/2b/publik";

/** Gabungan handler fase 2b; dipasang DI DEPAN handler dasar di mocks/handlers.ts. */
export const handlers2b: HttpHandler[] = [
  ...checkout,
  ...akun,
  ...publik,
  ...panelEvent,
  ...panelPeserta,
  ...panelKeuangan,
  ...pengumuman,
];
