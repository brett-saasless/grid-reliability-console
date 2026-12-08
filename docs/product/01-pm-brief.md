# PM brief: Grid Reliability Console (working title)

Front door of guided-build run `run-1793735039752-c91a`.
Interviewed 2026-11-03, 12:52–1:44 PM PST. Customer: Brett Evans.

Re-reviewed at the front door of run `run-1793743949070-362f`, 2026-11-03, 2:13–3:09 PM PST. critic-pm found two thin themes and six contradictions, and an adversarial review then tightened every answer. The answers are R60–R65 and edits to R22, R23, R40, R41, R53 and R54.

Amended 2026-11-04 after run `run-1793758177311-3181`, per security decision D21: R62's persona-name rule follows D2, and R61's retention notice follows D11 and D19. Brett Evans approved the amendment.

**Inputs**
- Role research, adversarially critiqued (kept private, not in the public repo). Every claim is labelled [V] verified, [I] inference or [O] opinion. §5a covers modern standards; §5b holds the STPA and chaos-twin evidence chain.
- `docs/domains/grid-bess-sre/`: domain pack of house rules. Drafted by Claude as an accepted assumption; reviewed by Brett Evans.

**What this is:** a work sample of what a **Staff SRE, Software Infrastructure** at a grid-interactive data center developer (the job posting that prompted it) would plausibly build in months 0–12. It is framed as a product seed. Every company, site, utility and number in it is fictional.

## 1. Problem and pain

Sites are pre-operational, so reliability has to be proven before anything is live. That proof spans software, Kubernetes, BESS, inverters, PLCs and the grid, at timescales from 100 ms to hours. Today there is no safe, systematic way to decide which failures get software chaos, which get a supervised GameDay, and which must stay simulation-only.

Three supporting gaps:
- The owned gateway, auth and edge services have no SLO or incident practice yet.
- Commissioning and ride-through evidence for the coming mandatory NERC/FERC computational-load standards is not collected anywhere.
- Deploys can collide with grid events.

- **R1** The hero is an STPA-grounded test-tier framework (software chaos / GameDay / simulation-only "chaos twin"):
  - Rules propose a tier, and a named human confirms it.
  - Each hazard carries temporal assertions that re-run as a regression suite.
  - A simulator acts as the plant.
- **R2** Supporting modules cover:
  - SLOs and incident practice for the owned gateway, auth and edge services
  - commissioning and grid-compliance evidence
  - a deploy-safety policy that respects grid events
  - visibility across the software and physical seam

## 2. Target users and jobs

- **R3** Primary users are the Staff SRE and the infra team. They model the control structure, run STPA, maintain the scenario catalog, and run chaos-twin experiments, GameDays and incidents.
- **R4** Secondary users come in two groups:
  - Controls/EE engineers, who confirm tier assignments and sign off on anything touching BESS, inverters or PLCs.
  - Service teams adopting SLOs and hazard assertions.
- **R5** Read-only views serve eng leadership and a grid-compliance lead. The compliance lead pulls commissioning and ride-through evidence.
- **R6** The near-term audience is an evaluator at the hiring company who stress-tests the tool by changing its data.

## 3. Current alternatives

Today the work is split across:
- Prometheus/Grafana for software SLOs
- A separate EMS/SCADA HMI for BESS and controls
- Slack plus paging for incidents
- STPA, if done at all, in spreadsheets or a disconnected vendor tool
- Software-only chaos tools (Chaos Mesh, LitmusChaos) that don't know physical-safety tiers
- Commissioning and ride-through evidence scattered across test reports and fault-recorder files

Doing nothing means the first real test is a real grid event.

- **R7** The app connects those concerns in one traceable model. It does not replace Prometheus, SCADA or paging. It exports to them by file.

## 4. Value proposition

One traceable chain from hazard to evidence:

control structure → unsafe control action → loss scenario → human-confirmed tier → experiment → temporal assertion result → design change → evidence

Any change re-runs what it touches. Safety rules are enforced rather than remembered.

- **R8** Every entity in the chain links to its neighbours. A hazard can be walked to its evidence and back in at most five clicks.
- **R9** Changing the control structure, a parameter, a safety rule or a design does two things:
  - re-runs the linked simulation experiments
  - flags every UCA, loss scenario and experiment that is now stale
