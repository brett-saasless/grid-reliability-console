import { useState } from "react";
import { Link, useParams } from "react-router-dom";
import { call } from "../api";
import { TraceChart } from "../components/Chart";
import { ActionButton, AddButton } from "../components/Actions";
import { fmtTime } from "../components/format";
import { InlineEdit } from "../components/InlineEdit";
import { Crumbs, Id, Ids } from "../components/Links";
import { PublicNote } from "../components/PublicNote";
import { Status } from "../components/Status";
import { TraceUpload } from "../components/TraceUpload";
import { useStoredTrace } from "../hooks/useStoredTrace";
import { useIsHighlighted, useWorkspace } from "../store";
import { missingSignoffs } from "../selectors";
import type { GameDay } from "../types";
import { roleName, roleNames } from "../roles";

export function GameDays() {
  const { state, base } = useWorkspace();
  const isHighlighted = useIsHighlighted();
  return (
    <>
      <h1>GameDays</h1>
      <p className="muted small">
        Supervised exercises. A plan needs every required sign-off before it can move to ready. A hand-entered
        result is unverified evidence; only a trace-bearing, confirmed result can confirm an insight.
      </p>
      <table>
        <thead>
          <tr>
            <th>ID</th>
            <th>Title</th>
            <th>Status</th>
            <th>Window</th>
            <th>Sign-offs</th>
            <th>Result</th>
          </tr>
        </thead>
        <tbody>
          {state.gamedays.map((g) => (
            <tr key={g.id} className={isHighlighted(g.id) ? "hl" : ""}>
              <td>
                <Link className="mono" to={`${base}/gamedays/${g.id}`}>
                  {g.id}
                </Link>
              </td>
              <td>{g.title}</td>
              <td>
                <Status s={g.status} />
              </td>
              <td className="small mono">{fmtTime(g.windowStartMs)}</td>
              <td className="small">
                {g.signoffs.length}/{g.requiredSignoffs.length}
              </td>
              <td>{g.result ? <ResultState r={g.result} /> : <span className="muted">none</span>}</td>
            </tr>
          ))}
        </tbody>
      </table>
      <div className="mt-8">
        <AddButton kind="gameday" area="gamedays" label="Add GameDay plan" />
      </div>
    </>
  );
}

function ResultState({ r }: { r: NonNullable<GameDay["result"]> }) {
  if (r.provenance === "hand-entered" || !r.traceId)
    return <Status s="unverified" label="unverified evidence (hand-entered)" />;
  if (r.confirmation?.state === "imported-unconfirmed")
    return <Status s="imported-unconfirmed" label="imported, unconfirmed" />;
  return <Status s="confirmed" label="trace-bearing, confirmed" />;
}

