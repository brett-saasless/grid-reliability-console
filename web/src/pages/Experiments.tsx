import { useEffect, useState } from "react";
import { Link, useParams } from "react-router-dom";
import { call } from "../api";
import { TraceChart, drMarkers } from "../components/Chart";
import { ActionButton, AddButton, Crumbs, DeleteButton, Edit, Id, Ids, Num, RefusalBox, Status, StaleFlag, fmtDuration, fmtTime, useAction } from "../components/ui";
import { useWs } from "../store";
import type { ExpResult, Experiment, Trace } from "../types";

export function Experiments() {
  const { state, base, isHl } = useWs();
  return (
    <>
      <h1>Experiments</h1>
      <p className="muted small">Chaos-twin record in four steps (van Erp et al. 2026): hypothesis and baseline → run in the twin → blast radius and design change → insight promoted to the design of record.</p>
      <table>
        <thead><tr><th>ID</th><th>Title</th><th>UCAs</th><th>Stage</th><th>Assertions on last run</th><th className="num">Runs</th><th>Model</th></tr></thead>
        <tbody>
          {state.experiments.map((e) => (
            <tr key={e.id} className={isHl(e.id) ? "hl" : ""}>
              <td><Link className="mono" to={`${base}/experiments/${e.id}`}>{e.id}</Link></td>
              <td>{e.title} <StaleFlag id={e.id} /></td>
              <td><Ids ids={e.ucaIds} /></td>
              <td><Status s={e.stage} /></td>
              <td>{e.result ? e.result.assertions.map((a) => <span key={a.assertionId} style={{ marginRight: 8 }}><span className="mono small">{a.assertionId}</span> <Status s={a.verdict} /></span>) : <span className="muted">not run</span>}</td>
              <td className="num">{e.result?.runs ?? "—"}</td>
              <td className="mono small">{e.result ? `v${e.result.modelVersion} · ${e.result.validationStatus}` : "—"}</td>
            </tr>
          ))}
        </tbody>
      </table>
      <div style={{ marginTop: 8 }}><AddButton kind="experiment" area="experiments" label="Add experiment" /></div>
    </>
  );
}

const chartChannels = (e: Experiment, state: ReturnType<typeof useWs>["state"]) => {
  const sig = new Set<string>(["dr_active"]);
  e.assertionIds.forEach((id) => {
    const a = state.assertions.find((x) => x.id === id);
    if (!a) return;
    sig.add(a.trigger.signal);
    sig.add(a.response.signal);
    if (a.response.signalRef) sig.add(a.response.signalRef);
  });
  if ([...sig].some((s) => s.startsWith("soc"))) sig.add("soc_telemetry_percent");
  return [...sig];
};

// focusOf frames a run on what matters: the injected fault and the moment an
// assertion failed, with some context either side. Without either, the whole
// run is shown.
function focusOf(e: Experiment, r: ExpResult | undefined, state: ReturnType<typeof useWs>["state"], t: Trace | null) {
  const bands = e.faultIds.map((id) => state.faults.find((f) => f.id === id)).filter((f) => f && f.params.atS !== undefined).map((f) => ({
    fromMs: f!.params.atS * 1000, toMs: f!.params.atS * 1000 + (f!.params.durationMs ?? 0), label: `fault ${f!.id}`,
  }));
  const violations = (r?.assertions ?? []).filter((a) => a.verdict === "fail" && a.firstViolationMs !== undefined).map((a) => ({ atMs: a.firstViolationMs!, label: `${a.assertionId} violated` }));
  const pts = [...bands.flatMap((b) => [b.fromMs, b.toMs]), ...violations.map((v) => v.atMs)];
  if (!t || pts.length === 0) return { bands, violations, from: undefined, to: undefined };
  const lo = Math.min(...pts), hi = Math.max(...pts);
  const pad = Math.max(5_000, (hi - lo) * 0.4);
  const first = t.tMs[0] ?? 0, last = t.tMs[t.tMs.length - 1] ?? hi;
  return { bands, violations, from: Math.max(first, lo - pad), to: Math.min(last, hi + pad) };
}

