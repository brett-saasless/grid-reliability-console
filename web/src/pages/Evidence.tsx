import { useState } from "react";
import { call } from "../api";
import { TraceChart } from "../components/Chart";
import { ActionButton, AddButton } from "../components/Actions";
import { fmtTime } from "../components/format";
import { InlineEdit } from "../components/InlineEdit";
import { Id } from "../components/Links";
import { Status } from "../components/Status";
import { TraceUpload } from "../components/TraceUpload";
import { useStoredTrace } from "../hooks/useStoredTrace";
import { useIsHighlighted, useWorkspace } from "../store";

export default function Evidence() {
  const { state, derived, ws, can } = useWorkspace();
  const isHighlighted = useIsHighlighted();
  const [sel, setSel] = useState<string | undefined>();
  const tr = useStoredTrace(sel);
  const AREA = "evidence";
  const cov = derived.evidence;
  return (
    <>
      <h1>Commissioning and ride-through evidence</h1>
      <p className="muted small">
        The checklist follows NERC's Level 3 recommendations (full load, no load, ±10 % voltage, dynamic fault
        recorders, load-model data), plus a BESS load-step test for buildings whose tenant runs AI/ML or mixed
        load. Mandatory standards are not final (FERC RD26-7-000), so requirements are configurable. This
        ledger shows evidence and coverage; it never says "compliant".
      </p>
      <div className="row small">
        <Status s="evidenced" label={`${cov.evidenced} evidenced`} />
        <Status s="unverified" label={`${cov.unverified} unverified or awaiting confirmation`} />
        <Status s="gap" label={`${cov.gaps} gap(s)`} />
        <span className="muted">of {cov.total} requirements</span>
      </div>
      <h2>Requirement checklist</h2>
      <table>
        <thead>
          <tr>
            <th>ID</th>
            <th>Requirement</th>
            <th>Building</th>
            <th>State</th>
            <th>Records</th>
          </tr>
        </thead>
        <tbody>
          {state.requirements.map((r) => {
            const st = cov.requirements.find((x) => x.requirementId === r.id);
            return (
              <tr key={r.id} id={r.id} className={isHighlighted(r.id) ? "hl" : ""}>
                <td className="mono">
                  {/* Focusable so keyboard users can reveal the source tooltip. */}
                  {/* eslint-disable-next-line jsx-a11y/no-noninteractive-tabindex */}
                  <span className="src" tabIndex={0} data-src={r.source}>
                    {r.id}
                  </span>
                </td>
                <td>{r.text}</td>
                <td className="mono">{r.buildingId}</td>
                <td>
                  <Status
                    s={st?.state ?? "gap"}
                    label={st?.state === "gap" ? "gap: no record" : st?.state.replace(/-/g, " ")}
                  />
                </td>
                <td>
                  {(st?.recordIds ?? []).map((id) => (
                    <span key={id}>
                      <Id id={id} />{" "}
                    </span>
                  ))}
                </td>
              </tr>
            );
          })}
        </tbody>
      </table>
      <AddButton kind="requirement" area={AREA} label="Add requirement" />
      <h2>Records</h2>
      <table>
        <thead>
          <tr>
            <th>ID</th>
            <th>Title</th>
            <th>Type</th>
            <th>Building</th>
            <th>Date</th>
            <th>Provenance</th>
            <th>Trace</th>
            <th>Assertions on trace</th>
          </tr>
        </thead>
        <tbody>
          {state.evidence.map((e) => {
            const results = (derived.recordResults ?? []).filter((r) => r.recordId === e.id);
            return (
              <tr key={e.id} id={e.id} className={isHighlighted(e.id) ? "hl" : ""}>
                <td className="mono">{e.id}</td>
                <td>
                  <InlineEdit kind="evidence" id={e.id} field="title" value={e.title} area={AREA} />
                  {e.userEntered && <div className="small muted">user-entered</div>}
                </td>
                <td className="small">{e.type}</td>
                <td className="mono">{e.buildingId}</td>
                <td className="small mono">{fmtTime(e.dateMs)}</td>
                <td>
                  {e.provenance === "hand-entered" ? (
                    <Status s="unverified" label="hand-entered: unverified evidence" />
                  ) : e.confirmation?.state === "imported-unconfirmed" ? (
                    <>
                      <Status s="imported-unconfirmed" label="imported, unconfirmed" />{" "}
                      <ActionButton
                        label="Confirm"
                        onClick={() => call("POST", `/api/w/${ws}/records/${e.id}/confirm`)}
                      />
                    </>
                  ) : (
                    <Status s="confirmed" label={`${e.provenance}, trace-bearing`} />
                  )}
                </td>
                <td>
                  {e.traceId ? (
                    <button className="link mono" onClick={() => setSel(e.traceId)}>
                      {e.traceId}
                    </button>
                  ) : (
                    <span className="muted">none</span>
                  )}
                </td>
                <td>
                  {results.map((r) => (
                    <span key={r.assertionId} className="mr-6">
                      <Id id={r.assertionId} /> <Status s={r.verdict} />
                    </span>
                  ))}
                </td>
              </tr>
            );
          })}
        </tbody>
      </table>
      <AddButton kind="evidence" area={AREA} label="Add hand-entered record" />
      {can(AREA) && <TraceUpload evidence />}
      <h2>Traces</h2>
      <table>
        <thead>
          <tr>
            <th>ID</th>
            <th>Title</th>
            <th>Category</th>
            <th>Provenance</th>
            <th className="num">Samples</th>
            <th className="num">Duration</th>
            <th>Export</th>
          </tr>
        </thead>
        <tbody>
          {state.traces.map((t) => (
            <tr key={t.id} id={t.id}>
              <td>
                <button className="link mono" onClick={() => setSel(t.id)}>
                  {t.id}
                </button>
              </td>
              <td>
                {t.title}
                <div className="small muted">{t.source}</div>
              </td>
              <td>{t.category}</td>
              <td>{t.provenance}</td>
              <td className="num">{t.samples}</td>
              <td className="num">{t.durationMs} ms</td>
              <td className="small">
                <a href={`/api/w/${ws}/traces/${t.id}`}>JSON</a> ·{" "}
                <a href={`/api/w/${ws}/traces/${t.id}?format=comtrade-cfg`}>COMTRADE .cfg</a> ·{" "}
                <a href={`/api/w/${ws}/traces/${t.id}?format=comtrade-dat`}>.dat</a>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
      {sel && (
        <div className="card mt-8">
          <h3>Trace {sel}</h3>
          {tr ? (
            <TraceChart trace={tr} channels={Object.keys(tr.channels).sort()} />
          ) : (
            <p className="muted" role="status">
              Loading…
            </p>
          )}
        </div>
      )}
    </>
  );
}
