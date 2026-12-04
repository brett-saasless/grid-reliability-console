import { useState } from "react";
import { Link, useParams } from "react-router-dom";
import { call } from "../api";
import { ActionButton, AddButton } from "../components/Actions";
import { fmtTime } from "../components/format";
import { InlineEdit } from "../components/InlineEdit";
import { Crumbs, Id } from "../components/Links";
import { PublicNote } from "../components/PublicNote";
import { Chip, type Tone } from "../components/Status";
import { useWorkspace } from "../store";
import type { Incident, IncidentStatus } from "../types";

const statusTone: Record<IncidentStatus, Tone> = { open: "warn", closed: "ok" };
const IncidentStatusChip = ({ status }: { status: IncidentStatus }) => (
  <Chip tone={statusTone[status]}>{status}</Chip>
);

export function Incidents() {
  const { state, base } = useWorkspace();
  return (
    <>
      <h1>Incidents</h1>
      <table>
        <thead>
          <tr>
            <th>ID</th>
            <th>Title</th>
            <th>Status</th>
            <th>Started</th>
            <th>Timeline entries</th>
          </tr>
        </thead>
        <tbody>
          {state.incidents.map((i) => (
            <tr key={i.id}>
              <td>
                <Link className="mono" to={`${base}/incidents/${i.id}`}>
                  {i.id}
                </Link>
              </td>
              <td>{i.title}</td>
              <td>
                <IncidentStatusChip status={i.status} />
              </td>
              <td className="small mono">{fmtTime(i.startMs)}</td>
              <td>{i.timeline.length}</td>
            </tr>
          ))}
        </tbody>
      </table>
      <div className="mt-8">
        <AddButton kind="incident" area="incidents" label="Open incident" />
      </div>
    </>
  );
}

// Gaps are drawn as holes, never interpolated.
function GapChart({ inc }: { inc: Incident }) {
  const series = [
    { name: "workload (IT)", v: inc.workloadMW, c: "var(--trace)" },
    { name: "POI import", v: inc.poiImportMW, c: "var(--amber)" },
  ];
  const all = series.flatMap((s) => s.v.filter((x): x is number => x !== null));
  if (all.length === 0) return <p className="muted">No telemetry recorded for this incident.</p>;
  const lo = Math.min(...all) - 2,
    hi = Math.max(...all) + 2;
  const n = Math.max(...series.map((s) => s.v.length));
  const W = 860,
    H = 180,
    pl = 50;
  const x = (i: number) => pl + (i / Math.max(1, n - 1)) * (W - pl - 10);
  const y = (v: number) => 10 + (H - 40) * (1 - (v - lo) / (hi - lo));
  return (
    <figure className="m-0">
      <svg
        className="chart"
        viewBox={`0 0 ${W} ${H}`}
        width="100%"
        role="img"
        aria-label="Workload versus POI import, megawatts, with recorder gaps shown as holes"
      >
        <text x={4} y={14}>
          {hi.toFixed(0)} MW
        </text>
        <text x={4} y={H - 30}>
          {lo.toFixed(0)} MW
        </text>
        {series.map((s) => {
          let d = "";
          let pen = false;
          s.v.forEach((v, i) => {
            if (v === null) {
              pen = false;
              return;
            }
            d += `${pen ? "L" : "M"}${x(i)},${y(v)}`;
            pen = true;
          });
          return <path key={s.name} d={d} stroke={s.c} fill="none" strokeWidth={1.6} />;
        })}
        {inc.poiImportMW.map((v, i) =>
          v === null ? (
            <rect key={i} x={x(i) - 3} y={10} width={6} height={H - 40} fill="var(--line-soft)" />
          ) : null,
        )}
        <text x={pl} y={H - 8}>
          0 s
        </text>
        <text x={W - 60} y={H - 8}>
          {((n - 1) * inc.stepMs) / 1000} s
        </text>
      </svg>
      <figcaption className="legend">
        {series.map((s) => (
          <span key={s.name}>
            <span className="sw" style={{ borderColor: s.c }} />
            {s.name} [MW]
          </span>
        ))}
        <span>grey band: recorder gap (not interpolated)</span>
      </figcaption>
    </figure>
  );
}

