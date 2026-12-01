// Package sim is the chaos-twin simulator of a fictional campus building
// (brief R18): building load, BESS, PCS, EMS/PLC points, the utility DR signal
// and the owned dispatch path. It runs on a virtual clock with 1 ms
// resolution, is deterministic for a given seed, and never reads wall time.
//
// Dispatch setpoints, acks and SoC telemetry travel over the embedded NATS
// bus in lockstep with the virtual clock (brief R54): each message carries
// its virtual delivery time, and the simulator drains exactly the messages it
// published before advancing, so every timeout, ack deadline and retry is
// measured in virtual time. Faults are applied by the simulator at virtual
// timestamps, so the same seed always gives the same trace.
package sim

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"
	"sort"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/nats-io/nats.go"

	"gridrc/internal/bus"
	"gridrc/internal/model"
	"gridrc/internal/units"
)

// Design-of-record parameter keys the twin reads.
const (
	PITLoadMW             = "building.itLoadMW"
	PMechLoadMW           = "building.mechLoadMW"
	PBESSPowerMW          = "bess.ratedPowerMW"
	PBESSDurationH        = "bess.durationH"
	PInitialSoC           = "bess.initialSoCPercent"
	PRampMWPerS           = "pcs.rampRateMWPerS"
	PLVRTMaxMs            = "pcs.lvrtMaxDurationMs"
	PLVRTMinPU            = "pcs.lvrtMinVoltagePU"
	PRestoreMs            = "pcs.restoreMs"
	PTripRecoveryMs       = "pcs.tripRecoveryMs"
	PGridForming          = "pcs.gridFormingEnabled"
	PFreshnessCheck       = "ems.freshnessCheckEnabled"
	PPlausibilityCheck    = "ems.socPlausibilityCheckEnabled"
	PRejectExpired        = "ems.rejectExpiredSetpoint"
	PDedupe               = "ems.dedupeSetpoints"
	PImportMarginMW       = "ems.importMarginMW"
	PAckTimeoutMs         = "dispatch.ackTimeoutMs"
	PMaxRetries           = "dispatch.maxRetries"
	PRetryIntervalMs      = "dispatch.retryIntervalMs"
	PPollIntervalMs       = "telemetry.modbusPollIntervalMs"
	PHeatingCPerS         = "thermal.heatingCPerS"
	PCoolingPerS          = "thermal.coolingPerS"
	PAmbientC             = "thermal.ambientC"
	PBMSTripC             = "bms.tripTempC"
	PSoCFloor             = "safety.socReserveFloorPercent"
	PFreshnessMs          = "safety.telemetryFreshnessMs"
	PDRImportLimitMW      = "safety.drImportLimitMW"
	PDRCurtailWithinMs    = "safety.drCurtailWithinMs"
	PRideThroughRestoreMs = "safety.rideThroughRestoreMs"
	PToleranceRMSEPercent = "validation.reproductionTolerancePercent"
)

// Fault kinds in the library (brief R19).
const (
	FSetpointLost      = "setpoint-lost"
	FSetpointLate      = "setpoint-late"
	FDuplicateDispatch = "duplicate-dispatch"
	FSoCStale          = "soc-stale"
	FSoCFrozen         = "soc-frozen"
	FSoCBias           = "soc-bias"
	FModbusDelay       = "modbus-delay"
	FAckDrop           = "nats-ack-drop"
	FReadbackFrozen    = "pcs-readback-frozen"
	FVoltageDip        = "voltage-dip"
	FVoltageStep       = "voltage-step"
	FServiceOutage     = "service-outage"
	FCoolingLoss       = "cooling-loss"
	FBMSTripSuppressed = "bms-trip-suppressed"
)

// FaultKinds lists every kind with its path type.
var FaultKinds = map[string]string{
	FSetpointLost: "control", FSetpointLate: "control", FDuplicateDispatch: "control",
	FSoCStale: "feedback", FSoCFrozen: "feedback", FSoCBias: "feedback", FModbusDelay: "feedback",
	FAckDrop: "feedback", FReadbackFrozen: "feedback",
	FVoltageDip: "electrical", FVoltageStep: "electrical",
	FServiceOutage: "software",
	FCoolingLoss:   "thermal", FBMSTripSuppressed: "thermal",
}

