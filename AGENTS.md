# Karakuri — Agent Instructions

Guidance for AI coding agents working in this repository. Follow the **nearest** `AGENTS.md` on the path from leaf to root; **child files override parent** where they conflict. Non-conflicting parent rules still apply.

## Principles

- **YAGNI** — Ship only what the task needs. No speculative abstractions, flags, or adapters.
- **KISS** — Prefer straight-line code and explicit wiring over frameworks and indirection.
- **DRY** — Extract duplication only after a second real use case; avoid premature shared helpers.

## Clean architecture

Dependency direction is inward only:

```
cmd/ → internal/api/ → internal/feature/ → internal/core/
                              ↓
                    internal/platform/
```

| Layer | Path | Responsibility |
|-------|------|----------------|
| Entry | `cmd/` | `main`, wiring, config path |
| Delivery | `internal/api/` | HTTP, SSE, auth, JSON — no business rules |
| Use cases | `internal/feature/` | Loop, reconcile, memory, checkpoint, artifact, objective, etc. |
| Domain | `internal/core/` | Interfaces, entities, events — **no vendor imports** |
| Infrastructure | `internal/platform/` | GORM, go-git, langchaingo, OTel, tool adapters |

**Thin CLI, thick server** ([ADR 001](docs/adr/001-thin-cli-thick-server.md)): `cli/` and future UI talk HTTP only; all orchestration lives in the API.

## Hierarchical AGENTS.md

| Path | Focus |
|------|--------|
| [auth/AGENTS.md](auth/AGENTS.md) | Standalone authorization module (own `go.mod`) |
| [cli/AGENTS.md](cli/AGENTS.md) | HTTP client CLI |
| [internal/core/AGENTS.md](internal/core/AGENTS.md) | Domain types and ports |
| [internal/feature/AGENTS.md](internal/feature/AGENTS.md) | Use-case services |
| [internal/api/AGENTS.md](internal/api/AGENTS.md) | Handlers and routing |
| [internal/platform/AGENTS.md](internal/platform/AGENTS.md) | Adapters and vendors |
| [internal/platform/llm/AGENTS.md](internal/platform/llm/AGENTS.md) | LLM providers (langchaingo) |
| [internal/platform/agent/AGENTS.md](internal/platform/agent/AGENTS.md) | Agent runtime |
| [workflows/AGENTS.md](workflows/AGENTS.md) | Workflow YAML |

Add a new `AGENTS.md` in a subdirectory when that area has **distinct** conventions (adapter boundaries, vendor SDKs, DSLs). Keep each file focused; link to ADRs in `docs/adr/` instead of duplicating rationale.

## Global rules

1. **Import boundary** — `github.com/tmc/langchaingo` only under `internal/platform/`. Enforced by `scripts/check_langchaingo_imports.sh`.
2. **Storage** — Sessions and artifacts via `storage.StorageAdapter`; content-addressed blobs per [ADR 002](docs/adr/002-vfs-artifact-store.md).
3. **Workspaces** — The orchestrator knows no workspace: nothing under `cmd/`, `internal/api/`, `internal/core/` or `internal/feature/` creates a worktree or holds a `git.WorktreeManager`. A pack whose tools write files keeps its own workspaces behind its server, as the software pack's `Workspaces` does; see [ADR 028](docs/adr/028-packs-are-autonomous-behind-one-gateway.md).
4. **No-op adapters** — External integrations (Linear, Slack, etc.) use noop implementations until wired; the system must run without them.
5. **Tests** — `go test ./...` must pass. Add tests for non-trivial logic in `internal/feature/` and `internal/platform/`.
6. **API contract** — REST shapes in [docs/openapi.yaml](docs/openapi.yaml); do not break paths or JSON fields without updating the spec. Three tests in `test/integration/` hold it to the code: `openapi_routes_test.go` (every mounted route is listed, and every listed route is mounted), `openapi_schemas_test.go` (each schema matches its Go type field by field; `OPENAPI_WRITE_SCHEMAS=<file>` writes the expected ones) and `openapi_wire_test.go` (every JSON response the integration tests receive matches its documented status and schema).
7. **Config** — Defaults in `config/default.yaml`; secrets via environment (e.g. `ANTHROPIC_API_KEY`), never committed.
8. **Standing objectives** — The reasoning loop converges once and stops. Anything that must keep running belongs in `internal/feature/reconcile`, which *calls* the loop; do not teach the loop to not terminate. Authority for a run is expressed by writing `agent.AuthorityBounds` into the request, never by a second gate ([ADR 015](docs/adr/015-standing-objectives-and-reconciliation.md)).
9. **Provenance** — An `environment.Observation` or `ActionResult` carrying text somebody outside the deployment wrote — a PR or issue title, a chat message, a scraped page, an MCP tool result — sets `Trust: environment.TrustThirdParty`. Set it from what the payload actually holds, not from the environment's identity, and never infer it in the loop ([ADR 021](docs/adr/021-observations-carry-provenance.md)).
10. **Blind, not quiet** — An environment that cannot see returns an error from `Observe` and an empty SHA from `Snapshot`; an adapter returns `ErrUnsupported` for a signal its backend does not have, never an empty result ([ADR 026](docs/adr/026-an-environment-that-cannot-see-says-so.md)).
11. **Pull request titles** — A title is a Conventional Commits header, `<type>(<scope>): <summary>` (`feat`, `fix`, `perf`, `docs`, `refactor`, `test`, `build`, `ci`, `chore`; `!` before the colon when breaking), because the title becomes the squash commit on main and the version is derived from those commits. Choose the type from what the change does to a user, not from which stream wrote it. `software.ValidPullRequestTitle` decides, and `.github/workflows/pr-title.yml` runs it on every pull request.

## Before finishing a change

- Match existing naming, package layout, and constructor injection style.
- Run `make build` and `make test`.
- Run `scripts/check_langchaingo_imports.sh` if you touched imports.
- Update the nearest child `AGENTS.md` only when you introduce a **new recurring pattern** for that area.
