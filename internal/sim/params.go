package sim

import (
	"errors"
	"fmt"

	"gridrc/internal/units"
)

// Design-of-record parameter keys, as defined in specs/params.cue.
const (
	PITLoadMW            = "building.itLoadMW"
	PFlexLoadPercent     = "building.flexLoadPercent"
	POpportunisticLoadMW = "building.opportunisticLoadMW"
	PMechLoadMW          = "building.mechLoadMW"
	PBESSPowerMW         = "bess.ratedPowerMW"
	PBESSDurationH       = "bess.durationH"
	PInitialSoC          = "bess.initialSoCPercent"
	PRampMWPerS          = "pcs.rampRateMWPerS"
	PLVRTMaxMs           = "pcs.lvrtMaxDurationMs"
	PLVRTMinPU           = "pcs.lvrtMinVoltagePU"
	PRestoreMs           = "pcs.restoreMs"
	PTripRecoveryMs      = "pcs.tripRecoveryMs"
	PGridForming         = "pcs.gridFormingEnabled"
	PFreshnessCheck      = "ems.freshnessCheckEnabled"
	PPlausibilityCheck   = "ems.socPlausibilityCheckEnabled"
	PRejectExpired       = "ems.rejectExpiredSetpoint"
	PDedupe              = "ems.dedupeSetpoints"
	PImportMarginMW      = "ems.importMarginMW"
	PLadderEnabled       = "ems.curtailmentLadderEnabled"
	PCoolingShed         = "ladder.coolingShedPercent"
	PCoolingRampS        = "ladder.coolingRampS"
	PServerCapRampS      = "ladder.serverCapRampS"
	PAckTimeoutMs        = "dispatch.ackTimeoutMs"
	PMaxRetries          = "dispatch.maxRetries"
	PPollIntervalMs      = "telemetry.modbusPollIntervalMs"
	PHeatingCPerS        = "thermal.heatingCPerS"
	PCoolingPerS         = "thermal.coolingPerS"
	PAmbientC            = "thermal.ambientC"
	PBMSTripC            = "bms.tripTempC"
	PSoCFloor            = "safety.socReserveFloorPercent"
	PFreshnessMs         = "safety.telemetryFreshnessMs"
	PDRImportLimitMW     = "safety.drImportLimitMW"

	// The twin does not read these; seeded assertions and trace validation
	// refer to them by key.
	PDRCurtailWithinMs    = "safety.drCurtailWithinMs"
	PRideThroughRestoreMs = "safety.rideThroughRestoreMs"
	PToleranceRMSEPercent = "validation.reproductionTolerancePercent"
)

// TwinParams is the design of record as the twin reads it. Run decodes it
// once from the parameter map; see decodeTwinParams.
type TwinParams struct {
	ITLoadMW   units.PowerMW
	MechLoadMW units.PowerMW
	// OpportunisticLoadMW is IT load beyond the contracted IT, capped first
	// in a request. Optional: an absent key reads as 0.
	OpportunisticLoadMW units.PowerMW

	// The curtailment ladder: what the EMS sheds once the battery cannot
	// carry the rest of a DR event above its backup reserve.
	FlexLoadPercent    float64 // share of IT load contracted as flexible
	LadderEnabled      bool
	CoolingShedPercent float64 // share of mechanical load a warmer cooling-water setpoint sheds
	CoolingRampS       float64
	ServerCapRampS     float64

	BESSPowerMW       units.PowerMW
	BESSDurationH     float64
	InitialSoCPercent units.SoCPercent

	RampMWPerS float64
	// LVRTMaxMs and RestoreMs stay fractional: the ride-through model
	// compares and divides elapsed time by them rather than stepping on them.
	LVRTMaxMs      float64
	LVRTMinPU      units.VoltagePU
	RestoreMs      float64
	TripRecoveryMs int64
	GridForming    bool

	FreshnessCheck       bool
	PlausibilityCheck    bool
	RejectExpired        bool
	Dedupe               bool
	ImportMarginMW       units.PowerMW
	SoCFloorPercent      units.SoCPercent
	TelemetryFreshnessMs int64
	DRImportLimitMW      units.PowerMW

	AckTimeoutMs   int64
	MaxRetries     int
	PollIntervalMs int64

	HeatingCPerS float64 // cell heating at rated power, °C/s
	CoolingPerS  float64 // Newtonian cooling coefficient, 1/s
	AmbientC     units.TempC
	BMSTripC     units.TempC
}

