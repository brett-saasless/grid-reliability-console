import { useEffect, useState } from "react";
import { WORKSPACE_GONE_EVENT, goneMessage, startOver } from "../workspaceGone";

// WorkspaceGoneNotice appears under the header once any request finds the
// workspace gone, and offers a fresh one.
export function WorkspaceGoneNotice({ ephemeral }: { ephemeral: boolean }) {
  const [gone, setGone] = useState(false);
  useEffect(() => {
    const on = () => setGone(true);
    window.addEventListener(WORKSPACE_GONE_EVENT, on);
    return () => window.removeEventListener(WORKSPACE_GONE_EVENT, on);
  }, []);
  if (!gone) return null;
  return (
    <div className="notice gone" role="alert">
      <span>{goneMessage(ephemeral)}</span>
      <button className="primary" onClick={startOver}>
        Start a new workspace
      </button>
    </div>
  );
}
