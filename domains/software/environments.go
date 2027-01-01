package software

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/bsenel/karakuri/config"
	"github.com/bsenel/karakuri/internal/core/capability"
	"github.com/bsenel/karakuri/internal/core/environment"
	coreerrors "github.com/bsenel/karakuri/internal/core/errors"
	"github.com/bsenel/karakuri/internal/platform/tools/cliagent"
	"github.com/bsenel/karakuri/internal/platform/tools/messaging"
	"github.com/bsenel/karakuri/internal/platform/tools/observability"
	"github.com/bsenel/karakuri/internal/platform/tools/projectmgmt"
	"github.com/bsenel/karakuri/internal/platform/tools/research"
	"github.com/bsenel/karakuri/internal/platform/tools/versioncontrol"
)

// boundVC is the twin's bound version control instance in the tenant's tools,
// or the no-op one when none is configured; the cannot-see error when the
// tenant has no secret for the bound instance (Phase 39 step 5).
func boundVC(t tenantTools, ctx environment.BuildContext) (versioncontrol.VersionControlAdapter, error) {
	binding := ctx.AdapterBindings["versioncontrol"]
	if err := t.blindFor("versioncontrol", binding); err != nil {
		return nil, err
	}
	if t.reg != nil {
		if a, ok := t.reg.VC.Resolve(binding); ok {
			return a, nil
		}
	}
	return versioncontrol.NewNoOp(), nil
}

// softwareEnvironmentFactories builds the six software environments. The Git,
// Ticket, and Communication envs dispatch to the tools.Registry adapters
// (GitHub / Linear / Slack when configured). The observability env reads the
// twin's bound observability instance and reports itself blind without one;
// only the CI env is still a no-op.
// toolsFor gives the tools of the tenant a build is for. Their registry may
// be nil — in that case every adapter-backed env falls back to no-op
// behavior, except observability, which has no no-op to fall back on. An
// instance the tenant has no secret for makes the env blind instead.
func softwareEnvironmentFactories(toolsFor func(environment.BuildContext) tenantTools, ownAuthors config.OwnAuthorsConfig, reviewRoundLimit int) []environment.Factory {
	vcFor := func(ctx environment.BuildContext) (versioncontrol.VersionControlAdapter, error) {
		return boundVC(toolsFor(ctx), ctx)
	}
	noopFactory := func(id, desc string) environment.Factory {
		return environment.Factory{
			EnvID:       environment.EnvironmentID(id),
			Domain:      "software",
			Description: desc,
			Build: func(_ environment.BuildContext) (environment.Environment, error) {
				return &noopEnv{id: environment.EnvironmentID(id)}, nil
			},
		}
	}
	return []environment.Factory{
		{
			EnvID:       EnvGit,
			Domain:      "software",
			Description: "Git repository: commits, branches, PRs, worktrees, diffs",
			Serves: []capability.CapabilityID{
				"software.act.create_pr",
				// Marking a group's pull request ready reads and writes the
				// same forge create_pr opened it on (Phase 44 step 1).
				CapMarkReady,
				// A reviewer's comment review on that pull request (Phase 40
				// step 11).
				CapPostReview,
				// Drafting lives here because a roadmap phase and an ADR are
				// files in this repository, and because gitEnv answers both
				// before its adapter check — a deployment with no version
				// control wired can still draft.
				CapProposeRoadmap,
				CapDraftADR,
				"software.act.write_design_doc",
				// The reads gitEnv.Observe already makes, asked for by name:
				// the adapter that holds the commits and PRs is bound here.
				"software.observe.fetch_commits",
				"software.observe.fetch_prs",
				// The stream verifiers read the same forge.
				CapStreamPR,
				CapCIGreen,
				CapPathsDeclared,
				CapPRsReviewed,
			},
			Build: func(ctx environment.BuildContext) (environment.Environment, error) {
				vc, err := vcFor(ctx)
				if err != nil {
					return &blindTenantEnv{id: EnvGit, err: err}, nil
				}
				return &gitEnv{id: EnvGit, vc: vc, verifiers: forgeVerifiers, ownAuthors: ownAuthors, reviewRoundLimit: reviewRoundLimit}, nil
			},
		},
		{
			// Phase 40 step 13: the snapshot the delivery stream's reconcile
			// fingerprints. It reads main's roadmap from the forge; a read
			// that fails leaves it blind (an empty SHA) rather than
			// reporting no work.
			EnvID:       deliveryWorkEnvID,
			Domain:      "software",
			Description: "Whether delivery has work: Planned items on main, branches and review comments",
			Build: func(ctx environment.BuildContext) (environment.Environment, error) {
				vc, err := vcFor(ctx)
				if err != nil {
					return &blindTenantEnv{id: deliveryWorkEnvID, err: err}, nil
				}
				return NewDeliveryWorkEnvironment(deliveryWorkEnvID, vc, readMainRoadmap(vc), ownAuthors, nil), nil
			},
		},
		{
			// Phase 40 step 13, discovery half: the same reading as above, read
			// as "the pipeline is empty". Main's roadmap is read from the
			// forge and the end of the last cycle from the run records
			// (Pack.EnvironmentFactories wires it when the pack has the
			// audit log; without it the environment is blind, an empty
			// SHA, and starts nothing). ClosingComment, the last comment on the
			// newest closed discovery proposal, comes from the forge; the pack
			// rebinds it with the record of what Karakuri posted.
			EnvID:       "software.env.discovery_trigger",
			Domain:      "software",
			Description: "Whether a discovery cycle should start: nothing Planned, no open proposal, minimum time elapsed",
			Build: func(ctx environment.BuildContext) (environment.Environment, error) {
				vc, err := vcFor(ctx)
				if err != nil {
					return &blindTenantEnv{id: "software.env.discovery_trigger", err: err}, nil
				}
				return NewDiscoveryTriggerEnvironment("software.env.discovery_trigger", vc, DiscoveryTriggerSources{
					ReadMain:       readMainRoadmap(vc),
					OwnAuthors:     ownAuthors,
					ClosingComment: newClosingComment(vc, ownAuthors, nil),
					LastCycleEnd: func(context.Context) (time.Time, error) {
						return time.Time{}, errors.New("no record of the last discovery cycle is wired")
					},
					MinGap: DiscoveryMinGap,
				}), nil
			},
		},
		{
			EnvID:       "software.env.ticket",
			Domain:      "software",
			Description: "Project management: issues, epics, sprints",
			Serves:      []capability.CapabilityID{"software.act.create_ticket"},
			Build: func(ctx environment.BuildContext) (environment.Environment, error) {
				t := toolsFor(ctx)
				if err := t.blindFor("projectmgmt", ctx.AdapterBindings["projectmgmt"]); err != nil {
					return &blindTenantEnv{id: "software.env.ticket", err: err}, nil
				}
				var pm projectmgmt.ProjectManagementAdapter = projectmgmt.NewNoOp()
				if t.reg != nil {
					if a, ok := t.reg.ProjectMgmt.Resolve(ctx.AdapterBindings["projectmgmt"]); ok {
						pm = a
					}
				}
				return &ticketEnv{id: "software.env.ticket", pm: pm}, nil
			},
		},
		{
			EnvID:       "software.env.communication",
			Domain:      "software",
			Description: "Team signals: messages, threads, mentions",
			Serves:      []capability.CapabilityID{"software.act.send_message"},
			Build: func(ctx environment.BuildContext) (environment.Environment, error) {
				t := toolsFor(ctx)
				if err := t.blindFor("messaging", ctx.AdapterBindings["messaging"]); err != nil {
					return &blindTenantEnv{id: "software.env.communication", err: err}, nil
				}
				var msg messaging.MessagingAdapter = messaging.NewNoOp()
				if t.reg != nil {
					if a, ok := t.reg.Messaging.Resolve(ctx.AdapterBindings["messaging"]); ok {
						msg = a
					}
				}
				return &commsEnv{id: "software.env.communication", msg: msg}, nil
			},
		},
		{
			EnvID:       "software.env.cli_agent",
			Domain:      "software",
			Description: "Coding-agent CLI delegate (Claude Code, Cursor, Gemini, Copilot)",
			// The three capabilities that write source. This is the routing
			// the planner hint used to describe and could not enforce.
			Serves: []capability.CapabilityID{
				"software.act.delegate_to_cli",
				"software.act.write_code",
				"software.act.write_test",
				// The reviewer's read-only judge of a diff (EB-018).
				CapJudgeDiff,
			},
			Build: func(ctx environment.BuildContext) (environment.Environment, error) {
				t := toolsFor(ctx)
				if err := t.blindFor("cli_agents", ctx.AdapterBindings["cli_agents"]); err != nil {
					return &blindTenantEnv{id: "software.env.cli_agent", err: err}, nil
				}
				vc, err := vcFor(ctx)
				if err != nil {
					return &blindTenantEnv{id: "software.env.cli_agent", err: err}, nil
				}
				var cli cliagent.CLIAgentAdapter = cliagent.NewNoOp()
				if t.reg != nil {
					if a, ok := t.reg.CLIAgents.Resolve(ctx.AdapterBindings["cli_agents"]); ok {
						cli = a
					}
				}
				env := &cliEnv{id: "software.env.cli_agent", cli: cli, twinID: ctx.TwinID, vc: vc, ownAuthors: ownAuthors}
				if t.reg != nil {
					opts := t.reg.CLIAgents.Options(ctx.AdapterBindings["cli_agents"])
					env.attachMCP, env.mcpURL = cliMCPOptions(opts)
					env.timeoutSeconds = cliTimeoutSeconds(opts)
					env.allowedTools = config.InstanceConfig{Options: opts}.OptStrings("allowed_tools")
					env.model = config.InstanceConfig{Options: opts}.OptString("model")
					env.pushCheck = cliPushCheck(opts)
				}
				return env, nil
			},
		},
		noopFactory("software.env.ci", "CI pipeline: build status, test results, coverage"),
		{
			EnvID:       "software.env.observability",
			Domain:      "software",
			Description: "Runtime: logs, metrics, alerts",
			Serves: []capability.CapabilityID{
				CapFetchLogs,
				CapFetchMetrics,
				CapAlertsResolved,
				CapP95Latency,
				CapErrorRate,
			},
			Build: func(ctx environment.BuildContext) (environment.Environment, error) {
				// Left a true nil when nothing resolves: there is no no-op
				// adapter, and the env says it is blind rather than quiet.
				t := toolsFor(ctx)
				if err := t.blindFor("observability", ctx.AdapterBindings["observability"]); err != nil {
					return &blindTenantEnv{id: "software.env.observability", err: err}, nil
				}
				var adapter observability.ObservabilityAdapter
				if t.reg != nil {
					if a, ok := t.reg.Observability.Resolve(ctx.AdapterBindings["observability"]); ok {
						adapter = a
					}
				}
				return newObservabilityEnv("software.env.observability", adapter), nil
			},
		},
		{
			EnvID:       "software.env.research",
			Domain:      "software",
			Description: "External sources: what the field has published on a topic, ranked by confidence",
			Serves:      []capability.CapabilityID{CapResearch},
			Build: func(ctx environment.BuildContext) (environment.Environment, error) {
				// Single-instance slot, so no adapter binding to resolve. The
				// capability has been declared since Phase 2 and the adapter
				// built since Phase 6; nothing had introduced them.
				var rs research.ResearchAdapter
				if reg := toolsFor(ctx).reg; reg != nil {
					rs = reg.Research
				}
				return newResearchEnv("software.env.research", rs), nil
			},
		},
		{
			EnvID:       "software.env.codebase",
			Domain:      "software",
			Description: "The repository as evidence: the roadmap's own deferred work, TODO density by package, packages with no tests, and where AGENTS.md rules live",
			Serves:      []capability.CapabilityID{CapAnalyseRepo, "software.observe.read_codebase"},
			Build: func(_ environment.BuildContext) (environment.Environment, error) {
				// Root defaults to the server's working directory, like
				// shellEnv. Declared since Phase 2 and a noop until Phase 25.
				return newCodebaseEnv("software.env.codebase", ""), nil
			},
		},
		{
			EnvID:  "software.env.verify",
			Domain: "software",
			Description: "Verification commands: runs a test suite or a linter and reports the verdict by exit code. " +
				"Takes params.cmd (required) and optional params.workdir, params.timeout_sec (max 600). " +
				"A command killed at its time limit is inconclusive: timeout and lists the go test packages that finished; " +
				"a command whose tool is missing or not executable (exit 127 or 126) is inconclusive: unsupported and names it.",
			// Declared since Phase 2 on four criteria of the delivery
			// template and served by nothing until now. A criterion naming a
			// verifier that never runs does not fail — verify.go falls back to
			// asking a model, so the criterion silently cost a judgement call
			// on every iteration while claiming to be settled by a test run.
			Serves: []capability.CapabilityID{
				"software.verify.run_tests",
				"software.verify.lint",
				capCoverage,
				capFlakyTests,
				capWebBundle,
				capCLIStartup,
			},
			Build: func(ctx environment.BuildContext) (environment.Environment, error) {
				// The forge only tells the pull request's changed files; a
				// tenant with no secret for it gets none, which the verify env
				// reports as unknown, not empty, while its local commands run.
				vc, err := vcFor(ctx)
				if err != nil {
					vc = nil
				}
				return newVerifyEnv("software.env.verify", newShellEnv("software.env.verify", "", 600*time.Second), vc), nil
			},
		},
		{
			EnvID:       "software.env.shell",
			Domain:      "software",
			Description: "Local shell executor (/bin/sh) — runs software.act.shell_exec actions with timeout, output capture, and safety guardrails. Defaults to the server's CWD; configurable per-deployment.",
			Serves:      []capability.CapabilityID{"software.act.shell_exec"},
			Build: func(_ environment.BuildContext) (environment.Environment, error) {
				return newShellEnv("software.env.shell", "", 60*time.Second), nil
			},
		},
		{
			EnvID:  "software.env.remediation",
			Domain: "software",
			Description: "Remediation commands: runs a command that changes a running system, for one observed alert and a stated reason. " +
				"Takes params.alert_id, params.rationale and params.cmd (all required) and optional params.workdir, params.timeout_sec (max 600).",
			Serves: []capability.CapabilityID{CapRunRemediation},
			Build: func(_ environment.BuildContext) (environment.Environment, error) {
				return newRemediationEnv("software.env.remediation", newShellEnv("software.env.remediation", "", 60*time.Second)), nil
			},
		},
	}
}

