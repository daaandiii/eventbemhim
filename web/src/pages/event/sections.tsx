import {
  ArrowSquareOutIcon,
  EnvelopeSimpleIcon,
  type Icon,
  ShareNetworkIcon,
  UsersThreeIcon,
  WhatsappLogoIcon,
  XCircleIcon,
} from "@phosphor-icons/react";
import { useRef, useState } from "react";
import { Link } from "react-router";
import type { EventDetail } from "@/api/types";
import { Button } from "@/components/ui/button";
import { toast } from "@/components/ui/toast";
import { t } from "@/copy/id";
import { formatDateLong, formatDateTime, formatTimeRange } from "@/lib/idfmt";
import { cn } from "@/lib/utils";
import {
  linkify,
  mailtoUrl,
  paragraphs,
  posterSrc,
  safeHttpUrl,
  whatsappUrl,
} from "@/pages/event/links";

const linkClass =
  "font-bold text-primary underline decoration-2 underline-offset-4 [overflow-wrap:anywhere] hover:text-primary-hover";

/** Penanda tab baru untuk pembaca layar (tautan target _blank). */
function NewTab() {
  return <span className="sr-only"> {t("pub.newTab")}</span>;
}

/**
 * Deskripsi event (BL-68): paragraf dipisah baris kosong, baris tunggal tetap turun baris
 * (whitespace-pre-line), URL http/https menjadi tautan aman. Tidak ada HTML yang dirender.
 */
export function Prose({ text }: { text: string }) {
  return (
    <div className="flex max-w-[68ch] flex-col gap-4 text-lg leading-relaxed">
      {paragraphs(text).map((para) => (
        <p key={para.start} className="break-words whitespace-pre-line">
          {linkify(para.text).map((seg) =>
            seg.type === "link" ? (
              <a
                key={seg.start}
                href={seg.href}
                target="_blank"
                rel="noopener noreferrer nofollow"
                className={linkClass}
              >
                {seg.value}
                <NewTab />
              </a>
            ) : (
              <span key={seg.start}>{seg.value}</span>
            ),
          )}
        </p>
      ))}
    </div>
  );
}

function ContactRow({
  href,
  icon: IconCmp,
  label,
  value,
}: {
  href: string;
  icon: Icon;
  label: string;
  value?: string;
}) {
  const external = !href.startsWith("mailto:");
  return (
    <li>
      <a
        href={href}
        target={external ? "_blank" : undefined}
        rel={external ? "noopener noreferrer" : undefined}
        className="group flex min-h-14 items-center gap-3.5 rounded-2xl px-2 py-2 transition-colors hover:bg-muted focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
      >
        <span
          aria-hidden="true"
          className="inline-flex size-11 shrink-0 items-center justify-center rounded-[14px] bg-accent text-primary"
        >
          <IconCmp weight="bold" className="size-[22px]" />
        </span>
        <span className="min-w-0 flex-1">
          <span className="block font-bold text-foreground group-hover:underline group-hover:decoration-2 group-hover:underline-offset-4">
            {label}
          </span>
          {value ? (
            <span className="block text-sm text-muted-foreground [overflow-wrap:anywhere]">
              {value}
            </span>
          ) : null}
        </span>
        {external ? (
          <ArrowSquareOutIcon
            aria-hidden="true"
            weight="bold"
            className="size-5 shrink-0 text-muted-foreground"
          />
        ) : null}
        {external ? <NewTab /> : null}
      </a>
    </li>
  );
}

/**
 * Kontak panitia dari Event.contact (narahubung event, selain itu kontak org). Bagian disembunyikan
 * bila contact null atau tidak ada satu pun saluran yang valid.
 */
export function ContactSection({ contact }: { contact: EventDetail["contact"] }) {
  if (!contact) return null;
  const wa = whatsappUrl(contact.whatsapp);
  const mail = mailtoUrl(contact.email);
  const group = safeHttpUrl(contact.group_link, { httpsOnly: true });
  if (!wa && !mail && !group) return null;
  return (
    <section
      aria-labelledby="kontak-panitia"
      className="flex flex-col gap-3 rounded-3xl bg-card p-5 text-card-foreground shadow-card md:p-7"
    >
      <h2
        id="kontak-panitia"
        className="font-display text-[26px] leading-tight font-extrabold tracking-[-0.02em]"
      >
        {t("pub.contact.title")}
      </h2>
      <p className="text-muted-foreground">{t("pub.contact.lead")}</p>
      {contact.name ? <p className="font-bold">{contact.name}</p> : null}
      <ul className="-mx-2 flex flex-col gap-1">
        {wa ? (
          <ContactRow
            href={wa}
            icon={WhatsappLogoIcon}
            label={t("pub.contact.whatsapp")}
            value={contact.whatsapp ?? undefined}
          />
        ) : null}
        {mail ? (
          <ContactRow
            href={mail}
            icon={EnvelopeSimpleIcon}
            label={t("pub.contact.email")}
            value={contact.email ?? undefined}
          />
        ) : null}
        {group ? (
          <ContactRow href={group} icon={UsersThreeIcon} label={t("pub.contact.group")} />
        ) : null}
      </ul>
    </section>
  );
}

/**
 * Poster event: width/height dari API mencegah pergeseran tata letak; ketuk membuka ukuran penuh.
 * Tanpa poster: sampul tipografis dekoratif (judul sudah ada sebagai h1).
 */
