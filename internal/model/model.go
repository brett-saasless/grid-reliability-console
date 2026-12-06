// Package model holds the workspace entities. The same types are the seed
// fixture, the import/export schema and the SQLite row bodies.
// Field names carry their unit for every physical quantity.
package model

// SchemaVersion is the versioned seed/import/export schema.
const SchemaVersion = 1

// Roles a persona can hold.
const (
	RoleSRE         = "sre"
	RoleInfra       = "infra"
	RoleControlsEE  = "controls-ee"
	RoleServiceTeam = "service-team"
	RoleCompliance  = "compliance"
	RoleLeadership  = "leadership"
	// RoleProduct is the data center product manager: owns the plant from
	// customer requirements through commissioning, reads everything here.
	RoleProduct = "product"
)

// Roles lists every role in display order.
var Roles = []string{RoleSRE, RoleInfra, RoleControlsEE, RoleServiceTeam, RoleCompliance, RoleLeadership, RoleProduct}

// EditorRoles are the roles that may confirm tiers and promote insights.
// Callers must not modify it.
var EditorRoles = []string{RoleSRE, RoleInfra, RoleControlsEE}

// Tiers a loss scenario can be confirmed at, from least to most isolated.
const (
	TierSoftwareChaos  = "software-chaos"
	TierGameDay        = "gameday"
	TierSimulationOnly = "simulation-only"
)

// Validation statuses of a model version.
const (
	ValUnvalidated   = "unvalidated"
	ValCommissioning = "validated-commissioning"
	ValDisturbance   = "validated-disturbance"
)

// Provenance of evidence and traces.
const (
	ProvSeeded      = "seeded"
	ProvImported    = "imported"
	ProvHandEntered = "hand-entered"
	ProvTwin        = "twin"
)

// Confirmation states for imported records and tiers.
const (
	ConfConfirmed           = "confirmed"
	ConfImportedUnconfirmed = "imported-unconfirmed"
)

// Meta describes the workspace itself.
type Meta struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	CreatedAtMs int64  `json:"createdAtMs"`
	Company     string `json:"company"`
	Fictional   bool   `json:"fictional"`
	// Generation counts resets to seed. Audit entries carry the generation
	// they were written in, so an entry from before a reset is never read as
	// being about the current entity with the same id.
	Generation int `json:"generation,omitempty"`
	// AuditTrimmed counts the oldest audit entries dropped at MaxAuditEntries.
	AuditTrimmed int `json:"auditTrimmed,omitempty"`
	// PlanAsOfMs is the scenario's own "today": plan views (energize dates,
	// due dates, GameDay windows) measure against it, not the browser clock,
	// so the fictional plan does not drift into the past as real time passes.
	PlanAsOfMs int64 `json:"planAsOfMs,omitempty"`
}

// MaxAuditEntries caps the audit trail. The whole trail is saved with
// every write, so it cannot grow without bound; past the cap the oldest
// entries are dropped and counted in Meta.AuditTrimmed.
const MaxAuditEntries = 5000

// Persona is a password-less mock identity.
type Persona struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Role   string `json:"role"`
	Avatar string `json:"avatar"`
	// UserEntered is kept only so older export files still parse; persona
	// names are never typed and import clears it.
	UserEntered bool `json:"userEntered,omitempty"`
}

// Site is a fictional campus or lab.
type Site struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Utility string `json:"utility"`
	Status  string `json:"status"`
	// LargeLoadTariff names the utility's large-load tariff, if any.
	LargeLoadTariff string            `json:"largeLoadTariff,omitempty"`
	Sources         map[string]string `json:"sources,omitempty"`
}

// Building is one data hall building on a site.
type Building struct {
	ID            string            `json:"id"`
	SiteID        string            `json:"siteId"`
	Name          string            `json:"name"`
	ITLoadMW      float64           `json:"itLoadMW"`
	MechLoadMW    float64           `json:"mechLoadMW"`
	BESSPowerMW   float64           `json:"bessPowerMW"`
	BESSDurationH float64           `json:"bessDurationH"`
	Status        string            `json:"status"`
	Sources       map[string]string `json:"sources,omitempty"`
	// The plant-product view: when the building energizes, for whom, and how
	// its load behaves (traditional, ai-variable, mixed or inference).
	EnergizeAtMs    int64  `json:"energizeAtMs,omitempty"`
	Customer        string `json:"customer,omitempty"`
	WorkloadProfile string `json:"workloadProfile,omitempty"`
	// FlexLoadPercent is the share of IT load the tenant contracted as
	// flexible (curtailable during a DR event); the rest is firm. Nil means
	// not agreed yet.
	FlexLoadPercent *float64 `json:"flexLoadPercent,omitempty"`
	// ContractedITMW is the IT load sold to tenants when that differs from
	// the installed ITLoadMW. Nil means the whole ITLoadMW.
	ContractedITMW *float64 `json:"contractedITMW,omitempty"`
	// OpportunisticLoadMW is load beyond the SLA, inside the IT nameplate,
	// that the EMS caps first in a flexibility request. Nil means none.
	OpportunisticLoadMW *float64 `json:"opportunisticLoadMW,omitempty"`
}

