import AxeBuilder from "@axe-core/playwright";
import { expect, test, type Page } from "@playwright/test";
import { assets, copilotThreads, NOW, runs } from "./fixtures/data";
import { mockApi, presetTheme } from "./mock-api";
import { PAGES } from "./pages";

const WCAG_TAGS = ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"];

async function expectNoSeriousViolations(page: Page, label: string) {
  const results = await new AxeBuilder({ page }).withTags(WCAG_TAGS).analyze();
  const serious = results.violations.filter((v) => v.impact === "serious" || v.impact === "critical");
  const summary = serious.map((v) => `${v.id} (${v.impact}): ${v.help} — ${v.nodes.map((n) => n.target.join(" ")).slice(0, 3).join(" | ")}`);
  expect(summary, `axe violations on ${label}`).toEqual([]);
}

for (const theme of ["dark", "light"] as const) {
  test.describe(`${theme} theme`, () => {
    test.beforeEach(async ({ page }) => {
      await page.clock.setFixedTime(new Date(NOW));
      await presetTheme(page, theme);
      await mockApi(page);
    });

    for (const p of PAGES) {
      test(`${p.name} renders and passes axe`, async ({ page }) => {
        await page.goto(p.path);
        await expect(page.getByText(p.ready).first()).toBeVisible();
        await expect(page.locator("html")).toHaveAttribute("data-theme", theme);
        if (!p.standalone) {
          // MASTER_PLAN §6.4 invariant 10: the notice is on every console page.
          await expect(page.getByRole("note").filter({ hasText: "Authorised testing only." }).first()).toBeVisible();
        }
        await expectNoSeriousViolations(page, `${p.name} (${theme})`);
      });
    }
  });
}

test.describe("empty workspace", () => {
  test.beforeEach(async ({ page }) => {
    await mockApi(page, { empty: true });
  });

  for (const [path, text] of [
    ["/overview", "Add the first machine you want to assess."],
    ["/assets", "No assets yet"],
    ["/twins", "No twins yet"],
    ["/assessments", "No assessments yet"],
  ] as const) {
    test(`${path} shows an empty state`, async ({ page }) => {
      await page.goto(path);
      await expect(page.getByText(text).first()).toBeVisible();
      await expectNoSeriousViolations(page, `${path} (empty)`);
    });
  }
});

test.describe("API errors", () => {
  test("pages show an error instead of hanging", async ({ page }) => {
    await mockApi(page, { failing: true });
    // (Next.js also renders an empty role=alert route announcer, hence the filter.)
    await page.goto("/assets");
    await expect(page.getByRole("alert").filter({ hasText: "Internal Server Error" })).toBeVisible();
    await page.goto("/overview");
    await expect(page.getByRole("alert").filter({ hasText: "Some data could not be loaded" })).toBeVisible();
  });
});

