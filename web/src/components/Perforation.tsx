import { cn } from "@/lib/utils";

type PerforationProps = {
  /** horizontal: garis melintang dengan takik kiri-kanan; vertical: garis tegak, takik atas-bawah. */
  orientation?: "horizontal" | "vertical";
  /**
   * Warna takik = warna permukaan di luar kartu, mis. "bg-background" (bawaan),
   * "bg-primary" untuk kartu di atas hero teal, "bg-ink" di atas ink.
   */
  notchClassName?: string;
  /** Warna garis putus-putus (bawaan border-border). */
  lineClassName?: string;
  className?: string;
};

/**
 * Motif tiket arah B: perforasi garis putus-putus + dua takik setengah lingkaran berwarna latar.
 * Taruh sebagai anak langsung kartu tanpa padding di sisi takik (horizontal: lebar penuh kartu;
 * vertical: tinggi penuh, self-stretch di baris flex). Kartu sebaiknya overflow-hidden agar
 * takik terpotong rapi. Dekoratif: aria-hidden dan tidak menangkap klik.
 */
export function Perforation({
  orientation = "horizontal",
  notchClassName = "bg-background",
  lineClassName = "border-border",
  className,
}: PerforationProps) {
  if (orientation === "vertical") {
    return (
      <div
        aria-hidden="true"
        className={cn("pointer-events-none relative w-0 shrink-0 self-stretch", className)}
      >
        <span
          className={cn(
            "absolute inset-y-5 left-1/2 -translate-x-1/2 border-l-2 border-dashed",
            lineClassName,
          )}
        />
        <span
          className={cn(
            "absolute -top-3 left-1/2 size-6 -translate-x-1/2 rounded-full",
            notchClassName,
          )}
        />
        <span
          className={cn(
            "absolute -bottom-3 left-1/2 size-6 -translate-x-1/2 rounded-full",
            notchClassName,
          )}
        />
      </div>
    );
  }
  return (
    <div aria-hidden="true" className={cn("pointer-events-none relative h-6 shrink-0", className)}>
      <span
        className={cn(
          "absolute inset-x-5 top-1/2 -translate-y-1/2 border-t-2 border-dashed",
          lineClassName,
        )}
      />
      <span
        className={cn(
          "absolute top-1/2 -left-3 size-6 -translate-y-1/2 rounded-full",
          notchClassName,
        )}
      />
      <span
        className={cn(
          "absolute top-1/2 -right-3 size-6 -translate-y-1/2 rounded-full",
          notchClassName,
        )}
      />
    </div>
  );
}
