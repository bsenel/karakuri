## What this does not show

- No live `rate_limit_event` line has been seen on this deployment. Its shape comes from the documentation read on 2026-12-19 (the step 1 finding), and the key that names the window (`rateLimitType` or `rate_limit_type`) is not known.
- Observations are held in memory, so a restart forgets them and the status is unknown until the next event.
- The planner's own CLI calls are not read.
- Nothing calls `Windows` yet; slice 2 does.
- A window name with no documented length (such as `overage`) and no reset is kept for 5 hours, the shortest window length.

## Summary

Phase 53 step 2: the deployment reads each provider window's used share and reset time instead of guessing them. A reader that has seen nothing returns `ErrUnsupported`, never 0% (AGENTS.md rule 10). This pull request is a draft; slice 1 of 3 is done.

## Evidence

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

Full `go test ./...` at the same tree had three failing packages:

- `internal/feature/loop` and `internal/feature/reconcile` hit the 10 minute per-package timeout in the full run. Each passes when run alone: `loop` in 279s, `reconcile` in 300s.
- `domains/software` fails `TestPushLogWritesNoSharedGitConfig`. The runner that produced this pull request sets `core.hooksPath` on git's command line (`git config --show-origin` reports `command line:`), which is the setting the test expects to be unset. It was not re-run without that setting.

## What changed

- `internal/core/providerquota`: the vendor-free port (`Window`, `Reader`, `ErrUnsupported`), with a test of the JSON form.
- `internal/platform/tools/cliagent`: `ClaudeCode` keeps the latest `rate_limit_event` observation per window name, and `Windows` returns copies of those that still hold, sorted by name. The event adds nothing to the run's summary or raw output. The refusal parser is unchanged.

## Checklist

- [x] Slice 1: port and reader (5015bc1, 349ddc5)
- [ ] Slice 2: reconcile status
- [ ] Slice 3: digest

## Not in this pull request

Steps 4 to 6 of Phase 53.

Opened by Karakuri's standing objective delivery; a human reviews and merges.

🤖 Generated with [Claude Code](https://claude.com/claude-code)