// decodeTwinParams reads the parameters the twin needs from p. Every key is
// required: specs/params.cue gives each one a default and every seeded
// design version carries all of them, so a missing key means the map was
// built wrong, not that the value is meant to be zero. On/off switches must
// be exactly 0 or 1. Whole-millisecond and count parameters truncate toward
// zero. Keys the twin does not read, such as dispatch.retryIntervalMs, are
// ignored.
func decodeTwinParams(p map[string]float64) (TwinParams, error) {
	d := paramDecoder{m: p}
	tp := TwinParams{
		ITLoadMW:   units.PowerMW(d.float(PITLoadMW)),
		MechLoadMW: units.PowerMW(d.float(PMechLoadMW)),

		OpportunisticLoadMW: units.PowerMW(p[POpportunisticLoadMW]),

		FlexLoadPercent:    d.float(PFlexLoadPercent),
		LadderEnabled:      d.flag(PLadderEnabled),
		CoolingShedPercent: d.float(PCoolingShed),
		CoolingRampS:       d.float(PCoolingRampS),
		ServerCapRampS:     d.float(PServerCapRampS),

		BESSPowerMW:       units.PowerMW(d.float(PBESSPowerMW)),
		BESSDurationH:     d.float(PBESSDurationH),
		InitialSoCPercent: units.SoCPercent(d.float(PInitialSoC)),

		RampMWPerS:     d.float(PRampMWPerS),
		LVRTMaxMs:      d.float(PLVRTMaxMs),
		LVRTMinPU:      units.VoltagePU(d.float(PLVRTMinPU)),
		RestoreMs:      d.float(PRestoreMs),
		TripRecoveryMs: int64(d.float(PTripRecoveryMs)),
		GridForming:    d.flag(PGridForming),

		FreshnessCheck:       d.flag(PFreshnessCheck),
		PlausibilityCheck:    d.flag(PPlausibilityCheck),
		RejectExpired:        d.flag(PRejectExpired),
		Dedupe:               d.flag(PDedupe),
		ImportMarginMW:       units.PowerMW(d.float(PImportMarginMW)),
		SoCFloorPercent:      units.SoCPercent(d.float(PSoCFloor)),
		TelemetryFreshnessMs: int64(d.float(PFreshnessMs)),
		DRImportLimitMW:      units.PowerMW(d.float(PDRImportLimitMW)),

		AckTimeoutMs:   int64(d.float(PAckTimeoutMs)),
		MaxRetries:     int(d.float(PMaxRetries)),
		PollIntervalMs: int64(d.float(PPollIntervalMs)),

		HeatingCPerS: d.float(PHeatingCPerS),
		CoolingPerS:  d.float(PCoolingPerS),
		AmbientC:     units.TempC(d.float(PAmbientC)),
		BMSTripC:     units.TempC(d.float(PBMSTripC)),
	}
	if err := errors.Join(d.errs...); err != nil {
		return TwinParams{}, fmt.Errorf("design parameters: %w", err)
	}
	return tp, nil
}

// paramDecoder collects every problem with a parameter map, so one error
// names all the missing or malformed keys.
type paramDecoder struct {
	m    map[string]float64
	errs []error
}

func (d *paramDecoder) float(key string) float64 {
	v, ok := d.m[key]
	if !ok {
		d.errs = append(d.errs, fmt.Errorf("%s is missing", key))
	}
	return v
}

func (d *paramDecoder) flag(key string) bool {
	v, ok := d.m[key]
	switch {
	case !ok:
		d.errs = append(d.errs, fmt.Errorf("%s is missing", key))
	case v != 0 && v != 1:
		d.errs = append(d.errs, fmt.Errorf("%s is an on/off switch; %g is not 0 or 1", key, v))
	}
	return v == 1
}
