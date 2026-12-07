import { expect, test, type Locator, type Page } from "@playwright/test";
import AxeBuilder from "@axe-core/playwright";
import { PERSONAS, SEED, WORKSPACE_ID } from "./seed";
import { CONSOLE_LANDING_LINE } from "../src/copy";
import { BANNED_NAMES } from "../src/testing/bannedNames";

const WCAG_TAGS = ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"];

// start creates a fresh workspace and returns its base URL, which carries the persona.
async function boxOf(loc: Locator) {
  const b = await loc.boundingBox();
  if (!b) throw new Error("element has no box");
  return b;
}

async function start(page: Page) {
  await page.goto("/console");
  await page.getByRole("button", { name: "Start my workspace" }).click();
  await page.waitForURL(new RegExp(`/w/${WORKSPACE_ID.source}`));
  await expect(page.getByTestId("metric-uca-coverage")).toBeVisible();
  return page.url().replace(/\/$/, "");
}

// asPersona switches persona and returns the base URL that now carries it.
async function asPersona(page: Page, name: string) {
  await page.getByTestId("persona-menu").click();
  await page
    .getByTestId("persona-list")
    .getByRole("button", { name: new RegExp(name) })
    .click();
  await expect(page.getByTestId("persona-menu")).toContainText(name);
  const base = new RegExp(`^.*/w/${WORKSPACE_ID.source}/as/[^/#?]+`).exec(page.url());
  expect(base).not.toBeNull();
  return base?.[0] ?? "";
}

