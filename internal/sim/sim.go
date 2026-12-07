// Package sim is the chaos-twin simulator of a fictional campus building:
// building load, BESS, PCS, EMS/PLC points, the utility flexibility request signal and the
// owned dispatch path. It runs on a virtual clock with 1 ms resolution, is
// deterministic for a given seed, and never reads wall time.
//
// Dispatch setpoints, acks and SoC telemetry travel over the embedded NATS
// bus in lockstep with the virtual clock: each message carries
// its virtual delivery time, and the simulator drains exactly the messages it
// published before advancing, so every timeout, ack deadline and retry is
// measured in virtual time. Faults are applied by the simulator at virtual
// timestamps, so the same seed always gives the same trace.
package sim

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"math/rand/v2"
	"slices"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/nats-io/nats.go"

	"gridrc/internal/bus"
	"gridrc/internal/model"
	"gridrc/internal/units"
)

// Twin constants. Values marked "assumed" are modelling choices for the
// fictional building, not vendor data; changing any of them changes every
// seeded trace.
const (
	// dipThresholdPU is the voltage below which the twin treats the grid as
	// disturbed and the PCS enters ride-through (0.9 pu, the usual LVRT entry
	// point in IEEE 1547-2018).
	dipThresholdPU = 0.9

	// linkLatencyMs is the one-way delivery latency of every bus message (assumed).
	linkLatencyMs = 5
	// drainTimeout bounds the wall-clock wait for a message already published
	// on the in-process bus; it only fires if the bus is broken.
	drainTimeout = 5 * time.Second

	// coarseStepMs and fineStepMs are the integration steps outside and inside
	// a disturbance window.
	coarseStepMs = 100
	fineStepMs   = 1
	// fineWindowLeadMs and fineWindowTailMs widen the 1 ms window around a
	// voltage fault so its edges and the trip recovery are resolved.
	fineWindowLeadMs = 20
	fineWindowTailMs = 2000
	// cancelCheckEverySteps is how often the run loop polls ctx.
	cancelCheckEverySteps = 4096

	// noiseRedrawMs is how often the mechanical-load noise is redrawn, and
	// mechNoisePeakToPeakMW its uniform peak-to-peak amplitude (assumed).
	noiseRedrawMs         = 1000
	mechNoisePeakToPeakMW = 0.6

	// socReanchorTolerancePercent: the EMS re-anchors its integrated SoC on a
	// telemetry sample only when the two agree within this band.
	socReanchorTolerancePercent = 0.5
	// socPlausibilityBandPercent: with the plausibility check on, the EMS
	// falls back to its integrated SoC when the register disagrees by more.
	socPlausibilityBandPercent = 3

	// restoreSettleMs is how long after clearance the twin keeps the restore
	// ramp active once load is fully back on the grid.
	restoreSettleMs = 1500
	// initialCellTempRiseC is the cell temperature above ambient at t = 0 (assumed).
	initialCellTempRiseC = 5
	// coolingLossResidual is the fraction of cooling left during a
	// cooling-loss fault (assumed: 2 %).
	coolingLossResidual = 0.02

	// defaultRecordEveryMs is the trace sample interval outside fine windows.
	defaultRecordEveryMs = 1000
	// recordSetpointDeltaMW forces a trace sample when the setpoint moves by more.
	recordSetpointDeltaMW = 0.5
	// openEndedMs is the duration of a fault with no durationMs: longer than
	// any horizon, with headroom so atMs+openEndedMs cannot overflow.
	openEndedMs = math.MaxInt64 / 4
	// never is a timestamp before any simulated instant.
	never = -1 << 40

	// pcgStream is the PCG stream selector XORed with the seed (the 64-bit
	// golden-ratio constant), so seed 0 still gets a well-mixed stream.
	pcgStream = 0x9E3779B97F4A7C15
)

// Fault kinds the twin can inject.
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
	FPowerCapIgnored   = "power-cap-ignored"
)

