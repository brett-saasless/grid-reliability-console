import { Link } from "react-router-dom";
import { routeFor } from "../routes";
import { useWorkspace } from "../store";

// Id links an entity ID to the page that shows it.
export function Id({ id }: { id: string }) {
  const { base } = useWorkspace();
  return (
    <Link className="mono" to={routeFor(id, base)}>
      {id}
    </Link>
  );
}

export function Ids({ ids }: { ids: string[] | null | undefined }) {
  if (!ids || ids.length === 0) return <span className="muted">none</span>;
  return (
    <span className="idlist">
      {ids.map((id) => (
        <Id key={id} id={id} />
      ))}
    </span>
  );
}

export function Crumbs({ items }: { items: { label: string; to?: string }[] }) {
  return (
    <nav className="crumbs" aria-label="Breadcrumb">
      {items.map((it, i) => (
        <span key={i}>
          {i > 0 && " / "}
          {it.to ? <Link to={it.to}>{it.label}</Link> : <span aria-current="page">{it.label}</span>}
        </span>
      ))}
    </nav>
  );
}
