// Types mirror internal/model (Go). Field names carry units.
export type Sources = Record<string, string>;

export type Role = "sre" | "infra" | "controls-ee" | "service-team" | "compliance" | "leadership" | "product";
// Edit areas a role may hold; "*" in a role's rights means every area.
export type Area =
  | "inventory"
  | "control-structure"
  | "stpa"
  | "faults"
  | "assertions"
  | "experiments"
  | "slos"
  | "evidence"
  | "gamedays"
  | "incidents"
  | "deploy"
  | "plant"
  | "safety-rule"
  | "workspace";
export type Severity = "catastrophic" | "critical" | "marginal";
export type ExperimentStage = "hypothesis" | "ran" | "blast-radius" | "promoted";
export type GameDayStatus = "draft" | "ready" | "running" | "completed" | "aborted";
export type IncidentStatus = "open" | "closed";
export type RolloutStatus = "planned" | "in-progress" | "held" | "slowed" | "done";
export interface Persona {
  id: string;
  name: string;
  role: Role;
  avatar: string;
}
export interface Site {
  id: string;
  name: string;
  utility: string;
  status: string;
  largeLoadTariff?: string;
  sources?: Sources;
}
export interface Building {
  id: string;
  siteId: string;
  name: string;
  itLoadMW: number;
  mechLoadMW: number;
  bessPowerMW: number;
  bessDurationH: number;
  status: string;
  sources?: Sources;
  energizeAtMs?: number;
  customer?: string;
  workloadProfile?: string;
  flexLoadPercent?: number;
  opportunisticLoadMW?: number;
  contractedITMW?: number;
}
export interface Service {
  id: string;
  name: string;
  owned: boolean;
  cluster: string;
  zone: string;
  sources?: Sources;
}
export interface Node {
  id: string;
  name: string;
  type: string;
  zone: string;
  plantAsset: string;
  layer: number;
  notes?: string;
}
export interface Path {
  id: string;
  name: string;
  fromId: string;
  toId: string;
  via: string;
}
export interface Loss {
  id: string;
  title: string;
}
export interface Hazard {
  id: string;
  title: string;
  severity: Severity;
  lossIds: string[];
}
export interface UCA {
  id: string;
  controlActionId: string;
  type: string;
  text: string;
  context: string;
  hazardIds: string[];
  staleNote?: string;
}
export interface TierConfirmation {
  tier: string;
  state: string;
  personaId?: string;
  personaName?: string;
  personaRole?: Role;
  atMs?: number;
  proposalAtConfirm?: string;
  userEntered?: boolean;
  rationale?: string;
}
export interface LossScenario {
  id: string;
  ucaId: string;
  text: string;
  eventClass: string;
  phase: string;
  faultIds: string[];
  thermalRunaway: boolean;
  fireProtectionDefeat: boolean;
  timingWindow?: string;
  tier?: TierConfirmation;
  staleNote?: string;
}
export interface Fault {
  id: string;
  name: string;
  kind: string;
  pathType: string;
  injector: string;
  targetNodeId: string;
  params: Record<string, number>;
  canonical?: boolean;
  sources?: Sources;
}
export interface Condition {
  signal: string;
  op: string;
  value: number;
  paramRef?: string;
  signalRef?: string;
  factor?: number;
  offset?: number;
}
export interface Assertion {
  id: string;
  title: string;
  hazardIds: string[];
  trigger: Condition;
  delayBoundMs: number;
  delayParamRef?: string;
  response: Condition;
  holdMs: number;
  source?: string;
}
export interface AssertionOutcome {
  assertionId: string;
  pass: number;
  fail: number;
  notTriggered: number;
  inconclusive: number;
  verdict: string;
  firstViolationMs?: number;
}
export interface RunMetrics {
  minSoCPercent: number;
  maxGridImportDuringDRMW: number;
  minGridImportDuringDRMW: number;
  postWindowDischargeMWh: number;
  maxCellTempC: number;
  maxRestoreAfterClearMs: number;
}
export interface ExpResult {
  ranAtMs: number;
  modelVersion: number;
  validationStatus: string;
  patched: boolean;
  runs: number;
  status: string;
  assertions: AssertionOutcome[];
  metrics: RunMetrics;
  worstRun: number;
}
export interface Sweep {
  runs: number;
  seed: number;
  ranges: { target: string; min: number; max: number }[];
}
export interface Experiment {
  id: string;
  title: string;
  ucaIds: string[];
  lossScenarioIds: string[];
  faultIds: string[];
  assertionIds: string[];
  hypothesis: string;
  baseline: string;
  scenario: { drStartS: number; drDurationS: number; horizonS: number };
  sweep?: Sweep;
  patches: { param: string; value: number }[];
  startedOnVersion: number;
  stage: ExperimentStage;
  result?: ExpResult;
  designResult?: ExpResult;
  blastRadius: string;
  confirmingRecordId?: string;
  promotedVersion?: number;
  promotionGate?: string;
  staleNote?: string;
}
export interface Reproduction {
  traceId: string;
  nrmsePercent: number;
  tolerancePercent: number;
  reproduced: boolean;
  channel: string;
}
export interface ModelVersion {
  version: number;
  createdAtMs: number;
  causeKind: string;
  causeRef?: string;
  summary: string;
  actorName?: string;
  actorRole?: Role;
  params: Record<string, number>;
  changes: { param: string; from: number; to: number }[] | null;
  twinValidated: boolean;
  validationStatus: string;
  validatingTraceIds: string[] | null;
  reproductions: Reproduction[] | null;
}
export interface Pending {
  id: string;
  param: string;
  from: number;
  to: number;
  requestedBy: string;
  requestedRole: Role;
  atMs: number;
}
export interface TraceMeta {
  id: string;
  title: string;
  provenance: string;
  format: string;
  source: string;
  category: string;
  channels: string[];
  units: Record<string, string>;
  samples: number;
  durationMs: number;
  replay?: { kind: string; channel: string };
}
export interface Requirement {
  id: string;
  text: string;
  evidenceType: string;
  buildingId: string;
  source: string;
  owner?: string;
  ownerKind?: string;
  dueAtMs?: number;
}
export interface Confirmation {
  state: string;
  personaName?: string;
  personaRole?: Role;
  atMs?: number;
}
export interface EvidenceRecord {
  id: string;
  type: string;
  buildingId: string;
  title: string;
  dateMs: number;
  result: string;
  provenance: string;
  traceId?: string;
  confirmation?: Confirmation;
  ucaIds: string[];
  assertionIds: string[];
  notes?: string;
  userEntered?: boolean;
}
export interface GameDay {
  id: string;
  title: string;
  scope: string;
  blastRadius: string;
  abortCriteria: string[];
  requiredSignoffs: Role[];
  signoffs: { role: Role; personaName: string; atMs: number }[];
  ucaIds: string[];
  assertionIds: string[];
  windowStartMs: number;
  windowEndMs: number;
  status: GameDayStatus;
  result?: {
    provenance: string;
    traceId?: string;
    notes: string;
    abortedCriterion?: string;
    confirmation?: Confirmation;
  };
}
export interface SLO {
  id: string;
  serviceId: string;
  name: string;
  cue: string;
  objectivePercent: number;
  windowDays: number;
  description: string;
  goodQuery: string;
  totalQuery: string;
  observed: { window: string; badRatio: number; source?: string }[];
}
export interface Incident {
  id: string;
  title: string;
  status: IncidentStatus;
  startMs: number;
  stepMs: number;
  workloadMW: (number | null)[];
  poiImportMW: (number | null)[];
  timeline: { atMs: number; kind: string; text: string }[];
  attribution: string;
  postmortem?: {
    summary: string;
    findings: { controllerId: string; processModelFlaw: string; recommendation: string }[];
  };
}
export interface GridEvent {
  id: string;
  kind: string;
  title: string;
  startMs: number;
  endMs: number;
  active: boolean;
}
export interface Rollout {
  id: string;
  serviceId: string;
  version: string;
  status: RolloutStatus;
  reason?: string;
}
export interface AuditEntry {
  seq: number;
  atMs: number;
  personaId: string;
  personaName: string;
  personaRole: Role;
  action: string;
  target: string;
  detail: string;
  userEntered?: boolean;
  generation?: number;
}
export interface State {
  meta: {
    id: string;
    name: string;
    company: string;
    createdAtMs: number;
    generation?: number;
    auditTrimmed?: number;
    planAsOfMs?: number;
  };
  personas: Persona[];
  sites: Site[];
  buildings: Building[];
  services: Service[];
  nodes: Node[];
  controlActions: Path[];
  feedback: Path[];
  losses: Loss[];
  hazards: Hazard[];
  ucas: UCA[];
  lossScenarios: LossScenario[];
  faults: Fault[];
  assertions: Assertion[];
  experiments: Experiment[];
  versions: ModelVersion[];
  pending: Pending[] | null;
  traces: TraceMeta[];
  requirements: Requirement[];
  evidence: EvidenceRecord[];
  gamedays: GameDay[];
  slos: SLO[];
  incidents: Incident[];
  gridEvents: GridEvent[];
  rollouts: Rollout[];
  live: { id: string; socPercent: number; sources?: Sources }[];
  audit: AuditEntry[];
}
export interface Proposal {
  scenarioId: string;
  tier: string;
  reasons: { ruleId: string; text: string }[];
  allowed: string[];
  locked: boolean;
  touchesPlant: string[] | null;
  reachesOT: boolean;
  confirmRoles: Role[];
}
export interface Metric {
  id: string;
  label: string;
  value: number | null;
  unit: string;
  numerator: number;
  denominator: number;
  target: string;
  meets: boolean | null;
  state: MetricState;
  note: string;
  source: string;
}
export type MetricState = "meets" | "below" | "at-risk" | "not-evaluated" | "no-data";
export interface BudgetStatus {
  sloId: string;
  serviceId: string;
  budgetRemainingPercent: number;
  exhausted: boolean;
  state: string;
  alerts: {
    severity: string;
    long: string;
    short: string;
    factor: number;
    longBurn: number;
    shortBurn: number;
    firing: boolean;
  }[];
}
export interface DeployCondition {
  id: string;
  ruleId: string;
  effect: string;
  active: boolean;
  text: string;
  serviceId?: string;
}
export interface Derived {
  headVersion: number;
  proposals: Record<string, Proposal>;
  stale: Record<string, string[]>;
  ucaStatus: Record<string, { confirmed: boolean; experiments: string[] | null; covered: boolean }>;
  hazardStatus: Record<
    string,
    {
      assertions: string[] | null;
      passing: string[] | null;
      failing: string[] | null;
      notEvaluated: string[] | null;
      state: "passing" | "failing" | "not-evaluated" | "untested";
    }
  >;
  recordResults: { recordId: string; assertionId: string; verdict: string; detail: string }[] | null;
  scorecard: Metric[];
  budgets: BudgetStatus[];
  evidence: {
    requirements: { requirementId: string; state: string; recordIds: string[] | null }[];
    evidenced: number;
    unverified: number;
    gaps: number;
    total: number;
  };
  deploySafety: { conditions: DeployCondition[]; held: boolean };
  selfTests: Record<string, [string, string]>;
}
export interface Job {
  id: string;
  kind: string;
  label: string;
  status: string;
  done: number;
  total: number;
  error?: string;
  position: number;
}
export interface Info {
  id: string;
  createdAtMs: number;
  lastAccessMs: number;
  pinned: boolean;
  expiresAtMs: number;
}
export interface ParamDef {
  key: string;
  unit: string;
  kind: string;
  label: string;
  min: number;
  max: number;
  default: number;
  source: string;
  bool: boolean;
}
export interface Meta {
  hardRules: { id: string; text: string; source: string }[];
  params: ParamDef[];
  kinds: { name: string; area: string; prefix: string }[];
  roles: Role[];
  rights: Partial<Record<Role, (Area | "*")[]>>;
  presets: { id: string; name: string; description: string }[];
  faultKinds: Record<string, string>;
  faultKindList: string[];
  signals: Record<string, string>;
  local: boolean;
  sweepLimits: Record<string, [number, number]>;
  maxSweepRuns: number;
  editsPerMinute: number;
  importMaxBytes: number;
  idleDays: number;
  askme: boolean;
  /** The server keeps no disk across restarts, so workspaces reset. */
  ephemeral: boolean;
}
export interface Refusal {
  ruleId: string;
  message: string;
  fix: string;
  target?: string;
  field?: string;
  line?: number;
}
export interface Trace {
  id: string;
  tMs: number[];
  channels: Record<string, number[]>;
  units: Record<string, string>;
}
export interface MetricDelta {
  id: string;
  label: string;
  unit: string;
  from: number | null;
  to: number | null;
  fromState: MetricState;
  toState: MetricState;
}
export interface Impact {
  newVersion?: number;
  newlyStale: string[];
  metrics: MetricDelta[];
  changes: number;
}
