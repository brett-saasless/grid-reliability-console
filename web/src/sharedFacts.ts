import type { ParamDef, Site, Building } from "./types";

export type SharedFact = {
  id: string;
  label: string;
  value: number | string;
  unit: string;
  source: "sourced" | "assumed";
  ifWrong: string;
};
export type SharedFactsFile = { schema: "shared-facts.v1"; note: string; facts: SharedFact[] };

export { SHARED_FACTS } from "./sharedFacts.gen";

export const DAY_ONE_QUESTIONS = [
  "Who has dispatch authority during a utility flexibility request, and who can override it?",
  "What do the tenant contracts allow: how deep, how long and how often can flexible load be curtailed?",
  "What telemetry can an internal tool read, at what rate, and across which zone boundary?",
  "How is a site commissioned today, and which tests does the utility witness?",
  "Which recorded traces exist that a model could be validated against?",
  "What backup reserve is really held during a request, and who sets it?",
  "Who must sign off a safety-rule change?",
];

export type OwnAssumption = {
  key: string;
  label: string;
  value: number | string;
  unit: string;
  source: string;
  ifWrong: string;
};

const IF_WRONG_BY_KIND: Record<string, string> = {
  plant:
    "The simulated plant behaves differently, so every experiment's result can move; re-validate the model against a recorded trace.",
  design: "The approved design behaves differently; change it through an experiment, not by hand.",
  "safety-rule": "Pass/fail verdicts that use this rule change; a controls engineer must confirm any change.",
  validation: "Which model versions count as validated changes.",
};
const FIGURE_IF_WRONG = "Only this site or building's figure changes.";

/**
 * What only the console assumes: parameters whose source says assumed (or that are plain
 * parameters), and, inside a workspace, the assumed site and building figures.
 */
export function ownAssumptions(
  params: ParamDef[],
  st?: { sites: Site[]; buildings: Building[] },
): OwnAssumption[] {
  const rows: OwnAssumption[] = params
    .filter((p) => /assum|^Parameter/i.test(p.source))
    .map((p) => ({
      key: p.key,
      label: p.label,
      value: p.default,
      unit: p.unit,
      source: p.source,
      ifWrong: IF_WRONG_BY_KIND[p.kind] ?? "",
    }));
  if (st) {
    for (const e of [...st.sites, ...st.buildings]) {
      for (const [field, text] of Object.entries(e.sources ?? {})) {
        if (!/ssum/.test(text)) continue;
        const value = (e as unknown as Record<string, unknown>)[field];
        if (typeof value !== "number" && typeof value !== "string") continue;
        rows.push({
          key: `${e.id}.${field}`,
          label: `${e.name} ${field}`,
          value,
          unit: "",
          source: text,
          ifWrong: FIGURE_IF_WRONG,
        });
      }
    }
  }
  return rows;
}
