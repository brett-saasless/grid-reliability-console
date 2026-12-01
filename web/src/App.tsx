import { useCallback, useEffect, useState } from "react";
import { BrowserRouter, NavLink, Navigate, Route, Routes, useLocation, useNavigate, useParams } from "react-router-dom";
import { call } from "./api";
import { ActionButton, RefusalBox, useAction } from "./components/ui";
import { WorkspaceProvider, lastPersona, useWs } from "./store";
import sre from "./avatars/sre.svg";
import infra from "./avatars/infra.svg";
import cee from "./avatars/controls-ee.svg";
import svc from "./avatars/service-team.svg";
import comp from "./avatars/compliance.svg";
import lead from "./avatars/leadership.svg";
import prod from "./avatars/product.svg";
import Dashboard, { ReliabilityDashboard } from "./pages/Dashboard";
import { AskMe } from "./components/AskMe";
import ControlStructure from "./pages/ControlStructure";
import { UCADetail, UCAs } from "./pages/UCAs";
import { ExperimentDetail, Experiments } from "./pages/Experiments";
import Faults from "./pages/Faults";
import Assertions from "./pages/Assertions";
import { GameDayDetail, GameDays } from "./pages/GameDays";
import Traceability from "./pages/Traceability";
import SLOs from "./pages/SLOs";
import { IncidentDetail, Incidents } from "./pages/Incidents";
import Evidence from "./pages/Evidence";
import Commissioning from "./pages/Commissioning";
import DeploySafety from "./pages/DeploySafety";
import DesignOfRecord from "./pages/DesignOfRecord";
import Audit from "./pages/Audit";
import { Method } from "./pages/Static";
import { roleLabel } from "./roles";
import Settings from "./pages/Settings";

export const avatars: Record<string, string> = { sre, infra, "controls-ee": cee, "service-team": svc, compliance: comp, leadership: lead, product: prod };

function useTheme() {
  const [theme, setTheme] = useState(() => localStorage.getItem("gridrc.theme") ?? (window.matchMedia?.("(prefers-color-scheme: dark)").matches ? "dark" : "light"));
  useEffect(() => {
    document.documentElement.dataset.theme = theme;
    localStorage.setItem("gridrc.theme", theme);
  }, [theme]);
  return [theme, setTheme] as const;
}

function Banner() {
  return <div className="banner" role="note">FICTIONAL DATA — every company, site, utility, person and number here is invented for a work sample. No real equipment is connected.</div>;
}

function Landing() {
  const nav = useNavigate();
  const a = useAction();
  const existing = document.cookie.split("; ").find((c) => c.startsWith("gridrc_ws="))?.split("=")[1];
  useEffect(() => {
    if (existing) nav(`/w/${existing}`, { replace: true });
  }, [existing, nav]);
  return (
    <>
      <Banner />
      <div className="landing">
        <h1>Grid Reliability Console</h1>
        <p className="muted">A work sample: STPA-grounded reliability testing for a fictional grid-interactive data center developer, Fenmoor Compute.</p>
        <p>It traces one chain from hazard to evidence:</p>
        <ol className="small">
          <li>control structure → unsafe control action → loss scenario</li>
          <li>→ human-confirmed tier (software chaos, GameDay, simulation-only)</li>
          <li>→ chaos-twin experiment → temporal assertion result → design change → evidence</li>
        </ol>
        <p>Your workspace is your own copy of the seed. Edit anything, break it, and reset it. Nothing is created until you press the button.</p>
        <p className="small">On the hosted site, anyone with your workspace link can open it, so type only made-up data. Idle workspaces are deleted after 30 days. Export is one click in Settings, and a keep pin exempts a workspace. You can delete yours at any time.</p>
        <div className="avatar-row" aria-label="Personas you can act as">
          {Object.entries(avatars).map(([r, src]) => (
            <figure key={r}><img src={src} alt="" width={56} height={56} /><figcaption>{roleLabel[r]}</figcaption></figure>
          ))}
        </div>
        <button className="primary" disabled={a.busy} onClick={() => a.run(async () => {
          const r = await call<{ id: string }>("POST", "/api/workspaces");
          nav(`/w/${r.id}`);
        })}>{a.busy ? "Seeding workspace…" : "Start my workspace"}</button>
        <RefusalBox r={a.refusal} />
      </div>
    </>
  );
}

