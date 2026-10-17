import type * as React from "react";
import { cn } from "@/lib/utils";

type OTPInputProps = Omit<React.ComponentProps<"input">, "onChange" | "value"> & {
  value: string;
  onChange: (value: string) => void;
  length?: number;
};

/**
 * Satu input kode verifikasi (MASTER §9.2): one-time-code, numerik, boleh ditempel,
 * hanya digit yang disimpan, tidak auto-submit.
 */
export function OTPInput({ value, onChange, length = 6, className, ...props }: OTPInputProps) {
  return (
    <input
      {...props}
      type="text"
      inputMode="numeric"
      pattern="[0-9]*"
      autoComplete="one-time-code"
      maxLength={length}
      value={value}
      onChange={(e) => onChange(e.target.value.replace(/\D/g, "").slice(0, length))}
      onPaste={(e) => {
        const pasted = e.clipboardData.getData("text").replace(/\D/g, "").slice(0, length);
        if (pasted) {
          e.preventDefault();
          onChange(pasted);
        }
      }}
      className={cn(
        "h-14 w-full rounded-lg border border-input bg-card px-3 text-center font-mono text-2xl font-bold tracking-[0.4em] text-foreground tabular-nums",
        "focus-visible:border-primary focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring",
        "aria-invalid:border-2 aria-invalid:border-destructive",
        className,
      )}
    />
  );
}