// FaultKinds lists every kind with its path type.
var FaultKinds = map[string]string{
	FSetpointLost: "control", FSetpointLate: "control", FDuplicateDispatch: "control",
	FSoCStale: "feedback", FSoCFrozen: "feedback", FSoCBias: "feedback", FModbusDelay: "feedback",
	FAckDrop: "feedback", FReadbackFrozen: "feedback",
	FVoltageDip: "electrical", FVoltageStep: "electrical",
	FServiceOutage: "software",
	FCoolingLoss:   "thermal", FBMSTripSuppressed: "thermal",
	FPowerCapIgnored: "software",
}

// FireProtectionDefeating reports fault kinds that induce thermal runaway or
// defeat BESS fire protection; scenarios using them are simulation-only forever.
func FireProtectionDefeating(kind string) bool {
	return kind == FCoolingLoss || kind == FBMSTripSuppressed
}

// FaultSpec is a resolved fault instance for one run.
type FaultSpec struct {
	ID     string
	Kind   string
	Params map[string]float64 // atS, durationMs, depthPU, stepPU, biasPercent, delayMs
}

// clone returns a copy whose Params can be changed without touching f.
func (f FaultSpec) clone() FaultSpec {
	f.Params = maps.Clone(f.Params)
	if f.Params == nil {
		f.Params = map[string]float64{}
	}
	return f
}

func (f FaultSpec) atMs() int64 { return int64(math.Round(f.Params["atS"] * 1000)) }

// durMs is the fault's duration; zero or negative means it never clears.
func (f FaultSpec) durMs() int64 {
	d := f.Params["durationMs"]
	if d <= 0 {
		return openEndedMs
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
	DRDurationMs  int64 // 0 means no flexibility request
	SetpointStep  *SetpointStep
	Faults        []FaultSpec
	RecordEveryMs int64
}

// SetpointStep drives the PCS directly, for commissioning replays.
type SetpointStep struct {
	AtMs int64
	MW   float64
}

// Channels maps every trace channel the twin records to its unit.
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
	// The curtailment ladder. firm_it_load_mw is the IT load the tenant
	// contracted as firm; dr_import_over_limit_mw is grid import above the
	// flexibility request limit while an event is active and 0 otherwise, so one assertion can
	// check a whole event of any length.
	"firm_it_load_mw":         "MW",
	"cooling_shed_mw":         "MW",
	"server_cap_mw":           "MW",
	"dr_import_over_limit_mw": "MW",
	// opportunistic_cap_mw is the opportunistic load the EMS has capped.
	"opportunistic_cap_mw": "MW",
}

// Bus subjects, relative to a run's prefix, in the order drain reads them.
const (
	subjSetpoint = "dispatch.setpoint"
	subjAck      = "dispatch.ack"
	subjSoC      = "telemetry.soc"
)

var lockstepSubjects = []string{subjSetpoint, subjAck, subjSoC}

// Message kinds on the bus.
const (
	kindStart = "start" // begin curtailment
	kindEnd   = "end"   // end curtailment
	kindAck   = "ack"
	kindSoC   = "soc"
)

// EMS modes.
const (
	emsIdle    = "idle"
	emsCurtail = "curtail"
)

type msg struct {
	Kind         string  `json:"kind"` // kindStart | kindEnd | kindAck | kindSoC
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
	counter int
}

