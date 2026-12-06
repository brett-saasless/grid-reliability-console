import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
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
    // jsdom has no scrollTo; the log scrolls to the newest answer.
    Element.prototype.scrollTo = () => undefined;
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
  it("hides the pill while the panel is open and Close returns focus to it", async () => {
    render(<AskMe ws="w1" />);
    const button = screen.getByRole("button", { name: "AskMe" });
    expect(button.hidden).toBe(false);
    fireEvent.click(button);
    expect(button.hidden).toBe(true);
    fireEvent.click(screen.getByRole("button", { name: "Close AskMe" }));
    expect(button.hidden).toBe(false);
    await waitFor(() => expect(document.activeElement).toBe(button));
  });
  it("sends the open page with the question, and no workspace data", async () => {
    const fetchMock = vi.fn(
      async () => new Response('{"t":"text","v":"The trace."}\n{"t":"done"}\n', { status: 200 }),
    );
    vi.stubGlobal("fetch", fetchMock);
    render(<AskMe ws="w1" page="Traceability › L-2 (/traceability#L-2)" />);
    fireEvent.click(screen.getByRole("button", { name: "AskMe" }));
    fireEvent.change(screen.getByLabelText("Your question"), { target: { value: "What am I looking at?" } });
    fireEvent.click(screen.getByRole("button", { name: "Ask" }));
    await waitFor(() => expect(screen.getByText("The trace.")).toBeTruthy());
    const [, init] = fetchMock.mock.calls[0] as unknown as [string, RequestInit];
    expect(JSON.parse(String(init.body))).toEqual({
      messages: [{ role: "user", text: "What am I looking at?" }],
      page: "Traceability › L-2 (/traceability#L-2)",
    });
  });
});
