import { PlaceholderPage } from "@/components/PlaceholderPage";

/** Dimuat lazy (React.lazy) agar tidak menambah JS awal rute publik. */
export default function Panel() {
  return (
    <PlaceholderPage
      title="Panel panitia"
      description="Kelola event, peserta, gerbang, serta dana dan sponsor organisasi Anda dari sini."
    />
  );
}
