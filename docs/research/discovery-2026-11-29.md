# Discovery 2026-11-29: weekly cycle

This report continues [discovery-2026-11-22.md](discovery-2026-11-22.md) (written 2026-11-27; seven of its eight parts were truncated) on the same pull request, #285, which no human has reviewed yet. Its first purpose is to verify the proposed Phases 50 to 52 before a human judges them.

## Progress

| Part | Scope | Status |
|------|-------|--------|
| 1 | State of earlier reports; users and jobs | complete |
| 2 | What they ask for and complain about | not started |
| 3 | Competitive teardown, first three products | not started |
| 4 | Competitive teardown, other products; capability matrix | not started |
| 5 | Technical frontier | not started |
| 6 | Governance and buying criteria; feasibility | not started |
| 7 | Fit, bets and ranking; what changed since the last report | not started |
| 8 | Proposed phases; sources | not started |
| Verification of Phases 50 to 52 | read at ee81792, in part 6 | complete: 50, 51 and 52 NARROWED |

## Method

Every source carries a grade:

- **[Q]** the page's own words: text returned by `gh pr view <n> -R OWNER/REPO --json title,body,comments,reviews`, or words a fetch presents as the page's text. Only [Q] text appears in quotation marks.
- **[E]** an extract or paraphrase, never in quotation marks. WebFetch often returns a model-written extract; where it did, the entry says so.
- **[N]** not read; cited for nothing.

Each source gives its URL and "read 2026-11-29". "Observed:" (what a source or command showed) is kept apart from "Inferred:" (what this report concludes). Search snippets are never cited. Vendor figures are claims. Nothing here was tested. A page that failed twice is [N].

<!-- p1:start -->
## Part 1: State of earlier reports; who the users are and what they are trying to do

Part 1 status: complete (`date` 09:51:56 to 09:57 UTC, about 5 minutes; every item (a) to (d) reached its three searches; (a) found no first-hand source).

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

#### (d) A regulated organisation whose agent acts on its own authority

