package seedgen

import (
	"context"
	"fmt"
	"os"
	"time"

	"gridrc/internal/bus"
	"gridrc/internal/clock"
	"gridrc/internal/designofrecord"
	"gridrc/internal/jobs"
	"gridrc/internal/model"
	"gridrc/internal/sim"
	"gridrc/internal/workspace"
	"gridrc/specs"
)

// Epoch of the seed's fictional history: 2026-10-12 01:00 PST.
const epochMs int64 = 1791795600000

const fic = "Fictional, generated for this demo"

func f64(v float64) *float64 { return &v }

func base(sp *specs.Specs) (*model.State, map[string]*model.Trace) {
	s := &model.State{SchemaVersion: model.SchemaVersion}
	s.Meta = model.Meta{ID: "seed", Name: "Larch Hollow reliability workspace", Company: "Fenmoor Compute (fictional)", Fictional: true, CreatedAtMs: epochMs, PlanAsOfMs: epochMs}
	s.Personas = []*model.Persona{
		{ID: "P-1", Name: "Sasha", Role: model.RoleSRE, Avatar: model.RoleSRE},
		{ID: "P-2", Name: "Ivo", Role: model.RoleInfra, Avatar: model.RoleInfra},
		{ID: "P-3", Name: "Cleo", Role: model.RoleControlsEE, Avatar: model.RoleControlsEE},
		{ID: "P-4", Name: "Sefa", Role: model.RoleServiceTeam, Avatar: model.RoleServiceTeam},
		{ID: "P-5", Name: "Carmen", Role: model.RoleCompliance, Avatar: model.RoleCompliance},
		{ID: "P-6", Name: "Lena", Role: model.RoleLeadership, Avatar: model.RoleLeadership},
		{ID: "P-7", Name: "Pia", Role: model.RoleProduct, Avatar: model.RoleProduct},
	}
	bessSrc := "Published figure: 70 MW × 4 h per building for 50 MW compute + 20 MW other. At a full request the battery exactly matches the building's 70 MW; the curtailment ladder gives the margin."
	loadSrc := map[string]string{"itLoadMW": "Role research: ~50 MW compute per building, used as a parameter", "mechLoadMW": "Role research: ~20 MW other load, used as a parameter",
		"bessPowerMW": bessSrc, "bessDurationH": "Parameter; 4 h reported, sizing is a conflict",
		"flexLoadPercent": "Tenant contract, assumed: share of IT load the tenant agreed to curtail as flexible; the rest is firm"}
	b5Src := map[string]string{"itLoadMW": loadSrc["itLoadMW"], "mechLoadMW": loadSrc["mechLoadMW"], "bessDurationH": loadSrc["bessDurationH"],
		"bessPowerMW": bessSrc, "flexLoadPercent": "Tenants' contracts: no flexible share",
		"contractedITMW": "Tenant contracts, assumed: 42 MW firm (Pell Inference 30, Kestrel Bank 12) plus a 6 MW opportunistic block; 50 MW is installed"}
	b6Src := map[string]string{"itLoadMW": loadSrc["itLoadMW"], "mechLoadMW": loadSrc["mechLoadMW"], "bessDurationH": loadSrc["bessDurationH"],
		"bessPowerMW": bessSrc, "energizeAtMs": "Assumed: 2027-12-01 00:00 PST",
		"flexLoadPercent": "Tenant contract, assumed: Quillon Markets agreed 6 MW flexible of 46 MW (40 firm + 6 flexible), so 100 × 6 ÷ 46"}
	s.Sites = []*model.Site{
		{ID: "SITE-1", Name: "Larch Hollow campus", Utility: "Ashgrove Valley Power (fictional)", Status: "commissioning", Sources: map[string]string{"status": fic}},
		{ID: "SITE-2", Name: "Corran Flats campus", Utility: "Tessel River Electric Co-op (fictional)", Status: "pre-operational", LargeLoadTariff: TariffName, Sources: map[string]string{"status": "No site of the real company operates today; fictional", "largeLoadTariff": "Assumed: fictional large-load tariff, generated for this demo"}},
		{ID: "SITE-3", Name: "Fenmoor HIL lab", Utility: "Lab supply (fictional)", Status: "lab", Sources: map[string]string{"status": "Emulated test platform, after published validation practice"}},
		{ID: "SITE-4", Name: "Sallow Ridge campus", Utility: "Brackwater Public Power (fictional)", Status: "pre-operational", Sources: map[string]string{"status": "Fictional Pacific Northwest campus; generated for this demo"}},
		{ID: "SITE-5", Name: "Wrenmoor Quay facility", Utility: "Harrow Bay Municipal Light (fictional)", Status: "commissioning", Sources: map[string]string{"status": "Fictional single-building facility; generated for this demo"}},
	}
	s.Buildings = []*model.Building{
		{ID: "B-1", SiteID: "SITE-1", Name: "Larch Hollow DH1", ITLoadMW: 50, MechLoadMW: 20, BESSPowerMW: 70, BESSDurationH: 4, Status: "commissioning", Sources: loadSrc,
			EnergizeAtMs: 1814428800000, Customer: "Ostara AI (fictional tenant)", WorkloadProfile: "ai-variable", FlexLoadPercent: f64(60)},
		{ID: "B-2", SiteID: "SITE-1", Name: "Larch Hollow DH2", ITLoadMW: 50, MechLoadMW: 20, BESSPowerMW: 70, BESSDurationH: 4, Status: "commissioning", Sources: loadSrc,
			EnergizeAtMs: 1822374000000, Customer: "Halden Cloud (fictional tenant)", WorkloadProfile: "mixed", FlexLoadPercent: f64(20)},
		{ID: "B-3", SiteID: "SITE-2", Name: "Corran Flats DH1", ITLoadMW: 50, MechLoadMW: 20, BESSPowerMW: 70, BESSDurationH: 4, Status: "pre-operational", Sources: loadSrc,
			Customer: "unassigned", WorkloadProfile: "traditional"},
		{ID: "B-4", SiteID: "SITE-3", Name: "HIL emulator bay", ITLoadMW: 1, MechLoadMW: 0.2, BESSPowerMW: 1, BESSDurationH: 1, Status: "lab",
			Sources: map[string]string{"itLoadMW": "Lab: emulated load only", "mechLoadMW": "Parameter, assumed", "bessPowerMW": "Lab: emulates a 70 MW building on a 1 MW rig", "bessDurationH": "Lab: emulated BESS, 1 h"}},
		{ID: "B-5", SiteID: "SITE-1", Name: "Larch Hollow DH3", ITLoadMW: 50, MechLoadMW: 20, BESSPowerMW: 70, BESSDurationH: 4, Status: "commissioning", Sources: b5Src,
			EnergizeAtMs: 1835510400000, Customer: "Pell Inference and Kestrel Bank (fictional tenants)", WorkloadProfile: "inference", FlexLoadPercent: f64(0), ContractedITMW: f64(48), OpportunisticLoadMW: f64(6)},
		{ID: "B-6", SiteID: "SITE-5", Name: "Wrenmoor Quay", ITLoadMW: 50, MechLoadMW: 20, BESSPowerMW: 70, BESSDurationH: 4, Status: "commissioning", Sources: b6Src,
			EnergizeAtMs: 1827648000000, Customer: "Quillon Markets (fictional tenant)", WorkloadProfile: "mixed", FlexLoadPercent: f64(600.0 / 46), OpportunisticLoadMW: f64(4)},
	}
	s.Services = []*model.Service{
		{ID: "SVC-1", Name: "api-gateway", Owned: true, Cluster: "eks-cloud", Zone: "IT", Sources: map[string]string{"owned": "Role research: owned deliverable"}},
		{ID: "SVC-2", Name: "authn", Owned: true, Cluster: "eks-cloud", Zone: "IT", Sources: map[string]string{"owned": "Role research: owned deliverable"}},
		{ID: "SVC-3", Name: "edge-ingest", Owned: true, Cluster: "eks-a-larch-hollow", Zone: "IT", Sources: map[string]string{"owned": "Role research: owned deliverable"}},
		{ID: "SVC-4", Name: "dispatch-gateway", Owned: false, Cluster: "eks-a-larch-hollow", Zone: "IT", Sources: map[string]string{"owned": "Role research"}},
		{ID: "SVC-5", Name: "telemetry-bridge", Owned: false, Cluster: "ot-dmz", Zone: "OT", Sources: map[string]string{"owned": "Role research"}},
		{ID: "SVC-6", Name: "customer-data-api", Owned: false, Cluster: "eks-cloud", Zone: "IT", Sources: map[string]string{"owned": "Role research"}},
	}
	s.Nodes = []*model.Node{
		{ID: "N-UTIL", Name: "Utility flexibility request (Ashgrove Valley Power, fictional)", Type: "controller", Zone: "external", PlantAsset: "none", Layer: 0},
		{ID: "N-EDGE", Name: "edge-ingest", Type: "controller", Zone: "IT", PlantAsset: "none", Layer: 1},
		{ID: "N-AUTHN", Name: "authn", Type: "controller", Zone: "IT", PlantAsset: "none", Layer: 1, Notes: "Issues tokens on the dispatch path"},
		{ID: "N-GW", Name: "api-gateway", Type: "controller", Zone: "IT", PlantAsset: "none", Layer: 1},
		{ID: "N-CICD", Name: "Deploy pipeline", Type: "controller", Zone: "IT", PlantAsset: "none", Layer: 1},
		{ID: "N-DISP", Name: "dispatch-gateway", Type: "controller", Zone: "IT", PlantAsset: "none", Layer: 2},
		{ID: "N-SVC", Name: "Owned services on EKS", Type: "process", Zone: "IT", PlantAsset: "none", Layer: 2},
		{ID: "N-EMS", Name: "EMS site controller", Type: "controller", Zone: "OT", PlantAsset: "PLC", Layer: 3, Notes: "Writes PLC points"},
		{ID: "N-BRIDGE", Name: "telemetry-bridge (Modbus poller)", Type: "controller", Zone: "OT", PlantAsset: "none", Layer: 3, Notes: "Feedback-path element"},
		{ID: "N-PCS", Name: "PCS / inverter controller", Type: "controller", Zone: "OT", PlantAsset: "PCS", Layer: 4},
		{ID: "N-BMS", Name: "BMS", Type: "controller", Zone: "OT", PlantAsset: "BESS", Layer: 4},
		{ID: "N-BESS", Name: "BESS (LFP strings)", Type: "process", Zone: "OT", PlantAsset: "BESS", Layer: 5},
		{ID: "N-POI", Name: "Building bus / point of interconnection", Type: "process", Zone: "OT", PlantAsset: "none", Layer: 5},
		{ID: "N-TENANT", Name: "Tenant workload scheduler (server power caps)", Type: "controller", Zone: "external", PlantAsset: "none", Layer: 4,
			Notes: "The tenant decides which flexible work waits; only the flexible share of IT load may be capped"},
		{ID: "N-CHW", Name: "Cooling-water plant controller", Type: "controller", Zone: "OT", PlantAsset: "none", Layer: 4,
			Notes: "Supply temperature may rise only within the limit agreed with the tenant"},
	}
	s.ControlActions = []*model.ControlAction{
		{ID: "CA-1", Name: "Flexibility request signal", FromID: "N-UTIL", ToID: "N-EDGE", Via: "utility API (simulated)"},
		{ID: "CA-2", Name: "Curtailment setpoint", FromID: "N-DISP", ToID: "N-EMS", Via: "NATS dispatch.setpoint"},
		{ID: "CA-3", Name: "Discharge power command", FromID: "N-EMS", ToID: "N-PCS", Via: "Modbus write (simulated)"},
		{ID: "CA-4", Name: "Grid-forming ride-through", FromID: "N-PCS", ToID: "N-POI", Via: "PCS firmware"},
		{ID: "CA-5", Name: "String isolation", FromID: "N-BMS", ToID: "N-BESS", Via: "contactor"},
		{ID: "CA-6", Name: "Rollout", FromID: "N-CICD", ToID: "N-SVC", Via: "progressive rollout"},
		{ID: "CA-7", Name: "Forward flexibility request", FromID: "N-EDGE", ToID: "N-DISP", Via: "NATS"},
		{ID: "CA-8", Name: "Server power cap (flexible load)", FromID: "N-EMS", ToID: "N-TENANT", Via: "tenant power-cap API (simulated)"},
		{ID: "CA-9", Name: "Cooling-water supply temperature setpoint", FromID: "N-EMS", ToID: "N-CHW", Via: "BACnet write (simulated)"},
	}
	s.Feedback = []*model.Feedback{
		{ID: "FB-1", Name: "SoC register", FromID: "N-BESS", ToID: "N-BRIDGE", Via: "Modbus poll"},
		{ID: "FB-2", Name: "SoC telemetry", FromID: "N-BRIDGE", ToID: "N-EMS", Via: "NATS telemetry.soc"},
		{ID: "FB-3", Name: "Setpoint ack", FromID: "N-EMS", ToID: "N-DISP", Via: "NATS dispatch.ack"},
		{ID: "FB-4", Name: "PCS power readback", FromID: "N-PCS", ToID: "N-EMS", Via: "Modbus read"},
		{ID: "FB-5", Name: "POI meter import", FromID: "N-POI", ToID: "N-EMS", Via: "revenue meter"},
		{ID: "FB-6", Name: "Error budget and health", FromID: "N-SVC", ToID: "N-CICD", Via: "Prometheus"},
		{ID: "FB-7", Name: "Applied server power caps", FromID: "N-TENANT", ToID: "N-EMS", Via: "tenant power-cap API (simulated)"},
	}
	s.Losses = []*model.Loss{
		{ID: "L-1", Title: "Loss of IT load (customer outage)"},
		{ID: "L-2", Title: "Breach of a grid obligation (flexibility request or ride-through)"},
		{ID: "L-3", Title: "Damage to the BESS, or fire"},
		{ID: "L-4", Title: "Injury to people"},
	}
	s.Hazards = []*model.Hazard{
		{ID: "H-1", Title: "Grid import exceeds the flexibility request limit during an active flexibility request", Severity: "critical", LossIDs: []string{"L-2"}},
		{ID: "H-2", Title: "BESS SoC falls below the backup reserve floor", Severity: "critical", LossIDs: []string{"L-1"}},
		{ID: "H-3", Title: "Facility load not returned to the grid within the restore bound after a disturbance", Severity: "critical", LossIDs: []string{"L-2", "L-1"}},
		{ID: "H-4", Title: "BESS discharges outside a dispatch window or beyond the dispatched amount", Severity: "marginal", LossIDs: []string{"L-2", "L-3"}},
		{ID: "H-5", Title: "Cell temperature exceeds the BMS trip point without isolation", Severity: "catastrophic", LossIDs: []string{"L-3", "L-4"}},
		{ID: "H-6", Title: "Firm IT load is capped or shed during a flexibility request", Severity: "critical", LossIDs: []string{"L-1"}},
	}
	u := func(id, ca, typ, text, ctx string, hz ...string) *model.UCA {
		return &model.UCA{ID: id, ControlActionID: ca, Type: typ, Text: text, Context: ctx, HazardIDs: hz}
	}
	s.UCAs = []*model.UCA{
		u("UCA-1", "CA-2", "not-provided", "dispatch-gateway does not provide the curtailment setpoint", "a flexibility request is active", "H-1"),
		u("UCA-2", "CA-2", "timing", "dispatch-gateway provides the setpoint more than 60 s after the flexibility request signal", "flexibility request starting", "H-1"),
		u("UCA-3", "CA-2", "timing", "dispatch-gateway sends a setpoint after the request window closed", "request window has closed", "H-4"),
		u("UCA-4", "CA-2", "provided", "dispatch-gateway provides a duplicate setpoint while one is applied", "curtailment already applied", "H-4"),
		u("UCA-5", "CA-3", "provided", "EMS commands discharge while true SoC is below the reserve floor", "long flexibility request", "H-2"),
		u("UCA-6", "CA-3", "duration", "EMS keeps commanding discharge after the request window ends", "end-of-window setpoint not received", "H-4"),
		u("UCA-7", "CA-4", "not-provided", "PCS does not provide grid-forming support during a voltage dip", "0.5 pu three-phase dip", "H-3"),
		u("UCA-8", "CA-4", "duration", "PCS stops support before voltage recovers (trip on a long dip)", "dip longer than ride-through capability", "H-3"),
		u("UCA-9", "CA-5", "not-provided", "BMS does not isolate a string when cell temperature exceeds the trip point", "cooling degraded during discharge", "H-5"),
		u("UCA-10", "CA-6", "provided", "pipeline rolls out an owned service during an active flexibility request", "flexibility request starting", "H-1"),
		u("UCA-11", "CA-8", "not-provided", "EMS does not cap flexible servers when the battery cannot carry the rest of the flexibility request above its reserve", "flexibility request longer than the battery alone can cover", "H-1", "H-2"),
		u("UCA-12", "CA-8", "provided", "EMS caps servers below the firm IT load", "curtailment ladder at its last step", "H-6"),
		u("UCA-13", "CA-8", "not-provided", "EMS does not cap opportunistic load first, so the battery discharges while opportunistic load still runs", "flexibility request starting", "H-1", "H-2"),
	}
	ls := func(id, uca, text, class, phase, window string, faults ...string) *model.LossScenario {
		return &model.LossScenario{ID: id, UCAID: uca, Text: text, EventClass: class, Phase: phase, TimingWindow: window, FaultIDs: append([]string{}, faults...)}
	}
	s.LossScenarios = []*model.LossScenario{
		ls("LS-1", "UCA-1", "Setpoint dropped between dispatch-gateway and EMS at request start; retries exhausted", "failure", "coping", "60 s request window", "F-1"),
		ls("LS-2", "UCA-1", "authn outage blocks the dispatch path when the flexibility request signal arrives", "disruption", "coping", "60 s request window", "F-12"),
		ls("LS-3", "UCA-2", "Setpoint delayed 90 s in the dispatch path", "failure", "coping", "60 s request window", "F-2"),
		ls("LS-4", "UCA-3", "A retried setpoint is delivered after the request window closed and the EMS applies it", "failure", "anticipation", "end of request window", "F-3"),
		ls("LS-5", "UCA-4", "Acks dropped on the feedback path cause retries that could double-apply", "failure", "coping", "60 s request window", "F-5"),
		ls("LS-6", "UCA-4", "dispatch-gateway emits a duplicate dispatch with a new sequence number", "failure", "coping", "60 s request window", "F-4"),
		ls("LS-7", "UCA-5", "Bridge stops publishing; EMS treats stale SoC telemetry as fresh and keeps discharging", "disruption", "coping", "long flexibility request", "F-6"),
		ls("LS-8", "UCA-5", "SoC register frozen at its last value while timestamps stay fresh", "disruption", "coping", "long flexibility request", "F-7"),
		ls("LS-9", "UCA-5", "SoC telemetry biased high by 8 %", "failure", "anticipation", "long flexibility request", "F-8"),
		ls("LS-10", "UCA-6", "End-of-window setpoint lost; EMS discharges on", "failure", "coping", "end of request window", "F-16"),
		ls("LS-11", "UCA-7", "0.5 pu three-phase dip for 150 ms during a flexibility request", "disruption", "coping", "ride-through window", "F-11"),
		ls("LS-12", "UCA-8", "0.5 pu dip lasting 800 ms exceeds PCS ride-through and trips it", "disruption", "adaptation", "ride-through window", "F-17"),
		ls("LS-13", "UCA-9", "Cooling loss during a long discharge with the BMS trip suppressed", "disaster", "anticipation", "long flexibility request", "F-13", "F-14"),
		ls("LS-14", "UCA-10", "api-gateway rollout restarts pods as the flexibility request signal arrives", "failure", "anticipation", "rollout window", "F-15"),
		ls("LS-15", "UCA-9", "Cooling loss during a long discharge; BMS isolates as designed", "disruption", "anticipation", "long flexibility request", "F-13"),
		ls("LS-16", "UCA-11", "A 4 h flexibility request drains the battery alone to its backup reserve after about 144 minutes, and grid import returns", "failure", "anticipation", "long flexibility request"),
		ls("LS-17", "UCA-11", "The tenant's scheduler ignores server power caps; the cooling step alone cannot close the gap", "failure", "coping", "long flexibility request", "F-18"),
		ls("LS-18", "UCA-12", "The ladder caps total IT load instead of only the flexible share", "failure", "anticipation", "long flexibility request"),
		ls("LS-19", "UCA-13", "Opportunistic load keeps running at request start; the battery carries it and reaches its reserve sooner", "failure", "anticipation", "long flexibility request"),
	}
	s.LossScenarios[12].ThermalRunaway, s.LossScenarios[12].FireProtectionDefeat = true, true
	s.LossScenarios[14].ThermalRunaway = true
	fl := func(id, name, kind, injector, target string, params map[string]float64, src string) *model.Fault {
		srcs := map[string]string{"params": src}
		return &model.Fault{ID: id, Name: name, Kind: kind, PathType: sim.FaultKinds[kind], Injector: injector, TargetNodeID: target, Params: params, Sources: srcs}
	}
	s.Faults = []*model.Fault{
		fl("F-1", "Lost curtailment setpoint", sim.FSetpointLost, "software-chaos", "N-DISP", map[string]float64{"atS": 60, "durationMs": 20000}, "Parameter, assumed"),
		fl("F-2", "Late curtailment setpoint (+90 s)", sim.FSetpointLate, "twin", "N-DISP", map[string]float64{"atS": 60, "durationMs": 10000, "delayMs": 90000}, "Delay chosen to exceed the 60 s request bound"),
		fl("F-3", "Setpoint delivered after the request window", sim.FSetpointLate, "twin", "N-DISP", map[string]float64{"atS": 60, "durationMs": 10000, "delayMs": 3700000}, "Domain pack Q1-ID-03; delay lands 100 s after window close"),
		fl("F-4", "Duplicate dispatch", sim.FDuplicateDispatch, "twin", "N-DISP", map[string]float64{"atS": 60, "durationMs": 1000}, "Parameter, assumed"),
		fl("F-5", "Dropped NATS acks", sim.FAckDrop, "software-chaos", "N-DISP", map[string]float64{"atS": 60, "durationMs": 30000}, "STPA and chaos-twin literature: feedback-path fault"),
		fl("F-6", "Stale SoC telemetry (bridge stops publishing)", sim.FSoCStale, "twin", "N-BRIDGE", map[string]float64{"atS": 1800, "durationMs": 14400000}, "Domain pack Q1-VF-03"),
		fl("F-7", "SoC telemetry frozen at last value", sim.FSoCFrozen, "twin", "N-BRIDGE", map[string]float64{"atS": 600, "durationMs": 14400000}, "Domain pack Q1-ID-03 (frozen for N seconds)"),
		fl("F-8", "SoC telemetry biased +8 %", sim.FSoCBias, "twin", "N-BRIDGE", map[string]float64{"atS": 300, "durationMs": 7000000, "biasPercent": 8}, "Parameter, assumed"),
		fl("F-9", "Delayed Modbus poll (+4 s)", sim.FModbusDelay, "twin", "N-BRIDGE", map[string]float64{"atS": 300, "durationMs": 600000, "delayMs": 4000}, "Parameter, assumed"),
		fl("F-10", "Frozen PCS readback", sim.FReadbackFrozen, "twin", "N-PCS", map[string]float64{"atS": 600, "durationMs": 600000}, "STPA and chaos-twin literature: feedback-path fault"),
		fl("F-11", "0.5 pu three-phase dip, 150 ms", sim.FVoltageDip, "twin", "N-POI", map[string]float64{"atS": 120, "durationMs": 150, "depthPU": 0.5}, "Published ride-through parameters: 0.5 p.u. three-phase dip for 150 ms"),
		fl("F-12", "authn outage (120 s)", sim.FServiceOutage, "software-chaos", "N-AUTHN", map[string]float64{"atS": 30, "durationMs": 120000}, "Parameter, assumed"),
		fl("F-13", "Container cooling loss", sim.FCoolingLoss, "twin", "N-BESS", map[string]float64{"atS": 60, "durationMs": 7200000}, "Parameter, illustrative; NFPA 855 / UL 9540A make this simulation-only"),
		fl("F-14", "BMS trip suppressed", sim.FBMSTripSuppressed, "twin", "N-BMS", map[string]float64{"atS": 0, "durationMs": 7200000}, "Defeats fire protection: simulation-only forever (R10)"),
		fl("F-15", "api-gateway rollout pod restarts", sim.FServiceOutage, "software-chaos", "N-GW", map[string]float64{"atS": 70, "durationMs": 20000}, "Parameter, assumed"),
		fl("F-16", "Lost end-of-window setpoint", sim.FSetpointLost, "software-chaos", "N-DISP", map[string]float64{"atS": 3660, "durationMs": 20000}, "Parameter, assumed"),
		fl("F-17", "0.5 pu dip, 800 ms", sim.FVoltageDip, "twin", "N-POI", map[string]float64{"atS": 120, "durationMs": 800, "depthPU": 0.5}, "Parameter: beyond the 500 ms PCS capability parameter"),
		fl("F-18", "Tenant ignores server power caps", sim.FPowerCapIgnored, "twin", "N-TENANT", map[string]float64{"atS": 60, "durationMs": 7200000}, "Parameter, assumed: the caps API accepts the request but the scheduler does not apply it"),
	}
	s.Faults[10].Canonical = true
	s.Assertions = []*model.Assertion{
		{ID: "AS-1", Title: "Flexibility request: grid import at or under the limit within 60 s, held 10 min", HazardIDs: []string{"H-1"},
			Trigger: model.Condition{Signal: "dr_active", Op: ">=", Value: 1}, DelayBoundMs: 60000, DelayParamRef: sim.PDRCurtailWithinMs,
			Response: model.Condition{Signal: "grid_import_mw", Op: "<=", ParamRef: sim.PDRImportLimitMW}, HoldMs: 600000, Source: "Temporal-logic ride-through literature: whenever a flexibility request dispatch is received, within 60 s, grid import ≤ 0 MW holds"},
		{ID: "AS-2", Title: "Flexibility request: SoC at or above the reserve floor (−0.1 point tolerance) for the whole event, up to 4 h", HazardIDs: []string{"H-2"},
			Trigger: model.Condition{Signal: "dr_active", Op: ">=", Value: 1}, Response: model.Condition{Signal: "soc_percent", Op: ">=", ParamRef: sim.PSoCFloor, Offset: -0.1},
			HoldMs: 14400000, Source: "Temporal-logic ride-through literature: whenever a flexibility request is active, SoC ≥ backup-reserve floor holds throughout"},
		{ID: "AS-3", Title: "Disturbance: import back to ≥ 90 % of pre-dip (−2 MW tolerance) within 100 ms of clearance, held 1 s", HazardIDs: []string{"H-3"},
			Trigger: model.Condition{Signal: "voltage_pu", Op: ">=", Value: 0.9}, DelayBoundMs: 100, DelayParamRef: sim.PRideThroughRestoreMs,
			Response: model.Condition{Signal: "grid_import_mw", Op: ">=", SignalRef: "firm_import_ref_mw", Factor: 0.9, Offset: -2}, HoldMs: 1000, Source: "Temporal-logic ride-through literature: whenever a 0.5 p.u. dip clears, within 100 ms, firm load is restored"},
		{ID: "AS-4", Title: "Window close: BESS discharge ≤ 0.5 MW within 5 s, held 10 min", HazardIDs: []string{"H-4"},
			Trigger: model.Condition{Signal: "dr_active", Op: "<", Value: 1}, DelayBoundMs: 5000,
			Response: model.Condition{Signal: "bess_power_mw", Op: "<=", Value: 0.5}, HoldMs: 600000, Source: "Domain pack Q1-ID-03; bounds are parameters"},
		{ID: "AS-5", Title: "Flexibility request: no reverse flow below −2 MW after curtailment, held 10 min", HazardIDs: []string{"H-4"},
			Trigger: model.Condition{Signal: "dr_active", Op: ">=", Value: 1}, DelayBoundMs: 60000,
			Response: model.Condition{Signal: "grid_import_mw", Op: ">=", Value: -2}, HoldMs: 600000, Source: "Parameter, assumed export tolerance"},
		{ID: "AS-6", Title: "Thermal: string isolated within 1 s of reaching the BMS trip temperature", HazardIDs: []string{"H-5"},
			Trigger: model.Condition{Signal: "cell_temp_c", Op: ">=", ParamRef: sim.PBMSTripC}, DelayBoundMs: 1000,
			Response: model.Condition{Signal: "bess_isolated", Op: ">=", Value: 1}, HoldMs: 60000, Source: "Parameter; NFPA 855 / UL 9540A context"},
		{ID: "AS-7", Title: "−10 % voltage step: facility stays on the grid (≥ 95 % import) within 2 s, held 10 s", HazardIDs: []string{"H-3"},
			Trigger: model.Condition{Signal: "voltage_pu", Op: "<=", Value: 0.92}, DelayBoundMs: 2000,
			Response: model.Condition{Signal: "grid_import_mw", Op: ">=", SignalRef: "firm_import_ref_mw", Factor: 0.95}, HoldMs: 10000, Source: "NERC Level 3: ±10 % voltage commissioning test"},
		{ID: "AS-8", Title: "+10 % voltage step: facility stays on the grid (≥ 95 % import) within 2 s, held 10 s", HazardIDs: []string{"H-3"},
			Trigger: model.Condition{Signal: "voltage_pu", Op: ">=", Value: 1.08}, DelayBoundMs: 2000,
			Response: model.Condition{Signal: "grid_import_mw", Op: ">=", SignalRef: "firm_import_ref_mw", Factor: 0.95}, HoldMs: 10000, Source: "NERC Level 3: ±10 % voltage commissioning test"},
		{ID: "AS-9", Title: "Flexibility request: grid import at or under the limit for the whole event, within 60 s of the signal (events up to 4 h)", HazardIDs: []string{"H-1"},
			Trigger: model.Condition{Signal: "dr_active", Op: ">=", Value: 1}, DelayBoundMs: 60000, DelayParamRef: sim.PDRCurtailWithinMs,
			Response: model.Condition{Signal: "dr_import_over_limit_mw", Op: "<=", Value: 0}, HoldMs: 14400000,
			Source: "Public reporting: grid draw cut to as little as zero within a minute of a utility signal, held for the event"},
		{ID: "AS-10", Title: "Flexibility request: firm IT load stays served for the whole event (events up to 4 h)", HazardIDs: []string{"H-6"},
			Trigger:  model.Condition{Signal: "dr_active", Op: ">=", Value: 1},
			Response: model.Condition{Signal: "it_load_served_mw", Op: ">=", SignalRef: "firm_it_load_mw", Factor: 1}, HoldMs: 14400000,
			Source: "Firm and flexible power: firm load keeps its availability target; only flexible work waits"},
	}
	dr1h := model.SimScenario{DRStartS: 60, DRDurationS: 3600, HorizonS: 4560}
	dr2h := model.SimScenario{DRStartS: 60, DRDurationS: 7200, HorizonS: 8160}
	// dr2hFloor is a 2 h request whose trace runs long enough to answer AS-2's
	// whole-event hold (up to 4 h from the signal), even when a sweep keeps
	// the event at its 2 h minimum.
	dr2hFloor := model.SimScenario{DRStartS: 60, DRDurationS: 7200, HorizonS: 14500}
	// dr4h is the longest request a tenant may make (240 min, the drDurationS
	// cap). Its horizon covers AS-9 and AS-10's full 4 h hold even when a
	// sweep shortens the event to 2.5 h (a sweep moves the horizon with the event).
	dr4h := model.SimScenario{DRStartS: 60, DRDurationS: 14400, HorizonS: 20000}
	ex := func(id, title string, ucas, lss, faults, asserts []string, sc model.SimScenario, hyp, baseline string) *model.Experiment {
		return &model.Experiment{ID: id, Title: title, UCAIDs: ucas, LossScenarioIDs: lss, FaultIDs: faults, AssertionIDs: asserts,
			Hypothesis: hyp, Baseline: baseline, Scenario: sc, Patches: []model.Patch{}, Stage: "hypothesis", StartedOnVersion: 1}
	}
	l := func(x ...string) []string { return append([]string{}, x...) } // never nil: a list, not null, in JSON
	s.Experiments = []*model.Experiment{
		ex("EXP-1", "Stale SoC telemetry while server caps are ignored, request swept 2–4 h", l("UCA-5"), l("LS-7"), l("F-6", "F-18"), l("AS-2", "AS-1"), dr2hFloor,
			"When the tenant ignores the server caps, the battery has to run down to its reserve. If the bridge stops publishing partway in, the EMS keeps discharging on the last SoC it saw and breaches the reserve floor in long requests.",
			"Working feed: the EMS stops at the floor and grid import returns."),
		ex("EXP-2", "Setpoint delivered after the request window closed", l("UCA-3"), l("LS-4"), l("F-3"), l("AS-4"), dr1h,
			"A setpoint retried into a slow path arrives after the window closes, and the EMS discharges outside any dispatch window.",
			"Without faults, discharge stops within 5 s of window close and stays off."),
		ex("EXP-3", "Canonical 0.5 pu, 150 ms dip during a flexibility request", l("UCA-7"), l("LS-11"), l("F-11"), l("AS-3", "AS-1"), dr1h,
			"Grid-forming support carries the facility through the canonical dip and returns load to the grid within 100 ms.",
			"No dip: AS-3 is not triggered; AS-1 holds."),
		ex("EXP-4", "Cooling loss with the BMS trip suppressed (simulation-only)", l("UCA-9"), l("LS-13"), l("F-13", "F-14"), l("AS-6"), dr2h,
			"With cooling lost and the BMS trip suppressed, cell temperature passes the trip point and the string is not isolated.",
			"Normal cooling: cell temperature stays near 35 °C at rated power."),
		ex("EXP-5", "Dropped NATS acks at request start", l("UCA-4"), l("LS-5"), l("F-5"), l("AS-5", "AS-1"), dr1h,
			"Dropped acks make dispatch-gateway retry; sequence de-duplication in the EMS keeps the curtailment single.",
			"Without faults one setpoint is applied."),
		ex("EXP-6", "authn outage at request start", l("UCA-1"), l("LS-2"), l("F-12"), l("AS-1"), dr1h,
			"A 120 s authn outage spanning the flexibility request signal delays dispatch past the 60 s bound.",
			"Without faults dispatch completes within 2 s."),
		ex("EXP-7", "Frozen SoC telemetry while server caps are ignored, request swept 2–4 h", l("UCA-5"), l("LS-8"), l("F-7", "F-18"), l("AS-2"), dr2hFloor,
			"When the tenant ignores the server caps, the battery has to run down to its reserve. A frozen SoC register with fresh timestamps passes the freshness check, so the EMS never sees the drain and discharges through the reserve floor in long requests.",
			"Working register: the EMS stops at the floor and grid import returns."),
		ex("EXP-8", "Cooling loss with a working BMS trip", l("UCA-9"), l("LS-15"), l("F-13"), l("AS-6"), dr2h,
			"With cooling lost, the BMS isolates the string within 1 s of the trip temperature.",
			"Normal cooling: trip temperature is never reached."),
		ex("EXP-9", "api-gateway rollout at request start", l("UCA-10"), l("LS-14"), l("F-15"), l("AS-1"), dr1h,
			"Pod restarts 10 s after the flexibility request signal do not affect curtailment, because dispatch completes first.",
			"No rollout."),
		ex("EXP-10", "4 h flexibility request: battery, then cooling, then server caps", l("UCA-11", "UCA-12"), l("LS-16", "LS-18"), l(), l("AS-9", "AS-10", "AS-1", "AS-2"), dr4h,
			"The curtailment ladder is on by default. Without it, a 4 h event drains the battery to the backup reserve after about 144 minutes and grid import returns. With it, raising the cooling-water supply temperature, then capping flexible servers, lets the battery last the event while firm IT load stays served.",
			"One-hour events: the battery alone holds grid import at the limit."),
		ex("EXP-11", "Tenant ignores server power caps during a 4 h flexibility request", l("UCA-11"), l("LS-17"), l("F-18"), l("AS-9", "AS-10"), dr4h,
			"The ladder depends on the tenant applying the caps. If the scheduler ignores them, the cooling step alone cannot close the gap and the battery reaches its reserve before the event ends.",
			"Caps applied: the ladder holds the event."),
	}
	s.Experiments[0].Patches = []model.Patch{{Param: sim.PFreshnessCheck, Value: 1}}
	s.Experiments[0].Sweep = &model.Sweep{Runs: 24, Seed: 7, Ranges: []model.SweepRange{{Target: "scenario.drDurationS", Min: 7200, Max: 14400}, {Target: "F-6.atS", Min: 300, Max: 3000}}}
	s.Experiments[0].BlastRadius = "Fault run on v1, before this change was promoted: with the server caps ignored for the first 2 h, the battery has to run down to its reserve. The stale feed hides the drain, and the EMS discharges through the 20 % floor in 17 of the 24 swept requests, down to 5.4 %. Design change: the EMS treats SoC telemetry older than the freshness bound as unknown and estimates SoC from the power it commanded. It stops at the floor in every run, as it does with a working feed, instead of dropping the request the moment the feed goes quiet. The change was promoted as v2, so the fault run above now includes it and passes. In the longest requests grid import then rises to about 35 MW about 180 minutes in: that gap comes from the ignored caps, which EXP-11 covers, not from the stale feed."
	s.Experiments[1].Patches = []model.Patch{{Param: sim.PRejectExpired, Value: 1}}
	s.Experiments[1].BlastRadius = "Fault run: ~70 MW discharged for minutes after window close (H-4). Design change: EMS rejects setpoints past their validUntil and stops at window close."
	s.Experiments[3].BlastRadius = "No twin-side design change prevents a suppressed BMS trip; this stays a hardware protection and fire-code matter (hard.thermal-runaway). Kept as a simulation-only regression."
	s.Experiments[6].Sweep = &model.Sweep{Runs: 24, Seed: 7, Ranges: []model.SweepRange{{Target: "scenario.drDurationS", Min: 7200, Max: 14400}, {Target: "F-7.atS", Min: 300, Max: 3000}}}
	s.Experiments[6].Patches = []model.Patch{{Param: sim.PPlausibilityCheck, Value: 1}}
	s.Experiments[6].BlastRadius = "Fault run: with the server caps ignored for the first 2 h, the battery has to run down to its reserve. The frozen register hides the drain, and the EMS discharges through the 20 % floor in 17 of the 24 swept requests, down to 5.4 %. Design change: the EMS cross-checks the register against SoC integrated from PCS power and, when they disagree, acts on the integrated SoC. It stops at the floor in every run, as it does with a working register. In the longest requests grid import then rises to about 35 MW about 180 minutes in: that gap comes from the ignored caps, which EXP-11 covers, not from the frozen register."
	s.Experiments[9].Patches = []model.Patch{{Param: sim.PLadderEnabled, Value: 0}}
	s.Experiments[9].BlastRadius = "Design change: the curtailment ladder turned off; it is on by default. Without it a 4 h request fails. The 70 MW battery is 0.3 MW short of the building's 70.3 MW peak draw from the start, and it reaches its 20 % backup reserve 144 minutes into the event, after which grid import returns to about 70 MW. With the ladder on, the default, it engages as the request starts: it sheds about 5 MW of cooling, then caps about 25 MW of the 30 MW flexible IT load. Import holds at the limit for the whole event, the battery ends near 21 % and the 20 MW of firm IT load stays served. The sweep over 2.5–4 h events fails in every run with the ladder off. The ladder's reach is about 280 minutes (4.7 h): with all 5 MW of cooling and 30 MW of flexible load shed, the 168 MWh above the reserve covers about 35 MW for that long. Longer events need more flexible load, a lower reserve or more battery."
	s.Experiments[9].Sweep = &model.Sweep{Runs: 12, Seed: 13, Ranges: []model.SweepRange{{Target: "scenario.drDurationS", Min: 9000, Max: 14400}}}
	s.Experiments[10].BlastRadius = "With the ladder on and the caps ignored for the first 2 h, only the cooling step applies (about 5 MW) during that time; the battery reaches its 20 % reserve about 180 minutes into the 4 h event and import rises above the limit. The ladder needs the tenant's caps acknowledged, not just requested."
	s.Experiments[2].Sweep = &model.Sweep{Runs: 20, Seed: 11, Ranges: []model.SweepRange{{Target: "F-11.depthPU", Min: 0.3, Max: 0.7}, {Target: "F-11.durationMs", Min: 50, Max: 400}}}

	// Seeded traces from the independent generator.
	traces := map[string]*model.Trace{
		"TR-1":  fullLoad("TR-1", 101, 70, 34.3, 1000, 10000),
		"TR-2":  dip("TR-2", 102, 0.5, 2000, 150, 38, 6000),
		"TR-3":  noLoad("TR-3", 103, 60000),
		"TR-4":  step("TR-4", 104, 0.1, 5000, 10000, 30000),
		"TR-5":  step("TR-5", 105, -0.1, 5000, 10000, 30000),
		"TR-6":  dip("TR-6", 106, 0.6, 2000, 120, 41, 6000),
		"TR-7":  fullLoad("TR-7", 107, 70, 34.8, 1000, 10000),
		"TR-8":  noLoad("TR-8", 108, 60000),
		"TR-9":  step("TR-9", 109, 0.1, 5000, 10000, 30000),
		"TR-10": dip("TR-10", 110, 0.55, 2000, 140, 36, 6000),
		"TR-11": gamedayLateSetpoint("TR-11", 111),
		"TR-12": loadModel("TR-12", 112),
	}
	meta := func(id, title, cat, src string, rp *model.Replay) *model.TraceMeta {
		t := traces[id]
		chs := model.SortedKeys(t.Channels)
		return &model.TraceMeta{ID: id, Title: title, Provenance: model.ProvSeeded, Format: "json", Source: src, Category: cat, Replay: rp,
			Channels: chs, Units: t.Units, Samples: t.Len(), DurationMs: t.T[t.Len()-1], Fictional: true}
	}
	gen := "Seeded mock data from the independent seed generator (fictional)"
	s.Traces = []*model.TraceMeta{
		meta("TR-1", "Full-load test, Larch Hollow DH1", "commissioning", gen, &model.Replay{Kind: "setpoint-step", AtMs: 1000, SetpointMW: 70, HorizonMs: 10000, Channel: "bess_power_mw"}),
		meta("TR-2", "Recorded disturbance: 0.5 pu dip, 150 ms (HIL lab)", "disturbance", gen, &model.Replay{Kind: "voltage-dip", AtMs: 2000, DepthPU: 0.5, DurationMs: 150, HorizonMs: 6000, Channel: "grid_import_mw"}),
		meta("TR-3", "No-load test, Larch Hollow DH1", "commissioning", gen, nil),
		meta("TR-4", "+10 % voltage step test, Larch Hollow DH1", "commissioning", gen, nil),
		meta("TR-5", "−10 % voltage step test, Larch Hollow DH1", "commissioning", gen, nil),
		meta("TR-6", "Ride-through event: 0.6 pu, 120 ms, Larch Hollow DH1", "disturbance", gen, nil),
		meta("TR-7", "Full-load test, Larch Hollow DH2", "commissioning", gen, nil),
		meta("TR-8", "No-load test, Larch Hollow DH2", "commissioning", gen, nil),
		meta("TR-9", "+10 % voltage step test, Larch Hollow DH2", "commissioning", gen, nil),
		meta("TR-10", "Ride-through event: 0.55 pu, 140 ms, Larch Hollow DH2", "disturbance", gen, nil),
		meta("TR-11", "GameDay recording: late setpoint rejection (HIL lab)", "gameday", gen, nil),
		meta("TR-12", "Load-model data: IT vs mechanical split, Larch Hollow DH1", "commissioning", gen, nil),
	}
	nercSrc := "NERC Level 3 alert recommendations; FERC RD26-7-000 standards not final, so modelled as configurable"
	types := []string{"full-load", "no-load", "voltage-step-plus10", "voltage-step-minus10", "ride-through", "load-model"}
	labels := map[string]string{"full-load": "Full-load commissioning test", "no-load": "No-load commissioning test", "voltage-step-plus10": "+10 % voltage step test",
		"voltage-step-minus10": "−10 % voltage step test", "ride-through": "Ride-through event record", "load-model": "Load-model data (IT vs non-IT split)"}
	// Who delivers each test (all fictional): plant tests sit with the
	// commissioning contractor, voltage steps with the switchgear supplier,
	// ride-through with the controls team and load-model data with SRE.
	owners := map[string][2]string{
		"full-load": {"Brightwater Commissioning", "contractor"}, "no-load": {"Brightwater Commissioning", "contractor"},
		"voltage-step-plus10": {"Calder Switchgear", "supplier"}, "voltage-step-minus10": {"Calder Switchgear", "supplier"},
		"ride-through": {"Fenmoor controls team", "internal"}, "load-model": {"Fenmoor SRE", "internal"},
	}
	dueBefore := map[string]int64{"full-load": 35, "no-load": 42, "voltage-step-plus10": 28, "voltage-step-minus10": 28, "ride-through": 14, "load-model": 21}
	energize := map[string]int64{}
	for _, b := range s.Buildings {
		energize[b.ID] = b.EnergizeAtMs
	}
	n := 1
	for _, b := range []string{"B-1", "B-2"} {
		for _, t := range types {
			o := owners[t]
			s.Requirements = append(s.Requirements, &model.Requirement{ID: fmt.Sprintf("RQ-%d", n), Text: labels[t] + " for " + b, EvidenceType: t, BuildingID: b, Source: nercSrc,
				Owner: o[0] + " (fictional)", OwnerKind: o[1], DueAtMs: energize[b] - dueBefore[t]*86_400_000})
			n++
		}
	}
	// The tenant's workload profile adds tests: an AI/ML training load swings
	// by tens of MW in seconds, so a building hosting one (alone or mixed)
	// must show the BESS absorbing a load step before it energizes.
	stepSrc := "Workload profile: AI/ML load swings of tens of MW in seconds; parameter, assumed. The BESS must absorb the step while grid import stays at the flexibility request limit"
	for _, b := range s.Buildings {
		if b.WorkloadProfile != "ai-variable" && b.WorkloadProfile != "mixed" {
			continue
		}
		s.Requirements = append(s.Requirements, &model.Requirement{ID: fmt.Sprintf("RQ-%d", n), Text: "BESS load-step absorption test for " + b.ID, EvidenceType: "bess-load-step", BuildingID: b.ID, Source: stepSrc,
			Owner: "Fenmoor controls team (fictional)", OwnerKind: "internal", DueAtMs: energize[b.ID] - 21*86_400_000})
		n++
	}
	day := int64(86_400_000)
	ev := func(id, typ, b, title, tr, result string, d int64, asserts ...string) *model.EvidenceRecord {
		return &model.EvidenceRecord{ID: id, Type: typ, BuildingID: b, Title: title, DateMs: epochMs - d*day, Result: result, Provenance: model.ProvSeeded,
			TraceID: tr, UCAIDs: []string{}, AssertionIDs: append([]string{}, asserts...)}
	}
	s.Evidence = []*model.EvidenceRecord{
		ev("EV-1", "full-load", "B-1", "Full-load test DH1", "TR-1", "pass", 20),
		ev("EV-2", "no-load", "B-1", "No-load test DH1", "TR-3", "pass", 20),
		ev("EV-3", "voltage-step-plus10", "B-1", "+10 % step DH1", "TR-4", "recorded", 19, "AS-8"),
		ev("EV-4", "voltage-step-minus10", "B-1", "−10 % step DH1", "TR-5", "recorded", 19, "AS-7"),
		ev("EV-5", "ride-through", "B-1", "Ride-through 0.6 pu / 120 ms DH1", "TR-6", "recorded", 15, "AS-3"),
		ev("EV-6", "load-model", "B-1", "Load-model data DH1", "TR-12", "recorded", 18),
		ev("EV-7", "full-load", "B-2", "Full-load test DH2", "TR-7", "pass", 9),
		ev("EV-8", "no-load", "B-2", "No-load test DH2", "TR-8", "pass", 9),
		ev("EV-9", "voltage-step-plus10", "B-2", "+10 % step DH2", "TR-9", "recorded", 8, "AS-8"),
		ev("EV-10", "ride-through", "B-2", "Ride-through 0.55 pu / 140 ms DH2", "TR-10", "recorded", 6, "AS-3"),
		{ID: "EV-11", Type: "load-model", BuildingID: "B-2", Title: "Load-model notes DH2 (hand-entered)", DateMs: epochMs - 5*day, Result: "recorded",
			Provenance: model.ProvHandEntered, UCAIDs: []string{}, AssertionIDs: []string{}, Notes: "Vendor sheet values typed in; no recorder data yet"},
	}
	s.Evidence[4].UCAIDs = []string{"UCA-7"}
	s.Evidence[9].UCAIDs = []string{"UCA-7"}
	s.GameDays = []*model.GameDay{
		{ID: "GD-1", Title: "Late setpoint rejection drill, HIL lab (observed on HMI)", Scope: "HIL lab EMS build with setpoint expiry; emulated BESS only",
			BlastRadius: "Lab emulator; no plant equipment", AbortCriteria: []string{"emulated SoC under 40 %", "any unplanned write to a PLC point"},
			RequiredSignoffs: []string{"sre", "controls-ee"}, Signoffs: []model.Signoff{{Role: "sre", PersonaID: "P-1", PersonaName: "Sasha", AtMs: epochMs - 4*day}, {Role: "controls-ee", PersonaID: "P-3", PersonaName: "Cleo", AtMs: epochMs - 4*day}},
			UCAIDs: []string{"UCA-3"}, AssertionIDs: []string{"AS-4"}, WindowStartMs: epochMs - 3*day, WindowEndMs: epochMs - 3*day + 7_200_000, Status: "completed",
			Result: &model.GameDayResult{Provenance: model.ProvHandEntered, Notes: "EMS ignored a setpoint injected 40 s after window close (observed on the HMI; no recording)"}},
		{ID: "GD-2", Title: "Late setpoint rejection, HIL lab recording", Scope: "Same drill with the lab fault recorder running",
			BlastRadius: "Lab emulator; no plant equipment", AbortCriteria: []string{"emulated SoC under 40 %", "any unplanned write to a PLC point"},
			RequiredSignoffs: []string{"sre", "controls-ee"}, Signoffs: []model.Signoff{{Role: "sre", PersonaID: "P-1", PersonaName: "Sasha", AtMs: epochMs - 2*day}, {Role: "controls-ee", PersonaID: "P-3", PersonaName: "Cleo", AtMs: epochMs - 2*day}},
			UCAIDs: []string{"UCA-3"}, AssertionIDs: []string{"AS-4"}, WindowStartMs: epochMs - day, WindowEndMs: epochMs - day + 7_200_000, Status: "completed",
			Result: &model.GameDayResult{Provenance: model.ProvImported, TraceID: "TR-11", Notes: "Recorder export from the HIL lab", Confirmation: &model.Confirmation{State: model.ConfImportedUnconfirmed}}},
		{ID: "GD-3", Title: "Dispatch path failover drill", Scope: "dispatch-gateway and authn failover on eks-a-larch-hollow; EMS in simulation mode",
			BlastRadius: "IT zone only; EMS receives setpoints from the twin bridge", AbortCriteria: []string{"dispatch latency over 30 s", "any write reaches a PLC point"},
			RequiredSignoffs: []string{"sre", "infra", "controls-ee"}, Signoffs: []model.Signoff{{Role: "sre", PersonaID: "P-1", PersonaName: "Sasha", AtMs: epochMs}},
			UCAIDs: []string{"UCA-1", "UCA-2"}, AssertionIDs: []string{"AS-1"}, WindowStartMs: epochMs + 7*day, WindowEndMs: epochMs + 7*day + 3_600_000, Status: "draft"},
	}
	sloCUE := func(svc, name, desc string, obj float64, good, total string) string {
		return fmt.Sprintf("service: %q\nname: %q\ndescription: %q\nobjectivePercent: %g\nwindowDays: 30\nindicator: {\n\tgood:  %q\n\ttotal: %q\n}\n", svc, name, desc, obj, good, total)
	}
	obs := func(vals ...float64) []model.SLOWindow {
		ws := []string{"5m", "30m", "1h", "2h", "6h", "1d", "3d", "30d"}
		out := make([]model.SLOWindow, len(ws))
		for i, w := range ws {
			out[i] = model.SLOWindow{Window: w, BadRatio: vals[i], Source: "Fictional observed bad-event ratio"}
		}
		return out
	}
	mk := func(id, svcID, cue string, o []model.SLOWindow) *model.SLO {
		return &model.SLO{ID: id, ServiceID: svcID, CUE: cue, Observed: o}
	}
	s.SLOs = []*model.SLO{
		mk("SLO-1", "SVC-1", sloCUE("api-gateway", "gateway-availability", "Public API gateway non-5xx responses", 99.9,
			`sum(rate(http_server_request_duration_seconds_count{service="api-gateway",http_response_status_code!~"5.."}[{{.window}}]))`,
			`sum(rate(http_server_request_duration_seconds_count{service="api-gateway"}[{{.window}}]))`), obs(0.0004, 0.0005, 0.0006, 0.0005, 0.0004, 0.0004, 0.0003, 0.0004)),
		mk("SLO-2", "SVC-2", sloCUE("authn", "authn-availability", "Token issuance success", 99.95,
			`sum(rate(authn_token_requests_total{result="ok"}[{{.window}}]))`, `sum(rate(authn_token_requests_total[{{.window}}]))`),
			obs(0.0025, 0.0015, 0.002, 0.001, 0.0012, 0.0009, 0.0007, 0.00046)),
		mk("SLO-3", "SVC-3", sloCUE("edge-ingest", "edge-ingest-delivery", "Telemetry batches delivered within 5 s", 99.5,
			`sum(rate(edge_ingest_batches_total{late="false"}[{{.window}}]))`, `sum(rate(edge_ingest_batches_total[{{.window}}]))`),
			obs(0.001, 0.0012, 0.0011, 0.001, 0.0012, 0.0013, 0.0012, 0.0012)),
		mk("SLO-4", "SVC-1", sloCUE("api-gateway", "gateway-latency", "Requests served under 300 ms", 99.0,
			`sum(rate(http_server_request_duration_seconds_bucket{service="api-gateway",le="0.3"}[{{.window}}]))`,
			`sum(rate(http_server_request_duration_seconds_count{service="api-gateway"}[{{.window}}]))`), obs(0.004, 0.003, 0.003, 0.003, 0.003, 0.003, 0.003, 0.003)),
	}
	for _, x := range s.SLOs {
		spec, err := sp.CompileSLOTrusted(x.CUE)
		if err != nil {
			panic(fmt.Errorf("seed SLO %s: %w", x.ID, err))
		}
		x.Name, x.Description, x.ObjectivePercent, x.WindowDays, x.GoodQuery, x.TotalQuery = spec.Name, spec.Description, spec.ObjectivePercent, spec.WindowDays, spec.Indicator.Good, spec.Indicator.Total
	}
	// INC-1: POI drop attributed to an opt-in tenant shed, with a recorder gap.
	var wl, poi []*float64
	for i := 0; i < 60; i++ {
		w, p := 49.5, 69.4
		if i >= 25 {
			w, p = 31.5, 51.3
		}
		wl = append(wl, f64(w+float64(i%3)*0.1))
		if i >= 40 && i < 43 {
			poi = append(poi, nil)
		} else {
			poi = append(poi, f64(p+float64(i%4)*0.1))
		}
	}
	incStart := epochMs - 6*day
	s.Incidents = []*model.Incident{
		{ID: "INC-1", Title: "18 MW load drop at the POI, Larch Hollow DH1", Status: "closed", StartMs: incStart, StepMs: 10000, WorkloadMW: wl, POIImportMW: poi,
			Timeline: []model.TimelineEntry{
				{AtMs: incStart + 240_000, Kind: "workload", Text: "Tenant opt-in shed request accepted by tenant scheduler (−18 MW IT)"},
				{AtMs: incStart + 250_000, Kind: "poi", Text: "POI import falls 69.4 → 51.3 MW"},
				{AtMs: incStart + 400_000, Kind: "poi", Text: "Fault-recorder gap 400–430 s (buffer rollover); shown as a hole, not interpolated"},
				{AtMs: incStart + 600_000, Kind: "note", Text: "Utility desk asked whether this was a backup transfer"},
			},
			Attribution: "Workload telemetry drops by the same 18 MW at the same 10 s step as the POI. A backup transfer would show POI import falling while workload stayed flat. Attributed to the opt-in tenant shed.",
			Postmortem: &model.Postmortem{Summary: "CAST: the shed was legitimate, but the dispatch path had no model of tenant opt-in state, so operators could not tell the utility within minutes.",
				Findings: []model.CASTFinding{
					{ControllerID: "N-DISP", ProcessModelFlaw: "dispatch-gateway assumed no tenant shed was active", Recommendation: "Publish tenant opt-in state on the dispatch bus and record it next to POI data"},
					{ControllerID: "N-EMS", ProcessModelFlaw: "EMS treated the load drop as unexplained and logged no cause", Recommendation: "Tag load steps with their known cause when one exists"},
				}}},
		{ID: "INC-2", Title: "authn error-rate burn after certificate rotation", Status: "open", StartMs: epochMs - day, StepMs: 60000, WorkloadMW: []*float64{}, POIImportMW: []*float64{},
			Timeline: []model.TimelineEntry{{AtMs: epochMs - day, Kind: "note", Text: "Burn-rate ticket alert (3d/6h) fired for authn-availability"}}, Attribution: ""},
	}
	s.GridEvents = []*model.GridEvent{{ID: "EVT-1", Kind: "dr", Title: "Day-ahead flexibility request, Ashgrove Valley Power (fictional)", StartMs: epochMs + day, EndMs: epochMs + day + 3_600_000, Active: false}}
	s.Rollouts = []*model.Rollout{
		{ID: "RO-1", ServiceID: "SVC-1", Version: "v2.14.0", Status: "planned"},
		{ID: "RO-2", ServiceID: "SVC-2", Version: "v1.9.3", Status: "planned"},
		{ID: "RO-3", ServiceID: "SVC-3", Version: "v0.22.1", Status: "done"},
	}
	s.Live = []*model.Live{{ID: "LIVE-1", SoCPercent: 78, Sources: map[string]string{"socPercent": "Twin snapshot, fictional"}}}
	s.Versions = []*model.ModelVersion{designofrecord.SeedVersion(sp, s, epochMs)}
	s.Pending, s.Audit = []*model.PendingChange{}, []*model.AuditEntry{}
	return s, traces
}

