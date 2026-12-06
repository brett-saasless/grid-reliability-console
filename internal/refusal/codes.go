package refusal

import "net/http"

// Code names the rule a refusal enforces. Codes are part of the API: the web
// shows them, tests match on them and exports embed them, so a code is never
// renamed or reused once shipped.
type Code string

// Kind returns the code's kind. A code missing from the table is KindInvalid.
func (c Code) Kind() Kind { return kinds[c] }

// Kind is the class of a refusal, which decides its HTTP status.
type Kind int

const (
	// KindInvalid means the request is well formed but what it asks for breaks a rule.
	KindInvalid Kind = iota
	// KindMalformed means the request itself could not be read.
	KindMalformed
	// KindForbidden means the signed-in persona may not do this.
	KindForbidden
	// KindNotFound means the thing the request names does not exist.
	KindNotFound
	// KindConflict means the request is fine, but not in the current state.
	KindConflict
	// KindTooLarge means the request body is over its size cap.
	KindTooLarge
	// KindRateLimited means the caller has used up a rate limit.
	KindRateLimited
	// KindUnavailable means the server cannot take this on right now.
	KindUnavailable
)

// HTTPStatus is the status an API response carries for a refusal of kind k.
func (k Kind) HTTPStatus() int {
	switch k {
	case KindMalformed:
		return http.StatusBadRequest
	case KindForbidden:
		return http.StatusForbidden
	case KindNotFound:
		return http.StatusNotFound
	case KindConflict:
		return http.StatusConflict
	case KindTooLarge:
		return http.StatusRequestEntityTooLarge
	case KindRateLimited:
		return http.StatusTooManyRequests
	case KindUnavailable:
		return http.StatusServiceUnavailable
	default:
		return http.StatusUnprocessableEntity
	}
}

// Hard safety rules. They live outside the design of record and no persona,
// insight, edit or import can change them.
const (
	// HardThermalRunaway fires when a fire-defeating scenario or fault would
	// leave simulation-only.
	HardThermalRunaway Code = "hard.thermal-runaway"
	// HardOTZone fires when a software-chaos tier or injector would reach an
	// OT-zone node.
	HardOTZone Code = "hard.ot-zone"
	// HardReadOnly fires on an edit to a fact a hard rule depends on.
	HardReadOnly Code = "hard.read-only"
)

// Personas and edit rights.
const (
	// NoPersona fires when a write arrives with no signed-in persona.
	NoPersona Code = "persona.none"
	// EditRights fires when the persona's role may not edit this area.
	EditRights Code = "persona.edit-rights"
	// PersonaRole fires on a role outside the fixed role list.
	PersonaRole Code = "persona.role"
	// PersonaName fires when a client tries to name a persona.
	PersonaName Code = "persona.name"
	// LastManager fires when a change would leave no persona able to manage
	// the workspace.
	LastManager Code = "persona.last-manager"
)

// Confirmations: tiers, controls/EE sign-off and pending changes.
const (
	// ConfirmTier fires on a tier that is not one of the known tiers.
	ConfirmTier Code = "confirm.tier"
	// ConfirmControlsEE fires when anything touching BESS, PCS or PLC is
	// confirmed by a persona other than controls/EE.
	ConfirmControlsEE Code = "confirm.controls-ee"
	// ConfirmSafetyRule fires when a safety-rule parameter change is confirmed
	// or promoted by a persona other than controls/EE.
	ConfirmSafetyRule Code = "confirm.safety-rule"
	// ConfirmRationale fires on a confirmation with no rationale, or one too long.
	ConfirmRationale Code = "confirm.rationale"
	// ConfirmNotPending fires when confirming a record that awaits nothing.
	ConfirmNotPending Code = "confirm.not-pending"
	// ChangeUnchanged fires when a proposed change sets the value it already has.
	ChangeUnchanged Code = "change.unchanged"
)

// Entities, references and the CUE schema.
const (
	// NotFound fires when the request names an entity, trace, persona or
	// pending change that does not exist.
	NotFound Code = "not-found"
	// EntityKind fires on an entity kind the API does not list.
	EntityKind Code = "entity.kind"
	// EntityID fires on an edit that changes an entity's ID.
	EntityID Code = "entity.id"
	// SystemField fires on an edit to a field only a domain action sets.
	SystemField Code = "entity.system-field"
	// EntityShape fires when fields do not decode as the entity's Go type.
	EntityShape Code = "entity.shape"
	// EntitySchema fires when an entity does not unify with its CUE definition.
	EntitySchema Code = "entity.schema"
	// MissingRef fires when an entity references an ID that does not exist.
	MissingRef Code = "entity.missing-ref"
	// Fanout fires when one list field links more IDs than the cap.
	Fanout Code = "entity.fanout"
	// ParamUnknown fires on a parameter not defined in specs/params.cue.
	ParamUnknown Code = "param.unknown"
	// ParamRange fires on a parameter value outside its defined range.
	ParamRange Code = "param.out-of-range"
	// ParamSwitch fires on an on/off parameter set to anything but 0 or 1.
	ParamSwitch Code = "param.on-off"
)

