import { useState } from "react";
import { call } from "../api";
import { AddButton } from "../components/Actions";
import { InlineEdit } from "../components/InlineEdit";
import { Num } from "../components/Num";
import { PublicNote } from "../components/PublicNote";
import { RefusalBox } from "../components/Refusal";
import { Status } from "../components/Status";
import { useAction } from "../hooks/useAction";
import { useIsHighlighted, useWorkspace } from "../store";
import type { SLO } from "../types";

function CueEditor({ s }: { s: SLO }) {
  const { ws, can } = useWorkspace();
  const [src, setSrc] = useState(s.cue);
  const [open, setOpen] = useState(false);
  const action = useAction();
  if (!open)
    return (
      <div>
        {/* Focusable so keyboard users can scroll long CUE source (WCAG scrollable-region-focusable). */}
        {/* eslint-disable-next-line jsx-a11y/no-noninteractive-tabindex */}
        <pre tabIndex={0} aria-label={`CUE source of ${s.id}`} className="mono small cue-source">
          {s.cue}
        </pre>
        {can("slos") && (
          <button
            onClick={() => {
              setSrc(s.cue);
              setOpen(true);
            }}
          >
            Edit CUE
          </button>
        )}
      </div>
    );
  return (
    <div>
      <textarea
        aria-label={`CUE source for ${s.id}`}
        rows={10}
        value={src}
        onChange={(e) => setSrc(e.target.value)}
      />
      <PublicNote />
      <div className="row">
        <button
          className="primary"
          disabled={action.busy}
          onClick={async () => {
            if (await action.run(() => call("PATCH", `/api/w/${ws}/entities/slo/${s.id}`, { cue: src })))
              setOpen(false);
          }}
        >
          Save and export
        </button>
        <button onClick={() => setOpen(false)}>Cancel</button>
      </div>
      <RefusalBox r={action.refusal} />
    </div>
  );
}

export default function SLOs() {
  const { state, derived, ws } = useWorkspace();
  const isHighlighted = useIsHighlighted();
  return (
    <>
      <h1>Owned-service SLOs</h1>
      <p className="muted small">
        Authored in CUE and validated against <code>#SLOSpec</code> on every save. Multiwindow,
        multi-burn-rate alerts follow the Google SRE Workbook (14.4× over 1 h and 5 m, 6× over 6 h and 30 m,
        3× over 1 d and 2 h, 1× over 3 d and 6 h). Exports: OpenSLO v1 and Prometheus rules.
      </p>
      {state.slos.map((s) => {
        const b = derived.budgets.find((x) => x.sloId === s.id);
        const svc = state.services.find((x) => x.id === s.serviceId);
        return (
          <div key={s.id} id={s.id} className={`card mb-12 ${isHighlighted(s.id) ? "hl" : ""}`}>
            <div className="row">
              <span className="mono">{s.id}</span>
              <strong>{s.name}</strong>
              <span className="muted">{svc?.name}</span>
              {b && <Status s={b.state} />}
            </div>
            <div className="grid g2 mt-8">
              <div>
                <div className="kv small">
                  <div>Objective</div>
                  <div>
                    <Num v={s.objectivePercent} unit="%" src="Authored in this SLO's CUE source" /> over{" "}
                    <Num v={s.windowDays} unit="d" />
                  </div>
                  <div>Error budget remaining</div>
                  <div>
                    {b && (
                      <>
                        <Num
                          v={b.budgetRemainingPercent}
                          unit="%"
                          src={`1 − (30 d bad ratio ÷ allowed ${(100 - s.objectivePercent).toFixed(3)} %)`}
                        />{" "}
                        <Status
                          s={
                            b.exhausted ? "exhausted" : b.budgetRemainingPercent < 25 ? "below target" : "ok"
                          }
                          label={
                            b.exhausted
                              ? "exhausted"
                              : b.budgetRemainingPercent < 25
                                ? "nearly spent"
                                : "healthy"
                          }
                        />
                      </>
                    )}
                  </div>
                </div>
                <h3>Burn-rate alerts</h3>
                <table>
                  <thead>
                    <tr>
                      <th>Severity</th>
                      <th>Windows</th>
                      <th className="num">Long burn</th>
                      <th className="num">Short burn</th>
                      <th className="num">Threshold</th>
                      <th>State</th>
                    </tr>
                  </thead>
                  <tbody>
                    {b?.alerts.map((al) => (
                      <tr key={al.long}>
                        <td>{al.severity}</td>
                        <td className="mono small">
                          {al.long} + {al.short}
                        </td>
                        <td className="num">{al.longBurn}×</td>
                        <td className="num">{al.shortBurn}×</td>
                        <td className="num">{al.factor}×</td>
                        <td>
                          <Status
                            s={al.firing ? (al.severity === "page" ? "page" : "ticket") : "clear"}
                            label={al.firing ? "firing" : "not firing"}
                          />
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
                <h3>Observed bad-event ratios</h3>
                <InlineEdit
                  kind="slo"
                  id={s.id}
                  field="observed"
                  value={s.observed}
                  type="json"
                  area="slos"
                  display={
                    <span className="small">
                      {s.observed.map((o) => (
                        <span key={o.window} className="mr-10">
                          <span className="mono">{o.window}</span>{" "}
                          <Num v={o.badRatio * 100} unit="%" src={o.source} digits={3} />
                        </span>
                      ))}
                    </span>
                  }
                />
              </div>
              <div>
                <CueEditor s={s} />
                <div className="row small mt-6">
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
