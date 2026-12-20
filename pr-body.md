## What this does not show

- No live `rate_limit_event` line has been seen on this deployment. Its shape comes from the documentation read on 2026-12-19 (the step 1 finding), and the key that names the window (`rateLimitType` or `rate_limit_type`) is not known.
- Observations are held in memory, so a restart forgets them and the status is unknown until the next event.
- The planner's own CLI calls are not read.
- Windows of the same name from two shared coding-agent instances are merged, latest observation wins.
- Windows of an instance with its own tenants are left out.
- A window name with no documented length (such as `overage`) and no reset is kept for 5 hours, the shortest window length.
- The status was not read from a running server; it is covered by tests only.

## Summary

Phase 53 step 2: the deployment reads each provider window's used share and reset time instead of guessing them, and the reconcile status (REST and MCP) now shows them in a `quota` field. When nothing is known the field says `unknown` with a reason, never 0% (AGENTS.md rule 10). This pull request is a draft; slices 1 and 2 of 3 are done.

## Evidence

### Slice 2

Red at 8e3275a (tests with stubs). Green at 9eef9b4:

```
go build ./...                                no output
go vet (touched packages)                     no output
go test -count=1 -race
ok  github.com/bsenel/karakuri/internal/core/providerquota  1.023s
ok  github.com/bsenel/karakuri/internal/api/handler         233.652s
ok  github.com/bsenel/karakuri/cli/command                  2.163s
ok  github.com/bsenel/karakuri/test/decoupling              1.504s
go test -count=1 -race -run 'QuotaReader|Tenant' ./domains/software/
ok  github.com/bsenel/karakuri/domains/software             1.462s
go test -count=1 -run 'Quota' ./internal/feature/reconcile/
ok  github.com/bsenel/karakuri/internal/feature/reconcile   16.412s
go test -count=1 -timeout 9m -run 'OpenAPI|ReconcileServiceReads' ./test/integration/
ok  github.com/bsenel/karakuri/test/integration             4.333s
scripts/check_langchaingo_imports.sh
OK: no langchaingo imports in internal/core or internal/feature
golangci-lint v2.13.2 run ./...               0 issues.
```

The changed packages in full, without `-race`:

```
go test -count=1 -timeout 9m ./internal/feature/reconcile/ ./domains/software/ ./internal/app/ ./test/integration/
ok    github.com/bsenel/karakuri/internal/feature/reconcile  437.219s
FAIL  github.com/bsenel/karakuri/domains/software            154.829s
ok    github.com/bsenel/karakuri/internal/app                42.188s
ok    github.com/bsenel/karakuri/test/integration            395.311s
```

The failure shown is `TestPushLogWritesNoSharedGitConfig`: the runner that produced this pull request sets `core.hooksPath` on git's command line, which is the setting the test expects to be unset. It was not re-run without that setting.

`gofmt -l domains internal cli test` lists files under `domains/` and `test/integration/postgres_test.go` that this slice does not touch.

Not run for slice 2: the full `go test ./...` and `make test`.

### Slice 1

Red at 5015bc1: the reader tests failed with `provider quota: not supported`. Green at 349ddc5:

```
go build ./...                      ok
gofmt -l (touched directories)      no output
go vet providerquota cliagent       ok
go test -count=1 -race
ok  github.com/bsenel/karakuri/internal/core/providerquota       1.020s
ok  github.com/bsenel/karakuri/internal/platform/tools/cliagent  9.041s
ok  github.com/bsenel/karakuri/test/decoupling                   1.427s
scripts/check_langchaingo_imports.sh
OK: no langchaingo imports in internal/core or internal/feature
golangci-lint v2.13.2               0 issues.
```

Full `go test ./...` at that tree had three failing packages: `internal/feature/loop` and `internal/feature/reconcile` hit the 10 minute per-package timeout in the full run and each passed when run alone (279s and 300s), and `domains/software` failed the test named above.

## What changed

- `internal/core/providerquota`: the vendor-free port (`Window`, `Reader`, `ErrUnsupported`), and `Status` with `ReadStatus`.
- `internal/platform/tools/cliagent`: `ClaudeCode` keeps the latest `rate_limit_event` observation per window name, and `Windows` returns copies of those that still hold, sorted by name. The event adds nothing to the run's summary or raw output. The refusal parser is unchanged.
- `domains/software`: the pack's quota reader reads the registries its environments already use and never builds one.
- `internal/feature/reconcile`, `internal/api/handler`, `internal/app`: `quota` in `GET /objectives/{id}/reconcile` and in the `reconcile_status` MCP tool, wired to the software pack's reader at boot.
- `docs/openapi.yaml`: the `ProviderQuota` schema. `krk objective reconcile-status` help says the output holds it.

## Checklist

- [x] Slice 1: port and reader (5015bc1, 349ddc5)
- [x] Slice 2: reconcile status (8e3275a, 9eef9b4)
- [ ] Slice 3: digest

## Not in this pull request

Steps 4 to 6 of Phase 53.

Opened by Karakuri's standing objective delivery; a human reviews and merges.

🤖 Generated with [Claude Code](https://claude.com/claude-code)
