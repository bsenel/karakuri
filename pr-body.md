## What this does not show

- No checkpoint is raised yet. This pull request holds red tests and two config fields, nothing that behaves differently.
- The owner's decision (approve, modify, reject) is not applied or tested here beyond "no second checkpoint before the same reset".
- The command line and the hand-off to the held stream are not covered.
- The estimate from pass counts is pinned only on a single weekly window, not on several windows at once.
- The whole `internal/feature/reconcile` package was not run; only the new tests were.
- Phase 53 is not marked Completed here.

## Summary

Phase 53 step 6, slice A: tests for the one quota checkpoint. It stacks on #355.

## Evidence

`gofmt -l config internal` printed nothing. `go build ./...` and `go vet ./internal/feature/reconcile/ ./internal/feature/loop/ ./config/` passed. Only the new tests were run.

Red, as expected:

| Test | Why |
| --- | --- |
| `TestALongQuotaHoldRaisesOneCheckpoint` | no `quota_tradeoff` checkpoint is raised |
| `TestOneQuotaCheckpointForEachReset` (3 cases) | same |
| `TestPriorityStreamsProjectedToRunOutRaiseTheCheckpoint` (2 cases that expect one) | same |
| `TestAnUnansweredQuotaCheckpointKeepsTheHold` | same |
| `TestAPlanCheckpointDoesNotSupersedeTheQuotaCheckpoint` | the plan checkpoint supersedes it |
| `TestLoad_DefaultQuotaCheckpointAfterIsADay` | `config/default.yaml` does not set it |
| `TestLoad_NegativeQuotaCheckpointAfterIsRefused` | `-1h` is accepted |

Green today only because nothing is raised yet, so they guard the implementation: `TestAHoldWithinTheBoundRaisesNoCheckpoint`, `TestNoQuotaCheckpointWithoutAQuotaOrAReserve`, and the four no-checkpoint cases of `TestPriorityStreamsProjectedToRunOutRaiseTheCheckpoint`.

## What changed

- New tests in `internal/feature/reconcile`, `internal/feature/loop` and `config`.
- Scaffolding: `ReconcileConfig.QuotaCheckpointAfter` (`reconcile.quota_checkpoint_after`) and `reconcile.Config.QuotaCheckpointAfter`. Neither is wired.

## Checklist

- [x] Tests for the one checkpoint
- [ ] Raise the checkpoint once
- [ ] Tests for the owner's decision
- [ ] Apply approve, modify and reject until the reset
- [ ] Tests for the command line and the hand-off
- [ ] Command line flags, hand-off to the held stream and docs

Opened by Karakuri's standing objective delivery; a human reviews and merges.
