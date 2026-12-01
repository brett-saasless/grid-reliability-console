import { useState, type ReactNode } from "react";
import { Link } from "react-router-dom";
import { call } from "../api";
import { ActionButton, Chip, ConfirmSheet, Num, fmtTime, type Tone } from "../components/ui";
import { roleLabel } from "../roles";
import Commissioning from "./Commissioning";
import { useWs } from "../store";
import type { Metric, Pending } from "../types";

// One attention item: what needs doing, why, and where to go. Items are
// ranked by tone (act now, then soon, then in hand) and then by kind, in the
// domain pack's work order (Q1-PM-02).
interface Item { key: string; tone: Tone; tag: string; what: ReactNode; why?: ReactNode; act?: ReactNode; rank: number }

const toneRank: Record<string, number> = { crit: 0, warn: 1, info: 2, ok: 3, "": 4 };
const sevRank: Record<string, number> = { catastrophic: 0, critical: 1, marginal: 2 };
const WEEK = 7 * 24 * 3600 * 1000;

// Plain-language names for the scorecard; the precise definition stays in
// the tooltip for the engineers.
const plain: Record<string, string> = {
  "uca-coverage": "Unsafe actions covered by a confirmed tier and a test",
  "hazard-assertions": "Hazards proven controlled on the current design",
  "stale-scenarios": "Scenarios waiting for re-analysis",
  "gated-insights": "Design changes backed by validated evidence",
  "evidence-completeness": "Commissioning tests with evidence",
};
const plainLabel = (m: Metric) => plain[m.id] ?? (m.id.startsWith("budget-") ? m.label.replace("Error budget remaining, ", "Error budget left: ") : m.label);

function metricTone(m: Metric): Tone {
  if (m.state === "meets") return "ok";
  if (m.state === "not-evaluated") return "info";
  if (m.state === "at-risk") return "warn";
  if (m.state === "below") return m.id.startsWith("budget-") ? "crit" : "warn";
  return "";
}
const metricWord: Record<string, string> = { meets: "on target", below: "below target", "at-risk": "at risk", "not-evaluated": "updating", "no-data": "no data" };

function PendingReview({ p }: { p: Pending }) {
  const { ws, meta } = useWs();
  const [open, setOpen] = useState(false);
  const def = meta.params.find((d) => d.key === p.param);
  return (
    <>
      <button className="primary" onClick={() => setOpen(true)}>Review {p.id}</button>
      {open && (
        <ConfirmSheet
          title={`Safety-rule change ${p.id}`}
          intro={<p><span className="mono">{def?.label ?? p.param}</span>: <Num v={p.from} unit={def?.unit} /> → <strong><Num v={p.to} unit={def?.unit} /></strong>. Requested by {p.requestedBy} ({roleLabel[p.requestedRole] ?? p.requestedRole}), {fmtTime(p.atMs)}.</p>}
          previewUrl={`/api/w/${ws}/pending/${p.id}/preview`}
          actions={[
            { label: `Confirm ${p.id}`, primary: true, run: (why) => call("POST", `/api/w/${ws}/pending/${p.id}`, { accept: true, rationale: why }) },
            { label: `Reject ${p.id}`, run: (why) => call("POST", `/api/w/${ws}/pending/${p.id}`, { accept: false, rationale: why }) },
          ]}
          onClose={() => setOpen(false)}
        />
      )}
    </>
  );
}

