# Design: Grid Reliability Console

> **Revision note (2026-11-03):** addressed the owner's design-approval send-back. Verified and kept the four fixes already present from the prior revision: (1) `internal/designofrecord` as the component owning the Experiment record, ModelVersion, the R23 fidelity gate, R65's patch list, gated promotion, the head-moved refusal and version history, citing R22, R23, R65 (Architecture → Components); (2) the "Confirm a tier" flow and the audit flow each record the confirming or acting persona's name, role and timestamp, not name and timestamp alone, per R62 (UX flows → Confirm a tier, Review the audit trail); (3) editing a parametric safety rule such as the SoC reserve floor requires controls/EE confirmation before it applies, named in both the owning component and the edit flow, per R65 (Architecture → Components; UX flows → Edit a parameter and watch recompute); (4) seeded traces come from a seed generator independent of `internal/sim`'s twin model, so the twin never validates against itself, per R64 (Architecture → Data). The design was re-submitted unchanged for a critic pass on this fixed version, with this run's wireframes now written alongside it.
>
> **Amendment (2026-11-04, after run `run-1793758177311-3181`):** line "Switch persona" no longer describes typed persona names, per security decisions D2 and D19. The approved text otherwise stands; the build follows the security decisions D1–D21 where they go further than this document.

## Architecture

**Drivers.** Domain plausibility and hard-rule enforcement (R10, R37, R65) matter more than feature breadth; the hero (STPA model, tier engine, chaos-twin simulator, fidelity gating) must stay deep even if support modules get cut (R41). The hosted target is one small Cloud Run instance (R52, Q1-ST-02), so the design optimizes for a single low-memory binary over a service mesh. Determinism is load-bearing: the same seed must always produce the same trace (R18, R54). The whole app must run two ways with no drift between them: `docker run`/`go run` locally and the hosted URL (R42).

**Boundaries.** The app owns the entire chain end to end: hazard model, simulator, evaluators, SLOs, incidents, evidence, and workspace/persona state. It has no live external system at runtime — no real Modbus/DNP3/IEC 61850 endpoint, no paging integration, no hosted Prometheus/Grafana (R38, R49, R54). It touches the outside world only through files: OpenSLO v1 and Prometheus rule exports (R26, R48), and JSON/CSV/COMTRADE import-export on the seed's versioned schema (R35, R50, R64). The only external actor is the evaluator's browser, reaching the app with no login (R53).

**Components.** One Go binary (R47) holding:
- `internal/stpa` — control structure, hazards, losses, UCAs, loss scenarios.
- `internal/tiers` — the tier-rule engine; proposes, never auto-confirms (R17).
- `internal/sim` — the chaos-twin simulator, virtual clock, fault library, parameter sweeps (R18–R20).
- `internal/designofrecord` — owns the Experiment record (hypothesis/baseline, run, blast-radius, promotion) and the ModelVersion/design-of-record chain: the R23 fidelity gate, R65's patch list and gated promotion, the head-moved refusal, and version history. A direct edit to a parametric safety rule (such as the SoC reserve floor) is held pending controls/EE confirmation before it applies, and promotion or an edit attempted by any other persona is refused naming the rule (R22, R23, R65).
- `internal/assert` — temporal assertion evaluator, run against traces, never a live stream (R21).
- `internal/slo` — CUE-authored SLOs, burn-rate math, OpenSLO/Prometheus export (R26, R48).
- `internal/evidence` — commissioning/ride-through ledger, GameDay plans and results (R24, R28, R64).
- `internal/incident` — incident timeline, telemetry-to-electrical-data correlation, CAST-style postmortems (R27).
- `internal/deploysafety` — the deploy-safety policy panel: flexibility-request, SoC-reserve-floor, error-budget and GameDay-window hold conditions (R29).
- `internal/recompute` — the recompute engine. Walks the dependency graph from a changed entity, re-proposes tiers, re-runs assertions against cached traces, and flags every UCA, loss scenario and experiment now stale (R9, R34, R60).
- `internal/workspace` — isolation, personas, edit-rights, audit, import/export, reset (R53, R62, R63).
- An embedded NATS server with no network listener, running in lockstep with the simulator's virtual clock (R54), as the bus between the simulated plant and the consuming services.
- A CUE loader/validator for specs (assertions, SLOs, safety rules), loaded at boot and re-validated on every edit (R48).

