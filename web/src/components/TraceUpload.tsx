import { useState } from "react";
import { call } from "../api";
import { useWorkspace } from "../store";
import { ActionButton } from "./Actions";

const EVIDENCE_TYPES = [
  "full-load",
  "no-load",
  "voltage-step-plus10",
  "voltage-step-minus10",
  "ride-through",
  "load-model",
  "bess-load-step",
];

// TraceUpload imports a recorded trace: a GameDay recording, or with
// `evidence` set, a commissioning record against a building.
export function TraceUpload({ gameDayId, evidence }: { gameDayId?: string; evidence?: boolean }) {
  const { ws, state } = useWorkspace();
  const [fmt, setFmt] = useState("csv");
  const [data, setData] = useState("");
  const [cfg, setCfg] = useState("");
  const [type, setType] = useState(EVIDENCE_TYPES[0]);
  const [buildingId, setBuildingId] = useState(state.buildings[0]?.id ?? "");
  const [asserts, setAsserts] = useState("");
  return (
    <div className="card mt-8">
      <h3>Import a trace-bearing record</h3>
      <p className="small muted">
        JSON (this app's trace shape), CSV with header <code>t_ms,name [unit],…</code>, or COMTRADE 2013 ASCII
        (.cfg + .dat). It arrives "imported, unconfirmed".
      </p>
      <div className="row">
        <label>
          Format{" "}
          <select value={fmt} onChange={(e) => setFmt(e.target.value)}>
            <option value="csv">CSV</option>
            <option value="json">JSON</option>
            <option value="comtrade">COMTRADE</option>
          </select>
        </label>
        {evidence && (
          <>
            <label>
              Type{" "}
              <select value={type} onChange={(e) => setType(e.target.value)}>
                {EVIDENCE_TYPES.map((t) => (
                  <option key={t}>{t}</option>
                ))}
              </select>
            </label>
            <label>
              Building{" "}
              <select value={buildingId} onChange={(e) => setBuildingId(e.target.value)}>
                {state.buildings.map((x) => (
                  <option key={x.id}>{x.id}</option>
                ))}
              </select>
            </label>
            <label>
              Assertions{" "}
              <input
                value={asserts}
                onChange={(e) => setAsserts(e.target.value)}
                placeholder="AS-7"
                size={10}
              />
            </label>
          </>
        )}
      </div>
      {fmt === "comtrade" && (
        <textarea
          aria-label="COMTRADE cfg"
          rows={4}
          placeholder=".cfg contents"
          value={cfg}
          onChange={(e) => setCfg(e.target.value)}
        />
      )}
      <textarea
        aria-label="Trace data"
        rows={5}
        placeholder={
          fmt === "csv"
            ? "t_ms,voltage_pu [pu],grid_import_mw [MW],firm_import_ref_mw [MW]\n0,1.0,69.6,69.6"
            : fmt === "comtrade"
              ? ".dat contents"
              : '{"id":"x","tMs":[0],"channels":{"voltage_pu":[1]},"units":{"voltage_pu":"pu"}}'
        }
        value={data}
        onChange={(e) => setData(e.target.value)}
      />
      <ActionButton
        label="Import trace"
        onClick={() =>
          call("POST", `/api/w/${ws}/traces/import`, {
            title: evidence ? `Imported ${type} record` : "Imported GameDay recording",
            format: fmt,
            data,
            cfg,
            dat: data,
            category: evidence ? "commissioning" : "gameday",
            evidenceType: type,
            buildingId,
            gameDayId,
            ucaIds: [],
            assertionIds: asserts
              .split(",")
              .map((s) => s.trim())
              .filter(Boolean),
          })
        }
      />
    </div>
  );
}
