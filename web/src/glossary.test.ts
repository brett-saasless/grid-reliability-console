import { describe, expect, it } from "vitest";
import { GLOSSARY } from "./glossary";
import { BANNED_NAMES } from "./testing/bannedNames";

const TABLE: [string, string, string][] = [
  ["stpa", "hazard analysis", "STPA"],
  ["uca", "unsafe action", "UCA (unsafe control action)"],
  ["ls", "failure scenario", "LS (loss scenario)"],
  ["tier", "test type", "tier: software chaos, GameDay or simulation-only"],
  ["gameday", "supervised drill", "GameDay"],
  ["fidelity-gate", "evidence check", "fidelity gate (promotion gate)"],
  ["design-of-record", "approved design", "design of record"],
  ["twin", "simulated plant", "digital twin"],
  ["soc", "battery charge", "SoC (state of charge)"],
];

describe("GLOSSARY", () => {
  it("has every table row with its exact plain label and term", () => {
    for (const [id, plain, term] of TABLE) {
      const e = GLOSSARY.find((g) => g.id === id);
      expect(e, id).toBeDefined();
      expect(e?.plain).toBe(plain);
      expect(e?.term).toBe(term);
    }
  });
  it("covers hazards and sign-off roles too", () => {
    expect(GLOSSARY.some((g) => g.id === "hazard")).toBe(true);
    expect(GLOSSARY.some((g) => g.id === "signoff")).toBe(true);
  });
  it("gives the sign-off entry the plain label 'who signs off'", () => {
    const e = GLOSSARY.find((g) => g.id === "signoff");
    expect(e?.plain).toBe("who signs off");
    expect(e?.plain).not.toBe(e?.term);
  });
  it("has unique ids", () => {
    const ids = GLOSSARY.map((g) => g.id);
    expect(new Set(ids).size).toBe(ids.length);
  });
  it("has non-empty definitions that name no banned name", () => {
    for (const g of GLOSSARY) {
      expect(g.definition.trim().length, g.id).toBeGreaterThan(0);
      expect(`${g.plain} ${g.term} ${g.definition}`).not.toMatch(BANNED_NAMES);
    }
  });
});
