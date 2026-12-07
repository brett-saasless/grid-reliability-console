export const BRIEF_INTRO =
  "In this model, the console is an internal product: its users are the seven teams below, and it succeeds when they ship safe changes faster.";

export const PERSONA_JOBS: { persona: string; role: string; job: string; pain: string }[] = [
  {
    persona: "Sasha",
    role: "SRE",
    job: "keep the plant's software answering utility flexibility requests within the deadline",
    pain: "a full request cannot be tested on the real plant, and a test that breaks it is an outage",
  },
  {
    persona: "Ivo",
    role: "Infra",
    job: "run the clusters and network the control software runs on",
    pain: "a change in one zone quietly breaks a dependency in the control path",
  },
  {
    persona: "Cleo",
    role: "Controls/EE",
    job: "own the safety rules and the battery's control settings",
    pain: "settings change without the electrical evidence behind them",
  },
  {
    persona: "Sefa",
    role: "Service team",
    job: "own a service in the dispatch or telemetry path",
    pain: "learning late that a retry or timeout choice matters during a request",
  },
  {
    persona: "Carmen",
    role: "Compliance",
    job: "show which grid and safety requirements have evidence",
    pain: "evidence lives in spreadsheets and chat, not linked to what it proves",
  },
  {
    persona: "Lena",
    role: "Leadership",
    job: "decide whether a site is ready to commit to the utility",
    pain: "readiness is a feeling, not a count",
  },
  {
    persona: "Pia",
    role: "Product",
    job: "know when each building can power on and what blocks it",
    pain: "status arrives in meetings, not as a list of who owes what",
  },
];

/** Proposed targets. */
export const BRIEF_METRICS: { name: string; target: string }[] = [
  { name: "Time from a parameter change to approval", target: "under 5 working days" },
  { name: "Share of approved changes backed by validated evidence", target: "100%" },
  { name: "Supervised drills (GameDays) per site per quarter", target: "at least 1" },
];

export const ROADMAP: { item: string; status: "built" | "next" | "cut"; why: string }[] = [
  {
    item: "Unsafe conditions, simulated flexibility requests, evidence-checked approval, commissioning readiness",
    status: "built",
    why: "the loop every persona above needs first",
  },
  {
    item: "Read-only feed of recorded plant data",
    status: "next",
    why: "validation needs real traces; still no write path",
  },
  {
    item: "Write access to plant controls",
    status: "cut",
    why: "an internal tool proposes and people approve; it never moves the plant",
  },
  {
    item: "A pop-up product tour",
    status: "cut",
    why: "it hides the depth; the Start here strip keeps it one click away",
  },
  {
    item: "An SLO page for this demo",
    status: "cut",
    why: "the demo's own uptime will be handled by an uptime check, not a feature",
  },
];
