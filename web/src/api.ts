import type { Refusal } from "./types";
import { notifyIfWorkspaceGone } from "./workspaceGone";

interface ErrorBody {
  refusal?: Refusal;
  refused?: Refusal[];
  error?: string;
}

// ApiError carries a refusal (rule ID + fix) or a list of refused import rows.
export class ApiError extends Error {
  refusal?: Refusal;
  refused?: Refusal[];
  status: number;
  constructor(status: number, body: ErrorBody) {
    super(
      body.refusal?.message ??
        body.error ??
        (body.refused ? `${body.refused.length} row(s) refused` : `HTTP ${status}`),
    );
    this.status = status;
    this.refusal = body.refusal;
    this.refused = body.refused;
  }
}

// errorMessage reads a message from anything a promise can reject with.
export function errorMessage(e: unknown): string {
  return e instanceof Error ? e.message : String(e);
}

// The acting persona is sent on every request. The workspace provider sets
// it once the persona is resolved; until then requests go out as the SRE.
let personaHeader = "P-1";
export function setPersonaHeader(id: string) {
  personaHeader = id;
}

// request sends one API call and throws ApiError on a non-2xx status. It
// returns the raw Response so streaming callers can read the body.
export async function request(
  method: string,
  url: string,
  body?: unknown,
  signal?: AbortSignal,
): Promise<Response> {
  const headers: Record<string, string> = { "X-Persona": personaHeader };
  const init: RequestInit = { method, headers, signal };
  if (body !== undefined) {
    const isText = typeof body === "string";
    init.body = isText ? body : JSON.stringify(body);
    headers["Content-Type"] = isText ? "text/plain" : "application/json";
  }
  const res = await fetch(url, init);
  if (!res.ok) {
    let errBody: ErrorBody;
    try {
      errBody = (await res.json()) as ErrorBody;
    } catch {
      errBody = { error: `HTTP ${res.status}` };
    }
    notifyIfWorkspaceGone(errBody.refusal);
    throw new ApiError(res.status, errBody);
  }
  return res;
}

export async function call<T = unknown>(
  method: string,
  url: string,
  body?: unknown,
  signal?: AbortSignal,
): Promise<T> {
  const res = await request(method, url, body, signal);
  return (await res.json()) as T;
}
