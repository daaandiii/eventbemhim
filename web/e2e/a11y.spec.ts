import AxeBuilder from "@axe-core/playwright";
import { expect, type Page, test } from "@playwright/test";
import { apiContext, apiLogin, orgIdFor } from "./support/api";
import { accounts, SEED_EVENT_SLUG } from "./support/env";
import { loginUI, waitH1 } from "./support/ui";

/**
 * axe di 6 layar kunci (PLAN §7 Aksesibilitas, M7): 0 pelanggaran serious/critical.
 * Tag WCAG 2.0/2.1/2.2 A+AA. Hasil lengkap dilampirkan sebagai JSON per layar.
 */
const TAGS = ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"];

async function expectNoSeriousViolations(page: Page, screen: string) {
  const results = await new AxeBuilder({ page }).withTags(TAGS).analyze();
  await test.info().attach(`axe-${screen}.json`, {
    body: JSON.stringify(
      {
        url: page.url(),
        violations: results.violations.map((v) => ({
          id: v.id,
          impact: v.impact,
          help: v.help,
          nodes: v.nodes.length,
          targets: v.nodes.slice(0, 5).map((n) => n.target.join(" ")),
        })),
        passes: results.passes.length,
        incomplete: results.incomplete.length,
      },
      null,
      2,
    ),
    contentType: "application/json",
  });
  const blocking = results.violations.filter(
    (v) => v.impact === "serious" || v.impact === "critical",
  );
  const summary = blocking
    .map((v) => `${v.id} (${v.impact}, ${v.nodes.length} node): ${v.nodes[0]?.target.join(" ")}`)
    .join("\n");
  expect(blocking, `${screen}: pelanggaran serious/critical\n${summary}`).toEqual([]);
}

test("a11y beranda", async ({ page }) => {
  await page.goto("/");
  await waitH1(page);
  await expectNoSeriousViolations(page, "beranda");
});

test("a11y detail event", async ({ page }) => {
  await page.goto(`/events/${SEED_EVENT_SLUG}`);
  await waitH1(page);
  await expect(page.getByText("Rp25.000").first()).toBeVisible();
  await expectNoSeriousViolations(page, "detail-event");
});

test("a11y login", async ({ page }) => {
  await page.goto("/login");
  await waitH1(page, "Masuk");
  await expectNoSeriousViolations(page, "login");
});

test("a11y /app peserta", async ({ page }) => {
  await loginUI(page, accounts.peserta);
  await expect(page).toHaveURL(/\/app(\/|\?|$)/);
  await waitH1(page);
  await expectNoSeriousViolations(page, "app");
});

test("a11y panel dashboard", async ({ page }) => {
  const api = await apiContext();
  const token = await apiLogin(api, accounts.panitia);
  const org = await orgIdFor(api, token, accounts.orgSlug);
  await api.dispose();
  await loginUI(page, accounts.panitia, `/panel/${org.id}`);
  await waitH1(page);
  await expect(page.getByText("Pendaftar", { exact: true }).first()).toBeVisible();
  await expectNoSeriousViolations(page, "panel-dashboard");
});

test("a11y scanner gerbang", async ({ page }) => {
  await page.goto("/absensi/pasang");
  await expect(page.locator("#home-title")).toBeVisible();
  await expect(page.locator("#enroll-form")).toBeVisible();
  await expectNoSeriousViolations(page, "scanner");
});