// OpportunisticMW is the building's opportunistic load, 0 when none is set.
func (b *Building) OpportunisticMW() float64 {
	if b == nil || b.OpportunisticLoadMW == nil {
		return 0
	}
	return *b.OpportunisticLoadMW
}

// Service is an owned or adjacent software service.
type Service struct {
	ID      string            `json:"id"`
	Name    string            `json:"name"`
	Owned   bool              `json:"owned"`
	Cluster string            `json:"cluster"`
	Zone    string            `json:"zone"`
	Sources map[string]string `json:"sources,omitempty"`
}

// Node is a controller or controlled process in the STPA control structure.
type Node struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Type       string `json:"type"`       // controller | process
	Zone       string `json:"zone"`       // IT | OT | external
	PlantAsset string `json:"plantAsset"` // BESS | PCS | PLC | none
	Layer      int    `json:"layer"`
	Notes      string `json:"notes,omitempty"`
}

// ControlAction is a control path from a controller to a controlled node.
type ControlAction struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	FromID string `json:"fromId"`
	ToID   string `json:"toId"`
	Via    string `json:"via"`
}

// Feedback is a feedback path back to a controller.
type Feedback struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	FromID string `json:"fromId"`
	ToID   string `json:"toId"`
	Via    string `json:"via"`
}

// Loss is an STPA system-level loss.
type Loss struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// Hazard is an STPA system-level hazard.
type Hazard struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	Severity string   `json:"severity"` // catastrophic | critical | marginal
	LossIDs  []string `json:"lossIds"`
}

// UCA is an unsafe control action, in one of the four STPA columns.
type UCA struct {
	ID              string            `json:"id"`
	ControlActionID string            `json:"controlActionId"`
	Type            string            `json:"type"` // not-provided | provided | timing | duration
	Text            string            `json:"text"`
	Context         string            `json:"context"`
	HazardIDs       []string          `json:"hazardIds"`
	AnalyzedBasis   map[string]string `json:"analyzedBasis,omitempty"`
	StaleNote       string            `json:"staleNote,omitempty"`
}

// TierConfirmation records the named human who confirmed a tier.
type TierConfirmation struct {
	Tier              string `json:"tier"`
	State             string `json:"state"` // confirmed | imported-unconfirmed
	PersonaID         string `json:"personaId,omitempty"`
	PersonaName       string `json:"personaName,omitempty"`
	PersonaRole       string `json:"personaRole,omitempty"`
	AtMs              int64  `json:"atMs,omitempty"`
	ProposalAtConfirm string `json:"proposalAtConfirm,omitempty"`
	UserEntered       bool   `json:"userEntered,omitempty"`
	// Rationale is the confirmer's one-line reason, required on every
	// confirmation so a sign-off is a decision, not a click.
	Rationale string `json:"rationale,omitempty"`
}

// LossScenario is a loss scenario under one UCA.
type LossScenario struct {
	ID                   string            `json:"id"`
	UCAID                string            `json:"ucaId"`
	Text                 string            `json:"text"`
	EventClass           string            `json:"eventClass"` // failure | disruption | disaster
	Phase                string            `json:"phase"`      // anticipation | coping | adaptation
	FaultIDs             []string          `json:"faultIds"`
	ThermalRunaway       bool              `json:"thermalRunaway"`
	FireProtectionDefeat bool              `json:"fireProtectionDefeat"`
	TimingWindow         string            `json:"timingWindow,omitempty"`
	Tier                 *TierConfirmation `json:"tier,omitempty"`
	AnalyzedBasis        map[string]string `json:"analyzedBasis,omitempty"`
	StaleNote            string            `json:"staleNote,omitempty"`
}

