import { useEffect, useState, type ReactNode } from "react";
import { Link } from "react-router-dom";
import { ApiError, call } from "../api";
import { useWs } from "../store";
import type { Impact, Refusal } from "../types";

// Status: a chip with a shape glyph and the plain word on a tinted ground.
// Shape and word carry the meaning; colour only speeds up the scan.
const statusMap: Record<string, { shape: "check" | "dot" | "square" | "tri" | "ring"; color: string }> = {
  pass: { shape: "check", color: "green" }, confirmed: { shape: "check", color: "green" }, validated: { shape: "check", color: "green" },
  "validated-commissioning": { shape: "check", color: "green" }, "validated-disturbance": { shape: "check", color: "green" },
  evidenced: { shape: "check", color: "green" }, "meets target": { shape: "check", color: "green" }, ok: { shape: "check", color: "green" },
  completed: { shape: "check", color: "green" }, done: { shape: "check", color: "green" }, promoted: { shape: "check", color: "green" }, current: { shape: "check", color: "green" },
  "in-progress": { shape: "dot", color: "amber" }, proposed: { shape: "dot", color: "amber" }, stale: { shape: "tri", color: "amber" }, slowed: { shape: "dot", color: "amber" },
  ticket: { shape: "dot", color: "amber" }, "below target": { shape: "tri", color: "amber" }, pending: { shape: "dot", color: "amber" }, "imported-unconfirmed": { shape: "ring", color: "amber" },
  "awaiting-confirmation": { shape: "ring", color: "amber" }, "unverified-only": { shape: "ring", color: "amber" }, unverified: { shape: "ring", color: "amber" }, running: { shape: "dot", color: "amber" },
  inconclusive: { shape: "ring", color: "grey" }, "not-triggered": { shape: "ring", color: "grey" }, "no data": { shape: "ring", color: "grey" }, draft: { shape: "ring", color: "grey" },
  ready: { shape: "dot", color: "green" }, planned: { shape: "ring", color: "grey" }, hypothesis: { shape: "ring", color: "grey" }, ran: { shape: "dot", color: "green" }, "blast-radius": { shape: "dot", color: "amber" },
  fail: { shape: "square", color: "red" }, refused: { shape: "square", color: "red" }, gap: { shape: "square", color: "red" }, held: { shape: "square", color: "red" },
  exhausted: { shape: "square", color: "red" }, page: { shape: "square", color: "red" }, unvalidated: { shape: "square", color: "red" }, aborted: { shape: "square", color: "red" },
  active: { shape: "square", color: "red" }, clear: { shape: "check", color: "green" }, "not reproduced": { shape: "square", color: "red" }, reproduced: { shape: "check", color: "green" },
};

export function Glyph({ shape, color }: { shape: string; color: string }) {
  const cls = color === "current" ? "glyph" : `glyph g-${color}`;
  const stroke = color === "current" ? "currentColor" : `var(--${color === "grey" ? "muted" : color})`;
  switch (shape) {
    case "check":
      return <svg className={cls} viewBox="0 0 10 10" aria-hidden="true"><path d="M1 5.2 4 8 9 1.8" stroke="currentColor" fill="none" strokeWidth="2" style={{ stroke, fill: "none" }} /></svg>;
    case "square":
      return <svg className={cls} viewBox="0 0 10 10" aria-hidden="true"><rect x="1" y="1" width="8" height="8" /></svg>;
    case "tri":
      return <svg className={cls} viewBox="0 0 10 10" aria-hidden="true"><path d="M5 0.5 9.5 9.5h-9z" /></svg>;
    case "ring":
      return <svg className={cls} viewBox="0 0 10 10" aria-hidden="true"><circle cx="5" cy="5" r="3.6" fill="none" strokeWidth="1.6" style={{ stroke, fill: "none" }} /></svg>;
    default:
      return <svg className={cls} viewBox="0 0 10 10" aria-hidden="true"><circle cx="5" cy="5" r="4" /></svg>;
  }
}

const tone: Record<string, string> = { green: "ok", amber: "warn", red: "crit", grey: "" };

// Severity tones for chips and attention rows: crit = act now, warn = needs
// attention soon, info = being handled, ok = fine.
export type Tone = "crit" | "warn" | "info" | "ok" | "";

