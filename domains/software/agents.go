package software

import (
	"time"

	"github.com/bsenel/karakuri/internal/core/agent"
	"github.com/bsenel/karakuri/internal/core/capability"
)

// AgentProposer runs the proposal streams, market_discovery and
// engineering_backlog: a few autonomous actions, bounded by the templates'
// limits rather than by permitting none (Phase 40 step 10, ADR 030).
const AgentProposer agent.AgentID = "software.agent.proposer"

func softwareAgentDefinitions() []agent.Definition {
	mem := agent.MemoryConfig{
		WorkingWindowSize: 20,
		EpisodicRetention: 30 * 24 * time.Hour,
		SemanticEnabled:   true,
		ProceduralEnabled: true,
	}

	caps := func(ids ...string) []capability.CapabilityID {
		out := make([]capability.CapabilityID, len(ids))
		for i, id := range ids {
			out[i] = capability.CapabilityID(id)
		}
		return out
	}

	authority := func(maxAuto int, threshold float64, requiresApproval ...string) agent.AuthorityBounds {
		req := make([]capability.CapabilityID, len(requiresApproval))
		for i, id := range requiresApproval {
			req[i] = capability.CapabilityID(id)
		}
		return agent.AuthorityBounds{
			MaxAutonomousActions: maxAuto,
			ConfidenceThreshold:  threshold,
			RequiresApprovalFor:  req,
		}
	}

	// delegating lets an agent hand a task to a coding-agent CLI; every other
	// agent is bounded to no delegation (Phase 49).
	delegating := func(b agent.AuthorityBounds) agent.AuthorityBounds {
		b.CanDelegate = true
		return b
	}

	return []agent.Definition{
		{
			ID: "software.agent.strategist", Name: "Strategist", Domain: "software",
			Capabilities: caps("software.reason.research", "software.decide.prioritize_tasks", "software.act.write_design_doc"),
			Memory:       mem, ReasoningStrategy: agent.ReasoningReflexion,
			Authority: authority(0, 0.9, "software.act.write_code"),
			LLMHints:  capability.LLMHints{PreferredProvider: "claude", TemperatureMax: 0.7},
		},
		{
			ID: "software.agent.architect", Name: "Architect", Domain: "software",
			Capabilities: caps("software.reason.architecture_review", "software.act.write_design_doc", "software.verify.tech_lead_review"),
			Memory:       mem, ReasoningStrategy: agent.ReasoningTreeOfThought,
			Authority: authority(5, 0.8),
			LLMHints:  capability.LLMHints{PreferredProvider: "claude", TemperatureMax: 0.8},
		},
		{
			ID: "software.agent.researcher", Name: "Researcher", Domain: "software",
			Capabilities: caps("software.reason.research", "software.observe.fetch_commits", "software.observe.read_codebase"),
			Memory:       mem, ReasoningStrategy: agent.ReasoningReAct,
			Authority: authority(10, 0.7),
			LLMHints:  capability.LLMHints{PreferredProvider: "gemini", FallbackProvider: "claude", TemperatureMax: 0.6},
		},
		{
			ID: "software.agent.implementer", Name: "Implementer", Domain: "software",
			Capabilities: caps("software.act.write_code", "software.act.write_test", "software.verify.run_tests", "software.verify.lint"),
			Memory:       mem, ReasoningStrategy: agent.ReasoningChainOfThought,
			Authority: delegating(authority(20, 0.75)),
			LLMHints:  capability.LLMHints{PreferredProvider: "cursor", FallbackProvider: "claude", TemperatureMax: 0.3},
		},
		{
			ID: "software.agent.reviewer", Name: "Reviewer", Domain: "software",
			Capabilities: caps("software.verify.review", "software.verify.tech_lead_review", "software.reason.architecture_review"),
			Memory:       mem, ReasoningStrategy: agent.ReasoningReflexion,
			Authority: authority(0, 0.85),
			LLMHints:  capability.LLMHints{PreferredProvider: "copilot", FallbackProvider: "claude", TemperatureMax: 0.5},
		},
		{
			ID: "software.agent.sre", Name: "SRE", Domain: "software",
			Capabilities: caps(
				"software.observe.fetch_logs", "software.observe.fetch_metrics", "software.act.write_code", "software.verify.run_tests",
				CapRunRemediation, CapAlertsResolved,
			),
			Memory: mem, ReasoningStrategy: agent.ReasoningReAct,
			// Listing run_remediation here is the whole gate: a plan that
			// names it escalates whatever its confidence (ADR 015).
			Authority: delegating(authority(10, 0.8, "software.act.create_pr", CapMarkReady, CapRunRemediation)),
			LLMHints:  capability.LLMHints{PreferredProvider: "claude", TemperatureMax: 0.4},
		},
		{
			ID: "software.agent.watcher", Name: "Watcher", Domain: "software",
			Capabilities: caps(
				"software.observe.fetch_commits", "software.observe.fetch_prs",
				"software.observe.fetch_logs", "software.observe.fetch_metrics",
				"software.observe.read_codebase",
			),
			Memory: mem, ReasoningStrategy: agent.ReasoningReAct,
			Authority: authority(0, 0.95),
			LLMHints:  capability.LLMHints{PreferredProvider: "claude", TemperatureMax: 0.3},
		},
		{
			ID: AgentProposer, Name: "Proposer", Domain: "software",
			// What a proposal pass does: research or read, then write its
			// report or roadmap text. Nothing that merges, marks a pull request
			// ready or runs a shell outside a coding agent's allow-list.
			// create_pr is not listed because an agent holding it holds
			// mark_ready too (mark_ready_test.go); the coding agent opens the
			// pull request with its gh pr create tool, and a planned
			// software.act.create_pr is still held to the template's
			// base_branch limit.
			Capabilities: caps(
				"software.reason.research", "software.observe.fetch_prs", "software.observe.read_codebase",
				"software.act.write_code", "software.act.delegate_to_cli",
			),
			Memory: mem, ReasoningStrategy: agent.ReasoningReflexion,
			// Three: the write, the pull request and one retry of the write.
			// What those actions may hold is the templates' limits, which
			// confine a pass to its paths, its own branch and a pull request
			// against main (stream_limits.go).
			Authority: delegating(authority(3, 0.8)),
			LLMHints:  capability.LLMHints{PreferredProvider: "claude", TemperatureMax: 0.6},
		},
	}
}
