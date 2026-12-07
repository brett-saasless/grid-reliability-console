export type TrailEntry = {
  id: string;
  review: "PM review" | "client review" | "code review";
  found: string;
  changed: string;
  mattered: string;
  screen: { app: "console" | "plant-desk"; path: string; label: string };
};

/** What the reviews changed, newest lesson last. The trail page shows them all. */
export const TRAIL: TrailEntry[] = [
  {
    id: "contracted-it",
    review: "client review",
    found:
      "The design gave a tenant a 6 MW opportunistic block on a building whose 42 MW of IT was already sold, so it could not fit inside the nameplate, as the opportunistic tier requires.",
    changed:
      "The client chose to raise that building, Larch Hollow DH3, to 50 MW of IT in both apps, rather than drop the block or let it run past nameplate.",
    mattered:
      "The opportunistic tier only means something if it comes from real spare capacity. Bending the rule to fit the demo would have taught the wrong lesson.",
    screen: { app: "plant-desk", path: "/tenants/pell-inference", label: "Pell Inference's tenant page" },
  },
  {
    id: "peak-trim-cap",
    review: "code review",
    found:
      "The extra firm capacity from peak trimming was capped by the battery's stored energy, but the planned formula had no cap.",
    changed:
      "The cap stayed, with a test for the battery-limited case, and the console's copy of the formula matches it.",
    mattered:
      "Without the cap, the app would promise firm capacity the battery cannot hold through the peak, and a tenant would be sold power that is not there.",
    screen: { app: "plant-desk", path: "/", label: "Portfolio: extra firm capacity from peak trimming" },
  },
  {
    id: "tariff-flag",
    review: "code review",
    found:
      'Whether the large-load tariff connected a request sooner was decided by searching the conflict\'s message text for the word "sooner".',
    changed: "It now reads a real flag on the tariff result, and tests pin the earlier date.",
    mattered:
      "Rewording one message would have silently moved a customer's power-on date. Dates must come from the model, not from its wording.",
    screen: {
      app: "plant-desk",
      path: "/prospects/lumen-ridge",
      label: "Lumen Ridge Labs: tariff line and power-on date",
    },
  },
  {
    id: "visitor-privacy",
    review: "code review",
    found:
      "The assistant was told the names of prospects a visitor had typed into their own browser, though its panel promises it never sees a visitor's edits.",
    changed: "It now sees only the built-in examples' names, and an id for anything a visitor created.",
    mattered:
      "A promise in the interface is a product requirement. When the copy and the behaviour disagree, the behaviour changes.",
    screen: { app: "plant-desk", path: "/prospects", label: "Prospects, with the assistant panel" },
  },
  {
    id: "same-words",
    review: "code review",
    found:
      "A final review found three lines the plan had dropped: what a recorded request asks for compared with the console's full-request test, who decides which work waits, and the name of the cooling-water thermal storage.",
    changed: "Both apps now say each line the same way, and tests in each app pin the wording.",
    mattered:
      "Two apps about one plant must tell one story. A reader who opens both should never meet two versions of the same fact.",
    screen: { app: "console", path: "experiments", label: "Experiments: the full-request line" },
  },
];

/** Where an entry's screen lives, or null when Plant Desk is not deployed yet. */
export function trailHref(e: TrailEntry, o: { ws?: string; plantDeskUrl: string }): string | null {
  if (e.screen.app === "console") return o.ws ? `/w/${o.ws}/${e.screen.path}` : "/console";
  return o.plantDeskUrl ? `${o.plantDeskUrl}${e.screen.path}` : null;
}