React/TypeScript frontend (R51): a route-based shell, graph views for the control structure and the traceability chain, dense virtualized tables, and an SSE client that patches tiers, assertions, stale flags and scorecards in place as recompute events arrive.

**Runtime — edit and recompute, the flow nearly every screen depends on (R9, R34).** A persona edits a field in place → the domain layer validates it against the CUE specs and the R10 hard rules, in that order, whether the edit came from the UI, the API or an import (R35) → an allowed edit writes to the workspace's SQLite file, as a design-of-record patch when it came from an experiment promotion, or as a direct edit flagged "not twin-validated" otherwise (R65) → `internal/recompute` walks the dependency graph: re-proposes tiers, re-runs assertions against cached traces, flags every UCA/loss-scenario/experiment now stale → it emits a workspace-scoped event on the internal NATS bus → the SSE stream pushes the affected entity IDs to the browser → the UI updates those cards in place, highlighted, within the 2-second budget (R60). A refused edit never reaches the write step; it returns the rule ID and what would make it allowed (R37).

**Data.** Core entities: Workspace, Persona, ControlStructure (Controller, ControlledProcess, ControlAction, Feedback), Hazard, Loss, UCA, LossScenario, Tier proposal/confirmation, Fault, Sweep, Assertion with self-tests, Experiment (hypothesis, run, blast-radius, patches, promotion), ModelVersion (the design of record, with validation status), Trace (seeded, hand-entered or imported, with provenance), GameDayPlan and result, Incident, EvidenceRecord, SLO, AuditEntry. Source of truth: one SQLite file per workspace (R50) holds all mutable state; CUE specs are the source of truth for safety-rule, assertion and SLO logic (R48); the versioned seed JSON fixtures are the source of truth for initial state, reset, and the import/export shape (R35, R50). Seeded traces come from a seed generator that is independent of `internal/sim`'s twin model (R64), so a model version's validation against a seeded or imported trace never checks the twin against its own output; only those trace-bearing records, never the twin's own run, can satisfy the R23 fidelity gate.

**Interfaces.** A REST JSON API, one resource per entity plus action endpoints (confirm tier, run experiment, promote, re-analyse, reset), every write going through the domain layer's validation (R35). One SSE stream per workspace for recompute and job-progress events. Import/export on the versioned JSON/CSV seed schema, with COMTRADE additionally for disturbance traces (R64). Internal NATS subjects, one prefix per workspace, carrying simulator-to-evaluator telemetry and injected faults — never exposed outside the process (R54). OpenSLO v1 YAML and Prometheus rule YAML as generated files, not endpoints (R26).