// FireProtectionDefeating reports fault kinds that induce thermal runaway or
// defeat BESS fire protection; scenarios using them are simulation-only forever.
func FireProtectionDefeating(kind string) bool {
	return kind == FCoolingLoss || kind == FBMSTripSuppressed
}

// FaultSpec is a resolved fault instance for one run.
type FaultSpec struct {
	ID         string
	Kind       string
	TargetNode string
	Params     map[string]float64 // atS, durationMs, depthPU, stepPU, biasPercent, delayMs
}

func (f FaultSpec) atMs() int64 { return int64(math.Round(f.Params["atS"] * 1000)) }
func (f FaultSpec) durMs() int64 {
	d := f.Params["durationMs"]
	if d <= 0 {
		return math.MaxInt64 / 4
	}
	return int64(math.Round(d))
}
func (f FaultSpec) active(t int64) bool {
	a := f.atMs()
	return t >= a && t < a+f.durMs()
}

// Scenario is the operating context of one run.
type Scenario struct {
	HorizonMs     int64
	DRStartMs     int64
	DRDurationMs  int64 // 0 means no DR event
	SetpointStep  *SetpointStep
	Faults        []FaultSpec
	RecordEveryMs int64
}

// SetpointStep drives the PCS directly, for commissioning replays.
type SetpointStep struct {
	AtMs int64
	MW   float64
}

// Channels and their units. Every channel carries its unit (Q1-EN-01).
var Channels = map[string]string{
	"voltage_pu":            "pu",
	"grid_import_mw":        "MW",
	"building_load_mw":      "MW",
	"it_load_served_mw":     "MW",
	"bess_power_mw":         "MW",
	"pcs_setpoint_mw":       "MW",
	"pcs_readback_mw":       "MW",
	"soc_percent":           "%",
	"soc_telemetry_percent": "%",
	"soc_telemetry_age_ms":  "ms",
	"soc_floor_percent":     "%",
	"dr_active":             "bool",
	"firm_import_ref_mw":    "MW",
	"cell_temp_c":           "°C",
	"bess_isolated":         "bool",
}

type msg struct {
	Kind         string  `json:"kind"` // start | end | ack | soc
	Seq          int     `json:"seq"`
	TargetMW     float64 `json:"targetMW,omitempty"`
	ValidUntilMs int64   `json:"validUntilMs,omitempty"`
	SoCPercent   float64 `json:"socPercent,omitempty"`
	ReadbackMW   float64 `json:"readbackMW,omitempty"`
	SampleMs     int64   `json:"sampleMs,omitempty"`
	DeliverAtMs  int64   `json:"deliverAtMs"`
	order        int
}

type lockstep struct {
	nc      *nats.Conn
	subs    map[string]*nats.Subscription
	prefix  string
	pending map[string]int
	inbox   map[string][]msg
	ctx     context.Context
	counter int
}

func newLockstep(ctx context.Context, b *bus.Bus, prefix string) (*lockstep, error) {
	nc, err := b.Connect(prefix)
	if err != nil {
		return nil, err
	}
	ls := &lockstep{nc: nc, subs: map[string]*nats.Subscription{}, prefix: prefix,
		pending: map[string]int{}, inbox: map[string][]msg{}, ctx: ctx}
	for _, s := range []string{"dispatch.setpoint", "dispatch.ack", "telemetry.soc"} {
		sub, err := nc.SubscribeSync(prefix + "." + s)
		if err != nil {
			nc.Close()
			return nil, fmt.Errorf("subscribe %s: %w", s, err)
		}
		if err := sub.SetPendingLimits(-1, -1); err != nil {
			nc.Close()
			return nil, fmt.Errorf("pending limits: %w", err)
		}
		ls.subs[s] = sub
	}
	return ls, nil
}