// ── noopEnv ──────────────────────────────────────────────────────────────────

type noopEnv struct {
	id environment.EnvironmentID
}

func (e *noopEnv) ID() environment.EnvironmentID { return e.id }
func (e *noopEnv) Domain() string                { return "software" }

func (e *noopEnv) Observe(_ context.Context, _ environment.ObservationQuery) (environment.Observation, error) {
	return environment.Observation{
		EnvID: e.id, State: map[string]any{"status": "noop"},
		Version: "noop-0", Timestamp: time.Now().UTC(),
	}, nil
}

// Act returns a failure for any capability invocation — the noop env
// has no implementation. Before this change the noop env returned
// Success=true, which silently masked the absence of real tool
// adapters and let downstream verify steps trivially pass with a
// score of 1.0. Honest failure: operators see the gap and either
// register an adapter or accept that the action was a no-op.
func (e *noopEnv) Act(_ context.Context, a environment.Action) (environment.ActionResult, error) {
	return environment.ActionResult{
		Success: false,
		Error:   fmt.Sprintf("capability %q has no implementation: software noop environment cannot execute", a.CapabilityID),
		StateDelta: map[string]any{
			"action": string(a.CapabilityID),
			"status": "unimplemented",
			"env_id": string(e.id),
		},
	}, nil
}

func (e *noopEnv) Subscribe(_ context.Context, _ environment.EventFilter) (<-chan environment.EnvironmentEvent, error) {
	ch := make(chan environment.EnvironmentEvent)
	return ch, nil
}

func (e *noopEnv) Snapshot(_ context.Context) (environment.EnvironmentSnapshot, error) {
	return environment.EnvironmentSnapshot{
		SHA: "noop-snapshot", EnvID: e.id,
		State: map[string]any{"status": "noop"}, Timestamp: time.Now().UTC(),
	}, nil
}

// ── gitEnv (versioncontrol adapter) ──────────────────────────────────────────

