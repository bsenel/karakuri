package software

import "github.com/bsenel/karakuri/internal/core/capability"

func softwareCapabilities() []capability.Capability {
	obs := func(id, name, desc string) capability.Capability {
		return capability.Capability{
			ID: capability.CapabilityID(id), Name: name, Domain: "software",
			Description:  desc,
			InputSchema:  capability.Schema{Type: "object", Properties: map[string]capability.SchemaProperty{}},
			OutputSchema: capability.Schema{Type: "object"},
		}
	}
	act := func(id, name, desc string, verifiable bool) capability.Capability {
		return capability.Capability{
			ID: capability.CapabilityID(id), Name: name, Domain: "software",
			Description: desc, Verifiable: verifiable,
			InputSchema:  capability.Schema{Type: "object", Properties: map[string]capability.SchemaProperty{}},
			OutputSchema: capability.Schema{Type: "object"},
		}
	}
	// writes marks a capability that produces files: Writes tells the core it
	// changes something. The worktree it runs in is the pack's own business,
	// kept by its server for every tool in fileWritingTools (Phase 39 step 4).
	writes := func(c capability.Capability) capability.Capability {
		c.Writes = true
		return c
	}
	// changesOutside marks a capability whose cut call may have changed
	// something outside the process, so its outcome is unknown (Phase 55).
	changesOutside := func(c capability.Capability) capability.Capability {
		c.ChangesOutside = true
		return c
	}
	// delegates marks a capability that hands its task to a coding-agent CLI
	// (cliPrompt in environments.go), so an agent bounded to no delegation
	// escalates a plan holding it (Phase 49).
	delegates := func(c capability.Capability) capability.Capability {
		c.Delegates = true
		return c
	}
	// run_tests' definition is the test files, so a pass that edits one changed
	// the measure with the work (Phase 41, decision 6). The web globs are what
	// web/ runs: vitest's include (web/vitest.config.ts) and Playwright's
	// testDir (web/playwright.config.ts).
	runTests := act("software.verify.run_tests", "Run Tests",
		"Execute test suite in worktree. Pass params.branch, and params.repo when it is not the bound one, "+
			"so the result names the files that branch's pull request changes; without them a criterion it verifies settles nothing", true)
	runTests.MeasurePaths = []string{"**/*_test.go", "web/src/**/*.test.ts", "web/src/**/*.test.tsx", "web/e2e/**/*.spec.ts"}
	// web_bundle_bytes measures a bundle an earlier step built; it builds
	// nothing itself (Phase 41 step 11).
	webBundle := act(capWebBundle, "Web Bundle Size",
		"Measure the bytes of the built web bundle: the sum of the apparent sizes of the regular files under params.dir, "+
			"a directory relative to params.workdir. Symlinks are not followed and nothing is built; build the bundle in an earlier step", true)
	webBundle.Metrics = []capability.Metric{{
		Name: "web_bundle_bytes", Unit: "bytes", Direction: capability.DirectionLowerIsBetter,
		Params: []capability.MetricParam{{Name: "dir", Type: capability.ParamString}},
	}}
	// cli_startup_ms times one run of a built CLI; a criterion takes the
	// median of several (Phase 41 step 11). capability.MetricParam has no list
	// type, so args is declared a string; the verifier takes a list of strings.
	cliStartup := act(capCLIStartup, "CLI Startup Time",
		"Time one run of a built CLI: the wall time in ms from starting params.binary, a path relative to params.workdir, "+
			"with params.args (a list of strings, default --help) to its exit, without a shell. One action is one sample; "+
			"plan one action per sample. A run that exits non-zero or does not exit within 30 s has no time", true)
	cliStartup.Metrics = []capability.Metric{{
		Name: "cli_startup_ms", Unit: "ms", Direction: capability.DirectionLowerIsBetter,
		Params: []capability.MetricParam{
			{Name: "binary", Type: capability.ParamString},
			{Name: "args", Type: capability.ParamString},
		},
	}}
	// coverage is the first verifier that declares a metric (Phase 41 step
	// 10). Its figure is defined by the test files of the measured packages,
	// so it declares them as its measure paths, the way run_tests does.
	coverage := act(capCoverage, "Coverage",
		"Measure the statement coverage of params.packages (Go package patterns) by running go test -coverprofile in params.workdir. "+
			"Pass params.branch, and params.repo when it is not the bound one, so the result names the files that branch's pull request changes", true)
	coverage.Metrics = []capability.Metric{{
		Name: "coverage", Unit: "percent", Direction: capability.DirectionHigherIsBetter,
		Params: []capability.MetricParam{{Name: "packages", Type: capability.ParamString}},
	}}
	coverage.MeasurePaths = []string{"**/*_test.go"}
	// flaky_tests counts over the same test files, so it declares them too.
	flakyTests := act(capFlakyTests, "Flaky Tests",
		"Count the tests of params.packages (Go package patterns) that both passed and failed over params.runs runs "+
			"(default 3, from 2 to 10) of go test -json in params.workdir. "+
			"Pass params.branch, and params.repo when it is not the bound one, so the result names the files that branch's pull request changes", true)
	flakyTests.Metrics = []capability.Metric{{
		Name: "flaky_tests", Unit: "count", Direction: capability.DirectionLowerIsBetter,
		Params: []capability.MetricParam{
			{Name: "packages", Type: capability.ParamString},
			{Name: "runs", Type: capability.ParamInteger},
		},
	}}
	flakyTests.MeasurePaths = []string{"**/*_test.go"}
	return append([]capability.Capability{
		// Inputs declared for the reason write_design_doc's are below. Neither
		// read requires an input; both fail rather than return an empty list
		// when the twin has no version control instance bound.
		{
			ID: "software.observe.fetch_commits", Name: "Fetch Commits", Domain: "software",
			Description: "Fetch recent commits from the twin's bound version control instance. Optional params.repo and params.since_days (default 7, max 90). Fails when no version control instance is bound. Result includes commits and count.",
			InputSchema: capability.Schema{
				Type: "object",
				Properties: map[string]capability.SchemaProperty{
					"repo":       {Type: "string", Description: "Repository to read. Defaults to the bound instance's repository"},
					"since_days": {Type: "integer", Description: "How far back to look, in days. Default 7, max 90"},
				},
			},
			OutputSchema: capability.Schema{Type: "object"},
		},
		{
			ID: "software.observe.fetch_prs", Name: "Fetch PRs", Domain: "software",
			Description: "Fetch pull requests from the twin's bound version control instance. Optional params.repo and params.since_days (default 7, max 90). Fails when no version control instance is bound. Result includes prs and count.",
			InputSchema: capability.Schema{
				Type: "object",
				Properties: map[string]capability.SchemaProperty{
					"repo":       {Type: "string", Description: "Repository to read. Defaults to the bound instance's repository"},
					"since_days": {Type: "integer", Description: "How far back to look, in days. Default 7, max 90"},
				},
			},
			OutputSchema: capability.Schema{Type: "object"},
		},
		// Inputs declared for the same reason write_design_doc's are below: a
		// capability whose inputs are undocumented is one models call with an
		// empty payload, and both of these refuse an empty payload.
		{
			ID: CapFetchLogs, Name: "Fetch Logs", Domain: "software",
			Description: "Fetch runtime logs from the twin's bound observability instance. Requires at least one of params.query and params.service. Optional params.since_minutes (default 60, max 1440) and params.limit (default 200). Result includes lines (time, service, message) and count.",
			InputSchema: capability.Schema{
				Type: "object",
				Properties: map[string]capability.SchemaProperty{
					"query":         {Type: "string", Description: "Text or backend query to match log lines against. Required unless service is given"},
					"service":       {Type: "string", Description: "Service whose logs to fetch. Required unless query is given"},
					"since_minutes": {Type: "integer", Description: "How far back to look, in minutes. Default 60, max 1440"},
					"limit":         {Type: "integer", Description: "Maximum number of lines to return. Default 200"},
				},
			},
			OutputSchema: capability.Schema{Type: "object"},
		},
		{
			ID: CapFetchMetrics, Name: "Fetch Metrics", Domain: "software",
			Description: "Fetch runtime metrics from the twin's bound observability instance. Requires params.query (in the backend's query language). Optional params.since_minutes (default 60, max 1440) and params.step_seconds (default 60). Result includes series (name, labels, points) and count.",
			InputSchema: capability.Schema{
				Type: "object",
				Properties: map[string]capability.SchemaProperty{
					"query":         {Type: "string", Description: "The metric query, in the bound backend's query language"},
					"since_minutes": {Type: "integer", Description: "How far back to look, in minutes. Default 60, max 1440"},
					"step_seconds":  {Type: "integer", Description: "Resolution of the returned points, in seconds. Default 60"},
				},
				Required: []string{"query"},
			},
			OutputSchema: capability.Schema{Type: "object"},
		},
		obs("software.observe.read_codebase", "Read Codebase", "Read the repository as evidence: the roadmap's deferred work, TODO density by package, packages with no tests, and where AGENTS.md rules live. Takes no params."),

		act("software.reason.architecture_review", "Architecture Review", "Evaluate a design against architectural principles", false),
		act("software.reason.research", "Research", "Research a topic across configured sources", false),

		act("software.decide.prioritize_tasks", "Prioritize Tasks", "Order a task list by impact and risk", false),

		changesOutside(writes(delegates(act("software.act.write_code", "Write Code", "Write implementation into an isolated worktree, via the configured coding-agent CLI", false)))),
		changesOutside(writes(delegates(act("software.act.write_test", "Write Test", "Write tests into an isolated worktree, via the configured coding-agent CLI", false)))),
		// Takes params.design: the document text. Declared here because a
		// capability whose only required input is undocumented is one models
		// call with an empty payload — and this one is planned by two agents
		// and required by a priority-9 hint before any write_code action, so
		// it is called often.
		{
			ID: "software.act.write_design_doc", Name: "Write Design Doc", Domain: "software",
			Description: "Produce mandatory design document before implementation. Requires params.design (the document text).",
			InputSchema: capability.Schema{
				Type: "object",
				Properties: map[string]capability.SchemaProperty{
					"design": {Type: "string", Description: "The design document: the problem, the approach, and what was rejected"},
				},
				Required: []string{"design"},
			},
			OutputSchema: capability.Schema{Type: "object"},
		},
		changesOutside(writes(act("software.act.create_pr", "Create PR", "Submit a worktree branch as a pull request", false))),
		// A forge call on a pull request that already exists, so no worktree.
		// Gated wherever create_pr is: marking ready asks a person to review.
		{
			ID: CapMarkReady, Name: "Mark PR Ready", Domain: "software", ChangesOutside: true,
			Description: "Take the open draft pull request on params.branch out of draft, only when its body has a checklist with every item ticked " +
				"and every check at its head is green. Requires params.branch; optional params.repo. It does not wait for pending checks; " +
				"a pull request already ready is a success with already_ready.",
			InputSchema: capability.Schema{
				Type: "object",
				Properties: map[string]capability.SchemaProperty{
					"branch": {Type: "string", Description: "The head branch of the group's pull request"},
					"repo":   {Type: "string", Description: "owner/name of the repository when it is not the bound one"},
				},
				Required: []string{"branch"},
			},
			OutputSchema: capability.Schema{Type: "object"},
		},
		// A forge call on an existing pull request. Only the review template
		// allows it; it posts a comment review and nothing else.
		{
			ID: CapPostReview, Name: "Post PR Review", Domain: "software", ChangesOutside: true,
			Description: "Post one comment review (never an approval or a request for changes) on the open pull request on params.branch. " +
				"Requires params.branch. Without params.body the action runs the branch's build and touched tests and composes the review from them. " +
				"A given params.body must have a 'What was run' and a 'What was not run' section and requires params.head_sha, the commit it was written for; " +
				"nothing is posted when that is not the current head. Optional params.repo.",
			InputSchema: capability.Schema{
				Type: "object",
				Properties: map[string]capability.SchemaProperty{
					"branch":   {Type: "string", Description: "The head branch of the pull request to review"},
					"body":     {Type: "string", Description: "The review: findings, then What was run and What was not run sections; leave out to have it composed from the runs"},
					"head_sha": {Type: "string", Description: "The head commit of the pull request the review was written for; required with body"},
					"repo":     {Type: "string", Description: "owner/name of the repository when it is not the bound one"},
				},
				Required: []string{"branch"},
			},
			OutputSchema: capability.Schema{Type: "object"},
		},
		delegates(capability.Capability{
			ID: CapJudgeDiff, Name: "Judge PR Diff", Domain: "software", ChangesOutside: true,
			Description: "Have one read-only coding agent judge the diff of the open pull request on params.branch, and post its verdict as one comment review " +
				"with the runs of the build and the touched tests. Requires params.branch and params.head_sha; optional params.repo. " +
				"The agent's tools are fixed and only read; nothing is posted when head_sha is not the current head.",
			InputSchema: capability.Schema{
				Type: "object",
				Properties: map[string]capability.SchemaProperty{
					"branch":   {Type: "string", Description: "The head branch of the pull request to review"},
					"head_sha": {Type: "string", Description: "The head commit of the pull request to judge"},
					"repo":     {Type: "string", Description: "owner/name of the repository when it is not the bound one"},
				},
				Required: []string{"branch", "head_sha"},
			},
			OutputSchema: capability.Schema{Type: "object"},
		}),
		changesOutside(act("software.act.create_ticket", "Create Ticket", "Create ticket in project management tool", false)),
		changesOutside(act("software.act.send_message", "Send Message", "Send a message via MessagingAdapter", false)),
		changesOutside(writes(delegates(act("software.act.delegate_to_cli", "Delegate to CLI Agent", "Hand a task to a coding-agent CLI (Claude Code, Cursor, Gemini, Copilot) in an isolated worktree", false)))),
		changesOutside(act("software.act.shell_exec", "Shell Exec", "Run a /bin/sh command with params.cmd (required), optional params.workdir and params.timeout_sec (max 600). Result includes exit_code, stdout, stderr. Dangerous patterns (rm -rf /, mkfs, sudo, curl|sh) are blocked.", true)),

		// Not shell_exec under another name: it names the alert it is for and
		// why, and the SRE agent's bounds escalate every call.
		{
			ID: CapRunRemediation, Name: "Run Remediation", Domain: "software", ChangesOutside: true,
			Description: "Run a /bin/sh command that changes a running system, to remediate one observed alert. Always escalated for approval under the SRE agent's bounds. Requires params.alert_id, params.rationale and params.cmd; optional params.workdir and params.timeout_sec (max 600). Result includes exit_code, stdout, stderr, alert_id and rationale. Dangerous patterns (rm -rf /, mkfs, sudo, curl|sh) are blocked.",
			InputSchema: capability.Schema{
				Type: "object",
				Properties: map[string]capability.SchemaProperty{
					"alert_id":    {Type: "string", Description: "ID of the observed alert this remediation is for, as observed"},
					"rationale":   {Type: "string", Description: "Why this command addresses that alert"},
					"cmd":         {Type: "string", Description: "The /bin/sh command to run"},
					"workdir":     {Type: "string", Description: "Directory to run the command in. Defaults to the environment's root"},
					"timeout_sec": {Type: "integer", Description: "Command timeout in seconds. Default 60, max 600"},
				},
				Required: []string{"alert_id", "rationale", "cmd"},
			},
			OutputSchema: capability.Schema{Type: "object"},
		},

		{
			ID: CapAlertsResolved, Name: "Alerts Resolved", Domain: "software",
			Description: "Verify that the alerts a remediation was for are no longer open, by asking the twin's bound observability instance what is firing or acknowledged. Requires params.alert_ids. Result includes resolved and still_open; it fails while any named alert is open, and when the instance could not be asked.",
			Verifiable:  true,
			InputSchema: capability.Schema{
				Type: "object",
				Properties: map[string]capability.SchemaProperty{
					"alert_ids": {Type: "array", Description: "IDs of the alerts the remediation was for, as observed. A list of strings, or one comma-separated string"},
				},
				Required: []string{"alert_ids"},
			},
			OutputSchema: capability.Schema{Type: "object"},
		},
		// The runtime verifiers (Phase 41 step 12). Each reads the latest point
		// of the one series params.query returns, already in the declared unit.
		observabilityVerifier(CapP95Latency, "P95 Latency", "p95_latency_ms", "ms",
			"Measure p95_latency_ms, in ms, from the twin's bound observability instance. Requires params.query, in the backend's query language, whose result is already in ms; optional params.since_minutes (default 60, max 1440). The value is the latest point of exactly one series. No data is inconclusive: no_data, never 0."),
		observabilityVerifier(CapErrorRate, "Error Rate", "error_rate", "ratio",
			"Measure error_rate, as a ratio, from the twin's bound observability instance. Requires params.query, in the backend's query language, whose result is already a ratio; optional params.since_minutes (default 60, max 1440). The value is the latest point of exactly one series. No data is inconclusive: no_data, never 0."),
		// The stream verifiers. Each returns the criterion's state in
		// result.state ("met", "not_met" or "inconclusive") and, when
		// inconclusive, the reason in result.reason; it succeeds only when met.
		{
			ID: CapStreamPR, Name: "Stream PR", Domain: "software",
			Description: "Verify that the open pull request on the stream's branch was opened or updated in this pass, by asking the twin's bound version control instance. Requires params.branch and params.since (RFC 3339, the start of the pass). No such pull request is inconclusive: no_data, never a failure.",
			Verifiable:  true,
			InputSchema: capability.Schema{
				Type: "object",
				Properties: map[string]capability.SchemaProperty{
					"branch": {Type: "string", Description: "The stream's branch, the pull request's head"},
					"since":  {Type: "string", Description: "When the pass began, as an RFC 3339 time"},
					"repo":   {Type: "string", Description: "Repository to read. Defaults to the bound instance's repository"},
				},
				Required: []string{"branch", "since"},
			},
			OutputSchema: capability.Schema{Type: "object"},
		},
		{
			ID: CapCIGreen, Name: "CI Green", Domain: "software",
			Description: "Verify that every check at the head commit of the open pull request on params.branch completed with success. Waits up to params.wait_sec (default 120, max 900, 0 for no wait) for pending checks. A failure is not_met; a check still pending when the wait ends, skipped or neutral is inconclusive: not_run; no check at the head is inconclusive: no_data.",
			Verifiable:  true,
			InputSchema: capability.Schema{
				Type: "object",
				Properties: map[string]capability.SchemaProperty{
					"branch":   {Type: "string", Description: "The stream's branch, the pull request's head"},
					"wait_sec": {Type: "integer", Description: "How long to wait for pending checks, in seconds. Default 120, max 900"},
					"repo":     {Type: "string", Description: "Repository to read. Defaults to the bound instance's repository"},
				},
				Required: []string{"branch"},
			},
			OutputSchema: capability.Schema{Type: "object"},
		},
		{
			ID: CapPathsDeclared, Name: "Paths Declared", Domain: "software",
			Description: "Verify that the diff of the open pull request on params.branch touches only params.paths, globs where ** is any number of directories. Not met names the paths outside; an empty diff is inconclusive: no_data.",
			Verifiable:  true,
			InputSchema: capability.Schema{
				Type: "object",
				Properties: map[string]capability.SchemaProperty{
					"branch": {Type: "string", Description: "The stream's branch, the pull request's head"},
					"paths":  {Type: "array", Description: "Path globs the diff may touch, e.g. docs/research/**. A list of strings, or one comma-separated string"},
					"repo":   {Type: "string", Description: "Repository to read. Defaults to the bound instance's repository"},
				},
				Required: []string{"branch", "paths"},
			},
			OutputSchema: capability.Schema{Type: "object"},
		},
		{
			ID: CapPRsReviewed, Name: "PRs Reviewed", Domain: "software",
			Description: "Verify that no open, ready stream pull request lacks a review at its head commit, by asking the twin's bound version control instance. Met when none is listed, including when there is nothing to review; not met names each one; reviews that cannot be read are inconclusive: verifier_error. Optional params.repo.",
			Verifiable:  true,
			InputSchema: capability.Schema{
				Type: "object",
				Properties: map[string]capability.SchemaProperty{
					"repo": {Type: "string", Description: "Repository to read. Defaults to the bound instance's repository"},
				},
			},
			OutputSchema: capability.Schema{Type: "object"},
		},
		runTests,
		coverage,
		flakyTests,
		webBundle,
		cliStartup,
		act("software.verify.lint", "Lint", "Run linter in worktree", true),
		act("software.verify.review", "Code Review", "Peer review of an artifact", true),
		act("software.verify.tech_lead_review", "Tech Lead Review", "Senior review of an artifact against design doc", true),

		act("software.learn.extract_patterns", "Extract Patterns", "Extract reusable patterns from completed objective", false),
		act("software.learn.update_tech_radar", "Update Tech Radar", "Update the team's technology assessment", false),
	}, telemetryMetricCapabilities()...)
}

// observabilityVerifier declares a verifier that measures one lower-is-better
// metric from the bound observability instance, with the query that computes
// it and the window to read.
func observabilityVerifier(id, name, metric, unit, desc string) capability.Capability {
	return capability.Capability{
		ID: capability.CapabilityID(id), Name: name, Domain: "software",
		Description: desc, Verifiable: true,
		InputSchema: capability.Schema{
			Type: "object",
			Properties: map[string]capability.SchemaProperty{
				"query":         {Type: "string", Description: "The metric query, in the bound backend's query language, whose result is already in " + unit},
				"since_minutes": {Type: "integer", Description: "How far back to look, in minutes. Default 60, max 1440"},
			},
			Required: []string{"query"},
		},
		OutputSchema: capability.Schema{Type: "object"},
		Metrics: []capability.Metric{{
			Name: metric, Unit: unit, Direction: capability.DirectionLowerIsBetter,
			Params: []capability.MetricParam{
				{Name: "query", Type: capability.ParamString},
				{Name: "since_minutes", Type: capability.ParamInteger},
			},
		}},
	}
}