export function PosterBlock({ event }: { event: EventDetail }) {
  const poster = event.poster;
  const src = posterSrc(poster?.url);
  if (poster && src) {
    return (
      <figure className="w-full sm:max-w-[26rem]">
        <a
          href={src}
          target="_blank"
          rel="noopener noreferrer"
          className="block overflow-hidden rounded-3xl bg-muted shadow-card focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
        >
          <img
            src={src}
            width={poster.width}
            height={poster.height}
            alt={t("event.posterAlt", { judul: event.title })}
            decoding="async"
            className="block h-auto w-full"
          />
          <span className="sr-only">
            {t("pub.poster.open")} {t("pub.newTab")}
          </span>
        </a>
      </figure>
    );
  }
  return (
    <div
      aria-hidden="true"
      data-testid="poster-cover"
      className="relative hidden aspect-[3/1] w-full flex-col justify-end overflow-hidden rounded-3xl bg-primary-strong p-5 text-white sm:flex md:p-7"
    >
      <span className="absolute -top-10 -right-10 size-40 rounded-full border-[18px] border-white/10" />
      <span className="absolute top-6 right-16 size-16 rounded-full border-[10px] border-spark/40" />
      <span className="relative text-sm font-bold text-ink-muted">{event.org.name}</span>
      <span className="relative mt-1 line-clamp-2 font-display text-2xl leading-tight font-extrabold tracking-[-0.02em] md:text-[34px]">
        {event.title}
      </span>
    </div>
  );
}

/** Teks bagikan: "{judul}: {tanggal dan jam WIB} di {tempat}" tanpa em-dash. */
export function shareText(event: Pick<EventDetail, "title" | "starts_at" | "ends_at" | "venue">) {
  const waktu = `${formatDateLong(event.starts_at)}, ${formatTimeRange(event.starts_at, event.ends_at)}`;
  return event.venue
    ? t("pub.share.textVenue", { judul: event.title, waktu, tempat: event.venue })
    : t("pub.share.text", { judul: event.title, waktu });
}

/**
 * Tombol Bagikan: Web Share API bila tersedia (AbortError diabaikan), selain itu salin tautan
 * kanonik /events/<slug> lalu toast.
 */
export function ShareButton({ event, className }: { event: EventDetail; className?: string }) {
  const [busy, setBusy] = useState(false);
  // Ref agar klik kedua saat lembar bagikan masih terbuka langsung diabaikan (state belum ter-render).
  const busyRef = useRef(false);
  const onShare = async () => {
    if (busyRef.current) return;
    const url = `${window.location.origin}/events/${event.slug}`;
    busyRef.current = true;
    setBusy(true);
    try {
      if (typeof navigator.share === "function") {
        try {
          // Tautan sengaja di dalam text (baris sendiri), bukan field url: sebagian target (WhatsApp,
          // "Salin" di iOS/Android) menempelkan url + text tanpa pemisah sehingga slug jadi rusak.
          await navigator.share({ title: event.title, text: `${shareText(event)}\n${url}` });
          return;
        } catch (err) {
          const name = (err as { name?: string } | null)?.name;
          // Dibatalkan pengguna atau lembar bagikan lain masih terbuka: jangan salin diam-diam.
          if (name === "AbortError" || name === "InvalidStateError") return;
          // Gagal lain (mis. NotAllowedError, data ditolak): jatuh ke salin tautan dengan toast.
        }
      }
      try {
        await navigator.clipboard.writeText(url);
        toast(t("pub.share.copied"));
      } catch {
        toast(t("pub.share.failed"), "warning");
      }
    } finally {
      busyRef.current = false;
      setBusy(false);
    }
  };
  return (
    <Button
      variant="inverse-outline"
      size="sm"
      onClick={() => void onShare()}
      aria-busy={busy || undefined}
      aria-label={t("pub.share.label", { judul: event.title })}
      className={className}
    >
      <ShareNetworkIcon aria-hidden="true" weight="bold" />
      {t("pub.share.btn")}
    </Button>
  );
}

/** Pemberitahuan event batal: waktu pembatalan (WIB), alasan panitia, dan arahan tanpa janji refund. */
export function CancelledNotice({ event }: { event: EventDetail }) {
  const regId = event.viewer?.registration_id;
  return (
    <section
      aria-labelledby="event-batal"
      className={cn(
        "flex flex-col gap-3 rounded-3xl border-2 border-destructive bg-destructive-subtle p-5 text-foreground md:p-7",
      )}
    >
      <h2
        id="event-batal"
        className="flex items-start gap-2.5 font-display text-xl leading-7 font-extrabold tracking-[-0.015em] text-destructive"
      >
        <XCircleIcon aria-hidden="true" weight="bold" className="mt-0.5 size-6 shrink-0" />
        {t("pub.cancelled.title")}
      </h2>
      {event.cancelled_at ? (
        <p className="font-semibold">
          {t("pub.cancelled.when", { tanggal_jam: formatDateTime(event.cancelled_at) })}
        </p>
      ) : null}
      {event.cancel_reason ? (
        <div>
          <p className="text-sm font-bold text-muted-foreground">{t("pub.cancelled.reason")}</p>
          <p className="mt-1 break-words whitespace-pre-line">{event.cancel_reason}</p>
        </div>
      ) : null}
      <p className="text-sm">{t("pub.cancelled.help")}</p>
      {regId ? (
        <Link
          to={`/app/pendaftaran/${regId}`}
          className={cn(linkClass, "inline-flex min-h-11 items-center self-start")}
        >
          {t("pub.cancelled.seeRegistration")}
        </Link>
      ) : null}
    </section>
  );
}
