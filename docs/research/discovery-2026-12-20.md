# Discovery report, 2026-12-20

## Progress

| Part | Scope | Status |
|------|-------|--------|
| 1 | Users and jobs, state of earlier reports | not started |
| 2 | What users ask for and complain about | not started |
| 3 | Competitive teardown (breadth) | not started |
| 4 | Competitive teardown (depth) | not started |
| 5 | Technical frontier | not started |
| 6 | Governance, buying criteria, feasibility | not started |
| 7 | Fit, bets, what changed | not started |
| 8 | Proposed phases and sources | not started |

## Method

Grades:

- [Q] the page's own words. Only these go in quotation marks.
- [E] extract or paraphrase of the page.
- [N] not read. Cited for nothing.

Every source carries its URL, the date read, primary or secondary, and full text or extract. "Observed:" is kept apart from "Inferred:". A vendor's or analyst's figure is a claim, not a measurement. Nothing here was tested.

## Who the users are and what they are trying to do

<!-- p1:start -->
Part 1 status: in progress.

### State of earlier reports and proposals

Observed (read 2026-12-20): `gh pr list --state all --label karakuri:discovery` and `grep -n '^## Phase' docs/roadmap.md` on origin/main at 6c6146e. Primary (repository), full text.

| Report | PR, state, merged | Proposed | Fate in `docs/roadmap.md` on 2026-12-20 |
|---|---|---|---|
| 2026-10-04 | #148, merged 2026-10-05 | Phase 33 | Completed |
| 2026-10-08 | #158, merged 2026-10-09 | Phases 35 to 38 | all four Completed |
| 2026-10-25 | #195, merged 2026-10-25 | Phases 42, 43 | both Completed |
| 2026-11-01 | #203, merged 2026-11-01 | Phases 45, 46 | both Completed |
| 2026-11-08 | #223, merged 2026-11-08 | Phase 49 | Completed |
| 2026-11-15 | #249, merged 2026-11-15 | no phase | nothing written |
| 2026-11-22 and 2026-11-29 | #285, merged 2026-12-20 12:33 UTC | Phases 50 to 52 | all three Planned |

- Observed: all seven pull requests are merged. None was closed unmerged, so none was declined.
- Observed: Phase 47 (first alpha release) is Completed. Phase 53 (quota planning and hand-off) was added by #335 and is Planned; it is not from a discovery report.
- Owner approval of Phases 50 to 52 on 2026-12-19 is not visible in the repository files read; it is carried from the task brief, not observed here.
- Inferred: nine phases proposed by discovery reports (33, 35 to 38, 42, 43, 45, 46, 49) are all Completed; the three newest (50 to 52) are queued. No proposal was refused.
- Observed, from the 2026-11-29 report: the incident, enterprise, regulated and self-hoster gaps were still open after eight, six, seven and seven cycles. Not restated below unless this pass adds to them.

### Users and jobs

Reading note: pages below were read through a web-fetch agent, which returns a model-written report. Text it marked verbatim is quoted and graded [Q] "as relayed", not checked byte for byte. Everything else is [E]. All read 2026-12-20. Nothing was tested.

#### (a) A team that ran an AI agent in an incident or on call

Searched (2026-12-20, three wordings): (1) "PocketOS founder post Cursor agent deleted production database backups Railway"; (2) "SREcon26 talk AI agent production incident on call transcript"; (3) "engineering blog our agent postmortem AI agent took action in production incident we learned". Pages opened: five (below).

