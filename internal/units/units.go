// Package units carries physical quantities in named types so a bare float
// never crosses a boundary without its unit (domain pack Q1-EN-01).
// Unit conversion happens only here.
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

// TimeMs is a virtual-clock timestamp in milliseconds since simulation start,
// or a UTC epoch timestamp in milliseconds for stored records.
type TimeMs int64

// EnergyOver returns the energy delivered by power p held for d.
func EnergyOver(p PowerMW, d DurationMs) EnergyMWh {
	return EnergyMWh(float64(p) * float64(d) / 3_600_000.0)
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

// SecondsToMs converts seconds to milliseconds.
func SecondsToMs(s float64) DurationMs { return DurationMs(s * 1000.0) }
