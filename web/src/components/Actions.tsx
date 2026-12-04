import { useState } from "react";
import { call } from "../api";
import { useAction } from "../hooks/useAction";
import { useWorkspace } from "../store";
import type { Area } from "../types";
import { Dialog } from "./Dialog";
import { RefusalBox } from "./Refusal";

// ActionButton runs one write on click and shows its refusal beside it.
export function ActionButton({
  label,
  onClick,
  primary,
  disabled,
  title,
  className,
}: {
  label: string;
  onClick: () => Promise<unknown>;
  primary?: boolean;
  disabled?: boolean;
  title?: string;
  className?: string;
}) {
  const action = useAction();
  const cls = [primary && "primary", className].filter(Boolean).join(" ") || undefined;
  return (
    <span>
      <button
        className={cls}
        disabled={disabled || action.busy}
        title={title}
        onClick={() => action.run(onClick)}
      >
        {label}
      </button>
      <RefusalBox r={action.refusal} onClose={action.clear} />
    </span>
  );
}

export function AddButton({
  kind,
  area,
  label,
  fields,
}: {
  kind: string;
  area: Area;
  label: string;
  fields?: Record<string, unknown>;
}) {
  const { ws, can } = useWorkspace();
  if (!can(area)) return null;
  return (
    <ActionButton label={label} onClick={() => call("POST", `/api/w/${ws}/entities/${kind}`, fields ?? {})} />
  );
}

export function DeleteButton({
  kind,
  id,
  area,
  what,
}: {
  kind: string;
  id: string;
  area: Area;
  what?: string;
}) {
  const { ws, can } = useWorkspace();
  const [confirming, setConfirming] = useState(false);
  const action = useAction();
  if (!can(area)) return null;
  const remove = async () => {
    if (await action.run(() => call("DELETE", `/api/w/${ws}/entities/${kind}/${id}`))) setConfirming(false);
  };
  return (
    <>
      <button className="link small" onClick={() => setConfirming(true)} aria-label={`Delete ${id}`}>
        Delete
      </button>
      {confirming && (
        <Dialog title={`Delete ${id}?`} onClose={() => setConfirming(false)}>
          <p>
            This removes 1 {what ?? kind}. Anything that still references {id} will refuse the delete and name
            itself.
          </p>
          <RefusalBox r={action.refusal} />
          <div className="row">
            <button className="primary" onClick={remove}>
              Delete {id}
            </button>
            <button onClick={() => setConfirming(false)}>Cancel</button>
          </div>
        </Dialog>
      )}
    </>
  );
}