**Decisions.**
- Single Go binary with embedded NATS and SQLite, over a multi-service layout: fits the one small Cloud Run instance (R52); a service mesh would cost memory and operational surface the demo doesn't have.
- SQLite via a pure-Go driver, over a cgo-based one: keeps the single-binary cross-compile simple for the container image and local `go run`.
- CUE for specs, over YAML plus hand-rolled validation: one language gives schema, validation and the OpenSLO/Prometheus export in one step (R48).
- A headless graph-layout library driving plain SVG, over a full graph-UI framework's default chrome: keeps the Grafana/Linear density this product commits to (see UI direction) and keeps full keyboard support reachable (R57).
- SSE, over WebSockets: every update flows server-to-client only (recompute pushes); SSE is the simpler fit for one small machine.
- Core NATS only, no JetStream (R54): SQLite is already the durable store, so NATS needs no persistence of its own.
- Incremental over full recompute: `internal/recompute` recomputes only the nodes reachable from the changed entity in the dependency graph for the 2-second live-edit budget; "re-analyse" walks the full graph once, which is what the seed's size is chosen to keep under the 60-second full re-analyse budget (R60).
- `internal/sim` owns the 200-run sweep cap and its timeout: it refuses to queue a run past the cap, and a sweep that hits its wall-clock timeout discards its partial runs and marks itself "incomplete" rather than returning them (R61).
- The workspace middleware in `internal/workspace` enforces the 5MB import-size cap and the 60-edits-per-minute-per-workspace rate limit at the API boundary, before a request reaches the domain layer, so a refusal there never depends on the write path (R61).
- Each workspace's SQLite handle and in-memory caches (parsed CUE specs, cached traces, the dependency graph) are opened on first use and evicted under LRU pressure, sized so 5 concurrently active workspaces stay under the hosted 512MB ceiling (R61); local mode runs under no such ceiling.

**Cross-cutting.** No auth: a password-less persona picker held per browser, scoped to one workspace link (R53, R62). Edit rights are enforced server-side by persona role: the UI hides any control a persona cannot use (R63), and the server still refuses an API or import attempt at that same action with a visible refusal naming the rule, whether or not the UI ever offered the control. Errors are typed refusals carrying a rule ID and the fix, not generic 4xxs (R37). Configuration is twelve-factor env vars (port, data directory, workspace caps, rate limits, job concurrency), the same binary configured differently for local and Cloud Run, and designed to still make sense on a future EKS/EKS-A target without being deployed there (Q1-ST-02). OpenTelemetry spans and metrics on every handler and simulation run, plus a `/metrics` endpoint; no hosted Prometheus/Grafana (R49). Testability: one injectable clock (no `time.Now` in sim/evaluator/tier code), seeded deterministic randomness, and a known-good/known-bad self-test per assertion (R21).

**Deployment.** A Dockerfile builds the Go binary and the Vite/React build into one image; locally that is `docker run`, or `go run` plus `npm run dev` (R42). The same image runs on one small Cloud Run instance; its filesystem is held in memory, so the per-workspace SQLite files last until the next restart or deploy, and the app says so (R52). A nightly-plus-boot job evicts idle workspaces past 30 days with a 7-day export notice, enforces the 50-stored-workspace cap with "keep" pins exempted, and runs the global two-job simulation queue (R61).

## UX flows

**Start a workspace.** A first-time visitor sees the landing screen: a short explanation of the fictional seed and the hazard-to-evidence chain, and one "start my workspace" button. Nothing is created until that button is pressed, so an unfurl bot opening the link creates nothing. Pressing it seeds a workspace, opens as the SRE persona, and lands on the dashboard. States: empty (first visit, no workspace cookie), loading (seeding, under a couple of seconds), error (seed failed to load, with a retry), success (dashboard with scorecards). Edge case: a returning visitor with a workspace cookie skips straight to the dashboard (`/` is the front door above both apps and `/console` is this landing screen, so the cookie redirect happens at `/console`); a workspace past its 30-day idle limit shows an expiry notice instead.

**Switch persona.** The persona picker in the top bar lists the fixed-role personas (SRE, infra, controls/EE, service team, compliance, leadership, product) and any the evaluator added, each with its avatar, name and role. Picking one switches edit rights immediately: the UI hides controls that role cannot use, and the active name and role show beside the avatar. Edge cases: adding a persona, or changing its role, writes an audit entry; the app names every persona with a fictional first name that starts with its role's first letter, so no name is ever typed (D2); a persona who cannot do an action (confirming a BESS-touching tier as infra, say) never sees its control, and only an API or import attempt at that action is refused, with the rule ID and the role that would allow it.

