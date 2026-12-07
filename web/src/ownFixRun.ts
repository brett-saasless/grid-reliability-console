import type { Experiment } from "./types";

/**
 * Re-analyse re-runs every fault run on the head version. For an experiment
 * whose own design change was promoted, that head already includes the fix,
 * so the fault run shows the fix holding rather than the failure the
 * hypothesis predicts. This note says so, so the passing run is not read as
 * the hypothesis failing.
 */
export function ownFixNote(
  e: Pick<Experiment, "stage" | "promotedVersion"> & {
    result?: Pick<NonNullable<Experiment["result"]>, "modelVersion">;
  },
): string | null {
  if (
    e.stage !== "promoted" ||
    !e.promotedVersion ||
    !e.result ||
    e.result.modelVersion < e.promotedVersion
  ) {
    return null;
  }
  return (
    `This fault run is on v${e.result.modelVersion}, which already includes this experiment's own design change, ` +
    `so it shows that change holding. The run that bore out the hypothesis was on v${e.promotedVersion - 1}: ` +
    "the blast radius below gives its result."
  );
}
