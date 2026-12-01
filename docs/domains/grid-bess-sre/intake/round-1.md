# Agent-C domain intake — Round 1

> **Provenance (outside every answer fence):** every answer below was drafted by
> Claude (Opus 5.5) on 2026-11-03 from the verified research in
> the role research (kept private), plus convention sources researched the
> same day. The owner instructed: "research what the domain pack should/could
> look like and build it your self. this will be an accepted assumption".
> These are **assumed house rules for a fictional grid-interactive data-center
> SRE team**, not a real team's conventions. The brief records them under
> Assumptions. The owner reviewed this file before ingest.

---

## Block ID · Identity  (required)

#### Q1-ID-01 · Name this domain
```answer
grid-bess-sre
```

#### Q1-ID-02 · Describe it in one paragraph
```answer
Site reliability engineering for grid-interactive hyperscale data centers. Each building pairs IT load with an onsite battery energy storage system (BESS) that rides through grid disturbances and delivers demand response. The software spans Go platform services (public API gateway, auth, edge ingest) on cloud Kubernetes and on-prem Kubernetes, plus tooling that touches cyber-physical systems: BESS, inverters (PCS), PLCs and microgrid controls. It differs from ordinary web work in five ways:
- Failures can be physical: fire, equipment damage, or a load loss the grid operator sees.
- Behaviour spans timescales from milliseconds (ride-through) to hours (battery duration).
- Most early validation happens against simulators and digital twins, because sites are pre-operational.
- Grid reliability evidence (commissioning tests, ride-through records) is heading toward mandatory NERC standards.
- Some failure classes may never be injected on real hardware.
```

#### Q1-ID-03 · What is a "feature" for your team?
```answer
- Add an unsafe-control-action row for "dispatch gateway sends a setpoint after the DR window closed", with its loss scenarios, a proposed tier and a linked chaos-twin experiment.
- Add a feedback-path fault to the simulator: SoC telemetry frozen at its last value for N seconds.
- Add a multiwindow burn-rate SLO for the public API gateway, authored in CUE and exported to OpenSLO.
- Add a commissioning-evidence record type for a ±10% voltage step test, with its pass/fail assertion.
```

#### Q1-ID-04 · What does "done" mean for your team?
```answer
- Unit and integration tests pass, including failure paths, and every new hazard assertion has a test that makes it pass AND a test that makes it fail.
- Any change to the control structure, a safety rule or a simulator parameter re-runs the linked experiments, and the stale-scenario count is back to zero or each stale item is explained.
- Units appear in every identifier, field name and label that carries a physical quantity.
- A second engineer reviewed it. Anything touching tier rules, safety rules or BESS/PCS behaviour also has a controls/EE sign-off recorded.
- It runs with one command locally and in the hosted demo.
```

---

## Block ST · Stack  (required)

#### Q1-ST-01 · Engine, framework, language, versions
```answer
engine: none (Go services + React web client)
engine_version: n/a
language: Go (backend, simulator); TypeScript (frontend); CUE (specs)
language_version: Go 1.26; TypeScript 5.x; CUE 0.16
build_tool: go build; Vite for the frontend; Docker for the image
package_manager: Go modules; npm
```

#### Q1-ST-02 · Target platforms
```answer
- Hosted demo: one small Fly.io machine with a volume. That shapes us toward a single binary, embedded NATS, SQLite per workspace, and low memory.
- Local: docker run, or go run plus npm run dev on a laptop.
- Browsers: current Chrome, Firefox, Safari and Edge, desktop-first at 1280px and up.
- Design for (not deployed in this project): cloud EKS plus on-prem EKS-A, which is why services stay twelve-factor and config-driven.
```

#### Q1-ST-03 · How does your team build it?
```answer
make build   (runs: go build ./... ; npm --prefix web ci ; npm --prefix web run build ; cue vet ./specs/...)
docker build -t reliability-console .
```

#### Q1-ST-04 · How does your team run the tests?
```answer
make test   (runs: go test -race ./... ; cue vet ./specs/... ; npm --prefix web test)
make e2e    (Playwright against a locally started server with the seed workspace)
```

#### Q1-ST-05 · Directories and files your team never edits by hand
```answer
- web/dist/ and any build output
- web/node_modules/
- gen/ (code generated from CUE specs; regenerate with make gen)
- exports/openslo/ and exports/prometheus/ (generated from CUE; regenerate, never hand-edit)
- fixtures/seed/*.json is edited only through the seed generator or the in-app export, never by hand, so units and cross-references stay consistent
```

---

