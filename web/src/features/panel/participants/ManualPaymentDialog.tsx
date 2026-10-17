import { CheckCircleIcon, WarningIcon } from "@phosphor-icons/react";
import { type FormEvent, useEffect, useState } from "react";
import { Alert } from "@/components/States";
import { Button } from "@/components/ui/button";
import { Dialog } from "@/components/ui/dialog";
import { Field, Input } from "@/components/ui/input";
import { toast } from "@/components/ui/toast";
import { t } from "@/copy/id";
import { pt } from "@/copy/panel";
import {
  type ManualPaymentInput,
  type ManualPaymentResult,
  useManualPayment,
} from "@/features/panel/participants/api";
import { paymentMethodLabel, pesertaErrorMessage } from "@/features/panel/participants/format";
import { FormError } from "@/features/panel/ui";
import { formatDateTime, formatRupiah } from "@/lib/idfmt";
import { cn } from "@/lib/utils";

export type ManualMethod = ManualPaymentInput["method"];

/** Validasi lokal sama dengan ManualPayment.Normalize di backend (proof 3-100, note 1-500). */
export function validateManualPayment(input: { proof: string; note: string }): {
  proof?: string;
  note?: string;
} {
  const errors: { proof?: string; note?: string } = {};
  const proof = input.proof.trim().split(/\s+/).join(" ");
  if (proof.length < 3 || proof.length > 100) errors.proof = pt("pp.manual.val.proof");
  const note = input.note.trim();
  if (note.length < 1 || note.length > 500) errors.note = pt("pp.manual.val.note");
  return errors;
}

const radioCardClass =
  "flex min-h-12 cursor-pointer items-center gap-3 rounded-md border border-input bg-card px-4 text-base font-semibold has-[:checked]:border-primary has-[:checked]:bg-accent has-[:focus-visible]:outline-2 has-[:focus-visible]:outline-offset-2 has-[:focus-visible]:outline-ring";

/** Pilihan Tunai/Transfer, dipakai juga blok pembayaran walk-in. */
export function ManualMethodPicker({
  value,
  onChange,
  name,
}: {
  value: ManualMethod;
  onChange: (m: ManualMethod) => void;
  name: string;
}) {
  return (
    <fieldset className="flex flex-col gap-1.5">
      <legend className="mb-1.5 text-sm font-bold text-foreground">{pt("pp.manual.method")}</legend>
      <div className="grid gap-2 sm:grid-cols-2">
        {(["cash", "transfer"] as const).map((m) => (
          <label key={m} className={radioCardClass}>
            <input
              type="radio"
              name={name}
              value={m}
              checked={value === m}
              onChange={() => onChange(m)}
              className="size-5 shrink-0 accent-primary"
            />
            {m === "cash" ? pt("pp.manual.cash") : pt("pp.manual.transfer")}
          </label>
        ))}
      </div>
    </fieldset>
  );
}

/** Field bukti + catatan, dipakai dialog pembayaran manual dan walk-in. */
export function ManualProofFields({
  proof,
  note,
  onProof,
  onNote,
  errors,
  ids,
}: {
  proof: string;
  note: string;
  onProof: (v: string) => void;
  onNote: (v: string) => void;
  errors: { proof?: string; note?: string };
  /** id field untuk tautan ErrorSummary (#id). */
  ids?: { proof?: string; note?: string };
}) {
  return (
    <>
      <Field
        id={ids?.proof}
        label={pt("pp.manual.proof")}
        help={pt("pp.manual.proofHelp")}
        error={errors.proof}
      >
        {(p) => (
          <Input
            {...p}
            value={proof}
            maxLength={100}
            autoComplete="off"
            onChange={(e) => onProof(e.target.value)}
          />
        )}
      </Field>
      <Field
        id={ids?.note}
        label={pt("pp.manual.note")}
        help={pt("pp.manual.noteHelp")}
        error={errors.note}
      >
        {(p) => (
          <textarea
            {...p}
            value={note}
            maxLength={500}
            rows={3}
            onChange={(e) => onNote(e.target.value)}
            className={cn(
              "w-full min-w-0 rounded-md border border-input bg-card px-4 py-3 text-base text-foreground focus-visible:border-primary focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring aria-invalid:border-destructive",
            )}
          />
        )}
      </Field>
    </>
  );
}

