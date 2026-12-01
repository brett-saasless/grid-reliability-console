import { expect, test, type Page } from "@playwright/test";
import AxeBuilder from "@axe-core/playwright";

async function start(page: Page) {
  await page.goto("/");
  await page.getByRole("button", { name: "Start my workspace" }).click();
  await page.waitForURL(/\/w\/[a-z2-7]{26}/);
  await expect(page.getByTestId("metric-uca-coverage")).toBeVisible();
  return page.url().replace(/\/$/, "");
}

// asPersona switches persona and returns the base URL that now carries it.
async function asPersona(page: Page, name: string) {
  await page.getByRole("button", { name: /SRE|Infra|Controls\/EE|Service team|Compliance|Leadership|Product/ }).first().click();
  await page.getByRole("menuitem", { name: new RegExp(name) }).click();
  await expect(page.locator(".persona .who").first()).toContainText(name);
  return page.url().match(/^.*\/w\/[a-z2-7]{26}\/as\/[^/#?]+/)![0];
}

test("a link alone never creates a workspace; the button does", async ({ page, request }) => {
  await page.goto("/");
  await expect(page.getByText("FICTIONAL DATA")).toBeVisible();
  const r = await request.get("/api/w/aaaaaaaaaaaaaaaaaaaaaaaaaa/state");
  expect(r.status()).toBe(404);
  await start(page);
  await expect(page.getByText("FICTIONAL DATA")).toBeVisible();
  await expect(page.getByTestId("metric-uca-coverage")).toContainText("below target");
  await expect(page.getByTestId("metric-hazard-assertions")).toContainText("on target");
  // The dashboard leads with a ranked attention list, most urgent first.
  await expect(page.locator(".headline")).toContainText("need action now");
  await expect(page.getByTestId("attention-INC-2")).toContainText("Incident open");
  await expect(page.getByTestId("metric-budget-SVC-2")).toContainText("at risk");
});

test("walk one hazard from control structure to evidence in under five clicks", async ({ page }) => {
  const base = await start(page);
  await page.goto(`${base}/control-structure`);
  await page.getByRole("button", { name: /N-DISP dispatch-gateway/ }).click(); // 1: select node
  await page.getByRole("link", { name: "UCA-3" }).first().click(); // 2: the UCA
  await expect(page.getByRole("heading", { level: 1 })).toContainText("after the DR window closed");
  await expect(page.getByText("H-4").first()).toBeVisible();
  await page.getByRole("link", { name: "GD-2" }).click(); // 3: evidence record
  await expect(page.getByText("imported, unconfirmed")).toBeVisible();
  await expect(page.locator("text=Assertions on this trace")).toContainText("AS-4");
  await page.getByRole("navigation", { name: "Breadcrumb" }).getByRole("link", { name: "UCA-3" }).click(); // 4: back up the chain
  await page.getByRole("link", { name: "EXP-2" }).click(); // 5: the experiment
  await expect(page.getByText("Design-change run")).toBeVisible();
});

test("edit a parameter, see recompute and stale flags; refusals name the rule", async ({ page }) => {
  const base = await start(page);
  await page.goto(`${base}/design-of-record`);
  await page.getByRole("button", { name: "Edit pcs.restoreMs" }).click();
  await page.getByLabel("pcs.restoreMs").fill("150");
  await page.getByRole("button", { name: "Save" }).click();
  await expect(page.locator(".topbar")).toContainText("head v4");
  await expect(page.locator("#v4")).toContainText("not twin-validated");
  await expect(page.locator("#v4")).toContainText("not reproduced");
  await page.goto(`${base}/`);
  // Stale results read as updating, never as failing.
  await expect(page.getByTestId("metric-hazard-assertions")).not.toContainText("below target");
  await page.goto(`${base}/design-of-record`);
  await page.getByRole("button", { name: "Edit safety.socReserveFloorPercent" }).click();
  await page.getByLabel("safety.socReserveFloorPercent").fill("95");
  await page.getByRole("button", { name: "Save" }).click();
  await expect(page.getByRole("alert")).toContainText("SPEC.params.safety.socReserveFloorPercent");
  await expect(page.getByRole("alert")).toContainText("To make it allowed");
  await page.getByRole("button", { name: "Re-analyse" }).first().click();
  await expect(page.locator(".jobbar")).toContainText("done", { timeout: 45_000 });
  await page.goto(`${base}/`);
  await expect(page.getByTestId("metric-stale-scenarios")).toContainText("on target");
  await expect(page.getByTestId("metric-hazard-assertions")).toContainText("on target");
});

test("only controls/EE confirms plant-touching tiers; hard rules lock thermal runaway", async ({ page }) => {
  await start(page);
  const ivo = await asPersona(page, "Ivo");
  expect(ivo).toMatch(/\/as\/P-2$/);
  await page.goto(`${ivo}/ucas/UCA-2`);
  await expect(page.getByText("Confirming needs Controls/EE").first()).toBeVisible();
  await expect(page.getByRole("button", { name: /^Confirm / })).toHaveCount(0);
  const cleo = await asPersona(page, "Cleo");
  await page.getByRole("button", { name: /^Confirm LS-\d+ as GameDay$/ }).first().click();
  const sheet = page.getByRole("dialog");
  await expect(sheet).toContainText("What this changes");
  await expect(sheet.getByRole("button", { name: /^Confirm LS-\d+ as GameDay$/ })).toBeDisabled();
  await sheet.getByLabel(/Why\?/).fill("Supervised GameDay with a controls observer and abort criteria.");
  await sheet.getByRole("button", { name: /^Confirm LS-\d+ as GameDay$/ }).click();
  await expect(page.getByText(/by Cleo \(Controls\/EE\)/)).toBeVisible();
  await expect(page.getByText("Supervised GameDay with a controls observer")).toBeVisible();
  await page.goto(`${cleo}/ucas/UCA-9`);
  await expect(page.locator("#LS-13")).toContainText("locked by R10.thermal-runaway");
  await expect(page.locator("#LS-13").getByRole("button", { name: /as GameDay/ })).toHaveCount(0);
});

test("promotion is gated on fidelity, and compliance is read-only", async ({ page }) => {
  const base = await start(page);
  await page.goto(`${base}/experiments/EXP-2`);
  await page.getByRole("button", { name: "Promote insight" }).click();
  await expect(page.getByRole("alert")).toContainText("R23.fidelity-gate");
  await asPersona(page, "Carmen");
  await expect(page.getByRole("button", { name: "Promote insight" })).toHaveCount(0);
  await expect(page.locator("button.editbtn")).toHaveCount(0);
});

test("the product manager lands on plant and commissioning readiness", async ({ page }) => {
  await start(page);
  const pia = await asPersona(page, "Pia");
  // Dates are measured against the scenario's own date, so the countdown is
  // fixed and never negative however long after the seed this runs.
  await expect(page.locator(".headline")).toHaveText(/^Larch Hollow DH1 energizes in 101 days: 2 of 7 commissioning tests passed\.$/);
  const dh1 = page.getByRole("region", { name: "Larch Hollow DH1 readiness" });
  await expect(dh1).toContainText("Tenant: Ostara AI");
  await expect(dh1).toContainText("on track");
  await expect(dh1.getByRole("list", { name: /Why Larch Hollow DH1/ })).toContainText("recorded but not yet graded");
  await expect(dh1).toContainText("Required by the tenant's AI/ML, variable load profile");
  await expect(page.getByRole("heading", { name: "Who owes what" })).toBeVisible();
  await expect(page.getByRole("cell", { name: "Calder Switchgear (fictional)", exact: true }).first()).toBeVisible();
  await expect(page.getByText("Blocks energization")).toHaveCount(0);
  await expect(page.locator("button.editbtn")).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Re-analyse" })).toHaveCount(1); // a refresh, open to every persona
  // A failed test blocks the building and is named as the reason.
  const api = pia.replace(/\/w\//, "/api/w/").replace(/\/as\/.*$/, "");
  const r = await page.request.patch(`${api}/entities/evidence/EV-1`, { data: { result: "fail" }, headers: { "X-Persona": "P-1", Origin: new URL(pia).origin } });
  expect(r.status()).toBe(200);
  await expect(dh1).toContainText("blocked");
  await expect(dh1.getByRole("list", { name: /Why Larch Hollow DH1/ })).toContainText("1 test failed: Full-load commissioning test");
  // The reliability dashboard is one link away, not the same page again.
  await page.getByRole("link", { name: "reliability dashboard" }).click();
  await expect(page).toHaveURL(/\/as\/P-7\/reliability$/);
  await expect(page.getByTestId("metric-uca-coverage")).toBeVisible();
  await page.goto(`${pia}/settings`);
  await expect(page.getByRole("button", { name: "Add persona" })).toHaveCount(0);
});

test("the persona is in the URL: deep links, switching and bare links", async ({ page }) => {
  const base = await start(page);
  expect(base).toMatch(/\/as\/P-1$/);
  const root = base.replace(/\/as\/P-1$/, "");
  await page.goto(`${root}/as/P-7/commissioning`);
  await expect(page.locator(".persona .who").first()).toContainText("Pia");
  await expect(page.getByRole("heading", { name: "Who owes what" })).toBeVisible();
  await page.getByRole("link", { name: "Evidence ledger" }).click();
  await expect(page).toHaveURL(/\/as\/P-7\/evidence$/);
  await asPersona(page, "Cleo");
  await expect(page).toHaveURL(/\/as\/P-3\/evidence$/);
  await page.goto(`${root}/ucas`);
  await expect(page).toHaveURL(/\/as\/P-3\/ucas$/);
  // An unknown persona opens as the one last used here, never as the SRE.
  await page.goto(`${root}/as/P-99/ucas`);
  await expect(page).toHaveURL(/\/as\/P-3\/ucas$/);
  // Arriving by deep link is audited like a switch from the menu.
  await page.goto(`${root}/as/P-7/audit`);
  await expect(page.locator("main")).toContainText("now acting as Pia");
});

test("a forged persona id in a fresh browser opens read-only, never as the SRE", async ({ page, browser }) => {
  const base = await start(page);
  const root = base.replace(/\/as\/P-1$/, "");
  const fresh = await browser.newContext();
  const p2 = await fresh.newPage();
  // Rights arriving after the workspace must not let the SRE win the race.
  await p2.route("**/api/meta", async (route) => { await new Promise((r) => setTimeout(r, 1500)); await route.continue(); });
  await p2.goto(`${root}/as/P-99/ucas`);
  await expect(p2).toHaveURL(/\/as\/P-5\/ucas$/);
  await expect(p2.locator(".persona .who").first()).toContainText("Carmen");
  await fresh.close();
});

test("AskMe streams an answer and is hidden when the server has no key", async ({ page }) => {
  await start(page);
  await expect(page.getByRole("button", { name: "AskMe" })).toHaveCount(0); // this server has no AskMe key
  // Turn the button on and stub the answer in the browser: no model is called.
  await page.route("**/api/meta", async (route) => {
    const res = await route.fetch();
    await route.fulfill({ response: res, json: { ...(await res.json()), askme: true } });
  });
  let sent: unknown = null;
  await page.route("**/askme", async (route) => {
    sent = route.request().postDataJSON();
    await route.fulfill({ status: 200, contentType: "application/x-ndjson", body: [
      JSON.stringify({ t: "text", v: "Brett designed it; agents he directed wrote most of the code. " }),
      JSON.stringify({ t: "text", v: "See https://example.invalid/repo/blob/main/README.md" }),
      JSON.stringify({ t: "done", remaining: 1000 }),
    ].join("\n") + "\n" });
  });
  await page.reload();
  await page.getByRole("button", { name: "AskMe" }).click();
  const panel = page.getByRole("complementary", { name: /AskMe/ });
  await expect(panel).toContainText("Other topics: use your own AI assistant");
  await panel.getByRole("button", { name: "Who built this, and how?" }).click();
  await expect(panel.getByRole("status")).toHaveText("Answer complete.");
  await expect(panel).toContainText("agents he directed");
  await expect(panel.getByRole("link", { name: /README\.md/ })).toHaveAttribute("rel", "noopener noreferrer");
  expect(sent).toEqual({ messages: [{ role: "user", text: "Who built this, and how?" }] });
  for (const theme of ["light", "dark"]) {
    await page.evaluate((t) => document.documentElement.setAttribute("data-theme", t), theme);
    const r = await new AxeBuilder({ page }).include(".askme").withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"]).analyze();
    expect(r.violations.map((x) => `${theme}: ${x.id} ${x.nodes[0]?.target}`)).toEqual([]);
  }
  // Escape in another menu leaves AskMe open.
  await page.getByRole("button", { name: /SRE/ }).first().click();
  await page.getByRole("menuitem").first().focus();
  await page.keyboard.press("Escape");
  await expect(panel).toHaveCount(1);
  await panel.getByLabel("Your question").focus();
  await page.keyboard.press("Escape");
  await expect(panel).toHaveCount(0);
  await expect(page.getByRole("button", { name: "AskMe" })).toBeFocused();
});

test("an AskMe answer with no text does not lock the conversation", async ({ page }) => {
  await start(page);
  await page.route("**/api/meta", async (route) => {
    const res = await route.fetch();
    await route.fulfill({ response: res, json: { ...(await res.json()), askme: true } });
  });
  const bodies: { messages: { role: string; text: string }[] }[] = [];
  await page.route("**/askme", async (route) => {
    bodies.push(route.request().postDataJSON());
    const done = JSON.stringify({ t: "done", refused: bodies.length === 1, remaining: 1000 });
    const body = bodies.length === 1 ? done : [JSON.stringify({ t: "text", v: "An answer." }), done].join("\n");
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
  expect(bodies[1].messages).toEqual([{ role: "user", text: "second" }]);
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
  await expect(page.getByRole("dialog")).toContainText("10 UCAs");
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
  await expect(page.getByRole("cell", { name: "Leif" })).toBeVisible();
  await page.getByRole("button", { name: "Reset to seed…" }).click();
  await expect(page.getByRole("dialog")).toContainText("The audit trail is kept");
  await page.getByRole("dialog").getByRole("button", { name: "Cancel" }).click();
  await page.getByRole("button", { name: "Delete workspace…" }).click();
  await expect(page.getByRole("dialog")).toContainText("audit entries, now and for good");
  await page.getByRole("dialog").getByRole("button", { name: "Delete workspace" }).click();
  await page.waitForURL((u) => u.pathname === "/");
  await expect(page.getByRole("button", { name: "Start my workspace" })).toBeVisible();
  await expect(page.getByText("Idle workspaces are deleted after 30 days")).toBeVisible();
  const res = await page.request.get(`${base.replace(/\/w\//, "/api/w/")}/state`);
  expect(res.status()).toBe(404);
});

const views = ["", "control-structure", "ucas", "ucas/UCA-3", "experiments", "experiments/EXP-1", "faults", "assertions", "gamedays", "gamedays/GD-2",
  "traceability", "slos", "incidents", "incidents/INC-1", "commissioning", "reliability", "evidence", "deploy-safety", "design-of-record", "audit", "method", "settings"];

for (const theme of ["light", "dark"]) {
  test(`no WCAG 2.2 AA violations on any main view (${theme})`, async ({ page }) => {
    test.setTimeout(120_000);
    const base = await start(page);
    await page.evaluate((t) => localStorage.setItem("gridrc.theme", t), theme);
    const failures: string[] = [];
    for (const v of views) {
      await page.goto(`${base}/${v}`);
      await page.waitForTimeout(v.startsWith("experiments/") ? 1500 : 300);
      const r = await new AxeBuilder({ page }).withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"]).analyze();
      for (const x of r.violations) failures.push(`/${v}: ${x.id} (${x.nodes.length}) ${x.nodes[0]?.target}`);
    }
    expect(failures).toEqual([]);
  });
}