export function IncidentDetail() {
  const { id } = useParams();
  const { state, ws, base, can } = useWorkspace();
  const [note, setNote] = useState("");
  const inc = state.incidents.find((x) => x.id === id);
  if (!inc) return <p>No incident {id}.</p>;
  const AREA = "incidents";
  return (
    <>
      <Crumbs items={[{ label: "Incidents", to: `${base}/incidents` }, { label: inc.id }]} />
      <h1>
        <span className="mono">{inc.id}</span>{" "}
        <InlineEdit kind="incident" id={inc.id} field="title" value={inc.title} area={AREA} />
      </h1>
      <InlineEdit
        kind="incident"
        id={inc.id}
        field="status"
        value={inc.status}
        type="select"
        options={["open", "closed"]}
        area={AREA}
        display={<IncidentStatusChip status={inc.status} />}
      />
      <h2>Workload telemetry next to point-of-interconnection data</h2>
      <p className="small muted">
        A workload drop and a backup transfer can look identical at the POI; attribution needs workload data
        beside recorder data.
      </p>
      <div className="card">
        <GapChart inc={inc} />
      </div>
      <h2>Timeline</h2>
      {inc.timeline.length === 0 ? (
        <p className="muted">No timeline entries yet. Add telemetry or a note.</p>
      ) : (
        <table>
          <thead>
            <tr>
              <th>Time (UTC)</th>
              <th>Kind</th>
              <th>Entry</th>
            </tr>
          </thead>
          <tbody>
            {inc.timeline.map((t, i) => (
              <tr key={i}>
                <td className="mono small">{fmtTime(t.atMs)}</td>
                <td>{t.kind}</td>
                <td>{t.text}</td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
      {can(AREA) && (
        <div className="row mt-6">
          <input
            aria-label="New timeline note"
            value={note}
            onChange={(e) => setNote(e.target.value)}
            size={60}
          />
          <PublicNote />
          <ActionButton
            label="Add note"
            onClick={() =>
              call("PATCH", `/api/w/${ws}/entities/incident/${inc.id}`, {
                timeline: [...inc.timeline, { atMs: Date.now(), kind: "note", text: note }],
              }).then(() => setNote(""))
            }
          />
        </div>
      )}
      <h2>Attribution</h2>
      <InlineEdit
        kind="incident"
        id={inc.id}
        field="attribution"
        value={inc.attribution}
        type="textarea"
        area={AREA}
        display={<p>{inc.attribution || <span className="muted">Not attributed yet.</span>}</p>}
      />
      <h2>CAST postmortem</h2>
      {inc.postmortem ? (
        <div className="card">
          <p>{inc.postmortem.summary}</p>
          <table>
            <thead>
              <tr>
                <th>Controller</th>
                <th>Flawed process model</th>
                <th>Recommendation</th>
              </tr>
            </thead>
            <tbody>
              {inc.postmortem.findings.map((f, i) => (
                <tr key={i}>
                  <td>
                    <Id id={f.controllerId} />
                  </td>
                  <td>{f.processModelFlaw}</td>
                  <td>{f.recommendation}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      ) : (
        <>
          <p className="muted">
            No postmortem yet. Closing an incident opens a CAST analysis linked to the control structure.
          </p>
          {can(AREA) && inc.status === "closed" && (
            <ActionButton
              label="Start CAST postmortem"
              onClick={() =>
                call("PATCH", `/api/w/${ws}/entities/incident/${inc.id}`, {
                  postmortem: { summary: "Draft CAST analysis", findings: [] },
                })
              }
            />
          )}
        </>
      )}
      {inc.postmortem && (
        <InlineEdit
          kind="incident"
          id={inc.id}
          field="postmortem"
          value={inc.postmortem}
          type="json"
          area={AREA}
          display={<span className="small muted">Edit postmortem JSON</span>}
        />
      )}
    </>
  );
}
