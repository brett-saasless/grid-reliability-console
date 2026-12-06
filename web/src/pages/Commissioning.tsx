import type { ReactNode } from "react";
import { Link } from "react-router-dom";
import { Chip, type Tone } from "../components/Status";
import {
  buildingReadiness,
  nextToEnergize,
  outcomeLabel,
  owedBy,
  testOutcome,
  verdictLabel,
  type Outcome,
  type Readiness,
  type Verdict,
} from "../commissioning";
import { roleName, roleNames } from "../roles";
import { headVersion, isUnrunGameDay, missingSignoffs } from "../selectors";
import { useWorkspace } from "../store";
import type { Building, Requirement } from "../types";
import { fmtDate } from "../components/format";
import { LADDER_PHRASE } from "../copy";

// The plant-product view: is each building ready to energize, what stops it,
// and which supplier, contractor or team owes the missing evidence. It reads
// the same workspace as the reliability views and measures dates against the
// scenario's own date, so the fictional plan does not drift as time passes.

const profileLabel: Record<string, string> = {
  "ai-variable": "AI/ML, variable load",
  traditional: "Traditional, steady load",
  mixed: "Mixed workloads",
  inference: "Inference, steady load",
};
const ownerTone: Record<string, Tone> = { supplier: "info", contractor: "info", internal: "" };
const verdictTone: Record<Verdict, Tone> = {
  ready: "ok",
  energized: "ok",
  "on-track": "warn",
  "at-risk": "warn",
  blocked: "crit",
  "date-passed": "crit",
};
const outcomeTone: Record<Outcome, Tone> = {
  passed: "ok",
  failed: "crit",
  pending: "warn",
  unverified: "warn",
  missing: "",
};

// Reliability items open on the site. They are things to chase, not reasons
// a building cannot energize; each says what it actually blocks.
interface Item {
  key: string;
  tone: Tone;
  tag: string;
  text: ReactNode;
}

function useReliabilityItems(): Item[] {
  const { state, derived, base, asOf } = useWorkspace();
  const out: Item[] = [];
  const head = headVersion(state);
  if (head?.validationStatus === "unvalidated") {
    out.push({
      key: "design",
      tone: "warn",
      tag: "Blocks promotion",
      text: (
        <>
          Plant model <Link to={`${base}/design-of-record#v${head.version}`}>v{head.version}</Link> is not
          validated against recorded data, so no reliability insight can be promoted into it yet. This limits
          what the twin can prove; it does not stop energization by itself.
        </>
      ),
    });
  }
  const plantTiers = state.lossScenarios.filter(
    (ls) => (derived.proposals[ls.id]?.touchesPlant ?? []).length > 0 && ls.tier?.state !== "confirmed",
  );
  if (plantTiers.length) {
    out.push({
      key: "tiers",
      tone: "warn",
      tag: "Needs sign-off",
      text: (
        <>
          {plantTiers.length} plant-touching test tier{plantTiers.length > 1 ? "s await" : " awaits"}{" "}
          controls/EE sign-off:{" "}
          {plantTiers.map((ls, i) => (
            <span key={ls.id}>
              {i ? ", " : ""}
              <Link className="mono" to={`${base}/ucas/${ls.ucaId}#${ls.id}`}>
                {ls.id}
              </Link>
            </span>
          ))}
          .
        </>
      ),
    });
  }
  for (const p of state.pending ?? []) {
    out.push({
      key: p.id,
      tone: "warn",
      tag: "Needs sign-off",
      text: (
        <>
          Safety-rule change <span className="mono">{p.param}</span> ({p.from} → {p.to}) is waiting for
          controls/EE.
        </>
      ),
    });
  }
  for (const g of state.gamedays.filter(isUnrunGameDay)) {
    const missing = missingSignoffs(g);
    const late = g.windowEndMs < asOf;
    if (!missing.length && !late) continue;
    const link = <Link to={`${base}/gamedays/${g.id}`}>{g.id}</Link>;
    out.push(
      late
        ? {
            key: g.id,
            tone: "warn",
            tag: "Window passed",
            text: (
              <>
                GameDay {link} {g.title} is still {g.status} and its window closed {fmtDate(g.windowEndMs)}
                {missing.length ? `; missing sign-off: ${roleNames(missing)}` : ""}.
              </>
            ),
          }
        : {
            key: g.id,
            tone: "info",
            tag: "Needs sign-off",
            text: (
              <>
                GameDay {link} {g.title} ({fmtDate(g.windowStartMs)}) is missing sign-off:{" "}
                {roleNames(missing)}.
              </>
            ),
          },
    );
  }
  return out;
}