// Workspaces and server capacity.
const (
	// WorkspaceNotFound fires on a workspace link that is invalid, expired or
	// deleted.
	WorkspaceNotFound Code = "workspace.not-found"
	// WorkspaceFull fires when a workspace already holds the entity cap.
	WorkspaceFull Code = "workspace.entity-cap"
	// WorkspaceCapacity fires when every stored workspace is pinned, so no
	// new one can be created.
	WorkspaceCapacity Code = "workspace.capacity"
	// WorkspaceDeleteBusy fires when deleting a workspace with a job running.
	WorkspaceDeleteBusy Code = "workspace.delete-busy"
	// RecomputeBusy fires when every recompute slot stays taken past the wait.
	RecomputeBusy Code = "workspace.recompute-busy"
	// JobBusy fires when a workspace already has a simulation job running.
	JobBusy Code = "job.busy"
)

// Rate limits.
const (
	// RateLimitEdits fires when a workspace makes too many edits in a minute.
	RateLimitEdits Code = "rate-limit.edits"
	// RateLimitWorkspaces fires when one address starts too many workspaces
	// in an hour.
	RateLimitWorkspaces Code = "rate-limit.workspaces"
	// RateLimitAskMe fires when an address or workspace asks AskMe too many
	// questions in an hour.
	RateLimitAskMe Code = "rate-limit.askme"
)

// Faults, assertions, experiments and sweeps.
const (
	// FaultPathType fires when a fault's path type does not match its kind.
	FaultPathType Code = "fault.path-type"
	// AssertionSelfTest fires when an assertion does not pass its known-good
	// trace and fail its known-bad one.
	AssertionSelfTest Code = "assertion.self-test"
	// ExperimentHorizon fires when an experiment ends before its flexibility request does.
	ExperimentHorizon Code = "experiment.horizon"
	// ExperimentNoAssertions fires when running an experiment with no assertions.
	ExperimentNoAssertions Code = "experiment.no-assertions"
	// ExperimentNoPatches fires on a design run of an experiment with no patches.
	ExperimentNoPatches Code = "experiment.no-patches"
	// SweepRuns fires on a sweep run count outside 1 to the cap.
	SweepRuns Code = "sweep.runs"
	// SweepTarget fires on a sweep that targets anything but a fault parameter.
	SweepTarget Code = "sweep.target"
	// SweepRange fires on a sweep range outside the parameter's realistic limits.
	SweepRange Code = "sweep.range"
)

// Promotion to the design of record, and the evidence it rests on.
const (
	// PromoteDone fires when promoting an experiment already promoted.
	PromoteDone Code = "promote.already-promoted"
	// PromoteNoPatches fires when promoting an experiment with no design change.
	PromoteNoPatches Code = "promote.no-patches"
	// PromoteHeadMoved fires when the design of record moved since the
	// experiment's design run.
	PromoteHeadMoved Code = "promote.head-moved"
	// PromoteNoDesignRun fires when an experiment has no current design run.
	PromoteNoDesignRun Code = "promote.no-design-run"
	// PromoteDesignFails fires when the design run fails an assertion.
	PromoteDesignFails Code = "promote.design-fails"
	// PromoteFidelityGate fires when an insight from an unvalidated model has
	// no confirming record.
	PromoteFidelityGate Code = "promote.fidelity-gate"
	// EvidenceTraceOnly fires when a confirming record is not a confirmed,
	// trace-bearing record.
	EvidenceTraceOnly Code = "evidence.trace-only"
	// EvidenceUnrelated fires when a confirming record covers none of the
	// experiment's UCAs or assertions.
	EvidenceUnrelated Code = "evidence.unrelated"
	// EvidenceFails fires when a confirming record fails a linked assertion.
	EvidenceFails Code = "evidence.record-fails"
)

// GameDays.
const (
	// GameDaySignoffRole fires on a sign-off by a role the plan does not list.
	GameDaySignoffRole Code = "gameday.signoff-role"
	// GameDaySignoffDone fires on a second sign-off from the same role.
	GameDaySignoffDone Code = "gameday.signoff-done"
	// GameDaySignoffsMissing fires when starting a GameDay without every sign-off.
	GameDaySignoffsMissing Code = "gameday.signoffs-missing"
	// GameDayTransition fires on a status change out of draft, ready,
	// running, completed order.
	GameDayTransition Code = "gameday.transition"
	// GameDayAbortCriterion fires when an abort names no criterion of the plan.
	GameDayAbortCriterion Code = "gameday.abort-criterion"
	// GameDayResultStatus fires when recording results for a GameDay not started.
	GameDayResultStatus Code = "gameday.result-status"
)

