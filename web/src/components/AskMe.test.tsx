import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { AskMe } from "./AskMe";

describe("AskMe button", () => {
  // jsdom has no matchMedia; the panel asks it whether the screen is narrow.
  beforeEach(() => {
    vi.stubGlobal("matchMedia", (query: string) => ({
      matches: false,
      media: query,
      addEventListener: () => undefined,
      removeEventListener: () => undefined,
    }));
  });
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
  });
  it("shows a decorative agent icon and keeps its accessible name", () => {
    render(<AskMe ws="w1" />);
    const button = screen.getByRole("button", { name: "AskMe" });
    const icon = button.querySelector("svg.askme-icon");
    expect(icon).not.toBeNull();
    expect(icon?.getAttribute("aria-hidden")).toBe("true");
  });
  it("pulses on launch and stops once AskMe is opened", () => {
    render(<AskMe ws="w1" />);
    const button = screen.getByRole("button", { name: "AskMe" });
    expect(button.classList.contains("askme-pulse")).toBe(true);
    fireEvent.click(button);
    expect(button.classList.contains("askme-pulse")).toBe(false);
    fireEvent.click(screen.getByRole("button", { name: "Close AskMe" }));
    expect(button.classList.contains("askme-pulse")).toBe(false);
  });
});
