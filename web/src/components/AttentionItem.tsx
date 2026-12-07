import { useState, type ReactNode } from "react";
import { Link } from "react-router-dom";
import { call } from "../api";
import type { Attention } from "../hooks/useAttention";
import { roleName, roleNames } from "../roles";
import { useWorkspace } from "../store";
import type { LossScenario, Pending } from "../types";
import { ActionButton } from "./Actions";
import { ConfirmSheet } from "./Dialog";
import { fmtTime, plural } from "./format";
import { Num } from "./Num";
import { Chip } from "./Status";

// How many IDs an attention row lists before it trails off.
const ID_PREVIEW_LIMIT = 6;

function PendingReview({ p }: { p: Pending }) {
  const { ws, meta } = useWorkspace();
  const [open, setOpen] = useState(false);
  const def = meta.params.find((d) => d.key === p.param);
  const decide = (accept: boolean) => (why: string) =>
    call("POST", `/api/w/${ws}/pending/${p.id}`, { accept, rationale: why });
  return (
    <>
      <button className="primary" onClick={() => setOpen(true)}>
        Review {p.id}
      </button>
      {open && (
        <ConfirmSheet
          title={`Safety-rule change ${p.id}`}
          intro={
            <p>
              <span className="mono">{def?.label ?? p.param}</span>: <Num v={p.from} unit={def?.unit} /> →{" "}
              <strong>
                <Num v={p.to} unit={def?.unit} />
              </strong>
              . Requested by {p.requestedBy} ({roleName(p.requestedRole)}), {fmtTime(p.atMs)}.
            </p>
          }
          previewUrl={`/api/w/${ws}/pending/${p.id}/preview`}
          actions={[
            { label: `Confirm ${p.id}`, primary: true, run: decide(true) },
            { label: `Reject ${p.id}`, run: decide(false) },
          ]}
          onClose={() => setOpen(false)}
        />
      )}
    </>
  );
}

function ScenarioLinks({ scenarios }: { scenarios: LossScenario[] }) {
  const { base } = useWorkspace();
  return scenarios.map((ls, i) => (
    <span key={ls.id}>
      {i ? ", " : ""}
      <Link className="mono" to={`${base}/ucas/${ls.ucaId}#${ls.id}`}>
        {ls.id}
      </Link>
    </span>
  ));
}

