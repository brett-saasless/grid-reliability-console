import { AddButton, DeleteButton } from "../components/Actions";
import { InlineEdit } from "../components/InlineEdit";
import { Id } from "../components/Links";
import { Status } from "../components/Status";
import { useIsHighlighted, useWorkspace } from "../store";
import type { Condition } from "../types";

function cond(c: Condition) {
  const rhs = c.signalRef ? `${c.factor ?? 1} × ${c.signalRef}` : c.paramRef ? c.paramRef : String(c.value);
  return `${c.signal} ${c.op} ${rhs}${c.offset ? ` ${c.offset > 0 ? "+" : "−"} ${Math.abs(c.offset)}` : ""}`;
}

export default function Assertions() {
  const { state, derived } = useWorkspace();
  const isHighlighted = useIsHighlighted();
  const AREA = "assertions";
  const history = (id: string) => [
    ...state.experiments.flatMap((e) => {
      const outcome = e.result?.assertions.find((a) => a.assertionId === id);
      return e.result && outcome ? [{ src: e.id, v: outcome.verdict, ver: e.result.modelVersion }] : [];
    }),
    ...(derived.recordResults ?? [])
      .filter((r) => r.assertionId === id)
      .map((r) => ({ src: r.recordId, v: r.verdict, ver: 0 })),
  ];
  return (
    <>
      <h1>Temporal hazard assertions</h1>
      <p className="muted small">
        One shape for every hazard: whenever the trigger becomes true, within the delay bound the response
        must hold for the hold time. Evaluated on every twin run and on trace-bearing GameDay and
        commissioning records, never on a live stream. Every assertion carries a known-good and a known-bad
        self-test; an edit that breaks either is refused.
      </p>
      {state.assertions.map((a) => {
        const st = derived.selfTests[a.id];
        return (
          <div key={a.id} id={a.id} className={`card mb-10 ${isHighlighted(a.id) ? "hl" : ""}`}>
            <div className="row">
              <span className="mono">{a.id}</span>
              <InlineEdit kind="assertion" id={a.id} field="title" value={a.title} area={AREA} />
            </div>
            <div className="kv small mt-6">
              <div>Hazards</div>
              <div>
                <InlineEdit
                  kind="assertion"
                  id={a.id}
                  field="hazardIds"
                  value={a.hazardIds}
                  type="ids"
                  area={AREA}
                />
              </div>
              <div>Trigger</div>
              <div>
                <InlineEdit
                  kind="assertion"
                  id={a.id}
                  field="trigger"
                  value={a.trigger}
                  type="json"
                  area={AREA}
                  display={<code>{cond(a.trigger)}</code>}
                />
              </div>
              <div>Delay bound</div>
              <div>
                <InlineEdit
                  kind="assertion"
                  id={a.id}
                  field="delayBoundMs"
                  value={a.delayBoundMs}
                  type="number"
                  unit="ms"
                  area={AREA}
                  src={a.delayParamRef ? `Bound to design-of-record parameter ${a.delayParamRef}` : a.source}
                />
                {a.delayParamRef && <span className="mono small muted"> ← {a.delayParamRef}</span>}
              </div>
              <div>Response</div>
              <div>
                <InlineEdit
                  kind="assertion"
                  id={a.id}
                  field="response"
                  value={a.response}
                  type="json"
                  area={AREA}
                  display={<code>{cond(a.response)}</code>}
                />
              </div>
              <div>Holds for</div>
              <div>
                <InlineEdit
                  kind="assertion"
                  id={a.id}
                  field="holdMs"
                  value={a.holdMs}
                  type="number"
                  unit="ms"
                  area={AREA}
                  src={a.source}
                />
              </div>
              <div>Self-tests</div>
              <div>
                <span className="row">
                  <span>known-good</span>
                  <Status s={st?.[0] ?? "no data"} />
                  <span>known-bad</span>
                  <Status s={st?.[1] ?? "no data"} />
                </span>
              </div>
              <div>Results</div>
              <div>
                {history(a.id).length === 0 ? (
                  <span className="muted">not evaluated yet</span>
                ) : (
                  history(a.id).map((h, i) => (
                    <span key={i} className="mr-10">
                      <Id id={h.src} />
                      {h.ver ? <span className="mono small"> v{h.ver}</span> : null} <Status s={h.v} />
                    </span>
                  ))
                )}
              </div>
              <div>Source</div>
              <div>{a.source}</div>
            </div>
            <DeleteButton kind="assertion" id={a.id} area={AREA} />
          </div>
        );
      })}
      <AddButton kind="assertion" area={AREA} label="Add assertion" />
    </>
  );
}
