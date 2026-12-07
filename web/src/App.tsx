import { useCallback, useEffect, useRef, useState, type ReactNode } from "react";
import {
  BrowserRouter,
  Link,
  NavLink,
  Navigate,
  Route,
  Routes,
  useLocation,
  useNavigate,
  useParams,
} from "react-router-dom";
import { call } from "./api";
import { WORKSPACE_COOKIE, workspaceFromCookie } from "./workspaceGone";
import { WorkspaceGoneNotice } from "./components/WorkspaceGone";
import { crumbsFor, navGroups } from "./routes";
import { Crumbs } from "./components/Links";
import { ActionButton } from "./components/Actions";
import { StartWorkspace } from "./components/StartWorkspace";
import { RefusalBox } from "./components/Refusal";
import { useAction } from "./hooks/useAction";
import {
  WorkspaceProvider,
  lastPersona,
  loadMeta,
  localArea,
  readStored,
  useWorkspace,
  writeStored,
} from "./store";
import sre from "./avatars/sre.svg";
import infra from "./avatars/infra.svg";
import controlsEE from "./avatars/controls-ee.svg";
import serviceTeam from "./avatars/service-team.svg";
import compliance from "./avatars/compliance.svg";
import leadership from "./avatars/leadership.svg";
import product from "./avatars/product.svg";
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
import { roleLabel, roleName } from "./roles";
import Settings from "./pages/Settings";
import type { Role } from "./types";
import { fmtDate } from "./components/format";
import Assumptions from "./pages/Assumptions";
import Glossary from "./pages/Glossary";
import FrontDoor from "./pages/FrontDoor";
import Trail from "./pages/Trail";
import Brief from "./pages/Brief";
import { Term } from "./components/Term";
import { GuideContext } from "./guideContext";
import { useHashScroll } from "./useHashScroll";
import { StartHere } from "./components/StartHere";
import { GUIDE_KEY, SRE_STEPS, currentStep, guideHidden, useGuide } from "./startHere";
import { CONSOLE_LANDING_LINE, SRE_GUIDE_HEADING, SRE_GUIDE_PAYOFF, SRE_PERSONA } from "./copy";

export const avatars: Record<Role, string> = {
  sre,
  infra,
  "controls-ee": controlsEE,
  "service-team": serviceTeam,
  compliance,
  leadership,
  product,
};

type Theme = "light" | "dark";
const THEME_KEY = "gridrc.theme";

function useTheme() {
  const [theme, setTheme] = useState<Theme>(() => {
    const stored = readStored(localArea(), THEME_KEY);
    if (stored === "light" || stored === "dark") return stored;
    return window.matchMedia?.("(prefers-color-scheme: dark)").matches ? "dark" : "light";
  });
  useEffect(() => {
    document.documentElement.dataset.theme = theme;
    writeStored(localArea(), THEME_KEY, theme);
  }, [theme]);
  return [theme, setTheme] as const;
}

function Banner() {
  return (
    <div className="banner" role="note">
      FICTIONAL DATA — every company, site, utility, person and number here is invented for a work sample. No
      real equipment is connected.
    </div>
  );
}