const nav: [string, [string, string][]][] = [
  ["Hazard model", [["control-structure", "Control structure"], ["ucas", "UCAs"], ["traceability", "Traceability"], ["assertions", "Assertions"]]],
  ["Experiments", [["experiments", "Experiments"], ["faults", "Fault library"], ["gamedays", "GameDays"], ["design-of-record", "Design of record"]]],
  ["Evidence", [["commissioning", "Plant & commissioning"], ["evidence", "Evidence ledger"], ["slos", "SLOs"], ["incidents", "Incidents"], ["deploy-safety", "Deploy safety"]]],
  ["Workspace", [["audit", "Audit trail"], ["settings", "Settings"], ["method", "Method and sources"]]],
];

function PersonaPicker() {
  const { state, persona, switchPersona } = useWs();
  const [open, setOpen] = useState(false);
  return (
    <div style={{ position: "relative" }}>
      <button className="persona" style={{ border: "none", background: "none" }} aria-haspopup="menu" aria-expanded={open} onClick={() => setOpen(!open)}>
        <img src={avatars[persona.role]} alt="" width={28} height={28} style={{ borderRadius: "50%" }} />
        <span className="who" style={{ textAlign: "left" }}>
          <div>{persona.name}</div>
          <div className="role">{roleLabel[persona.role]}</div>
        </span>
      </button>
      {open && (
        <div className="menu" role="menu" onKeyDown={(e) => e.key === "Escape" && setOpen(false)}>
          <div className="muted small" style={{ padding: "2px 6px 6px" }}>Act as (mock sign-in, no password). Role demo, not access control.</div>
          {state.personas.map((p) => (
            <button key={p.id} className="item" role="menuitem" aria-current={p.id === persona.id} onClick={async () => { await switchPersona(p.id); setOpen(false); }}>
              <img src={avatars[p.role]} alt="" width={24} height={24} style={{ borderRadius: "50%" }} />
              <span>{p.name} <span className="muted small">· {roleLabel[p.role]}</span></span>
            </button>
          ))}
        </div>
      )}
    </div>
  );
}

function JobBar() {
  const { job } = useWs();
  if (!job) return null;
  const pct = job.total ? Math.round((job.done / job.total) * 100) : 0;
  return (
    <span className="jobbar" role="status" aria-live="polite">
      {job.label}: {job.status}{job.status === "queued" && job.position ? ` (position ${job.position})` : ""}
      {job.status === "running" && <> <span className="progress" aria-hidden="true"><div style={{ width: `${pct}%` }} /></span> {job.done}/{job.total} runs</>}
      {job.error && <span> — {job.error}</span>}
    </span>
  );
}

