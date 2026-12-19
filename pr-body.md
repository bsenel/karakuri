## What this does not show

- No live run's stream was observed. No real `rate_limit_event` line has been seen on this deployment.
- The zone of the recorded weekly refusal was not recorded.
- The planner's own refusal parser in `internal/platform/llm` is EB-012 and is not changed.

## Summary

Phase 53: records what the coding agent reports about its quota (step 1), and adds the tests for reading the weekly reset (step 3). This pull request has no production code yet, so the new weekly cases are red.

## Evidence

The documentation was read on 2026-12-19; the URLs are in the step 1 finding in `docs/roadmap.md`.

`go vet` on both packages is clean. `go test -count=1 -run 'Quota|Probe' ./internal/feature/reconcile/` passes. `go test -count=1 ./internal/platform/tools/cliagent/` fails in `TestClaudeCode_WeeklyAndUnzonedResetsAreRead`:

```
date_and_zone: RetryAfter = 0s, want 74h33m54s
date_in_the_zone_of_a_UTC_clock: RetryAfter = 0s, want 75h33m54s
date_in_the_zone_of_a_Paris_clock: RetryAfter = 0s, want 74h33m54s
weekday_and_zone: RetryAfter = 0s, want 14h33m54s
time_of_day_without_a_zone: RetryAfter = 0s, want 7h18m54s
date_in_the_next_year: RetryAfter = 0s, want 70h0m0s
```

The full test suite was not run; only test files and the roadmap changed.

## What changed

- `docs/roadmap.md`: the step 1 finding.
- `claude_quota_test.go`: a table of weekly and unzoned resets, including ones that must give 0.
- `claude_quota_log_test.go`: a weekly refusal takes the session log's `resetsAt` (passes today).
- `quota_hold_test.go`: a weekly hold lasts until the reset, then one probe (a pin; passes today).

## Checklist

- [x] Step 1 finding (498d401), from documentation and recorded refusals, not from a live run
- [x] Step 3 tests (b681182)
- [ ] Step 3 code

## Not in this pull request

Step 2 and steps 4 to 6.

Opened by Karakuri's standing objective delivery; a human reviews and merges.
