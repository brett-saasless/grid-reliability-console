import type { Refusal } from "./types";

// ApiError carries a refusal (rule ID + fix) or a list of refused import rows.
export class ApiError extends Error {
  refusal?: Refusal;
  refused?: Refusal[];
  status: number;
  constructor(status: number, body: { refusal?: Refusal; refused?: Refusal[]; error?: string }) {
    super(body.refusal?.message ?? body.error ?? (body.refused ? `${body.refused.length} row(s) refused` : `HTTP ${status}`));
    this.status = status;
    this.refusal = body.refusal;
    this.refused = body.refused;
  }
}

let personaHeader = "P-1";
export function setPersonaHeader(id: string) {
  personaHeader = id;
}

export async function call<T = unknown>(method: string, url: string, body?: unknown, raw = false): Promise<T> {
  const init: RequestInit = { method, headers: { "X-Persona": personaHeader } };
  if (body !== undefined) {
    if (typeof body === "string") {
      init.body = body;
      (init.headers as Record<string, string>)["Content-Type"] = "text/plain";
    } else {
      init.body = JSON.stringify(body);
      (init.headers as Record<string, string>)["Content-Type"] = "application/json";
    }
  }
  const res = await fetch(url, init);
  if (!res.ok) {
    let b: { refusal?: Refusal; refused?: Refusal[]; error?: string } = {};
    try {
      b = await res.json();
    } catch {
      b = { error: `HTTP ${res.status}` };
    }
    throw new ApiError(res.status, b);
  }
  if (raw) return (await res.text()) as T;
  return (await res.json()) as T;
}