// SLOs, their CUE source and the validator that compiles it.
const (
	// SLOBadRatio fires on an observed bad ratio outside 0 to 1.
	SLOBadRatio Code = "slo.bad-ratio"
	// SLOPreset fires on an unknown SLO preset, or one whose SLO is missing.
	SLOPreset Code = "slo.preset"
	// SpecInvalidCUE fires when an SLO's CUE does not compile or satisfy #SLOSpec.
	SpecInvalidCUE Code = "spec.invalid-cue"
	// SpecTooLong fires on SLO CUE source over the size cap.
	SpecTooLong Code = "spec.too-long"
	// SpecImport fires on SLO CUE that imports a package.
	SpecImport Code = "spec.import"
	// SpecAttribute fires on SLO CUE that uses @embed or @extern.
	SpecAttribute Code = "spec.attribute"
	// ValidatorBusy fires when no validator slot frees up in time.
	ValidatorBusy Code = "validator.busy"
	// ValidatorTimeout fires when the CUE takes longer than its budget.
	ValidatorTimeout Code = "validator.timeout"
	// ValidatorLimit fires when the validator hits its memory or CPU limit.
	ValidatorLimit Code = "validator.limit"
	// ValidatorReply fires when the validator's answer is over its size cap.
	ValidatorReply Code = "validator.reply"
	// ValidatorImportBudget fires when one import's SLOs use up their shared budget.
	ValidatorImportBudget Code = "validator.import-budget"
)

// Tier-rule reasons. These label why the engine proposed a tier; they explain
// a proposal and never refuse anything.
const (
	// TierGridDisturbance proposes simulation-only for an electrical
	// disturbance, which no software injector can produce.
	TierGridDisturbance Code = "tier.grid-disturbance"
	// TierDisaster proposes simulation-only for beyond-system impact.
	TierDisaster Code = "tier.disaster"
	// TierITOnly proposes software chaos when every fault targets IT-zone software.
	TierITOnly Code = "tier.it-only"
)

// Rollouts and the deploy-safety policy.
const (
	// RolloutStatus fires on an edit that moves a rollout out of planned.
	RolloutStatus Code = "rollout.status"
	// DeployDREvent holds a rollout while a flexibility request is active.
	DeployDREvent Code = "deploy.dr-event"
	// DeploySOCFloor holds a rollout while state of charge is below the floor.
	DeploySOCFloor Code = "deploy.soc-floor"
	// DeployGameDay holds a rollout while a GameDay is running.
	DeployGameDay Code = "deploy.gameday-window"
	// DeployErrorBudget holds a rollout whose service's error budget is spent.
	DeployErrorBudget Code = "deploy.error-budget"
	// DeployBudgetLow slows a rollout whose service's error budget is low.
	DeployBudgetLow Code = "deploy.budget-low"
)

// Requests, imports and exports.
const (
	// BadBody fires on a request body that is not valid JSON.
	BadBody Code = "request.body"
	// ImportSize fires on an import body over the size cap.
	ImportSize Code = "import.size"
	// ImportDepth fires on an import nested deeper than the JSON depth cap.
	ImportDepth Code = "import.depth"
	// ImportFormat fires on a file that is not a workspace export.
	ImportFormat Code = "import.format"
	// ImportSchemaVersion fires on a workspace file of another schema version.
	ImportSchemaVersion Code = "import.schema-version"
	// ImportCount fires on an import with more entities of a kind than the cap.
	ImportCount Code = "import.count"
	// ImportFanout fires on an import that links more IDs from one list than the cap.
	ImportFanout Code = "import.fanout"
	// ImportNoVersion fires on a workspace file with no design-of-record version.
	ImportNoVersion Code = "import.no-version"
	// ImportCSV fires on a CSV file that cannot be read as the table's columns.
	ImportCSV Code = "import.csv"
	// ImportRow fires on one CSV row that cannot be imported.
	ImportRow Code = "import.row"
	// TraceID fires on an imported trace ID that is not of the form TR-n.
	TraceID Code = "trace.id"
	// TraceInvalid fires on trace samples that do not validate.
	TraceInvalid Code = "trace.invalid"
	// TraceMissing fires on trace metadata with no samples in the file.
	TraceMissing Code = "trace.missing"
	// TraceOrphan fires on trace samples with no trace record in the file.
	TraceOrphan Code = "trace.orphan"
	// ExportFormat fires on an export format the server does not write.
	ExportFormat Code = "export.format"
)

