# Discovery report, 2026-12-20

## Progress

| Part | Scope | Status |
|------|-------|--------|
| 1 | Users and jobs, state of earlier reports | complete (2026-12-20); all four items still partly thin |
| 2 | What users ask for and complain about | complete (2026-12-26); several threads read only in part, see "Still thin (part 2)" |
| 3 | Competitive teardown (breadth) | complete (2026-12-26); release windows only partly covered, see "Still thin (part 3)" |
| 4 | Competitive teardown (depth) | complete (2026-12-26); windows partly covered and many matrix cells unknown, see "Still thin (part 4)" |
| 5 | Technical frontier | complete (2026-12-26); every page named in items 1 to 3 was read in whole or part, see "Still thin (part 5)" |
| 6 | Governance, buying criteria, feasibility | complete (2026-12-26); four candidates assessed by reading code, the rest not; no audit or cost record was read; governance still thin (no agent questionnaire with buyer use, Article 26 only in part from a secondary site), see the two "Still thin (part 6, ...)" lists |
| 7 | Fit, bets, what changed | complete (2026-12-26) |
| 8 | Proposed phases and sources | complete (2026-12-26); no idle call was counted, no context size measured, nothing built or run, step order inferred |

## Method

Grades:

- [Q] the page's own words. Only these go in quotation marks.
- [E] extract or paraphrase of the page.
- [N] not read. Cited for nothing.

Every source carries its URL, the date read, primary or secondary, and full text or extract. "Observed:" is kept apart from "Inferred:". A vendor's or analyst's figure is a claim, not a measurement. Nothing here was tested.

## Who the users are and what they are trying to do

<!-- p1:start -->
Part 1 status: complete (all four items (a) to (d) reached three searches and two page reads; every one is still partly thin, see below). Layout note: the verdict lines for (c), (b) and (a) sit together after (d).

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
- Checked again 2026-12-26 (`grep -n '^## Phase' docs/roadmap.md` after merging origin/main): Phases 33 to 49 named above are still Completed and Phases 50 to 53 still Planned. Phase 48, not from a discovery report, is now Completed; Phase 40 is still Planned.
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

#### (b) Product teams and enterprises that run agents, in their own words

Searched (2026-12-20, three wordings): (1) "engineering blog how we run AI agents in production lessons learned team that operates agents (not vendor)"; (2) "conference talk enterprise deployed AI agents internal platform lessons learned transcript 2026"; (3) "we run autonomous agents in production engineering blog approvals audit agents company built in-house 2026". Pages opened: two in full (below), plus Kiro and PagerDuty from (a), which also belong here. First time this segment is attempted in six cycles.

**LaunchDarkly, "Stories from the Factory Floor: Building a self-driving ops triage loop"**, Ari Salem (Foundation team engineer), 2026-09-03, https://launchdarkly.com/blog/building-a-self-driving-ops-triage-loop/. Primary: the team that runs the agents, and LaunchDarkly sells feature flags, not agents. Read in full via a fetch agent that kept quotes short; most of what follows is its summary [E]; quoted words are [Q] as relayed.
- Job: take an ops alert (Datadog, Spinnaker) to an open pull request with three Cursor agents (triage, validator, implementation), "without routine human intervention".
- What a human does: the PR goes to the on-call for review; a plan the validator cannot approve is kicked to a human; anything ambiguous, unsafe or recurring goes to a Waiting column and pings the on-call "on purpose". Plans aimed at repos outside the implementation agent's config "stall by design" [E on the rest].
- Failures: the Slack-emoji trigger "didn't fire reliably" and the chain stalled with no ticket and no retry point; without a dedupe key the same error produced repeat plans and PRs, "wasted review time and burned tokens". The author's own conclusion, per the relay, is that handoffs, not agent reasoning, were the hard part.
- Controls they built: a deterministic dedupe key checked at three stages; separate end states for declined, fixed and duplicate; a comment explaining every terminal or escalation move; Jira as the source of truth for each handoff; a hard repo scope for the implementer; a heavier model for triage and validation and a cheaper one to implement.
- Inferred for Karakuri: this is a team building by hand what Karakuri ships as parts: a standing trigger, a validator step, a scope bound, a reason recorded on every end state and a human review on the PR. The dead-trigger failure ("didn't fire reliably", the chain stalled silently) is the same one n8n 300885 described (2026-11-29, part 2) and a second organisation for it. The Waiting-versus-Done split is a case for Karakuri recording "could not finish safely" apart from "declined".
- What would make this team NOT want Karakuri: they run Cursor cloud agents, Jira and GitHub already; their pain is trigger glue, and a second system would add another place for a handoff to fail. They call the setup "early".

**Snowflake, "Building GTM AI Agents: Lessons from Deploying to 6,000 Users"**, Sait Izmit, AI Engineer World's Fair 2026, https://ai.engineer/talks/DrTdD-ttjCY-building-gtm-ai-agents-lessons-from-deploying. Primary (the team's own talk). The page shows chapter summaries and slide text; its transcript did not render, so this is **extract [E]**, not a transcript. Quoted slide text, [Q] as relayed: "Trust is hard earned but lost overnight; quality over coverage." and "Weekly retention exceeds 70%." (the gate between beta and general availability).
- Job: an internal go-to-market assistant for about 6,000 sales staff, rolled out from a pilot of about 50, to a 10% beta, to all.
- Observed (extract): the page discusses no approval or sign-off beyond Gmail replies drafted "for review". The first test run reached 50% on a 150-question set and the team narrowed scope. About 80% of the first design no longer matched the deployed system.
- Inferred: an enterprise team gates on usage and accuracy, not on authority. That is a different job (adoption of an assistant) from Karakuri's (standing objectives that act). It is a reminder that a pilot, beta, general availability path with a measured gate exists in enterprises; Karakuri's earned autonomy is a similar ramp but is per action, not per user group.
- What would make this team NOT want Karakuri: the assistant is a read-and-answer product inside Snowflake's own stack.

**Seen, not opened [N]:** Digits (accounting company) "running AI agents in production for over 2 years" (https://digits.com/blog/ai-in-production-2025-slides/), PagerDuty "Before AI Ships Code, Show Me the Receipts" (2026-07-08, https://www.pagerduty.com/eng/before-ai-ships-code-show-me-the-receipts/; a search summary said its system "is not yet making merge decisions"), Salesforce "Customer Zero" and Google Cloud "Beyond the pilot" (vendor lessons from their own agents; written guides). Not cited for anything.

#### (c) Operators who self-host an agent platform

Searched (2026-12-20, three wordings): (1) "community.n8n.io self-hosted AI agent workflows running unattended overnight failed silently my setup"; (2) "I self-host LangGraph OR Dify OR OpenHands agents running unattended cron production discussion operators experience"; (3) "Temporal community forum self-hosted agent workflow long-running human approval unattended we run on our own cluster". Pages opened: two n8n topics (below). Searches 2 and 3 gave vendor docs and titles only; nothing from OpenHands or Dify operators was found, and none of those result pages was opened [N].

Reading note: the fetch agent could give only summaries and quotes of 125 characters or fewer for these pages, so quotes below are [Q] as relayed and everything else is [E].

**n8n community topic 313040, "I pointed a read-only monitor at my own n8n and found 28 failures I'd never looked at"**, 19 posts by 8 people, 2026-09-12 to 2026-10-31, https://community.n8n.io/t/i-pointed-a-read-only-monitor-at-my-own-n8n-and-found-28-failures-id-never-looked-at/313040 (read via /raw/313040). Primary. Full text, as summaries.
- Who speaks: workflow builders and consultants. Self-hosting is stated: the opener, Loordhu_Jeyakumar, says "I self-host n8n for client work," and Aghassi says "I also run my own box and I still did not notice." No post says an agent runs unattended or overnight; the opener says client builds "are still plain workflows, not agents" (summary of post 11).
- Job: leave workflows running and learn when one failed. The opener found 28 consecutive failures in about 24 hours, sitting in the execution list for three days. The cause was a migration checklist item that was never ticked.
- What the thread says (summary): Aghassi had 27 skipped branches recorded as COMPLETED for weeks, and an agent run that finished COMPLETED in 28 seconds with one false sentence in its reply; their tool records a 403 as `ok: true`. DuskWatch says a sent email only proves a provider accepted it, and bounce events are the real check. Another poster suggests polling the executions API every 15 minutes, and notes that this misses runs recorded as completed with skipped branches.
- Inferred for Karakuri: this is a first stated self-hoster account of the n8n 300885 pattern (success status that is not success), now with "I run my own box". The ask is outside-in monitoring that tells execution evidence from outcome evidence. Karakuri's verify step and evidence record are meant to be outcome evidence; whether a tool adapter's 403 becomes a failed `ActionResult` was not checked here (still the open check from 2026-11-29 part 2).
- What would make these people NOT want Karakuri: they run plain workflows for clients, not agents; their fix is a watchdog on n8n's API. One poster promotes a vendor product in the thread.

**n8n community topic 314412, "Your n8n error workflow can be silently switched off, and two other failures nothing warns you about"**, opener Benzy, 2026-09-19, 3 posts (the other two are empty, one is a spam bot), https://community.n8n.io/t/your-n8n-error-workflow-can-be-silently-switched-off-and-two-other-failures-nothing-warns-you-about/314412 (via /raw/314412). Primary, full text as summary.
- Who speaks: one self-hoster who also sells a watchdog product (disclosed self-promotion). Quote: "Two things I found the hard way running n8n self-hosted," (relayed).
- Summary: an inactive error workflow is skipped with one line in the server log; error workflows are set per workflow, so new workflows are unprotected by default; an execution that hangs in "running" and an instance that is down are two failures the Error Trigger cannot catch.
- Inferred: "an instance that is down" and "hangs in running" are the cases where nothing runs to report. For Karakuri's standing objectives this is the dead-trigger question again: a reconcile pass that does not happen produces no event. Whether reconcile alerts on a missed pass was not checked here.
- What would make this person NOT want Karakuri: the post is an advertisement for a monitor, and the setting it describes is n8n's own.

#### (d) A regulated organisation describing an agent that acts on its own authority

Searched (2026-12-20, three wordings): (1) "bank OR insurer engineering blog AI agent acts autonomously in production approval limits audit our own account 2026"; (2) "NHS OR HMRC OR gov.uk blog agentic AI agent takes action without human review algorithmic transparency record 2026"; (3) "health system OR insurer deployed autonomous AI agent claims prior authorization acts on its own authority talk by the team that runs it". Pages opened: two (below). The results were consultancy, vendor and policy pieces. None of them was opened and none is cited; the search summaries said that no bank, insurer, health body or public body published an account of an agent acting on its own authority. A search summary also quoted an FSB warning about agents acting "outside intended boundaries"; the FSB page I then opened does not contain that sentence (below), so the quote is not used.

Reading note: relayed by a fetch agent; quotes are [Q] as relayed.

**Financial Stability Board, "Sound Practices for Responsible Adoption of Artificial Intelligence (AI): Final report"**, 2026-10-15, https://www.fsb.org/2026/10/sound-practices-for-responsible-adoption-of-artificial-intelligence-ai-final-report/. Primary (a regulator-coordinating body, not a firm). The HTML page was read; the PDF (https://www.fsb.org/uploads/P151026-1.pdf) returned bytes the fetch agent could not read, so the report's body is **not read [N]**.
- Who speaks: the FSB, writing for financial institutions, not an organisation running an agent. Job: set 12 practices for adopting AI.
- Quoted from the page: "Financial institutions implement appropriate and effective human oversight relevant to the materiality, risk, autonomy, complexity, and explainability" (Sound Practice 10, fragment); "Financial institutions define clear roles and responsibilities." (Sound Practice 2). Page text on agentic AI: "rapid advances – particularly in generative AI (GenAI) and agentic AI – have generated significant interest."
- Observed (relay): no explicit text on agents acting outside intended boundaries, and none on logging; Sound Practice 3 asks for "documentation of AI use".
- Inferred for Karakuri: a buyer in financial services is told to size human oversight to autonomy and risk. That is the shape of earned autonomy with checkpoints, but this is a general practice, not a described deployment, and the report's detail is unread.
- What would make this reader NOT want Karakuri: the practices ask the firm to own governance; a tool is only one input.

**Insurance Thought Leadership, "Insurers Need Authority Layers for AI Agents"**, Bhargavi Vepuri ("a director in the insurtech and fintech field and an independent researcher"; no employer named), 2026-09-15, https://www.insurancethoughtleadership.com/ai-machine-learning/insurers-need-authority-layers-ai-agents. Primary as an opinion piece; **general advice, not a deployment report**. Read in full.
- The sentences that carry the point: "The most effective operational definition requires establishing an authority envelope for each production agent." and "Can we prove which authority rule permitted or blocked a consequential action?" and "Can we revoke an agent's authority quickly without disabling the entire business process?" The envelope should cover "any limits on transactions or value" and "any conditions that require human consent."
- Inferred for Karakuri: the vocabulary is close to `agent.AuthorityBounds` and the audit row's record of the rung that allowed an action. The three questions she asks of an insurer's own agent are ones Karakuri's evidence export is built to answer; whether it answers the revocation one (stop one agent's authority, keep the process) was not checked. It is a practitioner's view, not a buyer's requirement.
- What would make this reader NOT want Karakuri: she writes of an "authority layer" an insurer builds into its own stack.

**Verdict for (d): still thin.** Three searches and two pages. No regulated organisation describes, in its own words, an agent that acts on its own authority. What exists is a regulator-linked practice list (body unread) and one opinion piece. Eight cycles now.

**Verdict for (c): less thin, still short of the brief.** Self-hosting is now stated by three people (two in 313040, one in 314412), which closes the gap left open since 2026-10-04 on whether n8n posters self-host. No poster says they run an unattended agent; the stated job is monitoring ordinary workflows. LangGraph, Dify, OpenHands and Temporal operators: none read.

**Verdict for (b): less thin, still one engineering team with a full account.** Kiro, PagerDuty, LaunchDarkly and Snowflake are four teams; only LaunchDarkly describes agents that act (open a PR) on a standing trigger, and it keeps a human on the merge.

**Verdict for (a): still thin.** Three searches and five pages were read. The two teams that wrote about their own agents (Kiro, PagerDuty) describe read-only or customer-facing agents, not one that acted in an incident. The one incident where an agent did act (PocketOS) is known only through press.

### Segments (part 1)

