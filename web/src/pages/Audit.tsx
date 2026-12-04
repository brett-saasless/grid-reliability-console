import { useState } from "react";
import { fmtTime } from "../components/format";
import { Id } from "../components/Links";
import { useWorkspace } from "../store";
import { roleName } from "../roles";

export default function Audit() {
  const { state } = useWorkspace();
  const [filter, setFilter] = useState("");
  const gen = state.meta.generation ?? 0;
  const rows = [...state.audit].reverse().filter((a) => !filter || a.action.includes(filter));
  const actions = [...new Set(state.audit.map((a) => a.action))].sort();
  const pending = state.lossScenarios.filter((l) => l.tier?.state === "imported-unconfirmed");
  return (
    <>
      <h1>Audit trail</h1>
      <p className="muted small">
        Persona creation, role changes and switches, tier and safety-rule confirmations, imports and evidence
        confirmations, newest first, each with the acting persona's name, role and time. Persona names are
        chosen by the app, never typed. A reset to seed is logged here and keeps the trail. Personas are a
        role demo, not access control.
      </p>
      {pending.length > 0 && (
        <div className="notice">
          Imported, unconfirmed tier confirmations:{" "}
          {pending.map((l) => (
            <span key={l.id}>
              <Id id={l.id} />{" "}
            </span>
          ))}{" "}
          — a correctly-roled persona must confirm each.
        </div>
      )}
      <label>
        Action{" "}
        <select value={filter} onChange={(e) => setFilter(e.target.value)}>
          <option value="">all</option>
          {actions.map((a) => (
            <option key={a}>{a}</option>
          ))}
        </select>
      </label>
      {state.meta.auditTrimmed ? (
        <p className="small muted">
          The trail keeps the newest 5,000 entries; {state.meta.auditTrimmed} older ones were dropped.
        </p>
      ) : null}
      <table className="mt-8">
        <thead>
          <tr>
            <th className="num">#</th>
            <th>Time (UTC)</th>
            <th>Persona</th>
            <th>Role</th>
            <th>Action</th>
            <th>Target</th>
            <th>Detail</th>
          </tr>
        </thead>
        <tbody>
          {rows.map((a) => (
            <tr key={a.seq}>
              <td className="num">{a.seq}</td>
              <td className="mono small">{fmtTime(a.atMs)}</td>
              <td>{a.personaName}</td>
              <td>{roleName(a.personaRole)}</td>
              <td className="mono small">
                {a.action}
                {(a.generation ?? 0) < gen && (
                  <div className="small muted">before reset {(a.generation ?? 0) + 1}</div>
                )}
              </td>
              <td>
                {(a.generation ?? 0) === gen && /^[A-Z]+-\d+$|^v\d+$/.test(a.target) ? (
                  <Id id={a.target} />
                ) : (
                  <span className="mono small">{a.target}</span>
                )}
              </td>
              <td className="small">{a.detail}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </>
  );
}
