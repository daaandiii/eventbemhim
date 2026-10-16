import { PageHeading } from "@/components/PageHeading";
import { config } from "@/config";
import { t } from "@/copy/id";
import { privasi } from "@/copy/privasi";
import { formatDateLong } from "@/lib/idfmt";
import { usePageTitle } from "@/lib/usePageTitle";

function fill(text: string): string {
  return text
    .replace("{PDP_CONTROLLER_NAME}", config.pdpControllerName)
    .replace("{PDP_CONTACT_EMAIL}", config.pdpContactEmail);
}

function Section({ id, title, items }: { id: string; title: string; items: readonly string[] }) {
  return (
    <section aria-labelledby={id} className="flex flex-col gap-3">
      <h2 id={id} className="font-display text-2xl font-bold">
        {title}
      </h2>
      <ul className="flex list-disc flex-col gap-2 pl-6 text-base">
        {items.map((item) => (
          <li key={item}>{fill(item)}</li>
        ))}
      </ul>
    </section>
  );
}

/** /privasi: Pemberitahuan Privasi lengkap (PLAN §8.4), termasuk daftar prosesor dan Cloudflare. */
export default function Privasi() {
  usePageTitle(t("privacy.title"));
  const s = privasi.sections;
  return (
    <article className="mx-auto flex w-full max-w-[40rem] flex-col gap-10 px-4 py-12 sm:px-6">
      <header className="flex flex-col gap-3">
        <PageHeading>{t("privacy.title")}</PageHeading>
        <p className="text-lg text-muted-foreground">{privasi.lead}</p>
        <p className="text-sm text-muted-foreground">
          {privasi.versionLabel
            .replace("{versi}", config.privacyNotice.version)
            .replace("{tanggal}", formatDateLong(`${config.privacyNotice.date}T00:00:00+07:00`))}
        </p>
      </header>
      <Section id="pengendali" title={s.controller} items={privasi.controller} />
      <Section id="data" title={s.data} items={privasi.data} />
      <Section id="tujuan" title={s.purposes} items={privasi.purposes} />
      <section aria-labelledby="prosesor" className="flex flex-col gap-3">
        <h2 id="prosesor" className="font-display text-2xl font-bold">
          {s.processors}
        </h2>
        <ul className="flex flex-col gap-3">
          {privasi.processors.map((p) => (
            <li key={p.name} className="rounded-lg border border-border bg-card p-4">
              <p className="text-base font-bold">{p.name}</p>
              <dl className="mt-2 grid gap-1 text-sm">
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
      <section aria-labelledby="kontak" className="flex flex-col gap-3">
        <h2 id="kontak" className="font-display text-2xl font-bold">
          {s.contact}
        </h2>
        <p className="text-base">
          {config.pdpContactEmail ? fill(privasi.contact) : privasi.contactFallback}
        </p>
      </section>
    </article>
  );
}