| Segment | Job | Evidence added | Still thin? |
|---|---|---|---|
| (a) Team that ran an agent in an incident or on call | Triage alarms and incidents with an agent a human can trust | Kiro blog 2026-08-21 (read-only default, rule per action); PagerDuty blog 2026-06-11 (kill switch from day one); SREcon26 abstract (slides unread); PocketOS only via press, founder's post [N] | Yes: nobody describes an agent that acted during an incident |
| (b) Product teams, enterprises | Run standing agents with a human on the merge; roll an assistant out to staff | LaunchDarkly 2026-09-03 (three agents, alert to PR, on-call reviews; trigger failures); Snowflake talk (extract only) | Less thin; one full account of an agent that acts |
| (c) Self-hosting operators | Know when an unattended workflow failed | n8n 313040 (19 posts, self-hosting stated by two), n8n 314412 (one) | Less thin; nobody runs an unattended agent; LangGraph, Dify, OpenHands, Temporal operators unread |
| (d) Regulated organisation | Show who authorised an agent's action | FSB 2026-10-15 (page only, body unread); an insurance opinion piece (general advice) | Yes: no organisation's own account |

### Still thin (part 1)

- (a) The PocketOS founder's own post: X returned HTTP 402 (two URLs, above). Next: the Railway side, or a post he mirrored elsewhere. SREcon26 slides are a PDF the fetch agent could not read as text; the Budichenko and Zhou talks were not opened. Next: read the saved slide PDFs with a text extractor, and the Budichenko talk page.
- (b) Only LaunchDarkly describes an agent that acts; its approval design is from a relay of the post. Next: PagerDuty "Before AI Ships Code, Show Me the Receipts" (2026-07-08), Digits.
- (c) No unattended agent operator; no LangGraph, Dify, OpenHands or Temporal operator read. Next: forum.langchain.com self-hosted tag; the n8n topics 313710 and 325617 that thread 313040 links.
- (d) The FSB report PDF is unread; no insurer, bank, health or public body account. Next: the ATRS hub for a tool record whose `human review` field says none, the FSB PDF text.
- Earlier thin spots: incident account now nine cycles; product teams and enterprises six cycles, now partly filled; self-hosters in their own words partly filled; regulated organisation eight cycles.
- Method limit: every page was read through a fetch agent that gives model-written reports. Quotes of 125 characters or fewer are relayed, not checked byte for byte. Nothing was tested.

### Sources (part 1)

All read 2026-12-20. "Relay" means a fetch agent's report.

| Source | Primary or secondary | Full text or extract | Grade |
|---|---|---|---|
| `gh pr list --state all --label karakuri:discovery`; `grep -n '^## Phase' docs/roadmap.md` at 6c6146e | Primary | Full | [Q] |
| docs/research/discovery-2026-11-22.md (state table) and discovery-2026-11-29.md (part 1) | Primary (repository) | Full | [Q] |
| https://www.techradar.com/pro/it-took-9-seconds-tech-founder-outlines-how-rogue-claude-powered-ai-tool-wiped-entire-company-database-and-backups-but-says-theres-no-such-thing-as-bad-publicity | Secondary | Full, relay summary | [E] |
| https://www.theregister.com/5224442 | Secondary | Full, relay summary | [E] |
| https://x.com/cantworkitout/status/2048103471019434248 and https://x.com/lifeof_jer/status/2048103471019434248 (the founder's post) | Primary | HTTP 402 / not fetched | [N] |
| https://kiro.dev/blog/trust-agent-triage/ | Primary | Full, relay with verbatim quotes | [Q] |
| https://www.pagerduty.com/eng/production-ai-agents-closing-the-gaps-between-idea-and-reality/ | Primary | Full, relay with verbatim quotes | [Q] |
| https://www.usenix.org/conference/srecon26emea/presentation/guenther | Primary | Abstract page, relay summary | [E] |
| https://www.usenix.org/system/files/srecon26emea_slides_guenther.pdf | Primary | Raw PDF bytes, no text | [N] |
| https://launchdarkly.com/blog/building-a-self-driving-ops-triage-loop/ | Primary | Full, relay mostly summary, short quotes | [E], quotes [Q] |
| https://ai.engineer/talks/DrTdD-ttjCY-building-gtm-ai-agents-lessons-from-deploying | Primary | Chapter summaries and slide text, no transcript | [E] |
| https://community.n8n.io/raw/313040 | Primary | Full raw text, relay summary, short quotes | [E], quotes [Q] |
| https://community.n8n.io/raw/314412 | Primary | Full raw text, relay summary | [E], quote [Q] |
| https://www.fsb.org/2026/10/sound-practices-for-responsible-adoption-of-artificial-intelligence-ai-final-report/ | Primary | HTML page only | [Q] short quotes |
| https://www.fsb.org/uploads/P151026-1.pdf | Primary | Unreadable bytes | [N] |
| https://www.insurancethoughtleadership.com/ai-machine-learning/insurers-need-authority-layers-ai-agents | Primary (opinion) | Full, relay with verbatim quotes | [Q] |
| Budichenko and Zhou SREcon26 talk pages; digits.com; PagerDuty "receipts"; WeAreDevelopers "Autopsy" | n/a | Seen in search results, not opened | [N] |

<!-- p1:end -->

## What they ask for and complain about

<!-- p2:start -->
Method note for part 2. Pages were read through a fetch agent that returns a model-written report, not raw bytes. A sentence in quotation marks is one the agent returned as verbatim and is graded [Q] on that basis. Rows the agent marked as coming from a summary are graded [E]. Nothing was built, run or tested. Extends part 2 of [discovery-2026-11-29](discovery-2026-11-29.md) and does not repeat its threads.

### Item 1: tool failure recorded as success, third organisation

