package seedgen

import (
	"math"
	"math/rand/v2"

	"gridrc/internal/model"
)

func noise(r *rand.Rand, amp float64) float64 { return (r.Float64()*2 - 1) * amp }

func r3(x float64) float64 { return math.Round(x*1000) / 1000 }

// fullLoad: PCS stepped from 0 to setpointMW at atMs, ramping at rampMWPerS
// after a short firmware latency, sampled every 10 ms.
func fullLoad(id string, seed uint64, setpointMW, rampMWPerS float64, atMs, horizonMs int64) *model.Trace {
	r := rand.New(rand.NewPCG(seed, 17))
	tr := model.NewTrace(id, map[string]string{"bess_power_mw": "MW", "pcs_setpoint_mw": "MW", "grid_import_mw": "MW"})
	const latencyMs = 4
	for t := int64(0); t <= horizonMs; t += 10 {
		sp, p := 0.0, 0.0
		if t >= atMs {
			sp = setpointMW
			p = math.Min(setpointMW, math.Max(0, float64(t-atMs-latencyMs)/1000*rampMWPerS))
		}
		p = math.Max(0, p+noise(r, 0.15))
		tr.Append(t, map[string]float64{"bess_power_mw": r3(p), "pcs_setpoint_mw": sp, "grid_import_mw": r3(69.8 - p + noise(r, 0.2))})
	}
	return tr
}

// noLoad: BESS idle, building load on grid.
func noLoad(id string, seed uint64, horizonMs int64) *model.Trace {
	r := rand.New(rand.NewPCG(seed, 18))
	tr := model.NewTrace(id, map[string]string{"bess_power_mw": "MW", "grid_import_mw": "MW"})
	for t := int64(0); t <= horizonMs; t += 100 {
		tr.Append(t, map[string]float64{"bess_power_mw": r3(math.Abs(noise(r, 0.05))), "grid_import_mw": r3(69.7 + noise(r, 0.25))})
	}
	return tr
}

// dip: a recorded voltage dip to depthPU for durMs; the facility rides
// through on the BESS and returns its load to the grid over restoreMs.
func dip(id string, seed uint64, depthPU float64, atMs, durMs, restoreMs, horizonMs int64) *model.Trace {
	r := rand.New(rand.NewPCG(seed, 19))
	tr := model.NewTrace(id, map[string]string{"voltage_pu": "pu", "grid_import_mw": "MW", "firm_import_ref_mw": "MW", "bess_power_mw": "MW"})
	const pre = 69.8
	for t := int64(0); t <= horizonMs; t += 2 {
		v, imp, ref := 1.0+noise(r, 0.003), pre+noise(r, 0.2), pre
		switch {
		case t >= atMs && t < atMs+durMs:
			v, imp = depthPU+noise(r, 0.004), 0
		case t >= atMs+durMs && t < atMs+durMs+restoreMs:
			imp = pre * float64(t-atMs-durMs) / float64(restoreMs)
		}
		if t < atMs || t > atMs+durMs+restoreMs+1500 {
			ref = imp
		}
		tr.Append(t, map[string]float64{"voltage_pu": r3(v), "grid_import_mw": r3(imp), "firm_import_ref_mw": r3(ref), "bess_power_mw": r3(math.Max(0, pre-imp))})
	}
	return tr
}

// step: a ±10 % voltage step test; the facility stays connected.
func step(id string, seed uint64, stepPU float64, atMs, durMs, horizonMs int64) *model.Trace {
	r := rand.New(rand.NewPCG(seed, 20))
	tr := model.NewTrace(id, map[string]string{"voltage_pu": "pu", "grid_import_mw": "MW", "firm_import_ref_mw": "MW"})
	const pre = 69.6
	for t := int64(0); t <= horizonMs; t += 20 {
		v := 1.0 + noise(r, 0.002)
		if t >= atMs && t < atMs+durMs {
			v += stepPU
		}
		imp := pre + noise(r, 0.3)
		tr.Append(t, map[string]float64{"voltage_pu": r3(v), "grid_import_mw": r3(imp), "firm_import_ref_mw": pre})
	}
	return tr
}

