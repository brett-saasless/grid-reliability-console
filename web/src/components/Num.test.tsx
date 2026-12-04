import { describe, expect, it } from "vitest";
import { render } from "@testing-library/react";
import { Num } from "./Num";

describe("Num", () => {
  it("always shows the unit and the source", () => {
    const { container } = render(<Num v={50} unit="MW" src="Vendor datasheet, table 2" />);
    expect(container.textContent).toBe("50MW");
    expect(container.querySelector("[data-src]")?.getAttribute("data-src")).toBe("Vendor datasheet, table 2");
    expect(container.querySelector("[tabindex='0']")).not.toBeNull();
  });
  it("says no data instead of zero for a missing value", () => {
    const { container } = render(<Num v={null} unit="%" />);
    expect(container.textContent).toBe("no data");
  });
});