function FocusedChart({ e, r, trace, compare, chans, caption }: { e: Experiment; r?: ExpResult; trace: Trace; compare: Trace; chans: string[]; caption: string }) {
  const { state } = useWs();
  const [whole, setWhole] = useState(false);
  const f = focusOf(e, r, state, trace);
  const zoomed = !whole && f.from !== undefined;
  return (
    <>
      <div className="row small" style={{ justifyContent: "space-between" }}>
        <span className="muted">{caption}{zoomed ? ` · showing ${fmtDuration((f.to ?? 0) - (f.from ?? 0))} around the fault` : " · whole run"}</span>
        {f.from !== undefined && <button className="link small" onClick={() => setWhole(!whole)}>{whole ? "Zoom to the fault" : "Show the whole run"}</button>}
      </div>
      <TraceChart trace={trace} compare={compare} channels={chans} markers={drMarkers(trace)} bands={f.bands} violations={f.violations}
        xFrom={zoomed ? f.from : undefined} xTo={zoomed ? f.to : undefined} />
      {f.violations.length > 0 && <p className="small" style={{ marginTop: 4 }}>{f.violations.map((v) => v.label).join("; ")}: the red line marks the first moment the response missed its bound. For a fault run, that confirms the hypothesis.</p>}
    </>
  );
}

function useTrace(ws: string, id: string, which: string, key: string | number | undefined) {
  const [t, setT] = useState<Trace | null>(null);
  const [err, setErr] = useState<string | null>(null);
  useEffect(() => {
    if (key === undefined) return;
    setT(null);
    call<Trace>("GET", `/api/w/${ws}/experiments/${id}/trace?which=${which}`).then(setT, (e) => setErr(e.message));
  }, [ws, id, which, key]);
  return { t, err };
}

function ResultTable({ r, label }: { r: ExpResult; label: string }) {
  return (
    <div className="card">
      <h3>{label}</h3>
      <div className="small muted">Ran {fmtTime(r.ranAtMs)} on <Id id={`v${r.modelVersion}`} /> ({r.validationStatus}) · {r.runs} run(s) · {r.status}</div>
      <table style={{ marginTop: 6 }}>
        <thead><tr><th>Assertion</th><th>Verdict</th><th className="num">Pass</th><th className="num">Fail</th><th className="num">Not triggered</th><th className="num">Inconclusive</th></tr></thead>
        <tbody>{r.assertions.map((a) => (
          <tr key={a.assertionId}><td><Id id={a.assertionId} /></td><td><Status s={a.verdict} /></td><td className="num">{a.pass}</td><td className="num">{a.fail}</td><td className="num">{a.notTriggered}</td><td className="num">{a.inconclusive}</td></tr>
        ))}</tbody>
      </table>
      <div className="kv small" style={{ marginTop: 8 }}>
        <div>Min true SoC</div><div><Num v={r.metrics.minSoCPercent} unit="%" src="Worst case across runs, from the twin" /></div>
        <div>Max grid import during DR</div><div><Num v={r.metrics.maxGridImportDuringDRMW} unit="MW" src="After the 60 s curtailment bound, worst run" /></div>
        <div>Post-window discharge</div><div><Num v={r.metrics.postWindowDischargeMWh} unit="MWh" src="BESS energy discharged > 2 s after the DR window, worst run" /></div>
        <div>Max cell temperature</div><div><Num v={r.metrics.maxCellTempC} unit="°C" src="Lumped thermal model, worst run" /></div>
        <div>Max restore after clearance</div><div><Num v={r.metrics.maxRestoreAfterClearMs} unit="ms" src="Time to ≥ 90 % pre-dip import after a dip clears" /></div>
        <div>Worst run</div><div className="mono">#{r.worstRun}</div>
      </div>
    </div>
  );
}

