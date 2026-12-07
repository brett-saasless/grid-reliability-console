# Grid Reliability Console

Data centers that trade power with the grid run software that can break physical things. A late battery setpoint or stale telemetry can trip an inverter or breach a utility commitment. This console helps a site reliability team decide which of those failures are safe to chaos-test in software, which need a supervised GameDay on real equipment, and which must stay in simulation. It then runs the experiments against a deterministic simulator of the building and keeps the evidence.

It is a work sample: what a Staff SRE at a grid-interactive data center might build in the first year. **Every company, site, utility, person and number is fictional.** The data belongs to "Fenmoor Compute (fictional)", and no real equipment, protocol endpoint or utility is connected.

The app follows one chain from hazard to evidence:

control structure → unsafe control action → loss scenario → human-confirmed test tier → simulator experiment → temporal assertion result → design change → evidence

**Live demo:** https://gridrc-demo-966316922435.us-west1.run.app (Google Cloud Run). It opens in seconds, with AskMe on. That server keeps no disk, so workspaces reset whenever it restarts or sleeps after about 15 quiet minutes; visitors tick an acknowledgement before starting one, and Export in Settings keeps a copy.

## For evaluators

Start a workspace, then follow the path for your role. Switch personas from the top bar at any time.

- **Product manager.** Switch to **Pia (Product)**: she lands on **Plant & commissioning**, the product view of the plant. Each building shows readiness against its energize date (ready, on track, at risk, blocked, date passed), the reasons, which commissioning tests are owed and by whom (supplier, contractor or internal team), and what to energize next. The brief (`docs/product/01-pm-brief.md`) holds the requirements and decisions behind it.
- **SRE / reliability engineer.** Stay as **Sasha (SRE)**. Open **UCAs → UCA-3**, follow it to its loss scenarios and confirmed tiers, run **EXP-2** and read the temporal assertion results, then change a parameter and press **Re-analyse** to see which evidence goes stale. **Deploy safety** shows rollouts gated on error budgets. Then open **EXP-10**: the curtailment ladder is on by default, and the experiment shows what a 4-hour flexibility request does without it (the battery alone runs out after about 144 minutes and grid import returns).
- **Controls / electrical engineer.** Switch to **Cleo (Controls/EE)**: only this role can confirm a tier that touches BESS, PCS or PLC equipment, and thermal-runaway scenarios stay simulation-only whoever asks.
- **Hiring manager.** Read this README's [Design choices](#design-choices-and-tradeoffs) and [How this was built](#how-this-was-built), then ask **AskMe** "who built this, and how?"

## Personas and roles

Every workspace starts with seven fictional personas, one per role. Names are chosen by the app and start with the role's letter, so the store never holds a real name.

| Persona | Role | Can edit | Lands on |
|---|---|---|---|
| Sasha | SRE | everything | Dashboard |
| Ivo | Infra | everything | Dashboard |
| Cleo | Controls/EE | control structure, plant, safety rules; the only role that confirms tiers touching BESS, PCS or PLC | Dashboard |
| Sefa | Service team | SLOs and assertions | Dashboard |
| Carmen | Compliance | nothing (read-only; pulls commissioning and ride-through evidence) | Dashboard |
| Lena | Leadership | nothing (read-only) | Dashboard |
| Pia | Product | nothing (read-only; the data center product manager, owning the plant from customer requirements through commissioning) | Plant & commissioning |

## Run it

