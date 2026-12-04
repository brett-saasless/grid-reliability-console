import { describe, expect, it } from "vitest";
import { DAY, buildingReadiness, nextToEnergize, owedBy, testOutcome, type Outcome } from "./commissioning";
import type { Building, EvidenceRecord, Requirement } from "./types";

const asOf = Date.UTC(2026, 9, 12);
const b: Building = {
  id: "B-1",
  siteId: "S",
  name: "DH1",
  itLoadMW: 50,
  mechLoadMW: 20,
  bessPowerMW: 75,
  bessDurationH: 4,
  status: "commissioning",
  energizeAtMs: asOf + 100 * DAY,
};
const req = (
  id: string,
  type: string,
  dueInDays?: number,
  owner?: string,
  ownerKind?: string,
): Requirement => ({
  id,
  text: `${type} test for B-1`,
  evidenceType: type,
  buildingId: "B-1",
  source: "",
  owner,
  ownerKind,
  dueAtMs: dueInDays === undefined ? undefined : asOf + dueInDays * DAY,
});
const traces = new Set(["TR-1"]);
const rec = (
  type: string,
  result: string,
  daysAgo: number,
  traced = true,
  provenance = "seeded",
): EvidenceRecord => ({
  id: `EV-${type}-${daysAgo}`,
  type,
  buildingId: "B-1",
  title: "",
  dateMs: asOf - daysAgo * DAY,
  result,
  provenance,
  traceId: traced ? "TR-1" : undefined,
  ucaIds: [],
  assertionIds: [],
});
const all = (o: Outcome, ...rs: Requirement[]) => new Map(rs.map((r) => [r.id, o]));

describe("testOutcome", () => {
  const r = req("RQ-1", "full-load");
  it("counts a failed test as failed", () => {
    expect(testOutcome(r, [rec("full-load", "fail", 1)], traces)).toBe("failed");
  });
  it("tells a graded pass from a recording nobody graded", () => {
    expect(testOutcome(r, [rec("full-load", "pass", 1)], traces)).toBe("passed");
    expect(testOutcome(r, [rec("full-load", "recorded", 1)], traces)).toBe("pending");
  });
  it("never passes a test on a hand-typed pass", () => {
    expect(testOutcome(r, [rec("full-load", "pass", 1, false, "hand-entered")], traces)).toBe("unverified");
    expect(
      testOutcome(
        r,
        [rec("full-load", "recorded", 3), rec("full-load", "pass", 1, false, "hand-entered")],
        traces,
      ),
    ).toBe("pending");
  });
  it("does not let a newer hand-typed pass hide an older traced fail", () => {
    expect(
      testOutcome(
        r,
        [rec("full-load", "fail", 5), rec("full-load", "pass", 1, false, "hand-entered")],
        traces,
      ),
    ).toBe("failed");
  });
  it("does not count an unconfirmed import or a missing trace", () => {
    const unconfirmed = {
      ...rec("full-load", "pass", 1, true, "imported"),
      confirmation: { state: "imported-unconfirmed" },
    };
    expect(testOutcome(r, [unconfirmed], traces)).toBe("unverified");
    expect(testOutcome(r, [rec("full-load", "pass", 1)], new Set())).toBe("unverified");
  });
  it("judges by the latest record", () => {
    expect(testOutcome(r, [rec("full-load", "fail", 5), rec("full-load", "pass", 1)], traces)).toBe("passed");
    expect(testOutcome(r, [rec("full-load", "pass", 5), rec("full-load", "fail", 1)], traces)).toBe("failed");
  });
  it("reports a test with no record as missing", () => {
    expect(testOutcome(r, [rec("no-load", "pass", 1)], traces)).toBe("missing");
  });
});

