import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from "react";
import { call, errorMessage, setPersonaHeader } from "./api";
import { isWorkspaceGone } from "./workspaceGone";
import type { Area, Derived, Info, Job, Meta, Persona, State } from "./types";

interface WorkspaceContextValue {
  ws: string;
  base: string;
  meta: Meta;
  state: State;
  derived: Derived;
  info: Info;
  job: Job | null;
  persona: Persona;
  switchPersona: (id: string) => Promise<void>;
  can: (area: Area) => boolean;
  // asOf is the plan's "today": the scenario date when the workspace has one.
  asOf: number;
  lastChange: { summary: string; ids: string[]; at: number } | null;
  refresh: () => Promise<void>;
}

interface ServerEvent {
  type: string;
  ids?: string[];
  summary?: string;
  job?: Job;
  atMs: number;
}

const WorkspaceContext = createContext<WorkspaceContextValue | null>(null);

// Highlights live in their own context: they clear a few seconds after each
// change, and only the rows that show them need to re-render when they do.
const HighlightContext = createContext<(id: string) => boolean>(() => false);

const FINISHED_JOB_VISIBLE_MS = 6000;
const HIGHLIGHT_MS = 2500;
const DEFAULT_PERSONA = "P-1";

export function useWorkspace(): WorkspaceContextValue {
  const ctx = useContext(WorkspaceContext);
  if (!ctx) throw new Error("useWorkspace must be used inside WorkspaceProvider");
  return ctx;
}

/** The workspace, or null outside one (the landing page and the glossary). */
export function useOptionalWorkspace(): WorkspaceContextValue | null {
  return useContext(WorkspaceContext);
}

// useIsHighlighted reports whether an ID was touched by the latest change.
export function useIsHighlighted(): (id: string) => boolean {
  return useContext(HighlightContext);
}

let metaCache: Meta | null = null;
export async function loadMeta(): Promise<Meta> {
  metaCache ??= await call<Meta>("GET", "/api/meta");
  return metaCache;
}

const personaKey = (ws: string) => `gridrc.persona.${ws}`;
const auditedKey = (ws: string) => `gridrc.audited.${ws}`;

export function readStored(area: Storage | undefined, key: string): string | null {
  try {
    return area?.getItem(key) ?? null;
  } catch {
    return null; // private mode or storage blocked
  }
}

export function writeStored(area: Storage | undefined, key: string, v: string) {
  try {
    area?.setItem(key, v);
  } catch {
    // private mode: the URL still carries the persona
  }
}

export const localArea = () => (typeof localStorage === "undefined" ? undefined : localStorage);
const sessionArea = () => (typeof sessionStorage === "undefined" ? undefined : sessionStorage);

// lastPersona is the persona a bare workspace link opens as: the one last
// used in this browser, else the SRE, as a fresh link does.
export function lastPersona(ws: string): string {
  return readStored(localArea(), personaKey(ws)) ?? DEFAULT_PERSONA;
}