const workspaceRoot = (base: string) => base.replace(/\/as\/[^/]+$/, "");
const apiRoot = (base: string) => workspaceRoot(base).replace(/\/w\//, "/api/w/");

async function enableAskMe(page: Page) {
  await page.route("**/api/meta", async (route) => {
    const res = await route.fetch();
    await route.fulfill({ response: res, json: { ...(await res.json()), askme: true } });
  });
}

test("a link alone never creates a workspace; the button does", async ({ page, request }) => {
  await page.goto("/console");
  await expect(page.getByText("FICTIONAL DATA")).toBeVisible();
  const r = await request.get("/api/w/aaaaaaaaaaaaaaaaaaaaaaaaaa/state");
  expect(r.status()).toBe(404);
  await start(page);
  await expect(page.getByText("FICTIONAL DATA")).toBeVisible();
  await expect(page.getByTestId("metric-uca-coverage")).toContainText("below target");
  await expect(page.getByTestId("metric-hazard-assertions")).toContainText("meets target");
  // The dashboard leads with a ranked attention list, most urgent first.
  await expect(page.getByTestId("headline")).toContainText(/needs? action now/);
  await expect(page.getByTestId(`attention-${SEED.openIncident}`)).toContainText("Incident open");
  await expect(page.getByTestId(`metric-budget-${SEED.budgetAtRiskService}`)).toContainText("at risk");
});

test("walk one hazard from control structure to evidence in under five clicks", async ({ page }) => {
  const base = await start(page);
  await page.goto(`${base}/control-structure`);
  await page.getByRole("button", { name: /N-DISP dispatch-gateway/ }).click(); // 1: select node
  await page.getByRole("link", { name: "UCA-3" }).first().click(); // 2: the UCA
  await expect(page.getByRole("heading", { level: 1 })).toContainText("after the request window closed");
  await expect(page.getByText("H-4").first()).toBeVisible();
  await page.getByRole("link", { name: "GD-2" }).click(); // 3: evidence record
  await expect(page.getByText("imported, unconfirmed")).toBeVisible();
  await expect(page.getByText("Assertions on this trace")).toContainText("AS-4");
  await page.getByRole("navigation", { name: "Chain" }).getByRole("link", { name: "UCA-3" }).click(); // 4: back up
  await page.getByRole("link", { name: "EXP-2" }).click(); // 5: the experiment
  await expect(page.getByText("Design-change run")).toBeVisible();
});

test("Design of record lists the Wrenmoor Quay facility and its building", async ({ page }) => {
  const base = await start(page);
  await page.goto(`${base}/design-of-record`);
  await expect(page.getByText("Wrenmoor Quay facility", { exact: true })).toBeVisible();
  await expect(page.getByText("Wrenmoor Quay", { exact: true })).toBeVisible();
});

test("Design of record shows utilization metrics and the tariff line", async ({ page }) => {
  const base = await start(page);
  await page.goto(`${base}/design-of-record`);
  await expect(page.getByText("Utility capacity backing firm IT")).toBeVisible();
  await expect(page.getByText("Nameplate utilization")).toBeVisible();
  await expect(page.getByText("28.6% (40.5% with peak trimming)")).toBeVisible();
  await expect(
    page.getByText("Large-load tariff: Tessel River Large Load Service (fictional)"),
  ).toBeVisible();
  const results = await new AxeBuilder({ page }).withTags(WCAG_TAGS).analyze();
  expect(results.violations).toEqual([]);
});

test("edit a parameter, see recompute and stale flags; refusals name the rule", async ({ page }) => {
  const base = await start(page);
  await page.goto(`${base}/design-of-record`);
  await page.getByRole("button", { name: "Edit pcs.restoreMs" }).click();
  await page.getByLabel("pcs.restoreMs").fill("150");
  await page.getByRole("button", { name: "Save" }).click();
  await expect(page.getByRole("banner")).toContainText("head v3");
  await expect(page.locator("#v3")).toContainText("not twin-validated");
  await expect(page.locator("#v3")).toContainText("not reproduced");
  await page.goto(`${base}/`);
  // Stale results read as not evaluated, never as failing.
  await expect(page.getByTestId("metric-hazard-assertions")).not.toContainText("below target");
  await page.goto(`${base}/design-of-record`);
  await page.getByRole("button", { name: "Edit safety.socReserveFloorPercent" }).click();
  await page.getByLabel("safety.socReserveFloorPercent").fill("95");
  await page.getByRole("button", { name: "Save" }).click();
  await expect(page.getByRole("alert")).toContainText("param.out-of-range");
  await expect(page.getByRole("alert")).toContainText("safety.socReserveFloorPercent = 95");
  await expect(page.getByRole("alert")).toContainText("To make it allowed");
  await page.getByRole("button", { name: "Re-analyse" }).first().click();
  await expect(page.getByTestId("job-status")).toContainText("done", { timeout: 45_000 });
  await page.goto(`${base}/`);
  await expect(page.getByTestId("metric-stale-scenarios")).toContainText("meets target");
  await expect(page.getByTestId("metric-hazard-assertions")).toContainText("meets target");
});

test("only controls/EE confirms plant-touching tiers; hard rules lock thermal runaway", async ({ page }) => {
  await start(page);
  const infra = await asPersona(page, PERSONAS.infra.name);
  expect(infra).toMatch(new RegExp(`/as/${PERSONAS.infra.id}$`));
  await page.goto(`${infra}/ucas/UCA-2`);
  await expect(page.getByText("Confirming needs Controls/EE").first()).toBeVisible();
  await expect(page.getByRole("button", { name: /^Confirm / })).toHaveCount(0);
  const controls = await asPersona(page, PERSONAS.controlsEE.name);
  await page
    .getByRole("button", { name: /^Confirm LS-\d+ as GameDay$/ })
    .first()
    .click();
  const sheet = page.getByRole("dialog");
  await expect(sheet).toContainText("What this changes");
  await expect(sheet.getByRole("button", { name: /^Confirm LS-\d+ as GameDay$/ })).toBeDisabled();
  await sheet.getByLabel(/Why\?/).fill("Supervised GameDay with a controls observer and abort criteria.");
  await sheet.getByRole("button", { name: /^Confirm LS-\d+ as GameDay$/ }).click();
  await expect(page.getByText(new RegExp(`by ${PERSONAS.controlsEE.name} \\(Controls/EE\\)`))).toBeVisible();
  await expect(page.getByText("Supervised GameDay with a controls observer")).toBeVisible();
  await page.goto(`${controls}/ucas/UCA-9`);
  await expect(page.locator("#LS-13")).toContainText("locked by hard.thermal-runaway");
  await expect(page.locator("#LS-13").getByRole("button", { name: /as GameDay/ })).toHaveCount(0);
});

test("a validated twin promotes simulation insights, and compliance is read-only", async ({ page }) => {
  const base = await start(page);
  await page.goto(`${base}/experiments/EXP-7`);
  await page.getByRole("button", { name: "Promote insight" }).click();
  await expect(page.getByText("promoted", { exact: true }).first()).toBeVisible();
  await asPersona(page, PERSONAS.compliance.name);
  await expect(page.getByRole("button", { name: "Promote insight" })).toHaveCount(0);
  await expect(page.getByRole("button", { name: /^Edit / })).toHaveCount(0);
});

test("a promoted experiment's fault run, re-run with its own fix, says so", async ({ page }) => {
  const base = await start(page);
  await page.goto(`${base}/experiments/EXP-1`);
  await expect(page.getByTestId("own-fix-run")).toContainText(
    "This fault run is on v2, which already includes this experiment's own design change",
  );
  await expect(page.getByText(/17 of the 24 swept requests, down to 5\.4 %/)).toBeVisible();
  await page.goto(`${base}/experiments/EXP-7`);
  await expect(page.getByRole("heading", { name: /Frozen SoC telemetry/ })).toBeVisible();
  await expect(page.getByTestId("own-fix-run")).toHaveCount(0);
});

test("the product manager lands on plant and commissioning readiness", async ({ page }) => {
  await start(page);
  const product = await asPersona(page, PERSONAS.product.name);
  // Her landing is the page itself: the address and the side menu name it.
  await expect(page).toHaveURL(new RegExp(`/as/${PERSONAS.product.id}/commissioning$`));
  await expect(
    page.getByRole("navigation", { name: "Sections" }).getByRole("link", { name: "Plant & commissioning" }),
  ).toHaveAttribute("aria-current", "page");
  // Dates are measured against the scenario's own date, so the countdown is
  // fixed and never negative however long after the seed this runs.
  await expect(page.getByTestId("headline")).toHaveText(
    `${SEED.nextBuilding} energizes in ${SEED.nextBuildingDays} days: ` +
      `${SEED.nextBuildingPassed} of ${SEED.nextBuildingTests} commissioning tests passed.`,
  );
  const building = page.getByRole("region", { name: `${SEED.nextBuilding} readiness` });
  const reasons = building.getByRole("list", { name: new RegExp(`Why ${SEED.nextBuilding}`) });
  await expect(building).toContainText(`Tenant: ${SEED.nextBuildingTenant}`);
  await expect(building).toContainText("on track");
  await expect(reasons).toContainText("recorded but not yet graded");
  await expect(building).toContainText("Required by the tenant's AI/ML, variable load profile");
  await expect(page.getByRole("heading", { name: "Who owes what" })).toBeVisible();
  await expect(page.getByRole("cell", { name: SEED.supplier, exact: true }).first()).toBeVisible();
  await expect(page.getByText("Blocks energization")).toHaveCount(0);
  await expect(page.getByRole("button", { name: /^Edit / })).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Re-analyse" })).toHaveCount(1); // a refresh, open to every persona

  // A failed test blocks the building and is named as the reason.
  const r = await page.request.patch(`${apiRoot(product)}/entities/evidence/EV-1`, {
    data: { result: "fail" },
    headers: { "X-Persona": PERSONAS.sre.id, Origin: new URL(product).origin },
  });
  expect(r.status()).toBe(200);
  await expect(building).toContainText("blocked");
  await expect(reasons).toContainText("1 test failed: Full-load commissioning test");

  // The reliability dashboard is one link away, not the same page again.
  await page.getByRole("link", { name: "reliability dashboard" }).click();
  await expect(page).toHaveURL(new RegExp(`/as/${PERSONAS.product.id}/reliability$`));
  await expect(page.getByTestId("metric-uca-coverage")).toBeVisible();
  await page.goto(`${product}/settings`);
  await expect(page.getByRole("button", { name: "Add persona" })).toHaveCount(0);
});

test("the persona is in the URL: deep links, switching and bare links", async ({ page }) => {
  const base = await start(page);
  expect(base).toMatch(new RegExp(`/as/${PERSONAS.sre.id}$`));
  const root = workspaceRoot(base);
  await page.goto(`${root}/as/${PERSONAS.product.id}/commissioning`);
  await expect(page.getByTestId("persona-menu")).toContainText(PERSONAS.product.name);
  await expect(page.getByRole("heading", { name: "Who owes what" })).toBeVisible();
  await page.getByRole("link", { name: "Evidence ledger" }).click();
  await expect(page).toHaveURL(new RegExp(`/as/${PERSONAS.product.id}/evidence$`));
  await asPersona(page, PERSONAS.controlsEE.name);
  await expect(page).toHaveURL(new RegExp(`/as/${PERSONAS.controlsEE.id}/evidence$`));
  await page.goto(`${root}/ucas`);
  await expect(page).toHaveURL(new RegExp(`/as/${PERSONAS.controlsEE.id}/ucas$`));
  // An unknown persona opens as the one last used here, never as the SRE.
  await page.goto(`${root}/as/P-99/ucas`);
  await expect(page).toHaveURL(new RegExp(`/as/${PERSONAS.controlsEE.id}/ucas$`));
  // Arriving by deep link is audited like a switch from the menu.
  await page.goto(`${root}/as/${PERSONAS.product.id}/audit`);
  await expect(page.getByRole("main")).toContainText(`now acting as ${PERSONAS.product.name}`);
});

test("a forged persona id in a fresh browser opens read-only, never as the SRE", async ({
  page,
  browser,
}) => {
  const root = workspaceRoot(await start(page));
  const fresh = await browser.newContext();
  const p2 = await fresh.newPage();
  // Rights arriving after the workspace must not let the SRE win the race.
  await p2.route("**/api/meta", async (route) => {
    await new Promise((r) => setTimeout(r, 1500));
    await route.continue();
  });
  await p2.goto(`${root}/as/P-99/ucas`);
  await expect(p2).toHaveURL(new RegExp(`/as/${PERSONAS.compliance.id}/ucas$`));
  await expect(p2.getByTestId("persona-menu")).toContainText(PERSONAS.compliance.name);
  await fresh.close();
});

test("AskMe streams an answer and is hidden when the server has no key", async ({ page }) => {
  const base = await start(page);
  await expect(page.getByRole("button", { name: "AskMe" })).toHaveCount(0); // this server has no AskMe key
  // Turn the button on and stub the answer in the browser: no model is called.
  await enableAskMe(page);
  let sent: unknown = null;
  await page.route("**/askme", async (route) => {
    sent = route.request().postDataJSON();
    const events = [
      { t: "text", v: "Brett designed it; agents he directed wrote most of the code. " },
      { t: "text", v: "See https://example.invalid/repo/blob/main/README.md" },
      { t: "done", remaining: 1000 },
    ];
    await route.fulfill({
      status: 200,
      contentType: "application/x-ndjson",
      body: events.map((e) => JSON.stringify(e)).join("\n") + "\n",
    });
  });
  await page.reload();
  // The pill floats at the bottom-right and never covers the page's last element.
  const pill = page.getByRole("button", { name: "AskMe", exact: true });
  for (const size of [
    { width: 1280, height: 800 },
    { width: 390, height: 844 },
  ]) {
    await page.setViewportSize(size);
    const box = await boxOf(pill);
    expect(size.width - (box.x + box.width)).toBeLessThanOrEqual(24);
    expect(size.height - (box.y + box.height)).toBeLessThanOrEqual(24);
  }
  await page.goto(`${base}/traceability`);
  await page.evaluate(() => window.scrollTo(0, document.body.scrollHeight));
  const pillBox = await boxOf(pill);
  const row = await boxOf(page.locator("main > :last-child"));
  const overlaps =
    row.x < pillBox.x + pillBox.width &&
    pillBox.x < row.x + row.width &&
    row.y < pillBox.y + pillBox.height &&
    pillBox.y < row.y + row.height;
  expect(overlaps).toBe(false);
  await page.setViewportSize({ width: 1280, height: 800 });
  await page.goto(`${base}/`);
  await pill.click();
  await expect(pill).toBeHidden();
  const panel = page.getByRole("complementary", { name: /AskMe/ });
  await expect(panel).toContainText("Other topics: use your own AI assistant");
  await panel.getByRole("button", { name: "Who built this, and how?" }).click();
  await expect(panel.getByRole("status")).toHaveText("Answer complete.");
  await expect(panel).toContainText("agents he directed");
  await expect(panel.getByRole("link", { name: /README\.md/ })).toHaveAttribute("rel", "noopener noreferrer");
  // The open page rides along; the persona is in the X-Persona header, and no workspace ID or data is sent.
  expect(sent).toEqual({
    messages: [{ role: "user", text: "Who built this, and how?" }],
    page: "Dashboard (/)",
  });
  for (const theme of ["light", "dark"]) {
    await page.evaluate((t) => document.documentElement.setAttribute("data-theme", t), theme);
    const r = await new AxeBuilder({ page }).include(".askme").withTags(WCAG_TAGS).analyze();
    expect(r.violations.map((x) => `${theme}: ${x.id} ${String(x.nodes[0]?.target)}`)).toEqual([]);
  }
  // Escape in another menu leaves AskMe open.
  await page.getByTestId("persona-menu").click();
  await page.getByTestId("persona-list").getByRole("button").first().focus();
  await page.keyboard.press("Escape");
  await expect(panel).toHaveCount(1);
  await panel.getByLabel("Your question").focus();
  await page.keyboard.press("Escape");
  await expect(panel).toHaveCount(0);
  await expect(page.getByRole("button", { name: "AskMe" })).toBeFocused();
});

test("an AskMe answer with no text does not lock the conversation", async ({ page }) => {
  await start(page);
  await enableAskMe(page);
  const bodies: { messages: { role: string; text: string }[] }[] = [];
  await page.route("**/askme", async (route) => {
    bodies.push(route.request().postDataJSON() as (typeof bodies)[number]);
    const firstQuestion = bodies.length === 1;
    const done = JSON.stringify({ t: "done", refused: firstQuestion, remaining: 1000 });
    const body = firstQuestion ? done : [JSON.stringify({ t: "text", v: "An answer." }), done].join("\n");
    await route.fulfill({ status: 200, contentType: "application/x-ndjson", body: body + "\n" });
  });
  await page.reload();
  await page.getByRole("button", { name: "AskMe" }).click();
  const panel = page.getByRole("complementary", { name: /AskMe/ });
  await panel.getByLabel("Your question").fill("first");
  await panel.getByRole("button", { name: "Ask", exact: true }).click();
  await expect(panel.getByRole("status")).toContainText("declined");
  await panel.getByLabel("Your question").fill("second");
  await panel.getByRole("button", { name: "Ask", exact: true }).click();
  await expect(panel).toContainText("An answer.");
  expect(bodies[1]?.messages).toEqual([{ role: "user", text: "second" }]);
});

test("reset to seed confirms with counts and restores the seed", async ({ page }) => {
  const base = await start(page);
  await page.goto(`${base}/ucas`);
  await page.getByRole("button", { name: "Edit title of H-1" }).click();
  await page.getByLabel("title", { exact: true }).fill("Edited hazard");
  await page.getByRole("button", { name: "Save" }).click();
  await expect(page.getByText("Edited hazard")).toBeVisible();
  await page.goto(`${base}/settings`);
  await page.getByRole("button", { name: "Reset to seed…" }).click();
  await expect(page.getByRole("dialog")).toContainText(`${SEED.ucaCount} UCAs`);
  await page.getByRole("dialog").getByRole("button", { name: "Reset to seed" }).click();
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await page.goto(`${base}/ucas`);
  await expect(page.getByText("Edited hazard")).toHaveCount(0);
});

test("personas are named by the app, and delete removes the workspace", async ({ page }) => {
  const base = await start(page);
  await page.goto(`${base}/settings`);
  await expect(page.getByRole("textbox", { name: "Name" })).toHaveCount(0);
  await page.getByRole("combobox", { name: "Role" }).last().selectOption("leadership");
  await page.getByRole("button", { name: "Add persona" }).click();
  await expect(page.getByRole("cell", { name: SEED.newLeadershipName })).toBeVisible();
  await page.getByRole("button", { name: "Reset to seed…" }).click();
  await expect(page.getByRole("dialog")).toContainText("The audit trail is kept");
  await page.getByRole("dialog").getByRole("button", { name: "Cancel" }).click();
  await page.getByRole("button", { name: "Delete workspace…" }).click();
  await expect(page.getByRole("dialog")).toContainText("audit entries, now and for good");
  await page.getByRole("dialog").getByRole("button", { name: "Delete workspace" }).click();
  await page.waitForURL((u) => u.pathname === "/console");
  await expect(page.getByRole("button", { name: "Start my workspace" })).toBeVisible();
  await expect(page.getByText(/Idle workspaces are deleted after \d+ days/)).toBeVisible();
  const res = await page.request.get(`${apiRoot(base)}/state`);
  expect(res.status()).toBe(404);
});

const views = [
  "",
  "control-structure",
  "ucas",
  "ucas/UCA-3",
  "experiments",
  "experiments/EXP-1",
  "faults",
  "assertions",
  "gamedays",
  "gamedays/GD-2",
  "traceability",
  "slos",
  "incidents",
  "incidents/INC-1",
  "commissioning",
  "reliability",
  "evidence",
  "deploy-safety",
  "design-of-record",
  "audit",
  "method",
  "settings",
];

for (const theme of ["light", "dark"]) {
  test(`no WCAG 2.2 AA violations on any main view (${theme})`, async ({ page }) => {
    test.setTimeout(120_000);
    const base = await start(page);
    await page.evaluate((t) => localStorage.setItem("gridrc.theme", t), theme);
    const failures: string[] = [];
    for (const v of views) {
      await page.goto(`${base}/${v}`);
      // Each view is ready once its heading shows and nothing in it is still loading.
      await expect(page.getByRole("main").getByRole("heading", { level: 1 }).first()).toBeVisible();
      await expect(page.locator("main [role=status].muted")).toHaveCount(0);
      const r = await new AxeBuilder({ page }).withTags(WCAG_TAGS).analyze();
      for (const x of r.violations)
        failures.push(`/${v}: ${x.id} (${x.nodes.length}) ${String(x.nodes[0]?.target)}`);
    }
    expect(failures).toEqual([]);
  });
}

async function axeClean(page: Page) {
  const r = await new AxeBuilder({ page }).withTags(WCAG_TAGS).analyze();
  expect(r.violations).toEqual([]);
}

test("Sasha's guided path: four steps, current step follows the page, axe clean in every state", async ({
  page,
}) => {
  await page.goto("/console");
  await expect(page.getByText(CONSOLE_LANDING_LINE)).toBeVisible();
  await expect(page.getByText("Sasha, SRE")).toBeVisible();
  const base = await start(page);
  const strip = page.getByRole("navigation", { name: "Start here" });
  const current = strip.locator('[aria-current="step"]');

  // 1: the dashboard
  await expect(strip.getByRole("link")).toHaveCount(4);
  await expect(current).toHaveText("See what needs attention");
  await axeClean(page);

  // 2: the run
  await strip.getByRole("link", { name: "Open a flexibility request run" }).click();
  await expect(current).toHaveText("Open a flexibility request run");
  await axeClean(page);

  // 3: the evidence
  await strip.getByRole("link", { name: "Check the evidence" }).click();
  await expect(current).toHaveText("Check the evidence");
  await axeClean(page);

  // 4: approve
  await strip.getByRole("link", { name: "Approve the change" }).click();
  await expect(page).toHaveURL(/experiments\/EXP-7#promote$/);
  await expect(current).toHaveText("Approve the change");
  await expect(page.locator("#promote")).toBeInViewport();
  await expect(strip).toContainText("That's the loop an internal ops tool should make easy");
  await axeClean(page);
  await page.getByRole("button", { name: "Promote insight" }).click();
  await expect(page.getByText("promoted", { exact: true }).first()).toBeVisible();
  const result = page.getByTestId("promote-result");
  await expect(result).toBeInViewport();
  await expect(result).toBeFocused();
  await expect(result.locator(".start-here-payoff")).toBeInViewport();
  await expect(result.locator(".start-here-payoff")).toContainText("That's the loop");
  await axeClean(page);
  await page.reload();
  await expect(page.getByTestId("promote-result")).toBeVisible();

  // off the path: no step is current
  await page.goto(`${base}/ucas`);
  await expect(strip).toBeVisible();
  await expect(current).toHaveCount(0);
  await axeClean(page);

  // dismissed, and it stays dismissed after a reload
  await strip.getByRole("button", { name: "Hide the guide" }).click();
  await expect(strip).toHaveCount(0);
  await axeClean(page);
  await page.reload();
  await expect(page.getByTestId("persona-menu")).toBeVisible();
  await expect(strip).toHaveCount(0);
  await page.getByRole("button", { name: "Start here", exact: true }).click();
  await expect(strip).toBeVisible();

  // a phone-width screen
  await page.setViewportSize({ width: 375, height: 812 });
  await page.goto(base);
  await expect(page.getByTestId("persona-menu")).toBeVisible();
  const noSideways = async () => {
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(375);
    const pm = await boxOf(page.getByTestId("persona-menu"));
    expect(pm.x + pm.width).toBeLessThanOrEqual(375);
  };
  await noSideways();
  const box = await boxOf(strip);
  expect(box.x + box.width).toBeLessThanOrEqual(375);
  const fits = await page.locator(".start-here").evaluate((el) => el.scrollWidth <= el.clientWidth);
  expect(fits).toBe(true);
  await axeClean(page);
  // and with the strip hidden, the restore button stays reachable
  await strip.getByRole("button", { name: "Hide the guide" }).click();
  await noSideways();
  const restore = await boxOf(page.getByRole("button", { name: "Start here", exact: true }));
  expect(restore.x + restore.width).toBeLessThanOrEqual(375);
  await axeClean(page);
});

test("a persona who cannot promote still sees step 4", async ({ page }) => {
  await start(page);
  await asPersona(page, PERSONAS.compliance.name);
  await expect(
    page.getByRole("navigation", { name: "Start here" }).getByRole("link", { name: "Approve the change" }),
  ).toBeVisible();
  await page
    .getByRole("navigation", { name: "Start here" })
    .getByRole("link", { name: "Approve the change" })
    .click();
  await expect(page.getByTestId("promote-locked")).toBeInViewport();
  await expect(page.getByRole("button", { name: "Promote insight" })).toHaveCount(0);
  await axeClean(page);
});

test("keyboard: skip link, hide/restore and step 4 focus", async ({ page }) => {
  await start(page);
  await expect(page.getByTestId("persona-menu")).toBeVisible();
  // skip link: the focused Hide the guide button is not under the topbar
  await page.keyboard.press("Tab");
  await page.keyboard.press("Enter");
  await page.keyboard.press("Tab");
  const hide = page.getByRole("button", { name: "Hide the guide" });
  await expect(hide).toBeFocused();
  const hb = await boxOf(hide);
  const tb = await boxOf(page.locator(".topbar"));
  expect(hb.y).toBeGreaterThanOrEqual(tb.y + tb.height);
  // hide and restore keep focus on a control
  await page.keyboard.press("Enter");
  const restore = page.getByRole("button", { name: "Start here", exact: true });
  await expect(restore).toBeFocused();
  await page.keyboard.press("Enter");
  await expect(hide).toBeFocused();
  // step 4 moves focus to the Promote heading, and the next Tab lands in the card
  const link = page
    .getByRole("navigation", { name: "Start here" })
    .getByRole("link", { name: "Approve the change" });
  await link.focus();
  await page.keyboard.press("Enter");
  await expect(page.locator("#promote")).toBeFocused();
  await page.keyboard.press("Tab");
  await expect(page.locator("#promote ~ .card :focus")).toHaveCount(1);
});

test("a returning visitor with ?guide=1 gets the strip back", async ({ page }) => {
  await start(page);
  const strip = page.getByRole("navigation", { name: "Start here" });
  await strip.getByRole("button", { name: "Hide the guide" }).click();
  await page.goto("/console?guide=1");
  await expect(strip).toBeVisible();
});

test("a malformed hash does not blank the page", async ({ page }) => {
  const base = await start(page);
  await page.goto(`${base}/ucas#%`);
  await expect(page.getByTestId("persona-menu")).toBeVisible();
  await expect(page.getByRole("navigation", { name: "Start here" })).toBeVisible();
});

const INTERFACE_TEXT =
  "h1,h2,h3,h4,th,label,button,nav,.crumbbar,.start-here,.landing p,.trail-list li,.brief-list li,[data-testid^=metric-] .lbl";
const INTERNAL_TERMS =
  /\bSTPA\b|\bUCAs?\b(?!-\d)|\bLS\b(?!-\d)|loss scenario|fidelity gate|GameDays?\b|design of record/i;

const PLAIN_ONLY = /\bhazards?\b|\btiers?\b|\bsign-off roles?\b/i;
// "opportunistic (capacity) tier" is the public vocabulary, so only that phrase is exempt.
const offendingPlain = (text: string) =>
  text.split("\n").filter((l) => PLAIN_ONLY.test(l.replace(/opportunistic( capacity)? tier/gi, "")));
const offending = (text: string) => text.split("\n").filter((l) => INTERNAL_TERMS.test(l));

async function interfaceText(page: Page) {
  return page.evaluate(
    (sel) =>
      Array.from(document.querySelectorAll<HTMLElement>(sel))
        .map((e) => e.innerText)
        .join("\n"),
    INTERFACE_TEXT,
  );
}

test("first screens say plain labels, not internal terms", async ({ page }) => {
  await page.goto("/console");
  await expect(page.locator(".landing h1")).toBeVisible();
  const landing = await interfaceText(page);
  expect(offending(landing)).toEqual([]);
  expect(offendingPlain(landing)).toEqual([]);
  expect(landing).not.toMatch(/\bSoC\b/);

  const base = await start(page);
  for (const path of ["", "/experiments/EXP-7", "/design-of-record", "/experiments/EXP-7#promote"]) {
    await page.goto(`${base}${path}`);
    await expect(page.getByRole("navigation", { name: "Start here" })).toBeVisible();
    await expect(page.locator("main h1, main h2").first()).toBeVisible();
    const text = await interfaceText(page);
    expect(offending(text), path).toEqual([]);
    expect(offendingPlain(text), path).toEqual([]);
    const strip = await page.locator(".start-here").innerText();
    expect(strip, path).not.toMatch(/\bSoC\b/);
  }
});

test("the front door, trail and brief use plain words", async ({ page }) => {
  for (const path of ["/", "/trail", "/brief"]) {
    await page.goto(path);
    await expect(page.locator(".landing h1")).toBeVisible();
    const text = await interfaceText(page);
    expect(offending(text), path).toEqual([]);
    expect(text, path).not.toMatch(/\bSoC\b/);
    expect(text, path).not.toMatch(BANNED_NAMES);
    // /trail and /brief are deeper pages: real terms are allowed in their body, so only headings are held to plain words.
    const plain =
      path === "/trail" || path === "/brief"
        ? await page.evaluate(() =>
            Array.from(document.querySelectorAll<HTMLElement>("h1,h2,nav,button"))
              .map((e) => e.innerText)
              .join("\n"),
          )
        : text;
    expect(offendingPlain(plain), path).toEqual([]);
  }
});

test("every term on the brief names its real term", async ({ page }) => {
  await page.goto("/brief");
  await expect(page.locator(".brief-metrics .term").first()).toBeVisible();
  const terms = await page.locator(".term").evaluateAll((els) => els.map((e) => e.getAttribute("data-term")));
  expect(terms.length).toBeGreaterThan(0);
  for (const t of terms) expect(t ?? "").not.toBe("");
});

test("a focused plain-label term shows its real term", async ({ page }) => {
  await page.goto("/console");
  const term = page.locator(".term").first();
  await expect(term).toBeVisible();
  for (let i = 0; i < 60 && !(await term.evaluate((e) => e === document.activeElement)); i++)
    await page.keyboard.press("Tab");
  await expect(term).toBeFocused();
  const want = await term.getAttribute("data-term");
  const got = await term.evaluate((e) => getComputedStyle(e, "::after").content);
  expect(got.replace(/^"(.*)"$/, "$1")).toBe(want);
});

test("the glossary is axe clean at the top level and inside a workspace", async ({ page }) => {
  await page.goto("/glossary");
  await expect(page.getByRole("heading", { name: "Glossary" })).toBeVisible();
  await axeClean(page);
  const base = await start(page);
  await page.goto(`${base}/glossary`);
  await expect(page.getByRole("heading", { name: "Glossary", level: 1 })).toBeVisible();
  await axeClean(page);
  await page
    .getByRole("navigation", { name: "Sections" })
    .getByRole("link", { name: "Unsafe actions" })
    .click();
  await expect(page).toHaveURL(/\/ucas$/);
});

test("a malformed hash on the glossary does not crash it", async ({ page }) => {
  await page.goto("/glossary#%");
  await expect(page.getByRole("heading", { name: "Glossary", level: 1 })).toBeVisible();
  const base = await start(page);
  await page.goto(`${base}/glossary#%`);
  await expect(page.getByRole("heading", { name: "Glossary", level: 1 })).toBeVisible();
});

const FIRST_QUESTION =
  "Who has dispatch authority during a utility flexibility request, and who can override it?";

async function expectAssumptions(page: Page) {
  await expect(page.getByRole("heading", { name: "Assumptions", level: 1 })).toBeVisible();
  const row = page.getByTestId("fact-battery.reservePct");
  await expect(row).toContainText("battery.reservePct");
  await expect(row).toContainText("20 %");
  await expect(row).toContainText("assumed");
  await expect(page.getByText(FIRST_QUESTION)).toBeVisible();
  await expect(page.getByRole("region", { name: "Assumptions only this app makes" })).toBeVisible();
  await axeClean(page);
  await page.setViewportSize({ width: 375, height: 812 });
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(375);
  await axeClean(page);
  await page.setViewportSize({ width: 1280, height: 720 });
}

test("the Assumptions page works outside a workspace, axe clean, no sideways scroll at 375", async ({
  page,
}) => {
  await page.goto("/assumptions");
  await expectAssumptions(page);
  await expect(page.getByText("safety.socReserveFloorPercent")).toBeVisible();
});

test("the Assumptions page works inside a workspace and shows the assumed figures", async ({ page }) => {
  const base = await start(page);
  await page.getByRole("navigation", { name: "Sections" }).getByRole("link", { name: "Assumptions" }).click();
  await expect(page).toHaveURL(/\/assumptions$/);
  await expectAssumptions(page);
  await expect(page.getByText("SITE-2.largeLoadTariff")).toBeVisible();
  await page.goto(`${base}/assumptions`);
  await expect(page.getByRole("heading", { name: "Assumptions", level: 1 })).toBeVisible();
});

test("front door: Sasha's path opens the console with the strip", async ({ browser }) => {
  const ctx = await browser.newContext();
  const page = await ctx.newPage();
  await page.goto("/");
  await expect(page.getByRole("heading", { level: 1 })).toContainText("one plant, two customers");
  // The next step is the heaviest thing in its card: Start here outweighs the body copy beside it.
  const sasha = page.getByRole("link", { name: "Start here: Sasha's 90-second path" });
  const weight = await sasha.evaluate((a) => {
    const s = getComputedStyle(a);
    const copy = a.closest("section")?.querySelector("p:not(.door-who):not(.door-action)");
    const bodySize = copy ? parseFloat(getComputedStyle(copy).fontSize) : Infinity;
    return { size: parseFloat(s.fontSize), bold: Number(s.fontWeight), bodySize };
  });
  expect(weight.size).toBeGreaterThan(weight.bodySize);
  expect(weight.bold).toBeGreaterThanOrEqual(600);
  await expect(page.getByRole("heading", { name: "What the reviews changed" })).toHaveCount(0);
  await sasha.click();
  await expect(page).toHaveURL(/\/console\?guide=1$/);
  await page.getByRole("button", { name: "Start my workspace" }).click();
  await page.waitForURL(new RegExp(`/w/${WORKSPACE_ID.source}`));
  const strip = page.getByRole("navigation", { name: "Start here" });
  await expect(strip.locator('[aria-current="step"]')).toHaveText("See what needs attention");
  await ctx.close();
});

test("front door: a dismissed strip returns through Start here, and a cookie keeps / at /", async ({
  page,
}) => {
  await start(page);
  const strip = page.getByRole("navigation", { name: "Start here" });
  await strip.getByRole("button", { name: "Hide the guide" }).click();
  await expect(strip).toHaveCount(0);
  await page.goto("/");
  await expect(page).toHaveURL(/\/$/);
  await expect(page.getByRole("heading", { level: 1 })).toContainText("one plant, two customers");
  await page.getByRole("link", { name: "Start here: Sasha's 90-second path" }).click();
  await page.waitForURL(new RegExp(`/w/${WORKSPACE_ID.source}`));
  await expect(strip).toBeVisible();
});

test("a stale workspace cookie lands on the console landing and is cleared", async ({ page, context }) => {
  await context.addCookies([
    { name: "gridrc_ws", value: "zzzzzzzzzzzzzzzzzzzzzzzzzz", url: "http://localhost" },
  ]);
  await page.goto("/console?guide=1");
  await expect(page.getByRole("button", { name: "Start my workspace" })).toBeVisible();
  await expect(page.getByText("Workspace unavailable")).toHaveCount(0);
  await expect(page).toHaveURL(/\/console\?guide=1$/);
  const left = (await context.cookies()).filter((c) => c.name === "gridrc_ws");
  expect(left).toEqual([]);
});

test("the front door, trail and brief are axe clean with no sideways scroll at 375", async ({ page }) => {
  for (const path of ["/", "/trail", "/brief"]) {
    await page.goto(path);
    await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
    await axeClean(page);
    await page.setViewportSize({ width: 375, height: 812 });
    expect(await page.evaluate(() => document.documentElement.scrollWidth), path).toBeLessThanOrEqual(375);
    await axeClean(page);
    await page.setViewportSize({ width: 1280, height: 720 });
  }
});