export function GameDayDetail() {
  const { id } = useParams();
  const { state, derived, ws, base, persona, can } = useWorkspace();
  const g = state.gamedays.find((x) => x.id === id);
  const tr = useStoredTrace(g?.result?.traceId);
  const [notes, setNotes] = useState("");
  const [abortCriterion, setAbortCriterion] = useState("");
  if (!g) return <p>No GameDay {id}.</p>;
  const AREA = "gamedays";
  const missing = missingSignoffs(g);
  const results = (derived.recordResults ?? []).filter((r) => r.recordId === g.id);
  const status = (s: string, extra?: object) =>
    call("POST", `/api/w/${ws}/gamedays/${g.id}/status`, { status: s, ...extra });
  return (
    <>
      <Crumbs
        label="Chain"
        items={[
          ...(g.ucaIds[0] ? [{ label: g.ucaIds[0], to: `${base}/ucas/${g.ucaIds[0]}` }] : []),
          { label: "GameDays", to: `${base}/gamedays` },
          { label: g.id },
        ]}
      />
      <h1>
        <span className="mono">{g.id}</span>{" "}
        <InlineEdit kind="gameday" id={g.id} field="title" value={g.title} area={AREA} />
      </h1>
      <Status s={g.status} />
      <div className="card kv mt-8">
        <div>Scope</div>
        <div>
          <InlineEdit kind="gameday" id={g.id} field="scope" value={g.scope} type="textarea" area={AREA} />
        </div>
        <div>Blast radius</div>
        <div>
          <InlineEdit
            kind="gameday"
            id={g.id}
            field="blastRadius"
            value={g.blastRadius}
            type="textarea"
            area={AREA}
          />
        </div>
        <div>Abort criteria</div>
        <div>
          <InlineEdit
            kind="gameday"
            id={g.id}
            field="abortCriteria"
            value={g.abortCriteria}
            type="json"
            area={AREA}
            display={
              <ul className="tight-list">
                {g.abortCriteria.map((c) => (
                  <li key={c}>{c}</li>
                ))}
              </ul>
            }
          />
        </div>
        <div>Required sign-offs</div>
        <div>
          <InlineEdit
            kind="gameday"
            id={g.id}
            field="requiredSignoffs"
            value={g.requiredSignoffs}
            type="ids"
            area={AREA}
            display={<span>{roleNames(g.requiredSignoffs)}</span>}
          />
        </div>
        <div>Sign-offs</div>
        <div>
          {g.signoffs.map((s) => (
            <div key={s.role}>
              <Status s="confirmed" label={`${roleName(s.role)}: ${s.personaName}, ${fmtTime(s.atMs)}`} />
            </div>
          ))}
          {missing.length > 0 && (
            <div>
              <Status s="pending" label={`missing: ${roleNames(missing)}`} />
            </div>
          )}
        </div>
        <div>UCAs</div>
        <div>
          <InlineEdit kind="gameday" id={g.id} field="ucaIds" value={g.ucaIds} type="ids" area={AREA} />
        </div>
        <div>Assertions</div>
        <div>
          <InlineEdit
            kind="gameday"
            id={g.id}
            field="assertionIds"
            value={g.assertionIds}
            type="ids"
            area={AREA}
          />
        </div>
        <div>Window</div>
        <div className="mono small">
          {fmtTime(g.windowStartMs)} → {fmtTime(g.windowEndMs)}
        </div>
      </div>
      <div className="row mt-8">
        {missing.includes(persona.role) && (
          <ActionButton
            label={`Sign off as ${roleName(persona.role)}`}
            onClick={() => call("POST", `/api/w/${ws}/gamedays/${g.id}/signoff`)}
          />
        )}
        {can(AREA) && g.status === "draft" && (
          <ActionButton primary label="Mark ready" onClick={() => status("ready")} />
        )}
        {can(AREA) && g.status === "ready" && (
          <ActionButton primary label="Start GameDay" onClick={() => status("running")} />
        )}
      </div>
      {can(AREA) && g.status === "running" && (
        <div className="card mt-8">
          <label>
            Notes <input value={notes} onChange={(e) => setNotes(e.target.value)} size={50} />
          </label>{" "}
          <PublicNote />
          <div className="row mt-6">
            <ActionButton
              primary
              label="Complete (hand-entered result)"
              onClick={() => status("completed", { notes })}
            />
            <select
              aria-label="Abort criterion"
              value={abortCriterion}
              onChange={(e) => setAbortCriterion(e.target.value)}
            >
              <option value="">Abort criterion…</option>
              {g.abortCriteria.map((c) => (
                <option key={c}>{c}</option>
              ))}
            </select>
            <ActionButton label="Abort" onClick={() => status("aborted", { abortCriterion, notes })} />
          </div>
          <TraceUpload gameDayId={g.id} />
        </div>
      )}
      <h2>Results</h2>
      {!g.result ? (
        <p className="muted">No results record.</p>
      ) : (
        <div className="card">
          <div className="row">
            <ResultState r={g.result} />
            {g.result.traceId && <Id id={g.result.traceId} />}
            {g.result.abortedCriterion && <span>Aborted: {g.result.abortedCriterion}</span>}
          </div>
          <p>{g.result.notes}</p>
          {g.result.confirmation?.state === "confirmed" && (
            <p className="small">
              Confirmed by {g.result.confirmation.personaName} ({roleName(g.result.confirmation.personaRole)}
              ), {fmtTime(g.result.confirmation.atMs)}
            </p>
          )}
          {g.result.confirmation?.state === "imported-unconfirmed" && (
            <ActionButton
              primary
              label="Confirm imported result"
              onClick={() => call("POST", `/api/w/${ws}/records/${g.id}/confirm`)}
            />
          )}
          {results.length > 0 && (
            <div className="small">
              Assertions on this trace:{" "}
              {results.map((r) => (
                <span key={r.assertionId} className="mr-8">
                  <Id id={r.assertionId} /> <Status s={r.verdict} />
                </span>
              ))}
            </div>
          )}
          {tr && <TraceChart trace={tr} channels={Object.keys(tr.channels)} />}
        </div>
      )}
      <p className="small">
        Linked UCAs: <Ids ids={g.ucaIds} />
      </p>
    </>
  );
}