test.describe("console interactions", () => {
  test.beforeEach(async ({ page }) => {
    await page.clock.setFixedTime(new Date(NOW));
    await mockApi(page);
  });

  test("command palette navigates and searches loaded entities", async ({ page }) => {
    await page.goto("/overview");
    await expect(page.getByText("Top gaps")).toBeVisible();
    await page.keyboard.press("Control+k");
    const palette = page.getByRole("dialog", { name: "Command palette" });
    await expect(palette).toBeVisible();
    await page.keyboard.type("kiosk");
    await expect(palette.getByRole("option", { name: /kiosk-03/ })).toBeVisible();
    await page.keyboard.press("Enter");
    await expect(page).toHaveURL(new RegExp(`/assets/${assets[2]!.id}$`));
  });

  test("keyboard shortcuts: help dialog and go-to", async ({ page }) => {
    await page.goto("/overview");
    await expect(page.getByText("Top gaps")).toBeVisible();
    await page.keyboard.press("?");
    await expect(page.getByRole("dialog", { name: "Help and shortcuts" })).toBeVisible();
    await page.keyboard.press("Escape");
    await page.keyboard.press("g");
    await page.keyboard.press("t");
    await expect(page).toHaveURL(/\/twins$/);
  });

  test("theme toggle switches and persists", async ({ page }) => {
    await page.goto("/assets");
    await expect(page.locator("html")).toHaveAttribute("data-theme", "dark");
    await page.getByRole("button", { name: "Switch to light theme" }).click();
    await expect(page.locator("html")).toHaveAttribute("data-theme", "light");
    await page.reload();
    await expect(page.locator("html")).toHaveAttribute("data-theme", "light");
  });

  test("findings table filters, groups and opens the evidence drawer", async ({ page }) => {
    await page.goto(PAGES.find((p) => p.name === "assessment-detail")!.path);
    await page.getByRole("radio", { name: /Failed/ }).click();
    await expect(page.getByText("6 of 16 controls")).toBeVisible();
    await page.getByRole("button", { name: "LSA protection (RunAsPPL) is enabled" }).click();
    const drawer = page.getByRole("dialog", { name: "LSA protection (RunAsPPL) is enabled" });
    await expect(drawer).toBeVisible();
    await expect(drawer.getByText("Observed (from the snapshot)")).toBeVisible();
    await expectNoSeriousViolations(page, "evidence drawer");
    await page.keyboard.press("Escape");
    await page.getByRole("combobox", { name: "Group rows" }).click();
    await page.getByRole("option", { name: "Category" }).click();
    await expect(page.getByRole("button", { name: /Privilege/ })).toBeVisible();
  });

  test("ATT&CK heatmap opens a technique drawer", async ({ page }) => {
    await page.goto("/attack");
    await page.getByRole("button", { name: /^T1003\.001 .*Missed/ }).click();
    const drawer = page.getByRole("dialog");
    await expect(drawer.getByText("Failed controls that enable it (1)")).toBeVisible();
    await expect(page).toHaveURL(/technique=T1003\.001/);
    await expectNoSeriousViolations(page, "technique drawer");
  });

  test("live run keeps the kill switch visible and enabled", async ({ page }) => {
    await page.goto(PAGES.find((p) => p.name === "run-live")!.path);
    await expect(page.getByRole("button", { name: "Kill switch: abort and revert" })).toBeEnabled();
  });

  test("finished run still shows the kill switch, disabled", async ({ page }) => {
    await page.goto(PAGES.find((p) => p.name === "run-detail")!.path);
    await expect(page.getByRole("button", { name: "Kill switch: abort and revert" })).toBeDisabled();
  });

  test("twin builder walks asset, snapshot and review", async ({ page }) => {
    await page.goto("/twins");
    await page.getByRole("button", { name: "New twin" }).first().click();
    const sheet = page.getByRole("dialog", { name: "Build a twin" });
    await sheet.getByRole("radio", { name: /lab-ws-01/ }).click();
    await sheet.getByRole("button", { name: "Continue" }).click();
    await expect(sheet.getByRole("radio", { name: /v3/ })).toHaveAttribute("aria-checked", "true");
    await sheet.getByRole("button", { name: "Continue" }).click();
    await expect(sheet.getByRole("button", { name: "Build twin" })).toBeVisible();
    await expectNoSeriousViolations(page, "twin builder");
  });

  test("twin fidelity drawer lists mismatches and known gaps", async ({ page }) => {
    await page.goto("/twins");
    await page.getByRole("button", { name: "Fidelity" }).click();
    const sheet = page.getByRole("dialog", { name: "Fidelity report" });
    await expect(sheet.getByText("13 of 14 compared")).toBeVisible();
    await expect(sheet.getByText("ConsentPromptBehaviorAdmin")).toBeVisible();
    await expect(sheet.getByText("Known gaps")).toBeVisible();
    await expectNoSeriousViolations(page, "fidelity drawer");
  });

  test("run evidence drawer explains the outcome", async ({ page }) => {
    await page.goto(PAGES.find((p) => p.name === "run-detail")!.path);
    await page.getByRole("button", { name: /^Evidence for / }).click();
    const sheet = page.getByRole("dialog");
    await expect(sheet.getByText("Defender raised an alert, but the command still completed.")).toBeVisible();
    await expect(sheet.getByText("1116")).toBeVisible();
    await expectNoSeriousViolations(page, "evidence drawer");
  });

  test("a verify run's fix plan ties each attack to its fixes, and the rates explain themselves", async ({ page }) => {
    const verify = runs.find((r) => r.verify_fixes && r.verification)!;
    await page.goto(`/emulation/runs/${verify.id}#fix-plan`);
    const plan = page.getByRole("region", { name: "What to fix, from this run's attacks" });
    await expect(plan).toBeVisible();
    await expect(plan.getByText("Dump LSASS with a signed helper")).toBeVisible();
    await expect(plan.getByText("credited").first()).toBeVisible();
    await expect(plan.getByRole("button", { name: /Fix script: \d+ proven fix/ })).toBeVisible();
    await page.getByRole("button", { name: "What Visible means" }).first().click();
    await expect(page.getByText("How it is counted").first()).toBeVisible();
    await expectNoSeriousViolations(page, "run fix plan");
  });

  test("a campaign run shows the attack path, the facts passed, and chain breakers", async ({ page }) => {
    const campaign = runs.find((r) => r.scenario_id === "chain-foothold")!;
    await page.goto(`/emulation/runs/${campaign.id}`);
    const path = page.getByRole("region", { name: "Attack path" });
    await expect(path).toBeVisible();
    // Steps in order with their tactic labels.
    await expect(path.getByText("Discovery").first()).toBeVisible();
    await expect(path.getByText("Credential Access").first()).toBeVisible();
    await expect(path.getByText("Persistence").first()).toBeVisible();
    // A typed fact produced by one step and consumed by a later one.
    await expect(path.getByText("hive_path").first()).toBeVisible();
    await expect(path.getByText("task_command").first()).toBeVisible();
    await expect(path.getByText("The whole chain ran.")).toBeVisible();
    // Chain breakers rank the fixes; the explanation opens from the info button.
    await expect(path.getByRole("heading", { name: "Chain breakers" })).toBeVisible();
    await expect(path.getByText("LAN Manager password hashes are not stored")).toBeVisible();
    await page.getByRole("button", { name: "What chain breakers means" }).click();
    await expect(path.getByText(/only as strong as its weakest link/)).toBeVisible();
    await expectNoSeriousViolations(page, "attack path (completed)");
  });

  test("a broken campaign chain says where it stopped and which control broke it", async ({ page }) => {
    const broken = runs.find((r) => r.scenario_id === "chain-blindspot")!;
    await page.goto(`/emulation/runs/${broken.id}`);
    const path = page.getByRole("region", { name: "Attack path" });
    await expect(path.getByText("The chain stopped here")).toBeVisible();
    await expect(path.getByText("The chain broke at step 2.")).toBeVisible();
    await expect(path.getByText("CD-FW-001").first()).toBeVisible();
    await expect(path.getByText("not reached")).toBeVisible();
    await expectNoSeriousViolations(page, "attack path (broken)");
  });

  test("the attack & verify picker offers kill-chain campaigns", async ({ page }) => {
    await page.goto("/emulation");
    const picker = page.getByRole("radiogroup", { name: "Kill-chain campaigns" });
    await expect(picker).toBeVisible();
    await picker.getByRole("radio", { name: /Foothold to persistence/ }).click();
    // Picking a campaign shows its ordered steps with step numbers and tactics.
    await expect(page.getByText("Step · Technique")).toBeVisible();
    await expect(page.getByText("Credential Access", { exact: false }).first()).toBeVisible();
    await expectNoSeriousViolations(page, "campaign picker");
  });

  test("machine page shows changes since the last scan, proven fixes undone first", async ({ page }) => {
    await page.goto(`/assets/${assets[0]!.id}`);
    const panel = page.getByRole("region", { name: "Changes since the last scan" });
    await expect(panel.getByText("2 fixes the twin proved have been undone")).toBeVisible();
    const rows = panel.getByRole("list", { name: "Settings that changed" }).locator(":scope > li");
    await expect(rows).toHaveCount(5);
    // Undone proven fixes, then the other regression, then improvements.
    await expect(rows.nth(0)).toContainText("LSA protection (RunAsPPL) is enabled");
    await expect(rows.nth(0)).toContainText("A fix the twin proved has been undone");
    await expect(rows.nth(0)).toContainText("stopped the attack Dump LSASS with a signed helper");
    await expect(rows.nth(1)).toContainText("made Windows log the attack Enumerate local users");
    await expect(rows.nth(2)).toContainText("Windows Firewall is on for every profile");
    await expect(rows.nth(2)).not.toContainText("A fix the twin proved");
    await expect(rows.nth(3)).toContainText("Got better");
    await expectNoSeriousViolations(page, "changes since the last scan");
  });

  test("a machine with no scans says how to start tracking changes", async ({ page }) => {
    await page.goto(`/assets/${assets[2]!.id}`);
    const panel = page.getByRole("region", { name: "Changes since the last scan" });
    await expect(panel.getByText("No scans yet")).toBeVisible();
    await expect(panel.getByText(/start tracking changes/)).toBeVisible();
  });

  test("Home flags a machine whose latest scan undid a proven fix", async ({ page }) => {
    await page.goto("/overview");
    const alert = page.getByRole("region", { name: "Settings that got worse since the previous scan" });
    const row = alert.getByRole("link", { name: /lab-ws-01: 2 fixes the twin proved have been undone/ });
    await expect(row).toBeVisible();
    await expect(alert.getByRole("link")).toHaveCount(1);
    await row.click();
    await expect(page).toHaveURL(new RegExp(`/assets/${assets[0]!.id}#changes$`));
    await expect(page.getByRole("region", { name: "Changes since the last scan" }).getByText("2 fixes the twin proved have been undone")).toBeVisible();
  });

  test("Copilot stays hidden while it is turned off", async ({ page }) => {
    await page.goto("/overview");
    await expect(page.getByText("Top gaps")).toBeVisible();
    await expect(page.getByRole("link", { name: "Ditto" })).toHaveCount(0);
    await expect(page.getByRole("button", { name: "Ask Ditto" })).toHaveCount(0);
  });
});

