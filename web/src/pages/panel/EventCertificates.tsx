import {
  ArrowsClockwiseIcon,
  CertificateIcon,
  CheckCircleIcon,
  DownloadSimpleIcon,
  MagnifyingGlassIcon,
  PencilSimpleIcon,
  ProhibitIcon,
  QuestionIcon,
  WarningCircleIcon,
} from "@phosphor-icons/react";
import { type FormEvent, useEffect, useState } from "react";
import { downloadWithAuth, errorMessage } from "@/api/client";
import { EmptyState, ErrorState, LoadingBlock } from "@/components/States";
import { Button } from "@/components/ui/button";
import { Dialog } from "@/components/ui/dialog";
import { Field, Input } from "@/components/ui/input";
import { type Column, DataTable } from "@/components/ui/table";
import { toast } from "@/components/ui/toast";
import { t } from "@/copy/id";
import { type PanelCopyKey, pt } from "@/copy/panel";
import { ToneBadge } from "@/features/panel/components";
import { useEventCertificates, useReissueCertificate } from "@/features/panel/event/api";
import { problemCode, problemText } from "@/features/panel/event/errors";
import type { EventCertificate, ReissueReason } from "@/features/panel/event/types";
import { RoleNotice } from "@/features/panel/RoleNotice";
import {
  FormError,
  fieldLabelClass,
  Section,
  segmentClass,
  segmentTrackClass,
  selectClass,
  tableButtonClass,
} from "@/features/panel/ui";
import { useOrgRole } from "@/features/panel/useOrgRole";
import { formatDateTime, formatNumber } from "@/lib/idfmt";
import { useEventOutlet } from "@/pages/panel/EventLayout";

const CERT_NAME_MIN = 3;
const CERT_NAME_MAX = 80;

/** Nama seperti registration.NormalizeCertificateName: spasi dirapatkan, 3 sampai 80 karakter. */
export function normalizeCertName(s: string): string {
  return s.trim().replace(/\s+/g, " ");
}

function certNameOk(s: string): boolean {
  const n = Array.from(normalizeCertName(s)).length;
  // biome-ignore lint/suspicious/noControlCharactersInRegex: tolak karakter kontrol seperti backend.
  return n >= CERT_NAME_MIN && n <= CERT_NAME_MAX && !/[\u0000-\u001f\u007f]/.test(s);
}

function CertStatusBadge({ status }: { status: string }) {
  switch (status) {
    case "valid":
      return (
        <ToneBadge
          tone="success"
          label={pt("certs.status.valid")}
          icon={CheckCircleIcon}
          size="sm"
        />
      );
    case "revoked":
      return (
        <ToneBadge tone="danger" label={pt("certs.status.revoked")} icon={ProhibitIcon} size="sm" />
      );
    case "unavailable":
      return (
        <ToneBadge
          tone="neutral"
          label={pt("certs.status.unavailable")}
          icon={ProhibitIcon}
          size="sm"
        />
      );
    default:
      return <ToneBadge tone="neutral" label={status} icon={QuestionIcon} size="sm" />;
  }
}

type Mode = { kind: "fix" | "reissue"; cert: EventCertificate };

const REASONS: Exclude<ReissueReason, "name_correction">[] = [
  "data_correction",
  "file_corrupt",
  "other",
];

