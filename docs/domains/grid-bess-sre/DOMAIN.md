# grid-bess-sre

## Non-goals
### Current
<!-- Q1-NG-01 · round 1 -->
- docs/research/ : verified research; change only with an owner-approved research pass
- docs/domains/ : this pack; change only through a reviewed ingest
- fixtures/seed/ : edit only through the seed generator or in-app export
- Any real device, IP range, Modbus/DNP3/IEC 61850 endpoint, utility system or cloud account other than the demo's own Cloud Run service
- Any real company, site, utility name or trademark
<!-- Q1-NG-02 · round 1 -->
- Final tier confirmation on a scenario. A named human always confirms.
- Weakening or removing a hard safety rule.
- Promoting a simulation insight to a real design change when the model is unvalidated.
- Claims about real-world compliance status. The app shows evidence and its own coverage, never "compliant".
### Rounds
#### Round 1 · 2026-11-03 · reviewed by Brett Evans
<!-- Q1-NG-01 -->
- docs/research/ : verified research; change only with an owner-approved research pass
- docs/domains/ : this pack; change only through a reviewed ingest
- fixtures/seed/ : edit only through the seed generator or in-app export
- Any real device, IP range, Modbus/DNP3/IEC 61850 endpoint, utility system or cloud account other than the demo's own Cloud Run service
- Any real company, site, utility name or trademark
<!-- Q1-NG-02 -->
- Final tier confirmation on a scenario. A named human always confirms.
- Weakening or removing a hard safety rule.
- Promoting a simulation insight to a real design change when the model is unvalidated.
- Claims about real-world compliance status. The app shows evidence and its own coverage, never "compliant".

## pm
### Current
<!-- Q1-ID-03 · round 1 -->
- Add an unsafe-control-action row for "dispatch gateway sends a setpoint after the request window closed", with its loss scenarios, a proposed tier and a linked chaos-twin experiment.
- Add a feedback-path fault to the simulator: SoC telemetry frozen at its last value for N seconds.
- Add a multiwindow burn-rate SLO for the public API gateway, authored in CUE and exported to OpenSLO.
- Add a commissioning-evidence record type for a ±10% voltage step test, with its pass/fail assertion.
<!-- Q1-PM-01 · round 1 -->
- SREs and infra engineers. They notice wrong math, missing units and broken traceability, and they never forgive a number with no source.
- Controls and electrical engineers. They notice implausible physics: impossible SoC slopes, ride-through times that ignore controller limits, protection running through Kubernetes. They never forgive a tool that could touch real equipment.
- Compliance and leadership readers. They want evidence they can hand to a grid operator, and they forgive plain visuals but not gaps in the record.
<!-- Q1-PM-02 · round 1 -->
- First, the hazard with the highest severity that has no confirmed tier or no linked experiment.
- Then evidence gaps against the commissioning and ride-through checklist, ahead of mandatory NERC standards.
- Then error-budget burn on owned services.
- Evaluator and reviewer feedback outranks the team's own taste.
### Rounds
#### Round 1 · 2026-11-03 · reviewed by Brett Evans
<!-- Q1-ID-03 -->
- Add an unsafe-control-action row for "dispatch gateway sends a setpoint after the request window closed", with its loss scenarios, a proposed tier and a linked chaos-twin experiment.
- Add a feedback-path fault to the simulator: SoC telemetry frozen at its last value for N seconds.
- Add a multiwindow burn-rate SLO for the public API gateway, authored in CUE and exported to OpenSLO.
- Add a commissioning-evidence record type for a ±10% voltage step test, with its pass/fail assertion.
<!-- Q1-PM-01 -->
- SREs and infra engineers. They notice wrong math, missing units and broken traceability, and they never forgive a number with no source.
- Controls and electrical engineers. They notice implausible physics: impossible SoC slopes, ride-through times that ignore controller limits, protection running through Kubernetes. They never forgive a tool that could touch real equipment.
- Compliance and leadership readers. They want evidence they can hand to a grid operator, and they forgive plain visuals but not gaps in the record.
<!-- Q1-PM-02 -->
- First, the hazard with the highest severity that has no confirmed tier or no linked experiment.
- Then evidence gaps against the commissioning and ride-through checklist, ahead of mandatory NERC standards.
- Then error-budget burn on owned services.
- Evaluator and reviewer feedback outranks the team's own taste.

