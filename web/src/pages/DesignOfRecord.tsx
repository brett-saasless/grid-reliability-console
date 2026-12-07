import { useState } from "react";
import { call } from "../api";
import { AddButton } from "../components/Actions";
import { fmtTime } from "../components/format";
import { InlineEdit } from "../components/InlineEdit";
import { Id } from "../components/Links";
import { Term } from "../components/Term";
import { Num } from "../components/Num";
import { RefusalBox } from "../components/Refusal";
import { Status } from "../components/Status";
import { useAction } from "../hooks/useAction";
import { useIsHighlighted, useWorkspace } from "../store";
import { roleName } from "../roles";
import { buildingMetrics, firmBackingLabel } from "../plantMetrics";
import type { ParamDef } from "../types";

function ParamRow({ d, value }: { d: ParamDef; value: number }) {
  const { ws, can } = useWorkspace();
  const area = d.kind === "safety-rule" ? "safety-rule" : "plant";
  const [edit, setEdit] = useState(false);
  const [v, setV] = useState(String(value));
  const action = useAction();
  const save = async () => {
    if (await action.run(() => call("PUT", `/api/w/${ws}/params/${d.key}`, { value: Number(v) })))
      setEdit(false);
  };
  return (
    <tr>
      <td className="mono small">{d.key}</td>
      <td>{d.label}</td>
      <td className="small">
        {d.kind === "safety-rule" ? (
          <Status s="pending" label="safety rule (controls/EE confirms)" />
        ) : (
          d.kind
        )}
      </td>
      <td className="num">
        {edit ? (
          <span className="inline-edit">
            {d.bool ? (
              <select aria-label={d.key} value={v} onChange={(e) => setV(e.target.value)}>
                <option value="1">1 (on)</option>
                <option value="0">0 (off)</option>
              </select>
            ) : (
              <input
                aria-label={d.key}
                autoFocus
                size={8}
                value={v}
                onChange={(e) => setV(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === "Enter") void save();
                  if (e.key === "Escape") setEdit(false);
                }}
              />
            )}
            <span className="unit">{d.unit}</span>
            <button className="primary" onClick={save}>
              Save
            </button>
            <button onClick={() => setEdit(false)}>Cancel</button>
          </span>
        ) : (
          <span className="inline-edit">
            <Num v={value} unit={d.unit} src={d.source} />
            {can(area) && (
              <button
                className="editbtn"
                aria-label={`Edit ${d.key}`}
                onClick={() => {
                  setV(String(value));
                  action.clear();
                  setEdit(true);
                }}
              >
                ✎
              </button>
            )}
          </span>
        )}
        <RefusalBox r={action.refusal} />
      </td>
      <td className="num small muted">
        {d.min}–{d.max}
      </td>
    </tr>
  );
}

