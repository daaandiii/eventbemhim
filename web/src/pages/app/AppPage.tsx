import type { ReactNode } from "react";
import { PageHeading } from "@/components/PageHeading";
import { Skeleton } from "@/components/States";
import { cn } from "@/lib/utils";

/** Seberapa jauh anak pertama naik menimpa tepi bawah pita teal. */
export type BandOverlap = "none" | "md" | "lg";

const bandPadding: Record<BandOverlap, string> = {
  none: "pb-8 md:pb-10",
  md: "pb-[4.5rem] md:pb-20",
  lg: "pb-32 md:pb-36",
};

// Selisih padding pita dan tarikan konten = jarak 24px (md) sampai 32px (lg) di bawah judul.
const bodyPull: Record<BandOverlap, string> = {
  none: "mt-8",
  md: "-mt-12 md:-mt-14",
  lg: "-mt-[6.5rem] md:-mt-28",
};

type AppPageProps = {
  /** Isi h1. undefined = judul belum diketahui (data dimuat): skeleton dekoratif, tanpa h1. */
  title?: ReactNode;
  /** Baris di atas h1, mis. tautan kembali. Warna teks di pita: putih atau ink-muted. */
  eyebrow?: ReactNode;
  /** Keterangan di bawah h1 (ink-muted di atas teal, 5,30:1). */
  meta?: ReactNode;
  /**
   * md (bawaan) dan lg: anak pertama naik menimpa pita, motif kartu tiket di mockup HP.
   * Anak pertama WAJIB berlatar sendiri (kartu, skeleton, galat) agar teks tidak pernah
   * jatuh di atas teal; pakai "none" bila anak pertama berupa judul atau teks polos.
   */
  overlap?: BandOverlap;
  /** Kelas tambahan wadah konten, mis. jarak antarbagian. */
  className?: string;
  children: ReactNode;
};

/**
 * Kerangka halaman peserta arah B: pita teal selebar layar menyambung header teal, berisi h1
 * putih (6,93:1) dengan sudut bawah membulat, lalu konten maks 48rem. surface-inverse membuat
 * cincin fokus di dalam pita menjadi putih.
 */
export function AppPage({
  title,
  eyebrow,
  meta,
  overlap = "md",
  className,
  children,
}: AppPageProps) {
  return (
    <>
      <div className="surface-inverse rounded-b-[2rem] bg-primary text-primary-foreground md:rounded-b-[2.75rem]">
        <div
          className={cn(
            "mx-auto flex w-full max-w-[48rem] flex-col gap-3 px-4 pt-5 sm:px-6 md:pt-8",
            bandPadding[overlap],
          )}
        >
          {eyebrow}
          {title === undefined ? (
            <Skeleton className="h-[38px] w-3/4 max-w-sm rounded-xl bg-white/15 md:h-[46px]" />
          ) : (
            <PageHeading className="break-words text-primary-foreground">{title}</PageHeading>
          )}
          {meta}
        </div>
      </div>
      <div
        className={cn(
          "relative mx-auto flex w-full max-w-[48rem] flex-col gap-6 px-4 sm:px-6",
          bodyPull[overlap],
          className,
        )}
      >
        {children}
      </div>
    </>
  );
}
