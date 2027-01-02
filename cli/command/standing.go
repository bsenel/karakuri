package command

import (
	"cmp"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/bsenel/karakuri/cli/client"
	"github.com/spf13/cobra"
)

// checkAutonomyLevel refuses a level the server would reject before the
// request is sent, and names the levels there are.
func checkAutonomyLevel(flag, level, objectiveID string) error {
	switch level {
	case "", "sense", "propose", "act_with_notice", "act":
		return nil
	}
	return fmt.Errorf("invalid %s %q: use sense, propose, act_with_notice or act, e.g. `krk objective standing %s %s propose`", flag, level, objectiveID, flag)
}

// standingCmd groups the commands for objectives Karakuri holds rather than
// finishes: declare one, see what its control loop has been doing, reconcile it
// now, stop it, start it again.
//
// They hang off `krk objective` rather than forming a top-level noun because a
// standing objective is an objective — the same row, with a mode on it — and a
// separate `krk standing` would suggest a second kind of thing to keep track of.
func standingCmds() []*cobra.Command {
	return []*cobra.Command{
		objectiveStandingCmd(),
		objectiveUnstandingCmd(),
		objectiveReconcileCmd(),
		objectiveReconcileStatusCmd(),
		objectivePauseCmd(),
		objectiveResumeCmd(),
	}
}

