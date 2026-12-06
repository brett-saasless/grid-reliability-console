import { describe, expect, it } from "vitest";
import { fmtTime } from "./format";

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
