import { useEffect, useState } from "react";
import { Link, useParams } from "react-router-dom";
import { call } from "../api";
import { TraceChart } from "../components/Chart";
import { ActionButton, AddButton, Crumbs, Edit, Id, Ids, PublicNote, Status, fmtTime } from "../components/ui";
import { useWs } from "../store";
import type { Trace } from "../types";
import { roleLabel } from "../roles";

export function GameDays() {
  const { state, base, isHl } = useWs();
  return (
    <>
      <h1>GameDays</h1>
      <p className="muted small">Supervised exercises. A plan needs every required sign-off before it can move to ready. A hand-entered result is unverified evidence; only a trace-bearing, confirmed result can confirm an insight.</p>
      <table>
        <thead><tr><th>ID</th><th>Title</th><th>Status</th><th>Window</th><th>Sign-offs</th><th>Result</th></tr></thead>
        <tbody>{state.gamedays.map((g) => (
          <tr key={g.id} className={isHl(g.id) ? "hl" : ""}>
            <td><Link className="mono" to={`${base}/gamedays/${g.id}`}>{g.id}</Link></td><td>{g.title}</td><td><Status s={g.status} /></td>
            <td className="small mono">{fmtTime(g.windowStartMs)}</td>
            <td className="small">{g.signoffs.length}/{g.requiredSignoffs.length}</td>
            <td>{g.result ? <ResultState g={g} /> : <span className="muted">none</span>}</td>
          </tr>
        ))}</tbody>
      </table>
      <div style={{ marginTop: 8 }}><AddButton kind="gameday" area="gamedays" label="Add GameDay plan" /></div>
    </>
  );
}

function ResultState({ g }: { g: { result?: { provenance: string; traceId?: string; confirmation?: { state: string } } } }) {
  const r = g.result!;
  if (r.provenance === "hand-entered" || !r.traceId) return <Status s="unverified" label="unverified evidence (hand-entered)" />;
  if (r.confirmation?.state === "imported-unconfirmed") return <Status s="imported-unconfirmed" label="imported, unconfirmed" />;
  return <Status s="confirmed" label="trace-bearing, confirmed" />;
}

