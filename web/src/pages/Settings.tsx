import { useState } from "react";
import { ApiError, call } from "../api";
import { ActionButton } from "../components/Actions";
import { Dialog } from "../components/Dialog";
import { fmtTime } from "../components/format";
import { RefusalBox, RefusedList, toRefusal } from "../components/Refusal";
import { Status } from "../components/Status";
import { useAction } from "../hooks/useAction";
import { useWorkspace } from "../store";
import type { Refusal, Role } from "../types";
import { roleLabel, roleName, roleNames } from "../roles";

export default function Settings() {
  const { ws, meta, state, info, can, refresh, persona } = useWorkspace();
  const [counts, setCounts] = useState<Record<string, number> | null>(null);
  const [refused, setRefused] = useState<Refusal[] | null>(null);
  const [refusal, setRefusal] = useState<Refusal | null>(null);
  const [done, setDone] = useState("");
  const [csvKind, setCsvKind] = useState("hazard");
  const [role, setRole] = useState<Role>(meta.roles[0] ?? "sre");
  const [delCounts, setDelCounts] = useState<Record<string, number> | null>(null);
  const upload = async (url: string, file: File) => {
    setRefused(null);
    setRefusal(null);
    setDone("");
    try {
      await call("POST", url, await file.text());
      setDone(`Imported ${file.name}.`);
    } catch (e) {
      if (e instanceof ApiError && e.refused) setRefused(e.refused);
      else setRefusal(toRefusal(e));
    }
  };
  const canManageWorkspace = can("workspace");
  const managers = meta.roles.filter((r) =>
    (meta.rights[r] ?? []).some((a) => a === "*" || a === "workspace"),
  );
  // Reset and delete first fetch the counts they will show in the dialog.
  const countsAction = useAction();
  const loadCounts = (show: (c: Record<string, number>) => void) =>
    countsAction.run(async () => show(await call<Record<string, number>>("GET", `/api/w/${ws}/reset`)));
  return (
    <>
      <h1>Workspace settings</h1>
      <div className="card kv small">
        <div>Workspace link</div>
        <div>
          <span className="mono">
            {window.location.origin}/w/{ws}
          </span>
          <div className="small muted">
            Opens as whoever last used it in that browser. To open as a specific persona, add it:{" "}
            <span className="mono">
              {window.location.origin}/w/{ws}/as/{persona.id}
            </span>{" "}
            opens as {persona.name}. Any page works after it, for example{" "}
            <span className="mono">/as/P-7/commissioning</span>.
          </div>
        </div>
        <div>Mode</div>
        <div>
          {meta.local
            ? "local: no eviction, no rate limits"
            : `hosted: ${meta.editsPerMinute} edits per minute, imports up to ${meta.importMaxBytes >> 20} MB, ${meta.ephemeral ? "workspaces reset when the server restarts" : `idle expiry after ${meta.idleDays} days`}`}
        </div>
        {!meta.local && (
          <>
            <div>Expires</div>
            <div>
              {meta.ephemeral
                ? "when the server next restarts"
                : info.pinned
                  ? "never (pinned)"
                  : fmtTime(info.expiresAtMs)}
            </div>
            <div>Keep pin</div>
            <div>
              <ActionButton
                label={info.pinned ? "Unpin" : "Pin to keep"}
                onClick={() => call("POST", `/api/w/${ws}/pin`, { keep: !info.pinned }).then(refresh)}
              />
            </div>
          </>
        )}
      </div>

      <h2>Personas</h2>
      <table className="max-w-720">
        <thead>
          <tr>
            <th>ID</th>
            <th>Name</th>
            <th>Role</th>
          </tr>
        </thead>
        <tbody>
          {state.personas.map((p) => (
            <tr key={p.id}>
              <td className="mono">{p.id}</td>
              <td>{p.name}</td>
              <td>
                {canManageWorkspace ? (
                  <select
                    aria-label={`Role of ${p.name}`}
                    value={p.role}
                    onChange={(e) =>
                      call("PATCH", `/api/w/${ws}/personas/${p.id}`, { role: e.target.value }).catch((x) =>
                        setRefusal(toRefusal(x)),
                      )
                    }
                  >
                    {meta.roles.map((r) => (
                      <option key={r} value={r}>
                        {roleLabel[r]}
                      </option>
                    ))}
                  </select>
                ) : (
                  roleName(p.role)
                )}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
      {canManageWorkspace && (
        <div className="row mt-6">
          <label>
            Role{" "}
            <select value={role} onChange={(e) => setRole(e.target.value as Role)}>
              {meta.roles.map((r) => (
                <option key={r} value={r}>
                  {roleLabel[r]}
                </option>
              ))}
            </select>
          </label>
          <ActionButton label="Add persona" onClick={() => call("POST", `/api/w/${ws}/personas`, { role })} />
        </div>
      )}
      <p className="small muted">
        The app names each persona: a fictional first name that starts with the role's first letter. Names are
        never typed.
      </p>

      <h2>Scenario presets</h2>
      <table>
        <thead>
          <tr>
            <th>Preset</th>
            <th>What it does</th>
            <th></th>
          </tr>
        </thead>
        <tbody>
          {meta.presets.map((p) => (
            <tr key={p.id}>
              <td>{p.name}</td>
              <td className="small">{p.description}</td>
              <td>
                {canManageWorkspace && (
                  <ActionButton label="Apply" onClick={() => call("POST", `/api/w/${ws}/presets/${p.id}`)} />
                )}
              </td>
            </tr>
          ))}
        </tbody>
      </table>

      <h2>Export</h2>
      <div className="row">
        <a className="btn" href={`/api/w/${ws}/export`}>
          Export workspace JSON (schema v1)
        </a>
        <select aria-label="Table to export" value={csvKind} onChange={(e) => setCsvKind(e.target.value)}>
          {meta.kinds.map((k) => (
            <option key={k.name}>{k.name}</option>
          ))}
        </select>
        <a className="btn" href={`/api/w/${ws}/export/${csvKind}.csv`}>
          Export {csvKind} CSV
        </a>
      </div>

      {canManageWorkspace ? (
        <>
          <h2>Import</h2>
          <p className="small muted">
            Imports run the same validation and safety rules as the UI. A refused import lists every refused
            row and applies nothing. Imported tier confirmations arrive "imported, unconfirmed".
          </p>
          <div className="row">
            <label>
              Workspace JSON{" "}
              <input
                type="file"
                accept=".json,application/json"
                onChange={(e) => e.target.files?.[0] && upload(`/api/w/${ws}/import`, e.target.files[0])}
              />
            </label>
            <label>
              {csvKind} CSV{" "}
              <input
                type="file"
                accept=".csv,text/csv"
                onChange={(e) =>
                  e.target.files?.[0] && upload(`/api/w/${ws}/import/${csvKind}.csv`, e.target.files[0])
                }
              />
            </label>
          </div>
          {done && <Status s="pass" label={done} />}
          <RefusedList rows={refused} />
          <h2>Reset to seed</h2>
          <button disabled={countsAction.busy} onClick={() => loadCounts(setCounts)}>
            Reset to seed…
          </button>
          <RefusalBox r={countsAction.refusal} onClose={countsAction.clear} />
          {counts && (
            <Dialog title="Reset this workspace to the seed?" onClose={() => setCounts(null)}>
              <p>
                This replaces {counts.ucas} UCAs, {counts.lossScenarios} loss scenarios, {counts.experiments}{" "}
                experiments, {counts.versions} design-of-record versions, {counts.evidence} evidence records
                and {counts.personas} personas. Export first if you want to keep them.
              </p>
              <p>
                The audit trail is kept: its {counts.auditEntries} entries stay, and the reset is logged with
                your persona, role and time.
              </p>
              <div className="row">
                <ActionButton
                  primary
                  label="Reset to seed"
                  onClick={() => call("POST", `/api/w/${ws}/reset`).then(() => setCounts(null))}
                />
                <button onClick={() => setCounts(null)}>Cancel</button>
              </div>
            </Dialog>
          )}
          <h2>Delete workspace</h2>
          <p className="small muted">
            Deletes this workspace now: its data, its audit trail and its link. This cannot be undone.
          </p>
          <div className="row">
            <a className="btn" href={`/api/w/${ws}/export`}>
              Export first
            </a>
            <button disabled={countsAction.busy} onClick={() => loadCounts(setDelCounts)}>
              Delete workspace…
            </button>
          </div>
          {delCounts && (
            <Dialog title="Delete this workspace?" onClose={() => setDelCounts(null)}>
              <p>
                This deletes {delCounts.ucas} UCAs, {delCounts.lossScenarios} loss scenarios,{" "}
                {delCounts.experiments} experiments, {delCounts.evidence} evidence records,{" "}
                {delCounts.personas} personas and {delCounts.auditEntries} audit entries, now and for good.
                The link stops working.
              </p>
              <div className="row">
                <ActionButton
                  primary
                  label="Delete workspace"
                  onClick={() =>
                    call("DELETE", `/api/w/${ws}`).then(() => {
                      window.location.assign("/console");
                    })
                  }
                />
                <button onClick={() => setDelCounts(null)}>Cancel</button>
              </div>
            </Dialog>
          )}
        </>
      ) : (
        <p className="small muted">Import, reset and delete need an {roleNames(managers, " or ")} persona.</p>
      )}
      <RefusalBox r={refusal} onClose={() => setRefusal(null)} />
    </>
  );
}
