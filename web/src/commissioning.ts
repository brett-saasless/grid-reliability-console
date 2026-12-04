import type { Building, EvidenceRecord, Requirement } from "./types";

// Readiness rules for the plant and commissioning view. Kept apart from the
// page so the verdicts can be tested without rendering.

export const DAY = 86_400_000;
// A test still open this close to its due date puts the building at risk.
export const DUE_SOON_DAYS = 14;

// What one commissioning test has shown so far:
//   passed      the latest trace-backed record says pass
//   failed      the latest record of any kind says fail, or the latest
//               trace-backed one does: a reported failure blocks until a
//               newer record clears it
//   pending     a trace is recorded but nobody has graded it pass or fail
//   unverified  only hand-entered or unconfirmed imported records
//   missing     no record at all
export type Outcome = "passed" | "failed" | "pending" | "unverified" | "missing";

// traceBacked mirrors the server's evidence.TraceBearing: a stored trace,
// seeded or imported, and confirmed if it arrived unconfirmed. A hand-typed
// "pass" never counts on its own.
export function traceBacked(e: EvidenceRecord, traceIds: Set<string>): boolean {
  if (!e.traceId || !traceIds.has(e.traceId)) return false;
  if (e.provenance !== "seeded" && e.provenance !== "imported") return false;
  return !e.confirmation || e.confirmation.state === "confirmed";
}

const latest = (rs: EvidenceRecord[]) => rs.reduce((a, b) => (b.dateMs > a.dateMs ? b : a));

export function testOutcome(req: Requirement, evidence: EvidenceRecord[], traceIds: Set<string>): Outcome {
  const recs = evidence.filter((e) => e.type === req.evidenceType && e.buildingId === req.buildingId);
  if (!recs.length) return "missing";
  if (latest(recs).result === "fail") return "failed";
  const backed = recs.filter((e) => traceBacked(e, traceIds));
  if (!backed.length) return "unverified";
  const r = latest(backed).result;
  return r === "fail" ? "failed" : r === "pass" ? "passed" : "pending";
}

export const outcomeLabel: Record<Outcome, string> = {
  passed: "passed",
  failed: "failed",
  pending: "recorded, result pending",
  unverified: "unverified record only",
  missing: "not run",
};

export type Verdict = "ready" | "on-track" | "at-risk" | "blocked" | "date-passed" | "energized";

export interface Readiness {
  verdict: Verdict;
  days: number | null;
  past: boolean;
  passed: number;
  total: number;
  failed: Requirement[];
  overdue: Requirement[];
  dueSoon: Requirement[];
  pending: number;
  notRun: number;
  reasons: string[];
}

export const verdictLabel: Record<Verdict, string> = {
  ready: "ready",
  "on-track": "on track",
  "at-risk": "at risk",
  blocked: "blocked",
  "date-passed": "date passed, not ready",
  energized: "energized",
};

const testName = (r: Requirement) => r.text.replace(` for ${r.buildingId}`, "");
const names = (rs: Requirement[]) => rs.map(testName).join(", ");
const plural = (n: number, one: string, many = `${one}s`) => `${n} ${n === 1 ? one : many}`;

// buildingReadiness judges one building only from its own tests and dates.
// Site-wide reliability items are listed separately and never mark a
// building blocked: only a failed or overdue test does.
export function buildingReadiness(
  b: Building,
  reqs: Requirement[],
  outcomes: Map<string, Outcome>,
  asOf: number,
): Readiness {
  const out = (r: Requirement) => outcomes.get(r.id) ?? "missing";
  const open = reqs.filter((r) => out(r) !== "passed");
  const failed = reqs.filter((r) => out(r) === "failed");
  const overdue = open.filter((r) => out(r) !== "failed" && r.dueAtMs !== undefined && r.dueAtMs < asOf);
  const dueSoon = open.filter(
    (r) =>
      out(r) !== "failed" &&
      r.dueAtMs !== undefined &&
      r.dueAtMs >= asOf &&
      r.dueAtMs - asOf <= DUE_SOON_DAYS * DAY,
  );
  const pending = open.filter((r) => out(r) === "pending").length;
  const notRun = open.filter((r) => out(r) === "missing" || out(r) === "unverified").length;
  const days = b.energizeAtMs ? Math.ceil((b.energizeAtMs - asOf) / DAY) : null;
  const past = b.energizeAtMs !== undefined && b.energizeAtMs < asOf;

  const reasons: string[] = [];
  if (failed.length) reasons.push(`${plural(failed.length, "test")} failed: ${names(failed)}.`);
  if (overdue.length) reasons.push(`${plural(overdue.length, "test")} past due: ${names(overdue)}.`);
  if (dueSoon.length)
    reasons.push(
      `${plural(dueSoon.length, "test")} due within ${DUE_SOON_DAYS} days and not passed: ${names(dueSoon)}.`,
    );
  if (pending) reasons.push(`${plural(pending, "test")} recorded but not yet graded pass or fail.`);
  if (notRun) reasons.push(`${plural(notRun, "test")} not run yet (or only an unverified record).`);

  let verdict: Verdict;
  if (past) {
    verdict = open.length ? "date-passed" : "energized";
    if (open.length)
      reasons.unshift(`The energize date passed with ${plural(open.length, "test")} not passed.`);
  } else if (failed.length || overdue.length) verdict = "blocked";
  else if (dueSoon.length) verdict = "at-risk";
  else if (open.length) verdict = "on-track";
  else verdict = "ready";

  return {
    verdict,
    days,
    past,
    passed: reqs.length - open.length,
    total: reqs.length,
    failed,
    overdue,
    dueSoon,
    pending,
    notRun,
    reasons,
  };
}

// nextToEnergize is the first building whose date is still ahead of asOf;
// null when every dated building has already passed its date.
export function nextToEnergize(buildings: Building[], asOf: number): Building | null {
  return (
    [...buildings]
      .filter((b) => b.energizeAtMs !== undefined && b.energizeAtMs >= asOf)
      .sort((a, b) => (a.energizeAtMs ?? 0) - (b.energizeAtMs ?? 0))[0] ?? null
  );
}

export interface Owed {
  owner: string;
  kind: string;
  open: Requirement[];
  overdue: number;
  nextDue?: number;
}

// owedBy groups the tests that have not passed by who delivers them. Owner
// and kind together are the key, so an unassigned test never borrows the
// kind of another.
export function owedBy(reqs: Requirement[], outcomes: Map<string, Outcome>, asOf: number): Owed[] {
  const m = new Map<string, Owed>();
  for (const r of reqs) {
    if ((outcomes.get(r.id) ?? "missing") === "passed") continue;
    const owner = r.owner ?? "unassigned";
    const kind = r.owner ? (r.ownerKind ?? "") : "";
    const k = `${owner}\u0000${kind}`;
    const o = m.get(k) ?? { owner, kind, open: [], overdue: 0 };
    o.open.push(r);
    if (r.dueAtMs !== undefined && r.dueAtMs < asOf) o.overdue++;
    if (r.dueAtMs !== undefined && (o.nextDue === undefined || r.dueAtMs < o.nextDue)) o.nextDue = r.dueAtMs;
    m.set(k, o);
  }
  return [...m.values()].sort(
    (a, b) => b.overdue - a.overdue || (a.nextDue ?? Infinity) - (b.nextDue ?? Infinity),
  );
}
