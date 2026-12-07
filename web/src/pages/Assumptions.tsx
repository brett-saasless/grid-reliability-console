import { useEffect, useState } from "react";
import { DAY_ONE_QUESTIONS, SHARED_FACTS, ownAssumptions } from "../sharedFacts";
import { loadMeta, useOptionalWorkspace } from "../store";
import type { ParamDef } from "../types";

const INTRO =
  "In this model, every number is either taken from public reporting or assumed. Facts both apps use come from one shared file, and a test fails if either app disagrees with it.";

export default function Assumptions() {
  const ws = useOptionalWorkspace();
  const [params, setParams] = useState<ParamDef[]>(ws?.meta.params ?? []);
  useEffect(() => {
    if (ws) return;
    let live = true;
    loadMeta().then(
      (m) => live && setParams(m.params),
      () => undefined, // the section is simply left empty
    );
    return () => {
      live = false;
    };
  }, [ws]);
  const own = ownAssumptions(ws?.meta.params ?? params, ws?.state);
  return (
    <>
      <h1>Assumptions</h1>
      <p>{INTRO}</p>
      <h2>Facts both apps share</h2>
      <ul className="assume-list">
        {SHARED_FACTS.facts.map((f) => (
          <li key={f.id} data-testid={`fact-${f.id}`} className="card mb-8">
            <strong>
              <code>{f.id}</code>
            </strong>{" "}
            <span className="muted small">{f.label}</span>
            <div>
              {f.value}
              {f.unit ? ` ${f.unit}` : ""} <span className="muted small">{f.source}</span>
            </div>
            <div className="muted small">If wrong: {f.ifWrong}</div>
          </li>
        ))}
      </ul>
      <section aria-labelledby="own-assumptions">
        <h2 id="own-assumptions">Assumptions only this app makes</h2>
        {own.length === 0 ? (
          <p className="muted">None loaded.</p>
        ) : (
          <ul className="assume-list">
            {own.map((a) => (
              <li key={a.key} className="card mb-8">
                <strong>
                  <code>{a.key}</code>
                </strong>{" "}
                <span className="muted small">{a.label}</span>
                <div>
                  {a.value}
                  {a.unit ? ` ${a.unit}` : ""}
                </div>
                <div className="muted small">{a.source}</div>
                <div className="muted small">If wrong: {a.ifWrong}</div>
              </li>
            ))}
          </ul>
        )}
      </section>
      <h2 id="day-one">Day-one questions</h2>
      <p className="muted">What a real team would ask first, because the answers replace assumptions.</p>
      <ol aria-labelledby="day-one">
        {DAY_ONE_QUESTIONS.map((q) => (
          <li key={q}>{q}</li>
        ))}
      </ol>
    </>
  );
}
