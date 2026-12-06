// @vitest-environment node
import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import { buildingMetrics } from "./plantMetrics";
import type { Building } from "./types";

// The shared fixture at the repo root; absent in the public mirror.
const FIXTURE = new URL("../../testdata/plant-metrics.v1.json", import.meta.url);

type Row = {
  id: string;
  expect: { firmBackingPct: number; firmBackingTrimmedPct: number; nameplateUtilizationPct: number };
};

const seed = JSON.parse(readFileSync(new URL("../../fixtures/seed/seed.v1.json", import.meta.url), "utf8"));
const byId = (id: string): Building | undefined => seed.state.buildings.find((b: Building) => b.id === id);

/** The fixture's rows; null only when the file is absent (ENOENT). Any other read or parse error throws. */
function readRows(path: URL): Row[] | null {
  try {
    return (JSON.parse(readFileSync(path, "utf8")) as { rows: Row[] }).rows;
  } catch (e) {
    if ((e as { code?: string }).code === "ENOENT") return null;
    throw e;
  }
}

const rows = readRows(FIXTURE);

describe("fixture reader", () => {
  it("skips only when the file is absent, and fails on a malformed one", () => {
    expect(readRows(new URL("./no-such-fixture.json", import.meta.url))).toBeNull();
    expect(() => readRows(new URL("./plantMetrics.ts", import.meta.url))).toThrow(SyntaxError);
  });
});

describe("shared metrics fixture (console)", () => {
  if (!rows) {
    it.skip(`fixture absent: ${FIXTURE.pathname}`, () => {});
    return;
  }
  for (const row of rows) {
    it(`${row.id}: buildingMetrics on the seed building matches the fixture`, () => {
      const b = byId(row.id);
      expect(b).toBeDefined();
      expect(buildingMetrics(b as Building)).toEqual(row.expect);
    });
  }
});