function BuildingCard({
  b,
  reqs,
  outcomes,
  rd,
}: {
  b: Building;
  reqs: Requirement[];
  outcomes: Map<string, Outcome>;
  rd: Readiness;
}) {
  const { base, asOf } = useWorkspace();
  const tone = verdictTone[rd.verdict];
  const when =
    rd.days === null
      ? ""
      : !rd.past
        ? `in ${rd.days} days`
        : rd.days === 0
          ? "today"
          : `${-rd.days} days ago`;
  return (
    <section
      className={`tile building-card ${tone === "crit" || tone === "warn" ? tone : ""}`}
      aria-label={`${b.name} readiness`}
    >
      <div className="row between">
        <h2 className="m-0">{b.name}</h2>
        <Chip tone={tone} large>
          {verdictLabel[rd.verdict]}
        </Chip>
      </div>
      <p className="small muted building-meta">
        {rd.past ? "Energize date was" : "Energizes"}{" "}
        <strong className="mono">{fmtDate(b.energizeAtMs)}</strong>
        {when && <> ({when})</>}
        {" · "}Tenant: {b.customer ?? "unassigned"}
        {" · "}
        {profileLabel[b.workloadProfile ?? ""] ?? "profile not set"}
        {" · "}
        {loadSplit(b)}
      </p>
      <div className="row mb-8">
        <div
          className="progress wide"
          role="img"
          aria-label={`${rd.passed} of ${rd.total} commissioning tests passed`}
        >
          <div style={{ width: `${rd.total ? (100 * rd.passed) / rd.total : 0}%` }} className="ok" />
        </div>
        <span className="small">
          <strong>
            {rd.passed} of {rd.total}
          </strong>{" "}
          commissioning tests passed
        </span>
      </div>
      {rd.reasons.length > 0 && (
        <ul className="small reasons" aria-label={`Why ${b.name} is ${verdictLabel[rd.verdict]}`}>
          {rd.reasons.map((r) => (
            <li key={r}>{r}</li>
          ))}
        </ul>
      )}
      <table>
        <thead>
          <tr>
            <th>Test</th>
            <th>Owner</th>
            <th>Due</th>
            <th>Result</th>
          </tr>
        </thead>
        <tbody>
          {[...reqs]
            .sort((x, y) => (x.dueAtMs ?? 0) - (y.dueAtMs ?? 0))
            .map((r) => {
              const o = outcomes.get(r.id) ?? "missing";
              const late = o !== "passed" && o !== "failed" && r.dueAtMs !== undefined && r.dueAtMs < asOf;
              return (
                <tr key={r.id}>
                  <td>
                    {r.text.replace(` for ${b.id}`, "")}
                    {r.evidenceType === "bess-load-step" && (
                      <div className="small muted">
                        Required by the tenant's {profileLabel[b.workloadProfile ?? ""] ?? "workload"} profile
                      </div>
                    )}
                  </td>
                  <td>
                    {r.owner ?? <span className="muted">unassigned</span>}{" "}
                    {r.owner && r.ownerKind && <Chip tone={ownerTone[r.ownerKind] ?? ""}>{r.ownerKind}</Chip>}
                  </td>
                  <td className="mono small">
                    {fmtDate(r.dueAtMs)} {late && <Chip tone="crit">overdue</Chip>}
                  </td>
                  <td>
                    <Link to={`${base}/evidence#${r.id}`}>
                      <Chip tone={outcomeTone[o]}>{outcomeLabel[o]}</Chip>
                    </Link>
                  </td>
                </tr>
              );
            })}
        </tbody>
      </table>
    </section>
  );
}

// loadSplit says how much of a building's IT load is firm and how much the
// tenant contracted as flexible (curtailable in a flexibility request).
function loadSplit(b: Building): string {
  if (b.flexLoadPercent === undefined) return "firm/flexible split not agreed";
  const flex = (b.itLoadMW * b.flexLoadPercent) / 100;
  const firm = b.itLoadMW - flex;
  return flex === 0 ? `${firm} MW firm IT` : `${firm} MW firm + ${flex} MW flexible IT`;
}

