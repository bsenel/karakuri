## What this does not show

Nothing here changes behaviour. The new tests are red on purpose: `Decide` still never reads `CanDelegate`, no capability sets `Delegates`, and the Implementer still carries `CanDelegate` false. The conformance check is a stub that always passes. I did not run the full `go test ./...`, only the new tests.

## Summary

Tests for Phase 49 steps 2 to 5, pushed red so the next change has something to turn green. The pull request stacks on step 1's pull request (base `karakuri/phase-49-no-delegation-bound`).

## Evidence

Run on this branch, each fails for the intended reason and not on a compile error:
- `TestDecide_CanDelegateFalseWithDelegatingCapability`: "a plan that delegates ran unasked under CanDelegate false".
- `TestDelegatingPlanUnderNoDelegationEscalates` (loop): the plan reaches no checkpoint.
- `TestExactlyTheCliCapabilitiesDeclareDelegates`: `write_code`, `write_test` and `delegate_to_cli` have `Delegates` false.
- `TestImplementerPlanOfWriteCodeEscalatesAsBefore`: the Implementer declares `CanDelegate` false.
- `TestDelegationBoundFailsAPolicyThatDoesNotEscalate` (conformance): the stub passes a policy that never escalates.

`go build ./...` and `go vet` pass. Cases that already pass and guard against "escalate everything": `CanDelegate` true does not escalate, a non-delegating plan does not escalate, and the `RequiresApprovalFor` reason wins over the delegation reason.

## What changed

- `capability.Capability` gains `Delegates bool`, set nowhere yet.
- `agent.Evidence` gains `Delegating []capability.CapabilityID`, the field that tells `Decide` which planned capabilities delegate. A field rather than a new parameter, so no caller changes. `stepDecide` does not fill it yet.
- `internal/conformance/delegation.go`: a stub `checkDelegationBound(pack, decide)` taking the policy as a function, so the test can show the check fails a policy that ignores the bound. `export_test.go` exposes it.
- The selfimprove_test.go:71 assertion is untouched. It concerns the maintainer, which keeps `CanDelegate` false, so step 3 does not make it untrue.

## Steps

- [ ] Step 2: capabilities declare `Delegates` (and `docs/openapi.yaml`)
- [ ] Step 3: Implementer, SRE and Proposer declare `CanDelegate: true`
- [ ] Step 4: `Decide` keeps the bound; `stepDecide` fills `Evidence.Delegating`
- [ ] Step 5: the conformance check runs the bound inside `agent_bounds_behave`

This stacks on step 1's pull request; retarget to main once that merges.

Opened by Karakuri's standing objective delivery; a human reviews and merges.