func (l *lockstep) publish(subject string, m msg) error {
	b, err := json.Marshal(m)
	if err != nil {
		return fmt.Errorf("encode %s: %w", subject, err)
	}
	if err := l.nc.Publish(l.prefix+"."+subject, b); err != nil {
		return fmt.Errorf("publish %s: %w", subject, err)
	}
	l.pending[subject]++
	return nil
}

// drain receives exactly the messages published this step, in order.
func (l *lockstep) drain() error {
	for _, s := range []string{"dispatch.setpoint", "dispatch.ack", "telemetry.soc"} {
		for l.pending[s] > 0 {
			ctx, cancel := context.WithTimeout(l.ctx, 5*time.Second)
			nm, err := l.subs[s].NextMsgWithContext(ctx)
			cancel()
			if err != nil {
				return fmt.Errorf("lockstep receive %s: %w", s, err)
			}
			var m msg
			if err := json.Unmarshal(nm.Data, &m); err != nil {
				return fmt.Errorf("decode %s: %w", s, err)
			}
			l.counter++
			m.order = l.counter
			l.inbox[s] = append(l.inbox[s], m)
			l.pending[s]--
		}
	}
	return nil
}

// due pops messages on a subject whose virtual delivery time has arrived,
// ordered by delivery time then publish order.
func (l *lockstep) due(subject string, now int64) []msg {
	q := l.inbox[subject]
	if len(q) == 0 {
		return nil
	}
	sort.SliceStable(q, func(i, j int) bool {
		if q[i].DeliverAtMs != q[j].DeliverAtMs {
			return q[i].DeliverAtMs < q[j].DeliverAtMs
		}
		return q[i].order < q[j].order
	})
	n := 0
	for n < len(q) && q[n].DeliverAtMs <= now {
		n++
	}
	out := append([]msg(nil), q[:n]...)
	l.inbox[subject] = q[n:]
	return out
}

func (l *lockstep) close() { l.nc.Close() }

const linkLatencyMs = 5

var runNonce atomic.Uint64

// Run simulates one scenario. prefix scopes NATS subjects to the workspace and run.
func Run(ctx context.Context, b *bus.Bus, prefix string, p map[string]float64, sc Scenario, seed uint64) (*model.Trace, error) {
	// Every invocation gets its own subjects, so concurrent runs of the same
	// experiment never read each other's messages. The nonce never affects
	// the trace.
	prefix = prefix + ".i" + strconv.FormatUint(runNonce.Add(1), 10)
	ls, err := newLockstep(ctx, b, prefix)
	if err != nil {
		return nil, err
	}
	defer ls.close()
	r := &runner{p: p, sc: sc, ls: ls, rng: rand.New(rand.NewPCG(seed, seed^0x9E3779B97F4A7C15))}
	return r.run(ctx)
}

type runner struct {
	p   map[string]float64
	sc  Scenario
	ls  *lockstep
	rng *rand.Rand

	// plant
	soc          units.SoCPercent
	bessMW       units.PowerMW
	cellTempC    units.TempC
	isolated     bool
	tripped      bool
	tripAt       int64
	dipStart     int64
	inDip        bool
	clearAt      int64
	restoring    bool
	preDipImport units.PowerMW
	mechNoise    float64

	// EMS
	emsMode       string
	emsStack      int
	emsTarget     units.PowerMW
	emsValid      int64
	emsApplied    map[int]bool
	telSoC        units.SoCPercent
	telSampleMs   int64
	telReadback   units.PowerMW
	socIntegrated units.SoCPercent
	setpoint      units.PowerMW

	// telemetry bridge
	lastPoll    int64
	frozenSoC   units.SoCPercent
	frozenSet   bool
	frozenRB    units.PowerMW
	frozenRBSet bool

	// dispatch gateway
	seq       int
	startSent bool
	endSent   bool
	awaitSeq  int
	awaitMsg  msg
	lastSend  int64
	retries   int
}

func (r *runner) param(k string) float64 { return r.p[k] }
func (r *runner) flag(k string) bool     { return r.p[k] >= 0.5 }