## Block VF · Verification  (required)

#### Q1-VF-01 · The checks your team runs before trusting a build
```answer
1. go vet, staticcheck, and go test -race on all packages.
2. cue vet on every spec: hazard assertions, SLOs and safety rules.
3. Assertion self-test. Each temporal assertion is run against a known-good trace (must pass) and a known-bad trace (must fail).
4. Safety-rule refusal tests. Promoting a thermal-runaway scenario out of simulation-only, or pointing an injector into an OT zone, must be refused with a visible reason.
5. Seed integrity. Every cross-reference resolves, every physical value has a unit, and every seed number traces to a source or a labelled parameter.
6. Simulator determinism. The same seed and the same random-sweep seed produce the same trace.
7. Frontend unit tests, then Playwright end-to-end: walk one hazard from control structure to evidence, edit a parameter, see downstream recompute, reset the workspace.
8. Accessibility scan (axe) on every main view, with zero WCAG 2.2 AA violations.
```

#### Q1-VF-02 · Targets your team holds the line on
```answer
- An edit to any entity recomputes downstream tiers, assertions, stale flags and scorecards in under 2 s for the seed workspace, on the hosted machine.
- A full re-analyse of the seed catalog (all linked simulation experiments) finishes in under 60 s.
- Simulator time is decoupled from wall time. A 4 h DR event simulates in seconds, and timestamps keep at least 1 ms resolution so 100 ms ride-through assertions are meaningful.
- First meaningful paint of the main view in under 2 s on a laptop over a normal connection.
- Hosted memory stays under 512 MB with five active workspaces.
```

#### Q1-VF-03 · Regressions that have hurt your team
```answer
- Double-scaling of Modbus values. A raw register was scaled once in the bridge and again in the UI, so MW read 100x too small. Check that scaling happens in exactly one place.
- Unit drift. kW versus MW and ms versus s mixed in one calculation. Check that every quantity crossing a boundary carries its unit in the type or the field name.
- Wall-clock time inside simulation logic, which made traces non-deterministic. Check that the simulator only reads its own clock.
- Stale feedback treated as fresh. Frozen SoC telemetry kept reporting the last value, and nothing flagged staleness. Check that every telemetry point carries a timestamp and that freshness is asserted.
- A safety rule bypassed through import. A JSON import set a thermal-runaway scenario to GameDay because import skipped validation. Check that import runs the same validation as the UI.
```

---

## Block EN · Engineer judgment  (required)

#### Q1-EN-01 · Idioms your team expects to see
```answer
- Units in names and types: SoCPercent, PowerMW, EnergyMWh, DurationMs, VoltagePU. Never a bare float for a physical quantity.
- Context propagation everywhere in Go. Every blocking call takes a context.Context with a deadline.
- Errors wrapped with %w and checked with errors.Is/As. Refusals are typed errors that carry the rule ID, so the UI can show the reason.
- One injectable clock interface. Simulator and evaluator code never call time.Now directly.
- Hazard assertions written in one shape: trigger, delay bound, response, hold duration.
- Every simulation result records the model version and its validation status: unvalidated, validated against commissioning data, or validated against a recorded disturbance.
- Faults are first-class, named and parameterised, with an explicit target path type: control or feedback.
- Table-driven tests, and property-based tests for the assertion evaluator and the scaling code.
- OpenTelemetry spans and metrics on every API handler and every simulation run, using semantic-convention names.
```

#### Q1-EN-02 · Things your team rejects in code review
```answer
- A physical quantity without a unit in its name or type.
- time.Now, time.Sleep or a global rand inside simulator, evaluator or tier-rule code.
- Scaling or unit conversion in more than one layer.
- Auto-assigning a final tier without a recorded human confirmation.
- Any code path that can address a real device, a real IP range or a real Modbus/DNP3 endpoint. The simulator is the only plant.
- Import or API paths that skip the validation the UI runs.
- Silent clamping of an out-of-range evaluator edit. Refuse it and say why.
- Real company names, real sites, real utilities or trademarks in fixtures or copy.
- Swallowed errors, panics in request handlers, and unbounded goroutines without a context.
```

#### Q1-EN-03 · Hot paths and fragile areas in your codebase
```answer
- Tier-rule engine and safety rules. Add a test first, and get a controls/EE sign-off noted in the PR. Never weaken a hard rule (thermal runaway is simulation-only; OT zones are closed to injectors) without an explicit owner decision.
- Temporal assertion evaluator. Add a test first, and include boundary cases exactly at the delay bound and the hold duration.
- Recompute and staleness propagation. Any change needs the end-to-end edit-then-recompute test.
- Workspace isolation. Ask first. A bug here leaks one evaluator's edits into another workspace.
- Seed fixtures and the seed generator. Every value must keep its source or parameter label.
```

