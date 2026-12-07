import { useState } from "react";
import { localArea, readStored, writeStored } from "./store";

export type GuideStep = {
  title: string;
  detail: string;
  to: string;
  match: { path: string; hash?: string };
};

/** Console paths are relative to the workspace base. */
export const SRE_STEPS: GuideStep[] = [
  {
    title: "See what needs attention",
    detail: "The dashboard lists what needs action, most urgent first.",
    to: "",
    match: { path: "" },
  },
  {
    title: "Open a flexibility request run",
    detail:
      "Simulated 2- to 4-hour utility flexibility requests in which the tenant ignores its server power caps and the battery's charge reading freezes. Read the hypothesis, then the result.",
    to: "experiments/EXP-7",
    match: { path: "experiments/EXP-7" },
  },
  {
    title: "Check the evidence",
    detail:
      "The approved design lists each model version and the recorded test it was checked against. A change counts only if its model was validated.",
    to: "design-of-record",
    match: { path: "design-of-record" },
  },
  {
    title: "Approve the change",
    detail:
      "Back on the run, press Promote insight. It is accepted only when the evidence check passes: no change without evidence.",
    to: "experiments/EXP-7#promote",
    match: { path: "experiments/EXP-7", hash: "promote" },
  },
];

const trimPath = (p: string) => p.replace(/^\//, "").replace(/\/$/, "");

/** The 0-based step the page is on, or null off the path. An exact path-and-hash match wins. */
export function currentStep(steps: GuideStep[], path: string, hash: string): number | null {
  const p = trimPath(path);
  const h = hash.replace(/^#/, "");
  const exact = steps.findIndex(
    (s) => s.match.hash !== undefined && s.match.path === p && s.match.hash === h,
  );
  if (exact >= 0) return exact;
  const pathOnly = steps.findIndex((s) => s.match.hash === undefined && s.match.path === p);
  return pathOnly >= 0 ? pathOnly : null;
}

export const GUIDE_KEY = "gridrc.startHere";

/** Whether a visitor dismissed the strip. `guide=1` in the query brings it back. */
export function guideHidden(area: Storage | undefined, key: string, search: string): boolean {
  try {
    if (new URLSearchParams(search).get("guide") === "1") {
      area?.removeItem(key);
      return false;
    }
  } catch {
    return false;
  }
  return readStored(area, key) !== null;
}

export function useGuide(key: string, search: string): { hidden: boolean; hide(): void; show(): void } {
  const [hidden, setHidden] = useState(() => guideHidden(localArea(), key, search));
  return {
    hidden,
    hide() {
      setHidden(true);
      writeStored(localArea(), key, "dismissed");
    },
    show() {
      setHidden(false);
      try {
        localArea()?.removeItem(key);
      } catch {
        // storage blocked: the state change still applies for this page
      }
    },
  };
}
