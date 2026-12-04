import { useEffect, useRef, useState, type ReactNode } from "react";
import { call } from "../api";
import { useAction } from "../hooks/useAction";
import { metricStateLabel } from "../selectors";
import type { Impact, Refusal } from "../types";
import { PublicNote } from "./PublicNote";
import { RefusalBox, toRefusal } from "./Refusal";

// Dialog is a native modal <dialog>: the browser traps focus and Escape
// closes it. Focus returns to whatever opened it.
export function Dialog({
  title,
  children,
  onClose,
  className,
}: {
  title: string;
  children: ReactNode;
  onClose: () => void;
  className?: string;
}) {
  const ref = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    const dialog = ref.current;
    if (!dialog) return;
    const opener = document.activeElement;
    if (!dialog.open) dialog.showModal();
    return () => {
      // Only on a real unmount: a remount in development keeps the dialog open.
      if (!dialog.isConnected && opener instanceof HTMLElement) opener.focus();
    };
  }, []);
  return (
    // The backdrop click handler has a keyboard equivalent: Escape fires onCancel.
    // eslint-disable-next-line jsx-a11y/click-events-have-key-events, jsx-a11y/no-noninteractive-element-interactions
    <dialog
      ref={ref}
      className={`dialog ${className ?? ""}`}
      aria-label={title}
      onCancel={(e) => {
        e.preventDefault();
        onClose();
      }}
      // A click on the backdrop closes the dialog. Keyboard users close it with Escape (onCancel above).
      onClick={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
    >
      <div className="dialog-body">
        <h2 className="mt-0">{title}</h2>
        {children}
      </div>
    </dialog>
  );
}

// ConfirmSheet is every human sign-off: it shows what the change does before
// it is made, and it will not confirm without a one-line reason.
export function ConfirmSheet({
  title,
  intro,
  previewUrl,
  actions,
  onClose,
}: {
  title: string;
  intro: ReactNode;
  previewUrl?: string;
  actions: { label: string; primary?: boolean; run: (rationale: string) => Promise<unknown> }[];
  onClose: () => void;
}) {
  const [why, setWhy] = useState("");
  const [impact, setImpact] = useState<Impact | null>(null);
  const [previewErr, setPreviewErr] = useState<Refusal | null>(null);
  const action = useAction();
  useEffect(() => {
    if (!previewUrl) return;
    const ctl = new AbortController();
    call<Impact>("GET", previewUrl, undefined, ctl.signal).then(setImpact, (e: unknown) => {
      if (!ctl.signal.aborted) setPreviewErr(toRefusal(e));
    });
    return () => ctl.abort();
  }, [previewUrl]);
  const ready = why.trim().length > 0;
  return (
    <Dialog title={title} onClose={onClose} className="sheet">
      {intro}
      {previewUrl && (
        <div className="impact" aria-live="polite">
          <strong>What this changes</strong>
          {previewErr ? (
            <RefusalBox r={previewErr} />
          ) : !impact ? (
            <div className="muted small" role="status">
              Working out the impact…
            </div>
          ) : (
            <ImpactList im={impact} />
          )}
        </div>
      )}
      <label htmlFor="confirm-why" className="block mt-8">
        Why? One sentence, recorded with your name and role
      </label>
      <textarea
        id="confirm-why"
        rows={2}
        value={why}
        autoFocus
        onChange={(e) => setWhy(e.target.value)}
        placeholder="e.g. Touches the PCS; keep it in the twin until commissioning data validates the model."
      />
      <PublicNote />
      <RefusalBox r={action.refusal} onClose={action.clear} />
      <div className="row mt-10">
        {actions.map((x) => (
          <button
            key={x.label}
            className={x.primary ? "primary" : undefined}
            disabled={!ready || action.busy || !!previewErr}
            onClick={async () => {
              if (await action.run(() => x.run(why))) onClose();
            }}
          >
            {x.label}
          </button>
        ))}
        <button onClick={onClose}>Cancel</button>
        {!ready && <span className="small muted">Add a reason to enable</span>}
      </div>
    </Dialog>
  );
}

const STALE_PREVIEW_LIMIT = 8;

export function ImpactList({ im }: { im: Impact }) {
  const fmt = (v: number | null, unit: string) =>
    v === null ? "no data" : `${Math.round(v * 10) / 10}${unit === "%" ? " %" : ""}`;
  const nothing = !im.newVersion && im.newlyStale.length === 0 && im.metrics.length === 0;
  return (
    <ul>
      {nothing && <li>No scorecard or staleness change; the decision is recorded in the audit trail.</li>}
      {im.newVersion ? (
        <li>
          Creates design-of-record <span className="mono">v{im.newVersion}</span>, not yet twin-validated.
        </li>
      ) : null}
      {im.newlyStale.length > 0 && (
        <li>
          Makes {im.newlyStale.length} item(s) stale until re-analysed:{" "}
          <span className="mono small">
            {im.newlyStale.slice(0, STALE_PREVIEW_LIMIT).join(", ")}
            {im.newlyStale.length > STALE_PREVIEW_LIMIT ? " …" : ""}
          </span>
        </li>
      )}
      {im.metrics.map((m) => (
        <li key={m.id}>
          {m.label}: {fmt(m.from, m.unit)} → <strong>{fmt(m.to, m.unit)}</strong>
          {m.fromState !== m.toState && (
            <>
              {" "}
              ({metricStateLabel[m.fromState]} → {metricStateLabel[m.toState]})
            </>
          )}
        </li>
      ))}
    </ul>
  );
}
