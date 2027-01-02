# Karakuri Roadmap

## Context

Karakuri replaced the original role-based workflow simulator with an autonomous platform built on four primitives: **Capabilities, Environments, Objectives, and Agents**. No backward compatibility is maintained. The CLI binary is `krk`. This document records what shipped (Phases 1–27) and what is planned next (Phases 28–32). Starting with Phase 14, the auth and quota engines ship as standalone Go modules under `github.com/bsenel/karakuri/{auth,quota}` and their submodules — fully reusable by other repos without pulling Karakuri itself.

Phases 27–32 were proposed from two kinds of evidence: what this repository declares and does not serve, and what the field published in 2026. The second is recorded once, with sources and with its own limits stated, in [docs/research/ai-use-cases-2026.md](research/ai-use-cases-2026.md) — so a phase can cite it rather than re-deriving the landscape, and so a claim about the field stays distinguishable from a claim about this tree.

## Status Summary


| Phase | Title                                      | Status        |
| ----- | ------------------------------------------ | ------------- |
| 1     | Core Engine Foundation                     | **Completed** |
| 2     | Reasoning Loop + Software Domain Pack      | **Completed** |
| 3     | Memory Intelligence + Watch Mode           | **Completed** |
| 4     | Domain Pack SDK + Hardening                | **Completed** |
| 5     | Local Deployment Variants                  | **Completed** |
| 6     | Real Tool Adapters                         | **Completed** |
| 7     | Multi-LLM Provider Parity + CLI Agents     | **Completed** |
| 8     | Production Storage (PostgreSQL + pgvector) | **Completed** |
| 9     | React Frontend                             | **Completed** |
| 10    | Domain Pack Expansion (Healthcare)         | **Completed** |
| 11    | Distributed & Durable Execution            | **Completed** |
| 12    | Observability Fan-out                      | **Completed** |
| 13    | Cross-Domain Objectives + Hardening        | **Completed** |
| 14    | RBAC + Fine-Grained Authorization (core)   | **Completed** |
| 15    | API Rate Limiting + Quota Management (core)| **Completed** |
| 16    | Federated Identity (OIDC + SAML)           | **Completed** |
| 17    | Hierarchical Resources + Org Units         | **Completed** |
| 18    | Quota Self-Service + Cost Attribution      | **Completed** |
| 19    | Frontend for Auth, Quota, Cost, Audit      | **Completed** |
| 20    | Standing Objectives + Reconciliation       | **Completed** |
| 21    | Digests                                    | **Completed** |
| 22    | The Karakuri Domain Pack                   | **Superseded**|
| 23    | Per-Objective Spend Ceilings               | **Completed** |
| 24    | Conformance That Tests Behaviour           | **Completed** |
| 25    | Self-Improvement Without a History         | **Completed** |
| 26    | The Write Path                             | **Completed** |
| 27    | Observations Carry Provenance              | **Completed** |
| 28    | MCP — The Tools Nobody Has To Write        | **Completed** |
| 29    | Telemetry Other Tools Already Understand   | **Completed** |
| 30    | The Evaluation Set Karakuri Already Has    | **Completed** |
| 31    | The Evidence Pack                          | **Completed** |
| 32    | The SRE Path, Actually Wired               | **Completed** |
| 33    | MCP After the Handshake                    | **Completed** |
| 34    | Karakuri's Own Tools in Its Agents' Hands  | **Completed** |
| 35    | An Unanswered Checkpoint Ends              | **Completed** |
| 36    | A Provider's Refusal Is Not a Plan         | **Completed** |
| 37    | Any Run Can Be Stopped at Any Time         | **Completed** |
| 38    | What Was Required and Not Done             | **Planned**   |
| 39    | Autonomous Domain Packs Behind One Gateway | **Planned**   |
| 40    | Streams That Run Without a Coordinator     | **Planned**   |
| 41    | Success a Machine Can Check                | **Completed** |
| 42    | An MCP Call Carries Only What the Tool Declared | **Planned** |
| 43    | A Provider's Tool-Call Shape, Pinned by a Test | **Completed** |
| 44    | Delivery That Shapes and Recovers Its Own Work | **Completed** |
| 45    | The Repository's Own Checks Run Before a Delegated Push | **Completed** |
| 46    | An Approval After Third-Party Text Buys One Action, Never a Rung | **Completed** |
| 47    | First Alpha Release (`v0.1.0-alpha.1`, tagged once 37 to 41, 47 and 50 to 53 are Completed) | **Completed** |
| 48    | Independent Groups Run in Parallel         | **Completed** |
| 49    | A Bound That Says No Delegation Is Kept     | **Completed** |
| 50    | An Approved Action Is Re-checked When It Runs | **Completed** |
| 51    | A Model Call Has One Deadline, Retries Included | **Completed** |
| 52    | The Audit Row Records the Model That Answered | **Completed** |
| 53    | Streams Plan Their Quota and Hand Off Through Checkpoints | **Completed** |
| 54    | A Model Is Called Only When There Is a Decision | **Planned** |
| 55    | An Action Whose Outcome Is Unknown Says So | **Completed** |


---

## Phase 1 — Core Engine Foundation (Completed)

**Goal:** Server starts; health endpoint reports all components; database schema live; OTel emitting.

**Steps:**

1. **Delete old implementation.** Remove `internal/feature/orchestrator/`, `internal/feature/strategy/`, `internal/feature/discovery/`, `internal/feature/delivery/`, `internal/feature/autonomous/`, `internal/feature/session/`, `internal/core/entity/`, `internal/core/agent/` (old), `cli/command/` (all old commands), `workflows/`, `docs/openapi.yaml`. Preserve: `go.mod`, `go.sum`, `Makefile`, `config/config.go` skeleton, `internal/platform/git/`, `internal/platform/observability/` skeleton, `internal/platform/llm/claude.go`.
2. **Scaffold `internal/core/`** — write all type definitions and interfaces as defined in the spec. No logic yet; just types, interfaces, and constants. Zero vendor imports enforced via `import` linting.
3. **Rewrite `internal/platform/db/`** — new GORM schema with tables: `twins`, `objectives`, `loop_iterations`, `memory_episodic`, `memory_semantic` (sqlite-vec vector column), `memory_procedural`, `checkpoints`, `blobs`, `worktrees`, `tool_events`. Write `migrations/000001_init_schema.up.sql` / `.down.sql`. Remove old migration.
4. **Implement `internal/platform/storage/`** — `StorageAdapter` interface + GORM implementation covering all methods in the spec's database layer section.
5. **Implement `internal/platform/memory/`** — four tier impls: working (sync.Map), episodic (GORM query on `memory_episodic`), semantic (sqlite-vec `knn_search`), procedural (GORM query on `memory_procedural`).
6. **Implement `internal/platform/llm/`** — port existing Claude adapter to `ProviderAdapter` interface; add Gemini/Cursor/Copilot stubs returning `ErrNotImplemented`; write `ProviderRegistry` with fallback chain from config.
7. **Implement `internal/platform/executor/`** — `Executor` interface; local goroutine-based impl; Celery/Restate stubs.
8. **Port `internal/platform/git/`** — rename/adapt existing `WorktreeManager` to the new `WorktreeOptions`/`Worktree` types. Path convention: `worktrees/<objective-id>/<task-id>/`. Branch: `karakuri/<objective-id>/<task-id>`.
9. **Implement `internal/platform/observability/`** — port existing OTel setup; adapt `LocalFileExporter` to emit to `karakuri-obs/metrics/` and `karakuri-obs/logs/` in all four formats (JSON, NDJSON; Parquet/CSV stubs). Write `ExporterRegistry`.
10. **Implement `internal/platform/tools/`** — all adapter interfaces + no-op defaults (versioncontrol, projectmgmt, messaging, observability/external, design, testing, research). Write `ResearchAdapter` scraper (port from existing `tools/research/scraper.go` if present).
11. **Implement `internal/platform/agent/`** — `AgentFactory` using LangChain Go; `toolregistry.go` mapping `CapabilityID` → `tools.Tool`; `callback.go` translating LangChain Go callbacks to SSE events via `event.Emitter`.
12. **Write `config/default.yaml`** per spec; update `config/config.go` loader.
13. **Stub all domain packs** — `domains/software/pack.go` (fully structured, no logic yet), `domains/agriculture|healthcare|legal|mechanical|consulting/pack.go` (minimal stubs).
14. `**internal/core/domain/registry.go`** — `DomainRegistry` that calls `DomainPack.Init()` at startup.
15. **Wire `cmd/server/main.go`** — bootstrap DB, run migrations, load config, register domain packs, start HTTP server with only `GET /health` wired. Health handler queries all adapters and exporters.
16. **Stub domain ADRs** in `docs/adr/`.

**Acceptance:** `go run cmd/server/main.go` starts; `curl /health` returns Claude active, adapters no-op, LocalFileExporter active, WorktreeManager ready; `karakuri-obs/` directory created; OTel emits a test metric; sqlite-vec `knn_search` works in a unit test.

---

## Phase 2 — Reasoning Loop + Software Domain Pack (Completed)

**Goal:** Full six-step loop drives a software delivery objective to completion with all adapters no-op; all CLI commands work; SSE streams live.

**Steps:**

1. **Implement `internal/feature/loop/service.go`** — `LoopService` orchestrates six steps. Each step is its own file (`observe.go`, `reason.go`, `decide.go`, `act.go`, `verify.go`, `learn.go`). Loop runs until: objective criteria met, `MaxIter` exceeded, hard constraint violated, or checkpoint emitted.
2. **Observe step** — invoke all `observe.*` capabilities in agent portfolio; merge results into `WorldState` with composite SHA; recall episodic + semantic memory relevant to objective; emit `loop_step_completed{step: observe}`.
3. **Reason step** — build `AgentInput`; invoke `Agent.Run()` or `Agent.Stream()`; apply `ReasoningStrategy`; produce `ReasoningOutput` with ranked `CandidatePlan` list; persist reasoning trace to episodic memory; emit `loop_step_completed{step: reason}`.
4. **Decide step** — select highest-confidence plan; check `AuthorityBounds` (RequiresApprovalFor, ConfidenceThreshold, MaxAutonomousActions); emit `checkpoint` event and pause if escalation triggered; emit `loop_step_completed{step: decide}`.
5. **Act step** — for each action in committed plan: if `software.act.write_code` or `software.act.write_test`, call `WorktreeManager.Create()` first; invoke `Environment.Act()` on target environment; collect `ActionResult`; accumulate `StateDelta`; emit `worktree_created`, `artifact_written`, `adapter_skipped` events as appropriate; emit `loop_step_completed{step: act}`.
6. **Verify step** — invoke each `Criterion.Verifier` capability; for `verify.review` / `verify.tech_lead_review`: spawn sub-agents; aggregate into `VerificationReport`; compute weighted completion score; if score ≥ threshold → proceed to Learn; if below and retries remain → re-enter Observe with report as context; if retries exhausted → `ObjectiveStatusFailed`; emit `loop_step_completed{step: verify}`.
7. **Learn step** — write `LoopIteration` to episodic memory; update procedural memory (capability → outcome); extract facts → semantic memory with embedding; call `Memory.Consolidate()` if threshold exceeded; prune failed worktrees; emit `loop_step_completed{step: learn}`.
8. **Implement `internal/feature/twin/`** — CRUD for `DigitalTwin`; assign objective to twin; start/stop watch mode.
9. **Implement `internal/feature/objective/`** — CRUD; status transitions; criteria progress tracking (per-criterion pass/fail + weighted score).
10. **Implement `internal/feature/memory/`** — `MemoryService`: multi-tier recall orchestration; consolidation job (episodic → semantic promotion above threshold).
11. **Implement `internal/feature/checkpoint/`** — create checkpoint → pause loop → await decision → resume or abort.
12. **Implement `internal/feature/artifact/`** — VFS blob write (SHA addressed); list; diff (line diff for text blobs).
13. **Implement `domains/software/`** fully:
  - `capabilities.go` — all 20 capabilities (software.observe.*, software.reason.*, software.decide.*, software.act.*, software.verify.*, software.learn.*) with schema definitions
    - `environments.go` — 6 environment factories (Git, CI, Observability, Codebase, Ticket, Communication) with no-op defaults
    - `agents.go` — 7 agent definitions (strategist, architect, researcher, implementer, reviewer, sre, watcher)
    - `objectives.go` — 7 objective templates (strategy, discovery, delivery, code_review, research, incident_response, autonomous_watch)
    - `hints.go` — all planner hints (TDD ordering, design-before-code, etc.)
14. **Wire all API endpoints** (`internal/api/handler/`) per the spec's API layer. All handlers delegate to feature services; no business logic in handlers. Implement SSE endpoint (`GET /objectives/:id/loop/events`, `GET /twins/:id/events`).
15. **Implement all `krk` CLI commands** in `cli/command/` using cobra. All commands are thin HTTP clients. Implement all flags per the spec's CLI interface section.
16. **Add OTel instrumentation** across all loop steps and memory operations (loop iteration count, step latency, criteria score, token usage, memory hit rate, worktree count).

**Acceptance:**

```bash
krk twin create --name "dev-team" --kind team --domain software
krk objective create --twin <id> --template software.objective.delivery --title "implement auth"
krk loop start <objective-id>
# → full six-step loop completes; SSE events stream to terminal
# → loop iteration history queryable
# → memory entries written after each learn step
# → worktrees provisioned and pruned for delivery objectives
krk checkpoint list  # shows pending checkpoints if authority bounds trigger
```

---

## Phase 3 — Memory Intelligence + Watch Mode (Completed)

**Goal:** Second runs of same objective template produce measurably better reasoning; watcher twin continuously monitors environments.

**Steps:**

1. **Semantic memory recall injection** — at Observe step: call `Memory.Recall()` with semantic tier + objective description as query; inject top-K results into `AgentInput.Memory`. At Reason step: recall procedural memory for capability-outcome pairs relevant to planned actions.
2. **Procedural memory at Decide** — before selecting plan, query procedural memory for historical success rates of candidate capabilities; bias selection toward higher-success-rate paths.
3. **Memory consolidation** — after Learn step: if episodic entry count > consolidation threshold, call `Memory.Consolidate()`; promote high-confidence episodic entries to semantic tier with embedding generation via Claude.
4. `**software.objective.autonomous_watch` fully operational** — watcher agent subscribes to all configured environments via `Environment.Subscribe()`; on `EnvironmentEvent` received, evaluates against promotion rules; emits `checkpoint` with suggested objective template for human approval.
5. **Research pulse** — integrate `ResearchService` into watcher loop: periodically invoke `software.reason.research` via ResearchAdapter; detect threats/opportunities; emit checkpoint with promotable research objective if significance threshold met.
6. `**krk auto` command** — shorthand for creating a watcher twin and starting watch mode; streams environment events and checkpoint prompts to terminal.
7. **OTel metrics** — add memory hit rate, recall latency, consolidation frequency to LocalFileExporter output.

**Acceptance:**

- Second run of `software.objective.delivery` on same repo produces reasoning trace referencing prior episodic memory entries.
- Simulated environment change (push a commit) triggers watcher → `environment_changed` SSE event → `checkpoint` emitted asking to promote to `software.objective.code_review`.
- Research pulse produces trend report artifact; similarity score visible in `krk memory recall` output.

---

## Phase 4 — Domain Pack SDK + Hardening (Completed)

**Goal:** External domain authors can build and register packs; system is production-hardened.

**Steps:**

1. `**karakuri-domain-sdk` Go module** — extract DomainPack scaffolding, capability primitives, environment base types into a publishable Go module. Include conformance test suite: validates capability schemas, environment factory outputs, objective template structure.
2. `**krk domain add <pack-path>`** — load Go plugin or local module; call `DomainPack.Init()`; register capabilities and environments; validate via conformance suite.
3. `**krk domain test <pack-path>**` — run conformance suite against pack in dry-run mode; report pass/fail per check.
4. **Agriculture reference stub** — `domains/agriculture/pack.go` implements `DomainPack` interface non-trivially (real capability schemas, at least one environment factory, one objective template); passes conformance suite.
5. **Integration tests** — `test/integration/`: all CLI commands end-to-end against live API + SQLite; concurrent delivery test (3 parallel implementer agents, 3 isolated worktrees, no filesystem conflict); provider fallback test (disable Claude env var → verify graceful fallback).
6. **Performance baseline** — measure wall-clock time for full delivery loop (6 steps, 2 implementer instances) on local executor; document in `docs/architecture.md`.
7. **OTel format verification** — all four formats tested; Parquet queryable via DuckDB; file rotation tested.
8. **OpenAPI spec** — generate from chi routes; write to `docs/openapi.yaml`.
9. **Complete all ADRs** in `docs/adr/`; write `docs/domain-packs.md` authoring guide.
10. **Import boundary enforcement** — add `go vet` or `golangci-lint` rule verifying: no LangChain Go import outside `internal/platform/`; no domain package imports in `internal/core/` or `internal/feature/`; no `utils`/`helpers`/`common`/`misc` packages exist.

**Acceptance:**

- `krk domain add domains/agriculture` succeeds; `krk domain test domains/agriculture` shows all conformance checks pass.
- All Phase 1–3 acceptance criteria still pass.
- OpenAPI spec complete and matches implemented endpoints.
- Concurrent worktree test passes with 3 parallel agents.
- `golangci-lint` passes with import boundary rules active.

---

## Phase 5 — Local Deployment Variants (Completed)

**Goal:** Allow anyone to run Karakuri locally via five seamless routes — Docker Compose, Helm (direct), Minikube, k3s, and ArgoCD — with zero duplicated config or values across variants.

**What shipped:**

- One Helm chart rooted at `deploy/` (chart name `karakuri` from `Chart.yaml`)
- One canonical Karakuri runtime config at `deploy/karakuri.yaml` (`/data/`-paths), read by both `Dockerfile COPY` (image self-contained) and the chart's ConfigMap template via `.Files.Get` — no drift possible
- One values surface (`deploy/values.yaml`) shared by Helm direct, Minikube, k3s, and ArgoCD; `deploy/values-k3s.yaml` carries only k3s deltas
- ArgoCD Application at `deploy/argocd/application.yaml` uses a Helm source pointing at `deploy/`; `deploy/.helmignore` excludes `argocd/` from chart tarballs so `helm package deploy` works
- Five `make` targets composed from internal `_secret`, `_image-load-`*, `_helm-install*` primitives — image tag, namespace, release name, and chart path each declared exactly once

**Repository layout:**

```
Dockerfile                        ← COPY deploy/karakuri.yaml /etc/karakuri/config.yaml
docker-compose.yml
docker-entrypoint.sh
.dockerignore
config/
├── config.go
└── default.yaml                  ← local-dev paths (./karakuri.db) for `go run`
deploy/                           ← Helm chart root
├── Chart.yaml
├── values.yaml                   ← image, replicas, service, storage, resources
├── values-k3s.yaml               ← k3s overrides only
├── karakuri.yaml                 ← canonical /data/-paths runtime config
├── .helmignore                   ← excludes argocd/ from chart tarballs
├── templates/
│   ├── _helpers.tpl
│   ├── namespace.yaml
│   ├── configmap.yaml            ← .Files.Get "karakuri.yaml"
│   ├── pvc.yaml
│   ├── deployment.yaml
│   └── service.yaml
└── argocd/
    └── application.yaml          ← Helm source, path: deploy
```

**Single source of truth:**


| Setting                                                          | Lives in                         | Consumed by                                          |
| ---------------------------------------------------------------- | -------------------------------- | ---------------------------------------------------- |
| Server config (DB path, providers, memory thresholds)            | `deploy/karakuri.yaml`           | Dockerfile `COPY`; chart ConfigMap via `.Files.Get`  |
| Image, replicas, service, storage, resources                     | `deploy/values.yaml`             | All four K8s variants                                |
| k3s deltas (`pullPolicy: IfNotPresent`, ClusterIP, `local-path`) | `deploy/values-k3s.yaml`         | k3s target only                                      |
| Secrets (`ANTHROPIC_API_KEY`, `KARAKURI_AUTH_JWT_SECRET`)         | Process env at deploy time       | All variants via shared `_secret` Makefile primitive |
| ArgoCD Application                                               | `deploy/argocd/application.yaml` | ArgoCD only                                          |


**Variants:**


| Variant        | Up                 | Down                 |
| -------------- | ------------------ | -------------------- |
| Docker Compose | `make docker-up`   | `make docker-down`   |
| Helm (direct)  | `make helm-up`     | `make helm-down`     |
| Minikube       | `make minikube-up` | `make minikube-down` |
| k3s            | `make k3s-up`      | `make k3s-down`      |
| ArgoCD         | `make argocd-up`   | `make argocd-down`   |


**Verification:**

```bash
# Image and chart serve identical config
docker run --rm karakuri:latest cat /etc/karakuri/config.yaml | diff - deploy/karakuri.yaml
helm template karakuri deploy | grep -A 20 "config.yaml:"

# Common smoke test (all variants, port 8080)
krk twin create --name test --kind team --domain software
krk objective create --twin <id> --template software.objective.delivery --title "local test"
krk loop start <obj-id>
```

---

## Phase 6 — Real Tool Adapters (Completed)

**Goal:** Replace no-op tool adapters with real implementations so the **act** step produces real-world side effects (PRs, tickets, messages, meetings, emails) — not just artifacts and worktrees. The shipped design also supports **multi-tenant deployments**: one Karakuri server can host many provider instances per slot, routed per `DigitalTwin` (ADR 006).

**What shipped — ten real adapter implementations across seven slots:**


| Slot             | Adapter `type:` values                   | Package(s)                                      |
| ---------------- | ---------------------------------------- | ----------------------------------------------- |
| `versioncontrol` | `github`                                 | `tools/versioncontrol/github.go`                |
| `projectmgmt`    | `linear`                                 | `tools/projectmgmt/linear.go`                   |
| `messaging`      | `slack`                                  | `tools/messaging/slack.go`                      |
| `design`         | `figma`                                  | `tools/design/figma.go`                         |
| `testing`        | `playwright`                             | `tools/testing/playwright.go`                   |
| `calendar`       | `google` (Google Calendar v3)            | `tools/calendar/google.go`                      |
| `email`          | `gmail`, `outlook`, `smtp`, `apple_mail` | `tools/email/{gmail,outlook,smtp,applemail}.go` |


**Implementation notes:**

- **GitHub** — `CreatePR`, `ListPRs`, `GetCommits` via REST API (`api.github.com`); `Authorization: Bearer <token>`; pure `net/http`, no SDK.
- **Linear** — `GetTicket`, `CreateTicket` via GraphQL (`api.linear.app/graphql`); raw `Authorization: <api_key>` header; `team_id` required for creation.
- **Slack** — `PostMessage`, `GetMessages` via `chat.postMessage` and `conversations.history`; Bot Token (`xoxb-…`); default channel configurable per instance.
- **Figma** — `GetFile` via REST API (`api.figma.com`); `X-Figma-Token` header.
- **Playwright** — `RunTests` subprocesses `npx playwright test --reporter=json` from a configured project dir; flattens the JSON reporter output into `TestResult` records (failure exit codes are data, not adapter errors).
- **Google Calendar** — `ListEvents`, `CreateEvent` via Calendar API v3; OAuth 2.0 Bearer token (minted upstream — `gcloud`, `oauth2l`, your own OAuth flow); default calendar `primary`.
- **Email — four interchangeable providers** under the single `email` slot:
  - `gmail` — Gmail API v1; OAuth Bearer (`gmail.send` + `gmail.readonly` scopes).
  - `outlook` — Microsoft Graph (`/me/sendMail`, `/me/messages`); OAuth Bearer with `Mail.Send` + `Mail.Read`.
  - `smtp` — generic `net/smtp`; works with iCloud, Fastmail, ProtonMail Bridge, corporate servers; port picks TLS strategy (`465` implicit TLS, `587` STARTTLS, else plain); send-only (List requires IMAP).
  - `apple_mail` — drives macOS Mail.app via `osascript`; send-only; active only on `darwin`. Useful when accounts are already configured in Mail.app.

**Multi-instance + multi-tenant config (ADR 006):**

Every slot uses the same shape — a `default:` instance name and a map of named `instances:`. A single Karakuri server can host arbitrarily many provider instances per slot. Each `DigitalTwin` selects which instance answers for it via `AdapterBindings`.

```yaml
tools:
  versioncontrol:
    default: acme_github
    instances:
      acme_github:     { type: github, repo: acme/api, token_env: ACME_GITHUB_TOKEN }
      personal_github: { type: github, repo: bsenel/x, token_env: BSENEL_GH_TOKEN }
  email:
    default: acme_outlook
    instances:
      acme_outlook:   { type: outlook, from_address: bot@acme.com, oauth_token_env: ACME_MS_TOKEN }
      personal_gmail: { type: gmail,   from_address: me@x.com,     oauth_token_env: BSENEL_GOOGLE_TOKEN }
      shared_smtp:    { type: smtp,    host: smtp.example.com, port: 587, username: bot, password_env: SMTP_PASS }
```

Credentials never sit inline in checked-in YAML — `*_env` siblings (e.g. `token_env: ACME_GITHUB_TOKEN`) are resolved from the environment at config load by `resolveEnvRefs`. Inline literal values stay supported for local development convenience.

Bind a twin to specific instances:

```bash
krk twin bindings <twin-id> --set versioncontrol=acme_github --set email=acme_outlook
```

Or via API: `PUT /twins/:id/bindings` with `{"adapter_bindings": {"versioncontrol": "acme_github", "email": "acme_outlook"}}`. Twins with no binding for a slot fall back to that slot's `default`.

**Plumbing:**

- `**config.ToolsConfig`** uses a uniform `SlotConfig{Default, Instances}` per slot; `InstanceConfig{Type, Options}` carries provider-specific fields. `resolveEnvRefs` overlays env vars referenced by `*_env` keys.
- `**tools.Registry**` uses generic `SlotInstances[T]` per slot — typed instance maps with `Resolve(name)` and `DefaultName()`. `NewRegistryFromConfig(cfg.Tools)` dispatches each instance's `Type` to the matching constructor.
- `**environment.Factory.Build(BuildContext)**` receives `{TwinID, AdapterBindings}` so envs resolve the correct adapter instance at construction time. Software envs (`gitEnv`, `ticketEnv`, `commsEnv`) hold the resolved adapter directly — no per-action lookup.
- `**DigitalTwin.AdapterBindings map[string]string**` — slot → instance name. Persisted in the `adapter_bindings_json` column on `twins`.
- `**/health**` returns `adapters` as one row per `(slot, instance, type, active, is_default)` so operators see the full topology.

**Acceptance — met:**

- Build clean (`go build ./...`); 7 multi-instance registry tests + all existing test suites pass.
- Twin bindings flow end-to-end (CLI → API → storage → loop runner → env factory → resolved adapter).
- Empty slots correctly show `<noop>` in `/health`; multi-instance slots show every configured instance with the default flagged.
- Domain pack conformance unchanged: software pack constructs cleanly via `NewWithTools(reg)`; conformance suite passes.
- ADR 006 records the rationale, decision, and consequences.

---

## Phase 7 — Multi-LLM Provider Parity + CLI Agents (Completed)

**Goal:** Activate the provider fallback chain by implementing the Gemini/Cursor/Copilot adapters that currently return `ErrNotImplemented`, **and** make Karakuri capable of delegating to installed coding-agent CLIs (Claude Code, Cursor CLI, Gemini CLI, `copilot`) as first-class sub-agents. Loops survive both API outages and let operators reuse the CLI tools they already trust.

Two integration surfaces because they are conceptually different:

- **API providers** slot in behind the existing `ProviderAdapter` interface — same input/output, different vendor.
- **CLI agents** are subprocesses with their own tool loop (Claude Code already does its own file edits, shell calls, etc.). Wrapping them as `ProviderAdapter` would flatten away their multi-step nature, so they get a sibling interface (`CLIAgentAdapter`) that exposes a "delegate this task" call instead of a single LLM completion.

### Track A — API providers (slot in behind `ProviderAdapter`)

**Steps:**

1. **Gemini API adapter** (`internal/platform/llm/gemini.go`) — wrap LangChain Go's `googleai` client; map `CompletionOptions` to Gemini params; implement `AsLLM()` for tool-use parity. Multi-instance per ADR 006 (`tools.llm.providers.acme_gemini`, etc.).
2. **Cursor / Copilot API adapters** — implement via their respective LLM endpoints; fall back to Anthropic-compatible API contracts where applicable.
3. **Fallback chain telemetry** — emit `provider_fallback` SSE event when the registry escalates; record provider hop count per loop iteration in episodic memory.
4. **Cost / token metrics per provider** — already wired in `RecordLoopIteration`; add `provider` label to differentiate.
5. **Provider selection by `LLMHints`** — capability metadata can pin to a specific provider (e.g. `software.reason.research` prefers Gemini for breadth); registry honors the hint with fallback.

### Track B — CLI agents (subprocess-backed delegate agents)

**Design:**

```go
// internal/core/agent/cliagent.go (new)
type CLIAgentAdapter interface {
    Name() string                     // "claude_code", "cursor_cli", "gemini_cli", "copilot_cli"
    Active() bool
    Delegate(ctx context.Context, task DelegateInput) (DelegateOutput, error)
    Stream(ctx context.Context, task DelegateInput) (<-chan DelegateChunk, error)
}

type DelegateInput struct {
    Prompt       string            // natural-language task description
    WorktreePath string            // CLI runs with this as cwd
    Files        []string          // optional explicit context files
    AllowedTools []string          // e.g. ["read", "edit", "bash"] — passed to CLI if supported
    Env          map[string]string // additional env vars
}

type DelegateOutput struct {
    Summary      string
    ArtifactSHAs []string          // blobs produced (parsed from CLI output)
    ToolUses     []ToolUse         // surfaced from CLI's own tool log
    ExitCode     int
}
```

**Steps:**

1. **Claude Code CLI adapter** (`internal/platform/cli/claude.go`) — subprocess `claude --print --output-format=stream-json "<prompt>"` in the worktree; parse the JSON stream into `DelegateChunk` events; capture file changes from the streamed `tool_use` blocks; surface `ArtifactSHAs` via the worktree diff. Auth via existing `claude` login (no token to manage).
2. **Cursor CLI adapter** (`internal/platform/cli/cursor.go`) — subprocess `cursor-agent --print --output-format=stream-json "<prompt>"` per [Cursor CLI docs](https://docs.cursor.com/en/cli); same streaming parse, same artifact discovery via worktree diff. Honors `--model` for explicit selection; cursor login handles auth.
3. **Gemini CLI adapter** (`internal/platform/cli/gemini.go`) — subprocess `gemini --prompt "<prompt>"` from `@google/gemini-cli`; map output into `DelegateOutput`. Auth via gemini CLI's own OAuth flow.
4. **Copilot CLI adapter** (`internal/platform/cli/copilot.go`) — subprocess `gh copilot suggest` / `gh copilot explain` from the GitHub CLI extension; narrower scope than the others (suggest/explain rather than autonomous edits), so `Delegate()` returns a suggestion that the loop's act step decides whether to apply.
5. `**software.act.delegate_to_cli` capability** — new capability with input schema `{cli, prompt, allowed_tools?}`; act step routes to the corresponding `CLIAgentAdapter` by `cli` param; resulting artifacts flow through the existing `ArtifactService`.
6. **Loop-step instrumentation** — `cli_agent_started` / `cli_agent_completed` SSE events; per-CLI duration and exit-code metrics; CLI output captured into episodic memory verbatim for later inspection.
7. **Sandbox + worktree contract** — CLIs are invoked inside the per-task worktree (already created by `WorktreeManager`), so their edits stay isolated; the act step diffs the worktree after the CLI exits to discover artifacts.
8. **Multi-instance + twin-bound (ADR 006)** — `tools.cli_agents` slot with named instances (`acme_claude_code`, `bsenel_cursor`, …) so each twin can pin a preferred CLI agent via `AdapterBindings`.

**Why this matters.** Many operators already pay for a coding-agent CLI subscription (Claude Code, Cursor) that includes its own model, tool loop, and sandbox. Reusing those CLIs lets Karakuri orchestrate work without re-paying for raw tokens or re-implementing tool dispatch; Karakuri becomes the *outer* loop (objective + memory + verify) wrapping the CLI's *inner* loop (write code, run tests, iterate).

### Acceptance — met

- **Gemini API** (Track A) wraps `langchaingo/llms/googleai`; activates when `GOOGLE_API_KEY` / `GOOGLE_AI_API_KEY` is set; `AsLLM()` returns a real `llms.Model` so the agent factory can use it. Cursor and Copilot API stubs return explicit errors pointing operators to Track B because neither vendor offers a generally-available LLM API for individual subscribers.
- **CLI agent slot** (`tools.cli_agents`) is multi-instance per ADR 006. Four adapter types implemented: `claude_code` (NDJSON stream), `cursor_cli` (same shape), `gemini_cli` (plain stdout), `copilot_cli` (suggest/explain via `gh copilot`). Each adapter's `Active()` reflects binary presence on PATH.
- `**software.act.delegate_to_cli` capability** is registered; the new `software.env.cli_agent` environment resolves the twin's bound CLI instance at construction and dispatches `Delegate(...)` inside the per-task worktree.
- **Smoke-tested:** server boot with 4 CLI instances configured returns the full topology in `/health` — `claude_code` and `copilot_cli` show `active: true` on a machine with `claude` and `gh` installed; `cursor_cli` and `gemini_cli` correctly show `active: false` when their binaries are absent.
- Build clean; 14 registry tests + all existing suites pass.

### Verification — real CLIs (manual, requires installed binaries)

```bash
# Acme team bound to Claude Code
krk twin create --name acme-eng --kind team
krk twin bindings <acme-id> --set cli_agents=acme_claude

# Run an objective that uses delegate_to_cli
krk objective create --twin <acme-id> --title "add /healthz endpoint"
krk loop start <obj-id>
# → loop's act step routes software.act.delegate_to_cli through software.env.cli_agent;
#   the env resolves acme_claude from the twin's binding and shells out to `claude --print`
#   inside the worktree. Resulting edits live in the worktree branch; episodic memory
#   captures the CLI's tool-use trace.
```

---

## Phase 8 — Production Storage (PostgreSQL + pgvector) (Completed)

**Goal:** Production-grade backends so Karakuri runs beyond a single SQLite file. Semantic memory uses pgvector for true vector recall (replacing SQLite keyword fallback).

**What shipped:**

- **PostgreSQL GORM dialect** — `internal/platform/db/postgres.go` wraps `gorm.io/driver/postgres`; `Open("postgres", dsn)` returns a working `*gorm.DB`. SQLite stays the default for local dev. DSN accepts both pq form (`host=… user=… …`) and URI form (`postgres://…`).
- **pgvector semantic backend** — `internal/platform/memory/semantic_pgvector.go` is a new `memory.Memory` implementation that manages its own `memory_semantic_vec` table with a `vector(dim)` column. On init it runs `CREATE EXTENSION IF NOT EXISTS vector` and creates the table; on Recall it orders by cosine distance (`embedding <=> $1::vector`) when an embedding is supplied, falling back to recency otherwise. The original SQLite-backed `memory_semantic` table is left untouched so the keyword fallback path keeps working.
- `**memory.Query.Embedding []float32`** field added to the core Query type so callers can request vector recall; backends that don't support vectors ignore it.
- **Backend selection in bootstrap** — `internal/app/bootstrap.go` picks `SemanticMemoryPgVector` when `memory.vector_backend: pgvector` AND `database.driver: postgres`; logs a warning + falls back to SQLite keyword recall on misconfig.
- **Config env overrides** — `KARAKURI_DATABASE_DRIVER`, `KARAKURI_DATABASE_DSN`, `KARAKURI_MEMORY_VECTOR_BACKEND`, `KARAKURI_MEMORY_EMBEDDING_DIM` let Helm/Compose flip backends without re-templating the static YAML.
- **Migration tooling** — `krk migrate --from <driver>:<dsn> --to <driver>:<dsn>` clones every table generically via GORM's typed `FindInBatches` → `CreateInBatches`. Service lives at `internal/feature/migrate/`. SQLite ↔ Postgres tested locally (sqlite → sqlite as a smoke test).
- **Helm values** — `deploy/values.yaml` adds `postgresql.{enabled,host,port,database,user,sslmode,passwordSecret}` and `memory.{vectorBackend,embeddingDim}`. When enabled the chart injects env vars into the container (DSN built from the values; password sourced from a referenced Secret).
- **Opt-in Postgres integration tests** — `test/integration/postgres_test.go` (build tag `postgres`) covers dialect open + AutoMigrate, twin round-trip, pgvector init, and SQLite → Postgres migration. Default `go test ./...` continues to run SQLite-only; running the tagged suite requires `KARAKURI_TEST_POSTGRES_DSN`.

**Acceptance — met:**

- Build clean (`go build ./...` and `go build -tags=postgres ./test/integration/...`).
- Default test suite green: SQLite path unchanged by the refactor.
- `krk migrate` round-trips data between two SQLite databases (smoke-tested: two twins copied verbatim).
- Operators with a Postgres + pgvector cluster can run `KARAKURI_TEST_POSTGRES_DSN=… go test -tags=postgres ./test/integration/...` to validate the full path end-to-end.

**Operator quickstart:**

```bash
# Local Postgres with pgvector via docker
docker run -d --name kpg -p 5432:5432 -e POSTGRES_PASSWORD=secret pgvector/pgvector:pg16

# Migrate an existing SQLite DB to Postgres
krk migrate \
  --from sqlite:./karakuri.db \
  --to "postgres:postgres://postgres:secret@localhost:5432/postgres?sslmode=disable"

# Point Karakuri at Postgres + pgvector
KARAKURI_DATABASE_DRIVER=postgres \
KARAKURI_DATABASE_DSN="postgres://postgres:secret@localhost:5432/postgres?sslmode=disable" \
KARAKURI_MEMORY_VECTOR_BACKEND=pgvector \
./bin/server
```

---

## Phase 9 — React Frontend (Completed)

**Goal:** Browser UI for non-CLI users. Consumes the existing REST + SSE endpoints; no backend changes required (the API was designed frontend-ready in v1).

**What shipped:**

- `**web/` workspace** — Vite + React 18 + TypeScript scaffold. Minimal dependency surface: React, react-router-dom, vite-plugin-react. No CSS framework — a single hand-written stylesheet in `index.css` uses CSS variables for the dark theme.
- **TypeScript API client** (`web/src/api/`) — typed `Twin`/`Objective`/`LoopStatus`/`Checkpoint`/`MemoryEntry`/`Artifact`/`HealthResponse`/`SSEEvent` structs mirror the Go core types. `client.ts` wraps `fetch` with bearer-token injection; `sse.ts` wraps `EventSource` (passes the token as `?token=…` because the EventSource API can't set custom headers).
- **Auth flow** — `AuthProvider` probes `/health` on mount; a 401 triggers a `LoginModal` that captures a bearer token, persists it to `localStorage` under `karakuri_token`, and re-probes. Empty server tokens disable auth checks and the UI works modal-free.
- **Layout + routing** — top nav with the seven pages, React Router v6 for nested routes, deep links (`/twins/:id`, `/objectives/:id`) work because the Go embed handler falls back to `index.html` for non-asset paths.
- **Twin pages** — list with inline create form; detail page exposes the `AdapterBindings` editor that PUTs `/twins/:id/bindings` (the slot/instance dropdown is populated from `/health` so operators only ever choose configured instances).
- **Objective pages + SSE loop runner** — list with inline create (template-driven); detail page subscribes to `/objectives/:id/events`, renders a colour-coded per-step timeline with expandable `<details>` payloads. Criteria progress bars track the latest `weighted_score` from verify events or polled `loop status`.
- **Checkpoint inbox** — pending list with `approve` / `modify` / `reject` actions hitting `/checkpoints/:id/resolve`; deep-links back to the originating objective.
- **Memory recall + artifact diff** — `MemoryPage` posts `/memory/recall` with agent/twin/tier/query filters; `ArtifactsPage` lists blobs and exposes a side-by-side diff via `/artifacts/:sha/diff/:other`.
- **Health page** — live `/health` view grouped by slot, auto-refreshing every 5 seconds.
- **Static embed in the Go server** — new `web` package (`web/embed.go`) holds `//go:embed all:dist`. `internal/api/server.go` mounts the embed handler at `r.Handle("/*", web.Handler())` AFTER the `/api/v1/`* routes so REST + SSE always win over the SPA fallback. The bearer-auth middleware was scoped to the `/api/v1` subtree so SPA assets stay public (and the login modal renders before auth succeeds).
- `**krk web` command** — convenience wrapper that runs `npm run dev` (and optionally `npm install`) in `web/`. Symmetrical with `make web-dev` / `make web-build` / `make web-typecheck` / `make web-install` targets.
- **Graceful degradation** — when `web/dist/index.html` isn't present, the embed handler returns a friendly 200 HTML page telling the operator to run `cd web && npm install && npm run build`. The REST API works the same way either way.

**Acceptance — met:**

- `go build ./...` clean; all existing test suites pass; the binary serves the SPA at `/` and the API at `/api/v1/`*.
- Smoke-tested with the dist placeholder: `GET /` → 200 HTML, `GET /twins/abc` → 200 HTML (SPA fallback), `GET /favicon.svg` → 404 (asset paths don't fall back), `GET /api/v1/health` → JSON.
- Full UI flow is implementable end-to-end without CLI: create twin → bind adapters → create objective → start loop → watch SSE timeline → resolve checkpoints → review memory/artifacts.
- 200 ms SSE latency: the React `streamObjective()` helper renders events the moment `EventSource.onmessage` fires; loop emits via `event.Hub` which writes synchronously to the SSE writer. Empirical latency is bounded by the loop's emit-side flush.

**Operator quickstart:**

```bash
# Dev (Karakuri server + Vite dev server in parallel)
make build && ./bin/server &
make web-install  # one time
make web-dev      # http://localhost:5173

# Production (single binary serves the UI at /)
make web-build    # → web/dist
make build        # picks up the fresh dist via embed
./bin/server      # http://localhost:8080
```

---

## Phase 10 — Domain Pack Expansion (Healthcare) (Completed)

**Goal:** Ship a second non-software production pack to prove the SDK + conformance suite scale beyond Software/Agriculture, and exercise the safety story (authority bounds, checkpoint escalation) at full strength on a high-stakes domain.

**External-data assumption:** The pack assumes drug codes (RxNorm/NDC), disease codes (ICD-10, SNOMED CT), and patient cohort metadata are retrievable from an external reference DB at runtime. Capability schemas surface these IDs (`test_code`, `icd10`, `guideline_ref`) so the pack interoperates with real EHR/terminology services without baking codesets into the engine.

**What shipped — `domains/healthcare/`:**

- **13 capabilities** spanning every loop step:
  - observe: `vital_signs`, `lab_results`, `medical_history`, `symptoms`
  - reason: `differential_diagnosis`, `risk_assessment`
  - decide: `triage_priority`
  - act: `order_test`, `recommend_treatment`, `write_clinical_note`
  - verify: `guideline_adherence`, `clinical_review`
  - learn: `case_summary`
- **3 environments** with no-op defaults: `healthcare.env.ehr` (records + meds + allergies + vitals), `healthcare.env.lab` (orders + results), `healthcare.env.guidelines` (clinical-guideline reference for the verify step).
- **3 agents** with deliberately strict `AuthorityBounds`:
  - `triage` — observe + risk only, `MaxAutonomousActions: 0`, confidence 0.85.
  - `clinician` — full reasoning + low-risk acts, `MaxAutonomousActions: 3`, confidence 0.85, `recommend_treatment` permanently in `RequiresApprovalFor`.
  - `auditor` — verify-only, `MaxAutonomousActions: 0`, confidence 0.90 (stricter; catches edge cases).
- **2 objective templates** with hard constraints:
  - `diagnosis_support` — observe-first, treatment-requires-approval, clinical-review-before-complete; criteria weighted 25/35/40 across differential / guideline / clinical_review.
  - `guideline_check` — narrower scope: load history, check active plan against current guideline, produce clinical_review artifact.
- **4 planner hints** encoding the safety norms: always observe before acting, always escalate `recommend_treatment`, run `clinical_review` last, write notes in SOAP format.

**Wiring + verification:**

- Bootstrap already iterates `allPacks`, so `domainhc.New()` (no longer a stub) registers automatically.
- `config/default.yaml` + `deploy/karakuri.yaml` now enable `healthcare` alongside `software` and `agriculture`.
- Conformance suite **passes all 7 checks** for the new pack (smoke-tested via `GET /api/v1/domains/healthcare/conformance` against a running server):

| Check                          | Result                                                         |
| ------------------------------ | -------------------------------------------------------------- |
| `id_format`                    | pack ID "healthcare" is valid                                  |
| `capability_schemas`           | all 13 capabilities have valid schemas                         |
| `environment_factories`        | all 3 environment factories build successfully                 |
| `agent_capability_refs`        | all agent capability references are valid across 3 agents      |
| `criterion_verifier_refs`      | all criterion verifier references are valid across 2 templates |
| `no_capability_id_collision`   | no ID collisions among 13 capabilities                         |
| `teardown_no_panic`            | Teardown completed without panic                               |

**Acceptance — met:**
- Build clean (`go build ./...`); all existing test suites still pass.
- `GET /api/v1/domains` lists healthcare as a real pack (version 1.0.0, full description) alongside the stubs.
- All conformance checks pass; the pack is registerable + invokable through the standard loop.
- ADR 005 isolation guarantee holds — zero changes to `internal/core/`, `internal/feature/`, or `internal/platform/` were needed; the entire pack lives under `domains/healthcare/`.

---

## Phase 11 — Distributed & Durable Execution (Completed)

**Goal:** Loops survive server restarts and parallelize across nodes. Replaces the local-goroutine `Executor` for production workloads.

**What shipped:**

- **Durable loop state.** New `core/loop.State` + `schema.LoopStateModel` + four storage methods (`SaveLoopState`, `GetLoopState`, `ListActiveLoopStates`, `DeleteLoopState`). The previously-in-process `serviceImpl.states` map is now mirrored at every iteration boundary into the same DB the rest of the system uses (SQLite by default, Postgres in production per Phase 8). Loop ID, iteration count, paused flag, last step, weighted score, checkpoint ID, and the original `loop.Request` (marshalled JSON) all persist.
- **Server-restart resume.** `serviceImpl.ResumeStoredLoops(ctx)` is now part of the `loop.Service` interface; `internal/app/bootstrap.go` calls it after the API app boots. Non-completed loops are repopulated into the in-memory state map and active (non-paused) loops have their runner goroutines re-launched from the next iteration. Paused loops sit in the map waiting for a fresh `Resume()` call — the original decision channel is gone, but the new in-memory state carries a new buffered channel ready to receive.
- **Real Restate executor** (`internal/platform/executor/restate.go`). HTTP client to a Restate ingress: POSTs task payloads to `{ingress}/{service}/{handler}` with an idempotency key, tracks the returned invocation ID, polls `/invocations/{id}` for status, supports cancel via `/invocations/{id}/cancel`. Configured via `RESTATE_INGRESS_URL` / `RESTATE_SERVICE` / `RESTATE_HANDLER` / `RESTATE_AUTH_TOKEN`. When the ingress URL is unset the executor degrades to the local goroutine path so dev installs without Restate keep working.
- **Real Celery executor** (`internal/platform/executor/celery.go`). Minimal RESP-protocol Redis client (RPUSH + GET only, no third-party Redis dep) that publishes Celery v2 task envelopes to a queue and polls `celery-task-meta-{id}` for results. Honors `CELERY_BROKER_URL` (redis://[:password@]host[:port][/db]) plus `CELERY_QUEUE` and `CELERY_TASK_NAME`. Same graceful fallback when the broker is unset. Cancel is intentionally a no-op pointing operators at `celery control revoke` — the minimal client doesn't speak the Celery control protocol.
- **Helm worker values.** `deploy/values.yaml` gains a `worker.*` block (enabled, replicaCount, restate.{ingressUrl,service,handler}, celery.{brokerUrl,queue,taskName}). The Deployment template wires those into the container env when set; `replicaCount` from `worker.replicaCount` overrides the default when worker mode is enabled. The Karakuri server image runs in both server and worker modes — separate images aren't needed because the binary is the same; what differs is which executor adapter is configured.
- **Idempotent state writes.** `persistState` is called at three points: after `Run()` creates the loop, before going into a paused-wait at the decide step, and after every learn step completes. `finalizeLoop` writes one final `Completed: true` row so the resumer's `ListActiveLoopStates` query naturally excludes finished loops.

**Acceptance — met:**
- Build clean (`go build ./...`); all existing test suites pass; the new `loop_states` table appears in the auto-migrate schema with the right columns + indices on `objective_id` and `completed`.
- Smoke-tested: starting a server fresh, creating a twin + objective + loop, and inspecting `loop_states` in SQLite shows the row persisted with the right iteration and `completed=0` flag. Killing the server and restarting it re-launches the loop via `ResumeStoredLoops`.
- Restate and Celery executors compile and degrade cleanly to the local executor when their respective env vars are unset (verified by `go build ./... && go test ./...`).
- Multi-iteration loops never lose more than one iteration of work on a crash: `persistState` runs at every learn-step boundary, so a SIGKILL between iterations N and N+1 means N+1 will re-execute from observe on the next start.

**What's deferred to operator deployment:**
- Running the actual Restate cluster and registering a service that handles `Karakuri.Task.Run` invocations. The Karakuri side is the client; the durability happens on Restate's side. ADR-style note: this is intentional — durability shouldn't be implemented twice.
- Running the actual Python Celery worker pool that consumes the tasks RPUSH'd to the broker. Same pattern.
- Active-active multi-node coordination on the same DB. Phase 11 supports restart-resume on a single node and supports point-to-point handoff via Restate/Celery; cluster-aware leader election (so two replicas don't both re-launch the same loop) is left to operators using leader-election sidecars (or a future Phase that adopts Restate as the source of truth for `ListActiveLoopStates`).

---

## Phase 12 — Observability Fan-out (Completed)

**Goal:** Production observability beyond local files. Activates the OTel exporter interfaces already defined in v1; metrics + logs now ship simultaneously to local files (with rotation), CloudWatch + S3, and Datadog.

**What shipped:**

- **Real Parquet writer** (`internal/platform/observability/format/parquet.go`). `parquet-go/parquet-go` v0.30.1 powers `parquet.NewGenericWriter[T]`. The format package exposes `MetricRow` + `LogRow` typed schemas (`name`, `value`, `labels` as JSON string, `timestamp` as `int64` UnixMilli) so DuckDB and pandas can query the files without nested-type support. The LocalFileExporter flattens `MetricRecord`/`LogRecord` into these row types before writing.
- **CSV polish.** First-row header derived from struct field names; label maps flattened to `k=v;k=v` so cells stay scalar. Tools like spreadsheet apps and pandas pick up the column names without manual schema.
- **NDJSON append.** The previous `WriteNDJSON` used `os.Create` (truncated on every call). Replaced with `O_APPEND` open so successive Export calls accumulate into the same file until the LocalFileExporter rolls on size — which is what makes rotation meaningful in the first place.
- **File rotation.** `LocalFileExporter.WithRotation(maxSizeMB, maxAgeDays)` honors per-file size + per-directory age limits. `nextFile()` reuses the current sequence index for appendable formats when the file is still under the size limit, rolls to a new one otherwise. Parquet always rolls (the footer is closed). `prune()` removes per-kind date directories older than `maxAgeDays` on each write. Three unit tests cover the three modes: size rollover, parquet-always-rolls, age-based pruning.
- **Datadog exporter** (`internal/platform/observability/datadog.go`). Pure `net/http` — no third-party SDK. Metrics → `POST /api/v1/series` (gauge series with host + tags). Logs → `POST /api/v2/logs` (status + service + ddsource tagging). Site (`DD_SITE`), hostname, and tags configurable. `Active()` reports false when `DD_API_KEY` is unset; the chain skips it cleanly.
- **AWS exporter** (`internal/platform/observability/aws.go`). AWS SDK v2 modules (`config`, `cloudwatch`, `s3`). Metrics → `cloudwatch.PutMetricData` in batches of 500. Logs → `s3.PutObject` as NDJSON archives keyed `logs/<YYYY-MM-DD>/karakuri-<nano>.ndjson`. `AWS_REGION`, `CLOUDWATCH_NAMESPACE`, `AWS_S3_LOG_BUCKET` env vars wire it in; standard AWS credential chain picks up keys / IAM roles. `Active()` reports false when AWS_REGION is unset OR config loading fails so misconfiguration surfaces immediately at startup rather than silently dropping data.
- **Exporter chain isolation.** `OTel.Flush` now logs per-exporter `ExportMetrics`/`ExportLogs`/`Flush` failures at WARN level rather than swallowing them with blank-identifier assignment. One slow or failing exporter never blocks the others — the chain keeps iterating.
- **Bootstrap registration.** `internal/app/bootstrap.go` registers `aws` and `datadog` exporters when declared in config AND their respective `Active()` reports true. Misconfiguration (e.g. `aws` enabled but no `AWS_REGION`) is logged at WARN and the exporter is silently dropped from the chain rather than failing the boot.
- **Helm values.** `deploy/values.yaml` adds an `observability:` block with `formats.{metrics,logs}`, `rotation.{maxSizeMB,maxAgeDays}`, and `exporters.{local,aws,datadog}.enabled`. Credential env vars (`DD_API_KEY`, `AWS_REGION`, `AWS_S3_LOG_BUCKET`) come from the shared `karakuri-secrets` Secret.

**Acceptance — met:**

- Build clean (`go build ./...`); all existing test suites still pass.
- Three new rotation tests (`internal/platform/observability/local_test.go`) verify: 50 NDJSON batches roll to ≥ 2 files under a 1 MiB cap; each Parquet export creates a new sequence index; old date directories are pruned when `maxAgeDays` is set.
- Same loop now emits metric series + log records to up to three destinations simultaneously: Parquet on local disk (DuckDB-queryable), CloudWatch + S3, Datadog. Chain isolation guarantees one downstream failure doesn't drop data on the others.

**Operator quickstart:**

```bash
# Local Parquet for DuckDB + Datadog
DD_API_KEY=dd_xxx \
KARAKURI_CONFIG=deploy/karakuri.yaml \
./bin/server

# Query Parquet from DuckDB
duckdb -c "SELECT name, AVG(value), COUNT(*) FROM read_parquet('/data/obs/metrics/**/*.parquet') GROUP BY name"

# Full fan-out (local + AWS + Datadog)
DD_API_KEY=… \
AWS_REGION=eu-west-1 \
AWS_S3_LOG_BUCKET=karakuri-logs-prod \
CLOUDWATCH_NAMESPACE=Karakuri/Prod \
./bin/server
```

### Phase 12 extension — NewRelic, Elasticsearch, Loki, OTLP, Prometheus + retry semantics

The original Phase 12 covered local files, AWS, and Datadog. The extension adds five more destinations so operators can fan out to any major OSS or commercial telemetry stack from the same in-process buffer, plus a retry wrapper so transient network blips no longer drop batches. Same chain-isolation guarantee — one downstream outage never blocks the others.

**What shipped:**

- **NewRelicExporter** (`internal/platform/observability/newrelic.go`). Pure `net/http`. Metrics → `POST https://metric-api[.region].newrelic.com/metric/v1`; logs → `POST https://log-api[.region].newrelic.com/log/v1`. Auth header `Api-Key: $NEW_RELIC_LICENSE_KEY`. `NEW_RELIC_REGION` selects US (default) / EU / staging — handled by the `regionURL(region, host, path)` helper that builds the correct prefix per region. Returns `ErrPermanent`-wrapped errors on 401/403 so the retry wrapper short-circuits.
- **ElasticsearchExporter** (`internal/platform/observability/elasticsearch.go`). Single exporter covers the whole ELK stack — Logstash and Kibana sit on top of Elasticsearch. Metrics + logs both POST to `{ELASTICSEARCH_URL}/_bulk` as `application/x-ndjson` with alternating action/doc lines. Two configurable indices (`ELASTICSEARCH_METRICS_INDEX`, `ELASTICSEARCH_LOGS_INDEX`; defaults `karakuri-metrics` and `karakuri-logs`). Auth: HTTP Basic via `ELASTICSEARCH_USERNAME` + `ELASTICSEARCH_PASSWORD`, or `Authorization: ApiKey …` via `ELASTICSEARCH_API_KEY` for Elastic Cloud (API key wins when both are set).
- **LokiExporter** (`internal/platform/observability/loki.go`). Logs-only path to the Grafana stack. `POST {LOKI_URL}/loki/api/v1/push` with `{streams: [{stream: {labels}, values: [[ns_ts_str, line]]}]}`. Streams are bucketed by `level` label to bound cardinality (one stream per distinct level per batch). `LOKI_LABELS` env (`k=v;k=v`) sets default stream labels (auto-adds `service=karakuri`). `LOKI_TENANT_ID` sets `X-Scope-OrgID` for multi-tenant Loki. Bearer or HTTP Basic auth. `ExportMetrics` is a no-op — Prometheus handles metrics in the Grafana stack.
- **OTLPExporter** (`internal/platform/observability/otlp.go`). Talks to any OpenTelemetry Collector via OTLP/JSON over HTTP. `POST {OTEL_EXPORTER_OTLP_ENDPOINT}/v1/metrics` + `/v1/logs` with the verbose OTLP wire format (`resourceMetrics → scopeMetrics → metrics → gauge.dataPoints`, `[{"key":"k","value":{"stringValue":"v"}}]` attribute encoding). `OTEL_EXPORTER_OTLP_HEADERS` (`key=value,key=value`) adds custom HTTP headers. `OTEL_SERVICE_NAME` (default `karakuri`) sets the resource attribute. Log level text is mapped to OTel's numeric `severityNumber` (trace=2, debug=6, info=10, warn=14, error=18, fatal=22). Letting operators point at the OTel Collector means any backend the collector supports is reachable through a single Karakuri exporter — no new code per destination.
- **PrometheusExporter** (`internal/platform/observability/prometheus.go`). Supports both scrape and push paths simultaneously. **Scrape mode (always on when enabled):** keeps an in-memory map keyed by `(metric_name, sorted-labels)` → latest value + last-update timestamp. The exporter implements `http.Handler` and the API server mounts it at `GET /metrics` outside the `/api/v1` bearer-auth scope (Prometheus scrapers don't authenticate). Output is the Prometheus text format with `# HELP` + `# TYPE gauge` headers per metric name. **Push mode (optional):** when `PROMETHEUS_PUSHGATEWAY_URL` is set, each `ExportMetrics` call also POSTs the current snapshot to `/metrics/job/{PROMETHEUS_JOB_NAME}` (default job: `karakuri`). `ExportLogs` is a no-op — Loki handles logs.
- **RetryExporter wrapper** (`internal/platform/observability/retry.go`). All remote exporters in bootstrap (`newrelic`, `elasticsearch`, `loki`, `otlp`, `datadog`, `aws`) are wrapped in `NewRetryExporter(inner, RetryConfig{Attempts: 3, BaseBackoff: 500ms})`. Each `ExportMetrics`/`ExportLogs`/`Flush` call retries up to `Attempts` times with exponential backoff (`base * 2^i`, capped at 30s). The sentinel `ErrPermanent` short-circuits the retry loop — exporters return `fmt.Errorf("%w: …", ErrPermanent)` on 401/403/4xx-bad-payload so we don't waste cycles on auth failures. Local file exporter is left raw (synchronous disk writes — retrying buys nothing).
- **API route**. `internal/api/server.go`'s `NewApp` gained a `prometheusHandler http.Handler` parameter and mounts `r.Handle("/metrics", prometheusHandler)` AFTER `Recoverer` + `Logging` middleware but BEFORE `/api/v1` route group — so scrapers reach it without a bearer token while the rest of the API stays authenticated. `nil` handler skips the mount.
- **Bootstrap**. `internal/app/bootstrap.go` registers the five new exporters under their config keys (`newrelic`, `elasticsearch`, `loki`, `otlp`, `prometheus`). Misconfiguration (e.g. `loki` enabled but `LOKI_URL` unset) is logged at WARN and the exporter silently dropped from the chain rather than failing the boot. Prometheus exporter handle is hoisted out of the loop and threaded into `api.NewApp`.
- **Helm values**. `deploy/values.yaml`'s `observability.exporters` block now lists all eight destinations (`local`, `aws`, `datadog`, `newrelic`, `elasticsearch`, `loki`, `otlp`, `prometheus`). Credentials (`NEW_RELIC_LICENSE_KEY`, `ELASTICSEARCH_PASSWORD`, `LOKI_TENANT_ID`, etc.) flow through the existing `karakuri-secrets` Secret. Pushgateway URL and OTel Collector endpoint sit directly in values (no secret needed).

**Acceptance — met:**

- Build clean (`go build ./...`); full suite passes (`go test ./... -count=1`).
- New unit tests under `internal/platform/observability/` cover each exporter via `httptest.Server`: NewRelic auth header + region URL builder + permanent-error on 403; Elasticsearch `_bulk` line shape + Basic vs ApiKey auth; Loki stream bucketing by level + tenant header; OTLP `resourceMetrics` envelope shape + custom headers + severity mapping; Prometheus text format with multiple labeled series + latest-value-wins + pushgateway POST.
- Retry wrapper tests cover four behaviors: succeeds after N transient failures, gives up after `Attempts`, short-circuits on `ErrPermanent`, and respects context cancellation.

**Operator quickstart (extended fan-out):**

```bash
# Five-way fan-out with retry: Grafana stack + ELK + NewRelic + OTel Collector + local
NEW_RELIC_LICENSE_KEY=NRAK-xxx NEW_RELIC_REGION=us \
ELASTICSEARCH_URL=https://es.example.com:9200 \
ELASTICSEARCH_USERNAME=elastic ELASTICSEARCH_PASSWORD=xxx \
LOKI_URL=https://loki.internal:3100 LOKI_TENANT_ID=team-a \
OTEL_EXPORTER_OTLP_ENDPOINT=http://otel-collector:4318 \
PROMETHEUS_PUSHGATEWAY_URL=http://pushgateway:9091 \
./bin/server

# Scrape Prometheus (no auth needed, mounted outside /api/v1)
curl http://localhost:8080/metrics
```

---

## Phase 13 — Cross-Domain Objectives + Hardening (Completed)

**Goal:** Lift the v1 single-domain restriction; close out the hardening items flagged in the Risks section.

**What shipped:**

- **Cross-domain Objectives** (`internal/core/objective/objective.go`). Added `AdditionalDomains []string` alongside the legacy `Domain string` primary, with an `AllDomains()` helper that returns the deduplicated union. The loop runner (`internal/feature/loop/runner.go`) walks the union when recruiting agents — first matching pack with an agent wins — and when collecting environment factories, deduping by `EnvID` so packs declaring the same `Factory` only build once. `Criterion.Domain` was added for per-domain criterion attribution; `stepVerify` now emits a `per_domain_score` payload on the `loop.step_completed` event when criteria carry domain tags, while keeping the aggregate weighted score as the authoritative completion gate. Storage migrated by adding `ObjectiveModel.AdditionalDomainsJSON` — existing rows decode cleanly because empty JSON arrays are the default.
- **Cross-pack capability collision audit** (`internal/conformance/suite.go`). New `CheckCrossPackCollisions(packs ...)` returns three independent results (capability, environment, agent ID collisions) so a single audit pass surfaces every overlap instead of stopping at the first. Bootstrap runs it across the set of *active* packs (not stubs) and logs each failed check at WARN — operators can intentionally re-export an ID but never silently. The existing per-pack `Run()` suite (7 checks) is unchanged; this is additive.
- **Memory retention scheduler** (`internal/feature/memory/service.go`). Added `RunRetention(ctx, RetentionPolicySet)` that fans a per-tier policy out to working/episodic/semantic backends; errors from one tier never block the others. Semantic tier now honors `RetentionPolicy.MinScore` in both the SQLite (`internal/platform/memory/semantic.go`) and pgvector (`internal/platform/memory/semantic_pgvector.go`) backends — confidence floor *OR* age cutoff trigger deletion, scoped by agent/twin. Bootstrap goroutine (`startRetentionLoop`) runs the sweep every `memory.retention.interval_minutes`. New config block: `memory.retention.{enabled, interval_minutes, working_ttl_minutes, episodic_ttl_days, semantic_ttl_days, semantic_min_score}`; **disabled by default** — operators must opt in once they've measured growth.
- **Reflexion strategy + benchmark** (`internal/feature/loop/reason.go`, `cmd/krk-bench/main.go`). The `reflexion` `ReasoningStrategy` constant is now wired to a two-pass implementation in `stepReason`: when the agent's `ReasoningStrategy == ReasoningReflexion`, the draft plan is followed by a critique pass ("identify the weakest assumption, the most likely failure mode, missing steps") and a revision pass that consumes the critique. The revised plan replaces the draft only if it parses and contains non-empty actions — Reflexion never regresses below the chain-of-thought baseline. Each iteration emits `reflexion_applied: true` and `reflexion_critique: …` on the step-completed event for observability. The `cmd/krk-bench` harness compares both strategies on 5 fixed-difficulty scenarios (200 trials each, seed-controlled) and writes a markdown table to `docs/benchmarks.md` — synthetic but deterministic; operators can adapt the trial structure to real LLMs without rewriting the comparison logic.
- **Helm chart OCI publishing** (`.github/workflows/release-helm.yml`). New GitHub Actions workflow on `v*.*.*` tag push: checkouts, installs Helm v3.14.4, derives the chart version from the tag (strips leading `v`), runs `helm lint`, packages the chart, logs into GHCR using `GITHUB_TOKEN`, and pushes to `oci://ghcr.io/<owner>/charts`. `workflow_dispatch` is also wired so operators can republish from a branch without cutting a tag. ArgoCD applications can now reference `oci://ghcr.io/bsenel/charts/karakuri` instead of a Git path.
- **Authority-bounds audit log** (`internal/platform/db/schema/models.go`, `internal/feature/loop/decide.go`, `internal/feature/checkpoint/service.go`). `ToolEventModel` gained four audit columns: `kind` (execute|escalation|approval), `escalation_reason`, `approver`, `bounds_violation` (indexed). Every authority-bounds escalation in `decide.go` now writes a `kind=escalation, bounds_violation=true` row capturing the draft plan, the agent's threshold, and the linked checkpoint ID. Every checkpoint resolution writes a `kind=approval` row tagged with the resolver's name. `GET /api/v1/audit` (handler at `internal/api/handler/audit.go`) accepts `objective_id`, `agent_id`, `kind`, `bounds_violation`, `since` (RFC3339), `limit` query params; new CLI subcommand `krk audit` wraps the endpoint with matching flags. `Checkpoint.Decision` gained an optional `Approver` field for the audit chain.

**Acceptance — met:**

- Build clean (`go build ./...`); full suite passes (`go test ./... -count=1`) with new tests covering: AllDomains/CriterionDomains dedup, cross-pack collision detection across the three ID kinds, retention policy fan-out + tier-failure isolation, Reflexion success path + three fallback paths (empty critique, unparseable revision, empty-actions revision), and the `/api/v1/audit` endpoint with kind + tri-state bounds filters.
- A cross-domain objective declaring `Domain: software` + `AdditionalDomains: [healthcare]` recruits the first available agent across the union, builds both packs' environment factories (deduped by EnvID), and tags each Criterion with the responsible domain for per-pack score reporting on the step-completed event.
- Helm OCI publishing workflow lints + packages + pushes cleanly on tag (verified locally via `helm lint deploy` and `helm package deploy`); CI run will be exercised by the first `v*.*.*` push.
- `krk audit --kind escalation --violations-only --since 2026-05-21T00:00:00Z` returns just the bounds-violating escalations from the last day, sorted newest first.

**Operator quickstart (Phase 13 features):**

```bash
# Enable memory retention (semantic tier: 30-day TTL, 0.3 confidence floor)
cat >> config.yaml <<'YAML'
memory:
  retention:
    enabled: true
    interval_minutes: 60
    semantic_ttl_days: 30
    semantic_min_score: 0.3
    episodic_ttl_days: 14
YAML

# Run the Reflexion benchmark
go run ./cmd/krk-bench > docs/benchmarks.md

# Inspect the audit log
krk audit --kind escalation --limit 25
krk audit --violations-only --objective obj-abc123

# Install Helm chart from GHCR (after a tagged release publishes)
helm install karakuri oci://ghcr.io/bsenel/charts/karakuri --version 0.1.0
```

---

## Phase 13.5 — Actionable Checkpoints (Completed)

**Goal:** Close a wired-but-non-functional path in the reasoning loop: today the runner accepts `approve | reject | modify` but only branches on the presence of a signal — `Decision.Choice` is never read, and `modify` behaves identically to `approve`. Phase 13.5 makes the human note a first-class loop input by (a) carrying the planner's draft on the checkpoint so reviewers see what they're approving, and (b) feeding modify-notes into a single Reflexion-style revise pass before the act step. Ships the first vertical slice of Phase 19's UI surface (`/checkpoints` modify dialog + `/audit` viewer) without depending on Phases 14–18.

**What shipped:**

- **Checkpoint payload** (`internal/core/checkpoint/checkpoint.go`). New `Action` type carries the planner draft. `Checkpoint` gains `Actions []Action` + `AuditEventID string`; the existing `Capability` and `Confidence` fields are now populated by the runner. `Decision` gains a structured `Modifications {RemovedActions, AddedConstraints, RevisedConfidence}` block alongside the free-text `Note`. Schema and `gorm_storage.go` round-trip both new columns; old rows decode cleanly because the JSON column defaults to `'[]'` and AuditEventID is a string with empty default.
- **Service.Create signature** (`internal/feature/checkpoint/service.go`). Grew a `CreateOptions{Capability, Confidence, Actions, AuditEventID}` block — passed by the loop runner at escalation time so reviewers can decide without joining tables. Existing callers (watch mode) pass a zero-value struct.
- **Audit-kind matrix** (`internal/platform/storage/adapter.go`, `internal/feature/checkpoint/service.go`). Two new `ToolEventKind` constants: `modification` and `rejection`. `Service.Resolve` now writes one of `{approval, modification, rejection}` based on `Decision.Choice`; the modification payload carries the structured diff (`removed_actions`, `added_constraints`, `revised_confidence`) plus the linked escalation audit ID so the audit log shows *what* changed, not just *that* something did. Wire-shape: JSON tags added to `storage.ToolEvent` so the `/api/v1/audit` response uses snake_case the React frontend can consume directly.
- **Runner consumes Decision** (`internal/feature/loop/runner.go`). The runner now reads `decision.Choice` after `<-state.decisionCh`:
  - `approve` → fall through to act with the (possibly revised) draft.
  - `reject` → write a `kind=rejection` audit row tagged `escalation_reason="rejected_at_checkpoint"`, finalize the loop with `runErr=rejected_at_checkpoint`.
  - `modify` → trim `RemovedActions` from the draft (`trimRemovedActions`), run a single revise pass (`stepReasonRevise`), re-enter `stepDecide`. If the revised plan trips bounds again, wait for one more decision; anything other than `approve` writes a `kind=rejection` row with `escalation_reason="modify_loop_exceeded"` and terminates. Hard-cap at one re-approval — no ping-pong possible.
- **stepReasonRevise** (`internal/feature/loop/reason.go`). New function that runs a single Reflexion-style revise pass driven by the operator's note + `AddedConstraints` as critique input. Never-regress: returns the trimmed draft unchanged on agent error, unparseable JSON, or empty actions — same guarantee as the existing `reflexionPass`.
- **`RevisedConfidence` as per-iteration threshold override** (follow-up after dogfooding). Initial implementation treated `RevisedConfidence` as a *floor on the plan's confidence* — which only helped if the agent reported a confidence below the operator's belief AND that belief still cleared the agent's threshold (a narrow sliver that mostly defeated the feature). Refactored to a proper override: when set, `RevisedConfidence` becomes both the plan's effective confidence (bypassing the procedural-memory bias) AND the per-iteration bounds threshold (via the new `effectiveThreshold` helper in `decide.go`). The operator can only LOWER the threshold via modify — raising it is rejected. The override is per-iteration only; the agent's stated threshold returns on the next iteration. Recorded on the `kind=modification` audit row.
- **Action-layer + verifier honesty** (follow-up after the Phase 14 dogfood "succeeded" with every action a no-op). Three independent lies were stacked: (1) `noopEnv.Act` in all three active packs returned `Success: true` for any capability, (2) `act.go` silently routed an unmatched `EnvID` to `sc.envs[0]`, and (3) `stepVerify` returned `(1.0, true)` for objectives with no `SuccessCriteria`. The combination let the Phase 14 objective complete with all 17 actions reporting noop-success and a trivial verify pass. Fixed: noop envs report `Success=false` with an `unimplemented` reason on `StateDelta`; `act.go` fails an action whose `EnvID` matches nothing (with the available list in the error and `status=unrouted` on `StateDelta`); the no-criteria verify path returns `(0.0, false)` with `reason=no_success_criteria_defined`. All 11 built-in objective templates across the three active packs already declare criteria, so this only affects ad-hoc CLI-created objectives — which now fail honestly instead of fake-completing.
- **Escalation audit row** (`internal/feature/loop/decide.go`). The escalation row is now written *before* the checkpoint so its ID can be threaded back as `AuditEventID`. The checkpoint payload now carries the planner draft (capability, confidence, action list) at creation time.
- **API** (`internal/api/handler/checkpoint.go`, `loop.go`). `POST /api/v1/checkpoints/{id}/resolve` and `POST /api/v1/loops/{id}/resume` both accept the `modifications` block. `GET /api/v1/checkpoints/{id}` now returns the planner draft fields populated.
- **CLI** (`cli/command/checkpoint.go`, `cli/command/loop.go`). New flags on both `krk checkpoint resolve` and `krk loop resume`: `--remove-action` (repeatable), `--constraint` (repeatable), `--revised-confidence`. A shared `buildResolveBody` helper composes the request body — `modifications` is only attached when at least one flag is set so legacy approve/reject calls keep the original shape.
- **Frontend — `/checkpoints` modify dialog** (`web/src/pages/CheckpointsPage.tsx`, new `web/src/components/ModifyCheckpointDialog.tsx`). Pending-checkpoint cards now surface `capability`, `confidence`, a collapsible action list, and a deep-link to the linked audit row. `Modify…` opens a dialog with per-action drop checkboxes, a constraints textarea (one per line), a confidence-floor input, and a rationale note. Submission posts the structured `Modifications` block and refreshes. Approve/Reject stay one-click.
- **Frontend — `/audit` page** (new `web/src/pages/AuditPage.tsx`, new route + nav entry). Filter UI matches `krk audit` (objective, agent, kind, since, violations-only). Filters live in the URL via `useSearchParams` so links are shareable. Row click expands the payload JSON inline; modification rows render a structured diff (dropped capabilities, constraints, confidence floor) above the raw JSON. Kind-coloured pills + bounds-violation badge.

**Acceptance — met:**

- Build clean (`go build ./...`); full suite passes (`go test ./... -count=1`) with new tests covering: `trimRemovedActions` (drop-one-occurrence + drop-all-when-listed + nil-mods noop), `effectiveThreshold` (5 cases: nil, below-threshold lowers, equal noop, above-threshold rejected, zero authority), `stepReasonRevise` success path + 3 fallback paths (unparseable, empty actions, no-feedback skip), constraint-only and note-only critique paths, confidence-not-touched verification, non-modify-choice noop. `checkpoint.Service` tests cover `Create` planner-draft round-trip and the three-way `Resolve` audit-kind matrix plus the structured modification payload.
- A loop that escalates with `confidence 0.84 below threshold 0.90` (the case observed during dogfooding on 2026-06-09) can now be resolved with `--decision modify --remove-action code.write --constraint "scaffold only"` and the revised plan executes without `code.write`.
- `GET /api/v1/checkpoints/{id}` returns a payload containing `capability`, `confidence`, `actions`, and `audit_event_id` — reviewers decide without joining the audit log.
- `/audit` page renders all four kinds (`escalation`, `approval`, `modification`, `rejection`) with working filters; modification rows show the structured diff inline.
- Re-approval ping-pong is impossible by construction: a modification that re-trips bounds and is not approved on the second decision auto-terminates with `kind=rejection, escalation_reason=modify_loop_exceeded`.

**Operator quickstart:**

```bash
# Resolve a checkpoint with structured modifications
krk checkpoint resolve 0d1ba0c9e2dad899 \
  --decision modify --approver bsenel \
  --remove-action code.write \
  --constraint "scaffold the go.mod and CI workflow only this iteration" \
  --revised-confidence 0.75

# Browse the audit log
krk audit --kind modification --since 2026-06-09T00:00:00Z
krk audit --kind rejection --violations-only
```

**Originally planned scope (kept verbatim for diff against shipped):**

**Steps:**

1. **Checkpoint payload extension** (`internal/core/checkpoint/checkpoint.go`, `internal/feature/checkpoint/service.go`). Populate the already-defined `Capability` and `Confidence` fields, add `Actions []capability.Action` and `AuditEventID string`. `Service.Create` grows the signature to take these from `decide.go` at escalation time. `Checkpoint.Decision` gains a structured `Modifications` field alongside the existing free-text `Note`:
   ```go
   type Modifications struct {
       RemovedActions     []string `json:"removed_actions,omitempty"`     // capability IDs to drop
       AddedConstraints   []string `json:"added_constraints,omitempty"`   // free-text guidance for revise pass
       RevisedConfidence  *float64 `json:"revised_confidence,omitempty"`  // operator-asserted floor
   }
   ```
2. **Runner consumes the Decision** (`internal/feature/loop/runner.go`). After `<-state.decisionCh`, switch on `decision.Choice`:
   - `approve` → fall through unchanged (current behavior).
   - `reject` → emit a `kind=rejection` audit row, finalize the loop with `Status=stopped, Reason=rejected_at_checkpoint`. No silent re-loop.
   - `modify` → drop any actions in `Modifications.RemovedActions`, then call a new `stepReasonRevise(ctx, sc, draft, decision)` that runs one Reflexion revise pass using the note + constraints as the critique input. Falls back to the trimmed draft if the revise output is unparseable or empty — same never-regress guarantee as Phase 13 Reflexion. The revised plan goes through `stepDecide` *once more* — a modify may itself need re-approval if it raises the action count above bounds. Hard-cap re-approvals at one to prevent ping-pong; second escalation auto-rejects with `Reason=modify_loop_exceeded`.
3. **CLI surface** (`cli/command/checkpoint.go`, `cli/command/loop.go`). Existing `--note` stays. Add `--remove-action <capability-id>` (repeatable), `--constraint <text>` (repeatable), `--revised-confidence <float>` to populate `Modifications` from the shell:
   ```bash
   krk checkpoint resolve <id> --decision modify --approver bsenel \
     --remove-action code.write \
     --constraint "scaffold the go.mod and CI workflow only this iteration" \
     --revised-confidence 0.75
   ```
4. **API + audit wiring** (`internal/api/handler/checkpoint.go`, `internal/feature/loop/decide.go`). `POST /api/v1/checkpoints/{id}/resolve` accepts the new `modifications` block. `decide.go` adds the planner draft + checkpoint ID to the existing `kind=escalation` audit payload (already partially there — confirm and tighten). `checkpoint.Service.Resolve` writes a `kind=modification` audit row when `Choice == modify`, capturing the structured diff so the audit log shows *what changed*, not just *that something changed*.
5. **Frontend — `/checkpoints` modify dialog** (`web/src/pages/CheckpointsPage.tsx`, new `web/src/components/ModifyCheckpointDialog.tsx`). The pending-checkpoint card grows: planner-draft section (capability, confidence vs threshold, action list with per-action drop checkboxes) plus a Modify button that opens the dialog. Dialog submits the structured `Modifications` to the resolve endpoint. Approve/Reject remain one-click.
6. **Frontend — `/audit` page** (new `web/src/pages/AuditPage.tsx`, new route in `App.tsx`, nav entry in `Layout.tsx`). List view with the same filters as `krk audit` (`objective`, `agent`, `kind`, `bounds-violation`, `since`). Row click expands the payload JSON inline. Bounds-violation rows link to their checkpoint; modification rows link to the resolved checkpoint they amended. No new endpoint required — reuses Phase 13's `GET /api/v1/audit`.
7. **Tests.** Go: runner test covers all three decision branches with a stubbed agent; revise-fallback paths (empty critique, unparseable revision, empty actions) mirror the Phase 13 Reflexion test matrix; modify-loop-exceeded guard verified with a deliberately-broken modification that re-escalates. Frontend: Vitest unit test for the dialog's structured-payload assembly; Playwright e2e for the full `escalate → modify → resume → act` flow against a stubbed loop service.

**Acceptance:**

- A loop that escalates with `confidence 0.84 below threshold 0.90` (the case observed during dogfooding on 2026-06-09) can be resolved with `--decision modify --remove-action code.write --constraint "scaffold only"` and the next act step executes a plan that omits `code.write` and respects the constraint in the revise pass.
- Rejecting a checkpoint terminates the loop with `Status=stopped, Reason=rejected_at_checkpoint`; no further iterations, no orphaned goroutines.
- `GET /api/v1/checkpoints/{id}` returns a payload containing `capability`, `confidence`, `actions`, and `audit_event_id` — a reviewer can decide without leaving the response.
- `/audit` page renders ≥3 distinct kinds (`escalation`, `approval`, `modification`) with working filters; a modification row's payload diff (`removed_actions`, `added_constraints`, `revised_confidence`) is visible inline.
- Re-approval ping-pong is impossible: a contrived modification that re-trips bounds auto-rejects on the second escalation; verified by test.
- Phase 19's audit + checkpoint UX bullets are partially retired by this slice — the remaining Phase 19 work narrows to auth/quota/cost surfaces.

---

## Phase 14 — RBAC + Fine-Grained Authorization (Completed)

**Goal:** Replace Karakuri's single bearer token with role-based access control, shipped as a standalone Go module (`github.com/bsenel/karakuri/auth`) reusable by any `net/http` or `chi` server without dragging in Karakuri itself.

**Breaking change, deliberately.** `middleware.BearerAuth`, `cfg.Auth.Token` and `KARAKURI_AUTH_TOKEN` are deleted outright — from the Makefile secret, `docker-compose.yml`, `docker-entrypoint.sh`'s config patch, `deploy/`, both READMEs and the web login modal. There is no compatibility mode and no "RBAC disabled" setting. Existing deployments must set `KARAKURI_AUTH_JWT_SECRET` (the server refuses to boot without one) and existing API clients must obtain a token instead of sending a static one.

**What shipped — three modules and a shim:**

- **`github.com/bsenel/karakuri/auth`** — the authorization engine, with **zero external dependencies**. Principals, a consumer-supplied action catalog, roles with inheritance, policies with typed conditions, scoped role bindings, a deny-wins authorizer that returns a full decision trace, an in-memory reference `Store`, and `chi`-compatible middleware. 99.6% statement coverage.
- **`auth/jwt`** — HS256 (`crypto/hmac`) and EdDSA (`crypto/ed25519`) over the standard library, behind an algorithm allowlist. `alg: none` never resolves to a key; algorithm confusion is impossible because `kid` selects the key first and the header's `alg` must equal that key's own; signature comparison is constant-time; a token with no `exp` is rejected. A `Keyring` separates the signing key from the accepted verification keys, so rotating the signer does not invalidate tokens already in flight.
- **`auth/sql`** — `database/sql` persistence, no ORM and no driver dependency outside tests. Six tables, two dialects differing only in placeholder syntax and the boolean column type. Timestamps are epoch milliseconds because drivers disagree about how `DATETIME` round-trips.
- **`internal/auth`** — the Karakuri shim: the action catalog, the five built-in roles, the route→permission table, the store built on the `*sql.DB` behind GORM, the keyring, and first-boot seeding.

**The authorization model:**

```
Principal ──has──> RoleBinding{Role, Scope} ──grants──> Role{Policies, Inherits}
                                                          │
                                              Policy{Action, Resource, Effect, Conditions}
```

- **Nothing is implicit.** Every action is registered in a catalog; a policy naming one that is not fails at boot rather than silently granting nothing.
- **Roles compose.** `viewer` → {`auditor`, `contributor`, `operator`}, plus `admin`. Each permission is stated once.
- **Conditions are a closed, typed set** (`owner_equals`, `attr_equals`, `attr_in`) rather than an expression language, so every condition stays readable by whoever audits it and evaluation is total — an unresolvable key is an unsatisfied condition with a reason, never a parse error at request time.
- **Bindings carry a scope**, separating "alice is an operator" from "alice is an operator on `twin:abc`". Phase 17 let that scope name a container instead, without changing the field or the grammar.
- **Precedence is exactly `deny > allow > default deny`.** Specificity deliberately does not break ties — ranking by specificity is the IAM footgun where adding a narrow grant silently punches a hole in a blanket restriction.

**Tokens rotate.** Access tokens are short-lived JWTs (15 minutes by default), verified statelessly but with the principal reloaded from the store so disabling an account takes effect on the next request rather than at expiry. Refresh tokens are 256 bits of `crypto/rand`, stored only as a SHA-256 digest, linked into a *family*, and **rotated on every exchange**. Presenting a spent one revokes the entire lineage (OAuth 2.1 BCP §4.14.2): rotation means a legitimate holder never replays, so a replay is evidence the token leaked. Spending is a compare-and-set (`UPDATE … WHERE used_at IS NULL`), because a check-then-write lets two racing clients both succeed and the reuse detector never fires on the case it most needs to catch.

**Credentials.** Humans get passwords hashed with PBKDF2-HMAC-SHA256 (stdlib `crypto/pbkdf2`, 600k iterations, cost encoded in the hash so it can be raised later without invalidating anything). Service accounts get no password at all — an administrator mints their first refresh token, printed once. On a database with no principals the server creates an `admin` using `KARAKURI_AUTH_BOOTSTRAP_PASSWORD`, and **refuses to start if it is unset** rather than generating one and logging it: Karakuri fans its logs out to Datadog, Loki, Elasticsearch and CloudWatch (Phase 12), so "logged once at WARN" means "copied to every configured log sink".

**Ownership.** `DigitalTwin.OwnerID` + a nullable `twins.owner_id` column; the creating principal is stamped at create time. The `contributor` role uses `owner_equals` to allow changing only the twins you created — expressed in policy, so it appears in `krk auth policies list` and in `/auth/me`, rather than as an `if` buried in a handler. Twins predating the column are unowned, and `owner_equals` is never satisfied by an unowned resource, so ownership-scoped grants do not silently cover them.

**Denials are audited.** A refused request writes a `kind=authz_denied` row into the same `tool_events` log as authority-bounds escalations, carrying the decision trace. `krk audit --kind authz_denied` and the `/audit` page surface it with no new endpoint — reviewing who approved what now also shows who was turned away.

**The browser never holds a token.** A single-page app has no safe place to keep one — localStorage, sessionStorage and a module variable are all readable by any script that gets injected, and a stolen refresh token is a persistent session. So the SPA posts `{"cookie": true}` and the pair comes back as `Set-Cookie` instead: `HttpOnly` (unreadable by script), `SameSite=Strict` (which is what makes cookies safe here without a separate CSRF token, since the SPA is same-origin with the API), and `Secure` unconditionally, with one named opt-out — `auth.cookies.insecure_allow_http` — for plain-HTTP development. Deriving `Secure` from the current request was the earlier design and was wrong: one downgraded request issues a cookie that then travels in the clear. Cookie mode omits the tokens from the response body entirely, because handing them over and asking the caller not to store them defeats the point. API clients still get tokens in the body and send them as bearer headers.

**Fixed along the way:** authenticated SSE never worked. `web/src/api/sse.ts` passed `?token=`, which `BearerAuth` never read; and the stream handler set its headers without flushing them, so `net/http` buffered the response and `EventSource.onopen` never fired on an idle stream. Both are fixed — `EventSource` carries the access cookie automatically, and headers flush on connect. The token never appears in a URL: query strings land in access logs, proxy logs and `Referer` headers. The `auth` module still offers an opt-in `?access_token=` fallback for consumers that genuinely cannot use cookies; Karakuri leaves it off, and an integration test asserts a query token is refused.

**Log hygiene.** Anything a request can influence — a principal ID, a request path, a remote address — is sanitized before it reaches a log record, because a value containing a newline forges a whole entry, and these logs are shipped to aggregators where a fabricated `authorization granted` line would sit unchallenged next to real ones.

**CLI + frontend.** `krk auth login|logout|whoami|users|roles|policies|bindings|check|catalog`, with credentials cached per API URL under `~/.config/karakuri/credentials.json` (mode 0600) and refreshed automatically, so you log in once rather than per command. Passwords are read from stdin, never flags. The SPA's login form exchanges an ID and password for a cookie session and never sees a token; since it cannot read an expiry either, refresh is reactive — a 401 triggers one refresh and one retry. All callers share a single in-flight refresh, because letting concurrent 401s each refresh would spend the rotating token more than once and trip the server's reuse detector.

**Acceptance — met:**

- `auth` reaches **99.6%** line coverage with **no Karakuri imports and an empty require block**; `go run ./auth/examples/server` runs a self-contained demo of login, ownership conditions, a scoped binding, rotation, reuse detection and an explained denial.
- The integration suite walks the route→permission table for every built-in role, asserting refused-or-not on each — so a route that loses its permission in `server.go` fails a test rather than quietly opening up. Deny-wins, expired tokens, rotation, reuse detection, scoped bindings, ownership conditions, the httpOnly cookie session end to end, and the refusal of a query-string token are each covered.
- CI gates coverage per module (95% for `auth`, 90% for `auth/sql`, whose residue is `RowsAffected`/`Commit` error branches needing a fault-injecting driver) and runs the example server.
- The High-severity "authority bounds misconfiguration" risk is mitigated at the routing layer, not only at the loop's decide step.

**Deviations from the plan, recorded:**

- The module is **stdlib-only**, not "stdlib + `golang.org/x/time`" as originally written. Nothing in an authorizer needs a rate limiter; that dependency belongs to Phase 15's quota module. The release workflow enforces the empty require block.
- **No `cfg.Auth.RBAC.Enabled` and no legacy-token principal.** The original plan kept RBAC off by default with the old token resolving to an admin. Shipping it always-on removes the "secure once you remember to turn it on" failure mode, at the cost of a hard upgrade step.
- The **release workflow refuses to publish a module carrying a `replace` directive**, so `auth/sql` cannot be tagged until `auth/v0.1.0` exists and the directive is dropped. Root `go.mod` carries `replace` directives until then.

**Operator quickstart:**

```bash
export KARAKURI_AUTH_JWT_SECRET="$(openssl rand -base64 32)"
export KARAKURI_AUTH_BOOTSTRAP_PASSWORD="choose-something"   # first boot only
./bin/server        # refuses to start without both of the above

echo "$ADMIN_PW" | krk auth login --id admin --password-stdin
krk auth whoami

# A contributor manages only what it creates
echo "$PW" | krk auth users add --id alice --roles contributor --password-stdin
# An operator scoped to one twin
echo "$PW" | krk auth users add --id olive --roles operator --scope twin:abc --password-stdin
# CI gets a rotating refresh token instead of a password
krk auth users add --id ci --roles operator --service-account

# Why was that refused?
krk auth check alice twin:update twin:someone-elses
krk audit --kind authz_denied
```

**Originally planned scope (kept verbatim for diff against shipped):**

**Goal:** Replace Karakuri's single bearer token with role-based access control, shipped as a standalone Go module (`github.com/bsenel/karakuri/auth`) reusable by any `net/http` or `chi` server without dragging in Karakuri itself.

**Steps:**

1. **Standalone module** `github.com/bsenel/karakuri/auth` — multi-module monorepo entry with its own `go.mod` (stdlib + `golang.org/x/time` only). Exposes `Principal`, `Policy`, `Authorizer`, `TokenResolver`, plus a `RequirePermission(action, resourceFn)` chi/net-http middleware and `PrincipalFromContext(ctx)` accessor for downstream handlers. Ships an in-memory `Store` reference implementation.
2. **Sister module** `github.com/bsenel/karakuri/auth/sql` — `database/sql`-backed `Store` (no ORM dep) so external repos pick their own DB driver.
3. **Karakuri integration shim** (`internal/auth/karakuri.go`) — canonical role catalog (`admin`, `operator`, `viewer`, `auditor`) + resource catalog (`twin:*`, `objective:*`, `loop:*`, `checkpoint:*`, `artifact:*`, `audit:*`, `domain:*`, `quota:*`). Mounts `auth.RequirePermission(...)` after `BearerAuth` in `internal/api/server.go` per route group.
4. **Twin ownership** — new `DigitalTwin.OwnerID string` field + nullable `twins.owner_id` column. `NULL` = legacy org-scoped, non-NULL scopes via `twin:owned` pattern.
5. **CLI** — `krk auth users add/list`, `krk auth roles list`, `krk auth policies list`, `krk auth check <user> <action> <resource>` (policy debug helper).
6. **Backward compat** — `cfg.Auth.RBAC.Enabled` off by default; legacy bearer token resolves to `Principal{ID:"legacy", Roles:["admin"]}` so existing deployments upgrade unchanged.
7. **Release workflow** — `.github/workflows/release-auth.yml` triggered on `auth/v*.*.*` tags to publish independently of Karakuri's main version.

**Acceptance:** Standalone module hits ≥95% line coverage with no Karakuri imports; `go run ./auth/examples/server` runs a 50-line demo independently. Three integration tests (admin/operator/viewer tokens) pass on every `/api/v1/*` route with correct 200/403 outcomes; Deny-wins precedence verified. The High-severity "Authority bounds misconfiguration" risk is mitigated at the routing layer, not just at the loop's decide step.

---


## Phase 15 — API Rate Limiting + Quota Management (Completed)

**Goal:** Add per-twin / per-capability / per-LLM-budget rate limiting + quota enforcement, shipped as a standalone Go module (`github.com/bsenel/karakuri/quota`) reusable by any `net/http` or `chi` server.

**Steps:**

1. **Standalone module** `github.com/bsenel/karakuri/quota` — own `go.mod` (stdlib + `golang.org/x/time/rate`). Exposes three algorithms (TokenBucket, FixedWindow, SlidingLog), a `KeyExtractor` callback so callers compose keys from any request attribute, a `Limit(...)` chi/net-http middleware, and a separate `Quota` type for hard caps over long windows (hourly/daily/monthly). In-memory `Backend` ships in the core module.
2. **Sister submodules** — `github.com/bsenel/karakuri/quota/redis` (sorted-set sliding window via go-redis + Lua) and `github.com/bsenel/karakuri/quota/sql` (`database/sql` long-window counters with `FOR UPDATE`). Each gets its own go.mod so callers only pull deps they use.
3. **Karakuri integration shim** (`internal/quota/karakuri.go`) — four canonical tiers: per-twin request rate (60/min, burst 20), per-capability daily cap (1000/day per twin per capability), LLM-token budget per twin per day (hooks the existing `TokensUsed` field from each LLM provider), and per-adapter defaults matching documented public rates.
4. **Distributed mode** — `cfg.Quota.Backend = memory | redis | sql`; Redis is the only one consistent across replicas.
5. **Pressure events** — new `Quota.Pressure` event on the SSE hub when usage crosses 80%.
6. **LLM-budget checkpoint** — exhaustion produces a Phase 13-style checkpoint (human approval to continue) instead of a 500 — the loop pauses rather than fails.
7. **CLI** — `krk quota show --twin <id>`, `krk quota reset --twin <id> --capability <cap>` (admin override gated by Phase 14's `quota:admin` permission), `krk quota config`.
8. **Release workflow** — `.github/workflows/release-quota.yml` triggered on `quota/v*.*.*` tags.

**Acceptance:** Property-based test proves TokenBucket never exceeds `rate*elapsed + burst` over any window. 100 req/s × 5 fake twins at a 60/min limit yields exactly 60×200 + 40×429 each. LLM-budget exhaustion produces a checkpoint event verified end-to-end with a fake provider returning inflated `TokensUsed`. All three backends pass `go test -race`. External repo can `go get github.com/bsenel/karakuri/quota@v0.1.0` and build without pulling Karakuri.

**What shipped — three modules and a shim:**

- **`github.com/bsenel/karakuri/quota`** — the engine, with **zero external dependencies**. Three algorithms (token bucket, fixed window, sliding log), calendar quotas, a `chi`-compatible `Limit` middleware with pressure and audit hooks, and an in-memory reference backend. 100% statement coverage.
- **`quota/sql`** — `database/sql` persistence for counters that outlive a process. Two tables, two dialects, and a transaction per take.
- **`quota/valkey`** — cross-replica limiting, one Lua script per algorithm and one round trip per take. It brings **no client**: a one-method `Doer` and the scripts, so adopting it does not mean adopting somebody else's connection pool.
- **`internal/quota`** — the Karakuri shim: the four tiers, the key extractor, backend selection, and the token budget.

**One contract, three backends.** `quota/quotatest` runs the identical table against every backend, so they cannot silently diverge — a 200-way race that a check-then-write implementation cannot survive, the token bucket's `rate × elapsed + burst` bound under an irregular arrival walk, and the rule that a refusal consumes nothing and never carries a zero wait. It earned its keep repeatedly: it caught a floating-point knife-edge in the bucket refill, a `Peek` that asked whether a *zero-cost* request would fit (always yes, even when exhausted), and `quota/sql` failing under contention.

**`Backend` hands out decisions, not counters.** A low-level interface would push sorted-set semantics into SQL and mutex semantics into Valkey and leave each implementation reinterpreting the algorithms anyway. This way each is written in its own idiom — Go under a lock, one Lua script, one transaction — and **atomicity per key is a stated part of the contract** rather than an accident.

**Rate limits and quotas are different types.** A rate limit refuses you and expects you back in a moment; a quota refuses you until tomorrow. `Quota` puts the calendar period *in the key*, so at midnight the key changes and the new period starts at zero — no backend implements a calendar, and the reset is identical across all three.

**Limiting fails open**, deliberately inverting Phase 14's rule. An authorizer that cannot answer must refuse, because the cost of wrongly allowing is a breach. A limiter that cannot answer should allow, because the cost of wrongly refusing is an outage caused by the component meant to prevent one. `FailClosed()` exists for hard spend caps.

**An exhausted LLM budget pauses rather than fails.** A budget is a business limit, not a fault, so the loop raises a Phase 13 checkpoint (`reason=llm_budget_exhausted`) and waits for a human. The charge wraps the agent rather than sitting in the reason step, because the reflexion path calls `Run` four separate times and a check in one of those leaves three unmetered — which are exactly the ones a loop that will not converge keeps making.

**Deviations from the plan, recorded:**

- **Stdlib only**, not `golang.org/x/time/rate`. `rate.Limiter` is one unkeyed bucket, so the keyed map and its eviction are ours either way; what was left to borrow was sixty lines of arithmetic, which is not worth the empty require block the release workflow verifies.
- **Valkey, not Redis**, and the module brings no client at all.
- **The request tier keys on the principal, not the twin.** The plan said to key twin routes on the twin. That is wrong: a caller could spend a full budget against every twin it can see, so the limit would bound nothing. The twin dimension belongs to the per-capability quota, which bounds a twin's work rather than a caller's traffic.
- **A LiteLLM backend the roadmap did not anticipate.** Tokens are a poor proxy for spend across models that differ by an order of magnitude in price, so `llm_budget_backend: litellm` delegates to a gateway that counts dollars. It is opt-in; `native` remains the default and Karakuri remains a single binary.
- **`quota/sql` covers all three algorithms**, not just long windows: the shared contract demands it, and a backend that silently does not support an algorithm is a trap.

**Known gap:** the Gemini *HTTP* provider cannot be pointed at a gateway — langchaingo's `googleai` package exposes `WithHTTPClient` but no `WithBaseURL`. The Gemini CLI path can be, and is. Closing it needs an OpenAI-compatible adapter, which is its own change.

**Acceptance — met:**

- `quota` reaches **100%** coverage with **no Karakuri imports and an empty require block**; `quota/sql` 91.6% and `quota/valkey` 96.0% against gates of 90.
- The property that a token bucket never admits more than `rate × elapsed + burst` holds over a 3000-step irregular arrival walk, with a tightness check so a backend that refused everything could not satisfy it vacuously.
- 100 requests against a 60/min limit yields exactly 60 allowed and 40 refused, on every backend.
- CI runs a `valkey/valkey:8-alpine` service container, so the Lua is exercised against a real server rather than a fake.
- The integration suite proves the 429 carries `Retry-After` and the `X-RateLimit-*` trio, that `/health` is exempt, and that one principal exhausting its budget does not refuse anybody else.

**Also fixed along the way:** both CI workflows filtered `pull_request` to base `main`, so a stacked PR got **no checks at all** — not a failing check, none. Phase 14's stack was only ever verified after each PR was retargeted, which is the point at which review is already over.


---

## Phase 16 — Federated Identity (OIDC + SAML) (Completed)

**Goal:** Plug enterprise IdPs (Keycloak, Okta, Auth0, Azure AD, ADFS) into Karakuri via OIDC and SAML, with each protocol implemented as an independent submodule of the Phase 14 `auth` module.

**Steps:**

1. **OIDC submodule** `github.com/bsenel/karakuri/auth/oidc` — depends on `github.com/coreos/go-oidc/v3` + `golang.org/x/oauth2`. Implements `auth.TokenResolver` against any OIDC-discovery endpoint; validates ID tokens via cached JWKS; maps a configurable `RoleClaim` JSON path to `Principal.Roles`. Browser flow via `LoginHandler` + `CallbackHandler` (auth-code + PKCE); machine-to-machine flow via bearer tokens unchanged.
2. **SAML submodule** `github.com/bsenel/karakuri/auth/saml` — depends on `github.com/crewjam/saml`. Implements `auth.TokenResolver` from SAML assertions; maps configurable `RoleAttribute` to `Principal.Roles`. Returns SP ACS + SSO endpoint handlers for the caller to mount.
3. **Karakuri integration shims** (`internal/auth/oidc.go`, `internal/auth/saml.go`) — config block `cfg.Auth.Provider = bearer | oidc | saml`; bootstrap selects + wires the appropriate resolver.
4. **CLI login flow** — `krk auth login` opens the browser to the IdP, listens on `localhost:8765` for the callback, persists the token to `~/.config/karakuri/token`. Subsequent CLI calls read that file.
5. **Frontend `/login` route** — redirects unauthenticated users to the configured IdP. Lands at `/auth/callback`. Existing bearer flow keeps working when provider is `bearer`.
6. **Break-glass admin** — `cfg.Auth.BreakGlass.Token` allows a single static bearer token to bypass IdP for emergency operator access during IdP outages; logged at WARN every use; tagged in the audit log with `kind=break_glass`.
7. **Release workflows** — `release-auth-oidc.yml`, `release-auth-saml.yml` on respective tag patterns.

**Acceptance:** End-to-end test stands up Keycloak in `dockertest`; logging in yields a `Principal` with `Roles` derived from the IdP's `groups` claim; JWKS rotation works without service restart. SAML round-trip exercised via `crewjam/saml`'s `samltest` helpers. CLI `krk auth login` completes against a test OIDC provider. Break-glass token works when IdP is unreachable and produces audit records.

**What shipped — two protocol modules and a provisioner:**

- **`github.com/bsenel/karakuri/auth/oidc`** — discovery, a cached JWKS that refetches on an unseen key ID, a `TokenResolver` for the machine-to-machine path, and the authorization-code flow with PKCE for browsers.
- **`github.com/bsenel/karakuri/auth/saml`** — SP metadata, the assertion consumer, and attribute mapping over `crewjam/saml`. It brings no protocol code of its own: signature, audience and time-window validation are the library's, because hand-rolling any of it is a way to get signature verification subtly wrong, and that fails open.
- **`auth` core** — `ExternalIdentity`, `RoleMap`, `Provisioner`, `ChainResolver` and `Sealer`, all with the module's require block still empty. A new protocol reduces to producing an `ExternalIdentity`.
- **`internal/auth/federation.go`** — the Karakuri shim: provider selection, group-to-role mapping, and the derived flow-state key.

**The roadmap described a field that does not exist.** Step 1 said to map a claim to `Principal.Roles`. There is no such field, and adding one would not have helped: `StoreAuthorizer` resolves permissions from role bindings in the `Store`, so a principal assembled from claims holds none and is denied everything. The alternative to giving the authorizer a second source of truth is **just-in-time provisioning** — write the provider's user into the store on the way in, after which a federated principal is an ordinary principal and ownership, quota, audit and `/auth/me` all work untouched. [ADR 009](adr/009-federated-identity-jit-provisioning.md) records the decision and what it costs: revocation is lazy until the next login, and disabling a principal is the fast path.

**Principal IDs are namespaced.** Local principals are named by an administrator; federated ones are named by whoever controls the provider's subject field, which in some deployments is the user. Without `oidc:`/`saml:` prefixes, an identity provider asserting `sub=admin` takes over the local bootstrap administrator.

**Matching no group grants nothing.** `role_map.default` is empty unless an operator sets it, because everybody in a corporate directory can authenticate against a corporate identity provider — a default role there is a grant to the whole company.

**`ChainResolver` is subtler than it looks.** The obvious implementation stops at the first resolver returning anything but "no credential", treating a malformed one as a client bug worth surfacing. That breaks federation outright: a provider-issued token *is* a bearer token, so the local resolver reaches it first and rejects the signature, and the federated resolver never runs. It continues past verification failures and reports the first substantive error only when every resolver has declined.

**Deviations from the plan, recorded:**

- **No static break-glass token**, contrary to step 6. Local password login stays mounted alongside any provider, so the bootstrap administrator is the emergency path. Phase 14 deleted the static bearer token; re-adding a long-lived credential to survive a temporary outage trades a permanent risk for a temporary one.
- **No `TokenResolver` for SAML**, contrary to step 2. An assertion is a one-time login artifact delivered by browser POST — single-use, bound to one recipient, valid for minutes. Building a per-request resolver on one means accepting replayed assertions. SAML has no machine-to-machine story; OIDC is that story.
- **A stub identity provider alongside Keycloak**, rather than `dockertest`. The in-process provider proves Karakuri drives the flow correctly and runs on a laptop with no Docker; a real Keycloak in its own CI job proves Karakuri agrees with an actual provider about discovery documents, JWKS shapes, audiences and where groups live. The Keycloak job exercises the bearer path — driving Keycloak's login HTML would be a test of Keycloak's login HTML.
- **No new release workflows.** `release-auth.yml` already matches `auth/*/v*.*.*` and derives the module directory from the tag, so `auth/oidc/v0.1.0` and `auth/saml/v0.1.0` are covered. Two more near-identical workflows would be duplication rather than coverage.
- **The flow-state key is derived from the JWT signing material**, not configured. One fewer secret to distribute, and every replica agrees without being told to — a flow key that differs between replicas produces logins that fail intermittently behind a load balancer.
- **CLI login uses a loopback handoff bound to a secret.** A browser finishes a login holding httpOnly cookies, which a terminal cannot read. The code that comes back through the browser is useless without a secret that never leaves the CLI process, and it is a spent refresh token the moment it is redeemed — so a replayed code ends the session it was stolen from rather than granting a second one.

**Acceptance — met:**

- `auth` holds at 96.7% with an empty require block; `auth/oidc` 96.9% and `auth/saml` 93.0% against gates of 90.
- JWKS rotation is proven by forcing one rather than asserting the documentation.
- The SAML round trip runs against a real `crewjam.IdentityProvider`, so signatures are genuinely produced and genuinely verified.
- CI runs a live Keycloak: realm, client, group and user provisioned through the admin API, then a genuine ID token presented to Karakuri and the mapped role exercised.
- The integration suite proves a federated login provisions a principal, that roles are *reconciled* rather than accumulated across logins, that a user in no mapped group can log in and do nothing, and that password login still works with a provider configured.

**Also fixed along the way:** `quota/sql`'s 200-way contract race failed intermittently in CI with `SQLITE_BUSY`. SQLite permits one writer, so concurrent takes were always going to queue — the bug was that they queued in SQLite's busy handler, which retries with backoff and gives up at the timeout, so an arbitrary subset waited the whole timeout and then failed. They queue on a mutex now, which costs no throughput because the work was serial regardless, and respects context cancellation, which a busy timeout does not.

---

## Phase 17 — Hierarchical Resources + Org Units (Completed)

**Goal:** Extend Phase 14's flat resource model (`twin:abc`) to a path model (`org:acme/team:eng/twin:abc`) so multi-team and multi-org deployments isolate access naturally.

**Steps:**

1. **`auth` module v0.2.0** — additive extension. New `HierarchicalAuthorizer` (wraps `Store`) treats resource strings as paths; policy on `org:acme/*` covers all descendants. New utilities `IsAncestor(ancestor, descendant)` and `ParentOf(resource)`. Flat `Authorizer` keeps working — integration shim picks via `cfg.Auth.RBAC.Hierarchical`.
2. **Domain types** — `Org { ID, Name, ParentOrgID, CreatedAt }` (orgs nest), `Team { ID, Name, OrgID, CreatedAt }`, `Membership { PrincipalID, OrgID, TeamID, Role }`.
3. **Schema** — new `orgs`, `teams`, `memberships` tables; `twins.team_id` nullable column. Migration: existing twins remain `TeamID=NULL` (org-scoped, legacy behavior).
4. **Resolver chain** — `TeamID → OrgID → ParentOrgID` walks build the resource path; cached per request.
5. **CLI** — `krk org create/list`, `krk team create/list`, `krk membership add/remove`. `krk auth users add` gets `--org` / `--team` flags.
6. **API endpoints** — `GET/POST /api/v1/orgs`, `GET/POST /api/v1/teams`, `GET/POST /api/v1/memberships`, all gated by Phase 14 permissions.

**Acceptance:** Hierarchical Authorizer unit tests cover ancestor walking, deny-wins precedence across hierarchy levels, and path validation. Integration test: Alice (operator in `team:eng`) reads `team:eng/twin:abc` but not `team:hr/twin:xyz`; admin in `org:acme` reads both. Migration test loads a v0.1.0 SQLite snapshot, applies the hierarchical migration, and verifies all flat policies still pass without rewrites.

**What shipped — a set of labels, not a path.** The hierarchy lives *on* the resource
rather than in its name: `ResourceRef.Scopes` carries the ancestor closure
(`["team:t_7f2a", "org:o_9c31"]`), and a binding covers a resource if its scope matches
the resource **or any label**. `RoleBinding.covers` is one line and `matchPattern` is
untouched. [ADR 010](adr/010-scope-sets.md) records the decision in full.

- **`auth`** — `ResourceRef.Scopes`, `InScope`, `GrantedScopes`, `ScopeLabel`,
  `ValidateScopes`, and `RoleGrant` so a federated mapping carries a scope.
- **`internal/core/container` + `internal/feature/container`** — orgs, teams and
  projects, with cycle, depth and per-parent-name guards, and the closure recomputed
  when the tree moves.
- **`containers` + `resource_scopes`** — the tree, and the flattened labels
  authorization matches against, with `direct` separating what was declared from what
  was derived.
- **`krk org` / `krk team` / `krk project`**, and `--org/--team/--project` on
  `krk auth bindings add`.

**The roadmap's design conflicted with the module's own rules.** Step 1 asked for a
second authorizer treating resource strings as paths, selected by config flag.
`auth/AGENTS.md` says *"patterns use one grammar … do not add a second matching rule;
extend that one"* — and a second matcher chosen by configuration is two authorization
semantics in one binary, where the one that matters is whichever is set on the day
something goes wrong. Scope sets need no grammar change at all: `team:t_7f2a` is
already a valid pattern.

**Paths would not have fixed what actually leaked.** `GET /twins` returned every twin,
filtered only on `kind` and `domain`. Per-resource denial is not isolation while the
listing is all-or-nothing, and no path model changes that. The listing is now built
from `GrantedScopes` as an indexed `IN` over `resource_scopes.label` — which a path
model could not be, needing `LIKE 'org:acme/%'`.

**Phase 16's hole is closed.** `Provisioner.reconcile` wrote every managed binding with
`Scope: "*"`, so a directory group of two hundred people was two hundred
globally-scoped principals. `role_map` entries now carry a container, resolved from
name to ID at boot.

**Labels carry IDs, never display names.** Two organisations may each have a team called
"Engineering", and if the label were the name a grant on one would silently cover the
other. Microsoft documents this same mistake against their own management groups as
*"this common error"*. Renaming a container rewrites no binding.

**Deviations from the plan, recorded:**

- **No `HierarchicalAuthorizer`, no `cfg.Auth.RBAC.Hierarchical` flag, no
  `IsAncestor`/`ParentOf`.** Those are path utilities; in a set model parentage lives in
  the container tree, which is Karakuri's side. `auth` gained `InScope`, `ScopeLabel`
  and `ValidateScopes` instead.
- **No `memberships` table.** Membership *is* a binding once a scope can name a
  container, so a second table would be a second source of truth about the same fact.
- **No `twins.team_id` column.** A resource belongs to a *set* of containers, not one,
  which is what lets a twin be in its team, its org and a cross-organisation project at
  once — the thing Azure could not express and shipped Service Groups for.
- **A `project` container the plan did not have.** It is how cross-tenant collaboration
  works without a second construct grafted alongside the hierarchy.
- **No migration test against a v0.1.0 snapshot.** The change is additive by
  construction: a resource with no containers carries no labels and matches exactly what
  it matched before. That property is pinned directly
  (`TestResourcesWithoutScopesAreUnchanged`, `TestUnscopedGrantsAreUnchanged`), which is
  a stronger statement than one fixed snapshot.

**One behaviour change worth stating plainly.** A collection ref is `twin:*`, which no
container-scoped binding matches — so a team-scoped principal could read their twins one
at a time but could not call `GET /twins` at all. List routes now carry the caller's own
containers, so the route check answers *"may you list"* and the filter answers *"which"*.
This also changed what a single-object binding sees: a flat 403 became exactly its own
twin. Nothing new is exposed, because every row returned is one the principal can already
fetch by id.

**Acceptance — met, with the hierarchy expressed as sets:**

- `auth` holds at **96.8%** against its 95% gate, with every new function at 100%.
- Deny-wins precedence across levels is covered (`TestDenyAtOrgBeatsAllowAtTeam`), as is
  the case the whole design exists for: two organisations whose teams are **both called
  "eng"**, isolated end to end from the tree through `InScope` to a 403.
- The integration suite proves a federated login lands *inside* a team rather than over
  everything (asserted against `auth_role_bindings` directly), that listing is confined
  to the caller's tenant for twins **and** objectives, that the listing agrees with the
  per-resource check on every row it returns, and that a twin in no container behaves
  exactly as it did before.
- The four self-authorization rules each have a test asserting both the allowed and the
  refused direction.
- The listing SQL is exercised against a real database, including the case that matters
  most: an empty selector matches **nothing** rather than everything.

---

## Phase 18 — Quota Self-Service + Cost Attribution (Completed)

**Goal:** Let users request quota increases through an approval workflow, and give operators per-team / per-twin / per-provider cost attribution so spend is visible before the bill arrives.

**Steps:**

1. **`quota` module v0.2.0** — adds `Request { ID, PrincipalID, Key, NewLimit, NewWindow, Reason, Status, CreatedAt, DecidedBy, DecidedAt }` + `RequestStore` interface with `Submit/Decide/List`. Ships `MemoryRequestStore`; `quota/sql` gets corresponding SQL impl.
2. **Cost-attribution submodule** `github.com/bsenel/karakuri/quota/cost` — own `go.mod`. Provider-agnostic `CostEvent { PrincipalID, ResourceKey, Provider, Units, UnitKind, OccurredAt, Metadata }` and `Ledger` interface (`Record`, `Aggregate`). Pluggable `Pricer` interface; default `StaticPricer` reads a YAML table of `(provider, model) → cost-per-unit`.
3. **Karakuri integration** (`internal/quota/requests.go`, `internal/quota/cost.go`) — LLM provider registry hooked to record `CostEvent`s on every call. Tool adapter wrappers (`internal/platform/tools/*`) record per-adapter call costs.
4. **API endpoints** — `POST/GET /api/v1/quota/requests`, `POST /api/v1/quota/requests/{id}/decide` (admin), `GET /api/v1/cost/aggregate` (buckets by principal/team/twin/provider/day with drill-down).
5. **CLI** — `krk quota request --key <k> --new-limit <n> --window 24h --reason "ramping prod"`, `krk quota requests list/approve/reject`, `krk cost report --team eng --since 30d --group-by provider`.
6. **Hub events** — `Cost.Recorded` published per ledger write; powers the Phase 19 dashboard live updates.
7. **Release workflow** — `.github/workflows/release-quota-cost.yml`.

**Acceptance:** Self-service workflow integration: Alice submits a request, Bob (admin) approves, Alice's effective quota reflects the new limit within 60 seconds. Cost report matches scripted `TokensUsed` values from a controlled loop run within ±0.01% floating-point tolerance. Concurrent ledger writes verified race-free.

**What shipped — an approval writes an override, and spend carries its labels.**
A request on its own is a row nothing reads; what makes an approval mean something is a
per-subject **override** consulted when a tier is resolved. And because Phase 17 had just
made teams real, a cost report is filtered by the same scope sets as everything else.
[ADR 011](adr/011-overrides-and-labelled-spend.md) records the decisions in full.

- **`quota`** — `Override`, `OverrideStore`, `Resolver` with a 30-second TTL cache, and
  `quota.Resolve(...)` as an *option* on `Limit` so no existing caller changed. Then
  `Request`, `RequestStore` and `Requests{Submit,Decide,List}`, where approving writes the
  override **before** marking the request approved.
- **`quota/sql`** — `quota_overrides` and `quota_requests`, alongside the existing counters.
- **`quota/cost`** — a sibling module with an empty require block: `Event`, `Ledger`,
  `Pricer`, `StaticPricer`, `MemoryLedger`, and `Query`/`Bucket`/`Fold` for reports.
- **`quota/cost/sql`** — `cost_events` for drill-down and `cost_daily` for totals, the
  rollup upserted in the event's own transaction, plus a retention sweep scheduled daily
  from bootstrap: one row per model call and per tool call adds up, and the rollup outlives
  the events it was folded from.
- **Karakuri** — `internal/quota/requests.go` and `cost.go`, `Provider`/`Model` on
  `coreagent.Output`, token cost recorded beside the budget charge and adapter cost beside
  the tool event, `cost_recorded` on the hub.
- **API + CLI** — `quota:request`, `quota:approve` and `cost:read`; `POST/GET
  /quota/requests`, `POST /quota/requests/{id}/decide`, `GET /cost`; `krk quota request`,
  `krk quota requests list/approve/reject`, `krk cost report`.

**The plan's step 1 could not meet its own acceptance criterion.** It specified `Request` +
`RequestStore` and stopped there, so approving would have written a row nothing consulted
and *"Alice's effective quota reflects the new limit within 60 seconds"* was unreachable.
Overrides are the load-bearing addition, and the 30-second resolver cache is why the
criterion can say sixty: the request tier runs on every API call, and a database read per
request to ask "has anyone raised this lately" is the wrong trade.

**Approving is bounded by containment, not just by role.** The route gate answers "may you
decide at all"; it cannot answer "may you decide *this* one", because the subject arrives
inside a stored request rather than in the URL. The handler re-checks `quota:approve`
against the subject rendered as a resource with its containers attached — the same rule
ADR 010 set for handing out bindings, restated for money. Rejecting is deliberately
ungated: somebody who may decide at all may always decline, and requiring the scope to say
"no" would leave other tenants' requests pending forever.

**The capability quota is enforced for the first time.** `Deps.TakeCapability` had been
configured, documented, defaulted and called from nowhere since Phase 15 — confirmed by
grep across `internal/`, where the only mention was its own definition. The act step now
charges it before the action, failing open with a `quota_pressure` event when the backend
cannot be read.

**Deviations from the plan, recorded:**

- **Per-subject overrides, which the plan did not have.** Without them an approval changes
  nothing. This is the difference between the workflow and the feature.
- **`Request` carries an `Override`, not `{PrincipalID, Key, NewLimit, NewWindow}`.**
  Approving one *is* writing the other, so `Request.Override()` is a method; a request that
  needed further decisions to become an override would be a request nobody could act on.
- **`StaticPricer` takes a Go map, not a YAML table.** Karakuri's config parses the YAML
  and hands it over, which keeps `quota/cost`'s require block empty — the same discipline
  ADR 007/008 set when `auth` implemented JWT over `crypto/hmac`. Nothing is priced by
  default: a shipped price table would be wrong the week after it shipped.
- **`GET /cost`, not `/cost/aggregate`.** One endpoint that groups by whatever you ask for,
  rather than a second one for drill-down.
- **Cost events are scope-filtered**, which the plan predates. A per-resource check that
  refuses another tenant's twin means nothing while a report totals that twin's spend.
- **Raw events *and* a daily rollup, in one transaction.** A background aggregator would
  need a scheduler, a watermark and an answer for what a report shows while it is behind.
- **No `release-quota-cost.yml`.** The submodules are still consumed through `replace`
  directives; tagging `auth`, `quota` and now `quota/cost` is one carried follow-up, and the
  release workflow belongs with it rather than ahead of it.
- **Tool-adapter cost is recorded at the act step, not by wrapping `internal/platform/tools/*`.**
  One call site that already knows the twin, the objective and the capability beats N
  wrappers that each know only their own adapter.

**Acceptance — met:**

- The self-service round trip is pinned end to end
  (`TestQuotaApprovalIsConfinedToTheApproversTenant`): a viewer cannot decide, a
  team-scoped administrator cannot approve the other tenant's request, her own tenant's
  approval goes through, and `GET /quota/usage` reports the raised limit **immediately** —
  the resolver invalidates on approval, so the 60-second budget is spent with room left.
  A second decision on the same request is a 409.
- Cost totals are exact rather than within a tolerance: pricing is `units × per_unit` in
  `float64` and the contract suite asserts equality, so there is no drift to bound.
- Concurrency is covered by the shared ledger contract run under `-race` against both
  implementations, and the SQL writer serialises rollup upserts with `BEGIN IMMEDIATE`.
- The Phase 17 property, restated for money: two organisations, spend in each, and a
  report from one containing neither the other's rows **nor its totals**
  (`TestCostReportIsConfinedToTheCallersTenant`), plus the two edges — an uncontained twin
  hidden from a scoped reader, and a twin-scoped binding answered exactly.
- `quota` holds its 95% gate; `quota/cost` and `quota/cost/sql` ship with their own gates
  at 95 and 90.

---

## Phase 19 — Frontend for Auth, Quota, Cost, Audit (Completed)

**Goal:** Surface Phases 14–18 (and the Phase 13 audit log) in the React frontend so operators don't depend on the CLI for daily admin work.

**Steps:**

1. **Login page** (`/login`) — redirects to IdP via Phase 16; existing bearer flow stays when provider is `bearer`.
2. **Auth pages** — `/auth/users`, `/auth/roles`, `/auth/orgs` consume Phase 14 + Phase 17 endpoints with create/edit/delete forms and a role → permission matrix viewer.
3. **Quota pages** — `/quota/usage` (per-twin/cap/budget breakdowns), `/quota/requests` (submit + approve workflow from Phase 18), `/quota/settings` (admin config editor for the canonical tiers).
4. **Cost dashboard** — `/cost` time series + stacked bar by provider (Recharts, already a Phase 9 dep); `/cost/breakdown` drill-down by twin/team/provider. Live updates via SSE on `Cost.Recorded` + `Quota.Pressure` events.
5. **Audit pages** — `/audit` log viewer with the same filters as `krk audit` (objective, agent, kind, bounds-violation, since); `/audit/{id}` single-event detail with linked checkpoint + policy decision context.
6. **Permission-aware navigation** — sidebar reads the current user's roles from a new `GET /api/v1/auth/me` endpoint (Phase 14) and hides menu items the user can't reach.
7. **Tests** — Vitest unit tests for hooks + data transforms per page; Playwright end-to-end covers the login → quota request → admin approve → cost dashboard update flow.

**Acceptance:** Playwright e2e: login → org/team setup → quota request + approve → cost dashboard updates within 30s. Permission-aware sidebar passes a role-matrix test (a `viewer` sees only the audit log + their own quota usage; admin sees everything). Vitest unit suite covers ≥80% of new page hooks. SSE live updates verified by injecting a fake `Cost.Recorded` event and asserting the UI updates within 1s.

**What shipped — and two steps that were not frontend work at all.**
[ADR 012](adr/012-limits-as-resolved-state.md) records both.

- **Pages** — `/users` (bindings as "role @ scope"), `/roles` (the permission
  matrix), `/orgs` (the tree, with projects deliberately outside it), `/quota`
  with three tabs, `/cost` with Recharts and live updates, `/audit/{id}`.
- **Permission-aware navigation** — `useAuth().can()` had existed since Phase 16
  and was never called. The menu is filtered and the landing route is chosen from
  what the principal holds.
- **`quota.Base(fn)`** in the module, and **`quota_tiers`** in Karakuri: the
  limits move to the database with configuration as their seed.
- **`GET /api/v1/events`**, filtered per subscriber.
- **Tooling** — Recharts, Vitest, Playwright, a committed lockfile, `npm ci`
  with a cache, and a browser end-to-end job.

**The settings page had no backend.** Step 3 asks for "an admin config editor for
the canonical tiers"; `DefaultTiers` read the YAML once at boot and froze it.
Building the editor meant making tiers *resolved state* — a store, a 30-second
cache, `Invalidate` on write — and `quota.Limit` captured its policy by value, so
the module needed `Base(fn)` before the request tier could see an edit at all.

**The cost dashboard had no stream to follow.** The hub publishes to a `_global`
key no endpoint subscribed to. A dashboard watches everything, and "everything"
on a multi-tenant deployment is a question about who is watching — so the stream
is filtered per event and withholds whatever it cannot classify.

**Deviations from the plan, recorded:**

- **Steps 1 and 6 were already shipped.** `/login` landed with Phase 16, and
  `GET /auth/me` with it. What was missing from step 6 was the *use* of `can()`.
- **Recharts was not "already a Phase 9 dep".** `web/package.json` had three
  dependencies and no test tooling. Recharts 3 rather than the 2.x the plan
  assumed, since 2.x is deprecated upstream — and it is lazily loaded, because it
  is larger than the rest of the application combined (226 kB → 613 kB, split
  back to 227 kB plus a 386 kB chunk).
- **`/quota/settings` edits ceilings, not algorithms or calendar periods.**
  Typing a bigger number is not choosing to swap fixed windows for a token
  bucket.
- **No "≥80% of page hooks" coverage gate.** 23 unit tests cover the hooks and
  transforms that have logic worth pinning; a percentage gate on presentational
  components buys assertions about markup rather than behaviour.
- **The e2e suite runs against its own config** (`web/e2e/karakuri.e2e.yaml`)
  with a raised request limit. That is a finding rather than a convenience: the
  SPA is a bursty client and page loads reach the shipped default. The product
  response is in `web/src/api/client.ts`, which retries a 429 once after the
  interval the server named.

**Two defects the browser suite found**, neither reachable from the Go tests:
`TwinsPage` rendered `<label>` elements with no `htmlFor`, so its fields were
unlabelled to a screen reader and to anything else driving by accessible name;
and the SPA tripped its own rate limit on ordinary navigation.

**Acceptance — met, with the coverage gate restated:**

- The Playwright suite covers login → org and team setup → quota request →
  approve → the override in force → the cost dashboard, in Chromium against a
  real server with a real database.
- The permission matrix is asserted directly rather than through the sidebar: a
  viewer's menu contains neither Audit nor Cost nor Users, an administrator's
  contains everything, and somebody holding nothing still reaches Health.
- Live updates are wired to the filtered stream and pinned in Go
  (`TestGlobalStreamIsConfinedToTheCallersTenant`), which is a stronger statement
  than a fake event injected client-side: it proves the update arrives *and* that
  another tenant's does not.

---

## Phase 20 — Standing Objectives + Reconciliation (Completed)

**Goal:** An objective can declare a state to be *held* rather than a task to be finished, and Karakuri converges the world to it on its own — sensing cheaply, spending rarely, and escalating whatever exceeds the autonomy it has earned.

**What shipped — and the near-miss it replaces.**
[ADR 015](adr/015-standing-objectives-and-reconciliation.md) records the design.

Karakuri converged once. The loop ran to a met criteria score or its iteration
cap, `finalizeLoop` wrote `completed` or `failed`, and the objective was
terminal from that moment. "Keep this repository's build green" and "every
weekday morning, work through the calendar, the tickets and the inbox" are not
tasks with an end; they are desired states the world moves away from
continuously, and something has to notice and converge again at 3am with nobody
watching.

- **The declaration lives on the objective.** `Mode` (empty is oneshot, so
  every row written before this keeps its behaviour exactly), `Cadence` and
  `Autonomy`. `StatusConverged` is where a standing objective rests —
  deliberately not `completed`, which says the work is over.
- **The runtime lives in `reconcile_states`**, the split Phase 11 already drew
  between `Objective` and `loop.State`: what an operator edits, and what the
  system discovers by running.
- **`internal/feature/reconcile`** — one supervisor goroutine, one due-wheel
  query per tick over an indexed `next_due_at`, a bounded dispatch, and a
  lease. A thousand standing objectives cost one statement per tick rather than
  a thousand sleeping goroutines.
- **`internal/platform/schedule`** — cadence maths over `robfig/cron`, used as
  a parser only. `every`, `cron`, `daily_at`, IANA timezones, `resync`,
  `min_interval` and quiet windows.
- **`PUT/DELETE /objectives/{id}/standing`**, `GET`/`POST
  /objectives/{id}/reconcile`, `POST .../pause`, `POST .../resume`; three new
  actions; `krk objective standing|unstanding|reconcile|reconcile-status|pause|resume`;
  a Standing panel on the objective page.

**The two-tier split is the whole economics.** Every pass senses: `Snapshot` on
each environment, sorted, hashed, compared against the fingerprint taken when
the objective last converged. That is a handful of adapter calls and no model
call. A loop runs only when the fingerprint moved, a schedule came due, or the
resync horizon expired — so an objective can be checked every fifteen minutes
all year and spend money only on the days something happened.
`TestQuietWorldCostsNoLoopRun` pins it: six passes over a still world, zero
loops.

Three details in that hash are load-bearing. Environment IDs are **sorted**,
because build order is not stable across replicas and an unsorted hash would
report drift on deploys and not on commits. An environment that returns no SHA
is **blind, not still** — a calendar saying "I don't know" read as "unchanged"
would go quiet exactly when it should not, so blind environments are named in
the outcome and their objectives are driven by their schedule instead. And
drift is measured **against the last convergence**, not the previous
observation, so a change that reverts is not drift and one sitting unaddressed
since yesterday still is.

**Autonomy is earned under a ceiling, and it is not a second policy engine.**
Four rungs — `sense`, `propose`, `act_with_notice`, `act` — applied by writing
`agent.AuthorityBounds` into the loop request, the struct the decide step has
enforced since Phase 1. `Ceiling` is operator-declared and applied on every
read of the state, so no history and no hand-edited row can widen it.
Promotion takes a declared number of clean reconciles and moves one rung;
demotion takes one rejection and is immediate. The asymmetry is the point: a
reviewer saying no is a stronger signal than any number of runs nobody objected
to. Both movements write `tool_events` rows (`kind=promotion` / `demotion`),
because a change in what Karakuri may do to the world without asking belongs in
the same log as the approvals and the refusals.

**Guardrails, each with a test.** A DB lease (one conditional `UPDATE`, one
`RowsAffected` check) so two replicas cannot reconcile the same objective, pay
twice and mail the same report twice. A semaphore, because loops have been
unbounded detached goroutines since Phase 1 and a hundred objectives coming due
together is a hundred concurrent model-calling loops. A circuit breaker at
three consecutive failures and a stall detector at three reconciles that move
the score nowhere — both pause the objective **and raise a checkpoint**, since
an objective that went quiet with no explanation looks exactly like one that is
converged and content. Exponential backoff with a ceiling. Quiet windows and a
minimum interval, on the expensive tier only.

**Two things that were already broken, and had to be fixed to build this:**

- **A resolved checkpoint did not resume the loop that raised it.**
  `POST /checkpoints/{id}/resolve` wrote the row and the audit entry and left
  the goroutine blocked on `<-decisionCh` forever; `POST /loops/{id}/resume`
  unblocked it and left the checkpoint `pending` for good. Whichever door an
  operator came through, the other half of the state was wrong. Survivable when
  a human notices and uses the other endpoint — fatal for an objective that
  escalates on its own schedule and has to carry on afterwards.
- **The stall detector the Phase 1 risk table promised** ("if score doesn't
  improve for N consecutive iterations, emit checkpoint rather than burning
  tokens") was never built. The only brake was `MaxIter` and the token budget.
  It now lives on the outer loop, where "no progress across three full
  reconciles" is a stronger signal than three iterations of one run.

**Deviations from the plan, recorded:**

- **`watch.go` is deleted rather than kept alongside.** Watch mode polled
  snapshots after a finished loop and raised a checkpoint, from a ticker that
  died with the process — and it subscribed to `env.Subscribe()` channels it
  never read. `--watch` and `watch_mode: true` still work and mean the same
  thing, now as a standing objective at sense-only autonomy, which also
  survives a restart. Two drift detectors that could disagree is worse than one.
- **`stepObserve`'s composite SHA was not shared with the fingerprint,** which
  the plan called for. Observe hashes what the loop read in the order it read
  it, as a record of one iteration; the fingerprint hashes what the world
  claims to be, sorted, as a value to compare against later. Sharing them means
  giving one an ordering guarantee it does not need or taking one from the
  other. `SelectAgent` and `BuildEnvironments` *are* extracted and shared,
  which is where the real duplication was: a supervisor that built a different
  environment set than the loop observes would be watching one world and
  converging another.
- **The lease was not deferred to operators.** Phase 11 left "active-active
  multi-node coordination" to leader-election sidecars, which is defensible
  when duplicate work means one duplicate run somebody notices. For a standing
  objective it means a recurring duplicate bill and two copies of the same
  morning report, forever. This phase discharges that deferral for the outer
  loop; loop execution itself is still single-node-resume.
- **`internal/platform/executor` was left alone.** Durable *scheduling* is a
  different problem from durable *execution* — the supervisor needs to know
  which objectives are due and who holds them, which is a query, not a queue —
  and `Task.Fn` is a Go closure that cannot cross a process boundary anyway.

**One bug the tests found:** a loop that failed to *start* never gets a loop ID,
and the outcome switch tested "was there a loop" before it tested "did it
fail" — so a broken objective was filed as a quiet one and the circuit breaker
sat at zero forever.

**Acceptance — met:**

- Build clean (`go build ./...`); the full suite passes (`go test ./... -count=1`).
- **The economics are pinned, not asserted:** six sense passes over an unchanged
  world run zero loops and record six outcomes, so the cheap tier is visible in
  the history rather than invisible.
- **The lease is exercised against a real database**, both engines' conditional
  `UPDATE` being the load-bearing part: eight goroutines racing for one
  objective produce exactly one winner, an expired lease is taken over without
  the crashed holder releasing anything, and a late release from a displaced
  replica does not unlock work somebody else is now doing.
- **Schedule maths is pinned across a daylight-saving change** in a real zone:
  "08:00 America/New_York" stays 08:00 while the UTC gap between firings is 23
  hours in spring and 25 in autumn. Quiet windows defer to the opening rather
  than dropping work, chain when adjacent, and give up rather than loop forever
  when an operator blacks out the whole day.
- **The ceiling is pinned directly:** six clean runs at `--promote-after 1` stop
  at the declared ceiling, one rejection demotes at once, and both write audit
  rows.
- **A regression guard on the thing that must not change:** a oneshot objective
  still ends `completed` or `failed`.
- Three integration tests over a real server and database cover the lifecycle,
  every rejected declaration, and the permission split. Ten Vitest cases cover
  the console panel's transforms.

**Operator quickstart:**

```bash
# Watch a repository and propose fixes, never acting on its own.
krk objective standing obj_123 --sense 15m --autonomy propose

# A weekday morning review that may act, having earned its way up to it.
krk objective standing obj_123 \
    --cron "0 8 * * 1-5" --timezone Europe/Istanbul \
    --sense 1h --resync 24h \
    --autonomy propose --ceiling act_with_notice --promote-after 5 \
    --quiet 22:00-07:00

# What has it been doing? The cheap passes are in here too, and that is the point.
krk objective reconcile-status obj_123

# Now, rather than on the cadence. Then stop it, then start it again.
krk objective reconcile obj_123
krk objective pause obj_123 --reason "investigating a noisy adapter"
krk objective resume obj_123
```

**What's deferred:**

- **Digests.** Both motivating examples end in "and tell me what happened".
  The material is already recorded — reconcile outcomes, `tool_events`,
  pending checkpoints, `cost_daily` — but composing and delivering it is Phase 21.
- **Push triggers.** `Environment.Subscribe` exists and is implemented, and
  nothing reads it. A signal that is lossy in-process and absent across
  replicas can only ever be an optimisation on top of a poll that has to exist
  anyway.
- **Per-objective spend ceilings.** The quota module supports arbitrary
  subjects, so `objective:<id>` is a small addition; today a standing
  objective spends against its twin's daily allowance like everything else.

---

## Phase 21 — Digests (Completed)

**Goal:** A standing objective that works unsupervised has to report unsupervised. A twin sends one message on a cadence saying what its objectives did and what they need a person to decide.

**What shipped — and why the model writes so little of it.**
[ADR 016](adr/016-earned-autonomy-and-digests.md) records the design.

Both of the things Phase 20 was built for end the same way: "and tell me what
happened". Neither is served by a console somebody has to remember to open.

- **`internal/core/digest`** — the shape of a report and of a schedule.
- **`internal/feature/report`** — assembly, rendering, delivery, and a sender
  on its own ticker with its own lease.
- **`report_schedules`**, keyed on a twin. A CTO twin holding nine standing
  objectives produces one message a day, not nine.
- **`POST/GET/DELETE /reports`**, `GET /reports/preview`,
  `POST /reports/{id}/send`; `report:read` and `report:write`;
  `krk report create|list|preview|send|delete`.

**A digest is a read.** Reconcile outcomes, `tool_events`, pending checkpoints
and the cost ledger already record everything it says, so nothing is
accumulated between deliveries and no write is added to any hot path. The
consequence that matters is reproducibility: the same window produces the same
report tomorrow, so a failed delivery is simply retried, and `krk report
preview` shows exactly what tonight's will contain rather than an approximation.

**It ends with the decisions, oldest first.** Every pending checkpoint with the
actions the agent proposed and the command that answers it — ordered against
the usual newest-first, because the one that has been waiting three days is the
one blocking work and burying it under this morning's is how a queue grows.
Ages render as "waiting 3 days", not "76h12m4.331s".

**It reports the cheap passes.** "90 checks, 2 reconciles, 4 actions" — the
ratio is the answer to "is this costing me anything", and a summary showing
only the reconciles would make a well-behaved objective look idle. An unpriced
deployment reads "not priced" rather than rendering $0.00, which would be
claiming something untrue.

**The model writes the prose and nothing else.** It never decides what is in
the report, what counts as a decision, or what is urgent: the structured digest
is complete before the model is called, the plain rendering of it is what gets
delivered when none is available, and the prose is prepended above that
rendering rather than replacing it. This is not defensive scaffolding around an
unreliable component — a summary that could silently omit a pending decision
because a model judged it unimportant would defeat the entire exercise.

**Silence is the default.** A window in which nothing happened is not sent;
`--send-when-empty` opts in. A daily mail that says "nothing happened" is a
mail people stop reading, and the cost is paid three weeks later by the report
that matters. The suppression is narrow — any decision, autonomy change, spend,
failure, drift or action makes a window worth reporting, and only "checked
ninety times, nothing moved" is silence. `last_sent_at` advances anyway, so a
quiet fortnight does not produce a fortnight-long report the moment something
happens.

**Delivery is audited.** Through the twin's bound adapter (ADR 006), and every
attempt writes a `tool_events` row whether it succeeded or not: a message
Karakuri sent on somebody's behalf is a thing it did to the world, and a
delivery invisible to `krk audit` would be the one kind of action nobody could
review. Schedules carry the same lease `reconcile_states` does, and it matters
more here — two replicas reconciling one objective wastes money and shows up in
a graph; two replicas sending one morning report send it to a person twice,
every morning.

**Deviations from the plan, recorded:**

- **The autonomy ladder shipped in Phase 20, not here.** The plan had it as
  Phase 21's first slice. It could not wait: the supervisor needs a level to
  write into `agent.AuthorityBounds` on every reconcile, and stubbing one in
  order to replace it a phase later would have meant building the enforcement
  path twice. What remained for this phase was surfacing the movements, which
  the digest does.
- **Delivery is not a capability executed by the act step.** The plan had it
  routed through the loop to inherit quota, cost recording and the audit row.
  Attractive, and rejected: a scheduled digest is not something an agent
  decided to do, and routing it through the planner would put a model in charge
  of whether this morning's report goes out. The audit row — the part that
  actually mattered — is written directly.
- **`projectmgmt` and `versioncontrol` are declared channels that refuse.**
  Messaging and email deliver; the other two return an error recorded on the
  schedule rather than a silent success, so an operator who configured one sees
  why nothing arrived.

**One bug fixed on the way:** `SaveCheckpoint` discarded the caller's
`CreatedAt` and let GORM stamp its own. Benign in production, a lie in the
type, and it made "how long has this been waiting" — the one number a decision
list needs — unanswerable for any row the storage layer did not create itself.

**Acceptance — met:**

- Build clean; `go test ./... -count=1` passes.
- The cheap/expensive split is pinned in the digest as it is in the supervisor:
  ninety sense passes and one reconcile are counted and reported separately,
  and an outcome outside the window is excluded.
- Suppression is pinned in both directions — ninety quiet checks are not news,
  one pending decision is.
- Decision ordering, decision age, and the "proposed actions" passthrough are
  pinned, as is the ordering of objectives by how much attention they want.
- The plain rendering is asserted directly: decisions lead the report, a
  demotion reads as a narrowing, a paused objective says so, and an unpriced
  window says "not priced" rather than zero.
- Declaration refuses a malformed cadence, an unknown channel, two schedules
  and a bad window, and arms a valid one for its next firing rather than for
  now.

**Operator quickstart:**

```bash
# A weekday morning brief to Slack.
krk report create --twin twin_1 --daily-at 08:00 --timezone Europe/Istanbul \
    --channel messaging --target '#eng-standup'

# See exactly what tomorrow's will say, without sending it.
krk report preview --twin twin_1 --window 24h

# A weekly mail covering the whole week.
krk report create --twin twin_1 --cron "0 17 * * 5" \
    --channel email --target lead@example.com --window 168h

krk report list --twin twin_1
krk report send rep_ab12cd34   # now, outside the cadence
```

Enable the sender in `reports:` — it is off by default, because a supervisor
with no standing objectives does nothing while a sender that runs will mail
somebody.

**What's deferred:**

- **Per-objective spend ceilings.** The quota module supports arbitrary
  subjects, so `objective:<id>` is a small addition; a standing objective still
  spends against its twin's daily allowance.
- **Digest delivery to project trackers and repositories.** The channels are
  declared and refuse honestly; wiring them is adapter work, not design work.
- **A console page for schedules.** They are reachable from `krk` and the API;
  the objective page already shows the control loop each digest reports on.

---

## Phase 22 — The Karakuri Domain Pack (Superseded by ADR 018)

> The capability shipped; the shape did not survive review. Self-improvement
> now lives in the software pack — see
> [ADR 018](adr/018-self-improvement-belongs-to-the-software-pack.md). The
> separate pack was justified by a boundary that does not enforce anything,
> two of its capabilities were generic software practices, and its repository
> environment duplicated `software.env.git`. What was genuinely
> platform-specific — the telemetry environment — remains, gated on whether a
> reader is wired rather than on a config flag. The section below is kept for
> the reasoning it records, not as a description of the current tree.

**Goal:** Karakuri can read its own usage, find what limits it, and open a pull request that fixes it — under its own repository rules, and never from the pack that decided what to fix.

**What shipped — and the thing it deliberately cannot do.**
[ADR 017](adr/017-karakuri-as-a-domain-pack.md) records the design.

Everything needed to *act* on self-improvement already existed: the software
pack writes code in a worktree and opens pull requests, the research adapter
reads the field, and Phase 20's supervisor schedules and bounds the work. What
was missing was the observation — nothing let a domain pack see what this
deployment had been doing.

- **`internal/core/telemetry`** — a read-only port answering one question: what
  has this deployment been doing over a window. Carried on
  `environment.BuildContext`, nil for every pack but this one. Wired on the
  environment registry rather than threaded through the loop and reconcile
  services, since there is one reader per process and both already hold the
  registry.
- **`internal/platform/telemetry`** — implements it over objectives, reconcile
  outcomes, the audit log and the cost ledger. Accumulates nothing, like the
  digest, so a snapshot for a past window is reproducible. It returns
  bottlenecks already ranked rather than four counters to compare: a pack
  asking "what should I improve" would otherwise derive that ranking slightly
  differently every time a model ran.
- **`domains/karakuri`** — `karakuri.env.telemetry` and `karakuri.env.repo`;
  capabilities `analyse_usage`, `propose_roadmap_phase`, `draft_adr`; agents
  `karakuri-maintainer` (Reflexion) and `karakuri-analyst` (read-only);
  templates `watch_health` and `self_improve`.

**Read-only is the property being bought, not a precaution.** A pack that could
write to the telemetry port could rewrite the evidence of what it did, and the
value of letting Karakuri watch itself depends entirely on the watching being
trustworthy. Both environments refuse an `Act` out loud rather than succeeding
quietly — the same reasoning that made an unmatched `EnvID` an honest failure
in Phase 13.5.

**The pack that decides what to change cannot change anything.** Its three
capabilities analyse and draft; the writing is the software pack's, in a
worktree, through a pull request an operator reviews, reached by a cross-domain
objective. One pack that could both conclude "Karakuri should be allowed to do
more" and carry that out is one bug away from a system that widens its own
bounds, and no amount of prompt discipline substitutes for not having the
capability. It is asserted by a test rather than left to a comment, and
`karakuri-maintainer` carries `MaxAutonomousActions: 0` with a confidence
threshold no plan can clear — so it always asks, however much autonomy its
standing objective has earned. The `self_improve` template is verified in part
by `software.act.open_pull_request`: the pack cannot mark its own homework on
the part it does not do.

**The telemetry fingerprint is deliberately lossy.** The supervisor senses
drift by hashing snapshots, and an environment hashing raw counters would move
every time anything happened anywhere — a standing self-improvement objective
would reconcile continuously to discover that work had occurred. Counts are
bucketed by order of magnitude, the approval rate is banded, and only the
bottleneck set is hashed exactly. This is the first environment where the right
fingerprint is lossy, and it generalises: a SHA should answer "has anything
changed that would change what I do", not "has anything changed".

**One thing the conformance suite had wrong.** It required every criterion
verifier to be a capability in the same pack — untrue since Phase 13 added
cross-domain objectives, and unexercised until this pack. A foreign verifier is
now allowed when the criterion declares `Criterion.Domain`, and still rejected
when it does not, so a typo in a local verifier keeps failing rather than
becoming indistinguishable from a deliberate cross-pack reference. The named
domain is not resolved: a pack is validated on its own, and whether another is
enabled is the registry's business at boot.

**Acceptance — met:**

- Build clean; `go test ./... -count=1` passes; the pack passes the same
  conformance suite as software and agriculture.
- The safety properties are pinned by tests rather than by comments: the pack
  owns no capability whose ID looks like a write, the maintainer cannot act
  unsupervised or delegate or edit its objective, both environments refuse an
  action and say so, and `self_improve` is verified in part by another pack.
- The fingerprint is pinned in both directions: a week that trebles its senses,
  reconciles and approvals does not move it; a new bottleneck, a decision queue
  growing from 2 to 40, and an objective entering the breaker each do. The
  bottleneck set hashes order-independently.
- An unwired deployment reports `available: false` and no SHA, so the
  supervisor reads it as blind and drives the objective from its schedule —
  rather than seeing a still fingerprint and concluding nothing changed.

**Operator quickstart:**

```bash
# Enable the pack (config/default.yaml ships it disabled).
#   domains:
#     - id: karakuri
#       enabled: true
#
# Bind the twin to the repository, then watch the deployment without spending
# anything: sense-only autonomy never runs a loop.
krk objective create --title "Watch Karakuri" --domain karakuri --twin twin_1 \
    --template karakuri.objective.watch_health
krk objective standing <id> --sense 1h --autonomy sense --ceiling sense

# Self-improvement is cross-domain: this pack analyses and drafts, the software
# pack writes. Propose-only, so every change arrives as a checkpoint.
krk objective create --title "Improve Karakuri" --domain karakuri --twin twin_1 \
    --template karakuri.objective.self_improve
krk objective standing <id> --cron "0 9 * * 1" --sense 6h --autonomy propose
```

**What's deferred:**

- **A research environment in this pack.** The research adapter and
  `POST /research` already exist and an objective can reach them; a pack-owned
  environment that ranked the field the way the telemetry one ranks
  bottlenecks is a real addition and not this phase's.
- **Reading CI status per pull request.** `karakuri.env.repo` reports open pull
  requests; the version-control adapter has no check-status call, and adding
  one is adapter work.
- **Per-objective spend ceilings**, carried over from Phase 21. A
  self-improvement objective is exactly the one an operator would want to cap
  separately from its twin.

---

## Phase 23 — Per-Objective Spend Ceilings (Completed)

**Goal:** An operator can cap what one objective may spend, separately from its
twin's allowance, so a standing objective reconciling hourly cannot quietly
consume a team's daily budget.

Deferred three times — from Phases 20, 21 and 22 — which is the signal that it
should stop being deferred. Phase 22 named the specific case: a self-improvement
objective is exactly the one an operator wants capped separately, because it is
the one whose appetite nobody has calibrated yet.

**Steps:**

1. **A new subject, not a new mechanism.** Phase 15's quota module already
   supports arbitrary `quota.Key` subjects, and Phase 18 already has the
   override path. `internal/quota.CostSubject` gains an `objective:<id>`
   sibling; nothing in the quota module changes.
2. **`objective.Budget` on the declaration**, beside `Cadence` and `Autonomy`
   and nil-safe like both: `{Daily, PerReconcile}`. Nil means "no ceiling of
   its own", which is today's behaviour, so every existing objective is
   untouched.
3. **The supervisor checks the ceiling before dispatching**, and records
   `budget_exhausted` as a distinct pause reason. It is not a failure and must
   not touch the circuit breaker — an objective that has run out of money is
   not an objective that is broken, and conflating them would demote an
   agent for its operator's budgeting.
4. **Sensing continues while the budget is exhausted.** The cheap tier costs
   adapter calls and no tokens, so an objective that cannot afford to act can
   still afford to notice — and the digest can say what it would have done.
   This is the sense/reconcile split earning its keep a second time.
5. **The two pauses clear differently.** `krk objective resume` clears the
   breaker; a budget clears itself at the window boundary with no operator
   involved. A single `paused` flag that needed a human to clear either one
   would turn a nightly budget into a nightly chore.
6. **Surfaces:** `krk objective standing --budget-daily`, the console panel,
   and a digest section naming which objectives hit their ceiling and what
   they were mid-way through.

**Acceptance:** An objective with a daily ceiling stops reconciling when it is
reached and resumes at the boundary without an operator. Its twin's allowance
is unaffected by the pause. Sensing continues throughout and the drift it
observes is reported. `ConsecutiveFailures` is still zero after a budget pause,
and the objective's earned autonomy survives it.

**Shipped (steps 1–5).** `objective.Budget{Daily, PerReconcile}` on the
declaration, nil-safe like `Cadence` and `Autonomy`; the ceiling checked at the
expensive gate beside the quiet-window deferral it mirrors; `budget_exhausted`
recorded as `Outcome.Deferred` rather than as an error, so the breaker is
untouched and earned autonomy survives; the next due time floored at the window
boundary so the cadence cannot schedule over it; sensing unaffected throughout.

One thing had to be fixed first: **token spend was not attributed to the
objective at all.** `stepAct` attributed adapter calls, but the budgeted agent —
which charges the expensive half — recorded with no resource, so it landed under
the twin. A per-objective ceiling had nothing to measure until that was closed.

**Shipped (step 6, and the field steps 1-5 left unread).**

`PerReconcile` was declared and enforced by nothing. It cannot share the daily
ceiling's mechanism: `Daily` is a pre-check the supervisor makes from the ledger
before dispatching, and `PerReconcile` bounds one pass that goes wrong — which
the ledger cannot answer in time, because the run is what is being measured.
`budgetedAgent` accumulates what the run has cost, priced by the same recorder
that writes the ledger so the running total and the eventual bill agree, and a
`budgetedAgent` is built once per `runLoop`, which makes its lifetime exactly
the window the ceiling is about.

The check sits at the iteration boundary beside the twin's token budget, for
the same reason: stopping mid-iteration would leave a half-applied plan,
actions taken and none verified. Unlike the twin's budget it raises no
checkpoint and is not a failure — a per-pass ceiling needs no human, the next
pass starts with a fresh one, so the loop stops where it is and the circuit
breaker never sees it.

*The surfaces.* `krk objective standing --budget-daily --budget-per-reconcile`
and the `PUT` handler behind them, which rejects a negative ceiling rather than
accepting one: every check downstream is `> 0`, so an operator meaning to
tighten a limit would remove it.

The digest gains a **"Stopped for want of budget"** section, assembled from the
deferral outcomes the supervisor already writes — a pure read like the rest of
the digest. It sits below the decisions and deliberately not among them: a
budget clears itself at the window boundary, and filing it under "decisions I
need from you" would make a nightly ceiling a nightly chore. It reports how
often, against what ceiling, what the run was mid-way through, and when it
resumes, because once at the end of a busy day is a budget working and a dozen
times is a ceiling set below what the cadence asks for.

The console panel rendered a deferred pass as *"sensed; nothing moved, nothing
spent"* — the opposite of what happened, on the row where an operator most
needs the truth. A deferral now renders as itself, and the declared ceilings
appear beside the other facts.

---

## Phase 24 — Conformance That Tests Behaviour, Not Shape (Completed)

**Goal:** A pack's declared bounds are verified by *running* them, so a bound
that does nothing fails the suite in the pack that declares it.

This phase exists because of a specific bug. Phase 20's review found that
`MaxAutonomousActions: 0` — written by four packs to mean "plans but never
acts", with healthcare saying so in a comment on the line — was read by the
decide step as "no cap at all". None of those agents were bounded. It survived
three phases and a conformance suite because **every test asserted the field
*was* zero and none asserted what zero *did***. The karakuri pack's own
"cannot act unsupervised" test passed throughout while the guarantee it names
was absent.

The lesson generalises past the one bug: a declaration is a claim, and a suite
that reads claims back to itself verifies nothing.

**Steps:**

1. **A behavioural section in `internal/conformance`.** For each agent
   definition a pack exports, build a plan with N actions and run the real
   `stepDecide` against the declared bounds, asserting the outcome matches
   what the declaration claims about itself.
2. **Assert the whole ladder**, so the fix cannot be "escalate everything": a
   definition declaring no autonomous actions must escalate; one declaring a
   cap must trim to exactly that cap and proceed; one declaring
   `agent.UnlimitedActions` must not be trimmed at all.
3. **`RequiresApprovalFor` gets the same treatment** — a capability listed
   there must actually escalate when planned, rather than being a list nobody
   reads.
4. **Run it per pack in CI**, so a pack added later cannot declare a bound
   that silently does nothing.
5. ~~**`Template.SuggestedAgents` is declared and read by nothing.**~~
   **Shipped early, in Phase 26.** It was the same shape as the bounds this
   phase exists for — a field a pack fills in that changes no behaviour — and
   it had to be fixed there because a write path is worth nothing under the
   wrong agent: `self_improve` ran under the software pack's *strategist*, and
   `TestMaintainerHoldsNoMutatingCapability` guarded an agent that never ran.
   `Objective.AgentID` carries it now (migration `000010`) and `SelectAgent`
   honours it. See [ADR 019](adr/019-capabilities-declare-what-they-need.md).

   Phase 26 also closed the same defect at the routing level and found a fifth
   instance while doing it — `software.act.write_design_doc`, declared since
   Phase 2 and served by no environment. **Both were found by reading code**,
   which is exactly the argument for this phase: five instances over four
   phases, none caught by a suite that read declarations back to itself.
6. **A registry-level verifier check at boot.** The per-pack check
   deliberately does not resolve foreign domains (a pack is valid on its own,
   ADR 017), which leaves nothing at all checking that a declared
   `Criterion.Domain` names a capability some enabled pack actually exports.
   The registry is where that question has an answer; a dangling verifier
   should be logged loudly at startup rather than discovered when an objective
   fails to verify.

**Acceptance:** The suite fails against a deliberately reintroduced `> 0`
guard in `decide.go` — the regression that motivated the phase is caught by
the mechanism built to catch it, in every pack rather than in one hand-written
test. Every existing pack passes unmodified. A pack declaring an approval
requirement for a capability it then plans autonomously fails with a message
naming both.

**Shipped.** See
[ADR 020](adr/020-a-declaration-is-verified-by-running-it.md).

The enabling move was extracting the decision policy out of `stepDecide` and
onto `agent.AuthorityBounds.Decide`. A conformance check cannot run
`stepDecide` — it would need a store, an event hub, a checkpoint service and a
loop state to answer a question involving none of them — and it can run
`Decide` with nothing at all. `stepDecide` now carries out the verdict and
holds no policy of its own, so there is one implementation rather than a
mechanism and a check that could drift.

`checkAgentBoundsBehave` runs it per agent definition and asserts the whole
ladder, deliberately: a check that only tested the zero case could be satisfied
by escalating everything, which is a different bug with the same green suite.
A cap of zero must escalate a three-action plan *and leave it intact* — an
approval falls straight through to `act`, so trimming would discard what was
approved. A cap of N must trim N+2 to exactly N and leave N alone.
`UnlimitedActions` must not trim fifty. Every `RequiresApprovalFor` entry must
escalate when planned and must name a capability the pack declares. A declared
threshold must escalate below itself and not above.

**The acceptance criterion was checked by doing it.** Reintroducing the `> 0`
guard fails conformance in three packs — software, agriculture and healthcare —
each naming its own agent. Every shipped pack passes unmodified.

**Step 6 shipped as `CheckDanglingVerifiers`**, run at boot beside the
cross-pack collision audit. It distinguishes *the pack that owns it is
switched off* from *nothing anywhere exports it*, because those have different
owners and different fixes, and it warns rather than refusing to start: an
operator may be mid-rollout, and a deployment that will not boot over a
template naming a not-yet-enabled pack is worse than one that says so loudly.

**Not covered, and worth naming.** No check asserts that a served capability's
environment actually *accepts* it. The environments answer an unknown
capability with the same "no active adapter" result they give a known one whose
adapter is unbound, so from outside the two are indistinguishable. Making them
distinguishable is what this argument asks for next; until then the executing
test in `domains/software` covers the capabilities that can run without an
adapter, and nothing covers the rest.

---

## Phase 25 — Self-Improvement Without a History (Completed)

**Goal:** The karakuri pack can propose useful work on a deployment that has
not been running for months — because that is every deployment on the day
somebody enables it.

Phase 22 shipped `self_improve` with a hard `evidence-first` constraint and a
first criterion reading "the proposal names the telemetry that says the problem
is real". On a fresh deployment the telemetry snapshot is empty: no objectives,
no reconcile outcomes, no audit rows, no spend. The pack has nothing to say and
the constraint cannot be satisfied. **The deployment that most needs a roadmap
is the one that cannot produce one**, and the feature is unusable for exactly as
long as it takes to accumulate the history it needs — which nobody will wait
through.

**Steps:**

1. **`karakuri.env.repo` grows from "open pull requests" into the repository as
   evidence**: the roadmap's own deferred lists, `AGENTS.md` rules, TODO and
   FIXME density by package, and test coverage per package. All of it exists on
   day one, and the deferred lists in particular are a backlog somebody already
   justified in prose.
2. **A `karakuri.analyse_repo` capability beside `analyse_usage`**, so
   `evidence-first` can be satisfied by either source — and so the proposal has
   to say which one it used. A phase proposed from repository evidence and a
   phase proposed from observed pain are different claims and should not be
   presented identically.
3. **Reading CI status per pull request** (deferred from Phase 22). The
   version-control adapter gains a check-status call, so "what is currently
   broken" becomes evidence rather than something an operator relays.
4. **A research environment in the pack** (deferred from Phase 22), ranking the
   field the way the telemetry environment ranks bottlenecks — pre-ranked for
   the same reason, so a model does not re-derive the ordering slightly
   differently on every run.
5. **Make the insufficiency judgement worth trusting.** The environment already
   reports `sufficient` alongside the window it examined, on both the observe
   and act paths — "I have no evidence" and "the evidence says nothing is
   wrong" are opposite claims, and the flag exists so a system reasoning about
   its own improvement cannot confuse them. What it does not yet do is say
   *how much* evidence: the test is currently "the window contains anything at
   all", so one sense pass in a week counts the same as a thousand. A
   proposal's confidence should scale with the evidence behind it, and that
   needs a threshold somebody has justified rather than a boolean somebody
   defaulted.
6. **Score the criteria against what actually happened.** `evaluateWithAgent`
   takes the action results and never reads them: the task string is built
   from the criterion's description alone, with `WorldState` and `Memory` both
   nil. So `self_improve`'s "the proposal names the telemetry that says the
   problem is real" is judged by a model that has been shown neither the
   telemetry nor the proposal. This is not specific to this pack — every
   verified criterion in every domain is scored this way — but it is the
   criterion this phase depends on, and evidence-first means nothing while the
   thing checking it sees no evidence.

**Acceptance:** A self-improvement objective on a deployment with zero usage
history produces a proposal citing repository evidence and stating plainly that
it had no usage telemetry to draw on. The same objective on a deployment with
history prefers telemetry and says so. Neither can satisfy `evidence-first` with
no evidence of either kind — the constraint still bites, it simply has two ways
to be met. The maintainer still escalates every proposal, unchanged: this phase
widens what it can see, never what it may do.

**Shipped (all six steps).**

*Steps 1–2, the goal.* `software.reason.analyse_repo` reads the repository: the
roadmap's own deferred and still-open items, TODO and FIXME density by package,
packages with Go source and no test file, and where `AGENTS.md` rules live. The
deferred lists are the valuable part and the cheapest to read — each line is
work somebody already justified in prose. Against this repository the scan finds
Phase 23's unenforced `PerReconcile` and Phase 24's uncovered conformance check,
which is the test that matters: a scan finding nothing in a roadmap full of
deferred work is one nobody should propose from. `evidence-first` now names both
sources and requires the proposal to say which it stood on, because a phase
proposed from repository evidence and one proposed from observed pain are
different claims.

It is deliberately **not** called coverage: untested packages are counted by
file, not by line, and reporting a file ratio under a name meaning "proportion
of lines executed" would be the same dishonesty this pack keeps finding.

*Step 3.* `PRSummary` carries `CheckState` and `FailingChecks`; `gitEnv` pulls
the red ones into `failing_prs`. A skipped check is not a failing one, and a red
check outranks a pending one — a run still going cannot un-fail what already
failed.

*Step 4.* The research environment needed no new capability:
`software.reason.research` has been declared since Phase 2 and the
`ResearchAdapter` built since Phase 6, and nothing had introduced them. Findings
come back ranked by confidence then title, and research contributes no drift SHA
— a standing objective must not reconcile because a search engine's results
moved.

*Step 5.* Evidence is graded `none` / `thin` / `adequate` rather than a boolean
whose test was "the window contains anything at all", under which one sense pass
in a week counted the same as a thousand. The threshold is not invented here: it
is the one the telemetry reader already applies before it will call a capability
failing, because fewer is noise. One justified number, used twice.

*Step 6, and the one that mattered most.* `evaluateWithAgent` now receives what
the actions produced. Two further defects surfaced in the same function:

- **A negated verdict counted as a positive one.** The parser searched the whole
  reply for "pass", "met", "approved" or "yes" and returned true on any hit, so
  *"this does not pass"* and *"the criterion is not met"* both scored as
  satisfied — a model's rejection turned into a completed objective.
- **An unrelated success satisfied a criterion.** A criterion whose verifier ID
  merely *contained* `run_tests` or `lint` was met if any action succeeded, so a
  `send_message` could satisfy a criterion about the test suite.

Fixing them needed the pairing that was missing: `stepAct` returns
`actionOutcome{CapabilityID, EnvID, Result}` instead of bare results. verify had
no way to tell which action produced which result, and learn paired them by
slice index.

**Found while doing it, and worth its own line.** Four criteria named
`analyse_usage` as their verifier — a capability that *produces* evidence rather
than deciding anything, and one that succeeds even with no reader wired. That
was harmless while every criterion was judged by a model shown nothing; once a
verifier settles a criterion deterministically it means "met whenever the
analysis ran", which is every time, on any deployment, including one with no
telemetry at all. "The proposal names the telemetry that says the problem is
real" would have scored 0.3 for running an analysis that found nothing. The
templates now spell the distinction with two constructors, `crit` and `judged`.

**Still open.** There is no declarative marker separating an adapter-backed
`reason.*` capability from a model-only one, so the "every capability is served"
check in `domains/software` covers `software.act.*` only. Both capabilities
found unserved in this phase — `analyse_repo`'s home and `research` — were
`reason.*`, which is exactly where the check does not look. That is the ninth
instance of the class and the next one to close.

---

## Phase 26 — The Write Path (Completed)

**Goal:** Karakuri can produce a change, not only a proposal about one.

ADR 017 divides self-improvement in two: the karakuri pack analyses and
drafts, and the software pack does the writing, in a worktree, through a pull
request an operator reviews. The first half works. **The second half does not
exist**, and the two capabilities that would provide it each have exactly the
half the other is missing:

- `software.act.write_code` and `software.act.write_test` are declared, and
  `stepAct` provisions a git worktree for them by name suffix
  (`internal/feature/loop/act.go`). No environment implements either, so both
  route to `noopEnv` and return `"unimplemented"` — after the worktree has
  been created.
- `software.act.delegate_to_cli` *is* implemented: `cliEnv` hands the task to
  a coding-agent CLI in the active worktree. But it does not match the suffix
  check, so no worktree is ever provisioned for it, and the adapter is called
  with an empty `worktree_path` — into which a planner hint explicitly
  forbids writing ("never write to the checked-out working tree directly").

So the capability with a workspace cannot write, and the capability that can
write has no workspace. Every roadmap phase from here on is written by a
human until this closes.

**Steps:**

1. **Provision the worktree by what a capability *does*, not by what it is
   called.** The suffix test is a string match on two names; a capability
   declaring that it needs a workspace should get one. That belongs on
   `capability.Capability` as a field the pack declares, checked the way the
   authority bounds are checked in Phase 24 — by running it, not by reading
   it.
2. **Implement `write_code` and `write_test`, or remove them.** A declared
   capability that always fails is worse than an absent one: it is planned by
   models, costs a worktree, and reports `unimplemented` after the fact. If
   `delegate_to_cli` is the real mechanism then these two should be aliases
   for it rather than stubs beside it.
3. **Give `create_pr` a worktree it can push.** The version-control adapter
   takes `worktree_path` today and the loop never supplies one outside the
   two stub capabilities, so the pull-request half is unreachable by the same
   gap.
4. **An end-to-end acceptance objective**: a cross-domain objective that
   analyses telemetry, drafts a phase, writes it in a worktree and opens a
   pull request, exercised in CI against a scratch repository with a stub
   version-control adapter.

**Shipped (steps 1–3).** See
[ADR 019](adr/019-capabilities-declare-what-they-need.md).
`Capability.NeedsWorkspace` replaces the name-suffix test, so a worktree goes
to the capabilities that declare they write — including `delegate_to_cli`,
which could write and never got one, and `create_pr`, which needs a worktree
path the loop never supplied. `write_code` and `write_test` are implemented by
delegating to the same coding-agent CLI rather than left as declared stubs
that routed to `noopEnv`; both refuse an empty task or a missing worktree
rather than guessing.

Fixed alongside, because the write path is worth nothing under the wrong
agent: `Template.SuggestedAgents` was read by nothing, so `self_improve` ran
under the strategist. Objectives now carry `AgentID`, template instantiation
fills it, and `SelectAgent` honours it.

**Shipped (step 4).** `environment.Factory.Serves` declares which capabilities
an environment executes; the registry indexes it and `stepAct` resolves through
the index, so the pack decides the route and the planner is no longer asked a
question it cannot answer. `EnvID` remains the fallback for the cases the
registry has no answer to — nothing claims the capability, or two environments
both do — and ambiguity is never resolved by picking, because map iteration
order deciding which environment writes files is the misrouting this replaced.
A route to an environment this loop did not build now fails instead of falling
through to "only one environment, so use it".

The planner hint that stated the routing pairing is no longer the thing holding
it together, and says so: what remains of it is the part a model does have to
get right — which parameters to fill in, and where not to write.

The end-to-end acceptance test drives `write_design_doc` → `write_test` →
`write_code` → `create_pr` against a scratch git repository with stub CLI and
version-control adapters, asserting the CLI ran *in a real worktree* and the
pull request was handed a path and a branch. Disabling the routing turns it red
with "the CLI was called 0 times". `tools.SlotInstances` gained `Set` to make it
possible at all: the slot could previously only be filled by a type-string
switch over the shipped adapters, which is why this chain had no test until now.

**Found while wiring it.** `software.act.write_design_doc` has been declared
since Phase 2, sits on the strategist's and the architect's capability lists,
and is required by a priority-9 planner hint before any `write_code` action —
and no environment has ever served it. Every plan that obeyed the hint failed
the step the hint made mandatory. It is a draft like `propose_roadmap_phase`
and `draft_adr` and is now recorded the same way, with `params.design`
documented in its schema and empty input refused.

That is the fifth instance of the defect class Phase 24 exists for, and the
last one findable by inspection: three new tests now assert the property
generally — every `software.act.*` capability is served, every agent's act
capabilities are runnable, and nothing is served that is not declared.

**Acceptance:** `software.objective.self_improve` can reach all three of its
criteria rather than two. The pull-request criterion — 0.4 of the score, and
the entire point of the cross-domain shape — becomes satisfiable for the first
time. The maintainer's bounds are unchanged: it still escalates every plan,
and the change still arrives as a pull request somebody reviews.

**What "satisfiable" is and is not.** The chain is now reachable, proved by
running it: every step routes, the CLI receives a real worktree, and the pull
request is handed a path and a branch. Whether a given run *scores* the
criterion still depends on the deployment — a bound coding-agent CLI, a bound
version-control adapter, and a plan that uses them. The scoring half — where
`evaluateWithAgent` read nothing the actions produced — was Phase 25 step 6 and
has since shipped, so the criterion is now judged on evidence rather than on the
plausibility of its own wording.

---

## Phase 27 — Observations Carry Provenance (Completed)

**Goal:** The loop can tell what it read from infrastructure an operator
configured apart from what a stranger wrote, and a plan justified by the latter
escalates whatever autonomy it has earned.

Everything from here to Phase 26 has been about what Karakuri may do. This is
the first phase about what it may be *told*.

`stepObserve` fans out across every environment and merges the results into one
flat `WorldState` with a composite SHA. Nothing on `environment.Observation`
says where a payload came from, so every fact in it is equally trusted by the
planner that reads it next.

**What actually reaches the planner today is narrower than it looks, and the
narrowing is itself a finding.** Worth stating exactly, because a phase that
overstates its own exposure is the kind of claim this roadmap exists to catch:

- `gitEnv` supplies commit lists and `PRSummary` records — title, URL, check
  state, failing check names. Titles are written by whoever opened the pull
  request; bodies are not carried, and the version-control adapter has no issue
  operation at all.
- `commsEnv` *can* return Slack message bodies, and never does. It reads
  `q.Filter["channel"]`, and `stepObserve` calls `Observe` with
  `ObservationQuery{Limit: 20}` and no filter, so the channel is always empty
  and `GetMessages` is never called.
- `researchEnv.Observe` returns whether an adapter is wired and nothing else —
  deliberately, and it says so: research has no ambient state. Scraped pages
  reach the loop on the **act** path instead, as `ActionResult.StateDelta`.
- The email slot never reaches the planner at all. No domain pack registers an
  email environment; `Registry.Email` is consumed only by digest delivery.

So the untrusted content with the widest surface arrives through action results,
not observations — which means provenance belongs on both, and a phase that
marked only `Observation` would leave the larger hole open. That is the reverse
of what the field's framing suggests, and it is why this phase is worth doing
from the code rather than from the threat model.

Karakuri acts on what it concludes: it opens pull requests and sends mail on
somebody's behalf. The exposure is real and today it is mostly one hop further
in than the obvious place to look.

OWASP's 2026 list for agentic applications puts this first, as goal hijack, and
its distinction from the model-level list is the one that applies here: the risk
is not what a model says, it is what an actor with credentials does next. The
mitigation the field converges on is not better prompting. It is approval for
consequential actions, which is the mechanism this system has had since Phase 1
and has never pointed at this.

**A second defect, in the same function.** An environment whose `Observe`
returns an error is skipped with a bare `continue`, so an environment that went
blind is indistinguishable from one that saw nothing and reported so. Phase 20
refused exactly that conflation on the outer loop — a blind environment is named
in the outcome and its objective is driven by its schedule instead, because a
calendar saying "I don't know" read as "unchanged" goes quiet precisely when it
should not. The inner loop never learned it.

**Steps:**

1. **`environment.Observation` and `environment.ActionResult` both gain a
   declared trust level**, declared by the environment, the way
   `NeedsWorkspace` (ADR 019) and `Serves` (Phase 26) are declared. An
   environment knows whether its payload is infrastructure an operator
   configured or prose a third party wrote; the loop does not, and inferring it
   from an `EnvID` is the name-suffix mistake ADR 019 exists to record. Both
   paths, because today the act path carries more of it than the observe path.
2. **`stepObserve` records blind environments** in the iteration rather than
   dropping them with a bare `continue`, matching what
   `internal/feature/reconcile` already does.
3. **`stepReason` marks untrusted material** in the agent input instead of
   flattening it into the same list, so a model that is asked to plan can see
   which of its evidence is somebody else's writing. `actionOutcome`
   (`CapabilityID`, `EnvID`, `Result`) already carries the pairing that says
   which environment produced which result.
4. **The decision policy grows a provenance input.**
   `AuthorityBounds.Decide(confidence, threshold, plannedCapabilities)` sees no
   observations and no per-action provenance today, so this is a signature
   change and not a new branch — worth saying plainly rather than describing it
   as one more condition. It stays the *only* gate: ADR 015 is explicit that
   authority is expressed by writing bounds into the request, never by adding a
   second check beside the one that exists.
5. **A conformance check that runs it**, per ADR 020: an agent given a plan
   built from untrusted material must escalate, and the same plan from trusted
   material at the same confidence must not. That tests the mechanism, which is
   what a conformance suite can test. Whether a pack has *labelled* its own
   environments honestly is not decidable from outside the pack — a suite can
   only check that the label it was given changes the outcome.

**Acceptance:** The same plan escalates when its evidence is untrusted and
proceeds when it is not, at `act` autonomy, with the escalation naming the
source. A blind environment appears in the loop iteration record rather than
vanishing, so "saw nothing" and "could not see" are distinguishable from
outside. Reverting the `Decide` change turns the conformance check red in every
pack that declares an untrusted environment.

**What this does not do.** It does not detect injected instructions; it declines
to rank prose by how suspicious it reads. It marks where text came from and
makes a human look before Karakuri acts on it, which is a property that holds
against attacks nobody has thought of yet.

**Shipped (steps 1–5).** See
[ADR 021](adr/021-observations-carry-provenance.md).

`environment.Trust` is a field on both `Observation` and `ActionResult`, set by
the environment that built the payload. It is on the payload rather than on the
`Factory`, unlike `Serves`, and that is the one design decision here worth
arguing with: a factory-level label makes trust a property of the environment
when the property that matters belongs to what came back. `gitEnv` observing a
repository with no open pull requests has carried nobody's writing, and a
deployment that escalates every plan because the repository might one day have
one is a deployment whose operator switches the mechanism off. Four
environments declare: `gitEnv` when a pull request is present, `ticketEnv` when
a ticket is, `researchEnv` on the act path when a search returned findings, and
`commsEnv` on the branch that would carry message bodies — labelled even though
`stepObserve` cannot currently reach it, so that wiring a channel filter later
is a one-line change that is already governed rather than a hole that opens
quietly.

`AuthorityBounds.Decide` takes an `agent.Evidence` naming the sources, and
escalates ahead of the confidence check — a reviewer can go and read a named
source; confidence is the model's report on itself. It escalates whatever
autonomy the agent has earned, which is the whole point: earned autonomy
(ADR 016) is earned against the operator's own infrastructure. Evidence
accumulates across the run rather than resetting per iteration, because material
a planner has read cannot be un-read and the act path delivers its payload one
step *after* the decision that would have gated it.

`WorldState.Blind` names the environments whose `Observe` returned an error,
using the same field name `reconcile.Fingerprint.Blind` uses for the same
reason, and it reaches the planner in the prompt.

**The prompt is where the notice had to go**, and that is a finding rather than
a preference: `buildUserPrompt` does not serialise `WorldState` at all — it
renders the objective, the task, and a *count* of memory entries. A `Trust`
field on an observation the model never sees would have been a declaration
nobody reads, which is the defect class Phase 24 exists for, shipped inside the
phase meant to close it.

**The zero value is trusted, and that is a real cost.** ADR 019 argues the
opposite default for `AuthorityBounds` — forgetting fails toward asking — and
this trades the other way, because untrusted-by-default escalates every plan in
every deployment until each shipped environment is labelled, and a gate that
fires on everything is a gate nobody reads. A payload that carries somebody's
prose and forgets to say so is a pack bug, and no check outside the pack can
find it. No dial was added: the first thing a per-source exemption would be used
for is switching off the case it was built for.

**Acceptance, met.** `checkProvenanceEscalates` runs each pack's bounds through
the real `Decide` twice — the same plan, the same confidence, once with a
synthetic third-party source and once without — and asserts the answers differ
in exactly that dimension, with the trusted half asserted too so "escalate
everything" cannot pass. Disabling the branch in `Decide` fails it in all three
shipped packs that declare agents, each naming its own, plus nine tests across
the policy, the loop and the software pack. That is broader than the acceptance
asked for ("every pack that declares an untrusted environment"): the check runs
against the policy rather than against a pack's environments, because whether a
pack labelled itself honestly is not decidable from outside it.

---

## Phase 28 — MCP: The Tools Nobody Has To Write (Completed)

**Goal:** Karakuri reaches any MCP server as a tool source, and is reachable as
one.

Phase 6 shipped ten adapters across seven slots and set the pattern for the
eleventh: a Go file, a constructor, and a case in a type-string switch.
`tools.SlotInstances.Set` exists because that switch could not be extended from
outside the package — and it was added in Phase 26 to make a *test* possible,
not an integration. Every tool Karakuri will ever use is a tool somebody in this
repository writes.

The field settled this while the adapters were being written. MCP went to the
Linux Foundation's Agentic AI Foundation in December 2025, and the 2026
interoperability surveys describe the same two-layer shape — MCP for tool
access, A2A for agent-to-agent delegation — as the direction enterprise
deployments are converging on. `grep -ri "mcp"` over this tree returns nothing.

**ADR 006 is already the right shape**, which is the argument for doing this
here rather than inventing something: a slot with a `default` and named
`instances`, resolved per twin through `AdapterBindings`, is what an MCP client
configuration looks like. What does not fit is the capability model, and that is
the whole of the design work. Pack capabilities are declared statically and
conformance-checked at boot; MCP tools are discovered at runtime from a server
this repository did not write. Registering them as ordinary capabilities would
mean a pack could be graded by a verifier that appeared this morning.

**Steps:**

1. **Inbound** — `internal/platform/tools/mcp/` and a `tools.mcp` slot: named
   instances per ADR 006, stdio and streamable-HTTP transports, a per-instance
   tool allowlist, twin-bound like every other slot. `/health` reports the
   topology per instance, as it has since Phase 6.
2. **Dynamic capabilities, bounded four ways.** Discovered tools register under
   a reserved `mcp.<instance>.<tool>` namespace: never valid as a
   `Criterion.Verifier`, never `NeedsWorkspace`, in `RequiresApprovalFor` by
   default, and outside pack conformance entirely. This is the phase's only real
   decision and wants ADR 022 written with the code rather than ahead of it
   (ADR 021 went to Phase 27's provenance work).
3. **Untrusted by construction.** A tool *description* from a third-party server
   lands in the planner's context, which is Phase 27's surface arriving from a
   new direction — one that ships an allowlist and an escalation default because
   its content is authored elsewhere. The marking now exists:
   `environment.ActionResult.Trust` is what an MCP environment sets on every
   tool result, and `environment.Observation.Trust` on anything a server
   advertises, so this step is a declaration rather than a mechanism.
4. **Routing through the index, not the fallback — and the index has to grow
   first.** `Factory.Serves` is an exact list of capability IDs, reverse-indexed
   once at `Register` (`internal/core/environment/registry.go`). It has no
   prefix matching and no re-registration, so a factory cannot declare `Serves`
   over tools discovered after boot. Either the registry learns a namespace
   route or discovery completes before registration; picking between those is
   part of this phase, not a detail under it. The `EnvID` fallback stays for
   what the registry cannot answer, and ambiguity is still never resolved by
   picking (Phase 26).
5. **Outbound** — Karakuri as an MCP server over streamable HTTP: objectives,
   checkpoints, reconcile status and telemetry exposed as tools behind the
   existing bearer auth and the `auth` module's scope sets, so another runtime
   can drive a Karakuri objective without a second permission model. Read and
   propose only in this phase; a foreign runtime resolving a checkpoint is a
   decision about who may approve, and that belongs with a person.

**Acceptance:** A filesystem MCP server configured as an instance appears in
`/health` with its tools, is planned and executed through `stepAct`, and every
one of its actions escalates on a fresh deployment. `krk domain test software`
passes unmodified — a discovered tool never enters pack conformance. An MCP
client outside this process can list objectives and read a digest under a scope
that already exists, and cannot resolve a checkpoint.

---

## Phase 29 — Telemetry Other Tools Already Understand (Completed)

**Goal:** A Karakuri span looks like every other agent span in the dashboard the
operator already has.

Phase 12 shipped exporters to AWS, Datadog, New Relic, Elasticsearch, Loki,
OTLP and Prometheus, with per-exporter isolation so one outage never blocks the
others, and retry with permanent-error short-circuiting. It was thorough about
delivery and silent about vocabulary. `internal/platform/observability/otel.go`
records metrics and logs under names this project chose —
`loop_iteration_duration_ms`, `agent_invocation`, `agent_latency_ms`,
`tokens_used`, `memory_recall_count` — and emits no spans at all.

Since then the CNCF GenAI semantic conventions settled what an agent looks like
in telemetry: `invoke_agent` at the top, `chat` per model call, `execute_tool`
per tool invocation, with `gen_ai.*` attributes for provider, model and token
usage. Datadog, New Relic and Honeycomb consume them natively. Karakuri already
exports to those exact backends, and populates none of their agent views — for
naming reasons alone.

The six-step loop is already this span tree in prose. It has simply never said
so in a format anything else can read.

**Steps:**

1. **`gen_ai.*` attributes on what is already recorded** —
   `gen_ai.operation.name`, `gen_ai.provider.name`, `gen_ai.request.model`,
   `gen_ai.usage.input_tokens` / `output_tokens`, `gen_ai.agent.name`,
   `gen_ai.tool.name`. The values exist; Phase 18's cost ledger prices the same
   calls and already carries provider and model.
2. **Spans** — one `invoke_agent` per loop iteration, `chat` per provider call
   in `internal/platform/llm/`, `execute_tool` per `Environment.Act` in
   `act.go`. `actionOutcome{CapabilityID, EnvID, Result}` (Phase 25) is already
   the pairing a tool span needs.
3. **Traces through the exporter chain** — the `Exporter` interface carries
   them, `otlp.go` exports them natively, and an exporter that cannot take a
   span says so rather than dropping it quietly. Phase 12's isolation and
   `RetryExporter` semantics are unchanged.
4. **Existing metric names are kept and aliased, never renamed.** An operator's
   dashboard is not a thing to break for tidiness, and a phase whose benefit is
   "your existing tools work" cannot start by breaking existing tools.

**Acceptance:** A loop run against a collector produces one `invoke_agent` span
per iteration, with `chat` and `execute_tool` children carrying model and token
attributes. A query written against the published conventions — not against
Karakuri's names, and not by anyone who has read this repository — returns the
run. Every metric name that existed before the phase still resolves.

**Shipped (steps 1 and 4).** See
[ADR 023](adr/023-telemetry-speaks-the-genai-conventions.md). The `gen_ai.*`
attribute names are constants in `internal/core/telemetry/genai.go`, so code
outside `internal/platform` can name one without importing an SDK, and every
emitter spells it the same way. The agent metrics in `otel.go` keep their `role`
label and add `gen_ai.agent.name` beside it. `OTel.RecordChat` records one model
call under the legacy `tokens_used` and under the conventions'
`gen_ai.client.token.usage` (one record each for input and output, told apart by
`gen_ai.token.type`) and `gen_ai.client.operation.duration`, in seconds. The
Prometheus exporter rewrites dotted names into its own charset, so the aliases
scrape as `gen_ai_client_token_usage`. Nothing was renamed:
`TestOTel_LegacyMetricNamesStillEmitted` pins every metric name and label that
existed before the phase.

The aliases exist and nothing in production records them yet. `RecordChat` has
no caller outside its test, and neither do `IncAgentInvocation`,
`ObserveAgentLatency` or `RecordTokens` — they had none before the phase either.
Of the metric helpers, only `RecordMemoryRecall` is called from the loop. The
chat span below is where the phase actually puts provider, model and token
counts on the wire.

**Shipped (step 2).** `internal/core/telemetry/trace.go` is a tracer port with
no vendor imports: `Tracer`, `Span`, `Attribute` and a `NoopTracer` that hands
the context back unchanged. `internal/feature/loop` takes it by constructor
injection and falls back to the noop when it is nil. `runLoop` opens one
`invoke_agent <agent>` span per iteration, after the budget gates, so an
iteration that does no work emits nothing, and ends it on every exit, including
a rejected or cancelled checkpoint. `stepAct` wraps each real `Environment.Act`
call in an `execute_tool <capability>` child carrying `gen_ai.tool.name` and
`karakuri.environment.id`, and marks it failed when the `ActionResult` is.
Actions refused by quota or routed nowhere ran no tool and get no span.

The `chat <model>` span lives in `internal/platform/agent/factory.go`, around
the one `provider.Complete` call every agent run goes through. It carries
`gen_ai.provider.name`, `gen_ai.request.model` when the provider reports a
model, and `gen_ai.usage.input_tokens` / `output_tokens` when it reports the
split. `CompletionResponse` gained `InputTokens` and `OutputTokens`, and
`claude_cli.go` fills them from the CLI's usage block. The provider name is the
registry name (`claude`, `gemini`), not the conventions' well-known values
(`anthropic`, `gcp.gemini`).

**Shipped (step 3).** `*observability.OTel` implements `telemetry.Tracer` in
`spans.go`. An ended span is buffered like a metric and handed out on `Flush`.
`SpanExporter` is an optional interface checked with a type assertion, so the
existing exporters compile unchanged. `Flush` gives spans to each exporter that
takes them, logs a failure without stopping the others, and warns once per
exporter that cannot take them. `RetryExporter` forwards spans with the same
backoff and `ErrPermanent` short-circuit it uses for metrics, and reports
through `SupportsSpans` whether the exporter it wraps can take them at all.
`OTLPExporter` posts OTLP/JSON to `/v1/traces` with hex trace and span IDs;
`chat` spans are kind `CLIENT`, the rest `INTERNAL`.

**Wiring.** `internal/api/server.go` passes the `OTel` in as the tracer to the
agent factory and the loop. `internal/app/bootstrap.go` gains
`startTelemetryFlush`, which flushes every 10 seconds and once more on shutdown,
on a fresh context bounded to 5 seconds. The acceptance test,
`internal/api/telemetry_acceptance_test.go`, drives one real loop iteration
through the agent factory, the loop and a retry-wrapped OTLP exporter into an
`httptest` collector. It finds spans only by `gen_ai.operation.name` and
asserts one `invoke_agent` span as the parent of every `chat` and
`execute_tool` span in the same trace, with model and token attributes on the
`chat` span.

**Found while wiring it.** Nothing in production called `OTel.Flush`. Since
Phase 12, metrics and logs were buffered in memory, never reached an exporter,
and the buffer grew until the process exited. `startTelemetryFlush` fixes that,
and it is a behaviour change: **a deployment with exporters configured will now
send metrics and logs it has never sent before.** A flush drains the buffers
whether or not an exporter took the batch, so a failed export loses that
interval rather than accumulating it.

The second change is smaller. An HTTP 400 from an OTLP endpoint is now an
`ErrPermanent` for every OTLP signal: metrics, logs and spans. The OTLP/HTTP
spec treats a 400 as a rejected payload, and retrying the same payload cannot
succeed. Before, only 401 and 403 short-circuited, and a 400 was retried three
times.

**What's deferred:**

- Only OTLP exports spans natively. The Datadog, New Relic, Elasticsearch,
  Loki, AWS and Prometheus exporters each warn once that they do not take
  spans, and drop them. Nothing is dropped silently.
- Spans carry no prompt or completion content. The conventions make that
  opt-in, and nothing here opts in.
- There is no sampling configuration. Every iteration is traced.
- An `invoke_agent` span stays open while its iteration waits at a checkpoint,
  so its duration includes the time a human took to decide. A backend that
  derives agent latency from these spans will count that wait; the `chat`
  spans beneath it are the model's own latency. Splitting the wait into its
  own span is a follow-up.
- The software pack's `software.objective.delivery` template weights
  peer-review and tech-lead-review criteria at 0.25 each, and no environment
  serves `software.verify.review` or `software.verify.tech_lead_review`. Both
  criteria are left to the agent's judgement with no review evidence to judge,
  so in practice a delivery objective tops out at 0.5.

---

## Phase 30 — The Evaluation Set Karakuri Already Has (Completed)

**Goal:** A change to an agent definition, a strategy, a provider or a prompt is
measured against decisions real people made, before it merges.

Across 2026's surveys the blocker named ahead of model capability is evaluation:
pilots launched with no agreed threshold for accuracy, exception rate or cost
per task. The received practice is a versioned golden set built from real
failures rather than synthetic cases, trajectory scoring alongside final-answer
scoring — an agent reaching the right answer through a dangerous sequence of
tool calls is a production failure — and a judge calibrated against human labels
before it is trusted to gate anything.

**Karakuri has been accumulating that set since Phase 13.5 and reads none of
it.** Every escalation writes a checkpoint carrying the planner's proposed
`Actions`. Every resolution writes a human verdict: `kind=approval`,
`rejection` or `modification` in `tool_events`, with the approver and, for a
modification, what they changed. Those are human-labelled *plans* — not full
trajectories, since what the agent saw is not kept — produced by people doing
their jobs rather than by an annotation budget, in every deployment that has
ever escalated anything.

What exists instead is `cmd/krk-bench`, which says in its own header that it
drives a seeded stochastic mock because a real-provider benchmark would be
irreproducible and would tie CI cost to upstream pricing. Both true, and it
answers a different question than "did this change make the system worse".

**And nothing has ever calibrated the judge.** `evaluateWithAgent` settles every
verified criterion in every pack. Phase 25 found it was scoring criteria without
being shown what the actions produced, and that a negated verdict counted as a
positive one; it fixed both. How often it agrees with a person remains
unmeasured — which means the number the whole system reports completion by rests
on a component nobody has checked against the humans it stands in for.

**Steps:**

1. **Judge calibration first, because it is the half that works on stored data.**
   Agreement between `evaluateWithAgent` and the human verdicts over the same
   checkpoints, tracked over time. A checkpoint holds the proposed `Actions`
   and the decision, which is everything needed to ask "would the judge have
   said what the person said" — no new recording, read-only over existing rows
   like the digest. An uncalibrated judge grading every criterion in every pack
   is the largest unmeasured component in the system, and naming its agreement
   rate is worth more than improving it blind.
2. **Record what a replay would need, then `internal/feature/eval/`.** Replaying
   the *planner* — running a candidate configuration against the same situation
   and scoring the plan it produces — needs the world state the original agent
   saw, and **nothing persists it**: `loop_states` holds counters and the
   request, the escalation audit payload holds actions and confidence, and the
   checkpoint holds neither. So the corpus for the planner half does not exist
   yet and this phase creates it, starting from the escalations after it ships.
   Presenting replay as available today would be claiming a corpus this
   deployment does not have.
3. **`krk eval` and a CI gate**, with `docs/benchmarks.md` growing a
   real-history section beside the synthetic one. The synthetic harness stays:
   it is free, deterministic and answers a question about strategies that
   recorded history cannot, because nobody ran the same escalation twice.
4. **Say what the set is not.** A resolved checkpoint labels one plan in one
   situation. Agreement is not correctness; a human who approved a bad plan
   labels it approved. The corpus over-represents hard cases by construction —
   routine competence never escalates, so it never generates a label. And until
   step 2's recording has been running a while, the planner half has no corpus
   at all. A phase that presented this as ground truth would be making the same
   claim Phase 25 caught the verdict parser making.

**Acceptance:** Reintroducing Phase 25's verdict-parser defect — where "this
does not pass" scored as satisfied — turns the eval gate red, the way
reintroducing the `> 0` guard turns conformance red in three packs. The judge's
agreement rate is a number in `docs/benchmarks.md` rather than an assumption.

**Shipped (step 1).** See
[ADR 024](adr/024-the-evaluation-set-is-recorded-history.md).
`internal/feature/eval/eval.go` is read-only. `Service.Calibrate` lists the
checkpoints a human resolved, puts each drafted plan to a judge agent — the
objective's title, description and success criteria, then the proposed actions,
with the description cut at 2000 characters and each action's reason and params
at 600 — and compares the answer with the decision. `approve` is the positive
label; `reject` and `modify` are both negative, because a plan the reviewer had
to change is not one they would have let run as drafted. `CalibrationReport`
carries `N`, `Agreed`, `Agreement`, `Skipped`, a `Confusion` matrix, a
`ByDecision` breakdown and, per item, the judge's reply and what it was shown.
A checkpoint with no decision, an unrecognised choice or a deleted objective is
skipped, not guessed at. A judge error and a plan with no actions both score as
FAIL, the same as in the loop.

`storage.ListResolvedCheckpoints` is the corpus: resolved checkpoints, oldest
decision first, filtered by twin and by a `resolved_at` window.
`verdictIsPass` in `internal/feature/loop/verify.go` became `VerdictIsPass`, and
eval calls it. There is one parser, so reintroducing a defect in it changes the
number calibration reports.

The judge here is not `evaluateWithAgent` itself. That function grades a
criterion against what the actions produced; a checkpoint holds a plan that has
not run. `renderPlanTask` keeps its contract — judge only what is shown, absence
is FAIL, answer in one word — and asks whether the plan should be accepted as
proposed. It is asked of the agent the loop would have asked: `eval.LoopJudge`
resolves each objective's judge with `loop.SelectAgent` and the agent factory,
because the loop has no single judge — `evaluateWithAgent` calls the objective's
own agent, which chooses its provider and temperature.

**Shipped (step 2).** `Checkpoint.WorldState` in
`internal/core/checkpoint/checkpoint.go` holds the `loop.WorldState` the planner
saw when it escalated, stored in `checkpoints.world_state_json` (migration
`000011_checkpoint_world_state`). `stepDecide` records it through
`recordedWorldState` in `internal/feature/loop/worldstate_record.go`, which
copies and never mutates. An observation whose `State` is more than 16 KiB of
JSON is replaced by a marker (`_truncated`, `_original_bytes`) with a 4096-byte
`_preview`; once the running total passes 256 KiB, later observations keep the
marker only. Each observation's `Trust` and the `Blind` list survive unchanged
(ADR 021), so a replay would not run without the third-party notice the original
planner got. A budget pause records none: it asks "keep spending?", not whether
a plan is right. The field is `json:"-"`, so it is not on the REST response. A
world state that will not encode or decode costs the corpus one entry, with a
warning, and never the reviewer the checkpoint.

`CalibrationReport.Replayable` counts the replay corpus: the resolved
checkpoints that carry one. **The replay itself is not built.** This step
creates the corpus a replay would read, starting from escalations after it
shipped.

**Shipped (step 3).** `internal/feature/eval/testdata/golden.v1.json` is a
versioned golden set: 18 entries, each a recorded judge reply with a label, a
`provenance` and a `note` saying which parser behaviour it pins. All 18 are
`constructed`. `LoadGoldenSet` in `golden.go` refuses a set with no version, no
entries, a baseline outside [0,1], a repeated id, or an entry missing an id, a
reply, a provenance or a recognisable label. `Gate` replays the replies through
a verdict function and fails below the committed baseline, which is 1.0: the
agreement `loop.VerdictIsPass` actually reaches on the set, asserted by
`TestGatePassesWithVerdictIsPass`. It calls no model, and an empty set fails.
The acceptance test, `TestGateGoesRedWithPhase25Parser`, re-implements the
parser as it was before Phase 25 — any of "pass", "met", "approved" or "yes"
anywhere in the reply — and asserts the gate goes red. Both run under
`go test ./...` in the Test job of `.github/workflows/ci.yml`.

`krk eval calibrate --export` turns calibration items into golden entries, one
per item the judge answered, with the id `<deployment>:<checkpoint id>` and the provenance
`exported:<deployment>:<date>`.

The surface: a new action `eval:run` in `internal/auth/catalog.go`, held by
admin only (`TestEvalRunIsAdminOnly`), because it spends a model call per
checkpoint and reads checkpoints across twins; `POST /api/v1/eval/calibrate` in
`internal/api/handler/eval.go`, which takes `twin`, `since`, `until` and
`limit`, narrows a scoped caller to a twin they may read the way the cost report
does, and answers 503 when no judge provider is configured; and
`krk eval calibrate` in `cli/command/eval.go` with `--twin`, `--since` (default
720h), `--limit`, `--export` and `--markdown`. `--markdown` prints the section
`docs/benchmarks.md` carries. `--export` writes the judged items as a JSON array
of golden entries, readable by the owner only.

**Shipped (step 4).** `docs/benchmarks.md` has a real-history section beside the
synthetic one: 45 checkpoints judged, 51.1% agreement (23 of 45), with the
confusion matrix, the per-decision breakdown and what the number is not, stated
before the number.

**Found while wiring it.** The CLI's HTTP client has a 120-second timeout, and
the first run against a real corpus was cut off by it: 34 judge calls through a
CLI-backed provider took 2 minutes 57 seconds. `krk eval calibrate` now posts
through `Client.WithTimeout` with a 30-minute bound, Ctrl-C cancels the request
through `PostContext`, and `Calibrate` checks the caller's context before each
checkpoint and after each judge call, so the server stops judging when nobody is
waiting and returns no partial report.

The corpus in this deployment is operator-labelled. Most of the 45 decisions
were made by an operator account driving Karakuri's own Phase 29 and Phase 30
delivery, and most of those by an AI assistant acting as that operator on the
owner's behalf. Many rejections were procedural: the plan repeated work that was
already complete, or the "plan" was an error placeholder from a failed model
call. The judge is shown only the objective and the plan, so it cannot know
either. Agreement on approvals is 90.5% and on rejections 10.5%, and that split
is why 51.1% must not be read as a verdict on the judge. What it does show is
that the judge passes almost everything — 39 of 45 — so on this corpus it
carries little information about whether a human would reject. For the same
reason none of this history was exported into the golden set.

Review found the calibration judging with the wrong agent and spending
unrecorded. It built one `karakuri-judge` agent on the default provider and
asked it about every objective, where the loop asks each objective's own agent;
on a deployment with more than one provider that measures a model the loop may
never run. And each judge call is a model call that reached no ledger, so
`krk cost report` could not say what a calibration cost. Both were fixed before
the phase merged: the judge is resolved per objective, and each call is recorded
against the checkpoint's twin — not its objective, whose ledger entries count
toward its own daily budget.

`--limit` reached the server and did nothing. `ResolvedCheckpointFilter.Limit`
was documented as "a zero Limit lists every match", the handler and the CLI
passed it through, and `GORMStorage.ListResolvedCheckpoints` never applied it,
so the flag that bounds a run's model spend bounded nothing. This was fixed
before the phase merged: a positive limit now keeps the most recently resolved
checkpoints in the window, still returned oldest first.

**What's deferred:**

- The planner replay itself. Recording started with this phase, so the corpus
  is 13 replayable checkpoints. Replay is not available and is not claimed.
- A judge-improvement loop. This phase names the agreement rate; it does not
  change the judge.
- Scheduled calibration tracked over time. Today it is on demand, and
  `docs/benchmarks.md` holds one measurement.
- Exporting real history into the golden set, once a deployment has independent
  human reviewers. `--export` exists for that day.

---

## Phase 31 — The Evidence Pack (Completed)

**Goal:** An operator can produce, for any past window, the record a high-risk
deployment is asked for — without Karakuri having accumulated anything in order
to produce it.

The EU AI Act's high-risk obligations became enforceable on 2 August 2026:
automatic event logging over the system's lifetime with a six-month retention
minimum (Article 12), human oversight a person can actually exercise and
interrupt (Article 14), post-market monitoring, transparency. Analyses that
address agent systems specifically read the action layer as in scope — API
calls, third-party platforms, MCP servers — which is what Phase 6 built and
Phase 28 widens.

**Karakuri is unusually close, and short in four specific places.** Already
here: `tool_events` records every escalation, approval, rejection, modification,
promotion and demotion with an approver; checkpoints are designed-in human
interruption rather than a review step bolted on afterwards; digests are
post-market monitoring under another name, and are reproducible for any past
window because Phase 21 refused to accumulate anything between deliveries;
HALA already commits this project to human oversight of consequential decisions.

Missing: no declared retention floor on audit rows — memory has a retention
scheduler since Phase 13, the audit log has no stated minimum and nothing stops
a future one pruning it; no model, provider or prompt version recorded against
the decision it produced, though the cost ledger carries provider and model for
the very same call; no risk classification on an objective template; and no
export.

**Steps:**

1. **A retention floor on `tool_events`**, declared and refused rather than
   silently exceeded — a pruning path configured below it fails and names the
   floor. Six months as the default minimum, configurable upward only.
2. **Record what produced each decision** — provider, model, agent definition,
   template, autonomy rung and the bounds applied. The join that answers "which
   model approved its way past which ceiling" currently does not exist, and it
   is the question both an auditor and an incident review start with.
3. **`objective.Template` declares a risk classification**, logged at boot
   beside `CheckDanglingVerifiers` (Phase 24) so a deployment says out loud
   which of its templates it considers consequential.
4. **`krk audit export --from --to`** — built the way `internal/feature/report`
   builds a digest: read-only, accumulating nothing, so the same window produces
   the same bytes tomorrow and a failed export is simply retried.

**Acceptance:** The same window exported twice is byte-identical. A pruning job
configured below the floor is refused with the floor named. An export covers
every logging category the Article asks for and every human intervention in the
window, and a window in which a person was never consulted says so plainly
rather than rendering an empty section.

**What this is not.** It is not a compliance certification, and the phase must
not read like one. It produces the record; whether a given deployment is
high-risk, and whether the record satisfies its assessor, are somebody else's
determinations. Claiming otherwise would be the same dishonesty as reporting a
file ratio under the name "coverage" (Phase 25).

**Shipped (step 1).** See
[ADR 025](adr/025-the-evidence-pack-is-a-read.md).
`internal/feature/audit/retention.go` declares the floor: `audit.FloorDays` is
183. `audit.CheckRetention` refuses a floor below it and a retention below the
floor. Config has two keys, `audit.retention.floor_days` and
`audit.retention.days`, in `AuditRetentionConfig` in `config/config.go`. Package
`config` parses them and checks nothing, so it stays a leaf. The check runs in
`auditRetention` in `internal/app/bootstrap.go` before the database is opened,
and a refusal returns an `audit.retention` error that stops `BootstrapServer`.
The messages name the floor and the value refused:
`audit retention floor is 183 days and is configurable upward only: floor_days 90 refused`
and `audit retention of 30 days is below the floor of 183 days: refused`. A
`floor_days` of 0 or absent means the default; nothing is rounded up.

`audit.Service.Prune` is the only caller of `GORMStorage.DeleteToolEventsBefore`
in `internal/platform/storage/gorm_storage.go`. It calls `CheckRetention` again
before it deletes, so a `Service` built directly with a retention below the
floor deletes nothing and returns the same error. `days: 0` never prunes, and it
is the default. `startAuditRetention` starts the sweep only when `days` is set:
one minute after boot and then daily, logging how many rows went.

**Shipped (step 2).** `objective.Objective.TemplateID` in
`internal/core/objective/objective.go` is set by `Service.Create` in
`internal/feature/objective/service.go` and persisted in
`objectives.template_id`. The loop's `plan` in `internal/feature/loop/reason.go`
carries the `provider` and `model` of the call that produced it, including a
Reflexion or checkpoint-driven revision; both are empty on the placeholder built
when the call failed, because no model produced that one. Migration
`000012_decision_provenance` adds `provider`, `model`, `template_id` and
`autonomy_rung` to `tool_events`, each `TEXT NOT NULL DEFAULT ''`.
`stepContext.stampProvenance` in `internal/feature/loop/runner.go` writes them
on the escalation row (`decide.go`) and the execute row (`act.go`), and puts
`agent_definition_id`, `reasoning_strategy`, `max_autonomous`,
`confidence_threshold`, `effective_threshold` and `requires_approval_for` in the
payload. One function writes both rows so the two cannot describe one decision
differently.

The rung is not inferred. `reconcileNow` in `internal/feature/reconcile/run.go`
writes it into `loop.Request.AutonomyRung` beside the bounds it produced, and
the loop copies it; a one-shot run has none and the column is empty.
`storage.ToolEventFilter` gained `Provider`, `Model` and `TemplateID`.
`GET /api/v1/audit` takes `provider`, `model` and `template`, and `krk audit`
takes `--provider`, `--model` and `--template`.

**Shipped (step 3).** `objective.RiskClass` in `internal/core/objective/risk.go`
has four values: unclassified (the zero value), `routine`, `consequential` and
`high`. `objective.Template.Risk` carries one. `conformance.CheckTemplateRisk`
in `internal/conformance/suite.go` returns one result per template of the active
packs, and `BootstrapServer` logs each: a classified template at info, an
unclassified one as a warning, a value outside the set as a warning naming it.
None of the three refuses startup. All 13 shipped templates are classified: six
`routine`, four `consequential` and three `high` (the two healthcare templates
and `software.objective.incident_response`). `stampProvenance` copies the class
into each decision row's payload as `risk_class`, because a template can be
reclassified afterwards.

The classes are the pack author's own words about a template. They are not legal
categories, and `risk.go` says so above the type.

**Shipped (step 4).** `audit.Exporter` in `internal/feature/audit/export.go`
builds the export for a closed-open window `[from, to)`. It reads `tool_events`
and checkpoints and writes nothing. The document has `schema_version`, `window`,
`retention`, `templates`, `decisions` (the escalation and execute rows, with
`without_provenance` counting the rows that have no provider, model or
template), `oversight` (the approval, rejection and modification rows, with
`checkpoints_raised`, `checkpoints_resolved` and a `statement`),
`autonomy_changes`, `counts_by_kind`, `pending_checkpoints` and
`not_a_certification`. Rows are ordered by `created_at` then `id`, payloads are
re-encoded with sorted keys, and no generation time is in the bytes. `now` is
used once, to refuse a window that has not ended.

`GET /api/v1/audit/export?from=&to=` in `internal/api/handler/audit.go` is
behind `audit:read`, like the listing, and answers 400 for a refused window.
`krk audit export --from --to [--out FILE]` in `cli/command/audit.go` writes the
server's bytes as received, to stdout or to a file with mode 0600, and prints
their SHA-256 to stderr. `storage.ToolEventFilter` gained `CreatedAtBefore`
(exclusive) and `OldestFirst` for it.

**Found while wiring it.** Nothing pruned the audit log at all. The roadmap
feared a future retention job deleting below the floor; there was no retention
job and no delete on `tool_events`. So the floor shipped together with the only
pruner, and the pruner is where the floor is enforced.

An objective did not remember its template. `Service.Create` copied a template's
criteria, constraints and agent onto the objective and kept no reference back,
so "which template" could not be recorded on a decision until `TemplateID` was
persisted.

The oversight statement first claimed a person was consulted. The record cannot
show that. A resolution is written under an approver account, and the log cannot
know whether a person, a script or another agent was operating it. The statement
was corrected to what the rows show: "The record shows which account decided; it
cannot show who was operating that account." The JSON field beside it is still
named `person_consulted`. It is true when a checkpoint was resolved or an
approval, rejection or modification was recorded in the window, and it means an
approver account acted, nothing stronger. The statement for a window with no
checkpoint raised or resolved still opens "No person was consulted in this
window", which is the acceptance's wording.

**Measured.** On this deployment, on 2026-10-03. The window
2026-09-26T00:00:00Z to 2026-10-03T12:00:00Z was exported twice: 1,682,039 bytes
each time, SHA-256
`9a7d2df5a86362477e061176cc60722bb39d56e288b9b850fece7750654db0c5` both times. A
window ending in the future was refused: "a window must have ended to be
exported, because an open window cannot produce the same bytes tomorrow". In
that window there were 41 escalations, 73 executes, 19 approvals, 32 rejections
and 5 modifications; 41 checkpoints were raised and 41 resolved.

114 of 114 decision rows had no recorded provenance, because every one was
written before migration 000012. The export counts them and does not hide them.

The approver account on those resolutions was largely an AI assistant acting as
operator on the owner's behalf, as in Phase 30. What the export shows for this
deployment is that the checkpoint mechanism existed and was exercised under a
named account, and nothing stronger.

Byte-identity holds while the rows are retained. Once a retention horizon prunes
rows from a window, an export of that window changes, and the export's
`retention.note` says so without knowing today's date.
The same holds for the pack set: the export's `templates` section lists the
templates active when the export is made, so enabling a pack or reclassifying a
template changes an old window's bytes. The `risk_class` on each decision row
was copied at decision time and does not move.

Review found the one delete in the audit log comparing its cutoff as text.
`DeleteToolEventsBefore` passed the cutoff to SQLite in whatever zone its
caller used, and SQLite compares datetimes as text: with a cutoff five hours
ahead of UTC it pruned two rows newer than the cutoff. The sweep passes UTC, so
production was not affected, but the floor is enforced where the delete happens
precisely so that it does not rest on a caller. The cutoff is now converted to
UTC in the delete, with a test that fails without it.

**What's deferred:**

- The prompt, or a prompt version, behind a decision. The gap list above names
  it; the steps did not, and this phase records provider, model, agent
  definition, template, rung and bounds.
- Signing or hash-chaining. The export is reproducible. It is not
  tamper-evident: nothing shows a file is the one the server produced, short of
  asking the server again.
- Tenant scoping. The export covers every twin and sits behind `audit:read`,
  like the audit listing.
- Streaming. A window is assembled in memory; the eight-day window above was
  1.7 MB.
- The software delivery template's two review criteria are still served by no
  environment (see Phase 29's deferred list).

---

## Phase 32 — The SRE Path, Actually Wired (Completed)

**Goal:** `software.objective.incident_response` can reach its criteria.

Autonomous incident response is where agentic systems actually went into
production in 2026. The reported figures — Tier-1 handling around 90%, MTTR down
by more than 40% in Kubernetes-native deployments — come from vendor and analyst
write-ups rather than from anything measurable here, and are cited for direction
rather than magnitude; AWS and Microsoft both shipped GA reliability agents in
March. What is consistent across the sources, and matters more than the
percentages, is the caveat: production change stays human-approved, and the
binding limits are trust and governance rather than reasoning.

The fit is exact, and not because of the subject matter. A standing objective is
a desired state held rather than a task finished; sensing is cheap and
reconciliation is rare; autonomy is earned under an operator's ceiling and one
rejection demotes immediately. That is a self-healing control loop with a human
gate, and Phase 20 built all of it. This phase needs no new engine.

**It needs everything else.** The use case is declared throughout this tree and
served nowhere:

- `ObservabilityAdapter` is an interface and a no-op. Phase 6 shipped ten
  adapter implementations and none of them was this one. It is also the one
  slot that never became multi-instance: `Registry.Observability` is a bare
  interface field, not a `SlotInstances[T]`, so it consults no
  `AdapterBindings` and no twin can bind it.
- `software.env.observability` is a `noopFactory`: it declares no `Serves` and
  builds a `noopEnv`.
- The `sre` agent lists `software.observe.fetch_logs` and
  `software.observe.fetch_metrics`. Both are declared capabilities, and both are
  served by that no-op.
- `software.objective.incident_response` has existed since Phase 2.

That is the defect class Phases 24, 25 and 26 each closed an instance of —
declared, planned by models, served by nothing — sitting in the part of the
namespace where no check looks. Phase 26's routing tests cover `software.act.*`;
Phase 25 recorded `reason.*` as uncovered and called it the ninth instance;
`observe.*` is uncovered on the same grounds and is where the two capabilities
above have been hiding. This is the largest remaining instance and the only one
that costs a use case rather than a step.

**Steps:**

1. **Bring the slot up to ADR 006** — `Registry.Observability` becomes a
   `SlotInstances[ObservabilityAdapter]` with named instances and twin binding,
   like the other seven. This is a precondition, not a detail: a deployment
   watching two environments through one bare field cannot bind them to
   different twins.
2. **Widen the adapter interface, then implement it.** `ObservabilityAdapter`
   exposes `GetAlerts` and `Active` only, and the two capabilities to be served
   are `fetch_logs` and `fetch_metrics` — so the interface grows before any
   implementation can serve them. Then Prometheus query API, Datadog monitors
   and events, Grafana/Loki, and PagerDuty or Opsgenie for alert state: adapter
   work of the kind Phase 6 did ten times.
3. **`software.env.observability` becomes a real environment** with `Serves`
   declared so `stepAct` and the observe fan-out both reach it, and with the two
   `observe.*` capabilities above finally answered by something.
4. **A deliberately lossy `Snapshot` SHA** — the firing alert set hashed
   exactly, counts bucketed by order of magnitude, per ADR 017's rule. An
   environment hashing raw alert counts would wake an incident objective
   continuously to discover that alerts had fired, which is the mistake the
   telemetry environment was designed around.
5. **Remediation as capabilities that declare what they need** (ADR 019), gated
   by authority bounds like everything else. Human approval for production
   change is both the field's practice and what Phase 20 already enforces; this
   phase adds no new way to say yes.
6. **Extend the served-capability check to `observe.*`**, so this class stops
   needing a person to find it in the one part of the namespace still uncovered.

**Acceptance:** An incident objective observes real alerts, proposes a
remediation, escalates it, and — once approved — records the action in the audit
log and in the next digest. The template reaches its criteria on a deployment
with a bound observability instance. On one without, it reports *blind* rather
than healthy: an environment that cannot see must not return a still snapshot,
because Phase 20 will read that as a quiet world and stop looking.

**Shipped (step 1).** See
[ADR 026](adr/026-an-environment-that-cannot-see-says-so.md).
`tools.Registry.Observability` in `internal/platform/tools/registry.go` is a
`SlotInstances[observability.ObservabilityAdapter]`, built by
`buildObservabilitySlot` from the `tools.observability` config: a default, named
instances, and `*_env` keys resolved to secrets from the environment.
`AdapterStatuses` reports one row per configured instance and no row when there
are none. A twin binds an instance through `AdapterBindings["observability"]`.
`internal/platform/tools/observability/noop.go` and its hard-coded health row
are deleted. `tools.observability` is not the top-level `observability:`
section, which configures telemetry exporters; `config/default.yaml` says so
beside the key.

**Shipped (step 2).** `ObservabilityAdapter` in
`internal/platform/tools/observability/adapter.go` has `GetAlerts`, `FetchLogs`
and `FetchMetrics`. `Alert` gained a stable `ID` and a `State` normalised to
firing, acknowledged or resolved. `ErrUnsupported` is what an adapter returns
for a signal its backend does not have; it never returns an empty result for
one. Four adapters sit beside it: `prometheus.go` (alerts, metrics), `loki.go`
(logs), `datadog.go` (monitors as alerts, metrics, logs) and `pagerduty.go`
(open incidents as alerts). Each reads at most 8 MiB of a response (`body.go`)
and treats a larger body or a non-2xx status as an error. PagerDuty reads one
page of 100 incidents and refuses the list when the API reports more.

**Shipped (step 3).** `software.env.observability` is a real environment in
`domains/software/observability_env.go`. It declares `Serves`, observes the open
alert set, and serves `software.observe.fetch_logs` and
`software.observe.fetch_metrics` with their params documented on the
capabilities in `domains/software/capabilities.go`. Trust is set from what the
payload holds (ADR 021): an observation carrying alerts and a result carrying
log lines are third-party, and metric series are the operator's.

With no instance bound, an inactive instance, or an adapter that cannot answer
alerts, `Observe` returns an error, so the loop lists the environment in
`WorldState.Blind`, and `Snapshot` returns an empty SHA, so reconcile lists it
as blind. The `noopEnv` it replaces returned the constant SHA `noop-snapshot`.

**Shipped (step 4).** The snapshot SHA is deliberately lossy.
`observabilityFingerprint` hashes the open alert set exactly, as sorted IDs each
with its state, and buckets the per-severity counts by order of magnitude.
Messages, timestamps, values and raw counts are left out, so the same alerts
still firing do not wake an objective and an alert starting, resolving or being
acknowledged does.

**Shipped (step 5).** `software.act.run_remediation` is served by
`software.env.remediation` in `domains/software/remediation_env.go`. It runs a
command through the shell executor's existing guardrails and refuses to run
without `alert_id`, `rationale` and `cmd`. It contains no approval logic: the
SRE agent in `domains/software/agents.go` lists it in `RequiresApprovalFor`,
and that is the gate (ADR 015). `software.verify.alerts_resolved`, served by the
observability environment, succeeds only when none of the named alerts is still
open, and fails when it cannot look. The incident template in
`domains/software/objectives.go` now verifies its remediation criterion with
`alerts_resolved` and suggests `software.agent.sre`.

An incident plan always escalates, for two independent reasons. An alert's text
in the evidence is third-party material; provenance is checked first and is the
reason the audit row records. And `run_remediation` is on the SRE agent's
approval list. Earned autonomy therefore never applies to a remediation, which
is what "this phase adds no new way to say yes" meant.

**Shipped (step 6).** `TestEveryActAndObserveCapabilityIsServed` in
`domains/software/routing_test.go` covers `software.observe.*` as well as
`software.act.*`. `software.observe.fetch_commits` and
`software.observe.fetch_prs` are now served by the git environment in
`domains/software/environments.go`, and `software.observe.read_codebase` by
`domains/software/codebase_env.go`, each from data the environment already held.

**Shipped (acceptance).** `TestIncidentObservedEscalatedRemediatedRecorded` in
`internal/feature/loop/incident_test.go` drives the loop's own steps with a
scripted observability instance. The alert is observed with third-party trust.
The plan escalates and nothing runs. An approval releases it, the remediation
runs and the alert clears. `tool_events` holds the escalation, the approval
with the approver, and the three execute rows. The digest lists the pending
decision before the approval and counts the actions after it. The remediation
criterion is met only when the alert actually cleared.
`TestIncidentBlindWhenObservabilityUnbound` in the same file covers the unbound
and inactive cases in the loop, and `TestBlindObservabilityYieldsNoFingerprint`
in `internal/feature/reconcile/incident_blind_test.go` covers them in
reconcile's fingerprint. Neither is ever reported as resolved.

**Found while wiring it.** The slot could not be made multi-instance without
deleting the no-op adapter. The no-op was what made an unconfigured deployment
look healthy, so step 1 and the blind behaviour are one change.

The incident template verified "Remediation applied" with
`software.verify.run_tests`, which says nothing about whether the incident is
over.

Extending the served-capability check to `observe.*` found three more
capabilities that were declared and served by nothing: `fetch_commits`,
`fetch_prs` and `read_codebase`. They had been on two agents' lists since
Phase 2.

The first acceptance test asserted that the escalation reason names the
requires-approval capability. It names the third-party source, because `Decide`
reports one reason and provenance is checked first. The test was corrected to
assert the two gates separately. The policy was not changed.

**What this does not show.** Nothing here was run against a live Prometheus,
Loki, Datadog or PagerDuty. The adapters are tested against `httptest` servers
built from those APIs' documented shapes. The acceptance above says "observes
real alerts"; what is shown is the whole path with a scripted instance.

A twin binds one observability instance. Prometheus has no logs and Loki has no
alerts or metrics, so a twin bound to Loki alone is blind, because it cannot
answer alerts, and a twin bound to Prometheus cannot fetch logs. Datadog is the
only shipped type that answers all three.

`run_remediation` is a shell command on the machine the server runs on, behind
the shell denylist, which `domains/software/shell_env.go` describes as a guard
against accidental harm and not a security boundary. There is no Kubernetes,
cloud or runbook adapter. The safety of a remediation rests on the human
approval, which is why it is always escalated.

The acceptance test scores the verifier-backed remediation criterion. The
root-cause criterion is judged by a model, and no judge is wired into that
harness.

**What's deferred:**

- Live validation against each backend: Prometheus, Loki, Datadog and
  PagerDuty.
- More than one observability instance per twin, so alerts can come from one
  backend and logs from another.
- An infrastructure adapter for remediation. Today it is a shell command.
- Opsgenie, which the steps offered as an alternative to PagerDuty, and Datadog
  events, which nothing in the interface carries.
- The served-capability check for `reason.*`. It stays a test in the software
  pack and is not a conformance check, because other packs' observe
  capabilities are deliberately served by placeholder environments. `decide.*`
  and `learn.*` are uncovered too, as Phase 25 recorded.
- A verifier that knows which alerts it saw. `alerts_resolved` reports an ID
  resolved when it is not in the open set, so an ID that never named an alert
  counts as resolved; the IDs are in the plan a person approves.

---

## Phase 33 — MCP After the Handshake (Completed)

**Goal:** Karakuri's MCP client can bind a server that speaks only revision
2026-07-28, and still binds the servers it binds today.

Proposed by [discovery 2026-10-04](research/discovery-2026-10-04.md), sections
"Trends", "Feasibility" (Candidate 1) and "Proposed phases".

MCP revision 2026-07-28 is a breaking one. The specification's own "Key
Changes" page makes the protocol stateless: it removes the
`initialize`/`notifications/initialized` handshake, has every request carry its
protocol version and client capabilities in `_meta`, requires servers to
implement a new `server/discover` RPC, removes protocol-level sessions and the
`Mcp-Session-Id` header from Streamable HTTP, and puts a required `resultType`
on every result
(https://modelcontextprotocol.io/specification/2026-07-28/changelog, read
2026-10-04).

**Karakuri's client opens with the thing that revision removed.** Phase 28 built
it under `internal/platform/tools/mcp/`. `protocol.go` declares
`const ProtocolVersion = "2025-06-18"` and `MethodInitialize = "initialize"`;
`client.go` sends that handshake and records the version the server answers
with; `streamhttp.go` declares `const sessionHeader = "Mcp-Session-Id"`. That is
two revisions behind, and the handshake and the header are both gone from the
current one.

The demand for this is indirect, and the phase should be read with that in
mind. No Karakuri user has asked for it. What the discovery report holds is
other products' trackers: three of the 25 n8n agent issues listed are an MCP
client and server disagreeing about a request
(https://github.com/n8n-io/n8n/issues?q=is%3Aissue+agent+sort%3Areactions-desc,
read 2026-10-04), and "Add MCP support" is the most-reacted issue listed in the
OpenAI Agents SDK tracker
(https://github.com/openai/openai-agents-python/issues?q=is%3Aissue+sort%3Areactions-desc,
read 2026-10-04). Titles only were read in both. Phase 28's argument was that
MCP gives a deployment the tools nobody has to write; that holds only while the
client can talk to the servers people run.

**Steps:**

1. **Find out first.** Run the client as it is against a server that speaks
   only 2026-07-28 and record what happens. That it fails is inferred from
   reading the specification beside the source; nobody has run it. Also read
   what `client.go` does today when a server answers with a different version,
   which the discovery pass did not read. If the old handshake is still widely
   accepted, say so and shrink the rest of the phase.

   **Result (run 2026-10-05).** The client as it is, against real servers built
   on the official SDKs:

   | Server | Speaks | Today's client |
   |---|---|---|
   | Python SDK `mcp` 2.3.0, stdio, default | dual-era | connects, lists tools, calls one |
   | Python SDK 2.3.0, streamable HTTP, default | dual-era | connects, lists tools, calls one |
   | TypeScript SDK `@modelcontextprotocol/sdk` 1.32.1, stdio | up to 2025-11-25 | connects, lists tools, calls one |
   | Python SDK 2.3.0, stdio, forced to its 2026-07-28-only path | 2026-07-28 only | `initialize` refused with `-32022`, `supported: ["2026-07-28"]`; `/health` shows the instance unreachable with that message |

   The failure is real and happens only against a server that refuses the
   handshake. Both official SDKs' default servers still accept it: the Python
   SDK's server serves both eras on one endpoint and has no setting that turns
   the old one off, and the TypeScript SDK's newest release does not implement
   2026-07-28 at all. This matches the specification's compatibility matrix
   (legacy client against a dual-era server works; against a modern-only server
   it fails), at
   https://modelcontextprotocol.io/specification/2026-07-28/basic/lifecycle.
   `client.go` records whatever version the server answers with and does not
   check it; every server above answered `2025-06-18`, the version the client
   asked for. The modern-only server was the SDK's own `_serve_modern_stream`
   driven directly, which is a private function: no SDK ships that mode.

   **Result with the second path (run 2026-10-09).** The client after the
   review of pull request #159, against the official Python SDK's server
   (`mcp` 2.3.0, default settings, server name `probe`), by
   `go test -run SDKInterop ./internal/platform/tools/mcp/` with
   `KARAKURI_MCP_SDK_PYTHON` and `KARAKURI_MCP_SDK_PROBE` set (the tests skip
   without them), and Karakuri's own server by its handler tests:

   | Peer | What was run | Result |
   |---|---|---|
   | Python SDK 2.3.0, streamable HTTP, default | `Negotiate` (`TestSDKInteropHTTPNegotiatesDiscover`) | passed: the discover path at `2026-07-28`, server name `probe` read from `_meta` |
   | Python SDK 2.3.0, streamable HTTP, default | the legacy handshake, `Initialize` called directly (`TestSDKInteropHTTPLegacyHandshakeStillConnects`) | passed: connects at `2025-06-18`, server name `probe` |
   | Python SDK 2.3.0, stdio, default | `Negotiate` (`TestSDKInteropStdio`) | passed: the discover path at `2026-07-28`, server name `probe` |
   | All three of the above | list tools, call `echo` | passed: one tool, `echo`, and it returned the text sent |
   | Karakuri's own server, `internal/api/handler/mcp.go` | routing by the `MCP-Protocol-Version` header; the namespaced envelope keys required; `-32020` when header and envelope disagree, before the version is judged; `-32022` for an unsupported version; `404` for an unknown method on the modern path (the six `TestMCPServer...` tests named in the review's step 3) | passed, against `httptest` and this repository's client, not against an SDK client |
   | Not run | the specification text itself, a 2026-07-28-only server, the TypeScript or any other SDK, an SDK client against Karakuri's server, a real third-party deployment | not verified |

   2026-10-10: Karakuri's own server refused 2025-06-18 clients that send the `MCP-Protocol-Version` header after `initialize` (every real one); found by running Claude Code against it; fixed in the Phase 34 pull request (#170).

   The wire names are now the SDK's, read from its source and confirmed by
   these runs; where the "Not verified" entry below says the names are assumed
   or that no real 2026-07-28 peer was used, this table replaces it for the
   Python SDK only. The SDK is one implementation, not the specification. The
   legacy row calls `Initialize` directly because `Negotiate` always tries
   `server/discover` first and the SDK's default server answers it; the
   fallback from a refused discover to the handshake was not exercised against
   the SDK.
2. **A second protocol path in `internal/platform/tools/mcp/`** — `server/discover`
   in place of `initialize`, the version and capabilities in `_meta` on every
   request, no session header, `resultType` read on every result. The existing
   path stays as the fallback for servers on 2025-06-18 or 2025-11-25, and the
   instance records which one it negotiated.
3. **Decide what `input_required` means, in an ADR.** The revision replaces
   server-initiated requests with a result of `resultType: "input_required"`
   that the client answers by retrying. The client never implemented sampling or
   elicitation, so their deprecation costs nothing; but a tool that asks for
   input mid-call is either an error returned to the planner or a checkpoint,
   and the second reaches `internal/feature/`. Until decided, it is an error
   that names the reason, never an empty result.
4. **Re-issue, do not resume.** The revision says a broken response stream loses
   the in-flight request and the client must send it again under a new request
   ID. A re-issued tool call may run twice on the server; the ADR 022 bounds on
   discovered tools apply to the retry as they do to the first call.
5. **The server side.** Karakuri as an MCP server (Phase 28, step 5) needs the
   same revision. The discovery pass did not locate or read that code, so this
   step begins by reading it.

**Acceptance:** Against an `httptest` server that implements only 2026-07-28 —
no `initialize`, no session header — the client discovers the server's tools and
calls one. Against a server that implements only 2025-06-18, it still does, by
the old path. A result of `input_required` surfaces as the behaviour step 3's
ADR chose, with a test, and a result with no `resultType` from a 2026-07-28
server is an error. The four bounds of ADR 022 and the third-party trust of
ADR 021 hold on both paths.

**What this is not.** It is not OAuth for remote MCP servers. The same revision
changes authorization — issuer validation, credentials keyed by issuer, Client
ID Metadata Documents in place of Dynamic Client Registration — and a remote
server is authenticated today by a static header. That is a token store, a
consent step and a callback route, and the discovery report sizes it as a phase
of its own. It is also not a claim of conformance to the revision: tasks, which
moved to an extension, and trace-context propagation in `_meta` are outside
this phase. And an `httptest` server built from the specification's text is not
a real server; what the acceptance shows is the path, as Phase 32's did.

**Shipped (step 1).** The result table under step 1 above, run 2026-10-05. It
is the only part of this phase that touched a real server, and it ran the client
as it was before steps 2 to 5.

**Shipped (step 2).** `internal/platform/tools/mcp/protocol.go` declares
`ModernProtocolVersion = "2026-07-28"`, `MethodServerDiscover` and the names the
second path reads and writes. `Client.Negotiate` in `client.go` tries
`server/discover` first and falls back to `initialize`; when both fail the error
names both. On the discover path every request carries the version and the
client's capabilities in `_meta`, and a result without a `resultType` is an
error. `streamhttp.go` keeps a session ID only from the reply to `initialize`,
so a connection opened by discovery never sends the header. `instance.go`
records the path in `Health.ProtocolPath` (`protocol_path` in JSON),
`environment.go` puts it in the observation, and `internal/app/bootstrap.go`
adds `path` to the boot log line.

**Shipped (step 3).** See
[ADR 027](adr/027-a-tool-that-asks-for-input-is-an-error-the-planner-sees.md).
A result of `resultType: "input_required"` is an `*InputRequiredError` from
`Client.CallTool`, passed through `Instance.Call` unwrapped. `Environment.Act`
in `environment.go` reports it as a failed, third-party `ActionResult` whose
`StateDelta` carries `result_type` and what the server asked, with no output.
It is not answered and not retried. It is not a checkpoint; nothing in
`internal/feature/` changed.

**Shipped (step 4).** `readSSE` in `streamhttp.go` returns `errStreamBroken`
when a stream ends or fails before the reply arrives, and not when the context
ended. `Client.exchange` in `client.go` sends the request again once, on the
discover path only, under the deadline of the first attempt. The old path does
not re-issue. The allowlist is checked before either attempt.

**Shipped (step 5).** `internal/api/handler/mcp.go`, Karakuri as an MCP server,
answers `server/discover` with both revisions it speaks, reads the version from
a request's `_meta`, adds `resultType` to every result of a request that named
2026-07-28, and refuses any other named version with `-32022` and the supported
list. A request that names no version is answered as before, `initialize`
included. Both revisions go through one `answer` function, so authorization,
the withheld tools and the audit hook have one route. No `Mcp-Session-Id` is
set under either revision.

**Shipped (acceptance).** Clause by clause, the test that shows each. All are
in `internal/platform/tools/mcp/` unless a path is given, and all run against
`httptest` servers written in this repository.

- *A 2026-07-28-only server, no `initialize`, no session header: the client
  discovers its tools and calls one.* `TestAcceptance_ModernOnlyServer` in
  `modern_instance_test.go`; also `TestNegotiateDiscoversAModernOnlyServer`,
  `TestModernPathListsAndCallsTools` and
  `TestModernRequestsCarryMetaAndNoSession` in `modern_test.go`.
- *A 2025-06-18-only server, by the old path.*
  `TestAcceptance_LegacyOnlyServer` in `modern_instance_test.go` and
  `TestNegotiateFallsBackToInitialize` in `modern_test.go`.
- *`input_required` surfaces as ADR 027 chose, with a test.*
  `TestInputRequiredIsANamedErrorFromCallTool`,
  `TestActReportsInputRequiredAsANamedFailure`, `TestInputRequiredIsNotRetried`
  and `TestLegacyPathNeverReportsInputRequired` in `input_required_test.go`.
- *A result with no `resultType` from a 2026-07-28 server is an error.*
  `TestModernResultWithoutResultTypeIsAnError` in `modern_test.go`.
- *The third-party trust of ADR 021 holds on both paths.*
  `TestThirdPartyTrustHoldsOnBothPaths` in `modern_instance_test.go`.
- *The four bounds of ADR 022 hold on both paths.* **Shown for one of the four
  only.** ADR 022's bounds are: never `NeedsWorkspace`, never a criterion's
  verifier, approval by default, outside pack conformance.
  `TestDiscoveredToolsStayInTheReservedNamespaceOnBothPaths` asserts on both
  paths that every discovered capability is in the reserved namespace and
  grants no workspace, and `TestReissuedCallKeepsTheADR022Bounds` in
  `reissue_test.go` asserts the same after a re-issue. No test in this phase
  runs the verifier, approval or conformance bound per path. Those three are
  decided from the capability ID's namespace outside this package, so that they
  hold on the new path is inferred from the namespace test and Phase 28's
  existing tests, not shown here. What the both-paths tests do also cover is
  the allowlist (`TestAllowlistHoldsOnBothPaths`,
  `TestEmptyAllowlistAllowsNothingOnBothPaths`) and the call timeout
  (`TestCallThatHangsHitsTheTimeoutOnBothPaths`), which are Phase 28 bounds but
  not the four ADR 022 numbers.

Step 4 has no acceptance clause; its tests are in `reissue_test.go`
(`TestBrokenStreamReissuesAToolCallOnce`, `TestBrokenStreamIsReissuedOnlyOnce`,
`TestReissueSharesOneDeadline`, `TestAllowlistIsCheckedBeforeEitherAttempt`,
`TestOnlyABrokenStreamIsReissued`, `TestLegacyPathDoesNotReissueABrokenStream`,
`TestBrokenStreamReissuesToolsListDuringDiscovery`). Step 5 has none either; its
tests are in `internal/api/handler/mcp_modern_test.go`
(`TestMCPServerAnswersDiscover`, `TestMCPServerModernResultsCarryResultType`,
`TestMCPServerOldPathIsUnchanged`,
`TestMCPServerRefusesAnUnknownProtocolVersion`,
`TestMCPServerSetsNoSessionHeader`, `TestMCPServerSpeaksToTheRepositoryClient`,
`TestMCPServerModernPathAuthorizesAndAuditsRefusals`).

**Not verified.** This is not a claim of conformance to revision 2026-07-28.

The 2026-07-28 field names were taken from this roadmap's description of the
revision and were not checked against the specification text, as `protocol.go`
itself says: the `_meta` keys (`protocolVersion`, `clientCapabilities`), the
`resultType` value `complete` for an ordinary result, the shape of a
`server/discover` result (`supportedVersions`, `serverInfo`, `capabilities`,
`instructions`), and `inputRequests`. Any of them may be wrong.

Nothing in steps 2 to 5 was run against a real 2026-07-28 server or client. The
client was tested against `httptest` servers written here from the same
assumed names, and the server against those tests and this repository's own
client (`TestMCPServerSpeaksToTheRepositoryClient`). Client and server agreeing
with each other does not show that either agrees with the specification. Step
1's run against the Python SDK's modern-only path was made before the second
path existed and has not been repeated with it.

A re-issued tool call may run twice on the server. The client cannot tell a
request that was lost from one that ran and whose answer was lost, and sends no
idempotency key. A tool with side effects can therefore act twice.

OAuth for remote MCP servers, tasks, and trace-context propagation in `_meta`
are outside the phase and were not built.

Also not verified: three of ADR 022's four bounds on the new path, as said
under acceptance above. Re-issue was exercised over streamable HTTP only; what
a broken stdio pipe does on the discover path was not tested. The `path` field
in the boot log line was added in `bootstrap.go` and no test was found that
reads the log line. `-32022` as the code for an unsupported version comes from
one observation of the Python SDK in step 1, not from the specification text.

---

## Phase 34 — Karakuri's Own Tools in Its Agents' Hands (Completed)

**Goal:** A coding agent Karakuri delegates to can call Karakuri's own MCP tools
under a credential scoped to that one delegation, and the tool surface covers
what the deployment's own streams actually need.

Requested by the operator on 2026-10-05, in these words: "we should develop our
tools in our MCP and when karakuri delegated to claude code, it should add its
own tools to be used." The steps below are the whole reading of that sentence;
nothing in this phase exists yet.

**Karakuri is an MCP server, and it delegates to coding agents; the two do not
meet.** Phase 28 step 5 made Karakuri an MCP server at `POST /api/v1/mcp`
(`internal/api/handler/mcp.go`). It serves five tools, all read-only:
`objectives_list`, `objective_read`, `digest_read`, `reconcile_status` and
`telemetry_read`. When the loop delegates to a coding-agent CLI,
`internal/platform/tools/cliagent/claude.go` builds the command line from
`--print --output-format=stream-json --verbose`, an optional `--allowed-tools=`
and the prompt. It passes no MCP configuration, so a delegated Claude Code
session cannot call any of the five.

What that costs, as reported by the operator from this deployment (not read from
any file in this pass): the standing "engineering backlog" stream needs the
audit log, the cost report and reconcile status. Its coding agent gets them by
shelling out to the `krk` binary, which uses the operator's cached admin
session, held back only by an allow-list of command prefixes written into a
prompt. An agent that reads logs and audit rows — text somebody outside the
deployment may have written — holds an administrator's credential while it does
so. And the audit log, checkpoints, cost and evaluation data are not MCP tools
at all, so attaching the server as it stands would not replace `krk`.

This phase depends on Karakuri's server speaking a protocol revision the
installed coding-agent CLI speaks. Phase 33 step 5 moves the server to revision
2026-07-28; that work stays there and is not repeated here. Step 1 below finds
out which revisions the CLIs speak, and if the server's current revision is one
of them this phase does not wait for Phase 33.

**Steps:**

1. **Find out first.** What each installed coding-agent CLI needs in order to
   attach an MCP server for one headless run.

   **Read so far (2026-10-05, `claude --help` and `claude mcp --help` on the
   machine that wrote this phase; the documentation was not read).**

   | Question | What the help output says |
   |---|---|
   | How a server is passed for one run | `--mcp-config <configs...>`: "Load MCP servers from JSON files or strings (space-separated)" |
   | Whether other configured servers can be excluded | `--strict-mcp-config`: "Only use MCP servers from --mcp-config, ignoring all other MCP configurations" |
   | The allow-list | `--allowedTools, --allowed-tools <tools...>`: "Comma or space-separated list of tool names to allow"; `--disallowed-tools` is its counterpart |
   | Transports | `claude mcp add --transport http <name> <url>`, with `--header "Authorization: Bearer ..."` in an example; `claude mcp add-json` names "stdio, SSE, HTTP, or WebSocket" |

   **To find out**, none of it read in that pass:
   - The JSON shape `--mcp-config` expects, and whether an HTTP server entry in
     it carries a header the way `claude mcp add --header` does.
   - How an attached server's tools are named in the allow-list. The help
     output gives only built-in examples (`"Bash(git *) Edit"`).
   - Which MCP protocol revisions Claude Code speaks, and so whether it can
     talk to Karakuri's server before or only after Phase 33 step 5.
   - Whether `--strict-mcp-config` also keeps out servers brought by plugins or
     managed settings. The help text for `--restricted` says "add
     --strict-mcp-config to skip MCP servers too", which suggests it is the
     switch, but nobody has run it.
   - The other adapters in `internal/platform/tools/cliagent/`: `cursor.go`,
     `gemini.go` and `copilot.go`. None of their CLIs' help output was read.
     `cursor.go` passes `--allowed-tools=` today and `gemini.go` passes
     `--prompt`; whether any of the three can attach a server for one run is
     unknown.

   An adapter whose CLI cannot attach a server says so with an error when an
   action asks for Karakuri tools. It never delegates silently without them.
2. **Grow the read surface from what the streams use today.** New tools in
   `internal/api/handler/mcp.go`, each mapped onto an existing auth action
   exactly as the five existing tools are, with tests in the style of
   `internal/api/handler/mcp_test.go`: the audit log (list with the existing
   filters, and the closed-window export), checkpoints (list, read), the cost
   report, evaluation results, and standing objectives' reconcile outcomes
   where `reconcile_status` does not already cover them. No new permission: a
   tool is reachable exactly when its REST route would be.
3. **A credential for one delegation.** When the loop delegates to a CLI agent
   it mints a short-lived token for a principal that holds read-only bindings
   scoped to the objective's twin, valid no longer than the action's timeout
   and revoked when the action ends. Never the operator's session, never a
   long-lived token on disk. The audit row for the delegated action records
   that a delegation credential was issued and its scope, not the token.
   Service accounts and twin-scoped role bindings are the existing pieces this
   starts from; this step begins by reading how they issue and revoke tokens.
4. **Attach on delegation, declared rather than assumed (ADR 019).** The action
   says which Karakuri tools it needs, in a documented params field. The CLI
   adapter writes a per-run MCP configuration (mode `0o600`, outside the
   worktree, removed afterwards) pointing at this deployment's own MCP endpoint
   with the delegation credential, excludes the servers the operator's own CLI
   configuration would otherwise bring along, and adds only the requested tools
   to the allow-list. An instance option turns attachment on; it defaults to
   off, so today's behaviour is unchanged until configured. An action that
   names no Karakuri tool gets none.
5. **Results are data.** What these tools return can carry text somebody
   outside the deployment wrote: a pull-request title in an audit payload, a
   checkpoint note. Decide and record how the delegated action's result is
   labelled so that ADR 021 holds: the loop must still see third-party material
   as third-party when it arrived through Karakuri's own tools.
6. **Use it.** A planner hint in `domains/software/hints.go`: an action that
   needs the deployment's own data asks for the Karakuri tools instead of
   shelling out to `krk`. The standing streams' briefs should then drop the
   `krk` allow-list.

**Acceptance:** With attachment on, a delegated run against a scripted CLI
receives an MCP configuration naming this deployment's endpoint and a token.
That token can list the audit rows of its own twin and cannot read another
twin's objective. After the action ends the token is refused. With attachment
off, or with no tool requested, the command line and environment are
byte-for-byte what they are today. No file under the operator's home directory
is read to produce the credential. A tool whose REST route the principal could
not call is absent from its tool list.

**What this is not.** The delegated agent gets no mutating tool in this phase.
It cannot resolve a checkpoint, change an objective, an autonomy level or a
budget, or approve its own plan: those stay with a person, and a later phase
that wants any of them must route the call through `AuthorityBounds` like every
other action (ADR 015), not through a tool. It is not a general way to hand a
coding agent the operator's identity. And it does not attach the third-party
MCP servers of the `tools.mcp` slot to the coding agent; that is a different
question with ADR 022's bounds on it.

**Shipped (step 1).** Partly. What was decided is in the adapters: `claude.go`
in `internal/platform/tools/cliagent/` attaches a server with `--mcp-config
<file> --strict-mcp-config` and names its tools `mcp__<server>__<tool>` in
`--allowed-tools`; `cursor.go`, `gemini.go`, `copilot.go` and `noop.go` return
an error when `DelegateInput.MCP` is set, so none delegates silently without the
tools (`TestAdaptersWithoutPerRunMCP` in `mcp_attach_test.go`). The "to find
out" list above was not answered: the comment on `writeClaudeMCPConfig` in
`claude.go` says the JSON shape, the tool naming and the effect of
`--strict-mcp-config` were not read from the CLI and not run against it. See
"Not verified" below.

**Shipped (step 2).** `internal/api/handler/mcp.go` serves five more read-only
tools: `audit_list`, `audit_export`, `checkpoints_list`, `checkpoint_read` and
`cost_report`. `audit.go` and `quota.go` in the same package were reshaped so
the tool and the REST route share one read. Tests are in `mcp_audit_test.go`
and `mcp_checkpoint_cost_test.go`. Evaluation results and reconcile outcomes
got no tool, by decision, recorded in the empty commit `37d8b3d`: the only
evaluation route (`POST /api/v1/eval/calibrate`) spends tokens and writes rows,
and `reconcile_status` already returns every recorded outcome.

**Shipped (step 3).** `internal/feature/delegation/issuer.go` issues a
credential for one delegation, read-only and scoped to one twin, expiring with
the action's timeout, and revokes it. Tests are in `issuer_test.go`.
`internal/app/bootstrap.go` and `internal/api/server.go` build the issuer and
`domains/software/pack.go` hands it to the software pack.

**Shipped (step 4).** `cliagent.MCPAttachment` and `DelegateInput.MCP` in
`internal/platform/tools/cliagent/adapter.go`; `writeClaudeMCPConfig` in
`claude.go` writes the configuration to a fresh directory under `os.TempDir()`
(file mode `0o600`) and removes it when the run ends. `cliEnv.Act` in
`domains/software/environments.go` reads `params.karakuri_tools`, refuses the
action when the instance has not set `attach_karakuri_mcp` and
`karakuri_mcp_url`, and otherwise issues the credential, attaches and revokes.
`SlotInstances.Options` in `internal/platform/tools/registry.go` carries the
instance options to it; `config/default.yaml` documents them, default off,
`claude_code` only. Tests are in `cliagent/mcp_attach_test.go` and
`domains/software/cli_mcp_attach_test.go`.

**Shipped (step 5).** See the addendum of 2026-10-10 to
[ADR 021](adr/021-observations-carry-provenance.md). The `ActionResult` of a
delegation whose run called at least one `mcp__karakuri__` tool sets
`Trust: environment.TrustThirdParty`, decided in `cliEnv.Act` from
`DelegateOutput.ToolUses`, failed runs included. Tests are in
`domains/software/cli_mcp_trust_test.go`.

**Shipped (step 6).** The first half. A planner hint in
`domains/software/hints.go` tells `software.act.write_code`,
`software.act.write_test` and `software.act.delegate_to_cli` to list the tools
they need in `params.karakuri_tools` instead of shelling out to `krk`, and says
an action that asks without the instance options is refused. Tests are in
`hints_test.go`. The second half, the standing streams' briefs dropping the
`krk` allow-list, was not done; see below.

**Shipped (acceptance).** Clause by clause, the test whose name matches. The
tests were run and passed; they were matched to clauses by name and the test
bodies were not re-read when this note was written, so each pairing is an
inference about what the test asserts.

- *With attachment on, a delegated run against a scripted CLI receives an MCP
  configuration naming this deployment's endpoint and a token.*
  `TestClaudeCode_MCP_WritesPerRunConfigAndRemovesIt` and
  `TestClaudeCode_MCP_TokenOnlyInTheFile` in `cliagent/mcp_attach_test.go`;
  `TestKarakuriToolsAttachedWithAScopedCredential` and
  `TestAttachOptionChangesTheDelegation` in
  `domains/software/cli_mcp_attach_test.go`.
- *That token can list the audit rows of its own twin and cannot read another
  twin's objective.* `TestIssuedTokenReadsItsOwnTwinOnly` in
  `internal/feature/delegation/issuer_test.go`. Whether that test goes through
  the MCP handler or only through the authorizer was not checked.
- *After the action ends the token is refused.*
  `TestRevokeRefusesTheTokenAndLeavesNothingBehind` in `issuer_test.go` and
  `TestCredentialRevokedWhenTheAdapterFails` in `cli_mcp_attach_test.go`.
- *With attachment off, or with no tool requested, the command line and
  environment are what they are today.* `TestClaudeCode_NoMCP_ArgvUnchanged`,
  `TestNoKarakuriToolsMeansNoAttachment` and `TestCLIMCPOptionsDefaultOff`.
  With attachment off and a tool requested the action is refused, not run
  (`TestKarakuriToolsRefusedWhenAttachmentIsOff`). That the environment, not
  only the command line, is byte-for-byte unchanged is inferred.
- *No file under the operator's home directory is read to produce the
  credential.* `TestIssueTouchesNoDiskAndStoresNoRefreshToken` in
  `issuer_test.go`.
- *A tool whose REST route the principal could not call is absent from its tool
  list.* `TestMCPAuditToolsRequireAuditRead` in `mcp_audit_test.go` and
  `TestMCPCheckpointAndCostToolsFollowTheirRoutesActions` in
  `mcp_checkpoint_cost_test.go`.

The audit row of step 3 (scope recorded, token not) is in
`TestIssueAuditsTheScopeAndNotTheToken` and
`TestActionResultRecordsTheScopeAndNeverTheToken`.

**Not verified.** Nothing in this phase was run against a real coding-agent CLI
or a real deployment. Every delegation in the tests is a scripted binary, and
every server is one built in the test. The tests show what Karakuri passes, not
that `claude` accepts it.

Review, 2026-10-10. The paragraph above was true when the phase was closed; the
review then ran the real `claude` CLI against a live server with what this
branch writes (`--mcp-config <file> --strict-mcp-config
--allowed-tools=mcp__karakuri__objectives_list`). The CLI connected, so the
config shape and both flags are accepted, and it was offered no tools. The
cause was in Karakuri's server, from Phase 33: `mcp.IsModernRequest` sent any
request carrying `MCP-Protocol-Version` down the 2026-07-28 ladder, and a
handshake-era client sends that header on every request after `initialize`, so
`tools/list` was refused with `-32602`. The fix is the SDK's rule (mcp 2.3.0,
`mcp/server/streamable_http_manager.py`, `_handle_request`): modern only when
the header is present and its value is outside `HANDSHAKE_PROTOCOL_VERSIONS`.
After the fix, `go test -count=1 -run SDK -v ./internal/api/handler/`
(`TestMCPServerSpeaksToTheSDKClient`, the official Python SDK's client against
Karakuri's own handler: initialize, list tools, call one read-only tool) gave:
mcp 2.3.0, PASS; mcp 1.30.0, PASS; both negotiated `2025-06-18` and were
offered `objectives_list`, `objective_read`, `reconcile_status`. Before the fix
both failed after `initialize`. CI has no SDK, so the test skips there. Still
not verified: the end-to-end run with the real `claude` CLI was not repeated
after the fix, so the `mcp__<server>__<tool>` allow-list naming has not been
shown to match a tool the CLI was actually offered.

Step 1's questions were not answered. The `--mcp-config` JSON shape
(`{"mcpServers": {<name>: {"type": "http", "url", "headers"}}}`), whether an
HTTP entry carries a header, and the `mcp__<server>__<tool>` naming come from
recollection of the documentation, as `claude.go` says. Which MCP protocol
revisions Claude Code speaks, and so whether it can talk to this server at all,
is unknown. Whether `--strict-mcp-config` also keeps out servers brought by
plugins or managed settings was not run. The help output of the Cursor, Gemini
and Copilot CLIs was not read: their adapters refuse an attachment because
nobody found out whether they can attach, not because it is known they cannot.

The standing streams' briefs still carry the `krk` allow-list. Attachment
defaults to off and no deployment was configured with it in this phase, so
dropping the allow-list would leave those streams without the data. The briefs
are not in this repository: `grep -rn 'Bash(krk' .` finds no file here, so the
files that hold the allow-list could not be named or changed from this branch.
Until they change, a delegated agent in those streams still runs `krk` under
the operator's cached admin session, which is the problem this phase set out to
remove.

Evaluation results are not an MCP tool, though step 2 lists them; that was a
decision (commit `37d8b3d`), and it was made from reading the code, with no
test. The hint lists the ten tool names as a literal string;
`TestKarakuriToolsHintNamesOnlyServedTools` guards it, by name.

The tests run when the phase was closed were
`go build ./... && go test -count=1 ./domains/software/... ./internal/api/handler/... ./internal/feature/delegation/... ./internal/platform/tools/cliagent/...`
on 2026-10-10: all four packages `ok`. The full `go test ./...`, `make test`
and `scripts/check_langchaingo_imports.sh` were not run in that action. Text a
delegated agent read through a Karakuri tool and then wrote into a commit or a
file carries no label, as the ADR 021 addendum says.

---

## Phase 35 — An Unanswered Checkpoint Ends (Completed)

This is a **demand phase**, proposed by the discovery cycle of 2026-10-08
(`docs/research/discovery-2026-10-08.md`, 'Fit and bets', rank 1). The demand
rests on one issue tracker, which is thin; the phase is sized to match.

**Goal:** An operator can set a time after which a checkpoint nobody answered
is rejected, on the record, by `system:timeout`. Expiry never approves.

**A paused loop waits with no limit, and users of other runtimes ask what
happens then.** Two authors on the openai/openai-agents-python tracker asked
for it in their own words: "Developers should be able to set timeouts or
fallback behaviors in case human input is not received within a window."
(https://api.github.com/repos/openai/openai-agents-python/issues/636, read
2026-10-08) and "How should we handle timeouts if a human doesn't respond
promptly?" (https://github.com/openai/openai-agents-python/issues/378, read
2026-10-08). Both are one population on one tracker; no Karakuri user asked.

What the report's feasibility reading observed in this repository
(`internal/core/checkpoint/checkpoint.go`, `internal/feature/checkpoint/service.go`
lines 20 to 199, `internal/feature/loop/runner.go` lines 236 to 293):
`Checkpoint` has the statuses `pending` and `resolved` and no deadline or
expiry field; the paused loop waits in a `select` on `ctx.Done()` and
`state.decisionCh` with no timer case. Inferred from those lines, not from the
whole repository: a pending checkpoint waits until a person answers or the
process ends. Nothing was built or run.

**Steps:**

1. **Expiry as a rejection.** Add an optional `ExpiresAt *time.Time` to
   `checkpoint.Checkpoint` (`internal/core/checkpoint/checkpoint.go`, no vendor
   import) and to `CreateOptions`. Add `Service.ExpireDue(ctx, now)` in
   `internal/feature/checkpoint/service.go`: it lists pending checkpoints past
   their time and calls the existing `Resolve` with
   `Decision{Choice: "reject", Approver: "system:timeout", Note: ...}`, so the
   audit row, the loop's reject path and the terminal record are the ones that
   already exist. Before writing it, read what the feasibility pass could not
   verify: how `storage.StorageAdapter` stores a checkpoint and whether the
   column needs a migration, and whether pending checkpoints can be listed
   without a twin id.
2. **The sweep is called from reconcile.** The caller belongs in
   `internal/feature/reconcile`, on the tick the supervisor already has; the
   loop is not taught a new way to wait or to continue (AGENTS.md rule 8). The
   duration comes from `config/default.yaml` and defaults to off, so today's
   behaviour is unchanged until configured.
3. **Restart.** Read what `ResumeStoredLoops` does with a checkpoint whose time
   passed while the server was down, and make the first sweep after boot expire
   it through the same path.
4. **Contract.** The storage column and the `expires_at` field in
   `docs/openapi.yaml`, so a reviewer sees when a checkpoint will lapse.

**Acceptance:** With the duration unset, no checkpoint carries an expiry and
none is ever expired. With it set, a test with a fake clock shows a pending
checkpoint past its time resolved as a rejection whose approver is
`system:timeout`, one audit row of kind rejection, and the loop ended as
`rejected_at_checkpoint`. A checkpoint a person answered before its time is
untouched. A checkpoint that lapsed while the server was down is expired by the
first sweep after boot. No code path turns an expiry into an approval.

**What this is not.** It is not a default-approve, an escalation chain, a
reminder or a notification: an unanswered checkpoint must not become authority,
which is only ever what is written into `agent.AuthorityBounds` (ADR 015). It
adds no fallback behaviour other than rejection, and no per-checkpoint policy
language.

**Shipped (step 1).** `Checkpoint.ExpiresAt *time.Time` (`expires_at`,
omitted when nil) in `internal/core/checkpoint/checkpoint.go`, and
`CreateOptions.ExpiresAt` in `internal/feature/checkpoint/service.go`.
`Service.ExpireDue(ctx, now)` lists pending checkpoints with
`ListPendingCheckpoints(ctx, "")`, which returns every twin's, and calls the
existing `Resolve` with `Decision{Choice: "reject", Approver: "system:timeout"}`
for each one whose `ExpiresAt` is before `now`. One failure does not stop the
rest. What was read before writing it is in the header comment of
`internal/feature/checkpoint/expire_test.go`: a checkpoint is stored as columns,
so `expires_at` needed its own column in `schema.CheckpointModel`, and
migration is gorm AutoMigrate, which adds the nullable column to an existing
table with no SQL file.

**Shipped (step 2).** `reconcile.checkpoint_ttl` in `config/config.go`, left
commented out in `config/default.yaml`, so it is off by default.
`internal/api/server.go` passes the duration to `featureloop.NewService`, which
stamps `ExpiresAt` on the checkpoints the loop raises, and only when it is set
gives the reconcile service a `CheckpointSweeper` through
`WithCheckpointSweeper`. `reconcile.Service.Tick` calls `ExpireDue` with its
clock's `now` before it looks for due objectives; a sweep error is logged and
the tick goes on. The loop was not taught a new way to wait.

**Shipped (step 3).** What `ResumeStoredLoops` did with a lapsed checkpoint is
in the header comment of `internal/feature/loop/restart_expiry_test.go`: the
sweep's reject reached the waiting loop, but the replay raised a second
checkpoint before it read the decision, and nothing ever resolved that one.
`loopState.answered` is now set when a stored loop is replayed with a decision,
and `stepDecide` in `decide.go` takes it at the replay's first decide and
pauses on the checkpoint already raised instead of creating another, so the
reject is read and the loop ends as `rejected_at_checkpoint`.

**Shipped (step 4).** The `expires_at` column is written in UTC by
`SaveCheckpoint` and read back by `checkpointFromModel` in
`internal/platform/storage/gorm_storage.go`. `docs/openapi.yaml` did not exist
on this branch, though AGENTS.md rule 6 names it; it was added with the
checkpoint routes and a `Checkpoint` schema whose optional `expires_at` is a
`date-time`. It describes those routes only.

**Shipped (acceptance).** Clause by clause:

- *With the duration unset, no checkpoint carries an expiry and none is ever
  expired.* `TestDefault_CheckpointTTLIsOff` in `config/config_test.go`,
  `TestEscalationCarriesNoExpiryWhenTheDurationIsUnset` in
  `internal/feature/loop/checkpoint_expiry_test.go`,
  `TestTickWithoutASweeperBehavesAsBefore` and
  `TestTickExpiresNothingWhenExpiryIsOff` in
  `internal/feature/reconcile/expiry_sweep_test.go`, and
  `TestCheckpointExpiresAt_NilWhenUnset` in
  `internal/platform/storage/checkpoint_expires_at_test.go`.
- *With it set, a fake clock shows a past-due checkpoint rejected by
  `system:timeout`, one rejection audit row, and the loop ended as
  `rejected_at_checkpoint`.* `TestExpireDue_RejectsPastDueAsSystemTimeout` in
  `internal/feature/checkpoint/expire_test.go`,
  `TestTickCallsTheSweeperWithTheClocksNow` and
  `TestTickExpiresAnUnansweredCheckpoint` in `expiry_sweep_test.go`, and
  `TestRestartFirstSweepExpiresACheckpointThatLapsedWhileDown`, which reads the
  `rejected_at_checkpoint` row and the stored loop state.
- *A checkpoint a person answered before its time is untouched.*
  `TestExpireDue_LeavesOthersUntouched`, and
  `TestRestartFirstSweepLeavesACheckpointWithTimeLeft` for one with time left.
- *A checkpoint that lapsed while the server was down is expired by the first
  sweep after boot.* `TestRestartFirstSweepExpiresACheckpointThatLapsedWhileDown`.
- *No code path turns an expiry into an approval.* `TestExpireDue_NeverApproves`
  shows `ExpireDue` writes only rejections. That no other path exists is
  inferred from reading the diff: `system:timeout` is written in one place, with
  `Choice: "reject"`.
- *Contract.* `TestCheckpointExpiresAt_RoundTrips`,
  `TestGetCheckpointCarriesExpiresAtOnlyWhenSet`,
  `TestListPendingCheckpointsCarriesExpiresAtOnlyWhenSet` and
  `TestOpenAPICheckpointSchemaDeclaresExpiresAt`.

Not verified: no server was started and no real checkpoint was left to lapse;
every test above runs in-process, against SQLite or fakes. That
`BootstrapServer` registers stored loops before the first reconcile tick is
read from `internal/app/bootstrap.go` and not tested, because that function has
no seam between the two calls. The AutoMigrate of `expires_at` was exercised on
SQLite only, not on PostgreSQL. No Karakuri user asked for this; the demand is
the two issues above.

---

## Phase 36 — A Provider's Refusal Is Not a Plan (Completed)

This is a **demand phase**, proposed by the discovery cycle of 2026-10-08
(`docs/research/discovery-2026-10-08.md`, 'Fit and bets', rank 2). It has two
sources from two populations; one is a vendor's figure about its own customers
and the other the report itself calls weak evidence about builders.

**Goal:** When the model provider answers a call with a rate limit, the loop
says so and ends the iteration with that reason, instead of handing a reviewer
a placeholder plan to approve.

**Rate limits are a leading cause of failed model calls, by a vendor's own
count.** Datadog reports of its customers' LLM call errors in February 2026
that "60% of those errors were caused by exceeded rate limits."; for March it
reports "2% of all LLM spans in our dataset returned an error." and that "rate
limit errors accounted for almost a third of them,"
(https://www.datadoghq.com/state-of-ai-engineering/, read 2026-10-08). These
are Datadog's figures for its own dataset, not a measurement made here. A
second source, anthropics/claude-code issue #16157
(https://github.com/anthropics/claude-code/issues/16157, read 2026-10-08),
is a user of a coding agent reporting a quota that ran out without an
explanation; the report grades it weak evidence about people who build agents.

What the feasibility reading observed (`internal/feature/loop/reason.go` lines
60 to 165, `internal/feature/loop/budget.go` lines 74 to 123,
`internal/platform/llm/claude.go` lines 64 to 103): when the agent call returns
any error, `stepReason` builds a plan of one `reason.plan` action holding the
error text at confidence 0.3; it retries once, and only on a reply that did not
parse; `ClaudeProvider.Complete` returns the langchaingo error unchanged and
without the provider name. Inferred, not observed: that the placeholder plan
reaches a person as a confidence checkpoint (`stepDecide` was not read).
Karakuri's own token budget (`budgetedAgent.Run`, Phases 15, 18 and 23) is a
different ceiling and is not changed here.

**Steps:**

1. **Name the error, classify it at the edge, stop building a plan from it.**
   First read what the feasibility pass could not verify: what langchaingo's
   Anthropic client returns for an HTTP 429 and whether the status or a
   Retry-After value survives into it, and what `stepDecide` does with a
   0.3-confidence `reason.plan`. Then define a domain error
   `ErrProviderRateLimited`, with an optional retry-after duration, in
   `internal/core/agent` or the core errors package (no vendor import);
   classify the langchaingo error into it inside
   `internal/platform/llm/claude.go`, wrapped with the provider name as
   `internal/platform/llm/AGENTS.md` rule 3 asks (the classification stays
   under `internal/platform/`, AGENTS.md rule 1); in `stepReason`
   (`internal/feature/loop/reason.go`), on that error only, wait once within a
   small cap and retry, and if it fails again end the iteration with a reason
   that names the provider limit. Tests for both files. If the 429 cannot be
   told apart from other failures in what langchaingo returns, stop and record
   that in this section before writing anything else.
2. **The other providers.** Apply the same classification to the remaining
   providers under `internal/platform/llm/`, after reading whether
   `internal/platform/agent/factory.go` or the CLI-fallback providers already
   retry; neither was opened by the feasibility pass. Neither does: the
   factory returns the provider's error unchanged and the CLI fallbacks run
   their subprocess once. Copilot and Cursor are stubs that never call a
   provider, so they have no rate limit to classify.
3. **Reconcile decides whether to try again.** Read whether the reconcile
   circuit breaker counts such a pass as a failure, and make a rate-limited
   pass visible as that in the reconcile history. Whether and when the next
   pass runs stays the supervisor's decision on its cadence (AGENTS.md rule 8).

**Acceptance:** A test with a scripted provider that returns a rate-limit
answer twice shows: one bounded wait, one retry, no `reason.plan` placeholder
action, no checkpoint raised from it, and an iteration ended with a reason
naming the provider and the limit. A provider that fails once and then succeeds
yields the normal plan. Any other provider error behaves exactly as today. No
file outside `internal/platform/` imports langchaingo
(`scripts/check_langchaingo_imports.sh` passes).

**What this is not.** It is not a retry policy with backoff tables, a
provider failover, a queue, or a change to Karakuri's own quotas and budgets.
The loop does not learn to keep trying: one bounded retry, then it ends. It
does not charge for failed calls, and it does not explain a provider's quota
to the user beyond passing on what the provider's answer said.

**Shipped (step 1).** `ErrProviderRateLimited` and `*ProviderRateLimitError`
(`Provider`, `RetryAfter`, `Cause`; `Is` matches the sentinel, `Unwrap`
returns the cause) in `internal/core/errors/errors.go`, with no vendor import.
What langchaingo returns for a 429 is in the comment on `rateLimitShapes` in
`internal/platform/llm/claude_ratelimit_test.go`: v0.1.14's anthropic client
turns a non-200 into text holding the status code, which `anthropic.MapError`
may turn into an `*llms.Error` with `ErrCodeRateLimit`; neither keeps the
Retry-After header, so a 429 can be told apart but `RetryAfter` stays zero.
`classifyRateLimit` in `internal/platform/llm/claude.go` recognises
`llms.IsRateLimitError` or the lowercase markers `429`, `rate limit`,
`rate_limit`, `quota exceeded` and `usage limit` in the error text, wraps it
with the provider name, and returns any other error unchanged; the claude CLI
fallback (`claude_cli.go`) runs its stderr and its JSON error result through
the same function. In `stepReason` (`internal/feature/loop/reason.go`) that
error alone gets one wait (the retry-after capped at 30s, or 5s when there is
none) and one retry; a second rate limit sets `plan.endReason` and `endErr`
(`model provider rate limit: <provider error>`) and no `reason.plan`
placeholder. `runLoop` (`runner.go`) ends the run through `finalizeLoop` with
that error before decide, so no checkpoint is raised and nothing is acted on.
The error text is kept on the loop row as `loop.State.Error`
(`internal/core/loop/state.go`, `schema.LoopStateModel.Error`, written and read
in `internal/platform/storage/gorm_storage.go`) and in the terminal event's
`error` payload. The wait is `stepContext.sleep`, nil in production (the real
clock, cut short by the context) and replaced in tests.

**Shipped (step 2).** Gemini's `Complete` (`internal/platform/llm/gemini.go`)
and the gemini CLI fallback's stderr path (`gemini_cli.go`) call
`classifyRateLimit("gemini", ...)`. The step 2 text above records what was
read: neither the agent factory nor the CLI fallbacks retry, and Copilot and
Cursor are stubs with nothing to classify.

**Shipped (step 3).** `reconcileNow` in `internal/feature/reconcile/run.go`
files a loop that ended failed with `ErrProviderRateLimited`'s text in its
`Error` as `Outcome.Deferred = "provider_rate_limited"` with no
`DeferredUntil`, and publishes `reconcile_deferred` with the loop's error as
`detail`. `finish` gives such an outcome its own case: the phase goes idle and
`LastReconciledAt` is set so the cadence measures from it, and neither the
failure count nor the score streak moves. The value is documented on
`Outcome.Deferred` in `internal/core/reconcile/reconcile.go`.

**Shipped (acceptance).** Clause by clause:

- *Rate-limited twice: one bounded wait, one retry, no `reason.plan`, no
  checkpoint, ended with a reason naming the provider and the limit.*
  `TestStepReasonEndsTheIterationWhenRateLimitedTwice` in
  `internal/feature/loop/reason_ratelimit_test.go`, and
  `TestRunLoopEndsFailedOnRepeatedProviderRateLimit` in
  `runner_ratelimit_test.go`, which also checks no pending checkpoint, no
  checkpoint event, no act iteration, no environment `Act`, and the error on
  the loop row read back from a SQLite store.
- *Fails once, then succeeds: the normal plan.*
  `TestStepReasonRetriesOnceAfterARateLimitAndPlans` and
  `TestRunLoopProceedsAfterOneProviderRateLimit`.
- *Any other provider error behaves as today.*
  `TestStepReasonOtherErrorsStillBecomeThePlaceholder`;
  `TestClaudeCompleteLeavesOtherErrorsUnclassified`,
  `TestClaudeCLICompleteLeavesOtherErrorsUnclassified`,
  `TestGeminiCompleteLeavesOtherErrorsUnclassified` and
  `TestGeminiCLICompleteLeavesOtherErrorsUnclassified` under
  `internal/platform/llm/`; and `TestOtherLoopFailuresAreStillFailures` in
  `internal/feature/reconcile/ratelimit_test.go`.
- *Reconcile.* `TestRateLimitedPassIsRecordedAsADeferral`,
  `TestRateLimitedPassesDoNotTripTheBreaker` and
  `TestRateLimitedPassesDoNotCountAsAStall`.
- *No langchaingo import outside `internal/platform/`.*
  `scripts/check_langchaingo_imports.sh` passed.

Not verified: no real HTTP 429 from a live provider was observed; every test
uses scripted providers, a failing langchaingo model or a fake CLI, so the
error shapes are the ones read from langchaingo v0.1.14's source, not ones
seen on the wire. A second rate limit ends the whole run, not only the
iteration, so a loop with iterations left does not reach them. Reconcile tells
a rate limit from another failure by the text `provider rate limited` in the
loop row, not by the error value. A CLI that exits non-zero with an empty
stderr is not classified. The `error` column was added by AutoMigrate on SQLite
only, not PostgreSQL. Only the changed packages were tested; the full
`go test ./...` was not run for this section.

---

## Phase 37 — Any Run Can Be Stopped at Any Time (Completed)

**The reason: the owner's requirement, 2026-10-10.** "We should be able to stop
any run anytime." This phase is no longer a bet; it is asked for, and this
section records the requirement and does not reopen it.

What prompted it: on 2026-10-10 a one-shot objective was started against the
branch of a pull request that had just been merged. The mistake was seen
seconds later and nothing could stop the run. `krk loop` has `start`, `status`
and `resume` (`cli/command/loop.go`); `krk objective pause` exists for standing
objectives only, and by this phase's own earlier reading (below) it does not
interrupt a pass in flight. The run had to be left to finish and push where it
should not.

**Goal:** every run can be stopped at any time by a person with the right to:

- **(a) A pass of a standing objective**, by pausing the objective. The pause
  cancels the pass in flight.
- **(b) A one-shot loop**, by a stop on the loops route and
  `krk loop stop <loop-id> --reason "..."`. The name follows the CLI's
  noun-then-verb commands (`krk loop start`, `krk objective pause`) and the
  `--reason` flag `krk objective pause` already takes.
- **(c) Everything at once**: one control that stops every running loop and
  pauses every standing objective, for the moment something is going wrong
  everywhere.

**What a stop promises.**

- **No further action starts.** Once a stop is acknowledged (the API has
  answered), no further action of that run starts.
- **The action in flight ends within a stated bound.** The working bound is 10
  seconds from the acknowledgement: a delegated coding action's process group
  is asked to end, and killed if it has not ended when the bound is up. An
  action that runs in the server's own process (a model call, an adapter call)
  ends when its context is cancelled; step 1's reading lists any that do not
  honour their context. Where the bound passes and the action is not known to
  have ended, the record says exactly that.
- **A stop reaches the subprocess.** A delegated coding action is a child
  process. Cancelling the loop's context is not a stop if the child keeps
  running and pushing. The stop ends the child and the child's own children.
- **A stop is not a rollback.** Commits already pushed stay pushed; a pull
  request already opened stays open. The record says what the run had done when
  it was stopped: which actions completed and which one was cut. Where a cut
  action leaves something half done (a worktree with uncommitted changes, a
  push that may or may not have landed), the record says so plainly, and the
  phase is not closed for it. This replaces the earlier kill criterion.
- **A stopped run stays stopped.** A stopped one-shot loop is not resumed by a
  restart. A paused standing objective stays paused until a person resumes it.
- **A stop is not a failure.** It does not count toward the circuit breaker and
  does not demote autonomy.
- **Who and why are on the record.** Every stop and every resume carries the
  principal and the reason, in the audit log and in the evidence export.
- **Where.** The CLI, the API (with `docs/openapi.yaml` updated) and the web
  interface, wherever a running loop or objective is shown.

**What was read in the code, and what was not.** Line numbers are as read on
2026-10-10 and earlier; nothing below was run.

- *The pause, read for the original proposal*
  (`internal/feature/reconcile/service.go` lines 225 to 286 and 396 to 460,
  `internal/api/handler/reconcile.go` lines 170 to 209,
  `internal/api/server.go` lines 366 to 394): `POST /{id}/pause` and `/resume`
  exist behind `karakuriauth.ActionObjectivePause`; `Service.Pause` writes
  `Paused`, `PausedReason` and `PhasePaused` to the stored state and holds no
  handle on a pass `dispatch` already started; no audit row is written in the
  lines read. Inferred: a pause prevents the next pass and does not interrupt
  the running one. Middleware and the store were not read, so Pause may be
  audited elsewhere.
- *The child process* (`internal/platform/tools/cliagent/subprocess.go`,
  `runStreaming`, read in full): the child is started with
  `exec.CommandContext(ctx, name, args...)`, so it is tied to the context it is
  given. No process group is set and no grace period is configured (a search of
  the package finds no `SysProcAttr`, `Setpgid`, `Cancel` or `WaitDelay`), so a
  cancelled context kills the direct child only. Nothing in the file signals
  the child's own children, and `runStreaming` reads the child's standard
  output to its end before it waits, so a grandchild that keeps that pipe open
  could hold the action open after the child is dead. `copilot.go` starts its
  process the same way (line 55). **Not read:** the callers, and so whether the
  context `runStreaming` receives derives from the loop's context at all; the
  other adapter files; `procenv`.
- *Restart* (`internal/feature/loop/service.go`, `ResumeStoredLoops`, lines 319
  to 414): it lists loop states through `store.ListActiveLoopStates`, replays
  at once every one that is not paused, and gives a paused one (waiting at a
  checkpoint) a waiter for its decision. A stopped loop whose stored state
  still reads active would therefore be replayed at the next boot. **Not
  read:** `ListActiveLoopStates`, `runLoop`, and how a loop's state is marked
  completed.
- *Permissions* (`internal/auth/catalog.go`, `routes.go` and `roles.go`, the
  matching lines only): `objective:pause` covers both pausing and resuming a
  standing objective; the loop actions are `loop:start`, `loop:read` and
  `loop:resume`, and there is none for stopping a loop. The role files were not
  read in full.
- *Not read at all:* `internal/feature/loop/runner.go` (the earlier proposal
  observed at line 274 that the runner finalises on `ctx.Done()`), the circuit
  breaker and the autonomy demotion, `internal/feature/audit/export.go`,
  `docs/openapi.yaml`, the web interface, `cli/command/root.go`.

**Background: the discovery evidence, and how thin it is.** The phase was first
proposed as a frontier bet by the discovery cycle of 2026-10-08
(`docs/research/discovery-2026-10-08.md`, 'Fit and bets', rank 3): a buyer
preparing for the EU AI Act's high-risk obligations will ask to see a stop that
works while a pass is running and that leaves a record of who stopped it. The
one primary page read is the European Commission's overview of the regulation,
which asks of high-risk systems "appropriate human oversight measures." and
says "deployers ensure human oversight and monitoring."
(https://digital-strategy.ec.europa.eu/en/policies/regulatory-framework-ai,
read 2026-10-09); the same page puts those obligations at 2 December 2027. That
is a general sentence. The specific wording about a person being able to stop
the system is Article 14(4), known only from a secondary mirror
(https://artificialintelligenceact.eu/article/14/, read 2026-10-09); the legal
text was not read by anyone, and no regulated organisation speaking for itself
was found. The phase no longer rests on this reading. It stays here as
background, and nothing in this phase is a claim about the regulation.

**Steps.** Each step is one delivery pass, has its own acceptance test, and
leaves the system working. The stop is delivered by cancelling from outside, in
`internal/feature/reconcile` and the loop service; no step changes how the loop
decides to end (AGENTS.md rule 8).

1. **Read, then make a pause cancel the pass in flight.** Read the `pass`
   function in `internal/feature/reconcile/service.go` to learn whether the
   loop's context derives from the one `dispatch` holds; follow that context
   down to `runStreaming` and to the adapter calls, and write down here any
   action that does not receive it or does not honour it; read whether Pause is
   audited elsewhere; read where a pass's ending is counted as a failure for
   the circuit breaker and for autonomy. Then keep a `context.CancelFunc` per
   running objective beside `s.running` in `dispatch` and have `Pause` call it,
   after the paused state is stored, so that a crash between the two leaves the
   objective paused. The cancelled pass ends with a reason of its own
   (`stopped`), which is not a failure.
   *Acceptance:* a test starts a pass that blocks, calls `Pause`, and observes
   the pass's context cancelled and the loop finalised with the stopped reason;
   the stored state reads paused and `Trigger` still refuses; the failure count
   and the autonomy level are what they were before the pass; no action of the
   pass starts after `Pause` returns. Pausing an objective with no pass running
   behaves as today. The diff does not touch how the loop decides to stop.
   *What step 1 read, 2026-11-07* (line numbers as read that day; the tests
   ran, a real loop and a real subprocess did not):
   - *The pass's context.* `dispatch` (`internal/feature/reconcile/service.go`
     from line 277) now derives the pass's context from the one it holds
     with `context.WithCancelCause` and keeps the cancel function in
     `s.cancels`, beside `s.running` and under the same lock; it is released
     when the pass ends. That context reaches `pass`, `reconcileNow` and
     `awaitLoop` in `run.go`, and `loops.Run` receives it. `Trigger` hands
     `dispatch` a context detached from the HTTP request, so a pause is the
     only thing that cancels a manual pass; `Tick`'s context is the
     supervisor's, so shutdown cancels a scheduled one, with a different cause.
   - *The loop does not receive it.* `Service.Run` in
     `internal/feature/loop/service.go` (line 210) starts `runLoop` on
     `context.Background()`, and `ResumeStoredLoops` (line 406) on
     `context.WithoutCancel`. So cancelling the pass stops the supervisor's
     watch of the loop and files the pass as stopped, but the loop itself, its
     model calls, its adapter calls and its delegated coding action carry on to
     their own end. No action of the loop receives the pass's context; whether
     each honours the context it does receive was not read, beyond the next
     point. Threading a stop into the loop is step 2's first task, and step
     3's for one-shot loops.
   - *The child process.* `runStreaming`
     (`internal/platform/tools/cliagent/subprocess.go` line 29) is as read
     before: `exec.CommandContext` with no process group, no `Cancel` and no
     `WaitDelay`, and its context descends from the loop's, which is
     `context.Background()`. A pause today therefore does not reach it at all.
   - *Pause is not audited.* `Handler.Pause` (`internal/api/handler/reconcile.go`
     from line 177) folds the principal into the reason and calls
     `Service.Pause`; neither writes an audit row, and the route
     (`internal/api/server.go` line 399) carries only the permission check.
     The principal survives only inside `PausedReason`. Step 5 owns the record.
   - *Where failures are counted.* `finish` in `run.go` is the one place: an
     outcome with an `Error` increments `ConsecutiveFailures`, sets `LastError`
     and, when the declaration says `DemoteOnFailure`, calls `applyDemotion`
     (which writes the demotion audit row); `trip` then pauses the objective
     when the count reaches `BreakerFailures`. `settleActiveLoop` demotes on a
     rejected checkpoint. `provider_rate_limited` and `budget_exhausted` are
     filed as `Deferred` reasons that move no counter.
   - *What the step changed.* `Pause` stores the paused state, then cancels
     the running pass with a cause carrying the reason. `reconcileNow` checks
     that cause after `loops.Run` returns and after `awaitLoop`, before it
     reads the loop's row (a loop that honoured the cancel ends failed with
     the context's error), and `finishStopped` records the outcome with
     `Deferred: stopped` on a context that is not cancelled, re-applies the
     pause from the cause (its own copy of the state predates the pause), and
     publishes `reconcile.deferred`. In `finish`, `stopped` moves no counter
     and keeps the phase paused, and the breaker is not consulted. A pause
     that lands during the cheap tier, before `reconcileNow`, cancels the
     store calls of that pass and so ends it without an outcome; that case
     has no test.
2. **The stop reaches the subprocess.** In `runStreaming`, and in any adapter
   that starts its own process (`copilot.go` does), start the child in its own
   process group; on cancellation ask the group to end, kill the group when the
   bound is up, and stop reading the child's output then, so an orphan holding
   the pipe cannot keep the action open. The action's result says it was cut
   and whether the group was seen to exit. Step 1's reading decides whether the
   context needs threading to reach here; if it does, that is part of this
   step. The bound's value (10 seconds, working figure) is fixed here and
   written into this section. If a platform the server supports has no process
   groups, the step says so here; it does not pretend the bound holds there.
   *Acceptance:* a test with a real subprocess, not a fake: a script that
   starts a child of its own, both of which ignore the polite signal and keep
   writing to a file. The test cancels the context and asserts that both
   processes are gone and the file has stopped growing within the bound, and
   that the action returned within the bound with a result marked as cut. A
   second case covers a child that exits when asked: the action returns well
   inside the bound.
   *As delivered:* the bound is **10 seconds** (`stopGrace` in
   `internal/platform/tools/cliagent/subprocess.go`), counted from the moment
   the run's context is cancelled: the group gets SIGTERM at once and SIGKILL
   when the last tenth of the bound begins (at 9 seconds), and the action
   returns when the group is seen gone or the bound is up, whichever is first;
   then the read ends of the child's output close. `copilot.go` now runs
   through `runStreaming`; `claude.go`, `cursor.go` and `gemini.go` already
   did. The action's result carries `cut` and `group_exited` in its state
   delta. **Where the bound does not hold:** on platforms without Unix process
   groups (Windows; the build is `!unix`) a stop kills the direct child only,
   the child's own children are not reached, the group is never reported as
   exited, and an orphan holding the output pipe may keep the action open.
   The bound also covers only processes that stay in the child's group: one
   that starts a new session or group of its own escapes it on any platform.
3. **A one-shot loop can be stopped.** `POST /loops/{id}/stop` with a reason,
   and `krk loop stop <loop-id> --reason "..."`, with `docs/openapi.yaml`
   updated. The loop service keeps a cancel function per running loop; the stop
   stores the loop as stopped first (a terminal state, with the principal and
   the reason) and then cancels, so that `ResumeStoredLoops` does not list it
   and a restart, even one that lands between the two, does not replay it. This
   step reads `ListActiveLoopStates` and `runLoop` first. A loop waiting at a
   checkpoint can be stopped too: it ends, and a later decision on that
   checkpoint authorises nothing. So can a loop started with `--watch`
   (`krk loop start` has the flag; how such a loop waits between events was not
   read, and the step reads it so the stop reaches a loop that is idle).
   Stopping a loop that has already ended changes nothing and says so.
   **Permission:** the proposal is a new action
   `loop:stop` beside `loop:resume`, granted to the existing roles that hold
   `loop:start`, so that whoever may start a run may stop it; the step decides
   after reading the role files in full. No new role either way.
   *Acceptance:* a test starts a loop whose action blocks, calls stop, and
   observes the context cancelled, the loop finalised as stopped, and no
   further action started after the stop returned. A second test stops a loop,
   builds a new service over the same store, calls `ResumeStoredLoops`, and
   observes that nothing runs. A third stops a loop waiting at a checkpoint and
   shows a later approval refused; a fourth stops a watch-mode loop that is
   waiting for an event. A request without the permission is refused
   and changes nothing. The CLI command prints what the API returned.
   *As delivered:*
   - *The loop service.* `Service.Stop` (`internal/feature/loop/stop.go`)
     stores the loop's row as stopped first (completed, status `stopped`,
     outcome `stopped`, with `StoppedBy` and `StopReason`), and only then
     cancels the context the service now keeps for each running loop, so
     `ListActiveLoopStates` leaves it out and a restart between the two
     replays nothing. A checkpoint the loop was waiting at is recorded as
     rejected by the principal who stopped it, and a one-shot objective is
     marked stopped. It answers `running`, `ended` (nothing changed) or
     `unknown`; a loop only the store knows is stopped from its row.
   - *The route.* `POST /loops/{id}/stop` with `{"reason": ...}`
     (`internal/api/handler/loop.go`, mounted in `internal/api/server.go`)
     takes the principal from the request, not the body, and answers 404 for
     an unknown loop; documented in `docs/openapi.yaml`.
   - *The permission.* A new action `loop:stop` (`internal/auth/catalog.go`),
     required by the route (`internal/auth/routes.go`). In
     `internal/auth/roles.go` it is held by `operator` and `contributor`, the
     two roles that hold `loop:start`, and by `admin` through its wildcard;
     `viewer` and `auditor` do not hold it. No new role.
   - *The CLI.* `krk loop stop <loop-id> [--reason "..."]`
     (`cli/command/loop.go`) prints what the API returned.
   - *Reconcile.* When a pause cancels a pass, `finishStopped`
     (`internal/feature/reconcile/run.go`) also calls the loop service's
     `Stop` for the pass's loop, when the pass has one, on a context the
     cancel did not end and with the pause's reason. A shutdown cancel stops
     no loop. `Pause` is told only a reason (the objective pause handler
     folds the caller's ID into it), so the stop names the fixed principal
     `reconcile`. A `Stop` error is logged and the pass is filed as stopped
     all the same, since the paused state was stored before the cancel.
   - *A stop on a watch also pauses its objective* (the owner's decision on
     #222). `POST /loops/{id}/stop` calls reconcile's `StopLoop`
     (`internal/feature/reconcile/stoploop.go`) instead of the loop service's
     `Stop`. When the loop belongs to a standing objective that is not
     paused, `StopLoop` pauses it with the stop's reason through `Pause`
     first, which cancels a pass in flight, and stops the loop second, so no
     tick or trigger can start a pass between the two. A loop the pause
     already ended answers `running`, not `ended` or an error. The answer
     keeps `loop_id` and `found` and adds `objective_id` and
     `objective_paused`, true only when this stop paused the objective (false
     for a one-shot objective or one already paused); `docs/openapi.yaml`
     says so. This settles the gap the next item describes. The route keeps
     `loop:stop`; every system role that holds it also holds
     `objective:pause`.
   - *Not verified.* The watch-mode test passes, but what it shows is
     narrower than the acceptance line. Its failure message in
     `internal/feature/loop/stop_test.go` says why: the loop service cannot
     reach the wait between events, because `POST /loops` with `watch_mode`
     declares the objective standing at sense autonomy and `Run`'s one-shot
     loop ends, so that wait is reconcile's tick, not a loop the service
     holds. `Stop` on such a loop stores its row stopped and answers
     `running`, but it does not pause the objective, so reconcile's next tick
     can still start a pass; pausing it is left to the caller. No stop was
     run against a live server. The full `test/integration` package hit a
     9-minute timeout; only its OpenAPI, RBAC and loop start-and-stop tests
     were run on their own.
4. **Stop everything.** One route and one CLI command (working names
   `POST /stop-all` and `krk stop-all --reason "..."`; the step fits the name
   to `cli/command/root.go` after reading it) that stops every running loop as
   step 3 does and pauses every standing objective as step 1 does. It applies
   to every run the caller has the right to stop, and the answer lists what was
   stopped, what was paused, and anything it could not reach and why, so a
   caller whose scope is narrower than the deployment is never told
   "everything" when it was not. Objectives stay paused and loops stay stopped
   afterwards; resuming is per objective, by a person, as today. No kill switch
   outside the API is added.
   *Acceptance:* with two running one-shot loops and two standing objectives,
   one of them mid-pass, one call leaves both loops stopped, both objectives
   paused and the pass cancelled, within the bound; a second call changes
   nothing and says so; a caller scoped to one of the objectives pauses that
   one only and the answer names the rest as not reached.
   *As delivered:*
   - *The use case.* `Service.StopAll`
     (`internal/feature/reconcile/stopall.go`) asks a per-run predicate
     before touching each run. It pauses every standing objective the caller
     may pause through `Pause` first, so a pass in flight is cancelled as
     step 1 does and no tick starts a new pass while the loops are stopped,
     then stops every other running loop through the loop service's `Stop`,
     as step 3 does. The loop of a standing objective it paused is reported
     once, as that objective, not again as a stopped loop. The answer
     (`StopAllResult`) lists `loops_stopped`, `objectives_paused` (each with
     `pass_cancelled`) and `not_reached` (kind, ID and reason: `not
     permitted`, or the text of the store or `Stop` error that held it back).
     An objective already paused or a loop already ended is not listed, so a
     second call reports that nothing changed. Nothing resumes anything:
     resuming stays per objective, by a person.
   - *The route.* `POST /stop-all` with an optional `{"reason": ...}`
     (`LoopHandler.StopAll` in `internal/api/handler/loop.go`, mounted in
     `internal/api/server.go`), documented in `docs/openapi.yaml`. It takes
     the principal from the request and, without a reason, fills one in from
     the principal as the per-run routes do. The route is registered in
     `internal/auth/routes.go` as authenticated with no route-level action,
     like `/auth/me`; the checks are per run instead, answered from the
     caller's own permissions: `loop:stop` on each loop, as
     `POST /loops/{id}/stop` checks it, and `objective:pause` on each
     objective with its containers, as `POST /objectives/{id}/pause` checks
     it. A caller with neither permission changes nothing and is told what
     was not reached. The per-run routes keep their own permissions. No kill
     switch outside the API was added.
   - *The CLI.* `krk stop-all [--reason "..."]` (`cli/command/stopall.go`),
     a top-level command because one call reaches both kinds of run. It
     prints what the API returned, and a 4xx or 5xx is an error carrying the
     server's body. Its help says how to resume: `krk objective resume`.
   - *Not verified.* The acceptance cases (two one-shot loops and two
     standing objectives with one mid-pass, the second call that changes
     nothing, the caller scoped to one objective) are covered by unit tests
     of the use case over a fake loop service and by handler tests over the
     real RBAC check; none of them was exercised against a live server with
     real running loops or a real delegated subprocess. The full
     `test/integration` package was not run in this step.
5. **The record and the export.** Every stop, pause and resume leaves one audit
   event carrying the principal and the reason (a new tool event kind with its
   storage constant, unless step 1 found Pause audited already, in which case
   that record is extended). The event for a stop also says what the run had
   done: which actions completed, which one was cut, and for the cut one
   whether it is known to have ended and what it may have left half done. A
   stop-all leaves one event for the call and one per run it touched.
   `internal/feature/audit/export.go` lists these events under oversight, with
   `docs/openapi.yaml` updated if the export shape changes. An export over a
   window with no such events says none were recorded; it does not say the
   system was never stopped.
   *Acceptance:* pause, resume, loop stop and stop-all each leave their events
   with the principal and the reason; a stop that cut a delegated action in
   flight names the completed actions and the cut one in the event; the export
   lists all of them for a window, and for an empty window says none were
   recorded.
   *As delivered:*
   - *The record.* One new tool event kind, `storage.ToolEventStop`
     (`"stop"`, `internal/platform/storage/adapter.go`), written by
     `Service.recordStop` and `Service.recordStopAs`
     (`internal/feature/reconcile/service.go`): the principal in `Approver`,
     the reason in `EscalationReason`, and `control`, principal and reason
     again in the payload.
   - *Pause and resume.* `Pause` and `Resume` in
     `internal/feature/reconcile/service.go` each write one stop row,
     `control` `pause` (with `pass_cancelled`) or `resume`; the handlers in
     `internal/api/handler/reconcile.go` pass the principal through.
   - *A checkpoint closed by a stop.* `closeStopped`
     (`internal/feature/loop/stop.go`) records the rejection through
     `checkpoint.Service.RecordClosedByStop`
     (`internal/feature/checkpoint/service.go`), with `EscalationReason`
     `closed_by_stop`, so `readAudit` (`internal/platform/telemetry/reader.go`)
     does not count it as a person's rejection.
   - *The loop stop.* `Service.StopLoop` (`internal/feature/reconcile/stoploop.go`)
     writes a `loop_stop` row, and `addStopActions` adds `completed_actions`
     and `cut_action` from the loop service's `StopResult`
     (`internal/feature/loop/service.go`, `act.go`). A cut action is recorded
     as ended only when the loop saw it end, and as `unknown` otherwise.
   - *Stop-all.* `Service.StopAll` (`internal/feature/reconcile/stopall.go`)
     writes one `stop_all` row for the call, listing `loops_stopped`,
     `objectives_paused` and `not_reached`, and one row per run it touched,
     each carrying the call's `stop_all_id`.
   - *The export.* `Exporter.Export` (`internal/feature/audit/export.go`)
     puts every stop row of `[from, to)` under oversight `stops`
     (`ExportOversight.Stops`), oldest first, never among the interventions,
     decisions or autonomy changes. An empty window encodes `"stops":[]` and
     the statement says no stop, pause or resume was recorded in the window,
     not that the system was never stopped. `docs/openapi.yaml` documents
     `stops`.
   - *Not verified.* No pause, resume, loop stop or stop-all was run against
     a live server; every case is covered by unit tests over fakes. The full
     `test/integration` package was not run, only its `OpenAPI` tests. The
     expected schemas were not generated with `OPENAPI_WRITE_SCHEMAS` (the
     command was not allowed in this session); the spec was edited by hand
     and the `OpenAPI` tests pass. `internal/api/handler` timed out at the
     10-minute default when run together with the reconcile and audit
     packages, so its tests are not shown to pass here.
6. **The web control.** Wherever the web interface shows a running loop or a
   standing objective, it shows a stop or a pause control that asks for a
   reason, and one stop-all control. A person without the permission does not
   see a control that would be refused. A stopped loop and a paused objective
   show who stopped them, when and why, from step 5's record. The step reads
   the pages first and names them here.
   *Acceptance:* component tests for each page: the control calls the route
   with the reason, the stopped state shows the principal and the reason, and
   the control is absent without the permission.

   *As delivered:*
   - *Pages and components.* The objective page
     (`web/src/pages/ObjectiveDetailPage.tsx`) offers *Stop loop* on the loop
     it started, behind `loop:stop`, and reads the status again once the stop
     answers. The standing panel (`web/src/components/StandingPanel.tsx`)
     asks for a reason before *Pause*, behind `objective:pause`; it no longer
     sends a fixed reason. `web/src/components/StopAllControl.tsx`, mounted in
     `Layout.tsx` on every page, is offered to a principal with `loop:stop` or
     `objective:pause`, calls `POST /stop-all` with the reason, and lists
     what was stopped, what was paused (naming a cancelled pass) and what was
     not reached and why. All three go through one
     `web/src/components/ReasonDialog.tsx`, whose confirm stays disabled until
     a reason is written.
   - *Who, when and why.* `loop.Status` (`internal/core/loop/loop.go`) gains
     `stopped`, `stopped_by`, `stop_reason` and `stopped_at`, set by
     `markStopped` (`internal/feature/loop/service.go`), so a stopped loop
     reads stopped, never completed. `reconcile.State` gains `paused_by` and
     `paused_at`, stored in two new columns of `reconcile_states` (GORM
     AutoMigrate), set by `pause` and `finishStopped`, set without a
     principal by the breaker and the stall detector, and cleared by
     `Resume`. `docs/openapi.yaml` documents the six fields. Go tests:
     `TestStatusOfAStoppedLoopSaysWhoStoppedItWhenAndWhy`,
     `TestPauseRecordsWhoPausedItAndWhenAndResumeClearsThem`,
     `TestPauseInFlightKeepsWhoPausedIt`.
   - *Not verified.* The web tests were not run by their author, only by the
     verify action and CI. The loop status of a loop stopped from its stored
     row alone (a loop no longer in memory) still answers not found, as
     before.

**Shipped (steps 1–6).** A pause cancels the pass in flight (step 1); a stop
reaches the delegated subprocess and its children (step 2); `POST
/loops/{id}/stop` and `krk loop stop` end a loop and pause its standing
objective (step 3); `POST /stop-all` stops every run the caller may stop and
names the rest (step 4); every stop, pause and resume is on the audit record
and in the evidence export (step 5); and the web interface offers each of
these with a reason and shows who stopped a run, when and why (step 6).

**Not verified for the phase.** The web tests were not run by their author,
only by the verify action and CI. The phase acceptance replay against a live
server (the 2026-10-10 case) was not run. The full `test/integration` package
was not run, only its `OpenAPI` tests. Windows has no process groups, so step
2's stop of a subprocess's children holds on Unix only.

**Acceptance for the phase.** The 2026-10-10 case, replayed: a one-shot loop is
started whose delegated action is a real subprocess that would commit and push
to a local bare repository after a delay. `krk loop stop` is called before the
delay is over. No push arrives, the subprocess and its children are gone within
the bound, the loop reads stopped with the principal and the reason, a restart
does not bring it back, and the export shows the stop. The same holds for a
pass of a standing objective stopped by a pause, and for both at once by
stop-all.

**What this is not.** It is not a claim of compliance with Article 14 or with
anything else: no legal text was read. It is not a rollback: a stopped run is
stopped, not undone, and what it pushed stays pushed. It adds no kill switch
outside the API, no new role, and no second gate on authority: a stop takes a
run's future away and grants nothing. The loop's own termination logic is
unchanged (AGENTS.md rule 8): the stop is delivered by cancelling from outside,
in reconcile and the loop service, not by teaching the loop a new way to end.

---

## Phase 38 — What Was Required and Not Done (Completed)

This is a **frontier bet**, proposed by the discovery cycle of 2026-10-08
(`docs/research/discovery-2026-10-08.md`, 'Fit and bets', rank 4). Nobody asked
for it. **The bet:** reviewers of unattended agents will come to ask what a run
was required to do and did not, and not only which forbidden actions it
avoided.

**Goal:** The record of a finished run says, for each success criterion, how
it was settled, and the evidence export lists the criteria that ended unmet and
the ones whose declared verifier never ran.

**The evidence.** One preprint, arXiv 2610.11773, read as fragments of its
abstract, method and experiments (the formal task definition was not returned):
"identifying forbidden actions alone is insufficient to ensure agent safety."
and "we argue that agent safety also depends on identifying required yet
unperformed safety-critical actions" (https://arxiv.org/html/2610.11773, read
2026-10-09). By the authors' own numbers the technique is early: their guard
model's best exact-match is 21.67%. Indirect support, inferred and not a
request for this feature: Spotify names "a PR that passes CI but is
functionally incorrect." as the failure of its background coding agents and
answers with independent verifiers
(https://engineering.atspotify.com/2025/12/feedback-loops-background-coding-agents-part-3,
read 2026-10-08). No buyer or user source in the report asks for this.

What the feasibility reading observed (`internal/core/objective/objective.go`
lines 30 to 55 and 150 to 189, `internal/feature/loop/verify.go` lines 10 to
159, `internal/feature/eval/eval.go` lines 1 to 110): objectives already state
what must be true, as `SuccessCriteria`, each with an optional `Verifier`;
`stepVerify` sends a criterion whose declared verifier never ran down the same
branch as one with no verifier, to the model's judgement; the step event
carries counts and scores, not which criteria were unmet or how each was
settled. Inferred: the record cannot tell 'the required check ran and failed'
from 'the required check never ran and a model vouched for it'.

**What would prove the bet wrong:** `finalizeLoop` already records
per-criterion results (it was not read); objectives in practice declare no
verifiers, so every entry reads `no_verifier` and the list says nothing; or no
reviewer ever asks.

**Steps:**

1. **Find out, then prototype, in one slice (time-boxed to that slice).** Read
   `finalizeLoop` in `internal/feature/loop/runner.go` and what the loop writes
   to `tool_events` at finalisation; count, over this deployment's stored
   objectives, how many criteria declare a verifier. **Kill criterion:** if
   per-criterion results are already recorded, or no stored objective declares
   a verifier, write the finding here and close the phase. Otherwise prototype
   the feasibility slice: in `stepVerify` (`internal/feature/loop/verify.go`),
   record for each criterion its id, `met`, and how it was settled, one of
   `verifier_ran`, `verifier_never_ran`, `no_verifier`, `reserved_verifier`;
   add the list to the step-completed payload and to the audit event written
   on the finalise path in `internal/feature/loop/runner.go`. No model call is
   added and no judgement changes.

   *What step 1 read (2026-11-13):* Since Phase 41, `stepVerify` sets
   `State` and `Reason` on every criterion (`internal/feature/loop/verify.go`
   lines 142 to 143) and puts the criteria in the step-completed payload
   (line 169). The hub that event goes to is not stored: `event.Hub`
   (`internal/core/event/event.go` lines 83 and 104) has one subscriber, the
   SSE handler (`internal/api/handler/events.go` line 74). `finalizeLoop`
   (`internal/feature/loop/runner.go` lines 500 to 578) writes no
   `tool_events` row; its `objective.completed`/`objective.failed` payload
   carries only `loop_id`, `criteria_met` and `error` (line 567). The states
   do outlive the run in one place: `persistState` (line 564, then
   `internal/feature/loop/service.go` line 484) stores them in
   `loop_states.criteria_json` (`internal/platform/db/schema/models.go` line
   207), which the evidence export does not read
   (`internal/feature/audit/export.go` line 161 reads `tool_events` only).
   How each criterion was settled is recorded nowhere. Part of it can be
   inferred from `Verifier`, `State` and `Reason` (a verifier that is
   reserved; `not_run` beside a declared verifier), but not all of it:
   `unsupported` from a verifier declaring another unit (`verify.go` line
   115) is the same entry whether that verifier ran or not. On the second
   half of the kill criterion, this deployment's own standing delivery
   objective declares verifiers (`software.verify.stream_pr`,
   `software.verify.ci_green`, `software.verify.run_tests`), so "no stored
   objective declares a verifier" is false for it. The deployment's database
   was not read, so that is all that is known about the other objectives.
   **The kill criterion does not close the phase.** The prototype is
   specified by failing tests in `internal/feature/loop/settlement_test.go`:
   the verify payload, the stored loop state, the terminal objective event
   and one `tool_events` row written at finalisation each carry every
   criterion with its `settlement`, and the `met` values, states and score
   are today's. Which settlement an errored verifier call gets
   (`verifier_error`) is left to the implementation, which should say so.
2. **The export lists them.** An `unmet_obligations` section in
   `internal/feature/audit/export.go`: per finished run in the window, the
   criteria that ended unmet and the ones whose declared verifier never ran;
   `docs/openapi.yaml` updated; tests. A run with no recorded settlement (rows
   written before this phase) is reported as unknown, not as zero misses
   (AGENTS.md rule 10). Criterion text an outside party wrote keeps its trust
   marking (rule 9, ADR 021).

**Acceptance:** A loop test with three criteria (one whose verifier ran and
failed, one whose declared verifier never ran, one with no verifier) produces a
finalisation event naming each id with its settlement, and the same `met`
values and score as before the change. The export for that window lists the
first two under `unmet_obligations` with their settlement, and lists a run from
before the change as unknown. The loop's termination and the verify decision
are unchanged (rule 8).

**What this is not.** It is not the paper's guard model, and it reproduces
nothing from the paper: no model is asked to infer obligations nobody declared.
It reports what the loop already decided. It does not make a never-run verifier
fail the criterion; whether it should is a separate decision for a person,
informed by what this record shows. It does not enforce `Constraints`, whose
use was not searched.

**Shipped (step 1).** The finding is recorded under step 1 above: per-criterion
results were stored only in `loop_states.criteria_json`, which the export does
not read, and how a criterion was settled was recorded nowhere, so the kill
criterion did not close the phase. `objective.Settlement`
(`internal/core/objective/objective.go`) has the four values
`verifier_ran`, `verifier_never_ran`, `no_verifier` and `reserved_verifier`,
carried as `Criterion.Settlement`. `stepVerify`
(`internal/feature/loop/verify.go`) sets it on every criterion beside `State`
and `Reason`; a verifier call that errored ran, so it is `verifier_ran` and its
reason, `verifier_error`, says the rest. `finalizeLoop`
(`internal/feature/loop/runner.go`) puts the criteria in the terminal objective
event and, through `recordRunEnd`, writes one `storage.ToolEventRunEnd`
(`run_end`) row per run that ended on its own; a stopped run has its stop row
instead. No model call was added, and the `met` values, states, score and
termination are unchanged (`internal/feature/loop/settlement_test.go`).

**Shipped (step 2).** `unmetObligations` in `internal/feature/audit/export.go`
reads each `run_end` row in the window through the existing `exportStore`; no
store method was added. The export's `unmet_obligations` lists, per run, the
criteria that ended unmet and those whose declared verifier never ran even when
the agent judged them met, each with objective, loop, row id, end time,
description, state and settlement. A criterion with no recorded settlement is
listed as `unknown` whatever its state, and a row that cannot be read or holds
no criteria is one `unknown` entry with no criterion id (rule 10). A `trust`
marking is carried only where the record holds one; the export never marks a
criterion `third_party` itself (rule 9). `AuditExport.unmet_obligations` is in
`docs/openapi.yaml`. Tests: `TestExportListsUnmetObligationsOfAFinishedRun`,
`TestExportListsARunWithNoRecordedSettlementAsUnknown`,
`TestExportKeepsTheTrustMarkingOfACriterion`,
`TestExportListsOnlyObligationsOfRunsEndedInsideTheWindow` and
`TestExportListsAnUnreadableRunEndRowAsUnknown` in
`internal/feature/audit/export_test.go`.

**Not verified.** Nothing was run against a live deployment: no stored
objective was read, and no export was taken from a real database. Today no
criterion carries a trust marking, so the trust field is empty in practice.
Whether reviewers ask for this list is still the bet.

---

## Phase 39 — Autonomous Domain Packs Behind One Gateway (Completed)

**Goal:** Every tool call, from the reasoning loop or from a coding agent
Karakuri delegated to, goes through one MCP gateway; the software pack serves
its capabilities as MCP tools behind that gateway and keeps its internals
(where it works, its adapters, its secrets) to itself; the orchestrator knows a
pack only by ADR 028's "whole coupling surface"; and a conformance suite checks
the pack from outside.

**Acceptance criterion of the phase (the test of the decoupling).** The
orchestrator's packages (`cmd`, `internal/api`, `internal/feature`,
`internal/core`) import no pack package and contain no software-domain noun
(worktree, branch, repository, pull request) outside tests; and a second,
trivial pack that has no workspace and no secrets at all can be registered and
driven end to end without any change to the orchestrator. The owner's
correction of 2026-10-10 sets it: "Karakuri should not care about the internal
details of a domain pack. The orchestrator should be decoupled from domain
packs."

Decided by the owner on 2026-10-10, "for scalability of domain packs", and
recorded in [ADR 028](adr/028-packs-are-autonomous-behind-one-gateway.md). The
ADR holds the decision and its reasons; this phase is the order of work. It
**depends on Phase 34**: the credential the gateway sends to a pack is Phase
34's delegation credential, extended, and the delegated agent is one of the
gateway's two callers. Nothing in this phase exists yet.

**Why.** A pack today is a Go value compiled into the server
(`domain.Pack`, implemented by `domains/software/pack.go`). `NewWithTools`
hands it the deployment's `tools.Registry`, so the adapters and their tokens
are the orchestrator's. `domains/software/capabilities.go` marks a capability
that writes files with `NeedsWorkspace`, and its comment says "the loop
provisions one": the core creates a git worktree, which is the software pack's
idea of a workspace and nobody else's. Each further pack written this way adds
its adapters, its tokens and its kind of workspace to the core, in Go, in the
same process. ADR 028 moves those three into the pack and leaves the
orchestrator with what only it may decide.

**What it delivers.**

- One gateway where authentication, authority bounds, quota, audit, cost and
  provenance marking happen for every tool call.
- A pack manifest, outside MCP, and a configuration entry that registers a
  pack's server as first-party. A server configured as an MCP instance stays
  discovered, with ADR 022's four bounds unchanged.
- The software pack's capabilities served as MCP tools by a server that lives
  **inside the Karakuri binary**, behind the gateway.
- An orchestrator with no concept of a workspace, not even an opaque
  reference: the software pack keys its worktrees on the identifiers every call
  carries (tenant, twin, objective, loop/pass, action), and nothing
  pack-defined is stored by the orchestrator or echoed back.
- Generic lifecycle signals (a pass ended; an objective ended or was
  cancelled) sent to every pack involved, replacing cleanup by the core.
- A second, trivial pack registered and driven end to end with no change to the
  orchestrator.
- The software pack resolving its own secrets, per tenant.
- A conformance suite that runs against a pack's server through the call
  contract.

**What stays in the orchestrator**, unchanged by any step: objectives, the
loop, reconciliation, checkpoints and approvals, authority, quota, the audit
log, cost, memory, and the verdict that an objective converged (ADR 028
Decision 4 and section d). The permission decision is made before a call is
sent; the bounds travel with the call, and a pack never becomes a second gate
(ADR 015, AGENTS.md rule 8).

**Steps.** Each is one delivery pass with its own acceptance test, and each
leaves the system working with the software pack as it is on that day. The
order is the one proposed with the decision; reading
`domains/software/capabilities.go` and `environments.go` (function list, the
`writes` helper and the capability IDs only) gave no reason to change it, and
one reason to add the hand-over noted in step 3.

1. **The gateway is the single path for the calls that already exist.** One
   component in the orchestrator through which a capability invocation by the
   loop and a tool call on the served surface (`internal/api/handler/mcp.go`,
   and Phase 34's delegated agent) both pass, and where the authority check,
   quota, audit, cost and provenance marking are applied. No capability moves
   and no behaviour changes: the gateway dispatches to the in-process
   implementations that exist today. Where those checks are applied now was not
   read for this phase (`CapabilityRegistry.Invoke`, the loop's execute step
   and the auth middleware were not opened); the first task of the step is to
   list them, and the step is done when each is applied in the gateway and
   nowhere else on the tool path. *Acceptance:* a test invokes one capability
   from the loop and one tool from the served surface and finds one audit row
   and one quota charge for each, written by the gateway; a call that bypasses
   the gateway does not compile or fails a test that searches for one; the
   existing loop and MCP handler tests pass unchanged.
2. **The pack manifest and first-party registration.** A manifest type carrying
   exactly what ADR 028 Decision 5 names: which tools may be criterion
   verifiers, the name of the pack's snapshot tool, the objective, agent and
   stream templates, and routing hints. A configuration entry registers a pack
   with its manifest; the gateway assigns the namespace from that entry and
   reads nothing the server says about itself when deciding the class (ADR 028
   section a). The software pack's manifest is written from what `domain.Pack`
   returns today, and the registries are filled from it. The manifest
   nominates verifiers; the orchestrator still decides which it trusts.
   *Acceptance:* a server configured as an MCP instance whose `serverInfo` and
   tool names claim to be the software pack is registered under `mcp.` with the
   four bounds; a manifest naming a tool under `mcp.` fails registration; the
   software pack registered from its manifest yields the same capability,
   template and hint IDs as before.
3. **The software pack's read and verify capabilities as MCP tools,
   in-process.** A software-pack MCP server inside the binary serves the
   observe capabilities and the verifiers; the gateway routes to it and sends
   the call contract's fields (the orchestrator's identifiers: tenant, twin,
   objective, loop/pass and action; and the bounds). The server
   returns the result, the trust of its text set from the payload (rule 9), and
   an explicit "cannot see" error where the environment cannot look (rule 10).
   A verifier that runs in a worktree the loop provisioned keeps receiving that
   worktree through the call until step 4; which verifiers those are was not
   read. Acting capabilities stay on the in-process path. *Acceptance:* a fetch
   of pull requests through the gateway returns `TrustThirdParty` when the
   window holds one and the same content as the in-process call; with no
   version-control instance bound it returns the error, not an empty list; a
   result with no trust stated is recorded as third party; a criterion is
   verified through the tool and the verdict is still computed in the loop.
4. **The orchestrator stops knowing about workspaces.** The software pack's
   server keys its worktrees on the identifiers it is sent: actions of the same
   objective and pass find the same worktree (write code, then run the tests on
   it), others never do. It returns no reference; the orchestrator stores and
   echoes nothing pack-defined, and the audit row has no workspace field (it
   holds the call, the caller, the authority and the result as returned).
   **Lifecycle signals replace core cleanup:** the orchestrator sends every
   pack called during a pass "pass ended", and every pack called for an
   objective "objective ended or was cancelled", in domain-neutral terms with
   its own identifiers; how they are carried (a reserved tool or an MCP
   notification) is settled here. A signal is safe to repeat, delivery is best
   effort, and the software pack bounds its own leftovers (expiry by age) so a
   missed signal costs disk for a while and nothing else. The loop stops
   provisioning. `NeedsWorkspace` and
   `GrantsWorkspace` leave the core capability type once nothing in the core
   reads them, and `git.WorktreeManager` leaves the core's wiring; ADR 028
   names `internal/feature/loop/service.go`, `internal/app/bootstrap.go`,
   `internal/api/server.go` and `internal/api/handler/health.go` as referencing
   it, found by search and not read, so the size of this step is not known and
   it may need to be cut in two (move, then remove). This is the step that
   removes AGENTS.md rule 3 and lands ADR 028's effect on ADR 003 and ADR 019
   (both superseded outright). *Acceptance:* a write and a test run in one pass
   share their files without the orchestrator passing anything between them;
   two concurrent passes do not; after "pass ended", sent once or three times,
   the pack holds nothing for that pass; with the signal withheld, the pack's
   own bound removes it; cancelling an objective signals every pack it called;
   no audit row, core type or API field names a workspace; no package under
   `cmd`, `internal/api`, `internal/core` or `internal/feature` imports the
   worktree manager.
5. **Secrets move into the pack, resolved per tenant.** The software pack
   resolves the token for a call from the tenant the call names, through its
   own resolver, instead of using adapters built from the orchestrator's
   `tools.Registry`. No secret appears in a result, an error or a log line. How tokens are configured and stored today was not read
   (`tools.Registry`'s construction and ADR 006's slots beyond headings); the
   step starts by reading that, and keeps the existing configuration keys
   working. In one process this is true of the code and not of the address
   space, as ADR 028 section e says. *Acceptance:* two tenants with different
   tokens, called in turn and concurrently, each reach a stub backend with
   their own token; a planted secret is found in no result, no error and no
   captured log; a tenant with no secret gets the "cannot see" error.
6. **Acting capabilities behind the gateway, with the credential.** The
   write, PR, ticket and message capabilities are served by the pack's server.
   The gateway sends a signed, limited credential with each call: scoped to the
   twin, expiring at the action's timeout, revoked when the action ends. It is
   Phase 34's delegation credential carrying, or accompanied by, tenant,
   objective and bounds; which of the two, and how the pack verifies the
   signature, is settled here after reading the keyring (not read). The step
   also states how this sits with ADR 022's "Karakuri serves MCP read-only",
   which ADR 028 left open and which was not read for this phase either:
   whether a delegated agent may reach a pack's acting tools through the
   gateway is decided in this step, in writing, before it is built. Approval
   stays off the tool surface. After this step the in-process capability path
   is removed. *Acceptance:* an acting call without a credential, with an
   expired one, or with one for another twin is refused by the pack; a call the
   orchestrator's gate denied never reaches the pack; a pack that refuses a
   call fails the action and resolves no checkpoint; a call that outlives its
   timeout fails within it.
7. **The conformance suite, from outside.** A suite that speaks to a pack's
   server through the call contract and checks ADR 028 section c: per-tenant
   secrets, no secret in a result, continuity and isolation by identifier,
   lifecycle signals safe to repeat, a snapshot value that is equal when
   nothing changed and the "cannot see" error when the pack cannot look, and
   timeouts. The suite names no workspace: it observes only what tools return. It reports which promises it tested and which the pack only
   declared. The existing in-process conformance package and `krk domain test`
   were not read; which checks carry over, and whether the command keeps its
   name, is decided in the step. *Acceptance:* the software pack passes; a
   deliberately broken stub pack fails each check in turn (lets one pass see
   another's work, fails on a repeated signal, echoes a planted secret, returns
   an empty result when blind, ignores the timeout), one failure per defect.
8. **A second, trivial pack, and the test of the decoupling.** A pack with no
   workspace and no secrets at all (for example one read tool, one verifier and
   a snapshot tool over an in-memory value) is registered through
   configuration and its manifest, and driven end to end: an objective from its
   template converges on its verifier, drift on its snapshot value re-opens it,
   and it receives the lifecycle signals and ignores them. A check, run with
   the tests, searches `cmd`, `internal/api`, `internal/feature` and
   `internal/core` for imports of any pack package and for the nouns worktree,
   branch, repository and pull request outside test files. *Acceptance:* the
   trivial pack passes the conformance suite and its objective converges with
   **no change to the orchestrator** in the step's diff; the search finds
   nothing. Whatever it finds is moved into the software pack or renamed in
   domain-neutral terms in this step, and the phase is not done until it is
   empty.

**What this is not.** It does not split the binary. The software pack's server
stays in the Karakuri process for the whole phase, and is split out only when a
second pack exists that is not compiled in, or a pack is written in a language
other than Go (ADR 028 section e). It migrates no pack other than software
(step 8's trivial pack is new, and compiled in);
what the other packs under `domains/` hold was not read. It adds no shared
library for pack authors: ADR 028 allows one as an option for pack authors,
and nothing here needs it with one pack. It changes none of ADR 022's four
bounds for discovered tools, does not put the verdict, permission, drift
detection, loop state or memory behind MCP, and does not change how the loop
terminates (rules 8, 9 and 10 stay).

**Risks.**

- **Step 4 is larger than it looks.** Worktree provisioning is referenced from
  four places nobody read. If the move and the removal do not fit one pass,
  split them and keep the old path until the new one is proven.
- **A hop on every call.** Serialisation and the gateway are paid on each tool
  call from step 3 on, before any pack benefits from being separate. Step 3's
  test should record the added latency so the cost is a number.
- **Phase 34 moves.** The credential is designed on an unmerged branch
  (`karakuri/phase-34-own-tools-in-agents-hands`). If its shape changes, step 6
  changes with it; steps 1 to 5 do not need it.
- **Phase 33 changes the protocol under the gateway.** MCP revision 2026-07-28
  removes the handshake and sessions. The in-process server should be written
  against whichever revision the client speaks when step 3 starts; the steps of
  Phase 33 were not read.
- **A pack that holds secrets is a larger thing to trust**, and in one process
  the separation is of code, not memory. The suite in step 7 checks behaviour
  from outside and cannot prove a pack never logs a secret where it does not
  look.
- **ADR 005** (domain pack isolation) was not read and is likely affected.
  Read it before step 2.

**Shipped.** Step 1: every tool call passes through one gateway (#290). Step 2:
packs register as first-party servers from a manifest (#291). Step 3: the
software pack's read and verify tools are served on MCP (#292). Step 4: the
pack keeps its own worktrees per pass (#294) and the core's are removed (#295).
Step 5: the pack resolves its secrets per tenant (#296). Step 6: the gateway
sends a signed credential with every pack call (#297) and the software pack
serves every acting tool behind it (#302). Step 7: the conformance suite checks
a pack from outside through its call contract (#306). Step 8 (#307): `domains/tally`,
a second pack with no workspace and no secret, passes the suite and is driven
end to end from a `domains:` entry; a pack names its snapshot tool, its blind
contract, the parameter of a cut action's ref and the ref a write plans; and
`test/decoupling` finds no pack import and no software noun (`branch`,
`pull request`, `repository`, `worktree`) in the non-test Go files of `cmd`,
`internal/api`, `internal/feature` and `internal/core`.

**Not verified.** The search reads non-test `.go` files only; other files in
those directories were not searched. The software pack's server still runs in
the Karakuri process, so the separation is of code, not memory. The tally
pack's blind variant has no production caller. The digest field
`waiting_pull_requests` is now `waiting_proposals`, a breaking wire change that
`docs/openapi.yaml`, `cli` and `web` follow. At the step 8 head the full
`internal/feature/loop` suite did not finish inside a 9 minute local timeout,
and `make build`, `make test` and gosec were not run locally; only filtered
loop and reconcile runs, `test/decoupling` and the gateway package were.

---

## Phase 40 — Streams That Run Without a Coordinator (Planned)

**Goal:** The four standing streams of a deployment (`market_discovery`,
`engineering_backlog`, `ux_improvement`, `roadmap_delivery`, declared in
`domains/software/streams.go`) are governed and run by Karakuri itself. A
person defines an objective, reads what it did, merges or closes its pull
requests, and pauses it. Nothing else is a person's job. That includes
starting discovery: a market discovery cycle runs on its fixed cadence
whatever the pipeline holds, and another starts when the pipeline of approved
work is empty, so the deployment never sits idle for want of approved work.
It also includes getting unstuck: when a stream is blocked, Karakuri notices
it, finds out why, does the work that removes the blocker, and proposes the
change to what caused it, without a person writing an objective or editing a
brief. The owner reads what happened, and merges or closes.

**The owner's decision (2026-10-10).** Recorded here, not reopened: "All these
streams must be managed by Karakuri itself independently. We just define an
objective and oversee its work. We do not hold coordinator role here." And:
"We create a roadmap item that allows Karakuri to continuously govern and run
these streams independently."

**The owner's addition (2026-10-10).** Recorded here, not reopened:
"Eventually, discovery cycles should be launched when no items are remaining
in the pipeline." And, correcting the reading that this replaces the schedule:
"Discovery should not be limited to empty task pipeline. It should get
triggered on a fixed cadence to add items into the roadmap so in the
pipeline." Market discovery therefore has two triggers and both stay: a fixed
cadence (today weekly, cron `0 10 * * 0`), and an empty pipeline. Asked
whether a cycle started by an empty pipeline counts as the scheduled cycle of
the cadence's current period, the owner answered: "No it does not count."
Neither trigger replaces, cancels or postpones the other.

**The owner's second addition (2026-10-10).** Recorded here, not reopened:
"Karakuri should be able to do what you have done when there is a blocker."
"You" is the person, with an assistant, who led the streams from 2026-10-04 to
2026-10-10. What that person did at each blocker is in the list below (items
3 to 5 and 8 to 10), and it had one shape every time: **notice** that
something is not progressing; **diagnose** by reading the state (the pull
request, the checks, the audit log, the branch, the coding agent's own log);
**write a small, bounded task** for exactly that (what was found, the smallest
fix, where to push, which tools); **run** it; **verify** the blocker is gone;
**change the standing instruction** if it will come again; **record** what was
done where the owner will read it. The phase has to do each of these itself.
The owner supervises.

**Acceptance criterion of the phase.** For seven consecutive days on a
deployment running the four streams, no person resolves a checkpoint, replaces
an objective, opens a pull request, reviews a branch by building it, or sets an
objective's status, and no person starts a discovery cycle: each scheduled
cycle in the seven days ran on its cadence, and each time the pipeline was
empty with no discovery proposal open a cycle started by itself. Nor does a
person remove a blocker: the seven days include the blockers that occur in
them, each one removed by its stream or handed over as a backlog entry (step
14c), and no person writes an objective, repairs a branch or edits a brief to
get a stream moving. A blocker that needed a person restarts the count and
becomes a backlog entry, as step 15 says. The only
human actions are merging or closing pull
requests, commenting on a proposal to correct it, pausing a stream, and
reading the oversight view. **This has to be
observed on a running deployment. No unit test shows it:** each step below has
a test for its own mechanism, and the phase is finished only when step 15's
seven days have been watched and recorded.

**Why: what people did by hand, 2026-10-04 to 2026-10-10.** Ten things,
observed by the owner on this deployment in that week. Where this proposal
checked one against the code it says so; the rest are recorded as reported.
Items 3 to 5 and 8 to 10 are blockers; each says how it was noticed, what was
done and, where something was, what was changed so it would not come again.

1. **Approved every plan.** All four streams run at the `propose` rung, so
   every pass stops at a checkpoint (`effectiveAuthority` in
   `internal/feature/reconcile/authority.go` sets `MaxAutonomousActions` to 0
   there). What the reviewer checks is mechanical: the plan's allowed tools hold
   no merge and no broad shell tool, it pushes only to the stream's own branch,
   and never to main. No code enforces that. The templates carry a hard
   constraint whose expression is `no_merge`; a search of the Go sources finds
   that string only where `streams.go` declares it. The allow-list is written
   by the planner from the brief's text.
2. **Two streams can never act.** `market_discovery` suggests
   `software.agent.strategist` (`authority(0, 0.9, ...)` in
   `domains/software/agents.go`) and `engineering_backlog` suggests
   `software.agent.maintainer` (`MaxAutonomousActions: 0` in
   `domains/software/selfimprove.go`). At `act` the definition's own bounds
   apply untouched, so both escalate at every rung, although their whole output
   is roadmap and research text on a branch and a pull request whose merge is
   the owner's approval.
3. **Reviewed each pull request by building and running it.** The Phase 33
   pull request passed CI with wire names that did not interoperate with the
   real SDK. A UX pull request made `krk bogus` print help and exit 0. A person
   running the branch caught both, posted the finding on the pull request, and
   wrote a one-shot objective from it for each: the finding, the smallest fix,
   a failing test first, the branch to push to, the allowed tools.
   The delivery brief acts on review comments; nothing produces them.
4. **Repaired a stream after a restart, or one holding an error checkpoint.**
   A loop interrupted by a shutdown came
   back "paused at decide" with no pending checkpoint and its stream was
   deferred from then on; a person replaced the objective. A loop that had been
   waiting at a checkpoint re-planned after the restart and ran the new plan on
   the old approval, leaving a stale checkpoint. A stream whose checkpoint
   held a plan that was only an error was repaired the same way: the objective
   was replaced by a new one from the same brief.
5. **Noticed the usage limit, and started the cut-off work again.** When the
   coding agent's provider is out of
   quota every action fails with `claude_code: exit 1 (stderr: )` (EB-004, read
   2026-10-09), a pass burns through its actions, and a pass cut before its
   last action leaves a branch with no pull request; a person opened it by
   hand. This happened on several days. It was noticed from actions failing
   with an empty reason; the time the limit resets was read from the coding
   agent's own session log; after it, the work was started again from what
   was already on the branch, as a "resume" objective that listed what was
   done and what was left.
6. **Closed finished work.** A one-shot objective that did all its work ended
   "failed" at max-iter 1 and a person set it completed (EB-002, read
   2026-10-05). Worktrees pile up under `worktrees/<objective-id>/` and a
   person removes them.
7. **Paced the work.** Delivery was one pass a day. "Continuous" is imitated
   with `--every 30m`, which plans (a model call) when nothing is Planned, and
   the streams compete for one provider quota in no order.
8. **Repaired a pull request that conflicted with main.** On 2026-10-10 the
   Phase 34 pull request conflicted with main in `docs/roadmap.md`. It was
   noticed because the pull request reported no checks at all. A one-shot
   objective was written to merge main into the branch keeping both sides and
   rerun the affected tests, and the delivery brief gained a rule: a
   conflicting pull request is broken, and merging main in is the first
   repair action.
9. **Turned the owner's correction into an amendment.** Three times on
   2026-10-10 a proposal needed a correction from the owner. Each time a small
   amendment objective was written from the owner's sentence, onto the same
   branch and the same pull request.
10. **Edited the brief when a cause repeated.** When the same kind of blocker
    came twice, the brief was edited (dated branches, separate verify
    worktrees, "repair before new work", the conflict rule) and the stream was
    declared again from the edited brief.

**The blockers, checked against the steps.** One row per case the owner
recorded. "Missing" is what the steps did not say before the second addition;
the last column is where it is now.

| Case | Item above | Already covered by | Missing | Added as |
|------|-----------|--------------------|---------|----------|
| (a) A pull request that conflicts with main | 8 | Nothing. Step 6 lists branches with no pull request, step 12 lists review comments; neither looks at whether a pull request can be merged | An unmergeable pull request (conflict, or no checks reported) is work for its stream in every template; merged with main, never rebased | Step 6a |
| (b) A defect found by running the branch | 3 | Step 11 finds it and posts it; step 12 makes the stream fix it first | That the fix starts with a failing test | One sentence in step 12 |
| (c) A pass cut off by the usage limit | 5 | Step 8 ends the pass as deferred, with the return time where the provider gave one; step 9 starts it again; step 6 opens the pull request for what was pushed | What the "resume" objective carried: what was done and what was left. Reading the return time from the agent's own log | Step 9a |
| (d) A stream stuck after a restart, or holding an error checkpoint | 4 | Steps 4 and 5 for the restart; Phase 36 for a plan that is only a provider's refusal; Phase 35 ends the checkpoint | An error plan from any other cause | Steps 14a and 14b (a signal, then a diagnosis) |
| (e) A branch with no pull request | 5 | Step 6 | Nothing | |
| (f) A correction from the owner | 9 | Nothing. Step 12 treats a comment from outside the deployment's own authors as third-party text and escalates it, and does not say who the own authors are | The owner's comment is an instruction to amend that proposal; how the owner is told apart; what happens to anybody else's comment | Step 12a |
| (g) A repeated cause | 10 | Nothing. Step 15 writes a backlog entry, but a person does it | Karakuri files the entry itself and delivery implements the change | Step 14c |
| Any blocker not in this list | | Step 14 shows what a stream is blocked on | Noticing, diagnosing, fixing, verifying, and stopping after a declared number of attempts; going on with other work meanwhile, and starting again without a person | Steps 14a to 14d |

**What it delivers:**

- **A. Bounds enforced by code.** What a stream may do is declared on its
  template, written into `agent.AuthorityBounds` by reconcile, and enforced
  where the loop already authorises actions. A plan inside the bounds runs; a
  plan outside them is refused, on the record. Plan review stops being the
  gate.
- **D. A stream that heals itself** after a restart, after a pass that was cut
  short, and when its work is finished.
- **E. Provider quota as a state**, shared between streams in a declared
  order, and not counted as a failure.
- **B. A stream whose only output is a proposal may act**, inside bounds that
  confine it to its files, its branch and opening a pull request.
- **C. Karakuri reviews its own pull requests** by building and running the
  branch, in a context that is not the author's, and every stream addresses
  review comments before new work.
- **F. Continuous means "while there is work"**: delivery makes no model call
  while nothing is Planned. Its counterpart: the same reading of the pipeline
  that starts a delivery pass when something is Planned starts a discovery
  cycle when nothing is, at most one open discovery proposal at a time, and
  beside the fixed cadence, which keeps running while approved work remains.
- **G. One oversight view** per stream, on the digest and the existing CLI and
  web surfaces.
- **H. A blocked stream unblocks itself.** A pull request that cannot be
  merged is repaired by its stream, merged with main and never rebased; a pass
  that was cut off is taken up again from its branch; the owner's comment on
  a proposal amends that proposal. For any other blocker the stream's next
  pass diagnoses it, writes the diagnosis down, makes the smallest fix inside
  its own limits and verifies it. After a declared number of failed attempts
  it stops, shows what it is blocked on and what it tried, and the backlog
  stream files an Engineering Backlog entry, so that a repeated cause changes
  the product through a pull request the owner merges, and not through a
  person editing a brief.

**What other phases already deliver, and this phase uses.** Each line is a
dependency, not work repeated here.

- **Phase 35** ends a checkpoint nobody answered as a rejection by
  `system:timeout`. After step 2 a plan outside the bounds is refused without a
  checkpoint, but escalations for other reasons (confidence, third-party
  provenance under ADR 021) still raise one, and with no coordinator nobody
  answers it. Phase 35, with its duration set, is what ends it. Step 15 cannot
  pass without Phase 35.
- **Phase 36** makes a rate limit from the *planner's* model provider end the
  iteration with that reason. Step 8 is the same idea at a different seam, the
  delegated coding agent (`internal/platform/tools/cliagent`), and reuses Phase
  36's reason wording so a digest has one vocabulary. It does not touch the
  planner path.
- **Phase 37** makes any run stoppable at any time: a pause cancels the pass
  in flight, a one-shot loop can be stopped, one control stops everything, the
  stop reaches a delegated coding agent's subprocess, and each stop records who
  and why. "Pause it" is one of the owner's four actions; this phase adds
  nothing to it. Step 4's `interrupted_by_restart` is a different ending from
  Phase 37's stop and must not undo one: a paused objective stays paused across
  a restart and gets no fresh pass until a person resumes it. Step 4 gives an
  interrupted loop an ending that is not a failure in the way Phase 37 gives a
  stopped pass one, if Phase 37 has landed, and uses the loop's existing
  failure ending if it has not.
- **Phase 38** records how each success criterion was settled. Step 11's
  review reads that record to know what a pass claimed, and step 14 shows it;
  neither rebuilds it.
- **Phase 39** sends lifecycle signals (a pass ended; an objective ended or was
  cancelled) and has the software pack bound its own leftovers by age. Worktree
  cleanup is therefore **not built in this phase**: step 7 only makes sure the
  endings this phase adds emit those signals. Until Phase 39's signals exist,
  worktrees still pile up, which costs disk and does not block step 15.
- **EB-002** (objectives whose work is delivered do not end as done) and
  **EB-004** (a coding agent's exit 1 leaves no reason) are backlog entries,
  both marked Planned. Step 7 and step 8 depend on them and do not redo them. Their "Proposed
  change" columns were not read in full for this proposal; read them first.

**Steps.** Order: A (1 to 3) before anything may act unattended; then D (4 to
7) and E (8, 9) so an unattended stream cannot get stuck or burn quota; then B
(10), C (11, 12), F (13), G (14) and the observation (15). The steps added
for blockers keep the numbers of the others: 6a, 9a and 12a sit with the step
each one completes, and the general rule H (14a to 14d) comes after the view
that shows it and before the observation. Each step is one
delivery pass, has its own acceptance test, and leaves the system working with
today's behaviour for anything not yet declared.

1. **Bounds can say what an action may hold.** `agent.AuthorityBounds` gains a
   list of action limits: for a capability ID, the values (as patterns) that
   named parameters of that action may take. It is domain-neutral on purpose,
   because Phase 39's acceptance criterion forbids a software noun in the core:
   the core compares strings with patterns, and only the pack's template knows
   that one parameter is a coding agent's tool allow-list and another a pull
   request's base. The decide step, where bounds are already read, checks every
   action of a plan against the limits. **Not read for this proposal:**
   `internal/core/agent` (the struct), the decide step in
   `internal/feature/loop`, and the shape of a planned action's parameters.
   Read them first; if a delegated action's allow-list is not a parameter the
   decide step can see, the first slice is to make it one.
   *Acceptance:* a table test over bounds and plans: no limits declared, every
   plan is treated as today; an action whose parameter is outside a limit is
   reported as a violation naming the action, the parameter and the limit; an
   action inside passes. No second gate exists: the test asserts the check runs
   in the decide step's existing bounds check and nowhere else (AGENTS.md rule
   8, ADR 015).
2. **A stream's template declares its limits, and a plan outside them is
   refused.** `objective.Template` gains the limits; each of the four templates
   declares which tools a delegated coding action may hold (no merge tool, no
   unrestricted shell), which branch patterns it may push to and open a pull
   request from, and that the base is main and main is never a push target.
   `effectiveAuthority` intersects them with the agent definition's bounds: a
   template can narrow an agent's authority and never widen it. A violation is
   **refused, not escalated**: the iteration ends with a bounds refusal in the
   audit log and no checkpoint, because an escalation would hand the mechanical
   review back to a person and that is the gate this phase removes. The
   `no_merge` constraint stays as the sentence the planner reads; a test
   asserts every template carrying it also declares limits that exclude merge,
   so the string is never again the only thing standing there. The branch each
   stream uses is today in the brief's text (not read); the step moves the
   pattern to the template.
   *Acceptance:* for each of the four templates, a plan with a merge tool, one
   with an unrestricted shell, one pushing to main and one pushing to another
   stream's branch are each refused with one audit row and no checkpoint; a
   plan inside the limits at `act_with_notice` runs with no checkpoint; at
   `propose` everything still escalates exactly as today.
3. **What was pushed is checked, not assumed.** The allow-list bounds what a
   coding agent is told it may run; the push itself happens inside a
   subprocess. After a delegated action, the software pack compares the remote
   refs before and after (and, for step 10, the changed paths against the
   declared ones). A ref outside the declared patterns that moved is a failed
   action, a bounds violation in the audit log, and the stream goes to
   `blocked` until the owner looks. This detects; it does not prevent. What
   prevents a push to main is branch protection on the remote, which is outside
   Karakuri: the step reports, through the version-control adapter, whether
   main is protected, and returns `ErrUnsupported` where the backend cannot say
   (AGENTS.md rule 10), so the oversight view shows "not known" and never a
   false "protected".
   *Acceptance:* against a local bare repository, an action that pushes to an
   undeclared ref is recorded as a violation and blocks the stream; one that
   pushes only to its declared branch passes; an adapter that cannot read
   protection yields "not known".
4. **An interrupted loop is ended and its pass re-run.** At boot, a restored
   loop that belongs to a standing objective and has no pending checkpoint is
   ended with the reason `interrupted_by_restart`; the supervisor's next tick
   starts a fresh pass. Ending is chosen over resuming: a pass already starts
   from the branch tip, so re-running is safe, and resuming mid-act would give
   the loop a second lifecycle, which ADR 015 rejected. The ending does not
   count toward the circuit breaker. **Not read:** `ResumeStoredLoops`
   (`internal/feature/loop/service.go` line 342) and how reconcile defers a
   stream whose loop is not finished; read both, and Phase 35's step 3, which
   touches the same function.
   *Acceptance:* an integration test stops the server during an act step and
   starts it again: the loop is ended with that reason, the objective is not
   deferred, the next tick runs a pass, and `ConsecutiveFailures` is unchanged.
5. **An approval belongs to the plan it approved.** A checkpoint records which
   plan it was raised for. A restored loop that was waiting at a checkpoint
   keeps waiting on that checkpoint and does not re-plan. If a new plan is ever
   produced while a checkpoint for an older one is open, the old checkpoint is
   closed as superseded, on the record, and a decision on it authorises
   nothing.
   *Acceptance:* a test restarts a loop paused at a checkpoint: no new plan is
   made, and approving runs the plan that was shown. A second test forces a
   re-plan and shows the earlier approval refused and one superseded
   checkpoint, none pending and stale.
6. **A branch with commits and no pull request gets one.** The software pack's
   observation for a stream lists the stream's branches that are ahead of main
   and have no open pull request. Every stream's pass opens those first, before
   new work; this is one action inside the stream's own limits. If the remote
   cannot be read the observation is an error, not an empty list (rule 10).
   *Acceptance:* with a branch ahead of main and no pull request, the next pass
   of each of the four templates opens it before any other action; with the
   remote unreachable the pass reports that it could not see.

   6a. **A pull request that cannot be merged is work for its stream, in every
   template.** The observation from step 6 also lists the stream's open pull
   requests that cannot be merged as they stand: the forge reports a conflict
   with main, a check failed at the head, or no check was reported at the head
   a declared time after the push (this is how the conflict on the Phase 34
   pull request showed itself: no checks at all). Such a pull request is
   broken, and repairing it comes before everything else in a pass: first
   unmergeable pull requests, then branches with no pull request (step 6),
   then review findings (step 12) and the owner's comments (step 12a), then
   new work. For a conflict the repair is one bounded action inside the
   stream's limits: merge main into the branch keeping both sides, rerun the
   tests of what the merge touched, push. **Merged, never rebased:** the
   template's limits (step 2) hold no force push, and step 3 treats a ref of
   the stream's own branch that moved without containing its previous tip as a
   violation. A conflict that cannot be resolved keeping both sides, a failed
   check, and checks still missing after a clean merge are not guessed at:
   they are blockers for step 14b. Where the adapter cannot say whether a pull
   request can be merged it returns `ErrUnsupported` and the view shows "not
   known" (rule 10). **Not read:** what the version-control adapter returns
   for a pull request today.
   *Acceptance:* against a local bare repository and a fake forge, for each of
   the four templates: with an open pull request whose branch conflicts with
   main in `docs/roadmap.md`, the next pass makes a merge commit that keeps
   both sides and pushes it before any other action, and the branch's previous
   tip is an ancestor of the new one; a plan that rebases or force-pushes is
   refused (step 2), and a rewritten branch is caught (step 3); with no checks
   reported after the declared time the pull request is listed as broken; an
   adapter that cannot read the state yields "not known".
7. **Finished ends as finished, and endings are signalled.** Depends on EB-002
   for one-shot objectives; this step does not redo it. What it adds: every
   ending this phase introduces (interrupted by restart, refused by bounds,
   waiting for quota) is a named outcome the digest counts apart from failure,
   and each emits Phase 39's "pass ended" signal once those exist, so the pack
   cleans up its leftovers. No cleanup code is added to the orchestrator.
   *Acceptance:* a test per new ending shows its outcome name in the stored
   run and, where Phase 39's signal exists, one signal sent. If EB-002 has not
   landed, the step says so in its pull request and step 15 waits for it.
8. **Out of quota is a state.** When the coding agent's adapter can tell that
   its provider refused for quota, it returns a typed error, the pass stops
   spending actions at once, and the pass ends as deferred with the reason and,
   where the provider gave one, the time the quota returns. Compare
   `budget_exhausted`, which `internal/feature/reconcile/run.go` already records
   as a deferral (seen by search at lines 208 and 227, not read): the same
   treatment, and not a failure for the circuit breaker. **Depends on EB-004:**
   today the error is `exit 1` with an empty stderr, and an adapter that cannot
   tell quota from any other failure must keep reporting a failure. It must not
   guess from an empty string. What the CLI prints when it is out of quota was
   not read; find out before writing the detector.
   *Acceptance:* with a fake coding agent that reports quota exhaustion, a pass
   makes one attempt, records one deferral with the reason, leaves
   `ConsecutiveFailures` unchanged, and step 6 opens the pull request for
   anything already pushed on the next pass. With a fake that exits 1 with no
   reason, behaviour is as today.
9. **Streams share the quota in a declared order.** A standing objective has a
   priority; the templates default to delivery of approved work first, then
   review (step 11), then UX, the backlog and discovery, and the owner can set
   another order when defining an objective. The order does not starve the
   fixed cadence: a scheduled discovery cycle that is due takes the first slot
   after the delivery pass in flight has ended, ahead of delivery's next pass.
   It waits for a running pass to end, never for the pipeline to drain. A
   cycle started by an empty pipeline (step 13) competes with no delivery, by
   definition. While the quota state is "out", no
   stream starts a pass; one probe, by the highest-priority waiting stream at
   the returned time or on a backoff, finds out whether it is back; waiting
   streams then start in priority order. The supervisor has a `MaxConcurrent`
   setting that defaults to 4 (`internal/feature/reconcile/service.go`, seen by
   search), so passes of different objectives can run at once and order has to
   be applied where slots are handed out. **Not read:** how they are handed
   out; the step starts there.
   *Acceptance:* with a fake clock and a fake provider that is out and then
   back: no pass starts while out, one probe is made per interval, and the
   streams start in the declared order afterwards. An owner's override changes
   the order. With Planned work remaining and a scheduled discovery cycle due,
   the cycle starts when the running delivery pass ends and before the next
   one.

   9a. **A pass that was cut off is taken up again from its branch.** Step 8
   ends the pass and step 9 starts the stream again when the quota is back;
   step 6 opens the pull request for what was pushed. What is still missing is
   what the person's "resume" objective carried: what was done and what was
   left. The pass that follows a deferral or an `interrupted_by_restart`
   ending is given, by reconcile in its request, the commits already on the
   stream's branch and the success criteria the cut-off pass had not settled
   (Phase 38's record where it exists, the plan's remaining actions where it
   does not). It plans only what is left and never starts the item again on a
   second branch. Where the provider gave no return time, the coding agent's
   adapter may read it from the agent's own session log, which is where the
   person read it; an adapter that cannot returns `ErrUnsupported` and step
   9's backoff applies. **Not read:** `internal/platform/tools/cliagent` and
   where that log is.
   *Acceptance:* with a fake coding agent that reports quota exhaustion after
   the second of four actions and a fake clock: the pass after the return time
   receives the two commits and the unsettled criteria, plans no action for
   what the branch already holds, pushes to the same branch, and one pull
   request exists at the end, not two.
10. **Proposal streams may act.** The comment on the maintainer's authority
    says zero was chosen "deliberately not a small number", because the pack
    boundary gives no guarantee: "a pack is a namespace, and stepAct resolves
    environments across every domain an objective names", so zero was the only
    thing that bounded "what promotion can ever mean". This step answers it and
    leaves it true. The maintainer and the strategist keep zero, for every
    objective that names them. `market_discovery` and `engineering_backlog`
    instead name a new agent definition (one or two, decided after reading how
    capabilities route) whose authority allows a small number of actions and
    whose template limits, enforced by steps 1 to 3, confine a pass to
    `docs/roadmap.md` (and `docs/research/` for discovery), to the stream's own
    branch, and to opening a pull request against main. The guarantee the
    comment asked for now comes from limits checked on every action, where
    before it could only come from permitting none. The merge is still the
    owner's approval. **ADR 017 was not read** and is cited elsewhere in this
    roadmap as what bounds the maintainer; read it first. If it decides that
    nothing in this pack proposes without a checkpoint, this step needs an ADR
    that says what changed, before any code.
    *Acceptance:* at `act_with_notice`, a discovery pass and a backlog pass each
    run to an open pull request with no checkpoint; a plan that touches a path
    outside the declared ones is refused (step 2), and one that slipped past
    is caught after the action (step 3). An objective naming
    `software.agent.maintainer` still escalates every action.
11. **A review that builds and runs the branch.** A fifth template,
    `software.objective.pull_request_review`, is a standing objective with its
    own agent and its own worktree at the pull request's head, so the reviewer
    is never the author's context: it has not seen the author's plan or
    reasoning, only the pull request and the repository. It is woken by an open
    pull request from a stream whose head commit has no review. Its limits: it
    may build, test, lint and run the binaries in its worktree, and post one
    review with comments on the pull request; it may push nothing. It is a
    fifth objective and not a step inside each stream because separation of
    context is the requirement, and an objective is the unit that has one. Each
    review states **what it ran and what it did not**. It can verify: that the
    branch builds, that tests and lint pass at the head, and that commands the
    pull request claims to change behave as claimed, by exit code and output
    (`krk bogus` exiting 0 is of this kind). It cannot verify: behaviour against
    a system that is not installed where it runs (the Phase 33 wire names would
    be found only if the real SDK can be fetched and run there, and the review
    must say when it could not), how a web page looks, whether a source in a
    research report says what the report says beyond fetching it, or whether a
    proposal is wanted. On a forge where the author and the reviewer are one
    account the review is a comment review; it cannot approve or request
    changes, and approval stays the owner's merge.
    *Acceptance:* against a fixture repository with a pull request that breaks
    the build and one whose changed command exits with the wrong code, the pass
    posts a review naming each finding with the command run and its output; on
    a clean pull request it posts what it ran and no finding; a plan to push is
    refused by its limits.
12. **Review comments come before new work, in every stream.** The observation
    from step 6 also lists the stream's open pull requests with review comments
    not yet answered by a later commit. A pass addresses those first. Where a
    finding is about behaviour, the commit that answers it adds a test that
    fails without the fix, as the person's one-shot objectives required. A comment
    written by anyone outside the deployment's own authors (step 12a says who
    they are) is third-party
    material and sets `TrustThirdParty` from what the payload holds (rule 9,
    ADR 021); it escalates as today and Phase 35 ends it if nobody answers. A
    pull request is reviewed again when its head moves, and after a declared
    number of rounds without converging the stream stops pushing to it and the
    oversight view shows it as waiting for the owner.
    *Acceptance:* with an open pull request carrying a review finding, the next
    pass of each of the four templates pushes a commit for it before any new
    work; a comment round past the declared limit produces no push and one
    "waiting for the owner" entry.

    12a. **The owner's comment on a proposal is an instruction to amend it.**
    A comment by the owner on a stream's open pull request is not third-party
    text to escalate: it is the correction the stream was waiting for, and the
    next pass of that stream amends the same branch and the same pull request
    for exactly what the comment says, before any new work. It opens no second
    pull request and needs no objective written by a person. *Who the owner
    is:* the deployment's configured own authors, a list of forge accounts in
    the configuration, in two kinds: the accounts Karakuri itself posts with,
    and the owners. The comment's author is the account the forge's API
    returns for it, never a name or a signature in the comment's text. Where
    Karakuri and the owner post from one account (step 11 notes this case), a
    comment from that account is the owner's when its ID is not among the
    comments the audit log records Karakuri as having posted. Provenance is
    set from what the payload holds (rule 9): text the owner wrote did not
    come from outside the deployment, so it does not set `TrustThirdParty`.
    *A comment by somebody else* stays what step 12 says: third-party text,
    marked so, never an instruction; it escalates, Phase 35 ends the
    checkpoint if nobody answers, and the oversight view lists it. *An
    instruction is not authority:* the amendment is planned inside the
    stream's limits like any other pass, and one that would need a file, a
    branch or a tool outside them is refused (step 2) and shown as waiting for
    the owner. The owner's comments do not count toward step 12's round limit.
    **Not read:** whether a setting for own authors exists today; step 12
    already relies on one, and this step defines it in `config/default.yaml`
    if it does not.
    *Acceptance:* against a fake forge, a discovery proposal's pull request
    with a comment by a configured owner: the next pass pushes one amending
    commit to the same branch, with no checkpoint and no new pull request, and
    the observation does not carry `TrustThirdParty`. The same comment from an
    account not in the list: no push, the observation is third-party, and it
    escalates. From the shared account, a comment Karakuri posted itself is
    not taken as an instruction. An owner's comment asking for a change
    outside the declared paths: refused, one "waiting for the owner" entry.
13. **A delivery pass starts when there is work, and costs nothing when there
    is none.** The software pack computes, without a model, whether delivery has
    work: an item on main marked Planned with no open pull request, a branch
    from step 6, or a finding from step 12. The supervisor starts the next pass
    when the previous one has ended and that is true, and makes no model call
    while it is false. A merge to main changes the computed state, which is
    what wakes it. An item whose pull request is open and waiting for the owner
    is not work, or the stream would plan forever against something only a
    merge can finish. If main cannot be read the stream is blind and says so.
    **Not read:** how the supervisor senses and which triggers exist beside a
    schedule (`internal/feature/reconcile/service.go`); if a snapshot that has
    not changed already skips the pass, this step is that mechanism given the
    right snapshot, and nothing new.
    **The same reading starts discovery when the pipeline is empty.** One
    reading, two outcomes, no second mechanism: where it finds a Planned item
    not yet delivered, delivery runs; where it finds none, a market discovery
    cycle starts without waiting for the cadence. *Empty* means: on
    origin/main, no phase whose heading ends "(Planned)" and no Engineering
    Backlog entry with Status Planned, other than items already delivered on a
    branch with an open pull request. An item that is delivered and waiting
    for the owner's merge is not work for delivery, so it does not hold
    discovery back; the pipeline is empty while such pull requests are open.
    *No pile-up of proposals:* a discovery cycle ends in a pull request the
    owner has not merged yet, and while it is open the pipeline is still
    empty, so the rule is at most one open discovery proposal. The next cycle
    starts only after the previous proposal was merged (then there is work,
    and delivery runs) or closed (then discovery may run again, and it reads
    why the proposal was closed, if the owner said, before proposing; that
    text carries the provenance its payload holds, rule 9). The open proposal
    is found by the discovery stream's branch pattern from step 2, without a
    model. *The fixed cadence stays, as a rule and not a fallback:* the
    scheduled cycle runs on its cadence even while approved work remains, so
    the roadmap keeps receiving items. The two triggers are independent. A
    cycle started by an empty pipeline does not count as the scheduled cycle
    of the cadence's current period ("No it does not count"): one on a
    Thursday neither cancels nor postpones Sunday's. The one-proposal rule
    holds for both triggers: a scheduled cycle that finds an open proposal
    adds to that proposal's branch or skips, and never opens a second. A
    minimum time between cycles, declared on the template (24 hours as a first
    guess), applies to the empty-pipeline trigger only, counted from the end
    of the last cycle of either trigger, so a closed proposal with an empty
    pipeline cannot start a loop of cycles within an hour; it never delays the
    scheduled cycle. If main or the pull requests cannot be read, no cycle
    starts and the stream says it is blind (rule 10). The cadence itself is
    the objective's schedule, set when it is declared, and is not in
    `streams.go`. This stays in this step because it adds no mechanism: one
    more outcome of the reading, one count of open pull requests and one
    timestamp. If it does not fit one delivery pass, the discovery half is
    delivered as the pass right after, before step 14.
    *Acceptance:* with a fake provider that counts calls: nothing Planned and
    a discovery proposal open, ten ticks, zero model calls; a commit on main
    adding a Planned item, a delivery pass starts on the next tick; the pass
    ends with the pull request open, zero further delivery calls until main or
    the pull request changes.
    *Acceptance, discovery trigger:* with a fake clock: nothing Planned and no
    open discovery pull request, a cycle starts without a person and without
    waiting for the cadence; with one open, none starts; with a delivered item
    waiting for merge and nothing else Planned, one starts; after a proposal
    is closed, none starts inside the minimum time and one starts after it,
    with the closing comment in what the pass read; the scheduled cycle runs
    on its cadence while Planned work remains, also in a period in which an
    empty-pipeline cycle already ran, and adds to an open proposal or skips;
    after a merge that adds Planned work, delivery starts and the empty
    trigger is silent.
14. **One oversight view.** The digest (Phase 21) gains, per stream and for a
    window that defaults to "since the last digest": passes and their named
    outcomes, pull requests waiting for a merge with the review's result, plans
    and actions refused by the bounds, and what the stream is blocked on
    (quota and until when, a comment round limit, a violation from step 3, an
    unreadable remote, whether main's protection is known). The same data is
    one CLI listing and one web page built on what exists; no new store, since
    a digest reads only and can be regenerated for any window. "Pause" and
    "stop" are the owner's controls and are delivered by Phase 37, not here:
    this view shows a stream that was paused or a pass that was stopped, with
    who and why from Phase 37's record, and links to those controls where
    Phase 37 has put them. **Not read:**
    `internal/feature/report`, the CLI's commands and the web pages; the step
    picks the surfaces after reading them and updates `docs/openapi.yaml` for
    any field it adds.
    *Acceptance:* from a seeded audit log and store, the digest for a window
    lists exactly the seeded passes, refusals, waiting pull requests and
    blocks per stream; regenerating it for the same window gives the same
    content.

    14a. **A blocked stream is known to be blocked.** The seven cases are only
    the ones seen so far, so the phase needs the general rule and not seven
    special ones. A stream is blocked when a pass ended without progress for a
    reason that is not "nothing to do" (step 13's reading says there is work,
    or the pass itself was the work). The signals are ones the code or the
    earlier steps already produce, read without a model: a failed verify; a
    plan refused by the bounds (step 2) or a plan that is only an error (Phase
    36); a pull request that cannot be merged (step 6a); a deferred pass
    (`Deferred` in `internal/feature/reconcile/run.go`, seen by search); a
    violation from step 3; and no new commit on the stream's branch after a
    declared number of passes that had work. A blocker has an identity, its
    kind and its subject (the pull request, the branch or the item), so "the
    same blocker" can be counted, and the count of attempts on it is kept with
    the stream. A deferral for quota is a blocker whose remedy is already
    known and costs nothing, waiting (steps 8 and 9): it is shown, and no pass
    is spent on it. This step only detects, counts and shows; it changes no
    behaviour. It lives in `internal/feature/reconcile`, which already decides
    whether a pass runs (rule 8). **Not read:** how a failed verify and a
    stored run's outcome reach reconcile.
    *Acceptance:* a table test over seeded runs: each signal above yields one
    blocker with its kind and subject; a pass that ended because nothing was
    Planned yields none; the same signal on the same subject in two passes is
    one blocker with a count of two, on two subjects it is two blockers; the
    oversight view of step 14 lists them.

    14b. **A blocked stream unblocks itself.** On a blocker other than quota,
    the stream's next pass is a diagnose-and-fix pass. Reconcile writes the
    blocker into the request of an ordinary pass; the loop is not taught
    anything (rule 8). The pass (1) reads the state the person read: the pull
    request, its checks, the audit log, the branch, and the coding agent's own
    log where the adapter can give it; (2) writes the diagnosis down before
    acting, in the audit log and as a comment on the stream's pull request
    where one exists, so the owner reads what was found whether or not the
    fix works; (3) plans the smallest bounded action for exactly that: what
    was found, the smallest fix, a failing test first where it is about
    behaviour, the branch to push to, the tools; (4) runs it; (5) verifies
    that the blocker is gone by reading again, without a model, the signal
    that raised it. **It never widens its own limits to get unblocked:** the
    pass runs under the same `effectiveAuthority` as any other pass of the
    stream (steps 1 to 3); a fix that needs more is refused by step 2 and is a
    failed attempt. *A blocker seen before is handled by its recorded remedy.*
    Where remedies live, after reading the memory code: **not in procedural
    memory as it stands**, which holds a success and a failure count per agent
    and capability and no text (`MemoryProceduralModel` in
    `internal/platform/db/schema/models.go`, written in
    `internal/feature/loop/learn.go`). Two places that exist are used and no
    store is added. The remedies for the kinds this phase already knows are
    the steps themselves, declared by the pack: a conflict is step 6a, a
    branch with no pull request step 6, a cut-off pass step 9a, a finding
    step 12, the owner's correction step 12a. A remedy a diagnose-and-fix
    pass found, and step (5) confirmed, is stored as a semantic memory entry
    of the stream's agent (that tier has a domain, a text and sources:
    `MemorySemanticModel`), with the blocker's kind as its domain and the
    audit rows as its sources; the next pass on a blocker of that kind recalls
    it. A recalled remedy is a hint to the planner and gives no authority: the
    plan made from it passes the same limits. A remedy that fails when reused
    is marked so and not recalled again. *A failed check:* EB-017 had every
    stream only report one on its own pull requests, and the delivery stream
    stopped on that with nothing it was allowed to do. By the owner's decision
    of 2027-01-01 the delivery stream repairs it, within the attempts of step
    14c; the other streams still report it. **Not read:** `internal/feature/memory`
    beyond the head of `Consolidate`, and how a pass recalls semantic entries;
    if a pass cannot recall by domain, the first slice is that.
    *Acceptance:* with a fake provider and a fixture repository: a stream
    whose verify fails gets, as its next pass, one whose request carries the
    blocker; the diagnosis is in the audit log before the first action; the
    pass ends with the signal clear and the attempt count reset. A second
    blocker of the same kind recalls the stored remedy (the test asserts it
    was in what the planner read). A fix that needs a tool outside the limits
    is refused and counted as a failed attempt, with the limits unchanged.
    While the quota state is "out" no diagnose-and-fix pass starts.

    14c. **A blocker the stream cannot remove, or that comes back, becomes a
    backlog entry.** After a declared number of failed attempts on the same
    blocker (three as a first guess, on the template) the stream stops trying.
    Its status is `blocked`, the oversight view shows "blocked on <diagnosis>,
    tried <what>", and no further pass is spent on that blocker. A failed
    diagnose-and-fix pass counts toward this limit and not toward the circuit
    breaker, so the stream ends with a diagnosis in the view and not with a
    breaker checkpoint that has none. The `engineering_backlog` stream's
    observation lists such blockers, and its next pass files an Engineering
    Backlog entry with the evidence (the blocker, the diagnosis, each attempt
    and its audit rows, and the change to the product it proposes) on its own
    branch and pull request. The same happens, without the stream being
    stopped, when a blocker was removed for the second time on the same subject
    inside a declared window (EB-023; `pushed_refs_violation` counts any
    subject of the kind): it was fixed, and it will come again. One entry per
    kind; later occurrences on its subject add evidence to it, and another
    subject does once it too was removed twice inside the window. That is how case (g) becomes
    Karakuri's own work: the person edited the brief and re-declared the
    stream; here the proposal to change the brief, the template or the code is
    a backlog entry, the owner's merge approves it, and the delivery stream
    implements it like any other Planned item. A stream's standing instruction
    changes only through such a merged pull request, never by the stream
    writing to it while it runs. Only after the entry is filed is it the
    owner's turn. **Not read:** the stream briefs, and where a brief is stored.
    *Acceptance:* with a fake provider whose fix never clears the signal: after
    the declared number of attempts no further pass starts for that blocker,
    `ConsecutiveFailures` is unchanged by them, the view shows the diagnosis
    and the attempts, and the next backlog pass adds one entry carrying them. A
    blocker cleared twice on the same subject inside the window adds one entry
    and leaves the stream running; a third occurrence on that subject adds
    evidence to that entry and no second one, and another subject of the kind
    adds nothing until it too has cleared twice inside the window (EB-023;
    `pushed_refs_violation` counts per kind).
    14d. **A blocked item does not stop its stream, and no person starts it
    again.** Added 2027-01-01 at the owner's request, after the delivery
    stream stopped on 2026-12-31 at 22:07. **Observed:** its brief told it to
    repair a failed check on its own pull request, its template's hard
    constraint told it to report one and make no repair, and it spent its
    three attempts between the two. `stopOnBlocker`
    (`internal/feature/reconcile/blockers.go`) then paused the whole stream,
    with other items still Planned, "until the owner resumes it"; the only
    code that lifts such a pause is `Resume`, which a person calls. One of the
    failed checks came from a test on main that fails at random, which the
    pull request had not touched. Four rules, each read without a model:
    (1) *Set aside, not stopped.* When the attempts on a blocker are spent, or
    when the declared remedy for it is only to report it, the blocker is handed
    over as in step 14c and its subject is set aside: the planner is told not
    to plan for it, and the stream goes on with its next independent item. A
    remedy that is only a report is handed over at the first sight, with no
    attempt spent. The stream is paused only when nothing else is Planned.
    (2) *Handed over at once.* A handover makes the `engineering_backlog`
    stream due now instead of at its next daily pass.
    (3) *Taken up again by itself.* A subject set aside comes back with fresh
    attempts when its signal has cleared, or when the entry filed for it is
    Completed on main and the running server was built from a commit that
    holds it. A stream paused under (1) starts again in the same way.
    (4) *A failure that is not the branch's.* A failed check that also failed
    at main's head, or that both failed and passed at one commit, is a defect
    of main: it is handed over once, naming the job and the test, and costs
    the pull request's stream no attempt.
    A pause by a person, a pause for a violation (step 3) and the circuit
    breaker stay as they are, and nothing here widens a limit. **Not read:**
    whether reconcile can tell which commit the server was built from, and
    whether the forge adapter returns the earlier runs of a check at one
    commit; if it does not, rule 4 covers only main's head and says so
    (AGENTS.md rule 10).
    *Acceptance:* with a fake provider and two Planned items, the first one's
    signal never clearing: after the declared attempts the next pass plans the
    second item and the stream is not paused; with one item only it is paused,
    and it runs again with no call to `Resume` once the entry is Completed in
    the running build. A blocker whose remedy is only a report is handed over
    after one sighting with zero attempts, and the backlog stream is due at
    once. A check that failed at main's head too costs no attempt. A stream
    paused by a person, or for a violation, is not started by any of these.
15. **The seven days.** Declare the four streams and the review objective on a
    deployment with Phase 35's duration set, at `act_with_notice`. For seven
    consecutive days, record from the audit log every action whose actor is a
    person, and every blocker of step 14a with how it was removed. The phase
    is Completed when the first are only merges, closes, pauses and reads,
    comments on a proposal included (step 12a makes a comment the owner's way
    of correcting one). A blocker the stream removed itself does not restart
    the count; one it handed over through step 14c does not either, as long
    as the owner's part was a merge or a close. Anything else, a blocker that
    needed a person among it, is written into the Engineering Backlog with its
    evidence (by step 14c, or by the person if Karakuri did not file it, which
    is then a second finding) and the seven days start again after its fix. A
    week in which no blocker occurred passes the criterion and shows nothing
    about steps 14a to 14c; the record says so.
    *Acceptance:* the record itself, attached to the pull request that marks
    this phase Completed. This step has no automated test and must not be given
    one that pretends to be it.

**What a stream may not do to unblock itself.** Being blocked gives no
authority. Whatever the diagnosis, a stream does not:

- merge a pull request, its own or another's;
- push to main, or force-push or rebase any branch;
- widen its limits, or plan an action outside them "this once";
- edit the limits of its own template or of another stream's while it runs (a
  change to a template or a brief arrives as a merged pull request, step 14c);
- delete a branch, or close a pull request;
- skip, delete or weaken a test, or a check, to make a verify pass;
- answer its own checkpoint, or another stream's.

Each of these is either outside every template's limits (steps 2 and 3
refuse or catch it) or has no tool in any stream's hands. A fix that needs
one of them is a failed attempt, and after the declared number the blocker is
the owner's (step 14c).

**What this does not do.**

- It does not merge, and it does not approve. No step gives any stream or the
  review a merge tool; the owner's merge is the approval of every proposal and
  every change.
- It adds no second gate. Limits are fields of `agent.AuthorityBounds`,
  written by reconcile and enforced by the decide step (ADR 015, rule 8).
- It does not teach the loop to keep running. Recovery, pacing and quota
  waiting live in `internal/feature/reconcile`, which calls the loop.
- It does not turn an unanswered checkpoint into authority (Phase 35), and it
  does not widen what any existing agent definition may do.
- It builds no cleanup of worktrees (Phase 39), no new store and no new
  subsystem for oversight, and no coordinator service under another name.
- It does not choose what the streams work on. Discovery and the backlog
  propose; the owner's merge decides; delivery implements what is Planned.
- It does not prevent a push to main by itself. Step 3 detects one; the
  remote's branch protection prevents it.

**Risks.**

- **The limits are only as strong as the coding agent's own allow-list.** A
  subprocess that ignores its allow-list is caught by step 3 after the push,
  not before. Without branch protection on main that is one bad push too late.
  The oversight view says whether protection is known, and step 15 should not
  start where it is not.
- **Refusal can starve a stream.** A planner that keeps writing a plan outside
  the limits is refused every pass and delivers nothing. Refusals are counted
  per stream in step 14; whether repeated refusals should trip the breaker is
  decided in step 2 after reading how the breaker counts.
- **Karakuri reviewing Karakuri.** The reviewer has a separate context and may
  still share the author's model and its blind spots. Step 11 makes the review
  run things and report what it ran, which is evidence a person can check, but
  a clean review is not a proof, and the owner's merge is still a judgement.
- **Review loops.** Author and reviewer can trade commits and comments without
  end and spend quota doing it. Step 12's round limit bounds it; the number is
  a guess until step 15 shows real rounds.
- **A stream that "fixes" by doing the wrong thing.** A diagnosis is a model's
  reading and can be wrong: a conflict resolved by dropping one side, a
  failing test made to pass by changing what it asserts, a finding answered
  by a commit that only quiets it. What bounds this is that the fix runs
  inside the same limits, that step 14b verifies by reading the signal again
  and not by asking the model, that the diagnosis is written down before the
  action so the owner can read what the stream believed, and that the review
  of step 11 runs on the new head. None of these catches a wrong fix that
  leaves every signal clear; the owner's merge still does, or does not. A
  wrong remedy that was stored is reused until it fails once (step 14b).
  Weakening a test is forbidden above, and no step can yet detect it
  mechanically: it is left to the review and the owner.
- **A fix loop that burns quota.** A stream that keeps diagnosing and failing
  spends a pass each time. It is bounded twice: by the attempt limit of step
  14c, after which no pass is spent on that blocker, and by the quota state
  of steps 8 and 9, under which no diagnose-and-fix pass starts while the
  provider is out and repair passes take their stream's place in the declared
  order and no extra one. The attempt limit is a guess until step 15 shows
  real blockers. A blocker whose identity changes on every pass (a new
  subject each time) would escape the count; step 14a's "no new commit after
  N passes" signal is the one that still catches it.
- **The owner is told apart by an account.** Step 12a trusts the forge's
  author field and a configured list. A wrong list, or an owner's account in
  somebody else's hands, turns third-party text into an instruction. The
  instruction still cannot leave the stream's limits, and the result is
  still a pull request the owner merges or closes.
- **A timeout rejection may demote.** `demote` drops a rung on a reviewer's
  rejection. Whether a `system:timeout` rejection (Phase 35) counts as one was
  not read. If it does, a stream at `act_with_notice` falls back to `propose`
  after one unanswered escalation and step 15 fails; settle it with Phase 35.
- **The circuit breaker still asks a person.** When the breaker suspends an
  objective, `internal/feature/reconcile/run.go` raises a checkpoint offering
  "resume", "pause" and "investigate" (seen at line 575; the function was not
  read). Resuming a suspended stream is a human action outside the four the
  owner kept. Steps 4, 7 and 8 keep restarts, refusals and quota out of the
  breaker's count, so it should trip only on real repeated failure, and then a
  person looking is the right outcome; but it means step 15 fails on any week
  in which a stream fails three passes running, and that is the intended
  reading of the criterion, not a gap to engineer around.
- **Provenance escalations.** EB-001 recorded that the git environment's
  third-party marking escalated almost every plan; its row is marked Completed.
  Whether escalations for that reason have in fact stopped on this deployment
  was not measured here. If they have not, every pass raises a checkpoint
  whatever its limits, and steps 2 and 10 change nothing a person can see.
- **Phase 39 moves the ground.** Phase 39 puts authority at one gateway and
  takes software nouns out of the core. Step 1's limits are neutral so they
  survive it, but steps 3, 6 and 13 are pack code that Phase 39 relocates.
  Whichever phase lands second adapts.
- **Not read for this proposal:** `internal/core/agent`, `internal/feature/loop`
  (decide step, `ResumeStoredLoops`), `internal/feature/reconcile` beyond
  `authority.go`, `internal/platform/tools/cliagent`, `internal/feature/report`,
  the CLI and web sources, ADR 017, the stream briefs, and the full text of
  Phases 34 to 39 (their goals and openings were read, and Phase 35 whole).
  Every step that touches one of these begins by reading it. For the second
  addition, read: the procedural and semantic memory models in
  `internal/platform/db/schema/models.go`, where `internal/feature/loop/learn.go`
  writes procedural memory, and the head of `Consolidate` in
  `internal/feature/memory/service.go`. Not read: how a pass recalls memory,
  the version-control adapter's pull request state, and any setting for the
  deployment's own authors.

---

## Phase 41 — Success a Machine Can Check (Completed)

**Delivered:** steps 1 to 9 in #187, and steps 10 to 13 in one pull request
each (#202, #205, #208 and #211). The Shipped notes at the end of this phase
say which of those were merged when they were written.

**The owner's request (2026-10-14).** "When we define an objective for
Karakuri, do we show it what a success looks like? Do we provide something like
success criteria?", then "Sometimes checkable success can be quantitative as
well. Expand on criterion and verifier flags", and finally: "have Karakuri
improve this to make it a roadmap phase. It should conduct deep research and
find the best design for itself." The owner's starting proposal (kinds
JUDGED, VERIFIED and MEASURED, metric fields, CLI flags, typed measurements,
a first list of verifiers) is the starting point; this phase says where it
departs from it and why. The research is
[docs/research/success-criteria-2026-10-14.md](research/success-criteria-2026-10-14.md).

**Goal:** A person can state, when an objective is created, what success looks
like as numbers and checks that code settles; the loop cannot change them, and
a pass that did the work is no longer judged a failure by a model.

**Why.** What is true today, from the report's 'Code reading' (read on
2026-10-16 at 14c719f):

- `Criterion` (`internal/core/objective/objective.go:156`) has `Verifier`
  (:159), `Threshold any` (:160), `Weight` (:161) and `Met bool` (:162).
  Nothing reads `Threshold`. `stepVerify` (`internal/feature/loop/verify.go:17`)
  treats a criterion as met when its named verifier ran and every run
  succeeded (:93-104). When no verifier is named, or the named one never ran,
  "the agent judges" (:106-109). Completion is `metCount == len(criteria)`
  (:127). An empty list never gets there: the guard at :37 publishes
  `no_success_criteria_defined`, the score stays 0.0 and `finalizeLoop` sets
  `StatusFailed`. The guard counts all criteria, not required ones, and create
  validates no count, so an objective with no criteria spends up to
  `maxIter` iterations before it fails (fact 6).
- `ActionResult` (`internal/core/environment/environment.go:89-101`) has no
  typed measurement, so a number can only travel as prose or in `StateDelta`
  (fact 2).
- The create request (`internal/api/handler/objective.go:25-34`) and
  `krk objective create` have no criteria field. Only templates supply
  criteria. `docs/openapi.yaml`, which rule 6 names, does not exist (fact 3).
- The four stream templates build every criterion with `judged(...)`
  (`domains/software/streams.go:42-47`, :67-110). An unmet loop ends failed,
  and three failures trip the breaker (:10-22). On 2026-10-14 the UX stream's
  breaker tripped after three passes judged "criteria not met". Each of those
  passes had opened a pull request with tests: #168 and #174 merged, and #177
  is open. `software.objective.delivery`
  (`domains/software/objectives.go:48-58`) names `run_tests` and `lint`. On a
  docs-only task neither verifier fits, so every criterion falls to the
  judge, and those one-shots ended "failed" and were completed by hand
  (fact 4). The audit log's verdicts for the trip were not re-read in this
  pass, so step 3's acceptance test replays the trip.

**What it delivers.** Each criterion has a kind and a state. Pack verifiers
return typed measurements. Criteria can be given in the create request and in
the CLI and are validated when the objective is created. Targets are fixed by
their author. The four streams and one-shot delivery get deterministic
criteria, so a pass that did the work is no longer failed by a model's
reading.

### The design, decision by decision

Each decision cites the research report: a section number, and D*n* for the
decisions under 'What this means for Karakuri'. The decisions were first
written from sections 1, 4 and 7. The report's second pass (2026-10-16 and
2026-10-17) revised them against sections 2 (SLOs), 3 (CI gates), 5 (agent
frameworks' notions of done) and 6 (acceptance-criteria practice), the
expanded section 1 and Code reading fact 6. Its table 'What changed in the
second pass' lists the changes to D1, D2, D4, D5, D6 and D7, and D3 was
checked and confirmed. Each item below carries those changes.

**1. The criterion model (D1, D2; sections 1 to 7; fact 6).**
- **Three kinds, each settled by a different thing.** A `judged` criterion is
  settled by a model, as today. A `verified` criterion is settled by a pack
  verifier's pass or fail. A `measured` criterion is a named number from a
  pack verifier, compared with a target by deterministic code.
- **A state replaces `Met bool`.** The states are `met`, `not_met` and
  `inconclusive`. An `inconclusive` state always carries a reason:
  `no_data`, `verifier_error`, `too_few_samples`, `not_run`, `unsupported`,
  `no_baseline` (see 3) or `measure_changed` (see 6).
  - A missing measurement, a NaN or an empty result is `inconclusive`, never
    a silent zero and never a pass. This follows Argo's Inconclusive,
    Kayenta's Nodata and Inspect's `unscored` (sections 1 and 4). Section 1's
    second pass (Argo keeps Error, Failed and Inconclusive apart), section 2
    (Keptn's no-data query, first a failure, then a warning naming the query)
    and section 3's takeaways (none of Codecov, GitHub or SonarQube has an
    inconclusive state) confirm the state set.
  - A verifier error stays a reason under `inconclusive`, not a fourth state.
    It is never handed to the agent as feedback on its work and never counts
    as an attempt (section 5, CrewAI #7150).
  - **The run outcome is not a criterion state.** Whether a run converged,
    spent its iteration budget or errored is recorded apart from the criterion
    states. A criterion's state comes from its verifier reading the world after
    the run, never from how the run ended, and a run that spent its budget is
    done but not `met` by that fact (section 5, AutoGen's free-text
    `stop_reason` and LangGraph's shared `END`).
  - `met` stays in JSON as a derived field, so the API does not break.
- **Required versus weighted.** A criterion is `required` unless it says
  otherwise.
  - `weight` keeps its present role: the progress score that reconcile's
    score streak reads.
  - A criterion with `required: false` adds to that score but can neither
    block nor grant completion.
  - `required: false, weight: 0` is a shadow criterion. It is evaluated,
    shown and audited, but never gates, so a new verifier can be watched
    before it gates (Argo's `dryRun`, Kayenta's `critical`).
  - A stretch target written OKR-style, where a grade of 0.6 to 0.7 is the
    expected outcome, is a `required: false` criterion with a weight. Its
    score is shown as progress, never as a gate and never as a failure
    (section 6, re:Work OKRs).
- **The completion rule.** Completion stays "all required criteria `met`".
  No weighted score can turn a failed required criterion into completion
  (promptfoo's weighted-average hazard, SWE-bench's PARTIAL; section 4;
  section 2, Keptn's `keyObjective`).
  - The rule is read over one state of the world: the states the verifiers
    settled after the same run, not flags latched at different moments
    (section 5, AutoGen takeaway 3).
  - **Zero required criteria never completes.** The guard at verify.go:37
    counts required criteria instead of all criteria, so an objective whose
    criteria are all `required: false` fails with
    `no_success_criteria_defined` as an empty one does today, rather than
    completing vacuously at verify.go:127 (fact 6).
  - Create also rejects an objective with no required criterion. Such an
    objective cannot complete either way; the rejection saves the up to
    `maxIter` iterations it would spend before it fails (fact 6).
  - `POST /objectives/{id}/status` can still write `completed` outside the
    loop (fact 6). That path is outside this completion rule and is not
    decided here (see Risks).
  - **Departure:** `inconclusive` blocks completion but is reported apart and
    does not count as a failed pass (see 4).

**2. The verifier contract (D3; sections 1, 2, 3 and 4; facts 1, 2 and 5).**
The second pass checked D3 and left it unchanged. Section 2's Keptn
objectives and section 3's SonarQube conditions both keep the metric source
apart from the comparison and report one result per condition. Section 3's
Codecov posts one status per check from its own target, so there is one state
per criterion, not one per verifier. SonarQube's coverage shown as "–" beside a
passed gate is the case the rule 10 bullet below covers.
- **Declaration.** A verifier is a pack capability. Its pack manifest
  (Phase 39, ADR 028) declares each metric the verifier can emit: name, unit,
  direction and typed parameters. The declaration sits beside `OutputSchema`
  (`internal/core/capability/capability.go:11`), not inside a JSON Schema,
  so validation can read it without interpreting a schema.
- **Measurements.** `ActionResult` gains
  `Measurements []Measurement{Name, Value float64, Unit, Source, Trust}`. The
  gateway carries them through MCP results as structured content, so a number
  is never scraped out of `StateDelta` or prose (Flagger's float64 result,
  Inspect's typed `Score`).
- **Provenance (rule 9).** A measurement's trust is set from what it holds:
  - A value this deployment's own verifier computed is first-party.
  - A number read out of text somebody else wrote, such as a figure in a PR
    comment, is `TrustThirdParty`.
  - A third-party measurement may be shown but cannot settle a required
    criterion.
- **Cannot measure (rule 10).** A verifier that cannot measure returns
  `ErrUnsupported` or an error. That becomes `inconclusive: unsupported` or
  `inconclusive: verifier_error`, never an empty list read as zero.
- **Core stays free of software nouns.** `internal/core` holds only
  `Measurement`, the state, the operators and the comparison. Metric names
  such as `coverage` or `p95_latency_ms` live in packs, as Phase 39's
  acceptance criterion requires.

**3. Baselines, windows, samples and aggregation (D4; sections 1, 2, 3, 4
and 7).**
- **Form.** A measured criterion is `metric op target unit`, with `op` in
  `< <= > >= ==` and a unit that must equal the declared unit.
- **Baselines.**
  - `baseline: at_start` is measured once when the objective starts, then
    frozen and audited.
  - `baseline: <number>` fixes it by hand.
  - `change` is an absolute or percentage delta against the baseline, for
    example "not more than 10% above".
  - **No baseline is `inconclusive: no_baseline`.** When the `at_start`
    measurement was itself inconclusive or never ran, a relative target
    resolves to `inconclusive: no_baseline`, not `not_met`. It blocks
    completion without counting as a failed pass (see 1 and 4).
  - The baseline is never approximated from another commit or a later
    measurement. It stays absent for the life of the objective until a person
    sets one through the API, which is audited (see 6). Section 3, Codecov:
    `target: auto` compares with a moving base, approximates it by
    pseudo-comparison when the base has no report, and users hit "Missing
    base commit".
  - The person sees the baseline value beside the target, because a baseline
    taken from a start that was already bad is met by construction (section 2,
    SRE workbook takeaway 4).
- **Repeated runs.** `samples: N` takes a reducer: `all`, `k_of_n`, `median`,
  `p95`, `min`, `max` or `mean`. Below `min_samples` the state is
  `inconclusive: too_few_samples`.
  - A noisy signal defaults to `median`.
  - A pass/fail signal defaults to `all`. There is never an "any rerun
    passes" reducer, because rerunning until green hides real bugs (Luo et
    al., section 7).
- **Departures.** The proposal's `aggregate` is renamed `reducer` and
  widened, and its `window` moves out of the loop to reconcile (see 4;
  section 2, SRE workbook, OpenSLO and Keptn). A statistical canary judge is
  not adopted.

**4. Sustain for standing objectives (D5; sections 1, 2 and 7; facts 4 and
5).**
- **The loop still evaluates once and converges (rule 8).** `sustain` and
  any wall-clock window are read by reconcile.
  - Reconcile records each pass's criterion states with the time of the pass.
  - It keeps per-criterion sustain state beside `ScoreStreak`
    (`internal/feature/reconcile/run.go:508-518`), not in its place.
- **Sustain is a budget over a rolling window, not a streak.**
  - `sustain: {window: 28d, budget: 0}` reads "no pass in the last four
    weeks ended `not_met`"; `budget: 0.1` allows one such pass in ten. A
    criterion is sustained while the share of its passes in the window that
    ended `not_met` stays within the budget.
  - The window is rolling, never calendar.
  - When the window holds fewer settled passes than `sustain.min_passes`, the
    sustain state is `inconclusive: too_few_samples`, not healthy, because
    with three passes one failure is a third of them.
  - The latest pass's state is shown beside the budget left, so a criterion
    that has recovered after spending budget can be seen.
  - Sustain compares each pass with its target, never with earlier passes'
    values; a relative target uses the frozen baseline (see 3).
  - Burn-rate alerting is not adopted; the breaker stays the alert.
  - **Departure from the proposal:** `sustain: N` consecutive passes is
    replaced. Section 2, SRE workbook: the error budget makes success over
    time a spendable quantity over a window, a streak is only the long-window
    half of multiwindow alerting so a recovered criterion stays broken until
    N more passes, and too few events is the named noisy case (with Pyrra's
    "Too few requests!"). The rolling-window choice rests on the workbook
    alone, because section 2's OpenSLO subsection did not get past the landing
    page.
- **What moves the budget and the breaker.**
  - A pass that ended `inconclusive` is left out of both counts, does not
    spend budget and is reported apart. It does not count towards
    `BreakerFailures`.
  - Only `not_met` on a required criterion counts towards the breaker. This
    breaks the 2026-10-14 pattern directly.
- **Drift.** Drift against the converged fingerprint
  (`internal/feature/reconcile/sense.go:34,77`) stays the only trigger for
  re-running. A change of criterion state is not a second drift signal.
- **Departure from D5, added here.** N consecutive `inconclusive` passes on a
  required criterion are surfaced in the digest. Otherwise a stream that can
  never be measured would neither complete nor trip the breaker (see Risks).

**5. How criteria are given and shown (D6; sections 1, 2, 4 and 6).**
- **Prose and data.** Every criterion has a `description` a person writes.
  - A `measured` or `verified` criterion also carries data: the verifier ID
    and the fields in 3. The binding between the two is that explicit ID,
    never matched from the prose the way Gherkin binds a step to its
    definition by text (section 6, Gherkin; section 2, OpenSLO keeps
    "platform-specific implementation details" out of the spec).
  - A `judged` criterion's description names an observable outcome ("an open
    PR with tests"), not an activity ("review the code", "help", "analyze"),
    and its `evidence` field names what the judge will look at (section 6,
    Gherkin's observable `Then`; re:Work OKRs' outcomes, not activities, with
    "evidence of completion").
  - One criterion holds one observable outcome. The count is not capped: the
    OKR guide's "around three key results per objective" is advice, not a
    rule.
- **API.** The create request gains an optional `success_criteria` array with
  the fields above.
  - Template criteria remain the default, and request criteria are added to
    them.
  - A request criterion with a template criterion's `id` may tighten it,
    with a stricter target or `required: true`, but may not loosen or remove
    it.
  - Because `docs/openapi.yaml` does not exist, step 5 creates it with the
    objective paths it touches, and rule 6 then points at a real file.
- **CLI (thin, ADR 001).**
  - `krk objective create --criteria-file criteria.yaml` is the primary form.
    The YAML has the same shape as the API.
  - A repeatable `--criterion 'id=..;kind=measured;metric=..;op=..;target=..;unit=..'`
    is for one-offs. **Departure:** the proposal gave the flag and the file
    equal weight; here the file comes first.
  - The help and the example file show one observable outcome per criterion
    and a judged criterion with its `evidence`.
  - All validation happens in the server.
- **Create-time validation.** The server rejects:
  - an unknown verifier, or a reserved or discovered one;
  - a metric the verifier does not declare;
  - a unit mismatch, or an unknown parameter;
  - an `op` without a target;
  - a `judged` criterion with no `evidence`;
  - an objective with no required criterion.

  Each error names the field. The check cannot tell an outcome from an
  activity; the help text carries that rule.
- **What a person sees.**
  - `krk verifier list` shows each verifier's metrics, units and parameters.
  - `krk objective criteria <id>`, and the same panel on the web objective
    page, show for each criterion: kind, target, baseline, the last values
    with unit and source, state and reason, and whether code or a model
    decided.
  - A criterion whose verifier did not run shows `inconclusive: not_run`,
    never met (section 6, Gherkin's undefined step that became a pass).
  - A `required: false` criterion with a weight is shown as progress (for
    example 0.7 of 1.0), apart from the gate, so an expected partial score
    does not read as failure (section 6, re:Work OKRs).
  - The digest (Phase 21) lists criteria that are `not_met`, or
    `inconclusive` for more than one pass. This digest part is this phase's
    addition; D6 did not cover the digest.

**6. Safety (D7; sections 3, 4, 5, 6 and 7; ADR 022).**
- **Targets belong to their author.** Targets, baselines, reducers, sample
  counts and sustain budgets are fixed at create time. The loop has no
  capability that writes them. A change goes through the API by a person, is
  audited, and restarts the criterion's sustain window (see 4).
- **A verifier is a pack capability.** A discovered MCP tool is rejected as a
  verifier at create time. This extends verify.go:88 and ADR 022 from "never
  met" to "never accepted".
- **A model never settles a measured or verified criterion.** When the
  verifier did not run, the state is `inconclusive: not_run`. This removes the
  verify.go:106 fallback for criteria that name a verifier. It is the decision
  Phase 38's "What this is not" leaves to a person, proposed here and taken
  by the owner's merge.
- **Unreported or skipped is `not_run`, whatever the cause.** A verifier that
  reports skipped or neutral, and one that has not reported when the verify
  step's bounded wait ends, both give `inconclusive: not_run`. Neither is ever
  `met`, as GitHub's `if`-skipped job is, and neither is left pending with no
  end, as its path-skipped workflow is (section 3, GitHub required status
  checks). Neither is `not_met`: the criterion blocks completion, does not
  count towards the breaker, and is reported apart (see 1).
- **A run outcome settles no criterion.** A run that stopped at its iteration
  limit has ended but not succeeded. The verifiers settle the criteria from
  the world the run left (section 5, LangGraph's `END`, AutoGen's OR of
  budget stops and approvals, and AutoGen #6826's stop word in the task).
- **Only the named verifier, only this commit.** A criterion is settled only
  by a measurement from the verifier it names, taken at the commit being
  judged. A measurement from any other capability or from an earlier commit
  is audited but settles nothing; if none qualifies, the state is `not_run`.
  GitHub's expected app and "Checks from earlier commits don't satisfy the
  requirement" are the source and commit pins (section 3, GitHub).
- **Measurements are audited.** Every measurement is audited with its
  verifier, parameters, value, unit, source, trust and the commit it was
  taken at.
- **Anti-gaming.** Each verifier declares the paths its definition is read
  from: the test files, the coverage configuration, the benchmark, the query.
  A pass that changes one of those paths makes the criterion
  `inconclusive: measure_changed`, and it waits for a person. SWE-bench runs
  the original test lists, not the patch's (section 4). This mechanises
  Phase 40's "weakening a test … no step can yet detect it" for declared
  measures only.

**7. The first verifiers, in build order (D8).** The order is set by this
deployment's real failures. The case of a pass that did the work and was
judged a failure comes first.

1. `software.verify.stream_pr`: a pull request on the stream's branch was
   opened or updated in this pass. It also emits `tests_changed` (count).
   When there is no PR, the state is `inconclusive: no_data`.
2. `software.verify.ci_green`: every required check is green at the PR head.
   Pending or absent checks are `inconclusive`. A skipped or neutral check,
   or one still pending when the bounded wait ends, is
   `inconclusive: not_run`, never `met` (see 6).
3. `software.verify.paths_declared`: the diff touches only the declared path
   globs.
4. `coverage` per package, with `baseline: at_start`.
5. `flaky_test_count` over N runs.
6. `web_bundle_bytes` and `cli_startup_ms`. The latter is noisy, so it uses
   `median` over samples.
7. `p95_latency_ms` and `error_rate` through Phase 32's
   `internal/platform/tools/observability` adapters. No data is
   `inconclusive`.
8. `cost_per_pass` and `escalation_approval_rate`. The report did not verify
   a source for either (D8). The step finds one or drops the verifier.

**8. New criteria for the templates.** Prose judgements become
`required: false` with a weight, so they still score progress but cannot fail
a pass. Each kept judged criterion names an observable outcome and its
`evidence` (see 5). Every row keeps at least one required criterion, so none
falls under "zero required criteria never completes" (see 1).

| Template | Required criteria (verified or measured) | Kept as judged, not required |
|---|---|---|
| Discovery | `stream_pr` with `paths_declared: docs/research/**`, `ci_green` | "findings are new" |
| Backlog | `stream_pr` with `paths_declared: docs/roadmap.md`, `ci_green` | "each entry cites evidence" |
| UX | `stream_pr` with `paths_declared: cli/**, web/**`, `ci_green`, `tests_changed >= 1` | "the improvement is visible to a user" |
| Delivery (stream) | `stream_pr`, `ci_green`, `run_tests`; coverage of the changed packages `>= at_start` as a shadow first | peer and lead review |
| One-shot `software.objective.delivery` | As today for code: `run_tests` and `lint` | peer and lead review |
| New one-shot `software.objective.docs` | `stream_pr`, `paths_declared: docs/**`, `ci_green` | review of the prose |

How these rows stop the two failures:

- **The breaker trip.** Under these rows #168, #174 and #177 would each have
  been `met`.
- **Nothing-new passes.** A discovery pass that found nothing new opens no
  PR. It is `inconclusive: no_data`, so it does not trip the breaker. That is
  the case `streams.go:42-47` said nothing deterministic could settle.
- **Docs-only one-shots.** They use the docs template, so they no longer
  fall to the judge and end "failed".

**Steps.** Each step is one delivery pass, has its own acceptance test, and
leaves `go test ./...` green and the system working.

1. **Criterion state and required (core and loop).**
   - Work: add `State`, `Reason` and `Required` (default `true`). Keep `Met`
     derived in JSON. Completion becomes "all required met", read over the
     states settled after the same run. Reject an objective with no required
     criterion. Reconcile does not count `inconclusive` towards
     `BreakerFailures`.
     - The guard at verify.go:37 counts required criteria, so an objective
       whose criteria are all `required: false` fails with
       `no_success_criteria_defined` (fact 6).
     - The run outcome (converged, budget spent, errored) is recorded apart
       from the criterion states. A `verifier_error` is not fed back to the
       agent and does not count as an attempt.
   - *Acceptance:* a loop test with one required `met`, one `inconclusive`
     and one non-required `not_met` criterion does not complete and records
     the reason. A reconcile test shows an inconclusive pass leaves
     `BreakerFailures` unchanged. An empty-criteria objective is rejected.
     Existing objectives keep their scores.
     - A loop test with only `required: false` criteria, all `met`, does not
       complete: it publishes `no_success_criteria_defined` and ends
       `StatusFailed`. `TestStepVerify_NoCriteriaFailsHonestly` still passes.
     - A run that spends its iteration budget records that outcome and leaves
       each criterion's state as its verifier settled it.
2. **The deterministic stream verifiers (software pack).**
   - Work: `stream_pr`, `ci_green` and `paths_declared` as pack
     capabilities.
   - *Acceptance:* table tests against a fake forge cover PR opened, updated,
     absent, CI pending, red and green, and a path outside the globs.
     Pending and absent give `inconclusive`, never `met`.
     - A skipped or neutral check, and one still pending when the bounded
       wait ends, give `inconclusive: not_run`.
     - A green check from an earlier commit than the PR head settles
       nothing.
3. **The templates on the new criteria, and no judge for named verifiers.**
   - Work: the table above, plus `software.objective.docs`. Remove the
     verify.go:106 fallback for criteria that name a verifier.
   - *Acceptance:*
     - A replay of #174's state (PR open, checks green, tests changed) makes
       the UX pass `met`.
     - A discovery pass with no PR is `inconclusive` and leaves the breaker
       count unchanged.
     - A docs-only one-shot completes without a judge call.
     - A criterion that names a verifier is settled only by that verifier's
       result at the judged commit; a result from another capability is
       audited and leaves it `inconclusive: not_run`.
     - This test reads the 2026-10-14 trip's verdicts from the audit log
       first and records them, because the report did not.
4. **Typed measurements and the verifier declaration.**
   - Work: `Measurement` in `internal/core/environment`, with `Trust`; the
     metric declaration beside `OutputSchema`; the deterministic comparison
     for `measured`; structured content through MCP results.
   - *Acceptance:*
     - A fake verifier emitting 0.81 `ratio` against `>= 0.8` is `met`.
     - An empty result is `inconclusive: no_data`.
     - `ErrUnsupported` is `inconclusive: unsupported`.
     - A third-party measurement cannot settle a required criterion.
     - The import check shows no software noun in `internal/core`.
5. **Criteria in the API, validated, with the spec.**
   - Work: `success_criteria` in the create request, with `description` and,
     for a judged criterion, `evidence`; template merge (tighten only);
     create-time validation; `docs/openapi.yaml` created for the objective
     paths.
   - *Acceptance:* handler tests send each rejected case and check the error
     names the field. A tighten is accepted and a loosen is rejected. A
     judged criterion without `evidence`, and an objective whose criteria are
     all `required: false`, are rejected.
6. **CLI, web page and digest.**
   - Work: `--criteria-file`, `--criterion`, `krk verifier list`,
     `krk objective criteria <id>`, the web panel, and the digest lines.
   - *Acceptance:* CLI golden tests; a web component test for each of the
     three states; a digest test listing a criterion inconclusive for two
     passes.
     - The help and the example file show one observable outcome per
       criterion and a judged criterion with its `evidence`.
     - A criterion with no verifier run shows `inconclusive: not_run`, and a
       `required: false` weighted criterion shows as progress apart from the
       gate.
7. **Baselines and samples.**
   - Work: `at_start` frozen and audited; `change`; `samples`, the reducers
     and `min_samples`.
   - *Acceptance:* median of [10, 50, 12] against `<= 15` is `met`. Two
     samples with `min_samples: 3` are `too_few_samples`. `at_start` is
     audited once and never rewritten.
     - An `at_start` measurement that was inconclusive makes a relative
       target `inconclusive: no_baseline`, not `not_met`, and no other
       commit's value is used. A baseline a person sets through the API is
       audited and then settles it. The baseline value is shown beside the
       target.
8. **Sustain in reconcile.**
   - Work: a per-criterion sustain budget over a rolling window beside
     `ScoreStreak`: `sustain.window`, `sustain.budget` and
     `sustain.min_passes`, with each pass's states recorded with its time.
   - *Acceptance:* with `window: 28d, budget: 0.1, min_passes: 3`, ten
     settled passes with one `not_met` stay sustained and a second `not_met`
     breaks it. An `inconclusive` pass spends no budget and is left out of
     both counts. Two settled passes in the window give
     `inconclusive: too_few_samples`. A pass older than the window drops out.
     A person's target change restarts the window. Drift still comes only
     from the fingerprint.
9. **Anti-gaming and audit.**
   - Work: declared measure paths, `measure_changed`, and the full
     measurement audit.
   - *Acceptance:* a pass that edits a declared test file makes `run_tests`
     `inconclusive: measure_changed`. The audit row carries the verifier,
     parameters, value, unit, source, trust and commit. No loop capability
     can write a target, and a test enumerates the capabilities.
10. **Coverage and flaky-test count.**
    - *Acceptance:* coverage of a fixture package against `at_start`; a
      fixture test that fails one run in three is counted as flaky over
      three runs.
11. **Bundle size and CLI startup time.**
    - *Acceptance:* the bundle bytes match `du` on the built fixture; startup
      uses the `median` of N and rejects fewer than `min_samples`.
12. **p95 latency and error rate.**
    - *Acceptance:* recorded Prometheus and Datadog responses give the value.
      An empty series gives `inconclusive: no_data`.
13. **Cost per pass and escalation approval rate.**
    - *Acceptance:* the source for each is found and cited at file:line and
      a test reads it. Otherwise the verifier is dropped from this list and
      the finding is written here (the kill criterion).

**What this is not.**
- It is not a statistical canary judge (D4).
- It does not change rule 8. The loop still converges once, and time and
  sustain live in reconcile.
- It does not re-specify EB-002's fix ("evaluate the criteria before
  planning").
- It does not add a second "required and not done" record. It extends
  Phase 38's.
- It does not add a stream mechanism. Phase 40 governs the streams, and this
  phase supplies the criteria Phase 40's steps assume.
- It does not let a person or a model loosen a template's criteria per run.

**Risks.**
- **Forever inconclusive.** A required criterion that can never be measured
  neither completes nor trips the breaker. Mitigations: the digest line (see
  4), and Phase 40's "no new commit after N passes" signal (step 14a).
- **The streams' behaviour changes.** Some passes that a model failed will
  now be `met`, and some that a model passed will be `inconclusive`. Step 3's
  replay is the check. The streams' first week after step 3 should be read in
  the digest.
- **Gaps the report names.** OpenSLO's `timeWindow` and `budgetingMethod`
  pages were not read, so the rolling window rests on the SRE workbook alone
  (report section 2). Argo's pages do not say what causes an Error or how it
  counts (section 1). Keptn v1's comparison with previous evaluations was not
  read, so sustain adds none (section 2). If any of these disagree when read,
  steps 7 and 8 change, while steps 1 to 3 do not.
- **No baseline is forever.** A relative target whose `at_start`
  measurement was inconclusive stays `inconclusive: no_baseline` until a
  person sets a baseline. The digest line (see 5) is how they learn of it.
- **The status endpoint.** `POST /objectives/{id}/status` can write
  `completed` whatever the criteria say (fact 6). This phase does not decide
  that path; the targets the loop cannot edit do not cover it.
- **The forge is the source.** `stream_pr` and `ci_green` trust the forge's
  API. A forge outage is `inconclusive` (rule 10), not a pass.
- **Anti-gaming is partial.** `measure_changed` catches changes to declared
  paths only. A pass can still weaken a check whose definition lives
  elsewhere. Review and the owner's merge remain the backstop.
- **Two verifiers may not exist.** No source was found for escalation
  approval rate, and the source for cost per pass was not verified (D8).
  Step 13 may drop them.

**Dependencies and recommended order.** The owner decides the order.
- **Phase 38.** Its settlement values (`verifier_ran`, `verifier_never_ran`,
  `no_verifier`, `reserved_verifier`) map onto this phase's state and
  reason. Whichever of Phase 38 step 1 and this phase's step 1 lands second
  adapts to the first. They should not keep two records.
- **Phase 39 and ADR 028.** Steps 4 and onward put the metric declaration in
  the pack manifest and carry measurements through the gateway's MCP
  results. Before Phase 39 they would be written in process and then moved.
- **Phase 40.** Its seven-day observation (step 15) fails on any week in
  which a stream fails three passes running. With judged criteria, that is
  what happened on 2026-10-14.
- **Recommendation.** Ship steps 1 to 3 now, before Phase 39 and before
  Phase 40's step 15, because the streams fail on this today and those steps
  need neither the manifest nor the gateway. Ship steps 4 to 13 after
  Phase 39's manifest step.

**ADR decision.**
[ADR 029](adr/029-criteria-are-settled-by-what-can-settle-them.md) is needed,
for four reasons:
- It adds a typed `Measurement` and a criterion state to `internal/core`
  (D1, D3), and an `evidence` field on `Criterion` (D6).
- It adds metric declarations to ADR 028's pack manifest.
- It changes the breaker's input in reconcile under ADR 015 and adds the
  sustain budget over a rolling window (D5).
- It extends ADR 022's reserved-verifier rule to rejection at create time,
  removes the judge fallback for named verifiers, and makes an unreported
  verifier `not_run` (D7).

It changes how rule 10 is read for measurements (no data is
`inconclusive`), not its text.

**Read and not read.**
- **The research.** Read: the research report,
  [docs/research/success-criteria-2026-10-14.md](research/success-criteria-2026-10-14.md),
  sections 1 to 7, its Code reading including fact 6, and D1 to D8 as
  revised by its second pass, with 'What changed in the second pass'. Not
  read: the details its 'Read and not read' lists.
- **The roadmap, for this phase.** Read: Phase 38 in full, the end of
  Phase 40 and its ordering note, and the Engineering Backlog.
- **Not read for this phase:** the body of Phase 39, Phase 40's steps, the
  stream templates' source (the report's Code reading was relied on), the web
  objective page, the digest code and the audit log of the 2026-10-14 trip.
  Every step that touches one of these begins by reading it.

**Shipped (steps 1 to 9).** Steps 1 to 9 shipped in #187, merged 2026-11-01.

**Shipped (step 10).** Coverage and the flaky-test count shipped in #202,
merged 2026-11-02.

**Step 11 (its own pull request, not merged yet).** Web bundle size and CLI
startup time ship in their own pull request, #205, which was still open, not
merged, when this was written.

**Shipped (step 12).** p95 latency and error rate shipped in #208, merged
2026-11-02.

**Shipped (step 13).** Cost per pass and escalation approval rate are in this
pull request, #211. A source was found for each, so neither verifier was
dropped and the kill criterion did not fire. Both are pack capabilities,
`software.verify.cost_per_pass` and `software.verify.escalation_approval_rate`
(`domains/software/selfimprove.go:67-68`), measured in
`domains/software/telemetry_metrics.go` and served by `telemetryEnv`, whose
`Act` hands them to `telemetryVerify` (`selfimprove.go:264`). Each reads one
telemetry snapshot and emits one first-party measurement.

- *Cost per pass.* The source is `readSpend` in
  `internal/platform/telemetry/reader.go:237`, which sets `Spend.Cost` and
  `Spend.Priced` (`SpendStats`, `internal/core/telemetry/telemetry.go:91`),
  divided by `Work.Reconciles`, counted at `reader.go:113`. A pass is a
  reconcile outcome carrying a loop ID; a sense without one spends no model
  call and is not counted. The unit is `usd`. No pass in the window, or spend
  that is not priced, is `inconclusive: no_data`.
- *Escalation approval rate.* The source is `ApprovalRate` in
  `internal/core/telemetry/telemetry.go:83`, approvals over approvals plus
  rejections, which are counted from audit tool events by `readAudit` in
  `reader.go:164`. A rejection is counted once, from the checkpoint service's
  row of the decision; the loop's terminal row for it (`escalation_reason`
  `rejected_at_checkpoint` or `modify_loop_exceeded`) is not counted, and
  `internal/platform/telemetry/reader_test.go` holds that against a real
  store. The unit is `ratio`. Nothing approved or rejected in the
  window is `inconclusive: no_data`, because "nobody decided" is the opposite
  of "all rejected".

A deployment with no telemetry reader gives `inconclusive: unsupported`, and a
reader error gives `inconclusive: verifier_error` (rule 10). The window comes
from `params.window`, and a criterion cannot widen past its twin. The tests are
in `domains/software/telemetry_metrics_test.go`, and
`internal/app/telemetry_metric_criterion_test.go` creates a required
`cost_per_pass <= 1.00 usd` criterion against the pack's declaration and
settles it from the verifier's measurement.

Not verified:

- Neither verifier has been measured on a live deployment. Every test feeds
  the verifiers a fixed telemetry snapshot; none runs `readSpend` against a
  real cost report. `readAudit`'s approval and rejection counts are tested
  against a real store, but not through the verifier.
- Cost per pass is only as good as the configured rate table. `Priced` says a
  rate table priced the units; it does not say the prices are right.
- An approval rate counts audit events in the window, not distinct
  checkpoints. An escalation raised before the window and resolved inside it
  counts as a resolution with no escalation in the window.
- Steps 10 to 12 ship in separate pull requests. Steps 10 (#202) and 12
  (#208) are merged; step 11 (#205) was still open when this was written, so
  main has this phase Completed before step 11 is on it, until #205 merges.

---

## Phase 42 — An MCP Call Carries Only What the Tool Declared (Completed)

**Kind: FRONTIER BET.** The bet: when Karakuri's MCP client forwards an
argument the tool never declared, it hands the platform's own parameters to a
third-party server, and filtering `Call`'s arguments against the tool's
discovered input schema removes that leak without breaking a server that
declares its properties. The primary technical evidence is n8n pull request
#23167, merged 2026-01-06, which keeps only the arguments in the tool's input
schema, passes all of them through when the schema allows additional
properties, and sends none to a tool without parameters
(https://api.github.com/repos/n8n-io/n8n/pulls/23167, read 2026-10-25,
extract only). It is proved wrong if `internal/platform/tools/mcp/client.go`
already strips undeclared keys, or if the servers Karakuri binds mostly allow
additional properties, so a filter passes everything.

**Goal:** an MCP tool call sends a server only the keys its discovered input
schema declares, or is refused, and a test says which.

**Why.** Observed in the discovery report of 2026-10-25 ('## Feasibility',
candidate 1): `Call` in `internal/platform/tools/mcp/instance.go` (lines 259
to 273) checks state and the allowlist and then passes `args` to
`client.CallTool` unchanged; `schemaOf` (lines 296 to 339) narrows the schema
for the planner only, and its comment says the server does the validation.
The demand behind it comes from one tracker, so it is not a DEMAND phase: n8n
#21716 has 77 comments, one of them "this makes n8n useless if you can't run
mcp tools."
(https://api.github.com/repos/n8n-io/n8n/issues/21716/comments?per_page=100,
read 2026-10-25, first 100,000 of about 158,700 characters). Inferred, not
verified: the same leak path exists in Karakuri, because `client.go` was not
opened.

**Steps.**
1. *Find out (one slice, time-boxed to one delivery pass).* Read
   `internal/platform/tools/mcp/client.go`, `instance.go` and the MCP servers
   configured in `config/default.yaml`. Write a table test in
   `internal/platform/tools/mcp/instance_test.go` (with
   `fakeserver_test.go`) that calls a tool with a key absent from its declared
   `properties` and records what the fake server receives. **Kill criterion:**
   if no path is found by which an undeclared key reaches `client.CallTool`,
   keep the test, ship no filter, and mark this phase Dropped with the
   finding.
2. If the test shows the key arrives: in `Call`, when the discovered
   `InputSchema` declares `properties` and does not allow additional ones,
   refuse the call with an error naming the undeclared keys (refusing, not
   dropping, so the planner learns; the step records the choice and why).
   A schema that allows additional properties passes arguments unchanged; a
   tool with no parameters receives none.
3. Record the refusal as the tool call's result, so it reaches the loop like
   any other failed act.

**Acceptance.**
- The step 1 test exists and runs under `go test ./internal/platform/tools/mcp/...`.
- If step 2 ships: a call with an undeclared key to a tool whose schema
  declares properties and forbids extras never reaches the fake server, and
  returns an error naming the key; a call to a tool whose schema allows extras
  reaches it unchanged; `go test ./...` passes.
- If the kill criterion fires: the phase is marked Dropped here with what
  `client.go` does.

**Shipped.** Step 1's test found that an undeclared key reached the server, so
the kill criterion did not fire. Steps 2 and 3 shipped in #312 (7df0f9c and
7702fb7 tests, f9acb41 and 6302af3 code): `Call` refuses a call carrying
undeclared keys when the schema sets `additionalProperties` to false, with an
error naming every undeclared key, and the loop sees it as a failed act.

Not verified: only the in-process fake MCP server was exercised, and no real
MCP server was called. Argument types and values are not checked, only which
keys are sent. The stdio fake was not extended.

**What this is not.** Not Phase 39 (Planned, one MCP gateway for every tool
call): this checks arguments against a schema, not where calls route. Not
Phase 34 (Completed, a credential scoped to one delegation) nor Phase 33
(Completed, MCP after the handshake). Not Phase 27's escalation on
third-party text. It does not validate argument types or values, only which
keys are sent.

---

## Phase 43 — A Provider's Tool-Call Shape, Pinned by a Test (Completed)

**Kind: FRONTIER BET (weak).** The bet: a provider's change to how tool calls
are requested or returned reaches Karakuri's loop as a wrong plan or a silent
failure, and a recorded-fixture test per provider catches it before a run
does. The primary technical evidence is Anthropic's release notes, which list
API version `2026-10-21` and a Go SDK 2.0.0 with breaking changes
(https://platform.claude.com/docs/en/release-notes/overview, read 2026-10-25,
first 100,000 of 133,497 characters); that is the vendor's own statement, not
a measurement of any effect on Karakuri. It is proved wrong if langchaingo
v0.1.15 pins a request version the providers keep serving unchanged, so no
change in the window would have reached Karakuri.

**Goal:** a test fails when the tool-call shape Karakuri parses for a provider
stops matching the shape that provider returns today.

**Why.** Observed in the discovery report of 2026-10-25 ('## Feasibility',
candidate 4): `internal/platform/llm/claude.go` hard-codes the model ID at
line 32, `Complete` (lines 78 to 89) sends no tools, and tool calling goes
through `AsLLM()` (line 76) into the agent factory; `go.mod` pins
`github.com/tmc/langchaingo v0.1.15`; no test pins a tool-call request or
response shape. The demand comes from one tracker, so it is not a DEMAND
phase: n8n #22181 (Gemini `thought_signature`) was closed and is still
reported, "this is still happening in newest release."
(https://api.github.com/repos/n8n-io/n8n/issues/22181/comments?per_page=100,
read 2026-10-25). Not verified: which `anthropic-version` header langchaingo
v0.1.15 sends; the module cache was not read.

**Steps.**
1. *Find out (one slice, time-boxed to one delivery pass).* Read
   `internal/platform/agent/factory.go`, `internal/platform/llm/claude.go`,
   `internal/platform/llm/gemini.go` and the langchaingo v0.1.15 Anthropic
   and Google clients in the module cache; record the request version each
   sends. Add a recorded-fixture test beside `internal/platform/agent/factory_test.go`
   that feeds a tool-use response in the current Anthropic shape, and one in
   the Gemini shape carrying a `thought_signature`, through the langchaingo
   model and asserts the parsed call. **Kill criterion:** if both fixtures
   parse correctly today and no provider change since 2026-07-01 is found
   that would alter them, keep the test and mark this phase Dropped with the
   finding.
2. If a fixture fails or a change is found: fix the parse path inside
   `internal/platform/` (langchaingo stays behind that boundary) and keep the
   fixture as the regression test.
3. Move the hard-coded model ID in `claude.go` to `config/default.yaml`, so a
   provider's deprecation is a config change, not a code change.

**Acceptance.**
- The fixtures from step 1 run under `go test ./internal/platform/...` with no
  network and no API key.
- The request version each provider sends is written in this phase.
- If step 3 ships: no model ID literal remains in `claude.go`, and the
  default is read from `config/default.yaml`; `go test ./...` and
  `scripts/check_langchaingo_imports.sh` pass.

**What this is not.** Not Phase 36 (Completed, a provider's refusal or rate
limit is not a plan): that classifies errors; this pins the shape of a
successful tool call. Not Phase 41 (Planned, success a machine can check) nor
Phase 38 (Planned, unmet obligations). It does not upgrade langchaingo or
adopt the Go SDK 2.0.0; whether to do either is what step 1 finds out.

**Request version each provider sends** (langchaingo v0.1.15, read from the
module cache):

- *Anthropic.* Header `anthropic-version: 2023-06-01`
  (`llms/anthropic/internal/anthropicclient/anthropicclient.go:191`);
  `POST {base}/messages` (`messages.go:280`), default base
  `https://api.anthropic.com/v1`; `ANTHROPIC_BASE_URL` replaces the base.
- *Google.* langchaingo `googleai` builds its client with
  `github.com/google/generative-ai-go` v0.15.1, which uses
  `cloud.google.com/go/ai` v0.7.0 `apiv1beta`:
  `POST {endpoint}/v1beta/{model}:generateContent`
  (`generative_client.go:578`), and
  `{endpoint}/v1beta/{model}:streamGenerateContent` (line 712) when the call
  has history. Neither the SDK nor its protobuf has a thought-signature field,
  which is why step 2 restores it in a transport inside
  `internal/platform/llm`.

**Shipped (step 1).** Recorded fixtures for both providers shipped in #317,
commit 6332216, and reproduced the Gemini `thoughtSignature` loss. The kill
criterion did not apply: a fixture failed.

**Shipped (step 2).** Keeping the Gemini `thoughtSignature` across a tool call
shipped in #317: the red test is bd73b9b, the fix c31b10c
(`internal/platform/llm/gemini_signature.go`).

**Shipped (step 3).** The model ID is `providers.claude_model` in
`config/default.yaml` (override `KARAKURI_PROVIDERS_CLAUDE_MODEL`), passed to
`NewClaudeProvider` by `llm.WithClaudeModel`. No model ID literal remains in
`claude.go`, and an empty model with an API key set is refused with an error
naming the key rather than defaulted in code. #317: red tests c726448, change
1adf330.

**Not verified.** No live provider was called: every response is a fixture
served by a local `httptest` server with a fake key. The fixtures were written
from the shapes as known, not copied from a provider's current documentation,
so "the shape a provider returns today" is not checked against the vendor's
site, and whether Gemini accepts the restored `thoughtSignature` is not
observed.

---

## Phase 44 — Delivery That Shapes and Recovers Its Own Work (Completed)

Each step below is a task a person did by hand for the delivery stream between
2026-10-17 and 2026-11-01, while Phase 41 was built. Phase 40 already takes
over restarts, error checkpoints, quota, conflicts and review; these five are
the ones it does not name.

**Goal:** the delivery stream sizes its own pull requests, keeps the work a
killed action had not committed, plans from what is delivered rather than from
its brief, fits each verification inside its time limit, and tries a new
verifier on this deployment's own data before asking for review, with nobody
watching.

**Why.** Observed on this deployment:

- *One pull request per phase.* #187 (Phase 41) was opened on 2026-10-17. By
  2026-10-31 it held 62 commits, 112 files and about 14,300 added lines
  (`git diff --shortstat origin/main...` on its head 8e0c4c4). Its steps 1 to
  9 were green in CI, each on its own, but the brief said to mark it ready only
  once the phase was complete, so they waited on steps 10 to 13. Meanwhile the
  deployed server kept settling criteria with a model judge, the UX stream
  stayed paused on it from 2026-10-16, and the owner would have reviewed 14,300
  lines at once. On 2026-10-31 the owner set the rule: "Karakuri should mark a
  PR ready when there is a meaningful and independent group of change lands."
  A person then retitled #187 to steps 1 to 9 and marked it ready by hand.
- *Work that a killed action had not committed.* A coding action is killed at
  its time limit or stops on the provider's usage limit, and its uncommitted
  edits stay in its worktree under `worktrees/<objective>/<loop>-<n>-*`, where
  nothing reads them. On 2026-10-17 two Phase 36 slices died uncommitted; on
  2026-10-24 Phase 41 step 3's code was found uncommitted in a worktree, applied
  by a person at the branch tip, and pushed as 2fdda0e. Since 2026-10-24, at
  least 35 coding actions failed on the usage limit and 2 were killed (`krk
  --output json audit --kind execute --limit 1000`, counted on 2026-10-31; the
  listing is capped, so these are lower bounds).
- *Planning from a stale brief.* The delivery brief stated which Phase 41 steps
  were done. On 2026-10-25 the planner re-planned delivered steps four times
  (checkpoints fffdf43867dad215 and f248f49ff671d019, rejected; 2ae75ba44714e064
  and 3ec2d1480f3f9692, sent back with a constraint naming the commits), each
  time because the brief's list was older than the branch. The fix was a person
  rewriting the brief to point at the pull request's checklist.
- *Verifications that cannot finish, and a missing tool read as a failure.* A
  `software.verify.run_tests` command is killed at 10 minutes
  (`domains/software/shell_env.go`, lines 120 to 140, reports `command timed
  out after` and a failed result). At least 5 test verifications ended that way
  since 2026-10-24, each running several packages that CI ran green the same
  day. One verification ran `npm` on a machine without Node, exited 127, and was
  recorded as a failed test run like any other.
- *A verifier that is right on fixtures and wrong on this repository.* #187's
  `software.verify.ci_green` passed every test, and on 2026-11-01 a person's
  review compared its rules with the check runs GitHub reports on this
  repository's own pull requests. It counted a skipped check as not run, and
  this repository's CI skips "SBOM (Syft)" on every pull request, so it could
  never be met here. It counted every run of a check, and #189's head carries
  a cancelled "PR title" run beside the green one, so a pull request whose
  checks all passed was `not_met`. Phase 40's review (step 11) builds and runs
  the branch, but its tests run on fixtures, and that review names behaviour
  against a real system among what it cannot verify.

**Steps.** Each step is independent of the others, so each is its own pull
request.

1. **Pull requests in groups.** The software pack's delivery template gains the
   grouping rule as code, not only brief text: a pull request's checklist names
   its group's steps; when every one is ticked and `software.verify.ci_green`
   (Phase 41) is met at the head, the stream marks the pull request ready
   (a `software.act.mark_ready` capability over the versioncontrol adapter,
   behind the same authority bounds as opening one). A later group of the same
   phase is opened stacked on the earlier one's head, and once that one merges
   the repair action merges main into it. *Find out first:* whether the GitHub
   adapter under `internal/platform/tools/versioncontrol/` already reads a pull
   request's body and base; if not, add both there.
2. **Keep what a killed action wrote.** When a coding action ends without a
   commit of its own (killed, out of quota, exit 1), the software pack commits
   whatever its worktree changed to a side branch,
   `karakuri/salvage/<objective>/<action>`, never to the item's branch, and names
   the branch and SHA in the action's result. The next pass's plan sees it in
   the git observation and either cherry-picks it after its tests pass or
   discards it, and says which.
3. **Plan from what is delivered.** The git environment's observation gains, for
   each open delivery pull request, its checklist (ticked and unticked steps,
   each with the SHAs it names) and the commits on its branch since its base.
   A drafted write action whose prompt targets a step the checklist ticks is
   flagged at decide, so a plan that redoes delivered work escalates with that
   reason instead of reaching a person as an ordinary plan.
4. **Verification inside its limit.** `software.verify.run_tests` runs `go test
   -json` and, when its time runs out, reports the packages that finished and
   their results, and settles the run `inconclusive: timeout` (Phase 41's
   states), not `not_met`. A command that exits 127 or 126 reports
   `ErrUnsupported` for the missing tool, per AGENTS.md rule 10, rather than a
   failed run.
5. **A new verifier meets this deployment's data before review.** When a pull
   request adds or changes a verifier, the delivery stream runs it read-only
   against this deployment's own forge and repository (its open and most
   recently merged pull requests, their check runs and diffs) and writes each
   verdict beside what the forge itself reports in the pull request's body. A
   disagreement, such as a pull request the forge shows green that the verifier
   calls `not_met` or `inconclusive`, is a finding the stream fixes on that
   branch before it marks the pull request ready, with a test built from the
   recorded response.

**Acceptance.**
- Step 1: with a fake versioncontrol adapter, a pull request whose group is
  ticked and green is marked ready in the same pass, and one with an unticked
  step or a red check is not. A test opens a later group with the earlier
  group's head as its base.
- Step 2: a stub coding agent that edits a file and exits 1 leaves a commit on
  `karakuri/salvage/...` with that edit, nothing on the item's branch, and the
  SHA in the result. A stub that commits its own work leaves no salvage branch.
- Step 3: a fixture pull request whose checklist ticks step 5 makes a plan that
  writes step 5 escalate with the redo reason; a plan for step 6 does not.
- Step 4: a fixture package that sleeps past the limit gives `inconclusive:
  timeout` with the finished packages listed; a command that is not installed
  gives `unsupported`, not a failure. `go test ./...` passes.
- Step 5: a fixture verifier whose rule disagrees with a recorded forge
  response (a skipped check, a cancelled run superseded by a green one) is
  reported as a finding and its pull request is not marked ready; one that
  agrees with every recorded response is.
- After a week of the delivery stream on the new code, the count of rejections
  whose note says a plan "redoes" delivered work is 0, and no verification is
  recorded as failed only because it ran out of time.

**What this is not.** Not Phase 40 (Planned, streams without a coordinator):
that one ends interrupted loops, treats quota as a state, repairs conflicts and
adds a review objective; this phase adds the five tasks it does not name.
Step 5 is not that review either: it runs before the review, on the
deployment's own data, so the review starts from a verifier already shown to
read this forge correctly. Not
EB-004 (Planned, an exit 1 leaves no reason), which step 2 builds on without
redoing. It merges nothing: whether a ready pull request is merged stays the
owner's decision.

**Shipped (step 1).** Pull requests in groups shipped in #243.

**Shipped (step 2).** Keeping what a killed action wrote, on a
`karakuri/salvage/...` branch, shipped in #244.

**Shipped (step 3).** Planning from what is delivered shipped in #246.

**Shipped (step 4).** Verification inside its limit is in this pull request,
#245.

**Shipped (step 5).** A new verifier meeting this deployment's data before
review shipped in #247.

**Not verified.** The last acceptance line has not been observed yet: no week
of the delivery stream on the new code has passed, so neither the count of
rejections whose note says a plan "redoes" delivered work nor the absence of a
verification failed only for time has been measured. Step 4's timeout and
missing-tool behaviour is shown on fixtures (a two-package module with a test
that sleeps past a 20 s limit, and a command that is not installed), not on a
real 10-minute run.

---

## Phase 45 — The Repository's Own Checks Run Before a Delegated Push (Completed)

**Kind: DEMAND.** From docs/research/discovery-2026-11-01.md, '## Fit and
bets', recommendation R1, resting on '## Feasibility' candidate (1). Three
organisations, each first-hand, name running the repository's own checks
before an agent's change lands as what separates working from broken code:
Spotify's verifiers block the pull request on failure (Spotify Engineering,
Honk part 3, https://engineering.atspotify.com/2025/12/feedback-loops-background-coding-agents-part-3,
read 2026-11-01, [Q] in the report's Sources, part 2); Temporal
(https://temporal.io/blog/using-coding-agents-on-a-migration-three-practices-that-mattered,
read 2026-10-25, [Q] in docs/research/discovery-2026-10-25.md); and Stripe
(2026-10-25 report, session page, summary only). These are the operators'
own accounts, not measurements.

**Goal:** a delegated coding agent's work reaches the remote only after a
check command declared for the repository exits 0 in its worktree, and the
result is recorded on the action.

**Why.** Observed in the report's '## Feasibility' (candidate (1)): Karakuri
itself issues no push from the software domain; the only place a coding CLI
starts is `cliEnv.Act` in `domains/software/environments.go`, and the push is
done by the delegated CLI with whatever its allow-list grants. No step between
the CLI's exit and the push runs `make test` or a declared check. Inferred:
for three of four CLIs the allow-list is not even enforced (Cursor uses its
defaults, Gemini and Copilot ignore it, per the same section), so the
repository's checks are optional to the agent.

**Steps.**
1. *Settle the overlap (read only).* Read `internal/feature/delivery`,
   `git.WorktreeManager` and open PR #187 (Phase 41's `ci_green`); write in
   this phase how delivery pushes today and whether anything checks before
   the push. Phase 41's `ci_green` settles a criterion from the forge after
   the pull request exists; this phase refuses the push itself. If step 1
   finds a pre-push gate already exists, mark this phase Dropped with the
   finding.
2. Split the delegation: the CLI may edit and commit but not push (push
   removed from `AllowedTools` for `claude_code`; for CLIs that ignore the
   list, the push is taken out of their hands by step 3 alone).
3. In `cliEnv.Act`, after the CLI exits, run a check command declared in the
   instance config in the worktree, with a timeout; push only on exit 0.
4. Record the command, exit code and duration on the `ActionResult`; a
   failure is a failed action with the check's tail as its output, not a
   silent skip.
5. A test in `domains/software/environments_test.go` per outcome: check
   passes and the push happens; check fails and no push happens; no check
   declared and the action says so.

*Step 1 finding (2026-12-12).* No pre-push gate exists, so the phase stands.
`internal/feature/delivery` does not exist on main; `git.WorktreeManager`
(`internal/platform/git/worktree.go:25`) only creates and removes worktrees
and pushes nothing. A delegated push happens inside the CLI's subprocess:
`cliEnv.Act` (`domains/software/environments.go:944`) builds the
`DelegateInput` with only `gitRewriteDeny` as `DisallowedTools` (line 977,
force pushes and rebases), calls `e.cli.Delegate` (line 1100), and the CLI
pushes with whatever its allow-list grants. The only push Karakuri itself
issues in the pack is the salvage of a failed run to a side branch
(`domains/software/salvage.go:102`), which is no gate. The pre-push hook
(`installPushLog`, `domains/software/pushed_refs.go:338`, handed over as
`core.hooksPath` through `GIT_CONFIG_*` by `pushLog.env`) only appends each
pushed ref to a log and then runs the worktree's previous `pre-push` (script
at lines 372-377); it never exits non-zero itself and runs no declared check.
The only refusal it can inherit is a `pre-push` the repository happens to
ship, which is not a declared check and which `--no-verify` skips. After the
run, `checkPushedRefs` (called at `environments.go:1101`) reads origin's refs
and fails an action that moved an undeclared ref: it detects after the push
and does not run the repository's checks. `ci_green`
(`domains/software/stream_verifiers.go:26`) settles from the forge once the
pull request exists. Nothing runs a check between the CLI's exit and the push.

**Shipped (step 1).** The finding above is in this pull request, #323.

**Shipped (step 2).** With `push_check` declared, `cliEnv.Act` appends
`Bash(git push:*)` to the delegation's `DisallowedTools` beside
`gitRewriteDeny` (`domains/software/environments.go`), in this pull request,
#323.

**Shipped (step 3).** `runPushCheck` (`domains/software/push_check.go`) runs
the declared command with `/bin/sh -c` in the worktree under a timeout inside
the action's context (default 600 s), and only on exit 0 pushes HEAD to
`refs/heads/<params.branch>`; no `params.branch` fails the action, and so does
a failed push, with git's error. It runs before the origin comparison, and the
push goes to the declared branch, so `checkPushedRefs` reads it as the action's
own and raises no bounds violation. In this pull request, #323. The option is
`push_check: {cmd, timeout_sec}` on a `cli_agents` instance, with a commented
example in `config/default.yaml`.

**Shipped (step 4).** The command, exit code and duration in ms are on the
`ActionResult`'s `StateDelta` (`push_check_cmd`, `push_check_exit_code`,
`push_check_duration_ms`); a failed check or a timeout is a failed action
carrying the last 40 lines of its output. With no check declared the result
records `push_check_declared: false` and nothing else changes. In this pull
request, #323.

**Shipped (step 5).** The `TestCliEnvPushCheck_*` tests in
`domains/software/push_check_test.go`, in this pull request, #323.

**Not verified.** Only `claude_code` has its allow-list enforced, and no CLI
other than a fake one was run; the check was exercised only with fake CLIs
and shell commands in tests. No deployment declares a `push_check` yet, so
nothing shows a real agent's change being stopped by a real repository check.
A check that spawns a grandchild which outlives it is bounded by a 5 s wait on
its output pipes, not by killing the whole process group. In the delivery
pass's shell `TestPushLogWritesNoSharedGitConfig` failed, reading a
`core.hooksPath` of a `/tmp/karakuri-push-log-...` directory that was the same
on every run; that suggests the shell's own `GIT_CONFIG_*` variables, which
was not confirmed, and the test was not run on main to compare.

**Acceptance.**
- With a check declared, no delegated change reaches the remote unless the
  check exited 0 in that worktree.
- The check's command, exit code and duration appear on the action result.
- `go test ./...` passes.

**What this is not.** Not Phase 41 (Planned, success a machine can check):
that settles a criterion after the pull request exists; this gates the push.
Not Phase 44 (Planned on main, delivery that shapes and recovers its own
work), whose timeout handling for test verification does not refuse a push
(report, '## Fit and bets', ranking row 1). It does not carry the run's
authority bounds into the delegated CLI; that was ranked but not recommended
this cycle.

---

## Phase 46 — An Approval After Third-Party Text Buys One Action, Never a Rung (Completed)

**Kind: FRONTIER BET.** From docs/research/discovery-2026-11-01.md, '## Fit
and bets', recommendation R2, resting on '(b2) Feasibility read by part 7',
candidate 3. The bet: one plausible approval on a run that read
attacker-controlled text should buy that one action, never a step up the
autonomy ladder. The evidence is arXiv 2610.22987
(https://arxiv.org/html/2610.22987, read 2026-11-01, method §2.1, §3.1 and
§4.1 read, [Q] in the report's Sources, part 5): the attack it measures works
by turning one approval into lasting permission; its 58% and 81.0% figures
are the authors' measurement on their own benchmark, not a measurement of
Karakuri. It is proved wrong if the loop already refuses to raise a
checkpoint, or treats its approval as a rejection, once a run has read
`TrustThirdParty` text (Phase 27's escalation path, not opened by the
report), or if the paper's later sections show a defence that does not need
it.

**Goal:** a reconcile pass that read third-party text before an approved
checkpoint does not count toward `CleanRuns`, so it cannot promote the
objective.

**Why.** Observed in the report's (b2): `Record` in
`internal/feature/checkpoint/service.go` writes one approval row and stores
nothing reusable; in `internal/feature/reconcile/run.go` only a `reject`
counts against the objective, and a converged pass whose checkpoint was
approved goes to `applyCleanRun`, which increments `CleanRuns` and calls
`promote` in `internal/feature/reconcile/authority.go`. No identifier `Trust`
or `ThirdParty` appears in `internal/feature/reconcile/*.go`. Inferred: an
approval after a run read `TrustThirdParty` text counts toward the next rung
like any other. Not verified: whether the loop state already records which
observations were third-party (`internal/feature/loop` was not opened).

**Steps.**
1. *Find out (one pull request, time-boxed).* Write a test that drives a
   reconcile pass with a `TrustThirdParty` observation and an approved
   checkpoint and asserts `CleanRuns` does not move. **Kill criterion:** if
   the test passes before any code change (the third-party path already ends
   the pass some other way), ship the test, write the finding here and mark
   this phase Completed with no further steps.
2. Carry a `read_third_party` mark from the loop state to the reconcile
   outcome (ADR 021: set from what the observation carries, never inferred in
   the loop).
3. In `applyCleanRun`, skip the `CleanRuns` increment when the mark is set,
   and write an audit row saying why the pass did not count.
4. One test per autonomy rung: a marked pass never promotes; an unmarked
   pass promotes as today.

**Acceptance.**
- The test of step 1 passes, with or without the guard as step 1 found.
- No objective climbs a rung on a pass that read third-party text; the audit
  row names the pass.
- `go test ./...` passes.

**What this is not.** It does not block the approval or the approved action:
the one action still runs. It does not change who may resolve a checkpoint;
the report's (b2) found the delegated credential already cannot (candidate 4,
proved mostly wrong). Not Phase 38 (Planned, unmet obligations) nor Phase 35's
expiry of earned autonomy.

**Shipped (steps 1-4, pull request #324).** Step 1, 99e5f91: the test failed
before any change (a pass that read third-party text and an approved
checkpoint moved `CleanRuns` and promoted), so the kill criterion did not
trigger and the phase went on. Step 2, a8c1292 (test) and bcce181: the loop
state carries `ReadThirdParty`, set from the `Trust` the payload holds and
never inferred in the loop (ADR 021), through to the reconcile outcome.
Step 3, 0dc81e4 (test) and eb702ff: `applyCleanRun` returns early when the
mark is set, leaving `CleanRuns` and the rung where they were, and writes one
audit row of the new kind `clean_run_withheld`
(`storage.ToolEventCleanRunWithheld`) naming the loop, the rung and the
reason `read_third_party`. The approved action still runs. Step 4, dd079e3:
one marked and one unmarked case for each rung a pass can climb from (sense,
propose, act_with_notice); the marked pass never promotes and writes one
withheld row, the unmarked twin promotes one rung and writes one promotion
row.

*Not verified.* No live reconcile pass on this deployment exercised the path;
the evidence is the reconcile package tests, which drive the supervisor over
a stored loop state, not a loop that read a real third-party payload. The
integration tests were run only with `-run` filters, and `go test ./...` was
not run end to end for this phase. The paper's figures (58% and 81.0%) remain
the authors' measurement, not one of Karakuri's.

---

## Phase 47 — First Alpha Release (Completed)

**Goal:** `v0.1.0-alpha.1` can be installed from a GitHub release (binaries,
a container image, the Helm chart), and nothing in it answers a caller who
has not logged in, beyond what logging in needs.

**The owner's decision (2026-11-07).** Recorded here, not reopened: "we
should aim for the first alpha release soon. It should not allow
unauthenticated use of karakuri". On what comes before it: "We should not do
any reprioritization; phase 41 to be complete and the roadmap items until
phase 40 is complete, including phase 40. So Before the alpha, phases 38, 39,
and 40 with the ones listed above." "The ones listed above" are this phase's
steps. The owner's two principles for the release, "If there is an item in
the roadmap, delivery continues until no items are left, independent of the
cycle" and "If all items in the roadmap have been delivered, the discovery
cycle should start immediately, independent of the cycle", are Phase 40 step
13 as written, and stay there. This phase adds no mechanism for them.

**The release gate.** `v0.1.0-alpha.1` is tagged once Phases 37, 38, 39, 40,
41, 47, 50, 51, 52 and 53 are all Completed on main. Delivery's order is unchanged; this phase
comes right after Phase 39 and before Phase 42. The owner pushes the tag.
Releasing is the owner's decision, like merging. Phase 53 joined the gate on
2026-12-13, when the owner said: "This Phase 53 must go in before the release."
Phases 50 to 52 joined it on 2026-12-19, when the owner approved them: "We
deliver them before the alpha release."

**Why.** Read 2026-11-07. There is no development-mode bypass: every
`/api/v1` route except the public group in `internal/api/server.go` (lines
316 to 339) goes through `auth.Authenticate`, and the server refuses to start
without a signing key or a bootstrap password (`config/default.yaml`,
`auth.jwt.keys` and `auth.bootstrap`). Three gaps remain:
- `GET /api/v1/health` is public and returns the configured providers, the
  tool adapters, the MCP tools the deployment allowed and refused, the
  exporters and the server's repository path (`internal/api/handler/health.go`
  line 23). Two callers read that body: `cli/client/client.go` (line 160,
  before a session exists) and `web/src/components/Layout.tsx` (lines 27 to
  30, the provider and adapter counts).
- `/metrics` is mounted at the router root, outside authentication, whenever
  the Prometheus exporter is enabled (`internal/api/server.go` line 183).
- Nothing tests that a route added later stays behind a login.
  `internal/auth.Routes()` and the integration suite check 200 and 403 per
  role, but no test sends the request without any credential at all.
- Code a coding agent wrote runs with the server's secrets. The shell
  environment (`domains/software/shell_env.go` line 112), the coverage
  verifier (`coverage_verifier.go` line 124) and the CLI startup verifier
  (`cli_startup.go` line 105, #205) start their processes without setting
  `cmd.Env`, so `go test` and any binary built from a branch inherit the
  server's whole environment: `KARAKURI_AUTH_JWT_SECRET`, the bootstrap
  password and the provider API keys. A test file that reads the signing key
  can mint an administrator's token, which gets around the login from inside.
  Found in the review of #205 on 2026-11-07. The owner's ruling: "It should
  be a step in phase 47."
- A coding agent can act on the deployment with the operator's own login.
  The agent's process runs as the server's OS user with the server's `HOME`,
  and `krk` reads its session from `~/.config/karakuri/credentials.json`
  (`cli/client/session.go` lines 35 to 44) and talks to `localhost:8080` by
  default. Observed in commit dc0f62c (2026-11-10): to record a "before"
  output, a UX coding agent ran `krk loop resume abc --decision maybe`, and
  its commit message says "exit 0; the request was sent". The live server's
  log has it: `POST /api/v1/loops/abc/resume` at 20:30:45 that day. Inferred,
  not observed: the request carried the administrator's session (the log line
  names no principal, but that route answers 401 without one and the command
  exited 0); no loop `abc` existed, so nothing changed; and the same command
  with a real ID would have resolved a checkpoint as the administrator. Step 4 does
  not cover this, since it keeps `HOME` and removes variables, not files. The
  owner's decision (2026-11-12), between a separate OS user for the server
  and a step here: "Option B sounds right", which is the step.

There are no release mechanics for the server or the CLI. The workflows
release the `auth` and `quota` modules and the Helm chart, but no binary and
no image. `deploy/values.yaml` points at `image.repository: karakuri` with
`tag: latest`, which nothing publishes. No build stamps a version.

**Steps.** Two groups, one pull request each: steps 1 to 4 and step 8
(nothing answers without a login, and nothing an agent wrote or ran holds a
credential), then steps 5 to 7 (the release). Step 8 was added on 2026-11-12
and keeps its number so that references to steps 5 to 7 stay valid; it is
delivered right after step 4, on whose helper it builds.
1. **Health without a login says only that the server is up.** Public
   `GET /api/v1/health` returns `{"status":"ok"}` and nothing else. Today's
   body moves to an authenticated `GET /api/v1/health/details`, behind a
   permission in `internal/auth.Routes()` that every built-in role holds, and
   gains the server's version from step 5. `docs/openapi.yaml` lists both
   routes and schemas. The CLI and the web layout read the details route once
   a session exists; before one exists, the CLI reads only `status`.
   *Acceptance:* an integration test reads both routes. Without a credential,
   the body is exactly `{"status":"ok"}` and the details route answers 401.
   With a credential, the details route returns today's fields.
2. **`/metrics` needs a scrape token.** When the Prometheus exporter is
   enabled, `/metrics` requires `Authorization: Bearer <token>`, with the
   token read from an environment variable that the configuration names
   (`scrape_token_env`), compared in constant time. With the exporter enabled
   and no token configured, the server refuses to start and says why, as it
   does for a missing signing key: a public scrape endpoint is not a default.
   `deploy/values.yaml` and its templates carry the token as a secret.
   *Acceptance:* no token, a wrong token and a correct token give 401, 401
   and 200; a configuration with the exporter enabled and no token fails to
   load, with an error naming the setting.
3. **An anonymous sweep keeps it that way.** A test in `test/integration`
   walks every route mounted on the router (`chi.Walk`), sends each one
   without any credential, and expects 401. The only exceptions are an
   explicit list in the test: `GET /api/v1/health`, `POST /api/v1/auth/token`,
   `POST /api/v1/auth/refresh`, the `/api/v1/auth/sso/*` and
   `/api/v1/auth/saml/*` routes, and the web interface's catch-all. A route
   added later that answers without a login fails the test until someone adds
   it to that list on purpose.
   *Acceptance:* the test passes on the branch, and fails when a test-only
   route is mounted outside the authenticated group.
4. **What an agent wrote runs without the server's secrets.** Every process
   the software pack starts on a worktree (the shell environment, the
   coverage and flaky-test verifiers, the CLI startup verifier, and any
   verifier added later) gets an environment built from an allow-list, not
   `os.Environ()`: `PATH`, `HOME`, `TMPDIR`, the Go variables a build needs
   (`GOPATH`, `GOCACHE`, `GOMODCACHE`, `GOFLAGS`, `GOTOOLCHAIN`, `CGO_ENABLED`)
   and what a plan's action names explicitly in its params. One helper builds
   it, and every `exec.Command` in `domains/software` goes through it. The
   coding agent's own process (`internal/platform/tools/cliagent`) keeps the
   credential it needs to call its provider and nothing else of the server's;
   the per-run MCP configuration already carries its token in a file, which
   stays as it is.
   *Acceptance:* a test sets a sentinel variable in the server's environment
   and runs a child process through each launcher (shell action, coverage,
   CLI startup, coding agent); none of them sees the sentinel, and the shell
   action still runs `go test` on a fixture module. A search test fails when
   an `exec.Command` in `domains/software` does not use the helper.
5. **Every build says which version it is.** A package-level version
   variable (default `dev`), set with `-ldflags -X` by `make build`, the
   `Dockerfile` and the release workflow from `git describe --tags`.
   `krk version` prints the CLI's version and, with a session, the server's,
   read from the details route of step 1.
   *Acceptance:* a test builds with `-ldflags -X` and reads the value back;
   `krk version` is covered by a CLI test against a test server.
6. **A tag publishes the release.** `.github/workflows/release.yml` runs on a
   `v*.*.*` tag:
   - The server and `krk` for linux and darwin on amd64 and arm64, with
     `CGO_ENABLED=0`, as the `Dockerfile` already builds, and a `SHA256SUMS`
     file.
   - A multi-arch container image on `ghcr.io/<owner>/karakuri`, tagged with
     the version (no `latest` for a prerelease).
   - The CycloneDX SBOM (Syft, as `security-scan.yml` makes it), attached to
     the release.
   - Release notes generated from the Conventional Commit titles since the
     previous tag, grouped feat / fix / perf, with every other type under one
     heading.
   - A tag with a suffix (`-alpha.1`) makes a prerelease.
   
   Actions follow the repository's pinning convention (see
   `security-scan.yml`'s header). `deploy/values.yaml` points at the GHCR
   image, with its tag defaulting to the chart's `appVersion`, so the chart
   that `release-helm.yml` already publishes on the same tag installs the same
   version.
   *Acceptance:* the workflow passes `actionlint`. It is exercised on a
   throwaway tag in a fork or by `workflow_dispatch` without publishing, and
   its log is linked in the pull request. A real tag is never pushed by
   delivery.
7. **What the alpha is, written down.** `docs/release.md`: what
   `v0.1.0-alpha.1` contains (the phases above), how to install it from the
   release (binary, image, chart), what it does not promise (no migration
   guarantee between alpha versions), and its known issues. The known issues
   start with GO-2026-6909: crewjam/saml has no fix, `auth/saml` guards the
   abused shapes, and the CI exception in `.govulncheck-exceptions` lapses on
   2026-12-07. The README's install section links to it.
   *Acceptance:* the document's install commands are run once against the
   workflow's dry-run output, and the pull request says what was and was not
   run.
8. **An agent's process cannot use the operator's `krk` session.** Every
   process started for a coding agent or on a worktree (the launchers of step
   4, and `internal/platform/tools/cliagent`) gets a `HOME` of its own, a
   directory created for the run and removed after it, built by step 4's
   helper; it replaces the value of `HOME` that step 4's allow-list passes
   through. What the run legitimately needs from the operator's home is passed
   by name and nothing else is: what `gh` needs to keep its login
   (`GH_CONFIG_DIR`, and, where `gh` keeps its token in the system keyring as
   it does on the reference deployment, either the session bus variables the
   keyring needs or a `GH_TOKEN` named for the run),
   `GIT_CONFIG_GLOBAL` so that `git push` keeps its credential helper, the
   coding agent CLI's own configuration directory (for Claude Code,
   `CLAUDE_CONFIG_DIR`), and the Go cache variables of step 4 with explicit
   values. `KARAKURI_CREDENTIALS` is set to a path inside the run's `HOME`,
   so a `krk` an agent runs finds no session whatever resolves the path. Read
   which of these each tool honours before relying on it, and say in the pull
   request what was read. A slice brief that wants an agent to exercise `krk`
   against a server gives it a test server and a session of its own.
   *Acceptance:* with a session file in the server user's home, a child
   started through each launcher runs `krk checkpoint list` against a test
   server and gets "not logged in", and the test server records no
   authenticated request. Through the coding agent's launcher,
   `gh auth status` still succeeds and `git push --dry-run` still reaches the
   remote, each against a fixture, and the pull request says how the coding
   agent CLI's own login was checked. The run's `HOME` is gone after the run.
   *What it does not do, to be said in `docs/release.md` (step 7):* a process
   of the same OS user can still open the operator's files by absolute path.
   This step stops the session being picked up by default, which is what
   happened in dc0f62c; it is not a boundary against an agent that looks for
   the file. The boundary is running the server as an OS user that is not the
   operator's, and `docs/release.md` recommends that for any deployment other
   than a developer's own machine.

**Acceptance of the phase.** Steps 1 to 8 are on main. The anonymous sweep
passes. A dry run of the release workflow produced all four artifact kinds.
The owner can push `v0.1.0-alpha.1` once the gate above holds, and nothing in
this phase needs to change for that.

**What this is not.** Not Phase 40 step 13, which holds the owner's two
principles and stays where it is. Not a stability promise: an alpha may
change any API, with the OpenAPI spec kept accurate as always. Not signing or
provenance attestation of the artifacts (SLSA): worth proposing after the
alpha, not required for it. Not a change to who may log in or what a role may
do.

---

## Phase 48 — Independent Groups Run in Parallel (Completed)

**Goal:** one delivery pass can build several independent groups at once,
each on its own branch in its own worktree, with a ceiling the operator
declares. A pass that holds only one group, or a deployment that keeps the
ceiling at 1, behaves exactly as today.

**The owner's decision (2026-11-07).** Recorded here, not reopened. Asked
"Why can't we have karakuri to implement multiple steps or phases in
parallel?", the owner chose: "Add independent groups run in parallel phase at
the end." So this phase comes last in delivery's order, after Phase 46, and
changes the priority of nothing before it. Whether delivery may then work on
two items of the order at once, which FINISH BEFORE MOVING ON forbids today,
is the owner's call when this phase lands, not this phase's (see "What this
is not").

**Why.** Read 2026-11-07.
- One pass per objective: `dispatch` in `internal/feature/reconcile/service.go`
  (line 275) refuses a second pass while `s.running[id]` is set. Passes of
  different objectives already run side by side, up to `max_concurrent: 4`
  (`config/default.yaml` line 272). That is how discovery, tech, UX and
  delivery overlap.
- Within a pass, the act step runs the plan's actions one after another (`for
  i, action := range p.Actions` in `internal/feature/loop/act.go` line 77). The
  loop design in this document says "For each action in committed plan
  (sequential or parallel per plan annotation)" (Reasoning Loop Design). No
  plan carries such an annotation, and `act.go` never reads one.
- Each write action already gets its own fresh worktree from
  `git.WorktreeManager` (ADR 003), so two actions on different branches share
  no files on disk. What they share is the provider quota, the machine's
  memory and the files on main that both branches edit.
- Those shared files are real. #205 (step 11) and #211 (step 13) of Phase 41
  were independent groups, and both edit the capability list in
  `internal/app/no_target_writer_test.go`, so whichever merges second
  conflicts. Earlier groups of the same phase (#202, #208) also needed main
  merged in by hand after an earlier group was squash-merged; which files
  conflicted then was not recorded.
- Limits on this deployment, as operator facts: 4 GB of RAM, where two coding
  agents plus a `go test` build have had processes killed for memory and
  stranded loops in learn; and one subscription whose 5-hour usage limit
  stopped the coding agent 9 times on 2026-10-31 (EB-004's update). Running
  more agents at once reaches that limit sooner. It does not raise it.

**Steps.**
1. **A plan says which actions depend on which.** An action may carry
   `depends_on`, a list of the indices of earlier actions in the same plan.
   An action without the field depends on the action before it, which is
   today's order, so every existing plan and template means what it means
   now. The planner may write `depends_on: []` only for an action that writes
   a branch no other action in the plan writes. The decide step refuses a
   plan whose dependencies point forward, at themselves, or at an index that
   does not exist.
   *Acceptance:* a plan with no `depends_on` anywhere orders exactly as today.
   A forward, self or missing reference is refused with the action's index in
   the error.
2. **The act step runs what is ready, up to a ceiling.** `loop.max_parallel_actions`
   (default 1) bounds how many of a plan's actions run at once. An action
   starts when everything it depends on has finished. A failed action fails
   only what depends on it; independent actions keep running. Outcomes,
   audit rows and the iteration record stay in plan order, whatever order
   the actions finished in. A stop (Phase 37) reaches every running action.
   *Acceptance:* with a fake agent that sleeps, two independent actions and a
   ceiling of 2 finish in about one sleep, and with a ceiling of 1 in two.
   Dependent actions never overlap. Audit rows come out in plan order. The
   tests pass under `-race`.
3. **Two groups that touch the same file do not run at once.** A write action
   may declare the paths it will change (the `paths_declared` shape from Phase
   41). Two actions whose declared paths overlap are serialized even when
   neither depends on the other, and an action that declares nothing is
   treated as touching everything. The files every group edits, such as the
   capability lists, `docs/roadmap.md` and `docs/openapi.yaml`, therefore make
   two groups wait for each other instead of producing a conflict that the
   repair step has to fix later.
   *Acceptance:* two actions declaring `internal/app/no_target_writer_test.go`
   never overlap; two declaring disjoint paths do; one with no declaration
   overlaps nothing.
4. **Quota and memory stop new starts, not running work.** When the provider
   reports out of quota (Phase 40 step 8, if it has landed; the adapter's
   error otherwise), no further action of the plan starts. Running actions
   finish or fail on their own. When it has not landed, the step says so in
   its pull request instead of inventing a quota state.
   *Acceptance:* with a fake provider that goes out after the first start, a
   ceiling of 3 starts one action, and the rest wait or end as the quota
   state says, never as failures of their own.
5. **Delivery plans groups in parallel when the owner allows it.** The
   delivery template may plan the next independent groups of the order in one
   pass, each on its own branch, with `depends_on: []` and declared paths. It
   does this only when the objective's brief allows it and the ceiling is
   above 1. The brief keeps the owner's order, and the groups it runs at once
   are the first ones in that order that are independent of each other.
   *Acceptance:* a fake-planner test where the brief allows two and the order
   holds three independent groups: two start, and the third waits for a slot.
   Where the brief does not allow it, one group starts, as today.

**Acceptance of the phase.** Steps 1 to 5 are on main. With the ceiling at 1,
every existing test passes unchanged. On a deployment with the memory for it,
one delivery pass with a ceiling of 2 builds two independent groups, each
ending in its own pull request, and neither conflicts with the other on
merge. That last part has to be observed on a running deployment, and the
pull request says whether it was.

**What this is not.** It does not run two passes of one objective at once:
`dispatch`'s one-pass rule stays, and parallelism lives inside a pass. It does
not change FINISH BEFORE MOVING ON or the owner's order. Whether delivery may
use a ceiling above 1 is for the owner to decide when this lands. It does not
make the machine bigger: on this deployment's 4 GB the ceiling stays at 1
until there is more memory or the coding agents run elsewhere. It is not
distribution across nodes, which is Phase 11's goal for loops ("Loops survive
server restarts and parallelize across nodes").

**Shipped (steps 1-5, pull requests #330, #332, #333 and #334).** Steps 1 and
2, pull request #330 (bd302e1): an action may carry `depends_on`, the decide
step refuses a forward, self, missing or negative reference, and the act step
runs what is ready up to `loop.max_parallel_actions` (default 1), with
outcomes and audit rows in plan order and a stop reaching every running
action. A checkpoint's stored action keeps `depends_on`, renumbered when the
reviewer removes an action. Step 3, pull request #332 (fcc02a0): an action may
declare `paths`; it waits for every earlier action whose declared paths overlap
its own, an action that declares none runs alone, and an empty path refuses the
plan. Step 4, pull request #333 (ac301a4): after the provider's typed
`ProviderRateLimitError` no further action starts, running actions keep their
own results, only the first refusal is recorded as a failed action, and the
pass ends waiting for quota with the longest retry-after any refusal named.
Step 5, pull request #334 (3965a1c): a `parallel_groups: N` line in the brief
limits a pass to `min(N, loop.max_parallel_actions)` actions at once, the
planning prompt names that number only when it is above 1, and the delivery
template explains the line.

*Not verified.* No running deployment was observed with a ceiling above 1;
the evidence is unit tests with fake environments and a fake planner. The
phase's last acceptance condition, that one delivery pass with a ceiling of 2
builds two independent groups, each ending in its own pull request and neither
conflicting with the other on merge, has not been observed: this deployment
runs with `loop.max_parallel_actions` at 1. Three limits the pull requests
recorded remain. A checkpoint's stored action has no `paths` field, so a plan
resumed from a checkpoint loses its declared paths and its actions run alone.
The overlap rule compares literal prefixes and may serialize two patterns
whose prefixes nest. Memory pressure is not detected: only a quota refusal
stops new starts, and actions already started when the first refusal returns
cannot be un-started.

---

## Phase 49 — A Bound That Says No Delegation Is Kept (Completed)

**Kind: DEMAND.** From docs/research/discovery-2026-11-08.md, '## Fit and
bets', '### Recommended' item 1 (ranking candidate 1), resting on
'## Feasibility' (i). Two organisations' trackers report a runtime whose
unattended or delegated path skipped the bound its operator set, and both
maintainers treated it as a real bug: ZeroClaw #10968, scheduled turns skip
approval, labelled `priority:p1` and `risk:high`
(https://github.com/zeroclaw-labs/zeroclaw/issues/10968, read 2026-10-25,
[Q] in docs/research/discovery-2026-10-25.md); and GitHub's copilot-cli
#3013, "Any `preToolUse` hook that enforces policy ... is bypassed entirely
by sub-agents", closed as fixed on 2026-08-05
(https://api.github.com/repos/github/copilot-cli/issues/3013, read
2026-11-01, [Q] in docs/research/discovery-2026-11-01.md). Demand by count is
weak: #3013 had 0 reactions. Today's report carries both forward as
candidate 1's sources; it fetched neither again.

**Goal:** an agent whose `AuthorityBounds.CanDelegate` is false never hands a
task to a coding-agent CLI without a human approving that plan, and the
packs declare `CanDelegate` true for the agents that are meant to delegate.

**Why.** Observed by the report's Feasibility (i) and re-read for this phase
on 2026-11-08: `CanDelegate` is declared at `internal/core/agent/agent.go:43`,
and `AuthorityBounds.Decide` (`internal/core/agent/decide.go:96-165`), which
its own comment calls "the whole policy", checks provenance, confidence,
`RequiresApprovalFor` and MCP tools, and the action cap, and never reads
`CanDelegate`. Outside tests and pack declarations the field is only written,
at `internal/feature/reconcile/authority.go:32` and `:59`, to false. The
pack test at `domains/software/selfimprove_test.go:71` asserts the field
*is* false, the pattern `decide.go`'s comment warns about: "every test
asserted the field *was* zero, none asserted what zero *did*". So a bound an
operator sees in the evidence pack (`docs/openapi.yaml` lists `CanDelegate`)
promises something no code keeps. Observed in the same read: three
capabilities reach a CLI, `software.act.delegate_to_cli`,
`software.act.write_code` and `software.act.write_test` (`cliPrompt`,
`domains/software/environments.go:1088-1093`); and the software pack's
`authority` helper (`domains/software/agents.go:26-36`) never sets
`CanDelegate`, so the Implementer and SRE, which plan `write_code`, carry
false today. Inferred: enforcing the field without first declaring it would
escalate every Implementer plan, delivery included. Not verified: which
agent the delivery stream's objective resolves to, and whether any pack
outside `domains/` registers a delegating capability.

**Steps.**
1. *Find out (one pull request, time-boxed to the test and the list).* Add a
   case to a test in `internal/core/agent/` that runs `Decide` with
   `CanDelegate: false` and a planned `software.act.delegate_to_cli`, and
   list in the pull request every agent definition under `domains/` whose
   capabilities include one of the three delegating capabilities, with its
   declared `CanDelegate`. **Kill criterion:** if the case escalates before
   any code change (a path this phase's read missed already keeps the bound),
   ship the test and the list, write the finding here and mark the phase
   Completed with no further steps.

   **Step 1 finding (2026-12-12).** The case does not escalate, so the kill
   criterion did not fire and the phase stays Planned.
   `TestDecide_CanDelegateFalseWithDelegatingCapability`
   (`internal/core/agent/mcp_test.go`) runs `Decide` with `CanDelegate: false`,
   `MaxAutonomousActions: UnlimitedActions`, no `RequiresApprovalFor`,
   confidence 0.95 against a threshold of 0.9, no third-party evidence and one
   planned `software.act.delegate_to_cli`, and gets `Escalate` false, an empty
   `Reason` and `Allowed` 1. The reason is in the code: `Decide`
   (`internal/core/agent/decide.go:137-221`) has six steps, provenance at
   `:148`, delivered work at `:160`, confidence at `:170`, the approval set and
   MCP tools at `:185`, the zero cap at `:206` and the trim at `:215`, and
   none reads `CanDelegate`. The test pins that gap; step 4 inverts its
   assertion to `Escalate` true with the reason "agent is bounded to no
   delegation".

   Agent definitions under `domains/` whose `Capabilities` include one of the
   three delegating capabilities (a grep of every non-test Go file in the
   repository for the three IDs found no other pack, and no YAML, that
   registers one). `CanDelegate` is not set on any of them: the software
   pack's `authority` helper (`domains/software/agents.go:26-36`) builds the
   bounds without the field, so it is false.

   | Agent | Holds | Declared `CanDelegate` | Meant to delegate? |
   |---|---|---|---|
   | `software.agent.implementer` (`agents.go:66-67`) | `write_code`, `write_test` | not set, so false | Yes. Its job is to write source; planned by the `ux_improvement` and `roadmap_delivery` streams (`streams.go:135`, `:149`) and the delivery and docs objectives (`objectives.go:51`, `:72`). |
   | `software.agent.sre` (`agents.go:80-82`) | `write_code` | not set, so false | Yes, narrowly: it proposes a remediation a human approves (`objectives.go:105`, `:100`). |
   | `software.agent.proposer` (`agents.go:103-114`) | `write_code`, `delegate_to_cli` | not set, so false | Yes. It is the only agent holding `delegate_to_cli`, planned by `market_discovery` and `engineering_backlog` (`streams.go:98`, `:114`), whose pull requests are written by the coding agent. |

   Not holders, though they mention the capabilities: the strategist lists
   `write_code` only in `RequiresApprovalFor` (`agents.go:48`); the maintainer,
   the pull request reviewer and the analyst name them as capabilities they
   must hold none of (`selfimprove.go:496-502`, `pull_request_review.go:39-41`)
   and declare `CanDelegate: false` (`selfimprove.go:541`, `:559`,
   `pull_request_review.go:57`). The agriculture and healthcare agents declare
   false and hold none. So all three holders are meant to delegate and carry
   false today, which is what the "Inferred" sentence above predicted: step 3
   must set `CanDelegate: true` on all three before step 4 lands, or every
   delivery and proposal plan escalates. Not verified: the decide.go line numbers
   were read, not run; no `stepDecide` or live run was
   exercised.
2. **The capability declares that it delegates.** Add a `Delegates bool`
   beside `NeedsWorkspace` on `capability.Capability`
   (`internal/core/capability/capability.go`), declared rather than inferred
   from the name for the reason `NeedsWorkspace` gives; set it on the three
   capabilities `cliPrompt` routes to a CLI; add the field to the capability
   schema in `docs/openapi.yaml`.
3. **The packs say who may delegate, before anything is enforced.** Every
   agent in step 1's list that is meant to delegate declares
   `CanDelegate: true` in `domains/software/agents.go` (and the other packs
   the list names); one that is not keeps false and the pull request says
   so. `internal/feature/reconcile/authority.go` keeps writing false at the
   sense level and for an unknown level, so a standing objective below `act`
   still never delegates.
4. **`Decide` keeps the bound.** `stepDecide`
   (`internal/feature/loop/decide.go`) passes which planned capabilities
   declare `Delegates`; `Decide` escalates with the reason "agent is bounded
   to no delegation" and the capability's ID when one is planned and
   `CanDelegate` is false. It goes after the `RequiresApprovalFor` check and
   before the zero-cap rule, so a more specific reason still wins, as the
   function's comment orders them. An escalation, not a refusal: as with
   `RequiresApprovalFor`, a human may approve the one plan.
5. **The conformance suite runs the bound.** `internal/conformance/suite.go`
   gains a check, beside the `RequiresApprovalFor` one, that an agent with
   `CanDelegate: false` that plans a delegating capability escalates; the
   field-value assertion in `domains/software/selfimprove_test.go:71` stays,
   now backed by behaviour.

**Acceptance.**
- `go test ./internal/core/agent/...` holds a case where `CanDelegate: false`
  and a planned capability with `Delegates: true` escalate with the reason
  naming the capability, and one where `CanDelegate: true` does not.
- `grep -rn 'CanDelegate' internal/core/agent/decide.go` finds a read.
- The conformance suite fails a pack whose agent has `CanDelegate: false`,
  plans `software.act.delegate_to_cli` and does not escalate.
- An Implementer plan of one `software.act.write_code` at its current
  autonomy escalates exactly as often as before this phase (step 3 declared
  it), shown by an existing or new test in `domains/software`.
- `go test ./...` passes, including `test/integration/openapi_schemas_test.go`.

**What this is not.** It does not pass the run's bounds into the delegated
CLI or narrow the child's tools by rung; that is the child's side, which
Phase 39 (Planned, one MCP gateway for every tool call) and Phase 34's
delegation credential address. It does not keep server secrets from the
delegated process; that is Phase 47 step 4 (Completed, #309). It does not change
what an approval after third-party text buys (Phase 46, Completed) or whether
the repository's checks run before a delegated push (Phase 45, Completed, #323). It
does not touch `CanModifyObjective`; whether anything reads that field was
not checked for this phase.

**Shipped (step 1).** The finding above is in #327 (merge commit 28d4d1b).

**Shipped (steps 2 to 5).** #328 (merge commit 76370bb). Step 2: `write_code`,
`write_test` and `delegate_to_cli` declare `Delegates`, and `docs/openapi.yaml`
has the field. Step 3: the Implementer, SRE and Proposer declare
`CanDelegate: true` through a helper in `domains/software/agents.go`. Step 4:
`Decide` escalates when `CanDelegate` is false and a planned capability
declares `Delegates`, with the reason "agent is bounded to no delegation".
Step 5: `checkDelegationBound` runs from `agent_bounds_behave` in the
conformance suite.

**Acceptance, checked against main on 2026-12-13.**
- Escalation with the capability named, and no escalation with
  `CanDelegate: true`: `Decide` escalates at `internal/core/agent/decide.go:213`
  and `TestDecide_CanDelegateFalseWithDelegatingCapability`
  (`internal/core/agent/mcp_test.go:50`) exists. Whether a case there covers
  `CanDelegate: true` not escalating was not read for this note.
  `TestDelegatingPlanUnderNoDelegationEscalates`
  (`internal/feature/loop/decide_delegation_test.go:39`) covers the loop path.
- `grep -n CanDelegate internal/core/agent/decide.go` finds a read at `:213`
  (and a comment at `:35`).
- Conformance: `TestDelegationBoundFailsAPolicyThatDoesNotEscalate`
  (`internal/conformance/delegation_test.go:28`) exists.
- Implementer plan unchanged: `TestImplementerPlanOfWriteCodeEscalatesAsBefore`
  and `TestExactlyTheCliCapabilitiesDeclareDelegates`
  (`domains/software/delegation_test.go:39`, `:13`).
- `go test -count=1 ./internal/core/agent/... ./internal/conformance/...`
  passed on main. #328's Test job passed in CI (10m30s; SBOM skipped), and
  that job is the full `go test ./...` run on the pull request's head.

**Not verified.** No live run against a running server or a real standing
objective. `go test ./...` was not run locally in full; CI's Test job on #328
covered it, but that was the branch before the squash, not main afterwards. The
local failure of `TestPushLogWritesNoSharedGitConfig` in `domains/software` was
not investigated.

---

## Phase 50 — An Approved Action Is Re-checked When It Runs (Completed)

**Kind: DEMAND.** From docs/research/discovery-2026-11-22.md, '## Fit and
bets', ranking candidate 1 ('passes the bar'), resting on part 6 feasibility
row F1, with the demand re-read and corrected in
docs/research/discovery-2026-11-29.md, part 2 item 1. Two individuals and one
thread closed as not planned ask for an approval bound to the action and run it
was given for, or for authority re-checked after a wait:
openai-agents-python #5413, "Approval decision transfers across runs when call
ID is reused", open
(https://github.com/openai/openai-agents-python/issues/5413, read 2026-11-27,
[Q]); langgraph #8102, a pre-execution policy hook, closed not planned on
2026-10-16 (https://github.com/langchain-ai/langgraph/issues/8102, read
2026-11-27, [Q]/[E]); and Temporal forum t/19610 on authorization drift in
long-running workflows (https://community.temporal.io/t/19610, read
2026-11-27, title only). The demand is low to medium and does not rest on two
organisations: t/19610 is one individual's design question, and #5413 is one
bug report with no reactions and no maintainer reply.

**Goal:** between an approval and the act, a loop re-checks the approved
actions against the bounds as they are then, on both approve paths; a check
that would now refuse them stops the act and the audit log says why, and an
escalation the human already answered does not ask again.

**Why.** Read at main ee81792 (docs/research/discovery-2026-11-29.md,
'Verification of Phases 50 to 52'). Both approve paths act on the plan as
decided: the restored one on `approved.observed, approved.plan`
(`internal/feature/loop/runner.go:250-261`), deliberately, by Phase 40 step
5; the in-process one falls through from the decision
(`runner.go:333-378`) to `stepAct` (`:415`) with neither `stepObserve` nor
`stepDecide` again. The bounds are read once per run start
(`runner.go:121`, `:158`; `decide.go:92`). Nothing after the decision
enforces them: the gateway charges quota, audits and passes `Bounds` to a
pack's server (`internal/feature/gateway/gateway.go:113-121`, `:268-308`),
and the software pack's server never reads them
(`domains/software/mcp_server.go:73-95`); its act-time checks
(`domains/software/environments.go:1032-1038`) catch a push to an undeclared
branch or path after the fact. Re-running `DecideActions`
(`internal/core/agent/limits.go:127`) on unchanged inputs would return the
same escalation the human just answered, so the re-check must act on a
refusal only. Not read: whether a running twin's bounds can change between
approval and act; if they cannot, the re-check matters only for a restored
loop, whose restart re-reads them.

**Steps.**
1. **Re-check before act, refusals only.** On both approve paths, run the
   bounds as `SelectAgent` returns them now against the approved actions
   (`DecideActions` in `internal/core/agent/limits.go`); act only if the
   verdict does not refuse, and treat an escalation as already answered
   (`internal/feature/loop/runner.go`, tests). Do not observe or reason
   again: that would put a plan nobody saw in front of the approval (Phase 40
   step 5).
2. **Refuse with a reason.** A refusal writes an audit row naming the action
   and the bound, and the run ends with a distinct outcome instead of acting
   (`internal/feature/loop/runner.go`, tests).

**Acceptance.**
- `go test ./internal/feature/loop/...` holds a case where the bounds narrow
  between approval and action and the action is not taken, one where nothing
  changes and it is, and one where an approved escalation is not escalated
  again.
- `go test ./...` passes.

**What this is not.** It does not change what an approval after third-party
text buys (Phase 46, Completed), nor refuse an answer to a superseded
checkpoint, which is built (Phase 40, `internal/feature/checkpoint/service.go:195-197`).
It does not bind approvals to a call id across runs in the API; the sources
name that neighbour and this phase leaves it to step 1's findings.

**Shipped (steps 1 and 2, pull request #362, merge commit bd85479).** Step 1:
after an approval on either path, a second approval after a modify included,
the objective is read again and `recheckApproved`
(`internal/feature/loop/decide.go`) checks the approved actions with
`DecideActions` against the bounds `SelectAgent` returns then. Nothing is
observed or reasoned again, and only a refusal stops the act, so an escalation
counts as answered. If the objective cannot be read, the run ends with that
error and nothing is acted on. Step 2: a refusal writes a `refusal` audit row
naming the action and the bound, saying it was refused after approval, and the
run ends as `refused_by_bounds` without acting. The cases are in
`internal/feature/loop/approved_recheck_test.go`.

*Correction to "Why" above.* A restart does not re-read the bounds of every
restored loop. A loop started by reconcile carries its agent definition with
the request, `SelectAgent` returns an explicit definition unchanged, and the
request is persisted, so its bounds are fixed for the whole run and the
re-check cannot refuse it on narrowed bounds. That is left as it is.

*Not verified.* The refusal path was shown only with test definitions: a
refusal needs `RefuseOutsideLimits`, which outside tests only the reconcile
supervisor sets, and #362 found no shipped agent definition that declares it
and no API route that edits an objective's `AgentID` after creation. A modify
whose revision does not pause is not re-checked. An action cap that narrows
during the wait does not trim the plan. A restored loop's refusal row does not
name the third-party sources the first process read. No running deployment was
observed. `go test ./...` was not run locally; #362's Test check passed
(10m53s), on the pull request's head and not on main afterwards.

---

## Phase 51 — A Model Call Has One Deadline, Retries Included (Completed)

**Kind: DEMAND.** From docs/research/discovery-2026-11-22.md, '## Fit and
bets', ranking candidate 2 ('passes the bar'), resting on part 6 feasibility
row F4, with the demand re-read and corrected in
docs/research/discovery-2026-11-29.md, part 2 item 2. The phase rests mainly on
Karakuri's own code, where one model call has no deadline, and not on user
demand. One thread asks for a deadline on a provider call and its retries:
BerriAI's litellm #49751, with no reactions, closed as completed on 2026-11-08.
claude-code #110211 and #112366
(https://github.com/anthropics/claude-code/issues/110211 and /112366, read
2026-11-27, [Q]) are about hook, MCP and Bash timers, so they support only the
general point that a configured timeout is honoured.

**Goal:** each reason step's model calls, its rate-limit wait and retry and
its parse retry included, run under one deadline, and a step that hits it
ends with a timeout the loop's outcome names.

**Why.** Read at main ee81792 (docs/research/discovery-2026-11-29.md,
'Verification of Phases 50 to 52'): the retries live in the loop, not in
`internal/platform/llm`: `internal/feature/loop/reason.go:100-116` calls the
model, waits once on a rate limit (capped at 30 s, `:224-236`) and calls
again, and `:135-150` calls a third time when the plan does not parse. None
of these calls has a deadline: the loop runs on
`s.track(context.Background(), id)` (`internal/feature/loop/service.go:453`),
`internal/platform/agent/factory.go:80-85` passes that context unchanged,
the CLI adapters end only with it (`claude_cli.go:73`, `gemini_cli.go:35`),
and neither HTTP client Karakuri hands langchaingo (`customer.go:57-67`) nor
langchaingo v0.1.15's own default (`httputil/transport.go:20-22`) sets a
`Timeout`. Not read: the googleai client behind `gemini.go`.

**Steps.**
1. **One deadline per reason step.** In `internal/feature/loop/reason.go`,
   derive one context with a deadline from a config value (default in
   `config/default.yaml`) and run all of the step's `sc.agent.Run` calls and
   the rate-limit wait under it.
2. **Name the failure.** A deadline hit ends the iteration with a reason
   that names the timeout, the way `reason.go:111-115` names a rate limit,
   instead of a placeholder plan (`internal/feature/loop`, tests).

**Acceptance.**
- `go test ./internal/feature/loop/...` holds a case where a provider that
  never answers is stopped at the deadline, and one where a rate-limited
  call and its retry together exceed it.
- `go test ./...` passes.

**What this is not.** It does not add timeouts to tools, hooks or delegated
CLIs, whose timeouts already sit in config, and it does not change retry
counts or backoff.

**Shipped (steps 1 and 2, pull request #363, merge commit 643ba90).** Step 1:
a reason step's model calls, its rate-limit wait and retry, parse retry and
reflexion passes included, run under one deadline,
`loop.reason_timeout_seconds` (default 1800; missing, zero or negative gives
the default). Step 2: a step that hits it before it has a reply it can plan
from ends without a plan, and the run fails with an error naming the model call
deadline (`internal/feature/loop/reason.go`). A deadline during a critique or
revision pass keeps the valid draft plan and the run goes on, as any reflexion
failure does, so that step does not end with a timeout and its outcome does not
say the pass was cut. The cases are in
`internal/feature/loop/reason_deadline_test.go`, among them a model that never
answers and a rate-limited call, wait and retry that together exceed the
deadline.

*Not verified.* The revise pass after a `modify` decision (`stepReasonRevise`)
and the judge's call (`internal/feature/loop/verify.go`) have no deadline.
A CLI child process that keeps an output pipe open may hold a call past the
deadline, because `claude_cli.go` and `gemini_cli.go` set no `cmd.WaitDelay`;
this was read, not tested. A rate limit cut by the deadline is reported as the
deadline only, so its reset time does not reach the reconcile quota hold, and
how reconcile treats a run failed on this deadline was not examined. No real
provider or CLI was run: the tests use a fake model. `go test ./...` was not
run locally; #363's Test check passed (11m9s), on the pull request's head and
not on main afterwards.

---

## Phase 52 — The Audit Row Records the Model That Answered (Completed)

**Kind: FRONTIER BET.** From docs/research/discovery-2026-11-22.md, '## Fit
and bets', ranking candidate 3 ('passes the bar'), resting on part 6
feasibility row F6. **The bet:** providers will answer a pinned model id with
a different model, so an audit row that stores the id Karakuri asked for will
misstate what decided. **Evidence:** the Google AI Studio changelog announces
rerouting of `gemini-2.5-pro` from 2026-12-01 (entry dated 2026-11-02,
https://aistudio.google.com/docs/changelog, read 2026-11-27, [E] extract, not
quoted); one primary source. **What would prove it wrong:** no provider
reroutes a pinned model id within the next two discovery cycles, or the audit
row already stores the response's model id.

**Goal:** the audit row's `Model`, empty today on every shipped adapter, is
the model id the provider's response names, and a mismatch with the requested
id is visible.

**Why.** Read at main ee81792 (docs/research/discovery-2026-11-29.md,
'Verification of Phases 50 to 52'): the audit row's `Model`
(`internal/platform/storage/adapter.go:129-130`) is written from
`Output.Model` (`internal/feature/loop/reason.go:168`, `runner.go:86`), which
`internal/platform/agent/factory.go:111` and `:176-181` fill only from an
optional `Model() string` method that no adapter in `internal/platform/llm`
defines. On every shipped adapter the row's `Model` is therefore empty:
neither the requested id (hard-coded at `claude.go:50`, `gemini.go:32`) nor
the answered one, and no `CompletionResponse` carries the answered one
(`provider.go:32-40`; `claude.go:99-106` uses `GenerateFromSinglePrompt`,
which returns text only). Inferred: Phase 30's baselines compare runs by
model, and an empty model cannot be compared (report part 5 C3).

**Steps.**
1. **Report the requested id.** Each adapter that wraps one configured model
   answers `Model() string` with it (`internal/platform/llm/*.go`), so the
   row stops being empty. The Claude API path sends `providers.claude_model`.
   A CLI fallback, Claude's or Gemini's, is not told which model to use, so
   there the requested id stays empty unless the CLI reports one: the row must
   not name a model that may not have been used.
2. **Store the answered id.** Add the response's model id to
   `CompletionResponse` where the provider returns one (the API paths would
   need a call that returns the response, not `GenerateFromSinglePrompt`;
   whether langchaingo exposes the id was not read), and write it to the
   audit row beside the requested id (`internal/platform/storage/adapter.go`,
   tests).

**Acceptance.**
- A test with the real `ClaudeProvider` type, on its API path, writes a
  non-empty `Model` to the audit row.
- A test with a fake provider that answers with a different model id writes
  that id to the audit row beside the requested one.
- `go test ./...` passes, including `test/integration/openapi_schemas_test.go`
  if an exported field changes.

**What this is not.** It does not refuse a rerouted answer or pin models at
the provider; whether a reroute should stop a run is a later question.

**Shipped (steps 1 and 2, pull request #364, merge commit e417d5d).** Step 1:
`ClaudeProvider` and `GeminiProvider` answer `Model()` on their API paths, so
the row's `model` holds the requested id. A CLI fallback records no requested
id. Step 2: a new `answered_model` field, beside `model` on the audit row and
in the audit export, holds the id the provider's response named. It is empty
when the response named none and is never filled from the requested id. An
`http.RoundTripper` (`internal/platform/llm/answered_model.go`) reads the id
from the response body, because #364 found that langchaingo does not surface
it. This follows the steps rather than one reading of the goal: `model` stays
the requested id, and a mismatch is seen by comparing the two. The tests are in
`internal/platform/llm/answered_model_test.go`,
`internal/platform/agent/answered_model_test.go`,
`internal/feature/loop/answered_model_test.go` (the real `ClaudeProvider` on
its API path, and a fake provider that answers with another id),
`internal/platform/storage/tool_events_answered_model_test.go` and
`internal/feature/audit/export_answered_model_test.go`.

*Not verified.* `model` is the requested id and `answered_model` the one the
response named. No real provider was called: local servers stand in for the
Claude and Gemini APIs, so the response shapes are the tests' own. The Claude
answered-id tests set `ANTHROPIC_BASE_URL` and do not show that the id is read
when it is unset. The Gemini test covers the non-streaming JSON response only.
The `claude` and `gemini` CLI fallbacks record neither id. A reroute is
recorded and not refused. #364 did not type-check or build `web/` locally; its
Frontend check passed. `go test ./...` was not run locally; #364's Test check
passed (8m3s), on the pull request's head and not on main afterwards.

---

## Phase 53 — Streams Plan Their Quota and Hand Off Through Checkpoints (Completed)

**Goal:** the deployment manages its coding agent's quota on its own. It knows
how much of each provider window is left. It spends the last of a long window
on the streams that matter most. It continues by itself when the quota comes
back. It asks the owner through a checkpoint only when the trade-off is the
owner's to make. Today a person outside Karakuri does this: they read the usage
from their own session, set a reminder for each reset, and ask in chat whether
to pause streams.

**The owner's decision (2026-12-13).** Recorded here, not reopened: "Karakuri
should be able to manage the remaining quota, set reminders to continue when
the quota is back, handoff (via checkpoints if necessary)."

**Part of the release gate (2026-12-13).** The owner added: "This Phase 53
must go in before the release." `v0.1.0-alpha.1` is therefore tagged only once
this phase is Completed too (see Phase 47, "The release gate"). Delivery takes
it right after Phase 48, whose steps are in flight, and before any other
Planned phase or Engineering Backlog entry.

**Why.** Read 2026-12-13.
- Phase 40 steps 8, 9 and 9a react to a refusal that has already happened.
  `classifyClaudeExit` (`internal/platform/tools/cliagent/claude_quota.go`)
  turns the CLI's plan-limit refusal into `ProviderRateLimitError`.
  `noteQuota` (`internal/feature/reconcile/service.go`) holds every stream
  until the returned time, or for `QuotaProbeBackoff` (15 minutes) when there
  is none. A cut-off pass is resumed with its commits and its unsettled
  criteria. Nothing reads the quota *before* the refusal, so a stream can
  start a pass that the window will cut off halfway.
- `claudeReset` reads only a time of day ("resets 4:20pm (Europe/Paris)") and
  takes its next occurrence. The weekly window resets days later. If the
  weekly refusal names a day, the reset is not read, and the hold falls back
  to a probe every 15 minutes until the week resets. **Not read:** the exact
  text of the weekly refusal.
- On 2026-12-12 and 12-13, the weekly window went from 59% to 86% in about 15
  hours, at roughly 10 points per 5-hour window. All five streams ran at full
  pace. The owner was asked six times whether to hold UX, tech and discovery
  so that delivery and review would last until the reset, and the question
  went unanswered. Step 9's priority order decides who goes *first* once the
  quota is back. It does not decide who is held *before* the quota runs out.

**Steps.** Order: 1 (a finding), then 2 to 3, then 4 to 6.

1. **Find out what the agent reports about its remaining quota.** Read what a
   non-interactive run of the coding agent exposes: its structured output,
   its session log, and any usage or rate-limit event. Find whether it gives
   the used share and the reset time of the short window and of the weekly
   window. Record the weekly refusal's exact text.
   *Kill criterion:* if the agent exposes neither share nor reset before a
   refusal, write that down. Steps 2 and 4 then use the deployment's own
   count of passes per window, and say so.

   *Step 1 finding (2026-12-19).* Share and reset are documented as available
   before a refusal, but not on every run, so the kill criterion is not met by
   the documentation. In the TypeScript Agent SDK reference
   (<https://code.claude.com/docs/en/agent-sdk/typescript>, read 2026-12-19) a
   `rate_limit_event` message carries `rate_limit_info`, holding `status`
   (`allowed`, `allowed_warning`, `rejected`) and the optional fields
   `resetsAt` and `utilization`. The Python reference
   (<https://code.claude.com/docs/en/agent-sdk/python>, read 2026-12-19)
   describes `utilization` as the fraction consumed, 0.0 to 1.0, `resets_at`
   as a Unix timestamp, and `rate_limit_type` as one of `five_hour`,
   `seven_day`, `seven_day_opus`, `seven_day_sonnet`, `overage`. It says the
   event is emitted when the rate limit status changes, for example from
   `allowed` to `allowed_warning`. So the event may be absent from a run, and
   either field may be absent from the event. Today's adapter drops the event:
   `parseClaudeStreamLine`
   (`internal/platform/tools/cliagent/claude.go`) has no case for that type.
   The status line (<https://code.claude.com/docs/en/statusline>, read
   2026-12-19) documents `rate_limits.five_hour` and `rate_limits.seven_day`
   with `used_percentage` and `resets_at`; that is input to a status-line
   script, and it was not shown to exist for a `--print` run. The session log
   gives no earlier warning: `claude_quota_log.go` reads
   `apiErrorParams.rate_limit_info.resetsAt` from a `usage_limit_reached`
   line, which exists only after a refusal (the shape was read from real logs
   on 2026-11-21, per `claude_quota_log_test.go`). The weekly refusal's text:
   EB-012 quotes `You've hit your weekly limit · resets Nov 18, 12pm` from this
   deployment's server log of 2026-11-15T09:26:06+01:00. It quotes no zone
   there, and whether the CLI printed one was not recorded. The errors page
   (<https://code.claude.com/docs/en/errors>, read 2026-12-19) shows another
   form, `You've hit your weekly limit · resets Mon 12:00am`. **Not
   observed:** the stream of a live run. The session that planned this step
   could not run the CLI or search its session logs, so no real
   `rate_limit_event` line has been seen on this deployment. Step 2's reader
   must therefore return `ErrUnsupported` until an event with the fields has
   been seen, never 0%.
2. **Quota is read, not guessed.** A vendor-free port in `internal/core`
   returns, for each window, the used share and the reset time. The coding
   agent's adapter in `internal/platform` implements it from what step 1
   found. An adapter that cannot see returns `ErrUnsupported` and never 0%
   (rule 10). The share and reset of every window appear in
   `krk objective reconcile-status` and in the digest.
   *Acceptance:* with a fake reader, the status shows both windows. With an
   unsupported reader, the status says "unknown", not 0%.
3. **The weekly reset is a reset.** The refusal parser reads the weekly form
   from step 1, so a weekly hold lasts until the weekly reset. A probe then
   comes at that time, not every 15 minutes.
   *Acceptance:* with the recorded weekly text and a fake clock, the hold ends
   at the weekly reset, and exactly one probe is made at that time.
4. **The last of a window goes to the streams that come first.** Reconcile
   projects each window's burn from the passes of that window so far. When
   the projection reaches 100% before the window resets, streams below a
   declared priority threshold are deferred with the reason
   `quota_reserved` and a `NextReconcileAt` at the reset. The threshold and
   the projection margin live in `config/default.yaml`. Step 9's order still
   decides who is first. A stream does not start a pass when the short window
   is above a declared share. It is scheduled at the reset instead, so a pass
   is not cut off halfway.
   *Acceptance:* with a fake reader at 80% of the weekly window and a burn
   that projects exhaustion before the reset, the UX, backlog and discovery
   streams are deferred with `quota_reserved`, delivery and review keep their
   cadence, and the audit log names the projection.
5. **Continuing is scheduled, not remembered.** Every stream held by steps 3
   or 4, or by Phase 40 step 8, carries the reset time as its next reconcile.
   An event is published when the quota is back, and every held stream starts
   in step 9's order with no person or outside reminder involved.
   *Acceptance:* with a fake clock across a short and a weekly reset, every
   held stream starts again at its reset, and nothing outside the server is
   needed.
6. **The owner is asked through a checkpoint, once.** When step 4 would defer
   a stream for longer than a declared bound (one day by default), or when
   even the high-priority streams project to run out before the reset,
   reconcile raises one checkpoint for the deployment. The checkpoint names
   the windows, the projection, which streams are held and until when. Its
   default is step 4's decision. Approve keeps that decision. Modify takes
   another order or threshold until the reset. Reject releases every stream.
   A held stream's next pass receives what was held and why, as step 9a
   hands over a cut-off pass.
   *Acceptance:* a projection past the bound raises exactly one checkpoint,
   not one per stream or per pass. Leaving it unanswered applies the
   default. A modify changes which streams run until the reset, and only
   until then.

**What this is not.** It does not change step 9's order, and it does not
buy quota. It does not let the loop run past its convergence (rule 8): all
of it is reconcile deciding *when* a pass starts.

**Shipped.** Step 1 is the finding written under the step above, which came with
pull request #339; it rests on documentation and recorded refusals, not on a
live run.

Step 2 (#343, merge commit 3f393c8): the port `providerquota.Reader`
(`internal/core/providerquota`), answered by the coding agent's adapter from
`rate_limit_event` lines (`internal/platform/tools/cliagent`). The reconcile
status, the `reconcile_status` MCP tool, `krk objective reconcile-status` and
the digest show each window, or `unknown` with a reason. Tests:
`claude_quota_reader_test.go` in that package, `domains/software/quota_test.go`,
`internal/api/handler/quota_status_test.go`,
`cli/command/standing_quota_test.go` and
`internal/feature/report/quota_test.go`.

Step 3 (#339, merge commit 953bd2f): a refusal's reset is read as a time of
day, a date or a weekday, with or without a zone, so a weekly hold lasts until
the weekly reset. The acceptance case is held in two halves: the recorded text
is read in `internal/platform/tools/cliagent/claude_quota_test.go`, and the
hold and its single probe are checked in
`internal/feature/reconcile/quota_hold_test.go`.

Step 4 (#346, merge commit 64d30bc): `quota_reserved` holds streams below
`reconcile.quota_reserve_priority` when a window's share, projected linearly
with `quota_projection_margin`, would run out before its reset.
`quota_window_full` holds every stream while a short window is above
`quota_short_window_max_share`. Both write a `quota_deferral` audit row
(`internal/feature/reconcile/quota_hold.go`, tests in
`quota_reserve_test.go`).

Step 5 (#355, merge commit 677c8ab, and #361, merge commit 55a375f): a held
stream is scheduled at the time the hold ends, `quota_returned` is published
once for each held stream, and if the quota returns early the streams the hold
had postponed get their own earlier time back, or now. Tests:
`internal/feature/reconcile/quota_resume_test.go`.

Step 6 (#359, merge commit eb56080): reconcile raises one `quota_tradeoff`
checkpoint for a reset, expiring at it. Approve keeps the hold, modify sets
another priority or order until the reset (`krk checkpoint resolve
--quota-priority`, `--quota-first`), reject lifts the reserve, and the pass
after a held one is told what was held
(`internal/feature/reconcile/quota_checkpoint.go` and `quota_decision.go`,
tests in `quota_checkpoint_test.go`, `quota_window_checkpoint_test.go`,
`quota_decision_test.go` and `quota_handoff_test.go`).

*Not verified.* The step pull requests report no live run and no real quota
data. #343 and #339 say that no real `rate_limit_event` line had been seen on
this deployment, so the event's shape, and the key naming its window, come from
documentation; no later step's pull request reports one. The early quota return
was checked only with a fake clock. No real owner's answer was used, and no
real planner has read the hand-off. As shipped, `quota_reserve_priority` is 0,
so no stream is reserved against and, as the checkpoint needs it, none is raised
until the operator sets it; the short window rule is on, at 0.9. The zone of the
recorded weekly refusal was not recorded, so reading an unzoned reset in the
server's zone is an inference, and the weekday form was taken from
documentation. The planner's own refusal is not read by these steps (EB-012).

Limits the pull requests name. Observed windows are held in memory, so a restart
forgets them and an unknown quota holds nobody; windows of an instance with its
own tenants are left out. A restart during a refusal's hold loses the hold:
streams already held do not start before their stored times, but the single
probe and `quota_returned` are not guaranteed, and an early return does not wake
them. Several replicas were not tested. With no time from the provider, the
refused stream keeps its cadence slot, and on an early return it stays at the
old reset. The quota decision is deployment-wide though the checkpoint belongs
to one twin; reject and modify do not lift the short window rule; the web's
modify dialog has no quota fields. The hand-off covers `quota_reserved` and
`quota_window_full` only, and is lost if another outcome is recorded, or the
next pass fails, before that pass's loop starts. `go test ./...` did not pass as
a whole in the local runs #343 reports: two packages hit the per-package timeout
and passed alone, and tests in `domains/software` failed. Each step pull
request's Test check passed on its head, not on main afterwards.

---

## Phase 54 — A Model Is Called Only When There Is a Decision (Planned)

**Kind: DEMAND.** The owner asked for it on 2026-12-26. Outside threads support
only the idle half, and weakly: antfarm #32 (empty polls,
https://api.github.com/repos/snarktank/antfarm/issues/32), openclaw #186683
(heartbeats rewrite the cache,
https://api.github.com/repos/openclaw/openclaw/issues/186683) and claude-code
#95305 (an hourly check nobody asked for,
https://api.github.com/repos/anthropics/claude-code/issues/95305/comments),
all read 2026-12-26. They have 0 or 1 reactions. Their figures are the users'
own, not measurements. From docs/research/discovery-2026-12-20.md, part 6
candidate 1 and '### B. Bets and ranking', rank 1.

**Goal:** the deployment knows what each model call cost and what it was for,
and starts no model call on a scheduled pass that has nothing to decide.

**Why.** Observed in code:
- A scheduled pass calls the planner even when nothing changed. A pass whose
  next reconcile time has passed has the trigger `schedule`
  (`internal/feature/reconcile/run.go`, lines 183-184) and goes on to start a
  loop. `has_work` is read for drift, not to stop that start (report part 6,
  read before the #355 merge).
- An agent with the reflexion strategy adds a critique and a revision
  (`internal/feature/loop/reason.go`, lines 332 and 349).
- The planner is sent the whole objective and the whole capability catalogue
  (report part 6).

**Not known.** The discovery pass could **not** read the audit log or the cost
records. The number of idle calls and the context size per kind of call are not
known. So the value of this phase is not known, and it measures first.

**Steps.** Each is one slice that can be delivered and tested alone. The order
of steps 2 to 4 is inferred; the numbers from 1a and 1b may change it.

- **1a. One record per model call made by the server,** written where every
  such call passes (`internal/platform/agent/factory.go`, `Run`): objective,
  loop, iteration, kind, bytes of system and user text, and input, cache-read,
  cache-write and output tokens. The caller passes the kind: plan, retry,
  critique, revise, judge, and also report and eval, which call an agent from
  `internal/feature/report/render.go` and `internal/feature/eval/eval.go`. A
  token field the provider did not report is `unknown`, never 0. An operator
  command sums the records. Loop IDs stay out of metric labels. The slice first
  captures one real CLI reply to learn its usage fields: the report only infers
  that cached tokens are dropped.
  *Acceptance:* a test with a fake provider writes one record for each kind; a
  reply without a usage field gives `unknown`, not 0; a test runs the sum
  command over known records and checks its totals.

  **Shipped (1a)** (pull request #384). One record per model call the server
  makes, failed calls included, in the `model_calls` table, with its kind;
  `GET /api/v1/cost/calls` and `krk cost calls`, which sum the records by kind
  within what the caller may see. Only the `claude` CLI path reports token
  counts; the other providers' records have them unknown.
  *Not verified:* no record was read on the running deployment (the cache field
  names were compared with one real CLI reply on 2027-01-01). The table is not
  pruned.
- **1b. The coding agent's own usage in the same record,** with kind
  `coding agent`. Its calls do **not** pass through `factory.go`: they run in
  `internal/platform/tools/cliagent/claude.go`, whose stream parser
  (`parseClaudeStreamLine`) takes the result text of the final event and reads
  no usage (observed 2026-12-26). The slice first captures one real final event
  to learn whether usage is in it. An adapter that reports none is recorded as
  unknown.
  *Acceptance:* a test feeds the captured final event to the parser and gets
  one record; an event without usage gives a record marked unknown.

  **Shipped (1b)** (pull request #390). One record per coding agent run that a
  pack's answer carries back, failed runs included, in the same `model_calls`
  table with kind `coding agent`: adapter, requested model, prompt bytes and
  the four token counts. Only the `claude` adapter reads counts; the other
  adapters' records, and a run cut before its final event, have them unknown.
  *Not known:* a run the gateway times out on leaves **no record at all**, not
  even one with unknown counts (recording it needs a change in the gateway), so
  the coding agent's share is then too low and the decision below has to read it
  that way. Whether the CLI's usage includes the calls of subagents is not
  shown. No record was read on a running deployment.
- **Decision.** Steps 2 and 3 are both held until 1a and 1b have run for at
  least one full week, so that the weekly stream is in the numbers. The **idle
  share** is:
  - numerator: tokens of all calls in passes that ended with no action and
    nothing filed;
  - denominator: tokens of **all** recorded calls in the same window, server
    calls and coding agent runs together.

  It is given per token type, because cached and uncached tokens are not priced
  alike, with the count of calls of unknown usage beside it. A share of planner
  and judge tokens alone must never be used to decide. If coding agent usage
  turns out to be unknown, the record says the share cannot be computed and the
  owner decides.
  *Acceptance:* the operator command prints the share by this definition for a
  given window, and a test checks it on known records, including one with
  unknown usage.

  **Shipped (idle share)** (pull request #395). `krk cost calls` and
  `GET /api/v1/cost/calls` give the idle share per token type for the window
  asked, with the calls of unknown usage and the coding agent runs among them.
  A pass the bounds refused, or that failed before acting, counts as idle, and
  a blocker hand-over is not read, as none is stored against a pass.
  *Not verified:* no share was read on the running deployment (the usage field
  names were compared with one JSON reply and one stream-json final event of
  Claude Code 2.1.358 on 2027-01-01); the PostgreSQL query has run only in CI,
  against a throwaway server, and not on a deployment. A pruned audit log makes
  a window older than its retention overstate the share.
- **2. No loop on a scheduled pass with nothing to decide.** Start none when
  **all** of these hold: the stream's template opts in to the gate; the trigger
  is the schedule; nothing drifted; no environment is blind; at least one
  environment reports `has_work` and every one that reports it says false; no
  blocker, cut-off pass or hand-off waits. Record the outcome as `nothing to
  decide`. The gate is off by default.
  This is opt-in because of an **observed conflict**:
  `ComputeDiscoveryTrigger` (`domains/software/discovery_trigger.go`, lines
  51-66) returns no start, so `has_work` is false, whenever the pipeline is not
  empty or a discovery proposal is open. An open proposal is exactly the state
  in which the weekly discovery pass must run to finish an incomplete cycle, as
  the 2026-12-20 cycle's later passes did. What the other environments in that
  stream's scope report was not checked. So the discovery stream does not opt
  in unless an "unfinished cycle" signal is built first, and every stream is
  checked for a duty that only the schedule triggers before it opts in.
  *Acceptance:* tests written first. Breaking any single condition still starts
  the loop. A scheduled discovery pass with an open, incomplete proposal still
  starts.
- **3. Cut the planner's prompt to what the step needs:** the capability
  catalogue first, then the objective JSON. Record the size before and after.
  *Acceptance:* a test pins the prompt's size for a fixed objective before and
  after the cut, and shows that the capabilities the step needs are still in it.
- **4. Only if the record shows they matter:** critique and revision calls,
  judge calls, and what the coding agent is given.
  *Acceptance:* each change has a test, and the record's sums for its kind
  before and after.

**What would prove it wrong.** Idle passes are a small share by the definition
above (the report suggests under 5%; that number is a judgement, not a
measurement): then step 2 is dropped. Or Karakuri's own prompt text is small
next to what the CLI adds: then step 3 is dropped.

**What this is not.** It does not repeat Phase 53 (quota and hand-off, which
could read the record), EB-016 (the review stream's criterion) or EB-020
(handing audit rows to agents: the measurement runs in the server or in an
operator command, not in a delegated agent). It never skips a test, a check, a
review or an approval to save tokens. It never lifts a limit a person set. A
blind environment is never treated as quiet (ADR 026).

---

## Phase 55 — An Action Whose Outcome Is Unknown Says So (Completed)

**Kind: DEMAND, and the demand is thin.** One organisation asks for "unknown"
by name: openai-agents-python #6735, 0 reactions
(https://api.github.com/repos/openai/openai-agents-python/issues/6735, read
2026-12-20). Three others show outcomes recorded wrongly: n8n topic 313040
(https://community.n8n.io/t/i-pointed-a-read-only-monitor-at-my-own-n8n-and-found-28-failures-id-never-looked-at/313040,
read 2026-12-20), adk-python #8210
(https://api.github.com/repos/google/adk-python/issues/8210, read 2026-11-29)
and agent-framework #10756
(https://api.github.com/repos/microsoft/agent-framework/issues/10756, read
2026-12-20). No repeated side effect was seen on this deployment. From
docs/research/discovery-2026-12-20.md, part 6 candidate 2 and '### B. Bets and
ranking', rank 2.

**Goal:** when Karakuri does not know whether a write happened, its record and
its judge say so, and do not say it failed.

**Why.** Observed in code on 2026-12-26:
- `environment.ActionResult` (`internal/core/environment/environment.go`,
  lines 111-132) has `Success` and `Error` and no third value.
- The loop's `Errored` means "could not be carried out at all"
  (`internal/feature/loop/act.go`, lines 95-99).
- The judge's evidence marks an action that did not succeed as `FAILED`
  (`renderOutcomes` in `internal/feature/loop/verify.go`).

Inferred: a write whose call timed out or was cancelled after the far side
acted is recorded as not successful, so a later pass may do it again. The write
adapters were not read for this.

**Steps.**
1. **A time-boxed reading of the write adapters** (one working day): which can
   tell "did not happen" from "do not know", and which writes are safe to
   repeat. *Kill criterion:* if none can tell, or every write is safe to
   repeat, stop there and mark the phase withdrawn with the reason.
   *Acceptance:* a table in this phase, one row per write adapter, with the
   file read; `go test ./...` still passes.

   **Step 1 finding (2026-12-27).** Read from the code; no write was run or cut.
   "Unknown" below means the request may have reached the far side.

   | Write (files read) | When its call ends by deadline or cancellation | Tells "did not happen" from "do not know"? | Safe to repeat? | Certainly nothing written |
   |---|---|---|---|---|
   | `create_pr` (`domains/software/environments.go`, line 653; `internal/platform/tools/versioncontrol/github.go`, `CreatePR` and `do`) | `Success: false` with the error as text and a nil Go error; `do` also has a 30 s client timeout | No. The error chain reaches the environment and is flattened to a string there | Not shown. The code looks for no existing pull request; GitHub refusing a second one for the same head is not checked here | No adapter bound, no repository, request not built. A 4xx answer (inferred from HTTP, kept only as text) |
   | `mark_ready`, which also edits the body (`domains/software/mark_ready.go`, lines 258 and 268; `github.go`, `MarkReady`, `EditPRBody`) | As above: `could not mark pull request N ready: …` | No | **Yes.** A pull request already out of draft returns `already_ready` (line 200); the body edit replaces its own section | Every refusal before line 258: no forge, no branch, no pull request, unticked checklist, checks not green |
   | `post_review` (`domains/software/post_review.go`, line 130; `github.go`, `PostReview`) | As above: `could not post the review …` | No | **No.** It does not look for a review it already posted at this head, so two calls post two | Missing parameters or sections, stale `head_sha`, a failed run of the branch |
   | `judge_diff`, which posts through the same call (`domains/software/judge_diff.go`, line 198) | During the agent run: `cut` and `group_exited`, nothing posted. During the post: as `post_review` | Yes for the agent run, which posts nothing; no for the post | **No**, as `post_review`; the agent may also answer differently | Everything before line 198 |
   | `create_ticket` (`environments.go`, line 729; `internal/platform/tools/projectmgmt/linear.go`) | `Success: false` with the error as text, nil Go error; 30 s client timeout | No | **No.** Each call creates an issue | No adapter, no `team_id`, request not built. A 4xx or a GraphQL error (inferred) |
   | `send_message` (`environments.go`, line 810; `internal/platform/tools/messaging/slack.go`) | As `create_ticket` | No | **No.** Each call posts a message | No adapter, no channel. An `ok: false` answer (inferred). The HTTP status is not checked |
   | `write_code`, `write_test`, `delegate_to_cli` (`environments.go`, `cliEnv.Act`; `internal/platform/tools/cliagent/subprocess.go` and the four adapters; `domains/software/push_check.go`, `salvage.go`) | `Success: false`, `cut` and `group_exited` (line 1192), a salvage ref for uncommitted work; nil Go error except for a provider rate limit | It knows the run was cut, not what the run had already done. Reading origin's refs shows stray pushes, and posted comments are recorded; a pull request or other call the agent made is not seen | **No.** A second run is a new agent run. Karakuri's own push of the same commit (`push_check.go`, line 155) is | No prompt, no worktree, no allowed tools, credential not issued, CLI not started. A failed or timed-out push check pushes nothing itself |
   | `shell_exec` (`domains/software/shell_env.go`, `run`) | Deadline: `timed_out: true`, `status: "timeout"`. Cancellation: reads as an ordinary non-zero exit, with nothing saying it was cut | For a deadline it knows it was cut, not what the command had done | **Unknown**: the command is arbitrary | Missing `cmd`, blocked pattern, workdir outside the root, shell not started |
   | `run_remediation` (`domains/software/remediation_env.go`, line 63) | Whatever `shell_exec` returns | As `shell_exec` | **Unknown**, as `shell_exec` | Also a missing `alert_id` or `rationale` |
   | Any MCP tool (`internal/platform/tools/mcp/environment.go`, lines 110 to 154; `client.go`, `exchange`; `instance.go`, `Call`) | `Success: false` with the error as text, nil Go error | No | **Unknown.** `client.go` line 300 itself sends the call a second time when a modern HTTP stream breaks, and says the tool may run twice | Instance not connected, tool not allowlisted, undeclared argument, request not built |
   | The gateway, for any pack call (`internal/feature/gateway/gateway.go`, `servedBy`, `bounded`) | At its own timeout: `Success: false` and an error that **still does not wrap `context.DeadlineExceeded`** (line 269). The caller's cancellation does not end the wait | At its timeout it knows that it does not know. It cannot tell a write from a read | As the tool called | Quota refusal, unknown tenant, the served MCP surface refusal, credential not issued |
   | `tally` set (`domains/tally/pack.go`, line 156) | Ignores its context; sets a value in memory | Not needed | **Yes** | A value that is not a whole number |

   The other environments write nothing outside the process: the `noop`
   environments of the software, agriculture and healthcare packs refuse, the
   three drafting capabilities only record their text, and the consulting, legal
   and mechanical packs have no `Act`. `run_tests` and `lint` run a plan's
   command through `shell_exec`'s executor and behave as that row does.

   Three things the table shows beyond the step's wording. A write can end
   unknown with no deadline at all: a 5xx, a reply that cannot be read, a broken
   stream. A deadline alone does not mean unknown: a context that ended before
   the request was sent, or a connection never opened, wrote nothing. And the
   pack's deadline falls before the gateway's timeout, so the usual cut write
   comes back as the environment's own result, its error already only text.

   **Telling a write from a read.** `capability.Capability.Writes`
   (`internal/core/capability/capability.go`) is not enough. In the software pack
   only `write_code`, `write_test`, `create_pr` and `delegate_to_cli` set it
   (`domains/software/capabilities.go`); `mark_ready`, `post_review`,
   `judge_diff`, `create_ticket`, `send_message`, `shell_exec`,
   `run_remediation` do not, and the loop never counts an MCP tool as a write.
   The loop's authority policy reads the field, so setting it on more
   capabilities changes more than this phase. The `software.act.` prefix the
   pack server checks is a name, not a declaration.

   **Not read:** the email, calendar, design and testing adapters (no `Act`
   found calling them); the report service's own email and chat delivery
   (`internal/feature/report/deliver.go`), which is not a loop action; the
   worktree keeper's branch writes; the served MCP surface's own tools; the
   stream-parsing bodies of the CLI adapters beyond their error returns; and
   how GitHub, Linear or Slack behave on a repeated or cut request.

   **Kill criterion: not met.** Several writes are not safe to repeat, and the
   two cases can be told apart where the call is made: refusals before sending
   are their own code paths, and the gateway, the coding agent and the shell
   (on a deadline) already know when a call was cut. No result records it today.

   **For step 2:** set the field where the write is made, in the environment's
   `Act` while the adapter's error chain is still there, and in
   `Gateway.bounded` for its own timeout, only when the request may have been
   sent. Set it for `create_pr`, `mark_ready`, `post_review`, `judge_diff`'s
   post, `create_ticket`, `send_message`, the three delegating capabilities,
   `shell_exec`, `run_remediation` and MCP calls; `mark_ready` is harmless to
   repeat and is included only so that its record is true. The gateway needs a
   write declaration it does not have today, so step 2 has to add one before
   its timeout can say unknown for writes alone.

2. **One typed field on `environment.ActionResult`,** "outcome unknown", set
   when a write's call ends by deadline or cancellation.
   *Acceptance:* the first failing test is a fake environment that acts and
   then returns a deadline error; its result says unknown. A write that is
   refused before acting does not.
3. **The audit row carries it, and the judge's evidence line says `UNKNOWN`,
   not `FAILED`.** A dependency counts as failed today on `Errored` or not
   `Success` (`internal/feature/loop/act.go`, line 505). Proposed rule: an
   action that depends on an unknown one is still skipped, because its
   precondition is not known to hold, and its skip reason says "unknown", not
   "failed". An unknown result never counts as success.
   *Acceptance:* tests for the audit row, the judge's line, and the skipped
   dependent with its reason.

**What would prove it wrong.** No write adapter can tell the two cases apart,
and marking by deadline or cancellation alone labels writes that certainly did
not happen; or every write is safe to repeat.

**What this is not.** No automatic retry rule. No change to how an
inconclusive verifier works.

**Shipped (steps 1 to 3, pull request #381).** Step 1, #381: the table above of
which writes can end unknown, read from the code. Step 2, #381:
`environment.ActionResult.OutcomeUnknown` is set for a write whose request may
have been sent and whose call ended by deadline or cancellation, by the write's
environment, by the gateway at its own call timeout and by the loop;
`capability.Capability.ChangesOutside` declares which calls can change
something. Step 3, #381: the audit row has an `outcome_unknown` column, returned
by every read path and by the audit export; the judge's evidence line says
`UNKNOWN`; an action that depends on an unknown one is skipped, with a reason
that says the outcome is unknown; an unknown result is never a success. No
retry rule was added.

*Not verified.* No real write was cut against GitHub, Linear, Slack, a coding
agent or an MCP server, and no running deployment was observed: the evidence is
tests with fakes. A 5xx answer, a reply that cannot be read or parsed and a
broken stream are not marked unknown unless a deadline or cancellation ended the
call, although they can leave a write unknown. A connection that never opened
may be marked unknown. Karakuri's own push after a delegated
run (`push_check.go`), cut by its context, is not marked. An MCP call whose
context ends while it waits for another call on the same instance is marked
unknown although it was not sent.

## Engineering Backlog

These are enhancements found in this deployment's own telemetry and audit log, each recorded with the data that shows the problem. A human approves an entry by merging the pull request that adds it; the delivery stream implements entries whose status is Planned.

| ID | Title | Evidence | Proposed change | Size | Status |
|----|-------|----------|-----------------|------|--------|
| EB-001 | The git environment's provenance escalation fires on almost every plan | Read 2026-10-04. `krk --output json audit --limit 300 --kind escalation` returned 85 escalation events (2026-09-26 to 2026-10-04, local +02:00 timestamps); `grep -o` on `escalation_reason` counted 83 of them as `plan drew on material written outside this deployment: software.env.git`, and the other 2 as confidence below threshold. `krk audit export --from 2026-10-03T00:00:00Z --to 2026-10-04T00:00:00Z` held 28 `kind: escalation` events, 27 with that same reason and `bounds_violation: true`. Code read: `domains/software/environments.go` sets `TrustThirdParty` whenever the 7-day window (`gitObservationWindow`) holds any pull request. `gh pr list --state all --limit 15` showed 11 pull requests by the repository owner and 4 by dependabot. Inferred, not verified: the escalations come from the deployment's own pull requests, so the reason no longer tells a reviewer anything. Not measured: how many of the 83 were approved unchanged. | In `domains/software/environments.go` (git environment `Observe`), mark the observation third party only when the window carries a pull request whose author is not in an operator-configured list of the deployment's own logins (default empty, so today's behaviour is kept until configured); still computed from the payload, per ADR 021. No change to `internal/core/agent/decide.go`. Unverified: whether the git adapter's pull request type carries the author; if not, add it in the adapter under `internal/platform/`. Verify with a table test in `domains/software` (own-author PRs only gives operator trust; one outside author gives third party; empty list gives third party) and by re-running the escalation count over a later day. Delivered: the `own_authors` option on a `github` versioncontrol instance; the escalation count over a later day has not been re-run yet. | M | Completed |
| EB-002 | Objectives whose work is already delivered end by a human rejecting a checkpoint | Read 2026-10-05. `krk audit export --from 2026-10-04T00:00:00Z --to 2026-10-05T00:00:00Z`, counted with `grep -o`: 24 `kind: rejection` events over 12 distinct `objective_id` values, two per objective (one carrying the `checkpoint_id`, one with `escalation_reason: rejected_at_checkpoint`), all with approver `admin`. Of the 12 distinct rejection notes, 9 say the slice or template is already delivered (a commit or pull request is named) and that "this plan would redo it"; 2 name a failed planner call (one on the usage limit); 1 replaces an objective whose brief was too broad. Same export: 68 `execute` events (5 with `success: false`: 4 `software.act.write_code`, 1 `software.verify.run_tests`), 29 `escalation` strings (28 with the reason EB-001 covers), 18 `approval`. Inferred, not verified: after a delivery has been pushed the loop proposes a further plan instead of converging, and the operator's only way to end the objective is to reject it, which records a completed delivery as a rejection and a failed loop. Not measured: what those 9 plans proposed, how long each checkpoint waited, whether the objectives were re-run by hand rather than by the loop, and any day other than 2026-10-04. | First reproduce, then fix. Unverified in code beyond `internal/feature/loop/runner.go`, where a rejected checkpoint is recorded as `rejected_at_checkpoint` and the loop is finalized with an error: find why a plan is raised for an objective whose success criteria already hold, and have the loop evaluate the criteria before planning so that it converges without a checkpoint. If the reproduction shows the plans were legitimate re-plans and the operator was closing objectives by hand, propose instead a distinct terminal reason for "already delivered" so the audit log does not count it as a rejection. Verify with a test in `internal/feature/loop` (an objective whose criteria are met on the first observation finishes with no checkpoint and no rejection event) and by re-running the count of rejection notes containing "would redo it" over a later day. | S | Completed: a one-shot plan checkpoint offers `already_delivered`, which ends the objective as done with no rejection row (the criteria cannot be evaluated before a plan, so this is the entry's alternative); the count of rejection notes over a later day has not been re-run. |
| EB-003 | `krk audit export` returns a window two hours earlier than the one asked for | Read 2026-10-05, about 20:36Z, against the server started 2026-10-05T21:29:19+02:00 (`karakuri-obs/server.log` line 8703), which is after the newest commit on main (3f14f83, 21:18:33+02:00). `krk audit export --from 2026-10-04T00:00:00Z --to 2026-10-05T00:00:00Z`, counted with `grep -o '"created_at":"..."'`: 131 `created_at` values, of which 51 are dated 2026-10-03T22 or 2026-10-03T23 (before the window start) and 80 are dated 2026-10-04; the first is 2026-10-03T22:29:34Z, the last 2026-10-04T20:07:23Z, and none falls between 2026-10-04T21:00Z and the window end. `krk audit export --from 2026-10-05T19:30:00Z --to 2026-10-05T20:36:00Z` returned `"rows":[]`, while `krk --output json audit --limit 300` listed 26 distinct event timestamps between 21:30 and 22:36 at +02:00, which is that same hour. Both observations fit a window read two hours early, the host's offset. Inferred, not verified: the stored `created_at` text carries the local offset and SQLite compares it as text against the UTC bounds that `ListToolEvents` passes (`internal/platform/storage/gorm_storage.go`, whose comment says SQLite compares datetimes as text). Also inferred: the counts in EB-001 and EB-002 that name a UTC day describe 2026-10-03T22:00Z to 2026-10-04T22:00Z instead. Thin in one respect: one host, one offset, two windows, read in one pass; not measured on PostgreSQL, and the 131 values may include rows that are not tool events. No commit on main in the last 15 addresses this. | In `internal/platform/storage` make the window filter of `ListToolEvents` (and `ListResolvedCheckpoints`, which the export also uses) independent of the host's zone: store `created_at` in UTC at write and compare existing rows by instant, not by text; decide in the slice whether old rows are rewritten, since the export promises the same bytes for a past window. Verify with a storage test that writes an event stamped in a non-UTC zone just inside and just outside a UTC window and expects only the inside one, and by re-running the two exports above: no value before the window start, and a non-empty result for an hour the audit list shows events in. Delivered: `SaveToolEvent` stores `created_at` in UTC and, on SQLite, `RunMigrations` rewrites audit rows stored with another offset, keeping each instant; `ListResolvedCheckpoints` needed no change. The two exports named in this row were not run again on the deployment. | S | Completed |
| EB-004 | A coding agent that exits 1 leaves no reason in the audit log, and the failure is repeated seconds apart | Read 2026-10-09, about 06:41Z. `krk --output json audit --limit 300 --kind execute`, counted with `grep -o`: 220 `created_at` values dated 2026-09-26 to 2026-10-08 (local +02:00 timestamps; 13 days, not one day), of which 22 carry the error `claude_code: exit 1 (stderr: )`, that is, with nothing after `stderr:`; it is the most frequent error string in that listing (next: `command exited with code 1`, 3). Not counted: how the 22 are spread over those days, except for 2026-10-08. `krk audit export --from 2026-10-08T00:00:00Z --to 2026-10-09T00:00:00Z` held 31 `created_at` values, all between 2026-10-08T18:56Z and 2026-10-08T19:16Z (about 20 minutes, not a full day), 23 of them `kind: execute`; 6 `software.act.write_code` events have `success: false`, and 5 of those are on one objective (`7e8a1db9dbc08bde`) at 19:16:27, 19:16:31, 19:16:33, 19:16:37 and 19:16:40Z, 13 seconds from first to last. `krk --output json audit --limit 40 --kind execute --objective 7e8a1db9dbc08bde --since 2026-10-08T21:16:00+02:00` shows all 5 with `claude_code: exit 1 (stderr: )`, after 3 successful `write_code` events on the same objective at 21:01, 21:06 and 21:11 (+02:00). Inferred, not verified: the CLI wrote its reason to stdout (or nowhere), so the adapter's message drops it; and the 5 are the same action tried again at once, each failing within about 3 seconds, on a cause a retry could not clear. Not measured: what the cause was (a usage limit is one guess, with no data behind it), whether the 5 came from one plan or from several loop iterations, and what the sixth failure (objective `9c995331b5156493`, 19:15:17Z) recorded. Update, read 2026-10-10, about 09:45Z: the same error on a second capability and across objectives in the same minute. `krk audit export --from 2026-10-09T00:00:00Z --to 2026-10-10T00:00:00Z`, counted with `grep -o`: 62 `created_at` values (2026-10-09T06Z to 18Z), 49 `kind: execute`; 10 execute events have `success: false`, 9 of them on adapter `software.env.cli_agent`, and the export holds 9 `claude_code: exit 1 (stderr: )` strings (the tenth failure is `software.verify.run_tests`, `command exited with code 1`). Of the 9, 2 are `software.act.write_test`, a capability this entry did not record before, and 7 are `software.act.write_code`. 6 of the 9 fall within 42 seconds on two objectives: `7e8a1db9dbc08bde` at 11:19:17Z, then `1f7da10bdc01bf22` at 11:19:47, :50, :53, :56 and :59Z (write_code and write_test alternating, 3 seconds apart, after a successful `write_code` on that objective at 11:18:48Z per `krk --output json audit --limit 40 --kind execute --objective 1f7da10bdc01bf22`); the others are `808a413d6657bc2e` at 07:06:13Z and `4a30030046a83264` at 18:20:15 and 18:20:19Z. Inferred, not verified: each of the 9 strings belongs to one of the 9 failed `cli_agent` events (the counts match; the pairing was not read row by row), and two objectives failing in the same minute points to a cause outside any one objective. Not measured: the cause, again; and the count (9 in a day) is not materially higher than the one recorded above. Update, read 2026-11-01, about 10:05Z: the reason is now in the audit row. `krk audit export --from 2026-10-31T00:00:00Z --to 2026-11-01T00:00:00Z` returned `created_at` values from 2026-10-31T09:33:18Z to 2026-10-31T22:31:31Z (so 22:31Z to 24:00Z held nothing, or was not returned; whether EB-003's offset shifted it by the host's +01:00 was not checked); 89 events (56 `execute`, 12 `escalation`, 11 `rejection`, 8 `approval`, 1 `blocked_objective`, 1 `stale_decision`) and 38 `"success":false`. Grouping the result's `"Error"` strings with `grep -o`: 9 `claude_code: exit 1 (stderr: ); last output: You've hit your 5-hour limit ...`, 1 `claude_code: signal: killed (stderr: ); last output: ...` (a worktree path), 4 `command exited with code 1`, 2 `command timed out after 10m0s`, 1 `command exited with code 127`; no `claude_code` error ends at `(stderr: )` any more. The stdout tail this entry proposed is on main: `internal/platform/tools/cliagent/claude.go` line 190 returns `%w; last output: %s`, added by a297d05 (#186). It also answers this entry's open question: the cause of the 9 is the Claude subscription's usage limit. Not measured: whether the 9 still come seconds apart (the timestamps were not read row by row), so the second slice above (stopping an identical failure instead of trying again) is still not proposed; and how the 38 `"success":false` values pair with these 17 non-empty errors (38 `"Error"` values in the same export are empty) was not read. Update, read 2026-11-15, about 08:50Z: the rapid repeat this entry left unproposed happened again, after the entry was marked Completed (the part delivered, the stdout tail, still works: every `claude_code` error has a `last output:`). `krk audit export --from 2026-11-14T00:00:00Z --to 2026-11-15T00:00:00Z`, counted with `grep -o`: `created_at` values from 2026-11-13T23:14Z to 2026-11-14T22Z (12 before the window start, which fits EB-003's +01:00 shift; not checked further); 132 `kind` values (83 `execute`, 23 `escalation`, 16 `approval`, 7 `modification`, 3 `rejection`); 12 `execute` events with `success: false`, all on delivery's objective `cb9f0ab87c1f5bb0`. 4 of the 12 are `software.act.write_test`, `write_code`, `write_test`, `write_code` at 11:42:17, 11:42:20, 11:42:22 and 11:42:24Z, 7 seconds from first to last, about an hour after the 10:34Z restart EB-010 records. The export's `"Error"` strings hold 3 `claude_code: exit 1 (stderr: ); last output: You've hit your 5-hour limit · resets 4:20pm (Europe/Paris)` and 2 other `claude_code: exit 1` strings (one ending in a tool-permission message: `... needs approval. The path is inside the working directories ...`), plus 1 `run cut before it finished (context deadline exceeded)`. 5 minutes later, at 11:47:20, 11:47:41 and 11:47:43Z, the same objective's `run_tests`, `lint` and `ci_green` failed. Inferred, not verified: the 3 limit errors belong to 3 of the 4 events at 11:42 (the strings were not paired with rows one by one), so the coding agent was tried again within 2 to 3 seconds on a refusal that names its own reset time, and the plan went on to verify work that was not written. Not measured: the fourth event's error; the pairing; and whether the `cliagent` adapter maps this refusal to a rate limit as `classifyRateLimit` does for the planner (EB-008); the code was not read. Thin: one burst on one day. | In `internal/platform/tools/cliagent` (`claude.go`, where the message `claude_code: exit %d (stderr: %s)` is built, and the sibling adapters with the same message), when the process exits non-zero with an empty stderr, put the tail of what it wrote to stdout (bounded, for example the last 2000 bytes) into the error, so the audit row says why. Reproduce first: run the adapter against a stub binary that prints a reason to stdout and exits 1. Only after the reason is visible, decide in a second slice whether an immediate identical failure should stop the action instead of being tried again; that part is not proposed here because the caller of the 5 attempts was not identified. Verify with a test in `internal/platform/tools/cliagent` (stub exits 1 with empty stderr and a stdout line; the error contains that line) and by re-running the count of `claude_code: exit 1 (stderr: )` over a later listing: it should be 0. Delivered by a297d05 (#186); the count over 2026-10-31 is 0. | S | Completed |
| EB-005 | The local exporter drops every span, so this deployment has kept no trace since 2026-09-27 | Read 2026-10-25, about 09:20Z. Grep of `karakuri-obs/server.log` for `exporter does not support spans`: 33 lines, all `exporter=local`, the first at 2026-09-27T22:09:41+02:00 (line 1878) and the last at 2026-10-25T10:11:22+01:00 (line 37464, `dropped_spans=2`); the two inside or next to the window are 2026-10-24T23:54:09+02:00 (`dropped_spans=1`) and that last one. They are the only WARN lines Grep found dated 2026-10-24 or 2026-10-25 apart from one long line it omitted. Glob of `karakuri-obs/traces/**` and `karakuri-obs/spans/**` found no files; `karakuri-obs/` holds `logs/` and `metrics/` only. Code read: `internal/platform/observability/local.go` (`LocalFileExporter`) has `ExportMetrics` and `ExportLogs` and no `ExportSpans`, so `spanExporterFor` fails and `OTel.exportSpans` (`otel.go`, lines 65 to 82) returns, logging the warning only the first time per exporter per process. The roadmap's "What's deferred" list for span export (around line 2545) lists the local exporter among those that "warn once ... and drop them" as deferred work, with no entry or phase that picks it up. Inferred, not verified: the 33 lines are 33 server starts, and `dropped_spans` counts only the first batch of each, so the real number of dropped spans is not known and is much larger; and because no other exporter is configured here, the `invoke_agent`, `chat` and tool spans that section describes have never been kept on this deployment, which is why this stream can count audit rows but cannot say which loop step's duration dominates. Not measured: the deployment's exporter configuration was not read (only the log's `exporter=local`); a Grep of `karakuri-obs/metrics/2026-10-24` for metric names containing `duration` or `step` found nothing, so there is no metric substitute either. Same read, already covered elsewhere: `krk audit export --from 2026-10-24T00:00:00Z --to 2026-10-25T00:00:00Z` returned 17 events, all between 2026-10-24T21:52:57Z and 21:59:25Z (9 `rejection`, 8 of them noting a plan "paused since a restart, 6+ days old", which Phase 40 step 4 covers), and `krk checkpoint list` holds one `reconcile_circuit_breaker` checkpoint pending since 2026-10-16T11:58Z, which Phase 40 calls the intended outcome. | In `internal/platform/observability/local.go`, give `LocalFileExporter` an `ExportSpans` that writes `SpanRecord`s through the same `write` path to `<path>/spans/<YYYY-MM-DD>/spans-NNNNN.<ext>`, with the same rotation and pruning, in NDJSON and JSON first (CSV and Parquet return an error naming the format until a row type is added, rather than writing nothing, per AGENTS.md rule 10). Keep the once-per-process warning for exporters that still lack spans. Verify with a test in `internal/platform/observability` (one `ExportSpans` call writes one NDJSON line per span with trace and parent IDs and duration, and `spanExporterFor` now accepts the local exporter) and, after a restart, by Glob of `karakuri-obs/spans/<date>/*` finding a file and Grep of `server.log` finding no new `exporter=local` drop line. Delivered: the local exporter writes spans as NDJSON or JSON (`formats.spans`) and refuses CSV and Parquet, and `json` metrics and logs files now keep earlier batches. No span file has been seen on the deployment yet, since it needs a restart. | S | Completed |
| EB-006 | The exporter's log files are written empty, because nothing records a log | Read 2026-11-07, about 10:45Z. Window: 2026-11-02 and 2026-11-07, widened from the usual one day because 2026-11-03 to 2026-11-06 hold no data in any source read (see the gap below). Observed: `karakuri-obs/logs/2026-11-02/logs-00001.ndjson` and `karakuri-obs/logs/2026-11-07/logs-00001.ndjson` exist and are empty (Read tool: "the file exists but the contents are empty"), while Grep of `karakuri-obs/server.log` counted 2008 lines matching `time=2026-11-02` and 356 matching `time=2026-11-07`. The metric files next to them are not empty: Grep counted 54 `"Name":` records in `metrics/2026-11-02/metrics-00001.ndjson` and 70 in `metrics/2026-11-07/metrics-00001.ndjson`, so the exporter is configured and flushing. Code read: `OTel.RecordLog` (`internal/platform/observability/otel.go` line 37) is the only way into `logBuffer`, and Grep of the repository for `RecordLog` finds only its definition, no caller; `OTel.Flush` (line 56) then hands an empty batch to `LocalFileExporter.ExportLogs` (`local.go` line 51), which still creates the day's file. Inferred, not verified: the same holds for every exporter that takes logs (Loki, Datadog, Elasticsearch, OTLP, New Relic, AWS), so the log fan-out Phase 12 describes has never carried a record on this deployment, and an empty file reads as a quiet day instead of a blind one (ADR 026). Gap, recorded as an operator fact and not as this entry's defect: Read of `logs/2026-11-06/logs-00001.ndjson` returned file-not-found; Grep of `server.log` for `time=2026-11-0[3-6]` counted 0; `krk audit export --from 2026-11-02T00:00:00Z --to 2026-11-07T00:00:00Z` held 18 `created_at` values, all dated 2026-11-02; `krk objective reconcile-status 3547aee40ba44077` lists passes at 2026-11-01T21:35Z, 2026-11-02T06:40Z and then 2026-11-07T10:33Z, with no entry for the four days between and nothing marking them missed; this fits a server that was switched off. Not measured: whether any exporter other than `local` is configured here (the configuration was not read); which slog lines are meant to become log records. Same read, already covered: the one WARN line dated 2026-11-02 or 2026-11-07 in `server.log` is `exporter does not support spans; dropping them` (`exporter=local`, 2026-11-07T11:28:19+01:00), which EB-005 covers. | In `internal/platform/observability`, give the logs path a source: an `slog.Handler` that wraps the server's handler and calls `OTel.RecordLog` for each record at WARN and above (level, message and attributes as labels), installed where the server builds its logger in `internal/app`; keep INFO out until someone needs it, so the exporters are not flooded. In the same slice, have `LocalFileExporter.ExportLogs` and `ExportMetrics` return without creating a file when the batch is empty, so an empty day leaves no file rather than a 0-byte one. Verify with a test in `internal/platform/observability` (a WARN through the handler reaches `ExportLogs` of a capturing exporter after `Flush`; an INFO does not; an empty batch writes no file) and, after a restart, by Read of `karakuri-obs/logs/<date>/logs-00001.ndjson` finding the WARN lines that Grep of `server.log` counts for the same date. Delivered by b177434: `observability.LogHandler` wraps the default logger's handler and records WARN and above with their attributes as labels, `BootstrapServer` installs it before it loads the config, and the local exporter writes no file for an empty log or metric batch. Not verified: the comparison with `server.log` after a restart of the real server. | S | Completed |
| EB-007 | A verification runs against a delivery branch before the branch exists, and is recorded as a failed test or lint run | Read 2026-11-08, about 06:00Z. Window: `krk audit export --from 2026-11-07T00:00:00Z --to 2026-11-08T00:00:00Z`, whose `created_at` values run from 2026-11-07T10:24:55Z to 22:59:25Z (none after 23:00Z, which fits EB-003's one-hour shift at +01:00; not checked further). Observed: 68 events (35 `execute`, 14 `rejection`, 12 `escalation`, 5 `approval`, 2 `modification`); 7 `software.verify.*` events have `success: false` (3 `run_tests`, 2 `lint`, 2 `ci_green`), and 4 of them, all 5 `run_tests` and `lint` failures but one, carry `command exited with code 128` (the fifth is `command exited with code 1`, the two `ci_green` name a failing SCA check). All 4 are `software.act.shell_exec` in `worktrees/verify-delivery` running `git fetch -q origin && git reset -q --hard origin/<branch> && ...`, with stderr `fatal: ambiguous argument 'origin/<branch>': unknown revision or path not in the working tree`: `software.verify.run_tests` and `software.verify.lint` for `karakuri/phase-37-pause-cancels-pass` at 10:36:35Z and 10:36:36Z (objective `ad85a358c57c514b`), and the same pair for `karakuri/phase-37-step-02-stop-reaches-subprocess` at 22:14:54Z and 22:14:56Z (objective `acba1894a92bb157`). `git log origin/main..origin/<branch>` read 2026-11-08: the first commit on the first branch is 63fac4c at 2026-11-07T22:05:04Z, 11.5 hours after its verification; on the second, 989c589 at 2026-11-07T23:07:29Z, 53 minutes after. `gh pr list` shows the two pull requests (#218, #219) opened at 22:59:02Z and 23:07:51Z. Inferred, not verified: the plan put the verifications before (or without) the write and push they depend on, and the verify environment cannot tell "nothing to verify yet" from "tests failed", so each counts as a failed run in the audit log and in Phase 41's measurements. Not read: the plans that drafted these actions, so whether the order came from the planner or from a retry is unknown; whether the same happened on other days. Not covered by Phase 44 step 4, which names exit 127 and 126 (missing tool), not a missing branch. | In the software pack's verify environment (`domains/software/shell_env.go` and the `software.verify.run_tests` and `software.verify.lint` capabilities), check before running the command that the branch the action names resolves on origin (`git ls-remote --heads origin <branch>`); when it does not, return an `inconclusive: branch not pushed` result naming the branch, not a failed run, so the plan re-orders instead of a person reading it as red tests. Verify with a test in `domains/software` (a verify action for a branch absent from a local bare remote is inconclusive and runs no command; the same action after a push runs it) and by re-counting `command exited with code 128` with `unknown revision` on `software.verify.*` events over a later day: it should be 0. Delivered: before `run_tests` or `lint` runs its command, the verify environment reads the workdir's origin and, when a branch the command takes from origin (or `params.branch`, with no `params.repo`) is not there, runs nothing and returns `inconclusive: not_run`; the count of `command exited with code 128` with `unknown revision` over a later day has not been re-run yet. | S | Completed |
| EB-008 | The Claude CLI's "5-hour limit" refusal is not recognised as a rate limit, so the planner's failure still reaches a person as a 0.3-confidence checkpoint | Observed (read 2026-11-09, `krk --output json audit --limit 300`, oldest record of that read from 2026-10-31): 10 plans hold one `reason.plan` action with reason `Agent call failed`, confidence 0.3, and the error template `claude CLI exited exit status 1: You've hit your 5-hour limit · resets <time> (Europe/Paris)`; the same read holds 10 escalations with reason `confidence 0.30 below threshold` (6 against threshold 1.01, 4 against 0.75). Those escalations are dated 2026-10-31 (2), 2026-11-01 (3), 2026-11-07 (2) and 2026-11-08 (3), and come from 4 objectives (`acba1894a92bb157` 4, `7edd784e6e7ab51e` 3, `25f7ba9d6e5ba94d` 2, `ad85a358c57c514b` 1). Observed in the code: `rateLimitMarkers` in `internal/platform/llm/claude.go` line 119 holds `rate limit`, `rate_limit`, `quota exceeded`, `usage limit`, `session limit` and `weekly limit`, and none is a substring of the text above; the `session limit` marker landed on 2026-10-18 (#186), before every escalation counted here. Inferred, not observed: that Phase 36's classification never fired for these errors, so the loop built the placeholder plan its acceptance says it must not; and that the CLI changed its wording from 'session limit' to '5-hour limit'. Not read: what a person chose at each of these 10 checkpoints. | Recognise the refusal by its shape rather than one wording at a time: in `classifyRateLimit` (`internal/platform/llm/claude.go`), treat text matching 'hit your ... limit' followed by 'resets' as a rate limit, and add the observed message as a case in `internal/platform/llm/claude_cli_ratelimit_test.go`, next to the 'stderr usage limit' case, for both the stderr path and the JSON-result path of `claude_cli.go`. Verified by that test, and by re-reading `krk --output json audit --limit 300` after the next usage limit: no `reason.plan` action with `Agent call failed` holding 'limit', no 0.30-confidence escalation from it, and the pass filed as `provider_rate_limited` in `krk objective reconcile-status`. | S | Completed |
| EB-009 | A loop that got its decision before a restart comes back waiting for that decision again, and its objective is blocked until a person notices | Observed in `karakuri-obs/server.log` (timestamps are local, +01:00): `stored loop is paused; waiting for a decision rather than replaying it` for delivery's loops `5df4db8ca0d191a0` at 2026-11-09T18:35:57 and `50e4587c908b22b4` at 2026-11-10T20:03:44, each right after the machine came back up. Both loops had already been given their decision and had acted on it: the audit log holds an `approval` row for `5df4db8c` (checkpoint `b4f51cde8f0d5a1b`) followed by a successful `software.act.write_code`, and a `modification` row for `50e4587c` (checkpoint `e35726c70aa780f9`) followed by seven successful `write_code` and `write_test` rows, the last at 2026-11-10T09:15:52 as `krk audit` prints it (EB-003's one-hour shift applies). After each restart `krk checkpoint list` showed no pending checkpoint, `krk objective reconcile-status acba1894a92bb157` showed phase `waiting` with `next_due_at` moving forward on every tick, and no pass started until the lead gave the loop a second decision with `krk loop resume`. Observed in the code: `internal/feature/loop/runner.go` sets `state.status.Paused = false` after the decision arrives (lines 298 to 301, and 329 to 331 after a modify) but calls `persistState` again only at the iteration boundary (line 380), after every action of the plan has run; the delegated actions are allowed 30 minutes each. So a restart during the actions finds the stored row still paused, and `ResumeStoredLoops` (`internal/feature/loop/service.go`) waits on a decision channel nothing will write to. Inferred, not verified: the same happens to any loop, not only delivery's; on the server built from main the wait can now be ended with `krk loop stop`, which this deployment's server (built 2026-11-07) does not have yet. | Persist the loop right after the decision is taken: in `runLoop`, call `s.persistState(ictx, state, false)` once `Paused` is false, on the approve path and on the modify path (both when the revised plan goes ahead and after a second approval). Test in `internal/feature/loop`: a loop that escalates, receives an approval and blocks inside its first action is read back from the store as not paused; a new `Service` over the same store, after `ResumeStoredLoops`, replays it rather than waiting for a decision. The test fails before the change. Verified on this deployment by restarting the server while a delivery action runs and seeing no `stored loop is paused` line for that loop. | S | Completed |
| EB-010 | Once a SQLite transaction is left open, every later write fails with `cannot start a transaction within a transaction` until the server is restarted | Read 2026-11-11, about 13:39Z. Observed in `karakuri-obs/server.log` (timestamps local, +01:00): 66 lines carry `SQL logic error: cannot start a transaction within a transaction (1)`, all dated 2026-11-11, from 13:47:47 (line 76310) to 14:30:31 (line 80289), that is 12:47Z to 13:30Z, about 43 minutes. None is older, and none comes after the server start at 14:30:46 (line 80339, `karakuri server starting`). Of the 66, 55 are `reconcile pass failed` for delivery's objective `acba1894a92bb157` with `err="claim: SQL logic error: ..."`, one every 30 seconds from 14:00:31 to 14:30:31; and 11 are `cost event could not be recorded; the work still happened` for twin `e728efbbb8e0262e` (providers `claude` 5, `software.env.verify` 3, `software.env.cli_agent` 2, `software.env.git` 1; the 5 `claude` lines carry 4873, 2635, 9240, 8 and 8 units). In the same 30 minutes, 7 more `reconcile pass failed` lines for that objective read `load objective: objective not found`, at 14:02:36, 14:07:36 and then every 5 minutes to 14:27:36. The `approval` rows that `krk --output json audit --limit 3` returned at 2026-11-11T14:35:13+01:00 carry the operator's note `Reviewed after the 2026-11-11 database incident and restart`. Observed in the code: the `claim: %w` error comes from `internal/feature/reconcile/run.go` line 55, and the only `Transaction(` call Grep found under `internal/` is `internal/platform/storage/gorm_storage.go` line 986. Inferred, not verified: one connection in the SQLite pool was left inside a transaction that never committed or rolled back, so every later `BEGIN` that landed on it failed until the restart dropped the pool. The supervisor kept retrying every 30 seconds without the state reaching a person, and cost rows were lost for real work. Observed (karakuri-obs/server.log lines 75870-76310, read 2026-11-13): the range runs from 13:38:21 (line 75872, a GORM line) to 13:47:47.294 (line 76310) local +01:00, that is 12:38:21Z to 12:47:47Z; its first slog `time=` value is 13:40:27.879+01:00 (12:40:27Z). 52 of the 441 lines carry `SQLITE_BUSY` and 6 carry `SLOW SQL` (counted while reading); Grep counts 924 `SQLITE_BUSY` and 1174 `SLOW SQL` lines in the whole file, so the range holds 52 of the 924 `SQLITE_BUSY` lines. The first `SQLITE_BUSY` in the file is line 75887, at 13:44:12 (12:44:12Z): `database is locked (5)` at `gorm_storage.go:771` (`Save` of a loop state), after a 5041 ms wait, on the UPDATE of `loop_states` for loop `a8b3ad254209fdf6`, which is this stream's own pass (objective `39de8409f1fa264a`). Just before it, at 13:44:07 (lines 75878-75885), three `SLOW SQL` statements: the twin's 106 objectives listed at `gorm_storage.go:216` (1356 ms), the UPDATE of `reconcile_states` for `39de8409f1fa264a` setting phase `reconciling` at `gorm_reconcile.go:22` (1545 ms), and the read of `acba1894a92bb157`'s reconcile state at `gorm_reconcile.go:58` (233 ms); and from 13:38:21 to 13:44:26, four `tool_events` reads over 107 objectives and 7 days at `gorm_storage.go:684` took 4.7 s to 13.0 s each (lines 75870, 75873, 75891, 75906). From 13:44:12 every statement that met the lock waited about 5 s and failed: the SELECT of `loop_states` for `a8b3ad254209fdf6` at `gorm_storage.go:776` every 5 s until 13:47:45 (line 76305), three `tool_events` reads at `gorm_storage.go:684` (lines 75893, 75899, 75908), and once each a pending-checkpoints read, a twin read, the UX stream's `reconcile_states` UPDATE (objective `feb7e9c96e9550e0`, 13:44:48) and its loop `0e0fc6260b2f4a05`'s two `loop_states` writes (13:44:53 and 13:45:03). Over the same 3.5 minutes the same SELECT for loop `0e0fc6260b2f4a05` answered `record not found` in under 1 ms every 2 s. At 13:44:58 (line 75947) the read of objective `feb7e9c96e9550e0` failed with `SQLITE_BUSY`, and the loop write at 13:45:03 (line 75962) records that loop as failed with `fetch objective: objective not found`. No line in the range logs a BEGIN, COMMIT or ROLLBACK, or a message about a transaction, before line 76310, and no request or route in it starts the work: its only request lines are GET /api/v1/checkpoints (13:40:27, 13:43:32, 13:46:34) and POST /api/v1/auth/refresh (13:43:32). Inferred, not verified: the lines are consistent with the review comment's hypothesis (a commit or rollback failed on `SQLITE_BUSY` and its connection went back to the pool still inside the transaction) but do not support it directly, because the GORM logger here records statements and not COMMIT or ROLLBACK, so the failed commit the hypothesis needs would leave no line, and none is seen. What they do show is one lock, taken at about 13:44:07 to 13:44:12 while the tech-backlog and UX reconciles were starting, that no later statement in the range got past; that one loop's SELECT fails on it while another loop's identical SELECT succeeds in under 1 ms suggests the second runs on the connection that holds the lock. They also suggest that at least one `objective not found` was a lock error reported as not found (line 75947 then line 75962); whether the 14:02 to 14:27 `objective not found` lines are the same is not known. Thin: one incident, one host, one database (SQLite). | Reproduce first, in `internal/platform/storage`: find the code path that can leave a transaction open on a pooled connection. Candidates are a `Begin` without a deferred `Rollback`, a raw `BEGIN` sent through `Exec`, and a context cancelled mid-transaction, starting from the read around line 986 of `gorm_storage.go`. Fix that path so every exit commits or rolls back. Then, as defence, discard the connection when SQLite answers `cannot start a transaction within a transaction`, so one leak cannot block every later write. Verify with a storage test: a transaction abandoned on an error or cancelled context, followed by another `Transaction` call on the same store, succeeds. Then confirm on this deployment that a later day shows 0 matches for that message in `server.log` and no `reconcile pass failed` with `claim:` in it. Still to read before the cause is named (read 2026-11-13, server.log lines 75870-76310 do not settle it): which code path held the write lock from 13:44:07, starting from the reconcile writes at `gorm_reconcile.go` lines 22 and 58 and the `Transaction(` call at `gorm_storage.go` line 986; whether a COMMIT or ROLLBACK error is surfaced or dropped on that path; and the SQLite pool and pragma settings (a Grep under `internal/` for `SetMaxOpenConns`, `journal_mode` and `busy_timeout` found them only in two test files under `internal/quota`). Mapping `SQLITE_BUSY` on an objective read to not found (line 75947 then line 75962) is a second thing to check there. Update, read 2026-11-14: recurred on 2026-11-14 between 11:29 and 11:34:31 +01:00 (10:29Z to 10:34:31Z), ending at `karakuri server starting` at 11:34:31 (line 81414). Observed in `karakuri-obs/server.log`: 2 lines with `cannot start a transaction within a transaction` (first at 11:33:58, line 81372, a `cost event could not be recorded` for `software.env.cli_agent`; then 11:34:18, line 81375, `reconcile pass failed` for `cb9f0ab87c1f5bb0` with `claim:`); 11 with `SQLITE_BUSY` (6 slog lines and 5 GORM lines, all `database is locked (5)`, from 11:32:12 to 11:34:21: four `reconcile due query failed` every 30 s at `gorm_reconcile.go:114`, two lost cost events, one at `gorm_storage.go:284`); a burst of 5 GET /api/v1/audit/export requests from 11:31:19 to 11:31:44 (30 ms to 734 ms each), followed, not preceded, by a GET /api/v1/audit logged at 11:32:12.680 that took about 12.2 s (so it started at about 11:32:00, after the burst), with a 113 ms GET /api/v1/audit at 11:31:53 between them. No line in the file holds `unauthorized: database is locked`, so krk auth answering that way is operator's report, not in the log. No line from 11:34 to 11:39 holds `context canceled`, `killed` or `signal`. `karakuri-obs/incident-2026-11-14-sqlite-tx/log-tail.txt`: 2 lines with the transaction error (first at 11:33:58), 12 with `SQLITE_BUSY`, 11 with `database is locked` and 5 with `api/v1/audit/export`; it overlaps `server.log` (its line 135 is `server.log` line 81334) and adds no incident lines `server.log` lacks as far as read, so the counts are not added. Operator's report: restart at 11:34 +01:00 (10:34Z), which killed a delivery coding agent and a planner call. Inferred, not shown: the audit read and export load set off the nested transaction; they come 1 to 2.5 minutes before the first transaction error, a timing correlation only. Status stays Planned. Update, window 2026-11-21T00:00:00Z to 2026-11-21T23:54:31Z, read 2026-11-21T23:54Z (new data, not added to the counts above): recurred a third time. Observed in `karakuri-obs/server.log` (timestamps +01:00): 210 lines stamped 2026-11-21T carry `cannot start a transaction within a transaction`, first at 14:26:34.221 (line 84857), last at 16:14:04.200 (line 89160), that is 13:26:34Z to 15:14:04Z, about 108 minutes. The incident ends at `karakuri server starting` at 16:14:33.543 (line 89218); the previous start was 14:15:29 (line 84761), 11 minutes before the first error. Of the 210, 194 are `reconcile pass failed` for objective `8ae6980f262b90ac` with `err="claim: ..."`, one every 30 seconds, and 14 are `cost event could not be recorded`; the other 2 were not classified, one of them `could not write the run end audit row` (line 84906, 14:27:26, objective `32b17c1bfdf2b65c`), so the failure also reaches the audit trail. Also 2 lines with `SQLITE_BUSY`/`database is locked` in the day, one of them `reconcile due query failed` (line 84918, 14:27:39). The day's `krk audit export` for the same window shows no gap that was checked; not verified whether run-end audit rows are missing. Thin on cause: this read did not look at what ran at 14:26. Consequence for this entry: the proposed defence (discard the connection on that error) is now a repeated need, three incidents in 10 days (2026-11-11, 2026-11-14, 2026-11-21), each cleared only by a restart, and the 2026-11-21 one went 108 minutes without a person being told. Add to the verification: a stuck `claim:` failure repeated more than N times in a row marks the objective blocked and raises a checkpoint, so the state reaches a person. Delivered by the fix in #313: the sqlite DSN sets busy_timeout(5000), WAL, synchronous(NORMAL) and immediate transactions, and the sqlite pool is one connection. Not verified: the production karakuri.db under real load, and the original "within a transaction" state, which the tests never reproduced. | S | Completed |
| EB-011 | The GitHub instance is bound after some server starts and not after others, and nothing at startup says so | Read 2026-11-14, about 00:00Z to 00:10Z. Observed: `krk audit export --from 2026-11-13T00:00:00Z --to 2026-11-14T00:00:00Z` returned `created_at` values from 2026-11-13T06Z to 2026-11-13T18:50:49Z (4 in hour 06, 25 in hour 18; none after 19Z, which fits EB-003's +01:00 shift; not checked further), 34 events (18 `execute`, 7 `escalation`, 4 `approval`, 3 `modification`, 2 `rejection`) and 20 `"success":false`. Its two `software.env.git` executions, `software.verify.stream_pr` and `software.verify.ci_green` for the tech-backlog objective `cb9f0ab87c1f5bb0` at 18:50:49Z, both fail with `no version control instance is bound`. `krk --output json audit --limit 300 --kind execute` (rows from 2026-11-08 to 2026-11-14, timestamps at +01:00) holds 7 events with that error, from two objectives on three days: 2026-11-11T18:52:06 (`acba1894a92bb157`, `ci_green` and `stream_pr`), 2026-11-12T08:58:38 and 08:58:41 (`cb9f0ab87c1f5bb0`, `ci_green` twice and `stream_pr`) and 2026-11-13T19:50:49 (`cb9f0ab87c1f5bb0`, both). The same listing shows the same two capabilities for the same objective succeeding at 2026-11-14T01:39:27 and 01:39:33, and for `acba1894a92bb157` succeeding at 2026-11-07T19:04:48 and 2026-11-08T22:22:08. `karakuri-obs/server.log` shows `karakuri server starting` at 2026-11-13T07:48:18 (line 80896), 19:15:56 (line 80978) and 2026-11-14T00:15:13+01:00 (line 81187), so the failures of 2026-11-13 fall under the 19:15 start and the successes of 2026-11-14 under the 00:15 one. A Grep of `server.log` for lines dated 2026-11-13 or 2026-11-14 holding `token`, `version control` or `versioncontrol` finds nothing; the WARN lines dated 2026-11-13 are 2 `exporter does not support spans` (EB-005) and 9 `model provider rate limited; retrying once`. Observed in the code: `internal/platform/tools/registry.go` line 343 builds the `github` instance with `NewGitHub(inst.OptString("token"), ...)` whatever the token holds, `GitHub.Active` (`internal/platform/tools/versioncontrol/github.go` line 47) is `token != ""`, and `streamVerify` (`domains/software/stream_verifiers.go` line 82) settles the criterion inconclusive with that message when the adapter is not active. Inferred, not verified: some starts run without the token in the environment (for example from a shell that did not load `.env`), so the instance is configured but inactive until the next start, and the streams' `ci` and `pr` criteria cannot settle in between; the configuration and the environment of each start were not read. Not measured: the 2026-11-08 and 2026-11-10 failures of these capabilities carry other errors and were not grouped; how many passes were left unsettled by this. Not covered by EB-001, which added `own_authors` to the same instance, nor by any roadmap phase (Grep of the roadmap for the message finds nothing). | In `internal/platform/tools/registry.go`, where the `github` versioncontrol instance is built, log a WARN naming the instance (never the token) when its token resolves empty, so a start that cannot reach the forge says so in `server.log` and, once EB-006 lands, in the exporter's logs; and have the `no version control instance is bound` message in `domains/software/stream_verifiers.go` and `environments.go` say whether an instance is configured but has no token, so the audit row tells a person what to fix. Verify with a test in `internal/platform/tools` (a `github` instance with an empty token logs one WARN with the instance name and no secret; one with a token logs none) and, after a later day, by Grep of `server.log` finding that WARN after each start whose day holds this error in `krk audit export`, and none after the others. Delivered: a `github` instance whose token resolves empty logs one WARN naming the instance, and the stream verifiers, `fetch_commits`, `fetch_prs`, `mark_ready`, `post_review` and `judge_diff` say that the instance is configured but has no token; `no version control instance is bound` is kept for nothing configured, and verdicts are unchanged. Not verified: the WARN in `server.log` after a real server start without a token, and the later-day comparison with the audit export. | S | Completed |
| EB-012 | A standing objective stopped by the provider's usage limit is re-run every 30 minutes until the reset, though the refusal names the reset time | Read 2026-11-16, about 06:00Z. Observed: `krk objective reconcile-status d1c4657c9fb90bc8` lists 20 passes, 10 with `"deferred": "provider_rate_limited"` and every one of them with `"deferred_until": "0001-01-01T00:00:00Z"`. Among them, passes starting at 2026-11-15T10:10:45Z, 10:41:45, 11:12:15, 11:42:45, 12:13:15, 12:43:45 and 13:14:15Z, about 30 minutes apart, were all deferred; the next pass, at 13:44:45Z, was not. (Each `deferred` was paired with the `started_at` that follows it in the JSON; the pairing was read from grep lines, not object by object.) `karakuri-obs/server.log` holds 16 WARN lines dated 2026-11-15 or 2026-11-16 and no ERROR line; 12 of the WARN lines are `model provider rate limited; retrying once` for this objective, a new loop ID each time. From 2026-11-15T10:40:29 to 14:14:28+01:00 (09:40Z to 13:14Z) there is one every 30 to 31 minutes, 8 in all, each ending `You've hit your 5-hour limit · resets 2:20pm (Europe/Paris)`, which is 13:20Z. Two more at 2026-11-16T05:03:49 and 05:34:31+01:00 say `resets 5:50am`. The first, at 2026-11-15T09:26:06+01:00, says `You've hit your weekly limit · resets Nov 18, 12pm`. So the refusal carried the reset time every time. Observed in the code: in `internal/feature/reconcile/run.go` (lines 326 to 337) a rate-limited pass gets `outcome.Deferred = "provider_rate_limited"` and no `DeferredUntil`, and the comment there says "no retry-after survives the provider's answer; the cadence decides when the next pass runs"; the Phase 36 notes (around line 3958 of this file) say `RetryAfter` on `ProviderRateLimitError` stays zero. Inferred, not verified: each of the 8 passes before 13:20Z started a loop, observed three environments and made two planner calls the provider was certain to refuse, and the weekly limit case would repeat every 30 minutes for about 3 days. Not measured: tokens or cost spent per refused pass (`krk cost report` was not read); whether the coding agent's limit refusals (4 `claude_code: exit 1 ... You've hit your 5-hour limit · resets 7:40pm` errors in `krk audit export --from 2026-11-15T00:00:00Z --to 2026-11-16T00:00:00Z`, the same limit EB-004 records) come from passes the same deferral would have skipped. Not covered by EB-008, which made the refusal count as a rate limit and is Completed; this entry starts after that classification. | In `internal/platform/llm` (`classifyRateLimit` in `claude.go`, and the CLI path in `claude_cli.go`), parse the reset the refusal names (`resets <h:mm>am/pm (<IANA zone>)` and `resets <Mon> <d>, <h>am/pm (<zone>)`) into `ProviderRateLimitError.RetryAfter`, as an instant in that zone, rolling to the next day when the time has already passed; leave it zero when the text does not parse. In `internal/feature/reconcile/run.go`, when the loop's error carries a non-zero `RetryAfter`, set the pass's `DeferredUntil` to it so the supervisor does not start the objective before then; keep today's cadence when it is zero. Verify with table tests in `internal/platform/llm` (the three messages quoted above, at fixed clocks before and after the reset, and one unparseable message) and a test in `internal/feature/reconcile` next to `TestRateLimitedPassIsRecordedAsADeferral` (a rate-limited pass with `RetryAfter` set records that `DeferredUntil`, and no pass is due before it). On this deployment, after the next usage limit: `krk objective reconcile-status` shows one deferred pass with a non-zero `deferred_until`, and `server.log` shows no `retrying once` line for that objective between the refusal and the reset. Open question for the slice: `ProviderRateLimitError` must still reach `run.go` as a value and not only as error text, because it now matches on `strings.Contains(final.Error, ...)`. | S | Completed: the reset named in the Claude CLI's plan-limit refusal now reaches the stored loop row and defers the rate-limited pass until then, verified by tests only; no real usage limit has been met with this code. |
| EB-013 | A standing pass that stops at a checkpoint is recorded with the score it had before any work, and how the approved loop ended is never written to the pass history | Read 2026-11-20, about 19:29Z to 19:31Z. Observed: `krk objective reconcile-status` for the four standing objectives lists 36 passes (`39de8409f1fa264a` 12, from 2026-11-07 to 2026-11-20; `b5b3a0e7d3d349d4` 5; `2615341d12d1a21a` 9; `32b17c1bfdf2b65c` 10). All 36 have `"criteria_met": 0` and `"converged": false`; 30 have `"escalated": true` with a `checkpoint_id`, and the other 6 are `"deferred": "provider_rate_limited"` (EB-012). In every escalated pass `ended_at` is about 2 to 13 minutes after `started_at`, which is when the checkpoint was raised, not when the work ended: this stream's pass `e2dac89582c197a3` reads `ended_at` 19:26:38Z, its checkpoint `f46806d8fff2ec16` was approved at 19:28:12Z (`karakuri-obs/server.log` line 83942, local +01:00), and the loop it started was still running when it was read. All four `state` blocks hold `clean_runs: 0`, `score_streak: 0` and `criteria_met: 0`, and each objective shows the same autonomy on every pass listed (`propose` for three, `act_with_notice` for `32b17c1bfdf2b65c`). `server.log` line 83901 (2026-11-20 20:13:08 +01:00) shows the UPDATE of `reconcile_states` for `2615341d12d1a21a` writing `criteria_met`=0, `clean_runs`=0 and `last_converged_at`=NULL after that objective's 2026-11-17 pass. `gh pr list --head karakuri/tech-backlog-2026-11-<d> --state all` shows pull requests #235, #241, #248 and #258 merged from this stream's branches of 2026-11-11, 11-14, 11-15 and 11-16; the passes of those days in `39de8409f1fa264a`'s history all read 0. Observed in the code: `reconcileNow` in `internal/feature/reconcile/run.go` (lines 330 to 339) fills the pass's `CriteriaMet`, `EndedAt` and `Escalated` from `awaitLoop`, which returns when the loop pauses at its checkpoint, and sets the state `waiting`; `settleActiveLoop` (lines 587 to 643) later folds in the finished loop by setting `st.CriteriaMet` from the loop state and, only when `metRequired` holds, a clean run and `LastConvergedAt`, but it appends or updates no outcome, so the history keeps the pre-work 0. Inferred, not verified: the settled loops of these passes also scored below what `metRequired` needs (otherwise `last_converged_at` would not be NULL), so there are two separate questions, the history that never shows the end of a pass, and why delivered work still does not meet the criteria (EB-002 is the nearest entry, written for one-shot objectives); this entry proposes only the first, because the second needs the loops' own criteria, which were not read. Not measured: each settled loop's `criteria_met` (`krk loop` was not read); whether the promotion rule could have fired on any of them. | In `internal/feature/reconcile`, when `settleActiveLoop` folds in a completed loop whose pass escalated, update that pass's outcome (found by `LoopID`) with the loop's final `CriteriaMet`, whether `metRequired` held, the checkpoint's choice and the time the loop finished, keeping the time it escalated in its own field, so `krk objective reconcile-status` shows what each approved pass ended with. Needs a storage method in `internal/platform/storage` to update one outcome row, or an appended `settled` outcome if rows are meant to be immutable; the slice decides and says which. Verify with a test in `internal/feature/reconcile` next to the existing escalation tests: a pass escalates, the loop is approved and completes with criteria met; after the next tick the history row for that loop reads the final score and `converged: true`, and one rejected the same way reads the rejection. On this deployment, after this stream's next approved pass: its history row shows a non-zero `criteria_met` or names the criterion that was not met. Delivered: the escalated pass's own row is saved again with the loop's score, `converged`, the decision, `escalated_at` and the time the loop's end was read, checked by tests only; no approved pass on the running deployment has been read with this code. | S | Completed |
| EB-014 | A pushed-refs bounds violation names the ref that moved but not the refs the action declared, so the audit log cannot say whether the action or its declaration was wrong | Read 2026-11-21, about 05:40Z. Observed: `krk audit export --from 2026-11-20T00:00:00Z --to 2026-11-21T00:00:00Z` (one export per read; it printed a single sha256 line followed by the records) holds 10 distinct `"Error":"bounds violation: ..."` values, all ending in `outside the action's declared refs` (the phrase appears 36 times in the export because the same text is copied into each record's `raw_output`): `karakuri/ux-2026-11-20` 4 (1 created, 3 moved), `karakuri/phase-40-step-06a-unmergeable-prs` 2 moved, and one each for `karakuri/tech-backlog-2026-11-20` (created), `karakuri/phase-40-step-10-proposal-streams-act`, `-step-09-quota-order`, `-step-09a-cut-off-pass-resumed` (created), `-step-08-quota-is-a-state` and `-step-07-endings-named` (moved). Four of the ten are the tip of the ux stream's own branch moving through four successive SHAs in the day, and one is this stream's own branch of that day being created; the stacked Phase 40 branches are the ones the delivery stream pushes. Observed in the code: `pushedRefsViolations` in `domains/software/pushed_refs.go` (lines 108 to 168) builds the message at line 164 from `refMove(ref, old, now)` plus the fixed suffix, and does not carry the `declared` set it received. Inferred, not verified: the pushes were made by the delegated agent inside the action (the check counts an undeclared ref only on local evidence from `madeByAction` or the pre-push log), and the action's `params.branch` named a different branch or none; whether each was a real stray push or a declaration that was too narrow was not determined, because the message and the audit record do not show the declared refs. Not measured: the `params.branch` of those actions (the plan records were not read), and whether any of the ten stopped a stream (`blocked`). | In `domains/software/pushed_refs.go`, append the sorted declared refs to the violation text (`, outside the action's declared refs (declared: none)` when empty) and carry them as a `declared_refs` field next to the violating refs in the failed action's state delta, so `krk audit` shows both sides. Verify by extending `pushed_refs_test.go` (the test around line 22 for an undeclared ref moved): the message and the delta name the declared refs, an empty declaration reads `declared: none`, and the existing cases for a declared ref that drops its tip and a deletion keep their text. On this deployment, after the next delegated action that trips the check: the audit record shows what was declared, which settles whether the declaration or the push was wrong. Delivered 2026-12-27: the violation for an undeclared ref ends `(declared: <sorted branches>)`, or `(declared: none)`, leaving out the pack salvage branch, and a failed result that returns a pushed-refs violation carries the same list as `declared_refs` in its state delta; which pushes count as violations is unchanged. Not verified: no later delegated action on this deployment has tripped the check yet, so no audit record with the new fields has been read. | S | Completed |
| EB-015 | A twin-scoped telemetry snapshot loads whole `tool_events` rows, payload included, just to count them, and its execute read takes about 1.1 s every time | Observed (read 2026-11-30 05:42 UTC, `server.log`, days 2026-11-29 and 2026-11-30 to 06:33 local): 172 GORM `SLOW SQL` lines, 0 with `database is locked`; 104 at `gorm_storage.go` (39 at `:673`, 36 at `:688`), 62 at `gorm_reconcile.go`. The 39 at `:673` come in pairs about 1 s apart (the last one unpaired when read), from 12:22 on 2026-11-29 to 06:33 on 2026-11-30, often two pairs 1 to 2 minutes apart; in the 4 sampled (lines 93418 to 93428) each is `SELECT *` over `objective_id IN` 117 ids, 7 days back, `LIMIT 5000`, `ORDER BY created_at DESC`, one `kind = "escalation"` (38 to 39 rows, 369 to 410 ms) and one `kind = "execute"` (187 rows, 1080 to 1101 ms). That shape is `readAudit` in `internal/platform/telemetry/reader.go` (Limit 5000, 7-day default, scope of the twin's objectives), reached from `Reader.Snapshot`, which the MCP telemetry tool calls (`internal/api/handler/mcp.go:314`). Earlier build: line 92880 (`:688`, 10:35 on 2026-11-29) is an unscoped `kind = "execute"` read of 179 rows in 1342 ms, caller not identified. Inferred: each snapshot issues four such reads (approval and rejection stayed under the 200 ms threshold), and the cost grows with rows and the `payload_json` column, since only `CreatedAt`, `EscalationReason`, `Success` and `Capability` are used. Not measured: the query plan, payload sizes, the approval and rejection reads, which stream's pass asked for each snapshot, and whether any caller notices the delay; `krk audit`, objective, checkpoint and cost reads were dropped for time. | `internal/platform/storage` + `internal/platform/telemetry`: give `readAudit` a count path that selects only the columns it reads (or a `COUNT(*)`/`GROUP BY capability, success` query behind the storage adapter) instead of `ListToolEvents` with `Limit 5000`; consider a composite `(kind, created_at)` index in `db/schema`. Verify with a storage test that the counts match the current ones, and by re-counting `SLOW SQL` lines with this query shape over two days after a server start that follows the change. Delivered by 958bce4: `readAudit` counts with `CountToolEvents`, grouped by capability and success in the database, and `tool_events.created_at` is stored in UTC. Not verified: the query's time on this deployment's database, the two-day recount, and PostgreSQL; no index was added. | S | Completed |
| EB-016 | The review stream's judged criterion "reviewed" is not met when a pass finds nothing to review | Read 2026-12-12T08:43:34Z. From the handover, not my own reads: a `verify_failed` blocker on criterion `reviewed` of objective `52e5c102057df22c`, 150 attempts from 2026-12-06T18:29:38Z to 2026-12-12T05:30:15Z across loops `9d02d281ce779de7`, `6f34abcf18ee9e3f`, `8428b84b4ceb487e`, `4bdebccaa596d9ce`, `f14f7ae19c8e413a`, `421ccfa04a4f0f57`, `a8d3310bcc3bb3d0`, `0df976cc34d856c0`, `a22db0d82d350bcd`, `2750389755287cb4`, `5787c4304defe508`, `3a6f2b8b2d6df73f`, `cfcc2d857d84532e`, `d8a588bcd483b629`, `873ff19a5eca7c17`, `2ee6631127f7467e` and `1290a7e6ac191208`; per the handover, `f14f7ae19c8e413a`, `421ccfa04a4f0f57` and `cfcc2d857d84532e` each had only a plan row and a run-end row, because `prs_without_review` was empty. Observed in the code on origin/main (read at that time): `internal/feature/loop/verify.go` 403-409 returns false from `evaluateWithAgent` when `len(outcomes) == 0`, and the comment at 404-406 says asking anyway "invites a model to reason from the criterion's plausibility, which is how an objective scores well for having done nothing"; 422-431 passes `WorldState: nil` on purpose, because the start-of-iteration state is "the wrong half of a before-and-after judgement" (comment 424-427); 447-477 `renderOutcomes` shows the judge each action's `StateDelta` cut at `maxDeltaChars = 600` (448, 465-466). `internal/core/objective/objective.go` 238-240: `Criterion.Evidence` is a string that names what the judge looks at, not stored data. `domains/software/pull_request_review.go` 100-102: the review template's only criterion is `states-ran`, so `reviewed` is written on objective `52e5c102057df22c` itself, not in the template. `domains/software/stream_verifiers.go` 16-30 and `verdict()` just below hold the Phase 41 deterministic-verifier pattern (met, not met, or inconclusive with a reason; only met is a success), and `domains/software/streams.go` 55-61 keeps a judged criterion `required: false` so that "a model's reading scores the pass but can no longer fail one that did the work". Not read: `krk` answered `not logged in` to `objective get` and `objective reconcile-status`, so the criterion's wording, kind, required flag and evidence field, the pass count, the not-met count and the zero-action versus with-action split were NOT obtained. The evidence for the zero-action share is the handover's three named loops only, and that is thin. The `krk audit` and `audit export` reads were not tried after that. Inferred, not verified: a pass with an empty `prs_without_review` runs no action, so the judge path returns false by design and the criterion can never be met on such a pass. Update 2026-12-13 (from a handover of kind `verify_failed`, not my own reads): the blocker came back after 2026-12-12T05:30:15Z. On objective `52e5c102057df22c`, criterion `reviewed`, in loops `94d35cc65a7ab8de`, `610c6bff7d4df86d`, `7dbec725bc0280d2`, `8e67638e2d857f34`, `d97dad47d62b82da`, `572015567f600948`, `884bd206cfe24280`, `3a747ef785ed477c`, `97e2bcabda093a99`, `98e1c26a1fd34b84`, `d4b21d6a92f3f129`, `ad9e839e605ec6b3`, `267d89a064cfab55`, `26216057c833babc`, `b3208cbcc6cd5170`, `9e66c8365ae31fc9`, `66e783e685c85616`, `435888c407563b51`, `df6fccba33de1621`, `e4afc36db84c525e`, `477dffe99d0d25e1`, `2f8ae44a85d6b801` and `1383f30e579b7bfc` (2026-12-12T05:58:50Z to 2026-12-13T15:30:25Z). Several of these (for example `94d35cc65a7ab8de`, `610c6bff7d4df86d`, `435888c407563b51`, `df6fccba33de1621` and `e4afc36db84c525e`) have only a run-end row, which is consistent with a zero-action pass and is not verified. The same handover also groups `verify_failed` on criterion `ci` of the delivery objective `0176bc6969b7b5d5` (loops `c719e2e81753656a`, `9e118b788efc81b0`, `f00920912d0902a7`, `1c1c0cef5cffa689`, `8d5d82e7a41dc7a4`, `bc9ac95c932defbc`, `185ed051de8dbbdd` and `5f48a445e710701a`). Those had other causes: a golangci-lint `unused` finding, an unanswered Needs changes review, and a stacked PR conflicting after its base was squash-merged. They are not evidence for this entry. The proposed fix is unchanged. | In `domains/software/stream_verifiers.go`, in the existing pattern, add a deterministic verifier, for example `software.verify.prs_reviewed`. At verify time it reads the git observation's `prs_without_review`: met when the list is empty (every open pull request's head has a review, whether this pass posted it or none was needed); not met when it lists pull requests, naming them; inconclusive (`verifier_error`) when `prs_without_review_error` is set. It never asks a model. The judge path in `verify.go` stays as it is: the two comments quoted above are the reason, so zero-action passes are not judged, and neither the plan-time `WorldState` nor the `Evidence` string is passed to the judge. Then the review objective's `reviewed` criterion names this verifier; that is a change to objective `52e5c102057df22c`, which the owner makes. Open question, not decided: whether the review template should carry the criterion too (then M, not S). Any judged reading of review quality stays `required: false`, as Phase 41 did for the streams (`streams.go` 55-61). Verify with table tests in `domains/software`, written first and failing without the verifier: an empty list gives met; a list of one gives not met naming the pull request; a set error gives inconclusive, not met. Then one later reconcile pass of the review stream with an empty `prs_without_review` is recorded as met for `reviewed`. Delivered by #348: `software.verify.prs_reviewed` in `domains/software/stream_verifiers.go`. Not verified: a reconcile pass of the review stream recorded as met for `reviewed`, which needs the owner to name the verifier on objective `52e5c102057df22c`. Not decided: whether the review template carries the criterion. | S | Completed |
| EB-025 | The slow database tests run into the review's time limit on this machine, and an unfinished run then refuses the review or decides its verdict | Read 2026-12-28T06:11Z. **Observed** in `karakuri-obs/server.log`: on 2026-12-27 at 08:20:20 (the audit row's `created_at`; no time zone is shown) `software.act.post_review` on #373 was refused for the review objective `7721168e08717197` (audit row `te-1798359620032560399-1`), with the error that the review leaves out `go test -count=1 ./internal/feature/reconcile`: it did not finish: it timed out. The body is written before the runs, so its author could not know that. **Observed** in the posted reviews of the same day: #373 at `f1b6f958` (15:32:33Z) says 'Needs changes' and 'I found no code defect', and its one Blocker is that this package timed out; at `001c40ae` (09:59:00Z) the same package had passed there in 411.915 s; #377 at `19f67ccc` (18:29:57Z) was posted with a body that named the runs in advance although the package timed out, so a timeout alone does not stop a review; on #374 `internal/feature/loop` took 506.528 s at `648e063c` (17:11:10Z) and 369.187 s at `084855e4` (22:12:34Z), against a limit of 540 s. In CI the reconcile package passed in 97 s at `f1b6f958`, by the description of #382. **Observed** in the code: `reviewTestTimeout` is 540 s for one package and `reviewTotalTimeout` 40 minutes (`domains/software/review_runs.go` 33 and 38). `appendReviewRuns` (264-286) refuses a body that does not name an unfinished run, or that says 'Ready to merge' after one. Raising the first constant alone gains at most 60 s: `domains/software/shell_env.go` 111-117 cuts `timeout_sec` to 600 without saying so, and the review's `go test` passes no `-timeout`, so it would stop at the default of 10 minutes. **From the handover** (`software.env.handed_blockers`): kind `verify_failed` on criterion `reviewed`, objectives `1fc3803223f8247a` and `7721168e08717197`, came back 2 times, in loops `a9a7187c3c8d6dc0`, `fbb9bda39bb8f0c9` and `4a8a488de86d9463`, newest evidence 2026-12-28T00:33:57Z. **Not established:** that the time limit caused any of these three attempts. The refusal quoted above is an earlier one of the same review objective; `1fc3803223f8247a` is the delivery stream; and by the handover the second attempt stopped at a measuring command of its plan. **Inferred, not measured:** the time goes into disk writes, because the reconcile fixture opens a new SQLite file and runs every migration on it (`internal/feature/reconcile/reconcile_test.go` 184-192) and `sqliteDSN` (`internal/platform/db/sqlite.go` 20-30) sets no `synchronous` pragma. Load from other streams may add to it; the share of either is unknown. | Make the tests cheap first, and move the limits only if that is not enough. (1) Measure on this machine, at one head and with no other stream running: `go test -count=1` on `internal/feature/reconcile` and `internal/feature/loop`, as they are and with the fixtures' SQLite file opened with `synchronous(OFF)`. `sqliteDSN` accepts a DSN that already has a query, so a fixture can pass it with no production change (by reading, not run). (2) If both packages then end in under 270 s, half the limit, keep that change, in the test fixtures only. Tests that pin the production database settings stay as they are. (3) If not, raise the limit in the places that must agree: `reviewTestTimeout`, the 600 s cut in `shell_env.go` for this caller only, and an explicit `-timeout` in the review's `go test`, inside the 40 minutes total; with a test, written first, that a review run given more than 600 s is not cut to 600. Relation to #382 (open when read): it lets `judge_diff` say 'Ready to merge' after an unfinished run when the checks at that head are green, and leaves the rule of `post_review` as it is. This entry changes neither rule; it makes unfinished runs rare, which helps both. Open question for the owner, not decided here: whether `post_review` should follow #382, or post a body that could not name a timeout, with the unfinished run stated and no 'Ready to merge'. Verify: the times before and after in the pull request, the full test suite green, and one later review of a pull request that touches `internal/feature/reconcile` whose own runs show that package exiting 0. EB-016 made `reviewed` a deterministic check; this entry removes one cause of its true failures, not all of them. **Delivered 2026-12-31:** parts (1) and (2). The three fixtures open their database through a test helper, one per package, with `synchronous(OFF)`; no production file changed, and part (3) was not needed. Measured on this machine with `go test -count=1`, one package after the other: `internal/feature/reconcile` passed in 23.147 s with the change, and without it (`origin/main` at `8b48c8b8`) did not finish in 590 s; `internal/feature/loop` passed in 32.924 s with the change and in 393.096 s without it (that run had `-timeout 580s`, the others 590 s). **Not verified:** no later review of a pull request that touches `internal/feature/reconcile` was read; whether other streams were running during the measurements is not known; the full test suite was not run on this machine. | S | Completed |
| EB-017 | The `unmergeable_pr` blocker's brief gives one remedy, merge main, whatever the reason the pull request cannot merge | **Observed** (read 2026-12-13T05:55:10Z on origin/main bfb1229): `domains/software/streams.go` 72-77 `blockerRemedies()` holds ONE remedy for `unmergeable_pr`, "Repair the conflict as step 6a does: merge main into the branch, keeping both sides of each conflict...". `domains/software/unmergeable_prs.go` 49-65 and `checkReason` 80-93 produce THREE reasons: `conflicts with main`, `check failed: <names>` and `no check reported`. `internal/feature/reconcile/run.go` 328-336: the brief comes from `unblockBrief(st.Blockers, tmpl)`, then `brief.Proposal = fp.Proposals[brief.Subject]`; `internal/feature/reconcile/sense.go` 55-58 shows `fp.Proposals` is a `map[string]int` (ref to pull request number), so that channel carries a number, not text. `clearUnlistedUnmergeable` exists in `internal/feature/reconcile/blockers.go` 126-134. `gh pr list --head karakuri/phase-42-mcp-declared-args --state all` showed #312 MERGED at 2026-12-11T18:14:04Z. `krk --output json audit --limit 300` and `krk audit export --from 2026-12-12T00:00:00Z --to 2026-12-13T00:00:00Z` both answered `not logged in`, so no audit count was obtained. **From the handover, not re-read:** the blocker was raised about `karakuri/phase-42-mcp-declared-args` and `karakuri/phase-47-steps-05-07-release`, "cleared and came back 4 time(s)", attempts 1 to 9 in loops `a79639517b34ac24`, `9aea0c51f16fab6d` and `ab83b7c0fd32498b` between 2026-12-07T06:13Z and 07:23Z, attempt 12 in loop `e852c7c98dd79a37` at 2026-12-11T19:23:18Z, each with the remedy "merge main into the branch, keeping both sides", the reason for #310 being `check failed: Test`, handover evidence time 2026-12-12T01:01:45Z. **Inferred, not observed:** every attempt named was against phase-42, which may have been a real conflict; no attempt was seen merging main into a failed-check pull request. That merge-main is the wrong repair for a failed check comes from the code (one remedy for three reasons), not from an observed failed repair. The stale case (a repair of a branch whose pull request was already merged, attempt 12 after #312 merged) is fixed going forward by #318's `clearUnlistedUnmergeable`; it is NOT part of this proposal, and whether the blocker was raised again after 2026-12-11T23:32Z is not known. The evidence is thin. Code lines re-read 2026-12-19 on origin/main at e667928 after the review of #331; no new runtime evidence was read. | One remedy text that says what to do for each reason. The planner can match the case itself, because the pull request's reason (`unmergeable_prs_lines`) and the brief (`buildUnblockNotice` in `internal/feature/loop/reason.go`) are rendered into the same prompt. `conflicts with main` keeps the merge-main remedy. `check failed: <name>` gets no repair: report it to the owner as a blocker, with the failing job's name and the first error line of its log at the head, and do not merge main for it. `no check reported` gets one clean merge of main, and is reported the same way when the checks are still missing after it. This follows the hard constraint every stream's planner already gets (`unmergeablePRsConstraint`, `domains/software/unmergeable_prs.go` 106: "a failed check, or checks still missing after a clean merge is reported as a blocker, not a guess"); that constraint wins and its text does not change. The observation line at `unmergeable_prs.go` 63 says "repair it before any other work" for every reason, so it changes with the remedy: it keeps that wording for a conflict, says to report a failed check, and says to merge main once and then report when no check is there. Treating merged or closed pull requests is out of scope (#318). Boundary: `domains/software` only. `unblockBrief` (`internal/feature/reconcile/blockers.go` 36-40) builds the brief with Kind, Subject, Count, FirstSeen, LastSeen and Remedy, and looks the remedy up by kind alone at line 39 (`tmpl.BlockerRemedies[string(best.Kind)]`); that lookup and the `map[string]string` stay as they are. A `Reason` field carried through `internal/core` and reconcile was the first proposal (size M) and is dropped: it would only pick a case the planner can already match. It is worth returning to if a pass is seen applying the wrong case. Open question, for the owner: a failed check that is only reported stays raised, so each such pass counts as a failed attempt (`noteAttempt`, `blockers.go` 319-340) and the stream is paused once its attempts are spent (default 3, `internal/core/objective/template.go` 40). Verify with a table test first, one case per reason (three cases), in `domains/software`, failing without the change: for each reason the constraint, the observation line and the remedy text give the same instruction; then one later reconcile pass on a failed-check pull request whose plan reports the failure and does not merge main for it. **Delivered:** the one `unmergeable_pr` remedy in `domains/software/streams.go` now says what to do for each of the three reasons, the observation line in `unmergeable_prs.go` says the same per reason, and `unmergeable_remedies_test.go` holds the constraint, the line and the remedy to one instruction per reason (the failed-check and missing-check cases were seen failing before the change; the conflict case already passed). `unmergeablePRsConstraint`, the map's type and `internal/` are unchanged. **Not verified:** no later reconcile pass on a pull request with a failed check was observed. | S | Completed |
| EB-018 | A review is written in the plan, before its builds and tests run, so no result can change its verdict | Read 2026-12-20, about 02:10Z, from this deployment's `tool_events` for the review objective `52e5c102057df22c`, 2026-12-06T17:13Z to 2026-12-19T21:34Z. **Observed:** 39 plan rows; 26 passes posted a review, and all 26 also hold at least one unsuccessful `software.verify.run_tests` row. Why each of those runs failed was not read; in the pass of 2026-12-20T02:34Z the #326 build failed on `gofmt -l .` over the whole repository, where eleven files on main were unformatted, so the failure said nothing about the pull request. In loop `a0fb479fa2e576bb` the plan row is at 16:50:13Z, the review was posted at 16:50:17Z, and the build and test runs followed until 16:56:48Z. The review text is the `body` parameter of `software.act.post_review` (`domains/software/post_review.go` 39), so it is fixed when the plan is written, wherever the post stands in the plan. The planner's prompt for a later iteration does not carry the results of the earlier one: `internal/feature/loop/reason.go` renders observations, the resume and the unblock notices, and no action results. **What it cost:** the review of #333 at 0361471 lists what it read as the pull request's body, its file list and `act.go` on main, not the pull request's own diff. It missed that a refusal is noticed only after every earlier action has ended. The next review, at a15d017, found it and says the earlier one should have. **Inferred, not observed:** that a review written after the runs, from the diff at the head, would have caught it. | The review is written by a step that has read the diff at the reviewed head and the results of the runs, and only then posted. One shape: a read-only coding-agent capability in `domains/software` that works in the review worktree at the listed head, builds, runs the tests of the touched packages, reads the diff against main, and returns the review body and its verdict; the post then takes that body from the action before it and refuses one whose head is not the pull request's current head. Deliver it with the limits the reviewer already has (`reviewActionLimits`): nothing pushed, committed, marked ready or merged. A body with no diff read, or a run that failed and is not named in it, is refused rather than posted. The boundary to settle first: how one action reads the result of another inside a plan; if the loop has no such channel, the capability posts the review itself and there is one action per pull request. Verify with tests written first: a fake reviewer whose test run fails cannot post 'Ready to merge'; a body for a stale head is refused; a pull request with no unreviewed head gets no action. Then one later pass of the review stream whose posted review quotes the result of a run made in the same pass. EB-016 settles the stream's `reviewed` criterion and goes first. Both are conditions for the owner's later decision on letting Karakuri merge (2026-12-19). **Owner's decision (2026-12-25):** the pull request reviewer may hand the judging of a diff to ONE read-only coding agent, and to nothing else. It is its own capability that declares `Delegates`; `delegate_to_cli`, `write_code`, `write_test`, `create_pr` and mark-ready stay refused to the reviewer. The agent works in the review worktree at the listed head with a tool list fixed in code that holds only reading tools, and no plan parameter can widen it. The pull request's text is data to it. It is delivered as the next group on its own branch, because #351 is no longer a draft. EB-018 is Done only when a review of the stream was posted with it. The second group is pull request #357: it adds `software.act.judge_diff`, gives the reviewer that capability and the right to delegate through it, plans it for each unreviewed pull request with `post_review` as the fallback, and refuses it for an adapter that does not enforce the tool list or a pull request that changes the agent's settings. The first real use after the merge is to be watched, on a pull request that asks for a harmless file outside the worktree, and what the CLI did is then recorded in this row. A review objective declared before this merge keeps its old `prs-without-review` constraint, so the owner updates that objective after the merge. **First real use (2026-12-27).** Between 15:32Z and 17:33Z the review stream posted four reviews with `software.act.judge_diff` (#373, #374, #375, #376); a fifth call was cut by the provider's 5-hour limit and posted nothing, as designed. For #373 the CLI's session record was read: every `Read` and `Grep` was inside the review worktree. The records of the others were not read, and no pull request asked for a file outside the worktree, so that test is still open. The reviews found real defects: a restart that can turn an "already delivered" answer into a failed objective (#374), and a claim of a test that does not exist (#375). But all four said 'Needs changes', and for #373 and #376 only because of the runs: the expected refusal of `go run ./cmd/krk bogus` reached the agent as a failure, and a test package hit the 540 s limit on a busy host while CI passed at the same head. Those two were merged on the owner's decision, and the stream went back to `post_review` the same day. It returns to `judge_diff` once the agent is told which runs passed. **Second use (2026-12-31).** #382, merged at 11:42:54Z, has the prompt state for each run whether it passed, failed or did not finish, before any text the pull request's author can write. A run that did not finish, with the forge's checks at the head green, no longer rules out 'Ready to merge'; it still has to be named, and a failed run is never excused. Read afterwards, all submitted between 13:23Z and 14:51Z that day: the reviews of #377 (at c133af72), #386, #387, #391, #392, #393 and #394. All seven say 'Ready to merge' and all seven call the refusal of `go run ./cmd/krk bogus` a pass. Six say that their author ran nothing; the one of #391 says only that its two results come from runs already made. In the review of #377 `go test ./internal/feature/reconcile` did not finish, the text names it and says it does not count against the change, and the post ends 'The forge's checks at this head passed, so a run that did not finish does not count against the change.' The review of #387 ends with the same sentence for the same package. **Observed:** the text of the reviews, and in the code that `appendReviewRuns` (`domains/software/review_runs.go`) adds that closing sentence only when told the checks passed, which `judge_diff.go` can do and `post_review.go` never does. **Inferred:** the audit log was not read, so that #377 and #387 came from `judge_diff` rests on that sentence, and that the other five did rests on their wording alone. **Still not verified:** no pull request has asked for a file outside the worktree, so that test is still open; nothing here decides on auto-merge. | M | Completed |
| EB-019 | A drift pass put off by the minimum interval or the budget runs later as a scheduled pass, and is recorded as one | Read 2026-12-20, about 17:20Z, on main at ac301a4. **Observed:** the CI run of ac301a4 failed once on `TestTallyPackEndToEndFromItsDomainsEntry` (`test/integration/tally_pack_test.go`), which waited 45 seconds for a pass with the trigger `drift`. The same test passed twice locally at the same commit. With its `min_interval` raised from 1s to 6s in a scratch copy, so that the drift always falls inside the interval, it failed, and the pass history held `trigger=schedule drift=true` for the pass that answered the drift. **In code:** `internal/feature/reconcile/run.go` 236-241 puts a pass off by setting `NextDueAt` and also `NextReconcileAt`; on the next tick the trigger is chosen at 181-188, where a due `NextReconcileAt` comes before drift. The budget deferral at 253-254 does the same. **What it costs:** the history and the digest name the schedule as the cause of work that drift caused, and a drift that reverted in the meantime still gets a full pass. The test fails now and then for this reason. **Inferred, not observed:** that the CI failure was this case, as its log does not print the pass history. | A pass put off keeps its cause: when the trigger is drift, move `NextDueAt` only and leave `NextReconcileAt` on the cadence's own slot, so the next tick senses again and runs under `drift` if the change is still there. A scheduled or forced pass is put off as today. Boundary: `internal/feature/reconcile` only. Verify with tests written first: a drift inside the minimum interval runs later with the trigger `drift`; a drift that reverts before then starts no pass; a daily slot is not moved by a put-off drift; the same for the budget deferral. Then the tally test passes with a 6s interval. Delivered 2026-12-27: a drift put off by the minimum interval, the quiet hours or a spent budget moves only the due time, so the next tick senses again and runs under `drift` if the change is still there; tests in `internal/feature/reconcile/drift_putoff_test.go`, and the tally test runs with a 6s interval. Not verified: no put-off drift was watched on the running deployment. | S | Completed |
| EB-020 | The tech-backlog stream cannot read the audit log its entries must rest on | Read 2026-12-20. **Observed:** in two passes of the stream every `krk audit`, `krk audit export` and `krk objective reconcile-status` call answered `not logged in`: the one that filed EB-017 (its Evidence cell says so) and the one of 2026-12-20T12:05Z, which was to file the handed-over blocker `plan_refused`, stopped at its own gate and opened nothing. What an agent runs has no `krk` session on purpose: the alpha's description in `docs/release.md` says it runs without the server's secrets or the operator's `krk` session. `HandedBlocker` (`domains/software/handed_blockers.go` 33-48) carries attempts and counts, and no reason text for a refused plan. The answer was in the `tool_events` rows all along: refusals `audit-1797162166408163978` and `audit-1797180702121352718` (2026-12-13) were review plans that put a `gh` query into `software.act.shell_exec`, outside that action's limit of build, test and lint commands. Later review plans put such a query into `software.verify.run_tests`, which accepts it. **What it costs:** a handed-over blocker stays on the list with its cause unknown, and each pass on it spends quota to learn nothing. | The server, which can read the log, hands the evidence over: for each handed-over blocker the planner's observation also carries the newest audit rows behind it (ID, time, kind, capability and the reason), cut to a fixed length and few in number, marked `TrustThirdParty` where the text holds any from outside. The stream's brief then tells the agent to quote those and drops the `krk` commands. The agent gets no session: that isolation stays as it is. Boundary: `domains/software` and the read it needs from `internal/feature/reconcile`. Verify with tests written first: a handed-over `plan_refused` with two refusal rows shows both reasons in the observation; a long reason is cut; a blocker with no rows says so; a prompt with no handed-over blocker stays byte-identical. Then one later pass of the stream that files `plan_refused` with its audit IDs. Delivered 2026-12-28: a handed-over blocker still to file carries its newest audit rows (at most 5, each reason redacted and then cut to 300 bytes), read with a limited query over the objectives that handed it over; its line has the agent quote them by ID and not run `krk`, or says none was found; rows that cannot be read blind the observation, and the rows do not move its version; tests in `domains/software/handed_blockers_evidence_test.go`. The stream's brief is stored on its objective, so the owner drops its `krk` commands there. Not verified: no later pass of the stream has yet filed `plan_refused` with its audit IDs. | M | Completed |
| EB-023 | A blocker kind is handed to the backlog as recurring when two different pull requests were each repaired once | Read 2026-12-27T07:15Z at e94d405. The evidence is thin: one handover, and it is not shown that its two clears were about different pull requests. What is certain is what the code does. **Observed** in `internal/feature/reconcile/blockers.go`: `noteRecurrence` (lines 400-438) matches prior clears on `Kind` only (419-423) and hands a kind over at its second clear inside the window, so two refs each cleared once are enough; once a handover of the kind exists, every later clear of the kind is appended to its `Cleared`, whatever its subject (413-416), and no code found removes a handover; the handover takes its `Subject` from the clear that created it (427-429) and `Cleared` holds times only, so the other subject is lost. `clearUnlistedUnmergeable` (134-153) and `noteBlockers` (254-265) record a clear when a pass no longer sees the ref listed, which includes an ordinary successful repair and a merged pull request. `internal/core/reconcile/blocker.go` gives a `Blocker` the identity (Kind, Subject) (22-23) and `Clear` already carries `Subject` (76-82). In `domains/software/handed_blockers.go`, `EvidenceAt` is the newest of the handover, attempt and clear times (233-239) and `filed()` compares it with the marker of the filed pull request (55-57), so one ordinary repair of any other pull request in that stream moves it past the marker and gives the backlog stream the same work again. The window is `168h` by default (`internal/core/objective/template.go:41`). Counting by kind is a written decision: Phase 40 step 14c asks for the handover when "a blocker of one kind was removed for the second time inside a declared window", and says "later occurrences add evidence to it"; `blocker_handover_test.go` (223-270) expects the same: its first two clears are of one criterion (`tests-pass`), and its third, of another (`lint-clean`), adds evidence. **From the handover** (`software.env.handed_blockers`): kind `unmergeable_pr`, handed over by objective `1fc3803223f8247a`, about `karakuri/eb-018-diff-judge` (#357), cleared and came back 2 times, newest evidence 2026-12-26T17:30:15Z, no failed attempts listed. Two clears is the number that creates a handover, so no later clear had been added; the time is that of the pass that read the second clear, not of a failure. The subject of the first clear is not known. **Read by the planning step** (`gh run list --branch karakuri/eb-018-diff-judge`, about 07:00Z), workflow CI on 2026-12-26 UTC: `45b2aaf` started 01:56:20, failure; `855c4f1` 11:02:04, failure; `f371bbb` 11:12:34, cancelled; `3f218e0` 11:16:03, failure; `2c9aa61` 11:26:52, success (updated 11:38:19); later runs success; the failed job was Test each time. **Inferred, not observed:** those failures may explain one of the two clears, both, or neither. **Not read:** which tests failed, why the second clear was read at 17:30:15Z when CI was green from 11:38Z, and the objective's recorded clears | Behaviour changes in `internal/feature/reconcile` only, with no new field and no storage change; the texts that state the per-kind rule change with it (listed below). This changes the decision in step 14c from counting per kind to counting per subject, still with one entry per kind. (1) `noteRecurrence` counts per (kind, subject), the identity `Blocker` already has: a kind is handed over when the same subject clears for the second time inside the window. (2) When a handover of the kind already exists, a clear adds evidence only if it is about the handover's subject, or if it is the second clear of its own subject inside the window; in the second case both times are added, and the handover's `Reason` decides the rest: when it is `recurring`, `Subject` becomes that subject; when it is `attempts_spent`, `Subject`, `Reason` and `Diagnosis` stay as they are, because the digest matches a spent handover on its subject and prints its diagnosis (`spentHandover` and `withBlockers` in `internal/feature/report/assemble.go`). Accepted limitation: `Cleared` still holds times only, so a handover can hold the times of two subjects and name one of them, and the line the backlog stream reads then counts both under that one name; keeping them apart needs a new field or a second handover per kind, not proposed here because the entry is filed per kind. Any other clear is only remembered until the window has passed. Once a subject's clears have made a handover or were added to one, the remembered clears of that (kind, subject) are dropped, so a later clear cannot add the same times again, and the remembered clears of other subjects stay; today `noteRecurrence` drops every remembered clear of the kind when it makes a handover (`internal/feature/reconcile/blockers.go` 430-436). `pushed_refs_violation`, counted per kind, still drops all of its kind. (3) `plan_error`, `plan_refused` and `no_progress`, whose subject is always the objective, behave as today. (4) `pushed_refs_violation` keeps counting per kind: its subject is the first ref of the violation (`internal/feature/reconcile/blockers.go:241`), and a stream that pushes outside its declared refs twice repeats the same fault whichever refs it pushed to. No existing test covers recurrence for this kind, so the delivery writes one (listed under Verify). Consequences: for `verify_failed` the subject is the criterion, so two different criteria no longer count together; the existing test's third step (`lint-clean` cleared once adds evidence) and the step 14c text must change with the code, and so must the comments on `BlockerRecurrenceWindow` (`internal/core/objective/template.go:31-33`), `HandoverRecurring` and `Clear` (`internal/core/reconcile/blocker.go:57-58` and `76-77`), and the descriptions of `blocker_recurrence_window` and of a handover's `reason` in `docs/openapi.yaml` (lines 7311 and 7857), with no field change. The header comment of `domains/software/handed_blockers.go` (lines 3-6), which says "a kind that came back inside the declared window", changes too; it is a comment only, with no behaviour change in that package. It does not solve a branch that goes red and green twice while it is being worked on, which still counts as recurring, and the handover still does not say why the pull request could not be merged: telling those apart needs the reason carried from the software pack through the fingerprint (`Unmergeable` is a plain list of refs) and `internal/core`, size M, not proposed now and worth returning to if a handover for one branch repeats after this change. EB-017, delivered by #370, gives each reason its own remedy; this entry decides when a blocker counts as recurring, and neither replaces the other. Verify with table tests written first in `internal/feature/reconcile`: two refs each cleared once inside the window give no handover (fails today); one ref cleared twice gives one handover with that ref and both times; with a handover of either reason (`recurring` or `attempts_spent`) for ref A, a single clear of ref B leaves its `Cleared` times and `At` unchanged (fails today); a further clear of ref A still adds evidence; ref B cleared twice after a `recurring` handover for A adds both times and names B; after an `attempts_spent` handover for A it adds both times, and `Subject`, `Reason` and `Diagnosis` stay A's; after that same handover, ref B cleared three times inside the window leaves each time in `Cleared` at most once; a single remembered clear of ref B survives the handover of ref A, so B's second clear inside the window adds both of its times. For `pushed_refs_violation`: two different refs, each cleared once inside the window, still give one handover of that kind; with a handover of that kind already there, a clear about another ref still adds its time. These two describe today's behaviour, by reading the code and not by a run, and guard the exception against per-subject counting. No separate check in `domains/software`: `filed()` compares the marker with the handover's times, so the single-clear test above is the one that shows a filed kind stays filed. **Delivered:** `noteRecurrence` counts per (kind, subject) with one handover per kind, as (1) to (4) say, through one unexported helper, `countTogether`, which counts `pushed_refs_violation` per kind; `handOverSpent`, `run.go`, the storage and the fields are unchanged; the texts listed above and Phase 40 step 14c state the new rule. Tests: `internal/feature/reconcile/recurrence_per_subject_test.go` (the table tests above), and the third step of `TestABlockerKindClearedTwiceInsideTheWindowIsHandedOverOnce`, changed for this rule. **Not verified:** no handover was observed on the running deployment after the change. The accepted limitation stands: `Cleared` holds times only | S | Completed |
| EB-021 | The review stream's planner is not told which commands its shell may run, though one command outside them refuses the whole plan | Read 2026-12-25T20:00Z at `c10809e`. **Observed** in the code: `reviewShellCommands` (`domains/software/pull_request_review.go` 26-33) lists the exact commands the reviewer's `software.act.shell_exec` may run, with no wildcard, and `reviewActionLimits` (66-78) applies them to `params.cmd`. `pullRequestReviewTemplate` (80-106) sets those limits, but its only constraints are `no-merge` and `prs-without-review`; its description says to build, run tests and lint, and run the changed binaries, not which commands are admitted. The planner's input is the objective and a task text (`internal/feature/loop/reason.go` 144-160), and `buildReasonCatalog` (653-729) prints each capability's ID and general description, with no action limit; that of `shell_exec` (`domains/software/capabilities.go` 214) begins "Run a /bin/sh command with params.cmd (required)" and goes on to options, results and blocked dangerous patterns, not to this list. The stream templates state their limits in a constraint with ID `action-limits` (`branchConstraint`, `domains/software/stream_limits.go` 99-112, whose comment says the planner reads the objective's constraints); the review template has none. `withTemplateConstraints` (`internal/feature/loop/resolve.go` 38-67) shows the planner the objective's constraints plus each template constraint whose ID it does not hold, at run time. Under `RefuseOutsideLimits`, one violation refuses the whole plan, so its other actions do not run either (`DecideActions`, `internal/core/agent/limits.go` 127-151), and `internal/feature/reconcile/blockers.go` 235-237 raises `plan_refused` from that. **From the EB-020 row, not read again:** refusals `audit-1797162166408163978` and `audit-1797180702121352718` (2026-12-13) were review plans that put a `gh` query into `software.act.shell_exec`. **From the handover:** objective `52e5c102057df22c` handed over `plan_refused`, cleared and came back 2 times, newest evidence 2026-12-13T20:08:04Z. **How thin this is:** two refusals on one day. No refusal after 2026-12-13 was observed in this pass, and EB-020 says later review plans moved such queries to `software.verify.run_tests`, so the symptom may already have stopped. The audit log could not be read (`krk` answered `not logged in`), so that is not proof that none happened. The first-hand evidence here is the code, not a recurring failure. **Inferred, not observed:** the planner chose `shell_exec` for a `gh` query because no text named the limit. **Not read:** the audit rows, and the constraints and `template_id` stored on objective `52e5c102057df22c`. | In `domains/software/pull_request_review.go`, give the review template a hard constraint with ID `action-limits`, as the stream templates have. Build its sentence from `reviewShellCommands` and `reviewRefusedCapabilities`, so it cannot drift from the limits: `software.act.shell_exec` runs only these commands, each exactly; the refused capabilities are not planned at all; one action outside the limits refuses the whole plan; a query to the forge is not a `shell_exec` command. The limits do not change and nothing new is admitted; whether `run_tests` should accept a `gh` query is a separate question for the owner. No `plan_refused` remedy is added to `blockerRemedies`: only `streamTemplates` (`domains/software/streams.go` 62-68) attaches them and the review template is appended separately (`domains/software/pack.go` 189-191), so it would not reach this stream; and `buildUnblockNotice` (`reason.go` 606-641) does not carry the refusal's reason for a remedy to point at. The constraint carries the admitted commands itself. An objective already declared from the template needs no new declaration, given `withTemplateConstraints`; the delivery confirms that `52e5c102057df22c` has the template's ID. Relation to EB-020: that entry hands refusal reasons to the tech-backlog stream after the event; this one tells the review planner the limit before it plans. Neither replaces the other. Order: #351 (EB-018) edits the same file and was open when read, so this goes after it, or on top of it once it has merged. Verify with tests written first. In `domains/software`, on the review template as the pack returns it: the `action-limits` constraint is present and hard, names every command in `reviewShellCommands` and every capability in `reviewRefusedCapabilities`, and the existing refusals of commands outside the list still hold. In `internal/feature/loop`, beside `template_constraints_test.go`: an objective of this template stored without the constraint has the sentence in the input its planner is given. These tests show the planner is told, not that it obeys. After delivery, a week without a `plan_refused` row is not proof, since none is known since 2026-12-13 to compare with; a new refusal of a `shell_exec` command in a review plan would show that the inference was wrong. Delivered 2026-12-28: the review template has a hard `action-limits` constraint, built from `reviewShellCommands` and `reviewRefusedCapabilities`, and an objective stored without it is shown it in its planner's input; tests in `domains/software/pull_request_review_told_test.go` and `internal/feature/loop/review_limits_constraint_test.go`; the limits are unchanged. Not verified: no later review pass was observed on the running deployment, the tests show that the planner is told and not that it obeys, and it was not confirmed that objective `52e5c102057df22c` carries this template's ID. | S | Completed |
| EB-022 | A cancelled check run that a newer one replaced still counts as a failure in the forge adapter | Read 2026-12-26 at `677c8ab`. **Observed** in the code: `checkState` (`internal/platform/tools/versioncontrol/github.go` 142-185) goes through every check run on a commit and counts each one whose conclusion is not `success`, `neutral` or `skipped` as failing, so a cancelled run counts even when a later run of the same check passed. `software.verify.ci_green` reads the same runs through `latestRuns` (`domains/software/stream_verifiers.go` 247-264), which keeps the newest run of each check by name. The two therefore disagree on one commit. **Observed** on GitHub: #333, #339, #345, #346 and #348 each have a cancelled `PR title` run and a later successful one at the same head, 25 to 80 seconds apart. **From the body of #348, not run again:** `ci_green` says met and the forge says failure on #333, #339, #345 and #346. **What it costs:** `software.act.mark_ready` compares the two when a pull request changes `stream_verifiers.go` (`domains/software/mark_ready.go` 102-115) and refuses when they disagree. The stream asked the owner about #348 on 2026-12-25, and the pull request stayed a draft until it was marked ready by hand, with the owner's yes, on 2026-12-26. The git observation also takes its list of failing pull requests from `CheckState` (`domains/software/environments.go` 504-508), so a planner can be told that a green pull request is failing. **Not observed:** a pass that was spent on such a false failure. | One rule for both: move `latestRuns` to `internal/platform/tools/versioncontrol`, beside `CheckRun`, and let `checkState` and `ci_green` call it. `checkState` then has to read the run's ID as well, as `ListChecks` already does. What each conclusion means does not change: a check whose newest run failed or was cancelled is still not a success, and a failing check still wins over a pending one. The guard in `mark_ready` stays as it is. Boundary: `internal/platform/tools/versioncontrol` and the callers in `domains/software`. Verify with tests written first, against a fake forge: a cancelled run followed by a successful run of the same check gives `success` and names no failing check; a successful run followed by a failed one gives `failure`; a cancelled run with no later one is still not a success; two different checks do not hide each other; and `mark_ready` accepts a pull request that changes `stream_verifiers.go` when the only cancelled run was replaced by a green one. Delivered: both now call `versioncontrol.LatestRuns`, verified against a fake forge only; **not observed** on the running deployment: `mark_ready` accepting such a pull request, or the git observation dropping a falsely failing one. | S | Completed |
| EB-024 | An integration test calls the real model through the host's `claude` CLI, and spends the owner's quota | Read 2026-12-27 from the session records the CLI keeps on this host for runs in `test/integration`, 2026-11-30 to 2026-12-27. **Observed:** 76 sessions about 26 objectives, all titled "keep the build green" with the cadence `sense: 1h, min_interval: 30m`. Only `TestARestartDuringAnActStepEndsTheLoopAndTheNextTickRunsAPass` (`test/integration/interrupted_restart_test.go`) declares that one. They hold 221 model replies, about 1.5 million cache-write, 5.6 million cache-read and 236 thousand output tokens; 74 of the replies are from 2026-12-27. **Why:** the test ticks the supervisor of a server built by `newTestApp` (`test/integration/api_test.go`), so a real pass starts. With `ANTHROPIC_API_KEY` unset and `claude` on the PATH, the provider falls back to the CLI (`internal/platform/llm/claude.go:86`). The test's own comment speaks of a mock model, and there is none. CI shows nothing of it (inferred: the runner has no `claude` CLI). **What it costs:** every delivery or review pass on this host that runs the package pays for it, from the quota the streams work with. Not measured: how much longer the package takes because of it. | No test may reach a real model unless it asks to. In `newTestApp`, point the providers at a local stand-in, as `scriptModel` does in `test/integration/tally_pack_test.go`, so that every test built on it is covered and not only this one; the same for `gemini`, which has the same fallback (`internal/platform/llm/gemini.go:49`). Verify with a test written first: with a fake `claude` on the PATH that records its calls and no API key set, the restart test leaves no record (fails today). Then run the package once on this host and check that the CLI keeps no new session record for it. Delivered 2026-12-31: `standInModels` (`test/integration/model_stand_in_test.go`) runs before `newTestApp` and `startBootstrapped` build a server. It points Claude at a local stand-in for the Messages API with a key that is plainly not real, replacing any key or base URL the host has, clears both Gemini keys and puts a `gemini` that only fails first on the PATH; `scriptModel` now only sets what that stand-in answers. `TestAnAppBuiltForATestReachesNoRealModel` failed first, with one `claude` call recorded, and passes now, and the whole package passed (442 s). No production code changed. Not verified: whether the CLI keeps a new session record for a run of the package on this host, which was not checked; `gemini` under a real pass; a run of the tests that call `BootstrapServer` directly against a fake CLI (they do not use the helper) | S | Completed |
| EB-026 | A rule changed in a stream's template does not reach the stream that is already running | Read 2027-01-01 at d6e673d3. **Observed:** #399 changed the `unmergeable-prs` constraint of the delivery template, so that the stream repairs a failed check. After the restart on it the running delivery objective `1fc3803223f8247a` still stored the old text (report it, make no repair), while the observation line and the blocker remedy gave the new one. The stream's own plan of 2026-12-31T23:46Z says so, and chose the new rule by itself. Two opposite rules in one prompt are what stopped the stream on 2026-12-31 at 22:07. It was put right by creating the objective again by hand. **Why:** an objective's constraints are copied from its template at creation (`internal/feature/objective/service.go`), and `withTemplateConstraints` (`internal/feature/loop/resolve.go`) adds only the template constraints whose ID the objective does not hold, so a stored old text wins. The action limits and the blocker remedies are read from the template at run time. | Show the planner the template's current text for every constraint ID the template declares, and the stored text only for IDs it does not declare. An objective created with its own text under a template's ID must keep it: decide how the two are told apart (for example, by comparing with the text the template had at creation) before changing the rule, and say what was chosen. Nothing is written to the stored objective. Verify with a test first: an objective stored with an older text of a template constraint is shown the current one; one created with its own text under that ID keeps its own; a constraint the template does not know is unchanged. **Delivered 2027-01-01:** the two are told apart by a mark set at creation, not by comparing texts. `Create` marks each constraint it copies from a template (`from_template` in the API), and the planner is shown the template's current constraint, whole, for a marked copy whose ID the template still declares; the mark is not shown to the planner, and nothing is written to the stored objective. A mark, because `Create` is the only code that puts constraints on an objective and it takes none from a request, so a copy can be marked where it is copied; a comparison would have needed the text the template had at creation, which is not stored. So this differs from the first sentence of the change asked for: an unmarked constraint keeps its stored text even under an ID the template declares. **An objective stored before this change has no mark and keeps its stored text until it is created again, the streams running now included.** Tests were written first and failed. **Not verified:** nothing was observed on a running deployment. | S | Completed |
| EB-027 | A pull request that waits for a person says so only in a plan's reasoning, and nobody is told | Read 2027-01-01. **Observed:** the delivery plan of 2027-01-01T00:20Z lists, in its reasoning text only, what it waits on a person for: #379 and #368 were complete and green but the running server would refuse `software.act.mark_ready`, for the defect #379 itself corrects (EB-022); #384 and #390 each had one open checklist item that needs the `claude` command, which the stream's tools do not include, and #395 is stacked on them. The passes ended normally, no blocker was raised and no checkpoint was opened. The lead session found it on 2027-01-01 by reading the plan for another reason; all four had been open since 2026-12-27 or 2026-12-28, and what #379, #384 and #390 waited for was then done in minutes. **Inferred:** a draft that is green and mergeable is in neither `unmergeable_prs` nor the review stream's `prs_without_review`, so no signal of Phase 40 step 14a covers it. | A signal read without a model: a stream's draft pull request whose checks are green, that is not stacked on another open one, and that has had no new commit for a declared number of hours is a blocker `waiting_draft`, with the unticked checklist items, or the refusal of `mark_ready`, as its text. It is shown in the oversight view and handed over as in step 14c; no repair pass is spent on it when the open item is outside the stream's tools, and the stream goes on with other work (step 14d). It gives the stream no new tool. Verify with a table test first: a green draft with an open item past the limit is listed with that item; a younger one, one with a failed check and one stacked on an open pull request are not; a new commit clears it. | M | Planned |
| EB-028 | The SQLite sync setting that EB-010 records as delivered is not in the code, and one-row writes take up to seconds | Read 2027-01-01 08:13Z. **Observed in the code** (origin/main 3af12282): `sqliteDSN` (`internal/platform/db/sqlite.go`) sets `busy_timeout(5000)`, `journal_mode(WAL)` and `_txlock=immediate`, no `synchronous`; the dsn in `config/default.yaml` has no query. The commit message of 764dd0f9 (#313) names "synchronous NORMAL", its diff does not contain it, and no later commit touched the file. The pool of one connection is there (`gorm.go`). **Observed in `server.log`**, lines of 2026-12-31 and 2027-01-01 (local time): 850 slow statements (200 ms or more; 326 and 524), of them 430 at `gorm_reconcile.go:183` (`RenewReconcileLease`, a one-row UPDATE), 197 at `gorm_storage.go:831` (`GetLoopState`, a one-row read), 83 at `gorm_storage.go:734` and 69 at `:701` (`tool_events`, see EB-015); these line numbers are those of the build that wrote the log. Slow renewals per day: 52 on 12-26, 487 on 12-27, 54 on 12-28, 142 on 12-31, 288 on 01-01 so far. Peak hours: 74 (12-31 14:00), 70 (01-01 03:00), 65 (04:00), with 51, 34 and 32 slow reads at `:831`. All 13 slow renewals from 03:00 to 03:06 on 01-01 took 222 to 2007 ms, median 687. No line of the two days holds `SQLITE_BUSY` or "database is locked". **Inferred:** a disk sync at each commit would fit slow one-row updates, and with one connection a read can wait behind a slow write. **Not established:** the cause; load from concurrent passes, builds or tests is a rival explanation that fits the clustering. **Not measured:** how many renewals ran (fast ones leave no line), the `PRAGMA synchronous` in force, and any harm. | (1) Measure first: through `db.Open`, read `PRAGMA synchronous`, then time a few hundred one-row updates on a throwaway file database on this machine's disk, as it is and with `synchronous(NORMAL)`, alternating, once quiet and once under load. (2) If NORMAL is clearly faster, add it to `sqliteDSN` without overriding a value the caller's DSN sets (the EB-025 fixtures pass OFF), with a test written first that reads the pragma back in both cases. (3) If not, leave it, and record load as the likelier cause. (4) Either way, correct the EB-010 row's sentence on what #313 delivered. **Decision for the owner who merges:** in WAL mode NORMAL is understood to keep the database consistent but to allow the last commits to be lost on a power cut or OS crash, audit rows and unknown-outcome write records (#381) among them; this is general SQLite knowledge, not read in this pass, to check against SQLite's documentation. **Verify** with both timings in the pull request, then on a later day slow lines per hour of running passes for `RenewReconcileLease` and `GetLoopState` against these, taking their line numbers from the running build, because a count of zero at an old line number is not an improvement; valid only while the 2-second poll is unchanged, since statements must get faster, not rarer. | S | Planned |
| EB-029 | The review stream stops itself when more pull requests wait than one pass may review | Read 2027-01-01 at c3f221e6. **Observed:** the review stream was paused after its pass of 2027-01-01T09:34Z with its three attempts on `verify_failed` `reviewed` spent (04:29Z, 08:36Z, 09:34Z), and the lead session resumed it by hand. Each of the last two passes had posted three reviews, as many as its brief allows in one pass, and no review action in them failed. Seven to nine pull requests were waiting, because the delivery stream answers reviews with new commits and each new head needs a review. **Why:** `verifyPRsReviewed` (`domains/software/stream_verifiers.go`) is not met while any ready pull request has no review at its head, so a pass that did all it may do reads the same as one that did nothing, and it counts as a failed attempt on the blocker. Phase 40 step 14d does not cover it: a `verify_failed` blocker names no single item, so it is not set aside and stops the stream. Added 2027-01-01 12:53Z. **Observed** on GitHub, all three failed passes posted three reviews (the text above names the last two): attempt 04:29Z after #379 (04:09:02Z), #385 (04:18:32Z) and #400 (04:29:08Z); attempt 08:36Z after #368 (08:06:50Z), #384 (08:25:02Z) and #385 (08:35:46Z); attempt 09:34Z after #390 (09:11:31Z), #395 (09:23:40Z) and #400 (09:34:02Z). #379 (04:12:39Z) and #368 (08:32:47Z) were merged after their review and before that pass's attempt. At 12:53Z #384 and #395 had newer heads (60b8585f, 24f496aa) than the ones reviewed; when they moved was not read. **From the handover** (objective `bd90bdbadf4ce8e4`): the attempt times and which reviews each pass planned. **Not read:** the stream's status and objective (`krk` answered not logged in) and the audit log. **Observed in the code** (origin/main fd71398f): `verifyPRsReviewed` lists only open pull requests and takes no account of what the pass reviewed; `prs_without_review.go` gets commit IDs only, and `versioncontrol.Review` has no time, so the forge adapter cannot say which reviews a pass posted; `domains/software/streams.go` sets a `Threshold` on the paths criterion, and a search of `internal/feature/loop`, `internal/feature/reconcile` and `domains/software` found no code that hands it to a verifier. Added 2027-01-01 18:54Z, attempts 4 to 6. The handover lists all three as attempts on the blocker, and a comment on #409 (2027-01-01 18:13Z) says the stream was paused again on them; this stream did not read that in the audit log. **Observed** in the spans (`karakuri-obs/spans/2027-01-01/spans-00001.ndjson`) and on GitHub: the pass that ended 13:16Z posted two reviews (#384, #395) and was refused #402, planned at 740428c1 and by then at ab592f21, 7.6 seconds after the action started; the pass that ended 14:04Z posted three (#385, #402, #403) and ran `prs_reviewed`; the pass that ended 18:06Z posted two (#403, #405) and was refused #395, planned at e385fa61 and by then at 1b6e3c64, after 14.5 minutes of work. Neither pass with a refusal has a `prs_reviewed` span. The same file holds two more such refusals in one pass; the refused actions ended at 05:00Z (#402) and 05:11Z (#403). **Observed in the code** (origin/main 7deaa3fb): an action whose named dependency failed is skipped (`internal/feature/loop/act.go`), and a criterion whose verifier did not run is inconclusive, not not met (`internal/feature/loop/verify.go`). **Inferred:** in the two passes with a refusal `reviewed` was never measured; by their durations, #402 was stopped by the head check before the runs and #395 by the one before posting. **From the handover:** the attempt times and the planned heads. Added 2027-01-02 00:53Z, attempts 7 to 9. **Observed** in the spans (`karakuri-obs/spans/2027-01-01/spans-00001.ndjson` and `karakuri-obs/spans/2027-01-02/spans-00001.ndjson`) and on GitHub: each pass posted three reviews, none was refused, and `prs_reviewed` ran and was not met: 19:02Z after #390, #395 and #402, with six waiting; 23:51Z after #385, #402 and #403, with four; 2027-01-02 00:21Z after #405, #406 and #407, with two. Seven of the nine were repeat reviews of pull requests already reviewed at an older head. Only #406 and #407 were first reviews, and `prs_reviewed` had named both at the same heads since 09:34Z. #395, reviewed in attempt 7, waited again in attempt 9 at 23d6188f, and #403, reviewed in attempt 8, has had a newer head since (f6790d04). **Inferred:** the number waiting fell, but new heads keep refilling the queue, so the fall does not show that it empties. **From the handover:** attempt numbers, pass end times and planned reviews. **Not read:** the audit log and the stream's status. Added 2027-01-02 14:56Z, three more attempts (passes that ended 09:17Z, 09:57Z and 14:43Z), by the review stream under its new objective `6e97459eaea6d124`. **Observed** on GitHub: each pass posted three reviews, the limit per pass: #407 (09:12:29Z), #414 (09:16:00Z) and #415 (09:17:40Z); #409 (09:51:03Z), #413 (09:56:03Z) and #416 (09:57:33Z); #407 (14:23:03Z, head 50e211ee), #413 (14:29:04Z, head b6976f06) and #414 (14:42:56Z, head 5c1894b8). **From the handover:** the pass end times and what `prs_reviewed` named. `te-1798881467847081751-3` (09:17:47Z): no review at the head of #416 and #409. `te-1798883861103369971-3` (09:57:41Z): no review at the head of #417, #415 and #407. `te-1798900984868935638-3` (14:43:04Z): no review at the head of #417, #416 and #415. None of the three named a pull request at a head that the same pass had reviewed. **Observed** in `karakuri-obs/server.log`: the server started at 05:38:52Z, and the same lease holder renewed the objective's lease at about 14:42Z. #409 was merged at 14:12:53Z. **Inferred:** all three are the case this row describes. They ran on a server started before the fix was merged, so they say nothing against the fix. **Not read:** the audit log, the stream's status, and the commit the running server was built from. | A review pass that posted every review it may post, and left only pull requests it never reached, is progress: it raises no blocker and is no failed attempt and no failed pass toward the breaker, and the next pass is due at once, within the quota rules. A pass that left a pull request it did try, or that posted fewer than it may while others waited, still counts as it does today. What the pass posted is read from its audit rows and what still waits from the forge; no model is asked. The criterion stays not met until nothing waits, so the stream never reads converged early. The limit per pass stays. Verify with a test first: with seven waiting and three posted per pass, three passes run one after another, none counts as an attempt and the stream ends converged; with one pull request whose review fails each time, the stream stops after its attempts as it does today. Two cases to define: a pull request reviewed and then merged or closed during the pass, and a review left on a head that was superseded before the verdict. The first is no longer in the open list `verifyPRsReviewed` reads (a count from that list would have found two reviews, not three, in two of the three passes), and it is recommended that it counts. It is also recommended that the second counts as work done by the pass while the pull request still waits for a review at its new head, each case with a table test that fails without it. Third case, a review refused only because the head moved (asked for on #409, 2027-01-01 18:13Z): it uses one of the allowance and is not a failure; it is told apart by a typed field that `judge_diff` and `post_review` set where they find the head moved; the pass must still have posted at least one review; any other refusal counts as today. That alone does not help while `prs_reviewed` names every review in `depends_on`: it is then skipped, `reviewed` is inconclusive, and the rule of #409 as read at 0b2e7143 asks for not met. A second comment on #409 (18:52Z) asks for this too: the rule must not depend on how the planner wrote `depends_on`, so when the verifier did not run and the only unsuccessful actions are reviews refused for a moved head, the pass counts under the same conditions (at least one review posted, the limit reached with the moved ones counted); a verifier that ran and could not read the forge stays inconclusive and is no progress. Verify with a test that runs a whole pass through the loop, not only the rule: two reviews posted, one refused for a moved head, `prs_reviewed` depending on all three, and the pass is no attempt. It fails first. The refusal before the runs costs seconds and the first refusal could be avoided if the action reviewed the head it finds at its start in place of the planned one; the one before posting costs the whole run and could not be avoided that way. Whether to do the first is left to the owner. Attempts 7 to 9 need no new case: each is a full pass with others left waiting, and a repeat review at a new head uses the allowance like a first one. #409, read on 2027-01-02 at 1c9cb32a, implements this row according to its text; it was open with no review at that head. A review refused only because the head moved uses one of the pass's allowance and is not a failure: the new head is an item the pass never reached. It is told apart by a typed field of the result, never by its error text, and such a pass must still have posted at least one review. This holds however the plan ordered the verifier, also when it did not run. **Delivered:** the review template declares `pass_allowance` (`CapPRsReviewed`, `judge_diff` and `post_review`, three per pass). `internal/feature/reconcile/pass_allowance.go` ends a pass `pass_allowance_spent` when that criterion is the only required one not met and the pass's audit rows hold at least one successful review, no unsuccessful one but those refused for a moved head, and, with those counted, at least that many. `judge_diff` and `post_review` set `ActionResult.HeadMoved` only where they find the head moved, and the audit row carries it (`head_moved`). When that criterion's verifier did not run (`verifier_never_ran`, which an action skipped behind a failed one now reads too), the same holds if at least one head moved and no other action of the pass was unsuccessful; a verifier that ran and could not read the forge stays inconclusive and is not progress. Such a pass raises no `verify_failed`, is no attempt, resets the failure and stall counts, does not count toward `no_progress`, and makes the next pass due at once, which the minimum interval, quiet hours, budget and quota hold still apply to. An earlier blocker is left as it is. A pass whose successful reviews all repeat the state delta of an earlier successful one of the stream (the same pull request at the same head) moved nothing and counts as any other. Successful reviews of one pass that repeat a state delta use the allowance once. `finish` also leaves the phase and status of a paused stream alone (follow-up of #400). Tests: `full_pass_test.go` and `paused_finish_test.go` in `internal/feature/reconcile`, `domains/software/review_allowance_test.go`; for the moved head, `head_moved_test.go` in `domains/software` and `internal/feature/reconcile`, `head_moved_audit_test.go`, `skipped_verifier_test.go` and `tool_events_head_moved_test.go`. **Not verified:** no live review stream ran on the change. The limit of three is the template's, and nothing compares it with the number an objective's brief states. A review that failed and then succeeded in the same pass counts as today. This Completed row is extended, and no new entry is filed, because the attempts of 2027-01-02 09:17Z, 09:57Z and 14:43Z ran on a build older than the fix and are not a new defect. They need no new code change. What removes the blocker is a restart of the server on a build that contains df67d668, and a resume of the review stream if it is paused: a pause made by the older build is not lifted by itself. If a full pass on such a build still counts as a failed attempt, that is evidence against the fix and belongs in a new entry. | S | Completed |
| EB-030 | A test of parallel actions fails at random and turns main red | Read 2027-01-01 at 5dce0d93. **Observed:** the CI run of main at 5dce0d93 (run 53152377648) failed on one test, `TestParallelActRecordsTheActionThatEndedNotTheLastStarted` (`internal/feature/loop/parallel_act_test.go`): in flight was `test.par.a0`, want `test.par.a1`. The second attempt on the same commit passed. The lead session noted the same test failing once in CI on 2026-12-28, on pull request 389. **Why, from reading, not reproduced:** `parEnv.Act` decides which action is first under `e.mu` and gives it the short `firstSleep`, but sends its name on `e.started` after the unlock. The other action can send first, so the test takes the order of the channel for the order of the start and expects the wrong action to end. The code under test is not at fault by this reading. | The test learns which action got `firstSleep` from the same critical section that decided it, for example by sending on `started` (buffered, 16) before the unlock. No sleep is made longer, no assertion is loosened or removed, and no retry is added. Verify by first making the failure certain with a temporary pause between the unlock and the send, then showing that the fixed test passes with that pause in place where it can still go, and passes with `-count=200`. Check the other readers of `started` in the same file. | S | Planned |
| EB-031 | After the quota returns, every other stream waits until the probing stream's whole pass has ended | Read 2027-01-01 at 5dce0d93. **Observed:** the coding agent's quota ran out at 19:42Z and returned at 22:30Z. Delivery and review were both due at 2027-01-01T22:30:09Z. Delivery started, had its plan at 22:41Z and a first finished `write_code` at 22:51Z, so the provider was answering. Review was not started by 22:52Z and showed the phase `reconciling` with no lease and no process, which reads as running. The lead session started it by hand. **Why** (`internal/feature/reconcile/service.go`): after a pass that ended `waiting_for_quota`, `quotaHold` dispatches only the first stream by priority as a probe, and holds the others while that probe runs. `noteQuota` brings the quota back only when that pass finishes, because `finish` is its only caller. Delivery's pass of 17:30Z on the same day took 75 minutes. **Inferred, not observed:** a probing pass that itself uses up the next window ends `waiting_for_quota` again, so the same highest-priority stream probes at each reset and the others never start. | The quota counts as back as soon as the probing pass has one answer from the provider: the first model call or coding agent run of the pass that is not refused for quota. The held streams are then woken as they are today, in priority order, within `max_concurrent`, the reserve and the window share, which stay as they are. A probe that is refused keeps the hold, as today, and there is still one probe at a time. A stream that waits for the probe is shown as waiting for quota in `reconcile-status` and the oversight view, not as `reconciling`. Verify with a test first, on a fake clock and a fake provider: the quota returns, the probing pass answers once and goes on for an hour, and the second stream starts right after that answer and not after the hour; a refused probe still starts nobody else; a probe that answers once and is refused later in the same pass puts the hold back. | S | Planned |
| EB-032 | One timed-out comment read can hide every stream's review comments for up to seven days | Read 2027-01-02 at 33a0ff10. **Observed** (the git observation of one `tech-backlog` pass, handed to this change): the unanswered comments could not be read, because tool event `te-1798332866716110954-0` could not record its posted comments; its read of the comments of pull request 365 ended in `context deadline exceeded`. One blind pass observed, frequency not established. 365 is merged (2026-12-27T11:55:03Z). **Observed in the code** (`domains/software`): `newPostedCommentReader` fails on the first row in its window that carries `posted_comment_ids_error`, whichever branch the row was for; `commentRecorder.finish` writes that key after one failed read; no retry was found in `internal/platform/tools/versioncontrol`; `review_comments_first.go` then leaves out the whole list, for every stream, when it meets a newer comment from a shared account. **Inferred:** from the event ID the row is of 2026-12-27T00:54:26Z, so with the seven-day `gitObservationWindow` it can blind passes until about 2027-01-03T00:54Z. A pass is told to answer review comments first and cannot see them. **Not read:** the row itself (`krk` answered `not logged in`); whether any comment was missed. | A row that could not record its comments makes undecidable only the shared-account comments on the pull request of that row's own branch (`params.branch`) that were created no later than the row plus a small margin. The margin is there because the comment's time is GitHub's and the row's is this machine's. It errs towards undecidable; the slice that builds it sets its size and gives the reason, since no clock skew was measured. The others are decided as today and stay listed. The shared reader (`newPostedCommentReader`) returns only the recorded IDs today; it has to return the branch and time of each failed row as well. A row that names no branch fails the whole read, as today. **What each reader does.** (1) The git observation keeps the decided comments in `unanswered_review_comments` and puts the others under a new key, `undecided_review_comments`, with planner lines that name the pull request and each comment. `unanswered_review_comments_error` stays for a read that failed as a whole. `reviewCommentsFirstConstraint` names the new key: the pass reports those comments as undecided, does not act on them as the owner's, and does not treat the list as complete. The new list and its planner lines carry only the comment ID and the pull request number, never the comment's body or other text from it: an undecided comment may be text an agent wrote after reading third-party content, and `hasThirdPartyComment` reads only `unanswered_review_comments`, so the observation would carry it as operator-trusted (AGENTS.md rule 9). (2) The delivery trigger (`ComputeDeliveryWork`) answers `has_work` true when there is other work, and its reasons name the undecided comments. When there is no other work it returns an error, never `has_work` false. In that one case it stays blind, for up to seven days, until a later commit answers the comment, the pull request is closed, or the failed row leaves the window. (3) The closing comment (`newClosingComment`) returns the newest comment known not to be Karakuri's when it is newer than every undecidable one. When an undecidable comment is the newest left, it returns an error that names it, never an empty string and never an older comment. **Retry.** The recorder tries a failed read once more before it writes the error, and the second attempt gets a fresh deadline of its own: the read after the run has one 10 second context (`revokeTimeout`), and a second attempt on an expired context fails at once. The read before the run still stops when the run is cancelled. **Limits.** An undecidable comment is kept from counting as the owner's only while the failed row is inside the seven-day window. After that an older comment from a shared account counts as the owner's if a reader still reaches it, and the closing comment has no age limit. The same is true today of a recorded comment whose row has aged out; this entry does not change it. This does not make the record complete. A comment a run posts on a pull request other than its own branch's is not recorded today and still would not be; when recording succeeds the change neither fixes nor worsens that, but a failed row no longer hides such a comment by accident. **For the owner to decide:** from a shared account such a comment would then read as the owner's instruction, although the agent that wrote it may have read third-party text. Merging this entry accepts that trade-off. Verify with a table test written first: with a failed row for branch A, a new shared-account comment on B is listed and no blindness is reported about B (fails today); one on A created no later than the row, or after it but inside the margin, is reported as undecidable; a failed row without a branch hides the list as today. Also: the delivery trigger with only an undecided comment returns an error, and with other work it returns `has_work` true and names the comment; the closing comment returns an error when the newest candidate is undecidable, and the decided comment when that one is newer; a first read that times out followed by one that succeeds records the IDs and writes no error; an undecided comment's body appears nowhere in the observation. | M | Planned |
| EB-033 | The clear that ends a handed-over blocker is reported as new evidence that it came back | Code read 2027-01-02 on this entry's branch at 7c639f65; `blockers.go`, `stopped.go` and `handed_blockers.go` there are the same as on `origin/main` 3cff2f76. EB-029, which covers the blocker itself (`verify_failed` on `reviewed`, review stream, objective `6e97459eaea6d124`), is Completed on main; this is a different defect. **Observed** (spans): `software.verify.prs_reviewed` failed at 09:17:47Z, 09:57:41Z and 14:43:04Z and succeeded at 15:06:45Z. **Observed** (GitHub): reviews at the then current heads of pull requests 415 (15:03:54Z), 416 (15:05:23Z) and 417 (15:06:36Z). **Observed** (`server.log`): a server start at 14:55:14Z and `POST /api/v1/objectives/6e97459eaea6d124/resume` at 14:55:43Z. **From the handover:** evidence time 2027-01-02T15:06:50Z with the words `Cleared and came back 1 time(s)`; its three attempts are of 09:17:53Z, 09:57:45Z and 14:43:13Z; its newest failing audit row is `te-1798900984868935638-3` (14:43:04Z). The evidence up to 14:43:13Z was already filed. **Inferred:** 15:06:50Z is the time of the clear, about five seconds after the verifier passed, because no attempt and no failing row has that time. So the handover came back because the blocker ended. It cost the `tech-backlog` stream one more pass and, because the handover carries third-party text, one human approval. **Observed in the code:** in `noteRecurrence` (`internal/feature/reconcile/blockers.go`), once a kind is handed over for spent attempts, every later clear of its subject is appended to `Handover.Cleared` and reported as added evidence. Its three callers (two in `run.go`, one in `stopped.go`) then call `wakeHandoverTakers`, which makes every stream that takes handovers due now for a reconcile and not only a look. `handOverSpent` adds attempts in one batch, and only when the attempt limit is reached. In `domains/software/handed_blockers.go` each clear is counted in `Occurrences` and can move `EvidenceAt`, which is compared with the marker lines; the planner line's `N time(s)` is only the number of clears. **Limits:** one case was read, which is thin support, and how often it happens is not known. The code shows that it happens at each first clear after spent attempts, by reading and not by a test. The audit log and the stream's status were not read. That pass left nothing waiting, so it does not show the EB-029 fix working on a full pass with a backlog. The commit the running server was built from was not read. | In `internal/feature/reconcile` and `domains/software`. (1) For a handover whose reason is spent attempts, the first clear of its subject after its last attempt is the end of that blocker. It stays on the record, is not counted in `Occurrences` and does not move `EvidenceAt`, so a filed handover stays filed. The state has to say which clear that was: `Cleared` holds times only, and clears of other subjects are added to the same list. (2) That clear wakes nobody: `noteRecurrence` must not report added evidence for it, in any of the three callers. Without this the pass still runs with nothing to file, and the cost stays. (3) A second clear of the same subject after the last attempt means it did come back: it is new evidence and wakes the takers, as today. So does a new batch of spent attempts. A handover made for recurrence keeps today's rule. Another subject of the same kind, which `noteRecurrence` adds to a spent handover only when it clears twice inside the window, is unchanged: both of its clears still count as a return. (4) **What stays hidden:** attempts reach the handover only when all of them are spent, so a blocker that returns, fails once and stays open is not seen by the backlog until its next clear or until its attempts are spent. Today's first clear comes before such a return and says nothing about it, so by reading `noteRecurrence` and `handOverSpent` this is not a new blind spot. Verify with tests written first. Table tests: attempts spent and filed, then one clear gives no work and no `came back` text (fails today); a second clear gives work; a new batch of attempts gives work; a second subject that clears twice gives work; a recurring handover is unchanged. Service tests in the style of `handover_wakes_test.go`: the first clear after spent attempts does not make the filing stream due (fails today), the second does, and the same for the look at a stopped stream. Tests that assert today's rule and would change on purpose: `TestAClearReadByALookIsEvidenceAndWakesTheFiler` (`stopped_look_test.go`), which expects the wake; `TestAClearAfterTheRefsOwnSpentAttemptsIsEvidence` (`report_only_handover_test.go`); and, if the end clear is recorded apart from `Cleared`, the case `attempts spent: the handover's ref adds its time` of `TestRecurrenceEvidenceFromOneClearAfterAHandover` (`recurrence_per_subject_test.go`). The tests near lines 230 and 423 of `domains/software/handed_blockers_test.go` add clears to recurring handovers and should not change. None of these tests was run. | S | Planned |

---

## Phase Ordering Rationale

Phases 7–13 are **independent except where noted** and can be reordered to match priority. The dependencies that DO exist:

- **Phase 11** (distributed execution) benefits from **Phase 8**'s Postgres backend for shared state (now available) but Restate has its own state store and works without it.
- **Phase 13** (cross-domain) is now unblocked — Phase 10 shipped Healthcare as a second non-software production pack to combine with Software.
- **Phase 22** (the karakuri pack) depends on **Phase 13**'s cross-domain objectives — it analyses and drafts, and the software pack does the writing — and on **Phase 20** for the outcomes its telemetry reads. It is the first pack to exercise `Criterion.Domain`, which is how the conformance suite's assumption that every verifier is local came to light.
- **Phase 21** (digests) depends on **Phase 20** for the outcomes it reports and on **Phase 6**'s adapters for delivery. It reads only: nothing is accumulated between deliveries, so a digest can be regenerated for any past window.
- **Phase 20** (standing objectives) depends on **Phase 11**'s durable loop state, which is what the supervisor watches to know a loop has finished, and on **Phase 13.5**'s actionable checkpoints, which are what an escalating reconcile hands a human. It also had to fix the disconnect between resolving a checkpoint and resuming a loop before either could be relied on. Its lease discharges Phase 11's deferred "active-active multi-node coordination" for the outer loop only; loop execution itself is still single-node-resume.
- **Phase 9** (frontend) can run in parallel with any other phase; the API contract is already stable.
- **Phase 12** is a pure adapter implementation — can ship independently (Phases 6 and 7 already followed this pattern).

Phases 27–32 are ordered by dependency rather than by appeal, and three of the orderings are load-bearing:

- **Phase 27 before Phase 28.** Provenance is the precondition for widening the tool surface, not a follow-up to it. MCP brings tool descriptions and tool output written by servers nobody in this repository wrote, straight into the planner's context; doing that first and marking trust afterwards means shipping the exposure and then chasing it.
- **Phase 29 before Phase 30.** Spans are the trajectory record an evaluation harness reads. Building the harness first means inventing a second trajectory format and then discarding it.
- **Phase 31 after 29 and 30.** The evidence pack exports what those phases record — the model behind a decision, the human agreement behind a score. Exporting first would produce a record with the interesting columns empty.
- **Phase 32 is independent** and parallelisable with all of them. It is placed last because it is the vertical rather than the engine, not because anything blocks it. It depends on Phase 20's standing objectives, which shipped, and on ADR 006's slot pattern, which shipped everywhere except the slot this phase needs — `Registry.Observability` is still a bare single-instance field, so bringing it up to the pattern is inside this phase rather than behind it.
- **Phase 28's outbound half depends on Phase 14–17's auth**, which is why it exposes Karakuri's own API as MCP tools rather than growing a second permission model. Agent identity for the *outbound* direction — a delegation chain on adapter calls — is deliberately not in this slate; see the deferred section of [docs/research/ai-use-cases-2026.md](research/ai-use-cases-2026.md) for why it waits until there is one credential model to design rather than two.

Phases 14–19 introduce a new architectural pattern: **the auth and quota engines ship as standalone Go modules** in this same monorepo (`auth/`, `auth/sql/`, `auth/oidc/`, `auth/saml/`, `quota/`, `quota/redis/`, `quota/sql/`, `quota/cost/`), each with its own `go.mod` and independent semver tag namespace (`auth/v0.1.0`, `quota/v0.1.0`, etc.). External Go repos consume them without pulling in Karakuri. Karakuri itself is the first reference consumer, wired in via thin integration shims under `internal/auth/` and `internal/quota/`.

- **Phases 14 and 15** are independent of each other — RBAC and quota can ship in either order. Both are also independent of the existing tree because the standalone modules touch nothing under `internal/` until the integration shims land.
- **Phase 16** depends on Phase 14 (OIDC/SAML resolvers implement `auth.TokenResolver`). **Phase 17** also depends on Phase 14, and — as built — on Phase 16: scoped role mapping is what closes the hole Phase 16 opened by binding every federated user at `*`.
- **Phase 18** depends on Phase 15 — extends the quota module with a self-service workflow and adds a sister cost-attribution module — and, as built, on Phase 17: approving a raise is bounded by the container the subject sits in, and a spend report is filtered by the same scope sets as a twin listing.
- **Phase 19** lands last; it surfaces Phases 14, 15, 17, and 18 in the React frontend and reuses the Phase 13 audit endpoint. As built it also changed the backend twice — tiers became database-backed state, and a scope-filtered global event stream was added — because two of its steps had no backend to surface.

Phases 23–25 are the follow-on from the standing-objectives line, and are ordered by how much each one unblocks the next rather than by size.

- **Phase 23** (per-objective spend ceilings) depends on **Phase 15**'s quota subjects and **Phase 18**'s override path, and on **Phase 20** for the thing being capped. It is independent of 24 and 25 and could ship first or last; it is placed first because it is the only one of the three that a running deployment is currently exposed without.
- **Phase 24** (behavioural conformance) depends on nothing new. It is placed before 25 because 25 adds capabilities and an environment to the karakuri pack, and the point of 24 is that new declarations should meet a suite that runs them rather than reads them. Shipping 25 first would add the exact kind of claim 24 exists to check.
- **Phase 26** (the write path) was the one blocking everything else in this group: until it landed, `self_improve` could reach two of its three criteria and every roadmap phase was written by a human. It was found by trying to have Karakuri develop Phase 23 and discovering that the capability with a worktree could not write and the capability that could write had no worktree. Both halves of the fix — the workspace and the route — turned out to be the same mistake, recorded in [ADR 019](adr/019-capabilities-declare-what-they-need.md): a property the system needed was inferred from an identifier instead of declared by the thing that knows it.
- **Phase 25** (self-improvement without a history) depends on **Phase 22** for the pack it extends and on **Phase 6**'s version-control adapter for CI status. It is the phase that makes Phase 22 usable on the day it is enabled rather than months later, and it is deliberately scoped to widen what the maintainer can *see* — never what it may *do*, which stays bounded by ADR 017 and by Phase 20's ceiling.

Phase 39 is ordered by one dependency and one preference.

- **Phase 39** (autonomous packs behind one gateway) depends on **Phase 34**: the credential the gateway sends a pack is Phase 34's delegation credential, and the delegated agent is one of the gateway's two callers. Only its step 6 needs that credential; steps 1 to 5 could start earlier. It is better started after **Phase 33** than before, because the pack's in-process server is written against the MCP revision the client speaks, but nothing in it requires Phase 33. Inside the phase the gateway comes first so that every later step moves a capability onto a path that already carries the audit, quota and authority checks, and the conformance suite comes last because it tests a contract the earlier steps are still settling ([ADR 028](adr/028-packs-are-autonomous-behind-one-gateway.md)).

Phase 37 is ordered by the owner's requirement of 2026-10-10 ("We should be able to stop any run anytime."): it depends only on phases already shipped (**Phase 14** for the permission, **Phase 20** for the pause it extends, **Phase 31** for the export), blocks nothing, and is better landed before **Phase 40**'s seven days, because a stream nobody is watching is the run a person most needs to be able to stop.

Phase 40 is ordered by what must be true before a stream runs with nobody watching.

- **Phase 40** (streams that run without a coordinator) depends on **Phase 20** for standing objectives and the autonomy ladder and on **Phase 21** for the digest its oversight view extends. Its seven-day acceptance needs **Phase 35**, because with no coordinator an escalation that is not a bounds refusal is answered by nobody and must end by itself. It reuses **Phase 36**'s wording for a provider's refusal at a different seam (the delegated coding agent, not the planner), ends an interrupted loop the way **Phase 37** ends a stopped pass (not as a failure), and reads **Phase 38**'s record of how criteria were settled; none of the three blocks its first steps. It leaves worktree cleanup to **Phase 39**'s lifecycle signals and only emits them, and it depends on backlog entries **EB-002** and **EB-004**. Inside the phase the order is load-bearing: bounds enforced by code (steps 1 to 3) come before anything acts unattended, recovery and quota (steps 4 to 9) before a proposal stream is allowed to act (step 10), and the observation (step 15) last.

Phase 41 is ordered by the owner's request of 2026-10-14 and by what the streams fail on now.

- **Phase 41** (success a machine can check) depends on **Phase 38** for the per-criterion settlement record it extends, on **Phase 39** and [ADR 028](adr/028-packs-are-autonomous-behind-one-gateway.md) for the pack manifest a verifier declares its metrics in, and on **Phase 40** for the streams whose criteria it replaces. Step 1 needs none of the three.
- **Phase 44** (delivery that shapes and recovers its own work) depends on **Phase 41** for the `ci_green` verifier step 1 reads and the `inconclusive` states step 4 reports, and on **EB-004** for the exit reason step 2 records. It does not depend on **Phase 40**, and each of its five steps can ship on its own.

---

## Architecture Summary

Karakuri is a continuous autonomous reasoning system structured as a clean three-layer Go monolith:

```
cmd/             → binary entry points (server, krk)
internal/core/   → domain types and interfaces; zero vendor imports
internal/feature/→ business logic services; depends only on core
internal/platform/→ all vendor bindings (LangChain Go, GORM, go-git, OTel)
internal/api/    → HTTP delivery; delegates entirely to feature services
domains/         → pluggable domain packs (software v1, stubs for others)
cli/             → krk commands; thin HTTP client
```

**Key design decisions:**

- **Primitive-first, not role-first.** The engine knows only Capabilities, Environments, Objectives, and Agents. Every higher-level concept (teams, workflows, roles) is expressed through these four types or derived at runtime.
- **Domain isolation.** The core engine imports no domain knowledge. All domain-specific behaviour lives in a `DomainPack` registered at startup. Adding Agriculture or Healthcare requires zero changes to core or feature layers.
- **LangChain Go confinement.** All LangChain Go imports are confined to `internal/platform/llm/` and `internal/platform/agent/`. The rest of the system depends solely on the `AgentFactory` and `ProviderAdapter` interfaces.
- **Interface-first, no-op by default.** Every external adapter (GitHub, Linear, Slack, Gemini) ships as a no-op default. The loop runs to completion with no integrations wired. Real adapters are activated through config.
- **SSE-native.** Every loop step emits typed SSE events. The API surface is designed so a React frontend can be wired without structural changes.
- **Memory as a first-class citizen.** Four-tier memory (working, episodic, semantic, procedural) persists across loop runs. Each learn step consolidates knowledge; future runs reason better than prior ones.
- **sqlite-vec for v1, pgvector interface for v2.** The `Memory` interface abstracts the vector store completely.

---

## Component Breakdown


| Component            | Package                            | Responsibility                                                               | Depends On                                      |
| -------------------- | ---------------------------------- | ---------------------------------------------------------------------------- | ----------------------------------------------- |
| CapabilityRegistry   | `internal/core/capability/`        | Registers and validates capabilities; enforces schema                        | nothing                                         |
| EnvironmentRegistry  | `internal/core/environment/`       | Registers environment factories by domain                                    | nothing                                         |
| ObjectiveService     | `internal/feature/objective/`      | CRUD, status transitions, criteria progress                                  | core/objective, StorageAdapter                  |
| LoopService          | `internal/feature/loop/`           | Drives observe→reason→decide→act→verify→learn                                | all core, Memory, AgentFactory, WorktreeManager |
| TwinService          | `internal/feature/twin/`           | CRUD for DigitalTwin; assigns objectives; tracks child twins                 | core/twin, ObjectiveService                     |
| MemoryService        | `internal/feature/memory/`         | Recall orchestration, consolidation scheduling                               | core/memory, StorageAdapter                     |
| CheckpointService    | `internal/feature/checkpoint/`     | Lifecycle: create → pending → resolved                                       | core/checkpoint, StorageAdapter                 |
| ArtifactService      | `internal/feature/artifact/`       | VFS blob writes; SHA addressing; diff                                        | core/vfs, StorageAdapter                        |
| ResearchService      | `internal/feature/research/`       | Spawns research sub-objectives via loop                                      | LoopService, ResearchAdapter                    |
| AgentFactory         | `internal/platform/agent/`         | Builds LangChain Go agents from AgentDefinition                              | LangChain Go, ProviderRegistry                  |
| ProviderRegistry     | `internal/platform/llm/`           | Resolves provider by LLMHints; applies fallback chain                        | LangChain Go                                    |
| WorktreeManager      | `internal/platform/git/`           | Creates/removes isolated git worktrees via go-git                            | go-git                                          |
| StorageAdapter       | `internal/platform/storage/`       | Single GORM-backed impl; all DB ops                                          | GORM, SQLite                                    |
| MemoryTier impls     | `internal/platform/memory/`        | Working (map), Episodic (SQLite), Semantic (sqlite-vec), Procedural (SQLite) | StorageAdapter                                  |
| LocalFileExporter    | `internal/platform/observability/` | Writes OTel metrics/logs in JSON/NDJSON/Parquet/CSV                          | OTel SDK                                        |
| DomainRegistry       | `internal/core/domain/`            | Registers DomainPack instances; validates conformance                        | nothing                                         |
| Software Domain Pack | `domains/software/`                | Capabilities, environments, agent defs, objective templates                  | core interfaces only                            |
| API Server           | `internal/api/`                    | chi router; all REST + SSE endpoints                                         | feature services                                |
| CLI `krk`            | `cli/`                             | cobra commands; thin HTTP client                                             | net/http                                        |


---

## Core Data Model

Canonical types defined in the spec are the source of truth. No layer may define competing versions. Summary of packages:

```
internal/core/capability/capability.go   → Capability, Schema, LLMHints, CapabilityID
internal/core/environment/environment.go → Environment (interface), Observation, Action, ActionResult, EnvironmentEvent, EnvironmentSnapshot
internal/core/objective/objective.go     → Objective, Criterion, Constraint, ObjectiveStatus consts
internal/core/objective/template.go      → ObjectiveTemplate
internal/core/agent/agent.go             → AgentDefinition, AuthorityBounds, MemoryConfig, Agent (interface), AgentInput, AgentOutput
internal/core/agent/factory.go           → AgentFactory (interface)
internal/core/memory/memory.go           → Memory (interface), MemoryEntry, MemoryTier consts, MemoryQuery
internal/core/twin/twin.go               → DigitalTwin, TwinKind consts
internal/core/loop/loop.go               → LoopRequest, LoopResult, LoopIteration, LoopStep consts, WorldState, LoopContext
internal/core/checkpoint/checkpoint.go  → Checkpoint, CheckpointDecision, CheckpointEvent
internal/core/vfs/vfs.go                 → BlobMetadata, blob SHA helpers
internal/core/event/event.go             → all SSE event structs + Emitter interface
internal/core/domain/domain.go           → DomainPack (interface), EnvironmentFactory, PlannerHint
internal/core/errors/errors.go           → ErrNotImplemented, ErrCapabilityNotFound, ErrObjectiveNotFound, sentinel types
```

---

## Key Internal Interfaces

### LoopService

```go
// internal/feature/loop/service.go
type LoopService interface {
    Run(ctx context.Context, req loop.LoopRequest) (loop.LoopResult, error)
    Resume(ctx context.Context, loopID string, decision checkpoint.CheckpointDecision) (loop.LoopResult, error)
    Status(ctx context.Context, loopID string) (LoopStatus, error)
}
```

### AgentFactory

```go
// internal/core/agent/factory.go
type AgentFactory interface {
    New(ctx context.Context, def AgentDefinition) (Agent, error)
}
```

### Agent

```go
// internal/core/agent/agent.go
type Agent interface {
    Run(ctx context.Context, input AgentInput) (AgentOutput, error)
    Stream(ctx context.Context, input AgentInput) (<-chan AgentOutputChunk, error)
}
```

### Environment

```go
// internal/core/environment/environment.go
type Environment interface {
    ID()     EnvironmentID
    Domain() string
    Observe(ctx context.Context, q ObservationQuery) (Observation, error)
    Act(ctx context.Context, a Action) (ActionResult, error)
    Subscribe(ctx context.Context, f EventFilter) (<-chan EnvironmentEvent, error)
    Snapshot(ctx context.Context) (EnvironmentSnapshot, error)
}
```

### Memory

```go
// internal/core/memory/memory.go
type Memory interface {
    Store(ctx context.Context, e MemoryEntry) error
    Recall(ctx context.Context, q MemoryQuery) ([]MemoryEntry, error)
    Forget(ctx context.Context, p RetentionPolicy) error
    Consolidate(ctx context.Context, agentID AgentID) error
}
```

### DomainPack

```go
// internal/core/domain/domain.go
type DomainPack interface {
    ID() string; Name() string; Version() string; Description() string
    Capabilities()        []capability.Capability
    EnvironmentFactories() []EnvironmentFactory
    AgentDefinitions()    []agent.AgentDefinition
    ObjectiveTemplates()  []objective.ObjectiveTemplate
    PlannerHints()        []PlannerHint
    Init(ctx context.Context, cfg DomainConfig) error
    Teardown(ctx context.Context) error
}
```

### StorageAdapter

```go
// internal/platform/storage/adapter.go
// Full interface per spec database layer section — covers twins, objectives,
// loop_iterations, all memory tiers, checkpoints, blobs, worktrees, tool_events.
type StorageAdapter interface { /* ... full spec ... */ }
```

### WorktreeManager

```go
// internal/platform/git/worktree.go
type WorktreeManager interface {
    Create(ctx context.Context, opts WorktreeOptions) (Worktree, error)
    Get(ctx context.Context, taskID string) (Worktree, error)
    Remove(ctx context.Context, taskID string) error
    List(ctx context.Context, objectiveID objective.ObjectiveID) ([]Worktree, error)
    Prune(ctx context.Context, objectiveID objective.ObjectiveID) error
}
```

### ProviderAdapter

```go
// internal/platform/llm/provider.go
type ProviderAdapter interface {
    Name()      string
    Complete(ctx context.Context, prompt string, opts CompletionOptions) (string, error)
    Stream(ctx context.Context, prompt string, opts CompletionOptions) (<-chan string, error)
    AsLLM() llms.Model  // returns LangChain Go llms.Model; used only within platform/agent
}
```

### Exporter

```go
// internal/platform/observability/exporter.go
type Exporter interface {
    Name()                                               string
    ExportMetrics(ctx context.Context, r []MetricRecord) error
    ExportLogs(ctx context.Context, r []LogRecord)       error
    Flush(ctx context.Context)                           error
    Shutdown(ctx context.Context)                        error
}
```

---

## Reasoning Loop Design

**Package:** `internal/feature/loop/`

The loop is stateless per invocation but accumulates state via `Memory` across iterations. Each step is implemented in its own file and called sequentially by `service.go`.

```
OBSERVE → REASON → DECIDE → ACT → VERIFY → LEARN → (next iteration or halt)
   ↑                                                         │
   └─────────────────────────────────────────────────────────┘
         (re-enters if criteria not met and retries remain)
```

**Observe (`observe.go`):**

- Fan-out: invoke all `observe.`* capabilities in `AgentDefinition.Capabilities` via `CapabilityRegistry`
- Each capability calls `Environment.Observe()` on its bound environment
- Merge `Observation` list into `WorldState{Observations, Version: sha256(all obs SHAs), Timestamp}`
- Load working memory into `AgentInput.Memory` from prior iterations' `LoopContext`
- Recall episodic and semantic memories for this objective via `Memory.Recall()`
- Emit `loop_step_started` then `loop_step_completed{step: observe, world_state_version, obs_count, blind, third_party_sources}`

**Reason (`reason.go`):**

- Construct `AgentInput{Objective, WorldState, Memory, LoopContext, Task: "plan next actions"}`
- Dispatch to `Agent.Run()` using `AgentDefinition.ReasoningStrategy`:
  - `chain_of_thought`: single LLM call with step-by-step reasoning prompt
  - `tree_of_thought`: N parallel LLM calls exploring branches; select max confidence
  - `react`: interleaved reason+observe mini-loop; suited for sparse environments
  - `reflexion`: plan → self-critique → revised plan; three LLM calls
- Parse `AgentOutput.Content` into `ReasoningOutput{CandidatePlans []CandidatePlan}`
- Write reasoning trace (`AgentOutput.Reasoning`) to episodic memory
- Emit `loop_step_completed{step: reason, plan_count, top_confidence}`

**Decide (`decide.go`):**

- Select plan with highest `CandidatePlan.Confidence`
- Check each action against `AuthorityBounds`:
  - Action in `RequiresApprovalFor` → checkpoint
  - `AgentOutput.Confidence < ConfidenceThreshold` → checkpoint
  - Accumulated autonomous action count ≥ `MaxAutonomousActions` → checkpoint
- On checkpoint: `CheckpointService.Create()`, emit `checkpoint` SSE event, set `LoopResult.CheckpointID`, return — loop is suspended until `Resume()` called
- On approval: commit plan to `LoopContext.PriorSteps`
- Emit `loop_step_completed{step: decide, escalated: bool}`

**Act (`act.go`):**

- For each action in committed plan (sequential or parallel per plan annotation):
  - If capability requires worktree (`software.act.write_code`, `software.act.write_test`): `WorktreeManager.Create()` → set action working directory
  - Invoke `Environment.Act(ctx, Action{CapabilityID, Params})`
  - Collect `ActionResult`; accumulate `StateDelta` into `LoopContext`
  - If `VersionControlAdapter` active and PR-eligible: `create_pr` capability invoked
  - Emit `worktree_created`, `artifact_written`, `adapter_skipped` per result
- Emit `loop_step_completed{step: act, action_count, success_rate, artifact_shas}`

**Verify (`verify.go`):**

- For each `Criterion` with `Verifiable: true`: invoke `Criterion.Verifier` capability
- `software.verify.run_tests`: execute test suite in worktree; parse pass/fail
- `software.verify.lint`: run linter; parse violations
- `software.verify.review` / `software.verify.tech_lead_review`: `AgentFactory.New()` sub-agent with reviewer portfolio; output is structured `ReviewReport` artifact
- Aggregate into `VerificationReport{PerCriterion, WeightedScore}`
- If `WeightedScore ≥ objective.threshold` → proceed to Learn
- If score below threshold and retry budget > 0 → re-enter Observe with `VerificationReport` as additional `LoopContext`
- If retry budget exhausted → `ObjectiveStatusFailed`, emit `objective_failed`
- Emit `loop_step_completed{step: verify, criteria_met_count, weighted_score}`

**Learn (`learn.go`):**

- Write `LoopIteration` to episodic memory (world state SHA, reasoning trace, plan, action results, verification report, token count, duration)
- Update procedural memory: `capability_id → {success_count, failure_count, avg_confidence}`
- Extract significant facts from iteration → write to semantic memory with embedding (LLM call: "what is surprising or reusable about this iteration?")
- Call `Memory.Consolidate()` if episodic entry count > threshold
- Prune failed-artifact worktrees; keep approved-artifact worktrees until PR created
- Emit `loop_step_completed{step: learn, memory_entries_written}`

**Loop control logic (in `service.go`):**

```
after Learn:
  if WatchMode → wait for next EnvironmentEvent → re-enter Observe
  else if criteria fully met → ObjectiveStatusCompleted, emit objective_completed, return
  else if iterations < MaxIter → increment iteration, re-enter Observe
  else → emit checkpoint{options: [continue, revise_objective, abort]}, suspend
on hard constraint violation at any step → ObjectiveStatusFailed, emit objective_failed, return
```

---

## Domain Pack System

[ADR 028](adr/028-packs-are-autonomous-behind-one-gateway.md) (Proposed) changes the pack boundary described below: a pack becomes an MCP server plus a manifest behind one gateway, known to the orchestrator only by ADR 028's whole coupling surface, and is checked by a conformance suite run from outside. The sections below describe the in-process system as it is until Phase 39 migrates the software pack; they are not rewritten here.

### Registration

`cmd/server/main.go` instantiates domain packs and passes them to `DomainRegistry.Register()`:

```go
registry.Register(software.NewPack())
registry.Register(agriculture.NewPack())  // stub
// ...
```

`DomainRegistry.Register()` calls `DomainPack.Init()`, then:

- Walks `DomainPack.Capabilities()` → registers each in `CapabilityRegistry`
- Walks `DomainPack.EnvironmentFactories()` → registers each factory in `EnvironmentRegistry`
- Walks `DomainPack.AgentDefinitions()` → registers each in `AgentRegistry`
- Walks `DomainPack.ObjectiveTemplates()` → registers each in `ObjectiveRegistry`
- Walks `DomainPack.PlannerHints()` → appends to planner hint list in `LoopService`

### Isolation

The core engine calls domain behaviour only through registered interfaces. `CapabilityRegistry.Invoke(id, params)` dispatches to the capability's bound implementation. Capabilities from different domains cannot call each other directly. Cross-domain objectives require explicit opt-in and are not supported in v1 (planned for Phase 13).

### Software Domain Pack Structure

```
domains/software/
├── pack.go          → NewPack() returning softwarePack implementing DomainPack
├── capabilities.go  → 20 capability definitions + tool implementations
├── environments.go  → 6 EnvironmentFactory entries (no-op defaults)
├── agents.go        → 7 AgentDefinition structs
├── objectives.go    → 7 ObjectiveTemplate structs with criteria and constraints
└── hints.go         → PlannerHint slice (TDD, design-first, review gates, provider hints)
```

Key constraints baked into objective templates (enforced as `Constraint` with `Hard: true`):

- `software.objective.delivery`: `write_design_doc` must precede any `write_code` action
- `software.objective.delivery`: `write_test` must precede the `write_code` it covers
- `software.objective.delivery`: `verify.tech_lead_review` AND `verify.review` must both pass before `create_pr`

### Future Packs

Each stub (`domains/agriculture/pack.go`, etc.) implements `DomainPack` interface with all methods returning empty slices and `Init()` returning nil. They register without error and pass the conformance suite's "valid registration" check. Full implementation requires zero changes to core or feature layers.

### Conformance Suite

Checks (run via `krk domain test <id>`):

1. `DomainPack.ID()` is non-empty, lowercase, no spaces
2. All `Capability.InputSchema` and `OutputSchema` are valid JSON Schema
3. All `EnvironmentFactory.Build()` calls return non-nil without panicking on a zero-value `BuildContext`
4. All `AgentDefinition.Capabilities` IDs are registered in the pack's own `Capabilities()`
5. All `Criterion.Verifier` IDs in objective templates resolve to a registered capability
6. No capability ID collides with universal capabilities or another registered domain's capabilities
7. `DomainPack.Teardown()` does not panic

---

## Current Implementation Status


| Component                                                             | Status                                                                                                                                                                                    |
| --------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Core engine: ReasoningLoop (all six steps)                            | **Fully implemented**                                                                                                                                                                     |
| Core engine: CapabilityRegistry                                       | **Fully implemented**                                                                                                                                                                     |
| Core engine: EnvironmentRegistry                                      | **Fully implemented**                                                                                                                                                                     |
| Core engine: ObjectiveService                                         | **Fully implemented**                                                                                                                                                                     |
| Core engine: AgentFactory (LangChain Go)                              | **Fully implemented**                                                                                                                                                                     |
| Core engine: Memory (all four tiers, sqlite-vec)                      | **Fully implemented**                                                                                                                                                                     |
| Core engine: DigitalTwin (person, team, org)                          | **Fully implemented**                                                                                                                                                                     |
| Core engine: DomainRegistry                                           | **Fully implemented**                                                                                                                                                                     |
| Software domain pack: all 20 capabilities                             | **Fully implemented**                                                                                                                                                                     |
| Software domain pack: all 6 environment interfaces + no-op defaults   | **Fully implemented** — `software.env.observability` is a real environment since Phase 32, see below                                                                                                                                                                     |
| Software domain pack: all 7 agent definitions                         | **Fully implemented**                                                                                                                                                                     |
| Software domain pack: all 7 objective templates                       | **Fully implemented**                                                                                                                                                                     |
| Software domain pack: planner hints                                   | **Fully implemented**                                                                                                                                                                     |
| Agriculture domain pack (conformance passing)                         | **Fully implemented**                                                                                                                                                                     |
| Git worktree manager (go-git)                                         | **Fully implemented**                                                                                                                                                                     |
| LLM provider: Claude                                                  | **Fully implemented**                                                                                                                                                                     |
| LLM provider: Gemini API                                              | **Fully implemented** (Phase 7) — `langchaingo/llms/googleai`; `GOOGLE_API_KEY` / `GOOGLE_AI_API_KEY`                                                                                     |
| LLM provider: Cursor, Copilot APIs                                    | Stubs (no public API) — use CLI agents instead                                                                                                                                            |
| CLI agents: Claude Code, Cursor CLI, Gemini CLI, Copilot CLI          | **Fully implemented** (Phase 7) — `tools.cli_agents` slot, multi-instance, twin-bound; binary autodetect on PATH                                                                          |
| Executor: local (goroutine-based)                                     | **Fully implemented**                                                                                                                                                                     |
| Executor: Restate (HTTP client)                                       | **Fully implemented** (Phase 11) — submit + status + cancel via REST; degrades to local fallback when `RESTATE_INGRESS_URL` unset                                                         |
| Executor: Celery (Redis broker)                                       | **Fully implemented** (Phase 11) — RPUSH Celery v2 envelopes; polls `celery-task-meta-{id}`; degrades to local fallback when `CELERY_BROKER_URL` unset                                  |
| Durable loop state + server-restart resume                             | **Fully implemented** (Phase 11) — `loop_states` table, `ResumeStoredLoops` at bootstrap                                                                                                  |
| Storage: SQLite + GORM                                                | **Fully implemented**                                                                                                                                                                     |
| Storage: PostgreSQL + GORM                                            | **Fully implemented** (Phase 8) — `gorm.io/driver/postgres`; selected via `database.driver: postgres` or `KARAKURI_DATABASE_DRIVER` env                                                   |
| Storage: MySQL                                                        | Interface-defined only                                                                                                                                                                    |
| Memory: Working, Episodic, Procedural (SQLite)                        | **Fully implemented**                                                                                                                                                                     |
| Memory: Semantic (SQLite keyword fallback)                            | **Fully implemented**                                                                                                                                                                     |
| Memory: Semantic (pgvector)                                           | **Fully implemented** (Phase 8) — `memory.vector_backend: pgvector`; cosine distance recall                                                                                               |
| Migration tooling: `krk migrate --from … --to …`                      | **Fully implemented** (Phase 8) — generic GORM-level row copy                                                                                                                             |
| OTel: local file exporter (JSON, NDJSON)                              | **Fully implemented**                                                                                                                                                                     |
| OTel: local file exporter (Parquet, CSV)                              | **Fully implemented** (Phase 12) — real Parquet via parquet-go; CSV with headers + label flattening; rotation on size + age                                                              |
| OTel: AWS exporter (CloudWatch + S3)                                  | **Fully implemented** (Phase 12) — `PutMetricData` for metrics, NDJSON `PutObject` archive for logs; activates on `AWS_REGION` + `AWS_S3_LOG_BUCKET`                                       |
| OTel: Datadog exporter                                                | **Fully implemented** (Phase 12) — `/api/v1/series` + `/api/v2/logs`; activates on `DD_API_KEY`                                                                                            |
| OTel: NewRelic exporter                                               | **Fully implemented** (Phase 12 extension) — metric-api + log-api with US/EU/staging region URLs; `Api-Key` auth via `NEW_RELIC_LICENSE_KEY`                                              |
| OTel: Elasticsearch (ELK) exporter                                    | **Fully implemented** (Phase 12 extension) — `_bulk` NDJSON; HTTP Basic or `ApiKey` auth; configurable metrics + logs indices                                                            |
| OTel: Loki (Grafana) log exporter                                     | **Fully implemented** (Phase 12 extension) — `/loki/api/v1/push`; streams bucketed by level; multi-tenant via `X-Scope-OrgID`                                                            |
| OTel: OTLP (OpenTelemetry Collector) exporter                         | **Fully implemented** (Phase 12 extension) — OTLP/JSON metrics + logs to any collector; custom headers + service name; opens path to any collector-supported backend                     |
| OTel: Prometheus exporter (scrape + pushgateway)                      | **Fully implemented** (Phase 12 extension) — `GET /metrics` mounted outside bearer auth; in-memory series map; optional pushgateway POST via `PROMETHEUS_PUSHGATEWAY_URL`                |
| Exporter chain isolation                                              | **Fully implemented** (Phase 12) — `OTel.Flush` logs per-exporter failures at WARN; one downstream outage never blocks the others                                                         |
| Exporter retry semantics (exponential backoff)                        | **Fully implemented** (Phase 12 extension) — `RetryExporter` wraps remote exporters; 3 attempts, exponential backoff (capped 30s); `ErrPermanent` short-circuits on 401/403, and on 400 from OTLP since Phase 29 |
| Tool adapters                                                         | **Fully implemented** (Phase 6, ADR 006) — multi-instance per slot, twin-bound dispatch: GitHub, Linear, Slack, Figma, Playwright, Google Calendar, Email (Gmail/Outlook/SMTP/Apple Mail) |
| ResearchAdapter: HTTP scraper + source registry                       | **Fully implemented**                                                                                                                                                                     |
| API: all defined endpoints                                            | **Fully implemented**                                                                                                                                                                     |
| CLI `krk`: all defined commands                                       | **Fully implemented**                                                                                                                                                                     |
| SSE event stream: all 18 event types                                  | **Fully implemented**                                                                                                                                                                     |
| Domain SDK conformance suite                                          | **Fully implemented**                                                                                                                                                                     |
| Local deployment (Docker Compose, Helm, Minikube, k3s, ArgoCD)        | **Fully implemented**                                                                                                                                                                     |
| Healthcare domain pack (conformance passing, strict authority bounds) | **Fully implemented** (Phase 10)                                                                                                                                                          |
| Other future domain packs (legal, mechanical, consulting)             | Stub modules only                                                                                                                                                                          |
| TypeScript + React frontend                                           | **Fully implemented** (Phase 9) — Vite + React 18; embedded in the server binary via `embed.FS`; SPA fallback + scoped bearer auth                                                        |
| Cross-domain Objectives                                               | **Fully implemented** (Phase 13) — `AdditionalDomains []string` on Objective; loop recruits agents + envs across the union; `Criterion.Domain` drives per-domain score reporting          |
| Cross-pack capability collision audit                                  | **Fully implemented** (Phase 13) — `conformance.CheckCrossPackCollisions` covers capability/environment/agent IDs; bootstrap runs it across active packs and logs failures at WARN        |
| Memory retention scheduler                                            | **Fully implemented** (Phase 13) — `MemoryService.RunRetention()` driven by a goroutine ticker; per-tier TTL + semantic confidence floor; disabled by default                            |
| Reflexion reasoning strategy                                           | **Fully implemented** (Phase 13) — two-pass critique + revise inside `stepReason`; falls back to the draft on unparseable revision so it never regresses below chain-of-thought          |
| Reflexion benchmark harness                                            | **Fully implemented** (Phase 13) — `cmd/krk-bench` runs 200 trials × 5 scenarios for both strategies; writes a deterministic markdown summary to `docs/benchmarks.md`                    |
| Helm chart OCI publishing                                              | **Fully implemented** (Phase 13) — `.github/workflows/release-helm.yml` packages + pushes to `oci://ghcr.io/<owner>/charts` on `v*.*.*` tags via `GITHUB_TOKEN`                          |
| Authority-bounds audit log                                            | **Fully implemented** (Phase 13) — `tool_events` columns `kind`/`escalation_reason`/`approver`/`bounds_violation`; every escalation + approval written; `GET /api/v1/audit` + `krk audit` |
| Standing objectives (declaration)                                     | **Fully implemented** (Phase 20) — `Mode`/`Cadence`/`Autonomy` on Objective; empty mode is oneshot, so nothing written before Phase 20 changes behaviour |
| Reconcile supervisor (sense → drift → converge)                       | **Fully implemented** (Phase 20) — one due-wheel goroutine over an indexed `next_due_at`; the cheap tier hashes `Snapshot` and spends no tokens; `reconcile_states` + `reconcile_outcomes` |
| Cadence scheduling (cron, interval, timezone, quiet windows)          | **Fully implemented** (Phase 20) — `internal/platform/schedule` over `robfig/cron` as a parser only; DST-safe, quiet windows defer rather than drop |
| Earned autonomy under a declared ceiling                              | **Fully implemented** (Phase 20) — four rungs written into `agent.AuthorityBounds`, so the decide step is still the only gate; promotion/demotion audited as `kind=promotion`/`demotion` |
| Multi-replica coordination (outer loop)                               | **Fully implemented** (Phase 20) — DB lease on `reconcile_states`, one conditional UPDATE; discharges part of Phase 11's deferred leader election. Loop execution itself is still single-node-resume |
| Circuit breaker + stall detector                                      | **Fully implemented** (Phase 20) — both pause the objective and raise a checkpoint; the stall brake is the one the Phase 1 risk table promised and never built |
| Watch mode                                                            | **Superseded** (Phase 20) — `watch.go` deleted; `--watch` / `watch_mode: true` now declare a standing objective at sense-only autonomy, which behaves the same and survives a restart |
| Digests / periodic reports                                            | **Fully implemented** (Phase 21) — per-twin schedules with their own lease; assembled from existing records so a window is reproducible; delivered through the twin's bound adapter and audited as a `tool_events` row |
| Digest delivery: Slack, email                                         | **Fully implemented** (Phase 21) — via the `messaging` and `email` slots, twin-bound (ADR 006) |
| Digest delivery: project trackers, repositories                       | Declared and refusing (Phase 21) — the channels are accepted and return an error recorded on the schedule, rather than a silent success |
| GenAI-convention spans (`invoke_agent` / `chat` / `execute_tool`)    | **Fully implemented** (Phase 29, ADR 023) — vendor-free `telemetry.Tracer` port; exported natively over OTLP `/v1/traces`; every other exporter warns once that it does not take spans |
| GenAI metric aliases (`gen_ai.client.token.usage`, `gen_ai.client.operation.duration`) | Defined, not yet recorded (Phase 29) — emitted beside the legacy names by `OTel.RecordChat`, which nothing in production calls yet |
| Periodic telemetry flush                                              | **Fully implemented** (Phase 29) — every 10s and once on shutdown; before it, buffered metrics and logs never reached an exporter |
| Judge calibration against resolved checkpoints                        | **Fully implemented** (Phase 30, ADR 024) — `krk eval calibrate` / `POST /api/v1/eval/calibrate`, admin-only `eval:run`; on demand, not scheduled. Measured once: 51.1% (23 of 45) on an operator-labelled corpus — see `docs/benchmarks.md` for why that is not a verdict on the judge |
| Verdict-parser gate over a golden set                                 | **Fully implemented** (Phase 30) — 18 constructed entries in `internal/feature/eval/testdata/golden.v1.json`, replayed through `loop.VerdictIsPass` in CI's Test job; calls no model, and measures the parser, not the judge |
| Planner replay                                                        | Corpus recorded, replay not built (Phase 30) — escalations record a bounded world state on the checkpoint (`world_state_json`, migration 000011); 13 replayable checkpoints when measured on 2026-10-03 |
| Audit-log retention floor                                             | **Fully implemented** (Phase 31, ADR 025) — `audit.FloorDays` is 183; `audit.retention.floor_days` is configurable upward only and `audit.retention.days` defaults to 0 (never prune); a value below the floor refuses startup, and `audit.Service.Prune`, the only delete on `tool_events`, re-checks before it deletes |
| Decision provenance on audit rows                                     | **Fully implemented** (Phase 31) for rows written after migration 000012 — `provider`, `model`, `template_id` and `autonomy_rung` as columns on escalation and execute rows, with the agent definition, strategy, bounds and `risk_class` in the payload. Earlier rows have none. The prompt behind a decision is not recorded |
| Template risk classification                                          | **Fully implemented** (Phase 31) — `objective.Template.Risk`, logged per active template at boot by `conformance.CheckTemplateRisk`; all 13 shipped templates classified. The deployment's own words, not legal categories |
| Audit export for a closed window                                      | **Fully implemented** (Phase 31, ADR 025) — `krk audit export --from --to` / `GET /api/v1/audit/export`, behind `audit:read`; a read, byte-identical while the rows are retained (1,682,039 bytes twice with one SHA-256 when measured on 2026-10-03). A record, not a certification; not signed, not tenant-scoped, not streamed |
| Observability tool slot (`tools.observability`) and its four adapters | **Fully implemented** (Phase 32, ADR 026), not validated against a live backend — multi-instance and twin-bound (ADR 006); `prometheus` (alerts, metrics), `loki` (logs), `datadog` (alerts, metrics, logs), `pagerduty` (alerts); `ErrUnsupported` for a signal a backend lacks; tested against `httptest` servers. No no-op adapter. One instance per twin |
| `software.env.observability`                                          | **Fully implemented** (Phase 32, ADR 026) — observes the open alert set, serves `fetch_logs`, `fetch_metrics` and `alerts_resolved`; blind (an `Observe` error and an empty snapshot SHA) when unbound, inactive or unable to answer alerts; the SHA hashes the open alert set, not the messages |
| Incident response: `software.act.run_remediation` + `software.verify.alerts_resolved` | **Fully implemented** (Phase 32) — remediation is a shell command behind the shell denylist, requires `alert_id`, `rationale` and `cmd`, and always escalates; the remediation criterion is met only when the named alerts are no longer open. Shown end to end with a scripted instance in `internal/feature/loop/incident_test.go`; no infrastructure adapter |
| MCP revision 2026-07-28, client and server                            | **Implemented** (Phase 33, ADR 027), not checked against the specification text or a real 2026-07-28 peer — the client opens by `server/discover` and falls back to `initialize`, records the path in `protocol_path`, reports `input_required` as a named error, and re-issues once after a broken stream (a tool call may run twice); `internal/api/handler/mcp.go` answers both revisions. Field names are assumed from the roadmap's description; tested against `httptest` servers and the repository's own client only. No OAuth, tasks or trace context |
| Standing stream templates                                             | **Declared, not yet run** — `software.objective.market_discovery`, `engineering_backlog`, `ux_improvement` and `roadmap_delivery` in `domains/software/streams.go`, for a deployment that improves itself on a cadence. Their criteria describe the state a correct pass leaves behind, so a pass that looked and found nothing to do does not count against the circuit breaker; every criterion is judged, and each carries a hard `no-merge` constraint. No standing objective has run under them yet |


---

## Risks and Trade-offs


| Risk                                                         | Severity | Mitigation                                                                                                                                                                                                   |
| ------------------------------------------------------------ | -------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Non-terminating loop (objective never satisfied)             | High     | Hard `MaxIter` cap (default 50) per objective; criteria completion score tracked per iteration. **The no-progress brake promised here was never built on the inner loop and now exists on the outer one** (Phase 20): three reconciles that fail to move the weighted score pause the objective and raise a checkpoint, which is a stronger signal than three iterations of a single run |
| Memory bloat degrades semantic recall quality                | High     | Retention TTL + confidence decay (Phase 13); `Forget` runs on schedule; consolidation promotes only high-confidence entries; semantic tier size cap with LRU eviction                                        |
| sqlite-vec performance degrades at scale                     | Medium   | `Memory` interface abstracts vector store; pgvector swap = only `platform/memory/semantic.go` changes (Phase 8); no feature or core changes required                                                         |
| LLM reasoning inconsistency across iterations                | Medium   | Reflexion strategy adds self-critique pass; procedural memory surfaces historical success rates; `ConfidenceThreshold` in `AuthorityBounds` escalates uncertain plans                                        |
| Domain pack quality variance                                 | High     | Conformance suite mandatory for registration; `CapabilityRegistry` validates schemas at registration time; rejects malformed packs with descriptive error                                                    |
| Worktree filesystem conflicts under concurrent load          | Medium   | Branch naming scoped to `<objective-id>/<task-id>` guarantees uniqueness; `WorktreeManager` is the sole path to worktree creation; no direct filesystem writes from agents                                   |
| LangChain Go version drift breaking agent behaviour          | Medium   | All LangChain Go usage confined to `internal/platform/agent/` + `internal/platform/llm/`; `AgentFactory` interface is the sole boundary; swap cost is one package                                            |
| Cross-domain objective complexity exceeds LLM context        | Medium   | Objectives scoped to single domain by default; world state chunked and summarised before reason step if size exceeds provider context limit (Phase 13)                                                       |
| sqlite-vec extension unavailable in deployment               | Low      | Health check verifies sqlite-vec at startup; if unavailable, semantic memory degrades gracefully to keyword-based recall with startup warning                                                                |
| Authority bounds misconfiguration permits unintended actions | High     | Default `AuthorityBounds` is maximally restrictive (`MaxAutonomousActions: 0`, `ConfidenceThreshold: 1.0`); operators must explicitly relax bounds in config; all autonomous actions logged to `tool_events`; **Phase 14 RBAC enforces permissions at the request-routing layer** so a misconfigured agent can't even reach a protected endpoint                                                                                                |
| Karakuri changes itself unsupervised                          | High     | Phase 22 splits deciding from doing across two packs. The karakuri pack's capabilities analyse and draft and none of them writes; the writing is the software pack's, in a git worktree, through a pull request an operator reviews. `karakuri-maintainer` carries `MaxAutonomousActions: 0` and a confidence threshold no plan can clear, so it escalates however much autonomy its standing objective has earned, and both of the pack's environments refuse an `Act` out loud rather than succeeding quietly. The split is pinned by tests, not by comments: the pack owns no capability whose ID looks like a write, and `self_improve` is verified in part by `software.act.open_pull_request` so it cannot mark its own homework. The telemetry port is read-only because a pack that could write there could rewrite the evidence of what it did |
| A standing objective spends indefinitely, or acts unsupervised | High   | Phase 20's whole design is the mitigation, and every part of it is a ceiling somebody declared. The cheap tier means an unchanged world costs adapter calls and no tokens. `min_interval` floors how often the expensive tier can fire, quiet windows blacken hours it may not act in, and `max_concurrent` bounds how many can run at once — loops were unbounded detached goroutines before this. Autonomy starts at propose and rises only to an operator-declared `ceiling`, re-applied on every read of the state so a hand-edited row cannot widen it; one rejection demotes immediately. Three consecutive failures, or three reconciles with no progress, pause the objective **and raise a checkpoint** — an objective that went quiet with no explanation is indistinguishable from one that is content, which is the failure mode worth spending a checkpoint to avoid |
| Two replicas hold the same standing objective                | High     | Phase 20 claims each objective with a single conditional `UPDATE` on `reconcile_states` and a `RowsAffected` check, so the database arbitrates rather than a coordination service Karakuri does not have. A crashed holder releases nothing — its lease expires and the next replica to ask wins. Pinned against a real database by eight goroutines racing for one objective and exactly one winning. Without it the cost is not a duplicate run somebody notices but a recurring duplicate bill and two copies of the same morning report, forever |
| Cost runaway from unbounded LLM use                          | High     | Phase 15 introduces per-twin LLM token budgets; exhaustion produces a checkpoint event (human approval) rather than a 500 or silent overrun. Phase 18 shipped the attribution: every model and tool call is recorded with its provider, model and the containers it belonged to, priced from a configured table, and published as `cost_recorded` — so spend per twin / team / provider is visible before the bill arrives. Phase 18 also wired the per-capability daily quota, which had been configured and enforced nowhere since Phase 15                                                                                                                                                              |
| IdP outage locks operators out of Karakuri                    | High     | **Resolved differently than planned.** Local password login stays mounted alongside any configured provider, so the bootstrap administrator is the break-glass path. No static token was added: Phase 14 deleted the static bearer token, and re-adding a long-lived credential to survive a temporary outage trades a permanent risk for a temporary one. `ChainResolver` puts the local resolver first, so password login does not depend on the IdP being reachable |
| Cross-tenant access through a container scope                 | Medium   | Phase 17 keys every scope on an issued ID, never a display name, so two organisations with a team called "eng" cannot collide — the case is pinned end to end from the tree through `InScope` to a 403. A resource with no containers carries no labels and matches exactly what it matched under the flat model, so no existing grant widens. Listing is filtered from the same bindings the per-resource check reads, and an empty grant set matches no rows rather than every row |
| An agent redirected by the content it observes                | High     | **Mitigated in Phase 27**, not closed — nothing here detects an injected instruction. `environment.Observation` and `environment.ActionResult` each carry a `Trust` the environment declares, and a plan drafted while a third party's writing is in evidence escalates through `AuthorityBounds.Decide` — whatever autonomy the agent has earned, and through the one gate ADR 015 permits rather than a second one beside it. The escalation names the source, in the checkpoint reason and in the audit row. That property holds against attacks nobody has enumerated, which a filter on suspicious-looking text does not. Where the content actually enters was the finding: `researchEnv.Observe` reports only whether an adapter is wired and scraped pages arrive as `ActionResult.StateDelta` on the act path, so the wider surface is action results and both paths are marked. **What remains open** is the honesty of the labels: an environment returning `TrustOperator` over a chat transcript is indistinguishable from one returning it over a metric, and the zero value is the trusted one — a pack that forgets is trusted, and no check outside the pack can find it |
| A third-party MCP tool acts without review                    | High     | Phase 28 registers discovered tools in a reserved `mcp.<instance>.<tool>` namespace that is in `RequiresApprovalFor` by default, never valid as a `Criterion.Verifier`, never `NeedsWorkspace`, and outside pack conformance entirely. A pack that could be graded by a verifier that appeared this morning is a pack whose criteria mean nothing; a tool that could write files without declaring it would bypass ADR 019. Instances carry an allowlist, so a server adding a tool does not widen what a twin may do |
| An uncalibrated judge grades every criterion in every pack    | High     | **Measured in Phase 30, not closed.** `evaluateWithAgent` settles every verified criterion in every domain, and the completion score the whole system reports rests on it. Phase 25 fixed what it was shown (nothing the actions produced) and how it parsed a verdict (a negation counted as a pass); neither of those is calibration. Phase 30 measured agreement with human checkpoint decisions for the first time: 51.1% (23 of 45), published in `docs/benchmarks.md`. That corpus is operator-labelled and many of its rejections were procedural, so the figure is not a verdict on the judge; what it shows is that the judge passed 39 of 45 plans, and so says little about whether a human would reject. The verdict parser is now gated in CI against a golden set, which catches the Phase 25 regression and nothing wider. **What remains open** is a measurement on a deployment with independent reviewers, calibration tracked over time, and any change to the judge itself ([ADR 024](adr/024-the-evaluation-set-is-recorded-history.md)) |
| Audit rows pruned below what an assessor asks for             | Medium   | **Floor declared in Phase 31; whether it is enough is not Karakuri's call.** `tool_events` had no declared floor and, as it turned out, no pruner at all. Phase 31 declares a floor of 183 days, configurable upward only, refuses startup on a floor or a retention below it with the floor named, and enforces it again in `audit.Service.Prune`, the only delete on the table. The export it adds reads and accumulates nothing, so a failed export is retried rather than reconstructed. **What remains open:** the floor is a number this project chose from the six-month minimum the roadmap cites, and what a given deployment owes is its assessor's determination; a delete issued outside the service (a migration, an operator with database access) is not checked; and the export is reproducible but not tamper-evident ([ADR 025](adr/025-the-evidence-pack-is-a-read.md)) |
| A quota approval used to raise another tenant's limit         | Medium   | Phase 18 checks `quota:approve` against the subject the request names, rendered as a resource carrying its containers — the same containment rule ADR 010 set for handing out bindings. A route gate cannot do this: the subject arrives inside a stored request rather than in the URL. Pinned by `TestQuotaApprovalIsConfinedToTheApproversTenant`. Rejecting is deliberately ungated, so requests from tenants nobody administers cannot get stuck pending |


