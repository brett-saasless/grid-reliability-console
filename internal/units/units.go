// Package units gives the simulator's physical quantities named types, so
// mixing up MW, MWh and percent inside the twin is a compile error. Stored
// entities and traces still use float64 fields whose names carry the unit.
package units

// PowerMW is active power in megawatts. Positive BESS power is discharge.
type PowerMW float64

// EnergyMWh is energy in megawatt-hours.
type EnergyMWh float64

// SoCPercent is battery state of charge, 0–100 %.
type SoCPercent float64

// VoltagePU is voltage in per-unit of nominal.
type VoltagePU float64

// TempC is a temperature in degrees Celsius.
type TempC float64

// DurationMs is a duration in milliseconds of virtual or wall time.
type DurationMs int64

// EnergyOver returns the energy delivered by power p held for d.
func EnergyOver(p PowerMW, d DurationMs) EnergyMWh {
	const msPerHour = 3_600_000.0
	return EnergyMWh(float64(p) * float64(d) / msPerHour)
}

// SoCDelta returns the SoC change caused by removing e from a battery of capacity c.
func SoCDelta(e EnergyMWh, c EnergyMWh) SoCPercent {
	if c <= 0 {
		return 0
	}
	return SoCPercent(float64(e) / float64(c) * 100.0)
}

// Capacity returns the usable energy of a battery rated p for h hours.
func Capacity(p PowerMW, hours float64) EnergyMWh {
	return EnergyMWh(float64(p) * hours)
}
