// @vitest-environment node
import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import { GUIDE_KEY, SRE_STEPS, currentStep, guideHidden } from "./startHere";
import { SRE_PERSONA } from "./copy";

const seed = JSON.parse(readFileSync(new URL("../../fixtures/seed/seed.v1.json", import.meta.url), "utf8"));

function fakeStorage(init: Record<string, string> = {}): Storage {
  const m = new Map(Object.entries(init));
  return {
    getItem: (k: string) => m.get(k) ?? null,
    setItem: (k: string, v: string) => void m.set(k, v),
    removeItem: (k: string) => void m.delete(k),
    clear: () => m.clear(),
    key: () => null,
    get length() {
      return m.size;
    },
  };
}

describe("currentStep", () => {
  it("follows the page", () => {
    expect(currentStep(SRE_STEPS, "/experiments/EXP-7", "")).toBe(1);
    expect(currentStep(SRE_STEPS, "/experiments/EXP-7", "#promote")).toBe(3);
    expect(currentStep(SRE_STEPS, "design-of-record", "")).toBe(2);
    expect(currentStep(SRE_STEPS, "", "")).toBe(0);
    expect(currentStep(SRE_STEPS, "/", "")).toBe(0);
  });
  it("is null off the path", () => {
    expect(currentStep(SRE_STEPS, "experiments/EXP-99", "")).toBeNull();
    expect(currentStep(SRE_STEPS, "ucas", "")).toBeNull();
  });
  it("uses a path-only match only on a step without a hash", () => {
    expect(currentStep(SRE_STEPS, "experiments/EXP-7", "#other")).toBe(1);
  });
});

describe("guideHidden", () => {
  it("is false when storage throws", () => {
    const boom = {
      getItem: () => {
        throw new Error("blocked");
      },
      removeItem: () => {
        throw new Error("blocked");
      },
    } as unknown as Storage;
    expect(guideHidden(boom, GUIDE_KEY, "")).toBe(false);
    expect(guideHidden(boom, GUIDE_KEY, "?guide=1")).toBe(false);
  });
  it("is true after a dismissal, and ?guide=1 clears it", () => {
    const s = fakeStorage({ [GUIDE_KEY]: "dismissed" });
    expect(guideHidden(s, GUIDE_KEY, "")).toBe(true);
    expect(guideHidden(s, GUIDE_KEY, "?guide=1")).toBe(false);
    expect(s.getItem(GUIDE_KEY)).toBeNull();
  });
  it("honors a custom key for the read and the clear", () => {
    const s = fakeStorage({ other: "dismissed", [GUIDE_KEY]: "dismissed" });
    expect(guideHidden(s, "other", "")).toBe(true);
    expect(guideHidden(s, "other", "?guide=1")).toBe(false);
    expect(s.getItem("other")).toBeNull();
    expect(s.getItem(GUIDE_KEY)).toBe("dismissed");
  });
  it("is false with no storage", () => {
    expect(guideHidden(undefined, GUIDE_KEY, "")).toBe(false);
  });
});

describe("copy", () => {
  it("names the SRE as the seed does", () => {
    const p = seed.state.personas.find((x: { id: string }) => x.id === "P-1");
    expect(SRE_PERSONA).toBe(p.name);
  });
});
