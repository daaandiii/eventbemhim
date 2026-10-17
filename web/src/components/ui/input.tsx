import { WarningCircleIcon } from "@phosphor-icons/react";
import * as React from "react";
import { t } from "@/copy/id";
import { cn } from "@/lib/utils";

/**
 * Input dasar arah B: 48px (sejajar tombol md), radius md 14px, teks 16px agar iOS tidak zoom,
 * garis input 3,55:1 terhadap putih, fokus garis teal + cincin.
 */
export function Input({ className, ...props }: React.ComponentProps<"input">) {
  return (
    <input
      data-slot="input"
      className={cn(
        "h-12 w-full min-w-0 rounded-md border border-input bg-card px-4 text-base text-foreground placeholder:text-muted-foreground",
        "focus-visible:border-primary focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring",
        "disabled:bg-muted disabled:text-muted-foreground read-only:border-border read-only:bg-muted",
        "aria-invalid:border-2 aria-invalid:border-destructive",
        className,
      )}
      {...props}
    />
  );
}

type FieldRenderProps = {
  id: string;
  "aria-describedby"?: string;
  "aria-invalid"?: true;
};

type FieldProps = {
  label: string;
  /** id dipakai untuk tautan ringkasan galat (#id). */
  id?: string;
  help?: React.ReactNode;
  error?: string;
  optional?: boolean;
  className?: string;
  children: (props: FieldRenderProps) => React.ReactNode;
};

/** Label di atas, teks bantu dan galat di bawah, ditautkan aria-describedby. */
export function Field({ label, id, help, error, optional, className, children }: FieldProps) {
  const autoId = React.useId();
  const fieldId = id ?? autoId;
  const helpId = help ? `${fieldId}-help` : undefined;
  const errorId = error ? `${fieldId}-error` : undefined;
  const describedBy = [errorId, helpId].filter(Boolean).join(" ") || undefined;
  return (
    <div className={cn("flex flex-col gap-1.5", className)}>
      <label htmlFor={fieldId} className="text-sm font-bold text-foreground">
        {label}
        {optional ? <span className="font-normal text-muted-foreground"> (opsional)</span> : null}
      </label>
      {children({
        id: fieldId,
        "aria-describedby": describedBy,
        "aria-invalid": error ? true : undefined,
      })}
      {error ? (
        <p id={errorId} className="flex items-start gap-1.5 text-sm text-destructive">
          <WarningCircleIcon aria-hidden="true" weight="bold" className="mt-0.5 size-4 shrink-0" />
          <span>{error}</span>
        </p>
      ) : null}
      {help ? (
        <p id={helpId} className="text-sm text-muted-foreground">
          {help}
        </p>
      ) : null}
    </div>
  );
}

/** Kata sandi dengan tombol Tampilkan/Sembunyikan (aria-pressed); paste tidak diblok. */
export function PasswordInput(props: Omit<React.ComponentProps<"input">, "type">) {
  const [visible, setVisible] = React.useState(false);
  return (
    <div className="relative">
      <Input {...props} type={visible ? "text" : "password"} className="pr-32" />
      <button
        type="button"
        aria-pressed={visible}
        aria-controls={props.id}
        onClick={() => setVisible((v) => !v)}
        className="absolute inset-y-0.5 right-0.5 min-h-11 rounded-[12px] px-3.5 text-sm font-bold text-primary hover:bg-accent focus-visible:outline-2 focus-visible:outline-ring"
      >
        {visible ? t("btn.hidePassword") : t("btn.showPassword")}
      </button>
    </div>
  );
}

/** Kotak centang 20px dalam area klik 44px; tidak pernah tercentang di awal untuk consent. */
export function Checkbox({
  label,
  error,
  className,
  ...props
}: Omit<React.ComponentProps<"input">, "type"> & { label: React.ReactNode; error?: string }) {
  const autoId = React.useId();
  const id = props.id ?? autoId;
  const errorId = error ? `${id}-error` : undefined;
  return (
    <div className={cn("flex flex-col gap-1", className)}>
      <label htmlFor={id} className="flex min-h-11 cursor-pointer items-start gap-3 py-2 text-base">
        <input
          {...props}
          id={id}
          type="checkbox"
          aria-invalid={error ? true : undefined}
          aria-describedby={errorId}
          className="mt-0.5 size-5 shrink-0 cursor-pointer rounded-sm border border-input accent-primary focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
        />
        <span>{label}</span>
      </label>
      {error ? (
        <p id={errorId} className="flex items-start gap-1.5 text-sm text-destructive">
          <WarningCircleIcon aria-hidden="true" weight="bold" className="mt-0.5 size-4 shrink-0" />
          <span>{error}</span>
        </p>
      ) : null}
    </div>
  );
}

/** Ringkasan galat untuk form lebih dari 3 field; fokus pindah ke sini saat submit gagal. */
export const ErrorSummary = React.forwardRef<
  HTMLDivElement,
  { errors: { id: string; message: string }[] }
>(function ErrorSummary({ errors }, ref) {
  if (errors.length === 0) return null;
  return (
    <div
      ref={ref}
      tabIndex={-1}
      role="alert"
      className="rounded-2xl bg-destructive-subtle p-4 text-sm text-destructive"
    >
      <p className="flex items-center gap-2 font-bold">
        <WarningCircleIcon aria-hidden="true" weight="bold" className="size-5" />
        {t("val.summary", { n: errors.length })}
      </p>
      <ul className="mt-2 list-disc pl-6">
        {errors.map((e) => (
          <li key={e.id}>
            <a href={`#${e.id}`} className="underline underline-offset-2">
              {e.message}
            </a>
          </li>
        ))}
      </ul>
    </div>
  );
});