export default function Commissioning() {
  const { state, persona, base, asOf } = useWorkspace();
  const items = useReliabilityItems();
  const traceIds = new Set(state.traces.map((t) => t.id));
  const outcomes = new Map(state.requirements.map((r) => [r.id, testOutcome(r, state.evidence, traceIds)]));
  const reqsOf = (b: Building) => state.requirements.filter((r) => r.buildingId === b.id);
  const dated = state.buildings
    .filter((b) => b.energizeAtMs)
    .sort((a, b) => (a.energizeAtMs ?? 0) - (b.energizeAtMs ?? 0));
  const withTests = dated.filter((b) => reqsOf(b).length > 0);
  const cards = withTests.map((b) => ({
    building: b,
    readiness: buildingReadiness(b, reqsOf(b), outcomes, asOf),
  }));
  const stopped = cards
    .filter((c) => c.readiness.verdict === "blocked" || c.readiness.verdict === "date-passed")
    .map((c) => c.building);
  const next = nextToEnergize(withTests, asOf);
  const nrd = cards.find((c) => c.building.id === next?.id)?.readiness ?? null;
  const owed = owedBy(state.requirements, outcomes, asOf);

  let headline: string;
  if (!dated.length) headline = "No building has an energize date yet.";
  else if (!withTests.length) headline = "No dated building has a commissioning checklist yet.";
  else if (!next || !nrd) headline = "Every building with a checklist has reached its energize date.";
  else {
    const extra = [
      nrd.failed.length && `${nrd.failed.length} failed`,
      nrd.overdue.length && `${nrd.overdue.length} overdue`,
    ]
      .filter(Boolean)
      .join(", ");
    headline = `${next.name} energizes in ${nrd.days} days: ${nrd.passed} of ${nrd.total} commissioning tests passed${extra ? ` (${extra})` : ""}.`;
  }

  return (
    <>
      <h1 className={`headline ${stopped.length ? "crit" : ""}`} data-testid="headline">
        {headline}
      </h1>
      <p className="subline">
        Plant and commissioning readiness for {state.meta.company} · plan as of{" "}
        <span className="mono">{fmtDate(asOf)}</span>
        {" · "}
        {persona.role === "product"
          ? `${persona.name}, Product`
          : `viewing as ${persona.name}, ${roleName(persona.role)}`}
        {" · "}
        <Link to={`${base}/reliability`}>reliability dashboard</Link>
      </p>
      {stopped.length > 0 && (
        <p className="small" role="status">
          <strong>Blocked:</strong> {stopped.map((b) => b.name).join(", ")}. A failed or overdue test, or a
          passed energize date, is the only thing this view treats as blocking.
        </p>
      )}

      <h2>Buildings, by energize date</h2>
      <div className="grid building-grid">
        {cards.map(({ building, readiness }) => (
          <BuildingCard
            key={building.id}
            b={building}
            reqs={reqsOf(building)}
            outcomes={outcomes}
            rd={readiness}
          />
        ))}
      </div>
      {dated
        .filter((b) => reqsOf(b).length === 0)
        .map((b) => (
          <p key={b.id} className="small muted">
            <strong>{b.name}</strong> energizes {fmtDate(b.energizeAtMs)} (
            {profileLabel[b.workloadProfile ?? ""] ?? "profile not set"}, tenant {b.customer ?? "unassigned"}
            ); its commissioning checklist is not set up yet.
          </p>
        ))}

      <h2>Who owes what</h2>
      <p className="section-note">
        Tests not yet passed, by the supplier, contractor or team that delivers them. Names are fictional.
      </p>
      {owed.length === 0 ? (
        <div className="allclear">Every commissioning test has passed.</div>
      ) : (
        <table>
          <thead>
            <tr>
              <th>Owner</th>
              <th>Kind</th>
              <th className="num">Not passed</th>
              <th className="num">Overdue</th>
              <th>Next due</th>
              <th>Tests</th>
            </tr>
          </thead>
          <tbody>
            {owed.map((o) => (
              <tr key={`${o.owner}|${o.kind}`}>
                <td>{o.owner}</td>
                <td>{o.kind ? <Chip tone={ownerTone[o.kind] ?? ""}>{o.kind}</Chip> : "—"}</td>
                <td className="num">{o.open.length}</td>
                <td className="num">{o.overdue ? <Chip tone="crit">{o.overdue}</Chip> : 0}</td>
                <td className="mono small">{fmtDate(o.nextDue)}</td>
                <td className="small">
                  {o.open.map((r, i) => (
                    <span key={r.id}>
                      {i ? ", " : ""}
                      <Link className="mono" to={`${base}/evidence#${r.id}`}>
                        {r.id}
                      </Link>
                    </span>
                  ))}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}

      <h2>Open reliability items</h2>
      <p className="section-note">
        Sign-offs and model gaps on the reliability side. Each says what it holds up; none of them stops a
        building from energizing by itself.
      </p>
      {items.length === 0 ? (
        <div className="allclear">No reliability items are open.</div>
      ) : (
        <ul className="attention" aria-label="Open reliability items">
          {items.map((x) => (
            <li key={x.key} className={x.tone}>
              <div>
                <Chip tone={x.tone}>{x.tag}</Chip>
              </div>
              <div className="what normal-weight">{x.text}</div>
              <div />
            </li>
          ))}
        </ul>
      )}

      <p className="small muted mt-16">
        Scope: the twin models the BESS, PCS, PLC points, the grid tie and the curtailment ladder
        (opportunistic load capped first, then the cooling-water setpoint, then server power caps on flexible
        load). {LADDER_PHRASE}. The battery is the
        backup power source; there is no diesel generator. Switchgear and UPS appear here only through their
        commissioning tests and owners, not as simulated equipment. "Passed" means a recorded test graded
        pass; this view shows evidence and coverage and never claims compliance.
      </p>
    </>
  );
}