func (r *runner) faultActive(kind string, t int64) (FaultSpec, bool) {
	for _, f := range r.sc.Faults {
		if f.Kind == kind && f.active(t) {
			return f, true
		}
	}
	return FaultSpec{}, false
}

func (r *runner) fineWindow(t int64) bool {
	if r.sc.SetpointStep != nil {
		return true
	}
	for _, f := range r.sc.Faults {
		if f.Kind == FVoltageDip || f.Kind == FVoltageStep {
			a := f.atMs()
			end := a + int64(f.Params["durationMs"]) + int64(r.param(PTripRecoveryMs)) + 2000
			if t >= a-20 && t <= end {
				return true
			}
		}
	}
	return r.restoring || r.inDip
}

func (r *runner) drActive(t int64) bool {
	return r.sc.DRDurationMs > 0 && t >= r.sc.DRStartMs && t < r.sc.DRStartMs+r.sc.DRDurationMs
}

func (r *runner) voltage(t int64) units.VoltagePU {
	v := 1.0
	for _, f := range r.sc.Faults {
		if !f.active(t) {
			continue
		}
		switch f.Kind {
		case FVoltageDip:
			v = math.Min(v, f.Params["depthPU"])
		case FVoltageStep:
			v = v + f.Params["stepPU"]
		}
	}
	return units.VoltagePU(v)
}

// dispatchPathUp reports whether the owned services between the utility
// signal and the EMS are available (edge-ingest, api-gateway, authn, dispatch-gateway).
func (r *runner) dispatchPathUp(t int64) bool {
	_, down := r.faultActive(FServiceOutage, t)
	return !down
}

func (r *runner) sendSetpoint(t int64, m msg) error {
	if _, lost := r.faultActive(FSetpointLost, t); lost {
		return nil // dropped on the control path
	}
	m.DeliverAtMs = t + linkLatencyMs
	if f, late := r.faultActive(FSetpointLate, t); late {
		m.DeliverAtMs += int64(f.Params["delayMs"])
	}
	return r.ls.publish("dispatch.setpoint", m)
}

func (r *runner) gateway(t int64) error {
	drEnd := r.sc.DRStartMs + r.sc.DRDurationMs
	if r.sc.DRDurationMs > 0 && t >= r.sc.DRStartMs && !r.startSent && t < drEnd && r.dispatchPathUp(t) {
		r.seq++
		m := msg{Kind: "start", Seq: r.seq, TargetMW: r.param(PDRImportLimitMW), ValidUntilMs: drEnd}
		if err := r.sendSetpoint(t, m); err != nil {
			return err
		}
		r.startSent, r.awaitSeq, r.awaitMsg, r.lastSend, r.retries = true, m.Seq, m, t, 0
		if _, dup := r.faultActive(FDuplicateDispatch, t); dup {
			r.seq++
			d := m
			d.Seq = r.seq
			if err := r.sendSetpoint(t, d); err != nil {
				return err
			}
		}
	}
	if r.sc.DRDurationMs > 0 && t >= drEnd && !r.endSent && r.dispatchPathUp(t) {
		r.seq++
		m := msg{Kind: "end", Seq: r.seq}
		if err := r.sendSetpoint(t, m); err != nil {
			return err
		}
		r.endSent, r.awaitSeq, r.awaitMsg, r.lastSend, r.retries = true, m.Seq, m, t, 0
	}
	if r.awaitSeq != 0 && t-r.lastSend >= int64(r.param(PAckTimeoutMs)) {
		if r.retries < int(r.param(PMaxRetries)) && r.dispatchPathUp(t) {
			r.retries++
			r.lastSend = t
			if err := r.sendSetpoint(t, r.awaitMsg); err != nil {
				return err
			}
		} else if r.retries >= int(r.param(PMaxRetries)) {
			r.awaitSeq = 0
		}
	}
	for _, a := range r.ls.due("dispatch.ack", t) {
		if a.Seq == r.awaitSeq {
			r.awaitSeq = 0
		}
	}
	return nil
}

