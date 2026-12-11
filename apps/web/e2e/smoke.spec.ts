import AxeBuilder from "@axe-core/playwright";
import { expect, test, type Page } from "@playwright/test";
import { readFileSync } from "node:fs";
import { assessments, assets, baselineValidations, copilotThreads, NOW, runs } from "./fixtures/data";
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
    await page.goto("/attack?view=matrix");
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

  test("a finished run offers Run again instead of the kill switch, and splits into sections", async ({ page }) => {
    await page.goto(PAGES.find((p) => p.name === "run-detail")!.path);
    await expect(page.getByRole("button", { name: /Kill switch/ })).toHaveCount(0);
    await expect(page.getByRole("link", { name: "Run again" })).toHaveAttribute("href", /\/emulation\?twin=/);
    const sections = page.getByRole("tablist", { name: "Run sections" });
    await expect(sections.getByRole("tab", { name: /^Results/ })).toHaveAttribute("aria-selected", "true");
    await sections.getByRole("tab", { name: "Log and safety checks" }).click();
    await expect(page).toHaveURL(/#log$/);
    await expect(page.getByRole("log", { name: "Run log" })).toBeVisible();
    await expectNoSeriousViolations(page, "run sections");
  });

  test("a live run keeps the kill switch on screen", async ({ page }) => {
    await page.goto(PAGES.find((p) => p.name === "run-live")!.path);
    await expect(page.getByRole("button", { name: /Kill switch/ })).toBeEnabled();
    await expect(page.getByRole("link", { name: "Run again" })).toHaveCount(0);
  });

  test("run evidence drawer explains the outcome", async ({ page }) => {
    await page.goto(PAGES.find((p) => p.name === "run-detail")!.path);
    await page.getByRole("button", { name: /^Evidence for / }).click();
    const sheet = page.getByRole("dialog");
    await expect(sheet.getByText("Defender raised an alert, but the command still completed.")).toBeVisible();
    await expect(sheet.getByText("1116")).toBeVisible();
    await expectNoSeriousViolations(page, "evidence drawer");
  });

  test("a run shows the public detection rules that fire on the twin's events, and time to alert", async ({ page }) => {
    await page.goto(`${PAGES.find((p) => p.name === "run-detail")!.path}#detections`);
    const rules = page.getByRole("region", { name: "Public detection rules on this twin's events" });
    await expect(rules.getByText("1 of 3 attacks that raised no alert would have been caught by at least one public rule.")).toBeVisible();
    await expect(rules.getByText("3 public detection rules would have caught this on your twin.")).toBeVisible();
    await expect(rules.getByText("Suspicious Encoded PowerShell Command Line")).toBeVisible();
    await expect(rules.getByText("No rule could check this attack: the twin recorded no events for it.").first()).toBeVisible();
    await expect(rules.getByText("CD-AUD-001").first()).toBeVisible();
    await rules.getByRole("button", { name: "Show rule" }).first().click();
    await expect(rules.getByText(/^Sigma rule/)).toBeVisible();
    await page.getByRole("button", { name: "What public detection rules means" }).click();
    await expect(page.getByRole("link", { name: /Detection Rule License 1\.1/ })).toBeVisible();
    const alarm = page.getByRole("region", { name: "How fast the twin raised the alarm" });
    await expect(alarm.getByText("2 s").first()).toBeVisible();
    await expect(alarm.getByText("Microsoft Defender Antivirus").first()).toBeVisible();
    await expectNoSeriousViolations(page, "detection rules");
  });

  test("a verify run's fix plan ties each attack to its fixes, and the rates explain themselves", async ({ page }) => {
    const verify = runs.find((r) => r.verify_fixes && r.verification)!;
    await page.goto(`/emulation/runs/${verify.id}#fix-plan`);
    const plan = page.getByRole("region", { name: "What to fix, from this run's attacks" });
    await expect(plan).toBeVisible();
    await expect(plan.getByText("Dump LSASS with a signed helper")).toBeVisible();
    await expect(plan.getByText("credited").first()).toBeVisible();
    await expect(plan.getByRole("button", { name: /Fix script: \d+ proven fix/ })).toBeVisible();
    // The rates live on the Results tab.
    await page.getByRole("tab", { name: /^Results/ }).click();
    await page.getByRole("button", { name: "What Visible means" }).first().click();
    await expect(page.getByText("How it is counted").first()).toBeVisible();
    await expectNoSeriousViolations(page, "run fix plan");
  });

  test("a campaign run shows the attack path, the facts passed, and chain breakers", async ({ page }) => {
    const campaign = runs.find((r) => r.scenario_id === "chain-foothold")!;
    await page.goto(`/emulation/runs/${campaign.id}#attack-path`);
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
    await page.goto(`/emulation/runs/${broken.id}#attack-path`);
    const path = page.getByRole("region", { name: "Attack path" });
    await expect(path.getByText("The chain stopped here")).toBeVisible();
    await expect(path.getByText("The chain broke at step 2.")).toBeVisible();
    await expect(path.getByText("CD-FW-001").first()).toBeVisible();
    await expect(path.getByText("not reached")).toBeVisible();
    await expectNoSeriousViolations(page, "attack path (broken)");
  });

  test("the attack & verify picker offers kill-chain campaigns", async ({ page }) => {
    await page.goto("/emulation");
    await page.getByRole("radiogroup", { name: "Run type" }).getByRole("radio", { name: /Follow an attack chain/ }).click();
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

  test("machine page schedules scans, trends results and offers a re-test for an undone proven fix", async ({ page }) => {
    await page.goto(`/assets/${assets[0]!.id}`);
    const schedule = page.getByRole("region", { name: "Scheduled scans" });
    await expect(schedule.getByText("Every Monday at 09:00 (Europe/London)")).toBeVisible();
    const recent = schedule.getByRole("list", { name: "Recent scheduled scans" }).locator(":scope > li");
    await expect(recent).toHaveCount(2);
    await expect(recent.nth(0)).toContainText("Proven fix undone");

    const fixes = page.getByRole("region", { name: "Proven fixes and re-tests" });
    await expect(fixes.getByRole("list", { name: "Proven fixes" }).locator(":scope > li")).toHaveCount(5);
    await expect(fixes.getByText("The last scheduled scan undid 2 proven fixes")).toBeVisible();
    await expect(fixes.getByText(/does not cover them/)).toBeVisible();
    const auth = fixes.getByRole("region", { name: "Standing authorisation: active" });
    await expect(auth).toContainText("At most 2 runs per week");
    await expect(auth.getByRole("list", { name: "Runs started under this authorisation" })).toContainText("keep validating");
    await fixes.getByRole("button", { name: "How standing authorisations work" }).click();
    await expect(fixes.getByText(/The Copilot can.t create one or start its runs/)).toBeVisible();

    const trend = page.getByRole("region", { name: "Trend" });
    await expect(trend.getByText("Posture score")).toBeVisible();
    await expect(trend.getByRole("img", { name: /^Prevented: \d+%(, \d+%)+, oldest first$/ })).toBeVisible();
    await expectNoSeriousViolations(page, "continuous validation panels");

    // Re-test now runs exactly the undone fixes' proving attacks, once the statement is acknowledged.
    await fixes.getByRole("alert").getByRole("button", { name: "Re-test now" }).click();
    const dialog = page.getByRole("dialog", { name: "Re-test 2 proven fixes" });
    const attacks = dialog.getByRole("list", { name: "Attacks to run" }).locator(":scope > li");
    await expect(attacks).toHaveCount(2);
    await expect(attacks.nth(0)).toContainText("Dump LSASS with a signed helper");
    await expect(attacks.nth(1)).toContainText("Enumerate local users");
    const start = dialog.getByRole("button", { name: "Run preflight and start" });
    await expect(start).toBeDisabled();
    await dialog.getByRole("checkbox", { name: "I acknowledge the authorisation statement" }).click();
    await expect(start).toBeEnabled();
    await expectNoSeriousViolations(page, "re-test dialog");
  });

  test("a machine whose scans were uploaded can't be scanned on a schedule", async ({ page }) => {
    await page.goto(`/assets/${assets[1]!.id}`);
    const schedule = page.getByRole("region", { name: "Scheduled scans" });
    await expect(schedule.getByText("Can't scan on a schedule: upload a new scan")).toBeVisible();
    await expect(schedule.getByText(/Every scan of this machine was uploaded/)).toBeVisible();
    await expect(page.getByRole("region", { name: "Proven fixes and re-tests" }).getByText("No fix proved on a twin of this machine yet")).toBeVisible();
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

test.describe("threat groups, tests to run next, D3FEND and exports", () => {
  test.beforeEach(async ({ page }) => {
    await page.clock.setFixedTime(new Date(NOW));
    await mockApi(page);
  });

  test("a threat group is labelled as technique overlap and preselects its tests", async ({ page }) => {
    await page.goto("/attack/groups");
    await expect(page.getByText("Technique overlap, not an emulation of this group:").first()).toBeVisible();
    await page.getByPlaceholder("Name, alias or G-ID").fill("Fancy Bear");
    await page.getByRole("button", { name: "APT28", exact: true }).click();
    await expect(page).toHaveURL(/group=G0007/);
    await expect(page.getByRole("region", { name: "APT28 techniques on the ATT&CK matrix" })).toBeVisible();
    await page.getByRole("button", { name: "What Catalog can test means" }).click();
    await expect(page.getByText(/techniques MITRE lists for APT28 have at least one test/)).toBeVisible();
    await expectNoSeriousViolations(page, "threat group detail");
    await page.getByRole("link", { name: "Run the tests for this group's techniques" }).click();
    await expect(page).toHaveURL(/\/emulation\?.*tests=/);
    const picked = page.getByRole("region", { name: /Picked tests/ });
    await expect(picked.getByText("technique overlap, not an emulation of the group")).toBeVisible();
    await expect(picked.getByRole("list", { name: "Picked tests" }).getByRole("listitem").first()).toBeVisible();
    await expectNoSeriousViolations(page, "attack & verify with picked tests");
  });

  test("a run suggests tests to run next, each with a reason, and preselects them", async ({ page }) => {
    const verify = runs.find((r) => r.verify_fixes && r.verification)!;
    await page.goto(`/emulation/runs/${verify.id}#next-tests`);
    const next = page.getByRole("region", { name: "Tests to run next" });
    await expect(next.getByText("Dump LSASS with comsvcs MiniDump")).toBeVisible();
    await expect(next.getByText("T1003.001 was blocked after the fixes. Does this variant get past the same defence?")).toBeVisible();
    await expect(next.getByText(/No result yet for T1110, and CD-ACC-003/)).toBeVisible();
    await expect(next.getByText("Add a Run key")).toBeVisible();
    await expectNoSeriousViolations(page, "tests to run next");
    await next.getByRole("link", { name: /Preselect \d+ tests on Attack & verify/ }).click();
    await expect(page).toHaveURL(new RegExp(`twin=${verify.twin_id}.*tests=`));
    await expect(page.getByRole("list", { name: "Picked tests" }).getByText("Dump LSASS with comsvcs MiniDump")).toBeVisible();
  });

  test("fixes carry D3FEND labels and export a hashed proof pack and issue text", async ({ page }) => {
    const verify = runs.find((r) => r.verify_fixes && r.verification)!;
    await page.goto(`/emulation/runs/${verify.id}#fix-plan`);
    const plan = page.getByRole("region", { name: "What to fix, from this run's attacks" });
    await expect(plan.getByText(/Implements D3FEND/).first()).toBeVisible();
    await expect(plan.getByText("D3-KBPI").first()).toBeVisible();

    const [pack] = await Promise.all([page.waitForEvent("download"), plan.getByRole("button", { name: "Proof pack" }).click()]);
    expect(pack.suggestedFilename()).toMatch(/^cyberditto-proof-run-.*\.json$/);
    const json = JSON.parse(readFileSync((await pack.path())!, "utf-8"));
    expect(json.format).toBe("cyberditto.proof-pack/v1");
    expect(json.hashes.pack_sha256).toMatch(/^[0-9a-f]{64}$/);
    expect(json.evidence.length).toBeGreaterThan(0);
    expect(json.evidence[0].sha256).toMatch(/^[0-9a-f]{64}$/);
    expect(json.rollback.script.sha256).toMatch(/^[0-9a-f]{64}$/);
    expect(json.fixes.find((f: { control_id: string }) => f.control_id === "CD-LSA-001").d3fend.techniques[0].id).toBe("D3-KBPI");

    const [csv] = await Promise.all([page.waitForEvent("download"), plan.getByRole("button", { name: "Issues (CSV)" }).click()]);
    const text = readFileSync((await csv.path())!, "utf-8");
    expect(text.split("\r\n")[0]).toBe('"Summary","Description","Labels","Issue Type","Control","ATT&CK","D3FEND"');
    expect(text).toContain("Apply proven fix CD-LSA-001");

    await page.goto(`/assessments/${assessments[0]!.id}#remediation`);
    await expect(page.getByRole("button", { name: "Proof pack for CD-LSA-001" })).toBeVisible();
    await expect(page.getByText(/Implements D3FEND/).first()).toBeVisible();
    await expectNoSeriousViolations(page, "remediation with D3FEND and exports");
  });
});

test.describe("test a baseline", () => {
  test.beforeEach(async ({ page }) => {
    await page.clock.setFixedTime(new Date(NOW));
    await mockApi(page);
  });

  test("Attack & verify links to baseline testing", async ({ page }) => {
    await page.goto("/emulation");
    await page.getByRole("link", { name: "Test a baseline" }).click();
    await expect(page.getByRole("heading", { name: "Test a baseline", level: 1 })).toBeVisible();
  });

  test("the start panel says which attacks always run and needs some before it starts", async ({ page }) => {
    await page.goto("/emulation/baselines");
    const ready = page.getByRole("list", { name: "Before you start" });
    await expect(ready.getByText(/Attacks to run/)).toBeVisible();
    await expect(page.getByText(/that proved earlier fixes on this machine always run|Choose a twin to see which attacks always run/)).toBeVisible();
  });

  test("an uploaded baseline needs approval before it can be tested", async ({ page }) => {
    await page.goto("/emulation/baselines");
    await page.getByRole("button", { name: "Domain GPO export" }).click();
    await expect(page.getByText("Not applied (2): never sent to the twin")).toBeVisible();
    await expect(page.getByRole("button", { name: "Approve for twin testing" })).toBeDisabled();
    await expect(page.getByRole("button", { name: "Test the baseline" })).toBeDisabled();
    await page.getByRole("button", { name: "Workstation baseline v4" }).click();
    await expect(page.getByRole("note", { name: "Warnings" })).toContainText("Goes against CyberDitto's reviewed fix for CD-LSA-001");
    await page.getByRole("button", { name: 'What "1 · Propose a baseline" shows' }).click();
    await expect(page.getByText("Scripts, programs and archives are refused.")).toBeVisible();
    await expectNoSeriousViolations(page, "baseline review");
  });

  test("a no-go result names the proven fix the baseline undoes", async ({ page }) => {
    const noGo = baselineValidations.find((v) => v.report.verdict === "no_go")!;
    await page.goto(`/emulation/baselines/${noGo.run_id}`);
    await expect(page.getByRole("region", { name: "Roll-out verdict" })).toContainText("No-go");
    const broke = page.getByRole("region", { name: "What the baseline broke or weakened" });
    await expect(broke.getByText("Goes against a proven fix: LSA runs as a protected process")).toBeVisible();
    await page.getByRole("button", { name: 'What "Attack outcomes before and after" shows' }).click();
    await expect(page.getByText("The regression pack is the attacks that proved").first()).toBeVisible();
    await expectNoSeriousViolations(page, "baseline result");
  });
});

test.describe("attack & verify and coverage layout", () => {
  test.beforeEach(async ({ page }) => {
    await page.clock.setFixedTime(new Date(NOW));
    await mockApi(page);
  });

  test("the console is an app frame: the page never scrolls, the sidebar fills the window", async ({ page }) => {
    for (const path of ["/emulation", "/emulation/baselines", "/attack", `/emulation/runs/${runs[1]!.id}`]) {
      await page.goto(path);
      await page.locator("#main h1").first().waitFor();
      const m = await page.evaluate(() => {
        const scroller = document.getElementById("cd-scroll")!;
        scroller.scrollTop = scroller.scrollHeight;
        const sidebar = document.querySelector("aside[aria-label=Primary]")!.getBoundingClientRect();
        return { page: document.documentElement.scrollHeight, vh: innerHeight, sidebarTop: sidebar.top, sidebarBottom: sidebar.bottom };
      });
      expect(m.page, path).toBe(m.vh);
      expect(m.sidebarTop, path).toBe(0);
      expect(m.sidebarBottom, path).toBe(m.vh);
    }
  });

  test("attack & verify starts with what you want to find out, and keeps history apart", async ({ page }) => {
    await page.goto("/emulation");
    const types = page.getByRole("radiogroup", { name: "Run type" });
    await expect(types.getByRole("radio", { name: /Test my defences/ })).toBeChecked();
    await expect(page.getByRole("group", { name: "Scenarios" })).toBeVisible();
    await expect(page.getByRole("radiogroup", { name: "Kill-chain campaigns" })).toHaveCount(0);
    await page.getByRole("tab", { name: /Run history/ }).click();
    const history = page.getByRole("region", { name: "Run history" });
    await expect(history.getByText("Attack chain").first()).toBeVisible();
    await expectNoSeriousViolations(page, "run history");
  });

  test("a campaign link preselects the chain, twin and fix proving", async ({ page }) => {
    const campaignRun = runs.find((r) => r.scenario_id === "chain-foothold")!;
    await page.goto(`/emulation?twin=${campaignRun.twin_id}&campaign=chain-foothold&verify=1`);
    await expect(page.getByRole("radio", { name: /Follow an attack chain/ })).toBeChecked();
    await expect(page.getByRole("radiogroup", { name: "Kill-chain campaigns" }).getByRole("radio", { checked: true })).toBeVisible();
    await expect(page.getByRole("checkbox", { name: "Prove the fixes" })).toBeChecked();
    await expect(page.getByText("The steps, in order")).toBeVisible();
  });

  test("the coverage overview lists where attacks got through and opens a technique", async ({ page }) => {
    await page.goto("/attack");
    await expect(page.getByRole("navigation", { name: "Coverage views" }).getByRole("link", { name: "Overview" })).toHaveAttribute("aria-current", "page");
    const through = page.getByRole("region", { name: "Where attacks got through" });
    await through.getByRole("button", { name: /T1003\.001/ }).click();
    await expect(page.getByRole("dialog").getByText("Failed controls that enable it (1)")).toBeVisible();
    await expect(page).toHaveURL(/technique=T1003\.001/);
    await page.keyboard.press("Escape");
    await expect(page.getByRole("region", { name: "Coverage by attack stage" })).toBeVisible();
    await expectNoSeriousViolations(page, "coverage overview");
  });
});
