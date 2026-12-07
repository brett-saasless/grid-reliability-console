import { describe, expect, it } from "vitest";
import { firmFlexSplit, fmtTime } from "./format";

describe("fmtTime", () => {
  it("shows the previous evening across the date line", () => {
    expect(fmtTime(Date.UTC(2027, 6, 1, 3, 30))).toBe("2027-06-30 19:30 PST");
  });
  it("is fixed UTC-8 in summer and winter", () => {
    expect(fmtTime(Date.UTC(2027, 0, 15, 20, 0))).toBe("2027-01-15 12:00 PST");
  });
  it("shows a dash when there is no time", () => {
    expect(fmtTime(undefined)).toBe("—");
  });
});

describe("firmFlexSplit", () => {
  it("rounds firm and flexible MW to at most one decimal and drops a trailing .0", () => {
    expect(firmFlexSplit(100, 56.52173913043478)).toBe("43.5 MW firm + 56.5 MW flexible IT");
    expect(firmFlexSplit(100, 20)).toBe("80 MW firm + 20 MW flexible IT");
    expect(firmFlexSplit(50, 0)).toBe("50 MW firm IT");
  });
  it("never shows the long raw fraction", () => {
    expect(firmFlexSplit(100, 56.52173913043478)).not.toMatch(/\d{3,}/);
  });
  it("treats a flexible load that rounds to zero as none", () => {
    expect(firmFlexSplit(50, 0.04)).toBe("50 MW firm IT");
  });
});
