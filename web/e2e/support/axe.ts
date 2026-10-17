import AxeBuilder from "@axe-core/playwright";
import { expect, type Page, test } from "@playwright/test";

/** Tag WCAG 2.0/2.1/2.2 A+AA (PLAN §7 Aksesibilitas, MASTER §13). */
export const TAGS = ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"];

/**
 * Jalankan axe pada keadaan halaman saat ini (viewport project, jadi viewport HP di project HP)
 * dan gagalkan tes bila ada pelanggaran serious atau critical, atau bila halaman bergulir
 * horizontal. Ringkasan dilampirkan sebagai `axe-<layar>.json`: URL, viewport, id aturan,
 * dampak, dan selektor, tanpa nilai isian.
 */
export async function expectNoSeriousViolations(page: Page, screen: string) {
  const results = await new AxeBuilder({ page }).withTags(TAGS).analyze();
  await test.info().attach(`axe-${screen}.json`, {
    body: JSON.stringify(
      {
        url: page.url(),
        viewport: page.viewportSize(),
        violations: results.violations.map((v) => ({
          id: v.id,
          impact: v.impact,
          help: v.help,
          nodes: v.nodes.length,
          targets: v.nodes.slice(0, 5).map((n) => n.target.join(" ")),
        })),
        passes: results.passes.length,
        incomplete: results.incomplete.length,
        // Butuh tinjauan manual (mis. kontras di atas latar yang tidak bisa dihitung axe).
        incompleteRules: results.incomplete.map((v) => ({
          id: v.id,
          nodes: v.nodes.length,
          targets: v.nodes.slice(0, 3).map((n) => n.target.join(" ")),
          reasons: v.nodes.slice(0, 3).map((n) => n.any[0]?.message ?? ""),
        })),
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
  // Reflow (WCAG 1.4.10, MASTER §15): halaman tidak bergulir horizontal di viewport project.
  const overflowX = await page.evaluate(
    () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
  );
  expect(overflowX, `${screen}: halaman bergulir horizontal ${overflowX}px`).toBeLessThanOrEqual(0);
}
