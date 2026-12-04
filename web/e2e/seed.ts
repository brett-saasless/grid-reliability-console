// Facts about the generated seed workspace (internal/seedgen) that the
// end-to-end tests rely on. Change them here when the seed changes.

export const PERSONAS = {
  sre: { id: "P-1", name: "Sasha" },
  infra: { id: "P-2", name: "Ivo" },
  controlsEE: { id: "P-3", name: "Cleo" },
  compliance: { id: "P-5", name: "Carmen" },
  product: { id: "P-7", name: "Pia" },
} as const;

export const SEED = {
  ucaCount: 10,
  openIncident: "INC-2",
  budgetAtRiskService: "SVC-2",
  // Building plan, measured against the scenario's own date.
  nextBuilding: "Larch Hollow DH1",
  nextBuildingDays: 101,
  nextBuildingPassed: 2,
  nextBuildingTests: 7,
  nextBuildingTenant: "Ostara AI",
  supplier: "Calder Switchgear (fictional)",
  // A persona added with the leadership role is named by the app.
  newLeadershipName: "Leif",
} as const;

// Workspace IDs are 26 lowercase base32 characters.
export const WORKSPACE_ID = /[a-z2-7]{26}/;
