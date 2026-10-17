import type * as React from "react";
import { cn } from "@/lib/utils";

/**
 * Tabel (MASTER §9.7): di dalam kartu ber-border radius lg, header muted sticky, sel 14/20,
 * angka rata kanan tabular. Di bawah md memakai daftar kartu (lihat DataTable).
 */

export function Table({
  caption,
  className,
  children,
  label,
}: {
  caption: string;
  className?: string;
  children: React.ReactNode;
  /** label region scroll horizontal untuk tabel lebar */
  label?: string;
}) {
  // Region scroll wajib bisa difokus keyboard agar tabel lebar bisa digeser (MASTER §9.7).
  return (
    <section
      aria-label={label ?? caption}
      // biome-ignore lint/a11y/noNoninteractiveTabindex: kontainer scroll harus bisa difokus keyboard.
      tabIndex={0}
      className={cn("overflow-x-auto rounded-2xl bg-card shadow-card", className)}
    >
      <table className="w-full border-collapse text-left text-sm">
        <caption className="sr-only">{caption}</caption>
        {children}
      </table>
    </section>
  );
}

export function THead({ children }: { children: React.ReactNode }) {
  return <thead className="sticky top-0 bg-muted text-meta">{children}</thead>;
}

export function TBody({ children }: { children: React.ReactNode }) {
  return <tbody className="[&>tr]:border-t [&>tr]:border-border">{children}</tbody>;
}

export function TR({ className, ...props }: React.ComponentProps<"tr">) {
  return <tr className={cn("min-h-12 hover:bg-background", className)} {...props} />;
}

export function TH({
  numeric,
  className,
  ...props
}: React.ComponentProps<"th"> & { numeric?: boolean }) {
  return (
    <th
      scope="col"
      className={cn("px-3 py-3 font-bold", numeric && "text-right", className)}
      {...props}
    />
  );
}

export function TD({
  numeric,
  className,
  ...props
}: React.ComponentProps<"td"> & { numeric?: boolean }) {
  return (
    <td
      className={cn("px-3 py-3 align-top", numeric && "text-right tabular-nums", className)}
      {...props}
    />
  );
}

export type Column<T> = {
  key: string;
  header: string;
  numeric?: boolean;
  cell: (row: T) => React.ReactNode;
  /** kolom utama dipakai sebagai judul kartu di mobile */
  primary?: boolean;
};

/** Tabel responsif: tabel di md+, daftar kartu label: nilai di bawah md. */
export function DataTable<T>({
  caption,
  columns,
  rows,
  rowKey,
}: {
  caption: string;
  columns: Column<T>[];
  rows: T[];
  rowKey: (row: T) => string;
}) {
  const primary = columns.find((c) => c.primary) ?? columns[0];
  const rest = columns.filter((c) => c !== primary);
  return (
    <>
      <div className="hidden md:block">
        <Table caption={caption}>
          <THead>
            <tr>
              {columns.map((c) => (
                <TH key={c.key} numeric={c.numeric}>
                  {c.header}
                </TH>
              ))}
            </tr>
          </THead>
          <TBody>
            {rows.map((row) => (
              <TR key={rowKey(row)}>
                {columns.map((c) => (
                  <TD key={c.key} numeric={c.numeric}>
                    {c.cell(row)}
                  </TD>
                ))}
              </TR>
            ))}
          </TBody>
        </Table>
      </div>
      <ul className="flex flex-col gap-3 md:hidden" aria-label={caption}>
        {rows.map((row) => (
          <li key={rowKey(row)} className="rounded-2xl bg-card p-4 shadow-card">
            {/* Token panjang tanpa spasi (mis. rujukan EBH-..., email) dipecah agar kartu tidak
                melebar dan halaman tidak tergulir horizontal di 320 px. */}
            <div className="font-bold wrap-break-word">{primary?.cell(row)}</div>
            <dl className="mt-2 grid grid-cols-[auto_minmax(0,1fr)] gap-x-3 gap-y-1 text-sm">
              {rest.map((c) => (
                <div key={c.key} className="contents">
                  <dt className="text-muted-foreground">{c.header}</dt>
                  <dd className={cn("wrap-break-word", c.numeric && "tabular-nums")}>
                    {c.cell(row)}
                  </dd>
                </div>
              ))}
            </dl>
          </li>
        ))}
      </ul>
    </>
  );
}