func newLockstep(b *bus.Bus, prefix string) (*lockstep, error) {
	nc, err := b.Connect(prefix)
	if err != nil {
		return nil, err
	}
	ls := &lockstep{nc: nc, subs: map[string]*nats.Subscription{}, prefix: prefix,
		pending: map[string]int{}, inbox: map[string][]msg{}}
	for _, s := range lockstepSubjects {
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
func (l *lockstep) drain(ctx context.Context) error {
	for _, s := range lockstepSubjects {
		for l.pending[s] > 0 {
			ctx, cancel := context.WithTimeout(ctx, drainTimeout)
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
	slices.SortStableFunc(q, func(a, b msg) int {
		return cmp.Or(cmp.Compare(a.DeliverAtMs, b.DeliverAtMs), cmp.Compare(a.order, b.order))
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

// runNonce makes every Run's NATS subjects unique within the process. It
// only isolates concurrent runs; it never reaches the simulated state.
var runNonce atomic.Uint64

// Run simulates one scenario. prefix scopes NATS subjects to the workspace and run.
func Run(ctx context.Context, b *bus.Bus, prefix string, p map[string]float64, sc Scenario, seed uint64) (*model.Trace, error) {
	// Every invocation gets its own subjects, so concurrent runs of the same
	// experiment never read each other's messages. The nonce never affects
	// the trace.
	tp, err := decodeTwinParams(p)
	if err != nil {
		return nil, err
	}
	prefix = prefix + ".i" + strconv.FormatUint(runNonce.Add(1), 10)
	ls, err := newLockstep(b, prefix)
	if err != nil {
		return nil, err
	}
	defer ls.close()
	r := &runner{p: tp, sc: sc, ls: ls, rng: rand.New(rand.NewPCG(seed, seed^pcgStream))}
	return r.run(ctx)
}

type runner struct {
	p   TwinParams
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
	capacity     units.EnergyMWh

	// curtailment ladder: the shed the EMS asks for (ratcheted up during an
	// event) and the shed in effect, which ramps toward it
	coolTarget units.PowerMW
	capTarget  units.PowerMW
	coolShed   units.PowerMW
	capShed    units.PowerMW
	oppCap     units.PowerMW
	firmITMW   units.PowerMW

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
	// telStale: the last SoC sample is older than the freshness bound.
	telStale bool
	setpoint units.PowerMW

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

	rec recorder
}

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
			end := a + int64(f.Params["durationMs"]) + r.p.TripRecoveryMs + fineWindowTailMs
			if t >= a-fineWindowLeadMs && t <= end {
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
	return r.ls.publish(subjSetpoint, m)
}

func (r *runner) gateway(t int64) error {
	drEnd := r.sc.DRStartMs + r.sc.DRDurationMs
	if r.sc.DRDurationMs > 0 && t >= r.sc.DRStartMs && !r.startSent && t < drEnd && r.dispatchPathUp(t) {
		r.seq++
		m := msg{Kind: kindStart, Seq: r.seq, TargetMW: float64(r.p.DRImportLimitMW), ValidUntilMs: drEnd}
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
		m := msg{Kind: kindEnd, Seq: r.seq}
		if err := r.sendSetpoint(t, m); err != nil {
			return err
		}
		r.endSent, r.awaitSeq, r.awaitMsg, r.lastSend, r.retries = true, m.Seq, m, t, 0
	}
	if r.awaitSeq != 0 && t-r.lastSend >= r.p.AckTimeoutMs {
		if r.retries < r.p.MaxRetries && r.dispatchPathUp(t) {
			r.retries++
			r.lastSend = t
			if err := r.sendSetpoint(t, r.awaitMsg); err != nil {
				return err
			}
		} else if r.retries >= r.p.MaxRetries {
			r.awaitSeq = 0
		}
	}
	for _, a := range r.ls.due(subjAck, t) {
		if a.Seq == r.awaitSeq {
			r.awaitSeq = 0
		}
	}
	return nil
}

// ems is the site energy-management controller: it applies setpoints from
// the gateway, tracks SoC telemetry, and computes the PCS discharge setpoint.
func (r *runner) ems(t int64, loadMW units.PowerMW) error {
	for _, m := range r.ls.due(subjSetpoint, t) {
		if _, drop := r.faultActive(FAckDrop, t); !drop {
			if err := r.ls.publish(subjAck, msg{Kind: kindAck, Seq: m.Seq, DeliverAtMs: t + linkLatencyMs}); err != nil {
				return err
			}
		}
		switch m.Kind {
		case kindStart:
			if r.p.RejectExpired && t >= m.ValidUntilMs {
				continue
			}
			if r.p.Dedupe && r.emsApplied[m.Seq] {
				continue
			}
			r.emsApplied[m.Seq] = true
			// Without de-duplication a repeated start stacks: the EMS
			// multiplies its curtailment, the duplicate-dispatch hazard.
			if r.emsMode == emsCurtail && !r.p.Dedupe {
				r.emsStack++
			} else {
				r.emsMode, r.emsStack = emsCurtail, 1
			}
			r.emsTarget, r.emsValid = units.PowerMW(m.TargetMW), m.ValidUntilMs
		case kindEnd:
			r.emsMode, r.emsStack = emsIdle, 0
		}
	}
	for _, m := range r.ls.due(subjSoC, t) {
		moved := units.SoCPercent(m.SoCPercent) != r.telSoC
		r.telSoC, r.telSampleMs, r.telReadback = units.SoCPercent(m.SoCPercent), m.SampleMs, units.PowerMW(m.ReadbackMW)
		// Re-anchor the EMS's integrated SoC estimate only on a register that
		// moved and agrees with it; a frozen register never re-anchors.
		if moved && math.Abs(float64(r.telSoC-r.socIntegrated)) < socReanchorTolerancePercent {
			r.socIntegrated = r.telSoC
		}
	}
	if r.emsMode == emsCurtail && r.p.RejectExpired && t >= r.emsValid {
		r.emsMode, r.emsStack = emsIdle, 0
	}
	var sp units.PowerMW
	if r.emsMode == emsCurtail {
		sp = units.PowerMW(float64(r.emsStack)) * (loadMW - r.emsTarget + r.p.ImportMarginMW)
	}
	r.telStale = t-r.telSampleMs > r.p.TelemetryFreshnessMs
	if r.emsSoC() <= r.p.SoCFloorPercent {
		sp = 0
	}
	if sp > r.p.BESSPowerMW {
		sp = r.p.BESSPowerMW
	}
	if sp < 0 {
		sp = 0
	}
	r.setpoint = sp
	return nil
}

// emsSoC is the state of charge the EMS acts on, for its floor stop and its
// ladder plan: the SoC register, or, with the plausibility check on and the
// register more than socPlausibilityBandPercent from the SoC integrated from
// PCS readback, that integrated estimate. A frozen register then cannot hide
// the battery draining: the EMS keeps the request going on its own estimate
// and still stops at the floor. With the freshness check on and the feed
// stale, the EMS likewise acts on its estimate, which then integrates the
// power it commanded (see stepEnergy).
func (r *runner) emsSoC() units.SoCPercent {
	if r.p.FreshnessCheck && r.telStale {
		return r.socIntegrated
	}
	if r.p.PlausibilityCheck && math.Abs(float64(r.telSoC-r.socIntegrated)) > socPlausibilityBandPercent {
		return r.socIntegrated
	}
	return r.telSoC
}

// bridge is the Modbus-to-NATS telemetry bridge: on each poll it samples
// SoC and PCS readback, applies feedback-path faults, and publishes.
func (r *runner) bridge(t int64) error {
	interval := r.p.PollIntervalMs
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
	return r.ls.publish(subjSoC, msg{Kind: kindSoC, SoCPercent: float64(val), ReadbackMW: float64(rb), SampleMs: t, DeliverAtMs: deliver})
}

// balance is the power flow at the building's grid connection for one step.
type balance struct {
	voltage    units.VoltagePU
	load       units.PowerMW // building demand
	gridImport units.PowerMW
	itServed   units.PowerMW
	bessOut    units.PowerMW
	// firmRef is the import the building should return to: the pre-dip
	// import while a disturbance is in progress, otherwise gridImport.
	firmRef units.PowerMW
}

// recorder holds what the trace sampler needs to remember between steps.
type recorder struct {
	tr      *model.Trace
	every   int64
	lastAt  int64
	lastDR  float64
	lastIso float64
	lastSP  units.PowerMW
}

func (r *runner) run(ctx context.Context) (*model.Trace, error) {
	r.reset()
	steps := 0
	for t := int64(0); t <= r.sc.HorizonMs; {
		if steps%cancelCheckEverySteps == 0 {
			if err := ctx.Err(); err != nil {
				return nil, fmt.Errorf("simulation cancelled at %d ms: %w", t, err)
			}
		}
		steps++
		dt := r.stepSize(t)
		itMW, loadMW := r.stepLoad(t)
		itMW, loadMW = r.stepLadder(t, dt, itMW, loadMW)
		if err := r.stepControl(ctx, t, loadMW); err != nil {
			return nil, err
		}
		sp := r.pcsSetpoint(t)
		r.stepPCS(dt, sp)
		b := r.stepRideThrough(t, itMW, loadMW)
		r.stepEnergy(dt, b.bessOut)
		r.stepThermal(t, dt, b.bessOut)
		r.record(t, dt, sp, b)
		t += dt
	}
	return r.rec.tr, nil
}

// reset puts the plant, EMS and trace into their state at t = 0.
func (r *runner) reset() {
	r.soc = r.p.InitialSoCPercent
	r.socIntegrated = r.soc
	r.telSoC = r.soc
	r.cellTempC = r.p.AmbientC + initialCellTempRiseC
	r.capacity = units.Capacity(r.p.BESSPowerMW, r.p.BESSDurationH)
	r.emsMode, r.emsApplied = emsIdle, map[int]bool{}
	r.lastPoll = never
	every := r.sc.RecordEveryMs
	if every <= 0 {
		every = defaultRecordEveryMs
	}
	r.rec = recorder{tr: model.NewTrace("twin", Channels), every: every,
		lastAt: never, lastDR: -1, lastIso: -1, lastSP: -1}
}

// stepSize is the integration step starting at t: 1 ms around a voltage
// disturbance or during a commissioning step, 100 ms otherwise.
func (r *runner) stepSize(t int64) int64 {
	if r.fineWindow(t) {
		return fineStepMs
	}
	return coarseStepMs
}

// stepLoad returns the IT load and total building load at t. IT load is
// flat; mechanical load carries uniform noise redrawn once a second.
func (r *runner) stepLoad(t int64) (itMW, loadMW units.PowerMW) {
	itMW = r.p.ITLoadMW + r.p.OpportunisticLoadMW
	if t%noiseRedrawMs == 0 {
		r.mechNoise = (r.rng.Float64() - 0.5) * mechNoisePeakToPeakMW
	}
	mechMW := r.p.MechLoadMW + units.PowerMW(r.mechNoise)
	return itMW, itMW + mechMW
}

// stepLadder applies the curtailment ladder for one step and returns the IT
// load still served and the building load after shedding. During a flexibility
// request the EMS first caps opportunistic load, at once and in full, before
// anything else. It then asks the battery to carry the building. When the
// battery's energy above the backup reserve cannot cover the rest of the event
// at the power it needs, the EMS sheds the shortfall: next cooling load, by
// raising the cooling-water supply temperature within the tenant's agreed
// limit, then flexible IT load, by server power caps. Firm IT load is never
// capped. The requested shed only rises during an event, so the ladder does
// not chatter, and is released when the event ends.
func (r *runner) stepLadder(t, dt int64, itMW, loadMW units.PowerMW) (units.PowerMW, units.PowerMW) {
	mechMW := loadMW - itMW
	// Opportunistic load sits above the contracted IT. The flexible share
	// and the firm share are of the contracted IT.
	contractedMW := itMW - r.p.OpportunisticLoadMW
	flexMW := contractedMW * units.PowerMW(r.p.FlexLoadPercent/100)
	coolMax := mechMW * units.PowerMW(r.p.CoolingShedPercent/100)
	r.firmITMW = contractedMW - flexMW
	r.oppCap = 0
	if r.p.LadderEnabled && r.emsMode == emsCurtail && t < r.emsValid {
		// First rung: opportunistic load is capped at once, with no ramp.
		r.oppCap = r.p.OpportunisticLoadMW
		loadMW -= r.oppCap
		itMW -= r.oppCap
		short := loadMW - r.emsTarget + r.p.ImportMarginMW - r.sustainableBatteryMW(t)
		cool := units.PowerMW(math.Max(0, math.Min(float64(short), float64(coolMax))))
		capMW := units.PowerMW(math.Max(0, math.Min(float64(short-cool), float64(flexMW))))
		r.coolTarget = max(r.coolTarget, cool)
		r.capTarget = max(r.capTarget, capMW)
	} else {
		r.coolTarget, r.capTarget = 0, 0
	}
	capWanted := r.capTarget
	if _, ignored := r.faultActive(FPowerCapIgnored, t); ignored {
		capWanted = 0 // the tenant's scheduler does not apply the caps
	}
	r.coolShed = rampToward(r.coolShed, r.coolTarget, coolMax, r.p.CoolingRampS, dt)
	r.capShed = rampToward(r.capShed, capWanted, flexMW, r.p.ServerCapRampS, dt)
	served := itMW - r.capShed
	return served, loadMW - r.coolShed - r.capShed
}

// ladderReservePadPercent keeps the ladder's plan this far above the backup
// reserve floor, so the battery does not reach the floor just before the
// event ends (assumed).
const ladderReservePadPercent = 1

// sustainableBatteryMW is the discharge the battery can hold until the event
// ends without falling below its backup reserve, as the EMS sees it from SoC
// telemetry, capped at the battery's rated power.
func (r *runner) sustainableBatteryMW(t int64) units.PowerMW {
	remainingH := float64(r.emsValid-t) / msPerHour
	if remainingH <= 0 {
		return r.p.BESSPowerMW
	}
	above := float64(r.emsSoC()-r.p.SoCFloorPercent-ladderReservePadPercent) / 100
	mw := math.Max(0, above*float64(r.capacity)/remainingH)
	return units.PowerMW(math.Min(mw, float64(r.p.BESSPowerMW)))
}

// rampToward moves cur toward target at full scale over rampS seconds.
func rampToward(cur, target, full units.PowerMW, rampS float64, dt int64) units.PowerMW {
	if rampS <= 0 || full <= 0 {
		return target
	}
	step := full * units.PowerMW(float64(dt)/1000/rampS)
	if cur < target {
		return min(cur+step, target)
	}
	return max(cur-step, target)
}

// stepControl runs the dispatch and telemetry paths for one step. The
// bridge and gateway publish, the EMS consumes what is due and computes a
// new setpoint, and the bus is drained after each side so nothing published
// at t is left in flight.
func (r *runner) stepControl(ctx context.Context, t int64, loadMW units.PowerMW) error {
	if err := r.bridge(t); err != nil {
		return err
	}
	if err := r.gateway(t); err != nil {
		return err
	}
	if err := r.ls.drain(ctx); err != nil {
		return err
	}
	if err := r.ems(t, loadMW); err != nil {
		return err
	}
	return r.ls.drain(ctx)
}

// pcsSetpoint is the setpoint the PCS follows at t: the EMS's, or the
// commissioning step when the scenario replays one.
func (r *runner) pcsSetpoint(t int64) units.PowerMW {
	st := r.sc.SetpointStep
	if st == nil {
		return r.setpoint
	}
	if t >= st.AtMs {
		return units.PowerMW(st.MW)
	}
	return 0
}

// stepPCS ramps PCS output toward sp at the rated ramp rate. An empty or
// isolated BESS ramps toward zero, and isolation takes it there at once.
func (r *runner) stepPCS(dt int64, sp units.PowerMW) {
	ramp := units.PowerMW(r.p.RampMWPerS * float64(dt) / 1000.0)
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
}

// stepRideThrough splits the building load between grid and BESS given the
// grid voltage at t. In normal operation the grid supplies whatever the
// BESS does not; during and after a voltage dip the split follows the PCS's
// ride-through, trip and restore behaviour.
func (r *runner) stepRideThrough(t int64, itMW, loadMW units.PowerMW) balance {
	dispatchImport := loadMW - r.bessMW
	b := balance{
		voltage:    r.voltage(t),
		load:       loadMW,
		gridImport: dispatchImport,
		itServed:   itMW,
		bessOut:    r.bessMW,
	}
	if b.voltage < dipThresholdPU {
		r.duringDip(t, &b, dispatchImport)
	} else {
		r.afterDip(t, &b, dispatchImport)
	}
	b.firmRef = b.gridImport
	if r.inDip || r.restoring || r.tripped {
		b.firmRef = r.preDipImport
	}
	return b
}

// duringDip models low-voltage ride-through. The PCS forms the grid and
// carries the whole building only while grid forming is enabled, the BESS
// has charge, and the dip stays inside the LVRT voltage and duration
// envelope; otherwise it trips and the IT load goes dark. Either way the
// building draws nothing from the grid.
func (r *runner) duringDip(t int64, b *balance, dispatchImport units.PowerMW) {
	if !r.inDip {
		r.inDip, r.dipStart = true, t
		r.preDipImport = dispatchImport
	}
	canRide := r.p.GridForming && !r.isolated && r.soc > 0 &&
		b.voltage >= r.p.LVRTMinPU && float64(t-r.dipStart) <= r.p.LVRTMaxMs
	if !canRide && !r.tripped {
		r.tripped, r.tripAt = true, t
	}
	b.gridImport = 0
	if r.tripped {
		b.itServed, b.bessOut = 0, 0
	} else {
		b.bessOut = b.load
	}
}

// afterDip models recovery once voltage is back. A tripped PCS keeps the
// building dark for the trip-recovery time; then load moves back onto the
// grid along a linear ramp over the restore time, with the BESS covering
// the rest.
func (r *runner) afterDip(t int64, b *balance, dispatchImport units.PowerMW) {
	if r.inDip {
		r.inDip, r.restoring, r.clearAt = false, true, t
	}
	if r.tripped {
		if t-r.tripAt < r.p.TripRecoveryMs {
			b.gridImport, b.itServed, b.bessOut = 0, 0, 0
		} else {
			r.tripped = false
			r.clearAt = t
		}
	}
	if r.restoring && !r.tripped {
		restore := r.p.RestoreMs
		frac := 1.0
		if restore > 0 {
			frac = math.Min(1, float64(t-r.clearAt)/restore)
		}
		b.gridImport = units.PowerMW(frac) * dispatchImport
		b.bessOut = b.load - b.gridImport
		if frac >= 1 && t-r.clearAt > restoreSettleMs {
			r.restoring = false
		}
	}
}

// stepEnergy discharges the BESS by bessOut over dt and advances the EMS's
// own SoC estimate, which integrates the PCS readback it last received
// rather than the true output. With the freshness check on and the feed
// stale, that readback is as old as the SoC sample, so the estimate
// integrates the setpoint the EMS commanded instead.
func (r *runner) stepEnergy(dt int64, bessOut units.PowerMW) {
	e := units.EnergyOver(bessOut, units.DurationMs(dt))
	r.soc -= units.SoCDelta(e, r.capacity)
	if r.soc < 0 {
		r.soc = 0
	}
	rate := r.telReadback
	if r.p.FreshnessCheck && r.telStale {
		rate = r.setpoint
	}
	r.socIntegrated -= units.SoCDelta(units.EnergyOver(rate, units.DurationMs(dt)), r.capacity)
}

// stepThermal advances cell temperature: heating with the square of
// per-unit BESS output, Newtonian cooling toward ambient (almost none during
// a cooling-loss fault). At the trip temperature the BMS isolates the BESS
// unless the trip is suppressed.
func (r *runner) stepThermal(t, dt int64, bessOut units.PowerMW) {
	cool := r.p.CoolingPerS
	if _, lost := r.faultActive(FCoolingLoss, t); lost {
		cool *= coolingLossResidual
	}
	load := 0.0
	if r.p.BESSPowerMW > 0 {
		load = float64(bessOut) / float64(r.p.BESSPowerMW)
	}
	dts := float64(dt) / 1000.0
	r.cellTempC += units.TempC(dts * (r.p.HeatingCPerS*load*load - cool*float64(r.cellTempC-r.p.AmbientC)))
	if r.cellTempC >= r.p.BMSTripC {
		if _, suppressed := r.faultActive(FBMSTripSuppressed, t); !suppressed {
			r.isolated = true
		}
	}
}

// record appends the step to the trace when it falls in a fine window, when
// request state, isolation or the setpoint has changed, when the sample
// interval has elapsed, or when it is the last step before the horizon.
func (r *runner) record(t, dt int64, sp units.PowerMW, b balance) {
	dr := 0.0
	if r.drActive(t) {
		dr = 1
	}
	iso := 0.0
	if r.isolated {
		iso = 1
	}
	over := 0.0
	if dr == 1 {
		over = float64(b.gridImport - r.p.DRImportLimitMW)
	}
	rec := &r.rec
	fine := dt == fineStepMs
	changed := dr != rec.lastDR || iso != rec.lastIso || math.Abs(float64(sp-rec.lastSP)) > recordSetpointDeltaMW
	if !fine && !changed && t-rec.lastAt < rec.every && t+dt <= r.sc.HorizonMs {
		return
	}
	rec.tr.Append(t, map[string]float64{
		"voltage_pu":              float64(b.voltage),
		"grid_import_mw":          round3(float64(b.gridImport)),
		"building_load_mw":        round3(float64(b.load)),
		"it_load_served_mw":       round3(float64(b.itServed)),
		"bess_power_mw":           round3(float64(b.bessOut)),
		"pcs_setpoint_mw":         round3(float64(sp)),
		"pcs_readback_mw":         round3(float64(r.telReadback)),
		"soc_percent":             round3(float64(r.soc)),
		"soc_telemetry_percent":   round3(float64(r.telSoC)),
		"soc_telemetry_age_ms":    float64(t - r.telSampleMs),
		"soc_floor_percent":       float64(r.p.SoCFloorPercent),
		"dr_active":               dr,
		"firm_import_ref_mw":      round3(float64(b.firmRef)),
		"cell_temp_c":             round3(float64(r.cellTempC)),
		"bess_isolated":           iso,
		"firm_it_load_mw":         round3(float64(r.firmITMW)),
		"cooling_shed_mw":         round3(float64(r.coolShed)),
		"server_cap_mw":           round3(float64(r.capShed)),
		"dr_import_over_limit_mw": round3(over),
		"opportunistic_cap_mw":    round3(float64(r.oppCap)),
	})
	rec.lastAt, rec.lastDR, rec.lastIso, rec.lastSP = t, dr, iso, sp
}

func round3(x float64) float64 { return math.Round(x*1000) / 1000 }

// ResolveFaults turns stored faults into run specs.
func ResolveFaults(fs []*model.Fault) []FaultSpec {
	out := make([]FaultSpec, 0, len(fs))
	for _, f := range fs {
		out = append(out, FaultSpec{ID: f.ID, Kind: f.Kind, Params: f.Params}.clone())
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
		RecordEveryMs: defaultRecordEveryMs,
	}
}

// RunPrefix returns the NATS subject prefix for one run of one workspace.
func RunPrefix(workspaceID, runKey string, i int) string {
	return bus.Subject(workspaceID, "run."+runKey+"."+strconv.Itoa(i))
}
