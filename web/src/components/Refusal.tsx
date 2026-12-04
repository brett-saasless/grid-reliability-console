import { ApiError, errorMessage } from "../api";
import type { Refusal } from "../types";

// toRefusal turns anything a write can reject with into a refusal to show.
export function toRefusal(e: unknown): Refusal {
  if (e instanceof ApiError && e.refusal) return e.refusal;
  return { ruleId: "error", message: errorMessage(e), fix: "retry; if it persists, reset the workspace" };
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
      {onClose && (
        <button className="link small" onClick={onClose}>
          Dismiss
        </button>
      )}
    </div>
  );
}

export function RefusedList({ rows }: { rows: Refusal[] | null }) {
  if (!rows) return null;
  return (
    <div className="refusal" role="alert">
      <div>Import refused; nothing was applied. {rows.length} row(s):</div>
      <ul>
        {rows.map((r, i) => (
          <li key={i}>
            <span className="rule">{r.ruleId}</span> {r.target && <span className="mono">{r.target}</span>} —{" "}
            {r.message}. <span className="muted">{r.fix}</span>
          </li>
        ))}
      </ul>
    </div>
  );
}
