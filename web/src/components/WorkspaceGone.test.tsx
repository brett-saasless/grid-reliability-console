import { afterEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, render, screen } from "@testing-library/react";
import { WorkspaceGoneNotice } from "./WorkspaceGone";
import { ApiError, request } from "../api";
import { WORKSPACE_GONE_EVENT, goneMessage, isWorkspaceGone } from "../workspaceGone";

describe("workspace gone", () => {
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
  });

  it("stays hidden until the event, then explains and offers a new workspace", () => {
    render(<WorkspaceGoneNotice ephemeral />);
    expect(screen.queryByRole("alert")).toBeNull();
    act(() => {
      window.dispatchEvent(new Event(WORKSPACE_GONE_EVENT));
    });
    expect(screen.getByRole("alert").textContent).toContain(goneMessage(true));
    expect(screen.getByRole("button", { name: "Start a new workspace" })).toBeTruthy();
  });

  it("words the reason for the server", () => {
    expect(goneMessage(true)).toContain("reset when the demo server restarted");
    expect(goneMessage(false)).toContain("expired or was deleted");
  });

  it("raises the event from any request refused with workspace.not-found, and only then", async () => {
    const seen = vi.fn();
    window.addEventListener(WORKSPACE_GONE_EVENT, seen);
    const reply = (ruleId: string) =>
      vi.stubGlobal(
        "fetch",
        vi.fn(
          async () =>
            new Response(JSON.stringify({ refusal: { ruleId, message: "m", fix: "f" } }), { status: 404 }),
        ),
      );
    reply("workspace.not-found");
    const err = await request("POST", "/api/w/x/askme").catch((e: unknown) => e);
    expect(err).toBeInstanceOf(ApiError);
    expect(isWorkspaceGone(err)).toBe(true);
    expect(seen).toHaveBeenCalledOnce();
    reply("entity.not-found");
    const other = await request("GET", "/api/w/x/state").catch((e: unknown) => e);
    expect(isWorkspaceGone(other)).toBe(false);
    expect(seen).toHaveBeenCalledOnce();
    window.removeEventListener(WORKSPACE_GONE_EVENT, seen);
  });
});