type gitEnv struct {
	id environment.EnvironmentID
	vc versioncontrol.VersionControlAdapter
	// verifiers are the forge verifiers mark_ready tries on this forge's own
	// pull requests when a pull request changes one of their files (Phase 44
	// step 5).
	verifiers []verifierRule
	// ownAuthors says whose pull request comments are the deployment's own
	// (Phase 40 step 12a).
	ownAuthors config.OwnAuthorsConfig
	// reviewRoundLimit is the declared round limit; 0 means none (Phase 40 step 12).
	reviewRoundLimit int
	// posted reads the IDs of the comments Karakuri is recorded as having
	// posted; nil means no record (Phase 40 step 12a).
	posted postedCommentIDs
}

// readMainRoadmap reads docs/roadmap.md on main through the forge. Nothing in
// the adapter or config names another default branch, as at BranchProtected.
func readMainRoadmap(vc versioncontrol.VersionControlAdapter) func(context.Context) (string, error) {
	return func(ctx context.Context) (string, error) {
		return vc.FileAt(ctx, "", "main", "docs/roadmap.md")
	}
}

// gitObservationWindow is how far back the repository observation reaches.
//
// A week, matching telemetryWindow: the questions an observation answers —
// what has been landing, what is open, what is red — are answered badly by a
// single day and well by a week, and anything older is history rather than
// state.
const gitObservationWindow = 7 * 24 * time.Hour

// Bounds on params.since_days for the fetch_commits and fetch_prs reads. The
// default is the observation window; the cap keeps one read from pulling a
// quarter of history into a single result.
const (
	gitReadDefaultSinceDays = 7
	gitReadMaxSinceDays     = 90
)

// gitReadParams turns params.repo and params.since_days into what the adapter
// is asked for. An empty repo is the adapter's default, as in Observe.
func gitReadParams(params map[string]any) (repo string, since time.Time) {
	days := positiveIntParam(params, "since_days", gitReadDefaultSinceDays)
	if days > gitReadMaxSinceDays {
		days = gitReadMaxSinceDays
	}
	return asString(params, "repo"), time.Now().UTC().Add(-time.Duration(days) * 24 * time.Hour)
}

// prTrust is the provenance of a list of pull requests: third party when any
// of them was opened by a login the operator has not listed as the
// deployment's own (EB-001). With no list configured nothing is the
// deployment's own, so any pull request makes the payload third party — the
// behaviour before the list existed. The deployment's own pull requests were
// escalating almost every plan, which made the reason say nothing.
func prTrust(prs []versioncontrol.PRSummary) environment.Trust {
	for _, pr := range prs {
		if !pr.OwnAuthor {
			return environment.TrustThirdParty
		}
	}
	return environment.TrustOperator
}

func (e *gitEnv) ID() environment.EnvironmentID { return e.id }
func (e *gitEnv) Domain() string                { return "software" }

func (e *gitEnv) Observe(ctx context.Context, q environment.ObservationQuery) (environment.Observation, error) {
	adapter := e.vc
	if adapter == nil || !adapter.Active() {
		return noopObservation(e.id), nil
	}
	repo, _ := q.Filter["repo"].(string)
	// Bounded, because every byte of this lands in the reason prompt of every
	// iteration of every loop watching this repository. An unfiltered read
	// returned the adapter's whole first page — fifty commits of JSON — and
	// re-serialised it each time, which is a per-iteration token cost that
	// grows with nothing the operator can see.
	since := time.Now().UTC().Add(-gitObservationWindow)
	state := map[string]any{"adapter": adapter.Name(), "window": gitObservationWindow.String()}
	// Third party only when a pull request by somebody other than the
	// deployment's own logins is carried (prTrust). Commits and an adapter name
	// are the operator's own infrastructure; a PR title is typed by whoever
	// opened it, which on a public repository is anybody. Computed
	// from what the payload ends up holding rather than fixed on the
	// environment, because a repository with no open PRs should not escalate
	// every plan in the deployment for the rest of the run.
	trust := environment.TrustOperator
	var delivered []environment.DeliveredWork
	commits, err := adapter.GetCommits(ctx, repo, since)
	if err != nil {
		state["commits_error"] = err.Error()
	} else {
		state["commits"] = commits
	}
	prs, prsErr := adapter.ListPRs(ctx, repo, since)
	if prsErr != nil {
		state["prs_error"] = prsErr.Error()
	} else {
		// Each entry carries its body's checklist, and the checklists are
		// written out as lines too, so a plan sees which steps are already
		// ticked (Phase 44 step 3). The body is the author's writing like the
		// title, so prTrust already covers it.
		entries, lines := withChecklists(prs)
		if len(lines) > 0 {
			state["checklist_lines"] = lines
		}
		// And the commits on its branch since its base, so a plan sees what
		// was delivered and not only what was ticked. Commit subjects on a
		// stranger's branch are their writing too, under the same prTrust.
		if since := withCommitsSinceBase(ctx, adapter, repo, entries); len(since) > 0 {
			state["commits_since_base_lines"] = since
		}
		state["prs"] = entries
		// The ticked steps once more, for the decide policy rather than the
		// planner, so a plan that would redo one is asked about first.
		delivered = deliveredWork(entries)
		trust = prTrust(prs)
		// What is currently broken, pulled out of the list rather than left
		// for a reader to derive. Deferred from Phase 22, where "an operator
		// relays it" was the plan; a pack proposing work from evidence should
		// be able to see a red build without being told.
		var broken []map[string]any
		for _, pr := range prs {
			if pr.CheckState != "failure" {
				continue
			}
			broken = append(broken, map[string]any{
				"pr": pr.ID, "title": pr.Title, "url": pr.URL, "failing": pr.FailingChecks,
			})
		}
		state["failing_prs"] = broken
	}
	// What a failed coding action left on a salvage branch (Phase 44 step 2),
	// by name and SHA, so the next pass's plan can cherry-pick it after its
	// tests pass or discard it. A forge that cannot list branches says so.
	salvaged, err := adapter.ListBranches(ctx, repo, salvageBranchPrefix)
	if err != nil {
		state["salvage_branches_error"] = err.Error()
	} else {
		branches := make([]map[string]any, 0, len(salvaged))
		for _, b := range salvaged {
			branches = append(branches, map[string]any{"branch": b.Name, "sha": b.SHA})
		}
		state["salvage_branches"] = branches
	}
	// A stream's open pull request that cannot be merged (Phase 40 step 6a),
	// repaired first, then a stream's branch ahead of main with no open pull
	// request (step 6), so its stream opens that pull request before new work.
	// Each reads the open pull requests itself: the read above is bounded to
	// the observation window, and these must see every open one.
	observeUnmergeablePRs(ctx, adapter, repo, state)
	observeBranchesWithoutPR(ctx, adapter, repo, state)
	// The comments on those pull requests no later commit answers, owner's or
	// third party's (Phase 40 steps 12 and 12a). A stranger's comment is their
	// writing, so it makes the observation third party like a stranger's title.
	observeUnansweredReviewComments(ctx, adapter, repo, e.ownAuthors, e.reviewRoundLimit, e.posted, state)
	if hasThirdPartyComment(state) {
		trust = environment.TrustThirdParty
	}
	// The open stream pull requests whose head has no review (Phase 40 step 11),
	// from the pull requests listed above rather than a second read of them.
	if prsErr == nil {
		observePRsWithoutReview(ctx, adapter, repo, prs, state)
	}
	// Whether main is protected, so the oversight view can show it (Phase 40
	// step 3). This is detection, not prevention. A read that failed is "not
	// known" whatever the bool says, never "protected" (AGENTS.md rule 10).
	// "main" because nothing in the adapter or config names another base;
	// create_pr defaults to it as well.
	protected, err := adapter.BranchProtected(ctx, repo, "main")
	switch {
	case err != nil:
		state["main_protection"] = "not known"
		state["main_protection_error"] = err.Error()
	case protected:
		state["main_protection"] = "protected"
	default:
		state["main_protection"] = "not protected"
	}
	return environment.Observation{
		EnvID: e.id, State: state, Version: stateVersion(state),
		Timestamp: time.Now().UTC(), Trust: trust, Delivered: delivered,
	}, nil
}