/** Dialog perbaiki nama (name_correction + recipient_name) atau terbitkan ulang biasa. */
function ReissueDialog({
  mode,
  onClose,
  orgId,
  eventId,
}: {
  mode: Mode | null;
  onClose: () => void;
  orgId: string;
  eventId: string;
}) {
  const reissue = useReissueCertificate(orgId, eventId);
  const [name, setName] = useState("");
  const [reason, setReason] = useState<(typeof REASONS)[number]>("data_correction");
  const [nameError, setNameError] = useState("");
  const [error, setError] = useState("");

  useEffect(() => {
    if (mode) {
      setName(mode.cert.recipient_name ?? mode.cert.account_name ?? "");
      setReason("data_correction");
      setNameError("");
      setError("");
    }
  }, [mode]);

  const fix = mode?.kind === "fix";

  const submit = async (e?: FormEvent) => {
    e?.preventDefault();
    if (!mode) return;
    setError("");
    if (fix && !certNameOk(name)) {
      setNameError(pt("certs.nameInvalid"));
      return;
    }
    try {
      const res = await reissue.mutateAsync(
        fix
          ? {
              id: mode.cert.id,
              reason_code: "name_correction",
              recipient_name: normalizeCertName(name),
            }
          : { id: mode.cert.id, reason_code: reason },
      );
      toast(
        pt("certs.reissued", { v: formatNumber(res.certificate?.current_version ?? res.version) }),
      );
      onClose();
    } catch (err) {
      if (problemCode(err) === "INVALID_CERTIFICATE_NAME") {
        setNameError(problemText(err));
        return;
      }
      setError(problemText(err));
    }
  };

  return (
    <Dialog
      open={mode !== null}
      onOpenChange={(open) => (open ? undefined : onClose())}
      title={fix ? pt("certs.fix.title") : pt("certs.reissue.title")}
      description={fix ? pt("certs.fix.body") : pt("certs.reissue.body")}
      size="form"
      footer={
        <>
          <Button variant="secondary" onClick={onClose}>
            {t("btn.cancel")}
          </Button>
          <Button
            variant="teal"
            onClick={() => void submit()}
            loading={reissue.isPending}
            loadingText={t("loading.processing")}
          >
            <ArrowsClockwiseIcon aria-hidden="true" />
            {pt("certs.reissue")}
          </Button>
        </>
      }
    >
      {mode ? (
        <form onSubmit={(e) => void submit(e)} noValidate className="flex flex-col gap-4">
          <p className="text-sm">{pt("certs.serialLine", { serial: mode.cert.serial })}</p>
          {fix ? (
            <Field
              label={pt("certs.fix.name")}
              error={nameError}
              help={
                <>
                  {pt("certs.fix.nameHelp")}
                  {mode.cert.account_name ? (
                    <span className="mt-1 block">
                      {pt("certs.fix.account", { nama: mode.cert.account_name })}
                    </span>
                  ) : null}
                </>
              }
            >
              {(p) => (
                <Input
                  {...p}
                  value={name}
                  maxLength={CERT_NAME_MAX + 20}
                  autoComplete="off"
                  onChange={(e) => {
                    setName(e.target.value);
                    if (nameError) setNameError("");
                  }}
                />
              )}
            </Field>
          ) : (
            <label className={fieldLabelClass}>
              {pt("certs.reissue.reason")}
              <select
                value={reason}
                onChange={(e) => setReason(e.target.value as (typeof REASONS)[number])}
                className={selectClass}
              >
                {REASONS.map((r) => (
                  <option key={r} value={r}>
                    {pt(`certs.reason.${r}` as PanelCopyKey)}
                  </option>
                ))}
              </select>
            </label>
          )}
          {error ? <FormError>{error}</FormError> : null}
          {/* Enter di field nama mengirim form. */}
          <button type="submit" hidden tabIndex={-1} aria-hidden="true" />
        </form>
      ) : null}
    </Dialog>
  );
}

/**
 * Tab Sertifikat event (BL-85): daftar sertifikat, saring "Nama perlu dicek" beserta jumlahnya,
 * cari nama/nomor seri, unduh PDF, perbaiki nama lalu terbitkan ulang.
 */
