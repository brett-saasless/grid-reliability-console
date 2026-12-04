import { useLocation, useNavigate } from "react-router-dom";
import { call } from "../api";
import { LayeredGraph, type GEdge, type GNode } from "../components/Graph";
import { ActionButton } from "../components/Actions";
import { InlineEdit } from "../components/InlineEdit";
import { Id } from "../components/Links";
import { Status, StaleFlag } from "../components/Status";
import { routeFor } from "../routes";
import { useIsHighlighted, useWorkspace } from "../store";

export default function Traceability() {
  const { state, derived, base, ws, can } = useWorkspace();
  const isHighlighted = useIsHighlighted();
  const loc = useLocation();
  const navigate = useNavigate();
  // The hazard shown comes from the URL: #H-… names it, #LS-… names a loss
  // scenario whose UCA's first hazard is shown. Otherwise the first hazard.
  const anchor = decodeURIComponent(loc.hash.slice(1));
  const scenarioUca = state.lossScenarios.find((l) => l.id === anchor)?.ucaId;
  const hz =
    state.hazards.find((x) => x.id === anchor)?.id ??
    state.ucas.find((x) => x.id === scenarioUca)?.hazardIds[0] ??
    state.hazards[0]?.id ??
    "";
  const nodes: GNode[] = [];
  const edges: GEdge[] = [];
  const add = (n: GNode) => {
    if (!nodes.some((x) => x.id === n.id)) nodes.push(n);
  };
  const h = state.hazards.find((x) => x.id === hz);
  if (h) {
    add({ id: h.id, label: h.title, sub: h.severity, layer: 0 });
    state.ucas
      .filter((u) => u.hazardIds.includes(h.id))
      .forEach((u) => {
        add({
          id: u.id,
          label: u.text,
          sub: derived.stale[u.id] ? "stale" : derived.ucaStatus[u.id]?.covered ? "covered" : "gap",
          layer: 1,
        });
        edges.push({ id: `${h.id}-${u.id}`, from: h.id, to: u.id });
        state.lossScenarios
          .filter((l) => l.ucaId === u.id)
          .forEach((l) => {
            add({
              id: l.id,
              label: l.text,
              sub:
                (l.tier?.state === "confirmed" ? l.tier.tier : "unconfirmed") +
                (derived.stale[l.id] ? " · stale" : ""),
              layer: 2,
            });
            edges.push({ id: `${u.id}-${l.id}`, from: u.id, to: l.id });
          });
        state.experiments
          .filter((e) => e.ucaIds.includes(u.id))
          .forEach((e) => {
            add({
              id: e.id,
              label: e.title,
              sub: e.stage + (derived.stale[e.id] ? " · stale" : ""),
              layer: 3,
            });
            e.lossScenarioIds.forEach(
              (l) => nodes.some((n) => n.id === l) && edges.push({ id: `${l}-${e.id}`, from: l, to: e.id }),
            );
            if (!e.lossScenarioIds.length) edges.push({ id: `${u.id}-${e.id}`, from: u.id, to: e.id });
            if (e.promotedVersion) {
              add({ id: `v${e.promotedVersion}`, label: "design of record", sub: "promoted", layer: 4 });
              edges.push({ id: `${e.id}-v`, from: e.id, to: `v${e.promotedVersion}` });
            }
            if (e.confirmingRecordId) {
              add({ id: e.confirmingRecordId, label: "confirming record", layer: 4 });
              edges.push({ id: `${e.id}-${e.confirmingRecordId}`, from: e.id, to: e.confirmingRecordId });
            }
          });
        [
          ...state.evidence.filter((r) => r.ucaIds.includes(u.id)),
          ...state.gamedays.filter((g) => g.ucaIds.includes(u.id)),
        ].forEach((r) => {
          add({ id: r.id, label: r.title, sub: "evidence", layer: 4 });
          edges.push({ id: `${u.id}-${r.id}`, from: u.id, to: r.id });
        });
      });
  }
  const staleCount = Object.keys(derived.stale).length;
  return (
    <>
      <h1>Traceability</h1>
      <p className="muted small">
        Hazard → UCA → loss scenario → experiment → design of record or evidence. Any change to the control
        structure, a parameter, a fault or an assertion flags what depends on it as stale; Re-analyse re-runs
        every linked simulation experiment (STPA as a regression suite).
      </p>
      <div className="row">
        <label>
          Hazard{" "}
          <select value={hz} onChange={(e) => navigate(`#${e.target.value}`)}>
            {state.hazards.map((x) => (
              <option key={x.id} value={x.id}>
                {x.id} {x.title}
              </option>
            ))}
          </select>
        </label>
        <Status s={staleCount ? "stale" : "current"} label={`${staleCount} stale item(s)`} />
        {can("experiments") && (
          <ActionButton label="Re-analyse" onClick={() => call("POST", `/api/w/${ws}/reanalyse`)} />
        )}
      </div>
      <div className="mt-8">
        <LayeredGraph
          label={`Traceability graph for ${hz}`}
          nodes={nodes}
          edges={edges}
          colW={200}
          onSelect={(id) => navigate(routeFor(id, base))}
        />
      </div>
      <h2>Stale items</h2>
      {staleCount === 0 ? (
        <p className="muted">Nothing is stale.</p>
      ) : (
        <table>
          <thead>
            <tr>
              <th>Item</th>
              <th>Why</th>
              <th>Explanation (kept after re-analyse)</th>
            </tr>
          </thead>
          <tbody>
            {Object.entries(derived.stale).map(([id, why]) => {
              const ls = state.lossScenarios.find((l) => l.id === id);
              const u = state.ucas.find((x) => x.id === id);
              const e = state.experiments.find((x) => x.id === id);
              const note = ls?.staleNote ?? u?.staleNote ?? e?.staleNote ?? "";
              return (
                <tr key={id} className={isHighlighted(id) ? "hl" : ""}>
                  <td>
                    <Id id={id} /> <StaleFlag id={id} />
                  </td>
                  <td className="small">{why.join("; ")}</td>
                  <td>
                    {ls ? (
                      <InlineEdit kind="loss-scenario" id={id} field="staleNote" value={note} area="stpa" />
                    ) : u ? (
                      <InlineEdit kind="uca" id={id} field="staleNote" value={note} area="stpa" />
                    ) : e ? (
                      <InlineEdit
                        kind="experiment"
                        id={id}
                        field="staleNote"
                        value={note}
                        area="experiments"
                      />
                    ) : null}
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      )}
    </>
  );
}