// loadModel: IT and mechanical load response to a chiller restart, for the
// load-model record (NERC asks for the IT vs non-IT split).
func loadModel(id string, seed uint64) *model.Trace {
	r := rand.New(rand.NewPCG(seed, 21))
	tr := model.NewTrace(id, map[string]string{"it_load_mw": "MW", "mech_load_mw": "MW", "grid_import_mw": "MW"})
	for t := int64(0); t <= 120_000; t += 500 {
		it := 49.6 + noise(r, 0.3)
		mech := 19.8 + noise(r, 0.2)
		if t >= 30_000 && t < 45_000 {
			mech -= 6.5 * (1 - float64(t-30_000)/15_000)
		}
		tr.Append(t, map[string]float64{"it_load_mw": r3(it), "mech_load_mw": r3(mech), "grid_import_mw": r3(it + mech)})
	}
	return tr
}

// gamedayLateSetpoint: HIL-lab GameDay recording. The DR window closes at
// 10 s; a stale setpoint is injected at 40 s and the lab EMS build rejects
// it, so BESS power stays at zero.
func gamedayLateSetpoint(id string, seed uint64) *model.Trace {
	r := rand.New(rand.NewPCG(seed, 22))
	tr := model.NewTrace(id, map[string]string{"dr_active": "bool", "bess_power_mw": "MW", "pcs_setpoint_mw": "MW", "grid_import_mw": "MW"})
	for t := int64(0); t <= 700_000; t += 1000 {
		dr, p := 0.0, 0.0
		if t < 10_000 {
			dr, p = 1, 69.5
		}
		tr.Append(t, map[string]float64{"dr_active": dr, "bess_power_mw": r3(math.Max(0, p+noise(r, 0.05))), "pcs_setpoint_mw": p, "grid_import_mw": r3(69.6 - p + noise(r, 0.2))})
	}
	return tr
}

// ladderDrill: a HIL lab drill of the curtailment ladder. The emulated
// battery starts near its backup reserve, so when the DR signal arrives at
// 60 s it carries the building while the EMS sheds cooling over a minute and
// then caps flexible servers; grid import holds just under the 0 MW limit and
// firm IT load (35 MW) stays served. Sampled every 500 ms for 20 minutes.
func ladderDrill(id string, seed uint64) *model.Trace {
	r := rand.New(rand.NewPCG(seed, 22))
	tr := model.NewTrace(id, map[string]string{"dr_active": "bool", "grid_import_mw": "MW", "bess_power_mw": "MW", "cooling_shed_mw": "MW",
		"server_cap_mw": "MW", "it_load_served_mw": "MW", "firm_it_load_mw": "MW", "soc_percent": "%"})
	const it, mech, firm, drAt = 49.8, 20.1, 35.0, 60_000
	soc := 53.0
	for t := int64(0); t <= 1_200_000; t += 500 {
		dr, cool, caps, bess := 0.0, 0.0, 0.0, 0.0
		if t >= drAt {
			dr = 1
			s := float64(t-drAt) / 1000
			cool = math.Min(5, 5*s/60)
			if s > 60 {
				caps = math.Min(8.2, 8.2*(s-60)/10)
			}
		}
		load := it + mech - cool - caps + noise(r, 0.2)
		if dr == 1 {
			// the PCS ramps toward load plus the 1 MW margin at 12 MW/s
			bess = math.Min(load+1, 12*float64(t-drAt)/1000)
		}
		soc -= bess * 0.5 / 3600 / 300 * 100
		tr.Append(t, map[string]float64{"dr_active": dr, "grid_import_mw": r3(load - bess), "bess_power_mw": r3(bess), "cooling_shed_mw": r3(cool),
			"server_cap_mw": r3(caps), "it_load_served_mw": r3(it - caps), "firm_it_load_mw": firm, "soc_percent": r3(soc)})
	}
	return tr
}
