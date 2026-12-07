// @vitest-environment node
import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import { BRIEF_METRICS, PERSONA_JOBS, ROADMAP } from "./brief";
import { roleLabel } from "./roles";
import { BANNED_NAMES } from "./testing/bannedNames";

const seed = JSON.parse(readFileSync(new URL("../../fixtures/seed/seed.v1.json", import.meta.url), "utf8"));

describe("internal product brief", () => {
  it("has seven personas named as the seed names them", () => {
    const people = seed.state.personas as { id: string; name: string; role: keyof typeof roleLabel }[];
    expect(PERSONA_JOBS).toHaveLength(7);
    PERSONA_JOBS.forEach((p, i) => {
      const s = people[i];
      expect(s?.id).toBe(`P-${i + 1}`);
      expect(p.persona).toBe(s?.name);
      expect(p.role).toBe(s ? roleLabel[s.role] : undefined);
    });
    expect(PERSONA_JOBS[0]).toEqual({
      persona: "Sasha",
      role: "SRE",
      job: "keep the plant's software answering utility flexibility requests within the deadline",
      pain: "a full request cannot be tested on the real plant, and a test that breaks it is an outage",
    });
    expect(PERSONA_JOBS[6]?.pain).toBe("status arrives in meetings, not as a list of who owes what");
  });

  it("has the metrics and roadmap", () => {
    expect(BRIEF_METRICS).toEqual([
      { name: "Time from a parameter change to approval", target: "under 5 working days" },
      { name: "Share of approved changes backed by validated evidence", target: "100%" },
      { name: "Supervised drills (GameDays) per site per quarter", target: "at least 1" },
    ]);
    expect(ROADMAP.map((r) => r.status)).toEqual(["built", "next", "cut", "cut", "cut"]);
    expect(ROADMAP[0]?.item).toBe(
      "Unsafe conditions, simulated flexibility requests, evidence-checked approval, commissioning readiness",
    );
    expect(ROADMAP[2]).toEqual({
      item: "Write access to plant controls",
      status: "cut",
      why: "an internal tool proposes and people approve; it never moves the plant",
    });
    expect(JSON.stringify([PERSONA_JOBS, BRIEF_METRICS, ROADMAP])).not.toMatch(BANNED_NAMES);
  });
});
