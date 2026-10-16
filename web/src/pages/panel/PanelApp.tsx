import { useRoutes } from "react-router";
import { panelRoutes } from "@/pages/panel/routes";

/**
 * Pemasangan alternatif tanpa children di router: { path: "panel/*", element: <PanelApp /> }.
 * useRoutes di bawah rute splat memakai jalur relatif terhadap "/panel".
 */
export default function PanelApp() {
  return useRoutes(panelRoutes);
}
