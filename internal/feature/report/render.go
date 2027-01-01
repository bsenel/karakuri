package report

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	coreagent "github.com/bsenel/karakuri/internal/core/agent"
	"github.com/bsenel/karakuri/internal/core/digest"
	"github.com/bsenel/karakuri/internal/core/providerquota"
)

// render asks an agent to write the narrative, and falls back to a plain
// rendering when it cannot.
//
// The fallback is not a degraded mode to be tolerated — it is the contract.
// The structured digest already contains everything the reader needs, and a
// report that failed to arrive because a model was rate-limited would be a
// worse outcome than a plainer one that did. So the model writes the prose and
// nothing else: it never decides what is in the report, and it never decides
// what needs a decision.
func (s *Service) render(ctx context.Context, d digest.Digest) string {
	plain := Plain(d)
	if s.factory == nil {
		return plain
	}

	agent, err := s.factory.New(ctx, coreagent.Definition{
		ID:                "karakuri-reporter",
		Name:              "Reporter",
		Domain:            "universal",
		ReasoningStrategy: coreagent.ReasoningChainOfThought,
	})
	if err != nil {
		return plain
	}

	facts, err := json.MarshalIndent(struct {
		digest.Digest
		Prose string `json:"prose,omitempty"`
	}{Digest: d}, "", "  ")
	if err != nil {
		return plain
	}

	out, err := agent.Run(ctx, coreagent.Input{
		Task: reporterPrompt + "\n\n" + string(facts),
		// A digest covers a twin, so it names no objective.
		Call: coreagent.Call{Kind: coreagent.CallReport},
	})
	if err != nil || strings.TrimSpace(out.Content) == "" {
		slog.Debug("digest prose fell back to the plain rendering", "err", err)
		return plain
	}
	// The plain rendering is appended rather than replaced. The prose is a
	// summary and summaries lose things; the reader who wants the numbers
	// should not have to ask for a second report.
	return strings.TrimSpace(out.Content) + "\n\n---\n\n" + plain
}

const reporterPrompt = `Write a short status brief from the JSON below. You are summarising what an
autonomous system did on somebody's behalf while they were not watching.

Rules:
- Lead with anything that needs a decision, then anything that failed or was
  paused, then what went well. Do not bury a blocked objective under good news.
- Report only what the JSON says. Do not infer causes, do not estimate, and do
  not suggest actions the data does not support.
- If a number is absent, say it is absent rather than treating it as zero.
- Six sentences at most. No preamble, no sign-off, no markdown headings.`