// AskMe.
const (
	// AskMeOff fires when the server has no Anthropic API key.
	AskMeOff Code = "askme.off"
	// AskMeInput fires on a conversation that cannot be read or is too long.
	AskMeInput Code = "askme.input"
	// AskMeBudget fires when the server's AskMe spend budget is used up.
	AskMeBudget Code = "askme.budget"
)

// kinds lists every code's kind. Invalid codes are listed too, so the
// table is the one place to check that every code has been classified.
var kinds = map[Code]Kind{
	HardThermalRunaway: KindForbidden,
	HardOTZone:         KindForbidden,
	HardReadOnly:       KindForbidden,

	NoPersona:   KindForbidden,
	EditRights:  KindForbidden,
	PersonaRole: KindInvalid,
	PersonaName: KindInvalid,
	LastManager: KindConflict,

	ConfirmTier:       KindInvalid,
	ConfirmControlsEE: KindForbidden,
	ConfirmSafetyRule: KindForbidden,
	ConfirmRationale:  KindInvalid,
	ConfirmNotPending: KindConflict,
	ChangeUnchanged:   KindInvalid,

	NotFound:     KindNotFound,
	EntityKind:   KindNotFound,
	EntityID:     KindInvalid,
	SystemField:  KindInvalid,
	EntityShape:  KindInvalid,
	EntitySchema: KindInvalid,
	MissingRef:   KindInvalid,
	Fanout:       KindInvalid,
	ParamUnknown: KindInvalid,
	ParamRange:   KindInvalid,
	ParamSwitch:  KindInvalid,

	WorkspaceNotFound:   KindNotFound,
	WorkspaceFull:       KindConflict,
	WorkspaceCapacity:   KindUnavailable,
	WorkspaceDeleteBusy: KindConflict,
	RecomputeBusy:       KindUnavailable,
	JobBusy:             KindConflict,

	RateLimitEdits:      KindRateLimited,
	RateLimitWorkspaces: KindRateLimited,
	RateLimitAskMe:      KindRateLimited,

	FaultPathType:          KindInvalid,
	AssertionSelfTest:      KindInvalid,
	ExperimentHorizon:      KindInvalid,
	ExperimentNoAssertions: KindConflict,
	ExperimentNoPatches:    KindConflict,
	SweepRuns:              KindInvalid,
	SweepTarget:            KindInvalid,
	SweepRange:             KindInvalid,

	PromoteDone:         KindConflict,
	PromoteNoPatches:    KindConflict,
	PromoteHeadMoved:    KindConflict,
	PromoteNoDesignRun:  KindConflict,
	PromoteDesignFails:  KindConflict,
	PromoteFidelityGate: KindConflict,
	EvidenceTraceOnly:   KindInvalid,
	EvidenceUnrelated:   KindInvalid,
	EvidenceFails:       KindConflict,

	GameDaySignoffRole:     KindForbidden,
	GameDaySignoffDone:     KindConflict,
	GameDaySignoffsMissing: KindConflict,
	GameDayTransition:      KindConflict,
	GameDayAbortCriterion:  KindInvalid,
	GameDayResultStatus:    KindConflict,

	SLOBadRatio:           KindInvalid,
	SLOPreset:             KindInvalid,
	SpecInvalidCUE:        KindInvalid,
	SpecTooLong:           KindInvalid,
	SpecImport:            KindInvalid,
	SpecAttribute:         KindInvalid,
	ValidatorBusy:         KindUnavailable,
	ValidatorTimeout:      KindInvalid,
	ValidatorLimit:        KindInvalid,
	ValidatorReply:        KindInvalid,
	ValidatorImportBudget: KindInvalid,

	TierGridDisturbance: KindInvalid,
	TierDisaster:        KindInvalid,
	TierITOnly:          KindInvalid,

	RolloutStatus:     KindInvalid,
	DeployDREvent:     KindConflict,
	DeploySOCFloor:    KindConflict,
	DeployGameDay:     KindConflict,
	DeployErrorBudget: KindConflict,
	DeployBudgetLow:   KindConflict,

	BadBody:             KindMalformed,
	ImportSize:          KindTooLarge,
	ImportDepth:         KindInvalid,
	ImportFormat:        KindInvalid,
	ImportSchemaVersion: KindInvalid,
	ImportCount:         KindInvalid,
	ImportFanout:        KindInvalid,
	ImportNoVersion:     KindInvalid,
	ImportCSV:           KindInvalid,
	ImportRow:           KindInvalid,
	TraceID:             KindInvalid,
	TraceInvalid:        KindInvalid,
	TraceMissing:        KindInvalid,
	TraceOrphan:         KindInvalid,
	ExportFormat:        KindInvalid,

	AskMeOff:    KindUnavailable,
	AskMeInput:  KindInvalid,
	AskMeBudget: KindUnavailable,
}