func objectiveStandingCmd() *cobra.Command {
	var (
		sense, every, cronExpr, dailyAt, timezone string
		resync, minInterval                       string
		quiet, refs                               []string
		autonomy, ceiling                         string
		promoteAfter                              int
		demoteOnFailure                           bool
		budgetDaily, budgetPerReconcile           float64
	)
	cmd := &cobra.Command{
		Use:   "standing <id>",
		Short: "Declare an objective standing: held at its desired state on a cadence",
		Long: `Declare an objective standing. <id> is an objective ID shown by
'krk objective list'.

A one-shot objective converges once and stops. A standing objective is a
desired state Karakuri holds: it senses cheaply on --sense, reconciles when
something drifted or when --every / --cron / --daily-at comes due, and escalates
whatever exceeds the autonomy it has earned.

Sensing costs adapter calls and no model call, so --sense can be minutes where
--every is hours. Quiet windows and --min-interval hold back the expensive tier
only; sensing runs through the night, which is how the morning reconcile knows
what happened.

Autonomy is a ladder — sense, propose, act_with_notice, act — and --ceiling is
the rung it may never pass however well it behaves.

A budget is separate from its twin's allowance and answers a different worry:
an objective reconciling hourly is the one whose appetite nobody has calibrated
yet. Running out of money is not a failure and needs no operator — sensing
continues, the circuit breaker never sees it, earned autonomy survives, and the
daily ceiling clears itself at UTC midnight.

Two standing objectives made from one template share a stream: its refs (in
the software pack, its branches) and its list of those whose proposal cannot
be merged. --ref claims refs for this one. An objective that claims some
answers only for those; one that claims none answers for every ref no other
standing objective claims.`,
		Example: `  # Watch a repository and propose fixes, never acting on its own
  krk objective standing obj_123 --sense 15m --autonomy propose

  # A weekday morning review that may act, having earned its way up to it
  krk objective standing obj_123 \
      --cron "0 8 * * 1-5" --timezone Europe/Istanbul \
      --sense 1h --resync 24h \
      --autonomy propose --ceiling act_with_notice --promote-after 5 \
      --quiet 22:00-07:00

  # Capped: at most 5.00 a day, and no single pass may spend more than 1.00
  krk objective standing obj_123 --every 1h \
      --budget-daily 5.00 --budget-per-reconcile 1.00

  # A second delivery stream that answers only for Phase 47's branches
  krk objective standing obj_456 --sense 10m --autonomy propose \
      --ref 'karakuri/phase-47-*'`,
		Args: idArgs(1, "objective ID", "krk objective list"),
		RunE: func(c *cobra.Command, args []string) error {
			if err := checkAutonomyLevel("--autonomy", autonomy, args[0]); err != nil {
				return err
			}
			if err := checkAutonomyLevel("--ceiling", ceiling, args[0]); err != nil {
				return err
			}
			if err := cmp.Or(
				refuseNegative("--budget-daily", budgetDaily, "give 0 for no daily ceiling, or an amount above it, e.g. --budget-daily 5.00"),
				refuseNegative("--budget-per-reconcile", budgetPerReconcile, "give 0 for no cap on a pass, or an amount above it, e.g. --budget-per-reconcile 1.00"),
				refuseNegative("--promote-after", promoteAfter, "give 0 to never promote, or a count above it, e.g. --promote-after 5"),
			); err != nil {
				return err
			}
			cadence := map[string]any{}
			for key, val := range map[string]string{
				"sense":        sense,
				"every":        every,
				"cron":         cronExpr,
				"daily_at":     dailyAt,
				"timezone":     timezone,
				"resync":       resync,
				"min_interval": minInterval,
			} {
				if val != "" {
					cadence[key] = val
				}
			}
			if len(quiet) > 0 {
				cadence["quiet"] = quiet
			}

			body := map[string]any{}
			if len(cadence) > 0 {
				body["cadence"] = cadence
			}
			if autonomy != "" || ceiling != "" || promoteAfter > 0 || demoteOnFailure {
				a := map[string]any{}
				if autonomy != "" {
					a["level"] = autonomy
				}
				if ceiling != "" {
					a["ceiling"] = ceiling
				}
				if promoteAfter > 0 {
					a["promote_after"] = promoteAfter
				}
				if demoteOnFailure {
					a["demote_on_failure"] = true
				}
				body["autonomy"] = a
			}

			if budgetDaily > 0 || budgetPerReconcile > 0 {
				b := map[string]any{}
				if budgetDaily > 0 {
					b["daily"] = budgetDaily
				}
				if budgetPerReconcile > 0 {
					b["per_reconcile"] = budgetPerReconcile
				}
				body["budget"] = b
			}
			if len(refs) > 0 {
				body["refs"] = refs
			}

			data, status, err := api.Put("/objectives/"+args[0]+"/standing", body)
			if err != nil {
				return err
			}
			if status >= http.StatusBadRequest {
				return fmt.Errorf("standing objective %s: %s\n`krk objective reconcile-status %s` shows where its control loop stands", args[0], refusal(data, status), args[0])
			}
			client.PrintOutput(data, output)
			saySucceeded(c, status, "objective %s is now standing; watch it with: krk objective reconcile-status %s", args[0], args[0])
			return nil
		},
	}
	cmd.Flags().StringVar(&sense, "sense", "", "How often to check cheaply for drift, e.g. 15m (no model call); empty = never sense, only the schedule and --resync drive it")
	cmd.Flags().StringVar(&every, "every", "", "Reconcile unconditionally on this interval, e.g. 1h; not with --cron or --daily-at")
	cmd.Flags().StringVar(&cronExpr, "cron", "", "Reconcile on a five-field cron expression, evaluated in --timezone")
	cmd.Flags().StringVar(&dailyAt, "daily-at", "", "Reconcile daily at HH:MM in --timezone")
	cmd.Flags().StringVar(&timezone, "timezone", "", "IANA timezone for --cron and --daily-at (default UTC)")
	cmd.Flags().StringVar(&resync, "resync", "", "Reconcile at least this often even with no drift, e.g. 24h; empty = only drift or the schedule triggers one")
	cmd.Flags().StringVar(&minInterval, "min-interval", "", "Floor between reconciles whatever asked for one, e.g. 10m; empty = no floor")
	cmd.Flags().StringArrayVar(&refs, "ref", nil, "Claim the refs (branches) matching this pattern for this objective, e.g. 'karakuri/phase-47-*' (* stays within one path segment); repeatable. Default: claim none")
	cmd.Flags().StringSliceVar(&quiet, "quiet", nil, "Blackout windows as HH:MM-HH:MM; work is deferred to the opening, never dropped")
	cmd.Flags().StringVar(&autonomy, "autonomy", "", "Starting level: sense|propose|act_with_notice|act (default propose)")
	cmd.Flags().StringVar(&ceiling, "ceiling", "", "Highest level it may ever earn (default: its starting level)")
	cmd.Flags().IntVar(&promoteAfter, "promote-after", 0, "Consecutive clean reconciles that earn one rung (0 = never promote)")
	cmd.Flags().BoolVar(&demoteOnFailure, "demote-on-failure", false, "Also demote on a failed reconcile, not only on a rejected checkpoint")
	cmd.Flags().Float64Var(&budgetDaily, "budget-daily", 0, "Most this objective may spend per UTC day, in the units krk cost report totals, e.g. 5.00, separately from its twin's allowance (0 = no ceiling of its own)")
	cmd.Flags().Float64Var(&budgetPerReconcile, "budget-per-reconcile", 0, "Most one reconcile pass may spend, same units, e.g. 1.00 (0 = uncapped). Bounds one bad pass; --budget-daily bounds the day")
	return cmd
}

func objectiveUnstandingCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "unstanding <id>",
		Short: "Stop holding an objective; it becomes one-shot again",
		Long: `Return a standing objective to a one-shot one. <id> is an objective ID
shown by 'krk objective list'.

The objective and its history survive. Only the supervision stops: its control
loop is dropped, and nothing runs again unless somebody starts a loop.`,
		Example: `  # Stop supervising obj_123; find the ID with: krk objective list
  krk objective unstanding obj_123`,
		Args: idArgs(1, "objective ID", "krk objective list"),
		RunE: func(c *cobra.Command, args []string) error {
			data, status, err := api.Delete("/objectives/" + args[0] + "/standing")
			if err != nil {
				return err
			}
			if status >= http.StatusBadRequest {
				return fmt.Errorf("unstand objective %s: %s; check the ID with 'krk objective list'", args[0], refusal(data, status))
			}
			saySucceeded(c, status, "objective %s is no longer standing", args[0])
			return nil
		},
	}
}

func objectiveReconcileCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "reconcile <id>",
		Short: "Reconcile a standing objective now, outside its cadence",
		Long: `Ask for a reconcile now. <id> is an objective ID shown by
'krk objective list'.

It still goes through the lease and the concurrency bound: "now" means as soon
as this replica has a slot and nobody else holds the objective, not in addition
to whatever is already running.`,
		Example: `  # Reconcile obj_123 without waiting for its cadence
  krk objective reconcile obj_123

  # Then see what the pass did
  krk objective reconcile-status obj_123 --limit 1`,
		Args: idArgs(1, "objective ID", "krk objective list"),
		RunE: func(c *cobra.Command, args []string) error {
			data, status, err := api.Post("/objectives/"+args[0]+"/reconcile", map[string]any{})
			if err != nil {
				return err
			}
			if status >= http.StatusBadRequest {
				return fmt.Errorf("reconcile objective %s: %s\n`krk objective reconcile-status %s` shows where its control loop stands", args[0], refusal(data, status), args[0])
			}
			client.PrintOutput(data, output)
			saySucceeded(c, status, "reconcile of objective %s requested; follow it with: krk objective reconcile-status %s", args[0], args[0])
			return nil
		},
	}
}

func objectiveReconcileStatusCmd() *cobra.Command {
	var limit int
	cmd := &cobra.Command{
		Use:   "reconcile-status <id>",
		Short: "Show a standing objective's control loop and recent passes",
		Long: `Show what the supervisor has been doing with an objective. <id> is an
objective ID shown by 'krk objective list'.

The history includes the cheap sense-only passes, which are the majority and
the point: "checked forty-eight times today and spent nothing" is the evidence
the two-tier split is working.

The output also holds the provider's quota windows, or 'unknown' when the
provider has not reported them.`,
		Example: `  # The control loop and its last 20 passes
  krk objective reconcile-status obj_123

  # Only the five most recent passes, as JSON
  krk objective reconcile-status obj_123 --limit 5 --output json`,
		Args: idArgs(1, "objective ID", "krk objective list"),
		RunE: func(c *cobra.Command, args []string) error {
			if c.Flags().Changed("limit") && limit < 1 {
				return fmt.Errorf("invalid --limit %d: give 1 or more, e.g. --limit 5, or leave it out for 20", limit)
			}
			path := fmt.Sprintf("/objectives/%s/reconcile?limit=%d", args[0], limit)
			data, status, err := api.Get(path)
			// The client has already named `krk objective list` on a 404.
			if err != nil && status == http.StatusNotFound {
				return fmt.Errorf("%w\nIf the objective exists but is not standing, `krk objective standing %s` makes it so", err, args[0])
			}
			if err != nil {
				return err
			}
			if status >= http.StatusBadRequest {
				return fmt.Errorf("get reconcile status of objective %s: %s", args[0], refusal(data, status))
			}
			client.PrintOutput(data, output)
			// An empty history prints as "history": null, which reads like a
			// failure; say so on stderr, as printList does for a list.
			if output == "json" || output == "quiet" {
				return nil
			}
			var shown struct {
				History []json.RawMessage `json:"history"`
			}
			if json.Unmarshal(data, &shown) == nil && len(shown.History) == 0 {
				fmt.Fprintf(c.ErrOrStderr(), "No reconcile passes yet. Run one now with: krk objective reconcile %s\n", args[0])
			}
			return nil
		},
	}
	cmd.Flags().IntVar(&limit, "limit", 20, "How many recent passes to show")
	return cmd
}