// Plain renders the digest without a model.
//
// Deliberately complete rather than pretty: this is what gets delivered when
// no agent is available, and it is appended beneath the prose when one is, so
// it has to stand on its own.
func Plain(d digest.Digest) string {
	var b strings.Builder

	name := d.TwinName
	if name == "" {
		name = d.TwinID
	}
	fmt.Fprintf(&b, "%s — %s to %s\n",
		name, d.Since.Format(time.RFC1123), d.Until.Format(time.RFC1123))

	if len(d.Decisions) > 0 {
		// First, always. This is why the report is sent rather than left in a
		// console somebody might open.
		fmt.Fprintf(&b, "\nDecisions I need from you (%d)\n", len(d.Decisions))
		for _, dec := range d.Decisions {
			fmt.Fprintf(&b, "  · %s\n", dec.Summary)
			if dec.ObjectiveTitle != "" {
				fmt.Fprintf(&b, "    on: %s\n", dec.ObjectiveTitle)
			}
			if len(dec.Proposed) > 0 {
				fmt.Fprintf(&b, "    proposed: %s\n", strings.Join(dec.Proposed, ", "))
			}
			fmt.Fprintf(&b, "    waiting %s · %s · krk checkpoint resolve %s\n",
				roughly(dec.Age(d.Until)), strings.Join(dec.Options, "|"), dec.CheckpointID)
		}
	}

	if len(d.AutonomyChanges) > 0 {
		b.WriteString("\nAutonomy\n")
		for _, a := range d.AutonomyChanges {
			verb := "narrowed to"
			if a.Promoted() {
				verb = "widened to"
			}
			fmt.Fprintf(&b, "  · %s %s %s (%s)\n", a.ObjectiveTitle, verb, a.To, a.Reason)
		}
	}

	// Below the decisions and above the roll-call: an exhausted budget is not
	// a decision — it clears itself at the window boundary and needs nobody —
	// but it is the reason an objective's numbers look quiet, and a reader
	// should meet it before the numbers rather than after.
	if len(d.Exhausted) > 0 {
		b.WriteString("\nStopped for want of budget\n")
		for _, x := range d.Exhausted {
			fmt.Fprintf(&b, "  · %s — deferred %s", x.ObjectiveTitle, times(x.Times))
			if x.Ceiling > 0 {
				fmt.Fprintf(&b, " against a ceiling of %.2f", x.Ceiling)
			}
			if x.InterruptedBy != "" {
				fmt.Fprintf(&b, ", last one %s", x.InterruptedBy)
			}
			if !x.ResumesAt.IsZero() {
				fmt.Fprintf(&b, "; resumes %s", x.ResumesAt.UTC().Format("15:04 MST"))
			}
			b.WriteString("\n")
		}
		b.WriteString("  Nothing to do: a budget clears itself. Raise it only if this cadence is worth more.\n")
	}

	if len(d.Objectives) > 0 {
		b.WriteString("\nStanding objectives\n")
		for _, o := range d.Objectives {
			fmt.Fprintf(&b, "  · %s — %s\n", o.Title, o.Status)
			// Senses first: the ratio between the two is the answer to "is
			// this costing me anything", and a line that showed only the
			// reconciles would make a well-behaved objective look idle.
			fmt.Fprintf(&b, "    %d checks, %d reconciles, %d actions", o.Senses, o.Reconciles, o.Actions)
			if o.DriftDetected > 0 {
				fmt.Fprintf(&b, ", %d drifts", o.DriftDetected)
			}
			if o.Escalations > 0 {
				fmt.Fprintf(&b, ", %d escalations", o.Escalations)
			}
			if o.Failures > 0 {
				fmt.Fprintf(&b, ", %d failures", o.Failures)
			}
			// Apart from failures, each under its own name, in a stable order.
			endings := make([]string, 0, len(o.Endings))
			for name := range o.Endings {
				endings = append(endings, name)
			}
			sort.Strings(endings)
			for _, name := range endings {
				fmt.Fprintf(&b, ", %d %s", o.Endings[name], name)
			}
			fmt.Fprintf(&b, " · criteria %.0f%%\n", o.CriteriaMet*100)
			for _, c := range o.Criteria {
				state := string(c.State)
				if c.Reason != "" {
					state += ": " + string(c.Reason)
				}
				fmt.Fprintf(&b, "    %s %s for %s", c.ID, state, passes(c.Passes))
				if c.Description != "" {
					fmt.Fprintf(&b, " — %s", c.Description)
				}
				b.WriteString("\n")
			}
			// Apart from the gate: optional criteria are a score, and a
			// partial one is expected rather than a failure.
			if o.Progress != nil {
				fmt.Fprintf(&b, "    progress %s of %s on optional criteria\n", weight(o.Progress.Earned), weight(o.Progress.Of))
			}
			if o.Paused {
				fmt.Fprintf(&b, "    PAUSED: %s\n", o.PausedWhy)
			} else if o.LastError != "" {
				fmt.Fprintf(&b, "    last error: %s\n", o.LastError)
			}
		}
	}

	writeQuota(&b, d.Quota)

	b.WriteString("\nSpend\n")
	switch {
	case !d.Spend.Priced:
		// Not the same as free, and saying so is the difference between a
		// report that is honest and one that is reassuring.
		b.WriteString("  not priced — no rate table is configured, so units were counted and nothing was costed\n")
	default:
		fmt.Fprintf(&b, "  %.2f\n", d.Spend.Cost)
		for provider, amount := range d.Spend.ByProvider {
			if provider == "" {
				provider = "(unattributed)"
			}
			fmt.Fprintf(&b, "  · %s %.2f\n", provider, amount)
		}
	}

	return b.String()
}

// writeQuota writes the provider quota section. Anything but a known state reads
// unknown, the zero value included: nothing was seen, which is not nothing used.
func writeQuota(b *strings.Builder, q providerquota.Status) {
	b.WriteString("\nProvider quota\n")
	if q.State != providerquota.StateKnown {
		b.WriteString("  unknown")
		if q.Reason != "" {
			fmt.Fprintf(b, " — %s", q.Reason)
		}
		b.WriteString("\n")
		return
	}
	for _, w := range q.Windows {
		used, resets := "not reported", "not reported"
		if w.UsedShare != nil {
			used = fmt.Sprintf("%.0f%%", *w.UsedShare*100)
		}
		if w.ResetsAt != nil {
			resets = w.ResetsAt.Format(time.RFC1123)
		}
		fmt.Fprintf(b, "  · %s — used %s, resets %s\n", w.Name, used, resets)
	}
}

// roughly renders a duration the way somebody reads it aloud. "waiting 3 days"
// lands; "waiting 76h12m4.331s" does not.
func roughly(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "less than a minute"
	case d < time.Hour:
		return plural(int(d.Minutes()), "minute")
	case d < 48*time.Hour:
		return plural(int(d.Hours()), "hour")
	default:
		return plural(int(d.Hours()/24), "day")
	}
}

func plural(n int, unit string) string {
	if n == 1 {
		return fmt.Sprintf("1 %s", unit)
	}
	return fmt.Sprintf("%d %ss", n, unit)
}

func passes(n int) string {
	if n == 1 {
		return "1 pass"
	}
	return fmt.Sprintf("%d passes", n)
}

// weight renders a criterion weight to two places without trailing zeros,
// keeping one so a whole weight reads as 1.0 rather than 1.
func weight(w float64) string {
	s := strconv.FormatFloat(math.Round(w*100)/100, 'f', -1, 64)
	if !strings.Contains(s, ".") {
		s += ".0"
	}
	return s
}

// times renders a count the way a sentence wants it.
func times(n int) string {
	if n == 1 {
		return "once"
	}
	return fmt.Sprintf("%d times", n)
}
