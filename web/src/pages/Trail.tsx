import { PLANT_DESK_URL } from "../plantDeskUrl";
import { TRAIL, trailHref } from "../trail";
import { workspaceFromCookie } from "../workspaceGone";
import { TrailScreen } from "../components/TrailScreen";

/** Each review finding, what changed, and why it mattered. */
export default function Trail() {
  const ws = workspaceFromCookie();
  return (
    <>
      <h1>Decision trail</h1>
      <p>
        In this model, every review changed something you can open. Each entry says what was found, what
        changed, why it mattered, and where to see it.
      </p>
      {TRAIL.map((e) => (
        <section key={e.id} className="card mb-8" aria-labelledby={`trail-${e.id}`}>
          <h2 id={`trail-${e.id}`}>{e.review}</h2>
          <p>
            <strong>Found.</strong> {e.found}
          </p>
          <p>
            <strong>Changed.</strong> {e.changed}
          </p>
          <p>
            <strong>Why it mattered.</strong> {e.mattered}
          </p>
          <p>
            See it:{" "}
            <TrailScreen
              href={trailHref(e, { ws, plantDeskUrl: PLANT_DESK_URL })}
              app={e.screen.app}
              label={e.screen.label}
            />
          </p>
        </section>
      ))}
    </>
  );
}
