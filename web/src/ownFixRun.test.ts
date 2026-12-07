import { describe, expect, it } from "vitest";
import { ownFixNote } from "./ownFixRun";

const run = (modelVersion: number) => ({ modelVersion });

describe("a promoted experiment re-run with its own fix", () => {
  it("says the fault run includes the experiment's own design change and where the confirming run was", () => {
    expect(ownFixNote({ stage: "promoted", promotedVersion: 2, result: run(2) })).toBe(
      "This fault run is on v2, which already includes this experiment's own design change, so it shows that change holding. The run that bore out the hypothesis was on v1: the blast radius below gives its result.",
    );
  });

  it("says nothing when the fault run predates the promotion or nothing was promoted", () => {
    expect(ownFixNote({ stage: "promoted", promotedVersion: 2, result: run(1) })).toBeNull();
    expect(ownFixNote({ stage: "ran", result: run(2) })).toBeNull();
    expect(ownFixNote({ stage: "promoted", promotedVersion: 2 })).toBeNull();
  });
});
