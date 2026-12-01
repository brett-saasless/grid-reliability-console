# Grid Reliability Console

A work sample of what a Staff SRE (software infrastructure) at a grid-interactive data center developer might build in the first year. It is an STPA-grounded test-tier framework with a Go chaos-twin simulator, built as a product seed. **Every company, site, utility, person and number is fictional.** The data belongs to "Fenmoor Compute (fictional)". No real equipment, protocol endpoint or utility is connected, and nothing in the app reads or calls Agent-C.

The app traces one chain:

control structure → unsafe control action → loss scenario → human-confirmed tier → chaos-twin experiment → temporal assertion result → design change → evidence

## Run it

**Try it in your browser, free:** [![Open in GitHub Codespaces](https://github.com/codespaces/badge.svg)](https://codespaces.new/brett-saasless/grid-reliability-console?quickstart=1). GitHub builds the app on your own Codespaces allowance (a GitHub login, about three minutes the first time) and opens it in a new tab. AskMe is off there because it needs the owner's API key.

| How | Command | Then open |
|---|---|---|
| One command (local) | `make run` (builds the frontend and the binary, serves on :8080) | http://localhost:8080 |
| GitHub Codespaces | the button above (`.devcontainer/` builds with `make build` and starts the server) | the forwarded port 8080 tab |
| Docker | `docker build -t gridrc . && docker run -p 8080:8080 -v gridrc:/data gridrc` | http://localhost:8080 |
| Dev | `make dev` (Go API on :8080 + Vite on :5173, proxied) | http://localhost:5173 |
| Hosted (Railway) | Deploy this repo on Railway; see [Hosted on Railway](#hosted-on-railway) | the Railway URL |

Requirements: Go 1.26 and Node 24. If Go is not on PATH, `make` uses a toolchain in `.toolchain/`.

### Hosted on Railway

`railway.json` builds the `Dockerfile`, runs one replica and health-checks `/healthz`. In the Railway dashboard:

1. **New project → Deploy from GitHub repo**, and pick this repository (grant Railway's GitHub app access if it is private).
2. **Add a Volume** to the service, mounted at `/data`. Workspaces are SQLite files there; without it they vanish on every deploy.
3. **Variables:** `GRIDRC_MODE=hosted`, `GRIDRC_DATA_DIR=/data`, `GOMEMLIMIT=300MiB`, `GRIDRC_MAX_WORKSPACES=50`, `GRIDRC_IDLE_DAYS=30`, `GRIDRC_SIM_JOBS=2`, `GRIDRC_SWEEP_TIMEOUT_S=30`, `GRIDRC_EDITS_PER_MINUTE=60`, `GRIDRC_IMPORT_MAX_MB=5`, `GRIDRC_MAX_LOADED=8`, `GRIDRC_TRUST_PROXY=1`. Railway sets `PORT` itself. For AskMe, also add `GRIDRC_ASKME_API_KEY` as a sealed variable.
4. **Settings → Networking → Generate Domain.**

Keep it at **one replica**: workspaces live on one volume with in-memory state, so a second replica would split them. The memory settings assume about 512 MB; raise `GOMEMLIMIT` with a larger plan. `fly.toml` remains as an alternative host config.

Press **Start my workspace** on the landing page. Opening a link never creates a workspace. Each workspace is a private SQLite copy of the seed, at an unguessable `/w/<id>` link. A fresh link acts as the SRE persona; switch personas (mock sign-in, no password) from the top bar.

### AskMe

The **AskMe** button next to the persona opens a side panel that answers questions about this app and its code, using Claude Sonnet 5.5 through the Anthropic API. It is narrow on purpose:

- **Scope.** It answers only from `internal/askme/knowledge.md`: the README, brief, design, implementation notes, domain pack and a one-line-per-file code map (`make askme` regenerates it; a test fails if it is stale). Off-topic questions get a pointer to the visitor's own AI assistant.
- **No tools.** The model is given no tools, so a hijacked conversation can only produce text: it cannot call this app's API, read files or browse. The key stays on the server.
- **Spend.** A shared budget per rolling five hours and per day (`GRIDRC_ASKME_TOKENS`, `GRIDRC_ASKME_DAILY_TOKENS`), weighted by price. Each answer books its worst-case cost before it starts, so a visitor who hangs up mid-answer still pays for it. Limits: 40 questions per hour per visitor address and per workspace, 10 new workspaces per address per hour (hosted), two answers at a time, 2,000 output tokens per answer, and size limits on every conversation, including answers the browser sends back. The docs are prompt-cached, so a repeat question pays a tenth for them.
- **Privacy.** The conversation lives in the browser panel. The server stores none of it and logs no question text.

It is off unless `GRIDRC_ASKME_API_KEY` is set. A Claude subscription cannot power a public site; it needs an API key from the Anthropic Console. The default budget is an estimate: Anthropic does not publish how many tokens a subscription's five-hour window holds.

### Configuration (environment variables)

| Variable | Default | Meaning |
|---|---|---|
| `PORT` | 8080 | HTTP port |
| `GRIDRC_MODE` | `local` | `hosted` turns on eviction, idle expiry and rate limits |
| `GRIDRC_DATA_DIR` | `data` | per-workspace SQLite files and `index.json` |
| `GRIDRC_MAX_WORKSPACES` | 50 | stored workspace cap (keep-pinned ones are exempt from eviction) |
| `GRIDRC_IDLE_DAYS` | 30 | idle workspaces are deleted after this many days; stated up front, with no advance notice (no channel to send one) |
| `GRIDRC_METRICS_ADDR` | `127.0.0.1:9464` | Prometheus `/metrics` listener; loopback addresses only, never on the public port |
| `GRIDRC_SIM_JOBS` | 2 | simulation jobs at once across the machine |
| `GRIDRC_SWEEP_TIMEOUT_S` | 30 | wall-clock timeout after which a sweep is marked incomplete |
| `GRIDRC_EDITS_PER_MINUTE` | 60 | per-workspace write limit (hosted only) |
| `GRIDRC_ASKME_API_KEY` | unset | Anthropic API key for AskMe; unset means AskMe is off and its button is hidden. Set it as a secret, never in a committed file |
| `GRIDRC_ASKME_MODEL` | `claude-sonnet-5-5` | model AskMe calls |
| `GRIDRC_ASKME_TOKENS` | 500000 | AskMe's budget per rolling five hours, shared by all visitors, in input-token equivalents (output counts 5x, cache writes 1.25x, cache reads 0.1x); about $1 at Sonnet 5.5 prices |
| `GRIDRC_ASKME_DAILY_TOKENS` | 1000000 | the same, per rolling day (about $2; so at most about $60 a month) |
| `GRIDRC_TRUST_PROXY` | unset | `1` reads the visitor's address from the host's proxy headers for per-visitor limits; set it only behind Railway or Fly |
| `GRIDRC_ASKME_REPO_URL` | the public GitHub repo | where AskMe's file links point |
| `GRIDRC_IMPORT_MAX_MB` | 5 | import size cap |
| `GRIDRC_MAX_LOADED` | 8 | workspaces kept open in memory (LRU) |

## Architecture

One Go binary (`cmd/server`) holds the API, the simulator, the assertion evaluator, the tier engine and an embedded NATS server. The React frontend is embedded too.

| Package | Role |
|---|---|
| `internal/sim` | Chaos-twin simulator of one fictional building: load, BESS (SoC and a lumped thermal model), ramp-limited PCS with grid-forming ride-through, EMS, Modbus-like telemetry bridge, dispatch gateway, owned services. It runs on a virtual clock that steps 1 ms around disturbances and 100 ms elsewhere, and is deterministic per seed. It holds the 14 fault kinds, the sweeps (≤ 200 runs, realistic limits) and replay of recorded traces. |
| `internal/bus` | Real NATS server in-process with `DontListen`, core NATS only. Setpoints, acks and telemetry travel over it in lockstep with the virtual clock, on per-workspace, per-run subjects. |
| `internal/assert` | Temporal assertions: trigger → within delay bound → response holds for T. They use sample-and-hold semantics, return inconclusive (never pass) when a hold window runs past the trace end, and each has known-good and known-bad self-tests. |
| `internal/tiers` | Rules propose software chaos, GameDay or simulation-only with reasons. A human confirms. The R10 hard rules (thermal runaway, OT zone) and the controls/EE role rule are enforced here. |
| `internal/designofrecord` | Versioned design of record: re-validation against stored traces (NRMSE tolerance), the R23/R64 fidelity gate, gated promotion and the head-moved refusal. |
| `internal/recompute` | Derives proposals, stale flags (by dependency content hashes), hazard and UCA coverage, scorecards, budgets and deploy-safety state, plus the per-edit change list. |
| `internal/workspace` | The domain layer every write goes through (UI, API, import). It covers edit rights by persona, CUE validation, invariants, SQLite persistence, audit, import/export (JSON, CSV, COMTRADE), presets, reset and the workspace manager (caps, pins, expiry, LRU). |
| `internal/slo`, `internal/evidence`, `internal/deploysafety` | Burn-rate math and OpenSLO/Prometheus export; the evidence ledger and COMTRADE; the deploy-safety policy. |
| `specs/*.cue` | Parameters (unit, range, source), entity schemas, the SLO schema, burn-rate alert pairs and hard rules. They are loaded at boot and every edit is unified against them. |
| `internal/seedgen`, `cmd/seedgen` | Builds `fixtures/seed/seed.v1.json`. It generates the "recorded" traces with an analytic model independent of the twin, then drives the real domain operations: runs, a promotion, a direct edit, tier confirmations, re-analyse. |
| `web/` | React + TypeScript (Vite), with plain CSS tokens, IBM Plex Sans and Mono, light and dark modes, and SVG graphs with keyboard navigation. SSE updates highlight what each edit changed. |

## Decisions on the brief's open gaps

- **G1, zero denominators.** A ratio metric with nothing to count shows "no data" and no verdict, never 0 % or 100 %.
- **G2, tolerance.** A version reproduces a trace when the normalised RMS error of the compared channel is ≤ 5 % of the recorded range. The tolerance is a design-of-record parameter (`validation.reproductionTolerancePercent`).
- **G3, realistic limits.** Residual voltage is 0–0.9 pu, voltage step ±0.1 pu, durations 1 ms–1 h, offsets 0–4 h, SoC bias ±20 %, delays 0–2 h, and DR duration 1–4 h (`sim.SweepLimits`, also in the UI).
- **G4, what to cut.** Nothing in the hero was cut. The support modules are lighter: CAST postmortems are edited as structured JSON, and COMTRADE import covers analog channels only.
- **G5, sweep timeout.** 30 s wall clock (`GRIDRC_SWEEP_TIMEOUT_S`). On timeout the sweep is marked incomplete and its partial runs are discarded.
- **G6, all 50 pinned.** New workspace creation is refused with `R61.capacity`, naming the fix (unpin one).
- **G7, self-test failure.** An assertion edit whose known-good trace does not pass, or whose known-bad trace does not fail, is refused with `R21.self-test`.
- **G8, stale explanations.** Each UCA, loss scenario and experiment has a `staleNote`, editable on the Traceability page. Re-analyse fills it automatically when a tier proposal moved since confirmation.

## Verification

```bash
make test   # go vet, go test -race ./..., tsc, vitest
make e2e    # Playwright against the real binary: hazard walk, edit→recompute, refusals, roles, reset, axe WCAG 2.2 AA (light + dark)
```

What the tests cover:

- **Assertion evaluator.**
  - Boundary cases exactly at the delay bound and the hold time.
  - A property test against a brute-force millisecond reference.
  - Self-tests.
- **Simulator.**
  - Determinism per seed, and concurrent runs isolated on the bus.
  - The canonical 0.5 pu / 150 ms dip rides through and an 800 ms dip trips.
  - Stale telemetry breaches the floor without the freshness check.
  - A late setpoint discharges after the window unless expired setpoints are rejected.
  - The sweep cap, timeout and limits.
  - No NATS listener.
- **Domain layer.**
  - The seed lands on the R60 shape.
  - Edit → recompute in under 2 s, and stale → re-analyse back to 0 stale in under 60 s.
  - Safety-rule edits wait for controls/EE.
  - Hard rules hold through edits, clearing flags and import.
  - The promotion gate: hand-entered evidence never counts, imported records need confirmation, head moved means re-run.
  - Edit rights, SLO CUE refusals with line numbers, and deploy-safety holds.
  - Workspace isolation, persistence, export/import round trip, atomic multi-row import refusal, and reset.
  - Capacity, eviction and expiry.
  - COMTRADE import.
- **API.**
  - Server-side refusals for controls the UI hides.
  - The rate limit (429), the import size cap, and SSE change events.
- **Seed integrity.** The committed fixture equals a fresh deterministic regeneration, references resolve, and every seeded number carries a source.

The memory check was 5 active hosted workspaces, each re-analysing through the 2-job queue, in a 512 MB container: about 77 MiB peak.

## Layout

`cmd/` binaries · `internal/` domain packages · `specs/` CUE · `fixtures/seed/` seed bundle (edit only through `make seed` or in-app export) · `exports/` generated OpenSLO and Prometheus files (regenerate, never hand-edit) · `web/` frontend · `docs/` build-time inputs, not shipped in the image.