function Patches({ e }: { e: Experiment }) {
  const { meta, ws, can } = useWs();
  const [param, setParam] = useState(meta.params[0].key);
  const [value, setValue] = useState("");
  const a = useAction();
  const save = (patches: { param: string; value: number }[]) => a.run(() => call("PATCH", `/api/w/${ws}/entities/experiment/${e.id}`, { patches }));
  const def = meta.params.find((p) => p.key === param)!;
  return (
    <div>
      <table>
        <thead><tr><th>Parameter</th><th className="num">Working copy</th><th>Kind</th><th></th></tr></thead>
        <tbody>
          {e.patches.length === 0 && <tr><td colSpan={4} className="muted">No design change yet.</td></tr>}
          {e.patches.map((p, i) => {
            const d = meta.params.find((x) => x.key === p.param);
            return (
              <tr key={i}><td className="mono">{p.param}</td><td className="num"><Num v={p.value} unit={d?.unit} /></td><td className="small">{d?.kind}</td>
                <td>{can("experiments") && e.stage !== "promoted" && <button className="link small" onClick={() => save(e.patches.filter((_, j) => j !== i))}>Remove</button>}</td></tr>
            );
          })}
        </tbody>
      </table>
      {can("experiments") && e.stage !== "promoted" && (
        <div className="row" style={{ marginTop: 6 }}>
          <label>Parameter <select value={param} onChange={(x) => setParam(x.target.value)}>{meta.params.map((p) => <option key={p.key} value={p.key}>{p.key}</option>)}</select></label>
          <label>Value <input size={8} value={value} onChange={(x) => setValue(x.target.value)} /></label>
          <span className="unit">{def.unit} (range {def.min}–{def.max})</span>
          <button onClick={() => save([...e.patches.filter((p) => p.param !== param), { param, value: Number(value) }])}>Add patch</button>
        </div>
      )}
      <RefusalBox r={a.refusal} onClose={a.clear} />
    </div>
  );
}