**Walk a hazard to its evidence.** Opening a UCA from its table shows its hazards, losses, loss scenarios, proposed or confirmed tier, and linked experiments; opening a linked experiment shows its run and any promoted insight; opening the insight's trace shows the evidence record behind it. Breadcrumbs lead back up the chain at every step, and the full walk is five clicks or fewer from any starting hazard. States: a UCA with no linked experiment shows a visible coverage gap instead of a result; a scenario gone stale after an upstream edit shows the stale flag inline with a re-analyse action.

**Edit a parameter and watch recompute.** Editing any field in place runs the domain layer's validation first. An allowed edit saves, and the affected tiers, assertions, stale flags and scorecards update in place within the recompute budget, each briefly highlighted. A disallowed edit — out of range, or breaking a safety rule — is refused in place, naming the rule ID and what would make it allowed; nothing is silently clamped. Editing a parametric safety rule such as the SoC reserve floor saves as pending controls/EE confirmation rather than applying immediately; recompute runs only once a controls/EE persona confirms it, and any other persona's attempt to confirm it directly is refused naming the rule (R65). The loading state covers the recompute window itself, shown as a short progress state on the affected cards; the error state covers a recompute that times out, which keeps the prior values and flags itself for retry.

**Confirm a tier.** The tier engine proposes software-chaos, GameDay or simulation-only with its reasons shown beside the UCA or loss scenario. Only a named human confirms, and only a controls/EE persona can confirm a tier touching BESS, PCS or PLC; any other persona does not see the confirm control at all, and an API or import attempt at that confirmation gets a visible refusal naming the rule. Confirming records the confirmer's name, role and timestamp. A thermal-runaway or fire-protection-defeating scenario shows its proposal locked to simulation-only with no path to confirm it elsewhere, forever.

**Run a chaos-twin experiment.** An experiment record moves through hypothesis and baseline, run in the twin, blast-radius analysis, and promotion. Starting a run queues a simulation job with visible progress; a job beyond the two-at-once cap queues behind it. A finished run shows its trace, model version and validation status. Promotion applies the experiment's patches as a new design-of-record version, but only when the insight's fidelity gate is satisfied — a validated model, or a confirming trace-bearing GameDay or commissioning record; an unvalidated, unconfirmed insight is refused with that reason. If the design-of-record head moved since the experiment started, promotion is refused with the instruction to re-run on current head; there is no merge.

**Browse design-of-record history.** Opening the design-of-record screen lists its versions newest first, each naming what changed, the insight or edit that caused it, and its validation status against the traces that validated it. Opening a version shows its patches against the prior head, and a link to the confirming experiment, GameDay or commissioning trace when the version came from a promotion. States: the seed's initial version shows alone with no patches; a version that fails to reproduce its validating traces within tolerance after an edit shows that reproduction failure inline instead of a silently kept "validated" label.

**Plan and run a GameDay.** A plan records scope, blast radius, abort criteria, required sign-offs, and the UCAs and assertions it covers. Running it attaches a results record; a hand-entered result shows as unverified evidence, while an imported trace-bearing result can confirm a tier's fidelity gate once a correctly-roled persona confirms it, starting out as "imported, unconfirmed." Edge cases: a missing required sign-off blocks the plan from moving to ready; an abort mid-run records which criterion fired.

**Author an SLO and watch error budget.** Each owned service's SLOs are authored in CUE and shown with current multiwindow burn-rate status and remaining error budget, exported to OpenSLO and Prometheus rule files on save. An exhausted error budget surfaces on the deploy-safety panel as a hold condition. Edge case: a CUE validation error on save is refused inline at the offending line, never silently dropped.

**Investigate an incident.** An incident's timeline interleaves workload telemetry with point-of-interconnection electrical data, so a load drop can be attributed to one or the other. Closing it opens a CAST-style postmortem linked back to the control structure. Empty state: a new incident has no timeline entries until telemetry or a manual note is added. Error state: a telemetry gap in the window shows as a labelled hole, never an interpolated guess.