// Fault is a first-class, named, parameterised fault.
type Fault struct {
	ID           string             `json:"id"`
	Name         string             `json:"name"`
	Kind         string             `json:"kind"`
	PathType     string             `json:"pathType"` // control | feedback | electrical | software | thermal
	Injector     string             `json:"injector"` // twin | software-chaos
	TargetNodeID string             `json:"targetNodeId"`
	Params       map[string]float64 `json:"params"`
	Canonical    bool               `json:"canonical,omitempty"`
	Sources      map[string]string  `json:"sources,omitempty"`
}

// Condition is "signal op value", where value is a constant, a design-of-record
// parameter, or another signal scaled by Factor; Offset (same unit as the
// signal) is then added.
type Condition struct {
	Signal    string  `json:"signal"`
	Op        string  `json:"op"` // <= | >= | < | >
	Value     float64 `json:"value"`
	ParamRef  string  `json:"paramRef,omitempty"`
	SignalRef string  `json:"signalRef,omitempty"`
	Factor    float64 `json:"factor,omitempty"`
	Offset    float64 `json:"offset,omitempty"`
}

// Assertion is a temporal hazard assertion in one shape:
// trigger → within delay bound → response holds for T.
type Assertion struct {
	ID            string    `json:"id"`
	Title         string    `json:"title"`
	HazardIDs     []string  `json:"hazardIds"`
	Trigger       Condition `json:"trigger"`
	DelayBoundMs  float64   `json:"delayBoundMs"`
	DelayParamRef string    `json:"delayParamRef,omitempty"`
	Response      Condition `json:"response"`
	HoldMs        float64   `json:"holdMs"`
	Source        string    `json:"source,omitempty"`
}

// SweepRange randomises one fault or scenario parameter within limits.
type SweepRange struct {
	Target string  `json:"target"` // "<faultId>.<param>" or "scenario.drDurationS"
	Min    float64 `json:"min"`
	Max    float64 `json:"max"`
}

// Sweep is a randomised parameter sweep. Runs are capped at 200.
type Sweep struct {
	Runs   int          `json:"runs"`
	Seed   uint64       `json:"seed"`
	Ranges []SweepRange `json:"ranges"`
}

// SimScenario is the operating context an experiment runs in.
type SimScenario struct {
	DRStartS    float64 `json:"drStartS"`
	DRDurationS float64 `json:"drDurationS"`
	HorizonS    float64 `json:"horizonS"`
}

// Patch sets one design-of-record parameter on an experiment's working copy.
type Patch struct {
	Param string  `json:"param"`
	Value float64 `json:"value"`
}

// AssertionOutcome summarises one assertion across the runs of a result.
type AssertionOutcome struct {
	AssertionID      string `json:"assertionId"`
	Pass             int    `json:"pass"`
	Fail             int    `json:"fail"`
	NotTriggered     int    `json:"notTriggered"`
	Inconclusive     int    `json:"inconclusive"`
	Verdict          string `json:"verdict"` // pass | fail | not-triggered | inconclusive
	FirstViolationMs int64  `json:"firstViolationMs,omitempty"`
}

// RunMetrics are worst-case blast-radius metrics across runs.
type RunMetrics struct {
	MinSoCPercent           float64 `json:"minSoCPercent"`
	MaxGridImportDuringDRMW float64 `json:"maxGridImportDuringDRMW"`
	MinGridImportDuringDRMW float64 `json:"minGridImportDuringDRMW"`
	PostWindowDischargeMWh  float64 `json:"postWindowDischargeMWh"`
	MaxCellTempC            float64 `json:"maxCellTempC"`
	MaxRestoreAfterClearMs  float64 `json:"maxRestoreAfterClearMs"`
}

// ExpResult is one run (or sweep) of an experiment in the twin.
type ExpResult struct {
	RanAtMs          int64              `json:"ranAtMs"`
	ModelVersion     int                `json:"modelVersion"`
	ValidationStatus string             `json:"validationStatus"`
	Patched          bool               `json:"patched"`
	Runs             int                `json:"runs"`
	Status           string             `json:"status"` // complete | incomplete
	Assertions       []AssertionOutcome `json:"assertions"`
	Metrics          RunMetrics         `json:"metrics"`
	WorstRun         int                `json:"worstRun"`
	Basis            map[string]string  `json:"basis"`
}

