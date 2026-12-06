package specs

// Design-of-record parameters: the tunable values of the twin. Every value
// has a unit, a range and a source; "Parameter" or "assumed" in the source
// marks a modelling choice rather than published data. kind decides who may
// change it: "safety-rule" edits need controls/EE confirmation. On/off design
// switches are numbers (0 or 1) with bool: true, because the twin reads every
// parameter as a float.

#ParamDef: {
	unit:    string & !=""
	kind:    "plant" | "design" | "safety-rule" | "validation"
	label:   string & !=""
	min:     number
	max:     number & >=min
	default: number & >=min & <=max
	source:  string & !=""
	bool:    *false | true
}

params: [string]: #ParamDef
params: {
	"building.itLoadMW": {unit: "MW", kind: "plant", label: "IT load per building", min: 1, max: 300, default: 50,
		source: "Public reporting: about 50 MW of compute per building (one press source); used as a parameter"}
	"building.flexLoadPercent": {unit: "%", kind: "plant", label: "Flexible share of IT load", min: 0, max: 100, default: 60,
		source: "Parameter, assumed: share of the tenant's IT load contracted as flexible (curtailable batch AI work); the rest is firm and is never capped"}
	"building.opportunisticLoadMW": {unit: "MW", kind: "plant", label: "Opportunistic load", min: 0, max: 100, default: 0,
		source: "Parameter, assumed: opportunistic load beyond the SLA, inside the IT nameplate; capped first in a flexibility request. The simulated building (Larch Hollow DH1) has none"}
	"building.mechLoadMW": {unit: "MW", kind: "plant", label: "Mechanical load per building", min: 0, max: 150, default: 20,
		source: "Public reporting: about 20 MW of other load (HVAC etc.); used as a parameter"}
	"bess.ratedPowerMW": {unit: "MW", kind: "plant", label: "BESS rated power", min: 1, max: 500, default: 70,
		source: "Published figure: 70 MW × 4 h per building for 50 MW compute + 20 MW other. At a full request the battery exactly matches the building's 70 MW; the curtailment ladder gives the margin."}
	"bess.durationH": {unit: "h", kind: "plant", label: "BESS duration", min: 0.5, max: 8, default: 4,
		source: "Parameter. 4 h reported publicly; sizing is a conflict, not a fact"}
	"bess.initialSoCPercent": {unit: "%", kind: "plant", label: "SoC at start of run", min: 0, max: 100, default: 80,
		source: "Parameter, fictional operating point"}
	"pcs.rampRateMWPerS": {unit: "MW/s", kind: "plant", label: "PCS ramp rate", min: 0.1, max: 1000, default: 35,
		source: "Parameter, assumed: full rated power in ~2 s; reproduces seeded commissioning trace TR-1"}
	"pcs.lvrtMaxDurationMs": {unit: "ms", kind: "plant", label: "PCS ride-through capability", min: 0, max: 3000, default: 500,
		source: "Parameter, assumed; canonical 150 ms dip sits inside it (published ride-through parameters)"}
	"pcs.lvrtMinVoltagePU": {unit: "pu", kind: "plant", label: "PCS minimum ride-through voltage", min: 0, max: 0.9, default: 0.2,
		source: "Parameter, assumed"}
	"pcs.restoreMs": {unit: "ms", kind: "plant", label: "Load return-to-grid time after clearance", min: 1, max: 5000, default: 40,
		source: "Parameter; reproduces seeded disturbance trace TR-2 (fictional HIL lab recording)"}
	"pcs.tripRecoveryMs": {unit: "ms", kind: "plant", label: "Recovery time after a PCS trip", min: 100, max: 600000, default: 5000,
		source: "Parameter, assumed"}
	"pcs.gridFormingEnabled": {unit: "bool", kind: "design", label: "Grid-forming ride-through enabled", min: 0, max: 1, default: 1, bool: true,
		source: "Design choice; published ride-through parameters (three-mode grid-forming UPS, zero unserved IT energy)"}
	"ems.freshnessCheckEnabled": {unit: "bool", kind: "design", label: "EMS rejects stale SoC telemetry", min: 0, max: 1, default: 0, bool: true,
		source: "Design choice; guards against stale feedback being treated as fresh"}
	"ems.socPlausibilityCheckEnabled": {unit: "bool", kind: "design", label: "EMS cross-checks SoC against integrated power", min: 0, max: 1, default: 0, bool: true,
		source: "Design choice; catches frozen-but-fresh telemetry"}
	"ems.rejectExpiredSetpoint": {unit: "bool", kind: "design", label: "EMS rejects setpoints after their window", min: 0, max: 1, default: 0, bool: true,
		source: "Design choice; guards against a setpoint applied after the request window closed"}
	"ems.dedupeSetpoints": {unit: "bool", kind: "design", label: "EMS de-duplicates setpoints by sequence", min: 0, max: 1, default: 1, bool: true,
		source: "Design choice"}
	"ems.importMarginMW": {unit: "MW", kind: "design", label: "EMS curtailment margin below the import limit", min: 0, max: 10, default: 1,
		source: "Parameter, assumed control deadband so meter noise does not breach the flexibility request limit"}
	"ems.curtailmentLadderEnabled": {unit: "bool", kind: "design", label: "EMS curtailment ladder after the battery", min: 0, max: 1, default: 1, bool: true,
		source: "Design choice: when the battery cannot carry the rest of a flexibility request above its backup reserve, raise the cooling-water supply temperature, then cap flexible servers; firm IT load is never capped"}
	"ladder.coolingShedPercent": {unit: "%", kind: "design", label: "Cooling load shed by a warmer cooling-water setpoint", min: 0, max: 50, default: 25,
		source: "Parameter, assumed: share of mechanical load shed by raising the cooling-water supply temperature within the limit agreed with the tenant"}
	"ladder.coolingRampS": {unit: "s", kind: "design", label: "Time for the cooling shed to take full effect", min: 1, max: 600, default: 60,
		source: "Parameter, assumed: cooling-water loop thermal inertia"}
	"ladder.serverCapRampS": {unit: "s", kind: "design", label: "Time for server power caps to take full effect", min: 1, max: 120, default: 10,
		source: "Parameter, assumed: tenant scheduler applies power caps across the fleet"}
	"dispatch.ackTimeoutMs": {unit: "ms", kind: "design", label: "Dispatch ack timeout", min: 100, max: 60000, default: 2000,
		source: "Parameter, assumed"}
	"dispatch.maxRetries": {unit: "count", kind: "design", label: "Dispatch retries", min: 0, max: 20, default: 3,
		source: "Parameter, assumed"}
	"dispatch.retryIntervalMs": {unit: "ms", kind: "design", label: "Dispatch retry interval", min: 100, max: 60000, default: 1000,
		source: "Parameter, assumed"}
	"telemetry.modbusPollIntervalMs": {unit: "ms", kind: "design", label: "Modbus poll interval", min: 100, max: 60000, default: 1000,
		source: "Parameter, assumed; typical BMS → protocol-gateway polling"}
	"thermal.heatingCPerS": {unit: "°C/s", kind: "plant", label: "Cell heating at rated power", min: 0, max: 1, default: 0.012,
		source: "Parameter, illustrative lumped thermal model"}
	"thermal.coolingPerS": {unit: "1/s", kind: "plant", label: "Cooling coefficient", min: 0, max: 0.1, default: 0.0012,
		source: "Parameter, illustrative lumped thermal model"}
	"thermal.ambientC": {unit: "°C", kind: "plant", label: "Container ambient", min: -20, max: 50, default: 25,
		source: "Parameter, assumed"}
	"bms.tripTempC": {unit: "°C", kind: "safety-rule", label: "BMS isolation temperature", min: 30, max: 80, default: 55,
		source: "Parameter, assumed; fire-protection behaviour itself is a hard rule (NFPA 855 / UL 9540A)"}
	"safety.socReserveFloorPercent": {unit: "%", kind: "safety-rule", label: "Backup reserve SoC floor", min: 10, max: 90, default: 20,
		source: "Assumption: 20 % of the battery is held back as backup reserve during a flexibility request; the real value is not public"}
	"safety.telemetryFreshnessMs": {unit: "ms", kind: "safety-rule", label: "Telemetry freshness bound", min: 100, max: 60000, default: 5000,
		source: "Parameter, assumed"}
	"safety.drImportLimitMW": {unit: "MW", kind: "safety-rule", label: "Grid import limit during a flexibility request", min: -50, max: 300, default: 0,
		source: "Public reporting: up to 100 % load curtailment"}
	"safety.drCurtailWithinMs": {unit: "ms", kind: "safety-rule", label: "Curtailment deadline", min: 1000, max: 60000, default: 60000,
		source: "Public reporting: curtailment within one minute of a utility signal"}
	"safety.rideThroughRestoreMs": {unit: "ms", kind: "safety-rule", label: "Firm-load restore bound after a disturbance", min: 1, max: 1000, default: 100,
		source: "Public reporting: ≤100 ms firm-load restore after a grid disturbance"}
	"validation.reproductionTolerancePercent": {unit: "%", kind: "validation", label: "Reproduction tolerance (NRMSE)", min: 0.1, max: 50, default: 5,
		source: "Stated tolerance: normalised RMS error of the compared channel, as % of its recorded range"}
}