test.describe("Copilot", () => {
  test.beforeEach(async ({ page }) => {
    await page.clock.setFixedTime(new Date(NOW));
    await mockApi(page, { copilot: true });
  });

  test("full view shows a cited answer and an approval card", async ({ page }) => {
    await page.goto(`/copilot?thread=${copilotThreads[0]!.id}`);
    await expect(page.getByRole("link", { name: /Evidence E1/ })).toBeVisible();
    const card = page.getByRole("region", { name: "Proposed emulation run" });
    await expect(card.getByRole("button", { name: "Approve and start" })).toBeDisabled();
    await card.getByRole("checkbox").click();
    await expect(card.getByRole("button", { name: "Approve and start" })).toBeEnabled();
    await expectNoSeriousViolations(page, "copilot page");
  });

  test("side panel opens from the top bar and closes with Escape", async ({ page }) => {
    await page.goto("/overview");
    await expect(page.getByRole("link", { name: "Ditto" })).toBeVisible();
    await page.getByRole("button", { name: "Ask Ditto" }).click();
    const panel = page.getByRole("complementary", { name: "Ditto" });
    await expect(panel.getByText("Hi, I'm Ditto")).toBeVisible();
    await expectNoSeriousViolations(page, "copilot panel");
    await page.keyboard.press("Escape");
    await expect(panel).toHaveCount(0);
  });
});

test.describe("first run", () => {
  test("a new workspace gets the welcome guide, once", async ({ page }) => {
    await mockApi(page, { empty: true, welcome: true });
    await page.goto("/overview");
    const guide = page.getByRole("dialog", { name: "Welcome guide" });
    await expect(guide).toBeVisible();
    await expect(guide.getByRole("heading", { name: "Welcome to CyberDitto" })).toBeVisible();
    for (let i = 0; i < 6; i++) await guide.getByRole("button", { name: "Next" }).click();
    await guide.getByRole("button", { name: "Start with step 1" }).click();
    await expect(guide).toBeHidden();
    await page.reload();
    await expect(page.getByText("Collect: scan the machine").first()).toBeVisible();
    await expect(page.getByRole("dialog", { name: "Welcome guide" })).toBeHidden();
  });
});