**Try it in your browser, free:** [![Open in GitHub Codespaces](https://github.com/codespaces/badge.svg)](https://codespaces.new/brett-saasless/grid-reliability-console?quickstart=1). GitHub builds the app on your own Codespaces allowance (a GitHub login, about 10 minutes the first time) and opens it in a new tab. AskMe is off there because it needs the owner's API key.

| How | Command | Then open |
|---|---|---|
| One command (local) | `make run` (builds the frontend and the binary, serves on :8080) | http://localhost:8080 |
| GitHub Codespaces | the button above (`.devcontainer/` builds with `make build` and starts the server) | the forwarded port 8080 tab |
| Docker | `docker build -t gridrc . && docker run -p 8080:8080 -v gridrc:/data gridrc` | http://localhost:8080 |
| Dev | `make dev` (Go API on :8080 + Vite on :5173, proxied) | http://localhost:5173 |
| Live demo (Cloud Run) | already running; see [Hosted on Cloud Run](#hosted-on-cloud-run-the-live-demo) | https://gridrc-demo-966316922435.us-west1.run.app |
| Hosted (Railway) | Deploy this repo on Railway; see [Hosted on Railway](#hosted-on-railway) | the Railway URL |

Requirements: Go 1.26 and Node 24.

The front door at `/` introduces both apps. Press **Start my workspace** on the console landing page (`/console`). Opening a link never creates a workspace. Each workspace is a private SQLite copy of the seed at an unguessable `/w/<id>` link. The URL also carries the persona you are acting as (`/w/<id>/as/<persona>/…`), so a link opens the same view for whoever you send it to. Switch personas from the top bar; sign-in is mocked and needs no password.

### Hosted on Cloud Run (the live demo)

The live demo runs on Google Cloud Run's free tier, built from this repository's `Dockerfile`:

```bash
gcloud run deploy gridrc-demo --source . --region us-west1 --allow-unauthenticated --max-instances 1 --min-instances 0 --no-cpu-throttling --execution-environment gen2 --cpu 1 --memory 512Mi --set-env-vars GRIDRC_MODE=hosted,GRIDRC_DATA_DIR=/data,GRIDRC_TRUST_PROXY=1,GRIDRC_EPHEMERAL=1,GOMEMLIMIT=300MiB
```

AskMe's key is then attached from Secret Manager with `--set-secrets`, mapping the `GRIDRC_ASKME_API_KEY` variable to the latest version of the secret `gridaskme`.

- **One instance, scaled to zero when idle.** The first visit after a quiet spell waits a few seconds for it to start.
- **No disk.** Cloud Run's filesystem does not survive a restart, a deploy, or scaling to zero after about 15 quiet minutes, so every workspace is wiped then. `GRIDRC_EPHEMERAL=1` makes the app say so: the landing page asks visitors to acknowledge the reset before starting, the workspace notice and Settings repeat it, and Export keeps a copy.
- **Workspace gone.** If a page is open when its workspace is wiped, the next request is refused with `workspace.not-found`; the app then shows a notice explaining the reset, with a **Start a new workspace** button, and AskMe says the same instead of failing silently.
- **AskMe's key** lives in Secret Manager (`gridaskme`), readable only by the service's account; a $1 budget alert watches the project.

### Hosted on Railway

`railway.json` builds the `Dockerfile`, runs one replica and health-checks `/readyz`. In the Railway dashboard:

1. **New project → Deploy from GitHub repo**, and pick this repository (grant Railway's GitHub app access if it is private).
2. **Add a Volume** to the service, mounted at `/data`. Workspaces are SQLite files there; without it they vanish on every deploy.
3. **Variables:** `GRIDRC_MODE=hosted`, `GRIDRC_DATA_DIR=/data`, `GOMEMLIMIT=300MiB`, `GRIDRC_TRUST_PROXY=1`. The other variables have sensible defaults (see the table below). Railway sets `PORT` itself. For AskMe, also add `GRIDRC_ASKME_API_KEY` as a sealed variable.
4. **Settings → Networking → Generate Domain.**

Keep it at **one replica**: workspaces live on one volume with in-memory state, so a second replica would split them. The memory settings assume about 512 MB; raise `GOMEMLIMIT` on a larger plan. `fly.toml` is an alternative host config.

### AskMe

The **AskMe** pill at the bottom-right opens a side panel that answers questions about this app and its code, using Claude Sonnet 5.5 through the Anthropic API. It is narrow on purpose:

- **Scope.** It answers only from `internal/askme/knowledge.md`: this README, the product brief, the design, the implementation notes, the domain notes, Plant Desk's README, sources and seed plan, and a one-line-per-file code map. `make askme` regenerates it, and a test fails if it is stale. Off-topic questions get a pointer to the visitor's own AI assistant.
- **No tools.** The model is given no tools, so a hijacked conversation can only produce text. It cannot call this app's API, read files or browse. The API key stays on the server.
- **Spend.** A shared token budget per rolling five hours and per day (`GRIDRC_ASKME_TOKENS`, `GRIDRC_ASKME_DAILY_TOKENS`), weighted by price. Each answer books its worst-case cost before it starts. The budget is held in memory, so **it resets when the process restarts**; set a hard monthly limit in the Anthropic Console as the real backstop.
- **Limits.** 40 questions per hour per visitor address and per workspace, two answers at a time, 2,000 output tokens per answer, and size limits on every conversation.
- **Privacy.** The conversation lives in the browser panel. The server stores none of it and logs no question text.

It is off unless `GRIDRC_ASKME_API_KEY` is set. It needs an API key from the Anthropic Console; a Claude subscription cannot power a public site.

- **What it knows.** A knowledge pack built by `make askme` (`internal/askme/knowledge.md`) covering both apps, the console and Plant Desk (`pm/`). For the console: this README, the brief, the design and implementation notes, the domain notes and a table of the seed workspace (every persona and what its role can edit, and every hazard, UCA, loss scenario, experiment, GameDay, requirement and evidence row by ID). For Plant Desk: its README, every engine source (sourced with date and link, flagged unverified where it is, or an assumption; from `pm/src/engine/sources.ts`) and its seed plan (sites, buildings, tenants, tenancies, prospects and curtailment events by ID, times in PST; from `pm/public/data/sre-snapshot.json` and `pm/src/data/commercial.ts`). Then a one-line map of every source file in both apps. The Plant Desk sections are generated from `pm/`, so `make askme` picks up any change to its numbers. Private specs and working notes (role research, plans, run ledgers, cost records) are left out. It cannot see a visitor's own workspace or Plant Desk edits; it answers from the seed and says so.
- **Who and where.** With each question the server adds a short visitor note after the cached pack: the acting persona, its role and what that role can edit (taken from the workspace by the `X-Persona` header, not from the request body), and the open page as its breadcrumb and path (for example `Traceability › L-2 (/traceability#L-2)`). The page is one line of at most 200 characters with no control characters or angle brackets, and it never contains the workspace ID. No workspace contents are sent.
- **On the page.** The button carries a sparkle icon; on page load it glows for 15 seconds and the icon twinkles for 30, both stopping once AskMe is opened and skipped for visitors who ask for reduced motion.
- **Plant Desk.** The companion app `pm/` uses the same service: its pill calls `POST /api/askme`, shares the per-address limit and is told it is Plant Desk by the server. That route, `GET /api/meta` and the `OPTIONS /api/askme` preflight answer cross-origin browser calls only from the exact origins in `GRIDRC_ASKME_ORIGINS`: no wildcard, no credentials, and no other route carries CORS headers.

### Navigation

The left rail groups pages into Hazard model, Experiments, Evidence and Workspace. A breadcrumb under the header (Dashboard / section / page / item, for example `Dashboard / Hazard model / Traceability / L-2`) is built from the URL, so it is the same however you arrived, and it stays pinned while you scroll. Detail pages add a **Chain** trail: the hazard chain that leads to the item, such as UCA-3 → GD-1.

### Configuration (environment variables)

Every variable is read once at startup. A malformed or out-of-range value stops the server with a message naming the variable, and the effective configuration (without secrets) is logged once.

| Variable | Default | Meaning |
|---|---|---|
| `PORT` | 8080 | HTTP port |
| `GRIDRC_MODE` | `local` | `hosted` turns on eviction, idle expiry and rate limits |
| `GRIDRC_DATA_DIR` | `data` | per-workspace SQLite files and `index.json` |
| `GRIDRC_MAX_WORKSPACES` | 50 | stored workspace cap (pinned ones are exempt from eviction) |
| `GRIDRC_IDLE_DAYS` | 30 | idle workspaces are deleted after this many days; the landing page says so up front |
| `GRIDRC_MAX_LOADED` | 8 | workspaces kept open in memory (least recently used are closed first) |
| `GRIDRC_METRICS_ADDR` | `127.0.0.1:9464` | Prometheus `/metrics` listener; loopback addresses only, never on the public port |
| `GRIDRC_SIM_JOBS` | 2 | simulation jobs at once across the machine |
| `GRIDRC_SWEEP_TIMEOUT_S` | 30 | wall-clock timeout after which a sweep is marked incomplete |
| `GRIDRC_AUTO_REANALYSE_MS` | 1500 | quiet period after an edit before stale results are re-analysed automatically; `0` turns it off |
| `GRIDRC_EDITS_PER_MINUTE` | 60 | per-workspace write limit (hosted only) |
| `GRIDRC_IMPORT_MAX_MB` | 5 | import size cap |
| `GRIDRC_EPHEMERAL` | false | the data directory does not survive a restart (Cloud Run): the UI says workspaces reset instead of promising the idle period |
| `GRIDRC_TRUST_PROXY` | false | read the visitor's address from the host's proxy headers for per-visitor limits; set it only behind Railway or Fly |
| `GRIDRC_ASKME_API_KEY` | unset | Anthropic API key for AskMe; unset means AskMe is off and its button is hidden. Set it as a secret, never in a committed file |
| `GRIDRC_ASKME_MODEL` | `claude-sonnet-5-5` | model AskMe calls |
| `GRIDRC_ASKME_TOKENS` | 500000 | AskMe's budget per rolling five hours, shared by all visitors, in input-token equivalents (output counts 5x, cache writes 1.25x, cache reads 0.1x); about $1 at Sonnet 5.5 prices |
| `GRIDRC_ASKME_DAILY_TOKENS` | 1000000 | the same, per rolling day (about $2) |
| `GRIDRC_ASKME_REPO_URL` | the public GitHub repo | where AskMe's file links point |
| `GRIDRC_ASKME_ORIGINS` | unset | comma-separated sites (exact `scheme://host[:port]`, `http` or `https`, no path or `*`) whose pages may call `GET /api/meta` and `POST /api/askme` from a browser; the Plant Desk site goes here. Unset means no other site can |

### Operations

- `GET /healthz` is liveness: the process is up.
- `GET /readyz` is readiness: the NATS bus is connected and the data directory is writable. It answers 503 with the reason otherwise.
- Every request gets an `X-Request-ID` (an incoming well-formed one is kept) and one structured log line with method, route pattern, status, size and duration. Route patterns are logged instead of paths, so workspace links stay out of the logs.
- A 500 response never carries internal error text; it quotes the request ID, and the detail is in the log line with that ID.
- On SIGTERM the server stops accepting requests, closes live-update streams, waits for running simulation jobs, then stops the bus.

## Architecture

One Go binary (`cmd/server`) holds the API, the simulator, the assertion evaluator, the tier engine and an embedded NATS server. The React frontend is embedded too.

| Package | Role |
|---|---|
| `internal/sim` | Simulator of one fictional building: load, battery (state of charge and a lumped thermal model), a ramp-limited power conversion system with grid-forming ride-through, the energy management system, a Modbus-like telemetry bridge, the dispatch gateway and the services the SRE team owns. It runs on a virtual clock that steps 1 ms around disturbances and 100 ms elsewhere, and is deterministic per seed. It also holds the 14 fault kinds, parameter sweeps (at most 200 runs) and replay of recorded traces. |
| `internal/bus` | A real NATS server in-process with no network listener, core NATS only. Setpoints, acks and telemetry travel over it in lockstep with the virtual clock, on per-workspace, per-run subjects. |
| `internal/assert` | Temporal assertions: trigger → within a delay bound → the response holds for a duration. They use sample-and-hold semantics and return inconclusive (never pass) when a hold window runs past the end of the trace. Each has known-good and known-bad self-test traces. |
| `internal/tiers` | Rules propose software chaos, GameDay or simulation-only, with reasons. A human confirms with a written rationale. The hard safety rules (thermal runaway, the OT network zone) and the rule that only a controls or electrical engineer confirms safety-relevant tiers are enforced here. |
| `internal/designofrecord` | The versioned design of record: re-validation against stored traces (normalised RMS error tolerance), the fidelity gate on what counts as evidence, gated promotion, and refusal when the head version moved under you. |
| `internal/recompute` | Derives tier proposals, stale flags (from content hashes of each result's inputs), hazard and UCA coverage, scorecards, error budgets and deploy-safety state, plus the list of what each edit changed. |
| `internal/workspace` | The domain layer every write goes through (UI, API and import): edit rights by persona, CUE validation, invariants, SQLite persistence, audit, import and export (JSON, CSV, COMTRADE), presets, reset, and the workspace manager (caps, pins, expiry, LRU). |
| `internal/api`, `cmd/server` | HTTP routing, request IDs and logging, rate limits, server-sent events, configuration and graceful shutdown. |
| `internal/slo`, `internal/evidence`, `internal/deploysafety` | Burn-rate math and OpenSLO/Prometheus export; the evidence ledger and COMTRADE; the deploy-safety policy. |
| `specs/*.cue` | Parameters (unit, range, source), entity schemas, the SLO schema, burn-rate alert pairs and the hard rules. They are loaded at boot, and every edit is unified against them. |
| `internal/seedgen`, `cmd/seedgen` | Builds `fixtures/seed/seed.v1.json`. It generates the "recorded" traces with an analytic model independent of the simulator, then drives the real domain operations: runs, a promotion, a direct edit, tier confirmations and a re-analyse. |
| `web/` | React + TypeScript (Vite), plain CSS tokens, light and dark modes, and SVG graphs with keyboard navigation. Server-sent events highlight what each edit changed. |

## Design choices and tradeoffs

- **One binary, not services.** The whole thing fits in one small machine (about 77 MiB peak with five busy workspaces in a 512 MB container). The cost is that it runs as **one replica**: workspace state is per process and per volume. Scaling out would mean moving workspace ownership behind a router or into a shared store, which a demo doesn't need.
- **Real NATS, on a virtual clock.** Fault injection is about timing: late acks, dropped messages, stale polls. Running a real NATS server in lockstep with the simulator's clock means those timeouts and retries are measured in virtual time, so the same seed gives the same trace every run, and the messaging code is the same shape as production code. Plain Go channels would have been simpler and would have proven less.
- **SQLite per workspace.** Each visitor gets an isolated copy that resets cheaply and exports as one file. The pure-Go driver keeps the build free of cgo. The cost is no cross-workspace queries, which nothing here needs.
- **CUE for specs.** One language gives the schemas, the validation of every edit with line-numbered errors, and the OpenSLO and Prometheus export. User-edited CUE is compiled in a sandbox with a deadline, because CUE evaluation can be made arbitrarily expensive.
- **Server-sent events, not WebSockets.** Every update flows server to client, so SSE is the simpler fit.
- **Humans confirm tiers.** The rules only propose a test tier. A named person confirms it with a written reason, and safety-relevant tiers need a controls or electrical engineer. Before confirming, the UI previews which scorecard numbers the decision will move.
- **Firm and flexible power, with a curtailment ladder.** Each building's IT load is split into firm and flexible (Larch Hollow DH1: 20 MW firm, 30 MW flexible). In a flexibility request the battery (70 MW × 4 h) cuts grid draw to the limit (0 MW) within a minute. Opportunistic load, sold from spare capacity, is capped first, at once and in full, before the battery (the twin's `building.opportunisticLoadMW` defaults to 0). When the battery cannot carry the rest of the event above its 20 % backup reserve, the EMS sheds load in a fixed order: next cooling, by raising the cooling-water supply temperature within the tenant's agreed limit, then flexible servers, by power caps. Firm IT load is never capped (AS-10). EXP-10 shows that without the ladder the battery alone lasts about 144 minutes of a 4-hour request, while with it the ladder engages as the request starts, sheds about 5 MW of cooling then about 25 MW of the 30 MW flexible load, and holds the whole event (its reach is about 280 minutes); EXP-11 shows the ladder fails if the tenant's scheduler ignores the caps. The battery is the backup power source; there is no diesel generator. The ladder is on by default (`ems.curtailmentLadderEnabled`), so nothing needs promoting: EXP-10 runs the design with the ladder switched off, its design run fails in every run of a 2.5–4 hour sweep, and so it cannot be promoted. The seeded twin is validated against its commissioning recordings, so other insights promote on simulation alone. To see the fidelity gate instead, edit a plant parameter directly (for example the PCS ramp rate on Design of record): the twin no longer reproduces the full-load recording, goes unvalidated, and every promotion then needs a confirmed, trace-bearing GameDay or commissioning record.
- **Firm backing on Design of record.** The fictional inventory table shows two figures per building. Utility capacity backing firm IT is firm IT (contracted IT less any opportunistic block, times the firm share) over the building's feed (IT plus mechanical load), with the peak-trimming figure beside it, for example 28.6% (40.5% with peak trimming) for Larch Hollow DH1. Nameplate utilization is the share of the feed the workload draws on average (85% for training, 60% otherwise). Plant Desk computes the same figures, and `testdata/plant-metrics.v1.json` holds both apps to them.
- **Refusals name their rule.** A refused action returns the code of the rule that refused it (for example `hard.thermal-runaway`) and the fix. The codes are typed constants in `internal/refusal`, each with a kind that sets the HTTP status, and they are kept stable because the UI, tests and exports depend on them.

## Edge cases, decided

- **Zero denominators.** A ratio metric with nothing to count shows "no data" and no verdict, never 0 % or 100 %.
- **Reproduction tolerance.** A design version reproduces a recorded trace when the normalised RMS error of the compared channel is at most 5 % of the recorded range (`validation.reproductionTolerancePercent`).
- **Realistic fault limits.** Residual voltage 0–0.9 pu, voltage step ±0.1 pu, durations 1 ms–1 h, offsets 0–4 h, SoC bias ±20 %, delays 0–2 h, flexibility request duration 1–4 h (`sim.SweepLimits`, also shown in the UI).
- **Sweep timeout.** 30 s of wall clock. On timeout the sweep is marked incomplete and its partial runs are discarded.
- **Every workspace pinned.** Creating a new one is refused with a message naming the fix (unpin one).
- **A failing self-test.** An assertion edit whose known-good trace doesn't pass, or whose known-bad trace doesn't fail, is refused.
- **Stale explanations.** Each UCA, loss scenario and experiment carries a note on why it went stale, editable on the Traceability page and filled in automatically when a tier proposal moved after confirmation.
- **Scope.** Postmortems are edited as structured JSON, and COMTRADE import covers analog channels only.

## Verification

```bash
make test   # go vet, go test -race ./..., tsc, vitest
make lint   # gofmt and go mod tidy leave no diff
make e2e    # Playwright against the real binary, including axe WCAG 2.2 AA scans in light and dark mode
```

CI (`.github/workflows/ci.yml`) runs gofmt, the tidy check, vet, staticcheck, `go test -race`, the web build and vitest on every push.

What the tests cover:

- **Assertion evaluator.** Boundary cases exactly at the delay bound and the hold time, a property test against a brute-force millisecond reference, and the self-tests.
- **Simulator.**
  - Determinism per seed, and concurrent runs isolated on the bus.
  - A 0.5 pu, 150 ms voltage dip rides through, and an 800 ms dip trips.
  - Stale telemetry breaches the state-of-charge floor without the freshness check.
  - A late setpoint discharges after the window unless expired setpoints are rejected.
  - The sweep cap, timeout and limits, and that the bus has no network listener.
- **Domain layer.**
  - Edit → recompute in under 2 s, and stale → re-analyse back to zero stale in under 60 s.
  - Safety-rule edits wait for a controls engineer, and hard rules hold through edits, cleared flags and import.
  - The promotion gate: hand-entered evidence never counts, imported records need confirmation, and a moved head means re-run.
  - Edit rights, CUE refusals with line numbers, deploy-safety holds, isolation, persistence, export/import round trip, atomic import refusal, reset, capacity, eviction, expiry and COMTRADE import.
- **API and server.** Server-side refusals for controls the UI hides, the rate limit (429), the import size cap, SSE change events, readiness, request IDs, limiter eviction and configuration parsing.
- **Seed integrity.** The committed fixture equals a fresh deterministic regeneration, references resolve, and every seeded number carries a source.

## How this was built

I built this with AI assistance, and I want to be plain about how.

- **My part.** I chose the problem from a Staff SRE posting at a grid-aware data center company and my reading of grid-interactive operations, wrote and refined the product brief, and made the product and design decisions: the tier model, the human-confirmation rule, the personas, the edge cases above, what to cut, and the visual redesign after usability feedback.
- **The AI's part.** Most of the code was written by Claude (Anthropic) through a staged agent pipeline: product brief, design, implementation, then QA against the brief.
- **Checking it.** Every change had to pass the full test suite, including the race detector and accessibility scans. Independent review passes, each instructed to act as a skeptical staff engineer, covered security, readability and Go and React idioms, and their findings were fixed before release.

The design documents are in `docs/product/`. The identifiers in them (R10, R62 and so on) are the brief's requirement numbers.

## Layout

`cmd/` binaries · `internal/` domain packages · `specs/` CUE · `fixtures/seed/` seed bundle (edit only through `make seed` or in-app export) · `exports/` generated OpenSLO and Prometheus files (regenerate, never hand-edit) · `web/` frontend · `docs/` design inputs, not shipped in the image.

## License

MIT. See `LICENSE`.
