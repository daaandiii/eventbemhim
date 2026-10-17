// Ikon sengaja dipilih dari set yang sudah dipakai komponen bersama (StatusBadge, EventCard)
// agar bundel awal rute publik tidak membengkak; tiap ikon Phosphor membawa semua bobotnya.
import {
  ArrowRightIcon,
  CalendarBlankIcon,
  CertificateIcon,
  CheckCircleIcon,
  ClockIcon,
  CreditCardIcon,
  FlagIcon,
  type Icon,
  MapPinIcon,
  QrCodeIcon,
  TicketIcon,
  UserPlusIcon,
} from "@phosphor-icons/react";
import { useQuery } from "@tanstack/react-query";
import { useMemo } from "react";
import { Link } from "react-router";
import { api, unwrap } from "@/api/client";
import { useEvents } from "@/api/queries";
import type { EventSummary } from "@/api/types";
import { useAuth } from "@/auth/store";
import { ct } from "@/components/copy";
import { EventCard, isDemoEvent } from "@/components/EventCard";
import { GoogleButton, isInAppBrowser } from "@/components/GoogleButton";
import { PageHeading } from "@/components/PageHeading";
import { Perforation } from "@/components/Perforation";
import { EmptyState, ErrorState, Skeleton } from "@/components/States";
import { DemoChip, StatusBadge } from "@/components/StatusBadge";
import { buttonVariants } from "@/components/ui/button";
import { t } from "@/copy/id";
import {
  formatDateLong,
  formatDateShort,
  formatRupiah,
  formatTime,
  groupTicketCode,
} from "@/lib/idfmt";
import { usePageTitle } from "@/lib/usePageTitle";
import { cn } from "@/lib/utils";

/** Salinan tambahan beranda arah B. Sapaan "Anda", tanpa em-dash dan tanpa titik tengah. */
const homeCopy = {
  eyebrow: "Portal event kampus",
  ctaEvents: "Lihat event",
  payWith: "Bayar lewat",
  flowNote: "Lima langkah dalam satu akun",
  stepTicket: "Tiket QR terbit di akun Anda.",
  nearestLead: "Pilih event, daftar, lalu simpan tiket QR Anda.",
  pastTitle: "Sudah selesai",
  sampleTicket: "Contoh tiket",
} as const;

/** Lima langkah alur: label sama dengan stepper perjalanan peserta, isi dari copy beranda. */
const STEPS: { label: string; body: string; icon: Icon }[] = [
  { label: t("step.register"), body: t("home.how.1"), icon: UserPlusIcon },
  { label: t("step.pay"), body: t("home.how.2"), icon: CreditCardIcon },
  { label: t("step.ticket"), body: homeCopy.stepTicket, icon: QrCodeIcon },
  { label: t("step.attend"), body: t("home.how.3"), icon: CheckCircleIcon },
  { label: t("step.certificate"), body: t("home.how.4"), icon: CertificateIcon },
];

const PAY_CHANNELS = [t("pay.group.qris"), t("pay.group.va"), t("pay.group.ewallet")];

const RING_OUTER = 228;
const RING_INNER = 164;

/**
 * Pola cincin geometris arah B: lingkaran luar bertitik dan lingkaran dalam bergaris, mengikuti
 * currentColor dengan opasitas rendah. Dekoratif, dipakai di permukaan teal (hero beranda, pita
 * judul halaman publik lain, dan kepala kartu auth).
 * corner: seperempat cincin (busur kiri bawah) yang berpusat di pojok kanan atas wadah relative.
 * Busur digambar sebagai path, bukan circle terpotong, supaya kotak geometrinya tetap di dalam
 * wadah: tidak menimpa header sehingga axe tetap bisa menilai kontras tautan di atasnya, dan
 * tidak menyilang judul. Ukuran bisa ditimpa per breakpoint lewat className, mis. "xl:size-64".
 */