New: partly (a first-hand release from a financial company, not read before; it does not settle the question). Three searches: a gov.uk ATRS record of an agent that acts without human review; a bank's own engineering post on agents in production (Nubank, Monzo, ING, Capital One); Klarna's assistant.
- Observed: the ATRS search returned the standard's guidance and hub pages and no record of a tool that acts without review (none opened, none cited). The bank search returned consultancies, a vendor and summaries of regulators (McKinsey, Lyzr, a Cloud Security Alliance note on an OCC bulletin), with no post by a bank about its own agent. None was opened, and nothing from them is claimed.
- **Klarna, "From returns to restaurant bookings: Klarna’s AI assistant finds the best product & price, buys it for you, and you don’t pay until it arrives"**, press release via Business Wire, 17 November 2026 (https://via.tt.se/pressmeddelande/4646081/from-returns-to-restaurant-bookings-klarnas-ai-assistant-finds-the-best-product-and-price-buys-it-for-you-and-you-dont-pay-until-it-arrives?publisherId=259167, read 2026-11-29). The fetch tool reported the quotations as raw page text [Q]. Who speaks: Klarna, in a press release, which is marketing. The release calls Klarna "the everyday finance network" and does not call it a bank or mention a licence. That Klarna is a regulated firm comes from outside this source and was not checked here.
  - Job: a consumer assistant "that handles shopping, returns, bookings, and everyday admin", "handling tasks on each customer’s behalf while keeping them firmly in control".
  - What it may do alone: the headline says it "buys it for you", and it "books anything from a table for two, to a babysitter". The only explicit approval step: "It drafts email replies for approval". Per the fetch tool [E], the release states no spending cap, no confirmation per purchase and no liability terms, and does not say whether a purchase needs the customer's approval. It is "Currently live with a small group of early users".
  - Inferred for Karakuri: this is the first source in this thin spot where a financial company says its agent acts (buys, books) rather than drafts. Yet the one boundary it writes down is approval for outgoing messages, and on whether a purchase needs approval it is silent. Read as a buyer's document, the authority bounds are exactly what is missing from the public account. Karakuri's `agent.AuthorityBounds` and evidence record are what such a release would need in order to say "firmly in control" with evidence. This is one press release about a consumer product, not an engineering account; thin.
- What would make this segment NOT want Karakuri: Inferred, a consumer-finance firm builds its assistant into its own app and payment rails; what it might buy is governance evidence, not an orchestrator.

### Segments (part 1)

| Segment | Added this cycle | Still thin? |
|---|---|---|
| (a) Team that ran an AI agent in an incident or on call | Nothing first-hand; PocketOS coverage found, article unreadable [N] | Yes |
| (b) Who reviews and merges agent PRs | gh-aw #22483, #14367, #54649 [Q]: a maintainer merges; the agent review lands after the merge; two of three agent PRs closed silently | Less thin; one repository, one workflow family |
| (c) Operators of a self-hostable agent platform | n8n topic 300885, 16 posts [Q]: tool failure reads as success; receipts; dead trigger reads as zero | Less thin; self-hosting not stated by any poster |
| (d) Regulated organisation, agent on its own authority | Klarna release 2026-11-17 [Q]: "buys it for you"; only email replies need approval; no bounds stated | Yes: marketing, not an engineering account |
| Product teams, enterprises | Not attempted | Yes |

### Still thin (part 1)

- (a) Still no postmortem by the team that ran the agent. Next: the PocketOS founder's own post (named in the coverage, not located); a SREcon26 recording of Redick's talk.
- (b) Who closed #14367 and #54649, and why: needs the issue events API, refused here. A second repository with agent PRs and human review comments (for example one that runs gh-aw from `githubnext/agentics`).
- (c) An operator who states that they self-host and describes running unattended agents (n8n's forum or a LangGraph discussion).
- (d) A regulated organisation's own engineering or risk account of an agent that acts; Klarna's assistant FAQ or terms, which may state the purchase approval and cap.

### Earlier thin spots in this area

Counts are of reports that named the spot as thin, read from each report's users-and-jobs section on 2026-11-29.
- Agent in an incident, by the team that ran it: named 2026-10-04 (segment 4), 10-08, 10-25, 11-01, 11-08, 11-15, 11-22; not filled this cycle. Open eight cycles.
- Who merges agent PRs in gh-aw: named 2026-11-08, 11-15, 11-22; partly filled this cycle (b). Open four cycles.
- Self-hosters in their own words: named 2026-10-04, 10-08 (one thread), 10-25 (one tracker), 11-01, 11-15, 11-22; partly filled (c), self-hosting unconfirmed. Open seven cycles.
- Regulated organisation, agent on its own authority: named 2026-10-08, 10-25, 11-01, 11-08, 11-15, 11-22; partly (d). Open seven cycles.
- Product teams and enterprises: named 2026-10-25, 11-01, 11-08, 11-15, 11-22; not attempted. Open six cycles.
- Talk with a transcript: named 2026-10-25, 11-01; not attempted since. Open three cycles.
- Inferred: these counts are higher than the 2026-11-22 report's ("six", "three", "three", "two") because this pass read every users-and-jobs section in full and counted earlier wordings of the same gap.

### Sources (part 1)

| Source | Read | Primary or secondary | Full text or extract | Grade |
|---|---|---|---|---|
| `gh pr list --state all --label karakuri:discovery`; `gh pr view 285 --json state,isDraft,comments,reviews,latestReviews,headRefOid` | 2026-11-29 | Primary (repository) | Full | [Q] |
| docs/research/discovery-2026-10-04.md to -11-22.md, users-and-jobs sections | 2026-11-29 | Primary (repository) | Full | [Q] |
| https://github.com/github/gh-aw/pull/22483 (`gh pr view`) | 2026-11-29 | Primary | Full JSON; inline review comments unreadable | [Q] |
| https://github.com/github/gh-aw/pull/14367 (`gh pr view`) | 2026-11-29 | Primary | Full JSON | [Q] |
| https://github.com/github/gh-aw/pull/54649 (`gh pr view`, comments and reviews) | 2026-11-29 | Primary | Comments and reviews only | [Q] |
| `gh pr list -R github/gh-aw --search "CI Doctor in:title" --state all` | 2026-11-29 | Primary | Full listing | [Q] |
| `gh api repos/github/gh-aw/issues/{14367,54649,22483}/events` | 2026-11-29 | n/a | Refused by session permissions | [N] |
| https://community.n8n.io/t/ai-agent-node-finishes-green-even-when-its-tool-failed-how-i-catch-it-now/300885 (via /raw/300885) | 2026-11-29 | Primary | Full raw text through a fetch tool; quotations as the tool returned them | [Q] |
| https://community.n8n.io/tag/self-hosted-ai/366.md | 2026-11-29 | Primary (index) | Extract | [E] |
| https://via.tt.se/pressmeddelande/4646081/from-returns-to-restaurant-bookings-klarnas-ai-assistant-finds-the-best-product-and-price-buys-it-for-you-and-you-dont-pay-until-it-arrives?publisherId=259167 | 2026-11-29 | Primary (issuer's press release) | Raw text through a fetch tool | [Q] |
| https://www.tomshardware.com/tech-industry/artificial-intelligence/claude-powered-ai-coding-agent-deletes-entire-company-database-in-9-seconds-backups-zapped-after-cursor-tool-powered-by-anthropics-claude-goes-rogue | 2026-11-29 | Secondary | Navigation only, no article text | [N] |
<!-- p1:end -->

<!-- p2:start -->
## Part 2: What they ask for and complain about

Part 2 status: truncated, not reached: items 3 to 5 (in progress).

Extends part 2 of [discovery-2026-11-22](discovery-2026-11-22.md) and the verification in part 6 above without repeating them. Pages were read through a fetch tool that returns a model-written report; a sentence in quotation marks is one the tool returned as verbatim and is graded [Q] on that basis, not checked byte for byte (a direct `curl` was not permitted in this session). Nothing was built, run or tested.

### Item 1: Phase 50's demand (approval bound to the run; re-check authority at resume)

**Temporal forum t/19610**, https://community.temporal.io/raw/19610, read 2026-11-29, full text (4,532 characters, three posts).
- Observed: three posts. `Stan` opened it on 2026-06-05; `capitaharlock` replied on 2026-09-10; `Stan` replied the same day. No organisation is named by anyone. [E]
- Observed: the opener asks for "the best architectural patterns to handle execution context validity at the moment of resume", and asks "how do you recommend ensuring that the execution step re-validates the initial authorization context?" [Q] The framing is a time-of-check to time-of-use gap after a human-approval wait, not a request for an approval feature. [E]
- Counts: 2 replies; 439 views as carried from 2026-11-15 (not re-read). Reactions not shown by /raw.

**openai/openai-agents-python #5413**, https://api.github.com/repos/openai/openai-agents-python/issues/5413 and /comments?per_page=30, read 2026-11-29, full text.
- Observed: title "Approval decision transfers across runs when call ID is reused"; open; opened 2026-10-24 by `Tardfyou`; no labels; 0 reactions; 12 comments, every one with author_association NONE, so no maintainer has answered in five weeks. [Q] for the title, [E] for the rest.
- Observed: the body says "an approval decision issued in one run can authorize a protected tool call in a different run when the same `call_id` is used with identical arguments." [Q]
- Observed: five commenters reproduced it independently (sun04222 on 0dc4cf1, pavancharak, insuffer on cd26bbb, mhatipog on 0.24.0, lucafranco1994pot-cloud on 0.26.0 and main 6afdd47, the last on 2026-11-27). Four commenters disclose AI assistance or are AI (tonydzi says it is an AI; pavancharak and lucafranco1994pot-cloud disclose assistance; mhatipog's comment was posted through the "ChatGPT Codex Connector" app). Two (sattyamjjain, LoopGlitch26) propose app-side guards; LoopGlitch26 discloses it maintains Tracekit. [E]
- Observed: insuffer reports that an object-identity check broke 302 tests, so the fix is not trivial. [E]

Inferred: the demand does NOT rest on two clean organisations. t/19610 is one individual with no organisation, 2 replies, asking a design question; #5413 is a correctness bug report in one vendor's SDK, with zero reactions, active only among reproducers (several AI-assisted), and no maintainer reply. Both concern the same mechanism (an approval must bind to the run and action it was given for, and be re-checked at execution), so they are on topic, but the strength is "low-medium, two individuals" and not "two organisations asking". The 2026-11-22 row counting "3 partial" orgs should read 2 individuals plus one closed-not-planned thread (langgraph #8102).

### Item 2: Phase 51's demand (a deadline on provider calls including their retries)

**BerriAI/litellm #49751**, https://api.github.com/repos/BerriAI/litellm/issues/49751 and /comments, read 2026-11-29, full text.
- Observed: title "[Bug]: Router retries and Retry-After sleeps ignore the caller's request timeout (x-litellm-timeout / x-stainless-timeout)"; opened 2026-11-03 by `thibault-linktree`; closed as completed 2026-11-08; label "llm translation"; 0 reactions; 2 comments, both from one contributor (author_association NONE) giving the root cause and then PR #50013. [Q] title, [E] rest.
- Observed: "On the proxy, `x-litellm-timeout` (or `timeout` in the body) only bounds each upstream attempt." [Q]
- PROVIDER call: yes. The timeout wraps the proxy's upstream provider requests and its retry loop, including Retry-After sleeps on provider 503s. [E]

**anthropics/claude-code #110211**, https://api.github.com/repos/anthropics/claude-code/issues/110211 and /comments, read 2026-11-29, full text.
- Observed: title "[BUG] PostToolBatch SDK callback timeout crashes the session with empty AbortError despite onFailure: continue"; open; opened 2026-11-15 by `Alb11747`; labels bug, has repro, platform:windows, area:hooks, area:agent-sdk; 0 reactions; 2 comments (one CONTRIBUTOR reproduced it on macOS). [Q] title, [E] rest.
- PROVIDER call: no. The body says the deadline that expires "is the hook deadline, not an API timeout" (as relayed by the fetch tool) and that `API_TIMEOUT_MS` is 3600000 throughout. [E]

**anthropics/claude-code #112366**, https://api.github.com/repos/anthropics/claude-code/issues/112366 and /comments, read 2026-11-29, full text.
- Observed: title "[BUG] macOS: timeouts count time the Mac was asleep (MCP idle timeout, hook timeout, Bash limits)"; open, Backlog; opened 2026-11-26 by `Conchylicultor`; labels bug, has repro, platform:macos, area:mcp, area:bash, area:hooks; 0 reactions; 1 comment (tonydzi, an AI). [Q] title, [E] rest.
- PROVIDER call: no. The timers are the MCP tool-call idle timeout, the hook timeout and the Bash limits. [E]

Inferred: of the three threads carried as Phase 51's demand, only litellm #49751 concerns a provider call, and it is closed as fixed by the vendor. The two claude-code threads are about hooks, MCP and Bash timers, so they support "a configured timeout is honoured" in general, not "a deadline over provider calls and their retries". Phase 51's provider-call demand rests on one organisation, one thread, zero reactions. The engineering gap found in part 6 (no deadline on one model call) stands on Karakuri's own code, not on user demand.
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

### Verification of Phases 50 to 52 (read at ee81792)

Read with `git show ee81792:PATH` and `git grep`; origin/main was
ee81792ec6c87405259b9ba912c9d384fed85d88 when read. No test was run.

**Phase 52: NARROWED.** The audit row's `Model` holds neither the requested
nor the answered model id on any shipped adapter: it holds an empty string.

Observed:
- `internal/platform/agent/factory.go:111` sets `Output.Model` to
  `modelOf(a.provider)`; `factory.go:176-181` returns `Model()` only when the
  adapter has that optional method, and `""` otherwise.
- `git grep -n 'Model() string' ee81792 -- internal/` finds the method only
  on test fakes (`internal/api/telemetry_acceptance_test.go:47`,
  `internal/feature/loop/reason_model_test.go:100`,
  `internal/platform/agent/factory_test.go:147`). `ProviderAdapter`
  (`internal/platform/llm/provider.go:47-55`) has no such method, and none of
  claude.go, claude_cli.go, gemini.go, gemini_cli.go, cursor.go, copilot.go
  defines one.
- `internal/feature/loop/reason.go:168` copies `output.Model` into the plan;
  `runner.go:86` writes `p.model` to the row
  (`internal/platform/storage/adapter.go:129-130`).
- The requested id is hard-coded and not exposed: `claude.go:50`
  (`claude-sonnet-4-6`), `gemini.go:32` (`gemini-1.5-pro`).
- No adapter's response carries the answered id: `CompletionResponse`
  (`provider.go:32-40`) has no model field; `claude.go:99-106` calls
  `llms.GenerateFromSinglePrompt`, which returns only text; the Claude CLI
  reply struct (`claude_cli.go:47-55`) reads `result` and `usage` only.

Inferred: the span's `gen_ai.request.model` attribute (`factory.go:65-73`)
and `RecordChat`'s model label are empty on the same path. Not read: whether
langchaingo's `GenerateContent` response exposes the provider's model id;
step 2 depends on it.

**Phase 51: NARROWED.** The gap is real, but the retries are in the loop,
not in `internal/platform/llm`, and there is no deadline on even one model
call, let alone one covering its retries.

Observed:
- The retries: `internal/feature/loop/reason.go:100` calls `sc.agent.Run`;
  `:106-116` waits once on `ErrProviderRateLimited` (capped at 30 s,
  `:224-236`) and calls again; `:135-150` calls a third time when the plan
  does not parse. One reason step can make three unbounded calls plus one
  wait.
- The context: the loop runs on `s.track(context.Background(), id)`
  (`internal/feature/loop/service.go:453`); `git grep` for `WithTimeout`,
  `WithDeadline` and `Timeout:` in non-test files under
  `internal/feature/loop`, `internal/feature/reconcile`,
  `internal/platform/agent`, `internal/platform/llm`, `internal/api` and
  `cmd` finds only the HTTP server's own timeouts and shutdown grace
  (`cmd/server/main.go:38-40`, `:60`).
- `factory.go` `Run` passes its context unchanged to `provider.Complete`
  (`internal/platform/agent/factory.go:80-85`); `claude.go:99` passes it to
  langchaingo; `claude_cli.go:73` and `gemini_cli.go:35` use
  `exec.CommandContext(ctx, ...)`, which ends the process only when that
  context ends.
- HTTP clients: `claude.go:49-61` gives langchaingo no client unless
  `ANTHROPIC_BASE_URL` is set, and then `WithCustomerAttribution(nil, ...)`,
  which builds `&http.Client{}` with no `Timeout` (`customer.go:57-67`).
  langchaingo v0.1.15 (`go.mod:58`), opened in the module cache: its
  `httputil.DefaultClient` is `&http.Client{Transport: DefaultTransport}`,
  with no `Timeout` (`httputil/transport.go:20-22`).

Inferred: a provider that accepts the connection and never answers holds a
loop until somebody stops it. Not opened: the googleai client behind
`gemini.go`, and `cursor.go` and `copilot.go` beyond their `AsLLM` lines.

**Phase 50: NARROWED.** Both approve paths act without observing or deciding
again, but the phase's step 2 as written would escalate the approved action a
second time. Its gap is narrower: nothing re-checks the bounds after an
approval, and nothing between the loop and the action enforces them.

Observed:
- (a) Restored path: `internal/feature/loop/runner.go:250-261` acts on
  `approved.observed, approved.plan` (`takeApproved`,
  `service.go:248-250`), deliberately, citing Phase 40 step 5 in the comment
  at `:251-255`.
- (b) In-process path: after `stepDecide` pauses (`runner.go:317-318`) the
  loop waits on `state.decisionCh` (`:333-340`); on approve it falls through
  (`:378`) to the stop check, the `refused` check (`:391-406`) and
  `stepAct` (`:415`) with the same `p`. No `stepObserve` and no
  `stepDecide` after the decision. Only "modify" decides again, through
  `applyModification` (`:352-355`).
- (c) Bounds are fixed when the run starts: `agentDef :=
  SelectAgent(...)` (`runner.go:121`) goes into `stepContext`
  (`:158`); `decide.go:92` and `act.go:281` both read
  `sc.agentDef.Authority`. A restored loop goes through the same start, so
  a restart re-reads them. Not read: whether anything can change a
  running twin's bounds between approval and act.
- (d) The gateway does not enforce `Bounds`. `Gateway.Call`
  (`internal/feature/gateway/gateway.go:268-308`) charges the capability
  quota (`:273`, `allowCapability` `:317-321`), runs the call, audits it
  (`:288`) and records cost (`:298`); `servedBy` copies `call.Bounds` into
  the `CallContract` (`:113-121`) for the pack's server. The software
  pack's server, `MCPServer.CallTool` (`domains/software/mcp_server.go:73-95`),
  never reads `call.Bounds`; `git grep` finds no reader of
  `CallContract.Bounds` outside `internal/core/domain/call.go:22`.
- (e) The software pack's act-time checks are after the fact and do not read
  the bounds: after a delegated run, `checkPushedRefs` and
  `checkPushedPaths` (`domains/software/environments.go:1032-1038`,
  `pushed_refs.go:44`, `:80`) fail the result with a `BoundsViolation` for a
  push to an undeclared branch or outside the action's path globs. The
  stream limits (`stream_limits.go:85-210`) are `ActionLimit`s, checked only
  by `AuthorityBounds.DecideActions` (`internal/core/agent/limits.go:127-142`)
  from `decide.go:135`, at decide time.
- (f) `DecideActions` is a pure function of confidence, threshold, actions,
  writes and evidence (`limits.go:127`); `stepDecide` is called with no
  approval in its inputs (`runner.go:317`). Re-running it on the approved
  plan with unchanged inputs would return the same escalation, so step 2 as
  written asks the same human again. Observing again on the restored path
  without reasoning again does not by itself contradict Phase 40 step 5, but
  re-deciding on a fresh observation changes the evidence the approval
  covered.

Inferred: the re-check that the code lacks is "may the approved actions
still run under the bounds as they are now": a refusal (`Verdict.Refuse`,
`limits.go:142`) should stop the action; an escalation the human already
answered should not ask again.
<!-- p6:end -->

<!-- p7:start -->
## Part 7: Fit, bets and ranking; what changed since the last report
<!-- p7:end -->

<!-- p8:start -->
## Part 8: Proposed phases; sources
<!-- p8:end -->