- **R10** Hard safety rules are enforced in the domain layer, for the UI, the API and import alike:
  - Thermal-runaway or fire-protection-defeating scenarios are simulation-only, forever.
  - No injector may target an OT zone.

## 5. Success metrics

- **R11** The app computes and shows its own coverage on the current workspace data:
  - % of UCAs with a confirmed tier and at least one linked experiment
  - % of hazards with a passing temporal assertion on the current model version
  - Stale-scenario count after a change, trending to zero
  - Share of insights promoted only from validated twins
  - Error budget remaining per owned service
  - Commissioning-evidence completeness against the requirement checklist
- **R12** Demo success: a domain reviewer walks one hazard end to end, from control structure to evidence, in under 5 minutes, without flagging an implausible number.
- **R13** The evaluator can adjust or change any of the data easily, so they can stress-test the tool. In the customer's words: "i want the evaluator at [the hiring company] to be able to adjust/change any of the data easily so they can stress test the tool".
- **R60** Targets for the R11 metrics, and what "easily" in R13 means:
  - Thresholds:
    - ≥ 80% of UCAs with a confirmed tier and a linked experiment
    - ≥ 90% of hazards with a passing assertion
    - 0 stale scenarios after re-analyse, or each remaining one explained
    - 100% of promoted insights gated by a validated twin or a trace-bearing GameDay or commissioning record
    - error budget above 0 on every owned service
  - The seed lands below threshold on UCA coverage and evidence completeness, with at least one deliberate evidence gap. One owned service has a nearly spent error budget. Every other metric starts at or above threshold.
  - "Easily" means any entity is editable within 3 clicks of where it appears.
  - Derived state, and assertions re-evaluated on cached traces, recompute in under 2 seconds on the hosted machine. Experiment re-runs queue with visible progress. A full re-analyse of the seed finishes in under 60 seconds.

## 6. Scope and non-goals

The hero is built deep; the support modules work but are lighter.

**Hero (deep)**
- **R14** Control-structure editor. Controllers, controlled processes, control actions and feedback paths, shown as a graph.
- **R15** UCA table with the four STPA columns: not provided, provided, wrong timing or order, and stopped too soon or applied too long. Each UCA is traced to system-level hazards and losses.
- **R16** Loss scenarios per UCA. Each is classed as failure, disruption or disaster, and tagged anticipation, coping or adaptation.
- **R17** Tier engine. Rules propose software-chaos, GameDay or simulation-only, with reasons shown, and a named human confirms. Auto-tiering without confirmation is never possible.
- **R18** Go chaos-twin simulator of a fictional campus.
  - It models building load, BESS, PCS, PLC points, utility signals and the owned services.
  - It runs on a virtual clock with resolution of 1 ms or finer.
  - It is deterministic for a given seed.
- **R19** Fault library with first-class fault types:
  - **Control faults:** lost or late setpoint, duplicate dispatch.
  - **Feedback faults:** stale or biased SoC telemetry, delayed Modbus poll, dropped NATS ack, frozen PCS readback.
  - **Canonical faults** include a 0.5 p.u. three-phase dip for 150 ms, taken from published parameters (research §5b link 7).
- **R20** Randomised parameter sweeps, within realistic limits, on any loss scenario: depth, duration, timing relative to flexibility request or ride-through windows, and compound faults. The catalog prompts for faults that land inside timing windows.
- **R21** Temporal hazard assertions, all in one shape: trigger → delay bound → response holds for T.
  - They are evaluated on every simulator run and on GameDay recordings.
  - Each assertion has a known-good and a known-bad self-test.
- **R22** Experiment record that follows the chaos-twin four steps:
  1. Hypothesis and baseline.
  2. Run in the twin.
  3. Blast-radius analysis, with design changes iterated in the twin.
  4. Insight promoted to the design of record (R65).
- **R23** Twin-fidelity gating. Every simulation result records its model version and validation status: unvalidated, validated against commissioning data, or validated against a recorded disturbance. An insight from an unvalidated model cannot be promoted without a confirming GameDay or commissioning test. Only trace-bearing records count as that confirmation (R64).
- **R24** GameDay planner. Each plan covers scope, blast radius, abort criteria, required sign-offs, linked UCAs and assertions, and a results record.
- **R25** Traceability graph with "re-analyse" and stale flags.
- **R64** Where GameDay and commissioning data come from, given the simulator is the only plant:
  - Records are seeded, entered by hand, or imported, and every record carries its provenance. Seeded records are generated mock data for the demo, labelled fictional.
  - Only trace-bearing records can validate a twin or confirm an insight under R23. These are seeded or imported time series, as JSON, CSV or COMTRADE (2013 ASCII).
  - Hand-entered GameDay or commissioning results show as "unverified evidence". They are counted separately and never satisfy R23.
  - Temporal assertions run only on trace-bearing records.
  - Validation belongs to a model version. A new design-of-record version re-runs automatically against the stored traces that validated it, and stays validated only if it reproduces them within a stated tolerance.
