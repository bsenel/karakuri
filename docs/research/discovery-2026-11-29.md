# Discovery 2026-11-29: weekly cycle

This report continues [discovery-2026-11-22.md](discovery-2026-11-22.md) (written 2026-11-27; seven of its eight parts were truncated) on the same pull request, #285, which no human has reviewed yet. Its first purpose is to verify the proposed Phases 50 to 52 before a human judges them.

## Progress

| Part | Scope | Status |
|------|-------|--------|
| 1 | State of earlier reports; users and jobs | in progress (steps 1 to 3 written) |
| 2 | What they ask for and complain about | not started |
| 3 | Competitive teardown, first three products | not started |
| 4 | Competitive teardown, other products; capability matrix | not started |
| 5 | Technical frontier | not started |
| 6 | Governance and buying criteria; feasibility | not started |
| 7 | Fit, bets and ranking; what changed since the last report | not started |
| 8 | Proposed phases; sources | not started |

## Method

Every source carries a grade:

- **[Q]** the page's own words: text returned by `gh pr view <n> -R OWNER/REPO --json title,body,comments,reviews`, or words a fetch presents as the page's text. Only [Q] text appears in quotation marks.
- **[E]** an extract or paraphrase, never in quotation marks. WebFetch often returns a model-written extract; where it did, the entry says so.
- **[N]** not read; cited for nothing.

Each source gives its URL and "read 2026-11-29". "Observed:" (what a source or command showed) is kept apart from "Inferred:" (what this report concludes). Search snippets are never cited. Vendor figures are claims. Nothing here was tested. A page that failed twice is [N].

<!-- p1:start -->
## Part 1: State of earlier reports; who the users are and what they are trying to do

Part 1 status: in progress (started 09:51:56 UTC); steps 1 to 3 written, users and jobs follow.

### Merge of main (step 1)

- Observed: `git merge origin/main` on 2026-11-29 merged cleanly (ort strategy, 131 files, all code, tests, `docs/openapi.yaml` and `web/`; no file under `docs/research/` or `docs/roadmap.md`). Merge commit 559d9f0, pushed to `karakuri/discovery-2026-11-22`.
- Observed: `git rev-parse origin/main` = `e2749fea9367875c7e6e728c0b13bad07b3ed7fa`.
- Observed: the merge commit message lacks the `Co-Authored-By` trailer; it was pushed before this was noticed and is left as is (no force-push).

### State of earlier reports and pull request #285 (step 3)

- Observed, `gh pr list --state all --label karakuri:discovery` (2026-11-29): #285 DRAFT (this branch, created 2026-11-22); #249, #223, #203, #195, #158, #148 MERGED. Same list as on 2026-11-27; no PR was closed unmerged.
- Observed, `gh pr view 285 --json state,isDraft,comments,reviews,latestReviews,headRefOid` (2026-11-29): `state` OPEN, `isDraft` true, `comments` [], `reviews` [], `latestReviews` [], `headRefOid` 559d9f0 (the merge above).
- Plainly: this pass's observation of review comments is incomplete. The planner's own read of review comments errored, and inline (line-level) review comment text cannot be read with the tools this pass is allowed, so the duty to answer review comments could not be fully discharged. An empty `reviews` list is evidence that no review was submitted, not proof that no inline comment exists.
- Fallback applied: no comment or review body is readable, from the owner or anybody else, so no change was made in answer to one.
- Fates of earlier proposals: see the table in part 1 of [discovery-2026-11-22.md](discovery-2026-11-22.md#state-of-earlier-reports-and-proposals). What differs on 2026-11-29: #285 now proposes Phases 50 to 52 (its part 8, commit e4746f7), still unreviewed. No phase was declined by a human (none as of 2026-11-27, and #285 carries no review or comment today).

#### For the owner

- #285 has no readable review or comment. If you left inline comments on lines of the diff, this pass could not see them; a top-level comment or a submitted review body would be read by the next pass.
<!-- p1:end -->

<!-- p2:start -->
## Part 2: What they ask for and complain about
<!-- p2:end -->

<!-- p3:start -->
## Part 3: Competitive teardown, first three products
<!-- p3:end -->

<!-- p4:start -->
## Part 4: Competitive teardown, other products, and capability matrix
<!-- p4:end -->

<!-- p5:start -->
## Part 5: Technical frontier
<!-- p5:end -->

<!-- p6:start -->
## Part 6: Governance and buying criteria; feasibility
<!-- p6:end -->

<!-- p7:start -->
## Part 7: Fit, bets and ranking; what changed since the last report
<!-- p7:end -->

<!-- p8:start -->
## Part 8: Proposed phases; sources
<!-- p8:end -->
