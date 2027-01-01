package command

import (
	"fmt"
	"net/http"

	"github.com/bsenel/karakuri/cli/client"
	"github.com/spf13/cobra"
)

func loopCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "loop",
		Short: "Control the autonomous reasoning loop",
		Long: `Control the autonomous reasoning loop. A loop works on one objective until
it converges, then stops. krk loop start prints a loop_id; pass it to
krk loop status to follow the run, to krk loop resume when it pauses at a
checkpoint, and to krk loop stop to end it early.`,
		Example: `  krk loop start obj_123 --twin t_7f2a
  krk loop status loop_123`,
	}
	cmd.AddCommand(loopStartCmd(), loopStatusCmd(), loopResumeCmd(), loopStopCmd())
	return cmd
}

func loopStartCmd() *cobra.Command {
	var twinID string
	var maxIter int
	var watchMode bool
	cmd := &cobra.Command{
		Use:   "start <objective-id>",
		Short: "Start the reasoning loop for an objective",
		Long:  "Start the reasoning loop for an objective. krk objective list shows each\nobjective's ID, and krk objective create prints the ID of the one it creates.",
		Example: `  krk loop start obj_123 --twin t_7f2a

  # Stop after at most 10 iterations
  krk loop start obj_123 --twin t_7f2a --max-iter 10

  # Keep watching the objective's environments after the loop finishes
  krk loop start obj_123 --twin t_7f2a --watch`,
		Args: idArgs(1, "objective ID", "krk objective list"),
		RunE: func(c *cobra.Command, args []string) error {
			if err := refuseBlank(c, "twin", "give a twin ID, as shown by 'krk twin list', or leave --twin out"); err != nil {
				return err
			}
			if err := refuseNegative("--max-iter", maxIter, "use 1 or more, or 0 for the objective's own limit (50 when it has none)"); err != nil {
				return err
			}
			data, status, err := api.Post("/loops", map[string]any{
				"objective_id": args[0],
				"twin_id":      twinID,
				"max_iter":     maxIter,
				"watch_mode":   watchMode,
			})
			if err != nil {
				return err
			}
			if status >= http.StatusBadRequest {
				return fmt.Errorf("start loop for objective %s: %s\nCheck the objective and its twin with `krk objective get %s`", args[0], refusal(data, status), args[0])
			}
			client.PrintOutput(data, output)
			if r := created(data); r.LoopID != "" {
				saySucceeded(c, status, "loop %s started; follow it with: krk loop status %s", r.LoopID, r.LoopID)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&twinID, "twin", "", "ID of the objective's twin (see: krk twin list)")
	cmd.Flags().IntVar(&maxIter, "max-iter", 50, "Maximum loop iterations; 0 uses the objective's own limit (krk objective create --max-iter), or 50 when it has none")
	cmd.Flags().BoolVar(&watchMode, "watch", false, "Keep watching after the loop finishes: declares the objective standing and observe-only (stop with: krk objective pause)")
	return cmd
}

func loopStatusCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "status <loop-id>",
		Short: "Get loop status",
		Long: `Get loop status. <loop-id> is the loop_id that krk loop start prints.

  step          where the loop is: observe, reason, decide, act, verify
                or learn
  iteration     which iteration it is on
  criteria_met  weighted share of success criteria met at the last
                verify, from 0 to 1
  paused        true while it waits for a checkpoint decision
  stopped       present and true once somebody stopped the loop

When paused is true, find the checkpoint with krk checkpoint list, read it
with krk checkpoint get <id>, then decide with krk loop resume <loop-id>.`,
		Example: `  krk loop status loop_123`,
		Args:    idArgs(1, "loop ID", "krk loop start"),
		RunE: func(_ *cobra.Command, args []string) error {
			data, status, err := api.Get("/loops/" + args[0] + "/status")
			if err != nil {
				return err
			}
			if status >= http.StatusBadRequest {
				return fmt.Errorf("get status of loop %s: %s\n<loop-id> is the loop_id that `krk loop start` prints", args[0], refusal(data, status))
			}
			client.PrintOutput(data, output)
			return nil
		},
	}
}