function Landing() {
  const navigate = useNavigate();
  const { search } = useLocation();
  const action = useAction();
  const [retention, setRetention] = useState<{ idleDays: number; ephemeral: boolean } | null>(null);
  const existing = workspaceFromCookie();
  useEffect(() => {
    guideHidden(localArea(), GUIDE_KEY, search); // guide=1 brings a dismissed strip back
  }, [search]);
  useEffect(() => {
    if (existing) navigate(`/w/${existing}${search}`, { replace: true });
  }, [existing, navigate, search]);
  useEffect(() => {
    loadMeta().then(
      (m) => setRetention({ idleDays: m.idleDays, ephemeral: m.ephemeral }),
      () => undefined, // the sentence is simply left out
    );
  }, []);
  const start = () =>
    action.run(async () => {
      const r = await call<{ id: string }>("POST", "/api/workspaces");
      navigate(`/w/${r.id}${search}`);
    });
  return (
    <>
      <Banner />
      <div className="landing">
        <h1>Grid Reliability Console</h1>
        <p>{CONSOLE_LANDING_LINE}</p>
        <p className="small">
          <Link to="/brief">Internal product brief</Link> · <Link to="/trail">Decision trail</Link> ·{" "}
          <Link to="/assumptions">Assumptions</Link>
        </p>
        <p className="muted">
          A work sample: reliability testing grounded in a systematic safety analysis for a fictional
          grid-interactive data center developer, Fenmoor Compute.
        </p>
        <p>
          It traces one chain from <Term id="hazard" /> to evidence:
        </p>
        <ol className="small">
          <li>
            control structure → <Term id="uca" /> → <Term id="ls" />
          </li>
          <li>
            → human-confirmed <Term id="tier" /> (software chaos, <Term id="gameday" />, simulation-only)
          </li>
          <li>
            → experiment in the <Term id="twin" /> → assertion result → design change → evidence
          </li>
        </ol>
        <p>
          Your workspace is your own copy of the seed. Edit anything, break it, and reset it. Nothing is
          created until you press the button.
        </p>
        <p>
          Switching persona changes <Term id="signoff" />.
        </p>
        <p className="small">
          On the hosted site, anyone with your workspace link can open it, so type only made-up data.
          {!retention?.ephemeral &&
            `${retention ? ` Idle workspaces are deleted after ${retention.idleDays} days.` : ""} Export is one click in Settings, and a keep pin exempts a workspace. You can delete yours at any time.`}
        </p>
        <div className="avatar-row" aria-label="Personas you can act as">
          {(Object.entries(avatars) as [Role, string][]).map(([role, src]) => (
            <figure key={role}>
              <img src={src} alt="" width={56} height={56} />
              <figcaption>{role === "sre" ? `${SRE_PERSONA}, SRE` : roleLabel[role]}</figcaption>
            </figure>
          ))}
        </div>
        <StartWorkspace ephemeral={retention?.ephemeral ?? false} busy={action.busy} onStart={start} />
        <RefusalBox r={action.refusal} />
      </div>
    </>
  );
}

// PersonaPicker is a disclosure: a button that shows or hides a list of persona buttons.
// Escape closes it from anywhere on the page.
function PersonaPicker() {
  const { state, persona, switchPersona } = useWorkspace();
  const [open, setOpen] = useState(false);
  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && setOpen(false);
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, [open]);
  return (
    <div className="relative">
      <button
        className="persona bare"
        data-testid="persona-menu"
        aria-expanded={open}
        aria-controls="persona-list"
        onClick={() => setOpen(!open)}
      >
        <img src={avatars[persona.role]} alt="" width={28} height={28} className="round" />
        <span className="who text-left">
          <div>{persona.name}</div>
          <div className="role">{roleName(persona.role)}</div>
        </span>
      </button>
      {open && (
        <div className="menu" id="persona-list" data-testid="persona-list">
          <div className="muted small menu-note">
            Act as (mock sign-in, no password). Role demo, not access control.
          </div>
          {state.personas.map((p) => (
            <button
              key={p.id}
              className="item"
              aria-current={p.id === persona.id}
              onClick={async () => {
                await switchPersona(p.id).catch(() => undefined); // the URL stays on the current persona
                setOpen(false);
              }}
            >
              <img src={avatars[p.role]} alt="" width={24} height={24} className="round" />
              <span>
                {p.name} <span className="muted small">· {roleName(p.role)}</span>
              </span>
            </button>
          ))}
        </div>
      )}
    </div>
  );
}

function JobBar() {
  const { job } = useWorkspace();
  if (!job) return null;
  const pct = job.total ? Math.round((job.done / job.total) * 100) : 0;
  return (
    <span className="jobbar" role="status" aria-live="polite" data-testid="job-status">
      {job.label}: {job.status}
      {job.status === "queued" && job.position ? ` (position ${job.position})` : ""}
      {job.status === "running" && (
        <>
          {" "}
          <span className="progress" aria-hidden="true">
            <div style={{ width: `${pct}%` }} />
          </span>{" "}
          {job.done}/{job.total} runs
        </>
      )}
      {job.error && <span> — {job.error}</span>}
    </span>
  );
}

function ExpiryNotice() {
  const { meta, info } = useWorkspace();
  if (meta.local) return null;
  if (meta.ephemeral)
    return (
      <div className="notice small">
        This demo resets when the server restarts or sleeps, often after about 15 quiet minutes. Export from
        Settings to keep your work.
      </div>
    );
  const deletesOn = fmtDate(info.expiresAtMs);
  return (
    <div className="notice small">
      {info.pinned
        ? "This workspace is pinned to keep, so it is never deleted for being idle."
        : `Idle workspaces are deleted after ${meta.idleDays} days; this one is deleted ${deletesOn} unless you open it again. Export or pin it in Settings.`}
    </div>
  );
}

