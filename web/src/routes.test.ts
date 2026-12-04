import { describe, expect, it } from "vitest";
import { routeFor } from "./routes";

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
