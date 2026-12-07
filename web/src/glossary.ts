export type GlossaryEntry = { id: string; plain: string; term: string; definition: string };

/** Console terms: a plain label for first screens, the real term in the tooltip and here. */
export const GLOSSARY: GlossaryEntry[] = [
  {
    id: "stpa",
    plain: "hazard analysis",
    term: "STPA",
    definition:
      "System-Theoretic Process Analysis, a safety method. It starts from what could go wrong at the system level, maps who controls what, and asks how each control action could be unsafe. In this model, it is how the console decides what to test.",
  },
  {
    id: "hazard",
    plain: "unsafe condition",
    term: "hazard",
    definition:
      "A system state that, with the worst plausible surroundings, leads to a loss such as an outage or damaged equipment. In this model, each hazard needs an assertion that stays true on the current design.",
  },
  {
    id: "uca",
    plain: "unsafe action",
    term: "UCA (unsafe control action)",
    definition:
      "A control action that is unsafe in some context: given too early, too late, not at all, or for too long. Each one is traced to the hazards it can cause.",
  },
  {
    id: "ls",
    plain: "failure scenario",
    term: "LS (loss scenario)",
    definition:
      "A concrete story of how an unsafe action could happen and lead to a loss. Each failure scenario gets a test type and, where it can be run, an experiment.",
  },
  {
    id: "tier",
    plain: "test type",
    term: "tier: software chaos, GameDay or simulation-only",
    definition:
      "How a failure scenario may be tested. Software chaos injects faults into software, a supervised drill rehearses a procedure with people, and simulation-only runs only in the simulated plant because it is unsafe to try for real. A person signs off each tier.",
  },
  {
    id: "gameday",
    plain: "supervised drill",
    term: "GameDay",
    definition:
      "A planned exercise in which a team practises a failure with named people watching, and the result is recorded as evidence.",
  },
  {
    id: "fidelity-gate",
    plain: "evidence check",
    term: "fidelity gate (promotion gate)",
    definition:
      "The check that a simulated result may become a design change only if the model behind it reproduced recorded real behaviour within tolerance. No change without evidence.",
  },
  {
    id: "design-of-record",
    plain: "approved design",
    term: "design of record",
    definition:
      "The versioned baseline of the plant design that the team has approved. Each version lists the model it used and the recorded test that model was checked against.",
  },
  {
    id: "twin",
    plain: "simulated plant",
    term: "digital twin",
    definition:
      "A software model of the plant used to run experiments safely. In this model, it is the only place the unsafe scenarios are run.",
  },
  {
    id: "soc",
    plain: "battery charge",
    term: "SoC (state of charge)",
    definition:
      "How full the battery is, as a percentage. In this model, the battery is the backup power source, so its charge reading matters during a utility flexibility request.",
  },
  {
    id: "signoff",
    plain: "who signs off",
    term: "sign-off roles",
    definition:
      "The kinds of internal user who must confirm a step before it counts. In this model, only controls/EE confirms a change that touches the plant; others confirm tests or read the evidence. Roles demonstrate who would sign; they are not access control.",
  },
];