export function RingPattern({
  className,
  corner = false,
}: {
  className?: string;
  corner?: boolean;
}) {
  const outer = { stroke: "currentColor", strokeOpacity: 0.3, strokeWidth: 2 } as const;
  const dots = { strokeDasharray: "2 10", strokeLinecap: "round" } as const;
  const inner = { stroke: "currentColor", strokeOpacity: 0.18, strokeWidth: 2 } as const;
  const arc = (r: number) => `M${240 - r} 0A${r} ${r} 0 0 0 240 ${r}`;
  return (
    <svg
      aria-hidden="true"
      viewBox={corner ? "0 0 240 240" : "0 0 480 480"}
      fill="none"
      className={cn(
        "pointer-events-none",
        corner && "absolute top-0 right-0 size-24 sm:size-32",
        className,
      )}
    >
      {corner ? (
        <>
          <path d={arc(RING_OUTER)} {...outer} {...dots} />
          <path d={arc(RING_INNER)} {...inner} />
        </>
      ) : (
        <>
          <circle cx="240" cy="240" r={RING_OUTER} {...outer} {...dots} />
          <circle cx="240" cy="240" r={RING_INNER} {...inner} />
        </>
      )}
    </svg>
  );
}

/** "Sabtu, 17 Okt 2026" */
function dayDate(iso: string): string {
  return `${formatDateLong(iso).split(",")[0]}, ${formatDateShort(iso)}`;
}

/** Hash FNV-1a 32-bit: benih pola dekoratif yang stabil per event. */
function seedOf(text: string): number {
  let h = 0x811c9dc5;
  for (let i = 0; i < text.length; i++) {
    h ^= text.charCodeAt(i);
    h = Math.imul(h, 0x01000193);
  }
  return h >>> 0 || 1;
}

/** xorshift32: deret semu-acak deterministik di rentang [0, 1). */
function xorshift(seed: number): () => number {
  let x = seed;
  return () => {
    x ^= x << 13;
    x ^= x >>> 17;
    x ^= x << 5;
    return (x >>> 0) / 4294967296;
  };
}

const QR_MODULES = 21;
const FINDERS = [
  [0, 0],
  [QR_MODULES - 7, 0],
  [0, QR_MODULES - 7],
] as const;

/**
 * Pola mirip QR 21x21 untuk ilustrasi "Contoh tiket": tiga penanda sudut, garis timing, dan modul
 * semu-acak. Sengaja tanpa informasi format sehingga tidak bisa dipindai.
 */
function qrArtPath(seed: string): string {
  const rand = xorshift(seedOf(seed));
  const finderModule = (x: number, y: number): boolean | null => {
    for (const [ox, oy] of FINDERS) {
      const dx = x - ox;
      const dy = y - oy;
      if (dx < -1 || dx > 7 || dy < -1 || dy > 7) continue;
      // Pemisah putih satu modul di sekeliling penanda.
      if (dx < 0 || dy < 0 || dx > 6 || dy > 6) return false;
      return Math.max(Math.abs(dx - 3), Math.abs(dy - 3)) !== 2;
    }
    return null;
  };
  let d = "";
  for (let y = 0; y < QR_MODULES; y++) {
    for (let x = 0; x < QR_MODULES; x++) {
      const finder = finderModule(x, y);
      const on = finder ?? (y === 6 ? x % 2 === 0 : x === 6 ? y % 2 === 0 : rand() < 0.5);
      if (on) d += `M${x} ${y}h1v1h-1z`;
    }
  }
  return d;
}

const CODE_CHARS = "ABCDEFGHJKMNPQRSTUVWXYZ23456789";

/** Kode tiket contoh 4-4 yang diturunkan dari id event (ilustrasi, bukan tiket sungguhan). */
function sampleCode(seed: string): string {
  const rand = xorshift(seedOf(`${seed}:kode`));
  let code = "";
  for (let i = 0; i < 8; i++) code += CODE_CHARS[Math.floor(rand() * CODE_CHARS.length)];
  return groupTicketCode(code);
}

function QrArt({ seed, className }: { seed: string; className?: string }) {
  const d = useMemo(() => qrArtPath(seed), [seed]);
  return (
    <svg
      aria-hidden="true"
      viewBox={`0 0 ${QR_MODULES} ${QR_MODULES}`}
      shapeRendering="crispEdges"
      className={cn("text-qr-dark", className)}
    >
      <path d={d} fill="currentColor" />
    </svg>
  );
}

type MiniTone = "ink" | "spark" | "card";

/** Garis kerangka pengganti teks saat data event belum ada (tetap dekoratif, tanpa data palsu). */
function PlaceholderLines({ tone }: { tone: MiniTone }) {
  const bar = { ink: "bg-white/20", spark: "bg-ink/15", card: "bg-muted" }[tone];
  return (
    <div className="flex flex-col gap-2.5">
      <span className={cn("block h-6 w-20 rounded-full", bar)} />
      <span className={cn("block h-4 w-11/12 rounded-full", bar)} />
      <span className={cn("block h-4 w-2/3 rounded-full", bar)} />
      <span className={cn("block h-3 w-1/2 rounded-full", bar)} />
    </div>
  );
}

