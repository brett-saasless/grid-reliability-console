import { describe, expect, it } from "vitest";
import { render } from "@testing-library/react";
import { Status, Tier } from "./Status";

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