function useAttention(): Item[] {
  const { state, derived, base, persona, ws, job, asOf } = useWs();
  const items: Item[] = [];
  const svc = (id: string) => state.services.find((s) => s.id === id)?.name ?? id;
  const now = asOf;

  // 1 · Live problems: open incidents and spent error budgets.
  for (const inc of state.incidents.filter((i) => i.status !== "closed" && i.status !== "resolved")) {
    items.push({ key: inc.id, tone: "crit", tag: "Incident open", rank: 0,
      what: <><Link to={`${base}/incidents/${inc.id}`}>{inc.id}</Link> {inc.title}</>,
      why: <>Open since {fmtTime(inc.startMs)}{inc.postmortem ? "" : "; no postmortem yet"}.</>,
      act: <Link to={`${base}/incidents/${inc.id}`}>Open incident</Link> });
  }
  for (const b of derived.budgets) {
    if (b.state === "ok" && b.budgetRemainingPercent >= 25) continue;
    const firing = b.alerts.filter((a) => a.firing);
    items.push({ key: b.sloId, tone: b.exhausted || b.state === "page" ? "crit" : "warn", tag: b.exhausted ? "Budget spent" : "Budget at risk", rank: 1,
      what: <>{svc(b.serviceId)} error budget {b.exhausted ? "is spent" : "is nearly spent"}: <Num v={b.budgetRemainingPercent} unit="%" digits={0} /> left</>,
      why: firing.length ? <>{firing.map((a) => `${a.severity} alert firing (${a.long} burn ${a.longBurn.toFixed(1)}×)`).join("; ")}. Deploys to {svc(b.serviceId)} are held or slowed.</> : <>No alert firing yet; under a quarter of the budget remains.</>,
      act: <Link to={`${base}/slos#${b.sloId}`}>Open SLO</Link> });
  }

  // 2 · Hazards: failing on the current design, by severity.
  for (const h of [...state.hazards].sort((a, b) => sevRank[a.severity] - sevRank[b.severity])) {
    const hs = derived.hazardStatus[h.id];
    if (hs?.state !== "failing") continue;
    const exps = state.experiments.filter((e) => e.result?.assertions.some((o) => o.verdict === "fail" && (hs.failing ?? []).includes(o.assertionId)));
    const fix = exps.find((e) => e.designResult && e.stage !== "promoted" && e.designResult.assertions.every((o) => o.verdict !== "fail"));
    items.push({ key: h.id, tone: h.severity === "marginal" ? "warn" : "crit", tag: `${h.severity} hazard`, rank: 2,
      what: <>{h.title}: not controlled on the current design</>,
      why: <>Assertion {(hs.failing ?? []).join(", ")} fails{exps.length ? <> in <Link to={`${base}/experiments/${exps[0].id}`}>{exps[0].id}</Link></> : null}.{fix ? <> A design change that passes is waiting in <Link to={`${base}/experiments/${fix.id}`}>{fix.id}</Link>; promote it to close this.</> : " No fix tested yet."}</>,
      act: <Link to={`${base}/experiments/${(fix ?? exps[0])?.id ?? ""}`}>{fix ? "Review fix" : "Open experiment"}</Link> });
  }

  // 3 · The design of record: an unvalidated head blocks promotions.
  const head = state.versions[state.versions.length - 1];
  if (head && head.validationStatus === "unvalidated") {
    const miss = (head.reproductions ?? []).filter((r) => !r.reproduced);
    items.push({ key: "head", tone: miss.length ? "crit" : "warn", tag: "Design unvalidated", rank: 3,
      what: <>The current design (v{head.version}) is not validated against recorded data</>,
      why: miss.length ? <>The twin misses {miss.map((r) => `${r.traceId} by ${r.nrmsePercent.toFixed(1)} % (tolerance ${r.tolerancePercent} %)`).join("; ")}. Insights cannot be promoted until it is validated or confirmed by a test.</> : <>No validating trace reproduces it yet.</>,
      act: <Link to={`${base}/design-of-record#v${head.version}`}>Open design</Link> });
  }

  // 4 · Sign-offs: what is waiting for this persona, or for someone else.
  const tiersWaiting = state.lossScenarios.filter((ls) => (!ls.tier || ls.tier.state !== "confirmed") && (derived.proposals[ls.id]?.confirmRoles ?? []).length > 0);
  const mineTiers = tiersWaiting.filter((ls) => derived.proposals[ls.id].confirmRoles.includes(persona.role));
  const pending = state.pending ?? [];
  const gdWaiting = state.gamedays.filter((g) => g.status === "draft" || g.status === "planned").map((g) => ({ g, missing: g.requiredSignoffs.filter((r) => !g.signoffs.some((s) => s.role === r)) })).filter((x) => x.missing.length > 0);
  if (mineTiers.length) {
    items.push({ key: "my-tiers", tone: "warn", tag: "Waiting for you", rank: 4,
      what: <>{mineTiers.length} tier sign-off{mineTiers.length > 1 ? "s" : ""} need your confirmation</>,
      why: <>{mineTiers.map((ls, i) => <span key={ls.id}>{i ? ", " : ""}<Link className="mono" to={`${base}/ucas/${ls.ucaId}#${ls.id}`}>{ls.id}</Link></span>)}. Each needs a one-line reason.</>,
      act: <Link to={`${base}/ucas/${mineTiers[0].ucaId}#${mineTiers[0].id}`}>Start with {mineTiers[0].id}</Link> });
  } else if (tiersWaiting.length) {
    const roles = [...new Set(tiersWaiting.flatMap((ls) => derived.proposals[ls.id].confirmRoles))].map((r) => roleLabel[r] ?? r).join(" or ");
    items.push({ key: "tiers", tone: "info", tag: "Waiting on others", rank: 6,
      what: <>{tiersWaiting.length} tier sign-off{tiersWaiting.length > 1 ? "s are" : " is"} waiting on {roles}</>,
      why: <>{tiersWaiting.slice(0, 6).map((ls, i) => <span key={ls.id}>{i ? ", " : ""}<Link className="mono" to={`${base}/ucas/${ls.ucaId}#${ls.id}`}>{ls.id}</Link></span>)}{tiersWaiting.length > 6 ? " …" : ""}</> });
  }
  for (const p of pending) {
    const mine = persona.role === "controls-ee";
    items.push({ key: p.id, tone: mine ? "warn" : "info", tag: mine ? "Waiting for you" : "Waiting on controls/EE", rank: 4,
      what: <>Safety-rule change {p.param}: {p.from} → {p.to}</>,
      why: <>Requested by {p.requestedBy} ({roleLabel[p.requestedRole] ?? p.requestedRole}), {fmtTime(p.atMs)}. Only controls/EE can confirm it.</>,
      act: mine ? <PendingReview p={p} /> : undefined });
  }
  for (const { g, missing } of gdWaiting) {
    const overdue = g.windowEndMs < now;
    const mineGd = missing.includes(persona.role);
    items.push({ key: g.id, tone: overdue || mineGd ? "warn" : "info", tag: overdue ? "GameDay overdue" : mineGd ? "Waiting for you" : "GameDay planned", rank: 5,
      what: <><Link to={`${base}/gamedays/${g.id}`}>{g.id}</Link> {g.title} is still {g.status}</>,
      why: <>{overdue ? `Its window closed ${Math.round((now - g.windowEndMs) / WEEK)} week(s) ago. ` : ""}Missing sign-off: {missing.map((r) => roleLabel[r] ?? r).join(", ")}.</>,
      act: <Link to={`${base}/gamedays/${g.id}`}>Open GameDay</Link> });
  }

  // 5 · Coverage and evidence: the slower work.
  const uncovered = state.ucas.filter((u) => !derived.ucaStatus[u.id]?.covered);
  const hiSev = uncovered.filter((u) => u.hazardIds.some((h) => (sevRank[state.hazards.find((x) => x.id === h)?.severity ?? "marginal"] ?? 2) <= 1));
  if (uncovered.length) {
    const m = derived.scorecard.find((x) => x.id === "uca-coverage");
    items.push({ key: "coverage", tone: m?.state === "below" && hiSev.length ? "warn" : "info", tag: "Coverage gap", rank: 7,
      what: <>{uncovered.length} unsafe control action{uncovered.length > 1 ? "s lack" : " lacks"} a confirmed tier or a test{hiSev.length ? `, ${hiSev.length} on critical hazards` : ""}</>,
      why: <>Coverage is <Num v={m?.value} unit="%" /> against a target of {m?.target}. {uncovered.slice(0, 6).map((u, i) => <span key={u.id}>{i ? ", " : ""}<Link className="mono" to={`${base}/ucas/${u.id}`}>{u.id}</Link></span>)}</>,
      act: <Link to={`${base}/ucas`}>Open UCAs</Link> });
  }
  const gaps = derived.evidence.requirements.filter((r) => r.state === "gap");
  if (gaps.length) {
    items.push({ key: "evidence", tone: "warn", tag: "Evidence gap", rank: 8,
      what: <>{gaps.length} commissioning test{gaps.length > 1 ? "s have" : " has"} no evidence</>,
      why: <>{gaps.map((g) => state.requirements.find((r) => r.id === g.requirementId)?.text ?? g.requirementId).join("; ")}</>,
      act: <Link to={`${base}/evidence`}>Open evidence ledger</Link> });
  }

  // Results being refreshed are in hand, not a failure.
  const notEval = Object.values(derived.hazardStatus).filter((h) => h.state === "not-evaluated").length;
  const staleCount = Object.keys(derived.stale).length;
  if (notEval || staleCount) {
    const running = job && (job.status === "queued" || job.status === "running");
    items.push({ key: "updating", tone: "info", tag: running ? "Updating" : "Out of date", rank: 9,
      what: <>{notEval ? `${notEval} hazard result${notEval > 1 ? "s" : ""}` : `${staleCount} item${staleCount > 1 ? "s" : ""}`} out of date after the last change</>,
      why: running ? <>Re-analysis is running now; results refresh in place.</> : <>Nothing was disproved; the change has not been re-run yet.</>,
      act: running ? undefined : <ActionButton label="Re-analyse now" onClick={() => call("POST", `/api/w/${ws}/reanalyse`)} /> });
  }
  return items.sort((a, b) => toneRank[a.tone] - toneRank[b.tone] || a.rank - b.rank);
}