/** Ringkasan hasil pembayaran manual + peringatan kode bayar Tripay yang dibatalkan. */
export function ManualPaymentSummary({ result }: { result: ManualPaymentResult }) {
  return (
    <div className="flex flex-col gap-3">
      <Alert tone="success" icon={CheckCircleIcon} title={pt("pp.manual.doneTitle")}>
        {pt("pp.manual.doneBody", {
          metode: paymentMethodLabel(result.method),
          jumlah: formatRupiah(result.amount_idr),
          waktu: formatDateTime(result.paid_at),
        })}
      </Alert>
      {result.superseded_attempts > 0 || result.warning ? (
        <Alert tone="warning" icon={WarningIcon}>
          {result.warning || pt("pp.manual.superseded", { n: result.superseded_attempts })}
        </Alert>
      ) : null}
    </div>
  );
}

/**
 * Dialog catat pembayaran manual (tunai/transfer) untuk pendaftaran pending_payment.
 * POST /orgs/{orgId}/registrations/{registrationId}/manual-payment.
 */
export function ManualPaymentDialog({
  open,
  onOpenChange,
  orgId,
  eventId,
  registrationId,
  participantName,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  orgId: string;
  eventId?: string;
  registrationId: string;
  participantName: string;
}) {
  const mutation = useManualPayment(orgId, eventId);
  const [method, setMethod] = useState<ManualMethod>("cash");
  const [proof, setProof] = useState("");
  const [note, setNote] = useState("");
  const [errors, setErrors] = useState<{ proof?: string; note?: string }>({});
  const [formError, setFormError] = useState("");
  const [result, setResult] = useState<ManualPaymentResult | null>(null);
  const { reset } = mutation;

  useEffect(() => {
    if (!open) return;
    setMethod("cash");
    setProof("");
    setNote("");
    setErrors({});
    setFormError("");
    setResult(null);
    reset();
  }, [open, reset]);

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setFormError("");
    const v = validateManualPayment({ proof, note });
    setErrors(v);
    if (v.proof || v.note) return;
    try {
      const res = await mutation.mutateAsync({
        registrationId,
        body: { method, proof: proof.trim().split(/\s+/).join(" "), note: note.trim() },
      });
      setResult(res);
      toast(pt("pp.manual.done"));
    } catch (err) {
      setFormError(pesertaErrorMessage(err));
    }
  };

  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      size="form"
      title={pt("pp.manual.title")}
      description={result ? undefined : pt("pp.manual.body", { nama: participantName })}
    >
      {result ? (
        <div className="flex flex-col gap-4">
          <ManualPaymentSummary result={result} />
          <Button className="w-full sm:w-fit sm:self-end" onClick={() => onOpenChange(false)}>
            {t("btn.close")}
          </Button>
        </div>
      ) : (
        <form onSubmit={submit} noValidate className="flex flex-col gap-4">
          {formError ? <FormError>{formError}</FormError> : null}
          <ManualMethodPicker value={method} onChange={setMethod} name="manual-method" />
          <ManualProofFields
            proof={proof}
            note={note}
            onProof={setProof}
            onNote={setNote}
            errors={errors}
          />
          <div className="flex flex-col-reverse gap-3 sm:flex-row sm:justify-end">
            <Button type="button" variant="secondary" onClick={() => onOpenChange(false)}>
              {t("btn.cancel")}
            </Button>
            <Button type="submit" loading={mutation.isPending}>
              {pt("pp.manual.submit")}
            </Button>
          </div>
        </form>
      )}
    </Dialog>
  );
}
