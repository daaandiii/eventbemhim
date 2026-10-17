import { PageHeading } from "@/components/PageHeading";
import { config } from "@/config";
import { t } from "@/copy/id";
import { privasi } from "@/copy/privasi";
import { formatDateLong } from "@/lib/idfmt";
import { usePageTitle } from "@/lib/usePageTitle";
import { RingPattern } from "@/pages/Beranda";

function fill(text: string): string {
  return text
    .replace("{PDP_CONTROLLER_NAME}", config.pdpControllerName)
    .replace("{PDP_CONTACT_EMAIL}", config.pdpContactEmail);
}

const sectionCls = "flex flex-col gap-3 py-8 first:pt-0 last:pb-0";
const headingCls = "font-display text-2xl leading-tight font-extrabold tracking-[-0.02em]";

function Section({ id, title, items }: { id: string; title: string; items: readonly string[] }) {
  return (
    <section aria-labelledby={id} className={sectionCls}>
      <h2 id={id} className={headingCls}>
        {title}
      </h2>
      <ul className="flex list-disc flex-col gap-2 pl-6 text-base leading-relaxed marker:text-primary">
        {items.map((item) => (
          <li key={item}>{fill(item)}</li>
        ))}
      </ul>
    </section>
  );
}

/**
 * /privasi arah B: pita teal berisi judul, ringkasan, dan versi; isi dalam satu kartu putih yang
 * menumpang tepi pita. Termasuk daftar prosesor dan Cloudflare (PLAN §8.4).
 */
export default function Privasi() {
  usePageTitle(t("privacy.title"));
  const s = privasi.sections;
  return (
    <article className="pb-16 md:pb-20">
      <header className="surface-inverse relative overflow-hidden bg-primary text-primary-foreground">
        <RingPattern corner className="lg:size-56" />
        <div className="relative mx-auto flex w-full max-w-[48rem] flex-col gap-4 px-4 pt-8 pb-20 sm:px-6 md:pt-12 md:pb-24">
          <PageHeading className="text-white">{t("privacy.title")}</PageHeading>
          <p className="text-lg leading-relaxed text-ink-muted">{privasi.lead}</p>
          <p className="text-sm font-semibold text-ink-muted">
            {privasi.versionLabel
              .replace("{versi}", config.privacyNotice.version)
              .replace("{tanggal}", formatDateLong(`${config.privacyNotice.date}T00:00:00+07:00`))}
          </p>
        </div>
      </header>
      <div className="relative z-10 mx-auto -mt-14 w-full max-w-[48rem] px-4 sm:px-6">
        <div className="flex flex-col divide-y divide-border rounded-3xl bg-card px-5 py-7 text-card-foreground shadow-raised sm:px-8 md:px-10 md:py-10">
          <Section id="pengendali" title={s.controller} items={privasi.controller} />
          <Section id="data" title={s.data} items={privasi.data} />
          <Section id="tujuan" title={s.purposes} items={privasi.purposes} />
          <section aria-labelledby="prosesor" className={sectionCls}>
            <h2 id="prosesor" className={headingCls}>
              {s.processors}
            </h2>
            <ul className="grid gap-3 sm:grid-cols-2">
              {privasi.processors.map((p) => (
                <li key={p.name} className="rounded-2xl bg-background p-4">
                  <p className="font-display text-lg leading-snug font-bold">{p.name}</p>
                  <dl className="mt-2 grid gap-1.5 text-sm leading-5">
                    <div>
                      <dt className="inline font-bold text-muted-foreground">
                        {privasi.processorColumns.role}:{" "}
                      </dt>
                      <dd className="inline">{p.role}</dd>
                    </div>
                    <div>
                      <dt className="inline font-bold text-muted-foreground">
                        {privasi.processorColumns.data}:{" "}
                      </dt>
                      <dd className="inline">{p.data}</dd>
                    </div>
                    <div>
                      <dt className="inline font-bold text-muted-foreground">
                        {privasi.processorColumns.location}:{" "}
                      </dt>
                      <dd className="inline">{p.location}</dd>
                    </div>
                  </dl>
                </li>
              ))}
            </ul>
          </section>
          <Section id="retensi" title={s.retention} items={privasi.retention} />
          <Section id="hak" title={s.rights} items={privasi.rights} />
          <Section id="keamanan" title={s.security} items={privasi.security} />
          <Section id="prototipe" title={s.prototype} items={privasi.prototype} />
          <section aria-labelledby="kontak" className={sectionCls}>
            <h2 id="kontak" className={headingCls}>
              {s.contact}
            </h2>
            <p className="text-base leading-relaxed">
              {config.pdpContactEmail ? fill(privasi.contact) : privasi.contactFallback}
            </p>
          </section>
        </div>
      </div>
    </article>
  );
}
