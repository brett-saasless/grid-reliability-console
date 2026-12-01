import { describe, expect, it } from "vitest";
import { render } from "@testing-library/react";
import { Num, Status, Tier, routeFor } from "./ui";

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

describe("Num", () => {
  it("always shows the unit and the source", () => {
    const { container } = render(<Num v={50} unit="MW" src="Research §2" />);
    expect(container.textContent).toBe("50MW");
    expect(container.querySelector("[data-src]")?.getAttribute("data-src")).toBe("Research §2");
    expect(container.querySelector("[tabindex='0']")).not.toBeNull();
  });
  it("says no data instead of zero for a missing value", () => {
    const { container } = render(<Num v={null} unit="%" />);
    expect(container.textContent).toBe("no data");
  });
});

describe("Status and Tier", () => {
  it("never relies on colour alone: a shape and a plain word", () => {
    const { container } = render(<Status s="fail" />);
    expect(container.textContent).toBe("fail");
    expect(container.querySelector("svg rect")).not.toBeNull();
    const pass = render(<Status s="pass" />).container;
    expect(pass.querySelector("svg path")).not.toBeNull();
  });
  it("names tiers in words with distinct shapes", () => {
    const a = render(<Tier t="simulation-only" />).container;
    const b = render(<Tier t="gameday" />).container;
    expect(a.textContent).toBe("simulation only");
    expect(b.textContent).toBe("GameDay");
    expect(a.innerHTML).not.toBe(b.innerHTML);
  });
});