func (e *gitEnv) Act(ctx context.Context, a environment.Action) (environment.ActionResult, error) {
	// Drafting needs no adapter and touches no repository, so it is answered
	// before the adapter check: a deployment with no version control wired can
	// still draft a roadmap phase for a human to read. Checking the adapter
	// first would route these to noopAct and report a draft that never
	// happened.
	// A draft records the plan's own text, so it is the operator's.
	switch a.CapabilityID {
	case CapProposeRoadmap:
		res, err := recordDraft(a, "problem")
		return statedOperator(res), err
	case CapDraftADR:
		res, err := recordDraft(a, "decision")
		return statedOperator(res), err
	case "software.act.write_design_doc":
		// Declared in Phase 2, on two agents' capability lists, and required
		// by a priority-9 hint before any write_code action — and served by
		// nothing until Phase 26, so every plan that obeyed the hint got "no
		// active adapter" for the step the hint made mandatory. It is a draft
		// like the two above and is recorded the same way.
		res, err := recordDraft(a, "design")
		return statedOperator(res), err
	}
	// The stream verifiers settle inconclusive, not noopAct's failure, when no
	// forge is bound, so they check the adapter themselves.
	if res, ok := e.streamVerify(ctx, a); ok {
		return res, nil
	}
	// mark_ready names what is missing when no forge is bound, so it also
	// checks the adapter itself.
	// Each marks third party a result holding the text of a pull request a
	// stranger opened, or a forge error, whose text a remote service writes;
	// anything else it returns is stated as the operator's.
	if a.CapabilityID == CapMarkReady {
		return statedOperator(e.markReady(ctx, a)), nil
	}
	if a.CapabilityID == CapPostReview {
		return statedOperator(e.postReview(ctx, a)), nil
	}

	adapter := e.vc
	if adapter == nil || !adapter.Active() {
		switch string(a.CapabilityID) {
		case "software.observe.fetch_commits", "software.observe.fetch_prs":
			// A read with nothing to read from is a failure, not an empty
			// list: "no commits this week" and "no repository" are different
			// facts, and noopAct would report the first.
			return environment.ActionResult{Success: false,
				Error: fmt.Sprintf("%s: %s", a.CapabilityID, noForgeReason(adapter))}, nil
		}
		return noopAct(a), nil
	}
	switch string(a.CapabilityID) {
	case "software.observe.fetch_commits":
		repo, since := gitReadParams(a.Params)
		commits, err := adapter.GetCommits(ctx, repo, since)
		if err != nil {
			return environment.ActionResult{Success: false, Error: err.Error(),
				StateDelta: map[string]any{"adapter": adapter.Name()}}, nil
		}
		// Commits are the operator's own infrastructure, as in Observe.
		return environment.ActionResult{Success: true, Trust: environment.TrustOperator,
			StateDelta: map[string]any{"commits": commits, "count": len(commits)}}, nil
	case "software.observe.fetch_prs":
		repo, since := gitReadParams(a.Params)
		prs, err := adapter.ListPRs(ctx, repo, since)
		if err != nil {
			return environment.ActionResult{Success: false, Error: err.Error(),
				StateDelta: map[string]any{"adapter": adapter.Name()}}, nil
		}
		// Same rule as Observe: a PR title is typed by whoever opened it.
		return environment.ActionResult{Success: true, Trust: prTrust(prs),
			StateDelta: map[string]any{"prs": prs, "count": len(prs)}}, nil
	case "software.act.create_pr":
		pr := versioncontrol.PullRequest{
			Title:        asString(a.Params, "title"),
			Body:         asString(a.Params, "body"),
			HeadBranch:   asString(a.Params, "branch"),
			BaseBranch:   asString(a.Params, "base_branch"),
			WorktreePath: asString(a.Params, "worktree_path"),
		}
		if pr.BaseBranch == "" {
			pr.BaseBranch = "main"
		}
		var url string
		unknown, err := sendWrite(ctx, func() (err error) {
			url, err = adapter.CreatePR(ctx, pr)
			return err
		})
		if err != nil {
			return environment.ActionResult{Success: false, Error: err.Error(), OutcomeUnknown: unknown,
				StateDelta: map[string]any{"adapter": adapter.Name()}}, nil
		}
		return environment.ActionResult{Success: true,
			StateDelta: map[string]any{"adapter": adapter.Name(), "pr_url": url}}, nil
	default:
		// Capability not handled by this env — return noop success so the loop continues.
		return noopAct(a), nil
	}
}

func (e *gitEnv) Subscribe(_ context.Context, _ environment.EventFilter) (<-chan environment.EnvironmentEvent, error) {
	ch := make(chan environment.EnvironmentEvent)
	return ch, nil
}

func (e *gitEnv) Snapshot(ctx context.Context) (environment.EnvironmentSnapshot, error) {
	obs, _ := e.Observe(ctx, environment.ObservationQuery{})
	return environment.EnvironmentSnapshot{SHA: obs.Version, EnvID: e.id, State: obs.State, Timestamp: obs.Timestamp}, nil
}

// ── ticketEnv (projectmgmt adapter) ──────────────────────────────────────────

type ticketEnv struct {
	id environment.EnvironmentID
	pm projectmgmt.ProjectManagementAdapter
}

func (e *ticketEnv) ID() environment.EnvironmentID { return e.id }
func (e *ticketEnv) Domain() string                { return "software" }

func (e *ticketEnv) Observe(ctx context.Context, q environment.ObservationQuery) (environment.Observation, error) {
	adapter := e.pm
	if adapter == nil || !adapter.Active() {
		return noopObservation(e.id), nil
	}
	state := map[string]any{"adapter": adapter.Name()}
	// A ticket's title and body are written by whoever filed it. The adapter
	// name on its own is not.
	trust := environment.TrustOperator
	if id, ok := q.Filter["ticket_id"].(string); ok && id != "" {
		ticket, err := adapter.GetTicket(ctx, id)
		if err != nil {
			state["error"] = err.Error()
		} else {
			state["ticket"] = ticket
			trust = environment.TrustThirdParty
		}
	}
	return environment.Observation{
		EnvID: e.id, State: state, Version: stateVersion(state),
		Timestamp: time.Now().UTC(), Trust: trust,
	}, nil
}

// Act files a ticket. A result holding the tracker's ticket ID and the
// adapter's name, never a ticket somebody else wrote, is the operator's. An
// adapter error is third party: a remote service writes its text.
func (e *ticketEnv) Act(ctx context.Context, a environment.Action) (environment.ActionResult, error) {
	res, err := e.act(ctx, a)
	return statedOperator(res), err
}

func (e *ticketEnv) act(ctx context.Context, a environment.Action) (environment.ActionResult, error) {
	adapter := e.pm
	if adapter == nil || !adapter.Active() {
		return noopAct(a), nil
	}
	switch string(a.CapabilityID) {
	case "software.act.create_ticket":
		ticket := projectmgmt.Ticket{
			Title: asString(a.Params, "title"),
			Body:  asString(a.Params, "body"),
		}
		var id string
		unknown, err := sendWrite(ctx, func() (err error) {
			id, err = adapter.CreateTicket(ctx, ticket)
			return err
		})
		if err != nil {
			return environment.ActionResult{Success: false, Trust: environment.TrustThirdParty, Error: err.Error(), OutcomeUnknown: unknown,
				StateDelta: map[string]any{"adapter": adapter.Name()}}, nil
		}
		return environment.ActionResult{Success: true,
			StateDelta: map[string]any{"adapter": adapter.Name(), "ticket_id": id}}, nil
	default:
		return noopAct(a), nil
	}
}

func (e *ticketEnv) Subscribe(_ context.Context, _ environment.EventFilter) (<-chan environment.EnvironmentEvent, error) {
	ch := make(chan environment.EnvironmentEvent)
	return ch, nil
}

func (e *ticketEnv) Snapshot(ctx context.Context) (environment.EnvironmentSnapshot, error) {
	obs, _ := e.Observe(ctx, environment.ObservationQuery{})
	return environment.EnvironmentSnapshot{SHA: obs.Version, EnvID: e.id, State: obs.State, Timestamp: obs.Timestamp}, nil
}

// ── commsEnv (messaging adapter) ─────────────────────────────────────────────

type commsEnv struct {
	id  environment.EnvironmentID
	msg messaging.MessagingAdapter
}

func (e *commsEnv) ID() environment.EnvironmentID { return e.id }
func (e *commsEnv) Domain() string                { return "software" }

