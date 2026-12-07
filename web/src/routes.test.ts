import { describe, expect, it } from "vitest";
import { crumbsFor, navGroups, routeFor } from "./routes";

describe("routeFor", () => {
  it("maps every ID prefix to its page", () => {
    const b = "/w/x";
    expect(routeFor("UCA-3", b)).toBe("/w/x/ucas/UCA-3");
    expect(routeFor("EXP-2", b)).toBe("/w/x/experiments/EXP-2");
    expect(routeFor("GD-2", b)).toBe("/w/x/gamedays/GD-2");
    expect(routeFor("AS-1", b)).toBe("/w/x/assertions#AS-1");
    expect(routeFor("TR-1", b)).toBe("/w/x/evidence#TR-1");
    expect(routeFor("v3", b)).toBe("/w/x/design-of-record#v3");
    expect(routeFor("LS-4", b)).toBe("/w/x/traceability#LS-4");
  });
});

describe("navGroups", () => {
  const labels = navGroups.flatMap((g) => g.items.map((i) => [i.path, i.label]));
  it("uses the plain rail labels, each on its old route", () => {
    expect(labels).toContainEqual(["ucas", "Unsafe actions"]);
    expect(labels).toContainEqual(["gamedays", "Supervised drills"]);
    expect(labels).toContainEqual(["design-of-record", "Approved design"]);
  });
  it("puts the Glossary in the Workspace group", () => {
    expect(navGroups.find((g) => g.heading === "Workspace")?.items).toContainEqual({
      path: "glossary",
      label: "Glossary",
    });
  });
});

describe("crumbsFor", () => {
  const b = "/w/x";
  it("gives every rail page Dashboard, its section and itself", () => {
    for (const g of navGroups)
      for (const i of g.items)
        expect(crumbsFor(`/${i.path}`, "", b)).toEqual([
          { label: "Dashboard", to: b },
          { label: g.heading },
          { label: i.label },
        ]);
  });
  it("adds the entity from an anchor or a detail route, linking the page", () => {
    expect(crumbsFor("/traceability", "#L-2", b)).toEqual([
      { label: "Dashboard", to: b },
      { label: "Unsafe conditions" },
      { label: "Traceability", to: "/w/x/traceability" },
      { label: "L-2" },
    ]);
    expect(crumbsFor("/gamedays/GD-2", "", b).map((c) => c.label)).toEqual([
      "Dashboard",
      "Experiments",
      "Supervised drills",
      "GD-2",
    ]);
  });
  it("handles the dashboards and unknown pages", () => {
    expect(crumbsFor("", "", b)).toEqual([{ label: "Dashboard" }]);
    expect(crumbsFor("/reliability", "", b).map((c) => c.label)).toEqual([
      "Dashboard",
      "Reliability dashboard",
    ]);
    expect(crumbsFor("/nope", "", b)).toEqual([{ label: "Dashboard", to: b }]);
  });
});
