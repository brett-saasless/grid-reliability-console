import { describe, expect, it } from "vitest";
import { BANNED_NAMES } from "./testing/bannedNames";
import { TRAIL, trailHref } from "./trail";

const LEAKS = /\/Users|\.go\b|\.tsx?\b|\b(?=[0-9a-f]*\d)[0-9a-f]{7,40}\b|Brett/;

describe("decision trail", () => {
  it("has the five entries in order", () => {
    expect(TRAIL.map((e) => [e.id, e.review])).toEqual([
      ["contracted-it", "client review"],
      ["peak-trim-cap", "code review"],
      ["tariff-flag", "code review"],
      ["visitor-privacy", "code review"],
      ["same-words", "code review"],
    ]);
    const [a, b, c, d, e] = TRAIL;
    expect(a?.found).toBe(
      "The design gave a tenant a 6 MW opportunistic block on a building whose 42 MW of IT was already sold, so it could not fit inside the nameplate, as the opportunistic tier requires.",
    );
    expect(a?.changed).toBe(
      "The client chose to raise that building, Larch Hollow DH3, to 50 MW of IT in both apps, rather than drop the block or let it run past nameplate.",
    );
    expect(a?.mattered).toBe(
      "The opportunistic tier only means something if it comes from real spare capacity. Bending the rule to fit the demo would have taught the wrong lesson.",
    );
    expect(a?.screen).toEqual({
      app: "plant-desk",
      path: "/tenants/pell-inference",
      label: "Pell Inference's tenant page",
    });
    expect(b?.found).toBe(
      "The extra firm capacity from peak trimming was capped by the battery's stored energy, but the planned formula had no cap.",
    );
    expect(b?.changed).toBe(
      "The cap stayed, with a test for the battery-limited case, and the console's copy of the formula matches it.",
    );
    expect(b?.mattered).toBe(
      "Without the cap, the app would promise firm capacity the battery cannot hold through the peak, and a tenant would be sold power that is not there.",
    );
    expect(b?.screen).toEqual({
      app: "plant-desk",
      path: "/",
      label: "Portfolio: extra firm capacity from peak trimming",
    });
    expect(c?.found).toBe(
      'Whether the large-load tariff connected a request sooner was decided by searching the conflict\'s message text for the word "sooner".',
    );
    expect(c?.changed).toBe("It now reads a real flag on the tariff result, and tests pin the earlier date.");
    expect(c?.mattered).toBe(
      "Rewording one message would have silently moved a customer's power-on date. Dates must come from the model, not from its wording.",
    );
    expect(c?.screen).toEqual({
      app: "plant-desk",
      path: "/prospects/lumen-ridge",
      label: "Lumen Ridge Labs: tariff line and power-on date",
    });
    expect(d?.found).toBe(
      "The assistant was told the names of prospects a visitor had typed into their own browser, though its panel promises it never sees a visitor's edits.",
    );
    expect(d?.changed).toBe(
      "It now sees only the built-in examples' names, and an id for anything a visitor created.",
    );
    expect(d?.mattered).toBe(
      "A promise in the interface is a product requirement. When the copy and the behaviour disagree, the behaviour changes.",
    );
    expect(d?.screen).toEqual({
      app: "plant-desk",
      path: "/prospects",
      label: "Prospects, with the assistant panel",
    });
    expect(e?.found).toBe(
      "A final review found three lines the plan had dropped: what a recorded request asks for compared with the console's full-request test, who decides which work waits, and the name of the cooling-water thermal storage.",
    );
    expect(e?.changed).toBe(
      "Both apps now say each line the same way, and tests in each app pin the wording.",
    );
    expect(e?.mattered).toBe(
      "Two apps about one plant must tell one story. A reader who opens both should never meet two versions of the same fact.",
    );
    expect(e?.screen).toEqual({
      app: "console",
      path: "experiments",
      label: "Experiments: the full-request line",
    });
  });

  it("holds no banned names, paths, hashes or people", () => {
    for (const e of TRAIL) {
      const text = [e.id, e.review, e.found, e.changed, e.mattered, e.screen.label, e.screen.path].join("\n");
      expect(text).not.toMatch(BANNED_NAMES);
      expect(text).not.toMatch(LEAKS);
    }
  });

  it("builds links", () => {
    const [first, , , , last] = TRAIL;
    if (!first || !last) throw new Error("missing entries");
    expect(trailHref(last, { ws: "abc", plantDeskUrl: "" })).toBe("/w/abc/experiments");
    expect(trailHref(last, { plantDeskUrl: "" })).toBe("/console");
    expect(trailHref(first, { plantDeskUrl: "https://pd.example" })).toBe(
      "https://pd.example/tenants/pell-inference",
    );
    expect(trailHref(first, { plantDeskUrl: "" })).toBeNull();
  });
});
