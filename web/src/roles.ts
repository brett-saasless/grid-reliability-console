import type { Role } from "./types";

export const roleLabel: Record<Role, string> = {
  sre: "SRE",
  infra: "Infra",
  "controls-ee": "Controls/EE",
  "service-team": "Service team",
  compliance: "Compliance",
  leadership: "Leadership",
  product: "Product",
};

// roleName is the display name of a role, or the raw value for a role this
// build does not know.
export function roleName(role: Role | undefined): string {
  if (!role) return "";
  return roleLabel[role] ?? role;
}

export const roleNames = (roles: Role[], sep = ", ") => roles.map(roleName).join(sep);

// Only a controls/EE persona confirms a parametric safety-rule change.
export const SAFETY_RULE_CONFIRMER: Role = "controls-ee";
