import { plural } from "../components/format";
import type { Tone } from "../components/Status";
import { SAFETY_RULE_CONFIRMER, roleNames } from "../roles";
import { headVersion, isOpenIncident, isUnrunGameDay, missingSignoffs, serviceName } from "../selectors";
import { useWorkspace } from "../store";
import type {
  BudgetStatus,
  Experiment,
  GameDay,
  Hazard,
  Incident,
  LossScenario,
  Metric,
  ModelVersion,
  Pending,
  Reproduction,
  Role,
  Severity,
  UCA,
} from "../types";

// One attention item: what needs doing, as data; AttentionItem renders it.
// Items are ranked by tone (act now, then soon, then in hand) and then by
// kind, in the order the work is normally done.
export type Attention = { key: string; tone: Tone; tag: string; rank: number } & (
  | { kind: "incident"; incident: Incident }
  | { kind: "budget"; budget: BudgetStatus; service: string; firing: BudgetStatus["alerts"] }
  | { kind: "hazard"; hazard: Hazard; failing: string[]; firstExp?: Experiment; fix?: Experiment }
  | { kind: "head"; head: ModelVersion; misses: Reproduction[] }
  | { kind: "my-tiers"; scenarios: LossScenario[] }
  | { kind: "tiers"; scenarios: LossScenario[]; roles: string }
  | { kind: "pending"; pending: Pending; mine: boolean }
  | { kind: "gameday"; gameday: GameDay; missing: Role[]; weeksOverdue: number | null }
  | { kind: "coverage"; uncovered: UCA[]; onSevereHazard: number; metric?: Metric }
  | { kind: "evidence"; gaps: string[] }
  | { kind: "updating"; running: boolean; notEvaluated: number; staleCount: number }
);

const toneRank: Record<Tone, number> = { crit: 0, warn: 1, info: 2, ok: 3, "": 4 };
const severityRank: Record<Severity, number> = { catastrophic: 0, critical: 1, marginal: 2 };
const WEEK_MS = 7 * 24 * 3600 * 1000;
// Below this share of budget left, an SLO is listed even with no alert firing.
const BUDGET_WARN_PERCENT = 25;

