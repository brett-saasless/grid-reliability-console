import { useId, useState } from "react";

// The reset statement a visitor must acknowledge on a server that keeps no
// disk (GRIDRC_EPHEMERAL), before a workspace is created for them.
export const resetStatement =
  "This demo server keeps no disk, so every workspace is wiped when it restarts or sleeps, often after about 15 quiet minutes. Export from Settings to keep your work. You can delete yours at any time.";

/**
 * The landing page's start button. On an ephemeral server the visitor ticks
 * an acknowledgement of the reset statement first; elsewhere it is a plain
 * button.
 */
export function StartWorkspace({
  ephemeral,
  busy,
  onStart,
}: {
  ephemeral: boolean;
  busy: boolean;
  onStart: () => void;
}) {
  const [acked, setAcked] = useState(false);
  const id = useId();
  const blocked = ephemeral && !acked;
  return (
    <div className="start-workspace">
      {ephemeral && (
        <label className="ack" htmlFor={id}>
          <input id={id} type="checkbox" checked={acked} onChange={(e) => setAcked(e.target.checked)} />
          <span>
            <strong>I understand.</strong> {resetStatement}
          </span>
        </label>
      )}
      <button className="primary" disabled={busy || blocked} onClick={onStart}>
        {busy ? "Seeding workspace…" : "Start my workspace"}
      </button>
      {blocked && <p className="small muted">Tick the box above to start.</p>}
    </div>
  );
}
