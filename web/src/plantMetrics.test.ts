// @vitest-environment node
import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import { buildingMetrics, firmBackingLabel, peakTrim } from "./plantMetrics";
import type { Building } from "./types";

const seed = JSON.parse(readFileSync(new URL("../../fixtures/seed/seed.v1.json", import.meta.url), "utf8"));
const byId = (id: string): Building => seed.state.buildings.find((b: Building) => b.id === id);

describe("buildingMetrics", () => {
  it("computes B-1 from the seed", () => {
    expect(buildingMetrics(byId("B-1"))).toEqual({
      firmBackingPct: 28.6,
      firmBackingTrimmedPct: 40.5,
      nameplateUtilizationPct: 85,
    });
  });
  it("computes B-2 from the seed", () => {
    expect(buildingMetrics(byId("B-2"))).toEqual({
      firmBackingPct: 57.1,
      firmBackingTrimmedPct: 69,
      nameplateUtilizationPct: 60,
    });
  });
  it("computes B-5 from contracted IT less the opportunistic block", () => {
    expect(buildingMetrics(byId("B-5"))).toEqual({
      firmBackingPct: 60,
      firmBackingTrimmedPct: 71.9,
      nameplateUtilizationPct: 60,
    });
  });
  it("computes B-6: (50 - 4) x (1 - 6/46) = 40 firm", () => {
    expect(buildingMetrics(byId("B-6"))).toEqual({
      firmBackingPct: 57.1,
      firmBackingTrimmedPct: 69,
      nameplateUtilizationPct: 60,
    });
  });
  it("is null with no agreed split (B-3) and for a lab building (B-4)", () => {
    expect(buildingMetrics(byId("B-3"))).toBeNull();
    expect(buildingMetrics(byId("B-4"))).toBeNull();
  });
  it("is null for a lab building even with a split", () => {
    expect(buildingMetrics({ ...byId("B-1"), status: "lab" })).toBeNull();
  });
  it("labels the column with the trimmed figure, and — with no metrics", () => {
    expect(firmBackingLabel(buildingMetrics(byId("B-1")))).toBe("28.6% (40.5% with peak trimming)");
    expect(firmBackingLabel(buildingMetrics(byId("B-3")))).toBe("—");
  });
});

// The same cases as Plant Desk's pm/src/engine/peakTrim.test.ts.
describe("peakTrim", () => {
  it("a 70 MW feed at PUE 1.4 with a full battery adds 8.333 MW of firm", () => {
    const t = peakTrim({ feedMW: 70, pue: 1.4, bessMWhAboveReserve: 224 });
    expect(t.firmNoTrimMW).toBeCloseTo(50, 3);
    expect(t.firmWithTrimMW).toBeCloseTo(58.333, 3);
    expect(t.extraFirmMW).toBeCloseTo(8.333, 3);
    expect(t.limitedByBattery).toBe(false);
  });
  it("a small battery limits the extra firm, and firm-with-trim stays capped", () => {
    const t = peakTrim({ feedMW: 70, pue: 1.4, bessMWhAboveReserve: 20 });
    expect(t.extraFirmMW).toBeCloseTo(5 / 1.4, 3);
    expect(t.limitedByBattery).toBe(true);
    expect(t.firmWithTrimMW).toBeCloseTo(50 + 5 / 1.4, 9);
  });
  it("a PUE of 1 has nothing to trim, and nonsense inputs give zeros, not NaN", () => {
    expect(peakTrim({ feedMW: 70, pue: 1, bessMWhAboveReserve: 224 }).extraFirmMW).toBe(0);
    const z = peakTrim({ feedMW: 0, pue: 0, bessMWhAboveReserve: 10 });
    expect(Object.values(z).every((v) => v === 0 || v === false)).toBe(true);
  });
});