// Build generates the seed bundle by driving the real domain operations.
func Build(ctx context.Context, sp *specs.Specs, b *bus.Bus, log func(string)) (*workspace.Bundle, error) {
	s, traces := base(sp)
	head := s.Versions[0]
	if err := designofrecord.Validate(ctx, b, "seedgen", s, head, []string{"TR-1", "TR-2"}, func(id string) *model.Trace { return traces[id] }); err != nil {
		return nil, err
	}
	if err := workspace.Invariants(sp, s); err != nil {
		return nil, fmt.Errorf("base invariants: %w", err)
	}
	dir, err := os.MkdirTemp("", "seedgen")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	clk := clock.NewFixed(epochMs)
	q := jobs.New(ctx, 1)
	deps := &workspace.Deps{Specs: sp, Bus: b, Clock: clk, Jobs: q, SweepTimeout: 10 * time.Minute,
		Seed: func() (*model.State, map[string]*model.Trace, error) { return s.Clone(), traces, nil }}
	m, err := workspace.NewManager(workspace.Config{Dir: dir, MaxStored: 50, IdleDays: 30, MaxLoaded: 4, Local: true}, deps)
	if err != nil {
		return nil, err
	}
	w, err := m.Create(ctx)
	if err != nil {
		return nil, err
	}
	sre, cee := w.Persona("P-1"), w.Persona("P-3")
	step := func(name string, err error) error {
		clk.Advance(3_600_000)
		if err != nil {
			return fmt.Errorf("seed step %s: %w", name, err)
		}
		if log != nil {
			log(name)
		}
		return nil
	}
	run := func(id string, patched bool) error {
		if _, err := w.RunExperiment(ctx, sre, id, patched); err != nil {
			return step("run "+id, err)
		}
		q.Wait()
		_, d := w.Snapshot()
		_ = d
		st, _ := w.Snapshot()
		e := st.Experiment(id)
		if (patched && e.DesignResult == nil) || (!patched && e.Result == nil) {
			return step("run "+id, fmt.Errorf("no result recorded"))
		}
		return step(fmt.Sprintf("run %s patched=%v", id, patched), nil)
	}
	if err := run("EXP-1", false); err != nil {
		return nil, err
	}
	if err := run("EXP-1", true); err != nil {
		return nil, err
	}
	if _, err := w.Promote(ctx, sre, "EXP-1"); err != nil {
		return nil, step("promote EXP-1", err)
	}
	_ = step("promote EXP-1", nil)
	// Each seeded sign-off carries the reason a controls/EE engineer or SRE
	// would give for it: the rationale is what makes it a decision.
	why := map[string]string{
		model.TierGameDay:        "Supervised GameDay is as far as the OT-zone rule allows; abort criteria and a controls/EE observer cover it.",
		model.TierSimulationOnly: "Touches PCS or BESS behaviour the twin has not been validated for; keep it in simulation until commissioning data confirms the model.",
		model.TierSoftwareChaos:  "Software-only path in an owned service; safe to inject automatically with the standard blast-radius limits.",
	}
	confirms := []struct {
		ls, tier string
		p        *model.Persona
	}{
		{"LS-1", model.TierGameDay, cee}, {"LS-2", model.TierGameDay, cee}, {"LS-4", model.TierGameDay, cee},
		{"LS-5", model.TierGameDay, cee}, {"LS-6", model.TierSimulationOnly, cee}, {"LS-7", model.TierSimulationOnly, cee},
		{"LS-8", model.TierSimulationOnly, cee}, {"LS-11", model.TierSimulationOnly, cee}, {"LS-13", model.TierSimulationOnly, cee},
		{"LS-15", model.TierSimulationOnly, cee}, {"LS-14", model.TierSoftwareChaos, sre},
	}
	for _, c := range confirms {
		if _, err := w.ConfirmTier(ctx, c.p, c.ls, c.tier, why[c.tier]); err != nil {
			return nil, step("confirm "+c.ls, err)
		}
		_ = step("confirm "+c.ls, nil)
	}
	for _, r := range []struct {
		id      string
		patched bool
	}{{"EXP-2", false}, {"EXP-2", true}, {"EXP-3", false}, {"EXP-4", false}, {"EXP-5", false}, {"EXP-7", false}, {"EXP-7", true}, {"EXP-8", false}, {"EXP-9", false},
		{"EXP-10", false}, {"EXP-10", true}, {"EXP-11", false}} {
		if err := run(r.id, r.patched); err != nil {
			return nil, err
		}
	}
	if _, err := w.Reanalyse(ctx, sre); err != nil {
		return nil, step("re-analyse", err)
	}
	q.Wait()
	_ = step("re-analyse", nil)
	bun := w.Export()
	bun.State.Meta.ID = "seed"
	bun.State.Meta.CreatedAtMs = epochMs
	return bun, nil
}