**Build commissioning and ride-through evidence.** The evidence ledger lists full-load, no-load and plus-or-minus-10%-voltage-step tests, ride-through events and load-model records against a requirement checklist, each with its completeness and a source tooltip. It shows evidence and coverage only, never "compliant." Edge case: a required test with no record shows as a named gap, matching the seed's one deliberate gap.

**Check deploy-safety policy.** The panel shows current hold or slow conditions: an active flexibility request, state of charge under the reserve floor, an exhausted error budget, or an open GameDay window. A rollout attempted while any condition is active is refused in place with the condition named.

**Import, export, and reset.** Workspace settings offer JSON and CSV import/export on the seed's versioned schema, named scenario presets, and a one-click reset to seed. Import runs the same validation and safety rules as the UI; a rejected import lists every row refused and why. Reset asks for confirmation naming a count of what will be replaced, since it is destructive.

**Review the audit trail.** The audit screen lists every persona creation, role change, switch, tier or safety-rule confirmation, import event, and GameDay or commissioning evidence confirmation in order, each recording the acting persona's name, role and timestamp and linked back to what it affected. Edge case: an imported-but-unconfirmed confirmation shows distinctly until a correctly-roled persona confirms it.

- GET / - landing before a workspace exists, and the coverage dashboard after
- GET /control-structure - controllers, controlled processes, control actions and feedback paths as an editable graph
- GET /ucas - the UCA table with its four STPA columns, tier and coverage status
- GET /ucas/:id - one UCA's hazards, losses, loss scenarios, tier proposal and confirmation, and linked experiments
- GET /experiments - experiment records across hypothesis, running, blast-radius and promoted states
- GET /experiments/:id - one experiment's hypothesis, run, blast-radius analysis and promotion
- GET /faults - the fault library and parameter-sweep configuration
- GET /assertions - temporal hazard assertions with pass and fail history and self-tests
- GET /gamedays - GameDay plans
- GET /gamedays/:id - one GameDay plan's scope, blast radius, abort criteria, sign-offs and results
- GET /traceability - the hazard-to-evidence graph with re-analyse and stale flags
- GET /slos - owned-service SLOs and burn-rate status
- GET /incidents - the incident list
- GET /incidents/:id - one incident's timeline, correlated telemetry and postmortem
- GET /evidence - the commissioning and ride-through evidence ledger
- GET /deploy-safety - the deploy-safety policy panel
- GET /design-of-record - design-of-record version history and patches
- GET /audit - the persona and confirmation audit trail
- GET /method - the method and sources page
- GET /about - the product-seed positioning page and pricing sketch
- GET /settings - import, export, presets and reset to seed

## UI direction

The brief states its own taste in its own words: "dense, quiet and precise like Grafana's data density without its clutter, monospace for IDs, units always shown, status in plain words; technical and direct voice with no marketing tone and a source tooltip on every number; admire Linear, Honeycomb and Grafana; avoid NOC war-room neon, gamified dashboards and SCADA HMI clones" (§10), reinforced by the domain pack's UI rules (Q1-UI-01). No brand or design system is named (R58): the product builds its own primitives.

The organizing concept is **evidence, not alarm**: every screen reads like an instrument built to prove a claim, not to raise one. Nothing is decorative; everything that isn't data is navigation or a source.

Type: IBM Plex Mono for every ID, numeric value and unit (Q1-UI-01 of the domain pack, R59 of the brief); IBM Plex Sans for labels, prose and button verbs — one family, two faces, deliberately not Inter or Geist by default.