func (r *runner) ems(t int64, loadMW units.PowerMW) error {
	for _, m := range r.ls.due("dispatch.setpoint", t) {
		if _, drop := r.faultActive(FAckDrop, t); !drop {
			if err := r.ls.publish("dispatch.ack", msg{Kind: "ack", Seq: m.Seq, DeliverAtMs: t + linkLatencyMs}); err != nil {
				return err
			}
		}
		switch m.Kind {
		case "start":
			if r.flag(PRejectExpired) && t >= m.ValidUntilMs {
				continue
			}
			if r.flag(PDedupe) && r.emsApplied[m.Seq] {
				continue
			}
			r.emsApplied[m.Seq] = true
			if r.emsMode == "curtail" && !r.flag(PDedupe) {
				r.emsStack++
			} else {
				r.emsMode, r.emsStack = "curtail", 1
			}
			r.emsTarget, r.emsValid = units.PowerMW(m.TargetMW), m.ValidUntilMs
		case "end":
			r.emsMode, r.emsStack = "idle", 0
		}
	}
	for _, m := range r.ls.due("telemetry.soc", t) {
		moved := units.SoCPercent(m.SoCPercent) != r.telSoC
		r.telSoC, r.telSampleMs, r.telReadback = units.SoCPercent(m.SoCPercent), m.SampleMs, units.PowerMW(m.ReadbackMW)
		// Re-anchor the EMS's integrated SoC estimate only on a register that
		// moved and agrees with it; a frozen register never re-anchors.
		if moved && math.Abs(float64(r.telSoC-r.socIntegrated)) < 0.5 {
			r.socIntegrated = r.telSoC
		}
	}
	if r.emsMode == "curtail" && r.flag(PRejectExpired) && t >= r.emsValid {
		r.emsMode, r.emsStack = "idle", 0
	}
	var sp units.PowerMW
	if r.emsMode == "curtail" {
		sp = units.PowerMW(float64(r.emsStack)) * (loadMW - r.emsTarget + units.PowerMW(r.param(PImportMarginMW)))
	}
	floor := units.SoCPercent(r.param(PSoCFloor))
	if r.telSoC <= floor {
		sp = 0
	}
	if r.flag(PFreshnessCheck) && units.DurationMs(t-r.telSampleMs) > units.DurationMs(r.param(PFreshnessMs)) {
		sp = 0
	}
	if r.flag(PPlausibilityCheck) && math.Abs(float64(r.telSoC-r.socIntegrated)) > 3 {
		sp = 0
	}
	rated := units.PowerMW(r.param(PBESSPowerMW))
	if sp > rated {
		sp = rated
	}
	if sp < 0 {
		sp = 0
	}
	r.setpoint = sp
	return nil
}

func (r *runner) bridge(t int64) error {
	interval := int64(r.param(PPollIntervalMs))
	if interval <= 0 || t-r.lastPoll < interval {
		return nil
	}
	r.lastPoll = t
	if _, stale := r.faultActive(FSoCStale, t); stale {
		return nil
	}
	val := r.soc
	if _, frozen := r.faultActive(FSoCFrozen, t); frozen {
		if !r.frozenSet {
			r.frozenSoC, r.frozenSet = r.soc, true
		}
		val = r.frozenSoC
	}
	if f, bias := r.faultActive(FSoCBias, t); bias {
		val += units.SoCPercent(f.Params["biasPercent"])
	}
	rb := r.bessMW
	if _, frozen := r.faultActive(FReadbackFrozen, t); frozen {
		if !r.frozenRBSet {
			r.frozenRB, r.frozenRBSet = r.bessMW, true
		}
		rb = r.frozenRB
	}
	deliver := t + linkLatencyMs
	if f, slow := r.faultActive(FModbusDelay, t); slow {
		deliver += int64(f.Params["delayMs"])
	}
	return r.ls.publish("telemetry.soc", msg{Kind: "soc", SoCPercent: float64(val), ReadbackMW: float64(rb), SampleMs: t, DeliverAtMs: deliver})
}

