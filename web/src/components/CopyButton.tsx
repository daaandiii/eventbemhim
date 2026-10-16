import { CheckIcon, CopyIcon } from "@phosphor-icons/react";
import { useEffect, useState } from "react";
import { Button, type ButtonProps } from "@/components/ui/button";
import { t } from "@/copy/id";

/** Tombol salin: label berganti "Tersalin" 2 detik + ikon Check, diumumkan polite. */
export function CopyButton({
  value,
  label = t("btn.copy"),
  copiedLabel = t("btn.copied"),
  variant = "outline",
  size = "md",
  ...props
}: Omit<ButtonProps, "onClick" | "children"> & {
  value: string;
  label?: string;
  copiedLabel?: string;
}) {
  const [copied, setCopied] = useState(false);
  useEffect(() => {
    if (!copied) return;
    const handle = setTimeout(() => setCopied(false), 2000);
    return () => clearTimeout(handle);
  }, [copied]);
  return (
    <Button
      variant={variant}
      size={size}
      {...props}
      onClick={async () => {
        try {
          await navigator.clipboard.writeText(value);
          setCopied(true);
        } catch {
          // Clipboard ditolak: biarkan pengguna menyeleksi teks secara manual.
        }
      }}
    >
      {copied ? <CheckIcon aria-hidden="true" /> : <CopyIcon aria-hidden="true" />}
      <span aria-live="polite">{copied ? copiedLabel : label}</span>
    </Button>
  );
}
