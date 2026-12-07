import type { ReactNode } from "react";
import { Link, Navigate } from "react-router-dom";
import { AttentionItem } from "../components/AttentionItem";
import { Term } from "../components/Term";
import { Num } from "../components/Num";
import { Chip, type Tone } from "../components/Status";
import { headline, useAttention } from "../hooks/useAttention";
import { roleName } from "../roles";
import { isOpenIncident, metricStateLabel } from "../selectors";
import { useWorkspace } from "../store";
import type { Metric } from "../types";

// Plain-language names for the scorecard; the precise definition stays in
// the tooltip for the engineers.
const plainMetricName: Record<string, ReactNode> = {
  "uca-coverage": (
    <>
      Unsafe actions covered by a confirmed <Term id="tier" /> and a test
    </>
  ),
  "hazard-assertions": "Unsafe conditions proven controlled on the current design",
  "stale-scenarios": "Scenarios waiting for re-analysis",
  "gated-insights": "Design changes backed by validated evidence",
  "evidence-completeness": "Commissioning tests with evidence",
};
const plainLabel = (m: Metric): ReactNode =>
  plainMetricName[m.id] ??
  (m.id.startsWith("budget-") ? m.label.replace("Error budget remaining, ", "Error budget left: ") : m.label);

function metricTone(m: Metric): Tone {
  if (m.state === "meets") return "ok";
  if (m.state === "not-evaluated") return "info";
  if (m.state === "at-risk") return "warn";
  if (m.state === "below") return m.id.startsWith("budget-") ? "crit" : "warn";
  return "";
}

export default function Dashboard() {
  const { persona, base } = useWorkspace();
  // The product manager's landing is the plant and commissioning page itself,
  // so the address, the side menu and the breadcrumb all name it; the
  // reliability dashboard stays one link away.
  if (persona.role === "product") return <Navigate to={`${base}/commissioning`} replace />;
  return <ReliabilityDashboard />;
}

function ReadinessTile({
  label,
  value,
  metric,
}: {
  label: ReactNode;
  value: ReactNode;
  metric: Metric | undefined;
}) {
  return (
    <div className="tile">
      <div className="lbl">{label}</div>
      <div className="val">{value}</div>
      <Chip tone={metric ? metricTone(metric) : ""}>
        {metric ? metricStateLabel[metric.state] : "no data"}
      </Chip>
    </div>
  );
}

const fraction = (m: Metric | undefined) => `${m?.numerator ?? 0} of ${m?.denominator ?? 0}`;

export function ReliabilityDashboard() {
  const { state, derived, persona, meta, base } = useWorkspace();
  const items = useAttention();
  const h = headline(items);
  const readOnly = (meta.rights[persona.role] ?? []).length === 0;
  const metric = (id: string) => derived.scorecard.find((x) => x.id === id);
  const hazardMetric = metric("hazard-assertions");
  const coverageMetric = metric("uca-coverage");
  const evidenceMetric = metric("evidence-completeness");
  const openIncidents = state.incidents.filter(isOpenIncident).length;
  return (
    <>
      <div className="headline-row">
        <h1 className={`headline ${h.tone === "crit" ? "crit" : ""}`} data-testid="headline">
          {h.text}
        </h1>
        <p className="subline">
          {state.meta.company} · {state.sites.length} site(s) · design v{derived.headVersion} ·{" "}
          {readOnly
            ? `read-only view for ${roleName(persona.role)}`
            : `acting as ${persona.name}, ${roleName(persona.role)}`}
        </p>
      </div>

      {readOnly && (
        <div className="readiness" aria-label="Site readiness">
          <ReadinessTile
            label={
              <>
                <Term id="hazard" /> proven controlled
              </>
            }
            value={hazardMetric?.state === "not-evaluated" ? "updating" : fraction(hazardMetric)}
            metric={hazardMetric}
          />
          <ReadinessTile
            label="Unsafe actions covered"
            value={fraction(coverageMetric)}
            metric={coverageMetric}
          />
          <ReadinessTile
            label="Commissioning tests evidenced"
            value={fraction(evidenceMetric)}
            metric={evidenceMetric}
          />
          <div className="tile">
            <div className="lbl">Open incidents</div>
            <div className="val">{openIncidents}</div>
            <Chip tone={openIncidents ? "crit" : "ok"}>{openIncidents ? "needs action" : "none open"}</Chip>
          </div>
        </div>
      )}

      <h2>Needs attention</h2>
      {items.length === 0 ? (
        <div className="allclear">Nothing needs attention.</div>
      ) : (
        <ul className="attention" aria-label="Needs attention, most urgent first">
          {items.map((i) => (
            <AttentionItem key={i.key} item={i} />
          ))}
        </ul>
      )}

      <h2>Scorecard</h2>
      <p className="section-note">
        Computed live from this workspace. Hover a label for its exact definition, or a number for its source.{" "}
        <Link to={`${base}/method`}>How these are measured</Link>
      </p>
      <div className="strip">
        {derived.scorecard.map((x) => {
          const tone = metricTone(x);
          return (
            <div
              key={x.id}
              className={`tile ${tone === "crit" || tone === "warn" ? tone : ""}`}
              data-testid={`metric-${x.id}`}
            >
              <div className="lbl" title={x.label}>
                {plainLabel(x)}
              </div>
              <div className="val">
                {x.state === "not-evaluated" ? (
                  "—"
                ) : (
                  <Num v={x.value} unit={x.unit === "count" ? "" : x.unit} src={x.source} />
                )}
              </div>
              <div className="row small">
                <Chip tone={tone}>{metricStateLabel[x.state]}</Chip>
                <span className="muted">target {x.target}</span>
              </div>
              {x.note && <div className="small muted mt-4">{x.note}</div>}
            </div>
          );
        })}
      </div>
    </>
  );
}