func (e *commsEnv) Observe(ctx context.Context, q environment.ObservationQuery) (environment.Observation, error) {
	adapter := e.msg
	if adapter == nil || !adapter.Active() {
		return noopObservation(e.id), nil
	}
	channel, _ := q.Filter["channel"].(string)
	state := map[string]any{"adapter": adapter.Name()}
	// Message bodies are the widest untrusted surface this environment has, and
	// today stepObserve never asks for them: it calls Observe with no filter, so
	// channel is always empty and GetMessages is never reached. The label is on
	// the branch that would carry them rather than on the environment, so that
	// wiring a channel filter later is a one-line change that is already
	// governed rather than a hole that opens quietly.
	trust := environment.TrustOperator
	if channel != "" {
		messages, err := adapter.GetMessages(ctx, channel, time.Time{})
		if err != nil {
			state["error"] = err.Error()
		} else {
			state["messages"] = messages
			trust = environment.TrustThirdParty
		}
	}
	return environment.Observation{
		EnvID: e.id, State: state, Version: stateVersion(state),
		Timestamp: time.Now().UTC(), Trust: trust,
	}, nil
}

// Act posts a message. A result holding the adapter's name and the channel the
// plan named, never a message read back, is the operator's. An adapter error is
// third party: a remote service writes its text.
func (e *commsEnv) Act(ctx context.Context, a environment.Action) (environment.ActionResult, error) {
	res, err := e.act(ctx, a)
	return statedOperator(res), err
}

func (e *commsEnv) act(ctx context.Context, a environment.Action) (environment.ActionResult, error) {
	adapter := e.msg
	if adapter == nil || !adapter.Active() {
		return noopAct(a), nil
	}
	switch string(a.CapabilityID) {
	case "software.act.send_message":
		channel := asString(a.Params, "channel")
		text := asString(a.Params, "text")
		if text == "" {
			text = asString(a.Params, "message")
		}
		unknown, err := sendWrite(ctx, func() error { return adapter.PostMessage(ctx, channel, text) })
		if err != nil {
			return environment.ActionResult{Success: false, Trust: environment.TrustThirdParty, Error: err.Error(), OutcomeUnknown: unknown,
				StateDelta: map[string]any{"adapter": adapter.Name()}}, nil
		}
		return environment.ActionResult{Success: true,
			StateDelta: map[string]any{"adapter": adapter.Name(), "channel": channel}}, nil
	default:
		return noopAct(a), nil
	}
}

func (e *commsEnv) Subscribe(_ context.Context, _ environment.EventFilter) (<-chan environment.EnvironmentEvent, error) {
	ch := make(chan environment.EnvironmentEvent)
	return ch, nil
}

func (e *commsEnv) Snapshot(ctx context.Context) (environment.EnvironmentSnapshot, error) {
	obs, _ := e.Observe(ctx, environment.ObservationQuery{})
	return environment.EnvironmentSnapshot{SHA: obs.Version, EnvID: e.id, State: obs.State, Timestamp: obs.Timestamp}, nil
}

// ── cliEnv (CLI coding-agent adapter) ────────────────────────────────────────

type cliEnv struct {
	id  environment.EnvironmentID
	cli cliagent.CLIAgentAdapter

	// twinID is the twin this environment was built for (BuildContext.TwinID).
	twinID string
	// vc and ownAuthors let a delegation on a branch record the comments it
	// posted (Phase 40 step 12a); a nil vc records nothing.
	vc         versioncontrol.VersionControlAdapter
	ownAuthors config.OwnAuthorsConfig
	// attachMCP and mcpURL are the instance's attach_karakuri_mcp and
	// karakuri_mcp_url options; issuer mints the credential for one delegation.
	attachMCP bool
	mcpURL    string
	issuer    delegationIssuer
	// timeoutSeconds is the instance's timeout_seconds option: how long one
	// delegation may run before it is killed. Zero means the default.
	timeoutSeconds int
	// allowedTools is the instance's allowed_tools option: the tool list a
	// delegation gets when its action names none.
	allowedTools []string
	// model is the instance's model option: the model every delegation runs,
	// so coding agents can run a cheaper model than the planner. Empty leaves
	// the CLI on its own default.
	model string
	// pushCheck is the instance's push_check option (Phase 45): the command
	// Karakuri runs in the worktree after the CLI exits, and the only push of
	// the delegation when it exits 0. Zero value: none declared.
	pushCheck pushCheck
}

// pushCheck is a cli_agents instance's push_check option: Cmd is run with
// /bin/sh -c in the worktree, for at most TimeoutSec seconds.
type pushCheck struct {
	Cmd        string
	TimeoutSec int
}

// defaultPushCheckTimeoutSeconds is how long a push check may run when the
// option sets no timeout_sec.
const defaultPushCheckTimeoutSeconds = 600

// cliPushCheck reads push_check: {cmd, timeout_sec} off a cli_agents
// instance's options; the zero value when none is declared.
func cliPushCheck(options map[string]any) pushCheck {
	raw, _ := options["push_check"].(map[string]any)
	c := config.InstanceConfig{Options: raw}
	pc := pushCheck{Cmd: strings.TrimSpace(c.OptString("cmd")), TimeoutSec: c.OptInt("timeout_sec")}
	if pc.Cmd != "" && pc.TimeoutSec <= 0 {
		pc.TimeoutSec = defaultPushCheckTimeoutSeconds
	}
	return pc
}

// DelegationCredential is what one delegation carries to Karakuri's own MCP
// endpoint. It mirrors the issuer's credential so this package does not import
// the feature layer.
type DelegationCredential struct {
	Token       string
	PrincipalID string
	TwinID      string
	ExpiresAt   time.Time
}

// delegationIssuer is the part of the delegation issuer cliEnv needs.
type delegationIssuer interface {
	Issue(ctx context.Context, twinID string, timeout time.Duration) (DelegationCredential, error)
	Revoke(ctx context.Context, c DelegationCredential) error
}

// cliMCPOptions reads attach_karakuri_mcp and karakuri_mcp_url off a
// cli_agents instance's options.
func cliMCPOptions(options map[string]any) (attach bool, url string) {
	attach, _ = options["attach_karakuri_mcp"].(bool)
	return attach, config.InstanceConfig{Options: options}.OptString("karakuri_mcp_url")
}

// defaultDelegationTimeoutSeconds is how long one delegation may run when the
// cli_agents instance sets no timeout_seconds.
const defaultDelegationTimeoutSeconds = 600

// cliTimeoutSeconds reads timeout_seconds off a cli_agents instance's options;
// zero when it is unset or not a positive number, which means the default.
func cliTimeoutSeconds(options map[string]any) int {
	if n := (config.InstanceConfig{Options: options}).OptInt("timeout_seconds"); n > 0 {
		return n
	}
	return 0
}

// gitRewriteDeny is what every delegation refuses even beside the broad
// Bash(git:*) a stream needs: step 2's limits match whole tool entries and
// cannot read a git subcommand, and the claude CLI's deny list takes
// precedence over its allow list. Merged, never rebased (Phase 40 step 6a).
var gitRewriteDeny = []string{
	"Bash(git rebase:*)",
	"Bash(git push --force:*)",
	"Bash(git push -f:*)",
	"Bash(git push --force-with-lease:*)",
	"Bash(git push origin +*)",
}

// deniesUnlistedTools reports whether a coding-agent CLI refuses every tool that
// needs permission unless its allow-list names it. Claude Code in headless
// print mode does, so a run with an empty list can read files but can neither
// edit, commit nor push; Cursor falls back to its own defaults, and Gemini and
// Copilot ignore the list.
func deniesUnlistedTools(adapterName string) bool {
	return adapterName == "claude_code"
}

// delegationTimeoutSeconds is how long this environment lets one delegation run.
func (e *cliEnv) delegationTimeoutSeconds() int {
	if e.timeoutSeconds > 0 {
		return e.timeoutSeconds
	}
	return defaultDelegationTimeoutSeconds
}

// revokeTimeout bounds the revoke that follows a delegation, which runs even
// when the action's own context is already cancelled.
const revokeTimeout = 10 * time.Second

func (e *cliEnv) ID() environment.EnvironmentID { return e.id }
func (e *cliEnv) Domain() string                { return "software" }

func (e *cliEnv) Observe(_ context.Context, _ environment.ObservationQuery) (environment.Observation, error) {
	// CLI agents have no observe surface — observation reports the configured
	// instance name so the agent's reason step can pick a target.
	state := map[string]any{"adapter": e.cli.Name(), "active": e.cli.Active()}
	return environment.Observation{
		EnvID: e.id, State: state, Version: stateVersion(state), Timestamp: time.Now().UTC(),
	}, nil
}

// karakuriMCPServer is the name Act attaches Karakuri's MCP server under, and
// karakuriToolPrefix is how a coding-agent CLI then names that server's tools.
const (
	karakuriMCPServer  = "karakuri"
	karakuriToolPrefix = "mcp__" + karakuriMCPServer + "__"
)

