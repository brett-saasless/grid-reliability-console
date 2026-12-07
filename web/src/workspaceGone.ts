import type { Refusal } from "./types";

// A workspace can disappear while its page is open: a demo server that
// keeps no disk resets on restart, and idle workspaces expire elsewhere.
// Any API reply refused with workspace.not-found raises one window event,
// and the shell turns it into a clear notice instead of scattered errors.

export const WORKSPACE_COOKIE = "gridrc_ws";
export const WORKSPACE_GONE_EVENT = "gridrc:workspace-gone";
export const WORKSPACE_NOT_FOUND = "workspace.not-found";

// notifyIfWorkspaceGone raises the event when a refusal says the workspace
// no longer exists.
export function notifyIfWorkspaceGone(refusal: Refusal | undefined) {
  if (refusal?.ruleId === WORKSPACE_NOT_FOUND) window.dispatchEvent(new Event(WORKSPACE_GONE_EVENT));
}

// isWorkspaceGone reports whether an error is that refusal.
export function isWorkspaceGone(e: unknown): boolean {
  return (e as { refusal?: Refusal } | null)?.refusal?.ruleId === WORKSPACE_NOT_FOUND;
}

// goneMessage says why, in the words that fit the server.
export function goneMessage(ephemeral: boolean): string {
  return ephemeral
    ? "This workspace was reset when the demo server restarted or slept, so it can no longer save changes or answer AskMe. Pages you already opened still show, but nothing new reaches the server."
    : "This workspace no longer exists on the server (it expired or was deleted), so it can no longer save changes or answer AskMe.";
}

// startOver forgets the workspace and opens the landing page.
export function startOver() {
  document.cookie = `${WORKSPACE_COOKIE}=; Max-Age=0; path=/`;
  window.location.assign("/console");
}

/** The workspace id in the visitor's cookie, if any. */
export const workspaceFromCookie = (): string | undefined =>
  document.cookie
    .split("; ")
    .find((c) => c.startsWith(`${WORKSPACE_COOKIE}=`))
    ?.split("=")[1];