// SectionCrumbs is the app-wide breadcrumb under the header, built from the
// route, so every page shows where it sits.
function SectionCrumbs() {
  const { base } = useWorkspace();
  const { pathname, hash } = useLocation();
  const rest = pathname.startsWith(base) ? pathname.slice(base.length) : pathname;
  return (
    <div className="crumbbar">
      <Crumbs items={crumbsFor(rest, hash, base)} />
    </div>
  );
}

// usePageLabel names the open page for AskMe: its breadcrumb and its path
// inside the workspace, never the workspace ID.
function usePageLabel(): string {
  const { base } = useWorkspace();
  const { pathname, hash } = useLocation();
  const rest = pathname.startsWith(base) ? pathname.slice(base.length) : pathname;
  const crumbs = crumbsFor(rest, hash, base)
    .map((c) => c.label)
    .join(" › ");
  // An anchor is decoded for the crumb, so drop anything the server refuses.
  return Array.from(`${crumbs} (${rest || "/"}${hash})`)
    .filter((ch) => ch >= " " && ch !== "\u007f" && ch !== "<" && ch !== ">")
    .join("");
}

// useTopbarHeight publishes the sticky header's height as --topbar-h, so
// the breadcrumb bar pins just below it even when the header wraps.
function useTopbarHeight() {
  useEffect(() => {
    const bar = document.querySelector<HTMLElement>(".topbar");
    if (!bar || typeof ResizeObserver === "undefined") return;
    const set = () => document.documentElement.style.setProperty("--topbar-h", `${bar.offsetHeight}px`);
    set();
    const ro = new ResizeObserver(set);
    ro.observe(bar);
    return () => ro.disconnect();
  }, []);
}

function Shell({ theme, setTheme }: { theme: Theme; setTheme: (t: Theme) => void }) {
  const { state, base, derived, ws, meta, lastChange } = useWorkspace();
  useTopbarHeight();
  useHashScroll();
  const page = usePageLabel();
  const { pathname, hash, search } = useLocation();
  const guide = useGuide(GUIDE_KEY, search);
  const rest = pathname.startsWith(base) ? pathname.slice(base.length) : pathname;
  const step = currentStep(SRE_STEPS, rest, hash);
  const restoreRef = useRef<HTMLButtonElement>(null);
  const [restored, setRestored] = useState(false);
  return (
    <>
      <a className="skip" href="#main">
        Skip to content
      </a>
      <Banner />
      <header className="topbar">
        <span className="ws">{state.meta.company}</span>
        <span className="muted small mono">
          {state.meta.name} · head v{derived.headVersion}
        </span>
        <JobBar />
        <span className="spacer" />
        {lastChange && (
          <span className="small muted" aria-live="polite">
            Last change: {lastChange.summary}
            {lastChange.ids.length ? ` (${lastChange.ids.length} derived items updated)` : ""}
          </span>
        )}
        <ActionButton
          label="Re-analyse"
          onClick={() => call("POST", `/api/w/${ws}/reanalyse`)}
          title="Re-run every linked simulation experiment on the current design. Edits also trigger this on their own."
        />
        <button
          onClick={() => setTheme(theme === "dark" ? "light" : "dark")}
          aria-label="Toggle light or dark mode"
        >
          {theme === "dark" ? "Light" : "Dark"}
        </button>
        {guide.hidden && (
          <button
            type="button"
            className="linklike"
            ref={restoreRef}
            onClick={() => {
              guide.show();
              setRestored(true);
            }}
          >
            Start here
          </button>
        )}
        <PersonaPicker />
      </header>
      <ExpiryNotice />
      <WorkspaceGoneNotice ephemeral={meta.ephemeral} />
      <div className="layout">
        <nav className="rail" aria-label="Sections">
          <NavLink className="top" to={base} end>
            Dashboard
          </NavLink>
          {navGroups.map(({ heading, items }) => (
            <section key={heading}>
              <h4>{heading}</h4>
              <ul>
                {items.map(({ path, label }) => (
                  <li key={path}>
                    <NavLink to={`${base}/${path}`}>{label}</NavLink>
                  </li>
                ))}
              </ul>
            </section>
          ))}
        </nav>
        <main id="main" tabIndex={-1}>
          <GuideContext.Provider value={{ hidden: guide.hidden }}>
            <StartHere
              steps={SRE_STEPS}
              heading={SRE_GUIDE_HEADING}
              payoff={SRE_GUIDE_PAYOFF}
              hidden={guide.hidden}
              onHide={() => {
                guide.hide();
                requestAnimationFrame(() => restoreRef.current?.focus());
              }}
              current={step}
              base={base}
              autoFocus={restored}
            />
            <SectionCrumbs />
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
              <Route path="glossary" element={<Glossary />} />
              <Route path="assumptions" element={<Assumptions />} />
              <Route path="*" element={<p>Unknown page.</p>} />
            </Routes>
          </GuideContext.Provider>
        </main>
      </div>
      {meta.askme && <AskMe ws={ws} page={page} />}
    </>
  );
}