/** Kartu mini miring di hero: ink dengan chip harga, atau lime dengan chip sisa kursi. */
function MiniCard({
  tone,
  event,
  className,
}: {
  tone: "ink" | "spark";
  event?: EventSummary;
  className?: string;
}) {
  const ink = tone === "ink";
  let chip = "";
  if (event) {
    if (ink) chip = event.is_free ? t("event.free") : formatRupiah(event.price_idr);
    else
      chip =
        event.seats_available > 0
          ? t("event.seatsLeft", { n: event.seats_available })
          : t("cta.full");
  }
  return (
    <div
      className={cn(
        "rounded-[22px] px-5 pt-[18px] pb-5 shadow-overlay",
        ink ? "bg-ink text-ink-foreground" : "bg-spark text-spark-foreground",
        className,
      )}
    >
      {event ? (
        <>
          <span
            className={cn(
              "inline-flex h-6 items-center rounded-full px-2.5 text-xs font-extrabold",
              ink ? "bg-spark text-spark-foreground" : "bg-ink text-ink-foreground",
            )}
          >
            {chip}
          </span>
          <p className="mt-2.5 line-clamp-2 font-display text-xl leading-[1.12] font-extrabold tracking-[-0.01em]">
            {event.title}
          </p>
          <p
            className={cn(
              "mt-2.5 text-[12.5px] leading-tight",
              ink ? "font-semibold text-ink-muted" : "font-bold",
            )}
          >
            {dayDate(event.starts_at)}
          </p>
        </>
      ) : (
        <PlaceholderLines tone={tone} />
      )}
    </div>
  );
}

/** Tiket contoh putih: chip siap dipindai, judul, waktu, perforasi tegak, pola QR, kode contoh. */
function MiniTicket({ event, className }: { event?: EventSummary; className?: string }) {
  const seed = event?.id ?? "eventbemhim";
  return (
    <div
      className={cn(
        "flex overflow-hidden rounded-3xl bg-card text-card-foreground shadow-overlay",
        className,
      )}
    >
      <div className="min-w-0 flex-1 py-[18px] pr-[18px] pl-5">
        <span className="inline-flex h-[26px] items-center gap-1.5 rounded-full bg-spark px-2.5 text-[11.5px] font-extrabold text-spark-foreground">
          <QrCodeIcon weight="bold" className="size-3.5 shrink-0" />
          {t("journey.ready_to_scan.title")}
        </span>
        {event ? (
          <>
            <p className="mt-2.5 line-clamp-2 font-display text-[19px] leading-[1.12] font-extrabold tracking-[-0.015em]">
              {event.title}
            </p>
            <div className="mt-2.5 flex flex-col gap-[3px] text-[12.5px] leading-tight font-semibold text-meta">
              <span className="flex items-center gap-[7px]">
                <CalendarBlankIcon weight="bold" className="size-3.5 shrink-0 text-primary" />
                {dayDate(event.starts_at)}
              </span>
              <span className="flex min-w-0 items-center gap-[7px]">
                <ClockIcon weight="bold" className="size-3.5 shrink-0 text-primary" />
                <span className="truncate">
                  {formatTime(event.starts_at)}
                  {event.venue ? `, ${event.venue}` : ""}
                </span>
              </span>
            </div>
          </>
        ) : (
          <div className="mt-3">
            <PlaceholderLines tone="card" />
          </div>
        )}
      </div>
      <Perforation orientation="vertical" notchClassName="bg-primary" />
      <div className="flex w-28 shrink-0 flex-col items-center justify-center gap-2 px-3 py-4">
        <QrArt seed={seed} className="size-[84px]" />
        <span className="font-mono text-xs leading-none font-bold tracking-[0.1em] whitespace-nowrap text-primary">
          {sampleCode(seed)}
        </span>
        <span className="text-[11px] leading-none font-semibold whitespace-nowrap text-muted-foreground">
          {homeCopy.sampleTicket}
        </span>
      </div>
    </div>
  );
}

/**
 * Tumpukan tiket mini miring di atas pola cincin (desktop). Seluruhnya dekoratif (aria-hidden);
 * isi diambil dari event terdekat milik API, bukan data tertanam.
 */