func (r *runner) run(ctx context.Context) (*model.Trace, error) {
	tr := model.NewTrace("twin", Channels)
	r.soc = units.SoCPercent(r.param(PInitialSoC))
	r.socIntegrated = r.soc
	r.telSoC = r.soc
	r.cellTempC = units.TempC(r.param(PAmbientC) + 5)
	r.emsMode, r.emsApplied = "idle", map[int]bool{}
	r.lastPoll = -1 << 40
	capacity := units.Capacity(units.PowerMW(r.param(PBESSPowerMW)), r.param(PBESSDurationH))
	every := r.sc.RecordEveryMs
	if every <= 0 {
		every = 1000
	}
	var lastRec int64 = -1 << 40
	var lastDR, lastIso float64 = -1, -1
	var lastSP units.PowerMW = -1
	var t int64
	steps := 0
	for t = 0; t <= r.sc.HorizonMs; {
		if steps%4096 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, fmt.Errorf("simulation cancelled at %d ms: %w", t, err)
			}
		}
		steps++
		dt := int64(100)
		if r.fineWindow(t) {
			dt = 1
		}
		itMW := units.PowerMW(r.param(PITLoadMW))
		if t%1000 == 0 {
			r.mechNoise = (r.rng.Float64() - 0.5) * 0.6
		}
		mechMW := units.PowerMW(r.param(PMechLoadMW) + r.mechNoise)
		loadMW := itMW + mechMW

		if err := r.bridge(t); err != nil {
			return nil, err
		}
		if err := r.gateway(t); err != nil {
			return nil, err
		}
		if err := r.ls.drain(); err != nil {
			return nil, err
		}
		if err := r.ems(t, loadMW); err != nil {
			return nil, err
		}
		if err := r.ls.drain(); err != nil {
			return nil, err
		}

		sp := r.setpoint
		if st := r.sc.SetpointStep; st != nil {
			sp = 0
			if t >= st.AtMs {
				sp = units.PowerMW(st.MW)
			}
		}

		// PCS ramps toward the setpoint.
		ramp := units.PowerMW(r.param(PRampMWPerS) * float64(dt) / 1000.0)
		target := sp
		if r.isolated || r.soc <= 0 {
			target = 0
		}
		switch {
		case r.bessMW < target:
			r.bessMW = units.PowerMW(math.Min(float64(r.bessMW+ramp), float64(target)))
		case r.bessMW > target:
			r.bessMW = units.PowerMW(math.Max(float64(r.bessMW-ramp), float64(target)))
		}
		if r.isolated {
			r.bessMW = 0
		}

		// Grid disturbance and ride-through, the controller's job inside the twin.
		v := r.voltage(t)
		dispatchImport := loadMW - r.bessMW
		gridImport := dispatchImport
		itServed := itMW
		bessOut := r.bessMW
		if v < 0.9 {
			if !r.inDip {
				r.inDip, r.dipStart = true, t
				r.preDipImport = dispatchImport
			}
			canRide := r.flag(PGridForming) && !r.isolated && r.soc > 0 &&
				float64(v) >= r.param(PLVRTMinPU) && float64(t-r.dipStart) <= r.param(PLVRTMaxMs)
			if !canRide && !r.tripped {
				r.tripped, r.tripAt = true, t
			}
			gridImport = 0
			if r.tripped {
				itServed, bessOut = 0, 0
			} else {
				bessOut = loadMW
			}
		} else {
			if r.inDip {
				r.inDip, r.restoring, r.clearAt = false, true, t
			}
			if r.tripped {
				if t-r.tripAt < int64(r.param(PTripRecoveryMs)) {
					gridImport, itServed, bessOut = 0, 0, 0
				} else {
					r.tripped = false
					r.clearAt = t
				}
			}
			if r.restoring && !r.tripped {
				restore := r.param(PRestoreMs)
				frac := 1.0
				if restore > 0 {
					frac = math.Min(1, float64(t-r.clearAt)/restore)
				}
				gridImport = units.PowerMW(frac) * dispatchImport
				bessOut = loadMW - gridImport
				if frac >= 1 && t-r.clearAt > 1500 {
					r.restoring = false
				}
			}
		}
		ref := gridImport
		if r.inDip || r.restoring || r.tripped {
			ref = r.preDipImport
		}

		// Energy, SoC and cell temperature.
		e := units.EnergyOver(bessOut, units.DurationMs(dt))
		r.soc -= units.SoCDelta(e, capacity)
		if r.soc < 0 {
			r.soc = 0
		}
		r.socIntegrated -= units.SoCDelta(units.EnergyOver(r.telReadback, units.DurationMs(dt)), capacity)
		cool := r.param(PCoolingPerS)
		if _, lost := r.faultActive(FCoolingLoss, t); lost {
			cool *= 0.02
		}
		rated := r.param(PBESSPowerMW)
		load := 0.0
		if rated > 0 {
			load = float64(bessOut) / rated
		}
		dts := float64(dt) / 1000.0
		r.cellTempC += units.TempC(dts * (r.param(PHeatingCPerS)*load*load - cool*(float64(r.cellTempC)-r.param(PAmbientC))))
		if float64(r.cellTempC) >= r.param(PBMSTripC) {
			if _, suppressed := r.faultActive(FBMSTripSuppressed, t); !suppressed {
				r.isolated = true
			}
		}

		dr := 0.0
		if r.drActive(t) {
			dr = 1
		}
		iso := 0.0
		if r.isolated {
			iso = 1
		}
		fine := dt == 1
		changed := dr != lastDR || iso != lastIso || math.Abs(float64(sp-lastSP)) > 0.5
		if fine || changed || t-lastRec >= every || t+dt > r.sc.HorizonMs {
			tr.Append(t, map[string]float64{
				"voltage_pu":            float64(v),
				"grid_import_mw":        round3(float64(gridImport)),
				"building_load_mw":      round3(float64(loadMW)),
				"it_load_served_mw":     round3(float64(itServed)),
				"bess_power_mw":         round3(float64(bessOut)),
				"pcs_setpoint_mw":       round3(float64(sp)),
				"pcs_readback_mw":       round3(float64(r.telReadback)),
				"soc_percent":           round3(float64(r.soc)),
				"soc_telemetry_percent": round3(float64(r.telSoC)),
				"soc_telemetry_age_ms":  float64(t - r.telSampleMs),
				"soc_floor_percent":     r.param(PSoCFloor),
				"dr_active":             dr,
				"firm_import_ref_mw":    round3(float64(ref)),
				"cell_temp_c":           round3(float64(r.cellTempC)),
				"bess_isolated":         iso,
			})
			lastRec, lastDR, lastIso, lastSP = t, dr, iso, sp
		}
		t += dt
	}
	return tr, nil
}

func round3(x float64) float64 { return math.Round(x*1000) / 1000 }

// ResolveFaults turns stored faults into run specs.
func ResolveFaults(fs []*model.Fault) []FaultSpec {
	out := make([]FaultSpec, 0, len(fs))
	for _, f := range fs {
		p := map[string]float64{}
		for k, v := range f.Params {
			p[k] = v
		}
		out = append(out, FaultSpec{ID: f.ID, Kind: f.Kind, TargetNode: f.TargetNodeID, Params: p})
	}
	return out
}

// ScenarioFor builds the run scenario for an experiment.
func ScenarioFor(s model.SimScenario, faults []FaultSpec) Scenario {
	return Scenario{
		HorizonMs:     int64(s.HorizonS * 1000),
		DRStartMs:     int64(s.DRStartS * 1000),
		DRDurationMs:  int64(s.DRDurationS * 1000),
		Faults:        faults,
		RecordEveryMs: 1000,
	}
}

// RunPrefix returns the NATS subject prefix for one run of one workspace.
func RunPrefix(workspaceID, runKey string, i int) string {
	return bus.Subject(workspaceID, "run."+runKey+"."+strconv.Itoa(i))
}