export default function EventCertificates() {
  const { event, orgId } = useEventOutlet();
  const [needsCheck, setNeedsCheck] = useState(false);
  const [draft, setDraft] = useState("");
  const [q, setQ] = useState("");
  const [mode, setMode] = useState<Mode | null>(null);
  const canManage = useOrgRole(orgId).can("manageEvent");
  const list = useEventCertificates(orgId, event.id, needsCheck, q);
  const pages = list.data?.pages ?? [];
  const rows = pages.flatMap((p) => p.items ?? []);
  const first = pages[0];
  const totalCount = first?.total_count;
  const needsCount = first?.needs_check_count;

  const download = async (c: EventCertificate) => {
    try {
      await downloadWithAuth(c.pdf_url, `sertifikat-${c.serial}.pdf`);
    } catch (err) {
      toast(errorMessage(err), "danger");
    }
  };

  const onSearch = (e: FormEvent) => {
    e.preventDefault();
    setQ(draft.trim());
  };

  const columns: Column<EventCertificate>[] = [
    {
      key: "name",
      header: pt("certs.col.name"),
      primary: true,
      cell: (c) => (
        <span className="inline-flex flex-wrap items-center gap-2">
          <span className="font-bold">{c.recipient_name ?? "-"}</span>
          {c.name_needs_check ? (
            <ToneBadge
              tone="warning"
              label={pt("certs.needsCheck")}
              icon={WarningCircleIcon}
              size="sm"
            />
          ) : null}
        </span>
      ),
    },
    { key: "account", header: pt("certs.col.account"), cell: (c) => c.account_name ?? "-" },
    {
      key: "serial",
      header: pt("certs.col.serial"),
      cell: (c) => <span className="font-mono text-[13px] break-all text-meta">{c.serial}</span>,
    },
    {
      key: "status",
      header: pt("certs.col.status"),
      cell: (c) => <CertStatusBadge status={c.status} />,
    },
    {
      key: "version",
      header: pt("certs.col.version"),
      numeric: true,
      cell: (c) => formatNumber(c.current_version),
    },
    { key: "issued", header: pt("certs.col.issued"), cell: (c) => formatDateTime(c.issued_at) },
    {
      key: "actions",
      header: pt("certs.col.actions"),
      cell: (c) => {
        const unavailable = c.status === "unavailable";
        const who = c.recipient_name ?? c.serial;
        return (
          <div className={`flex flex-wrap gap-2 ${tableButtonClass}`}>
            <Button
              size="sm"
              variant="outline"
              disabled={unavailable}
              aria-label={pt("certs.downloadName", { nama: who })}
              onClick={() => void download(c)}
            >
              <DownloadSimpleIcon aria-hidden="true" />
              {pt("certs.download")}
            </Button>
            {canManage ? (
              <>
                <Button
                  size="sm"
                  variant={c.name_needs_check ? "teal" : "secondary"}
                  disabled={unavailable}
                  aria-label={pt("certs.fixLabel", { nama: who })}
                  onClick={() => setMode({ kind: "fix", cert: c })}
                >
                  <PencilSimpleIcon aria-hidden="true" />
                  {pt("certs.fix")}
                </Button>
                <Button
                  size="sm"
                  variant="ghost"
                  disabled={unavailable}
                  aria-label={pt("certs.reissueLabel", { nama: who })}
                  onClick={() => setMode({ kind: "reissue", cert: c })}
                >
                  <ArrowsClockwiseIcon aria-hidden="true" />
                  {pt("certs.reissue")}
                </Button>
              </>
            ) : null}
          </div>
        );
      },
    },
  ];

  const tab = (active: boolean, label: string, onClick: () => void) => (
    <button type="button" aria-pressed={active} className={segmentClass(active)} onClick={onClick}>
      {label}
    </button>
  );

  return (
    <Section title={pt("eventCertificates.title")}>
      <p className="max-w-[68ch] text-base text-muted-foreground">{pt("certs.lead")}</p>
      <RoleNotice orgId={orgId} action="manageEvent" />
      <div className="flex flex-col gap-3 md:flex-row md:items-end md:justify-between">
        <div className="max-w-full overflow-x-auto">
          <fieldset className={segmentTrackClass}>
            <legend className="sr-only">{pt("certs.tabs")}</legend>
            {tab(
              !needsCheck,
              totalCount === undefined
                ? pt("certs.tab.allPlain")
                : pt("certs.tab.all", { n: formatNumber(totalCount) }),
              () => setNeedsCheck(false),
            )}
            {tab(
              needsCheck,
              needsCount === undefined
                ? pt("certs.tab.needsCheckPlain")
                : pt("certs.tab.needsCheck", { n: formatNumber(needsCount) }),
              () => setNeedsCheck(true),
            )}
          </fieldset>
        </div>
        <form onSubmit={onSearch} className="flex w-full items-end gap-2 md:max-w-md">
          <Field label={pt("certs.search")} className="min-w-0 flex-1">
            {(p) => (
              <Input
                {...p}
                type="search"
                value={draft}
                maxLength={100}
                onChange={(e) => setDraft(e.target.value)}
              />
            )}
          </Field>
          <Button type="submit" variant="secondary" aria-label={pt("certs.searchBtn")}>
            <MagnifyingGlassIcon aria-hidden="true" />
            <span className="hidden sm:inline">{pt("certs.searchBtn")}</span>
          </Button>
        </form>
      </div>
      {list.isPending ? (
        <LoadingBlock rows={3} />
      ) : list.isError ? (
        <ErrorState error={list.error} onRetry={() => void list.refetch()} />
      ) : rows.length === 0 ? (
        <EmptyState
          icon={CertificateIcon}
          body={
            q ? pt("certs.emptySearch") : needsCheck ? pt("certs.emptyNeeds") : pt("certs.empty")
          }
        />
      ) : (
        <>
          <DataTable
            caption={pt("eventCertificates.title")}
            columns={columns}
            rows={rows}
            rowKey={(c) => c.id}
          />
          {list.hasNextPage ? (
            <Button
              variant="secondary"
              className="w-fit"
              onClick={() => void list.fetchNextPage()}
              loading={list.isFetchingNextPage}
            >
              {pt("common.loadMore")}
            </Button>
          ) : null}
        </>
      )}
      <ReissueDialog mode={mode} onClose={() => setMode(null)} orgId={orgId} eventId={event.id} />
    </Section>
  );
}