- **R65** The design of record is what "the real design" means inside the app.
  - It is the workspace's versioned baseline of control structure, parameters and parametric safety rules, such as SoC reserve floors and thresholds.
  - The R10 hard rules sit outside it. They are read-only for every persona, and no insight, edit or import can change them.
  - Changing a parametric safety rule needs controls/EE confirmation.
  - An experiment's working copy is the head version plus a list of patches. Promotion applies the patches as a new version, through the R23 gate.
  - If head has moved since the experiment started, promotion is refused with "re-run on current head". There is never a three-way merge.
  - Direct edits (R33) are allowed, but they are labelled "not twin-validated" and flag linked items stale.
  - Version history shows which insight or edit changed what.

**Support (working, lighter)**
- **R26** Owned-service SLOs for api-gateway, authn and edge-ingest.
  - Authored in CUE, with multiwindow multi-burn-rate alerting math.
  - Exported to OpenSLO v1 and Prometheus rules.
- **R27** Incidents with a timeline, and CAST-style postmortems. Workload telemetry is recorded alongside point-of-interconnection electrical data, so a load drop can be attributed.
- **R28** Commissioning and ride-through evidence ledger.
  - It records full-load, no-load and ±10% voltage step tests, ride-through events, and load-model data.
  - Disturbance traces export as COMTRADE and JSON.
  - It never claims "compliant"; it shows evidence and coverage.
- **R29** Deploy-safety policy panel. Rollouts are held or slowed during flexibility requests, below the SoC reserve floor, when the error budget is exhausted, or inside GameDay windows.
- **R30** Coverage scorecards per R11.
- **R31** In-app "method and sources" page. It labels the STPA chaos-twin tiering as a novel synthesis and cites the verified sources.
- **R32** Product-seed page. It positions the product for grid-interactive data center operators and includes a pricing sketch. No billing machinery.

**Evaluator stress-testing**
- **R33** Every entity is editable in the UI: sites, buildings, BESS parameters, services, SLOs, control structure, UCAs, scenarios, tiers, faults, assertions, events and evidence.
- **R34** Edits recompute everything downstream live (tiers, assertions, stale flags, scorecards) and show what changed.
- **R35** JSON and CSV import and export use the same versioned schema as the seed. Import runs the same validation and safety rules as the UI.
- **R36** Named scenario presets, and a one-click reset to seed.
- **R37** An edit that breaks a safety rule or a range is refused visibly. The refusal names the rule, its ID, and what would make the edit allowed. Nothing is silently clamped.

**Personas and confirmation**
- **R62** A named human confirms through a password-less mock sign-in.
  - The confirmer is always the signed-in persona, chosen in a persona picker with no password.
  - Each workspace seeds fictional personas with fixed roles: SRE, infra, controls/EE, service team, compliance, leadership and product (the data center product manager, who lands on Plant & commissioning). A fresh link opens as the SRE.
  - Only a controls/EE persona can confirm a tier that touches BESS, PCS or PLC. Anyone else gets a visible refusal naming the rule.
  - The evaluator can add personas or change roles. Every persona creation, role change and switch is written to the workspace audit trail and shown beside the confirmations it affects.
  - Persona names are fictional and chosen by the app, never typed: each name starts with the same letter as its role, such as Ernie the Engineer or Paula the Project Manager. A persona the evaluator adds gets a name by the same rule. There are no free-text persona names, so the store holds no real names. (Amended 2026-11-04 per security decision D2; replaces "names the evaluator types are flagged user-entered".)
  - Imported confirmations arrive as "imported, unconfirmed" until a persona with the right role confirms them.