func (e *cliEnv) Act(ctx context.Context, a environment.Action) (result environment.ActionResult, actErr error) {
	if a.CapabilityID == CapJudgeDiff {
		return e.judgeDiff(ctx, a)
	}
	if e.cli == nil || !e.cli.Active() {
		return noopAct(a), nil
	}
	prompt, ok := cliPrompt(a)
	if !ok {
		// Not this environment's concern.
		return noopAct(a), nil
	}
	if strings.TrimSpace(prompt) == "" {
		return environment.ActionResult{
			Success: false,
			Error:   fmt.Sprintf("%s needs a task to delegate: pass params.prompt (or task/instruction)", a.CapabilityID),
		}, nil
	}
	// A file-writing capability is given a worktree by the pack's own server
	// before it runs (fileWritingTools in pack_workspace.go). Arriving without
	// one means that provisioning did not happen, and writing
	// into the checked-out tree instead is the one outcome a planner hint
	// explicitly forbids — so it refuses rather than guessing a path.
	worktree := asString(a.Params, "worktree_path")
	if worktree == "" {
		return environment.ActionResult{
			Success: false,
			Error:   fmt.Sprintf("%s has no worktree to write in; refusing to write to the checked-out tree", a.CapabilityID),
		}, nil
	}

	in := cliagent.DelegateInput{
		Prompt:          prompt,
		WorktreePath:    worktree,
		TimeoutSeconds:  e.delegationTimeoutSeconds(),
		Model:           e.model,
		DisallowedTools: slices.Clone(gitRewriteDeny),
	}
	// With a push check declared the push is Karakuri's, made after the check
	// passes (Phase 45 step 2), so the agent may not make its own: the deny entry
	// asks the CLI, and the run's pre-push hook refuses a push that gets past it.
	if e.pushCheck.Cmd != "" {
		in.DisallowedTools = append(in.DisallowedTools, pushDenyEntry)
	}
	if files, ok := a.Params["files"].([]any); ok {
		for _, f := range files {
			if s, ok := f.(string); ok {
				in.Files = append(in.Files, s)
			}
		}
	}
	if tools, ok := a.Params["allowed_tools"].([]any); ok {
		for _, t := range tools {
			if s, ok := t.(string); ok {
				in.AllowedTools = append(in.AllowedTools, s)
			}
		}
	}
	// The action's own list wins, so a plan can narrow it for one task; the
	// instance's list is the floor a plan that forgot the field still gets.
	// Cloned, because concurrent delegations share the environment.
	if len(in.AllowedTools) == 0 {
		in.AllowedTools = slices.Clone(e.allowedTools)
	}

	// karakuri_tools: the Karakuri MCP tools the agent may call during this
	// one delegation, e.g. ["audit_list"]. Needs the instance option
	// attach_karakuri_mcp; the agent holds a read-only credential scoped to
	// the twin, revoked when the action ends.
	var karakuriTools []string
	if list, ok := a.Params["karakuri_tools"].([]any); ok {
		for _, t := range list {
			if s, ok := t.(string); ok && s != "" {
				karakuriTools = append(karakuriTools, s)
			}
		}
	}
	// Refused before the agent starts or a credential is issued: with no list
	// and no Karakuri tools it could only read files, so it would spend its
	// whole time limit and the quota being denied, then report a vague failure
	// (AGENTS.md rule 10, blind, not quiet). Karakuri tools alone are a working
	// read-only delegation (Phase 34), so they are not refused.
	if len(in.AllowedTools) == 0 && len(karakuriTools) == 0 && deniesUnlistedTools(e.cli.Name()) {
		return environment.ActionResult{
			Success: false,
			Error: fmt.Sprintf("%s has no allowed_tools: %s denies every edit, shell command and web fetch not listed, "+
				"so the agent could only read files; set params.allowed_tools or the cli_agents instance's allowed_tools",
				a.CapabilityID, e.cli.Name()),
		}, nil
	}
	// Origin's refs are read before the run and again after it, so a push the
	// agent made outside its declared refs is a failed action (Phase 40 step
	// 3). An origin that cannot be read is never a pass: a run that succeeded
	// fails for it, and one that failed keeps its own error and records why.
	declared := declaredRefs(plannedBranch(a.Params), worktree)
	refsBefore, refsBeforeErr := readRemoteRefs(ctx, worktree)
	// scrub keeps the delegation token out of anything the result carries.
	scrub := func(s string) string { return s }
	var credential map[string]any
	if len(karakuriTools) > 0 {
		refuse := func(why string) (environment.ActionResult, error) {
			return environment.ActionResult{
				Success: false,
				Error:   fmt.Sprintf("%s asked for karakuri_tools %v but %s", a.CapabilityID, karakuriTools, why),
			}, nil
		}
		switch {
		case !e.attachMCP:
			return refuse("the cli_agents instance does not set attach_karakuri_mcp")
		case e.mcpURL == "":
			return refuse("the cli_agents instance sets no karakuri_mcp_url")
		case e.twinID == "":
			return refuse("the action has no twin to scope a delegation credential to")
		case e.issuer == nil:
			return refuse("no delegation credential issuer is wired in this deployment")
		}
		cred, err := e.issuer.Issue(ctx, e.twinID, time.Duration(in.TimeoutSeconds)*time.Second)
		if err != nil {
			return refuse("a delegation credential could not be issued: " + err.Error())
		}
		// The map is shared with the result, so the deferred revoke can
		// still record its outcome after the return value is built.
		credential = map[string]any{
			"twin_id":    cred.TwinID,
			"read_only":  true,
			"tools":      karakuriTools,
			"expires_at": cred.ExpiresAt.Format(time.RFC3339),
			"revoked":    true,
		}
		defer func() {
			// The action's context may be the reason it ended.
			rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), revokeTimeout)
			defer cancel()
			if err := e.issuer.Revoke(rctx, cred); err != nil {
				credential["revoked"] = false
				credential["revoke_error"] = err.Error()
			}
		}()
		if cred.Token != "" {
			scrub = func(s string) string { return strings.ReplaceAll(s, cred.Token, "[redacted]") }
		}
		in.MCP = &cliagent.MCPAttachment{
			ServerName: karakuriMCPServer,
			URL:        e.mcpURL,
			Token:      cred.Token,
			Tools:      karakuriTools,
		}
	}

	// A deletion leaves no commit to tell whose it was, so the agent's own
	// pushes are logged by a pre-push hook for the check, then removed. The
	// hook reaches the agent through its environment, never git config, which
	// the deployment's repository shares with every worktree and go-git.
	pushes := installPushLog(ctx, worktree, e.pushCheck.Cmd != "")
	if hook := pushes.env(in.Env); len(hook) > 0 {
		env := make(map[string]string, len(in.Env)+len(hook))
		for k, v := range in.Env {
			env[k] = v
		}
		for k, v := range hook {
			env[k] = v
		}
		in.Env = env
	}
	recorder := startCommentRecorder(ctx, e.vc, e.ownAuthors, asString(a.Params, "repo"), asString(a.Params, "branch"))
	var out cliagent.DelegateOutput
	unknown, err := sendWrite(ctx, func() (err error) {
		out, err = e.cli.Delegate(ctx, in)
		return err
	})
	// The agent was started, so every result from here on carries the run.
	run := codingAgentRun(e.cli.Name(), in, out, err)
	defer func() { result.AgentRuns = []environment.CodingAgentRun{run} }()
	postedKeys := recorder.finish(ctx)
	// The check and the push it gates come before the origin comparison, so
	// Karakuri's own push to the declared branch is read like any other.
	var checkDelta map[string]any
	checkFailure := ""
	if err == nil {
		if e.pushCheck.Cmd != "" {
			checkDelta, checkFailure = runPushCheck(ctx, e.pushCheck, worktree, asString(a.Params, "branch"))
			// A push with --no-verify skips the refusing hook; a branch that
			// moved while the check failed was moved by the agent.
			if checkFailure != "" {
				checkFailure = agentPushedNote(ctx, worktree, asString(a.Params, "branch"), refsBefore, checkFailure)
			}
			// The uncommitted work is kept on a side branch, never the
			// item's, as a failed run's is.
			if _, dirty := checkDelta[pushCheckUncommittedKey]; dirty {
				for k, v := range salvage(ctx, worktree) {
					checkDelta[k] = v
				}
			}
		} else {
			checkDelta = map[string]any{"push_check_declared": false}
		}
	}
	pushed, pushedErr := checkPushedRefs(ctx, worktree, declared, refsBefore, refsBeforeErr, pushes)
	// Read before the paths check joins its own violation, which is not about
	// refs.
	refsViolated := pushed != nil
	if pushedErr == nil {
		// A proposal stream's action declares the files it writes, and a
		// push to its branch that changed any other fails (ADR 030).
		var outside *environment.BoundsViolation
		outside, pushedErr = checkPushedPaths(ctx, worktree, plannedBranch(a.Params), pathGlobsParam(a.Params), refsBefore)
		pushed = joinViolations(pushed, outside)
	}
	logErr := pushes.remove()
	// What a Karakuri tool returned can be a stranger's prose (an audit row
	// holds pull-request titles), and the agent wrote everything after it
	// having read that. Decided from the calls the run made, not from what was
	// attached (ADR 021); the error of a run that failed is the run's text too.
	trust := environment.TrustOperator
	for _, u := range out.ToolUses {
		if strings.HasPrefix(u.Name, karakuriToolPrefix) {
			trust = environment.TrustThirdParty
			break
		}
	}
	if err != nil {
		delta := map[string]any{"adapter": e.cli.Name()}
		// A run its context ended says so, and says whether its process
		// group was seen to exit (Phase 37 step 2).
		if cut, groupExited := cliagent.RunCut(err); cut {
			delta["cut"] = true
			delta["group_exited"] = groupExited
		}
		if credential != nil {
			delta["delegation_credential"] = credential
		}
		// What the failed run wrote and did not commit is kept on a side
		// branch, never the item's, for the next pass to take or discard
		// (Phase 44 step 2). The run's own error stays the action's error.
		for k, v := range salvage(ctx, worktree) {
			if s, ok := v.(string); ok {
				v = scrub(s)
			}
			delta[k] = v
		}
		for k, v := range postedKeys {
			delta[k] = v
		}
		if pushedErr != nil {
			delta["pushed_refs_error"] = scrub(pushedErr.Error())
		}
		if logErr != nil {
			delta["push_log_error"] = scrub(logErr.Error())
		}
		msg := err.Error()
		if pushed != nil {
			msg = pushed.Reason + "; the run itself failed: " + msg
		}
		if refsViolated {
			delta["declared_refs"] = declaredBranches(declared, worktree)
		}
		failed := environment.ActionResult{Success: false, Trust: trust, Error: scrub(msg), StateDelta: delta, BoundsViolation: pushed, OutcomeUnknown: unknown}
		// A quota refusal is not a failure of the work, and the loop's act
		// step can only tell it apart by errors.Is, so it is returned as well
		// as reported (Phase 40 step 8). The chain is kept; only the text is
		// scrubbed of the delegation token. A bounds violation stays on the
		// result either way, so the loop still records it.
		if errors.Is(err, coreerrors.ErrProviderRateLimited) {
			return failed, &scrubbedError{text: failed.Error, cause: err}
		}
		return failed, nil
	}
	delta := map[string]any{
		"adapter":    e.cli.Name(),
		"summary":    scrub(out.Summary),
		"tool_uses":  out.ToolUses,
		"exit_code":  out.ExitCode,
		"raw_output": scrub(out.RawOutput),
	}
	for k, v := range postedKeys {
		delta[k] = v
	}
	for k, v := range checkDelta {
		if s, ok := v.(string); ok {
			v = scrub(s)
		}
		delta[k] = v
	}
	if credential != nil {
		delta["delegation_credential"] = credential
	}
	if logErr != nil {
		delta["push_log_error"] = scrub(logErr.Error())
	}
	// Only a result that returns the violation says what was declared: a
	// paths check that could not be made returns none.
	if refsViolated && (checkFailure != "" || pushedErr == nil) {
		delta["declared_refs"] = declaredBranches(declared, worktree)
	}
	if checkFailure != "" {
		if pushedErr != nil {
			delta["pushed_refs_error"] = scrub(pushedErr.Error())
		}
		return environment.ActionResult{Success: false, Trust: trust, Error: scrub(checkFailure), StateDelta: delta, ArtifactSHAs: out.ArtifactSHAs, BoundsViolation: pushed}, nil
	}
	// A push that could not be checked fails the action but is not a
	// violation: only a ref seen to move outside its bounds blocks the stream.
	if pushedErr != nil {
		return environment.ActionResult{Success: false, Trust: trust, Error: scrub(pushedErr.Error()), StateDelta: delta, ArtifactSHAs: out.ArtifactSHAs}, nil
	}
	if pushed != nil {
		return environment.ActionResult{Success: false, Trust: trust, Error: scrub(pushed.Reason), StateDelta: delta, ArtifactSHAs: out.ArtifactSHAs, BoundsViolation: pushed}, nil
	}
	return environment.ActionResult{Success: true, Trust: trust, StateDelta: delta, ArtifactSHAs: out.ArtifactSHAs}, nil
}

