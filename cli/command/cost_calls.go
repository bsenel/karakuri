package command

import (
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"github.com/bsenel/karakuri/cli/client"
)

// callTokens and callTotals mirror what GET /cost/calls answers.
type callTokens struct {
	Sum          *int64 `json:"sum"`
	UnknownCalls int64  `json:"unknown_calls"`
}

// String never shows an unreported count as 0.
func (t callTokens) String() string {
	switch {
	case t.Sum == nil:
		return "unknown"
	case t.UnknownCalls > 0:
		return fmt.Sprintf("%d (%d unknown)", *t.Sum, t.UnknownCalls)
	default:
		return fmt.Sprint(*t.Sum)
	}
}

type callTotals struct {
	Kind             string     `json:"kind"`
	Calls            int64      `json:"calls"`
	Failed           int64      `json:"failed"`
	SystemBytes      int64      `json:"system_bytes"`
	UserBytes        int64      `json:"user_bytes"`
	InputTokens      callTokens `json:"input_tokens"`
	CacheReadTokens  callTokens `json:"cache_read_tokens"`
	CacheWriteTokens callTokens `json:"cache_write_tokens"`
	OutputTokens     callTokens `json:"output_tokens"`
}

// callShare mirrors the idle share of one token type.
type callShare struct {
	IdleTokens             *int64   `json:"idle_tokens"`
	Share                  *float64 `json:"share"`
	UnknownCalls           int64    `json:"unknown_calls"`
	UnknownCodingAgentRuns int64    `json:"unknown_coding_agent_runs"`
	Reason                 string   `json:"reason"`
}

// String gives the number, or why there is none, and beside either the calls of
// unknown usage.
func (s callShare) String() string {
	unknown := fmt.Sprintf("%d unknown calls, %d coding agent runs among them", s.UnknownCalls, s.UnknownCodingAgentRuns)
	if s.Share == nil || s.IdleTokens == nil {
		return fmt.Sprintf("cannot be computed: %s (%s)", escapeControls([]byte(s.Reason)), unknown)
	}
	return fmt.Sprintf("%.1f%% (%d idle tokens; %s)", *s.Share*100, *s.IdleTokens, unknown)
}

type callIdleShare struct {
	InputTokens      callShare `json:"input_tokens"`
	CacheReadTokens  callShare `json:"cache_read_tokens"`
	CacheWriteTokens callShare `json:"cache_write_tokens"`
	OutputTokens     callShare `json:"output_tokens"`
}

