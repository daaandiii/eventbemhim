import { useEffect } from "react";
import { APP_NAME } from "@/copy/id";

export { APP_NAME };

/**
 * Memperbarui document.title (MASTER §13): "{judul halaman} | {APP_NAME}", beranda APP_NAME.
 * Pipa hanya dipakai di judul tab, tidak di UI.
 */
export function usePageTitle(title?: string): void {
  useEffect(() => {
    document.title = title ? `${title} | ${APP_NAME}` : APP_NAME;
  }, [title]);
}