export function Chip({ tone: t, shape, children, large }: { tone: Tone; shape?: string; children: ReactNode; large?: boolean }) {
  const sh = shape ?? (t === "crit" ? "square" : t === "warn" ? "tri" : t === "ok" ? "check" : t === "info" ? "ring" : "dot");
  return (
    <span className={`chip ${t}${large ? " lg" : ""}`}>
      <Glyph shape={sh} color="current" />
      <span>{children}</span>
    </span>
  );
}

export function Status({ s, label }: { s: string; label?: string }) {
  const m = statusMap[s] ?? { shape: "dot", color: "grey" };
  return <Chip tone={tone[m.color] as Tone} shape={m.shape}>{label ?? s.replace(/-/g, " ")}</Chip>;
}

export function Tier({ t }: { t: string }) {
  const shape = t === "simulation-only" ? "square" : t === "gameday" ? "tri" : "dot";
  return <Chip tone="" shape={shape}>{t === "gameday" ? "GameDay" : t.replace("-", " ")}</Chip>;
}

// fmtDuration renders milliseconds the way people say them: 150 ms, 90 s,
// 10 min, 2 h.
export function fmtDuration(ms: number): string {
  const a = Math.abs(ms);
  const trim = (x: number) => String(Math.round(x * 10) / 10);
  if (a < 1000) return `${trim(ms)} ms`;
  if (a < 60_000) return `${trim(ms / 1000)} s`;
  if (a < 3_600_000) return `${trim(ms / 60_000)} min`;
  return `${trim(ms / 3_600_000)} h`;
}

// Num renders a number with its unit and a source tooltip (R59).
export function Num({ v, unit, src, digits }: { v: number | null | undefined; unit?: string; src?: string; digits?: number }) {
  if (v === null || v === undefined || Number.isNaN(v)) return <span className="muted">no data</span>;
  let txt = digits !== undefined ? v.toFixed(digits) : String(Math.round(v * 1000) / 1000);
  let u = unit;
  // Durations and flags read as words, not raw units: 600000 ms is 10 min.
  if (unit === "bool") { txt = v ? "yes" : "no"; u = undefined; }
  else if (unit === "count") u = undefined;
  else if (unit === "ms" && Math.abs(v) >= 1000) { txt = fmtDuration(v); u = undefined; }
  else if (unit === "s" && Math.abs(v) >= 60) { txt = fmtDuration(v * 1000); u = undefined; }
  const body = (
    <>
      <span className="num">{txt}</span>
      {u && <span className="unit">{u}</span>}
    </>
  );
  if (!src) return <span>{body}</span>;
  return (
    <span className="src" tabIndex={0} data-src={src} aria-label={`${txt} ${unit ?? ""}. Source: ${src}`}>
      {body}
    </span>
  );
}

export function fmtTime(ms?: number) {
  if (!ms) return "—";
  return new Date(ms).toISOString().replace("T", " ").slice(0, 16) + " UTC";
}

export function routeFor(id: string, base: string): string {
  if (/^v\d+$/.test(id)) return `${base}/design-of-record#${id}`;
  const p = id.split("-")[0];
  switch (p) {
    case "UCA": return `${base}/ucas/${id}`;
    case "EXP": return `${base}/experiments/${id}`;
    case "GD": return `${base}/gamedays/${id}`;
    case "INC": return `${base}/incidents/${id}`;
    case "AS": return `${base}/assertions#${id}`;
    case "F": return `${base}/faults#${id}`;
    case "EV": case "TR": case "RQ": return `${base}/evidence#${id}`;
    case "N": case "CA": case "FB": return `${base}/control-structure#${id}`;
    case "SLO": return `${base}/slos#${id}`;
    case "H": case "L": case "LS": return `${base}/traceability#${id}`;
    case "RO": case "EVT": return `${base}/deploy-safety`;
    default: return `${base}/`;
  }
}

export function Id({ id }: { id: string }) {
  const { base } = useWs();
  return <Link className="mono" to={routeFor(id, base)}>{id}</Link>;
}

