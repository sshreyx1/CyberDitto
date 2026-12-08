import AxeBuilder from "@axe-core/playwright";
import { expect, test, type Page } from "@playwright/test";
import { presetTheme } from "./mock-api";
import { SITE_PAGES } from "./pages";

// The public site and the offline demo. Neither may talk to the API: the
// marketing pages are static, and the demo is served by a mock service
// worker in the browser (docs/adr/0018-website-and-demo.md).

const WCAG_TAGS = ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"];
const API = "http://localhost:8080";

async function expectNoSeriousViolations(page: Page, label: string) {
  const results = await new AxeBuilder({ page }).withTags(WCAG_TAGS).analyze();
  const serious = results.violations.filter((v) => v.impact === "serious" || v.impact === "critical");
  const summary = serious.map((v) => `${v.id} (${v.impact}): ${v.help} — ${v.nodes.map((n) => n.target.join(" ")).slice(0, 3).join(" | ")}`);
  expect(summary, `axe violations on ${label}`).toEqual([]);
}

/** Records (and blocks) every request to the real API origin. */
async function forbidApi(page: Page): Promise<string[]> {
  const hits: string[] = [];
  await page.context().route(`${API}/**`, (route) => {
    hits.push(route.request().url());
    return route.abort();
  });
  return hits;
}

for (const theme of ["dark", "light"] as const) {
  test.describe(`site, ${theme} theme`, () => {
    test.beforeEach(async ({ page }) => {
      await presetTheme(page, theme);
    });

    for (const p of SITE_PAGES) {
      test(`${p.path} renders and passes axe`, async ({ page }) => {
        const hits = await forbidApi(page);
        await page.goto(p.path);
        await expect(page.getByRole("heading", { level: 1, name: p.h1 })).toBeVisible();
        await expect(page.locator("html")).toHaveAttribute("data-theme", theme);
        await expect(page.getByRole("contentinfo")).toContainText("not open source");
        await expectNoSeriousViolations(page, `${p.path} (${theme})`);
        expect(hits, "marketing pages must not call the API").toEqual([]);
      });
    }

    test("demo opens the console offline and passes axe", async ({ page }) => {
      const hits = await forbidApi(page);
      await page.goto("/demo");
      await page.waitForURL("**/overview");
      await expect(page.getByTestId("demo-badge")).toBeVisible();
      await expect(page.getByText("Top gaps").first()).toBeVisible();
      await expect(page.getByRole("region", { name: "Guided tour" })).toBeVisible();
      await expect(page.getByRole("note").filter({ hasText: "Authorised testing only." }).first()).toBeVisible();
      await expect(page.locator("html")).toHaveAttribute("data-theme", theme);
      await expectNoSeriousViolations(page, `/demo overview (${theme})`);
      expect(hits, "the demo must not call the API").toEqual([]);
    });
  });
}

test.describe("demo", () => {
  test("the guided tour walks every step without touching the API", async ({ page }) => {
    const hits = await forbidApi(page);
    await page.goto("/demo");
    await page.waitForURL("**/overview");
    const tour = page.getByRole("region", { name: "Guided tour" });
    await expect(tour).toBeVisible();

    const steps = [/\/assets\//, /\/twins/, /\/assessments\//, /\/emulation\/runs\//, /\/assessments\//, /\/diff\?against=/];
    for (const url of steps) {
      await tour.getByRole("button", { name: "Next" }).click();
      await expect(page).toHaveURL(url);
      await expect(page.getByTestId("demo-badge")).toBeVisible();
    }
    await expect(page.getByText("Controls that changed status").first()).toBeVisible();
    await tour.getByRole("button", { name: "Finish" }).click();
    await expect(tour).toBeHidden();
    expect(hits).toEqual([]);
  });

  test("console pages outside the tour load from the mock worker", async ({ page }) => {
    const hits = await forbidApi(page);
    await page.goto("/demo");
    await page.waitForURL("**/overview");
    await page.getByRole("button", { name: "Close the tour" }).click();
    await page.goto("/emulation");
    await expect(page.getByText("3 · Authorise and run")).toBeVisible();
    expect(hits).toEqual([]);
  });

  test("reset restarts the demo and exit leaves it", async ({ page }) => {
    const hits = await forbidApi(page);
    await page.goto("/demo");
    await page.waitForURL("**/overview");
    await page.getByRole("button", { name: "Reset demo" }).click();
    await page.waitForURL("**/overview");
    await expect(page.getByRole("region", { name: "Guided tour" })).toBeVisible();
    await page.getByRole("button", { name: "Exit demo" }).click();
    await page.waitForURL((u) => u.pathname === "/");
    await expect(page.getByRole("heading", { level: 1 })).toContainText("Attack your twin");
    expect(await page.evaluate(() => sessionStorage.getItem("cd-demo"))).toBeNull();
    expect(hits).toEqual([]);
  });
});

test.describe("docs", () => {
  test("static search finds a section and navigates to it", async ({ page }) => {
    await page.goto("/docs");
    await page.keyboard.press("/");
    await page.getByRole("combobox").fill("os_denied");
    const results = page.getByRole("listbox", { name: "Search results" });
    await expect(results.getByRole("option").first()).toBeVisible();
    await page.keyboard.press("Enter");
    await expect(page).toHaveURL(/\/docs\/outcome-classification/);
  });

  test("the sitemap and robots are generated", async ({ request }) => {
    const sitemap = await (await request.get("/sitemap.xml")).text();
    expect(sitemap).toContain("/how-it-works");
    expect(sitemap).toContain("/docs/outcome-classification");
    expect(sitemap).not.toContain("/overview");
    const robots = await (await request.get("/robots.txt")).text();
    expect(robots).toContain("Disallow: /overview");
    const og = await request.get("/opengraph-image");
    expect(og.headers()["content-type"]).toContain("image/png");
  });
});