func (e *cliEnv) Subscribe(_ context.Context, _ environment.EventFilter) (<-chan environment.EnvironmentEvent, error) {
	ch := make(chan environment.EnvironmentEvent)
	return ch, nil
}

func (e *cliEnv) Snapshot(ctx context.Context) (environment.EnvironmentSnapshot, error) {
	obs, _ := e.Observe(ctx, environment.ObservationQuery{})
	return environment.EnvironmentSnapshot{SHA: obs.Version, EnvID: e.id, State: obs.State, Timestamp: obs.Timestamp}, nil
}

// ── helpers ──────────────────────────────────────────────────────────────────

func asString(m map[string]any, key string) string {
	if v, ok := m[key].(string); ok {
		return v
	}
	return ""
}

// codingAgentRun is the entry a result carries for one started agent run. The
// pack keeps nothing itself; the loop records it (Phase 54 step 1b).
func codingAgentRun(adapter string, in cliagent.DelegateInput, out cliagent.DelegateOutput, err error) environment.CodingAgentRun {
	return environment.CodingAgentRun{
		Adapter: adapter, Model: in.Model, PromptBytes: len(in.Prompt),
		Failed: err != nil, Usage: out.Usage,
	}
}

// scrubbedError carries an error whose text has had a secret taken out, with
// the original still reachable by errors.Is and errors.As.
type scrubbedError struct {
	text  string
	cause error
}

func (e *scrubbedError) Error() string { return e.text }
func (e *scrubbedError) Unwrap() error { return e.cause }

func noopObservation(id environment.EnvironmentID) environment.Observation {
	return environment.Observation{
		EnvID: id, State: map[string]any{"status": "noop"},
		Version: "noop-0", Timestamp: time.Now().UTC(),
	}
}

// statedOperator states the operator's trust on a result its environment left
// operator, for the tools the pack's server serves since Phase 39 step 6. The
// gateway reads a result stating no trust as third party (ADR 028 section b),
// so a result holding only what the pack or the plan wrote says so out loud;
// a result the environment marked third party stays third party.
func statedOperator(res environment.ActionResult) environment.ActionResult {
	if !res.Trust.IsThirdParty() {
		res.Trust = environment.TrustOperatorStated
	}
	return res
}

// noopAct used to return Success=true — masking inactive adapters and
// capabilities routed to the wrong env. Same lie PR #28 fixed for the
// standalone noopEnv, missed here. Now reports failure honestly so the
// audit log surfaces both (a) "adapter X is not active" and (b) "agent
// targeted env Y with a capability Y doesn't handle". Callers (gitEnv,
// ticketEnv, commsEnv, cliEnv) reach this when their adapter is nil/
// inactive or when the agent routes an unknown capability.
func noopAct(a environment.Action) environment.ActionResult {
	return environment.ActionResult{
		Success: false,
		Error:   fmt.Sprintf("capability %q has no active adapter on this env", a.CapabilityID),
		StateDelta: map[string]any{
			"action": string(a.CapabilityID),
			"status": "no_active_adapter",
		},
	}
}

// verifyEnv answers the two verification capabilities a command can settle.
//
// It runs the command the plan supplies and reports success by exit code,
// which is what "the tests pass" means. It deliberately ships no default
// command: a pack that guessed `go test ./...` would report a green suite on
// a repository that is not Go, and a verifier that can be wrong in that
// direction is worse than one that asks to be told.
//
// review and tech_lead_review are not here. They are judgements, not commands,
// and the delivery template now says so rather than naming a verifier that
// cannot answer them.
type verifyEnv struct {
	id    environment.EnvironmentID
	shell *shellEnv
	// git reads the files the branch's pull request changes, from the forge
	// paths_declared reads them from, so the loop can tell a run whose pass
	// edited its own measure (Phase 41 step 9).
	git *gitEnv
}