export function Ids({ ids }: { ids: string[] | null | undefined }) {
  if (!ids || ids.length === 0) return <span className="muted">none</span>;
  return <span className="idlist">{ids.map((i) => <Id key={i} id={i} />)}</span>;
}

export function RefusalBox({ r, onClose }: { r: Refusal | null; onClose?: () => void }) {
  if (!r) return null;
  return (
    <div className="refusal" role="alert">
      <div>
        Refused: rule <span className="rule">{r.ruleId}</span> — {r.message}
        {r.line ? <span className="mono"> (line {r.line})</span> : null}
      </div>
      <div className="muted small">To make it allowed: {r.fix}</div>
      {onClose && <button className="link small" onClick={onClose}>Dismiss</button>}
    </div>
  );
}

export function RefusedList({ rows }: { rows: Refusal[] | null }) {
  if (!rows) return null;
  return (
    <div className="refusal" role="alert">
      <div>Import refused; nothing was applied. {rows.length} row(s):</div>
      <ul>{rows.map((r, i) => <li key={i}><span className="rule">{r.ruleId}</span> {r.target && <span className="mono">{r.target}</span>} — {r.message}. <span className="muted">{r.fix}</span></li>)}</ul>
    </div>
  );
}

export function toRefusal(e: unknown): Refusal {
  if (e instanceof ApiError && e.refusal) return e.refusal;
  return { ruleId: "error", message: (e as Error).message, fix: "retry; if it persists, reset the workspace" };
}

// useAction runs a write and captures its refusal for in-place display.
export function useAction() {
  const [refusal, setRefusal] = useState<Refusal | null>(null);
  const [busy, setBusy] = useState(false);
  const run = async (f: () => Promise<unknown>) => {
    setBusy(true);
    setRefusal(null);
    try {
      await f();
      return true;
    } catch (e) {
      setRefusal(toRefusal(e));
      return false;
    } finally {
      setBusy(false);
    }
  };
  return { refusal, busy, run, clear: () => setRefusal(null) };
}

export function ActionButton({ label, onClick, primary, disabled, title }: { label: string; onClick: () => Promise<unknown>; primary?: boolean; disabled?: boolean; title?: string }) {
  const a = useAction();
  return (
    <span>
      <button className={primary ? "primary" : ""} disabled={disabled || a.busy} title={title} onClick={() => a.run(onClick)}>{label}</button>
      <RefusalBox r={a.refusal} onClose={a.clear} />
    </span>
  );
}

type EditType = "text" | "number" | "bool" | "select" | "ids" | "json" | "textarea";

// PublicNote sits under every free-text field (D19): a workspace link is
// public, so what is typed must be fictional.
export function PublicNote() {
  return <span className="small muted public-note">Public workspace: fictional data only, no real names or details.</span>;
}

