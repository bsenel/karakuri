# Discovery 2026-11-29: weekly cycle

This report continues [discovery-2026-11-22.md](discovery-2026-11-22.md) (written 2026-11-27; seven of its eight parts were truncated) on the same pull request, #285, which no human has reviewed yet. Its first purpose is to verify the proposed Phases 50 to 52 before a human judges them.

## Progress

| Part | Scope | Status |
|------|-------|--------|
| 1 | State of earlier reports; users and jobs | complete |
| 2 | What they ask for and complain about | complete: Phase 50's demand comes from individuals, not two clean orgs; Phase 51's provider-call demand is one thread (litellm #49751) |
| 3 | Competitive teardown, first three products | truncated (action 1 of 6): three products read from release pages, as model-written extracts |
| 4 | Competitive teardown, other products; capability matrix | complete for D, E, F (action 2 of 6); truncated: Claude Code and Phoenix before 11-19, no issue thread in full, step 3 not attempted; part 3 present at 0ad5e86 |
| 5 | Technical frontier | truncated (action 3 of 6): A2A, IETF, provider capabilities, a third and fourth paper; papers read to the method only, results by extract; part 4 present at 27e27d6 |
| 6 | Governance and buying criteria; feasibility | truncated (action 4 of 6): feasibility rows for 11-22 ranks 4 to 8 and the three open questions written; governance not read (no page fetched); parts 1 to 5 all present through c5b557e, none missing |
| 7 | Fit, bets and ranking; what changed since the last report | complete (action 5 of 6): no new phase passes the bar; Phases 50 to 52 pass as narrowed; parts 3 to 6 all present at 4c18ab2 (3, 4, 5 truncated; 6 governance unread); no web page read |
| 8 | Proposed phases; sources | complete (action 6 of 6, 2026-12-06): no collision, no correction, no new phase passes; merged source index points to the per-part lists |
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

Part 2 status: complete. All five items tried; microsoft/agent-framework not swept (adk-python chosen); #21460 read for its body only.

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

**Search in another organisation's tracker:** https://api.github.com/search/issues?q=repo:langchain-ai/langchain+timeout+retries+is:issue&sort=reactions&order=desc&per_page=5, read 2026-11-29: 177 results; four of the top five are SSL, Azure configuration or validation errors (off topic). The one near hit, **langchain #3512** "Timeout Error OpenAI" (https://api.github.com/repos/langchain-ai/langchain/issues/3512, read 2026-11-29), opened 2023-04-25 by `shreyabhadwal`, 10 👍, 33 comments, closed not planned by a bot. Observed: "It just keeps retrying. How do I get around this?" [Q] PROVIDER call: yes (OpenAI read timeouts retried without end), but it asks to stop endless retries, not for one deadline over them, and it is two and a half years old. [E]

Inferred: a second organisation complained about provider retries that never stop (LangChain users, 2023), which is the same pain from the other side; the precise demand Phase 51 claims (a total deadline across a provider call and its retries) has one recent source, litellm #49751.

### Item 3: tool failure read as success; a dead trigger told apart from a quiet day

**Tool failure read as success.** Search https://api.github.com/search/issues?q=repo:langchain-ai/langgraph+%22tool%22+%22error%22+%22success%22+is:issue&sort=reactions&order=desc&per_page=5 (read 2026-11-29): 148 results, none of the top five on topic. The second organisation came from the item 4 sweep instead:
- **google/adk-python #8210**, https://api.github.com/repos/google/adk-python/issues/8210 and /comments, read 2026-11-29, full text. Title "ContainerCodeExecutor reports silent nonzero exits as successful execution" [Q]; opened 2026-11-18 by `sumedh-aerram` (NONE); label tools; 0 reactions; 3 comments. Observed: "`ContainerCodeExecutor` returns `exit_code=7` with empty stderr for a program such as `import os; os._exit(7)`." [Q] A COLLABORATOR (`surajksharma07`) reproduced it on 2.14.1 and 1.27.2 and confirmed it on v2.15.0 on 2026-11-24; the reporter's Docker test shows main returning OUTCOME_OK where PR #8212 returns OUTCOME_FAILED, and the retry counter resetting on main. [E]
- Inferred: a second organisation (Google's ADK users, maintainer-confirmed) now has the pattern n8n 300885 showed: a tool whose failure carries no error text is recorded as success. Strength is low (0 reactions), but it is confirmed by a maintainer, which n8n's was not as far as part 1 read.

**Dead trigger versus quiet day.** Search https://api.github.com/search/issues?q=repo:activepieces/activepieces+trigger+stopped+silently+is:issue (read 2026-11-29): 0 results. Broader search `"not triggering"` (https://api.github.com/search/issues?q=repo:activepieces/activepieces+trigger+is:issue+%22not+triggering%22&sort=reactions&order=desc&per_page=5, read 2026-11-29): 8 results, all 0 reactions. Nearest: **activepieces #5173** "[BUG]: Google drive - New file not triggering in all cases." (https://api.github.com/repos/activepieces/activepieces/issues/5173, read 2026-11-29), opened 2024-07-25 by `MindTheMonkey`, 0 reactions, 2 comments, closed not planned. Observed: "It just wont ever activate the trigger." [Q]
- Inferred: a trigger that does not fire recurs at Activepieces, but nobody there asks to tell it apart from a day with no events; the thread is a polling bug, not a monitoring request. Still one organisation (n8n) for the request itself.

### Item 4: sweep of google/adk-python (issues created since 2026-09-28, by reactions)

https://api.github.com/search/issues?q=repo:google/adk-python+is:issue+created:%3E%3D2026-09-28&sort=reactions&order=desc&per_page=10, read 2026-11-29. 413 issues; the most reacted has 2. Rows 6 to 10 came from the fetch tool's summary, not verbatim. [E]

| # | Title | State | Comments | Reactions |
|---|---|---|---|---|
| 7341 | google-adk[db] is missing greenlet | closed | 1 | 2 |
| 7696 | McpToolset: opt-in support for MCP server instructions | open | 2 | 2 |
| 7384 | A task-mode root agent loses its task input once it asks the user a question | open | 20 | 2 |
| 8186 | LiteLlm does not pass the ADK session to a LiteLLM proxy: every call gets its own session_id | open | 1 | 2 |
| 7997 | A tool confirmation resumes the sub-agent without its dispatcher, so the re-stamp from #6496 never runs | open | 7 | 2 |
| 7721 | Please support openai compatiblity natively for adk python | closed | 3 | 1 |
| 8199 | format_skills_as_xml escapes quotes in skill description, corrupting the prompt text | open | 1 | 1 |
| 8106 | Repeated cancellation can interrupt root cleanup and leave HTTP connections in use | open | 4 | 1 |
| 8326 | Docs: production deployment guide covering eval gates, human-in-the-loop approval, and guardrail exit handling | open | 0 | 0 |
| 8210 | ContainerCodeExecutor reports silent nonzero exits as successful execution | open | 3 | 0 |

**Top thread, #7341** (https://api.github.com/repos/google/adk-python/issues/7341 and /comments, read 2026-11-29, full text): a packaging bug (`google-adk[db]` does not pull in greenlet under SQLAlchemy 2.1); opened by `aseelmannfuzzy`, fixed on main by COLLABORATOR `GWeale` in two days. Not relevant to Karakuri. [E]

**The on-topic thread, #7997** (https://api.github.com/repos/google/adk-python/issues/7997 and /comments, read 2026-11-29, full text): opened 2026-11-05 by `iWhyDuck` (NONE); 2 👍; 7 comments. Observed: "The re-stamp depends on the dispatcher being on the path when the answer is produced." [Q] A COLLABORATOR reproduced it on 2.14.1 and 2.15.0, called the plugin workaround a stopgap and is taking the design options to another maintainer (2026-11-23). [E]
- Inferred: this is a resume-after-approval correctness bug in a third vendor's SDK (after LangGraph and OpenAI): when a human answers a tool confirmation, the run resumes on a path that skips a step it should re-run. It supports Phase 50's mechanism (approval and resume must land on the exact action and context) from Google, maintainer-confirmed, with 2 reactions. #7384 (a task loses its input after asking the user, 20 comments) is a neighbour not opened in full.

Inferred, sweep as a whole: reaction counts in this tracker are tiny (2 at most in two months), so ADK's tracker ranks nothing by strength; what it does give is recurrence of two patterns across a new organisation.

### Item 5: claude-code #21460 (subagent inheritance)

https://api.github.com/repos/anthropics/claude-code/issues/21460, read 2026-11-29, body only (comments not read). Title "[SECURITY] PreToolUse hooks not enforced on subagent tool calls, allowing security bypass" [Q]; opened 2026-01-28; closed as completed 2026-05-29 and locked as resolved; 15 👍; 16 comments; labels bug, has repro, area:tools, area:core, area:security. Observed: "Any security boundary enforced via hooks can be trivially bypassed by using the Task tool." [Q]
- Inferred: the hook half of subagent inheritance was fixed by Anthropic in May; the permission-rule half (#18950, 72 👍, open per 2026-11-22) remains. Still one organisation.

**Ranking (part 2).** Orgs are independent organisations whose users raised it. "Carried" rows were not re-read this pass. "Karakuri has it" is from part 6 where it says so; otherwise not checked in code this pass.

| Requirement | Independent orgs | Sources | Counts | Strength | New or recurring | Does Karakuri have it |
|---|---|---|---|---|---|---|
| Approval prompts safe by default and few | 1 | claude-code #97854, #103832, #102136, #98159 | 39/22/22/29 👍 | high | carried | not checked this pass |
| Subagents inherit the parent's permission rules and hooks | 1 | #18950 (carried); #21460 (read) | 72 👍; 15 👍, hooks half fixed 2026-05-29 | high, narrowing | recurring | not checked this pass |
| Approval binds to the exact run and action; resume lands on the right path (Phase 50) | 3 vendors' SDKs, but individuals, not orgs asking | agents-python #5413; adk-python #7997; t/19610; langgraph #8102 (carried) | 0 👍 and 12 comments; 2 👍 and 7; 2 replies; closed not planned | low-medium | recurring, Google new | not checked this pass |
| Tool failure with no error text is recorded as success | 2 (n8n; Google ADK) | n8n 300885 (part 1); adk-python #8210 | 0 👍, 3 comments, maintainer-confirmed | low-medium | recurring, 2nd org new | not checked this pass |
| A total deadline over a provider call and its retries (Phase 51) | 1 recent (LiteLLM users); LangChain 2023 is a neighbour | litellm #49751; langchain #3512 | 0 👍 (fixed); 10 👍, 33 comments | low | recurring | no, per part 6 (no deadline on one model call) |
| A configured hook, MCP or Bash timeout is honoured | 1 | claude-code #110211, #112366 | 0 👍; 2 and 1 comments | low | recurring | out of scope (not provider calls) |
| A trigger that stops firing is told apart from a quiet day | 1 for the request (n8n); Activepieces has silent trigger bugs only | n8n 300885; activepieces #5173 | 0 👍, closed not planned | low | recurring | not checked this pass |
| Resume and interrupt correct | 2 | langgraph #9706, #9491, #9480, #9277; agents-python #5413 | 3 to 4 comments each | medium | carried | not checked this pass |
| Spending cap that holds | 1 | claude-code #112086, #110655 | 2 comments each | low-medium | carried | not checked this pass |
| Sandbox setup that works on Windows | 1 | codex #51601, #51634 | 31 and 16 👍 | medium | carried | out of scope |

**Still thin (part 2).**
- Phase 50 rests on individuals, not organisations, and no thread has more than 2 reactions; next: adk-python #7384 in full and the temporalio SDK trackers.
- Phase 51's provider-call demand has one recent thread, closed as fixed; next: openai-python and anthropic-sdk-python issues on `max_retries` with timeouts.
- Dead trigger versus quiet day: still one organisation asking; next: Zapier community or Make community "zap stopped running" threads.
- #21460's comments not read; #18950's state not re-read this pass.
- No code check this pass of whether Karakuri records a tool's nonzero exit as failure or binds approval to the run; part 6 should carry it.

**Earlier thin spots in this area.** Cycles counted with this one included.
- Re-validate authority after a wait (2026-11-15): partly filled; a Google thread (#7997) joins, all individuals, low reactions. Open 3 cycles.
- Subagent inheritance #21460 (2026-11-15): filled for #21460 (hooks half fixed); #18950 still open. Open 3 cycles.
- Durable state across a cancelled run, second organisation (2026-11-15): still thin, not searched; adk-python #8106 (repeated cancellation) is a candidate. Open 3 cycles.
- "Nobody can read all these outputs" (2026-11-15): still thin, not searched. Open 3 cycles.
- Tracker sweep (2026-11-15): partly filled; adk-python swept this pass; microsoft/agent-framework and others not swept. Open 3 cycles.
- opencode undo #5474, crewAI #6043 comments, two unverified figures: still thin, not attempted. Open 3 cycles.
- Per-run money budget asked by users (2026-11-22): still thin, codex #62694 unread. Open 2 cycles.

**Sources (part 2).** All read 2026-11-29 through a fetch tool.

| URL | Date | Primary or secondary | Full text or extract | Grade |
|---|---|---|---|---|
| https://community.temporal.io/raw/19610 | 2026-11-29 | primary | full text | [Q] |
| https://api.github.com/repos/openai/openai-agents-python/issues/5413 (+ /comments) | 2026-11-29 | primary | full text | [Q] |
| https://api.github.com/repos/BerriAI/litellm/issues/49751 (+ /comments) | 2026-11-29 | primary | full text | [Q] |
| https://api.github.com/repos/anthropics/claude-code/issues/110211 (+ /comments) | 2026-11-29 | primary | full text | [Q] |
| https://api.github.com/repos/anthropics/claude-code/issues/112366 (+ /comments) | 2026-11-29 | primary | full text | [Q] |
| https://api.github.com/search/issues?q=repo:langchain-ai/langchain+timeout+retries+is:issue&sort=reactions&order=desc&per_page=5 | 2026-11-29 | primary | listing | [E] |
| https://api.github.com/repos/langchain-ai/langchain/issues/3512 | 2026-11-29 | primary | body only | [Q] |
| https://api.github.com/search/issues?q=repo:langchain-ai/langgraph+%22tool%22+%22error%22+%22success%22+is:issue&sort=reactions&order=desc&per_page=5 | 2026-11-29 | primary | listing, nothing on topic | [E] |
| https://api.github.com/search/issues?q=repo:activepieces/activepieces+trigger+stopped+silently+is:issue | 2026-11-29 | primary | 0 results | [E] |
| https://api.github.com/search/issues?q=repo:activepieces/activepieces+trigger+is:issue+%22not+triggering%22&sort=reactions&order=desc&per_page=5 | 2026-11-29 | primary | listing | [E] |
| https://api.github.com/repos/activepieces/activepieces/issues/5173 | 2026-11-29 | primary | body only | [Q] |
| https://api.github.com/search/issues?q=repo:google/adk-python+is:issue+created:%3E%3D2026-09-28&sort=reactions&order=desc&per_page=10 | 2026-11-29 | primary | listing, rows 6 to 10 from extract | [E] |
| https://api.github.com/repos/google/adk-python/issues/7341 (+ /comments) | 2026-11-29 | primary | full text | [E] |
| https://api.github.com/repos/google/adk-python/issues/7997 (+ /comments) | 2026-11-29 | primary | full text | [Q] |
| https://api.github.com/repos/google/adk-python/issues/8210 (+ /comments) | 2026-11-29 | primary | full text | [Q] |
| https://api.github.com/repos/anthropics/claude-code/issues/21460 | 2026-11-29 | primary | body only | [Q] |
<!-- p2:end -->

<!-- p3:start -->
## Part 3: Competitive teardown, first three products

Karakuri's side (README.md and the roadmap phase list, read 2026-12-06): an observe, reason, decide, act, verify, learn loop; checkpoints that escalate to a human; authority bounds; cross-run memory; standing objectives through reconcile; a durable-execution phase (11); MCP (28, 33); audit and cost attribution (18, 19). Phases 50 to 52 (re-check an approved action at run time, one deadline per model call, the model recorded in the audit row) are proposed, not built.

Grades as in Method. All three fetches below are model-written extracts by a web-fetch subagent, not verbatim page text, unless a line says "verbatim". Nothing was tested.

### (a) OpenAI Codex and OpenAI Agents SDK

**Shipped in the window.** Observed (extract): the Codex release list holds only tags from 2026-12-04 to 2026-12-06 in what was read: rust-v0.174.0 (2026-12-04, marked Latest) and about 20 `0.176.0-alpha.N` tags with no notes. The one sentence read from v0.174.0 notes was "`codex exec` honors configured approvals for new chats" (verbatim fragment; notes cut at "Read more"). Codex releases before 2026-12-04 were NOT read: the May to October thin spot stays open.

Agents SDK (openai-agents-python), 2026-08-15 to 2026-12-04, read as extract; entries marked (verbatim) are exact:
- v0.21.0 (2026-08-15) "resume recursive agent tool approvals" (changelog line, summary); v0.21.1 (08-16) "honor exact call approval decisions" (summary).
- v0.22.0 (08-19): redacts function-tool output rejected by output guardrails from replayable and persisted state (summary).
- v0.22.1 (09-08) "preserve serialized approval resume ownership"; v0.22.3 (09-17) "align conditional approvals with validated tool arguments" (summary).
- v0.23.0 (2026-10-01/02) "**sandbox:** add opt-in Docker removal protection" (verbatim).
- v0.24.0 (10-15) "Deferred approval history, completed tool outputs, aliases, and compaction state survive supported recovery paths." (verbatim).
- v0.24.0-alpha.6 to .8 (11-03 to 11-16): resume pending requests from checkpoints; managed function approvals and pending MCP requests stay outside the same-backend restore path (summary).
- v0.26.0 (11-24) "require application approval for local images in codex_tool" (verbatim); v0.26.1 (11-30) "preserving explicit rejections of other calls to the same function" (verbatim); v0.26.2 (12-01) "preserve per-call decisions when changing tool approval defaults" (verbatim).
- v1.0.0-alpha.1 to .4 (11-20 to 12-04): a native approval prompt ends the model call (alpha.1, summary); recovery cannot restart terminated commands (alpha.2, summary); "resume saved checkpoints on another worker" (alpha.3, verbatim fragment); "Store session checkpoints in Redis, filter conversation snapshots before storage, and trace streams with OpenTelemetry." (alpha.4, verbatim).
- Releases 2026-06-06 to 08-14 were NOT read.

**Does that Karakuri does not.** Observed: a per-call approval decision that survives a change of defaults (v0.26.2) and an explicit rejection that is kept for later calls to the same function (v0.26.1); checkpoints resumable on a different worker with a Redis store (alpha.3, alpha.4); a snapshot filter before storage. Inferred: the SDK's approval work (exact decision per call, ownership at resume, validated arguments) is the same ground as the proposed Phase 50; it is evidence that approval-at-resume is a live defect class in a comparable product, not a measurement of demand.

**Does that it does not (Inferred, from absence in what was read).** No sign in the extract of authority bounds written into the request, provenance on observations, standing objectives, or cross-run memory.

**Complaints.** Observed (extract, counts as the page showed them; whether they are thumbs-up only or all reactions is unconfirmed; the page's order did not follow its numbers): openai/codex #14593 "Burning tokens very fast", 630; #59060 "Told to reboot a server, it destroyed systemd, destroyed containers, ran random scripts, cost me $10,000+", 440; #11023 "Codex desktop app for Linux", 207. All three show closed. Duplicate counts were not shown. The two threads were NOT read in full (truncated: bodies and replies). Inferred: #59060 is an authority-and-blast-radius complaint and #14593 a cost-ceiling one; Karakuri has phases for both (14, 23), so neither is a gap, but #59060 is the sort of story a buyer cites.

### (b) LangGraph with LangSmith

Extract (model-written, one changelog bullet per row; years inferred as 2026). LangGraph pages 1 and 2 cover 2026-11-03 to 12-01 only.

**Shipped.** Observed (bullets quoted as the extract gave them): langgraph 1.2.20 (11-05) "feat(langgraph): add a strict resume mode that refuses stale interrupt answers"; langgraph-sdk 0.4.14 (11-06) "feat(sdk-py): add strict_resume to runs.create, stream and wait"; langgraph 1.2.21 (11-12) "docs(langgraph): say each interrupt() call has its own id in UnknownInterruptError"; langgraph 1.2.22 (11-14) a perf fix on pending writes; 1.2.23 (11-19) "fix(langgraph,prebuilt): give Send-dispatched tool calls the same state as an edge"; 1.2.25 (12-01) live tool-event streaming.

**Does that Karakuri does not.** Observed: a resume mode that refuses a stale answer to an interrupt (1.2.20). Inferred: this is the same defect class as the proposed Phase 50 (an answer applied to something that has changed); a second vendor shipping it within weeks of the Agents SDK's per-call approval fixes is a pattern, not a measurement of demand.

**Does that it does not.** Inferred only; nothing read about authority bounds, provenance or standing objectives.

**Complaints.** Top issues by the page, counts probably comments and NOT reactions (the page showed no reaction counts): #740 InvalidUpdateError, 35; #5023 config.configurable to context, feedback wanted, 14; #5891 msgpack not serializable: Send, 7. All closed; none read in full. Duplicate counts not shown. Not usable as demand evidence.

truncated: LangGraph April to June 2026 and 2026-08-01 to 11-02 releases; the LangSmith changelog (not fetched); two issue threads in full.

### (c) Temporal as durable execution for agents

Extract (model-written). Page 1 of releases read, 2026-07-08 to 11-02.

**Shipped.** v1.32.0 (2026-09-11), notes cut at "Read more": Standalone Nexus Operations "provides durable retries, timeouts, cancellation, result retrieval, and Visibility" (pre-release), and "Operator APIs can pause or resume an Activity, reset its attempt state with optional heartbeat cleanup or option restoration". Patch and security releases: v1.30.7 and v1.31.3 (09-18); v1.32.1, v1.31.4, v1.30.8 (10-08 to 10-12); v1.32.2, v1.31.5, v1.30.9 (11-02); none with notes in the extract.

**Does that Karakuri does not.** Observed: operator-level pause and resume of a single activity; retries and timeouts owned by the platform. Inferred: Phase 51 (one deadline per model call, retries included) is a thing a general durable-execution engine already gives at the activity level; Karakuri's Phase 11 durability is not compared here.

**Does that it does not.** Inferred: Temporal has no notion of authority, approval or provenance for agents in what was read.

**Complaints.** Not read: no issue page was fetched. truncated: Temporal issues sorted by reactions, two threads in full.

### Thin spots and sources (part 3)

Thin: Codex before 2026-12-04; Agents SDK 2026-06-06 to 08-14; the Codex and Agents SDK issue threads (none read in full); (b) and (c) entirely; every Agents SDK entry marked summary is a paraphrase.

| URL | Read | Kind | Form |
|-----|------|------|------|
| https://github.com/openai/codex/releases (pages 1, 2) | 2026-12-06 | primary | extract, model-written |
| https://github.com/openai/openai-agents-python/releases (pages 1, 2) | 2026-12-06 | primary | extract, model-written, truncated |
| https://github.com/openai/codex/issues?q=is%3Aissue+sort%3Areactions-%2B1-desc | 2026-12-06 | primary | extract, model-written |
| https://github.com/langchain-ai/langgraph/releases | 2026-12-06 | primary | extract, model-written, truncated (section b) |
| https://github.com/temporalio/temporal/releases | 2026-12-06 | primary | extract, model-written, page 1 (section c) |
<!-- p3:end -->

<!-- p4:start -->
## Part 4: Competitive teardown, other products, and capability matrix

Part 4 status: written for D, E and F; truncated: see thin spots. Part 3 was present when part 4 started (commit 0ad5e86; its LangGraph and Temporal rows are extracts and truncated). Nothing was built, run or tested. The three product pages were read through a web-fetch subagent that returns model-written reports; quotes marked V are verbatim page text as the subagent reported them (not re-checked), P is paraphrase, S is from a model summary of the page. Observed means read on the page; Inferred means my reasoning.

### Capability matrix (2026-12-06)

Legend: **O** observed (code or page read); **V** claimed by the vendor in release notes or a changelog; **?** unknown; **no** observed absent. "p3" is this report's part 3; "11-22 p7" is the matrix in docs/research/discovery-2026-11-22.md part 7. Claude Code, incident.io and Phoenix cells were updated this pass from the pages in D, E, F.

| Capability | Karakuri | Codex / Agents SDK | LangGraph | Temporal | Claude Code | incident.io | Arize Phoenix |
|---|---|---|---|---|---|---|---|
| Standing objectives on a cadence | O: reconciler, AGENTS.md rule 8 (11-22 p7) | ? (p3 a) | ? (p3 b) | ? (p3 c) | V: `/loop` and session-only scheduled tasks; a recurring prompt (v2.1.337 fix, D) | V: the agent "as a step in any workflow" (E 1); not a standing objective | no (11-22 p4 F) |
| Human checkpoints with earned autonomy | O: checkpoints, `AutonomyRung` in the audit row (11-22 p7) | V: per-call approval, ownership at resume (p3 a, summaries); earned ? | V: strict resume refuses stale answers (p3 b, extract) | no, left to the application (p3 c) | V: permission prompts, auto mode asks when its safety check cannot run (D, P); earned ? | V: "approve any change before it runs" (E 2); earned ? | no |
| Audit log and evidence export | O: `internal/feature/audit/export.go:34-98` (11-22 p7) | ? | ? | V: principal attribution (11-22 p3) | no audit-log bullet in the entries read (D) | ? | V: traces and annotations; no regulatory export read |
| Durable execution and resume | O; Phase 50 narrowed (part 6) | V: resume on another worker, Redis checkpoints (p3 a) | V: strict resume (p3 b) | V: durable retries, activity pause (p3 c) | V: resume fixes in 2.1.334 to 2.1.337, incl. a finished tool call re-running on a repeated permission answer (D) | ? | V: persistent agent sessions (11-22 p4 F) |
| MCP client and server | O: both (11-22 p7) | ? | ? | ? | V: client, `claude mcp add --web`, skills from MCP servers (D) | V: hosted MCP server GA, plugin (E 7 to 10, 4) | V: remote MCP (11-22 p4 F) |
| GenAI telemetry | O: `gen_ai.*`; Phase 52: model id empty on the audit row (part 6) | V: OTel stream traces (p3 a) | V: `trace_policy` (11-22 p3 B) | ? | V: OTel metrics, `assistant_response` event (D, S) | ? | V: DECISION spans now costed (v22.0.0, F) |
| SRE remediation | no: no incident package | ? | ? | ? | ? | V: Investigations GA, agent in workflows, change approval (E) | no |
| Domain packs and self-improving streams | O: packs, standing streams | ? | ? | ? | V: plugins / mods; no self-improvement read | V: customer skills and tools plugged in (E 2, 3) | V: skills for evals and Harbor tasks (F, P) |
| Cost per decision span (new row) | partial: budget for objective runs (11-22 p7) | ? | ? | ? | ? | ? | V: "cost-tracking: calculate costs for DECISION spans" (F) |
| Response to a sub-agent waiting on a human, from a remote surface (new row) | no remote approval surface read | ? | ? | ? | V: "answering an in-process agent teammate's permission prompt from Remote Control" (D) | ? | ? |

### D. Claude Code

Read 2026-12-06, https://github.com/anthropics/claude-code/releases, primary, first ~40,000 characters verbatim then a model summary (S). The CHANGELOG.md fetch returned only page chrome. Dates show day and month; the year is inferred from the footer.

**Shipped (window 2026-06-06 to 12-06; only 11-19 to 12-04 reached).** Observed (V): v2.1.337 (04 Dec) "Fixed `/loop` and other session-only scheduled tasks running twice after forking a session that is still open"; v2.1.336 (03 Dec) "Fixed a finished tool call running again when its permission answer was repeated in a session whose transcript is over 5 MB" and "Added answering an in-process agent teammate's permission prompt from Remote Control"; v2.1.335 (03 Dec) "Added an `Interrupt` hook event that fires when a turn is interrupted" and "Added `claude mcp add --web` to add a remote MCP server as a claude.ai connector from your terminal, on paid plans". (S) 2.1.334 (01 Dec) OTLP exports sent an expired token; 2.1.333 (30 Nov) `claude_code.plugin_event` OTel records; 2.1.332 (25 Nov) `PreSkillShellCommand` hook, skills from MCP servers (beta); 2.1.331 (23 Nov) auto mode refused a call to stop a `/loop`.

**Does that Karakuri does not.** Observed: a remote surface for answering a teammate's permission prompt; hook events (`Interrupt`, `PreSkillShellCommand`). Inferred: the 12-03 fix for a finished tool call that re-ran when its permission answer was repeated is the same defect class as Phase 50 (an answer applied after the world moved); a third vendor.

**Does that it does not.** Inferred from absence: nothing read ties approval to the provenance of the evidence, to authority bounds in the request, or to a declared standing objective. No audit-log bullet read.

**Complaints.** Not read: no issue thread opened this pass (truncated: two threads in full). The 2026-11-29 part 2 carried #97854, #103832, #102136 and #98159 for approval prompts.

### E. incident.io AI SRE

Read 2026-12-06, https://incident.io/changelog, primary, full page in two chunks (second through a model, so exact wording likely not guaranteed). **The page shows no dates.** Newest-first order is an inference.

**Shipped.** No entry can be placed in 2026-06 to 12-06. Observed (V, undated): "Run the incident.io agent in your workflows" / "You can now add the incident.io agent as a step in any workflow."; "Plug your skills and tools into the agent" / "Connect your own systems, teach the agent how your team works, and approve any change before it runs."; "Investigations now available, powered by Nexus" / "Investigations is now generally available."; "Investigations are 2x faster"; "MCP Server" / "We've just released our hosted MCP Server in Public Beta."; "The incident.io plugin: our skills, in your agent" / "Install our plugin into whatever coding harness you use."

**Does that Karakuri does not.** Observed: an investigation that starts when an incident is declared ("The moment an incident is declared, it works out what broke and why", V); a hosted MCP server GA. **Does that it does not.** Inferred only: nothing read about provenance-based escalation, bounds, or self-hosting. **Complaints.** Not read [N].

### F. Arize Phoenix

Read 2026-12-06, https://github.com/Arize-ai/phoenix/releases, primary, model-written report. Only page 1 of 93 (2026-11-19 to 11-26) was reached; the window 06-06 to 11-18 was not (the 11-22 report read the release notes page for those months).

**Shipped.** v22.1.0 (2026-11-26) "api: add GET /spans/{span_identifier} endpoint to fetch a single span" and "cli: add px setup doctor to diagnose connection problems" (V); v22.0.0 (11-20) "cost-tracking: calculate costs for DECISION spans" (V); client 8.0.3 (11-23) acceptance criteria report `eligibleRunCount` (V).

**Does that Karakuri does not.** Observed: cost on DECISION spans. Inferred: Karakuri's budget (11-22 p7) is per objective run, not per decision. **Does that it does not.** Inferred: Phoenix records decisions; Karakuri gates them (11-22 p4 F). **Complaints.** Issues sorted by reactions, page 1: five items, all closed, oldest 2024 (#3289 "Feature request: add authentication", closed 2024-10-25; the number shown per row is unlabeled and may be comments). Not usable as current demand; none read in full.

### Thin spots and sources (part 4)

- truncated: Claude Code 2026-06-06 to 11-18 (page 1 only), with no year on the page; incident.io has no dates at all; Phoenix 06-06 to 11-18; no issue thread read in full for any of D, E, F (no thread opened; time).
- truncated: step 3 (PagerDuty agents, Resolve.ai or an agent governance platform) not attempted. Listed as thin.
- Step 1's skeleton was first blocked by a permission prompt on a compound shell command, so the skeleton and products land in one commit.
- Matrix cells for Codex, LangGraph and Temporal are carried from part 3 and 11-22 p7, not re-read.

| URL | Read | Kind | Form |
|-----|------|------|------|
| https://github.com/anthropics/claude-code/releases | 2026-12-06 | primary | first ~40,000 chars verbatim, rest model summary |
| https://github.com/anthropics/claude-code/blob/main/CHANGELOG.md | 2026-12-06 | primary | [N] page chrome only |
| https://incident.io/changelog | 2026-12-06 | primary | full, undated, second chunk model-processed |
| https://github.com/Arize-ai/phoenix/releases | 2026-12-06 | primary | page 1 of 93, model-written report |
| https://github.com/Arize-ai/phoenix/issues?q=is%3Aissue+sort%3Areactions-%2B1-desc | 2026-12-06 | primary | page 1, model-written, counts unlabeled |
<!-- p4:end -->

<!-- p5:start -->
## Part 5: Technical frontier

Part 5 status: truncated: A2A and the IETF agent-identity drafts not re-checked; provider capabilities (subsection 4) not searched; no third or fourth paper beyond the two below. Parts 1 to 4 are present in the last eight commits (part 4 at 27e27d6). Every page came through a fetch tool: text marked verbatim was returned as page text, anything else is an extract [E]. Date read for every source: 2026-12-06. Nothing was built, run or tested. This extends part 5 of discovery-2026-11-22 (A1 to A5, B1, B2, C1 to C3), which is not repeated. That report did not name its papers 3 and 4; the two read here are the repeated-run reliability papers its "Still thin" line asked for.

### 1. Thin spots

**1a. "Beyond pass@1: A Reliability Science Framework for Long-Horizon LLM Agents"** (arXiv 2603.29231v1, 2026-03-31, https://arxiv.org/html/2603.29231v1). Read verbatim: abstract and sections 1 to 3.6 (method). Results and limits (sections 4 to 8) came as an extract [E]; verbatim text ended near 40,000 of 106,000 characters. Maturity: preprint, three authors, open-weight models only.
- Method (verbatim): 396 tasks, four duration buckets, three domains; 10 open-source models; two scaffolds (ReAct, memory-augmented); k=3 repeats; 23,392 episodes. Metrics: a reliability decay curve (pass^k by duration), a variance amplification factor, a graded deviation score, and a meltdown onset metric (tool-call entropy in a sliding window).
- Results (abstract, verbatim): the software-engineering graded score falls 0.90 to 0.44 with duration; the variance factor is at least 2.37 for frontier models; meltdown rates reach 19% for frontier models; memory scaffolds are negative or neutral for all 10 models. Extract only, not relied on: the mean pass@1 drop (the extract gives 52.1% and 52.0%), and the limits: duration is a human estimate, meltdown thresholds are auto-calibrated with no precision or recall, no significance test.
- Inferred from verbatim Definition 4: the variance factor is variance across tasks, not across repeated runs.
- What it would let Karakuri do that nobody does well: draw a reliability-by-duration curve from its own loop transcripts, and treat a meltdown (repeating or incoherent tool calls) as an early stop signal. Not a FRONTIER BET: one preprint, unvalidated thresholds.

**1b. "The Long-Horizon Task Mirage? Diagnosing Where and Why Agentic Systems Break"** (arXiv 2604.11978v1, 2026-04-13, https://arxiv.org/html/2604.11978). Read verbatim: abstract, sections 1, 2, 3.1 and the start of 3.2. The rest came as an extract [E]; about 33,000 characters at the end were not read. Maturity: preprint, ten authors.
- Method (verbatim): horizon extended by depth (insert needed subtasks) or breadth (combine independent tasks); a seven-category failure taxonomy; an LLM judge. 3,100+ trajectories, four domains; judge agreement kappa 0.61 between annotators, 0.84 human to judge (abstract). Extract only: two models, three runs per setting, judge checked on 40 trajectories.
- Results: verbatim intro: planning and memory failures become dominant as horizon grows. Extract only, not relied on: 72.5% of failed traces process-level, 27.5% design-level; embodied success falling from 0.93 to 0.07 over four horizons. The extract's model list disagrees with the abstract.
- What it would let Karakuri do: tag each failed run with a failure category and show which category rises with run length, so an "act or ask" threshold (11-22 B1) can be set per category. Not a FRONTIER BET: two models, a judge checked on 40 traces.
- Inferred across 1a and 1b: both preprints say failure grows with horizon and that memory does not help. Karakuri's memory feature should be measured against a no-memory run before it is trusted on long objectives.

**1c. OpenTelemetry error recording** (https://opentelemetry.io/docs/specs/semconv/general/recording-errors/, primary, status Development, paraphrase [E]). Span status stays Unset when an operation ends without error. On error, status SHOULD be Error and `error.type` SHOULD be set. Errors that were retried or handled, where the operation then completes, SHOULD NOT be recorded on the span or metrics. Exceptions are recorded once, as a log record. The GenAI spans page (https://opentelemetry.io/docs/specs/semconv/gen-ai/gen-ai-spans/) is now a "Moved" notice pointing to github.com/open-telemetry/semantic-conventions-genai; that repository was not fetched, so whether `invoke_agent` and `execute_tool` are Development or Stable is still not read. What it would let Karakuri do: Phase 29's spans follow one rule, Unset on success and a retried provider call not marked as an error, so a dashboard does not show a green run as red. Not checked in code: whether Karakuri marks retried calls as errors.

**1d. Google Agent Development Kit** (https://github.com/google/adk-python/releases, primary, first 40,000 characters verbatim and the rest extract [E]; docs at https://adk.dev/, reached by 301 from google.github.io/adk-docs, primary, extract [E]). ADK is an open-source framework (Python, TypeScript, Go, Java, Kotlin) with graph workflows, multi-agent orchestration, MCP and OpenAPI tools, sessions, memory, A2A, evaluation and a CLI. Latest releases (verbatim headers): v2.16.0 (2026-12-03), v2.15.1 (2026-11-24), v2.15.0 (2026-11-19). Extract only: v2.14.0 (2026-11-04) made its A2A integration stable; v2.15.0 added pass@k and pass^k in `multi_run_config` and per-argument partial credit for tool calls; v2.16.0 bounds the in-memory A2A task store and scopes tasks to their creator; v2.12.0 added `require_confirmation` before workflow nodes. Maturity: shipped by one vendor, widely used. What it would let Karakuri do: ADK ships repeated-run evaluation, so Phase 30's evaluation should report pass^k, not a single pass, to be level with it. Scoring repeated runs of a standing objective across days is not shipped by anyone this pass found.

### 2. Protocols and standards (since 2026-11-27)

- MCP: nothing new. The draft changelog (https://modelcontextprotocol.io/specification/draft/changelog, primary, extract [E], undated) holds the same two entries as 11-22 A1. No revision after 2026-07-28 found; the spec repository and SEP list were not read.
- A2A: truncated, release page not re-read. ADK's A2A integration is stable (1d, extract): the first implementer evidence in three cycles, from one vendor.
- OpenTelemetry GenAI: see 1c; releases after v0.1.0 not re-read: truncated.
- Agent identity (IETF): truncated, not re-checked since 11-22 A4.

### 3. Research

The two papers (1a, 1b) are the research read; both date from March and April 2026, not from 2026-09 onward. A topic search returned no paper from 2026-09 to 2026-12; that is not evidence that none exist. Truncated: the Anthropic, OpenAI and DeepMind publication pages, and any memory, multi-agent or oversight paper.

### 4. Model and provider capabilities

Truncated: not searched. 11-22 C1 to C3 stand.

### Candidate frontier bets (part 5)

None of the open bets from 11-22 changed. One addition:
- Report pass^k by run length for standing objectives. Sources: arXiv 2603.29231 (verbatim method) and ADK v2.15.0 (extract). Proved wrong if reliability by duration on Karakuri's own transcripts shows no decay, or if the meltdown signal does not precede failure on them. Weak: the method is verbatim but the results are an extract, so it is not yet marked a FRONTIER BET.

### Still thin (part 5)

- Both papers' results came as an extract; the judge, thresholds and per-domain tables are unverified.
- The OTel GenAI repository pages, A2A, the IETF drafts and the lab pages were not read.
- Subsection 4 was not searched.
- Not checked in code: whether retried provider calls are recorded as errors on Karakuri's spans.

### Sources (part 5)

| Source | Read | Primary or secondary | Full text or extract |
|---|---|---|---|
| https://arxiv.org/html/2603.29231v1 | 2026-12-06 | primary | verbatim to section 3.6, extract after |
| https://arxiv.org/html/2604.11978 | 2026-12-06 | primary | verbatim to start of 3.2, extract after |
| https://opentelemetry.io/docs/specs/semconv/general/recording-errors/ | 2026-12-06 | primary | extract (paraphrase) |
| https://opentelemetry.io/docs/specs/semconv/gen-ai/gen-ai-spans/ | 2026-12-06 | primary | "Moved" notice only |
| https://github.com/google/adk-python/releases | 2026-12-06 | primary | 40,000 characters verbatim, rest extract |
| https://adk.dev/ | 2026-12-06 | primary | extract |
| https://modelcontextprotocol.io/specification/draft/changelog | 2026-12-06 | primary | extract, undated |
| semantic-conventions-genai repository; A2A releases; IETF datatracker; lab pages | not read | n/a | n/a |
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
### Feasibility (11-22 part 7 ranks 4 to 9), read at the branch tip, 2026-12-06

Read by opening the files named; nothing was built or run. Rank 9 (rewind) is
not assessed: `grep -rni 'rewind\|revert' internal --include=*.go` finds only a
comment at `conformance/suite.go:323` and one at `feature/reconcile/sense.go:110`,
so nothing exists; no first slice was designed (truncated).

| Rank | What exists | Missing | First slice | Not verified |
|------|-------------|---------|-------------|--------------|
| 4 Resume and interrupt | `Resume` refuses a stopped loop (`internal/feature/loop/service.go:460`), validates the choice against the checkpoint's options (`:568-579`), refuses when the loop is not waiting (`:581-587`); `ResumeStoredLoops` replays stored loops (`:716`) | A resume that carries no decision is not refused by name; whether state survives the checkpoint was not traced | Test that a bare `Resume` with an empty choice is rejected by `corecheckpoint.ValidateChoice` | `ValidateChoice` body not opened; no test run |
| 5 Delegation record like a transaction token | `AuthorityBounds.CanDelegate` (`internal/core/agent/agent.go:43`), cleared at `internal/feature/reconcile/authority.go:45,77` | No signed or attenuable record of a delegation | Write the delegation (who, bounds, parent run) into the audit row; no token format | Whether any code names a delegate was not traced |
| 6 Revocation cascades | Stopping an objective cancels its pass (`internal/feature/reconcile/service.go:161,422`; `stopall.go:28,125`) | Whether a delegate holds a credential; none found | None until a delegate holds a credential | Absence of delegate credentials not proved |
| 7 CIMD for MCP | Client takes static `Headers` such as a bearer (`internal/platform/tools/mcp/client.go:45-48`) | No OAuth code in `internal/platform/tools/mcp/` (grep for oauth and client_id found nothing) | None before an MCP server asks for OAuth | The MCP spec text was not read |
| 8 Pin OTel GenAI version | Attribute keys (`internal/core/telemetry/genai.go:7-12`) | No version constant or schema URL found by grep for SchemaURL and semconv | One constant plus a test that names the version | Which version the keys match was not checked |

Also named by parts 2 to 5 and not assessed: pass^k by run length (part 5), tool
failure read as success and a dead trigger (part 2 item 3). Truncated.

### Open questions on Phases 50 to 52

(a) Does langchaingo expose the model id the provider answered with? **Not
verified.** go.mod pins `github.com/tmc/langchaingo v0.1.15` (line 58). The
module cache is outside the worktree and this session could not list it, so
the llms package source was not read. Phase 52 stays NARROWED as written.

(b) Do model-call deadlines hold? **Partly.** The CLI adapters run through
`internal/platform/tools/cliagent/subprocess.go`, where `in.TimeoutSeconds > 0`
wraps the context in `context.WithTimeout` (`:59-69`). For the provider path in
`internal/platform/llm/` a grep for `Timeout` finds nothing, and
`google/generative-ai-go v0.15.1` is an indirect dependency (go.mod:114).
Whether that client cancels its retries on the caller's context was not read.
Phase 51 keeps its scope.

(c) Can a running twin's bounds change between approval and act? **Not
verified** by a further reading; the verification above (no re-check at restore)
stands. No correction to Phase 50.

### Governance and buying criteria

**Truncated: not read.** No page was fetched in this action. EU AI Act Article
113 and any amendment, Colorado SB 24-205, NIST AI RMF, UK public-sector AI
procurement guidance and a published AI-vendor questionnaire are all unread, so
no requirement is mapped to a file and no source is recorded. Karakuri's
evidence surfaces (audit log, checkpoints, authority bounds, telemetry) were not
opened for this purpose.
<!-- p6:end -->

<!-- p7:start -->
## Part 7: Fit, bets and ranking; what changed since the last report

Part 7 status: complete (see the end). This part reasons over parts 1 to 6 and [discovery-2026-11-22.md](discovery-2026-11-22.md) part 7; no web page was read, nothing was built or run. Parts 3 to 5 are truncated and part 6 has no governance reading, so the ranking covers what exists. "Observed" means a source or file named in an earlier part; "Inferred" is this part's conclusion.

### 1. Fit

Part 1 added no segment; the lines below are Inferred from the capability matrix in 11-22 part 7 A, parts 3 to 6 here, and part 1's segment table.

- (a) Team that ran an agent in an incident or on call. Strong (Inferred): alert and chat text is third-party text, and Karakuri marks it (`internal/core/environment/environment.go:55-59`, cited in 11-22). Weak (Observed, 11-22 matrix): no incident path and no paging integration. Would NOT want it: incident.io already sells approval before a change inside the incident tool (part 4 E); Karakuri would be a second place to approve. Still no first-hand account from a responder (eight cycles, part 1).
- (b) People who review and merge agent PRs. Strong (Inferred): checkpoints refuse a stale answer (`internal/feature/checkpoint/service.go:195-197`) and delivery uses worktrees. Weak: part 1 observed that in gh-aw the agent's review lands after the merge; Karakuri is not where that PR lives. Would NOT want it: GitHub-native agents sit where the PR already is. Mostly irrelevant until a source says what these maintainers need from a second system.
- (c) Self-hosters of agent platforms. Strong (Inferred): one server process (ADR 001), several exporters, a budget per objective run. Weak: no poster in n8n 300885 states they self-host (part 1), and Karakuri is pre-alpha (Phase 47 gate). Would NOT want it: Temporal and LangGraph give a durable base they trust (part 3 B, C); the demand they voiced (tool failure read as success, a dead trigger read as zero) is not checked in Karakuri's code (part 2).
- (d) Regulated organisation whose agent acts on its own authority. Strong (Inferred): audit row with model, rung and approver, evidence export (`internal/feature/audit/export.go:34-98`, from 11-22). Weak: governance was not read this cycle (part 6), so no requirement is mapped to a file. Would NOT want it: the only example found (Klarna, part 1) is marketing, not an engineering account; nothing here shows a buyer asking for these controls.
- Product teams and enterprises: not attempted (six cycles); no fit is claimed.

### 2. Bets and ranking

Bar for a roadmap phase (Observed, from the task): a primary source behind the candidate AND a feasibility row in part 6. A source in an earlier report counts when cited. Part 6 rows: Phases 50, 51, 52 (verification, all NARROWED) and 11-22 ranks 4 to 8. Observed: no row for rank 9, pass^k, tool failure read as success, or a dead trigger.

**Pass/fail table (action 6 builds phases only from this).**

| Candidate | Kind | Passes the bar? | Why |
|---|---|---|---|
| Phase 50: approved action re-checked when it runs | DEMAND | PASS, as NARROWED in part 6 | Sources: openai-agents-python #5413, adk-python #7997, Temporal t/19610 (part 2 item 1), langgraph #8102 (11-22). Row: part 6 verification, both approve paths act without observing. Already on this branch. |
| Phase 51: one deadline on a model call, retries included | DEMAND | PASS, as NARROWED in part 6 | Sources: litellm #49751, claude-code #110211, #112366 (part 2). Row: part 6 verification and open question (b): no timeout under `internal/platform/llm/`, retries are in the loop. Already on this branch. |
| Phase 52: audit row records the model that answered | FRONTIER BET | PASS, as NARROWED in part 6 | Source: Gemini changelog 2026-11-02 (11-22 C3). Row: part 6 verification (`Model` holds neither the requested nor, as read, the answering id); open question (a) unverified. Already on this branch. |
| Rank 4: refuse a bare resume | DEMAND | PASS, as a small slice | Sources: langgraph #9706, #9491, #9480, #9277, agents-python #5413 (11-22 / part 2). Row: part 6 rank 4 (test that `ValidateChoice` rejects an empty choice). Fold into Phase 50; not its own phase. |
| Rank 5: delegation recorded in the audit row | FRONTIER BET | PASS on the letter, weak | Source: `draft-araut-oauth-transaction-tokens-for-agents-03` (11-22 A4; an IETF draft, not adopted). Row: part 6 rank 5, first slice is an audit field, no token format. Overlaps Phase 49. Not recommended as its own phase. |
| Rank 8: pin the OTel GenAI version | FRONTIER BET | PASS on the letter, too small | Source: semantic-conventions-genai v0.1.0 (11-22 A3). Row: part 6 rank 8, one constant and a test. Fold into any telemetry change. |
| Rank 6: revocation cascades | FRONTIER BET | FAIL | Row says no first slice until a delegate holds a credential; none found. |
| Rank 7: CIMD for MCP | FRONTIER BET | FAIL | Row says no first slice before an MCP server asks for OAuth; there is no OAuth code. |
| Rank 9: rewind a delivered change | DEMAND (older cycles) | FAIL | No source re-read; part 6 found nothing built and designed no slice. |
| pass^k by run length | FRONTIER BET | FAIL | Sources are two preprints, results by extract (part 5); no feasibility row. |
| Tool failure read as success | DEMAND | FAIL | n8n 300885 and adk-python #8210 are two organisations, but part 6 has no row and whether Karakuri records a nonzero exit as failure was never checked. |
| Dead trigger told from a quiet day | DEMAND | FAIL | One organisation (n8n), no row. |
| Subagent inheritance (permissions, hooks) | DEMAND | FAIL | One organisation; the phase exists (Phase 49). |
| Fewer approval prompts; per-run money budget; Windows sandbox; superseded-checkpoint refusal | DEMAND | FAIL | One organisation each; the budget and the refusal are built (11-22 F3, F2); the sandbox is out of scope. |

**Ranking by expected value, with reasoning (Inferred unless marked).**

1. Phase 50, DEMAND. Observed: three vendors' trackers each hold a thread about an approval and its resume, and part 6 read both Karakuri approve paths acting without observing again. It touches the core claim, that authority is checked before an action. Weak side (Observed): the threads come from individuals with 0 to 2 reactions, not organisations asking.
2. Phase 51, DEMAND. Small slice, one recent provider-call thread (closed as fixed) plus two timeout threads for other tools. Part 6 narrowed it: the retries live in the loop, so the gap is smaller than first written. Lower than 50 because the demand is a neighbour's complaint, not a Karakuri failure seen.
3. Phase 52, FRONTIER BET. Bet: a silently rerouted model breaks audit and baselines. Source: Gemini changelog 2026-11-02 (11-22 C3). Proved wrong if the langchaingo response never exposes the answering id (open question (a), unverified) or if no provider reroutes silently. Cheap, but may be unbuildable on langchaingo v0.1.15.
4. Rank 4 slice, DEMAND. Cheap test; most value as part of Phase 50.
5. Rank 5 delegation record, FRONTIER BET. Bet: auditors will want a chain of delegation. Source: an unadopted IETF draft. Proved wrong if no draft is adopted or no delegate exists in Karakuri. It rests on the same thing Phase 49 stops.
6. Rank 8, pin OTel version, FRONTIER BET. Bet: the GenAI conventions will change under users. Source: a v0.1.0 release. Proved wrong if the convention stays stable. Tiny.
7. Tool failure read as success, DEMAND, two organisations, no row. Highest of the failing set; one code reading (does a nonzero exit become a failed `ActionResult`) would give it a row.
8. pass^k by run length, FRONTIER BET. Bet: reliability decays with run length on Karakuri's own transcripts. Sources: arXiv 2603.29231, 2604.11978. Proved wrong if Karakuri's transcripts show no decay. Preprints; results by extract.
9. Ranks 6 and 7: nothing to build yet; the rows say so.
10. Dead trigger, rewind, and the one-organisation items: not enough.

Declined by a human: none; #285 is still open with no readable review (part 1), so Phases 50 to 52 are unjudged, not declined.

Inferred: three of the 14 candidates already stand as Phases 50 to 52 on this branch; two small slices (rank 4, rank 8) pass but should be folded in. No new phase passes. That is what the evidence supports; no candidate is proposed that no source and no row stand behind.
### 3. What changed since the last report

Compared with [discovery-2026-11-22.md](discovery-2026-11-22.md) part 7 C; not repeated.

**Confirmed.**
- Observed: resume and approval-binding trouble recurs outside LangGraph: openai-agents-python #5413, adk-python #7997 and Temporal t/19610 (part 2 item 1), and the Agents SDK release notes keep fixing approval resume (part 3 A). Inferred: the 11-22 rank 1 stands.
- Observed: the hook half of subagent inheritance was fixed by Anthropic in May (claude-code #21460); #18950 stays open (part 2 item 5). The 11-22 reading, that one organisation asks, holds.

**Contradicted or narrowed.**
- Observed: part 6 read the code and narrowed all three phases: Phase 52's `Model` holds neither id as first written, Phase 51's retries are in the loop, and Phase 50's two approve paths act without observing. The 11-22 feasibility notes (F1, F4, F6) were partly wrong in scope, not in direction.
- Observed: part 2 counted Phase 50's demand as individuals, not two clean organisations, and Phase 51's provider-call demand as one thread. Inferred: 11-22 part 7 rated both "passes the bar" on slightly stronger demand than a close read supports.

**Filled.**
- Feasibility rows for 11-22 ranks 4 to 8 (part 6); the verification of Phases 50 to 52.
- Part 1 (b) and (c) partly: gh-aw merge order (three PRs) and n8n topic 300885.
- A second organisation for "tool failure read as success" (adk-python #8210); a Google source for resume after a wait (#7997).
- Codex and Agents SDK releases from August to December (part 3 A, extract).

**Still thin.**
- Incident postmortem by the team that ran the agent: eight cycles; the PocketOS article was unreadable (part 1).
- Regulated organisation acting on its own authority: seven cycles; governance (AI Act Article 113, NIST, procurement) was not read at all in part 6.
- Product teams and enterprises: six cycles, not attempted. Rewind (rank 9): no row. A2A, IETF drafts, provider capabilities: truncated in part 5. Both papers' results came by extract. langchaingo's model-id exposure (open question (a)) and the provider-path deadline (question (b)) are unverified.

**New.**
- Observed: two reliability preprints (part 5) say failure grows with run length and memory scaffolds do not help; Inferred: Karakuri's memory is untested against a no-memory run.
- Observed: Google ADK shipped A2A as stable and releases weekly (part 5 1d); the first implementer evidence in three cycles, one vendor.
- Observed: the OpenAI Agents SDK keeps a per-call rejection across later calls (v0.26.1, part 3 A), a capability Karakuri's matrix row for per-call decisions does not show.
- Inferred: no new phase candidate passes; the open job is verification, not proposals.

Part 7 status: complete. Parts 3 to 5 truncated and governance unread, so the ranking is of what exists; no web page read; nothing built or run.
<!-- p7:end -->

<!-- p8:start -->
## Part 8: Proposed phases; sources

Part 8 status: complete (action 6 of 6, 2026-12-06).

### Numbering and phases

- Observed: the highest phase on main is 49 (`git grep '^## Phase' origin/main -- docs/roadmap.md`); open pull requests #307, #309, #310 and #311 name Phases 39 and 47 or none. Phases 50 to 52 do not collide; no renumbering.
- Observed: part 6 recorded no correction to Phase 50, 51 or 52 (open question (c): "No correction to Phase 50"; (a) and (b) leave 51 and 52 as written). Nothing was applied to `docs/roadmap.md`.
- Observed: part 7's pass/fail table passes no new candidate. Phases 50 to 52 already stand; rank 4 folds into Phase 50; ranks 5 and 8 are too small or overlap Phase 49. **No new phase is proposed.** The highest phase this pull request proposes is 52.

### Sources (merged index)

The per-part tables stand where merging is not finished; each lists URL, date read, primary or secondary, and full text or extract:

- Part 1: "Sources (part 1)", read 2026-11-29. gh-aw PRs 22483, 14367, 54649 and n8n topic 300885 are primary (full, or comments only); the Klarna press release is primary (issuer's); Tom's Hardware is secondary and was not read (navigation only).
- Part 2: sources named inline in items 1 to 5 (openai-agents-python #5413, adk-python #7997 and #8210, Temporal t/19610, litellm #49751, claude-code #110211, #112366, #21460, #18950); see each item for full or extract.
- Part 3: "Thin spots and sources (part 3)", read 2026-12-06; Codex and Agents SDK releases primary, extract; LangGraph and Temporal releases not read.
- Part 4: "Thin spots and sources (part 4)", read 2026-12-06; Claude Code, incident.io and Phoenix primary, extract or partial.
- Part 5: "Sources (part 5)", read 2026-12-06; arXiv 2603.29231 and 2604.11978 primary, partly verbatim; OTel, ADK and MCP changelog primary, extract; A2A, IETF and semantic-conventions-genai not read.
- Parts 6 and 7: the repository at the branch tip (files named in each row), read 2026-12-06; no web page.
- Part 8: no web page read.

### Finished on 2026-12-06

Parts 3 to 8 were finished on 2026-12-06 (3 to 7 in earlier actions, 8 here). Still thin: parts 3, 4 and 5 are truncated (see their lists); governance and buying criteria were not read; langchaingo's model-id exposure and the provider-path deadline are unverified; no incident postmortem by the team that ran the agent; product teams and enterprises not attempted; rewind has no feasibility row. Nothing was built or run.
<!-- p8:end -->
