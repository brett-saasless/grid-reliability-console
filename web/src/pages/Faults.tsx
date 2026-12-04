import { AddButton, DeleteButton } from "../components/Actions";
import { InlineEdit } from "../components/InlineEdit";
import { Num } from "../components/Num";
import { useIsHighlighted, useWorkspace } from "../store";

const paramUnits: Record<string, string> = {
  atS: "s",
  durationMs: "ms",
  depthPU: "pu",
  stepPU: "pu",
  biasPercent: "%",
  delayMs: "ms",
};

export default function Faults() {
  const { state, meta } = useWorkspace();
  const isHighlighted = useIsHighlighted();
  const AREA = "faults";
  const nodeIds = state.nodes.map((n) => n.id);
  return (
    <>
      <h1>Fault library</h1>
      <p className="muted small">
        First-class, named, parameterised faults with an explicit path type. Feedback faults sit beside
        control faults because feedback paths get less attention but matter as much (Google SRE, 2024). A
        software-chaos injector can never target an OT-zone node (hard.ot-zone); thermal faults are twin-only
        (hard.thermal-runaway).
      </p>
      <table>
        <thead>
          <tr>
            <th>ID</th>
            <th>Name</th>
            <th>Kind</th>
            <th>Path</th>
            <th>Injector</th>
            <th>Target</th>
            <th>Parameters</th>
            <th></th>
          </tr>
        </thead>
        <tbody>
          {state.faults.map((f) => {
            const tgt = state.nodes.find((n) => n.id === f.targetNodeId);
            return (
              <tr key={f.id} id={f.id} className={isHighlighted(f.id) ? "hl" : ""}>
                <td className="mono">
                  {f.id}
                  {f.canonical && <div className="small muted">canonical</div>}
                </td>
                <td>
                  <InlineEdit kind="fault" id={f.id} field="name" value={f.name} area={AREA} />
                </td>
                <td>
                  <InlineEdit
                    kind="fault"
                    id={f.id}
                    field="kind"
                    value={f.kind}
                    type="select"
                    options={meta.faultKindList}
                    area={AREA}
                  />
                </td>
                <td>
                  <InlineEdit
                    kind="fault"
                    id={f.id}
                    field="pathType"
                    value={f.pathType}
                    type="select"
                    options={["control", "feedback", "electrical", "software", "thermal"]}
                    area={AREA}
                  />
                </td>
                <td>
                  <InlineEdit
                    kind="fault"
                    id={f.id}
                    field="injector"
                    value={f.injector}
                    type="select"
                    options={["twin", "software-chaos"]}
                    area={AREA}
                  />
                </td>
                <td>
                  <InlineEdit
                    kind="fault"
                    id={f.id}
                    field="targetNodeId"
                    value={f.targetNodeId}
                    type="select"
                    options={nodeIds}
                    area={AREA}
                    display={
                      <span>
                        <span className="mono">{f.targetNodeId}</span>{" "}
                        <span className="small muted">{tgt?.zone}</span>
                      </span>
                    }
                  />
                </td>
                <td>
                  <InlineEdit
                    kind="fault"
                    id={f.id}
                    field="params"
                    value={f.params}
                    type="json"
                    area={AREA}
                    display={
                      <span className="small">
                        {Object.entries(f.params).map(([k, v]) => (
                          <span key={k} className="mr-8">
                            {k} <Num v={v} unit={paramUnits[k]} src={f.sources?.params} />
                          </span>
                        ))}
                      </span>
                    }
                  />
                </td>
                <td>
                  <DeleteButton kind="fault" id={f.id} area={AREA} />
                </td>
              </tr>
            );
          })}
        </tbody>
      </table>
      <div className="mt-8">
        <AddButton kind="fault" area={AREA} label="Add fault" />
      </div>
      <h2>Sweep limits</h2>
      <p className="small muted">
        Randomised sweeps stay inside these realistic limits and are capped at {meta.maxSweepRuns} runs; a
        sweep that hits its wall-clock timeout is marked incomplete and keeps no partial results.
      </p>
      <table className="max-w-520">
        <thead>
          <tr>
            <th>Parameter</th>
            <th className="num">Min</th>
            <th className="num">Max</th>
          </tr>
        </thead>
        <tbody>
          {Object.entries(meta.sweepLimits).map(([k, [lo, hi]]) => (
            <tr key={k}>
              <td className="mono">{k}</td>
              <td className="num">
                {lo} {paramUnits[k] ?? (k === "drDurationS" ? "s" : "")}
              </td>
              <td className="num">
                {hi} {paramUnits[k] ?? (k === "drDurationS" ? "s" : "")}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </>
  );
}
