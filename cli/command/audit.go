package command

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

// auditKinds are the event kinds the server records, for the help, the --kind
// text and the check that refuses a typo.
var auditKinds = []string{
	"execute", "escalation", "approval", "modification", "rejection",
	"authz_denied", "promotion", "demotion", "clean_run_withheld", "stop",
	"baseline", "target", "measurement", "run_end", "plan", "refusal",
	"supersession", "quota_deferral", "already_delivered",
	"delegation_credential_issued", "set_aside", "taken_up",
}

// wrapList joins words with commas, breaking a line before it passes width.
func wrapList(words []string, width int) string {
	var b strings.Builder
	line := 0
	for i, w := range words {
		switch {
		case i == 0:
		case line+len(w)+2 > width:
			b.WriteString(",\n")
			line = 0
		default:
			b.WriteString(", ")
			line += 2
		}
		b.WriteString(w)
		line += len(w)
	}
	return b.String()
}

func auditCmd() *cobra.Command {
	var (
		objectiveID     string
		agentID         string
		kind            string
		provider        string
		model           string
		template        string
		since           string
		limit           int
		boundsViolation bool
		violationOnly   bool
	)
	cmd := &cobra.Command{
		Use:   "audit",
		Short: "Inspect the authority-bounds audit log",
		Long: `Reads tool_events filtered by kind, objective, agent, or
bounds-violation status, or by what produced the decision: the provider
and model that drafted the plan, and the template the objective was
created from. Each row lists its provider, model, answered_model,
template_id and autonomy_rung where one was recorded. model is the id
that was requested and answered_model the id the response named. A row
with outcome_unknown is a call that was cut: its write may or may not
have happened.
Default is the 50 most recent entries across all kinds.

Kinds: ` + wrapList(auditKinds, 70) + `.`,
		Example: `  krk audit
  krk audit --violations-only --limit 20
  krk audit --kind escalation --since 2026-10-01T00:00:00Z
  krk audit --objective <objective-id> --output json`,
		RunE: func(c *cobra.Command, _ []string) error {
			// A blank filter would be dropped, and every entry listed would read
			// as the filtered answer.
			for _, f := range []struct{ flag, give string }{
				{"objective", "the objective ID, as shown by 'krk objective list'"},
				{"agent", "the agent_id field of 'krk audit --output json'"},
				{"kind", "one of " + strings.Join(auditKinds, ", ")},
				{"provider", "the provider that drafted the plan"},
				{"model", "the model that drafted the plan"},
				{"template", "the template the objective was created from"},
				{"since", "an RFC3339 time such as 2026-10-01T00:00:00Z"},
			} {
				if givenBlank(c, f.flag) {
					return fmt.Errorf("--%s is empty; give %s, or leave --%s out to list entries without that filter", f.flag, f.give, f.flag)
				}
			}
			// The server ignores a --since it cannot parse and answers with
			// unfiltered rows, so refuse it before asking.
			if since != "" {
				if _, err := time.Parse(time.RFC3339, since); err != nil {
					return fmt.Errorf("--since %q is not an RFC3339 timestamp; give a date, a time and a zone, e.g. `krk audit --since 2026-10-01T00:00:00Z`", since)
				}
			}
			// An unknown kind matches nothing, which reads as an empty log.
			if kind != "" && !slices.Contains(auditKinds, kind) {
				return fmt.Errorf("--kind %q is not an event kind; give one of %s", kind, strings.Join(auditKinds, ", "))
			}
			if err := refuseNegative("--limit", limit, "give 0 for the server's default of 100, or a count above it, e.g. --limit 20"); err != nil {
				return err
			}
			q := url.Values{}
			if objectiveID != "" {
				q.Set("objective_id", objectiveID)
			}
			if agentID != "" {
				q.Set("agent_id", agentID)
			}
			if kind != "" {
				q.Set("kind", kind)
			}
			if provider != "" {
				q.Set("provider", provider)
			}
			if model != "" {
				q.Set("model", model)
			}
			if template != "" {
				q.Set("template", template)
			}
			if since != "" {
				q.Set("since", since)
			}
			if limit > 0 {
				q.Set("limit", itoa(limit))
			}
			if c.Flags().Changed("bounds-violation") {
				if boundsViolation {
					q.Set("bounds_violation", "true")
				} else {
					q.Set("bounds_violation", "false")
				}
			} else if violationOnly {
				q.Set("bounds_violation", "true")
			}
			path := "/audit"
			if encoded := q.Encode(); encoded != "" {
				path += "?" + encoded
			}
			data, status, err := api.Get(path)
			if err != nil {
				return err
			}
			if status >= http.StatusBadRequest {
				return fmt.Errorf("list audit entries: %s", refusal(data, status))
			}
			if filters := auditFilters(c); filters != "" {
				printList(c, data, "audit entries match "+filters, "Drop a filter to see more, or all of them: krk audit")
			} else {
				printList(c, data, "audit entries", "")
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&objectiveID, "objective", "", "Show only this objective's entries, by objective ID from 'krk objective list'")
	cmd.Flags().StringVar(&agentID, "agent", "", "Show only entries recorded by this agent, by the agent_id field of 'krk audit --output json'")
	cmd.Flags().StringVar(&kind, "kind", "", "Filter by one event kind: "+strings.Join(auditKinds, "|"))
	cmd.Flags().StringVar(&provider, "provider", "", "Filter by the provider that drafted the plan")
	cmd.Flags().StringVar(&model, "model", "", "Filter by the model that drafted the plan")
	cmd.Flags().StringVar(&template, "template", "", "Filter by the template the objective was created from")
	cmd.Flags().StringVar(&since, "since", "", "Show events on or after this RFC3339 timestamp, e.g. 2026-10-01T00:00:00Z; any other format is refused")
	cmd.Flags().IntVar(&limit, "limit", 50, "Max entries to return, newest first; 0 asks for the server's default of 100")
	cmd.Flags().BoolVar(&boundsViolation, "bounds-violation", false, "Show only entries that broke their authority bounds (--bounds-violation) or only those that kept them (--bounds-violation=false); omit it to show both")
	cmd.Flags().BoolVar(&violationOnly, "violations-only", false, "Shorthand for --bounds-violation=true")
	cmd.AddCommand(auditExportCmd())
	return cmd
}

// auditFilters spells the filters the query was narrowed by, as they would be
// typed, or "" when there were none.
func auditFilters(c *cobra.Command) string {
	var given []string
	for _, name := range []string{"objective", "agent", "kind", "provider", "model", "template", "since"} {
		if value := c.Flag(name).Value.String(); value != "" {
			given = append(given, "--"+name+" "+shellWord(value))
		}
	}
	// --bounds-violation wins over --violations-only when both are given, and
	// --violations-only=false filters nothing.
	switch {
	case c.Flags().Changed("bounds-violation"):
		if c.Flag("bounds-violation").Value.String() == "true" {
			given = append(given, "--bounds-violation")
		} else {
			given = append(given, "--bounds-violation=false")
		}
	case c.Flag("violations-only").Value.String() == "true":
		given = append(given, "--violations-only")
	}
	return strings.Join(given, " ")
}

func auditExportCmd() *cobra.Command {
	var from, to, out string
	cmd := &cobra.Command{
		Use:   "export",
		Short: "Export the audit log for a closed window",
		Long: `Fetches the audit export for the window [from, to) and writes the
server's bytes exactly as received: to stdout, or to the file --out names.
The SHA-256 of those bytes is printed to stderr, so two exports of one
window can be compared. The global --output format does not apply.`,
		Example: `  krk audit export --from 2026-09-01T00:00:00Z --to 2026-10-01T00:00:00Z
  krk audit export --from 2026-09-01T00:00:00Z --to 2026-10-01T00:00:00Z --out audit-2026-09.json`,
		RunE: func(c *cobra.Command, _ []string) error {
			if err := checkWindow(from, to); err != nil {
				return err
			}
			// Look for the directory now, so a long export is not produced
			// and then lost. Nothing is created or truncated here.
			if out != "" {
				dir := filepath.Dir(out)
				if info, err := os.Stat(dir); err != nil {
					return fmt.Errorf("audit export: --out %s: %w\nCheck that the directory of --out exists, or give another path", out, err)
				} else if !info.IsDir() {
					return fmt.Errorf("audit export: --out %s: %s is not a directory\nGive a path inside a directory", out, dir)
				}
			}
			q := url.Values{}
			q.Set("from", from)
			q.Set("to", to)
			data, status, err := api.Get("/audit/export?" + q.Encode())
			if err != nil {
				return err
			}
			// A 400 is a refused window: a bound that is not RFC3339, or a
			// window that has not ended yet.
			if status == http.StatusBadRequest {
				return fmt.Errorf("audit export: %s\nGive --from and --to as RFC3339 timestamps with --to in the past, e.g. --from 2026-09-01T00:00:00Z --to 2026-10-01T00:00:00Z", refusal(data, status))
			}
			if status < 200 || status > 299 {
				return fmt.Errorf("audit export: %s\nThe server could not produce the export; try again, or narrow the window with --from and --to", refusal(data, status))
			}
			if out != "" {
				if err := os.WriteFile(out, data, 0o600); err != nil {
					return fmt.Errorf("audit export: %w\nCheck that the directory of --out exists, that you may write there, and that the disk has room", err)
				}
				saySucceeded(c, status, "audit export written to %s", out)
			} else if _, err := c.OutOrStdout().Write(data); err != nil {
				return err
			}
			sum := sha256.Sum256(data)
			fmt.Fprintln(c.ErrOrStderr(), hex.EncodeToString(sum[:]))
			return nil
		},
	}
	cmd.Flags().StringVar(&from, "from", "", "Start of the window, inclusive, as an RFC3339 timestamp, e.g. 2026-09-01T00:00:00Z (required)")
	cmd.Flags().StringVar(&to, "to", "", "End of the window, exclusive, as an RFC3339 timestamp in the past, e.g. 2026-10-01T00:00:00Z (required)")
	cmd.Flags().StringVar(&out, "out", "", "Write the export to this file instead of stdout")
	_ = cmd.MarkFlagRequired("from")
	_ = cmd.MarkFlagRequired("to")
	return cmd
}

// checkWindow refuses an export window the server could only refuse, naming
// the flag that is wrong.
func checkWindow(from, to string) error {
	var bounds [2]time.Time
	for i, f := range []struct{ flag, value string }{{"--from", from}, {"--to", to}} {
		t, err := time.Parse(time.RFC3339, f.value)
		if err != nil {
			return fmt.Errorf("%s %q is not an RFC3339 timestamp; give a date, a time and a zone, e.g. %s 2026-09-01T00:00:00Z", f.flag, f.value, f.flag)
		}
		bounds[i] = t
	}
	if !bounds[1].After(bounds[0]) {
		return fmt.Errorf("--to %s is not after --from %s; give a --to later than --from", to, from)
	}
	return nil
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	const digits = "0123456789"
	neg := n < 0
	if neg {
		n = -n
	}
	buf := make([]byte, 0, 12)
	for n > 0 {
		buf = append([]byte{digits[n%10]}, buf...)
		n /= 10
	}
	if neg {
		buf = append([]byte{'-'}, buf...)
	}
	return string(buf)
}
