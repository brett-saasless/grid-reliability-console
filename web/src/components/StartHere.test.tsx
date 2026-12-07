import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { StartHere } from "./StartHere";
import { GUIDE_KEY, SRE_STEPS, useGuide } from "../startHere";
import { safeDecode } from "../routes";

const heading = "Start here: test heading";
const payoff = "That is the payoff.";

function show(current: number | null, hidden = false, onHide = () => undefined) {
  return render(
    <MemoryRouter>
      <StartHere
        steps={SRE_STEPS}
        heading={heading}
        payoff={payoff}
        hidden={hidden}
        onHide={onHide}
        current={current}
      />
    </MemoryRouter>,
  );
}

describe("StartHere", () => {
  afterEach(() => {
    cleanup();
    localStorage.clear();
  });
  it("lists four links and marks only the current one", () => {
    show(1);
    const nav = screen.getByRole("navigation", { name: "Start here" });
    const links = nav.querySelectorAll("a");
    expect(links).toHaveLength(4);
    expect(links[1].getAttribute("aria-current")).toBe("step");
    for (const i of [0, 2, 3]) expect(links[i].hasAttribute("aria-current")).toBe(false);
  });
  it("marks nothing off the path", () => {
    show(null);
    expect(document.querySelectorAll("[aria-current]")).toHaveLength(0);
  });
  it("calls onHide", () => {
    const onHide = vi.fn();
    show(0, false, onHide);
    fireEvent.click(screen.getByRole("button", { name: "Hide the guide" }));
    expect(onHide).toHaveBeenCalledOnce();
  });
  it("shows the payoff on step 4 only", () => {
    show(3);
    expect(screen.getByText(payoff)).toBeTruthy();
    cleanup();
    show(2);
    expect(screen.queryByText(payoff)).toBeNull();
  });
  it("with autoFocus, focuses Hide the guide on mount", () => {
    render(
      <MemoryRouter>
        <StartHere
          steps={SRE_STEPS}
          heading={heading}
          payoff={payoff}
          hidden={false}
          onHide={() => undefined}
          autoFocus
        />
      </MemoryRouter>,
    );
    expect(document.activeElement).toBe(screen.getByRole("button", { name: "Hide the guide" }));
  });
  it("is not a dialog", () => {
    show(0);
    expect(document.querySelector('[role="dialog"], [aria-modal]')).toBeNull();
  });
  it("renders nothing when hidden", () => {
    show(0, true);
    expect(screen.queryByRole("navigation", { name: "Start here" })).toBeNull();
  });
  function Host({ search }: { search: string }) {
    const g = useGuide(GUIDE_KEY, search);
    return (
      <MemoryRouter>
        <StartHere
          steps={SRE_STEPS}
          heading={heading}
          payoff={payoff}
          hidden={g.hidden}
          onHide={g.hide}
          current={0}
        />
      </MemoryRouter>
    );
  }
  const strip = () => screen.queryByRole("navigation", { name: "Start here" });
  it("with ?guide=1, hiding sticks across a re-render and a fresh mount", () => {
    localStorage.setItem(GUIDE_KEY, "dismissed");
    const { rerender, unmount } = render(<Host search="?guide=1" />);
    expect(localStorage.getItem(GUIDE_KEY)).toBeNull();
    expect(strip()).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Hide the guide" }));
    expect(strip()).toBeNull();
    expect(localStorage.getItem(GUIDE_KEY)).toBe("dismissed");
    rerender(<Host search="?guide=1" />);
    expect(strip()).toBeNull();
    unmount();
    render(<Host search="" />);
    expect(strip()).toBeNull();
  });
  it("a dismissed visitor arriving with ?guide=1 sees the strip again", () => {
    localStorage.setItem(GUIDE_KEY, "dismissed");
    render(<Host search="?guide=1" />);
    expect(strip()).toBeTruthy();
  });
  it("a malformed hash does not throw", () => {
    expect(() => safeDecode("%")).not.toThrow();
    expect(safeDecode("%")).toBe("%");
    expect(safeDecode("a%20b")).toBe("a b");
  });
});