export function ExperimentDetail() {
  const { id } = useParams();
  const { state, derived, ws, base, can, isHl } = useWs();
  const e = state.experiments.find((x) => x.id === id);
  const res = useTrace(ws, id!, "result", e?.result?.ranAtMs);
  const baseT = useTrace(ws, id!, "baseline", e?.result?.ranAtMs);
  const des = useTrace(ws, id!, "design", e?.designResult?.ranAtMs);
  if (!e) return <p>No experiment {id}.</p>;
  const head = state.versions[state.versions.length - 1];
  const chans = chartChannels(e, state);
  const records = [...state.evidence.filter((r) => r.traceId).map((r) => r.id), ...state.gamedays.filter((g) => g.result).map((g) => g.id)];
  const A = "experiments";
  const firstUCA = e.ucaIds[0];
  return (
    <>
      <Crumbs items={[...(firstUCA ? [{ label: firstUCA, to: `${base}/ucas/${firstUCA}` }] : []), { label: "Experiments", to: `${base}/experiments` }, { label: e.id }]} />
      <h1><span className="mono">{e.id}</span> <Edit kind="experiment" id={e.id} field="title" value={e.title} area={A} /></h1>
      <div className="row"><Status s={e.stage} /><StaleFlag id={e.id} />{e.stage === "promoted" && <span className="small">Promoted as <Id id={`v${e.promotedVersion}`} />, gate: {e.promotionGate}</span>}</div>
      {derived.stale[e.id] && <div className="notice">Stale: {derived.stale[e.id].join("; ")}. Re-run it, or press Re-analyse.</div>}

      <h2>1 · Hypothesis and baseline</h2>
      <div className="card kv">
        <div>Hypothesis</div><div><Edit kind="experiment" id={e.id} field="hypothesis" value={e.hypothesis} type="textarea" area={A} /></div>
        <div>Baseline</div><div><Edit kind="experiment" id={e.id} field="baseline" value={e.baseline} type="textarea" area={A} /></div>
        <div>UCAs</div><div><Edit kind="experiment" id={e.id} field="ucaIds" value={e.ucaIds} type="ids" area={A} /></div>
        <div>Loss scenarios</div><div><Edit kind="experiment" id={e.id} field="lossScenarioIds" value={e.lossScenarioIds} type="ids" area={A} /></div>
        <div>Faults</div><div><Edit kind="experiment" id={e.id} field="faultIds" value={e.faultIds} type="ids" area={A} /></div>
        <div>Assertions</div><div><Edit kind="experiment" id={e.id} field="assertionIds" value={e.assertionIds} type="ids" area={A} /></div>
        <div>Operating context</div><div><Edit kind="experiment" id={e.id} field="scenario" value={e.scenario} type="json" area={A}
          display={<span>DR at <Num v={e.scenario.drStartS} unit="s" />, lasting <Num v={e.scenario.drDurationS} unit="s" />; horizon <Num v={e.scenario.horizonS} unit="s" /></span>} /></div>
        <div>Sweep</div><div><Edit kind="experiment" id={e.id} field="sweep" value={e.sweep ?? null} type="json" area={A}
          display={e.sweep ? <span><Num v={e.sweep.runs} unit="runs" />, seed <span className="mono">{e.sweep.seed}</span>; {e.sweep.ranges.map((r) => <span key={r.target} className="mono small"> {r.target} ∈ [{r.min}, {r.max}]</span>)}</span> : <span className="muted">single nominal run</span>} /></div>
      </div>

      <h2>2 · Run in the twin</h2>
      <p className="small muted">Runs on head v{head.version} ({head.validationStatus}). Virtual clock at 1 ms resolution near disturbances; the same seed gives the same trace. Jobs queue with visible progress in the top bar.</p>
      {can(A) && <ActionButton primary label="Run in twin" onClick={() => call("POST", `/api/w/${ws}/experiments/${e.id}/run`, { patched: false })} />}
      {e.result ? (
        <>
          <ResultTable r={e.result} label="Fault run" />
          <div className="card" style={{ marginTop: 8 }}>
            <h3>Worst run vs. no-fault baseline</h3>
            {res.t && baseT.t ? <FocusedChart e={e} r={e.result} trace={res.t} compare={baseT.t} chans={chans} caption="Solid: fault run · dashed: no-fault baseline" /> : <p className="muted" role="status">{res.err ?? "Regenerating trace from the twin…"}</p>}
          </div>
        </>
      ) : <div className="notice">Not run yet. Coverage counts the link; hazard assertions need a run.</div>}

      <h2>3 · Blast radius and design change</h2>
      <div className="card">
        <Edit kind="experiment" id={e.id} field="blastRadius" value={e.blastRadius} type="textarea" area={A} display={<p>{e.blastRadius || <span className="muted">No analysis written yet.</span>}</p>} />
        <h3>Patches on the working copy (head v{e.startedOnVersion} + patches)</h3>
        <Patches e={e} />
        {can(A) && e.patches.length > 0 && e.stage !== "promoted" && <div style={{ marginTop: 8 }}><ActionButton label="Run design change in twin" onClick={() => call("POST", `/api/w/${ws}/experiments/${e.id}/run`, { patched: true })} /></div>}
      </div>
      {e.designResult && (
        <>
          <ResultTable r={e.designResult} label="Design-change run" />
          <div className="card" style={{ marginTop: 8 }}>
            <h3>Design change (solid) vs. fault run (dashed)</h3>
            {des.t && res.t ? <FocusedChart e={e} r={e.designResult} trace={des.t} compare={res.t} chans={chans} caption="Solid: design change · dashed: fault run" /> : <p className="muted" role="status">{des.err ?? "Regenerating trace…"}</p>}
          </div>
        </>
      )}

      <h2>4 · Promote the insight to the design of record</h2>
      <div className={`card ${isHl(e.id) ? "hl" : ""}`}>
        <p className="small">Promotion gate: the head model must be validated against a trace-bearing record, or a confirmed, trace-bearing GameDay or commissioning record must confirm the insight. Hand-entered results never count. If the head moved since this experiment ran, re-run on current head; there is no merge.</p>
        <div className="kv small">
          <div>Head</div><div><Id id={`v${head.version}`} /> <Status s={head.validationStatus === "unvalidated" ? "unvalidated" : "validated"} label={head.validationStatus} /></div>
          <div>Experiment started on</div><div className="mono">v{e.startedOnVersion}</div>
          <div>Confirming record</div><div><Edit kind="experiment" id={e.id} field="confirmingRecordId" value={e.confirmingRecordId ?? ""} type="select" options={["", ...records]} area={A} display={e.confirmingRecordId ? <Id id={e.confirmingRecordId} /> : <span className="muted">none</span>} /></div>
        </div>
        {can(A) && e.stage !== "promoted" && <div style={{ marginTop: 8 }}><ActionButton primary label="Promote insight" onClick={() => call("POST", `/api/w/${ws}/experiments/${e.id}/promote`)} /></div>}
      </div>
      {e.result && <p className="small" style={{ marginTop: 12 }}>Evidence chain: <Link to={`${base}/design-of-record#v${e.result.modelVersion}`}>model v{e.result.modelVersion} and its validating traces</Link></p>}
      <div style={{ marginTop: 16 }}><DeleteButton kind="experiment" id={e.id} area={A} /></div>
    </>
  );
}
