import type { GameDay, Incident, MetricState, ModelVersion, Role, State } from "./types";

// Small read-only views over the workspace state, shared by several pages.

// headVersion is the current design of record: the newest version.
export const headVersion = (state: State): ModelVersion | undefined => state.versions.at(-1);

export const isOpenIncident = (inc: Incident) => inc.status === "open";

// A GameDay plan that has not run yet still collects sign-offs.
export const isUnrunGameDay = (g: GameDay) => g.status === "draft" || g.status === "ready";

export const missingSignoffs = (g: GameDay): Role[] =>
  g.requiredSignoffs.filter((role) => !g.signoffs.some((s) => s.role === role));

export const serviceName = (state: State, id: string) => state.services.find((s) => s.id === id)?.name ?? id;

// The one vocabulary for a scorecard metric's state, used by every view.
export const metricStateLabel: Record<MetricState, string> = {
  meets: "meets target",
  below: "below target",
  "at-risk": "at risk",
  "not-evaluated": "not evaluated",
  "no-data": "no data",
};