// Experiment follows the chaos-twin four steps.
type Experiment struct {
	ID                 string      `json:"id"`
	Title              string      `json:"title"`
	UCAIDs             []string    `json:"ucaIds"`
	LossScenarioIDs    []string    `json:"lossScenarioIds"`
	FaultIDs           []string    `json:"faultIds"`
	AssertionIDs       []string    `json:"assertionIds"`
	Hypothesis         string      `json:"hypothesis"`
	Baseline           string      `json:"baseline"`
	Scenario           SimScenario `json:"scenario"`
	Sweep              *Sweep      `json:"sweep,omitempty"`
	Patches            []Patch     `json:"patches"`
	StartedOnVersion   int         `json:"startedOnVersion"`
	Stage              string      `json:"stage"` // hypothesis | ran | blast-radius | promoted
	Result             *ExpResult  `json:"result,omitempty"`
	DesignResult       *ExpResult  `json:"designResult,omitempty"`
	BlastRadius        string      `json:"blastRadius"`
	ConfirmingRecordID string      `json:"confirmingRecordId,omitempty"`
	PromotedVersion    int         `json:"promotedVersion,omitempty"`
	PromotionGate      string      `json:"promotionGate,omitempty"` // validated-twin | trace-evidence
	StaleNote          string      `json:"staleNote,omitempty"`
}

// ParamChange is one line of a version's patch list.
type ParamChange struct {
	Param string  `json:"param"`
	From  float64 `json:"from"`
	To    float64 `json:"to"`
}

// Reproduction records whether a version reproduced a validating trace.
type Reproduction struct {
	TraceID          string  `json:"traceId"`
	NRMSEPercent     float64 `json:"nrmsePercent"`
	TolerancePercent float64 `json:"tolerancePercent"`
	Reproduced       bool    `json:"reproduced"`
	Channel          string  `json:"channel"`
}

// ModelVersion is one version of the design of record.
type ModelVersion struct {
	Version            int                `json:"version"`
	CreatedAtMs        int64              `json:"createdAtMs"`
	CauseKind          string             `json:"causeKind"` // seed | promotion | edit | safety-rule
	CauseRef           string             `json:"causeRef,omitempty"`
	Summary            string             `json:"summary"`
	ActorName          string             `json:"actorName,omitempty"`
	ActorRole          string             `json:"actorRole,omitempty"`
	Params             map[string]float64 `json:"params"`
	Changes            []ParamChange      `json:"changes"`
	StructureHash      string             `json:"structureHash"`
	TwinValidated      bool               `json:"twinValidated"`
	ValidationStatus   string             `json:"validationStatus"`
	ValidatingTraceIDs []string           `json:"validatingTraceIds"`
	Reproductions      []Reproduction     `json:"reproductions"`
}

// PendingChange is a parametric safety-rule edit awaiting controls/EE confirmation.
type PendingChange struct {
	ID            string  `json:"id"`
	Param         string  `json:"param"`
	From          float64 `json:"from"`
	To            float64 `json:"to"`
	RequestedByID string  `json:"requestedById"`
	RequestedBy   string  `json:"requestedBy"`
	RequestedRole string  `json:"requestedRole"`
	AtMs          int64   `json:"atMs"`
}

// TraceMeta describes a stored trace-bearing record. Sample data is
// held beside the state, keyed by ID.
type TraceMeta struct {
	ID         string            `json:"id"`
	Title      string            `json:"title"`
	Provenance string            `json:"provenance"` // seeded | imported
	Format     string            `json:"format"`     // json | csv | comtrade
	Source     string            `json:"source"`
	Category   string            `json:"category"` // commissioning | disturbance | gameday
	Replay     *Replay           `json:"replay,omitempty"`
	Channels   []string          `json:"channels"`
	Units      map[string]string `json:"units"`
	Samples    int               `json:"samples"`
	DurationMs int64             `json:"durationMs"`
	Fictional  bool              `json:"fictional"`
}

// Replay tells the twin how to reproduce a trace for validation.
type Replay struct {
	Kind       string  `json:"kind"` // setpoint-step | voltage-dip | voltage-step
	AtMs       int64   `json:"atMs"`
	SetpointMW float64 `json:"setpointMW,omitempty"`
	DepthPU    float64 `json:"depthPU,omitempty"`
	DurationMs float64 `json:"durationMs,omitempty"`
	StepPU     float64 `json:"stepPU,omitempty"`
	HorizonMs  int64   `json:"horizonMs"`
	Channel    string  `json:"channel"`
}