function Shell({ theme, setTheme }: { theme: string; setTheme: (t: string) => void }) {
  const { state, base, derived, ws, info, meta, lastChange } = useWs();
  return (
    <>
      <a className="skip" href="#main">Skip to content</a>
      <Banner />
      <header className="topbar">
        <span className="ws">{state.meta.company}</span>
        <span className="muted small mono">{state.meta.name} · head v{derived.headVersion}</span>
        <JobBar />
        <span className="spacer" />
        {lastChange && <span className="small muted" aria-live="polite">Last change: {lastChange.summary}{lastChange.ids.length ? ` (${lastChange.ids.length} derived items updated)` : ""}</span>}
        <ActionButton label="Re-analyse" onClick={() => call("POST", `/api/w/${ws}/reanalyse`)} title="Re-run every linked simulation experiment on the current design. Edits also trigger this on their own." />
        <button onClick={() => setTheme(theme === "dark" ? "light" : "dark")} aria-label="Toggle light or dark mode">{theme === "dark" ? "Light" : "Dark"}</button>
        {meta.askme && <AskMe ws={ws} />}
        <PersonaPicker />
      </header>
      {!meta.local && <div className="notice small">{info.pinned
        ? "This workspace is pinned to keep, so it is never deleted for being idle."
        : `Idle workspaces are deleted after ${meta.idleDays} days; this one is deleted ${new Date(info.expiresAtMs).toISOString().slice(0, 10)} unless you open it again. Export or pin it in Settings.`}</div>}
      <div className="layout">
        <nav className="rail" aria-label="Sections">
          <NavLink className="top" to={base} end>Dashboard</NavLink>
          {nav.map(([group, items]) => (
            <section key={group}>
              <h4>{group}</h4>
              <ul>
                {items.map(([path, label]) => <li key={path}><NavLink to={`${base}/${path}`}>{label}</NavLink></li>)}
              </ul>
            </section>
          ))}
        </nav>
        <main id="main" tabIndex={-1}>
          <Routes>
            <Route index element={<Dashboard />} />
            <Route path="reliability" element={<ReliabilityDashboard />} />
            <Route path="control-structure" element={<ControlStructure />} />
            <Route path="ucas" element={<UCAs />} />
            <Route path="ucas/:id" element={<UCADetail />} />
            <Route path="experiments" element={<Experiments />} />
            <Route path="experiments/:id" element={<ExperimentDetail />} />
            <Route path="faults" element={<Faults />} />
            <Route path="assertions" element={<Assertions />} />
            <Route path="gamedays" element={<GameDays />} />
            <Route path="gamedays/:id" element={<GameDayDetail />} />
            <Route path="traceability" element={<Traceability />} />
            <Route path="slos" element={<SLOs />} />
            <Route path="incidents" element={<Incidents />} />
            <Route path="incidents/:id" element={<IncidentDetail />} />
            <Route path="commissioning" element={<Commissioning />} />
            <Route path="evidence" element={<Evidence />} />
            <Route path="deploy-safety" element={<DeploySafety />} />
            <Route path="design-of-record" element={<DesignOfRecord />} />
            <Route path="audit" element={<Audit />} />
            <Route path="method" element={<Method />} />
            <Route path="settings" element={<Settings />} />
            <Route path="*" element={<p>Unknown page.</p>} />
          </Routes>
        </main>
      </div>
    </>
  );
}

// A workspace link without a persona opens as the one last used here.
function BareWorkspace() {
  const { ws, "*": rest } = useParams();
  const loc = useLocation();
  return <Navigate replace to={`/w/${ws}/as/${lastPersona(ws!)}${rest ? `/${rest}` : ""}${loc.search}${loc.hash}`} />;
}

function WorkspaceRoute({ theme, setTheme }: { theme: string; setTheme: (t: string) => void }) {
  const { ws, persona } = useParams();
  const nav = useNavigate();
  const loc = useLocation();
  // go keeps the page and its anchor, and swaps only the persona segment.
  const go = useCallback((id: string, replace?: boolean) => {
    nav(loc.pathname.replace(/^(\/w\/[^/]+\/as\/)[^/]+/, `$1${encodeURIComponent(id)}`) + loc.search + loc.hash, { replace });
  }, [nav, loc]);
  return (
    <WorkspaceProvider ws={ws!} personaId={persona!} go={go} fallback={(err) => (
      <><Banner /><div className="landing">{err ? <><h1>Workspace unavailable</h1><p>{err}</p><p><a href="/" onClick={() => { document.cookie = "gridrc_ws=; Max-Age=0; path=/"; }}>Start a new workspace</a></p></> : <p className="muted" role="status">Loading workspace…</p>}</div></>
    )}>
      <Shell theme={theme} setTheme={setTheme} />
    </WorkspaceProvider>
  );
}

export default function App() {
  const [theme, setTheme] = useTheme();
  return (
    <BrowserRouter>
      <Routes>
        <Route path="/" element={<Landing />} />
        <Route path="/w/:ws/as/:persona/*" element={<WorkspaceRoute theme={theme} setTheme={setTheme} />} />
        <Route path="/w/:ws/*" element={<BareWorkspace />} />
        <Route path="*" element={<Navigate to="/" replace />} />
      </Routes>
    </BrowserRouter>
  );
}
