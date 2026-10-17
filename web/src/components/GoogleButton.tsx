import { ArrowSquareOutIcon } from "@phosphor-icons/react";
import { CopyButton } from "@/components/CopyButton";
import { Alert } from "@/components/States";
import { buttonVariants } from "@/components/ui/button";
import { t } from "@/copy/id";
import { cn } from "@/lib/utils";

/** Logo G resmi Google (warna asli, tidak diwarnai ulang). */
function GoogleG() {
  return (
    <svg aria-hidden="true" viewBox="0 0 48 48" className="size-5 shrink-0">
      <path
        fill="#FFC107"
        d="M43.611 20.083H42V20H24v8h11.303c-1.649 4.657-6.08 8-11.303 8-6.627 0-12-5.373-12-12s5.373-12 12-12c3.059 0 5.842 1.154 7.961 3.039l5.657-5.657C34.046 6.053 29.268 4 24 4 12.955 4 4 12.955 4 24s8.955 20 20 20 20-8.955 20-20c0-1.341-.138-2.65-.389-3.917z"
      />
      <path
        fill="#FF3D00"
        d="m6.306 14.691 6.571 4.819C14.655 15.108 18.961 12 24 12c3.059 0 5.842 1.154 7.961 3.039l5.657-5.657C34.046 6.053 29.268 4 24 4 16.318 4 9.656 8.337 6.306 14.691z"
      />
      <path
        fill="#4CAF50"
        d="M24 44c5.166 0 9.86-1.977 13.409-5.192l-6.19-5.238A11.91 11.91 0 0 1 24 36c-5.202 0-9.619-3.317-11.283-7.946l-6.522 5.025C9.505 39.556 16.227 44 24 44z"
      />
      <path
        fill="#1976D2"
        d="M43.611 20.083H42V20H24v8h11.303a12.04 12.04 0 0 1-4.087 5.571l.003-.002 6.19 5.238C36.971 39.205 44 34 44 24c0-1.341-.138-2.65-.389-3.917z"
      />
    </svg>
  );
}

/**
 * Masuk dengan Google: navigasi penuh ke /api/v1/auth/google/login (server menyetel cookie
 * OAuth lalu redirect ke Google). Dinonaktifkan di in-app browser. Pil 48px; tone inverse
 * untuk permukaan teal/ink (garis putih, logo G tetap di lingkaran putih).
 */
export function GoogleButton({
  returnTo = "/app",
  disabled = false,
  tone = "default",
  className,
}: {
  returnTo?: string;
  disabled?: boolean;
  tone?: "default" | "inverse";
  className?: string;
}) {
  // Server hanya menerima return_to berawalan /app, /panel, atau /events.
  const target = /^\/(app|panel|events)(\/|$|\?)/.test(returnTo) ? returnTo : "/app";
  const href = `/api/v1/auth/google/login?return_to=${encodeURIComponent(target)}`;
  const cls = cn(
    "inline-flex h-12 w-full items-center justify-center gap-3 rounded-full border-2 px-5 text-[15px] font-bold transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring",
    tone === "inverse"
      ? "border-white bg-transparent text-white hover:bg-white/12"
      : "border-border bg-card text-foreground hover:border-input hover:bg-background",
    className,
  );
  const logo =
    tone === "inverse" ? (
      <span className="inline-flex size-7 shrink-0 items-center justify-center rounded-full bg-white">
        <GoogleG />
      </span>
    ) : (
      <GoogleG />
    );
  if (disabled) {
    return (
      <button
        type="button"
        disabled
        className={cn(
          cls,
          "cursor-not-allowed border-transparent bg-muted text-muted-foreground hover:border-transparent hover:bg-muted",
        )}
      >
        {logo}
        {t("auth.google")}
      </button>
    );
  }
  return (
    <a href={href} className={cls}>
      {logo}
      {t("auth.google")}
    </a>
  );
}

/**
 * Deteksi in-app browser dari user agent: Instagram, FBAN/FBAV, Line, TikTok, WhatsApp, dan
 * Android WebView generik (penanda "; wv)", dipakai banyak aplikasi lain). Google menolak OAuth
 * di WebView sehingga tombol Google dinonaktifkan dan pengguna diarahkan ke peramban.
 */
export function isInAppBrowser(ua: string): boolean {
  return /Instagram|FBAN|FBAV|FB_IAB|\bLine\/|TikTok|musical_ly|Bytedance|WhatsApp|; wv\)/i.test(
    ua,
  );
}

export type InAppPlatform = "android" | "ios" | "other";

/** Platform untuk langkah keluar dari in-app browser. iPadOS baru melapor sebagai Macintosh. */
export function inAppPlatform(ua: string): InAppPlatform {
  if (/Android/i.test(ua)) return "android";
  if (/iPhone|iPad|iPod/i.test(ua) || (/Macintosh/i.test(ua) && /Mobile/i.test(ua))) return "ios";
  return "other";
}

/**
 * URL intent:// Android yang membuka alamat yang sama di Chrome. Bila Chrome tidak terpasang,
 * browser_fallback_url membuka alamat aslinya.
 */
export function chromeIntentUrl(href: string): string {
  const url = new URL(href);
  const scheme = url.protocol.replace(":", "");
  return `intent://${url.host}${url.pathname}${url.search}${url.hash}#Intent;scheme=${scheme};package=com.android.chrome;S.browser_fallback_url=${encodeURIComponent(href)};end`;
}

/**
 * Peringatan in-app browser (BL-71): Android mendapat tombol "Buka di Chrome" (intent://) plus
 * salin tautan; iOS dan lainnya salin tautan untuk ditempel di Safari/Chrome.
 */
export function InAppBrowserNotice({
  context = "login",
  ua = typeof navigator === "undefined" ? "" : navigator.userAgent,
  href = typeof window === "undefined" ? "" : window.location.href,
  className,
}: {
  context?: "login" | "link";
  ua?: string;
  href?: string;
  className?: string;
}) {
  const platform = inAppPlatform(ua);
  const step =
    platform === "android"
      ? t("auth.inApp.stepAndroid")
      : platform === "ios"
        ? t("auth.inApp.stepIos")
        : t("auth.inApp.stepOther");
  let intent: string | null = null;
  if (platform === "android" && href) {
    try {
      intent = chromeIntentUrl(href);
    } catch {
      intent = null;
    }
  }
  return (
    <Alert tone="warning" title={t("auth.inApp.title")} className={className}>
      <p>
        {context === "link" ? t("auth.inApp.reasonLink") : t("auth.inApp.reasonLogin")} {step}
      </p>
      <div className="mt-3 flex flex-wrap gap-2">
        {intent ? (
          <a href={intent} className={buttonVariants({ variant: "teal", size: "md" })}>
            <ArrowSquareOutIcon aria-hidden="true" weight="bold" />
            {t("auth.inApp.openChrome")}
          </a>
        ) : null}
        <CopyButton value={href} label={t("auth.inApp.copy")} copiedLabel={t("btn.linkCopied")} />
      </div>
    </Alert>
  );
}
