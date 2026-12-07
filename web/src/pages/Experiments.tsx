import { useContext, useEffect, useRef, useState } from "react";
import { ownFixNote } from "../ownFixRun";
import { Link, useParams } from "react-router-dom";
import { call, errorMessage } from "../api";
import { TraceChart, drMarkers } from "../components/Chart";
import { ActionButton, AddButton, DeleteButton } from "../components/Actions";
import { fmtDuration, fmtTime } from "../components/format";
import { InlineEdit } from "../components/InlineEdit";
import { Crumbs, Id, Ids } from "../components/Links";
import { Term } from "../components/Term";
import { Num } from "../components/Num";
import { RefusalBox } from "../components/Refusal";
import { Status, StaleFlag } from "../components/Status";
import { useAction } from "../hooks/useAction";
import { useIsHighlighted, useWorkspace } from "../store";
import { headVersion } from "../selectors";
import type { ExpResult, Experiment, State, Trace } from "../types";
import { FULL_REQUEST_LINE, SRE_GUIDE_PAYOFF } from "../copy";
import { GuideContext } from "../guideContext";

export function Experiments() {
  const { state, base } = useWorkspace();
  const isHighlighted = useIsHighlighted();
  return (
    <>
      <h1>Experiments</h1>
      <p className="muted small">
        Experiment record in four steps (van Erp et al. 2026): hypothesis and baseline → run in the{" "}
        <Term id="twin" /> → blast radius and design change → insight promoted to the{" "}
        <Term id="design-of-record" />.
      </p>
      <table>
        <thead>
          <tr>
            <th>ID</th>
            <th>Title</th>
            <th>Unsafe actions</th>
            <th>Stage</th>
            <th>Assertions on last run</th>
            <th className="num">Runs</th>
            <th>Model</th>
          </tr>
        </thead>
        <tbody>
          {state.experiments.map((e) => (
            <tr key={e.id} className={isHighlighted(e.id) ? "hl" : ""}>
              <td>
                <Link className="mono" to={`${base}/experiments/${e.id}`}>
                  {e.id}
                </Link>
              </td>
              <td>
                {e.title} <StaleFlag id={e.id} />
              </td>
              <td>
                <Ids ids={e.ucaIds} />
              </td>
              <td>
                <Status s={e.stage} />
              </td>
              <td>
                {e.result ? (
                  e.result.assertions.map((a) => (
                    <span key={a.assertionId} className="mr-8">
                      <span className="mono small">{a.assertionId}</span> <Status s={a.verdict} />
                    </span>
                  ))
                ) : (
                  <span className="muted">not run</span>
                )}
              </td>
              <td className="num">{e.result?.runs ?? "—"}</td>
              <td className="mono small">
                {e.result ? `v${e.result.modelVersion} · ${e.result.validationStatus}` : "—"}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
      <div className="mt-8">
        <AddButton kind="experiment" area="experiments" label="Add experiment" />
      </div>
    </>
  );
}

const chartChannels = (e: Experiment, state: State) => {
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
// At least this much context is shown either side of the points of interest.
const MIN_FOCUS_PAD_MS = 5_000;
const FOCUS_PAD_SHARE = 0.4;

function focusOf(e: Experiment, r: ExpResult | undefined, state: State, t: Trace | null) {
  const bands = e.faultIds.flatMap((id) => {
    const f = state.faults.find((x) => x.id === id);
    const atS = f?.params.atS;
    if (!f || atS === undefined) return [];
    return [{ fromMs: atS * 1000, toMs: atS * 1000 + (f.params.durationMs ?? 0), label: `fault ${f.id}` }];
  });
  const violations = (r?.assertions ?? []).flatMap((a) =>
    a.verdict === "fail" && a.firstViolationMs !== undefined
      ? [{ atMs: a.firstViolationMs, label: `${a.assertionId} violated` }]
      : [],
  );
  const pts = [...bands.flatMap((b) => [b.fromMs, b.toMs]), ...violations.map((v) => v.atMs)];
  if (!t || pts.length === 0) return { bands, violations, from: undefined, to: undefined };
  const lo = Math.min(...pts),
    hi = Math.max(...pts);
  const pad = Math.max(MIN_FOCUS_PAD_MS, (hi - lo) * FOCUS_PAD_SHARE);
  const first = t.tMs[0] ?? 0,
    last = t.tMs[t.tMs.length - 1] ?? hi;
  return { bands, violations, from: Math.max(first, lo - pad), to: Math.min(last, hi + pad) };
}

function FocusedChart({
  e,
  r,
  trace,
  compare,
  chans,
  caption,
}: {
  e: Experiment;
  r?: ExpResult;
  trace: Trace;
  compare: Trace;
  chans: string[];
  caption: string;
}) {
  const { state } = useWorkspace();
  const [whole, setWhole] = useState(false);
  const f = focusOf(e, r, state, trace);
  const zoomed = !whole && f.from !== undefined;
  return (
    <>
      <div className="row small between">
        <span className="muted">
          {caption}
          {zoomed
            ? ` · showing ${fmtDuration((f.to ?? 0) - (f.from ?? 0))} around the fault`
            : " · whole run"}
        </span>
        {f.from !== undefined && (
          <button className="link small" onClick={() => setWhole(!whole)}>
            {whole ? "Zoom to the fault" : "Show the whole run"}
          </button>
        )}
      </div>
      <TraceChart
        trace={trace}
        compare={compare}
        channels={chans}
        markers={drMarkers(trace)}
        bands={f.bands}
        violations={f.violations}
        xFrom={zoomed ? f.from : undefined}
        xTo={zoomed ? f.to : undefined}
      />
      {f.violations.length > 0 && (
        <p className="small mt-4">
          {f.violations.map((v) => v.label).join("; ")}: the red line marks the first moment the response
          missed its bound. For a fault run, that confirms the hypothesis.
        </p>
      )}
    </>
  );
}

// useTrace loads one of an experiment's traces. key changes when the run
// does; a result is kept only for the request that is still current.
function useTrace(ws: string, id: string, which: string, key: string | number | undefined) {
  const url = `/api/w/${ws}/experiments/${id}/trace?which=${which}`;
  const request = key === undefined ? null : `${url} ${key}`;
  const [loaded, setLoaded] = useState<{ request: string; t: Trace | null; err: string | null } | null>(null);
  useEffect(() => {
    if (!request) return;
    const ctl = new AbortController();
    call<Trace>("GET", url, undefined, ctl.signal).then(
      (t) => setLoaded({ request, t, err: null }),
      (e: unknown) => {
        if (!ctl.signal.aborted) setLoaded({ request, t: null, err: errorMessage(e) });
      },
    );
    return () => ctl.abort();
  }, [url, request]);
  const current = loaded?.request === request ? loaded : null;
  return { t: current?.t ?? null, err: current?.err ?? null };
}

function ResultTable({ r, label }: { r: ExpResult; label: string }) {
  return (
    <div className="card">
      <h3>{label}</h3>
      <div className="small muted">
        Ran {fmtTime(r.ranAtMs)} on <Id id={`v${r.modelVersion}`} /> ({r.validationStatus}) · {r.runs} run(s)
        · {r.status}
      </div>
      <table className="mt-6">
        <thead>
          <tr>
            <th>Assertion</th>
            <th>Verdict</th>
            <th className="num">Pass</th>
            <th className="num">Fail</th>
            <th className="num">Not triggered</th>
            <th className="num">Inconclusive</th>
          </tr>
        </thead>
        <tbody>
          {r.assertions.map((a) => (
            <tr key={a.assertionId}>
              <td>
                <Id id={a.assertionId} />
              </td>
              <td>
                <Status s={a.verdict} />
              </td>
              <td className="num">{a.pass}</td>
              <td className="num">{a.fail}</td>
              <td className="num">{a.notTriggered}</td>
              <td className="num">{a.inconclusive}</td>
            </tr>
          ))}
        </tbody>
      </table>
      <div className="kv small mt-8">
        <div>Min true SoC</div>
        <div>
          <Num v={r.metrics.minSoCPercent} unit="%" src="Worst case across runs, from the twin" />
        </div>
        <div>Max grid import during a flexibility request</div>
        <div>
          <Num
            v={r.metrics.maxGridImportDuringDRMW}
            unit="MW"
            src="After the 60 s curtailment bound, worst run"
          />
        </div>
        <div>Post-window discharge</div>
        <div>
          <Num
            v={r.metrics.postWindowDischargeMWh}
            unit="MWh"
            src="BESS energy discharged > 2 s after the request window, worst run"
          />
        </div>
        <div>Max cell temperature</div>
        <div>
          <Num v={r.metrics.maxCellTempC} unit="°C" src="Lumped thermal model, worst run" />
        </div>
        <div>Max restore after clearance</div>
        <div>
          <Num
            v={r.metrics.maxRestoreAfterClearMs}
            unit="ms"
            src="Time to ≥ 90 % pre-dip import after a dip clears"
          />
        </div>
        <div>Worst run</div>
        <div className="mono">#{r.worstRun}</div>
      </div>
    </div>
  );
}

function Patches({ e }: { e: Experiment }) {
  const { meta, ws, can } = useWorkspace();
  const [param, setParam] = useState(meta.params[0]?.key ?? "");
  const [value, setValue] = useState("");
  const action = useAction();
  const save = (patches: { param: string; value: number }[]) =>
    action.run(() => call("PATCH", `/api/w/${ws}/entities/experiment/${e.id}`, { patches }));
  const def = meta.params.find((p) => p.key === param);
  return (
    <div>
      <table>
        <thead>
          <tr>
            <th>Parameter</th>
            <th className="num">Working copy</th>
            <th>Kind</th>
            <th></th>
          </tr>
        </thead>
        <tbody>
          {e.patches.length === 0 && (
            <tr>
              <td colSpan={4} className="muted">
                No design change yet.
              </td>
            </tr>
          )}
          {e.patches.map((p, i) => {
            const d = meta.params.find((x) => x.key === p.param);
            return (
              <tr key={i}>
                <td className="mono">{p.param}</td>
                <td className="num">
                  <Num v={p.value} unit={d?.unit} />
                </td>
                <td className="small">{d?.kind}</td>
                <td>
                  {can("experiments") && e.stage !== "promoted" && (
                    <button className="link small" onClick={() => save(e.patches.filter((_, j) => j !== i))}>
                      Remove
                    </button>
                  )}
                </td>
              </tr>
            );
          })}
        </tbody>
      </table>
      {can("experiments") && e.stage !== "promoted" && (
        <div className="row mt-6">
          <label>
            Parameter{" "}
            <select value={param} onChange={(x) => setParam(x.target.value)}>
              {meta.params.map((p) => (
                <option key={p.key} value={p.key}>
                  {p.key}
                </option>
              ))}
            </select>
          </label>
          <label>
            Value <input size={8} value={value} onChange={(x) => setValue(x.target.value)} />
          </label>
          {def && (
            <span className="unit">
              {def.unit} (range {def.min}–{def.max})
            </span>
          )}
          <button
            onClick={() =>
              save([...e.patches.filter((p) => p.param !== param), { param, value: Number(value) }])
            }
          >
            Add patch
          </button>
        </div>
      )}
      <RefusalBox r={action.refusal} onClose={action.clear} />
    </div>
  );
}

export function ExperimentDetail() {
  const { id } = useParams();
  const { state, derived, ws, base, can } = useWorkspace();
  const isHighlighted = useIsHighlighted();
  const e = state.experiments.find((x) => x.id === id);
  const res = useTrace(ws, id ?? "", "result", e?.result?.ranAtMs);
  const baseT = useTrace(ws, id ?? "", "baseline", e?.result?.ranAtMs);
  const des = useTrace(ws, id ?? "", "design", e?.designResult?.ranAtMs);
  const head = headVersion(state);
  const guide = useContext(GuideContext);
  const resultRef = useRef<HTMLParagraphElement>(null);
  const wasPromoted = useRef(e?.stage === "promoted");
  const promoted = e?.stage === "promoted";
  useEffect(() => {
    if (promoted && !wasPromoted.current) {
      wasPromoted.current = true;
      resultRef.current?.focus();
    }
  }, [promoted]);
  if (!e || !head) return <p>No experiment {id}.</p>;
  const chans = chartChannels(e, state);
  const records = [
    ...state.evidence.filter((r) => r.traceId).map((r) => r.id),
    ...state.gamedays.filter((g) => g.result).map((g) => g.id),
  ];
  const AREA = "experiments";
  const firstUCA = e.ucaIds[0];
  return (
    <>
      <Crumbs
        label="Chain"
        items={[
          ...(firstUCA ? [{ label: firstUCA, to: `${base}/ucas/${firstUCA}` }] : []),
          { label: "Experiments", to: `${base}/experiments` },
          { label: e.id },
        ]}
      />
      <h1>
        <span className="mono">{e.id}</span>{" "}
        <InlineEdit kind="experiment" id={e.id} field="title" value={e.title} area={AREA} />
      </h1>
      <div className="row">
        <Status s={e.stage} />
        <StaleFlag id={e.id} />
        {e.stage === "promoted" && (
          <span className="small">
            Promoted as <Id id={`v${e.promotedVersion}`} />, gate: {e.promotionGate}
          </span>
        )}
      </div>
      {derived.stale[e.id] && (
        <div className="notice">Stale: {derived.stale[e.id].join("; ")}. Re-run it, or press Re-analyse.</div>
      )}

      <h2>1 · Hypothesis and baseline</h2>
      <div className="card kv">
        <div>Hypothesis</div>
        <div>
          <InlineEdit
            kind="experiment"
            id={e.id}
            field="hypothesis"
            value={e.hypothesis}
            type="textarea"
            area={AREA}
          />
        </div>
        <div>Baseline</div>
        <div>
          <InlineEdit
            kind="experiment"
            id={e.id}
            field="baseline"
            value={e.baseline}
            type="textarea"
            area={AREA}
          />
        </div>
        <div>Unsafe actions</div>
        <div>
          <InlineEdit kind="experiment" id={e.id} field="ucaIds" value={e.ucaIds} type="ids" area={AREA} />
        </div>
        <div>Failure scenarios</div>
        <div>
          <InlineEdit
            kind="experiment"
            id={e.id}
            field="lossScenarioIds"
            value={e.lossScenarioIds}
            type="ids"
            area={AREA}
          />
        </div>
        <div>Faults</div>
        <div>
          <InlineEdit
            kind="experiment"
            id={e.id}
            field="faultIds"
            value={e.faultIds}
            type="ids"
            area={AREA}
          />
        </div>
        <div>Assertions</div>
        <div>
          <InlineEdit
            kind="experiment"
            id={e.id}
            field="assertionIds"
            value={e.assertionIds}
            type="ids"
            area={AREA}
          />
        </div>
        <div>Operating context</div>
        <div>
          <InlineEdit
            kind="experiment"
            id={e.id}
            field="scenario"
            value={e.scenario}
            type="json"
            area={AREA}
            display={
              <span>
                Request at <Num v={e.scenario.drStartS} unit="s" />, lasting{" "}
                <Num v={e.scenario.drDurationS} unit="s" />; horizon <Num v={e.scenario.horizonS} unit="s" />
              </span>
            }
          />
        </div>
        <div>Sweep</div>
        <div>
          <InlineEdit
            kind="experiment"
            id={e.id}
            field="sweep"
            value={e.sweep ?? null}
            type="json"
            area={AREA}
            display={
              e.sweep ? (
                <span>
                  <Num v={e.sweep.runs} unit="runs" />, seed <span className="mono">{e.sweep.seed}</span>;{" "}
                  {e.sweep.ranges.map((r) => (
                    <span key={r.target} className="mono small">
                      {" "}
                      {r.target} ∈ [{r.min}, {r.max}]
                    </span>
                  ))}
                </span>
              ) : (
                <span className="muted">single nominal run</span>
              )
            }
          />
        </div>
      </div>

      <h2>2 · Run in the twin</h2>
      <p className="small muted">
        Runs on head v{head.version} ({head.validationStatus}). Virtual clock at 1 ms resolution near
        disturbances; the same seed gives the same trace. Jobs queue with visible progress in the top bar.
      </p>
      <p className="small muted">{FULL_REQUEST_LINE}</p>
      {can(AREA) && (
        <ActionButton
          primary
          label="Run in twin"
          onClick={() => call("POST", `/api/w/${ws}/experiments/${e.id}/run`, { patched: false })}
        />
      )}
      {e.result ? (
        <>
          <ResultTable r={e.result} label="Fault run" />
          {ownFixNote(e) && (
            <p className="notice" data-testid="own-fix-run">
              {ownFixNote(e)}
            </p>
          )}
          <div className="card mt-8">
            <h3>Worst run vs. no-fault baseline</h3>
            {res.t && baseT.t ? (
              <FocusedChart
                e={e}
                r={e.result}
                trace={res.t}
                compare={baseT.t}
                chans={chans}
                caption="Solid: fault run · dashed: no-fault baseline"
              />
            ) : (
              <p className="muted" role="status">
                {res.err ?? "Regenerating trace from the twin…"}
              </p>
            )}
          </div>
        </>
      ) : (
        <div className="notice">Not run yet. Coverage counts the link; hazard assertions need a run.</div>
      )}

      <h2>3 · Blast radius and design change</h2>
      <div className="card">
        <InlineEdit
          kind="experiment"
          id={e.id}
          field="blastRadius"
          value={e.blastRadius}
          type="textarea"
          area={AREA}
          display={<p>{e.blastRadius || <span className="muted">No analysis written yet.</span>}</p>}
        />
        <h3>Patches on the working copy (head v{e.startedOnVersion} + patches)</h3>
        <Patches e={e} />
        {can(AREA) && e.patches.length > 0 && e.stage !== "promoted" && (
          <div className="mt-8">
            <ActionButton
              label="Run design change in twin"
              onClick={() => call("POST", `/api/w/${ws}/experiments/${e.id}/run`, { patched: true })}
            />
          </div>
        )}
      </div>
      {e.designResult && (
        <>
          <ResultTable r={e.designResult} label="Design-change run" />
          <div className="card mt-8">
            <h3>Design change (solid) vs. fault run (dashed)</h3>
            {des.t && res.t ? (
              <FocusedChart
                e={e}
                r={e.designResult}
                trace={des.t}
                compare={res.t}
                chans={chans}
                caption="Solid: design change · dashed: fault run"
              />
            ) : (
              <p className="muted" role="status">
                {des.err ?? "Regenerating trace…"}
              </p>
            )}
          </div>
        </>
      )}

      <h2 id="promote">4 · Promote the insight to the approved design</h2>
      <div className={`card ${isHighlighted(e.id) ? "hl" : ""}`}>
        <p className="small">
          Evidence check: the head model must be validated against a trace-bearing record, or a confirmed,
          trace-bearing supervised drill or commissioning record must confirm the insight. Hand-entered
          results never count. If the head moved since this experiment ran, re-run on current head; there is
          no merge.
        </p>
        <div className="kv small">
          <div>Head</div>
          <div>
            <Id id={`v${head.version}`} />{" "}
            <Status
              s={head.validationStatus === "unvalidated" ? "unvalidated" : "validated"}
              label={head.validationStatus}
            />
          </div>
          <div>Experiment started on</div>
          <div className="mono">v{e.startedOnVersion}</div>
          <div>Confirming record</div>
          <div>
            <InlineEdit
              kind="experiment"
              id={e.id}
              field="confirmingRecordId"
              value={e.confirmingRecordId ?? ""}
              type="select"
              options={["", ...records]}
              area={AREA}
              display={
                e.confirmingRecordId ? <Id id={e.confirmingRecordId} /> : <span className="muted">none</span>
              }
            />
          </div>
        </div>
        {can(AREA) && e.stage !== "promoted" && (
          <div className="mt-8">
            <ActionButton
              primary
              label="Promote insight"
              onClick={() => call("POST", `/api/w/${ws}/experiments/${e.id}/promote`)}
            />
          </div>
        )}
        {!can(AREA) && e.stage !== "promoted" && (
          <p className="small muted mt-8" data-testid="promote-locked">
            Your role can read this run but not promote it. To press Promote insight, switch to Sasha, SRE, in
            the persona menu at top right.
          </p>
        )}
        {e.stage === "promoted" && (
          <div className="mt-8">
            <p className="small" tabIndex={-1} ref={resultRef} data-testid="promote-result">
              Promoted as <Id id={`v${e.promotedVersion}`} />, gate: {e.promotionGate}. The evidence check
              passed.
              {!guide.hidden && e.id === "EXP-7" && (
                <>
                  {" "}
                  <span className="start-here-payoff">{SRE_GUIDE_PAYOFF}</span>
                </>
              )}
            </p>
          </div>
        )}
      </div>
      {e.result && (
        <p className="small mt-12">
          Evidence chain:{" "}
          <Link to={`${base}/design-of-record#v${e.result.modelVersion}`}>
            model v{e.result.modelVersion} and its validating traces
          </Link>
        </p>
      )}
      <div className="mt-16">
        <DeleteButton kind="experiment" id={e.id} area={AREA} />
      </div>
    </>
  );
}
