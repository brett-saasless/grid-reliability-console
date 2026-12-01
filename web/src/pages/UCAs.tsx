import { useState } from "react";
import { Link, useParams } from "react-router-dom";
import { call } from "../api";
import { ActionButton, AddButton, ConfirmSheet, Crumbs, DeleteButton, Edit, Id, Ids, Status, StaleFlag, Tier, fmtTime } from "../components/ui";
import { roleLabel } from "../roles";
import { useWs } from "../store";
import type { LossScenario } from "../types";

const cols: [string, string][] = [["not-provided", "Not provided"], ["provided", "Provided (unsafe)"], ["timing", "Wrong timing or order"], ["duration", "Stopped too soon / applied too long"]];

export function UCAs() {
  const { state, derived, base, isHl } = useWs();
  return (
    <>
      <h1>Unsafe control actions</h1>
      <p className="muted small">STPA's four columns per control action (Google SRE, ;login: 2024). A UCA counts as covered when every loss scenario under it has a human-confirmed tier and it links at least one experiment.</p>
      <table>
        <thead><tr><th>Control action</th>{cols.map(([k, l]) => <th key={k}>{l}</th>)}</tr></thead>
        <tbody>
          {state.controlActions.map((ca) => (
            <tr key={ca.id}>
              <td><span className="mono">{ca.id}</span> {ca.name}<div className="small muted mono">{ca.fromId} → {ca.toId}</div></td>
              {cols.map(([k]) => (
                <td key={k}>
                  {state.ucas.filter((u) => u.controlActionId === ca.id && u.type === k).map((u) => {
                    const st = derived.ucaStatus[u.id];
                    return (
                      <div key={u.id} className={isHl(u.id) ? "hl" : ""} style={{ marginBottom: 6 }}>
                        <Link className="mono" to={`${base}/ucas/${u.id}`}>{u.id}</Link> <span className="small">{u.text}</span>
                        <div className="row small"><Status s={st?.covered ? "pass" : st?.confirmed ? "proposed" : "gap"} label={st?.covered ? "covered" : st?.confirmed ? "no experiment" : "tier unconfirmed"} /><StaleFlag id={u.id} /></div>
                      </div>
                    );
                  })}
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
      <div style={{ marginTop: 8 }}><AddButton kind="uca" area="stpa" label="Add UCA" /></div>
      <h2>Hazards and losses</h2>
      <table>
        <thead><tr><th>Hazard</th><th>Title</th><th>Severity</th><th>Losses</th><th></th></tr></thead>
        <tbody>
          {state.hazards.map((h) => (
            <tr key={h.id} className={isHl(h.id) ? "hl" : ""}>
              <td className="mono">{h.id}</td>
              <td><Edit kind="hazard" id={h.id} field="title" value={h.title} area="stpa" /></td>
              <td><Edit kind="hazard" id={h.id} field="severity" value={h.severity} type="select" options={["catastrophic", "critical", "marginal"]} area="stpa" display={<Status s={h.severity === "catastrophic" ? "fail" : h.severity === "critical" ? "proposed" : "draft"} label={h.severity} />} /></td>
              <td><Edit kind="hazard" id={h.id} field="lossIds" value={h.lossIds} type="ids" area="stpa" /></td>
              <td><DeleteButton kind="hazard" id={h.id} area="stpa" /></td>
            </tr>
          ))}
          {state.losses.map((l) => (
            <tr key={l.id}><td className="mono">{l.id}</td><td colSpan={4}><Edit kind="loss" id={l.id} field="title" value={l.title} area="stpa" /></td></tr>
          ))}
        </tbody>
      </table>
      <div className="row" style={{ marginTop: 8 }}><AddButton kind="hazard" area="stpa" label="Add hazard" /><AddButton kind="loss" area="stpa" label="Add loss" /></div>
    </>
  );
}

const tierName = (t: string) => (t === "gameday" ? "GameDay" : t.replace("-", " "));

export function TierPanel({ ls }: { ls: LossScenario }) {
  const { derived, persona, ws } = useWs();
  const [sheet, setSheet] = useState<string | null>(null);
  const p = derived.proposals[ls.id];
  if (!p) return null;
  const canConfirm = p.confirmRoles.includes(persona.role);
  return (
    <div>
      <div className="row"><span className="small muted">Proposed</span><Tier t={p.tier} />{p.locked && <span className="small mono">locked by R10.thermal-runaway</span>}</div>
      <ul className="small" style={{ margin: "4px 0", paddingLeft: 16 }}>
        {p.reasons.map((r, i) => <li key={i}><span className="mono">{r.ruleId}</span>: {r.text}</li>)}
      </ul>
      <div className="row small">
        <span className="muted">Confirmed</span>
        {ls.tier ? (
          ls.tier.state === "confirmed" ? <><Tier t={ls.tier.tier} /> <Status s="confirmed" label={`by ${ls.tier.personaName} (${roleLabel[ls.tier.personaRole ?? ""] ?? ls.tier.personaRole}), ${fmtTime(ls.tier.atMs)}`} /></>
            : <><Tier t={ls.tier.tier} /> <Status s="imported-unconfirmed" label="imported, unconfirmed" /></>
        ) : <Status s="pending" label={`waiting on ${p.confirmRoles.map((r) => roleLabel[r] ?? r).join(" or ")}`} />}
      </div>
      {ls.tier?.rationale && <div className="small" style={{ marginTop: 4 }}><span className="muted">Why:</span> “{ls.tier.rationale}”</div>}
      {canConfirm ? (
        <div className="row" style={{ marginTop: 6 }}>
          {p.allowed.map((t) => (
            <button key={t} className={t === p.tier ? "primary" : ""} onClick={() => setSheet(t)} aria-label={`Confirm ${ls.id} as ${tierName(t)}`}>
              {`Confirm ${ls.id} as ${tierName(t)}`}
            </button>
          ))}
          {ls.tier && <ActionButton label={`Clear tier on ${ls.id}`} onClick={() => call("DELETE", `/api/w/${ws}/scenarios/${ls.id}/tier`)} />}
        </div>
      ) : (
        <div className="small muted">Confirming needs {p.confirmRoles.map((r) => roleLabel[r] ?? r).join(" or ")}; switch persona in the top bar.</div>
      )}
      {sheet && (
        <ConfirmSheet
          title={`Confirm ${ls.id} as ${tierName(sheet)}`}
          intro={<>
            <p>{ls.text}</p>
            <p className="small">The rules propose <strong>{tierName(p.tier)}</strong>{sheet !== p.tier ? <>; you are choosing <strong>{tierName(sheet)}</strong> instead</> : null}. Your name, role, reason and the time are recorded on the scenario and in the audit trail.</p>
          </>}
          previewUrl={`/api/w/${ws}/scenarios/${ls.id}/tier-preview?tier=${sheet}`}
          actions={[{ label: `Confirm ${ls.id} as ${tierName(sheet)}`, primary: true, run: (why) => call("POST", `/api/w/${ws}/scenarios/${ls.id}/tier`, { tier: sheet, rationale: why }) }]}
          onClose={() => setSheet(null)}
        />
      )}
    </div>
  );
}

export function UCADetail() {
  const { id } = useParams();
  const { state, derived, base, isHl } = useWs();
  const u = state.ucas.find((x) => x.id === id);
  if (!u) return <p>No UCA {id}.</p>;
  const ca = state.controlActions.find((c) => c.id === u.controlActionId);
  const scen = state.lossScenarios.filter((l) => l.ucaId === u.id);
  const exps = state.experiments.filter((e) => e.ucaIds.includes(u.id));
  const ev = [...state.evidence.filter((e) => e.ucaIds.includes(u.id)).map((e) => e.id), ...state.gamedays.filter((g) => g.ucaIds.includes(u.id)).map((g) => g.id)];
  const st = derived.ucaStatus[u.id];
  const A = "stpa";
  return (
    <>
      <Crumbs items={[{ label: "Control structure", to: `${base}/control-structure#${u.controlActionId}` }, { label: u.controlActionId, to: `${base}/control-structure#${u.controlActionId}` }, { label: "UCAs", to: `${base}/ucas` }, { label: u.id }]} />
      <h1><span className="mono">{u.id}</span> {u.text}</h1>
      <div className="row"><Status s={st?.covered ? "pass" : "gap"} label={st?.covered ? "covered" : "coverage gap"} /><StaleFlag id={u.id} /></div>
      {derived.stale[u.id] && <div className="notice">Stale: {derived.stale[u.id].join("; ")}. Re-analyse to refresh. {u.staleNote && <>Note: {u.staleNote}</>}</div>}
      <div className="card" style={{ marginTop: 8 }}>
        <div className="kv">
          <div>Control action</div><div><Id id={u.controlActionId} /> {ca?.name} <span className="mono small">{ca?.fromId} → {ca?.toId}</span></div>
          <div>STPA column</div><div><Edit kind="uca" id={u.id} field="type" value={u.type} type="select" options={cols.map((c) => c[0])} area={A} /></div>
          <div>Text</div><div><Edit kind="uca" id={u.id} field="text" value={u.text} area={A} /></div>
          <div>Context</div><div><Edit kind="uca" id={u.id} field="context" value={u.context} area={A} /></div>
          <div>Hazards</div><div><Edit kind="uca" id={u.id} field="hazardIds" value={u.hazardIds} type="ids" area={A} /></div>
          <div>Hazard → losses</div><div className="small">{u.hazardIds.map((h) => { const hz = state.hazards.find((x) => x.id === h); return <div key={h}><Id id={h} /> {hz?.title} → <Ids ids={hz?.lossIds} /></div>; })}</div>
        </div>
      </div>
      <h2>Loss scenarios</h2>
      {scen.length === 0 && <p className="muted">No loss scenarios yet.</p>}
      {scen.map((ls) => (
        <div key={ls.id} id={ls.id} className={`card ${isHl(ls.id) ? "hl" : ""}`} style={{ marginBottom: 8 }}>
          <div className="row"><span className="mono">{ls.id}</span><Edit kind="loss-scenario" id={ls.id} field="text" value={ls.text} area={A} /><StaleFlag id={ls.id} /></div>
          <div className="grid g2" style={{ marginTop: 6 }}>
            <div className="kv small">
              <div>Event class</div><div><Edit kind="loss-scenario" id={ls.id} field="eventClass" value={ls.eventClass} type="select" options={["failure", "disruption", "disaster"]} area={A} /></div>
              <div>Resilience phase</div><div><Edit kind="loss-scenario" id={ls.id} field="phase" value={ls.phase} type="select" options={["anticipation", "coping", "adaptation"]} area={A} /></div>
              <div>Timing window</div><div><Edit kind="loss-scenario" id={ls.id} field="timingWindow" value={ls.timingWindow ?? ""} area={A} /></div>
              <div>Faults</div><div><Edit kind="loss-scenario" id={ls.id} field="faultIds" value={ls.faultIds} type="ids" area={A} /></div>
              <div>Thermal runaway</div><div><Edit kind="loss-scenario" id={ls.id} field="thermalRunaway" value={ls.thermalRunaway} type="bool" area={A} /></div>
              <div>Defeats fire protection</div><div><Edit kind="loss-scenario" id={ls.id} field="fireProtectionDefeat" value={ls.fireProtectionDefeat} type="bool" area={A} /></div>
              {derived.stale[ls.id] && <><div>Stale because</div><div>{derived.stale[ls.id].join("; ")}{ls.staleNote && <div>Explanation: {ls.staleNote}</div>}</div></>}
            </div>
            <TierPanel ls={ls} />
          </div>
        </div>
      ))}
      <AddButton kind="loss-scenario" area={A} label="Add loss scenario" fields={{ ucaId: u.id }} />
      <h2>Linked experiments</h2>
      {exps.length === 0 ? <div className="notice">Coverage gap: no experiment links this UCA. Create one on the Experiments page.</div> : (
        <table>
          <thead><tr><th>Experiment</th><th>Stage</th><th>Result on head</th></tr></thead>
          <tbody>{exps.map((e) => (
            <tr key={e.id} className={isHl(e.id) ? "hl" : ""}><td><Id id={e.id} /> {e.title}</td><td><Status s={e.stage} /></td>
              <td>{e.result ? e.result.assertions.map((a) => <span key={a.assertionId} style={{ marginRight: 8 }}><span className="mono">{a.assertionId}</span> <Status s={a.verdict} /></span>) : <span className="muted">not run</span>} <StaleFlag id={e.id} /></td></tr>
          ))}</tbody>
        </table>
      )}
      <h2>Evidence and GameDays</h2>
      <Ids ids={ev} />
      <div style={{ marginTop: 16 }}><DeleteButton kind="uca" id={u.id} area={A} what="UCA" /></div>
    </>
  );
}