function HeroTickets({ events }: { events: EventSummary[] }) {
  const [front, left, right] = events;
  return (
    <div
      aria-hidden="true"
      className="relative mx-auto hidden h-[380px] w-full max-w-[27.5rem] lg:block"
    >
      <RingPattern className="absolute top-1/2 left-1/2 size-[480px] -translate-x-1/2 -translate-y-1/2" />
      <MiniCard tone="ink" event={left} className="absolute top-3.5 left-0 w-[228px] -rotate-8" />
      <MiniCard tone="spark" event={right} className="absolute top-0 right-0 w-[220px] rotate-7" />
      <MiniTicket
        event={front}
        className="absolute bottom-1.5 left-1/2 w-[368px] max-w-full -translate-x-1/2 -rotate-3"
      />
    </div>
  );
}

/** Hero teal penuh: judul putih dengan frasa lime, subjudul, CTA lime, dan CTA sekunder bergaris. */
function Hero({ events, authenticated }: { events: EventSummary[]; authenticated: boolean }) {
  const [head, ...tail] = t("home.title").split(" ");
  const inApp = typeof navigator !== "undefined" && isInAppBrowser(navigator.userAgent);
  const secondary = authenticated ? (
    <Link
      to="/app"
      className={buttonVariants({ variant: "inverse-outline", size: "lg", block: "mobile" })}
    >
      <TicketIcon aria-hidden="true" weight="bold" />
      {t("nav.myTickets")}
    </Link>
  ) : inApp ? (
    // Google tidak bisa dipakai di in-app browser; halaman Masuk menjelaskan cara membukanya.
    <Link
      to="/login"
      className={buttonVariants({ variant: "inverse-outline", size: "lg", block: "mobile" })}
    >
      {t("nav.login")}
    </Link>
  ) : (
    <GoogleButton tone="inverse" returnTo="/app" className="h-14 text-base sm:w-auto sm:px-6" />
  );

  return (
    <section className="surface-inverse relative overflow-hidden bg-primary text-primary-foreground">
      <RingPattern corner className="lg:hidden" />
      <div className="relative mx-auto grid w-full max-w-[72rem] items-center gap-12 px-4 pt-8 pb-28 sm:px-6 md:pt-12 md:pb-32 lg:grid-cols-[minmax(0,1fr)_26rem] lg:px-8 lg:pt-10 xl:grid-cols-[minmax(0,1fr)_27.5rem]">
        <div className="flex min-w-0 flex-col items-start">
          <p className="inline-flex min-h-[34px] items-center gap-2.5 rounded-full bg-ink py-1 pr-4 pl-3 text-[13.5px] font-bold text-ink-foreground">
            <span aria-hidden="true" className="size-[9px] shrink-0 rounded-full bg-spark" />
            {homeCopy.eyebrow}
          </p>
          <PageHeading display className="mt-5 text-white">
            {head} <span className="block text-spark">{tail.join(" ")}</span>
          </PageHeading>
          <p className="mt-5 max-w-[34rem] text-lg leading-relaxed text-ink-muted">
            {t("home.lead")}
          </p>
          <div className="mt-8 flex w-full flex-col gap-3 sm:w-auto sm:flex-row sm:flex-wrap">
            <Link
              to="/events"
              className={buttonVariants({ variant: "primary", size: "lg", block: "mobile" })}
            >
              {homeCopy.ctaEvents}
              <ArrowRightIcon aria-hidden="true" weight="bold" />
            </Link>
            {secondary}
          </div>
          <div className="mt-6 flex flex-wrap items-center gap-2 text-[13px]">
            <span aria-hidden="true" className="mr-1 font-semibold text-ink-muted">
              {homeCopy.payWith}
            </span>
            <ul aria-label={homeCopy.payWith} className="flex flex-wrap gap-2">
              {PAY_CHANNELS.map((label) => (
                <li
                  key={label}
                  className="inline-flex h-[30px] items-center rounded-full border-[1.5px] border-white/45 px-3 font-bold text-white"
                >
                  {label}
                </li>
              ))}
            </ul>
          </div>
        </div>
        <HeroTickets events={events} />
      </div>
    </section>
  );
}

