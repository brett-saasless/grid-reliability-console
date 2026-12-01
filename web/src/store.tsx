import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { call, setPersonaHeader } from "./api";
import type { Derived, Info, Job, Meta, Persona, State } from "./types";

interface Ctx {
  ws: string;
  base: string;
  meta: Meta;
  state: State;
  derived: Derived;
  info: Info;
  job: Job | null;
  persona: Persona;
  switchPersona: (id: string) => Promise<void>;
  can: (area: string) => boolean;
  // asOf is the plan's "today": the scenario date when the workspace has one.
  asOf: number;
  isHl: (id: string) => boolean;
  lastChange: { summary: string; ids: string[]; at: number } | null;
  refresh: () => Promise<void>;
}

const C = createContext<Ctx | null>(null);

export function useWs(): Ctx {
  const c = useContext(C);
  if (!c) throw new Error("useWs outside provider");
  return c;
}

let metaCache: Meta | null = null;
export async function loadMeta(): Promise<Meta> {
  if (!metaCache) metaCache = await call<Meta>("GET", "/api/meta");
  return metaCache;
}

const personaKey = (ws: string) => `gridrc.persona.${ws}`;

function stored(area: Storage | undefined, key: string): string | null {
  try {
    return area?.getItem(key) ?? null;
  } catch {
    return null; // private mode or storage blocked
  }
}

function store(area: Storage | undefined, key: string, v: string) {
  try {
    area?.setItem(key, v);
  } catch {
    // private mode: the URL still carries the persona
  }
}

const auditedKey = (ws: string) => `gridrc.audited.${ws}`;
const local = () => (typeof localStorage === "undefined" ? undefined : localStorage);
const session = () => (typeof sessionStorage === "undefined" ? undefined : sessionStorage);

// lastPersona is the persona a bare workspace link opens as: the one last
// used in this browser, else the SRE (P-1), as a fresh link does (R62).
export function lastPersona(ws: string): string {
  return stored(local(), personaKey(ws)) ?? "P-1";
}

// The persona lives in the URL (/w/<ws>/as/<persona>/...), so every link,
// bookmark and shared deep link opens as the same person. go() moves the URL
// to another persona; the provider follows the URL.
export function WorkspaceProvider({ ws, personaId, go, children, fallback }: {
  ws: string; personaId: string; go: (id: string, replace?: boolean) => void; children: ReactNode; fallback: (err: string | null) => ReactNode;
}) {
  const [meta, setMeta] = useState<Meta | null>(null);
  const [data, setData] = useState<{ state: State; derived: Derived; info: Info } | null>(null);
  const [job, setJob] = useState<Job | null>(null);
  const [err, setErr] = useState<string | null>(null);
  const [hl, setHl] = useState<Set<string>>(new Set());
  const [lastChange, setLastChange] = useState<Ctx["lastChange"]>(null);
  const hlTimer = useRef<number | undefined>(undefined);


  const refresh = useCallback(async () => {
    try {
      const d = await call<{ state: State; derived: Derived; info: Info; job: Job | null }>("GET", `/api/w/${ws}/state`);
      setData({ state: d.state, derived: d.derived, info: d.info });
      if (d.job) setJob(d.job);
      setErr(null);
    } catch (e) {
      setErr((e as Error).message);
    }
  }, [ws]);

  useEffect(() => {
    loadMeta().then(setMeta, (e) => setErr((e as Error).message));
    refresh();
    const es = new EventSource(`/api/w/${ws}/events`);
    es.onmessage = (m) => {
      const ev = JSON.parse(m.data) as { type: string; ids?: string[]; summary?: string; job?: Job; atMs: number };
      if (ev.type === "job" && ev.job) {
        setJob(ev.job);
        if (ev.job.status !== "queued" && ev.job.status !== "running") window.setTimeout(() => setJob((j) => (j?.id === ev.job!.id ? null : j)), 6000);
        return;
      }
      refresh();
      const ids = ev.ids ?? [];
      setLastChange({ summary: ev.summary ?? ev.type, ids, at: ev.atMs });
      setHl(new Set(ids));
      window.clearTimeout(hlTimer.current);
      hlTimer.current = window.setTimeout(() => setHl(new Set()), 2500);
    };
    return () => es.close();
  }, [ws, refresh]);

  // An unknown persona id opens as the persona last used in this browser, or
  // with none stored as a read-only persona: a mistyped or forged deep link
  // never grants edit rights.
  // Nothing is resolved until the rights are known, or a fallback could pick
  // the full-rights SRE before the read-only personas can be told apart.
  const persona = useMemo(() => {
    if (!meta) return undefined;
    const ps = data?.state.personas ?? [];
    const last = stored(local(), personaKey(ws));
    const readOnly = ps.find((p) => (meta.rights[p.role] ?? ["?"]).length === 0);
    return ps.find((p) => p.id === personaId) ?? ps.find((p) => p.id === last) ?? readOnly ?? ps[0];
  }, [data, meta, personaId, ws]);
  if (persona) setPersonaHeader(persona.id);

  // A link naming a persona this workspace does not have is rewritten to the
  // one actually shown, so the URL never claims someone else.
  useEffect(() => {
    if (persona && persona.id !== personaId) go(persona.id, true);
  }, [persona, personaId, go]);

  // Every change of acting persona is audited (R62), including one made by a
  // deep link or the back button rather than the persona menu. What this tab
  // last audited is kept per tab, so reloading a tab never records a switch
  // another tab made, and it moves only once the server has recorded it.
  const audited = useRef(stored(session(), auditedKey(ws)) ?? lastPersona(ws));
  const markAudited = useCallback((id: string) => {
    audited.current = id;
    store(session(), auditedKey(ws), id);
  }, [ws]);
  const auditing = useRef<string | null>(null);
  useEffect(() => {
    if (!persona || persona.id === audited.current || persona.id === auditing.current) return;
    const id = persona.id;
    auditing.current = id;
    call("POST", `/api/w/${ws}/personas/${id}/switch`)
      .then(() => markAudited(id), () => undefined)
      .finally(() => { if (auditing.current === id) auditing.current = null; });
  }, [ws, persona, markAudited]);

  useEffect(() => {
    if (persona) store(local(), personaKey(ws), persona.id);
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

  if (!meta || !data || !persona) return <>{fallback(err)}</>;
  const rights = meta.rights[persona.role] ?? [];
  const ctx: Ctx = {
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
    isHl: (id) => hl.has(id),
    lastChange,
    refresh,
  };
  return <C.Provider value={ctx}>{children}</C.Provider>;
}
