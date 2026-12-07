// @vitest-environment node
import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import { BESS_BACKUP_RESERVE_PCT, PEAK_TRIM_HOURS, PEAK_TRIM_SHARE } from "./plantMetrics";
import { SHARED_FACTS } from "./sharedFacts.gen";
import { ownAssumptions } from "./sharedFacts";
import type { ParamDef } from "./types";

const seed = JSON.parse(readFileSync(new URL("../../fixtures/seed/seed.v1.json", import.meta.url), "utf8"));
const fact = (id: string) => {
  const f = SHARED_FACTS.facts.find((x) => x.id === id);
  if (!f) throw new Error(`${id}: missing from the shared facts`);
  return f;
};

describe("shared facts in the console", () => {
  it("peak trimming and the reserve match the file", () => {
    expect(PEAK_TRIM_SHARE, "peakTrim.share").toBe(fact("peakTrim.share").value);
    expect(PEAK_TRIM_HOURS, "peakTrim.hours").toBe(fact("peakTrim.hours").value);
    expect(BESS_BACKUP_RESERVE_PCT, "battery.reservePct").toBe(fact("battery.reservePct").value);
  });
  it("every seed building matches the file", () => {
    for (const b of seed.state.buildings) {
      expect(fact(`building.${b.id}.itMW`).value, `building.${b.id}.itMW`).toBe(b.itLoadMW);
      expect(fact(`building.${b.id}.mechMW`).value, `building.${b.id}.mechMW`).toBe(b.mechLoadMW);
      expect(fact(`battery.${b.id}.mw`).value, `battery.${b.id}.mw`).toBe(b.bessPowerMW);
    }
  });
});

const param = (key: string, kind: string, source: string): ParamDef => ({
  key,
  unit: "%",
  kind,
  label: key,
  min: 0,
  max: 100,
  default: 20,
  source,
  bool: false,
});

describe("ownAssumptions", () => {
  const params = [
    param("safety.socReserveFloorPercent", "safety-rule", "Assumption: 20 % held back"),
    param("bess.ratedPowerMW", "plant", "Published figure: 70 MW x 4 h"),
    param("plant.x", "plant", "Parameter, assumed"),
  ];
  it("returns the reserve with the safety-rule consequence and not the published figure", () => {
    const rows = ownAssumptions(params);
    const reserve = rows.find((r) => r.key === "safety.socReserveFloorPercent");
    expect(reserve?.ifWrong).toMatch(/controls engineer must confirm/);
    expect(rows.find((r) => r.key === "plant.x")?.ifWrong).toMatch(/re-validate the model/);
    expect(rows.some((r) => r.key === "bess.ratedPowerMW")).toBe(false);
  });
  it("adds assumed site and building sources only with a state", () => {
    expect(ownAssumptions(params).some((r) => r.key.includes("."))).toBe(true);
    expect(ownAssumptions(params).some((r) => r.key === "SITE-2.largeLoadTariff")).toBe(false);
    const rows = ownAssumptions(params, seed.state);
    const tariff = rows.find((r) => r.key === "SITE-2.largeLoadTariff");
    expect(tariff?.ifWrong).toBe("Only this site or building's figure changes.");
    expect(rows.some((r) => r.key === "B-6.energizeAtMs")).toBe(true);
  });
});