func objectivePauseCmd() *cobra.Command {
	var reason string
	cmd := &cobra.Command{
		Use:   "pause <id>",
		Short: "Pause a standing objective until it is resumed",
		Long: `Take a standing objective out of rotation. <id> is an objective ID
shown by 'krk objective list'.

The pause survives a restart, which is the point: a supervisor that forgot it
had been told to stop would put the objective straight back to work.

Give a reason. An objective stopped for a reason nobody wrote down is one
nobody can decide to restart.`,
		Example: `  # Stop obj_123 and record why
  krk objective pause obj_123 --reason "upstream API is down until Monday"

  # Put it back into rotation later
  krk objective resume obj_123`,
		Args: idArgs(1, "objective ID", "krk objective list"),
		RunE: func(c *cobra.Command, args []string) error {
			data, status, err := api.Post("/objectives/"+args[0]+"/pause", map[string]any{
				"reason": strings.TrimSpace(reason),
			})
			if err != nil {
				return err
			}
			if status >= http.StatusBadRequest {
				return fmt.Errorf("pause objective %s: %s\n`krk objective reconcile-status %s` shows where its control loop stands", args[0], refusal(data, status), args[0])
			}
			client.PrintOutput(data, output)
			// A pause of an objective already paused changes nothing and still
			// succeeds, so this cannot say the objective has no reason at all.
			note := ""
			if strings.TrimSpace(reason) == "" {
				note = "no --reason given, so none was recorded now (an objective already paused keeps its first); "
			}
			saySucceeded(c, status, "objective %s is paused, across a restart too; %sresume it with: krk objective resume %s", args[0], note, args[0])
			return nil
		},
	}
	cmd.Flags().StringVar(&reason, "reason", "", "Why it is being stopped, recorded on the control loop (empty = no reason recorded; an objective already paused keeps its first reason)")
	return cmd
}

func objectiveResumeCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "resume <id>",
		Short: "Put a paused standing objective back into rotation",
		Long: `Resume a standing objective. <id> is an objective ID shown by
'krk objective list'.

This clears the failure count and the stall streak that stopped it. Clearing
them is the point rather than a convenience: resuming says somebody has looked
at why it broke, and leaving the counters at their ceiling would trip the
breaker again on the next stumble.`,
		Example: `  # See why it stopped, then resume it
  krk objective reconcile-status obj_123
  krk objective resume obj_123`,
		Args: idArgs(1, "objective ID", "krk objective list"),
		RunE: func(c *cobra.Command, args []string) error {
			data, status, err := api.Post("/objectives/"+args[0]+"/resume", map[string]any{})
			if err != nil {
				return err
			}
			if status >= http.StatusBadRequest {
				return fmt.Errorf("resume objective %s: %s\n`krk objective reconcile-status %s` shows where its control loop stands", args[0], refusal(data, status), args[0])
			}
			client.PrintOutput(data, output)
			saySucceeded(c, status, "objective %s is back in rotation; watch it with: krk objective reconcile-status %s", args[0], args[0])
			return nil
		},
	}
}

// saySucceeded writes a line on stderr saying what a change did, in the pretty
// format only and only when the server accepted it: a refusal the client does
// not turn into an error must not read as success. Stdout is left alone, so a
// pipe sees the same bytes in every format.
func saySucceeded(c *cobra.Command, status int, format string, args ...any) {
	if output == "pretty" && status < http.StatusBadRequest {
		fmt.Fprintf(c.ErrOrStderr(), format+"\n", args...)
	}
}
