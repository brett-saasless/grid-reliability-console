import { useState } from "react";
import { toRefusal } from "../components/Refusal";
import type { Refusal } from "../types";

// useAction runs a write and captures its refusal for in-place display.
// run never rejects: it resolves true on success and false on a refusal.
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
