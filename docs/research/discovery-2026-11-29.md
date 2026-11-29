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

### Users and jobs (step 4)

Earlier users-and-jobs sections read in full before searching (2026-11-29): discovery-2026-10-04.md (lines 7 to 48), -10-08.md (5 to 39), -10-25.md (7 to 53), -11-01.md (7 to 45), -11-08.md (7 to 59), -11-15.md (96 to 127), -11-22.md (25 to 80; no source was read there). Their segments and sources stand and are not restated.

#### (a) A team that ran an AI agent in an incident or on call, in its own words

New: no source added. Searched (three searches, 2026-11-29): an engineering-blog postmortem of an AI agent on call; "how we use" an AI agent during incidents by an SRE team; a postmortem in which a coding agent deleted a production database.
- Observed: the first two searches returned vendor guides and content sites (Rootly, Augment Code, Traversaal, digitalapplied and others), none written by a team about its own incident. None was opened, and none is cited.
- Observed: the third search pointed to secondary coverage of an April 2026 incident in which, per the coverage, a Cursor agent deleted a startup's (PocketOS) production database and its backups through one hosting-provider API call. No first-hand post by the company was in the results. One fetch of the Tom's Hardware article returned only site navigation, no article text: https://www.tomshardware.com/tech-industry/artificial-intelligence/claude-powered-ai-coding-agent-deletes-entire-company-database-in-9-seconds-backups-zapped-after-cursor-tool-powered-by-anthropics-claude-goes-rogue (read 2026-11-29) [N]. Nothing about this incident is claimed here.
- Inferred: after seven cycles the pattern is stable. Vendors, guide writers and press write about agents in incidents; the operating teams that have published (Brex, Zalando, 2026-10-08) describe read-only investigation, and nobody found so far describes, first-hand, an agent that acted during an incident. Next cycle: find the PocketOS founder's own post (the coverage says it was published, which this pass did not verify), or a SREcon26 recording (Redick, 2026-10-25).

#### (b) Who reviews and merges agent pull requests: github/gh-aw

New: yes (2026-11-08 and 11-15 named this gap; no gh-aw PR thread had been read). Candidates from `gh pr list -R github/gh-aw --search "CI Doctor in:title" --state all` (15 results, read 2026-11-29): 9 merged, 6 closed unmerged; every head branch begins `copilot/`.

- **PR #22483, "ci-doctor: add label_command trigger for PR check diagnosis"** (https://github.com/github/gh-aw/pull/22483, read 2026-11-29 via `gh pr view 22483 -R github/gh-aw --json title,body,comments,reviews,mergedBy`, full JSON) [Q]. Who speaks: the author is the bot `app/copilot-swe-agent`, which writes the whole body. The PR was merged by `pelikhan`, one of the authors of the Agent Factory post (2026-11-01). Job: change a standing workflow (CI Doctor) so that a reviewer can call it on any PR. The sentence that carries the point, from the body: "This adds a `label_command: ci-doctor` trigger (scoped to `pull_request`) so reviewers can invoke it on any PR to diagnose failing checks and get a diagnostic comment posted back." The body also reports, in a warning block, that "Firewall rules blocked me from connecting to one or more addresses".
  - Observed: created 2026-03-23T17:51:13Z, merged 2026-03-23T18:54:16Z, 63 minutes later. `comments` is empty. `reviews` holds a single entry, from `copilot-pull-request-reviewer`, state COMMENTED, submitted 2026-03-23T19:00:37Z, six minutes **after** the merge, whose body says it "generated 3 comments". Those three inline comments cannot be read with the tools allowed here.
  - Observed: no human review was submitted. The merge is the only human act visible in the JSON.