## ux
### Current
<!-- Q1-UX-01 · round 1 -->
- Mouse and keyboard first, with full keyboard support on tables, editors and graph views.
- Every entity is editable in place. Edits show their downstream effect immediately: which tiers, assertions, stale flags and scorecards changed.
- Refusals are explicit and explain which rule fired, the rule ID, and what would make the edit allowed.
- One path from any hazard to its evidence in at most five clicks, with breadcrumbs back up the chain.
- Destructive actions (reset workspace, delete a hazard with linked experiments) confirm with a count of what will change.
### Rounds
#### Round 1 · 2026-11-03 · reviewed by Brett Evans
<!-- Q1-UX-01 -->
- Mouse and keyboard first, with full keyboard support on tables, editors and graph views.
- Every entity is editable in place. Edits show their downstream effect immediately: which tiers, assertions, stale flags and scorecards changed.
- Refusals are explicit and explain which rule fired, the rule ID, and what would make the edit allowed.
- One path from any hazard to its evidence in at most five clicks, with breadcrumbs back up the chain.
- Destructive actions (reset workspace, delete a hazard with linked experiments) confirm with a count of what will change.

## ui
### Current
<!-- Q1-UI-01 · round 1 -->
- Dense, quiet, precise: Grafana-level data density without the clutter, and Linear-level calm.
- Monospace for IDs and numeric values, with units always shown.
- Tier and severity are never shown by colour alone. Pair colour with a text label or an icon shape.
- Light and dark modes, both meeting WCAG 2.2 AA contrast.
- No NOC neon, no gamification, no SCADA HMI mimicry.
- No stock imagery and no logos of real companies. A persistent "fictional data" banner on every screen.
### Rounds
#### Round 1 · 2026-11-03 · reviewed by Brett Evans
<!-- Q1-UI-01 -->
- Dense, quiet, precise: Grafana-level data density without the clutter, and Linear-level calm.
- Monospace for IDs and numeric values, with units always shown.
- Tier and severity are never shown by colour alone. Pair colour with a text label or an icon shape.
- Light and dark modes, both meeting WCAG 2.2 AA contrast.
- No NOC neon, no gamification, no SCADA HMI mimicry.
- No stock imagery and no logos of real companies. A persistent "fictional data" banner on every screen.

## architect
### Current
<!-- Q1-ST-02 · round 1 -->
- Hosted demo: one small Google Cloud Run instance with no disk. That shapes us toward a single binary, embedded NATS, SQLite per workspace, and low memory.
- Local: docker run, or go run plus npm run dev on a laptop.
- Browsers: current Chrome, Firefox, Safari and Edge, desktop-first at 1280px and up.
- Design for (not deployed in this project): cloud EKS plus on-prem EKS-A, which is why services stay twelve-factor and config-driven.
<!-- Q1-AR-01 · round 1 -->
- Single process, single binary for the demo. API, simulator, assertion evaluator, tier-rule engine and an embedded NATS server run in one process. NATS is the internal bus between the simulated plant and the services.
- Simulated time is a first-class concept. The simulator advances a virtual clock; evaluators consume traces, never live wall-clock streams.
- Millisecond-scale protection behaviour (ride-through) is modelled as the controller's job inside the simulator. Platform services only observe it after the fact, as a real system would.
- Specs (assertions, SLOs, safety rules) are data in CUE, loaded and validated at runtime, not hard-coded.
- Workspaces are fully isolated: separate database files, no shared mutable state.
<!-- Q1-AR-02 · round 1 -->
- STPA is the hazard method, and CAST is the postmortem method.
- Three tiers: software chaos, GameDay, simulation-only. A rule proposes, a named human confirms.
- Thermal runaway and anything defeating BESS fire protection is simulation-only, forever (NFPA 855 / UL 9540A).
- No injector or chaos tool targets an IEC 62443 OT zone. Only the simulator stands in for the plant.
- SLOs are authored in CUE and exported to OpenSLO v1 and Prometheus multiwindow burn-rate rules.
- Fictional company, sites and utilities only.
### Rounds
#### Round 1 · 2026-11-03 · reviewed by Brett Evans
<!-- Q1-ST-02 -->
- Hosted demo: one small Google Cloud Run instance with no disk. That shapes us toward a single binary, embedded NATS, SQLite per workspace, and low memory.
- Local: docker run, or go run plus npm run dev on a laptop.
- Browsers: current Chrome, Firefox, Safari and Edge, desktop-first at 1280px and up.
- Design for (not deployed in this project): cloud EKS plus on-prem EKS-A, which is why services stay twelve-factor and config-driven.
<!-- Q1-AR-01 -->
- Single process, single binary for the demo. API, simulator, assertion evaluator, tier-rule engine and an embedded NATS server run in one process. NATS is the internal bus between the simulated plant and the services.
- Simulated time is a first-class concept. The simulator advances a virtual clock; evaluators consume traces, never live wall-clock streams.
- Millisecond-scale protection behaviour (ride-through) is modelled as the controller's job inside the simulator. Platform services only observe it after the fact, as a real system would.
- Specs (assertions, SLOs, safety rules) are data in CUE, loaded and validated at runtime, not hard-coded.
- Workspaces are fully isolated: separate database files, no shared mutable state.
<!-- Q1-AR-02 -->
- STPA is the hazard method, and CAST is the postmortem method.
- Three tiers: software chaos, GameDay, simulation-only. A rule proposes, a named human confirms.
- Thermal runaway and anything defeating BESS fire protection is simulation-only, forever (NFPA 855 / UL 9540A).
- No injector or chaos tool targets an IEC 62443 OT zone. Only the simulator stands in for the plant.
- SLOs are authored in CUE and exported to OpenSLO v1 and Prometheus multiwindow burn-rate rules.
- Fictional company, sites and utilities only.

