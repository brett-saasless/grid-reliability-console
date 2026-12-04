// routeFor maps an entity ID to the page that shows it, by its prefix.
export function routeFor(id: string, base: string): string {
  if (/^v\d+$/.test(id)) return `${base}/design-of-record#${id}`;
  const prefix = id.split("-")[0];
  switch (prefix) {
    case "UCA":
      return `${base}/ucas/${id}`;
    case "EXP":
      return `${base}/experiments/${id}`;
    case "GD":
      return `${base}/gamedays/${id}`;
    case "INC":
      return `${base}/incidents/${id}`;
    case "AS":
      return `${base}/assertions#${id}`;
    case "F":
      return `${base}/faults#${id}`;
    case "EV":
    case "TR":
    case "RQ":
      return `${base}/evidence#${id}`;
    case "N":
    case "CA":
    case "FB":
      return `${base}/control-structure#${id}`;
    case "SLO":
      return `${base}/slos#${id}`;
    case "H":
    case "L":
    case "LS":
      return `${base}/traceability#${id}`;
    case "RO":
    case "EVT":
      return `${base}/deploy-safety`;
    default:
      return `${base}/`;
  }
}

// The left rail's sections, in order. The breadcrumb reads them too, so a
// page's place in the app is written down once.
export interface NavGroup {
  heading: string;
  items: { path: string; label: string }[];
}

export const navGroups: NavGroup[] = [
  {
    heading: "Hazard model",
    items: [
      { path: "control-structure", label: "Control structure" },
      { path: "ucas", label: "UCAs" },
      { path: "traceability", label: "Traceability" },
      { path: "assertions", label: "Assertions" },
    ],
  },
  {
    heading: "Experiments",
    items: [
      { path: "experiments", label: "Experiments" },
      { path: "faults", label: "Fault library" },
      { path: "gamedays", label: "GameDays" },
      { path: "design-of-record", label: "Design of record" },
    ],
  },
  {
    heading: "Evidence",
    items: [
      { path: "commissioning", label: "Plant & commissioning" },
      { path: "evidence", label: "Evidence ledger" },
      { path: "slos", label: "SLOs" },
      { path: "incidents", label: "Incidents" },
      { path: "deploy-safety", label: "Deploy safety" },
    ],
  },
  {
    heading: "Workspace",
    items: [
      { path: "audit", label: "Audit trail" },
      { path: "settings", label: "Settings" },
      { path: "method", label: "Method and sources" },
    ],
  },
];

export interface Crumb {
  label: string;
  to?: string;
}

// crumbsFor is the breadcrumb for a path inside a workspace: Dashboard, the
// rail section, the page, then the entity from a detail route or #anchor.
// rest is the path after the workspace base ("" for the dashboard).
export function crumbsFor(rest: string, hash: string, base: string): Crumb[] {
  const parts = rest.split("/").filter(Boolean);
  const anchor = decodeURIComponent(hash.replace(/^#/, ""));
  const home: Crumb = { label: "Dashboard", to: base };
  if (parts.length === 0) return [{ label: "Dashboard" }];
  if (parts[0] === "reliability") return [home, { label: "Reliability dashboard" }];
  for (const g of navGroups) {
    const item = g.items.find((i) => i.path === parts[0]);
    if (!item) continue;
    const entity = parts[1] ?? anchor;
    const page: Crumb = entity ? { label: item.label, to: `${base}/${item.path}` } : { label: item.label };
    return [home, { label: g.heading }, page, ...(entity ? [{ label: entity }] : [])];
  }
  return [home];
}
