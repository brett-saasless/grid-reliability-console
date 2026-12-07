import { Link } from "react-router-dom";

/** The screen a trail entry points to, or a plain note when Plant Desk is not deployed yet. */
export function TrailScreen({ href, app, label }: { href: string | null; app: string; label: string }) {
  if (href === null) return <span className="muted small">{label} (Plant Desk: deploying soon)</span>;
  return app === "console" ? <Link to={href}>{label}</Link> : <a href={href}>{label}</a>;
}
