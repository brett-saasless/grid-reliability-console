import { call } from "../api";
import { ActionButton, AddButton } from "../components/Actions";
import { fmtTime } from "../components/format";
import { InlineEdit } from "../components/InlineEdit";
import { Num } from "../components/Num";
import { Status } from "../components/Status";
import { headVersion } from "../selectors";
import { useIsHighlighted, useWorkspace } from "../store";

export default function DeploySafety() {
  const { state, derived, ws, can } = useWorkspace();
  const isHighlighted = useIsHighlighted();
  const live = state.live[0];
  const floor = headVersion(state)?.params["safety.socReserveFloorPercent"];
  return (
    <>
      <h1>Deploy-safety policy</h1>
      <p className="muted small">
        Rollouts are held during a flexibility request, with twin SoC under the reserve floor, with the service's error
        budget exhausted, or inside a running GameDay; they are slowed to a 5 % canary when the budget is
        under 25 %. Change management is a top cause of IT outages (Uptime Institute 2025).
      </p>
      <table>
        <thead>
          <tr>
            <th>Condition</th>
            <th>Rule</th>
            <th>Effect</th>
            <th>State</th>
            <th>Detail</th>
          </tr>
        </thead>
        <tbody>
          {derived.deploySafety.conditions.map((c) => (
            <tr key={c.id} className={isHighlighted("deploy:" + c.id) ? "hl" : ""}>
              <td className="mono small">{c.id}</td>
              <td className="mono small">{c.ruleId}</td>
              <td>{c.effect}</td>
              <td>
                <Status
                  s={c.active ? (c.effect === "hold" ? "held" : "slowed") : "clear"}
                  label={c.active ? (c.effect === "hold" ? "holding" : "slowing") : "clear"}
                />
              </td>
              <td className="small">{c.text}</td>
            </tr>
          ))}
        </tbody>
      </table>
      <h2>Rollouts</h2>
      <table>
        <thead>
          <tr>
            <th>ID</th>
            <th>Service</th>
            <th>Version</th>
            <th>Status</th>
            <th></th>
          </tr>
        </thead>
        <tbody>
          {state.rollouts.map((r) => (
            <tr key={r.id} className={isHighlighted(r.id) ? "hl" : ""}>
              <td className="mono">{r.id}</td>
              <td>{state.services.find((s) => s.id === r.serviceId)?.name}</td>
              <td>
                <InlineEdit kind="rollout" id={r.id} field="version" value={r.version} area="deploy" />
              </td>
              <td>
                <Status s={r.status} />
                {r.reason && <div className="small muted">{r.reason}</div>}
              </td>
              <td>
                {can("deploy") && (r.status === "planned" || r.status === "held") && (
                  <ActionButton
                    label="Start rollout"
                    onClick={() => call("POST", `/api/w/${ws}/rollouts/${r.id}/start`)}
                  />
                )}
                {can("deploy") && r.status !== "planned" && (
                  <ActionButton
                    className="link small"
                    label="Reset to planned"
                    onClick={() =>
                      call("PATCH", `/api/w/${ws}/entities/rollout/${r.id}`, { status: "planned" })
                    }
                  />
                )}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
      <AddButton kind="rollout" area="deploy" label="Plan rollout" />
      <h2>Inputs</h2>
      <div className="grid g2">
        <div className="card">
          <h3>Grid events</h3>
          {state.gridEvents.map((e) => (
            <div key={e.id} className="kv small">
              <div>{e.id}</div>
              <div>{e.title}</div>
              <div>Window</div>
              <div className="mono">
                {fmtTime(e.startMs)} → {fmtTime(e.endMs)}
              </div>
              <div>Active</div>
              <div>
                <InlineEdit
                  kind="grid-event"
                  id={e.id}
                  field="active"
                  value={e.active}
                  type="bool"
                  area="deploy"
                  display={
                    <Status s={e.active ? "active" : "clear"} label={e.active ? "active" : "inactive"} />
                  }
                />
              </div>
            </div>
          ))}
        </div>
        <div className="card">
          <h3>Twin plant snapshot</h3>
          {live && (
            <div className="kv small">
              <div>SoC</div>
              <div>
                <InlineEdit
                  kind="live"
                  id={live.id}
                  field="socPercent"
                  value={live.socPercent}
                  type="number"
                  unit="%"
                  src={live.sources?.socPercent}
                  area="plant"
                />
              </div>
              <div>Reserve floor</div>
              <div>
                <Num v={floor} unit="%" src="Design-of-record parameter safety.socReserveFloorPercent" />
              </div>
            </div>
          )}
        </div>
      </div>
    </>
  );
}
