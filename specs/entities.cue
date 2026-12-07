package specs

// Entity schemas. Every edit, from the UI, the API or an import, is unified
// with the matching definition before it is written.

#ID: string & =~"^[A-Z]+-[A-Za-z0-9-]+$"
#Text: string & !=""

#Site: {id: #ID, name: #Text, utility: #Text, status: "pre-operational" | "commissioning" | "lab", ...}
#Building: {
	id:            #ID
	siteId:        #ID
	name:          #Text
	itLoadMW:      number & >=0 & <=300
	mechLoadMW:    number & >=0 & <=150
	bessPowerMW:   number & >=0 & <=500
	bessDurationH: number & >=0 & <=8
	status:        "pre-operational" | "commissioning" | "lab"
	workloadProfile?: "traditional" | "ai-variable" | "mixed" | "inference"
	flexLoadPercent?: number & >=0 & <=100
	...
}
#Service: {id: #ID, name: #Text, owned: bool, cluster: #Text, zone: "IT" | "OT", ...}
#Node: {
	id:         #ID
	name:       #Text
	type:       "controller" | "process"
	zone:       "IT" | "OT" | "external"
	plantAsset: "BESS" | "PCS" | "PLC" | "none"
	layer:      int & >=0 & <=6
	...
}
#ControlAction: {id: #ID, name: #Text, fromId: #ID, toId: #ID, via: string, ...}
#Feedback: {id: #ID, name: #Text, fromId: #ID, toId: #ID, via: string, ...}
#Loss: {id: #ID, title: #Text, ...}
#Hazard: {id: #ID, title: #Text, severity: "catastrophic" | "critical" | "marginal", lossIds: [...#ID], ...}
#UCA: {
	id:              #ID
	controlActionId: #ID
	type:            "not-provided" | "provided" | "timing" | "duration"
	text:            #Text
	hazardIds:       [#ID, ...#ID]
	...
}
#LossScenario: {
	id:                   #ID
	ucaId:                #ID
	text:                 #Text
	eventClass:           "failure" | "disruption" | "disaster"
	phase:                "anticipation" | "coping" | "adaptation"
	faultIds:             [...#ID]
	thermalRunaway:       bool
	fireProtectionDefeat: bool
	...
}
#FaultParams: {
	atS?:         number & >=0 & <=14400
	durationMs?:  number & >=0 & <=14400000 // a fault may last the longest request, 4 h (drDurationS <= 14400)
	depthPU?:     number & >=0 & <=0.9
	stepPU?:      number & >=-0.1 & <=0.1
	biasPercent?: number & >=-20 & <=20
	delayMs?:     number & >=0 & <=7200000
}
#Fault: {
	id:           #ID
	name:         #Text
	kind:         "setpoint-lost" | "setpoint-late" | "duplicate-dispatch" | "soc-stale" | "soc-frozen" | "soc-bias" | "modbus-delay" | "nats-ack-drop" | "pcs-readback-frozen" | "voltage-dip" | "voltage-step" | "service-outage" | "cooling-loss" | "bms-trip-suppressed" | "power-cap-ignored"
	pathType:     "control" | "feedback" | "electrical" | "software" | "thermal"
	injector:     "twin" | "software-chaos"
	targetNodeId: #ID
	params:       #FaultParams
	...
}
#Signal: "voltage_pu" | "grid_import_mw" | "building_load_mw" | "it_load_served_mw" | "bess_power_mw" | "pcs_setpoint_mw" | "pcs_readback_mw" | "soc_percent" | "soc_telemetry_percent" | "soc_telemetry_age_ms" | "soc_floor_percent" | "dr_active" | "firm_import_ref_mw" | "cell_temp_c" | "bess_isolated" | "firm_it_load_mw" | "cooling_shed_mw" | "server_cap_mw" | "dr_import_over_limit_mw"
#Condition: {
	signal:     #Signal
	op:         "<=" | ">=" | "<" | ">"
	value:      number
	paramRef?:  string
	signalRef?: #Signal
	factor?:    number & >=0 & <=10
	offset?:    number & >=-1000 & <=1000
	...
}
#Assertion: {
	id:            #ID
	title:         #Text
	hazardIds:     [#ID, ...#ID]
	trigger:       #Condition
	delayBoundMs:  number & >=0 & <=3600000
	delayParamRef?: string
	response:      #Condition
	holdMs:        number & >=0 & <=14400000
	...
}
#Experiment: {
	id:              #ID
	title:           #Text
	ucaIds:          [...#ID]
	lossScenarioIds: [...#ID]
	faultIds:        [...#ID]
	assertionIds:    [...#ID]
	hypothesis:      string
	baseline:        string
	scenario: {
		drStartS:    number & >=0 & <=3600
		drDurationS: number & >=0 & <=14400
		horizonS:    number & >=1 & <=20000
		...
	}
	stage: "hypothesis" | "ran" | "blast-radius" | "promoted"
	...
}
#Requirement: {id: #ID, text: #Text, evidenceType: #EvidenceType, buildingId: #ID, ownerKind?: "supplier" | "contractor" | "internal", ...}
#EvidenceType: "full-load" | "no-load" | "voltage-step-plus10" | "voltage-step-minus10" | "ride-through" | "load-model" | "bess-load-step"
#EvidenceRecord: {
	id:         #ID
	type:       #EvidenceType
	buildingId: #ID
	title:      #Text
	result:     "recorded" | "pass" | "fail"
	provenance: "seeded" | "imported" | "hand-entered"
	...
}
#GameDay: {
	id:               #ID
	title:            #Text
	scope:            string
	blastRadius:      string
	abortCriteria:    [...string]
	requiredSignoffs: [...("sre" | "infra" | "controls-ee" | "service-team" | "compliance" | "leadership" | "product")]
	status:           "draft" | "ready" | "running" | "completed" | "aborted"
	...
}
#SLO: {id: #ID, serviceId: #ID, name: #Text, cue: #Text, ...}
#Incident: {id: #ID, title: #Text, status: "open" | "closed", stepMs: int & >0, ...}
#GridEvent: {id: #ID, kind: "dr", title: #Text, active: bool, ...}
#Rollout: {id: #ID, serviceId: #ID, version: #Text, status: "planned" | "in-progress" | "held" | "slowed" | "done", ...}
#Live: {id: #ID, socPercent: number & >=0 & <=100, ...}