export function useAttention(): Attention[] {
  const { state, derived, persona, job, asOf } = useWorkspace();
  const items: Attention[] = [];

  // Live problems: open incidents and spent error budgets.
  for (const inc of state.incidents.filter(isOpenIncident)) {
    items.push({ kind: "incident", key: inc.id, tone: "crit", tag: "Incident open", rank: 0, incident: inc });
  }
  for (const b of derived.budgets) {
    if (b.state === "ok" && b.budgetRemainingPercent >= BUDGET_WARN_PERCENT) continue;
    items.push({
      kind: "budget",
      key: b.sloId,
      tone: b.exhausted || b.state === "page" ? "crit" : "warn",
      tag: b.exhausted ? "Budget spent" : "Budget at risk",
      rank: 1,
      budget: b,
      service: serviceName(state, b.serviceId),
      firing: b.alerts.filter((a) => a.firing),
    });
  }

  // Hazards failing on the current design, most severe first.
  const hazards = [...state.hazards].sort((a, b) => severityRank[a.severity] - severityRank[b.severity]);
  for (const h of hazards) {
    const hs = derived.hazardStatus[h.id];
    if (hs?.state !== "failing") continue;
    const failing = hs.failing ?? [];
    const exps = state.experiments.filter((e) =>
      e.result?.assertions.some((o) => o.verdict === "fail" && failing.includes(o.assertionId)),
    );
    const fix = exps.find(
      (e) =>
        e.designResult &&
        e.stage !== "promoted" &&
        e.designResult.assertions.every((o) => o.verdict !== "fail"),
    );
    items.push({
      kind: "hazard",
      key: h.id,
      tone: h.severity === "marginal" ? "warn" : "crit",
      tag: `${h.severity} hazard`,
      rank: 2,
      hazard: h,
      failing,
      firstExp: exps[0],
      fix,
    });
  }

  // The design of record: an unvalidated head blocks promotions.
  const head = headVersion(state);
  if (head && head.validationStatus === "unvalidated") {
    const misses = (head.reproductions ?? []).filter((r) => !r.reproduced);
    items.push({
      kind: "head",
      key: "head",
      tone: misses.length ? "crit" : "warn",
      tag: "Design unvalidated",
      rank: 3,
      head,
      misses,
    });
  }

  // Sign-offs: what is waiting for this persona, or for someone else.
  const confirmRoles = (ls: LossScenario) => derived.proposals[ls.id]?.confirmRoles ?? [];
  const tiersWaiting = state.lossScenarios.filter(
    (ls) => ls.tier?.state !== "confirmed" && confirmRoles(ls).length > 0,
  );
  const myTiers = tiersWaiting.filter((ls) => confirmRoles(ls).includes(persona.role));
  if (myTiers.length) {
    items.push({
      kind: "my-tiers",
      key: "my-tiers",
      tone: "warn",
      tag: "Waiting for you",
      rank: 4,
      scenarios: myTiers,
    });
  } else if (tiersWaiting.length) {
    items.push({
      kind: "tiers",
      key: "tiers",
      tone: "info",
      tag: "Waiting on others",
      rank: 6,
      scenarios: tiersWaiting,
      roles: roleNames([...new Set(tiersWaiting.flatMap(confirmRoles))], " or "),
    });
  }
  for (const p of state.pending ?? []) {
    const mine = persona.role === SAFETY_RULE_CONFIRMER;
    items.push({
      kind: "pending",
      key: p.id,
      tone: mine ? "warn" : "info",
      tag: mine ? "Waiting for you" : "Waiting on controls/EE",
      rank: 4,
      pending: p,
      mine,
    });
  }
  for (const g of state.gamedays.filter(isUnrunGameDay)) {
    const missing = missingSignoffs(g);
    if (missing.length === 0) continue;
    const overdue = g.windowEndMs < asOf;
    const waitsOnMe = missing.includes(persona.role);
    items.push({
      kind: "gameday",
      key: g.id,
      tone: overdue || waitsOnMe ? "warn" : "info",
      tag: overdue ? "GameDay overdue" : waitsOnMe ? "Waiting for you" : "GameDay planned",
      rank: 5,
      gameday: g,
      missing,
      weeksOverdue: overdue ? Math.round((asOf - g.windowEndMs) / WEEK_MS) : null,
    });
  }

  // Coverage and evidence: the slower work.
  const uncovered = state.ucas.filter((u) => !derived.ucaStatus[u.id]?.covered);
  const onSevereHazard = uncovered.filter((u) =>
    u.hazardIds.some((id) => {
      const severity = state.hazards.find((x) => x.id === id)?.severity ?? "marginal";
      return severityRank[severity] <= severityRank.critical;
    }),
  ).length;
  if (uncovered.length) {
    const metric = derived.scorecard.find((x) => x.id === "uca-coverage");
    items.push({
      kind: "coverage",
      key: "coverage",
      tone: metric?.state === "below" && onSevereHazard ? "warn" : "info",
      tag: "Coverage gap",
      rank: 7,
      uncovered,
      onSevereHazard,
      metric,
    });
  }
  const gaps = derived.evidence.requirements.filter((r) => r.state === "gap");
  if (gaps.length) {
    items.push({
      kind: "evidence",
      key: "evidence",
      tone: "warn",
      tag: "Evidence gap",
      rank: 8,
      gaps: gaps.map(
        (g) => state.requirements.find((r) => r.id === g.requirementId)?.text ?? g.requirementId,
      ),
    });
  }

  // Results being refreshed are in hand, not a failure.
  const notEvaluated = Object.values(derived.hazardStatus).filter((h) => h.state === "not-evaluated").length;
  const staleCount = Object.keys(derived.stale).length;
  if (notEvaluated || staleCount) {
    const running = !!job && (job.status === "queued" || job.status === "running");
    items.push({
      kind: "updating",
      key: "updating",
      tone: "info",
      tag: running ? "Updating" : "Out of date",
      rank: 9,
      running,
      notEvaluated,
      staleCount,
    });
  }
  return items.sort((a, b) => toneRank[a.tone] - toneRank[b.tone] || a.rank - b.rank);
}

// headline sums up the attention list in one sentence for the page title.
export function headline(items: Attention[]): { text: string; tone: Tone } {
  const crit = items.filter((i) => i.tone === "crit").length;
  const warn = items.filter((i) => i.tone === "warn").length;
  if (crit) {
    const more = warn ? `, and ${warn} more need attention` : "";
    return { tone: "crit", text: `${crit} thing${plural(crit, " needs", "s need")} action now${more}.` };
  }
  if (warn)
    return {
      tone: "warn",
      text: `Nothing urgent. ${warn} thing${plural(warn, " needs", "s need")} attention.`,
    };
  return { tone: "ok", text: "All clear: every hazard is covered and controlled on the current design." };
}