func costCallsCmd() *cobra.Command {
	var (
		since     time.Duration
		until     string
		objective string
	)
	cmd := &cobra.Command{
		Use:   "calls",
		Short: "Sum the recorded model calls by what they were for",
		Long: `Sum the records of the model calls: one row per kind of call (plan, retry,
critique, revise, judge, report, eval, coding agent) and a total row. Each row
gives the calls, how many of them failed, the bytes of system and user text
sent, and the input, cache read, cache write and output tokens.

A coding agent record is one run of the agent, which may hold several model
calls. Its user bytes are the prompt it was given; the bytes of the system
prompt the agent's CLI adds are not known and are not counted. A run the gateway
times out on leaves no record, so the coding agent's share can read too low.

A token type no call reported reads unknown, not 0. When only some calls
reported it, the sum is followed by how many are unknown.

Below the table is the idle share, per token type: the tokens of the calls in
passes that ended with no action and nothing filed (no checkpoint raised),
over the tokens of all calls summed above, coding agent runs included. A
running loop and a one-shot loop are not passes that ended. A pass the bounds
refused, or that failed before acting, counts as idle. A blocker hand-over is
not read, as none is stored against a pass. A type has no share when the window
holds coding agent runs and none of them reported it. An audit log that is
pruned (audit.retention.days, never by default) loses the record of old
actions, so a window older than that overstates the share. So does a plan
whose audit row failed to be written: its pass looks idle though it acted.
Measuring an at_start baseline writes no plan row, so a pass whose only action
was that measurement counts as idle.

A pass that gave up watching its loop, or whose loop was paused, counts as
escalated and so is not idle, which makes the share too low. Coding agent runs
of unknown usage are missing from the denominator, which pushes the share up.

Only calls of objectives of twins you may see are counted.`,
		Example: `  krk cost calls
  krk cost calls --since 24h
  krk cost calls --objective <objective-id> --until 2026-12-20T00:00:00Z`,
		RunE: func(c *cobra.Command, _ []string) error {
			// A negative span would otherwise read as no filter and sum everything.
			if since < 0 {
				return fmt.Errorf("--since takes a positive duration, how far back to sum: krk cost calls --since 24h")
			}
			q := url.Values{}
			if since > 0 {
				q.Set("since", time.Now().UTC().Add(-since).Format(time.RFC3339))
			}
			if until != "" {
				q.Set("until", until)
			}
			if objective != "" {
				q.Set("objective", objective)
			}
			path := "/cost/calls"
			if len(q) > 0 {
				path += "?" + q.Encode()
			}
			data, status, err := api.Get(path)
			if err != nil {
				return err
			}
			if status >= http.StatusBadRequest {
				// The code alone does not say which filter was wrong.
				var said struct{ Reason, Message string }
				_ = json.Unmarshal(data, &said)
				text := refusal(data, status)
				if detail := cmp.Or(said.Reason, said.Message); detail != "" {
					text += ": " + detail
				}
				return fmt.Errorf("get model call sums: %s", text)
			}
			if output == "json" || output == "quiet" {
				client.PrintOutput(data, output)
				return nil
			}
			var report struct {
				Kinds []callTotals `json:"kinds"`
				Total callTotals   `json:"total"`
				// Nil from a server that does not give one.
				IdleShare *callIdleShare `json:"idle_share"`
			}
			if err := json.Unmarshal(data, &report); err != nil {
				return fmt.Errorf("read model call sums: %w", err)
			}
			if len(report.Kinds) == 0 {
				fmt.Fprintln(c.ErrOrStderr(),
					"No model calls match. Widen --since or drop a filter; a running loop records what it calls.")
				return nil
			}
			report.Total.Kind = "total"
			if err := writeCallTable(c.OutOrStdout(), append(report.Kinds, report.Total)); err != nil {
				return err
			}
			if s := report.IdleShare; s != nil {
				fmt.Fprintf(c.OutOrStdout(), "\nidle share (calls of passes with no action and nothing filed, over all calls)\n"+
					"  input        %s\n  cache read   %s\n  cache write  %s\n  output       %s\n",
					s.InputTokens, s.CacheReadTokens, s.CacheWriteTokens, s.OutputTokens)
			}
			return nil
		},
	}
	cmd.Flags().DurationVar(&since, "since", 0,
		"how far back to sum, in hours, minutes or seconds: 24h, 90m; there is no day unit, 30 days is 720h; 0 sums every record")
	cmd.Flags().StringVar(&until, "until", "", "only calls before this time, RFC3339: 2026-12-20T00:00:00Z")
	cmd.Flags().StringVar(&objective, "objective", "", "only this objective's calls (see: krk objective list)")
	cmd.SetFlagErrorFunc(explainSince)
	return cmd
}

func writeCallTable(w io.Writer, rows []callTotals) error {
	t := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(t, "kind\tcalls\tfailed\tsystem bytes\tuser bytes\tinput\tcache read\tcache write\toutput")
	for _, r := range rows {
		fmt.Fprintf(t, "%s\t%d\t%d\t%d\t%d\t%s\t%s\t%s\t%s\n",
			escapeControls([]byte(r.Kind)), r.Calls, r.Failed, r.SystemBytes, r.UserBytes,
			r.InputTokens, r.CacheReadTokens, r.CacheWriteTokens, r.OutputTokens)
	}
	return t.Flush()
}
