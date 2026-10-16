import { PlaceholderPage } from "@/components/PlaceholderPage";
import { t } from "@/copy/id";

/** Placeholder /admin/* (dimuat lazy). Isi dibangun agen admin. */
export default function Admin() {
  return (
    <PlaceholderPage
      title={t("admin.placeholder.title")}
      description={t("admin.placeholder.body")}
    />
  );
}
