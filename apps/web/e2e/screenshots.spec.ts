import path from "node:path";
import { expect, test } from "@playwright/test";
import { NOW } from "./fixtures/data";
import { mockApi, presetTheme } from "./mock-api";
import { PAGES } from "./pages";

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
