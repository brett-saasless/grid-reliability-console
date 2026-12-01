import { useState } from "react";
import { call } from "../api";
import { AddButton, Edit, Num, PublicNote, RefusalBox, Status, useAction } from "../components/ui";
import { useWs } from "../store";
import type { SLO } from "../types";

function CueEditor({ s }: { s: SLO }) {
  const { ws, can } = useWs();
  const [src, setSrc] = useState(s.cue);
  const [open, setOpen] = useState(false);
  const a = useAction();
  if (!open) return (
    <div>
      <pre tabIndex={0} aria-label={`CUE source of ${s.id}`} className="mono small" style={{ background: "var(--bg)", padding: 8, overflow: "auto", margin: 0 }}>{s.cue}</pre>
      {can("slos") && <button onClick={() => { setSrc(s.cue); setOpen(true); }}>Edit CUE</button>}
    </div>
  );
  return (
    <div>
      <textarea aria-label={`CUE source for ${s.id}`} rows={10} value={src} onChange={(e) => setSrc(e.target.value)} />
      <PublicNote />
      <div className="row">
        <button className="primary" disabled={a.busy} onClick={async () => { if (await a.run(() => call("PATCH", `/api/w/${ws}/entities/slo/${s.id}`, { cue: src }))) setOpen(false); }}>Save and export</button>
        <button onClick={() => setOpen(false)}>Cancel</button>
      </div>
      <RefusalBox r={a.refusal} />
    </div>
  );
}

export default function SLOs() {
  const { state, derived, ws, isHl } = useWs();
  return (
    <>
      <h1>Owned-service SLOs</h1>
      <p className="muted small">Authored in CUE and validated against <code>#SLOSpec</code> on every save. Multiwindow, multi-burn-rate alerts follow the Google SRE Workbook (14.4× over 1 h and 5 m, 6× over 6 h and 30 m, 3× over 1 d and 2 h, 1× over 3 d and 6 h). Exports: OpenSLO v1 and Prometheus rules.</p>
      {state.slos.map((s) => {
        const b = derived.budgets.find((x) => x.sloId === s.id);
        const svc = state.services.find((x) => x.id === s.serviceId);
        return (
          <div key={s.id} id={s.id} className={`card ${isHl(s.id) ? "hl" : ""}`} style={{ marginBottom: 12 }}>
            <div className="row"><span className="mono">{s.id}</span><strong>{s.name}</strong><span className="muted">{svc?.name}</span>{b && <Status s={b.state} />}</div>
            <div className="grid g2" style={{ marginTop: 8 }}>
              <div>
                <div className="kv small">
                  <div>Objective</div><div><Num v={s.objectivePercent} unit="%" src="Authored in this SLO's CUE source" /> over <Num v={s.windowDays} unit="d" /></div>
                  <div>Error budget remaining</div><div>{b && <><Num v={b.budgetRemainingPercent} unit="%" src={`1 − (30 d bad ratio ÷ allowed ${(100 - s.objectivePercent).toFixed(3)} %)`} /> <Status s={b.exhausted ? "exhausted" : b.budgetRemainingPercent < 25 ? "below target" : "ok"} label={b.exhausted ? "exhausted" : b.budgetRemainingPercent < 25 ? "nearly spent" : "healthy"} /></>}</div>
                </div>
                <h3>Burn-rate alerts</h3>
                <table>
                  <thead><tr><th>Severity</th><th>Windows</th><th className="num">Long burn</th><th className="num">Short burn</th><th className="num">Threshold</th><th>State</th></tr></thead>
                  <tbody>{b?.alerts.map((al) => (
                    <tr key={al.long}><td>{al.severity}</td><td className="mono small">{al.long} + {al.short}</td><td className="num">{al.longBurn}×</td><td className="num">{al.shortBurn}×</td><td className="num">{al.factor}×</td><td><Status s={al.firing ? (al.severity === "page" ? "page" : "ticket") : "clear"} label={al.firing ? "firing" : "not firing"} /></td></tr>
                  ))}</tbody>
                </table>
                <h3>Observed bad-event ratios</h3>
                <Edit kind="slo" id={s.id} field="observed" value={s.observed} type="json" area="slos"
                  display={<span className="small">{s.observed.map((o) => <span key={o.window} style={{ marginRight: 10 }}><span className="mono">{o.window}</span> <Num v={o.badRatio * 100} unit="%" src={o.source} digits={3} /></span>)}</span>} />
              </div>
              <div>
                <CueEditor s={s} />
                <div className="row small" style={{ marginTop: 6 }}>
                  <a href={`/api/w/${ws}/slos/${s.id}/openslo`}>Download OpenSLO v1</a>
                  <a href={`/api/w/${ws}/slos/${s.id}/prometheus`}>Download Prometheus rules</a>
                </div>
              </div>
            </div>
          </div>
        );
      })}
      <AddButton kind="slo" area="slos" label="Add SLO" />
    </>
  );
}
