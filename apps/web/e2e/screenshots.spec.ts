import path from "node:path";
import { expect, test } from "@playwright/test";
import { copilotThreads, NOW } from "./fixtures/data";
import { mockApi, presetTheme } from "./mock-api";
import { PAGES, SITE_PAGES } from "./pages";

// Public site: the first screen of each page, and the offline demo with its tour.
const SITE_SHOTS = ["home", "product", "how-it-works", "security", "docs-outcomes"];

for (const theme of ["dark", "light"] as const) {
  for (const name of SITE_SHOTS) {
    const p = SITE_PAGES.find((x) => x.name === name)!;
    test(`site ${name} (${theme})`, async ({ page }) => {
      await presetTheme(page, theme);
      await page.goto(p.path);
      await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
      await page.evaluate(() => document.fonts.ready);
      await page.waitForTimeout(400);
      await page.screenshot({ path: path.join(OUT, `site-${name}-${theme}.png`) });
    });
  }

  test(`demo (${theme})`, async ({ page }) => {
    await presetTheme(page, theme);
    await page.goto("/demo");
    await page.waitForURL("**/overview");
    await expect(page.getByText("Top gaps").first()).toBeVisible();
    await expect(page.getByRole("region", { name: "Guided tour" })).toBeVisible();
    await page.evaluate(() => document.fonts.ready);
    await page.waitForTimeout(400);
    await page.screenshot({ path: path.join(OUT, `demo-${theme}.png`) });
  });
}

// Writes README screenshots from the mocked (synthetic) API into
// docs/screenshots/. Run with `pnpm --filter @cyberditto/web screenshots`.
const OUT = path.resolve(__dirname, "../../../docs/screenshots");
const SHOTS = ["login", "overview", "assets", "twins", "assessment-detail", "emulation", "run-live", "attack"];

for (const theme of ["dark", "light"] as const) {
  for (const name of SHOTS) {
    const p = PAGES.find((x) => x.name === name)!;
    test(`${name} (${theme})`, async ({ page }) => {
      await page.clock.setFixedTime(new Date(NOW));
      await presetTheme(page, theme);
      await mockApi(page);
      await page.goto(p.path);
      await expect(page.getByText(p.ready).first()).toBeVisible();
      // Let skeletons settle and fonts load.
      await page.evaluate(() => document.fonts.ready);
      await page.waitForTimeout(400);
      await page.screenshot({ path: path.join(OUT, `${name}-${theme}.png`) });
    });
  }
}

// The Copilot is off by default, so its shots enable it explicitly.
for (const theme of ["dark", "light"] as const) {
  test(`copilot (${theme})`, async ({ page }) => {
    await page.clock.setFixedTime(new Date(NOW));
    await presetTheme(page, theme);
    await mockApi(page, { copilot: true });
    await page.goto(`/copilot?thread=${copilotThreads[0]!.id}`);
    await expect(page.getByRole("region", { name: "Proposed emulation run" })).toBeVisible();
    await page.evaluate(() => document.fonts.ready);
    await page.waitForTimeout(400);
    await page.screenshot({ path: path.join(OUT, `copilot-${theme}.png`) });
  });

  test(`copilot panel (${theme})`, async ({ page }) => {
    await page.clock.setFixedTime(new Date(NOW));
    await presetTheme(page, theme);
    await mockApi(page, { copilot: true });
    await page.goto("/overview");
    await expect(page.getByText("Top gaps").first()).toBeVisible();
    await page.getByRole("button", { name: "Ask Copilot" }).click();
    await page.evaluate(() => document.fonts.ready);
    await page.waitForTimeout(400);
    await page.screenshot({ path: path.join(OUT, `copilot-panel-${theme}.png`) });
  });
}