- **R63** Edit rights follow the persona.
  - SRE and infra edit everything except the R10 hard rules.
  - Controls/EE edit the control structure, plant parameters and parametric safety rules, and confirm plant-touching tiers.
  - The service team edits SLOs and their assertions.
  - Compliance and leadership are read-only (R5).
  - The UI hides controls a persona cannot use. API and import edits get a visible refusal naming the rule.
  - The evaluator can switch persona at any time. The method page says this is a role demo, not access control.
  - Each role has a distinct, custom-illustrated avatar: flat, muted, professional with a light cartoon feel, and stored as SVG in the repo, with a fictional name. No stock art, and nothing gamified such as badges, levels or points. The top menu bar shows the avatar with the persona's name and role in text.

**Non-goals**
- **R38** No connection to real hardware or to real Modbus, DNP3 or IEC 61850 devices. The simulator is the only plant.
- **R39** No real data, sites, utilities or trademarks from the hiring company or anyone else. The company, sites and utilities are all fictional.
- **R40** No production-grade multi-tenancy, no user accounts or credentials (personas only, R62), and no real paging integrations.

## 7. Constraints and risks

- **R41** The build fits the run's caps: $600 per run, $300 per step, and a $120 pre-baseline allowance. If the estimate says it won't fit, cut support-module depth first. Never cut the hero.
  - Hero: persona-based confirmation with the controls/EE rule (R62), design-of-record versioning with gated promotion (R65), the trace-only fidelity gate (R64), and lockstep embedded NATS (R54).
  - Support: role avatars, the per-persona edit matrix beyond the controls/EE rule (R63), workspace retention features (R61), and COMTRADE import.
- **R42** Two ways to run it: locally with one command, and at a hosted URL the evaluator opens with nothing to install.
- **R43** Risk: domain implausibility. Every seed number traces to the verified research or to a labelled parameter. BESS sizing is a parameter. Timescales come from published values.
- **R44** Risk: impersonation. A persistent "fictional data" banner appears on every screen, and there are no real company marks or names.
- **R45** Risk: overclaiming. Mitigated by R31.
- **R46** Risk: evaluator edits breaking the app. Every edit is validated, refusals are visible (R37), and reset to seed is always available (R36).
- **R61** Risks of the hosted, no-login deploy, and their limits:
  - A workspace is created only by an explicit "start my workspace" button, never by opening a link, so link-unfurl bots cannot create one.
  - Up to 50 stored workspaces. A "keep" pin exempts a workspace from eviction.
  - Idle workspaces are deleted after 30 days. The landing page and the workspace header say so up front, with one-click export. There is no advance notice, because there is no email channel to deliver one. Cleanup runs nightly and on boot. (Amended 2026-11-04 per security decision D11; replaces the 7-day notice.)
  - Free-text fields carry a short note: the workspace is public, so enter fictional data only, with no real names or details. Settings has a "delete workspace" action that deletes it immediately (D19).
  - One job per workspace, and at most 2 simulation jobs at once across the machine, in a global queue.
  - Sweeps are capped at 200 runs. A wall-clock timeout marks a sweep "incomplete" and keeps no partial results.
  - Hosted memory stays under 512 MB with 5 active workspaces.
  - Imports are capped at 5 MB. Each workspace is limited to 60 edits a minute, where one import or one slider release counts as one edit.
  - Local mode has no eviction and no rate limits.
  - A leaked link exposes only fictional data and whatever the evaluator typed into free-text fields.

## 8. Business model

This build is framed as a product seed for grid-interactive data center operators. It carries a positioning page and a pricing sketch (R32). Nothing is monetised: no billing, plans or accounts.

## 9. Environment and stack

- **R47** Go backend (Go 1.26), built as a single binary. It holds the API, the chaos-twin simulator, the temporal-assertion evaluator and the tier-rule engine. Embedded NATS is the internal telemetry and fault bus.
- **R48** Hazard assertions, SLOs and safety rules are authored in CUE and validated on every edit. SLOs export to OpenSLO v1 and to Prometheus burn-rate rules.
- **R49** OpenTelemetry instrumentation and a `/metrics` endpoint. No full Prometheus or Grafana stack is hosted.
- **R50** SQLite per workspace, seeded from versioned JSON fixtures. The same fixtures are the import and export format.
- **R51** React and TypeScript frontend, with graph views for the control structure and traceability, and live updates over SSE.
- **R52** Hosted on Google Cloud Run (owner decision, 2026-12-03) as one small instance with no disk: workspaces live in memory, reset on a restart or deploy, and the app tells visitors so (`GRIDRC_EPHEMERAL`). A Dockerfile gives a one-command local run.
- **R53** No login and no credentials. A password-less persona picker (R62) is held per browser within a workspace. Each evaluator gets an unguessable workspace link holding their own copy of the seed, with a reset. One workspace's edits never reach another.
- **R54** No real integrations. Modbus and DNP3 traffic is simulated in-process, and no protocol traffic leaves the process.
  - NATS is a real NATS server embedded in-process with no network listener. It runs in lockstep with the simulator's virtual clock, so every timeout, ack deadline and retry is measured in virtual time.
  - Core NATS only, no JetStream.
  - Faults such as dropped acks are injected by the simulator at a virtual timestamp from the sweep seed, so the same seed gives the same trace.
  - Each workspace has its own subject prefix.
