package agent

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/bsenel/karakuri/internal/core/capability"
	"github.com/bsenel/karakuri/internal/core/environment"
)

// Evidence is where the material a plan was drafted from came from.
//
// It carries only the sources whose payloads somebody outside this deployment
// wrote — the environments that declared environment.TrustThirdParty on an
// observation or an action result. Everything else is the operator's own
// infrastructure and needs no naming here.
//
// It is deliberately a set of names rather than the material itself. The policy
// does not read prose and does not rank it by how suspicious it looks: it
// answers "was a stranger's writing in front of the planner when it drafted
// this", which is a property that holds against attacks nobody has thought of
// yet, where a classifier is only as good as its last training set.
type Evidence struct {
	// ThirdParty names the environments that contributed such a payload,
	// sorted and deduplicated by WithSource so an escalation reason and the
	// audit row beside it read the same across runs.
	ThirdParty []string

	// Delivered is the work the iteration's observations say is already done.
	Delivered []environment.DeliveredWork

	// Delegating names the planned capabilities that declare Delegates, which
	// the caller reads off the capability registry; Decide keeps CanDelegate
	// against them (Phase 49).
	Delegating []capability.CapabilityID
}

// HasThirdParty reports whether a stranger's writing reached the planner.
func (e Evidence) HasThirdParty() bool { return len(e.ThirdParty) > 0 }

// WithSource returns a copy naming one more third-party source, deduplicated
// and sorted so an escalation reason reads the same across runs.
//
// Copy rather than mutate: the loop threads one Evidence value through six
// steps and two of them hand it to a policy that must not be able to widen it.
func (e Evidence) WithSource(envID string) Evidence {
	if envID == "" {
		return e
	}
	for _, existing := range e.ThirdParty {
		if existing == envID {
			return e
		}
	}
	next := make([]string, 0, len(e.ThirdParty)+1)
	next = append(next, e.ThirdParty...)
	next = append(next, envID)
	sort.Strings(next)
	// Only the sources change: the work an earlier observation reported
	// delivered is still delivered after a stranger's observation arrives.
	e.ThirdParty = next
	return e
}

// redoes returns the first delivered work a write names, and whether one does.
//
// A Ref names work the way a plan would, so a write names it when the Ref's
// words appear in its text in order, in any case, as whole words: "Phase 44
// Step 5" names "phase 44 step 5", where "phase 44 step 50" and "phase 44 step
// 15" do not. The text is matched rather than understood, so the check holds
// however a plan is worded as long as it says which work it is.
func (e Evidence) redoes(writes []string) (environment.DeliveredWork, bool) {
	for _, d := range e.Delivered {
		words := strings.Fields(d.Ref)
		if len(words) == 0 {
			continue
		}
		for i, w := range words {
			words[i] = regexp.QuoteMeta(w)
		}
		ref := regexp.MustCompile(`(?i)(?:^|[^\pL\pN])` + strings.Join(words, `\s+`) + `(?:$|[^\pL\pN])`)
		for _, w := range writes {
			if ref.MatchString(w) {
				return d, true
			}
		}
	}
	return environment.DeliveredWork{}, false
}

// Verdict is what a set of authority bounds permits for one plan.
type Verdict struct {
	// Escalate says the plan needs a human before any of it runs.
	Escalate bool
	// Reason names which bound escalated, in the words an operator reads on
	// the checkpoint. Empty when Escalate is false.
	Reason string
	// Allowed is how many of the plan's actions survive the autonomous-action
	// cap. It is not zero when Escalate is true: an escalating plan is shown
	// to the reviewer intact, and an approval falls straight through to the
	// act step, so an emptied plan would silently discard approved work.
	Allowed int
	// Refuse says the plan is outside its action limits under bounds that
	// refuse rather than escalate: none of it runs and no person is asked.
	// Reason names the violation (Phase 40 step 2).
	Refuse bool
}