- **PR #14367, "[WIP] [CI Failure Doctor] 🏥 CI Failure Investigation - Run #34215"** (https://github.com/github/gh-aw/pull/14367, read 2026-11-29, same command, full JSON) [Q]. The chain runs from one agent to another: the CI Failure Doctor workflow opened issue #14343, the issue was assigned to the Copilot coding agent, and that agent opened this PR. The issue's own diagnosis, quoted in the PR body: "No unexpected test failures occurred in run 34215." That is, the failure was a concurrency cancellation and there was nothing to fix. The issue carried an expiry marker ("expires ... on Feb 8, 2026"). The PR was closed unmerged 66 minutes after it opened, with no comment and no review. Who closed it cannot be seen: `gh api .../issues/14367/events` was refused by this session's permissions.
- **PR #54649, "[WIP] Tone down ci-doctor.md status messages"** (https://github.com/github/gh-aw/pull/54649, read 2026-11-29, comments and reviews only) [Q]. Author `app/copilot-swe-agent`; branch `copilot/deep-report-tone-down-...`. The branch name suggests that another workflow's report started it; the PR does not say so. Closed unmerged after 91 minutes, with no comment and no review.
- Inferred for Karakuri: in the team that runs the most standing agents in public, a human (here a maintainer) is the merge gate, and the agent review comes after the merge rather than before it. Rejection is silent: two of the three agent PRs read were closed with no recorded reason, and one was started from a diagnosis that said there was nothing to fix. Two things follow for Karakuri. (1) A rejected PR gives the proposing stream no reason to learn from unless the platform records one. Phase 41's escalation approval rate counts rejections; it does not ask why. (2) An agent that hands work to a second agent can turn "nothing to fix" into a PR; this is the case for letting a diagnosis end in "no action". Three PRs from one repository and one workflow family: thin.
- What would make this segment NOT want Karakuri: Observed, gh-aw compiles to GitHub Actions and uses GitHub's own coding agent and PR reviewer. Inferred: a team already on that stack has every stage (trigger, agent, review, merge) inside GitHub and needs no outside orchestrator.

#### (c) Operators of a self-hostable agent platform, in their own words: n8n forum

New: yes (2026-10-04 read n8n issue titles only, and 2026-11-15 named community.n8n.io as next). Searches: two (the n8n tag `self-hosted-ai`, then the thread title). The tag page https://community.n8n.io/tag/self-hosted-ai/366.md (read 2026-11-29, extract) [E] listed 25 topics, mostly setup and model-integration questions, none about running an agent unattended.

- **"AI Agent node finishes "green" even when its tool failed - how I catch it now"**, community.n8n.io topic 300885, 16 posts, opened 2026-06-24, last post 2026-09-22, no accepted answer, no staff or moderator post (https://community.n8n.io/t/ai-agent-node-finishes-green-even-when-its-tool-failed-how-i-catch-it-now/300885, read 2026-11-29). Read whole through https://community.n8n.io/raw/300885 (13,472 characters, complete). The fetch tool reported the quotations below as verbatim raw text [Q]; the paraphrases are [E]. Caveat: **no post says whether its author self-hosts** or which n8n version they run. These are operators of a self-hostable platform, not proven self-hosters. Several authors link tools they built (posts 1, 14, 16).
  - Who speaks: about nine workflow builders and consultants (dima_automation, who opened the thread, Ahmad_Shakir, nguyenthieutoan, cadence_flows, Ricart_Juncadella, levelbrook, Michael_Long).
  - Job: leave agent workflows running unattended and know when one of them did not actually do its work.
  - The sentence that carries the point (post 1): "If you run an AI Agent node with tools, the agent can finish "green" even when one of its tools failed." The answers that follow escalate: Ahmad_Shakir, "The pattern I trust is a receipt before the downstream step runs." (post 2); dima_automation, "no receipt, no downstream. that beats green vs red by a mile." (post 4) and "make the wrapper output replace the raw tool output, not sit next to it." (post 8); after a new tool slipped through as a pass, "Now an unknown tool_id routes to failure by default" (post 10); cadence_flows, "the trigger can stop firing entirely while the workflow stays perfectly quiet." (post 11), and the reply, "a dead webhook and a genuinely quiet Sunday both read as zero." (post 12); Ricart_Juncadella, "a receipt created inside the same run is still self-reported provenance" (post 13); levelbrook, flagging unguarded agents in 67 of 400 templates (their own count, [E]), "A linter can tell you the gap is there, it can't tell you it's closed." (post 16).
  - Inferred for Karakuri: these operators arrive, unprompted and by trial, at three rules Karakuri already holds or has proposed. (1) A tool failure must fail the step, not turn into confident prose. That is ADR 026 ("blind, not quiet") applied to a tool result rather than to an environment. (2) Zero events must be told apart from a dead trigger: a quiet Sunday and a dead webhook "both read as zero". That is the same ADR at the trigger level, and a candidate check for reconcile (a standing objective whose signal source has gone silent). (3) A record of a tool call written inside the run being judged is "self-reported provenance". That argues for keeping the evidence record and action results outside the agent's reach, which Karakuri does by writing them from the server and not from the model. Whether every Karakuri tool adapter turns a failure into an error the loop sees, rather than text, was not checked by this part; part 6's feasibility could. Unknown tools defaulting to failure (post 10) is the same rule as an unknown action being refused under `agent.AuthorityBounds`.
  - What would make this segment NOT want Karakuri: Inferred, every fix in the thread is built inside n8n (a Code node, a sub-workflow, a linter) by people who sell n8n work, so their answer is a pattern inside the platform they already run, not a second platform.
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