// The persona lives in the URL (/w/<ws>/as/<persona>/...), so every link,
// bookmark and shared deep link opens as the same person. go() moves the URL
// to another persona; the provider follows the URL.
export function WorkspaceProvider({
  ws,
  personaId,
  go,
  children,
  fallback,
}: {
  ws: string;
  personaId: string;
  go: (id: string, replace?: boolean) => void;
  children: ReactNode;
  fallback: (err: string | null, gone: boolean) => ReactNode;
}) {
  const [meta, setMeta] = useState<Meta | null>(null);
  const [data, setData] = useState<{ state: State; derived: Derived; info: Info } | null>(null);
  const [job, setJob] = useState<Job | null>(null);
  const [err, setErr] = useState<string | null>(null);
  const [gone, setGone] = useState(false);
  const [highlighted, setHighlighted] = useState<Set<string>>(new Set());
  const [lastChange, setLastChange] = useState<WorkspaceContextValue["lastChange"]>(null);
  const highlightTimer = useRef<number | undefined>(undefined);

  const refresh = useCallback(async () => {
    try {
      const d = await call<{ state: State; derived: Derived; info: Info; job: Job | null }>(
        "GET",
        `/api/w/${ws}/state`,
      );
      setData({ state: d.state, derived: d.derived, info: d.info });
      if (d.job) setJob(d.job);
      setErr(null);
      setGone(false);
    } catch (e) {
      setErr(errorMessage(e));
      setGone(isWorkspaceGone(e));
    }
  }, [ws]);

  useEffect(() => {
    loadMeta().then(setMeta, (e: unknown) => setErr(errorMessage(e)));
    void refresh();
    const events = new EventSource(`/api/w/${ws}/events`);
    events.onmessage = (m: MessageEvent<string>) => {
      const ev = JSON.parse(m.data) as ServerEvent;
      const evJob = ev.job;
      if (ev.type === "job" && evJob) {
        setJob(evJob);
        if (evJob.status !== "queued" && evJob.status !== "running") {
          window.setTimeout(() => setJob((j) => (j?.id === evJob.id ? null : j)), FINISHED_JOB_VISIBLE_MS);
        }
        return;
      }
      void refresh();
      const ids = ev.ids ?? [];
      setLastChange({ summary: ev.summary ?? ev.type, ids, at: ev.atMs });
      setHighlighted(new Set(ids));
      window.clearTimeout(highlightTimer.current);
      highlightTimer.current = window.setTimeout(() => setHighlighted(new Set()), HIGHLIGHT_MS);
    };
    return () => events.close();
  }, [ws, refresh]);

  // An unknown persona id opens as the persona last used in this browser, or
  // with none stored as a read-only persona: a mistyped or forged deep link
  // never grants edit rights.
  // Nothing is resolved until the rights are known, or a fallback could pick
  // the full-rights SRE before the read-only personas can be told apart.
  const persona = useMemo(() => {
    if (!meta) return undefined;
    const personas = data?.state.personas ?? [];
    const last = readStored(localArea(), personaKey(ws));
    const readOnly = personas.find((p) => (meta.rights[p.role] ?? ["*"]).length === 0);
    return (
      personas.find((p) => p.id === personaId) ??
      personas.find((p) => p.id === last) ??
      readOnly ??
      personas[0]
    );
  }, [data, meta, personaId, ws]);

  useEffect(() => {
    if (persona) setPersonaHeader(persona.id);
  }, [persona]);

  // A link naming a persona this workspace does not have is rewritten to the
  // one actually shown, so the URL never claims someone else.
  useEffect(() => {
    if (persona && persona.id !== personaId) go(persona.id, true);
  }, [persona, personaId, go]);

  // Every change of acting persona is audited, including one made by a deep
  // link or the back button rather than the persona menu. What this tab last
  // audited is kept per tab, so reloading a tab never records a switch
  // another tab made, and it moves only once the server has recorded it.
  const audited = useRef(readStored(sessionArea(), auditedKey(ws)) ?? lastPersona(ws));
  const markAudited = useCallback(
    (id: string) => {
      audited.current = id;
      writeStored(sessionArea(), auditedKey(ws), id);
    },
    [ws],
  );
  const auditing = useRef<string | null>(null);
  useEffect(() => {
    if (!persona || persona.id === audited.current || persona.id === auditing.current) return;
    const id = persona.id;
    auditing.current = id;
    call("POST", `/api/w/${ws}/personas/${id}/switch`)
      .then(
        () => markAudited(id),
        () => undefined,
      )
      .finally(() => {
        if (auditing.current === id) auditing.current = null;
      });
  }, [ws, persona, markAudited]);

  useEffect(() => {
    if (persona) writeStored(localArea(), personaKey(ws), persona.id);
  }, [ws, persona]);

  const switchPersona = useCallback(
    async (id: string) => {
      setPersonaHeader(id);
      await call("POST", `/api/w/${ws}/personas/${id}/switch`);
      markAudited(id);
      go(id);
    },
    [ws, go, markAudited],
  );

  const isHighlighted = useCallback((id: string) => highlighted.has(id), [highlighted]);

  const value = useMemo<WorkspaceContextValue | null>(() => {
    if (!meta || !data || !persona) return null;
    const rights = meta.rights[persona.role] ?? [];
    return {
      ws,
      base: `/w/${ws}/as/${persona.id}`,
      meta,
      state: data.state,
      derived: data.derived,
      info: data.info,
      job,
      persona,
      switchPersona,
      can: (area) => rights.includes("*") || rights.includes(area),
      asOf: data.state.meta.planAsOfMs ?? Date.now(),
      lastChange,
      refresh,
    };
  }, [ws, meta, data, persona, job, lastChange, switchPersona, refresh]);

  if (!value) return <>{fallback(err, gone)}</>;
  return (
    <WorkspaceContext.Provider value={value}>
      <HighlightContext.Provider value={isHighlighted}>{children}</HighlightContext.Provider>
    </WorkspaceContext.Provider>
  );
}