function headline(items: Item[]): { text: string; tone: Tone } {
  const crit = items.filter((i) => i.tone === "crit");
  const warn = items.filter((i) => i.tone === "warn");
  if (crit.length) return { tone: "crit", text: `${crit.length} thing${crit.length > 1 ? "s need" : " needs"} action now${warn.length ? `, and ${warn.length} more need attention` : ""}.` };
  if (warn.length) return { tone: "warn", text: `Nothing urgent. ${warn.length} thing${warn.length > 1 ? "s need" : " needs"} attention.` };
  return { tone: "ok", text: "All clear: every hazard is covered and controlled on the current design." };
}

export default function Dashboard() {
  const { persona } = useWs();
  // The product manager's landing is the plant and commissioning view; the
  // reliability dashboard stays one link away.
  if (persona.role === "product") return <Commissioning />;
  return <ReliabilityDashboard />;
}

export function ReliabilityDashboard() {
  const { state, derived, persona, meta, base } = useWs();
  const items = useAttention();
  const h = headline(items);
  const readOnly = (meta.rights[persona.role] ?? []).length === 0;
  const m = (id: string) => derived.scorecard.find((x) => x.id === id);
  const hz = m("hazard-assertions"), uc = m("uca-coverage"), ev = m("evidence-completeness");
  const openInc = state.incidents.filter((i) => i.status !== "closed" && i.status !== "resolved").length;
  return (
    <>
      <div className="headline-row">
        <h1 className={`headline ${h.tone === "crit" ? "crit" : ""}`}>{h.text}</h1>
        <p className="subline">{state.meta.company} · {state.sites.length} site(s) · design v{derived.headVersion} · {readOnly ? `read-only view for ${roleLabel[persona.role]}` : `acting as ${persona.name}, ${roleLabel[persona.role]}`}</p>
      </div>

      {readOnly && (
        <div className="readiness" aria-label="Site readiness">
          <div className="tile"><div className="lbl">Hazards proven controlled</div><div className="val">{hz?.state === "not-evaluated" ? "updating" : `${hz?.numerator ?? 0} of ${hz?.denominator ?? 0}`}</div><Chip tone={hz ? metricTone(hz) : ""}>{hz ? metricWord[hz.state] : "no data"}</Chip></div>
          <div className="tile"><div className="lbl">Unsafe actions covered</div><div className="val">{uc?.numerator ?? 0} of {uc?.denominator ?? 0}</div><Chip tone={uc ? metricTone(uc) : ""}>{uc ? metricWord[uc.state] : "no data"}</Chip></div>
          <div className="tile"><div className="lbl">Commissioning tests evidenced</div><div className="val">{ev?.numerator ?? 0} of {ev?.denominator ?? 0}</div><Chip tone={ev ? metricTone(ev) : ""}>{ev ? metricWord[ev.state] : "no data"}</Chip></div>
          <div className="tile"><div className="lbl">Open incidents</div><div className="val">{openInc}</div><Chip tone={openInc ? "crit" : "ok"}>{openInc ? "needs action" : "none open"}</Chip></div>
        </div>
      )}

      <h2>Needs attention</h2>
      {items.length === 0 ? <div className="allclear">Nothing needs attention.</div> : (
        <ul className="attention" aria-label="Needs attention, most urgent first">
          {items.map((i) => (
            <li key={i.key} className={i.tone} data-testid={`attention-${i.key}`}>
              <div><Chip tone={i.tone}>{i.tag}</Chip></div>
              <div><div className="what">{i.what}</div>{i.why && <div className="why">{i.why}</div>}</div>
              <div className="act">{i.act}</div>
            </li>
          ))}
        </ul>
      )}

      <h2>Scorecard</h2>
      <p className="section-note">Computed live from this workspace. Hover a label for its exact definition, or a number for its source. <Link to={`${base}/method`}>How these are measured</Link></p>
      <div className="strip">
        {derived.scorecard.map((x) => {
          const t = metricTone(x);
          return (
            <div key={x.id} className={`tile ${t === "crit" ? "crit" : t === "warn" ? "warn" : ""}`} data-testid={`metric-${x.id}`}>
              <div className="lbl" title={x.label}>{plainLabel(x)}</div>
              <div className="val">{x.state === "not-evaluated" ? "—" : <Num v={x.value} unit={x.unit === "count" ? "" : x.unit} src={x.source} />}</div>
              <div className="row small"><Chip tone={t}>{metricWord[x.state] ?? x.state}</Chip><span className="muted">target {x.target}</span></div>
              {x.note && <div className="small muted" style={{ marginTop: 4 }}>{x.note}</div>}
            </div>
          );
        })}
      </div>
    </>
  );
}
