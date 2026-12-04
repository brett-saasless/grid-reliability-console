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