// AttentionItem renders one attention row: what needs doing, why, and the
// action or link that deals with it.
export function AttentionItem({ item }: { item: Attention }) {
  const { base, ws } = useWorkspace();
  switch (item.kind) {
    case "incident": {
      const inc = item.incident;
      return (
        <AttentionRow
          item={item}
          what={
            <>
              <Link to={`${base}/incidents/${inc.id}`}>{inc.id}</Link> {inc.title}
            </>
          }
          why={
            <>
              Open since {fmtTime(inc.startMs)}
              {inc.postmortem ? "" : "; no postmortem yet"}.
            </>
          }
          act={<Link to={`${base}/incidents/${inc.id}`}>Open incident</Link>}
        />
      );
    }
    case "budget": {
      const { budget: b, service: svc, firing } = item;
      return (
        <AttentionRow
          item={item}
          what={
            <>
              {svc} error budget {b.exhausted ? "is spent" : "is nearly spent"}:{" "}
              <Num v={b.budgetRemainingPercent} unit="%" digits={0} /> left
            </>
          }
          why={
            firing.length ? (
              <>
                {firing
                  .map((a) => `${a.severity} alert firing (${a.long} burn ${a.longBurn.toFixed(1)}×)`)
                  .join("; ")}
                . Deploys to {svc} are held or slowed.
              </>
            ) : (
              <>No alert firing yet; under a quarter of the budget remains.</>
            )
          }
          act={<Link to={`${base}/slos#${b.sloId}`}>Open SLO</Link>}
        />
      );
    }
    case "hazard": {
      const { hazard: h, failing, firstExp, fix } = item;
      return (
        <AttentionRow
          item={item}
          what={<>{h.title}: not controlled on the current design</>}
          why={
            <>
              Assertion {failing.join(", ")} fails
              {firstExp ? (
                <>
                  {" "}
                  in <Link to={`${base}/experiments/${firstExp.id}`}>{firstExp.id}</Link>
                </>
              ) : null}
              .
              {fix ? (
                <>
                  {" "}
                  A design change that passes is waiting in{" "}
                  <Link to={`${base}/experiments/${fix.id}`}>{fix.id}</Link>; promote it to close this.
                </>
              ) : (
                " No fix tested yet."
              )}
            </>
          }
          act={
            <Link to={`${base}/experiments/${(fix ?? firstExp)?.id ?? ""}`}>
              {fix ? "Review fix" : "Open experiment"}
            </Link>
          }
        />
      );
    }
    case "head": {
      const { head, misses } = item;
      return (
        <AttentionRow
          item={item}
          what={<>The current design (v{head.version}) is not validated against recorded data</>}
          why={
            misses.length ? (
              <>
                The twin misses{" "}
                {misses
                  .map(
                    (r) =>
                      `${r.traceId} by ${r.nrmsePercent.toFixed(1)} % (tolerance ${r.tolerancePercent} %)`,
                  )
                  .join("; ")}
                . Insights cannot be promoted until it is validated or confirmed by a test.
              </>
            ) : (
              <>No validating trace reproduces it yet.</>
            )
          }
          act={<Link to={`${base}/design-of-record#v${head.version}`}>Open design</Link>}
        />
      );
    }
    case "my-tiers": {
      const { scenarios } = item;
      const first = scenarios[0];
      return (
        <AttentionRow
          item={item}
          what={
            <>
              {scenarios.length} tier sign-off{plural(scenarios.length, "", "s")} need your confirmation
            </>
          }
          why={
            <>
              <ScenarioLinks scenarios={scenarios} />. Each needs a one-line reason.
            </>
          }
          act={first && <Link to={`${base}/ucas/${first.ucaId}#${first.id}`}>Start with {first.id}</Link>}
        />
      );
    }
    case "tiers": {
      const { scenarios, roles } = item;
      return (
        <AttentionRow
          item={item}
          what={
            <>
              {scenarios.length} tier sign-off{plural(scenarios.length, " is", "s are")} waiting on {roles}
            </>
          }
          why={
            <>
              <ScenarioLinks scenarios={scenarios.slice(0, ID_PREVIEW_LIMIT)} />
              {scenarios.length > ID_PREVIEW_LIMIT ? " …" : ""}
            </>
          }
        />
      );
    }
    case "pending": {
      const p = item.pending;
      return (
        <AttentionRow
          item={item}
          what={
            <>
              Safety-rule change {p.param}: {p.from} → {p.to}
            </>
          }
          why={
            <>
              Requested by {p.requestedBy} ({roleName(p.requestedRole)}), {fmtTime(p.atMs)}. Only controls/EE
              can confirm it.
            </>
          }
          act={item.mine ? <PendingReview p={p} /> : undefined}
        />
      );
    }
    case "gameday": {
      const { gameday: g, missing, weeksOverdue } = item;
      return (
        <AttentionRow
          item={item}
          what={
            <>
              <Link to={`${base}/gamedays/${g.id}`}>{g.id}</Link> {g.title} is still {g.status}
            </>
          }
          why={
            <>
              {weeksOverdue !== null ? `Its window closed ${weeksOverdue} week(s) ago. ` : ""}
              Missing sign-off: {roleNames(missing)}.
            </>
          }
          act={<Link to={`${base}/gamedays/${g.id}`}>Open supervised drill</Link>}
        />
      );
    }
    case "coverage": {
      const { uncovered, onSevereHazard, metric: m } = item;
      return (
        <AttentionRow
          item={item}
          what={
            <>
              {uncovered.length} unsafe control action{plural(uncovered.length, " lacks", "s lack")} a
              confirmed tier or a test{onSevereHazard ? `, ${onSevereHazard} on critical hazards` : ""}
            </>
          }
          why={
            <>
              Coverage is <Num v={m?.value} unit="%" /> against a target of {m?.target}.{" "}
              {uncovered.slice(0, ID_PREVIEW_LIMIT).map((u, i) => (
                <span key={u.id}>
                  {i ? ", " : ""}
                  <Link className="mono" to={`${base}/ucas/${u.id}`}>
                    {u.id}
                  </Link>
                </span>
              ))}
            </>
          }
          act={<Link to={`${base}/ucas`}>Open unsafe actions</Link>}
        />
      );
    }
    case "evidence":
      return (
        <AttentionRow
          item={item}
          what={
            <>
              {item.gaps.length} commissioning test{plural(item.gaps.length, " has", "s have")} no evidence
            </>
          }
          why={<>{item.gaps.join("; ")}</>}
          act={<Link to={`${base}/evidence`}>Open evidence ledger</Link>}
        />
      );
    case "updating": {
      const { running, notEvaluated, staleCount } = item;
      return (
        <AttentionRow
          item={item}
          what={
            <>
              {notEvaluated
                ? `${notEvaluated} hazard result${plural(notEvaluated, "", "s")}`
                : `${staleCount} item${plural(staleCount, "", "s")}`}{" "}
              out of date after the last change
            </>
          }
          why={
            running ? (
              <>Re-analysis is running now; results refresh in place.</>
            ) : (
              <>Nothing was disproved; the change has not been re-run yet.</>
            )
          }
          act={
            running ? undefined : (
              <ActionButton label="Re-analyse now" onClick={() => call("POST", `/api/w/${ws}/reanalyse`)} />
            )
          }
        />
      );
    }
  }
}

function AttentionRow({
  item,
  what,
  why,
  act,
}: {
  item: Attention;
  what: ReactNode;
  why?: ReactNode;
  act?: ReactNode;
}) {
  return (
    <li className={item.tone} data-testid={`attention-${item.key}`}>
      <div>
        <Chip tone={item.tone}>{item.tag}</Chip>
      </div>
      <div>
        <div className="what">{what}</div>
        {why && <div className="why">{why}</div>}
      </div>
      <div className="act">{act}</div>
    </li>
  );
}
