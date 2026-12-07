import { Term } from "../components/Term";
import { BRIEF_INTRO, BRIEF_METRICS, PERSONA_JOBS, ROADMAP } from "../brief";

/** The internal product brief for the console. */
// Keeps the word GameDays and links it to its glossary entry.
function withTerms(text: string) {
  const [before, ...rest] = text.split("GameDays");
  if (!rest.length) return text;
  return (
    <>
      {before}
      <Term id="gameday">GameDays</Term>
      {rest.join("GameDays")}
    </>
  );
}

export default function Brief() {
  return (
    <>
      <h1>Internal product brief</h1>
      <p>{BRIEF_INTRO}</p>
      <h2>Who it is for</h2>
      <ul className="brief-list">
        {PERSONA_JOBS.map((p) => (
          <li key={p.persona} className="card mb-8">
            <strong>
              {p.persona}, {p.role}
            </strong>
            <div>Job: {p.job}.</div>
            <div className="muted">Pain: {p.pain}.</div>
          </li>
        ))}
      </ul>
      <h2>How we would know it works (proposed targets)</h2>
      <ul className="brief-metrics">
        {BRIEF_METRICS.map((m) => (
          <li key={m.name}>
            {withTerms(m.name)}: {m.target}
          </li>
        ))}
      </ul>
      <h2>Roadmap</h2>
      <ul className="brief-roadmap">
        {ROADMAP.map((r) => (
          <li key={r.item}>
            <strong>{r.status}:</strong> {r.item}. <span className="muted">Why: {r.why}.</span>
          </li>
        ))}
      </ul>
    </>
  );
}
