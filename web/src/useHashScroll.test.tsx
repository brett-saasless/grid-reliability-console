import { act, cleanup, renderHook } from "@testing-library/react";
import type { ReactNode } from "react";
import { MemoryRouter } from "react-router-dom";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { useHashScroll } from "./useHashScroll";

const wrapper = ({ children }: { children: ReactNode }) => (
  <MemoryRouter initialEntries={["/page#target"]}>{children}</MemoryRouter>
);

let scroll: ReturnType<typeof vi.fn>;
beforeEach(() => {
  vi.useFakeTimers();
  document.body.innerHTML = '<div id="target"></div>';
  scroll = vi.fn();
  Element.prototype.scrollIntoView = scroll as unknown as typeof Element.prototype.scrollIntoView;
});
afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

describe("useHashScroll", () => {
  it("keeps re-applying the hash scroll until the visitor acts", () => {
    renderHook(() => useHashScroll(), { wrapper });
    act(() => void vi.advanceTimersByTime(250));
    expect(scroll.mock.calls.length).toBeGreaterThan(1);
  });

  it.each(["wheel", "touchmove", "keydown", "mousedown"])("stops on %s", (ev) => {
    renderHook(() => useHashScroll(), { wrapper });
    act(() => void vi.advanceTimersByTime(250));
    act(() => void window.dispatchEvent(new Event(ev)));
    const n = scroll.mock.calls.length;
    act(() => void vi.advanceTimersByTime(1000));
    expect(scroll.mock.calls.length).toBe(n);
  });
});