/** Strip alur 5 langkah bernomor lime, kartu putih yang menumpang tepi bawah hero. */
function FlowStrip() {
  return (
    <section
      aria-labelledby="cara-ikut"
      className="relative z-10 mx-auto -mt-16 w-full max-w-[72rem] px-4 sm:px-6 lg:px-8"
    >
      <div className="rounded-3xl bg-card p-5 text-card-foreground shadow-raised sm:p-6">
        <div className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
          <h2
            id="cara-ikut"
            className="font-display text-[22px] leading-7 font-extrabold tracking-[-0.015em]"
          >
            {t("home.how.title")}
          </h2>
          <p className="text-sm font-semibold text-muted-foreground">{homeCopy.flowNote}</p>
        </div>
        <ol className="mt-5 grid gap-5 sm:grid-cols-2 lg:grid-cols-5 lg:gap-6">
          {STEPS.map((step, i) => (
            <li key={step.label} className="flex items-start gap-3.5 lg:flex-col lg:gap-3">
              <span className="relative inline-flex size-[52px] shrink-0 items-center justify-center rounded-[18px] bg-muted text-primary">
                <step.icon aria-hidden="true" weight="bold" className="size-6" />
                <span className="absolute -top-[7px] -right-[7px] inline-flex size-6 items-center justify-center rounded-full border-2 border-card bg-spark font-display text-xs leading-none font-extrabold text-spark-foreground tabular-nums">
                  {i + 1}
                </span>
              </span>
              <span className="min-w-0 pt-0.5 lg:pt-0">
                <span className="block font-display text-lg leading-tight font-bold">
                  {step.label}
                </span>
                <span className="mt-1 block text-sm leading-[1.45] text-muted-foreground">
                  {step.body}
                </span>
              </span>
            </li>
          ))}
        </ol>
      </div>
    </section>
  );
}

/**
 * Kerangka grid kartu saat memuat; satu kartu di HP, tiga di layar xl. Grid kartu event baru tiga
 * kolom di xl agar baris harga dan CTA kartu tidak berdesakan di lebar 1024.
 */
function CardsLoading() {
  return (
    <>
      <p role="status" className="sr-only">
        {t("loading.generic")}
      </p>
      <div aria-hidden="true" className="grid grid-cols-1 gap-6 md:grid-cols-2 xl:grid-cols-3">
        <Skeleton className="h-[25rem] rounded-3xl" />
        <Skeleton className="hidden h-[25rem] rounded-3xl md:block" />
        <Skeleton className="hidden h-[25rem] rounded-3xl xl:block" />
      </div>
    </>
  );
}

/** Baris event yang sudah selesai: ubin ikon ink, chip status, judul, meta, satu tautan detail. */
function PastEventRow({ event }: { event: EventSummary }) {
  const closed = event.status === "closed";
  const TileIcon = closed ? CertificateIcon : CalendarBlankIcon;
  return (
    <article className="group relative flex flex-wrap items-center justify-between gap-x-6 gap-y-4 rounded-3xl bg-card px-5 py-[18px] text-card-foreground shadow-card transition-shadow duration-200 hover:shadow-raised md:px-[22px]">
      <div className="flex min-w-0 flex-[1_1_26rem] items-center gap-4">
        <span
          aria-hidden="true"
          className="inline-flex size-14 shrink-0 items-center justify-center rounded-[18px] bg-ink text-spark"
        >
          <TileIcon weight="bold" className="size-[26px]" />
        </span>
        <div className="min-w-0">
          <div className="flex flex-wrap items-center gap-2">
            <StatusBadge tone="neutral" icon={CheckCircleIcon} label={ct("card.ended")} size="sm" />
            {isDemoEvent(event) ? <DemoChip /> : null}
          </div>
          <h3 className="mt-1.5 font-display text-xl leading-tight font-bold tracking-[-0.01em] group-hover:underline group-hover:decoration-2 group-hover:underline-offset-4">
            {event.title}
          </h3>
          <ul className="mt-1.5 flex flex-wrap gap-x-[18px] gap-y-1 text-sm text-meta">
            <li className="inline-flex min-w-0 items-center gap-2">
              <FlagIcon aria-hidden="true" weight="bold" className="size-4 shrink-0 text-primary" />
              {event.org.name}
            </li>
            <li className="inline-flex items-center gap-2">
              <CalendarBlankIcon
                aria-hidden="true"
                weight="bold"
                className="size-4 shrink-0 text-primary"
              />
              {formatDateShort(event.starts_at)}
            </li>
            {event.venue ? (
              <li className="inline-flex min-w-0 items-center gap-2">
                <MapPinIcon
                  aria-hidden="true"
                  weight="bold"
                  className="size-4 shrink-0 text-primary"
                />
                {event.venue}
              </li>
            ) : null}
          </ul>
        </div>
      </div>
      <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
        {closed ? (
          <StatusBadge
            tone="ink"
            icon={CertificateIcon}
            label={t("journey.certificate_issued.title")}
          />
        ) : null}
        <Link
          to={`/events/${event.slug}`}
          aria-label={ct("card.viewLabel", { judul: event.title })}
          className={cn(
            buttonVariants({ variant: "secondary", size: "sm" }),
            "after:absolute after:inset-0 after:rounded-3xl",
          )}
        >
          {ct("card.view")}
          <ArrowRightIcon aria-hidden="true" weight="bold" />
        </Link>
      </div>
    </article>
  );
}