export default function DesignOfRecord() {
  const { state, meta } = useWorkspace();
  const isHighlighted = useIsHighlighted();
  const versions = [...state.versions].reverse();
  const head = versions[0];
  if (!head) return <p>No approved design yet.</p>;
  return (
    <>
      <h1>Approved design</h1>
      <p className="muted small">
        The versioned baseline of control structure, plant parameters and parametric safety rules. Promotions
        apply an experiment's patches through the <Term id="fidelity-gate" />; direct edits are labelled "not
        twin-validated". Every new version re-runs automatically against the stored traces that validated its
        predecessor and stays validated only if it reproduces them within tolerance. The R10 hard rules sit
        outside it and cannot be changed.
      </p>
      <h2>Versions</h2>
      {versions.map((v) => (
        <div
          key={v.version}
          id={`v${v.version}`}
          className={`card mb-8 ${isHighlighted(`v${v.version}`) ? "hl" : ""}`}
        >
          <div className="row">
            <strong className="mono">v{v.version}</strong>
            {v === head && <Status s="current" label="head" />}
            <Status
              s={v.validationStatus === "unvalidated" ? "unvalidated" : "validated"}
              label={v.validationStatus}
            />
            {!v.twinValidated && <Status s="unverified" label="not twin-validated" />}
            <span className="small muted">
              {fmtTime(v.createdAtMs)} · {v.causeKind}
              {v.causeRef ? (
                <>
                  {" "}
                  from{" "}
                  {v.causeKind === "promotion" ? (
                    <Id id={v.causeRef} />
                  ) : (
                    <span className="mono">{v.causeRef}</span>
                  )}
                </>
              ) : null}
              {v.actorName ? ` · ${v.actorName} (${roleName(v.actorRole)})` : ""}
            </span>
          </div>
          <p className="small">{v.summary}</p>
          {(v.changes ?? []).length > 0 ? (
            <table className="max-w-640">
              <thead>
                <tr>
                  <th>Parameter</th>
                  <th className="num">From</th>
                  <th className="num">To</th>
                </tr>
              </thead>
              <tbody>
                {(v.changes ?? []).map((c) => {
                  const d = meta.params.find((p) => p.key === c.param);
                  return (
                    <tr key={c.param}>
                      <td className="mono small">{c.param}</td>
                      <td className="num">
                        <Num v={c.from} unit={d?.unit} />
                      </td>
                      <td className="num">
                        <Num v={c.to} unit={d?.unit} />
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          ) : (
            <p className="small muted">
              {v.version === 1
                ? "Seed version: no patches."
                : "No parameter changes (control-structure edit)."}
            </p>
          )}
          {(v.reproductions ?? []).length > 0 && (
            <table className="max-w-760 mt-6">
              <thead>
                <tr>
                  <th>Validating trace</th>
                  <th>Channel</th>
                  <th className="num">NRMSE</th>
                  <th className="num">Tolerance</th>
                  <th>Reproduced</th>
                </tr>
              </thead>
              <tbody>
                {(v.reproductions ?? []).map((r) => (
                  <tr key={r.traceId}>
                    <td>
                      <Id id={r.traceId} />
                    </td>
                    <td className="mono small">{r.channel}</td>
                    <td className="num">
                      <Num
                        v={r.nrmsePercent}
                        unit="%"
                        src="Normalised RMS error of the twin replay vs. the recorded trace"
                      />
                    </td>
                    <td className="num">
                      <Num v={r.tolerancePercent} unit="%" src="validation.reproductionTolerancePercent" />
                    </td>
                    <td>
                      <Status s={r.reproduced ? "reproduced" : "not reproduced"} />
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </div>
      ))}
      <h2>Head parameters (v{head.version})</h2>
      <p className="small muted">
        Editing a plant or design parameter creates a new version at once. Editing a parametric safety rule
        waits for a controls/EE persona to confirm it on the dashboard. Out-of-range values are refused, never
        clamped.
      </p>
      <table>
        <thead>
          <tr>
            <th>Key</th>
            <th>Parameter</th>
            <th>Kind</th>
            <th className="num">Value</th>
            <th className="num">Range</th>
          </tr>
        </thead>
        <tbody>
          {meta.params.map((d) => (
            <ParamRow key={d.key + head.version} d={d} value={head.params[d.key]} />
          ))}
        </tbody>
      </table>
      <h2>Fictional inventory</h2>
      <table>
        <thead>
          <tr>
            <th>Building</th>
            <th>Name</th>
            <th>Site</th>
            <th className="num">IT load</th>
            <th className="num">Mechanical load</th>
            <th className="num">BESS power</th>
            <th className="num">BESS duration</th>
            <th>Status</th>
            <th className="num">Utility capacity backing firm IT</th>
            <th className="num">Nameplate utilization</th>
          </tr>
        </thead>
        <tbody>
          {state.buildings.map((b) => {
            const m = buildingMetrics(b);
            return (
              <tr key={b.id}>
                <td className="mono">{b.id}</td>
                <td>
                  <InlineEdit kind="building" id={b.id} field="name" value={b.name} area="inventory" />
                </td>
                <td className="mono">{b.siteId}</td>
                {(["itLoadMW", "mechLoadMW", "bessPowerMW"] as const).map((f) => (
                  <td key={f} className="num">
                    <InlineEdit
                      kind="building"
                      id={b.id}
                      field={f}
                      value={b[f]}
                      type="number"
                      unit="MW"
                      src={b.sources?.[f]}
                      area="inventory"
                    />
                  </td>
                ))}
                <td className="num">
                  <InlineEdit
                    kind="building"
                    id={b.id}
                    field="bessDurationH"
                    value={b.bessDurationH}
                    type="number"
                    unit="h"
                    src={b.sources?.bessDurationH}
                    area="inventory"
                  />
                </td>
                <td>
                  <InlineEdit
                    kind="building"
                    id={b.id}
                    field="status"
                    value={b.status}
                    type="select"
                    options={["pre-operational", "commissioning", "lab"]}
                    area="inventory"
                  />
                </td>
                <td className="num">{firmBackingLabel(m)}</td>
                <td className="num">{m ? `${m.nameplateUtilizationPct}%` : "—"}</td>
              </tr>
            );
          })}
        </tbody>
      </table>
      <p className="small muted">
        The twin models one representative building through the design-of-record parameters above; the
        inventory is context for evidence and planning.
      </p>
      <table className="mt-8">
        <thead>
          <tr>
            <th>Site</th>
            <th>Name</th>
            <th>Utility (fictional)</th>
            <th>Status</th>
          </tr>
        </thead>
        <tbody>
          {state.sites.map((s) => (
            <tr key={s.id}>
              <td className="mono">{s.id}</td>
              <td>
                <InlineEdit kind="site" id={s.id} field="name" value={s.name} area="inventory" />
                {s.largeLoadTariff && (
                  <div className="small muted">Large-load tariff: {s.largeLoadTariff}</div>
                )}
              </td>
              <td>
                <InlineEdit kind="site" id={s.id} field="utility" value={s.utility} area="inventory" />
              </td>
              <td>
                <InlineEdit
                  kind="site"
                  id={s.id}
                  field="status"
                  value={s.status}
                  type="select"
                  options={["pre-operational", "commissioning", "lab"]}
                  area="inventory"
                />
              </td>
            </tr>
          ))}
        </tbody>
      </table>
      <table className="mt-8">
        <thead>
          <tr>
            <th>Service</th>
            <th>Name</th>
            <th>Owned</th>
            <th>Cluster</th>
            <th>Zone</th>
          </tr>
        </thead>
        <tbody>
          {state.services.map((s) => (
            <tr key={s.id}>
              <td className="mono">{s.id}</td>
              <td>
                <InlineEdit kind="service" id={s.id} field="name" value={s.name} area="inventory" />
              </td>
              <td>
                <InlineEdit
                  kind="service"
                  id={s.id}
                  field="owned"
                  value={s.owned}
                  type="bool"
                  area="inventory"
                />
              </td>
              <td>
                <InlineEdit kind="service" id={s.id} field="cluster" value={s.cluster} area="inventory" />
              </td>
              <td>{s.zone}</td>
            </tr>
          ))}
        </tbody>
      </table>
      <div className="row mt-8">
        <AddButton kind="building" area="inventory" label="Add building" />
        <AddButton kind="site" area="inventory" label="Add site" />
        <AddButton kind="service" area="inventory" label="Add service" />
      </div>
    </>
  );
}