// A workspace link without a persona opens as the one last used here.
function BareWorkspace() {
  const { ws, "*": rest } = useParams();
  const loc = useLocation();
  if (!ws) return <Navigate replace to="/console" />;
  return (
    <Navigate
      replace
      to={`/w/${ws}/as/${lastPersona(ws)}${rest ? `/${rest}` : ""}${loc.search}${loc.hash}`}
    />
  );
}

function InfoPage({ children, back = true }: { children: ReactNode; back?: boolean }) {
  useHashScroll();
  return (
    <>
      <Banner />
      <main id="main" tabIndex={-1} className="landing">
        {back && (
          <p>
            <Link to="/">Back to the start</Link>
          </p>
        )}
        {children}
      </main>
    </>
  );
}

function WorkspaceUnavailable({ err, gone, ws }: { err: string | null; gone: boolean; ws: string }) {
  const navigate = useNavigate();
  const { search } = useLocation();
  // A stale cookie names a workspace the server no longer has: forget it and show the landing.
  const stale = gone && workspaceFromCookie() === ws;
  useEffect(() => {
    if (!stale) return;
    document.cookie = `${WORKSPACE_COOKIE}=; Max-Age=0; path=/`;
    navigate(`/console${search}`, { replace: true });
  }, [stale, navigate, search]);
  if (stale) return null;
  return (
    <>
      <Banner />
      <div className="landing">
        {err ? (
          <>
            <h1>Workspace unavailable</h1>
            <p>{err}</p>
            <p>
              <a
                href="/console"
                onClick={() => {
                  document.cookie = `${WORKSPACE_COOKIE}=; Max-Age=0; path=/`;
                }}
              >
                Start a new workspace
              </a>
            </p>
          </>
        ) : (
          <p className="muted" role="status">
            Loading workspace…
          </p>
        )}
      </div>
    </>
  );
}

function WorkspaceRoute({ theme, setTheme }: { theme: Theme; setTheme: (t: Theme) => void }) {
  const { ws, persona } = useParams();
  const navigate = useNavigate();
  const loc = useLocation();
  // go keeps the page and its anchor, and swaps only the persona segment.
  const go = useCallback(
    (id: string, replace?: boolean) => {
      const path = loc.pathname.replace(/^(\/w\/[^/]+\/as\/)[^/]+/, `$1${encodeURIComponent(id)}`);
      navigate(path + loc.search + loc.hash, { replace });
    },
    [navigate, loc],
  );
  if (!ws || !persona) return <Navigate replace to="/console" />;
  return (
    <WorkspaceProvider
      ws={ws}
      personaId={persona}
      go={go}
      fallback={(err, gone) => <WorkspaceUnavailable err={err} gone={gone} ws={ws} />}
    >
      <Shell theme={theme} setTheme={setTheme} />
    </WorkspaceProvider>
  );
}

export default function App() {
  const [theme, setTheme] = useTheme();
  return (
    <BrowserRouter>
      <Routes>
        <Route
          path="/"
          element={
            <InfoPage back={false}>
              <FrontDoor />
            </InfoPage>
          }
        />
        <Route path="/console" element={<Landing />} />
        <Route
          path="/trail"
          element={
            <InfoPage>
              <Trail />
            </InfoPage>
          }
        />
        <Route
          path="/brief"
          element={
            <InfoPage>
              <Brief />
            </InfoPage>
          }
        />
        <Route
          path="/glossary"
          element={
            <InfoPage>
              <Glossary />
            </InfoPage>
          }
        />
        <Route
          path="/assumptions"
          element={
            <InfoPage>
              <Assumptions />
            </InfoPage>
          }
        />
        <Route path="/w/:ws/as/:persona/*" element={<WorkspaceRoute theme={theme} setTheme={setTheme} />} />
        <Route path="/w/:ws/*" element={<BareWorkspace />} />
        <Route path="*" element={<Navigate to="/" replace />} />
      </Routes>
    </BrowserRouter>
  );
}