// Edit is an in-place editor for one field of one entity (R33, R37).
export function Edit({ kind, id, field, value, type = "text", options, area, unit, src, display, label }: {
  kind: string; id: string; field: string; value: unknown; type?: EditType; options?: string[]; area: string; unit?: string; src?: string; display?: ReactNode; label?: string;
}) {
  const { ws, can } = useWs();
  const [editing, setEditing] = useState(false);
  const [draft, setDraft] = useState("");
  const a = useAction();
  const allowed = can(area);
  const shown = display ?? (type === "number" ? <Num v={value as number} unit={unit} src={src} /> : type === "bool" ? String(value) : type === "ids" ? <Ids ids={value as string[]} /> : type === "json" ? <code>{JSON.stringify(value)}</code> : <span>{String(value ?? "")}</span>);
  const start = () => {
    setDraft(type === "ids" ? ((value as string[]) ?? []).join(", ") : type === "json" ? JSON.stringify(value, null, 1) : String(value ?? ""));
    a.clear();
    setEditing(true);
  };
  const parse = (): unknown => {
    switch (type) {
      case "number": return draft.trim() === "" ? NaN : Number(draft);
      case "bool": return draft === "true";
      case "ids": return draft.split(",").map((s) => s.trim()).filter(Boolean);
      case "json": return JSON.parse(draft);
      default: return draft;
    }
  };
  const save = async () => {
    let v: unknown;
    try {
      v = parse();
    } catch (e) {
      a.run(() => Promise.reject(new Error(`not valid JSON: ${(e as Error).message}`)));
      return;
    }
    const ok = await a.run(() => call("PATCH", `/api/w/${ws}/entities/${kind}/${id}`, { [field]: v }));
    if (ok) setEditing(false);
  };
  if (!editing) {
    return (
      <span className="inline-edit">
        {shown}
        {allowed && <button className="editbtn" aria-label={`Edit ${label ?? field} of ${id}`} title="Edit" onClick={start}>✎</button>}
      </span>
    );
  }
  const onKey = (e: React.KeyboardEvent) => {
    if (e.key === "Enter" && type !== "textarea" && type !== "json") save();
    if (e.key === "Escape") setEditing(false);
  };
  return (
    <span style={{ display: "inline-block", minWidth: 200 }}>
      <span className="inline-edit">
        {type === "select" || type === "bool" ? (
          <select autoFocus aria-label={label ?? field} value={draft} onChange={(e) => setDraft(e.target.value)} onKeyDown={onKey}>
            {(type === "bool" ? ["true", "false"] : options ?? []).map((o) => <option key={o} value={o}>{o}</option>)}
          </select>
        ) : type === "textarea" || type === "json" ? (
          <textarea autoFocus aria-label={label ?? field} rows={type === "json" ? 6 : 3} value={draft} onChange={(e) => setDraft(e.target.value)} onKeyDown={onKey} />
        ) : (
          <input autoFocus aria-label={label ?? field} value={draft} size={type === "number" ? 8 : 30} onChange={(e) => setDraft(e.target.value)} onKeyDown={onKey} />
        )}
        {unit && <span className="unit">{unit}</span>}
        <button className="primary" disabled={a.busy} onClick={save}>Save</button>
        <button onClick={() => setEditing(false)}>Cancel</button>
      </span>
      {(type === "text" || type === "textarea" || type === "json") && <PublicNote />}
      <RefusalBox r={a.refusal} />
    </span>
  );
}

export function Crumbs({ items }: { items: { label: string; to?: string }[] }) {
  return (
    <nav className="crumbs" aria-label="Breadcrumb">
      {items.map((it, i) => (
        <span key={i}>
          {i > 0 && " / "}
          {it.to ? <Link to={it.to}>{it.label}</Link> : <span aria-current="page">{it.label}</span>}
        </span>
      ))}
    </nav>
  );
}

export function Dialog({ title, children, onClose }: { title: string; children: ReactNode; onClose: () => void }) {
  return (
    <div className="dialog-backdrop" onClick={onClose} onKeyDown={(e) => e.key === "Escape" && onClose()}>
      <div className="dialog" role="dialog" aria-modal="true" aria-label={title} onClick={(e) => e.stopPropagation()}>
        <h2 style={{ marginTop: 0 }}>{title}</h2>
        {children}
      </div>
    </div>
  );
}

export function StaleFlag({ id }: { id: string }) {
  const { derived } = useWs();
  const r = derived.stale[id];
  if (!r) return null;
  return (
    <span title={r.join("; ")}>
      <Status s="stale" />
    </span>
  );
}

export function AddButton({ kind, area, label, fields }: { kind: string; area: string; label: string; fields?: Record<string, unknown> }) {
  const { ws, can } = useWs();
  if (!can(area)) return null;
  return <ActionButton label={label} onClick={() => call("POST", `/api/w/${ws}/entities/${kind}`, fields ?? {})} />;
}

export function DeleteButton({ kind, id, area, what }: { kind: string; id: string; area: string; what?: string }) {
  const { ws, can } = useWs();
  const [confirm, setConfirm] = useState(false);
  const a = useAction();
  if (!can(area)) return null;
  return (
    <>
      <button className="link small" onClick={() => setConfirm(true)} aria-label={`Delete ${id}`}>Delete</button>
      {confirm && (
        <Dialog title={`Delete ${id}?`} onClose={() => setConfirm(false)}>
          <p>This removes 1 {what ?? kind}. Anything that still references {id} will refuse the delete and name itself.</p>
          <RefusalBox r={a.refusal} />
          <div className="row">
            <button className="primary" onClick={async () => { if (await a.run(() => call("DELETE", `/api/w/${ws}/entities/${kind}/${id}`))) setConfirm(false); }}>Delete {id}</button>
            <button onClick={() => setConfirm(false)}>Cancel</button>
          </div>
        </Dialog>
      )}
    </>
  );
}

