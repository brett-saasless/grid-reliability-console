import { useEffect, useState } from "react";
import { useLocation } from "react-router-dom";
import { LayeredGraph } from "../components/Graph";
import { AddButton, DeleteButton, Edit, Id, StaleFlag } from "../components/ui";
import { useWs } from "../store";

export default function ControlStructure() {
  const { state, isHl } = useWs();
  const loc = useLocation();
  const [sel, setSel] = useState<string>(loc.hash.slice(1) || "N-EMS");
  useEffect(() => { if (loc.hash) setSel(loc.hash.slice(1)); }, [loc.hash]);
  const nodeIds = state.nodes.map((n) => n.id);
  const node = state.nodes.find((n) => n.id === sel);
  const paths = [...state.controlActions.map((c) => ({ ...c, k: "control-action" })), ...state.feedback.map((f) => ({ ...f, k: "feedback" }))];
  const touching = paths.filter((p) => p.fromId === sel || p.toId === sel || p.id === sel);
  const ucasFor = (caId: string) => state.ucas.filter((u) => u.controlActionId === caId);
  const A = "control-structure";
  return (
    <>
      <h1>Control structure</h1>
      <p className="muted small">Solid arrows are control actions; dashed arrows are feedback paths. Dashed boxes sit in an OT zone (IEC 62443), closed to every injector except the twin. Tab into the graph, move with arrow keys, select with Enter.</p>
      <LayeredGraph label="Control structure graph" selected={sel} onSelect={setSel}
        nodes={state.nodes.map((n) => ({ id: n.id, label: n.name, sub: `${n.zone}${n.plantAsset !== "none" ? " · " + n.plantAsset : ""}`, layer: n.layer, dashed: n.zone === "OT" }))}
        edges={[...state.controlActions.map((c) => ({ id: c.id, from: c.fromId, to: c.toId, label: c.name })), ...state.feedback.map((f) => ({ id: f.id, from: f.fromId, to: f.toId, label: f.name, dashed: true }))]} />
      <div className="grid g2" style={{ marginTop: 12 }}>
        <div className="card">
          {node ? (
            <>
              <h3>Selected node <span className="mono">{node.id}</span></h3>
              <div className="kv">
                <div>Name</div><div><Edit kind="node" id={node.id} field="name" value={node.name} area={A} /></div>
                <div>Type</div><div><Edit kind="node" id={node.id} field="type" value={node.type} type="select" options={["controller", "process"]} area={A} /></div>
                <div>Zone</div><div><Edit kind="node" id={node.id} field="zone" value={node.zone} type="select" options={["IT", "OT", "external"]} area={A} /></div>
                <div>Plant asset</div><div><Edit kind="node" id={node.id} field="plantAsset" value={node.plantAsset} type="select" options={["none", "BESS", "PCS", "PLC"]} area={A} /></div>
                <div>Layer</div><div><Edit kind="node" id={node.id} field="layer" value={node.layer} type="number" area={A} /></div>
                <div>Notes</div><div><Edit kind="node" id={node.id} field="notes" value={node.notes ?? ""} area={A} /></div>
              </div>
              <DeleteButton kind="node" id={node.id} area={A} />
            </>
          ) : <p className="muted">Select a node.</p>}
        </div>
        <div className="card">
          <h3>Paths touching {sel}</h3>
          <table>
            <thead><tr><th>ID</th><th>Name</th><th>From → to</th><th>UCAs</th></tr></thead>
            <tbody>
              {touching.map((p) => (
                <tr key={p.id} className={isHl(p.id) ? "hl" : ""}>
                  <td className="mono">{p.id}</td><td>{p.name}</td><td className="mono small">{p.fromId} → {p.toId}</td>
                  <td>{p.k === "control-action" ? <span className="idlist">{ucasFor(p.id).map((u) => <span key={u.id}><Id id={u.id} /> <StaleFlag id={u.id} /></span>)}</span> : <span className="muted small">feedback</span>}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </div>
      <h2>Control actions</h2>
      <PathTable kind="control-action" rows={state.controlActions} nodeIds={nodeIds} />
      <AddButton kind="control-action" area={A} label="Add control action" />
      <h2>Feedback paths</h2>
      <PathTable kind="feedback" rows={state.feedback} nodeIds={nodeIds} />
      <AddButton kind="feedback" area={A} label="Add feedback path" />
      <h2>Nodes</h2>
      <AddButton kind="node" area={A} label="Add node" />
    </>
  );
}

function PathTable({ kind, rows, nodeIds }: { kind: string; rows: { id: string; name: string; fromId: string; toId: string; via: string }[]; nodeIds: string[] }) {
  const { isHl } = useWs();
  const A = "control-structure";
  return (
    <table>
      <thead><tr><th>ID</th><th>Name</th><th>From</th><th>To</th><th>Via</th><th></th></tr></thead>
      <tbody>
        {rows.map((r) => (
          <tr key={r.id} id={r.id} className={isHl(r.id) ? "hl" : ""}>
            <td className="mono">{r.id}</td>
            <td><Edit kind={kind} id={r.id} field="name" value={r.name} area={A} /></td>
            <td><Edit kind={kind} id={r.id} field="fromId" value={r.fromId} type="select" options={nodeIds} area={A} /></td>
            <td><Edit kind={kind} id={r.id} field="toId" value={r.toId} type="select" options={nodeIds} area={A} /></td>
            <td><Edit kind={kind} id={r.id} field="via" value={r.via} area={A} /></td>
            <td><DeleteButton kind={kind} id={r.id} area={A} /></td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}
