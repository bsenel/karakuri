## What this does not show

- The review objective `52e5c102057df22c` still names a judged criterion until the owner points `reviewed` at `software.verify.prs_reviewed`.
- No reconcile pass has been recorded as met yet.
- Whether the review template should carry the criterion is left open, as EB-016 says.
- `TestPushLogWritesNoSharedGitConfig` in `domains/software` fails in the headless session that wrote this, because that session's environment sets `core.hooksPath` on the git command line. It does not touch this change; CI is the check that counts.

## Summary

EB-016: a deterministic `software.verify.prs_reviewed` verifier. It is met when no open, ready stream pull request lacks a review at its head commit, including when there is nothing to review. It is not met when one does, and the error names each pull request's ID and head SHA. Reviews or pull requests that cannot be read are inconclusive (`verifier_error` or `unsupported`). It never asks a model.

## Evidence

- The EB-016 row in `docs/roadmap.md` under Engineering Backlog.
- `internal/feature/loop/verify.go` scores a judged criterion with no outcomes as not met on purpose, so a pass that correctly finds nothing to review could never meet `reviewed`. This PR does not change it.
- The review rule is `observePRsWithoutReview`, reused as is, so it lives in one place.
- Trust: the extra carries pull request titles, so the result takes `prTrust` of every pull request read.
- `go build ./...`, `go vet ./domains/software/... ./internal/app/...` and `scripts/check_langchaingo_imports.sh` pass. `go test -count=1 ./domains/software/... ./internal/app/...` passes except `TestPushLogWritesNoSharedGitConfig` (see above); `internal/app` is ok.

## Checklist

- [x] tests (red)
- [x] verifier, capability and git environment registration
- [x] roadmap: EB-016 marked Completed with what was not verified

## What changed

- Commit `test(software): pin the prs_reviewed verifier (EB-016, red)`: `domains/software/prs_reviewed_test.go`, the `CapPRsReviewed` constant, and a line in `internal/app/no_target_writer_test.go`.
- Commit `feat(software): settle the reviewed criterion with the prs_reviewed verifier (EB-016)`: `verifyPRsReviewed` and its dispatch before the branch check in `stream_verifiers.go`, the descriptor in `capabilities.go`, and the git environment's capability list in `environments.go`.
- Commit `docs(roadmap): mark EB-016 completed`: the EB-016 row only.
- Test command: `go test -count=1 -timeout 9m ./domains/software/... ./internal/app/...`.

Opened by Karakuri's standing objective delivery; a human reviews and merges.