- **R55** The built app is fully stand-alone and has no runtime connection to Agent-C. In the customer's words: "this will run as a stand-alone app and will not be connected to agent-c when launched". Nothing in the app reads Agent-C state, registry, packs or scripts, and nothing in it calls Agent-C tooling. Agent-C artifacts such as `docs/product/` and `docs/domains/` are build-time inputs only and are not shipped in the image.

## 10. Experience

- **R56** Desktop-first at 1280 px and up. Read-only views are usable on a tablet.
- **R57** WCAG 2.2 AA. Tier and severity are never shown by colour alone. Editors and graphs have full keyboard support.
- **R58** No inherited design system: clean component primitives, with light and dark modes.

Taste, in the customer's chosen words: "dense, quiet and precise like Grafana's data density without its clutter, monospace for IDs, units always shown, status in plain words; technical and direct voice with no marketing tone and a source tooltip on every number; admire Linear, Honeycomb and Grafana; avoid NOC war-room neon, gamified dashboards and SCADA HMI clones".

- **R59** Every seeded number has a source tooltip, and every physical quantity shows its unit.

## Assumptions

- **Domain pack `grid-bess-sre` v1.** Drafted by Claude from the verified research and from convention sources, on the owner's instruction: "i want you to research what the domain pack should/could look like and build it your self. this will be an accepted assumption". Reviewed and ingested by Brett Evans on 2026-11-03. These are assumed house rules for a fictional team.
- **Domain facts.** Facts come from the role research (kept private), using only claims labelled [V]. Claims labelled [I] or [O] are design choices, not facts.
- **BESS sizing.** The sources conflict, so sizing is a configurable parameter. No value is asserted as fact.
- **Tiering method.** STPA-driven three-way tiering for BESS and data centers is a novel synthesis of separately verified methods (research §5b). The app labels it that way.

## Decisions (confirmed)

- G1 Problem and pain: D (all of it, with A leading). See §1.
- G2 Target users and jobs: A. See §2.
- G3 Current alternatives: A. See §3.
- G4 Value proposition: A. See §4.
- G5 Success metrics: A, plus evaluator stress-testing in the customer's words. See §5.
- G6 Scope and non-goals: A. See §6.
- G7 Constraints and risks: C, meaning everything in A plus a hosted deploy, keeping the local run. See §7.
- G8 Business model: C, a product seed with a pricing sketch. See §8.
- G9 Environment and stack: A, plus the stand-alone constraint (R55) in the customer's words. See §9.
- G10 Experience: A. See §10.
- Domain pack: built by Claude, accepted by the owner as an assumption, and ingested as `grid-bess-sre` v1 with Brett Evans as reviewer.
- Run caps for run `run-1793743949070-362f`: $600 run, $300 per step, $120 pre-baseline allowance (R41). This replaces the earlier $300 / $150 / $40.

Front-door re-review, run `run-1793743949070-362f`:
- G1 Success metric targets: A, revised. See R60.
- G2 Hosted no-login deploy risks: A, revised. See R61.
- G3 Named human confirmation without login: A, revised, building on the customer's "mock sign in so that user can test/mock signing in as different roles without having a password". See R62.
- G4 Read-only views vs everything editable: A, revised, with the customer's role avatars. See R63.
- G5 NATS real or simulated: A, revised. See R54.
- G6 Source of GameDay and commissioning data: A, revised. In the customer's words: "a: but we will be generating mock info for demo purposes". See R64.
- G7 Meaning of the real design: A, revised. See R65.
- G8 Run caps: A, revised. See R41.
