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

// Crumbs renders a trail of links. The app-wide one (no label) is the
// page's breadcrumb; a labelled one, such as a detail page's hazard chain,
// names itself so a page never has two navs called "Breadcrumb".
export function Crumbs({ items, label }: { items: { label: string; to?: string }[]; label?: string }) {
  return (
    <nav className="crumbs" aria-label={label ?? "Breadcrumb"}>
      {label && <span className="crumbs-label">{label}: </span>}
      {items.map((it, i) => (
        <span key={i}>
          {i > 0 && " / "}
          {it.to ? <Link to={it.to}>{it.label}</Link> : <span aria-current="page">{it.label}</span>}
        </span>
      ))}
    </nav>
  );
}