describe("buildingReadiness", () => {
  it("is ready only when every test passed, with no reasons left", () => {
    const rs = [req("RQ-1", "a", 30), req("RQ-2", "b", 30)];
    const rd = buildingReadiness(b, rs, all("passed", ...rs), asOf);
    expect(rd.verdict).toBe("ready");
    expect(rd.reasons).toEqual([]);
    expect(rd.passed).toBe(2);
  });
  it("blocks on a failed test and names it", () => {
    const rs = [req("RQ-1", "full-load", 30), req("RQ-2", "no-load", 30)];
    const rd = buildingReadiness(
      b,
      rs,
      new Map<string, Outcome>([
        ["RQ-1", "failed"],
        ["RQ-2", "passed"],
      ]),
      asOf,
    );
    expect(rd.verdict).toBe("blocked");
    expect(rd.reasons.join(" ")).toContain("full-load test");
  });
  it("blocks on a test past its due date", () => {
    const rs = [req("RQ-1", "a", -1)];
    expect(buildingReadiness(b, rs, all("pending", ...rs), asOf).verdict).toBe("blocked");
  });
  it("is at risk, with a reason, when an open test is due within two weeks", () => {
    const rs = [req("RQ-1", "a", 10), req("RQ-2", "b", 60)];
    const rd = buildingReadiness(b, rs, all("missing", ...rs), asOf);
    expect(rd.verdict).toBe("at-risk");
    expect(rd.reasons.some((x) => x.includes("due within 14 days"))).toBe(true);
  });
  it("is on track when open tests are not yet due, and says why", () => {
    const rs = [req("RQ-1", "a", 60)];
    const rd = buildingReadiness(b, rs, all("pending", ...rs), asOf);
    expect(rd.verdict).toBe("on-track");
    expect(rd.reasons).toEqual(["1 test recorded but not yet graded pass or fail."]);
  });
  it("never reports a negative countdown: a passed date is its own verdict", () => {
    const past = { ...b, energizeAtMs: asOf - 5 * DAY };
    const rs = [req("RQ-1", "a")];
    expect(buildingReadiness(past, rs, all("pending", ...rs), asOf).verdict).toBe("date-passed");
    expect(buildingReadiness(past, rs, all("passed", ...rs), asOf).verdict).toBe("energized");
  });
  it("treats a date a few hours past as passed, not as in 0 days", () => {
    const hours = { ...b, energizeAtMs: asOf - 3_600_000 };
    const rd = buildingReadiness(hours, [req("RQ-1", "a")], all("pending", req("RQ-1", "a")), asOf);
    expect(rd.past).toBe(true);
    expect(rd.verdict).toBe("date-passed");
  });
  it("handles a test with no due date or owner", () => {
    const rs = [req("RQ-1", "a")];
    expect(buildingReadiness(b, rs, all("missing", ...rs), asOf).verdict).toBe("on-track");
  });
});

describe("nextToEnergize", () => {
  it("returns null when every date has passed instead of a past building", () => {
    expect(nextToEnergize([{ ...b, energizeAtMs: asOf - DAY }], asOf)).toBeNull();
  });
  it("returns the soonest future building", () => {
    const later = { ...b, id: "B-2", energizeAtMs: asOf + 200 * DAY };
    expect(nextToEnergize([later, b], asOf)?.id).toBe("B-1");
  });
});

describe("owedBy", () => {
  it("leaves out passed tests and never gives an unassigned test another owner's kind", () => {
    const rs = [
      req("RQ-1", "a", 10, "Acme (fictional)", "supplier"),
      req("RQ-2", "b", 10),
      req("RQ-3", "c", 10, "Acme (fictional)", "supplier"),
    ];
    const out = owedBy(
      rs,
      new Map<string, Outcome>([
        ["RQ-1", "missing"],
        ["RQ-2", "missing"],
        ["RQ-3", "passed"],
      ]),
      asOf,
    );
    expect(out).toHaveLength(2);
    expect(out.find((o) => o.owner === "unassigned")?.kind).toBe("");
    expect(out.find((o) => o.owner === "Acme (fictional)")?.open.map((r) => r.id)).toEqual(["RQ-1"]);
  });
  it("puts owners with overdue tests first", () => {
    const rs = [
      req("RQ-1", "a", 30, "Late Co", "contractor"),
      req("RQ-2", "b", -3, "Early Co", "contractor"),
    ];
    expect(owedBy(rs, all("missing", ...rs), asOf)[0].owner).toBe("Early Co");
  });
});