// Requirement is one line of the commissioning / ride-through checklist.
type Requirement struct {
	ID           string `json:"id"`
	Text         string `json:"text"`
	EvidenceType string `json:"evidenceType"`
	BuildingID   string `json:"buildingId"`
	Source       string `json:"source"`
	// Who delivers the test and by when: a supplier, a contractor or an
	// internal team (all fictional), so a product manager can chase it.
	Owner     string `json:"owner,omitempty"`
	OwnerKind string `json:"ownerKind,omitempty"` // supplier | contractor | internal
	DueAtMs   int64  `json:"dueAtMs,omitempty"`
}

// Confirmation of an imported record by a correctly-roled persona.
type Confirmation struct {
	State       string `json:"state"`
	PersonaID   string `json:"personaId,omitempty"`
	PersonaName string `json:"personaName,omitempty"`
	PersonaRole string `json:"personaRole,omitempty"`
	AtMs        int64  `json:"atMs,omitempty"`
}

// EvidenceRecord is a commissioning, ride-through or load-model record.
type EvidenceRecord struct {
	ID           string        `json:"id"`
	Type         string        `json:"type"` // full-load | no-load | voltage-step-plus10 | voltage-step-minus10 | ride-through | load-model | bess-load-step
	BuildingID   string        `json:"buildingId"`
	Title        string        `json:"title"`
	DateMs       int64         `json:"dateMs"`
	Result       string        `json:"result"` // recorded | pass | fail
	Provenance   string        `json:"provenance"`
	TraceID      string        `json:"traceId,omitempty"`
	Confirmation *Confirmation `json:"confirmation,omitempty"`
	UCAIDs       []string      `json:"ucaIds"`
	AssertionIDs []string      `json:"assertionIds"`
	Notes        string        `json:"notes,omitempty"`
	UserEntered  bool          `json:"userEntered,omitempty"`
}

// Signoff on a GameDay plan.
type Signoff struct {
	Role        string `json:"role"`
	PersonaID   string `json:"personaId"`
	PersonaName string `json:"personaName"`
	AtMs        int64  `json:"atMs"`
}

// GameDayResult is attached when a GameDay runs.
type GameDayResult struct {
	Provenance       string        `json:"provenance"`
	TraceID          string        `json:"traceId,omitempty"`
	Notes            string        `json:"notes"`
	AbortedCriterion string        `json:"abortedCriterion,omitempty"`
	Confirmation     *Confirmation `json:"confirmation,omitempty"`
}

// GameDay is a supervised exercise plan.
type GameDay struct {
	ID               string         `json:"id"`
	Title            string         `json:"title"`
	Scope            string         `json:"scope"`
	BlastRadius      string         `json:"blastRadius"`
	AbortCriteria    []string       `json:"abortCriteria"`
	RequiredSignoffs []string       `json:"requiredSignoffs"`
	Signoffs         []Signoff      `json:"signoffs"`
	UCAIDs           []string       `json:"ucaIds"`
	AssertionIDs     []string       `json:"assertionIds"`
	WindowStartMs    int64          `json:"windowStartMs"`
	WindowEndMs      int64          `json:"windowEndMs"`
	Status           string         `json:"status"` // draft | ready | running | completed | aborted
	Result           *GameDayResult `json:"result,omitempty"`
}

// SLOWindow is an observed bad-event ratio over one window.
type SLOWindow struct {
	Window   string  `json:"window"` // 5m 30m 1h 2h 6h 1d 3d 30d
	BadRatio float64 `json:"badRatio"`
	Source   string  `json:"source,omitempty"`
}

// SLO is authored in CUE. The structured fields are derived from
// the CUE source on every save.
type SLO struct {
	ID               string      `json:"id"`
	ServiceID        string      `json:"serviceId"`
	Name             string      `json:"name"`
	CUE              string      `json:"cue"`
	ObjectivePercent float64     `json:"objectivePercent"`
	WindowDays       int         `json:"windowDays"`
	Description      string      `json:"description"`
	GoodQuery        string      `json:"goodQuery"`
	TotalQuery       string      `json:"totalQuery"`
	Observed         []SLOWindow `json:"observed"`
}

// TimelineEntry is one line of an incident timeline.
type TimelineEntry struct {
	AtMs int64  `json:"atMs"`
	Kind string `json:"kind"` // workload | poi | note | action
	Text string `json:"text"`
}

