import { PlaceholderPage } from "@/components/PlaceholderPage";
import { t } from "@/copy/id";

/** Placeholder /panel/* (dimuat lazy). Isi dibangun agen panel. */
export default function Panel() {
  return (
    <PlaceholderPage
      title={t("panel.placeholder.title")}
      description={t("panel.placeholder.body")}
    />
  );
}