Palette, named: Ink (`#15181d`) and Paper (`#f7f8f9`) for light-mode text and surface; Slate (`#1b1e24`) for the dark-mode surface, same hue family desaturated rather than a pure-black swap; Line grey (`#c7ccd1`) for borders and dividers. Status never rides on color alone (Q1-UI-01), and the status word itself never carries the color: each status pairs a shape glyph (check, dot, square) with the plain-text word ("confirmed," "proposed," "refused") set in the ambient text color — Ink on Paper, Paper on Slate — so the word always clears normal-text contrast (16.7:1 and 15.7:1 respectively) regardless of status. Only the glyph carries color, each verified at or above the 3:1 WCAG 1.4.11 non-text minimum against its surface: light mode uses Evidence green `#3a7d5c` (4.63:1 on Paper), Signal amber `#9a6b1e` (4.39:1), Hazard red `#a4423a` (5.78:1); dark mode uses brighter tints of the same hues so the glyph still clears 3:1 on Slate — Evidence green `#4f9a74` (4.93:1), Signal amber `#c08a3f` (5.52:1), Hazard red `#c6655c` (4.31:1). Trace blue is the one interactive accent, reserved for links, breadcrumbs and focus rings, and it is the one status color that doubles as link text: `#3f6fb0` (4.80:1 on Paper) in light mode and `#5b8cc9` (4.80:1 on Slate) in dark mode, both clearing the 4.5:1 text minimum, not just the icon minimum.

Spacing scale: 4/8/12/16/24/32/48px. Table rows hold to 32px; graph canvases get a 24px gutter so density never reads as clutter.

Layout: a left nav rail grouped as hazard model, experiments, evidence, workspace (matching the route list), under a persistent two-part header — the "fictional data" banner as a slim monospace strip, and beneath it the workspace name, persona avatar with name and role, and a global re-analyse control. Content is table- or graph-dominant at 1280px and up; read-only screens degrade to a tablet width for the compliance and leadership personas (R56).

Two signature moves against an otherwise disciplined system: every seeded number carries a dotted-underline source tooltip, so the app visibly cites itself (R59); and every refusal speaks like a citation rather than an apology — "Refused: rule R10.thermal-runaway — this scenario is simulation-only and cannot be promoted" — naming the rule ID and the fix, never a generic error toast (R37).

Voice: plain-word status ("validated," "stale," "refused," never a vague "issue"), units on every physical quantity, button verbs as the action taken ("Start my workspace," "Confirm tier," "Promote insight," "Re-analyse," "Reset to seed"). No exclamation points, no "oops," no onboarding cheerfulness.

Avoided by deliberate choice, not reflex: raw component-library defaults, the indigo/purple gradient hero, Inter/Geist, emoji bullets, glassmorphism, the centered-hero-plus-cards-plus-bento layout, and gradient blobs — the audience is SREs and controls/EE engineers who, per the domain pack, "never forgive a number with no source," and anything decorative reads to them as untrustworthy rather than polished.

Both light and dark modes meet WCAG 2.2 AA contrast (R57): body text, labels and status words run in Ink-on-Paper or Paper-on-Slate (16.7:1 / 15.7:1, far past the 4.5:1 text minimum), and every status glyph and the Trace blue link color are verified above the relevant minimum per mode, as named in Palette above. Editors and graph views carry full keyboard support, including the control-structure and traceability graphs, which is why their layout comes from a headless layout library rather than a drag-first graph-UI framework.

Persona avatars (R63) are bespoke, flat, muted SVGs with a light cartoon feel, stored in the repo with fictional names, drawn from this same palette — hand-illustrated chrome, not generated imagery.

Done test: the source-tooltip-on-every-number convention and the rule-ID-bearing refusal voice are what make this unmistakable — no generic dashboard cites itself or refuses like this, and that pairing is the one memorable thing a reviewer will carry out of a five-minute demo walk (R12).

Design sync: none - offer for the customer, not a build task: after the run closes, run /design-sync in your own session to publish this design to Claude Design.

## Imagery

Minimal need: this is an internal SRE and controls-engineering tool for a single evaluator persona, not a marketing surface, and the domain pack bans stock imagery and real logos outright (Q1-UI-01). No hero, empty-state or onboarding image is needed anywhere in the UX flows above — empty states carry their message in text plus one action (see UI direction), the positioning page is diagram- and data-led rather than photo-led, and the persona avatars are hand-specified bespoke SVG assets (R63) rather than generated imagery.

## Conflicts

None.