#### Q1-EN-04 · Naming, layout, and style rules no linter enforces
```answer
- Go layout: cmd/ for binaries; internal/ for domain packages (stpa, tiers, sim, assert, slo, evidence, workspace); specs/ for CUE; fixtures/ for seed data; web/ for the frontend.
- IDs are typed and prefixed: H- hazard, UCA- unsafe control action, LS- loss scenario, EXP- experiment, AS- assertion, R- requirement. They render in monospace in the UI.
- Timestamps are stored as UTC with millisecond precision. The UI labels the zone.
- STPA vocabulary is used exactly (control action, feedback, unsafe control action, loss scenario, hazard, loss). Never "bug" or "risk" as a synonym.
- Event classes use failure / disruption / disaster, and phases use anticipation / coping / adaptation.
- User-facing copy states status in plain words, carries a unit on every number, and has a source tooltip on every seeded number.
```

#### Q1-EN-05 · Art pipeline and third-party asset integration
```answer
```

#### Q1-EN-06 · Gameplay systems, state persistence and data
```answer
- State lives per workspace in SQLite. One database file per workspace, created from the versioned seed fixtures on first open.
- Import and export use the same versioned JSON schema as the seed. CSV export exists for tables only.
- Every write goes through the domain layer, which validates, applies safety rules, and then triggers recompute. No direct table writes from handlers.
- Reset to seed replaces the workspace database atomically.
- Disturbance traces export in COMTRADE (IEEE C37.111 / IEC 60255-24) as well as JSON, matching how fault-recorder data is exchanged in power systems.
```

---

## Block AR · Architect judgment  (optional)

#### Q1-AR-01 · Structural constraints your projects design around
```answer
- Single process, single binary for the demo. API, simulator, assertion evaluator, tier-rule engine and an embedded NATS server run in one process. NATS is the internal bus between the simulated plant and the services.
- Simulated time is a first-class concept. The simulator advances a virtual clock; evaluators consume traces, never live wall-clock streams.
- Millisecond-scale protection behaviour (ride-through) is modelled as the controller's job inside the simulator. Platform services only observe it after the fact, as a real system would.
- Specs (assertions, SLOs, safety rules) are data in CUE, loaded and validated at runtime, not hard-coded.
- Workspaces are fully isolated: separate database files, no shared mutable state.
```

#### Q1-AR-02 · Decisions your team has made that are not up for reopening
```answer
- STPA is the hazard method, and CAST is the postmortem method.
- Three tiers: software chaos, GameDay, simulation-only. A rule proposes, a named human confirms.
- Thermal runaway and anything defeating BESS fire protection is simulation-only, forever (NFPA 855 / UL 9540A).
- No injector or chaos tool targets an IEC 62443 OT zone. Only the simulator stands in for the plant.
- SLOs are authored in CUE and exported to OpenSLO v1 and Prometheus multiwindow burn-rate rules.
- Fictional company, sites and utilities only.
```

---

## Block PM · Product judgment  (optional)

#### Q1-PM-01 · Who your team builds for, and what they care about
```answer
- SREs and infra engineers. They notice wrong math, missing units and broken traceability, and they never forgive a number with no source.
- Controls and electrical engineers. They notice implausible physics: impossible SoC slopes, ride-through times that ignore controller limits, protection running through Kubernetes. They never forgive a tool that could touch real equipment.
- Compliance and leadership readers. They want evidence they can hand to a grid operator, and they forgive plain visuals but not gaps in the record.
```

#### Q1-PM-02 · How your team decides what to build next
```answer
- First, the hazard with the highest severity that has no confirmed tier or no linked experiment.
- Then evidence gaps against the commissioning and ride-through checklist, ahead of mandatory NERC standards.
- Then error-budget burn on owned services.
- Evaluator and reviewer feedback outranks the team's own taste.
```

---

## Block UX · Experience judgment  (optional)

#### Q1-UX-01 · Your team's feel, input, and flow rules
```answer
- Mouse and keyboard first, with full keyboard support on tables, editors and graph views.
- Every entity is editable in place. Edits show their downstream effect immediately: which tiers, assertions, stale flags and scorecards changed.
- Refusals are explicit and explain which rule fired, the rule ID, and what would make the edit allowed.
- One path from any hazard to its evidence in at most five clicks, with breadcrumbs back up the chain.
- Destructive actions (reset workspace, delete a hazard with linked experiments) confirm with a count of what will change.
```

