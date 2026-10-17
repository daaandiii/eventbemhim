import { LockSimpleIcon, ShieldCheckIcon } from "@phosphor-icons/react";
import type { ReactNode } from "react";
import { Link } from "react-router";
import { Alert } from "@/components/States";
import { buttonVariants } from "@/components/ui/button";
import { type PanelCopyKey, pt } from "@/copy/panel";
import { allowedRolesText, type OrgAction } from "@/features/panel/roles";
import { useOrgRole } from "@/features/panel/useOrgRole";
import { cn } from "@/lib/utils";

function actionText(action: OrgAction): string {
  return pt(`role.action.${action}` as PanelCopyKey);
}

/**
 * Penjelasan tampak (bukan warna saja) bahwa aksi pada bagian ini disembunyikan karena peran.
 * Tidak dirender bila peran mengizinkan atau peran belum dimuat.
 */
export function RoleNotice({
  orgId,
  action,
  className,
}: {
  orgId: string;
  action: OrgAction;
  className?: string;
}) {
  const r = useOrgRole(orgId);
  if (!r.role || r.can(action)) return null;
  return (
    <p
      data-testid={`role-notice-${action}`}
      className={cn("flex items-start gap-2 text-sm leading-5 text-muted-foreground", className)}
    >
      <LockSimpleIcon aria-hidden="true" weight="bold" className="mt-0.5 size-4 shrink-0" />
      <span>
        {pt("role.notice", {
          tindakan: actionText(action),
          izin: allowedRolesText(action),
          peran: r.label,
        })}
      </span>
    </p>
  );
}

/** Lencana peran pengguna di kepala panel. */
export function RoleBadge({ orgId }: { orgId: string }) {
  const r = useOrgRole(orgId);
  if (!r.role) return null;
  return (
    <span
      data-testid="org-role-badge"
      className="inline-flex min-h-7 items-center gap-1.5 rounded-full bg-muted px-3 text-[13px] leading-5 font-bold text-foreground"
    >
      <ShieldCheckIcon aria-hidden="true" weight="bold" className="size-4 shrink-0 text-primary" />
      {pt("role.badge", { peran: r.label })}
    </span>
  );
}

/**
 * Halaman yang tidak boleh dibuka peran ini: tampilkan keadaan "tidak memiliki akses" alih-alih
 * memanggil API yang pasti 403. Selagi peran dimuat, anak tidak dirender.
 */
export function RequireOrgAction({
  orgId,
  action,
  children,
}: {
  orgId: string;
  action: OrgAction;
  children: ReactNode;
}) {
  const r = useOrgRole(orgId);
  if (r.isPending) return null;
  // Bukan anggota dan bukan admin: biarkan halaman memanggil API (server menjawab 404).
  if (!r.role || r.can(action)) return <>{children}</>;
  return (
    <div className="flex flex-col gap-4" data-testid="role-no-access">
      <Alert tone="info" icon={LockSimpleIcon} title={pt("role.noAccess.title")}>
        {pt("role.noAccess.body", { izin: allowedRolesText(action), peran: r.label })}
      </Alert>
      <Link
        to={`/panel/${orgId}`}
        className={cn(buttonVariants({ variant: "secondary" }), "w-fit")}
      >
        {pt("role.noAccess.back")}
      </Link>
    </div>
  );
}