// ConfirmSheet is every human sign-off: it shows what the change does before
// it is made, and it will not confirm without a one-line reason (R62).
export function ConfirmSheet({ title, intro, previewUrl, actions, onClose }: {
  title: string; intro: ReactNode; previewUrl?: string;
  actions: { label: string; primary?: boolean; run: (rationale: string) => Promise<unknown> }[]; onClose: () => void;
}) {
  const [why, setWhy] = useState("");
  const [impact, setImpact] = useState<Impact | null>(null);
  const [previewErr, setPreviewErr] = useState<Refusal | null>(null);
  const a = useAction();
  useEffect(() => {
    if (!previewUrl) return;
    call<Impact>("GET", previewUrl).then(setImpact, (e) => setPreviewErr(toRefusal(e)));
  }, [previewUrl]);
  const ready = why.trim().length > 0;
  return (
    <div className="dialog-backdrop" onClick={onClose} onKeyDown={(e) => e.key === "Escape" && onClose()}>
      <div className="dialog sheet" role="dialog" aria-modal="true" aria-label={title} onClick={(e) => e.stopPropagation()}>
        <h2 style={{ marginTop: 0 }}>{title}</h2>
        {intro}
        {previewUrl && (
          <div className="impact" aria-live="polite">
            <strong>What this changes</strong>
            {previewErr ? <RefusalBox r={previewErr} /> : !impact ? <div className="muted small" role="status">Working out the impact…</div> : <ImpactList im={impact} />}
          </div>
        )}
        <label htmlFor="confirm-why" style={{ display: "block", marginTop: 8 }}>Why? One sentence, recorded with your name and role</label>
        <textarea id="confirm-why" rows={2} value={why} autoFocus onChange={(e) => setWhy(e.target.value)} placeholder="e.g. Touches the PCS; keep it in the twin until commissioning data validates the model." />
        <PublicNote />
        <RefusalBox r={a.refusal} onClose={a.clear} />
        <div className="row" style={{ marginTop: 10 }}>
          {actions.map((x) => (
            <button key={x.label} className={x.primary ? "primary" : ""} disabled={!ready || a.busy || !!previewErr}
              onClick={async () => { if (await a.run(() => x.run(why))) onClose(); }}>{x.label}</button>
          ))}
          <button onClick={onClose}>Cancel</button>
          {!ready && <span className="small muted">Add a reason to enable</span>}
        </div>
      </div>
    </div>
  );
}

function metricWord(state: string) {
  return state === "meets" ? "meets target" : state === "below" ? "below target" : state === "at-risk" ? "at risk" : state === "not-evaluated" ? "not evaluated" : "no data";
}

export function ImpactList({ im }: { im: Impact }) {
  const fmt = (v: number | null, unit: string) => (v === null ? "no data" : `${Math.round(v * 10) / 10}${unit === "%" ? " %" : ""}`);
  const nothing = !im.newVersion && im.newlyStale.length === 0 && im.metrics.length === 0;
  return (
    <ul>
      {nothing && <li>No scorecard or staleness change; the decision is recorded in the audit trail.</li>}
      {im.newVersion ? <li>Creates design-of-record <span className="mono">v{im.newVersion}</span>, not yet twin-validated.</li> : null}
      {im.newlyStale.length > 0 && <li>Makes {im.newlyStale.length} item(s) stale until re-analysed: <span className="mono small">{im.newlyStale.slice(0, 8).join(", ")}{im.newlyStale.length > 8 ? " …" : ""}</span></li>}
      {im.metrics.map((m) => (
        <li key={m.id}>{m.label}: {fmt(m.from, m.unit)} → <strong>{fmt(m.to, m.unit)}</strong>{m.fromState !== m.toState && <> ({metricWord(m.fromState)} → {metricWord(m.toState)})</>}</li>
      ))}
    </ul>
  );
}