// CASTFinding is one controller-level finding of a CAST postmortem.
type CASTFinding struct {
	ControllerID     string `json:"controllerId"`
	ProcessModelFlaw string `json:"processModelFlaw"`
	Recommendation   string `json:"recommendation"`
}

// Postmortem is a CAST-style analysis, linked to the control structure.
type Postmortem struct {
	Summary  string        `json:"summary"`
	Findings []CASTFinding `json:"findings"`
}

// Incident correlates workload telemetry with POI electrical data.
type Incident struct {
	ID          string          `json:"id"`
	Title       string          `json:"title"`
	Status      string          `json:"status"` // open | closed
	StartMs     int64           `json:"startMs"`
	StepMs      int64           `json:"stepMs"`
	WorkloadMW  []*float64      `json:"workloadMW"`
	POIImportMW []*float64      `json:"poiImportMW"`
	Timeline    []TimelineEntry `json:"timeline"`
	Attribution string          `json:"attribution"`
	Postmortem  *Postmortem     `json:"postmortem,omitempty"`
}

// GridEvent is a DR event or other grid obligation window.
type GridEvent struct {
	ID      string `json:"id"`
	Kind    string `json:"kind"` // dr
	Title   string `json:"title"`
	StartMs int64  `json:"startMs"`
	EndMs   int64  `json:"endMs"`
	Active  bool   `json:"active"`
}

// Rollout is a deploy subject to the deploy-safety policy.
type Rollout struct {
	ID        string `json:"id"`
	ServiceID string `json:"serviceId"`
	Version   string `json:"version"`
	Status    string `json:"status"` // planned | in-progress | held | slowed | done
	Reason    string `json:"reason,omitempty"`
}

// Live is the twin's current plant snapshot used by the deploy-safety panel.
type Live struct {
	ID         string            `json:"id"`
	SoCPercent float64           `json:"socPercent"`
	Sources    map[string]string `json:"sources,omitempty"`
}

// AuditEntry records persona and confirmation activity.
type AuditEntry struct {
	Seq         int    `json:"seq"`
	AtMs        int64  `json:"atMs"`
	PersonaID   string `json:"personaId"`
	PersonaName string `json:"personaName"`
	PersonaRole string `json:"personaRole"`
	Action      string `json:"action"`
	Target      string `json:"target"`
	Detail      string `json:"detail"`
	UserEntered bool   `json:"userEntered,omitempty"`
	Generation  int    `json:"generation,omitempty"`
}

// State is the whole mutable state of one workspace.
type State struct {
	SchemaVersion  int               `json:"schemaVersion"`
	Meta           Meta              `json:"meta"`
	Personas       []*Persona        `json:"personas"`
	Sites          []*Site           `json:"sites"`
	Buildings      []*Building       `json:"buildings"`
	Services       []*Service        `json:"services"`
	Nodes          []*Node           `json:"nodes"`
	ControlActions []*ControlAction  `json:"controlActions"`
	Feedback       []*Feedback       `json:"feedback"`
	Losses         []*Loss           `json:"losses"`
	Hazards        []*Hazard         `json:"hazards"`
	UCAs           []*UCA            `json:"ucas"`
	LossScenarios  []*LossScenario   `json:"lossScenarios"`
	Faults         []*Fault          `json:"faults"`
	Assertions     []*Assertion      `json:"assertions"`
	Experiments    []*Experiment     `json:"experiments"`
	Versions       []*ModelVersion   `json:"versions"`
	Pending        []*PendingChange  `json:"pending"`
	Traces         []*TraceMeta      `json:"traces"`
	Requirements   []*Requirement    `json:"requirements"`
	Evidence       []*EvidenceRecord `json:"evidence"`
	GameDays       []*GameDay        `json:"gamedays"`
	SLOs           []*SLO            `json:"slos"`
	Incidents      []*Incident       `json:"incidents"`
	GridEvents     []*GridEvent      `json:"gridEvents"`
	Rollouts       []*Rollout        `json:"rollouts"`
	Live           []*Live           `json:"live"`
	Audit          []*AuditEntry     `json:"audit"`
}

// Head returns the current design-of-record version.
func (s *State) Head() *ModelVersion {
	if len(s.Versions) == 0 {
		return nil
	}
	return s.Versions[len(s.Versions)-1]
}

// Param returns the head value of a design-of-record parameter.
func (s *State) Param(key string) float64 {
	if h := s.Head(); h != nil {
		return h.Params[key]
	}
	return 0
}
