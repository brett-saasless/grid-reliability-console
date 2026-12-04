import { useState, type KeyboardEvent, type ReactNode } from "react";
import { call, errorMessage } from "../api";
import { useAction } from "../hooks/useAction";
import { useWorkspace } from "../store";
import type { Area } from "../types";
import { Ids } from "./Links";
import { Num } from "./Num";
import { PublicNote } from "./PublicNote";
import { RefusalBox } from "./Refusal";

type EditType = "text" | "number" | "bool" | "select" | "ids" | "json" | "textarea";

// InlineEdit is an in-place editor for one field of one entity.
export function InlineEdit({
  kind,
  id,
  field,
  value,
  type = "text",
  options,
  area,
  unit,
  src,
  display,
  label,
}: {
  kind: string;
  id: string;
  field: string;
  value: unknown;
  type?: EditType;
  options?: string[];
  area: Area;
  unit?: string;
  src?: string;
  display?: ReactNode;
  label?: string;
}) {
  const { ws, can } = useWorkspace();
  const [editing, setEditing] = useState(false);
  const [draft, setDraft] = useState("");
  const action = useAction();
  const fieldLabel = label ?? field;

  const shown =
    display ??
    (type === "number" ? (
      <Num v={value as number} unit={unit} src={src} />
    ) : type === "bool" ? (
      String(value)
    ) : type === "ids" ? (
      <Ids ids={value as string[]} />
    ) : type === "json" ? (
      <code>{JSON.stringify(value)}</code>
    ) : (
      <span>{String(value ?? "")}</span>
    ));

  const start = () => {
    if (type === "ids") setDraft(((value as string[] | null) ?? []).join(", "));
    else if (type === "json") setDraft(JSON.stringify(value, null, 1));
    else setDraft(String(value ?? ""));
    action.clear();
    setEditing(true);
  };

  const parse = (): unknown => {
    switch (type) {
      case "number":
        return draft.trim() === "" ? NaN : Number(draft);
      case "bool":
        return draft === "true";
      case "ids":
        return draft
          .split(",")
          .map((s) => s.trim())
          .filter(Boolean);
      case "json":
        return JSON.parse(draft);
      default:
        return draft;
    }
  };

  const save = async () => {
    let parsed: unknown;
    try {
      parsed = parse();
    } catch (e) {
      await action.run(() => Promise.reject(new Error(`not valid JSON: ${errorMessage(e)}`)));
      return;
    }
    const ok = await action.run(() =>
      call("PATCH", `/api/w/${ws}/entities/${kind}/${id}`, { [field]: parsed }),
    );
    if (ok) setEditing(false);
  };

  if (!editing) {
    return (
      <span className="inline-edit">
        {shown}
        {can(area) && (
          <button className="editbtn" aria-label={`Edit ${fieldLabel} of ${id}`} title="Edit" onClick={start}>
            ✎
          </button>
        )}
      </span>
    );
  }

  const onKey = (e: KeyboardEvent) => {
    if (e.key === "Enter" && type !== "textarea" && type !== "json") void save();
    if (e.key === "Escape") setEditing(false);
  };
  const choices = type === "bool" ? ["true", "false"] : (options ?? []);
  return (
    <span className="edit-open">
      <span className="inline-edit">
        {type === "select" || type === "bool" ? (
          <select
            autoFocus
            aria-label={fieldLabel}
            value={draft}
            onChange={(e) => setDraft(e.target.value)}
            onKeyDown={onKey}
          >
            {choices.map((o) => (
              <option key={o} value={o}>
                {o}
              </option>
            ))}
          </select>
        ) : type === "textarea" || type === "json" ? (
          <textarea
            autoFocus
            aria-label={fieldLabel}
            rows={type === "json" ? 6 : 3}
            value={draft}
            onChange={(e) => setDraft(e.target.value)}
            onKeyDown={onKey}
          />
        ) : (
          <input
            autoFocus
            aria-label={fieldLabel}
            value={draft}
            size={type === "number" ? 8 : 30}
            onChange={(e) => setDraft(e.target.value)}
            onKeyDown={onKey}
          />
        )}
        {unit && <span className="unit">{unit}</span>}
        <button className="primary" disabled={action.busy} onClick={save}>
          Save
        </button>
        <button onClick={() => setEditing(false)}>Cancel</button>
      </span>
      {(type === "text" || type === "textarea" || type === "json") && <PublicNote />}
      <RefusalBox r={action.refusal} />
    </span>
  );
}
