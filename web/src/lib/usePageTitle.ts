import { useEffect } from "react";

export const APP_NAME = "EventBEMHIM";

/** Memperbarui document.title setiap kali halaman dirender (aksesibilitas, PLAN §7). */
export function usePageTitle(title?: string): void {
  useEffect(() => {
    document.title = title ? `${title} | ${APP_NAME}` : APP_NAME;
  }, [title]);
}
