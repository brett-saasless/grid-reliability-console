import { Link } from "react-router-dom";
import { GLOSSARY } from "../glossary";
import { useOptionalWorkspace } from "../store";

/** A plain label (or the given words) that shows its real term on hover or keyboard focus, and links to the glossary. */
export function Term({ id, children }: { id: string; children?: string }) {
  const ws = useOptionalWorkspace();
  const entry = GLOSSARY.find((g) => g.id === id);
  if (!entry) return null;
  const glossaryBase = ws ? ws.base : "";
  return (
    <Link className="term" to={`${glossaryBase}/glossary#${id}`} data-term={entry.term} title={entry.term}>
      {children ?? entry.plain}
    </Link>
  );
}
