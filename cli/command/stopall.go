package command

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/bsenel/karakuri/cli/client"
	"github.com/spf13/cobra"
)

// stopAllCmd stops every running loop and pauses every standing objective the
// caller may stop (Phase 37 step 4), in one POST /stop-all.
func stopAllCmd() *cobra.Command {
	var reason string
	cmd := &cobra.Command{
		Use:   "stop-all",
		Short: "Stop every running loop and pause every standing objective",
		Long: `Stop every running loop and pause every standing objective you may stop, in one
call. The answer lists the loops stopped, the objectives paused, and every run
it did not reach and why (for example, one you are not permitted to stop).

A stopped loop stays stopped. A paused objective stays paused until a person
resumes it, one objective at a time, with krk objective resume <objective-id>.`,
		Example: `  krk stop-all

  # Record why everything was stopped
  krk stop-all --reason "pushing to the wrong remote"`,
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			data, status, err := api.Post("/stop-all", map[string]any{"reason": reason})
			if err != nil {
				return err
			}
			// A refusal must not read as "nothing was running": its body is the error.
			if status >= http.StatusBadRequest {
				return fmt.Errorf("stop-all did not finish: %s\nSome runs may already be stopped; run `krk stop-all` again to reach the rest, and check a loop with `krk loop status <loop-id>`", refusal(data, status))
			}
			client.PrintOutput(data, output)
			if line := stoppedLine(data); line != "" {
				saySucceeded(c, status, "%s", line)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&reason, "reason", "", "Why everything is stopped, kept on the record of each run (default: stopped by <you>)")
	return cmd
}

// stoppedLine counts what a stop-all answer lists, or says nothing when the
// answer lacks a list: a missing list must not read as "none were running".
func stoppedLine(data []byte) string {
	var res struct {
		LoopsStopped     []json.RawMessage `json:"loops_stopped"`
		ObjectivesPaused []json.RawMessage `json:"objectives_paused"`
		NotReached       []json.RawMessage `json:"not_reached"`
	}
	if json.Unmarshal(data, &res) != nil || res.LoopsStopped == nil || res.ObjectivesPaused == nil || res.NotReached == nil {
		return ""
	}
	line := fmt.Sprintf("stopped %d loop(s), paused %d standing objective(s)", len(res.LoopsStopped), len(res.ObjectivesPaused))
	if len(res.NotReached) > 0 {
		line += fmt.Sprintf(", did not reach %d run(s); not_reached above says why", len(res.NotReached))
	}
	if len(res.ObjectivesPaused) > 0 {
		line += "\nresume a paused objective with: krk objective resume <objective-id>"
	}
	return line
}