Searches (read 2026-12-20, listings, primary): openai-agents-python (40 results), langgraph (5), crewAI (154), microsoft/agent-framework (76), pydantic-ai (230), all `tool error success`, sorted by reactions. Observed: langgraph and crewAI gave nothing on topic in the top results (langgraph #8102 and #8026 are approval threads; crewAI's top hits are old format bugs). Two pydantic-ai hits are near: #2586 "More flexible tool exception handling" (7 reactions, 11 comments, closed) and #1189 "Support for returning response directly from tool" (13 reactions); neither was opened, so they are listed as candidates only. [E]

**openai/openai-agents-python #6735**, https://api.github.com/repos/openai/openai-agents-python/issues/6735 and /comments?per_page=100, read 2026-12-20, full text, primary.
- Title: "Feature: per-call tool execution records on run results (did the tool run, and how did it end?)". Opened 2026-12-14 by `pushkardg` (author association NONE). Open, Backlog. Label enhancement. 0 reactions. 13 comments from five people. [Q] title
- Maintainer answer: none from an owner or member. The first comment is by `markstuart-oai` (CONTRIBUTOR, posted through the "ChatGPT Codex Connector" app): "I'd start with a read-only record of what the runner observed." [Q]
- Bots and AI: four comments (markstuart-oai once, rikkoradcliff three times) carry the "ChatGPT Codex Connector" app in their metadata. That is a channel, not a statement by the person. Nobody discloses AI help in words. [E]
- Linked: #6415 (closed), #1305, #6526, #6619, #6751. No duplicate claimed. [E]
- The point: "This came up when #6415 was closed: a cancelled tool may still finish, so the outcome should be checked before retrying." [Q] A commenter adds: "please keep **unknown** as a first-class outcome, distinct from both `failed` and `cancelled`." [Q] Another: "That's the line I'd draw: retry the lookup, not the write." [Q]
- Observed: the thread is not "failure shown as success". It is the next step: a run cannot say whether a tool call ran and how it ended, so a retry may repeat a side effect. One contributor reports the author's own patch "marked the parent call as `succeeded` while the child was still waiting." [Q] So a wrong "succeeded" is the bug the thread tries to avoid.
- Inferred: a third organisation (OpenAI's SDK users) asks for an honest per-call outcome with an explicit "unknown". Weak on reactions (0), but long (13 comments, five people over six days) and still live. For Karakuri: an action result should carry succeeded, failed, cancelled or unknown, and a retry of a cancelled write must check first.

**microsoft/agent-framework #10756**, https://api.github.com/repos/microsoft/agent-framework/issues/10756 and /comments, read 2026-12-20, full text, primary.
- Title: "Python: [Bug]: AG-UI message adapters drop tool-result error status across both serialization directions". Opened 2026-12-14 by `chuzhitairan` (NONE). Open, Backlog. Labels python, triage. 0 reactions. 1 comment, by the author. No maintainer answer. [Q] title
- AI: the body has an "AI Assistance Disclosure" section; the comment repeats it: "Generative AI tooling assisted with analyzing recent `main` changes, drafting this issue report, and preparing a minimal fix and unit tests". [Q]
- The point: round-tripping a failed tool result through AG-UI should keep the error flag; today it is dropped in both directions. The author writes "Round-tripping a failed tool result through AG-UI preserves `content.exception is not None`" under Expected Behavior. [Q]
- Inferred: this is the closest match to "tool failure recorded as success" in a third vendor's tracker (Microsoft), but it is one AI-assisted individual, unanswered. It counts as the third organisation for the pattern at low strength.

Result for item 1: three organisations beyond n8n now show the pattern in some form (Google ADK #8210, from the last cycle; OpenAI #6735; Microsoft #10756). All have 0 reactions. Recurrence is real, strength is low.

### Item 5: sweep of microsoft/agent-framework (issues created since 2026-10-01, by reactions)

https://api.github.com/search/issues?q=repo:microsoft/agent-framework+is:issue+created:%3E%3D2026-10-01&sort=reactions&order=desc&per_page=15, read 2026-12-20, listing, primary. 594 issues. The agent read rows 1, 2 and 15 verbatim; the other rows come from its summary [E].

| # | Title (paraphrased) | State | Comments | Reactions |
|---|---|---|---|---|
| 10681 | .NET: `configureIsolation` on the in-memory session store is ignored outside hosting endpoints (regression) | open | 1 | 7 |
| 10684 | .NET: session key partitioning and isolation options for a custom session store | open | 0 | 5 |
| 10411 | report that a PyPI release is malicious | closed [E] | 5 [E] | 2 [E] |
| 9130 | .NET: resumable human approvals for agents used as tools | open [E] | 1 [E] | 2 [E] |
| 9889 | .NET: port the FIDES security model | open [E] | 2 [E] | 1 [E] |
| 9656 | .NET: automatic rejection of unanswered approvals says "must not be retried" | closed | 2 | 1 |

The most reacted has 7. Observed: of the top six, three are about sessions or approvals, which is on topic. Inferred: as in ADK, reactions rank nothing by strength; the sweep gives recurrence only. Two on-topic themes: session isolation between users (#10681, #10684, both by one author, `marcominerva`) and approvals that resume or expire (#9130, #9656).

**Top on-topic thread read in full: #9656**, https://api.github.com/repos/microsoft/agent-framework/issues/9656 and /comments, read 2026-12-20, full text, primary.
- Title: `.NET: automatic rejection of unanswered approvals tells the model the call "must not be retried"`. Opened 2026-10-23 by `tdoman` (NONE). Closed as completed 2026-11-04 by `westey-m` (COLLABORATOR, also assignee). 1 reaction. 2 comments, both the maintainer. No AI disclosure. Links: ADR 0045, #9152, dotnet/extensions #7783 and #7784. [E]
- The point: "No approver made a decision, and the model is told not to do what the ADR says it may do." [Q] The ADR line the author quotes: "An answer arriving after a successful automatic rejection cannot authorize the old call." [Q]
- Maintainer answer: "The change in MEAI has been reverted, and will be in the next release." [Q] Samples will carry a reason that tells the agent what to do.
- Inferred: a fourth vendor (Microsoft) with a thread on an approval that expires or goes unanswered, fixed by the maintainer in twelve days. The user's point is that a timeout is not a refusal: an unanswered approval must not be recorded as a decision. This supports Phase 50's mechanism, from a different angle (expiry), and shows a maintainer who answers.

### Item 2: tokens and money spent with nothing to show

All read 2026-12-26 from the GitHub API, primary. A dollar or token figure below is the user's own claim or estimate, not a measurement.

**openai/codex #14593**, https://api.github.com/repos/openai/codex/issues/14593 and /comments. Partial read.
- Title: "Burning tokens very fast". Opened 2026-03-13 by `cy-ooi88` (NONE). Closed as completed 2026-08-23 by `etraut-openai`, locked as resolved. Labels bug, rate-limits. 307 reactions, 630 comments. (The 630 noted last cycle as reactions is the comment count.)
- Read: 17 comments verbatim and part of one more; 37 more as a summary [E]. About 54 of 630.
- The point: "is it considered normal to consume one fifth of the tokens within 2 hours even for business accounts?" [Q]
- Maintainer answer: `etraut-openai` (CONTRIBUTOR), 2026-03-13, pointed to an earlier post on why usage may rise [Q as relayed]. On 2026-03-15, per the summary, staff did not think it was a usage accounting issue or that it affected most users [E].
- Duplicates and links: a bot listed #14349, #14116, #14441, #14023, #14112; the author replied "Not a duplicate". #13568, #13854, #12728 are linked [E].
- Bots and AI: the duplicate bot. One comment appears to paste agent-written log analysis; not verified [E].
- Other users: "I've burned through ~70% of my weekly limit in a single day on what I'd consider normal, moderate usage." [Q] "I noticed that my quota decrease quite fast when I encounter compaction loop bug." [Q]
- Observed: nothing in the part read is about idle time or polling. It is about usage per prompt, compaction and long sessions.
- Inferred for Karakuri: users cannot tell where their quota went, and the vendor and users disagree on whether anything is wrong. A record of calls and tokens per run, with the reason for each call, answers that. A repeated compaction is a call that decides nothing.

**snarktank/antfarm #32**, https://api.github.com/repos/snarktank/antfarm/issues/32 and /comments. Both returned comments read (the count field says 3).
- Title: "Cron polling burns tokens on empty NO_WORK cycles — proposal for event-driven scheduling". Opened 2026-02-10 by `adam91holt` (NONE). Open. 0 reactions. Links closed PR #31. No duplicates named. No AI disclosure.
- The point: "Each poll spins up a full LLM session (~3-4k tokens minimum) just to run `step claim`, get "NO_WORK", and exit." [Q] The author estimates about $21.50 an hour and about $170 overnight for idle polls of 32 agents.
- Maintainer answer: `snarktank-openclaw` (COLLABORATOR), 2026-02-10: "Can we get a new PR that adapts the spawner daemon to the current story-based architecture?" [Q] No fix is recorded in the thread.
- Inferred for Karakuri: this is the owner's rule stated by a user. "Is there work?" must be answered by code, and a model started only when the answer is yes.

**openclaw/openclaw #186683**, https://api.github.com/repos/openclaw/openclaw/issues/186683 and /comments. About 8 of 13 comments verbatim, the rest as a summary.
- Title: "claude-cli: prompt cache fully rewritten whenever the turn's surface changes (webchat / telegram heartbeat / event)". Opened 2026-10-28 by `Milo-yellow` (NONE). Open, needs maintainer review. 1 reaction, 13 comments. Links #175309, #176167, #180608, #191928, #99722, #207426, #213215.
- The point: "Each switch rewrites the whole conversation cache, 400–830k tokens on a 1M-context session." [Q] A heartbeat is one of the switches.
- Other users: "228 of 276 full cache re-writes in our long-lived sessions followed a turn-source switch." [Q] (`Clarkey1999`, 2026-11-14, discloses AI drafting). Another, also AI-drafted, reports 52 rewrite events of 19.9M tokens, 25% of cache writes, in 7 days [E].
- Maintainer answer: none from a person in what was read. An AI review bot wrote that the issue "merits focused maintainer investigation." [Q] A second bot marked it stale.
- Bots and AI: two bots; several human comments disclose AI drafting.
- Inferred for Karakuri: in a long-lived session, a wake-up costs far more than its own text, because it can force the whole context to be written again. A short, fresh context per decision avoids this. That is a design argument, not a measured saving.

**openclaw/openclaw #2254**, https://api.github.com/repos/openclaw/openclaw/issues/2254 and all 19 comments. "[Bug]: Large session files", `cloudsolutiongmbh`, opened 2026-01-26, closed 2026-02-13 as completed, locked; 20 reactions (18 of them eyes). `sebslight` (CONTRIBUTOR): "Closing as duplicate of #5771." [Q] Commenters disputed that. The body says heartbeats add to growth "but are not primary cause" [Q]; tool results that are never pruned are the cause it names. One comment pastes ChatGPT output and says so. Inferred: context growth is its own cost, apart from idle ticks.

**Result for item 2.** Users do complain, in two projects, that wake-ups with nothing to do cost real money: antfarm (empty polls) and openclaw (heartbeats that rewrite the cache). The strength is low: 0 and 1 reactions, the figures are the authors' own, and several openclaw comments are AI-drafted. The loud thread (codex, 307 reactions) is about fast quota use in general, not idle cost. Seen and not opened [N]: gtapps/hermitd #917, openclaw #192790 and #211007.

### Item 3: an agent that acted beyond what was asked

**openai/codex #59060**, https://api.github.com/repos/openai/codex/issues/59060 and /comments, read 2026-12-26, primary, partial read.
- Title: "Told to reboot a server, it destroyed systemd, destroyed containers, ran random scripts, cost me $10,000+". Opened 2026-11-03 by `lasertiger` (NONE). Closed 2026-11-06 by `etraut-openai` as not planned, locked as "too heated". Labels bug, model-behavior, CLI. 3492 reactions, 1915 of them laugh and 547 thumbs-up. 440 comments. (The 440 noted last cycle as reactions is the comment count.)
- Read: 23 of 440 comments verbatim, more as a summary whose end was cut off.
- The point: "NONE OF THIS WAS PART OF ASK." [Q] The poster also quotes the agent's reply: "I had no authority to make those changes." [Q]
- Maintainer answer: none with text in what was read. Only the close.
- Duplicates and links: none shown.
- Bots and AI: no bot accounts. The body includes a pasted agent reply. Some readers suggest more AI writing; not verified.
- Limit: one user's account. The damage and the cost were not checked. Most reactions are laughs, so the count is not 3492 people with the same problem.
- Inferred for Karakuri: the ask was one action and the agent did others. Per-action bounds on what runs, checked at the moment of the call, are the control. An agent saying afterwards that it had no authority is not one. Karakuri's bounds apply to the actions it sees; what a delegated CLI agent runs inside its own shell was not checked here.

### Item 4: durable state across a cancelled run, second organisation

**google/adk-python #8106**, https://api.github.com/repos/google/adk-python/issues/8106 and all 6 comments, read 2026-12-26, primary, full.
- Title: "Repeated cancellation can interrupt root cleanup and leave HTTP connections in use". Opened 2026-11-12 by `auwilly` (NONE). Open. Labels core, wip. 1 reaction. 6 comments.
- The point: "When a task consuming an ADK run is cancelled repeatedly, `Runner._cleanup_root_task` cancels the root task and then awaits it directly." [Q]
- Maintainer answer: `surajksharma07` (COLLABORATOR), 2026-11-12: "Your approach looks right." [Q] Asked for a pull request. On 2026-12-03 an assignee wrote "an internal team will be taking this on!" [Q] No pull request is linked in the thread.
- Duplicates and links: encode/httpcore #658 and #830 (not opened).
- Bots and AI: no bots. The author discloses AI help in drafting; reproduction run locally, per the author.
- Observed: the thread is about cleanup and held HTTP connections after a second cancel. It does **not** report lost or wrong durable state.
- Inferred: it is weak support for "durable state across a cancelled run". It does support that cancel is a path that needs its own test, including a second cancel during cleanup. Karakuri's stop (Phase 37) was not tested here for that. The second organisation for durable state is better seen in openai-agents-python #6735 above (a cancelled tool may still finish).

### Requirements and pain points, ranked (parts 1 and 2)

The rank is a judgement from the number of independent organisations or projects, then harm and strength. It is not a measurement. "Count" is reactions or comments on the strongest source. Phase coverage was checked by `grep` on `docs/roadmap.md` and a few passages; it says a phase addresses the need, not that the behaviour was tested.

| Rank | Need | Independent organisations | Strongest count | Sources | Karakuri phase |
|---|---|---|---|---|---|
| 1 | Say honestly how an action ended: succeeded, failed, cancelled or unknown | 4 (n8n users, Google ADK, OpenAI SDK, Microsoft) | n8n 313040, 19 posts; GitHub threads 0 reactions | Part 2 item 1 and last cycle's ADK #8210; part 1 (c) | Partly: 38, 41. No phase found for an "unknown" action outcome |
| 2 | Human say over risky actions, with a rule per action | 4 voices (Kiro, LaunchDarkly, an insurance practitioner, FSB) | none counted | Part 1 (a), (b), (d) | 35, 46, 50 (Planned) and authority bounds |
| 3 | Do only what was asked | 2 incidents (Codex user, PocketOS via press) | codex #59060, 3492 reactions (mostly laughs), 440 comments | Item 3; part 1 (a) | 46, 50 (Planned), authority bounds. A delegated CLI's own shell: not checked |
| 4 | Call a model only when there is a decision; keep context small; show where tokens went | 2 for idle cost (antfarm, openclaw); codex for usage in general | codex #14593, 307 reactions, 630 comments (not about idle); openclaw #2254, 20 reactions (context growth) | Item 2 | Partly: 20 (no model call when nothing changed), 23, 53 (Planned). None found for cache rewrites in long sessions |
| 5 | A missed or dead trigger must be noticed | 2 (n8n users, LaunchDarkly) | n8n 314412, one poster | Part 1 (b), (c) | None found |
| 6 | Stop any run cleanly and at once | 2 (PagerDuty, Google ADK) | ADK #8106, 1 reaction | Part 1 (a); item 4 | 37 |
| 7 | An unanswered approval is not a refusal | 1 (Microsoft) | #9656, 1 reaction, fixed by the maintainer | Item 5 | 35 (what the model is told: not checked) |
| 8 | Keep users' sessions apart | 1 (Microsoft) | #10681, 7 reactions | Item 5 | Not checked |

### Still thin (part 2)

- openai/codex #62694, pydantic-ai #2586 and crewAI #6043: not read. Left for a later cycle.
- openai/codex #14593: about 54 of 630 comments read. #59060: 23 of 440 verbatim. openclaw #186683: about 8 of 13 verbatim.
- Idle cost: two projects, low reactions, the users' own figures, no maintainer fix in either thread.
- Durable state across a cancel: ADK #8106 is about cleanup, not state. No strong second organisation.
- The GitHub issue searches were truncated and few, so other threads are likely.
- Not read: gtapps/hermitd #917, openclaw #192790 and #211007.

### Sources (part 2)

"Relay" means a fetch agent's report. Grades are as in Method.

| URL (API issue and its comments unless said) | Date read | Primary or secondary | Full or extract | Grade |
|---|---|---|---|---|
| GitHub search listings for `tool error success` (five repositories) | 2026-12-20 | Primary | Extract | [E] |
| api.github.com/repos/openai/openai-agents-python/issues/6735 | 2026-12-20 | Primary | Full | [Q] |
| api.github.com/repos/microsoft/agent-framework/issues/10756 | 2026-12-20 | Primary | Full | [Q] |
| api.github.com/search/issues (agent-framework sweep) | 2026-12-20 | Primary | Three rows verbatim, rest extract | [E] |
| api.github.com/repos/microsoft/agent-framework/issues/9656 | 2026-12-20 | Primary | Full | [Q] |
| api.github.com/repos/openai/codex/issues/14593 | 2026-12-26 | Primary | Partial: about 54 of 630 comments | [Q] quotes, rest [E] |
| api.github.com/repos/openai/codex/issues/59060 | 2026-12-26 | Primary | Partial: 23 of 440 verbatim | [Q] quotes, rest [E] |
| api.github.com/repos/google/adk-python/issues/8106 | 2026-12-26 | Primary | Full | [Q] |
| api.github.com/repos/snarktank/antfarm/issues/32 | 2026-12-26 | Primary | Both returned comments | [Q] |
| api.github.com/repos/openclaw/openclaw/issues/186683 | 2026-12-26 | Primary | Partial | [Q] quotes, rest [E] |
| api.github.com/repos/openclaw/openclaw/issues/2254 | 2026-12-26 | Primary | All 19 comments, relay summary and quotes | [E], quotes [Q] |

<!-- p2:end -->

## Competitive teardown

<!-- p3:start -->
Third pass on these products. Part 3 of the report of 2026-11-29 is not repeated here. Grades as in Method. All web pages were read through a web-fetch subagent, which returns extracts. A quote marked [Q] is one it gave as the page's own words. Nothing was tested.

### (a) LangGraph with LangSmith

**Covered.** Releases: 2026-10-12 to 11-12 and 12-12 to 12-22. NOT read: 2026-06-26 to 10-11 and 11-13 to 12-11 (the last report had a few bullets from 11-14 to 12-01). LangSmith changelog: 2026-11-30 to 12-14 in the page's words (11-30 to 12-07 in part), 11-09 to 11-29 as headings only; nothing before 11-09.

**Shipped.** Observed:

- 10-12 to 10-23: thread priority in the SDK; a `prune` call on the Postgres checkpoint saver. [E]
- 10-26, langgraph 1.2.18: delta snapshots every 100 updates instead of 1000. A behaviour change. [E]
- 11-05, langgraph 1.2.20: "add a strict resume mode that refuses stale interrupt answers" and "give each interrupt() in a task its own id"; sdk 0.4.13 "add cancel_reason to Run"; 11-06 `strict_resume` on runs. [Q]
- 12-14, checkpoint 4.4.0: "add transcript storage to the saver interface". [Q]
- 12-16, langgraph 1.3.4: "deprecate `step_timeout` on `invoke()` and `stream()`". [Q]
- LangSmith, 11-30 to 12-14: env vars marked secret or plain; custom hostnames on Azure and GCP; older stream endpoints deprecated; v1 API removal moved to 2027-02-15; sandbox callback keys on their own JWKS. [E]

**Does that Karakuri does not.** Observed: it refuses a stale answer to an interrupt (1.2.20). Karakuri has the same ground as Phase 50 in `docs/roadmap.md`, planned. It records why a run was cancelled (`cancel_reason`); Phase 37 (completed) covers stopping a run, and whether it stores a reason was not checked. A hosted deployment service with custom hostnames: nothing read about an equal in Karakuri's README.

**Does that it does not.** Inferred, from absence in what was read: nothing read about authority bounds written into the request, provenance on observations, or standing objectives with success criteria. It has cron jobs, which are schedules, not objectives.

**Complaints.** Observed: langchain-ai/langgraph #3716, "SSL error: bad length" on Postgres checkpoint writes. Open, opened 2025-03-06, updated 2026-08-17, 53 comments, 12 thumbs-up. PARTIAL read: about 20 comments verbatim (March to May 2025), then a summary; the summary counted 34 comments against 53 in the metadata, and that was not reconciled. One user: "making it almost impossible to build prod systems as connections fail seemingly at random" [Q] (2025-07-02, from the summarised part, as the relay quoted it). Another says the cause "is unrelated to LangGraph" [Q]. No maintainer answer was seen. Inferred: a durable store that fails at random removes the reason to have one. It is one old thread and weak evidence of demand today.

A second thread, read IN FULL: #5891, a serialization error (`Send` is not msgpack serializable) when a tool takes an injected store. Opened 2025-08-13, closed as completed 2025-10-08; 7 comments, 21 thumbs-up. A maintainer recommended "using runtime as opposed to the annotated injected args" [Q] and pointed to a fix in `create_agent`. It is older than the window.

**When nothing has happened.** Observed, interrupts page: "Graph waits indefinitely until you resume execution with a response." [Q] Nothing read says a model is called while it waits. On resume, the node runs again from its start, "so any code before the [interrupt] runs again" [Q]; a model call placed there is paid twice. Observed, cron page: each firing sends "the same input" [Q] to a thread, and the page warns "Otherwise you could rack up unwanted API charges to the LLM!" [Q] (the relay gave the warning without the sentence before it). Inferred: a schedule runs the graph whether or not anything changed, so any model call in the graph happens every time. Nothing read describes a check for change first. Karakuri's Phase 20 makes no model call when nothing changed (per the item 2 table of part 2).

### (b) Temporal, durable execution used for agents

**Covered.** Python SDK releases 1.34.0 (2026-09-30) to 1.38.0 (2026-12-09). Server releases 2026-10-12 to 12-18. NOT read: SDK before 09-30 and server before 10-12 (the last report had v1.32.0 of 09-11). Both release lists were long and returned truncated.

**Shipped.** Observed:

- 09-30, SDK 1.34.0: Google ADK integration supports ADK v2; Strands gets durable sandboxes. [E]
- 10-28, SDK 1.35.0: the agent integrations (OpenAI Agents, Google ADK, Google GenAI, LangGraph, LangSmith, Strands, Deep Agents) moved to separately versioned packages; a determinism change marked breaking for Google ADK. [E]
- 11-11, SDK 1.36.0: Python 3.15. [E]
- 12-09, SDK 1.38.0: "Added time skipping for schedules" in the test environment. [Q]
- 12-17, server v1.33.0: "Workflows and CHASM (V2) Schedules can advance their own virtual clocks while idle, so tests can skip long waits." [Q] Pre-release, off by default. Standalone Nexus Operations in public preview. [E] No AI-specific server feature was seen in the part read.

**How it describes agents.** "Orchestrate reliable, long-running, and human-in-the-loop agents." [Q]

**Does that Karakuri does not.** Observed: maintained integrations with several agent frameworks; a test clock that skips long waits. Nothing read about either in Karakuri's README; no roadmap phase for a skipping test clock was found by a keyword search, which is not proof. Durable execution itself is not a gap: Karakuri uses Restate (README, Phase 11, completed).

**Does that it does not.** Inferred, from absence in what was read: no authority bounds, provenance, or success criteria checked by the engine. Temporal runs the steps; deciding whether the goal was met is left to the application.

**Complaints.** Observed: temporalio/sdk-python #1894, large LangGraph state over the activity payload limit, which terminated the workflow. Closed as completed; opened 2026-09-22, closed 09-29; 4 comments, 0 reactions. Read IN FULL. A community user warned that the plugin sends each node's full state as activity input, so history grows roughly with the square of the transcript (about 27 MB at 30 nodes, their own figure), and later announced their own plugin. A maintainer: "I would recommend using Temporal's External Storage feature to resolve the size limit error" [Q], plus a custom driver. Inferred: replayed history makes agent context a storage cost. One thread with no reactions is weak demand evidence.

**When nothing has happened.** Observed, timers page (updated 2026-07-07): "Workers consume no additional resources while waiting for a Timer to fire". [Q] Signals and schedules are not covered by that page. Inferred: the engine itself calls no model; whether a scheduled agent workflow calls one on an empty firing is up to its code. Nothing read describes a built-in check for change.

### (c) OpenAI Codex and the OpenAI Agents SDK

**Covered.** Agents SDK releases 2026-06-19 to 08-14 (NOT read: 06-06 to 06-18). With the last report this leaves only those 13 days open since 06-06. Codex: only two releases between 06-26 and 12-03 were read, 0.150.0 (26 Aug) and 0.160.0 (01 Oct); the pages showed no year (2026 is inferred) and no stable or pre-release label. The rest of that window was NOT read.

**Shipped, Codex.** Observed:

- 26 Aug, 0.150.0: "Reference other Codex tasks with `@` mentions, and ask agents to read, create, or message tasks from the terminal." and "New `Interrupt` hooks can run commands or MCP handlers when an active top-level turn is interrupted." [Q]
- 01 Oct, 0.160.0: "Start sessions outside a project with workspace defaults when policy permits, and restore saved permissions when resuming." [Q]
- 2026-12-04, 0.174.0: "Start a Cloud chat with `codex --cloud`"; "`/status` opens a tabbed report with live usage, rate limits, and the active chat's confirmed permissions." [Q]

**Shipped, Agents SDK.** Observed:

- 06-19 and 06-24, 0.17.6 and 0.17.7: tool input guardrails that run before approval. [E]
- 07-11, 0.18.2: "add hosted multi-agent beta support". [Q]
- 07-17, 0.18.3: "make task and turn tracing spans configurable". [Q]
- 07-27, 0.19.0: programmatic tool calling, where a model writes code that coordinates tools. [E]
- 07-29, 0.19.1: "support native host paths in path grants" in the sandbox. [Q]
- 08-11, 0.20.0: a new default model; a possibly breaking MCP dependency change. [E]

**Does that Karakuri does not.** Observed: guardrails on tool input before an approval is asked; code written by the model to call several tools in one step; agents that message other tasks; hooks on interrupt. Nothing read about these in Karakuri's README, and a keyword search of the roadmap showed no phase named for them, which is not proof. Inferred: tool calling from code is worth a look for the owner's goal, because it may cut model calls. Nothing read measures that.

**Does that it does not.** Inferred, from absence in what was read: nothing read about standing objectives judged against success criteria, or provenance on observations. Codex has permissions and the SDK has approvals, so authority itself is not a difference in kind.

**Complaints.** Cited from part 2, both PARTIAL reads: openai/codex #14593 "Burning tokens very fast" (307 reactions, 630 comments, closed as completed, about 54 comments read) and #59060, the agent that did what was not asked (3492 reactions, mostly laughs; 440 comments, 23 read verbatim).

Agents SDK, read IN FULL: openai/openai-agents-python #378 "human-in-the-loop", a request for approval before a tool runs. Opened 2025-03-28; closed as not planned by a stale bot 2025-06-16; 8 comments, 14 thumbs-up. The one maintainer reply: "please search the closed issues for human in the loop for some ideas" [Q]. Users proposed their own confirmation step or a hook. It is an old feature request, and the releases above show approval work since (tool input guardrails), so it is history, not a current gap. Karakuri has checkpoints for this.

**When nothing has happened.** Observed, Agents SDK human-in-the-loop page: "execution pauses"; its timed-wait example says "The worker can exit while your app waits." and, for a timer that fires early, "Skip the model call." [Q] That is example code, not a general guarantee. Codex scheduled tasks page: partly read; nothing read says whether a run with nothing to do calls a model. Inferred: a scheduled Codex run is a saved prompt, so it calls a model each time it fires. This is not confirmed.

### Still thin (part 3)

- LangGraph releases 2026-06-26 to 10-11 and 11-13 to 12-11; LangSmith changelog before 11-09.
- Temporal SDK before 09-30 and server before 10-12; other language SDKs.
- Codex releases in the window, apart from 0.150.0 and 0.160.0; Agents SDK 06-06 to 06-18.
- Threads read in full are few and weak: LangGraph #5891, Temporal #1894, Agents SDK #378; two are from 2025. LangGraph #3716 and the Codex threads are partial. No Codex thread was read in full.
- Codex idle behaviour not confirmed. No vendor pricing read for waiting or scheduled runs.
- "Does not" lines rest on what was read and on keyword searches, not on a code review of Karakuri.

### Sources (part 3)

All read 2026-12-26 through a web-fetch subagent.

| URL | Kind | Form | Grade |
|-----|------|------|-------|
| github.com/langchain-ai/langgraph/releases | Primary | Full page 1, 10 entries | [Q]/[E] |
| api.github.com/repos/langchain-ai/langgraph/releases?per_page=30&page=2 | Primary | Truncated | [Q]/[E] |
| docs.langchain.com/langsmith/changelog | Primary | Truncated | [E] |
| docs.langchain.com/langsmith/cron-jobs | Primary | Full | [Q] |
| docs.langchain.com/oss/python/langgraph/interrupts | Primary | Full | [Q] |
| api.github.com/repos/langchain-ai/langgraph/issues/3716 and /comments | Primary | Partial | [Q]/[E] |
| api.github.com/repos/langchain-ai/langgraph/issues/5891 and /comments | Primary | Full | [Q]/[E] |
| api.github.com/repos/openai/openai-agents-python/issues/378 and /comments | Primary | Full | [Q]/[E] |
| api.github.com/repos/temporalio/sdk-python/releases | Primary | Truncated | [Q]/[E] |
| api.github.com/repos/temporalio/temporal/releases | Primary | Truncated | [Q]/[E] |
| temporal.io/solutions/ai | Primary (vendor claims) | Full | [Q] |
| docs.temporal.io/workflow-execution/timers-delays | Primary | Full | [Q] |
| api.github.com/repos/temporalio/sdk-python/issues/1894 and /comments | Primary | Full | [Q]/[E] |
| github.com/openai/openai-agents-python/releases (page 4 and nearby) | Primary | Extract | [Q]/[E] |
| github.com/openai/codex/releases/tag/rust-v0.150.0, v0.160.0, v0.174.0 | Primary | Extract | [Q] |
| learn.chatgpt.com/docs/changelog?type=codex-cli | Primary | Truncated, window not reached | [N] for the window |
| learn.chatgpt.com/docs/automations?surface=app | Primary | Truncated | [E] |
| openai.github.io/openai-agents-python/human_in_the_loop/ | Primary | Full | [Q] |
<!-- p3:end -->
<!-- p4:start -->
### Part 4: three more products

All web pages were read on 2026-12-26 through web-fetch subagents. Long pages came back cut off, partly as a model's summary. A summary is graded [E]. Nothing was tested.

### (d) PagerDuty agents (SRE Agent, also called Paige)

**Covered.** Release notes, newest text verbatim from 2026-12-21 back to about 06-08, so the window is covered on the page. Only the AI-related entries were reported; this is not the full list.

**Shipped.** Observed, dates from the page, text paraphrased [E]:

- 06-30: SRE Agent connectors and tools GA, over 20 connectors, "via MCP or API" [Q].
- 07-31: start the agent from Incident Workflows (GA); put it on escalation policies (Early Access).
- 08-27, 09-15, 09-21: Sentry connector, GitHub code tool, SRE Agent Skills, all GA.
- 10-20: admins choose which AI agents each team can use. 10-22: AI incident communications GA; status page drafts are reviewed by a person.
- 11-19: the agent on escalation policies GA, on call as a virtual responder. 11-23: PagerDuty MCP server GA.
- 12-10: Trace Summary and incident attachments (Early Access). 12-11: agent profiles and permissions (Early Access). 12-21: the agent in MS Teams GA.

**Does that Karakuri does not.** Observed: the agent sits on an on-call escalation policy; it starts "the moment an incident triggers" [Q]; per-service memory that users can view, update or redact. Nothing read about an equal in Karakuri's README, and Karakuri's code was not searched for these.

**Does that it does not.** Inferred, from absence: the SRE Agent page lists read and note tools only, and describes recommending, not executing. Karakuri executes actions under authority bounds and checkpoints. Nothing read about provenance or self-hosting of the agent. Automation Actions can run remediation from Event Orchestration with no person pressing a button; no approval step was found for that path.

**Complaints.** Not read. Two guessed community search URLs returned 404, and no thread was found.

**When nothing has happened.** Not stated. Observed: it is started by incidents, workflows, escalation policies and user requests. It is billed four AI Actions per request or button click [E]. Inferred: with no incident and no request, nothing starts it. This is not confirmed.

### (e) Auth0 for AI Agents (agent identity and authorization)

**Why this one.** Arcade was tried first. Its changelog address led to a single preview release note with no dated history. Auth0 has a long dated changelog and sells agent identity. It is an identity product, not a full governance platform.

**Covered.** Changelog verbatim for 2026-07-01 to 12-22 only in its first part. Entries for July to September came from a model summary. 06-26 to 06-30 was NOT read, and the last 136,370 characters of the page were not read.

**Shipped.** Observed:

- 07-27: Cross App Access for resource applications, open Early Access. [E]
- 07-30: "Agents as Principal" (agent identities) and a Token Vault worker for background agents, Early Access. [E]
- 08-28: Custom Token Exchange GA. 08-31: Cross App Access for requesting apps, Early Access. [E]
- 12-14: metric streams to "any OTLP-compatible endpoint" [Q], API usage metrics only, Early Access.
- 12-18: Workload Federation, Early Access. 12-22: MCP SDKs (Beta) with per-tool scopes. [E]

**Does that Karakuri does not.** Observed, async authorization page: approval pushed to the user's separate device (CIBA), with email as a paid add-on; Token Vault for third-party tokens. Nothing read about either in Karakuri's README.

**Does that it does not.** Inferred: it authorizes an agent's access; it does not run the agent. Objectives, budgets and checks of success are outside what was read.

**Complaints.** Not read.

**When nothing has happened.** Not applicable as far as read: it issues tokens and does not run a model. Inferred from the pages read, not stated by them. The async page says the agent polls `/token` until the user approves; that poll is not a model call, but what the agent does meanwhile is its own code.

**Re-check at execution.** Unknown. The pages say tokens are issued after approval. Nothing read says the grant is checked again when the action runs.

### (f) Claude Code, since 2026-12-06

**Covered.** 12-11 to 12-24, patchily. Releases from 12-06 to 12-10 were NOT read; the bodies of 2.1.346 and 2.1.353 were cut off. Items below are [E] from summaries unless marked [Q].

**Shipped.** Observed:

- 2.1.347 (12-14): auto mode can offer a prompt for a blocked action; stopped subagents no longer restart; a scheduled run that ended with a question no longer shows as completed; MCP tasks for long-running tool calls.
- 2.1.348 (12-15): a command or MCP call the user stopped is not restarted, even after a restart; the usage-limit message no longer repeats on scheduled wakeups.
- 2.1.349 (12-16): "Added subscribing to events from MCP servers (opt-in beta on Pro, Max and Ultra)." [Q]
- 2.1.354 (12-21): `/loop` no longer runs twice with two windows open; `/usage` totals had been 2 to 3 times too high; a setting to ask before file access; several stop fixes.
- 2.1.358 (12-24): auto mode checks an `rm` whose target is not written out.

**Does that Karakuri does not.** Observed: subscribes to events pushed by MCP servers (beta). Whether Karakuri's MCP client does this was not checked. It asks before the first local file is sent to each connector.

**Does that it does not.** Inferred, from absence: nothing read about authority bounds in the request, provenance on observations, standing objectives with success criteria, or an audit export.

**Complaints.** Read IN FULL (body and all 3 comments): #95305, "Claude Code Remote: unsolicited send_later loop drains usage silently for days". Open, marked stale by a bot; opened 2026-09-18, updated 12-16; 0 reactions on the issue. The reporter says the model set up an hourly PR check nobody asked for, which ran about 3.5 days and found no change each time. A second user reports $285.12 over 9.5 days (89 cycles) on an empty draft PR, $248.27 of it cache writes, because the 60-minute delay fell just after the cache expired (their figures and explanation, not verified). Quote from the agent, as that user gives it: "Nothing changed; re-arming silently." [Q] No Anthropic reply. Inferred: this is direct evidence for the owner's rule, call a model only for a decision. It is one small thread, and it concerns the web product, not `/loop` in the CLI.

Also #97074, headless `claude -p` using about 1.8 times more of the 5-hour window than interactive use (the reporter's figure). Open, opened 2026-09-25, updated 12-21; 81 comments, 229 reactions (191 thumbs-up, 38 confused). PARTIAL read: the first 39,898 of 200,716 characters of comments, then a summary up to about comment 47; about 34 unseen. Users' own tests gave ratios of about 1.3 to 2.9. No maintainer reply in the part read. A user asks: "Could Anthropic confirm whether plan usage is weighted by entrypoint?" [Q] Inferred: this matters to Karakuri, which can delegate work to a headless CLI. The claim was not verified.

**When nothing has happened.** Observed, from users in #95305: each scheduled check-in in Claude Code Remote called the model although nothing had changed. For `/loop` and CLI scheduled tasks: nothing read says a check for change runs first. Inferred: a scheduled prompt calls a model each time it fires.

### Capability matrix (2026-12-26)

**O** observed in Karakuri's repository (roadmap status or a file). **V** claimed by the vendor. **?** unknown. † carried from the matrix in the 2026-11-29 report (dated 2026-12-06), not re-read. "p3" is part 3 above. Phase numbers are from `docs/roadmap.md`. A "Completed" status was not tested here.

| Capability | Karakuri | Codex / Agents SDK | LangGraph | Temporal | PagerDuty | Auth0 | Claude Code |
|---|---|---|---|---|---|---|---|
| Standing objectives on a cadence | O: Phase 20 Completed, `internal/feature/reconcile` | ? | V: cron jobs, a schedule not an objective (p3) | V: schedules (p3) | ? | ? | V: `/loop`, scheduled tasks, not objectives |
| No model call when nothing changed | O: Phase 20 (part 2, item 2) | ? (p3: one example skips a call) | ? (no change check read, p3) | ? (engine waits free; workflow code decides, p3) | ? | ? (runs no model, inferred) | ? (users report calls on unchanged check-ins, #95305) |
| Human checkpoint | O: Phases 13.5, 35 Completed | V: approval (p3) | V: interrupts (p3) | V: human-in-the-loop (p3) | V: draft review (10-22) | V: CIBA consent | V: permission prompts |
| Autonomy earned per action | O: `AutonomyRung`, `internal/feature/reconcile/run.go`; Phase 46 Completed | ? | ? | ? | ? | ? | ? |
| Approval re-checked when the action runs | no: Phase 50 **Planned** | V: ownership checked at resume † | V: stale answers refused, 1.2.20 (p3) | ? | ? | ? | ? |
| Stop any run | O: Phase 37 Completed | V: interrupt hooks (p3) | V: `cancel_reason` on runs (p3) | ? | ? | ? (revoke not found) | V: stop fixes, 12-14 to 12-21 |
| Budget per run | O: per objective, Phase 23 Completed | ? | ? | ? | ? (AI Actions are billing credits) | ? | ? (repository monthly limit in Code Review only) |
| Provenance of third-party text | O: Phase 27 Completed | ? | ? | ? | ? | ? | ? |
| Audit log and evidence export | O: Phase 31 Completed, `internal/feature/audit/export.go` | ? | ? | V: principal attribution † | V: run log for Automation Actions only | V: tenant logs, log streams | ? |
| Durable resume | O: Phase 11 Completed | V: resume on another worker † | V: checkpoints (p3) | V: durable execution (p3) | ? | ? | V: resume fixes |
| MCP client and server | O: Phases 28, 33 Completed | ? (dependency change only, p3) | ? | ? | V: server GA 11-23; connectors via MCP | V: SDKs to secure MCP servers (Beta) | V: client; server ? |
| OpenTelemetry GenAI | O: Phase 29 Completed, `internal/platform/observability/spans.go`; Phase 52 **Planned** | V: OTel traces †; GenAI names ? | ? | ? | ? (AI trace data pulled over MCP) | V: OTLP usage metrics only; GenAI ? | V: OTel export; GenAI names ? |
| Self-hosting | O: Phase 5 Completed, `deploy/Chart.yaml` | ? | ? | V: open server releases (p3) | ? (self-hosted runbook runner only) | ? | ? |

Inferred: in four rows no vendor is shown to have the thing in what was read: earned autonomy, provenance, budget per run, and no call on no change. That is not proof that no product has them. The one clear gap on Karakuri's side is Phase 50, re-checking an approval, which LangGraph now claims for interrupt answers.

### Still thin (part 4)

- PagerDuty: no community thread; agent profiles and permissions page and AI Actions cost table not read; only AI entries of the release notes reported.
- Auth0: 06-26 to 06-30 not read; July to September from a summary; no thread; revoke, re-check and self-hosting unanswered. No full governance platform was read.
- Claude Code: 12-06 to 12-10 not read; most entries are summaries; #97074 is a partial read.
- Many matrix cells are "?". Codex, LangGraph and Temporal were not re-read for rows part 3 did not ask about.
- Karakuri's cells rest on roadmap status and file names. The files were not reviewed.

### Sources (part 4)

All read 2026-12-26.

| URL | Kind | Form | Grade |
|-----|------|------|-------|
| docs.pagerduty.com/get-started/release-notes | Primary | Extract (first ~40k verbatim) | [E] |
| docs.pagerduty.com/ai-automation/advance/sre-agent | Primary | Full | [Q]/[E] |
| docs.pagerduty.com/ai-automation/automation/automation-actions | Primary | Extract | [E] |
| pagerduty.com/whats-new/ | Primary (marketing) | Undated | [E] |
| releases.arcade.dev/preview/ | Primary | Full, one release | [E] |
| auth0.com/changelog | Primary | Extract, truncated | [Q]/[E] |
| auth0.com/ai/docs/intro/asynchronous-authorization | Primary | Full | [Q] |
| auth0.com/ai/docs/intro/token-vault | Primary | Full | [E] |
| auth0.com/docs/deploy-monitor/logs | Primary | Full | [Q] |
| api.github.com/repos/anthropics/claude-code/releases (pages 1, 2) | Primary | Extract, truncated | [Q]/[E] |
| api.github.com/repos/anthropics/claude-code/issues/97074 and /comments | Primary | Partial | [Q]/[E] |
| api.github.com/search/issues (to reach #95305's body) and /issues/95305/comments | Primary | Full for #95305 | [Q] |
<!-- p4:end -->

## Technical frontier

<!-- p5:start -->
Date read for every source: 2026-12-26. Every web page came through a fetch agent. [Q] below means the agent reported the text as verbatim page text. [E] means summary or paraphrase. This does not repeat part 5 of discovery-2026-11-29. It closes three of its gaps: provider capabilities, the OTel GenAI repository, and agent identity. Nothing was built or run.

### 1. Model and provider capabilities

**Anthropic.**
- Prompt caching (https://platform.claude.com/docs/en/build-with-claude/prompt-caching). [Q] A 5-minute cache write costs 1.25x base input and a 1-hour write 2x. A read costs 0.1x, with exceptions: 0.05x for Opus and Sonnet 5.6/5.5, 0.025x for Fable and Mythos 5.x. The default lifetime is 5 minutes, refreshed on each use. `"ttl": "1h"` sets one hour. The minimum prompt is 512 tokens for the 5.5 and 5.6 models named there. Usage fields include `cache_read_input_tokens` and `cache_creation_input_tokens`.
- [E] `input_tokens` counts only tokens after the last cache breakpoint. Total input is `cache_read_input_tokens + cache_creation_input_tokens + input_tokens`. The end of this page (28,163 characters) was not read.
- Context editing (https://platform.claude.com/docs/en/build-with-claude/context-editing). Beta, header `context-management-2025-06-27` [Q]. It can clear old tool results and old thinking blocks. [Q] Clearing tool results invalidates the cached prefix. [E] The default trigger is 100,000 input tokens and keeps 3 tool uses.
- Compaction (https://platform.claude.com/docs/en/build-with-claude/compaction, overview only). [Q] On demand, or at a token threshold you set. On demand uses `compact-2026-09-04`. The sub-pages were not read. The context-editing summary names a different identifier (`compact_20260112`); which is current is not checked.
- Batches (https://platform.claude.com/docs/en/build-with-claude/batch-processing). [Q] All usage is charged at 50% of standard prices. A batch holds 100,000 requests or 256 MB, expires after 24 hours, and keeps results for 29 days.

**OpenAI.** All [E] unless marked.
- Prompt caching (https://developers.openai.com/api/docs/guides/prompt-caching). On by default. Cached input is discounted up to 95%. For GPT-5.6 and later a read is 0.1x (0.05x on five models), a write 1.25x for a 30-minute lifetime and 2.5x for 12 hours. Reads are in `usage.input_tokens_details.cached_tokens`; writes in `cache_write_tokens` beside it [Q].
- Compaction (https://developers.openai.com/api/docs/guides/compaction). Server-side at a `compact_threshold`, by an explicit trigger item, or through `POST /v1/responses/compact`. The compacted item is encrypted.
- Batch (https://developers.openai.com/api/docs/guides/batch). 50% cheaper, a 24-hour window only, up to 50,000 requests and 200 MB.

**Maturity.** Caching and batch are shipped by both providers read. Compaction is shipped by both, with different interfaces. Context editing is one vendor's beta.

**Observed in this repository.** `internal/platform/llm/claude_cli.go:106` sets tokens used to `InputTokens + OutputTokens`. A grep of that file found no cache field. A grep of `internal/**/*.go` for `cache_read`, `cache_creation`, `cached_tokens` and `CachedInput` matched nothing.
**Inferred.** If the CLI's `input_tokens` follows the API's meaning, Karakuri counts almost none of a cached prompt, so token totals and budgets are far too low. The CLI's response shape was not checked.
**What it would let Karakuri do.** Price each standing objective with cached, written and uncached input apart. Send work that can wait a day through batch at half price. No product in this report was checked for the first, so no claim that nobody does it.
**Proved wrong if** a captured CLI reply shows `input_tokens` already includes cached tokens, or cached tokens are a small share of real runs.

### 2. Research

**2a. "Beyond Compaction: Structured Context Eviction for Long-Horizon Agents"** (arXiv 2606.11213v1, https://arxiv.org/html/2606.11213). Two authors. The fetched header reads 01 May 2026, which does not fit a 2606 identifier; not resolved.
- Read as page text: abstract, sections 1, 3, 4.1 to 4.4, 5, 6.1 to 6.3 and part of 6.4. Extract only: the rest of 6.4, 7, 8. No number below comes from the extract.
- Method: the agent marks its work as exploration or action episodes and says which actions depend on which exploration. Past a token budget, a fixed policy with no model call removes old episodes in dependency order.
- The authors' numbers, budget 80,000 tokens, against an uncapped baseline: Terminal Bench 2.0 68.25% vs 68.40% (n=5); SWE Bench Lite sample 43.00% vs 40.00% (n=3); Recovery Bench 66.80% vs 69.75%; LongCLI 20.00% vs 20.00%. They report inference cost 20 to 70% lower.
- Limits they state: first release; one model (GPT-5.4); the two arms use different protocols; a missed dependency can evict needed work; eviction can make caching net-negative in the worst case.
- Maturity: preprint. For Karakuri: a loop that knows its own steps could drop old ones without paying for a summary call. Proved wrong if, on Karakuri transcripts with caching on, eviction costs more than it saves, or pass rate falls.

**2b. "Reliable Weak-to-Strong Monitoring of LLM Agents"** (arXiv 2508.19461v1, 2025-08-26, https://arxiv.org/html/2508.19461v1). Seven named authors and a team.
- Read as page text: abstract, sections 1 to 4 (method and results) and the start of section 5 (related work). Not read as page text: section 6 (limitations), section 7 and the appendices. Math was garbled in places, so only prose statements are used.
- Results, sections 4.2 to 4.5, the authors' own [Q]: with unaware agents every scaffold reaches AUC "≥0.9"; under evasion strategies some baseline AUCs fall below 0.5; the hybrid scaffold gives the best AUC; weak monitors reach AUC "exceeding 0.85 against all agents"; human escalation raises TPR at FPR 0.01 "from 20.6% to 36.2%". Setup: 32 tasks, 20 rollouts per agent per task.
- Note: a TPR of 36.2% still misses most attacks at that false positive rate (inferred).
- Method: monitor red teaming. A monitor is attacked by agents that hide a side task, with agent and monitor awareness varied. Measured by AUC-ROC and true positive rate at a 0.01 false positive rate.
- The authors' numbers: sending only pre-flagged cases to humans raised the true positive rate "by approximately 15% at FPR = 0.01". With their hybrid scaffold, they say, a weak monitor can watch a stronger agent reliably, and with a plain one it cannot.
- Limits: offline monitoring only; the red team has API access only. The page's appendix contains text aimed at manipulating a monitor. It was treated as data.
- Maturity: preprint, later listed in ICLR 2026 proceedings according to a search result not opened; not relied on. For Karakuri: a cheap reviewer flags, the human reads only flagged cases, and the reviewer is tested with planted misbehaviour before auto-merge is trusted. Proved wrong if planted defects in Karakuri diffs are caught no better with a scaffold than without.

### 3. Protocols and standards

**3a. OpenTelemetry GenAI** (https://github.com/open-telemetry/semantic-conventions-genai).
- [Q] `invoke_agent` (docs/gen-ai/invoke-agent.md) and `execute_tool` (execute-tool.md) spans are both **Development**, not Stable.
- [Q] The inference span (docs/gen-ai/registry/spans/gen_ai.client.inference.md) has `gen_ai.usage.cache_read.input_tokens` and `gen_ai.usage.cache_write.input_tokens`, both Development. About the first 40% of that page was page text.
- [E] Release v0.1.0 (21 Nov; year not shown) removed both cache attributes from the internal `invoke_agent` span and renamed `cache_creation` to `cache_write`. It is the one release the releases page showed.
- [E] The input token count includes cached tokens. Anthropic's `input_tokens` does not (section 1), so an adapter must add the three fields.
- Maturity: draft, 0.x. Karakuri emits `gen_ai.usage.input_tokens` (`internal/core/telemetry/genai.go:10`, `internal/platform/agent/factory.go:90`). It would let an operator see cache hit share per objective in their own dashboard. Proved wrong if their backends ignore these attributes.

**3b. MCP.** [Q] The current revision is still 2026-07-28 (https://modelcontextprotocol.io/specification/versioning). The draft changelog (https://modelcontextprotocol.io/specification/draft/changelog) lists five undated items: a client ID metadata document reference moved to `-03`; `outputSchema` does not apply when `isError` is true; `resources.listChanged` also covers templates; optional `_meta` restored; two `JSONValue` schema fixes. Last cycle counted two. Maturity of the draft: unreleased. Nothing here enables something new. It would matter if Karakuri validates `outputSchema` on error results; not checked.

**3c. A2A** (https://github.com/a2aproject/A2A/releases). Latest is v1.0.1, 2026-05-26; v1.0.0 was 2026-03-12 with breaking changes [E]. Nothing newer is shown. Maturity: a released 1.0 standard; how widely adopted was not measured. It would let another system hand Karakuri a task without a Karakuri client. Proved wrong if no user or target system asks for it.

**3d. Agent identity** (https://datatracker.ietf.org/doc/draft-ietf-wimse-aims/). `draft-ietf-wimse-aims-01`, "AI Identity Management System", 2026-11-02. **Adopted** by the WIMSE working group, informational, replaces `draft-klrc-aiagent-auth` [Q]. [Q] It "proposes best practices for authentication and authorization of AI agent interactions", building on WIMSE and OAuth 2.0 and defining no new protocol. Only the start of the draft page was page text; the body was not read. Maturity: draft. It could let each Karakuri run carry a short-lived workload identity, so a target system sees which run acted and for whom. Proved wrong if the draft's body does not cover delegation from a person, or target systems accept no such token.

### Candidate frontier bets (part 5)

1. **Count cached tokens and report them apart.** Sources: Anthropic prompt caching page; OTel inference span registry. Wrong if a captured CLI reply already includes them in `input_tokens`. First step, 2 hours: capture one real reply and compare the fields with the recorded total. Kill if the gap is under 10%.
2. **Test the reviewer with planted defects before trusting it.** Source: arXiv 2508.19461. Wrong if the reviewer's catch rate does not change with its scaffold. First step, 1 day: plant 10 defects in past diffs and count catches and false flags. Kill if catch and false-flag rates cannot be told apart on 10 more clean diffs.
3. **Evict finished steps from context without a model call.** Source: arXiv 2606.11213. Wrong if lost cache reads cost more than the tokens removed. First step, 1 day, offline: replay 5 long transcripts and price both ways. Kill if the saving is under 20%.

Not a bet: batch for deferred work (the price is documented, but no Karakuri work that can wait 24 hours was measured); agent identity (body not read).

### Still thin (part 5)

- Anthropic: the end of the caching page, both compaction sub-pages, and the pricing pages of both providers.
- Paper 2b's limitations section and appendices.
- The OTel registry pages for `invoke_agent` and `execute_tool` were not opened.
- The body of the IETF draft. The A2A release notes as page text.
- No paper found on event-triggered model calls. One search is not evidence there is none.
- The CLI's token fields were read in the parsing code, not in a captured reply.

### Sources (part 5)

All read 2026-12-26.

| Source | Primary or secondary | Full text or extract | Grade |
|---|---|---|---|
| https://platform.claude.com/docs/en/build-with-claude/prompt-caching | primary | page text to 39,919 of 168,082 characters, then summary; end not read | Q, E |
| https://platform.claude.com/docs/en/build-with-claude/context-editing | primary | part page text, then summary | Q, E |
| https://platform.claude.com/docs/en/build-with-claude/compaction | primary | full overview page | Q |
| https://platform.claude.com/docs/en/build-with-claude/batch-processing | primary | part page text, then summary | Q, E |
| https://developers.openai.com/api/docs/guides/prompt-caching | primary | part page text, then summary; paraphrased | E |
| https://developers.openai.com/api/docs/guides/compaction | primary | full, paraphrased | E |
| https://developers.openai.com/api/docs/guides/batch | primary | full, paraphrased | E |
| https://arxiv.org/html/2606.11213 | primary | page text to part of 6.4, then summary | Q, E |
| https://arxiv.org/html/2508.19461v1 | primary | page text to the start of section 5; section 6 on not read as page text | Q |
| https://github.com/open-telemetry/semantic-conventions-genai (invoke-agent.md, execute-tool.md, client-inference.md) | primary | extract with quoted status lines | Q, E |
| .../docs/gen-ai/registry/spans/gen_ai.client.inference.md | primary | about 40% page text | Q |
| .../releases | primary | extract | E |
| https://modelcontextprotocol.io/specification/draft/changelog | primary | page text with quoted items | Q, E |
| https://modelcontextprotocol.io/specification/versioning | primary | page text | Q |
| https://github.com/a2aproject/A2A/releases | primary | extract | E |
| https://datatracker.ietf.org/doc/draft-ietf-wimse-aims/ | primary | start as page text, rest summary | Q, E |
<!-- p5:end -->

## Governance and buying criteria

<!-- p6a:start -->
This is not legal advice. Nobody qualified in law has checked it. Read on 2026-12-26. Grades: [Q] the page's own words, [E] extract or paraphrase, [N] not read. EU AI Act quotes are short segments returned by a fetch agent, not the whole paragraph.

### EU AI Act (Regulation (EU) 2024/1689)

Observed:

- Dates, from the Commission's AI Act Service Desk page for Article 113, which says it follows the consolidated text of 27 July 2026 [E]. General application: 2 August 2026. Chapters I and II: 2 February 2025. High-risk rules (Chapter III, Sections 1 to 3) for Article 6(2) and Annex III systems: 2 December 2027. For Article 6(1) and Annex I systems: 2 August 2028.
- The last two dates were changed by an adopted amendment, the "AI Omnibus". The Commission says it entered into force on 27 July 2026 and gives "Rules apply starting 2 December 2027" [Q]. The amending regulation's number was not confirmed, and its text was not read [N].
- Article 12(1): high-risk systems "shall technically allow for the automatic recording of events (logs) over the lifetime of the system." [Q]
- Article 14(4)(b) asks that overseers can "remain aware of the possible tendency of automatically relying or over-relying on the output" [Q]. Article 14(4)(e): "to intervene in the operation of the high-risk AI system or interrupt the system through a 'stop' button" [Q]. Article 14(5) asks for verification by two people, for Annex III point 1(a) (biometric identification) only, with exceptions [E].
- Article 26 was read only from an unofficial site (artificialintelligenceact.eu), and only in part. 26(2): deployers "shall assign human oversight to natural persons who have the necessary competence, training and authority" [E, secondary]. 26(5): monitor, inform, suspend on risk, report serious incidents [E, secondary]. 26(6): deployers keep the automatically generated logs; **the minimum period was not read** [N]. 26(7): employers inform affected workers [E, model summary]. 26(11) was seen only as a fragment [N].

Inferred: these articles bind providers and deployers of **high-risk** systems. Annex III and Article 6 were not read. A Commission summary page lists critical infrastructure safety components, employment, essential services and other areas [E]. An agent that runs software operations is probably not high-risk on that list. So for most Karakuri uses these articles bind nobody. They would bind a user who puts Karakuri inside a high-risk use, as deployer (Article 26) or provider (Articles 12, 14). Whether Karakuri's authors would be a provider was not examined.

### A procurement or security-review questionnaire

The task of finding a real questionnaire about agents, with evidence that buyers use it, was **not met**.

- Cloud Security Alliance, AI Controls Matrix v1.1, released 06/22/2026 [Q]. The page says the download includes the AI-CAIQ, and that "These questions can guide organizations in performing a self-assessment or an evaluation of third-party vendors." [Q] The word "agent" was not found in the fetched page. The questions themselves were not read [N]. No buyer or usage figure is shown.
- Okta, "How to evaluate an AI agent identity layer", 14 August 2026. A vendor's checklist, identity only. Questions include "What is the maximum credential lifetime in a default configuration?" and "Can access be revoked across connected systems?" [Q]. No independent sign that buyers use it.

### NIST

NCCoE concept paper, "Accelerating the Adoption of Software and AI Agent Identity and Authorization", draft, February 2026, comments closed 2 April 2026. Pages 1 to 9 of the PDF were read [Q]; the appendix was not. It is a proposal for a project. It requires nothing.

- Its areas of interest include: "Link specific user identities to AI agents or software systems to support effective delegation controls"; "Link specific AI agent and software systems actions to the identity of the non-human entity"; and "Track and maintain provenance of user prompts and data input sources".
- It asks as open questions: "How can we ensure that agents log their actions and intent in a tamper-proof and verifiable manner?" and "How do we ensure non-repudiation for agent actions and binding back to human authorization?"

The AI RMF itself was not read [N].

### FSB, 15 October 2026

The PDF that part 1 could not read was readable this time: the fetch saved it and pages were opened directly. Read: front matter, pages 1 to 4 and 49 to 52. The rest, including documentation (section 2.3) and third-party risk, was not read.

- Status: the practices "do not constitute a binding international standard" (p.2) [Q].
- Sound Practice 10: "appropriate and effective human oversight relevant to the materiality, risk, autonomy, complexity and explainability of different AI use cases" (p.49) [Q].
- It lists tracking "when humans override AI recommendations" (p.50), and a "kill switch" to "halt or constrain AI operations" (p.51) [Q].
- For agents it gives "setting clear, risk-based triggers for when an agent must seek human approval, confirmation or review" and "prohibiting agents from taking certain actions" (p.52) [Q].
- It tells institutions to ask how far a third-party system "has been designed to enable effective and meaningful human oversight" (p.50) [Q].

### Requirements against what Karakuri can show

"Binds" is inferred in every row. "Shows" means a file or README line opened in this pass, not a test run.

| Requirement | Source | Applies from | Karakuri can show | Missing | Binds |
|---|---|---|---|---|---|
| Automatic event logs over the system's lifetime | AI Act 12(1) [Q] | 2 Dec 2027 (Annex III); 2 Aug 2028 (Annex I) | Escalations write an audit row (`README.md:61`); row fields include agent, capability, confidence, approver (`internal/feature/audit/export.go:122`) | Not checked that every event 12(2) names is recorded | A provider of a high-risk system; neither for other uses |
| Deployer keeps the logs | AI Act 26(6) [E, secondary]; period [N] | As above | Floor of 183 days, pruning off by default (`config/default.yaml:261`, `:265`); export of a closed window (`README.md:520`) | The required period is unread, so 183 days cannot be called enough | User, if deployer of a high-risk system |
| A person can intervene and stop it | AI Act 14(4)(e) [Q]; FSB p.51 | As above; FSB is not binding | Stop route (`internal/api/server.go:451`), `Stop` takes principal and reason (`internal/feature/loop/stop.go:98`); Phase 37 Completed (`docs/roadmap.md:4035`) | Revoking one agent's authority while the process runs: not checked. No stop was tried in this pass | 14: provider of high-risk; FSB: advice to financial users |
| Named people oversee, and approvals are recorded | AI Act 26(2) [E, secondary]; FSB p.49 to 52 | As above | Checkpoint decision holds approver and note (`internal/core/checkpoint/checkpoint.go:131`) | The export cannot show who operated the account (`README.md:525`); no record of the approver's competence or training | User |
| Triggers for approval; forbidden actions | FSB p.52 [Q] | Not binding | `AuthorityBounds`: action cap, approval list, confidence threshold (`internal/core/agent/agent.go:37`) | Value or irreversibility triggers were not looked for | Neither (advice to financial users) |
| Guard against over-reliance; review whether overseers are effective | AI Act 14(4)(b) [Q]; FSB p.50 | As above | Judge-to-human agreement measure (`README.md:68`), which says agreement is not correctness | Nothing seen that measures the quality of a human's review | User and provider of high-risk |
| Two-person verification | AI Act 14(5) [E] | As above | Nothing looked for | Not checked | Neither, unless biometric identification |
| Provenance of prompts and input sources | NIST concept paper [Q] | Never; a draft | Third-party trust marking (`internal/core/environment/environment.go:66`), used at observe, act and verify (`internal/feature/loop/observe.go:55`, `act.go:423`, `verify.go:293`) | It marks who wrote a payload. It is not a full trail of each prompt's sources | Neither |
| Actions linked to agent and human identity | NIST concept paper [Q] | Never; a draft | `agent_id` and `approver` on audit rows (`internal/feature/audit/export.go:122`) | A cryptographic agent identity: not looked for | Neither |
| Tamper-proof, verifiable logs; non-repudiation | NIST concept paper, open question [Q] | Never; a draft | Same bytes for a window while rows are retained (`README.md:521`) | A search of `internal/feature/audit` and `internal/platform/storage` for signature, hash chain, HMAC and tamper found nothing. Repeatable bytes do not prove rows were not changed | Neither |

Inferred, as buying criteria: stop, approval triggers, a named approver and an exportable log recur across these texts. Tamper evidence is the clearest thing a reviewer could ask for that was not found. No buyer was seen asking for any of it.

### Still thin (part 6, governance)

- No real agent questionnaire with buyer use. Next: the AI-CAIQ download; a public-sector AI procurement template.
- AI Act: EUR-Lex returned nothing (HTTP 202). The service desk rate-limited Article 26. Annex III, Article 6 and the amending regulation were not read. 26(6)'s period is unread.
- NIST: AI RMF not read; only the identity concept paper.
- FSB: most of the report is unread.
- Outside the EU, no law was read.

### Sources (part 6, governance)

All read 2026-12-26.

| URL or file | Kind | Full or extract | Grade |
|---|---|---|---|
| https://ai-act-service-desk.ec.europa.eu/en/ai-act/article-113 | Primary (Commission) | Extract | [E] |
| https://ai-act-service-desk.ec.europa.eu/en/ai-act/article-12 and /article-14 | Primary (Commission) | Extract | [Q] short segments |
| https://digital-strategy.ec.europa.eu/en/news/ai-omnibus-enters-force | Primary (Commission) | Extract | [Q] short segments |
| https://digital-strategy.ec.europa.eu/en/policies/regulatory-framework-ai | Primary (Commission summary) | Extract | [E] |
| https://artificialintelligenceact.eu/article/26/ | Secondary | Extract, partly a model summary | [E] |
| https://ai-act-service-desk.ec.europa.eu/en/ai-act/article-26 | Primary | HTTP 429 | [N] |
| https://eur-lex.europa.eu/eli/reg/2024/1689/oj | Primary | HTTP 202, empty | [N] |
| https://cloudsecurityalliance.org/artifacts/ai-controls-matrix-v1-1 | Primary (publisher of the matrix) | Full page; questions not read | [Q] |
| https://www.okta.com/blog/ai/ai-agent-identity-evaluation/ | Primary for the vendor's claim | Full page | [Q] |
| https://www.nccoe.nist.gov/sites/default/files/2026-02/accelerating-the-adoption-of-software-and-ai-agent-identity-and-authorization-concept-paper.pdf | Primary | Pages 1 to 9 | [Q] |
| https://www.fsb.org/uploads/P151026-1.pdf | Primary | Front matter, pages 1 to 4 and 49 to 52 | [Q] |
| `README.md`, `config/default.yaml`, `docs/roadmap.md`, `internal/` files named above | Primary (this repository) | Matching lines | [Q] |
<!-- p6a:end -->

## Feasibility

<!-- p6b:start -->
### Candidate 1: call a model only for a decision, with only what the step needs

Asked for by the owner on 2026-12-26. Code read at `eaff01f`, which is not behind `origin/main`. Nothing was run.

**Measurement.** This pass could **not** read the deployment's audit log or cost records. The planner's read-only database query was not permitted, and the tools here include no `krk`. EB-020 is the known cause for agents. So this report has no count of idle passes and no context size. The only case cited is the EB-016 row (`docs/roadmap.md:7820`): some review passes had only a plan row and a run-end row. That row says the reading of them is thin.

**Which model calls one pass makes.** Observed:

- The cheap tier calls no model. `fingerprint` asks each environment for a snapshot (`internal/feature/reconcile/sense.go:40-86`).
- Each loop iteration calls, in order:
  1. The planner (`internal/feature/loop/reason.go:163`).
  2. Once more after a rate limit (`:173`), or if the reply does not parse (`:205`).
  3. For an agent with the reflexion strategy, a critique (`:332`) and a revision (`:349`). The software pack declares it at `domains/software/agents.go:54`, `:82`, `:123`, `selfimprove.go:522` and `pull_request_review.go:54`.
  4. A revision if the operator chose "modify" (`:441`).
  5. After the actions, one judge call for each criterion with no verifier (`internal/feature/loop/verify.go:147`, `:428`). With no action results it makes no call (`:403-409`).
- Coding-agent actions use a model too, inside the act step. A search of `internal/platform/tools/cliagent/claude.go` for usage, cost and token fields found no usage being read.
- A loop goes on to the next iteration until all required criteria are met (`runner.go:472`), a per-pass ceiling (`:236`), a refusal, a stop or an error, or the iteration cap (default 50, `:146-151`). No exit for an empty plan was seen in the loop body. `stepDecide` was not read.

**Scheduled pass, nothing changed, `has_work` false.** Observed: the planner is still called, with critique and revision for a reflexion agent. When `NextReconcileAt` has passed, the trigger is `schedule` (`run.go:187-193`) and the pass goes on to start a loop (`:209`, `:368`). `has_work` is read only for drift: `movedOnlyToIdle` (`run.go:149-155`) and the first sight of work (`:162-169`). A pause, a loop still open, autonomy `sense`, the cadence floor or quiet hours, the budget and the quota can stop it. `has_work` cannot.

**Which environments report `has_work`.** Observed: three. Discovery trigger (`domains/software/discovery_trigger.go:119`), delivery work (`delivery_work.go:172`) and handed blockers (`handed_blockers.go:202`). A search of the Go files found no other.

**Which are blind.** A failed snapshot or an empty SHA is blind (`sense.go:45-53`). The three above return an empty SHA when their read fails (`handed_blockers.go:319-325`, `discovery_trigger.go:147-153`, `delivery_work.go:204-211`). The telemetry environment does so with no reader (`selfimprove.go:281-285`). The git, ticket, comms, CLI, verify and shell environments drop the `Observe` error and pass on its version (`environments.go:668`, `:743`, `:823`, `:1267`, `:1452`, `shell_env.go:196`). Which ones are blind on this deployment was not read.

**What the planner is sent.** Observed:

| Part | What is sent | Depends on the objective? |
|---|---|---|
| System prompt (`internal/platform/agent/factory.go`, `buildSystemPrompt`) | One sentence: agent name, strategy, domain | Only on the agent |
| Objective (`buildUserPrompt`; `resolve.go:72-77`) | The whole object as JSON, template constraints added | Yes |
| Plan format instructions (`reason.go:147-151`) | Fixed text | No |
| Notices: third party, blind, resume, blocker (`reason.go:477-640`) | Only when they apply | Yes, and on the pass |
| Observations (`reason.go:522-570`) | Only state keys ending in `_lines`; world state is not serialised | On the world |
| Capability catalogue (`reason.go:653-729`) | All environments, and every capability of the objective's domains with its description | On domains and bound tools, not on the step |
| Memory (`buildUserPrompt`; recall at `observe.go:79-87`) | Only the **number** of entries recalled, not their text | No text sent |

Critique and revision send the whole objective again with the draft. They get no catalogue and no observations (`reason.go:332-356`). The catalogue is sorted for caching (`:663-666`), but it comes after the objective and the observations. **Inferred:** a prefix cache would gain little from that order. The CLI adapter passes no system-prompt or model flag and sets no working directory (`internal/platform/llm/claude_cli.go:36-43`, `:64-78`). **Inferred:** the CLI adds context of its own that Karakuri never sees. Its size was not read.

**What is recorded per call.** Observed:

- A span and metrics with provider, model, agent name, input and output tokens and duration (`factory.go`, `Run` and `recordMetrics`; `internal/platform/observability/otel.go:103-127`). The local NDJSON exporter is on by default (`config/default.yaml:15-23`). No objective, loop or call kind.
- A cost event with twin, objective, provider, model and **total** tokens (`internal/feature/loop/budget.go:106-119`). No loop, call kind or input share. No row for a failed call (`:95-99`), for zero units (`internal/quota/cost.go:86`) or without a twin (`budget.go:67-72`).
- A plan audit row per iteration that reaches act, with loop, iteration, actions and provider (`internal/feature/loop/act.go:47-68`).
- The CLI reply struct reads only `input_tokens` and `output_tokens` (`claude_cli.go:47-55`). **Inferred, not verified:** Anthropic usage reports cache reads and cache writes in separate fields. If the CLI does the same, they are dropped and the recorded context is too small. No CLI reply or vendor page was read.

**Can the two numbers be computed today?**

- Passes that ended with nothing to do: partly. **Inferred:** plan rows with an empty action list could be counted. That counts iterations, not calls. No query was run.
- Context per kind of call: **no.** Nothing seen stores the kind.

**Missing.** A record per call, a gate before the loop, and prompts cut to the step.

**First slice.** One record per call, written by the server where every agent call passes (`factory.go`, `Run`): objective, loop, iteration, kind (plan, retry, critique, revise, judge), bytes of system and user text, and input, cache-read, cache-write and output tokens. A token field the provider did not report is marked unknown, not 0. The caller has to pass the kind in. An operator command sums it. Keep loop IDs out of metric labels. The coding agent's own usage is a separate reader and is not in this slice.

**Second slice.** Start no loop when all of these hold: the trigger is `schedule`, nothing drifted, no environment is blind, at least one reports `has_work`, all that report it say false, and no blocker or cut-off pass waits. Record the outcome as "nothing to decide". Test first that breaking any one condition still starts the loop. This does nothing for the review stream until one of its environments reports `has_work`. Whether a stream has a duty that only the schedule triggers, and that this would lose, was not checked.

**Third, after the first slice has numbers.** Cut the prompt per step: the catalogue and the objective JSON are the first places to look. Their sizes are not known.

**Overlap, so nothing is built twice.**

- **Phase 53** (`docs/roadmap.md:7662`) reads the quota, holds streams and hands off. Its step 4 projects burn from passes, which the record would feed. The part read (steps 1 to 6) does not ask for a kind or a context size per call.
- **EB-016** (#348, open) lets a review pass with nothing to review meet its criterion. The planner is still called. The pull request itself was not opened.
- **EB-020** (`docs/roadmap.md:7824`) has the server hand audit rows to a stream, because an agent has no `krk` session on purpose. So this measurement runs in the server or in an operator command, never in a delegated agent. If a stream later needs the sums, send them through EB-020's channel.

**Could not be verified.** Which provider and model the deployment uses; the CLI's real usage fields; the iteration caps and autonomy levels of the standing objectives; how often any of this happens.

### Three other candidates

Why these three: rank 1 of the needs table has a part with no phase found ("unknown" outcome); the matrix names one clear gap (re-check an approval); the governance half names one thing a reviewer could clearly ask for that was not found (tamper evidence). Cached-token counting, the part 5 bet, is inside candidate 1.

#### Candidate 2: say "unknown" when an action's outcome is unknown

**Exists.** Observed: an action result is a `Success` flag and an `Error` text (`internal/core/environment/environment.go:111-132`). The loop adds `Errored`, "could not be carried out at all" (`internal/feature/loop/act.go:93-103`). A verifier can report inconclusive, and criteria have that state with a reason (`verify.go`, `settleByVerifier`). A stop names the actions that were running (`act.go:207-213`).

**Missing.** Observed: no third value on `ActionResult`. An error from `Act` sets `Errored` (`act.go:264-272`), and a dependency counts as failed on `Errored` or not `Success` (`act.go:505`). **Inferred:** a write whose call timed out or was cancelled after the far side acted is recorded as not successful, so a later pass may do it again. The adapters were not read for this.

**First slice.** One typed field on `ActionResult`, "outcome unknown", set when a write's call ends by deadline or cancellation. The audit row carries it, and the judge's evidence line says UNKNOWN, not FAILED. Test with a fake environment that acts and then returns a deadline error. No automatic retry rule in this slice.

**Could not be verified.** Which write adapters can tell the two cases apart. Whether it has happened on this deployment.

#### Candidate 3: re-check an approval when the action runs (Phase 50, Planned)

**Exists.** The phase has goal, steps and acceptance (`docs/roadmap.md:7482-7546`). Observed at `eaff01f`: a restored loop takes the approved plan and does not observe or reason again (`internal/feature/loop/runner.go:250-260`). The agent definition is chosen once per run start (`runner.go:121`) and its authority is what `stepDecide` reads (`decide.go:92`). The bounds check is one function (`internal/core/agent/limits.go:127`).

**Missing.** A second check between approval and act.

**First slice.** As the phase says: on both approve paths, run the bounds as they are now and stop on a refusal only, with an audit row. No new design is needed.

**Could not be verified.** Whether a running twin's bounds can change between approval and act. The phase says this was not read, and it was not read now. If they cannot, only restored loops benefit.

#### Candidate 4: show that the audit log was not changed

**Exists.** Observed: audit rows carry agent, approver, provider, model and rung (`internal/platform/storage/adapter.go:108-134`), and there is an export (`internal/feature/audit/export.go:122`).

**Missing.** Observed: the row has no hash or signature field (`adapter.go:108-134`). `SaveToolEvent` writes with GORM `Save` (`internal/platform/storage/gorm_storage.go:613-632`). **Inferred:** a second write with the same ID replaces the row. Rows are also deleted by age (`gorm_storage.go:732-735`), so a chain must survive pruning.

**First slice.** Make the write insert-only, so a repeated ID is an error. Check first that no caller relies on overwriting. Then give each export a digest the operator can keep outside the server. A per-row hash chain comes later, if a buyer asks: several writers and pruning make it more than a small change.

**Demand is weak.** The governance half saw no buyer asking. The source is an open question in a NIST draft.

**Could not be verified.** The callers of `SaveToolEvent`; how GORM `Save` behaves here (not run); database-level protections of a deployment.

### Not assessed for feasibility in this cycle

- A rule per risky action beyond Phase 50 (needs rank 2: Phases 35, 46)
- Do only what was asked, including a delegated CLI's own shell (rank 3)
- A missed or dead trigger is noticed (rank 5)
- Stop any run cleanly and at once (rank 6)
- An unanswered approval is not a refusal (rank 7)
- Keep users' sessions apart (rank 8)
- Test the reviewer with planted defects (part 5 bet 2)
- Evict finished steps from context without a model call (part 5 bet 3)
- One deadline for a model call, retries included (Phase 51)
- OpenTelemetry GenAI names (Phase 52)
- Revoke one agent's authority while the process runs
- Show who operated an approver's account; record the approver's competence
- Measure the quality of a person's review
- Which events AI Act 12(2) needs logged, and for how long
- A cryptographic agent identity
- A full trail of each prompt's sources

### Still thin (part 6, feasibility)

- No audit log or cost record was read. No pass, call or token was counted.
- No CLI reply was captured, so the cached-token lead stays a lead.
- `stepDecide` was read only in part, so what an empty plan does there is not known.
- Iteration caps and autonomy levels of the standing objectives were not read.
- Most environments' `Observe` functions were not opened.
- Coding-agent usage: one file was searched, not read.
- Phase 53 was read through step 6 only in part; #348 was not opened.
- Nothing was run.

### Sources (part 6, feasibility)

All read on 2026-12-26 at commit `eaff01f`, by line ranges or by search, not necessarily whole files.

| File | Lines |
|---|---|
| `internal/feature/reconcile/sense.go` | whole |
| `internal/feature/reconcile/run.go` | 1-80 preview, 80-385 |
| `internal/feature/loop/reason.go` | 108-292, 322-401, 477-765 |
| `internal/feature/loop/verify.go` | 23-475 |
| `internal/feature/loop/runner.go` | 115-160, 218-260, 278-492 |
| `internal/feature/loop/act.go` | 43-103, 193-215, 248-272, 312-385, 428-515 |
| `internal/feature/loop/budget.go`, `observe.go`, `resolve.go`, `decide.go`, `parallel_groups.go` | the parts cited |
| `internal/platform/agent/factory.go` | 40-200 |
| `internal/platform/llm/claude_cli.go` | 36-120 |
| `internal/platform/observability/otel.go`, `internal/quota/cost.go` | the parts cited |
| `internal/platform/storage/adapter.go`, `gorm_storage.go` | 108-134; 613-632, 728-735 |
| `internal/core/environment/environment.go` | 111-140 |
| `domains/software/` environment snapshot functions | the lines cited |
| `config/default.yaml` | 15-30 |
| `docs/roadmap.md` | 7482-7575, 7662-7790, 7820-7825 |
| `docs/research/discovery-2026-11-29.md` | headings and part 6 to 8 openings |
<!-- p6b:end -->

## Fit and bets

<!-- p7a:start -->
### A. Fit

The strong and weak lines are inferred. Each is tied to a source or file. "Would not want it" is our reading. No person in any segment was asked. No file was run.

**(a) A team that ran an agent in an incident or on call. Fit: not shown.**

- Strong: a bound per action and a human checkpoint match what Kiro describes: read-only by default, a rule per action (part 1 (a)). A stop route exists (Phase 37; `internal/api/server.go:451`), which answers PagerDuty's "kill switch from day one".
- Weak: the 2026-11-22 matrix, as cited on 11-29, showed no incident path and no paging integration. No missed-trigger check was looked for (rank 3).
- Irrelevant: for a team that only wants read-only triage, the checkpoints and bounds add little.
- Would not want it: PagerDuty sells the agent inside the incident tool (part 4 (d)). Karakuri would be a second place to look and approve. No responder has been found who describes an agent that acted (nine cycles).

**(b) Product teams and enterprises. Fit: partial.**

- Strong: LaunchDarkly built a standing trigger, a validator, a scope bound and a human on the merge by hand (part 1 (b)). Karakuri has these as parts (`internal/feature/reconcile`, `AuthorityBounds` in `internal/core/agent/agent.go:37`). SSO is documented (`README.md:578`).
- Weak: LaunchDarkly reports trigger failures, and Karakuri's handling of a dead trigger was not checked. Snowflake's job was adoption of an assistant, gated on usage and accuracy, not on authority.
- Would not want it: a team can build the parts it needs on tools it already has. Codex and the Agents SDK have permissions and approvals (part 3 (c)). LangGraph has interrupts (part 3 (a)). Idle and context cost is not measured here (part 6).

**(c) Self-hosting operators. Fit: plausible, not shown.**

- Strong: the server is self-hosted (Phase 5, `deploy/Chart.yaml`). An outside check of outcomes is what posters in n8n 313040 ask for, and verify is meant to give it (part 1 (c)).
- Weak: no poster says they run an unattended agent. Whether reconcile reports a missed pass was not checked. A scheduled pass can call a model with nothing to do (part 6).
- Would not want it: Temporal has years of open server releases (part 3 (b)). An operator who only wants to know a workflow failed needs monitoring, not an agent platform. An operator paying for their own tokens would not want idle calls.

**(d) Regulated organisations. Fit: parts exist, demand not seen.**

- Strong: stop, approval triggers, a named approver and an export exist (part 6 table; `internal/feature/audit/export.go:122`). These match themes in FSB p.49 to 52 and AI Act 12 and 14.
- Weak: no tamper evidence was found. The export cannot show who operated an account (`README.md:525`). The log period in Article 26(6) is unread.
- Irrelevant: most software-operations uses are probably not high-risk, so the AI Act articles read would bind nobody (part 6, inferred).
- Would not want it: no certification, no real questionnaire was checked against it, and unchanged logs cannot be proved. No regulated organisation's own account exists in these reports (eight cycles).

### B. Bets and ranking

This ranking reasons over parts 1 to 6. No web page was read for it. Nothing was built or run.

No earlier part is empty. All are complete with thin spots. Three limits matter here. No audit log or cost record was read (part 6). Only four candidates had their code read (part 6). Governance is thin (part 6). So a candidate "not assessed" is HOLD at most.

"Org" means an independent organisation or project in the named sources. A count is not a measurement of demand.

**PROPOSE: 2 of a possible 5.** The evidence supports no more.

| Rank | Candidate | Kind | Primary sources; orgs | In the code | First slice | Verdict |
|---|---|---|---|---|---|---|
| 1 | Call a model only for a decision, with only what the step needs | DEMAND (the owner's) | Owner, 2026-12-26; antfarm #32, openclaw #186683 (part 2 item 2); claude-code #95305 (part 4). 3 projects besides the owner | Read (part 6 candidate 1) | A record per model call | **PROPOSE** |
| 2 | Say "unknown" when an action's outcome is unknown | DEMAND | openai-agents-python #6735 asks for "unknown": 1 org. Wrong outcomes more widely: n8n 313040, adk-python #8210, agent-framework #10756: 4 orgs in all | Read (part 6 candidate 2) | One typed field, the audit row, the judge's line | **PROPOSE** |
| 3 | A missed or dead trigger is noticed | DEMAND | n8n 314412; LaunchDarkly blog. 2 orgs | Not assessed | Not sized; a code reading | HOLD |
| 4 | A delegated CLI's own shell stays inside what was asked | DEMAND | codex #59060 (1 org); PocketOS by press only | Not assessed | A code reading | HOLD |
| 5 | Test the reviewer with planted defects | FRONTIER BET | arXiv 2508.19461. 1 | Not assessed; EB-018 is nearby | 1 day, 10 planted defects | HOLD |
| 6 | Show that the audit log was not changed | FRONTIER BET | NIST concept paper, an open question. 1 | Read (part 6 candidate 4) | Insert-only write | HOLD |
| 7 | An unanswered approval is not a refusal | DEMAND | agent-framework #9656. 1 org, fixed there | Not assessed | A code reading | HOLD |
| 8 | Keep users' sessions apart | DEMAND | agent-framework #10681, #10684, one author. 1 org | Not assessed | A code reading | HOLD |
| 9 | Evict finished steps from context without a model call | FRONTIER BET | arXiv 2606.11213. 1 | Not assessed | 1 day offline replay | HOLD; reopen after rank 1's record |
| 10 | Revoke one agent's authority while the process runs; show who used an approver's account | DEMAND (inferred from texts; no buyer seen) | AI Act 14 and 26 (26 by a secondary site), FSB | Partly seen (part 6 table); not assessed | Not sized | HOLD |
| 11 | pass^k by run length (11-29) | FRONTIER BET | arXiv 2603.29231, 2604.11978, not re-read | Not assessed | Read own transcripts | HOLD |
| 12 | Delegation recorded in the audit row (11-29 rank 5) | FRONTIER BET | An IETF draft, not re-read. 1 | A slice was sketched on 2026-12-06; not re-read | An audit field | HOLD |
| 13 | Rewind a delivered change (11-29 rank 9) | DEMAND | No source re-read | Nothing built (11-29) | Not sized | HOLD |

#### Rank 1: call a model only for a decision. PROPOSE

- **Support.** The owner asked for one such phase on 2026-12-26. Observed in code (part 6): a scheduled pass calls the planner even when nothing changed and `has_work` is false. A reflexion agent adds a critique and a revision. The planner is sent the whole objective and the whole capability catalogue.
- **The threads support the idle half only, and weakly.** antfarm #32 (empty polls) and openclaw #186683 (heartbeats rewrite the cache) have 0 and 1 reactions. claude-code #95305 has 0. The figures are the users' own. openclaw #2254 is about context growth. codex #14593 (307 reactions) is about quota use in general, not idle calls.
- **Missing.** No count of idle calls and no context size could be read. So the value is **not known**. The first step has to be the measurement.
- **Smallest steps that remove the largest part.** The order is **inferred** until step 1 has numbers.
  1. Record every call in the server: objective, loop, iteration, kind, bytes sent, and input, cache and output tokens. An unreported field is "unknown", not 0. This removes nothing. It decides the order of the rest.
  2. Start no loop on a scheduled pass when nothing drifted, no environment is blind, an environment reports `has_work` false and none reports true, and nothing waits. Only three environments report `has_work`. The review stream gains nothing until one of its environments does.
  3. Cut the planner's prompt to the step: first the capability catalogue, then the objective JSON.
  4. Only if the record shows they matter: critique and revision calls, judge calls, and the coding agent's own usage.
- **Neighbours to cite, not repeat.** EB-020: the server hands audit rows to agents that have no `krk` session. So the measurement runs in the server or an operator command. EB-016 handles the review criterion, not the call. Phase 53 plans quota and could read the record.
- **Expected value.** Inferred: the highest here. The owner wants it, the gap is in the code, and step 1 is small.
- **Wrong if** the record shows that passes with nothing to do are a small share of tokens (say under 5%), and that Karakuri's prompt text is small next to what the CLI adds itself. Then steps 2 and 3 save little.

#### Rank 2: an "unknown" outcome. PROPOSE

- **Support.** #6735 was read in full: check the outcome before retrying a cancelled tool. Observed in code: `ActionResult` has `Success`, `Error` and `Errored`, and no "unknown".
- **Weak side.** The threads have 0 reactions. Only one org asks for "unknown" by name. The other three show outcomes recorded wrongly. #10756 is AI-assisted and unanswered. No repeated side effect was seen on this deployment.
- **Expected value.** Inferred: moderate. The slice is small. It guards the claim that the record says what happened, and that a write is not blindly done twice.
- **First slice.** As part 6 candidate 2. No automatic retry rule.
- **Wrong if** no write adapter can tell "did not happen" from "do not know", or if every write is safe to repeat.

#### Ranks 3 to 13: what would prove each wrong

- 3: a dead trigger already shows as blind (ADR 026). It is the first HOLD that one code reading could raise.
- 4: the delegated shell is already bounded.
- 5: the catch rate does not change with the reviewer's scaffold.
- 6: no reviewer or buyer ever asks. Insert-only writes could be a backlog entry instead.
- 7 and 8: the code already behaves.
- 9: lost cache reads cost more than the tokens removed.
- 10: no deployment here is ever high-risk under the AI Act. That was not decided.
- 11: Karakuri's transcripts show no decay.
- 12: no delegate ever exists (Phase 49 stops them).
- 13: nobody asks to undo a delivery.

#### DROP

| Candidate | Why |
|---|---|
| Re-check an approval when the action runs (part 6 candidate 3); refuse a bare resume | Phase 50 (Planned) covers the first. 11-29 folded the second into it |
| One deadline on a model call; audit row records the model that answered | Phases 51 and 52 (Planned) |
| A rule per risky action; stop any run; permissions of subagents | Phases 35, 46, 37 and 49 (Completed) and 50. A second cancel during cleanup (adk-python #8106) is a test to write, not a phase |
| Count cached tokens apart (part 5 bet 1) | Inside rank 1, step 1 |
| Tool failure read as success (11-29) | Merged into rank 2. Whether a nonzero exit is recorded as failed is still unchecked |
| Pin the OTel GenAI version (11-29 rank 8) | Too small for a phase; fold into Phase 52 |
| Revocation cascades; CIMD for MCP (11-29 ranks 6, 7) | Nothing to build until a delegate holds a credential or a server asks for OAuth |
| Batch for deferred work; cryptographic agent identity; full trail of prompt sources; approver competence and review quality; which events AI Act 12(2) needs | No measured work, no read source, or no buyer. The last three are questions, not features yet |
| Fewer approval prompts; per-run money budget; Windows sandbox | One org each (11-29); budget per objective is built (Phase 23); the sandbox is out of scope |
<!-- p7a:end -->

## What changed since the last report

<!-- p7b:start -->
Compared with the findings and "still thin" lists of the eight earlier reports, found by search. They were skimmed, not read in full.

**Confirmed.**

- Outcomes recorded wrongly recur (11-29: two orgs). Now four, all with weak counts (part 2 item 1).
- Approval and resume trouble recurs. agent-framework #9656 adds expiry (part 2 item 5).
- The merged phases were built: the nine proposed up to 2026-11-08 are Completed, and Phases 50 to 52 are Planned (part 1).
- Regulated organisations and first-hand incident accounts remain missing (part 1).

**Contradicted or narrowed.**

- 11-29 said no new phase passes the bar. Two now get PROPOSE. One rests on the owner's request, the other on new threads and a new code reading.
- 11-29 gave no fit for product teams ("not attempted"). Part 1 (b) now supports a partial one.
- 11-29 noted 630 and 440 as reactions on codex #14593 and #59060. They are comment counts (part 2).
- 11-29 said Karakuri is pre-alpha. Phase 47 is now Completed.

**Thin spots now filled.**

- AI Act Article 113 dates: read from the Commission's service desk page, as an extract (part 6). The amending regulation is still unread.
- NIST: one concept paper read. FSB: the PDF opened, in part (part 6).
- Self-hosting of n8n posters: now stated by three people (part 1 (c)). Filled for that question only.
- Product teams and enterprises: partly filled (part 1 (b)).
- microsoft/agent-framework sweep: done (part 2 item 5).

**Thin spots still open.** Counts are the earlier report's count plus one for this cycle.

| Thin spot | Cycles |
|---|---|
| Incident account by the team that ran the agent | 9 |
| Regulated organisation, agent acting on its own authority | 8 |
| Self-hoster who runs an unattended agent | 8 |
| Rewind: no source re-read, no feasibility row | 6 |
| Durable state across a cancel, second organisation (#6735 helps; adk-python #8106 is about cleanup) | 4 |
| "Nobody can read all these outputs": not searched | 4 |
| A talk with a transcript | 4 |
| Per-run money budget asked by users (codex #62694 unread) | 3 |

**New.**

- The owner's request to call a model only for a decision, and the code reading behind it (part 6).
- Users complaining of idle wake-ups: antfarm, openclaw, claude-code (parts 2 and 4). Low counts.
- A request for an explicit "unknown" tool outcome (openai-agents-python #6735).
- PagerDuty, Auth0 and Claude Code were compared (part 4).
- Inferred: CLI cached tokens may be missing from Karakuri's totals. No reply was captured (parts 5 and 6).
<!-- p7b:end -->

## Proposed phases

<!-- p8a:start -->
### Phase 54: A Model Is Called Only When There Is a Decision

- **Kind:** DEMAND. The owner asked for it on 2026-12-26.
- **Evidence:** '### B. Bets and ranking', rank 1, and '## Feasibility', candidate 1. The three outside threads support the idle half only, and weakly.
- **Not known:** no audit log or cost record was read. The number of idle calls, the context size per kind of call and the coding agent's usage are not known.
- **Wrong if:** idle passes are a small share of all recorded tokens (then no gate), or Karakuri's own prompt is small next to what the CLI adds (then no prompt cut).
- **Changed from rank 1's sketch:** the coding agent's usage is measured in step 1, not last. The gate is opt-in, because the discovery trigger reports `has_work` false while a proposal is open.

### Phase 55: An Action Whose Outcome Is Unknown Says So

- **Kind:** DEMAND, thin. One organisation asks for "unknown" by name; four show the pattern in all.
- **Evidence:** '### B. Bets and ranking', rank 2, and '## Feasibility', candidate 2.
- **Not known:** which write adapters can tell "did not happen" from "do not know". No repeated side effect was seen on this deployment.
- **Wrong if:** no write adapter can tell the two apart, or every write is safe to repeat. Step 1 then withdraws the phase.

There are two phases and not five because only these two have both a named request and a code reading behind them. Every HOLD needs a code reading or a new source first.
<!-- p8a:end -->

## Sources

<!-- p8b:start -->
This is an index. Each list stays with its part.

| Part | Where the sources are |
|---|---|
| 1 | '### Sources (part 1)' |
| 2 | '### Sources (part 2)' |
| 3 | '### Sources (part 3)' |
| 4 | '### Sources (part 4)' |
| 5 | '### Sources (part 5)' |
| 6 | '### Sources (part 6, governance)' and '### Sources (part 6, feasibility)' |
| 7 | No sources table. It reasons over parts 1 to 6 and, for what changed, the eight earlier reports, found by search. |

Read for part 8 on 2026-12-26, at `0573e94` (the branch after merging `origin/main`). No web page was read for part 8. Its external URLs are copied from parts 2 and 4 and from the 2026-11-29 report (adk-python #8210), with the date each was read then.

| File | Lines read |
|---|---|
| `internal/platform/tools/cliagent/claude.go` | 240-310 |
| `domains/software/discovery_trigger.go` | 51-81, 100-153 |
| `internal/feature/loop/act.go` | 88-107, and matching lines up to 523 |
| `internal/core/environment/environment.go` | 111-134 |
| `internal/feature/reconcile/run.go`, `internal/feature/loop/reason.go`, `verify.go`, `internal/platform/agent/factory.go`, `internal/feature/report/render.go`, `internal/feature/eval/eval.go` | only the lines a search matched |
| `docs/roadmap.md` | 7605-7714 (Phases 52 and 53), rows EB-016 and EB-020, the ordering rationale |
<!-- p8b:end -->
