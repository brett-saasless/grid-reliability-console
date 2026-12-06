import type { Building } from "./types";

// Share of the nameplate feed each workload class draws on average.
// ai-variable is training; anything else is other.
const TRAINING_UTILIZATION_PCT = 85;
const OTHER_UTILIZATION_PCT = 60;

// Peak trimming, the same constants as Plant Desk's rules (PEAK_TRIM_SHARE,
// PEAK_TRIM_HOURS, BESS_BACKUP_RESERVE_PCT).
export const PEAK_TRIM_SHARE = 0.5;
export const PEAK_TRIM_HOURS = 4;
export const BESS_BACKUP_RESERVE_PCT = 20;

export interface PeakTrim {
  /** Firm IT the feed backs with no trimming: feed / PUE. */
  firmNoTrimMW: number;
  /** Firm IT the feed backs when the battery carries part of the non-IT load at the peak. */
  firmWithTrimMW: number;
  extraFirmMW: number;
  /** True when the battery's usable energy, not the PUE gain, caps the extra firm. */
  limitedByBattery: boolean;
}

/**
 * Peak trimming, ported from Plant Desk (pm/src/engine/peakTrim.ts) and kept
 * identical: the battery carries part of the non-IT load through the peak, so
 * the feed backs more firm IT. Trimmed PUE is 1 + (P-1)(1 - share); the extra
 * firm is capped by the battery energy above the backup reserve, spread over
 * PEAK_TRIM_HOURS, divided by P.
 */
export function peakTrim(i: { feedMW: number; pue: number; bessMWhAboveReserve: number }): PeakTrim {
  const { feedMW, pue, bessMWhAboveReserve } = i;
  if (![feedMW, pue, bessMWhAboveReserve].every(Number.isFinite) || feedMW <= 0 || pue < 1) {
    return { firmNoTrimMW: 0, firmWithTrimMW: 0, extraFirmMW: 0, limitedByBattery: false };
  }
  const trimmedPUE = 1 + (pue - 1) * (1 - PEAK_TRIM_SHARE);
  const firmNoTrimMW = feedMW / pue;
  const firmWithTrimMW = feedMW / trimmedPUE;
  const byPUE = firmWithTrimMW - firmNoTrimMW;
  const byBattery = Math.max(0, bessMWhAboveReserve / PEAK_TRIM_HOURS) / pue;
  const limitedByBattery = byBattery < byPUE;
  const extraFirmMW = Math.min(byPUE, byBattery);
  // Capped on purpose: firm-with-trim is what the battery can actually carry, not feed / trimmed PUE.
  return { firmNoTrimMW, firmWithTrimMW: firmNoTrimMW + extraFirmMW, extraFirmMW, limitedByBattery };
}

export interface BuildingMetrics {
  firmBackingPct: number;
  firmBackingTrimmedPct: number;
  nameplateUtilizationPct: number;
}

const round1 = (x: number) => Math.round(x * 10) / 10;

/**
 * Firm MW = (contracted IT − opportunistic) × (1 − flex%/100); backing is firm
 * over the building's feed (IT + mechanical). The trimmed figure adds the
 * peak-trim extra firm from the building's own battery. Null when there is no
 * agreed split or the building is a lab rig.
 */
export function buildingMetrics(b: Building): BuildingMetrics | null {
  if (b.flexLoadPercent === undefined || b.flexLoadPercent === null || b.status === "lab") return null;
  const feed = b.itLoadMW + b.mechLoadMW;
  if (!(feed > 0)) return null;
  const firm =
    ((b.contractedITMW ?? b.itLoadMW) - (b.opportunisticLoadMW ?? 0)) * (1 - b.flexLoadPercent / 100);
  const pue = b.itLoadMW > 0 ? feed / b.itLoadMW : 0;
  const extra = peakTrim({
    feedMW: feed,
    pue,
    bessMWhAboveReserve: b.bessPowerMW * b.bessDurationH * (1 - BESS_BACKUP_RESERVE_PCT / 100),
  }).extraFirmMW;
  return {
    firmBackingPct: round1((firm / feed) * 100),
    firmBackingTrimmedPct: round1(((firm + extra) / feed) * 100),
    nameplateUtilizationPct:
      b.workloadProfile === "ai-variable" ? TRAINING_UTILIZATION_PCT : OTHER_UTILIZATION_PCT,
  };
}

/** The Design of record cell: "28.6% (40.5% with peak trimming)", or "—" with no metrics. */
export function firmBackingLabel(m: BuildingMetrics | null): string {
  return m ? `${m.firmBackingPct}% (${m.firmBackingTrimmedPct}% with peak trimming)` : "—";
}
