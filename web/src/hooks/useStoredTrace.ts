import { useEffect, useState } from "react";
import { call } from "../api";
import { useWorkspace } from "../store";
import type { Trace } from "../types";

// useStoredTrace loads a stored trace; it returns null until the trace
// asked for, not an earlier one, has loaded.
export function useStoredTrace(id?: string) {
  const { ws } = useWorkspace();
  const [loaded, setLoaded] = useState<{ id: string; t: Trace } | null>(null);
  useEffect(() => {
    if (!id) return;
    const ctl = new AbortController();
    call<Trace>("GET", `/api/w/${ws}/traces/${id}?format=decimated`, undefined, ctl.signal).then(
      (t) => setLoaded({ id, t }),
      () => undefined, // the chart is simply not shown
    );
    return () => ctl.abort();
  }, [ws, id]);
  return loaded && loaded.id === id ? loaded.t : null;
}