export function TraceUpload({ gameDayId, evidence }: { gameDayId?: string; evidence?: boolean }) {
  const { ws, state } = useWs();
  const [fmt, setFmt] = useState("csv");
  const [data, setData] = useState("");
  const [cfg, setCfg] = useState("");
  const [type, setType] = useState("voltage-step-minus10");
  const [b, setB] = useState("B-2");
  const [asserts, setAsserts] = useState("");
  return (
    <div className="card" style={{ marginTop: 8 }}>
      <h3>Import a trace-bearing record</h3>
      <p className="small muted">JSON (this app's trace shape), CSV with header <code>t_ms,name [unit],…</code>, or COMTRADE 2013 ASCII (.cfg + .dat). It arrives "imported, unconfirmed".</p>
      <div className="row">
        <label>Format <select value={fmt} onChange={(e) => setFmt(e.target.value)}><option value="csv">CSV</option><option value="json">JSON</option><option value="comtrade">COMTRADE</option></select></label>
        {evidence && <>
          <label>Type <select value={type} onChange={(e) => setType(e.target.value)}>{["full-load", "no-load", "voltage-step-plus10", "voltage-step-minus10", "ride-through", "load-model", "bess-load-step"].map((t) => <option key={t}>{t}</option>)}</select></label>
          <label>Building <select value={b} onChange={(e) => setB(e.target.value)}>{state.buildings.map((x) => <option key={x.id}>{x.id}</option>)}</select></label>
          <label>Assertions <input value={asserts} onChange={(e) => setAsserts(e.target.value)} placeholder="AS-7" size={10} /></label>
        </>}
      </div>
      {fmt === "comtrade" && <textarea aria-label="COMTRADE cfg" rows={4} placeholder=".cfg contents" value={cfg} onChange={(e) => setCfg(e.target.value)} />}
      <textarea aria-label="Trace data" rows={5} placeholder={fmt === "csv" ? "t_ms,voltage_pu [pu],grid_import_mw [MW],firm_import_ref_mw [MW]\n0,1.0,69.6,69.6" : fmt === "comtrade" ? ".dat contents" : '{"id":"x","tMs":[0],"channels":{"voltage_pu":[1]},"units":{"voltage_pu":"pu"}}'} value={data} onChange={(e) => setData(e.target.value)} />
      <ActionButton label="Import trace" onClick={() => call("POST", `/api/w/${ws}/traces/import`, {
        title: evidence ? `Imported ${type} record` : "Imported GameDay recording", format: fmt, data, cfg, dat: data, category: evidence ? "commissioning" : "gameday",
        evidenceType: type, buildingId: b, gameDayId, ucaIds: [], assertionIds: asserts.split(",").map((s) => s.trim()).filter(Boolean),
      })} />
    </div>
  );
}

export function useStoredTrace(id?: string) {
  const { ws } = useWs();
  const [t, setT] = useState<Trace | null>(null);
  useEffect(() => {
    if (!id) return;
    call<Trace>("GET", `/api/w/${ws}/traces/${id}?format=decimated`).then(setT, () => setT(null));
  }, [ws, id]);
  return t;
}

export function GameDayDetail() {
  const { id } = useParams();
  const { state, derived, ws, base, persona, can } = useWs();
  const g = state.gamedays.find((x) => x.id === id);
  const tr = useStoredTrace(g?.result?.traceId);
  const [notes, setNotes] = useState("");
  const [crit, setCrit] = useState("");
  if (!g) return <p>No GameDay {id}.</p>;
  const A = "gamedays";
  const missing = g.requiredSignoffs.filter((r) => !g.signoffs.some((s) => s.role === r));
  const results = (derived.recordResults ?? []).filter((r) => r.recordId === g.id);
  const status = (s: string, extra?: object) => call("POST", `/api/w/${ws}/gamedays/${g.id}/status`, { status: s, ...extra });
  return (
    <>
      <Crumbs items={[...(g.ucaIds[0] ? [{ label: g.ucaIds[0], to: `${base}/ucas/${g.ucaIds[0]}` }] : []), { label: "GameDays", to: `${base}/gamedays` }, { label: g.id }]} />
      <h1><span className="mono">{g.id}</span> <Edit kind="gameday" id={g.id} field="title" value={g.title} area={A} /></h1>
      <Status s={g.status} />
      <div className="card kv" style={{ marginTop: 8 }}>
        <div>Scope</div><div><Edit kind="gameday" id={g.id} field="scope" value={g.scope} type="textarea" area={A} /></div>
        <div>Blast radius</div><div><Edit kind="gameday" id={g.id} field="blastRadius" value={g.blastRadius} type="textarea" area={A} /></div>
        <div>Abort criteria</div><div><Edit kind="gameday" id={g.id} field="abortCriteria" value={g.abortCriteria} type="json" area={A} display={<ul style={{ margin: 0, paddingLeft: 16 }}>{g.abortCriteria.map((c) => <li key={c}>{c}</li>)}</ul>} /></div>
        <div>Required sign-offs</div><div><Edit kind="gameday" id={g.id} field="requiredSignoffs" value={g.requiredSignoffs} type="ids" area={A} display={<span>{g.requiredSignoffs.map((r) => roleLabel[r] ?? r).join(", ")}</span>} /></div>
        <div>Sign-offs</div><div>{g.signoffs.map((s) => <div key={s.role}><Status s="confirmed" label={`${roleLabel[s.role]}: ${s.personaName}, ${fmtTime(s.atMs)}`} /></div>)}{missing.length > 0 && <div><Status s="pending" label={`missing: ${missing.map((r) => roleLabel[r]).join(", ")}`} /></div>}</div>
        <div>UCAs</div><div><Edit kind="gameday" id={g.id} field="ucaIds" value={g.ucaIds} type="ids" area={A} /></div>
        <div>Assertions</div><div><Edit kind="gameday" id={g.id} field="assertionIds" value={g.assertionIds} type="ids" area={A} /></div>
        <div>Window</div><div className="mono small">{fmtTime(g.windowStartMs)} → {fmtTime(g.windowEndMs)}</div>
      </div>
      <div className="row" style={{ marginTop: 8 }}>
        {missing.includes(persona.role) && <ActionButton label={`Sign off as ${roleLabel[persona.role]}`} onClick={() => call("POST", `/api/w/${ws}/gamedays/${g.id}/signoff`)} />}
        {can(A) && g.status === "draft" && <ActionButton primary label="Mark ready" onClick={() => status("ready")} />}
        {can(A) && g.status === "ready" && <ActionButton primary label="Start GameDay" onClick={() => status("running")} />}
      </div>
      {can(A) && g.status === "running" && (
        <div className="card" style={{ marginTop: 8 }}>
          <label>Notes <input value={notes} onChange={(e) => setNotes(e.target.value)} size={50} /></label> <PublicNote />
          <div className="row" style={{ marginTop: 6 }}>
            <ActionButton primary label="Complete (hand-entered result)" onClick={() => status("completed", { notes })} />
            <select aria-label="Abort criterion" value={crit} onChange={(e) => setCrit(e.target.value)}><option value="">Abort criterion…</option>{g.abortCriteria.map((c) => <option key={c}>{c}</option>)}</select>
            <ActionButton label="Abort" onClick={() => status("aborted", { abortCriterion: crit, notes })} />
          </div>
          <TraceUpload gameDayId={g.id} />
        </div>
      )}
      <h2>Results</h2>
      {!g.result ? <p className="muted">No results record.</p> : (
        <div className="card">
          <div className="row"><ResultState g={g} />{g.result.traceId && <Id id={g.result.traceId} />}{g.result.abortedCriterion && <span>Aborted: {g.result.abortedCriterion}</span>}</div>
          <p>{g.result.notes}</p>
          {g.result.confirmation?.state === "confirmed" && <p className="small">Confirmed by {g.result.confirmation.personaName} ({g.result.confirmation.personaRole}), {fmtTime(g.result.confirmation.atMs)}</p>}
          {g.result.confirmation?.state === "imported-unconfirmed" && <ActionButton primary label="Confirm imported result" onClick={() => call("POST", `/api/w/${ws}/records/${g.id}/confirm`)} />}
          {results.length > 0 && <div className="small">Assertions on this trace: {results.map((r) => <span key={r.assertionId} style={{ marginRight: 8 }}><Id id={r.assertionId} /> <Status s={r.verdict} /></span>)}</div>}
          {tr && <TraceChart trace={tr} channels={Object.keys(tr.channels)} />}
        </div>
      )}
      <p className="small">Linked UCAs: <Ids ids={g.ucaIds} /></p>
    </>
  );
}