**PocketOS founder's own post [N].** The founder, Jer Crane, posted on X on 2026-04-25 (date per TechRadar's embed). The Register links `https://x.com/lifeof_jer/status/2048103471019434248`, and TechRadar links `https://twitter.com/cantworkitout/status/2048103471019434248`. The fetch to x.com returned HTTP 402, so the post was not read. Nothing from it is quoted. Eight-plus cycles on, the first-hand post is still unread.
- Observed (secondary, read in full, [E]): TechRadar (https://www.techradar.com/pro/it-took-9-seconds-tech-founder-outlines-how-rogue-claude-powered-ai-tool-wiped-entire-company-database-and-backups-but-says-theres-no-such-thing-as-bad-publicity) and The Register (https://www.theregister.com/5224442, title "Cursor-Opus agent snuffs out startup's production database"). Both say, in the fetch agent's summary, that a Cursor agent on Claude Opus 4.6 hit a credential mismatch in staging, found an API token in an unrelated file meant for custom domains, and used it to delete a Railway volume and the volume-level backups in one API call. Railway's CEO is said to have restored the data. The founder is said to blame Railway's unconfirmed delete API, backups on the same volume, and Cursor's safeguards.
- Inferred: if the secondary account is right, the failure was an over-scoped credential reaching a destructive call with no check at the moment of action. That is the case `agent.AuthorityBounds` and Phase 50 aim at. It is a claim about someone else's incident, not a measurement.

**Kiro (AWS), "How We Learned to Trust an AI Agent to Triage Production Incidents"**, Sai Srinivas Somarouthu, Engineering blog, 2026-08-21, https://kiro.dev/blog/trust-agent-triage/. Primary (the team that ran it), read in full, quotes [Q] as relayed.
- Who speaks: an engineer on the team that runs the agent against a production ticket queue. Job: have an unattended agent triage alarms so people start from a finished brief.
- The sentence that carries the point: "Every unattended session defaults to ReadOnly through a role allowlist, and a request for Admin privileges returns an error." Also: "never resolve a ticket or change severity; only humans do that." And: "There is no single autonomy setting." followed by "Every action needs its own rule, and the agent's steering file is the list of those rules."
- Failures they report: "Agents inherit your documentation's bugs at machine speed." and "interrupted sessions wrote raw ticket comments into the corrections store verbatim" (a bug in how the agent stored what it learned). Fixes, per the relay: schema validation and a nightly prune. They say "96.9% of the agent's tool calls are reads"; that is the team's own figure, a claim.
- Inferred for Karakuri: a team that does run an agent in production chose read-only by default, a rule per action, and a human who closes the ticket. That matches per-action bounds and checkpoints. Their corrections-store bug is the same class as Karakuri's cross-run memory taking in text it should not; whether Karakuri's memory validates what it stores was not checked here.
- What would make this person NOT want Karakuri: the agent sits inside their cloud's own role system and ticket tool; they would need Karakuri only for what those lack.
- Limit: it describes triage that reads, not an agent that acted during an incident.

**PagerDuty, "Production AI Agents: Closing the Gaps Between Idea and Reality"**, João Freitas, PagerDuty engineering blog, 2026-06-11, https://www.pagerduty.com/eng/production-ai-agents-closing-the-gaps-between-idea-and-reality/. Primary, read in full, [Q] as relayed.
- Who speaks: an engineer of a team that launched a multi-agent system into production. Job: run agents for customers and know when they fail.
- The sentence: "monitoring and a kill switch need to be in place from day one." Also: "Decide what tools the agent has, what state it manages, and what it is and is not allowed to do, before you have code." And: "none of this is fully resolved and new vulnerabilities keep surfacing".
- Observed (relay): no explicit human-approval gate for agent actions; the only human-in-the-loop item is a "Human escalation rate" metric.
- Inferred for Karakuri: kill switch from day one is Phase 37 ("Any Run Can Be Stopped at Any Time"); the escalation rate as a metric matches Karakuri's approval-rate counting. This is a customer-facing agent, not an incident responder; it is evidence about production agents, not on call.
- What would make this person NOT want Karakuri: PagerDuty builds and sells its own agents; it would not need an outside orchestrator.

**OpenAI, SREcon26 EMEA, "The Hard Part of AISRE Isn't the AI"**, Andrew Guenther, 2026-10-14, https://www.usenix.org/conference/srecon26emea/presentation/guenther. Primary, abstract page read; slides PDF (https://www.usenix.org/system/files/srecon26emea_slides_guenther.pdf) returned raw bytes and was **not read [N]**; the video is locked and was not opened. No transcript exists on the page. Only the abstract, as the fetch agent summarised it [E]: the talk draws on building operational agents at OpenAI and asks how trust grows as agents move from answering questions, to suggesting, to acting on their own. The speaker runs OpenAI's high-severity incident-commander rotation. A search result's claim that the team did not let its bot run a SEV0 was in a search summary, so it is not used here.
- Inferred: the abstract states the same ladder Karakuri calls earned autonomy. It shows the job (an incident commander wants an agent partner whose autonomy is earned) but gives no first-hand incident. Thin.

**Other SREcon26 talks found, not opened:** Budichenko, "AI Agents for Incident Investigation: The Good, The Bad, and The Ugly" (SREcon26 Americas, https://www.usenix.org/conference/srecon26americas/presentation/budichenko) and Zhou, "How We Debug 1000s of Databases with AI" (https://www.usenix.org/conference/srecon26americas/presentation/zhou-annie). [N], cited for nothing; next cycle's candidates. A WeAreDevelopers talk titled "Autopsy of an Autonomous Incident: When the Agent Made It Worse" (2026-11-25) was seen in a search result and not opened [N].

**Verdict for (a): still thin.** Three searches and five pages were read. The two teams that wrote about their own agents (Kiro, PagerDuty) describe read-only or customer-facing agents, not one that acted in an incident. The one incident where an agent did act (PocketOS) is known only through press.

<!-- p1:end -->

## What they ask for and complain about

<!-- p2:start -->
<!-- p2:end -->

## Competitive teardown

<!-- p3:start -->
<!-- p3:end -->
<!-- p4:start -->
<!-- p4:end -->

## Technical frontier

<!-- p5:start -->
<!-- p5:end -->

## Governance and buying criteria

<!-- p6a:start -->
<!-- p6a:end -->

## Feasibility

<!-- p6b:start -->
<!-- p6b:end -->

## Fit and bets

<!-- p7a:start -->
<!-- p7a:end -->

## What changed since the last report

<!-- p7b:start -->
<!-- p7b:end -->

## Proposed phases

<!-- p8a:start -->
<!-- p8a:end -->

## Sources

<!-- p8b:start -->
<!-- p8b:end -->
