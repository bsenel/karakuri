## What this does not show

- The test seeds a loop state with `ReadThirdParty: true` directly; nothing in the loop sets that field yet, so it does not show that a real run marks it from a `TrustThirdParty` payload (step 2).
- The field is not persisted by storage yet (no column), so step 2 must add that before the test can pass through the real store.
- It drives the resume path (a human answered, the loop ran on), not the `finish` path at run.go:922.
- Only the `propose` to `act_with_notice` rung is covered; one test per rung is step 4.
- The full package suite was run once before the final assertion fix; after it only the two new tests were re-run.

## Summary

Phase 46 step 1: a red test that a reconcile pass whose run read third-party text, with an approved checkpoint and a converged run, must not move `CleanRuns` or promote. A control case without the mark promotes as today. The kill criterion did not trigger: the third-party test fails before any behaviour change.

## Evidence

- `internal/feature/reconcile/run.go` ~line 790 to 800: a converged pass after an answered checkpoint calls `applyCleanRun`; only `reject` is treated differently.
- `internal/feature/reconcile/run.go` ~line 1047: `applyCleanRun` increments `CleanRuns` and calls `promote`.
- `internal/feature/reconcile/authority.go`: `promote` moves one rung once `CleanRuns >= PromoteAfter`.
- No `Trust` or `ThirdParty` identifier exists in `internal/feature/reconcile/*.go`.
- Failing output: `clean_runs = 0 ... want 1 (unchanged)`, `autonomy = "act_with_notice", want propose`, `1 promotion rows written ... want 0`.

## What changed

- `internal/feature/reconcile/third_party_test.go`: the red test and the control.
- `internal/core/loop/state.go`: a zero-valued `ReadThirdParty` field on `State`, compile scaffolding only, no behaviour.

- [x] Step 1: test that a pass after third-party text does not move CleanRuns (99e5f91)
- [ ] Step 2: carry read_third_party from the loop state to the reconcile outcome
- [ ] Step 3: applyCleanRun skips the increment and writes an audit row
- [ ] Step 4: one test per autonomy rung

Opened by Karakuri's standing objective delivery; a human reviews and merges.