/** Event yang sudah lewat (API when=past); bagian disembunyikan bila kosong atau gagal dimuat. */
function usePastEvents() {
  return useQuery({
    queryKey: ["events", "past"] as const,
    queryFn: () =>
      unwrap(api.GET("/api/v1/events", { params: { query: { when: "past", limit: 3 } } })),
    staleTime: 5 * 60_000,
  });
}

const sectionShell = "mx-auto w-full max-w-[72rem] px-4 sm:px-6 lg:px-8";

/**
 * Beranda arah B "Teal Berani" (B-Beranda): hero teal penuh dengan tumpukan tiket mini, strip alur
 * 5 langkah, grid "Event terdekat", lalu baris "Sudah selesai". Semua event dari API.
 */
export default function Beranda() {
  usePageTitle();
  const { status } = useAuth();
  const { data, isPending, isError, error, refetch } = useEvents();
  const pastQuery = usePastEvents();
  const now = Date.now();
  const upcoming = (data?.items ?? [])
    .filter((e) => e.status === "published" && new Date(e.ends_at).getTime() > now)
    .sort((a, b) => a.starts_at.localeCompare(b.starts_at));
  const past = (pastQuery.data?.items ?? [])
    .filter(
      (e) =>
        e.status === "closed" || (e.status === "published" && new Date(e.ends_at).getTime() <= now),
    )
    .sort((a, b) => b.starts_at.localeCompare(a.starts_at))
    .slice(0, 3);

  return (
    <div className="flex flex-col pb-16 md:pb-20">
      <Hero events={upcoming} authenticated={status === "authenticated"} />
      <FlowStrip />

      <section aria-labelledby="terdekat" className={cn(sectionShell, "mt-12 md:mt-14")}>
        <div className="flex flex-wrap items-end justify-between gap-x-6 gap-y-2">
          <div className="min-w-0">
            <h2
              id="terdekat"
              className="font-display text-[30px] leading-[1.05] font-extrabold tracking-[-0.025em] md:text-[42px]"
            >
              {t("home.nearest")}
            </h2>
            <p className="mt-2 text-base text-muted-foreground">{homeCopy.nearestLead}</p>
          </div>
          <Link
            to="/events"
            className="inline-flex min-h-11 items-center gap-2 text-[15px] font-bold text-primary underline decoration-2 underline-offset-[5px] hover:text-primary-hover"
          >
            {t("btn.seeAll")}
            <ArrowRightIcon aria-hidden="true" weight="bold" className="size-[18px] shrink-0" />
          </Link>
        </div>
        <div className="mt-6">
          {isPending ? (
            <CardsLoading />
          ) : isError ? (
            <ErrorState error={error} onRetry={() => void refetch()} />
          ) : upcoming.length === 0 ? (
            <EmptyState icon={CalendarBlankIcon} body={t("home.empty")} />
          ) : (
            <ul className="grid grid-cols-1 gap-6 md:grid-cols-2 xl:grid-cols-3">
              {upcoming.slice(0, 6).map((event) => (
                <li key={event.id} className="grid">
                  <EventCard event={event} />
                </li>
              ))}
            </ul>
          )}
        </div>
      </section>

      {past.length > 0 ? (
        <section aria-labelledby="sudah-selesai" className={cn(sectionShell, "mt-12")}>
          <h2
            id="sudah-selesai"
            className="font-display text-[26px] leading-tight font-extrabold tracking-[-0.02em]"
          >
            {homeCopy.pastTitle}
          </h2>
          <ul className="mt-4 flex flex-col gap-3">
            {past.map((event) => (
              <li key={event.id}>
                <PastEventRow event={event} />
              </li>
            ))}
          </ul>
        </section>
      ) : null}
    </div>
  );
}