func newVerifyEnv(id environment.EnvironmentID, sh *shellEnv, vc versioncontrol.VersionControlAdapter) *verifyEnv {
	return &verifyEnv{id: id, shell: sh, git: &gitEnv{id: EnvGit, vc: vc}}
}

func (e *verifyEnv) ID() environment.EnvironmentID { return e.id }
func (e *verifyEnv) Domain() string                { return "software" }

func (e *verifyEnv) Observe(_ context.Context, _ environment.ObservationQuery) (environment.Observation, error) {
	state := map[string]any{
		"adapter":      "verify.exec",
		"capabilities": []string{"software.verify.run_tests", "software.verify.lint"},
	}
	return environment.Observation{
		EnvID: e.id, State: state, Version: stateVersion(state), Timestamp: time.Now().UTC(),
	}, nil
}

func (e *verifyEnv) Act(ctx context.Context, a environment.Action) (environment.ActionResult, error) {
	switch string(a.CapabilityID) {
	case "software.verify.run_tests", "software.verify.lint":
	case capCoverage:
		return e.coverage(ctx, a), nil
	case capFlakyTests:
		return e.flakyTests(ctx, a), nil
	case capWebBundle:
		return e.webBundleBytes(ctx, a), nil
	case capCLIStartup:
		return e.cliStartupMs(ctx, a), nil
	default:
		return failureResult(e.id, a.CapabilityID,
			fmt.Sprintf("verifyEnv does not handle capability %q", a.CapabilityID), nil), nil
	}
	if asString(a.Params, "cmd") == "" {
		return failureResult(e.id, a.CapabilityID,
			fmt.Sprintf("%s needs params.cmd: the command that decides it, e.g. 'go test ./... -count=1'", a.CapabilityID),
			nil), nil
	}
	unpushed, held, branchCheckErr := e.unpushedBranch(ctx, a.CapabilityID, a.Params)
	if held {
		return unpushed, nil
	}
	// Reuse the shell executor wholesale: the denylist, the workdir
	// confinement and the timeout are the same guarantees a verification
	// command needs, and a second copy of them would be a second set of bugs.
	params := a.Params
	if a.CapabilityID == "software.verify.run_tests" {
		// A copy, so the plan's own params still hold the command it wrote.
		params = make(map[string]any, len(a.Params))
		for k, v := range a.Params {
			params[k] = v
		}
		params["cmd"] = withGoTestJSON(asString(a.Params, "cmd"))
	}
	res, stdout := e.shell.run(ctx, environment.Action{
		CapabilityID: "software.act.shell_exec",
		Params:       params,
	})
	// A verifier measures and changes nothing, however its command was cut.
	res.OutcomeUnknown = false
	if res.StateDelta == nil {
		res.StateDelta = map[string]any{}
	}
	res.StateDelta["verifier"] = string(a.CapabilityID)
	if branchCheckErr != nil {
		res.StateDelta["branch_check_error"] = truncate(branchCheckErr.Error(), 500)
	}
	if asString(params, "cmd") != asString(a.Params, "cmd") {
		// The command was rewritten for -json, whose events crowd a failure's
		// message out of the 4000-byte head: carry the failures instead.
		if excerpt, ok := goTestJSONExcerpt(stdout); ok {
			res.StateDelta["stdout"] = excerpt
		}
	}
	settleOutsideTheWork(&res, asString(a.Params, "cmd"), stdout)
	if files, trust, ok := e.changedFiles(ctx, a.Params); ok {
		res.StateDelta["changed_files"] = files
		if trust.IsThirdParty() {
			res.Trust = trust
		}
	}
	return res, nil
}

// changedFiles reads the files the open pull request on params.branch
// changes, and their provenance, since a file name is typed by whoever wrote
// the pull request. ok is false when they cannot be read, and then the result
// carries no changed_files at all: an absent list is not an empty one, and the
// loop does not settle a criterion whose measure paths it cannot check.
func (e *verifyEnv) changedFiles(ctx context.Context, params map[string]any) (files []string, trust environment.Trust, ok bool) {
	branch := asString(params, "branch")
	if branch == "" || e.git.vc == nil || !e.git.vc.Active() {
		return nil, "", false
	}
	repo := asString(params, "repo")
	pr, found, err := e.git.branchPR(ctx, repo, branch, time.Time{})
	if err != nil || !found {
		return nil, "", false
	}
	files, err = e.git.vc.ChangedFiles(ctx, repo, pr.ID)
	if err != nil {
		return nil, "", false
	}
	if files == nil {
		files = []string{}
	}
	return files, prTrust([]versioncontrol.PRSummary{pr}), true
}

func (e *verifyEnv) Subscribe(_ context.Context, _ environment.EventFilter) (<-chan environment.EnvironmentEvent, error) {
	ch := make(chan environment.EnvironmentEvent)
	return ch, nil
}

func (e *verifyEnv) Snapshot(ctx context.Context) (environment.EnvironmentSnapshot, error) {
	obs, _ := e.Observe(ctx, environment.ObservationQuery{})
	return environment.EnvironmentSnapshot{SHA: obs.Version, EnvID: e.id, State: obs.State, Timestamp: obs.Timestamp}, nil
}

// stateVersion hashes an observation's state into the SHA the loop records and
// the reconcile supervisor compares.
//
// Keys are sorted before hashing. Ranging a Go map is randomised per iteration,
// so the same state hashed twice in a row produced two different SHAs — and
// every consumer of this value asks "is this the same as last time".
//
// The cost landed on the outer loop. reconcile.fingerprint feeds each
// environment's Snapshot().SHA into a composite, compares it against the SHA at
// the last convergence, and runs the expensive tier when they differ. With an
// unstable SHA they always differ, so every standing objective over gitEnv,
// ticketEnv, commsEnv, cliEnv, shellEnv or codebaseEnv ran the full loop on
// every sense tick — which is the entire economic argument of Phase 20
// inverted: the cheap tier exists so an objective can be checked every fifteen
// minutes all year and only spend money on the days something moved.
//
// sense.go sorts environment IDs before building the composite and says why in
// a comment — "an unsorted hash would report drift every time a pack's
// registration order changed". The per-environment SHA underneath it was
// unsorted the whole time.
func stateVersion(state map[string]any) string {
	keys := make([]string, 0, len(state))
	for k := range state {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var sb strings.Builder
	for _, k := range keys {
		fmt.Fprintf(&sb, "%s=%v;", k, state[k])
	}
	sum := sha256.Sum256([]byte(sb.String()))
	return hex.EncodeToString(sum[:])[:16]
}

// cliPrompt returns the task to hand the coding-agent CLI, and whether this
// capability is one the CLI environment serves.
//
// write_code and write_test are delegated rather than reimplemented. They were
// declared for three phases with no implementation at all: stepAct provisioned
// a worktree for them by name and then routed them to noopEnv, which returned
// "unimplemented" — so the capability with a workspace could not write, and
// delegate_to_cli, which can, was never given one. They are the same act with
// different emphasis, and saying so beats a second code path.
func cliPrompt(a environment.Action) (string, bool) {
	// Callers spell the task differently depending on the capability; accept
	// any of them rather than failing on vocabulary.
	task := asString(a.Params, "prompt")
	if task == "" {
		task = asString(a.Params, "task")
	}
	if task == "" {
		task = asString(a.Params, "instruction")
	}

	switch string(a.CapabilityID) {
	case "software.act.delegate_to_cli":
		return task, true
	case "software.act.write_code":
		return task, true
	case "software.act.write_test":
		if task == "" {
			return "", true
		}
		// Stated in the prompt rather than left to the capability's name: the
		// CLI receives text, and "write a test" is not implied by an ID it
		// never sees.
		return "Write tests only, no implementation changes. " + task, true
	}
	return "", false
}

// plannedBranch is the branch the plan declared for an action: the loop keeps
// it as planned_branch when it puts the worktree's own branch in
// params.branch, and an action run outside the loop names it as branch.
func plannedBranch(params map[string]any) string {
	if b := asString(params, "planned_branch"); b != "" {
		return b
	}
	return asString(params, "branch")
}