// Decide applies the bounds to a plan and reports what they permit.
//
// It is the whole policy: every question about what an agent may do without
// asking is answered here, and stepDecide's job is to carry out the answer —
// write the audit row, raise the checkpoint, trim the plan. Splitting it out
// is what makes a declared bound testable by running it rather than by reading
// the field back, which is the distinction Phase 24 exists for. Four packs
// once wrote MaxAutonomousActions: 0 to mean "plans but never acts", one of
// them saying so in a comment on the line, while the loop read zero as "no cap
// at all" — and every test asserted the field *was* zero, none asserted what
// zero *did*.
//
// threshold is the effective confidence threshold, which an operator may lower
// for one iteration but never raise; callers pass the result of that
// adjustment rather than the declared value.
//
// ev is where the plan's material came from. It is a parameter rather than a
// new conditional over existing inputs because the bounds saw no observations and no
// per-action provenance at all: everything the policy knew was about the plan,
// and nothing about what the plan was drafted from. Adding the input is the
// change; the conditional is the small part.
//
// The order of the checks is load-bearing. A more specific reason wins: a plan
// that is both under-confident and unbounded reports the confidence, because
// that is the one the operator can act on. Provenance goes first for the same
// reason one step further: "a stranger's writing was in front of the planner"
// is a fact about the world, actionable by looking at the named source, where
// confidence is the model's own report on itself.
//
// writes is the text of each planned action that writes files, which is what
// a plan says it will do and so what it is checked against ev.Delivered.
func (b AuthorityBounds) Decide(confidence, threshold float64, plannedCapabilities []capability.CapabilityID, writes []string, ev Evidence) Verdict {
	v := Verdict{Allowed: len(plannedCapabilities)}

	// 1. Provenance. A plan drafted while somebody else's writing was in
	// evidence escalates, whatever autonomy its agent has earned — that is the
	// whole point, and an agent with UnlimitedActions is exactly the one this
	// is for. It names the source, because "which of these is somebody else's"
	// is the first thing a reviewer needs and the last thing the plan says.
	//
	// A plan with no actions does not escalate: there is nothing to approve,
	// and drafting is not acting. Same guard as the zero-cap rule below.
	if ev.HasThirdParty() && len(plannedCapabilities) > 0 {
		v.Escalate = true
		v.Reason = fmt.Sprintf("plan drew on material written outside this deployment: %s",
			strings.Join(ev.ThirdParty, ", "))
	}

	// 2. Delivered work. A plan whose write names work an observation says is
	// already done goes to a human with where it was done: redoing it is at
	// best wasted and at worst a second proposal racing the first. It
	// comes before confidence and the approval set because it is a fact about
	// this plan a reviewer checks in one click, where those say nothing about
	// this plan in particular.
	if d, ok := ev.redoes(writes); !v.Escalate && ok && len(plannedCapabilities) > 0 {
		v.Escalate = true
		v.Reason = fmt.Sprintf("plan redoes delivered work: %s is ticked on %s", d.Ref, d.Where)
		if len(d.SHAs) > 0 {
			v.Reason += " (" + strings.Join(d.SHAs, ", ") + ")"
		}
	}

	// 3. Confidence. A threshold of zero opts out rather than escalating
	// everything — an agent that declared no threshold has no opinion.
	if !v.Escalate && threshold > 0 && confidence < threshold {
		v.Escalate = true
		v.Reason = fmt.Sprintf("confidence %.2f below threshold %.2f", confidence, threshold)
	}

	// 4. Capabilities that need approval: the ones the bounds name, plus every
	// tool discovered from an MCP server.
	//
	// The MCP namespace is in the approval set by default because no pack can
	// put it there. RequiresApprovalFor is written when an agent is written, and
	// these IDs are read off a server at boot — an operator who wanted them
	// gated had no name to list, and one who did not want them gated would have
	// got autonomy over a tool nobody in this codebase wrote. So the default is
	// here, in the policy, and it is the third of ADR 022's four bounds: every
	// MCP action escalates on a fresh deployment.
	if !v.Escalate && (len(b.RequiresApprovalFor) > 0 || len(plannedCapabilities) > 0) {
		approvalSet := make(map[capability.CapabilityID]struct{}, len(b.RequiresApprovalFor))
		for _, c := range b.RequiresApprovalFor {
			approvalSet[c] = struct{}{}
		}
		for _, c := range plannedCapabilities {
			if capability.IsMCPCapability(c) {
				v.Escalate = true
				v.Reason = fmt.Sprintf("action %q is a tool discovered from an MCP server and requires approval", c)
				break
			}
			if _, requires := approvalSet[c]; requires {
				v.Escalate = true
				v.Reason = fmt.Sprintf("action %q requires approval", c)
				break
			}
		}
	}

	// 4b. Delegation. An agent bounded to no delegation does not hand a task to
	// a coding-agent CLI without a human approving the plan. It comes after the
	// approval set so a RequiresApprovalFor reason still wins, and it
	// escalates rather than refuses, so the person sees the plan (Phase 49).
	if !v.Escalate && !b.CanDelegate && len(ev.Delegating) > 0 {
		v.Escalate = true
		v.Reason = fmt.Sprintf("agent is bounded to no delegation: %q hands its task to a coding-agent CLI", ev.Delegating[0])
	}

	// 5. A cap of zero is the "draft and ask" bound: no autonomous actions at
	// all. It escalates rather than trimming, for the reason on Verdict.Allowed.
	if !v.Escalate && b.MaxAutonomousActions == 0 && len(plannedCapabilities) > 0 {
		v.Escalate = true
		v.Reason = "agent is bounded to no autonomous actions"
	}

	// 6. Trim to the cap. UnlimitedActions (negative) and zero both opt out of
	// trimming — zero because it escalated above. The cap applies whatever
	// escalated: an approval falls through to act, so the reviewer must be
	// shown the plan that will actually run, and the cap is what will run.
	if b.MaxAutonomousActions > 0 && v.Allowed > b.MaxAutonomousActions {
		v.Allowed = b.MaxAutonomousActions
	}

	return v
}