func loopStopCmd() *cobra.Command {
	var reason string
	cmd := &cobra.Command{
		Use:   "stop <loop-id>",
		Short: "Stop a one-shot loop for good",
		Long: `Stop a one-shot loop for good. <loop-id> is the loop_id that krk loop start
prints. A stopped loop stays stopped: a server restart does not resume it, and a
later decision on its checkpoint authorises nothing.`,
		Example: `  krk loop stop loop_123

  # Record why it was stopped
  krk loop stop loop_123 --reason "started against a merged branch"`,
		Args: idArgs(1, "loop ID", "krk loop start"),
		RunE: func(c *cobra.Command, args []string) error {
			data, status, err := api.Post("/loops/"+args[0]+"/stop", map[string]any{"reason": reason})
			if err != nil {
				return err
			}
			if status >= http.StatusBadRequest {
				return fmt.Errorf("stop loop %s: %s\n`krk loop status %s` shows where the run stands", args[0], refusal(data, status), args[0])
			}
			client.PrintOutput(data, output)
			// The body is the server's record; a line on stderr says what
			// happened, as container delete does. Stdout is unchanged.
			if output == "pretty" {
				fmt.Fprintf(c.ErrOrStderr(), "loop %s stopped; it stays stopped across a server restart\n", args[0])
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&reason, "reason", "", "Why the loop is stopped, stored on the audit row (default: stopped by <you>)")
	return cmd
}

func loopResumeCmd() *cobra.Command {
	var decision, note, approver string
	var removeActions, constraints []string
	var revisedConfidence float64
	cmd := &cobra.Command{
		Use:   "resume <loop-id>",
		Short: "Resume a paused loop with a checkpoint decision",
		Long: `Resume a paused loop with a checkpoint decision. <loop-id> is the loop_id
that krk loop start prints; krk checkpoint list shows what the loop is waiting on.

` + decisionHelp,
		Example: `  # Let the plan go ahead as drafted
  krk loop resume loop_123 --decision approve --note "plan looks right"

  # Stop it
  krk loop resume loop_123 --decision reject --note "out of scope"

  # Send it back for revision with an added constraint
  krk loop resume loop_123 --decision modify --constraint "open a draft PR only"`,
		Args: idArgs(1, "loop ID", "krk loop start"),
		RunE: func(c *cobra.Command, args []string) error {
			if err := checkDecision(c, decision, args[0]); err != nil {
				return err
			}
			if err := checkModifyFlags(c, decision, revisedConfidence); err != nil {
				return err
			}
			body := buildResolveBody(c, decision, note, approver, removeActions, constraints, revisedConfidence)
			data, status, err := api.Post("/loops/"+args[0]+"/resume", body)
			if err != nil {
				return err
			}
			if status >= http.StatusBadRequest {
				return fmt.Errorf("resume loop %s: %s\n`krk checkpoint list` shows what is waiting for a decision, and `krk loop status %s` where the run stands", args[0], refusal(data, status), args[0])
			}
			client.PrintOutput(data, output)
			// As checkpoint resolve does. It does not say the loop is
			// running: a reject ends it.
			if output == "pretty" {
				fmt.Fprintf(c.ErrOrStderr(), "loop %s: checkpoint decision %s sent; see where the run stands with: krk loop status %s\n", args[0], decision, args[0])
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&decision, "decision", "", "Decision: approve|reject|modify|already_delivered (required)")
	cmd.Flags().StringVar(&note, "note", "", "Free-form rationale stored on the audit row")
	cmd.Flags().StringVar(&approver, "approver", "", "Identifier of the operator approving/rejecting (audit attribution)")
	cmd.Flags().StringSliceVar(&removeActions, "remove-action", nil, "Capability ID to drop from the draft (repeatable; only valid with --decision modify)")
	cmd.Flags().StringArrayVar(&constraints, "constraint", nil, "Constraint to feed into the revise pass (repeatable; only valid with --decision modify)")
	cmd.Flags().Float64Var(&revisedConfidence, "revised-confidence", -1, "Floor for the revised plan's confidence, from 0 to 1, e.g. 0.6 (only valid with --decision modify; the default -1 sends no floor)")
	_ = cmd.MarkFlagRequired("decision")
	return cmd
}
