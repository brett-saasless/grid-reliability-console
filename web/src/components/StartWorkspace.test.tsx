import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { StartWorkspace, resetStatement } from "./StartWorkspace";

describe("StartWorkspace", () => {
  afterEach(cleanup);
  it("on an ephemeral server, starts only after the reset statement is acknowledged", () => {
    const onStart = vi.fn();
    render(<StartWorkspace ephemeral busy={false} onStart={onStart} />);
    const button = screen.getByRole("button", { name: "Start my workspace" });
    const box = screen.getByRole("checkbox", { name: /I understand/ });
    expect(box.closest("label")?.textContent).toContain(resetStatement);
    expect(button).toHaveProperty("disabled", true);
    fireEvent.click(button);
    expect(onStart).not.toHaveBeenCalled();
    fireEvent.click(box);
    expect(button).toHaveProperty("disabled", false);
    fireEvent.click(button);
    expect(onStart).toHaveBeenCalledOnce();
  });
  it("elsewhere, is a plain start button with no acknowledgement", () => {
    const onStart = vi.fn();
    render(<StartWorkspace ephemeral={false} busy={false} onStart={onStart} />);
    expect(screen.queryByRole("checkbox")).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Start my workspace" }));
    expect(onStart).toHaveBeenCalledOnce();
  });
});
