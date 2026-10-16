export const SANDBOX_BANNER_TEXT = "Prototipe tugas kuliah, pembayaran mode sandbox";

/** Banner wajib: status selalu ikon + label (PLAN §7). */
export function SandboxBanner() {
  return (
    <div
      role="note"
      className="flex items-center justify-center gap-2 border-b border-border bg-warning-surface px-4 py-2 text-center text-sm font-semibold text-warning"
    >
      <svg
        aria-hidden="true"
        viewBox="0 0 24 24"
        width="18"
        height="18"
        fill="none"
        stroke="currentColor"
        strokeWidth="2"
        strokeLinecap="round"
        strokeLinejoin="round"
        className="shrink-0"
      >
        <circle cx="12" cy="12" r="10" />
        <path d="M12 16v-4" />
        <path d="M12 8h.01" />
      </svg>
      <span>{SANDBOX_BANNER_TEXT}</span>
    </div>
  );
}
