import { CircleNotchIcon } from "@phosphor-icons/react";
import { cva, type VariantProps } from "class-variance-authority";
import { Slot } from "radix-ui";
import type * as React from "react";
import { cn } from "@/lib/utils";

/**
 * Tombol arah B: bentuk pil, semua ukuran minimal 44px (sm 44, md 48, lg 56).
 * primary = lime dengan teks ink (CTA utama: Lihat event, Daftar, Buat event, Bayar).
 * teal = teal padat (alternatif utama di konteks terang). secondary = putih bergaris.
 * outline = garis teal. destructive = teks rust bergaris; destructive-solid = rust padat untuk
 * konfirmasi akhir. inverse dan inverse-outline untuk permukaan teal/ink (pakai surface-inverse).
 */
const buttonVariantsRaw = cva(
  "inline-flex shrink-0 items-center justify-center gap-2 rounded-full border-2 border-transparent font-bold whitespace-nowrap transition-colors duration-150 ease-(--ease-out) select-none focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring disabled:pointer-events-none disabled:border-transparent disabled:bg-muted disabled:text-muted-foreground aria-disabled:cursor-not-allowed aria-disabled:border-transparent aria-disabled:bg-muted aria-disabled:text-muted-foreground [&_svg]:pointer-events-none [&_svg]:shrink-0",
  {
    variants: {
      variant: {
        primary:
          "bg-spark font-extrabold text-spark-foreground hover:bg-spark-hover active:bg-spark-hover",
        teal: "bg-primary text-primary-foreground hover:bg-primary-hover active:bg-primary-strong",
        secondary:
          "border-border bg-card text-foreground hover:border-input hover:bg-background active:bg-muted",
        outline: "border-primary bg-card text-primary hover:bg-accent active:bg-muted",
        ghost: "bg-transparent text-foreground hover:bg-muted active:bg-accent",
        destructive:
          "border-border bg-card text-destructive hover:border-destructive hover:bg-destructive-subtle",
        "destructive-solid":
          "bg-destructive text-destructive-foreground hover:bg-destructive-hover active:bg-destructive-hover",
        inverse: "bg-card text-foreground hover:bg-muted active:bg-accent",
        "inverse-outline": "border-white bg-transparent text-white hover:bg-white/12",
        link: "rounded-md border-0 px-0 text-primary underline decoration-2 underline-offset-4 hover:text-primary-hover",
      },
      size: {
        sm: "h-11 px-4 text-sm [&_svg]:size-4",
        md: "h-12 px-5 text-[15px] [&_svg]:size-5",
        lg: "h-14 px-7 text-base [&_svg]:size-5",
        icon: "size-12 [&_svg]:size-5",
        "icon-sm": "size-11 [&_svg]:size-5",
      },
      block: {
        true: "w-full",
        mobile: "w-full sm:w-auto",
        false: "",
      },
    },
    compoundVariants: [{ variant: "link", className: "h-auto min-h-11 px-0" }],
    defaultVariants: { variant: "primary", size: "md", block: false },
  },
);

type ButtonVariantProps = VariantProps<typeof buttonVariantsRaw>;

/**
 * Kelas tombol yang sudah digabung (cn), aman dipakai langsung pada Link/a tanpa kelas
 * bertabrakan, mis. className={buttonVariants({ variant: "outline" })}.
 */
function buttonVariants(props?: Parameters<typeof buttonVariantsRaw>[0]): string {
  return cn(buttonVariantsRaw(props));
}

export type ButtonProps = React.ComponentProps<"button"> &
  ButtonVariantProps & {
    asChild?: boolean;
    /** Spinner + label proses; klik diblok, lebar tetap, aria-busy. */
    loading?: boolean;
    loadingText?: string;
  };

function Button({
  className,
  variant,
  size,
  block,
  asChild = false,
  loading = false,
  loadingText,
  children,
  disabled,
  onClick,
  ...props
}: ButtonProps) {
  if (asChild) {
    return (
      <Slot.Root
        data-slot="button"
        className={cn(buttonVariants({ variant, size, block }), className)}
        {...props}
      >
        {children}
      </Slot.Root>
    );
  }
  return (
    <button
      data-slot="button"
      type="button"
      className={cn(buttonVariants({ variant, size, block }), className)}
      disabled={disabled}
      aria-busy={loading || undefined}
      onClick={loading ? (e) => e.preventDefault() : onClick}
      {...props}
    >
      {loading ? (
        <>
          <CircleNotchIcon aria-hidden="true" className="animate-spin motion-reduce:animate-none" />
          <span>{loadingText ?? children}</span>
        </>
      ) : (
        children
      )}
    </button>
  );
}

export { Button, buttonVariants };
