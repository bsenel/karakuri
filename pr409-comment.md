Merged `main` into this branch (merge commit `3b2486e7`, no rebase). No code change beyond the merge.

**Conflicts:** `docs/roadmap.md` only. `docs/openapi.yaml` merged automatically.

**Resolution:** kept this branch's EB-029 row (its text, status Completed) in place of main's Planned one, and kept main's new EB-030 row. Main's Completed EB-026 row is in as well. Against `main`, the roadmap differs only in the EB-029 row, and the diff lists only EB-029 files, with no deletions.

**Run, all passing:**
- `gofmt -l internal domains` (no output)
- `go build ./...`
- `go vet ./...`
- `go test -count=1 -timeout 9m ./internal/core/... ./internal/feature/reconcile/`
- `go test -count=1 -timeout 9m -run 'Review|Stream|Template|Limit|Constraint' ./domains/software/`

**Not run:** the rest of `go test ./...` (including `test/integration/`, so the OpenAPI contract tests were not run on the merged spec), `make build`, `make test`, and the rest of `domains/software`.