## engineer
### Current
<!-- Q1-ID-04 · round 1 -->
- Unit and integration tests pass, including failure paths, and every new hazard assertion has a test that makes it pass AND a test that makes it fail.
- Any change to the control structure, a safety rule or a simulator parameter re-runs the linked experiments, and the stale-scenario count is back to zero or each stale item is explained.
- Units appear in every identifier, field name and label that carries a physical quantity.
- A second engineer reviewed it. Anything touching tier rules, safety rules or BESS/PCS behaviour also has a controls/EE sign-off recorded.
- It runs with one command locally and in the hosted demo.
<!-- Q1-ST-05 · round 1 -->
- web/dist/ and any build output
- web/node_modules/
- gen/ (code generated from CUE specs; regenerate with make gen)
- exports/openslo/ and exports/prometheus/ (generated from CUE; regenerate, never hand-edit)
- fixtures/seed/*.json is edited only through the seed generator or the in-app export, never by hand, so units and cross-references stay consistent
<!-- Q1-EN-01 · round 1 -->
- Units in names and types: SoCPercent, PowerMW, EnergyMWh, DurationMs, VoltagePU. Never a bare float for a physical quantity.
- Context propagation everywhere in Go. Every blocking call takes a context.Context with a deadline.
- Errors wrapped with %w and checked with errors.Is/As. Refusals are typed errors that carry the rule ID, so the UI can show the reason.
- One injectable clock interface. Simulator and evaluator code never call time.Now directly.
- Hazard assertions written in one shape: trigger, delay bound, response, hold duration.
- Every simulation result records the model version and its validation status: unvalidated, validated against commissioning data, or validated against a recorded disturbance.
- Faults are first-class, named and parameterised, with an explicit target path type: control or feedback.
- Table-driven tests, and property-based tests for the assertion evaluator and the scaling code.
- OpenTelemetry spans and metrics on every API handler and every simulation run, using semantic-convention names.
<!-- Q1-EN-02 · round 1 -->
- A physical quantity without a unit in its name or type.
- time.Now, time.Sleep or a global rand inside simulator, evaluator or tier-rule code.
- Scaling or unit conversion in more than one layer.
- Auto-assigning a final tier without a recorded human confirmation.
- Any code path that can address a real device, a real IP range or a real Modbus/DNP3 endpoint. The simulator is the only plant.
- Import or API paths that skip the validation the UI runs.
- Silent clamping of an out-of-range evaluator edit. Refuse it and say why.
- Real company names, real sites, real utilities or trademarks in fixtures or copy.
- Swallowed errors, panics in request handlers, and unbounded goroutines without a context.
<!-- Q1-EN-03 · round 1 -->
- Tier-rule engine and safety rules. Add a test first, and get a controls/EE sign-off noted in the PR. Never weaken a hard rule (thermal runaway is simulation-only; OT zones are closed to injectors) without an explicit owner decision.
- Temporal assertion evaluator. Add a test first, and include boundary cases exactly at the delay bound and the hold duration.
- Recompute and staleness propagation. Any change needs the end-to-end edit-then-recompute test.
- Workspace isolation. Ask first. A bug here leaks one evaluator's edits into another workspace.
- Seed fixtures and the seed generator. Every value must keep its source or parameter label.
<!-- Q1-EN-04 · round 1 -->
- Go layout: cmd/ for binaries; internal/ for domain packages (stpa, tiers, sim, assert, slo, evidence, workspace); specs/ for CUE; fixtures/ for seed data; web/ for the frontend.
- IDs are typed and prefixed: H- hazard, UCA- unsafe control action, LS- loss scenario, EXP- experiment, AS- assertion, R- requirement. They render in monospace in the UI.
- Timestamps are stored as UTC with millisecond precision. The UI labels the zone.
- STPA vocabulary is used exactly (control action, feedback, unsafe control action, loss scenario, hazard, loss). Never "bug" or "risk" as a synonym.
- Event classes use failure / disruption / disaster, and phases use anticipation / coping / adaptation.
- User-facing copy states status in plain words, carries a unit on every number, and has a source tooltip on every seeded number.
<!-- Q1-EN-06 · round 1 -->
- State lives per workspace in SQLite. One database file per workspace, created from the versioned seed fixtures on first open.
- Import and export use the same versioned JSON schema as the seed. CSV export exists for tables only.
- Every write goes through the domain layer, which validates, applies safety rules, and then triggers recompute. No direct table writes from handlers.
- Reset to seed replaces the workspace database atomically.
- Disturbance traces export in COMTRADE (IEEE C37.111 / IEC 60255-24) as well as JSON, matching how fault-recorder data is exchanged in power systems.
### Rounds
#### Round 1 · 2026-11-03 · reviewed by Brett Evans
<!-- Q1-ID-04 -->
- Unit and integration tests pass, including failure paths, and every new hazard assertion has a test that makes it pass AND a test that makes it fail.
- Any change to the control structure, a safety rule or a simulator parameter re-runs the linked experiments, and the stale-scenario count is back to zero or each stale item is explained.
- Units appear in every identifier, field name and label that carries a physical quantity.
- A second engineer reviewed it. Anything touching tier rules, safety rules or BESS/PCS behaviour also has a controls/EE sign-off recorded.
- It runs with one command locally and in the hosted demo.
<!-- Q1-ST-05 -->
- web/dist/ and any build output
- web/node_modules/
- gen/ (code generated from CUE specs; regenerate with make gen)
- exports/openslo/ and exports/prometheus/ (generated from CUE; regenerate, never hand-edit)
- fixtures/seed/*.json is edited only through the seed generator or the in-app export, never by hand, so units and cross-references stay consistent
<!-- Q1-EN-01 -->
- Units in names and types: SoCPercent, PowerMW, EnergyMWh, DurationMs, VoltagePU. Never a bare float for a physical quantity.
- Context propagation everywhere in Go. Every blocking call takes a context.Context with a deadline.
- Errors wrapped with %w and checked with errors.Is/As. Refusals are typed errors that carry the rule ID, so the UI can show the reason.
- One injectable clock interface. Simulator and evaluator code never call time.Now directly.
- Hazard assertions written in one shape: trigger, delay bound, response, hold duration.
- Every simulation result records the model version and its validation status: unvalidated, validated against commissioning data, or validated against a recorded disturbance.
- Faults are first-class, named and parameterised, with an explicit target path type: control or feedback.
- Table-driven tests, and property-based tests for the assertion evaluator and the scaling code.
- OpenTelemetry spans and metrics on every API handler and every simulation run, using semantic-convention names.
<!-- Q1-EN-02 -->
- A physical quantity without a unit in its name or type.
- time.Now, time.Sleep or a global rand inside simulator, evaluator or tier-rule code.
- Scaling or unit conversion in more than one layer.
- Auto-assigning a final tier without a recorded human confirmation.
- Any code path that can address a real device, a real IP range or a real Modbus/DNP3 endpoint. The simulator is the only plant.
- Import or API paths that skip the validation the UI runs.
- Silent clamping of an out-of-range evaluator edit. Refuse it and say why.
- Real company names, real sites, real utilities or trademarks in fixtures or copy.
- Swallowed errors, panics in request handlers, and unbounded goroutines without a context.
<!-- Q1-EN-03 -->
- Tier-rule engine and safety rules. Add a test first, and get a controls/EE sign-off noted in the PR. Never weaken a hard rule (thermal runaway is simulation-only; OT zones are closed to injectors) without an explicit owner decision.
- Temporal assertion evaluator. Add a test first, and include boundary cases exactly at the delay bound and the hold duration.
- Recompute and staleness propagation. Any change needs the end-to-end edit-then-recompute test.
- Workspace isolation. Ask first. A bug here leaks one evaluator's edits into another workspace.
- Seed fixtures and the seed generator. Every value must keep its source or parameter label.
<!-- Q1-EN-04 -->
- Go layout: cmd/ for binaries; internal/ for domain packages (stpa, tiers, sim, assert, slo, evidence, workspace); specs/ for CUE; fixtures/ for seed data; web/ for the frontend.
- IDs are typed and prefixed: H- hazard, UCA- unsafe control action, LS- loss scenario, EXP- experiment, AS- assertion, R- requirement. They render in monospace in the UI.
- Timestamps are stored as UTC with millisecond precision. The UI labels the zone.
- STPA vocabulary is used exactly (control action, feedback, unsafe control action, loss scenario, hazard, loss). Never "bug" or "risk" as a synonym.
- Event classes use failure / disruption / disaster, and phases use anticipation / coping / adaptation.
- User-facing copy states status in plain words, carries a unit on every number, and has a source tooltip on every seeded number.
<!-- Q1-EN-06 -->
- State lives per workspace in SQLite. One database file per workspace, created from the versioned seed fixtures on first open.
- Import and export use the same versioned JSON schema as the seed. CSV export exists for tables only.
- Every write goes through the domain layer, which validates, applies safety rules, and then triggers recompute. No direct table writes from handlers.
- Reset to seed replaces the workspace database atomically.
- Disturbance traces export in COMTRADE (IEEE C37.111 / IEC 60255-24) as well as JSON, matching how fault-recorder data is exchanged in power systems.

## qa
### Current
<!-- Q1-ID-04 · round 1 -->
- Unit and integration tests pass, including failure paths, and every new hazard assertion has a test that makes it pass AND a test that makes it fail.
- Any change to the control structure, a safety rule or a simulator parameter re-runs the linked experiments, and the stale-scenario count is back to zero or each stale item is explained.
- Units appear in every identifier, field name and label that carries a physical quantity.
- A second engineer reviewed it. Anything touching tier rules, safety rules or BESS/PCS behaviour also has a controls/EE sign-off recorded.
- It runs with one command locally and in the hosted demo.
<!-- Q1-VF-01 · round 1 -->
1. go vet, staticcheck, and go test -race on all packages.
2. cue vet on every spec: hazard assertions, SLOs and safety rules.
3. Assertion self-test. Each temporal assertion is run against a known-good trace (must pass) and a known-bad trace (must fail).
4. Safety-rule refusal tests. Promoting a thermal-runaway scenario out of simulation-only, or pointing an injector into an OT zone, must be refused with a visible reason.
5. Seed integrity. Every cross-reference resolves, every physical value has a unit, and every seed number traces to a source or a labelled parameter.
6. Simulator determinism. The same seed and the same random-sweep seed produce the same trace.
7. Frontend unit tests, then Playwright end-to-end: walk one hazard from control structure to evidence, edit a parameter, see downstream recompute, reset the workspace.
8. Accessibility scan (axe) on every main view, with zero WCAG 2.2 AA violations.
<!-- Q1-VF-02 · round 1 -->
- An edit to any entity recomputes downstream tiers, assertions, stale flags and scorecards in under 2 s for the seed workspace, on the hosted machine.
- A full re-analyse of the seed catalog (all linked simulation experiments) finishes in under 60 s.
- Simulator time is decoupled from wall time. A 4 h flexibility request simulates in seconds, and timestamps keep at least 1 ms resolution so 100 ms ride-through assertions are meaningful.
- First meaningful paint of the main view in under 2 s on a laptop over a normal connection.
- Hosted memory stays under 512 MB with five active workspaces.
<!-- Q1-VF-03 · round 1 -->
- Double-scaling of Modbus values. A raw register was scaled once in the bridge and again in the UI, so MW read 100x too small. Check that scaling happens in exactly one place.
- Unit drift. kW versus MW and ms versus s mixed in one calculation. Check that every quantity crossing a boundary carries its unit in the type or the field name.
- Wall-clock time inside simulation logic, which made traces non-deterministic. Check that the simulator only reads its own clock.
- Stale feedback treated as fresh. Frozen SoC telemetry kept reporting the last value, and nothing flagged staleness. Check that every telemetry point carries a timestamp and that freshness is asserted.
- A safety rule bypassed through import. A JSON import set a thermal-runaway scenario to GameDay because import skipped validation. Check that import runs the same validation as the UI.
### Rounds
#### Round 1 · 2026-11-03 · reviewed by Brett Evans
<!-- Q1-ID-04 -->
- Unit and integration tests pass, including failure paths, and every new hazard assertion has a test that makes it pass AND a test that makes it fail.
- Any change to the control structure, a safety rule or a simulator parameter re-runs the linked experiments, and the stale-scenario count is back to zero or each stale item is explained.
- Units appear in every identifier, field name and label that carries a physical quantity.
- A second engineer reviewed it. Anything touching tier rules, safety rules or BESS/PCS behaviour also has a controls/EE sign-off recorded.
- It runs with one command locally and in the hosted demo.
<!-- Q1-VF-01 -->
1. go vet, staticcheck, and go test -race on all packages.
2. cue vet on every spec: hazard assertions, SLOs and safety rules.
3. Assertion self-test. Each temporal assertion is run against a known-good trace (must pass) and a known-bad trace (must fail).
4. Safety-rule refusal tests. Promoting a thermal-runaway scenario out of simulation-only, or pointing an injector into an OT zone, must be refused with a visible reason.
5. Seed integrity. Every cross-reference resolves, every physical value has a unit, and every seed number traces to a source or a labelled parameter.
6. Simulator determinism. The same seed and the same random-sweep seed produce the same trace.
7. Frontend unit tests, then Playwright end-to-end: walk one hazard from control structure to evidence, edit a parameter, see downstream recompute, reset the workspace.
8. Accessibility scan (axe) on every main view, with zero WCAG 2.2 AA violations.
<!-- Q1-VF-02 -->
- An edit to any entity recomputes downstream tiers, assertions, stale flags and scorecards in under 2 s for the seed workspace, on the hosted machine.
- A full re-analyse of the seed catalog (all linked simulation experiments) finishes in under 60 s.
- Simulator time is decoupled from wall time. A 4 h flexibility request simulates in seconds, and timestamps keep at least 1 ms resolution so 100 ms ride-through assertions are meaningful.
- First meaningful paint of the main view in under 2 s on a laptop over a normal connection.
- Hosted memory stays under 512 MB with five active workspaces.
<!-- Q1-VF-03 -->
- Double-scaling of Modbus values. A raw register was scaled once in the bridge and again in the UI, so MW read 100x too small. Check that scaling happens in exactly one place.
- Unit drift. kW versus MW and ms versus s mixed in one calculation. Check that every quantity crossing a boundary carries its unit in the type or the field name.
- Wall-clock time inside simulation logic, which made traces non-deterministic. Check that the simulator only reads its own clock.
- Stale feedback treated as fresh. Frozen SoC telemetry kept reporting the last value, and nothing flagged staleness. Check that every telemetry point carries a timestamp and that freshness is asserted.
- A safety rule bypassed through import. A JSON import set a thermal-runaway scenario to GameDay because import skipped validation. Check that import runs the same validation as the UI.