---

## Block UI · Visual judgment  (optional)

#### Q1-UI-01 · Your art pipeline and visual rules
```answer
- Dense, quiet, precise: Grafana-level data density without the clutter, and Linear-level calm.
- Monospace for IDs and numeric values, with units always shown.
- Tier and severity are never shown by colour alone. Pair colour with a text label or an icon shape.
- Light and dark modes, both meeting WCAG 2.2 AA contrast.
- No NOC neon, no gamification, no SCADA HMI mimicry.
- No stock imagery and no logos of real companies. A persistent "fictional data" banner on every screen.
```

---

## Block RF · References  (required)

#### Q1-RF-01 · Documentation and guides your team uses
```answer
Project research (verified, labelled) | role research (kept private) | all
Google SRE: STAMP at Google (USENIX ;login: 2024) | https://usenix.org/publications/loginonline/evolution-sre-google | architect engineer qa
Google SRE Workbook ch.5, Alerting on SLOs | https://sre.google/workbook/alerting-on-slos/ | engineer qa
van Erp et al., Chaos twin framework, Systems 2026 14 608 | https://doi.org/10.3390/systems14060608 | pm architect engineer qa
Canny (MathWorks), Simulation and Automation for STPA, MIT STAMP 2026 | https://psas.scripts.mit.edu/home/wp-content/uploads/2026/2026-03-25-1135__Leveraging_Simulation_and_Automation_for_STPA__PUB.pdf | architect engineer qa
Sandia/PNNL/APS, Grid-scale ESS hazard analysis (STPA), SAND2020-9360 | https://www.osti.gov/biblio/1662020 | architect qa
NERC Level 2 large-load alert aggregated report | https://www.nerc.com/globalassets/programs/bpsa/alerts/2025/aggregated-report-level-2-large-load-interconnection-study-commissioning-and-operations.pdf | pm architect qa
SolVRT, ride-through controller synthesis (arXiv 2608.07289) | https://arxiv.org/abs/2608.07289 | architect engineer
Grid-forming data-center UPS (arXiv 2512.16497) | https://arxiv.org/abs/2512.16497 | engineer qa
Data-center load-reduction attribution (arXiv 2610.38216) | https://arxiv.org/abs/2610.38216 | architect engineer
OpenSLO specification | https://github.com/OpenSLO/OpenSLO | engineer
Go 1.26 release notes | https://go.dev/doc/go1.26 | engineer
CUE documentation | https://cuelang.org/docs/ | engineer
SunSpec Modbus IEEE 1547-2018 profile guide (scale factors) | https://sunspec.org/wp-content/uploads/2025/01/SunSpec-Modbus-IEEE-1547-2018-Profile-Specification-and-Implementation-Guide-v1.1-1.pdf | engineer qa
COMTRADE (IEEE C37.111 / IEC 60255-24) overview | https://en.wikipedia.org/wiki/Comtrade | engineer
WCAG 2.2 | https://www.w3.org/TR/WCAG22/ | ux ui qa
```

#### Q1-RF-02 · Repositories to learn your conventions from
```answer
```

---

## Block SP · Specialists you wish you had  (optional)

#### Q1-SP-01 · Reviewers
```answer
safety-rules-reviewer | tier-rule and hard-safety-rule changes, refusal paths, import validation | after engineer, before qa
physics-plausibility-reviewer | seed and simulator values: units, SoC slopes, ride-through timescales, BESS sizing labelled as parameter | after engineer
units-reviewer | unit names in types and fields, single-place scaling, kW/MW and ms/s mixing | after engineer
```

---

## Block NG · Non-goals and boundaries  (required)

#### Q1-NG-01 · What Agent-C must not touch
```answer
- docs/research/ : verified research; change only with an owner-approved research pass
- docs/domains/ : this pack; change only through a reviewed ingest
- fixtures/seed/ : edit only through the seed generator or in-app export
- Any real device, IP range, Modbus/DNP3/IEC 61850 endpoint, utility system or cloud account other than the demo's own Fly.io app
- Any real company, site, utility name or trademark
```

#### Q1-NG-02 · Work your team does not want automated
```answer
- Final tier confirmation on a scenario. A named human always confirms.
- Weakening or removing a hard safety rule.
- Promoting a simulation insight to a real design change when the model is unvalidated.
- Claims about real-world compliance status. The app shows evidence and its own coverage, never "compliant".
```
