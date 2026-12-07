import { GLOSSARY } from "../glossary";

export default function Glossary() {
  return (
    <>
      <h1>Glossary</h1>
      <p className="muted small">
        The console's plain labels and the terms behind them. Each entry shows the label first, then the term.
      </p>
      <dl>
        {GLOSSARY.map((g) => (
          <div key={g.id} id={g.id} className="card mb-8">
            <dt>
              <strong>{g.plain}</strong>
              <div className="muted small">Term: {g.term}</div>
            </dt>
            <dd>{g.definition}</dd>
          </div>
        ))}
      </dl>
    </>
  );
}
