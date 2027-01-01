package command

import (
	"cmp"
	"fmt"
	"net/http"
	"net/url"

	"github.com/spf13/cobra"
)

func artifactCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "artifact",
		Short: "Manage artifacts",
		Long: `Manage artifacts.

An artifact is one output an agent wrote during a loop run: a design doc,
code, a research report, a review comment. The server stores it once and
never changes it; its SHA is the SHA-256 of its content, so the same content
always has the same SHA. Each artifact records the objective and the agent
that wrote it.`,
		Example: `  krk artifact list
  krk artifact get <sha>
  krk artifact diff <sha-a> <sha-b>`,
	}
	cmd.AddCommand(artifactListCmd(), artifactGetCmd(), artifactDiffCmd())
	return cmd
}

func artifactListCmd() *cobra.Command {
	var objectiveID, agentID string
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List artifacts",
		Example: `  krk artifact list
  krk artifact list --objective <objective-id>`,
		RunE: func(c *cobra.Command, _ []string) error {
			if err := cmp.Or(
				refuseBlank(c, "objective", "give an objective ID, as shown by 'krk objective list', or leave --objective out to list every artifact"),
				refuseBlank(c, "agent", "give an agent_id, as shown by 'krk artifact list --output json', or leave --agent out to list every artifact"),
			); err != nil {
				return err
			}
			path := "/artifacts"
			sep := "?"
			if objectiveID != "" {
				path += sep + "objective_id=" + url.QueryEscape(objectiveID)
				sep = "&"
			}
			if agentID != "" {
				path += sep + "agent_id=" + url.QueryEscape(agentID)
			}
			data, status, err := api.Get(path)
			if err != nil {
				return err
			}
			if status >= http.StatusBadRequest {
				return fmt.Errorf("list artifacts: %s", refusal(data, status))
			}
			printFilteredList(c, data, "artifacts", fromLoop)
			return nil
		},
	}
	cmd.Flags().StringVar(&objectiveID, "objective", "", "Show only this objective's artifacts, by objective ID from 'krk objective list'")
	cmd.Flags().StringVar(&agentID, "agent", "", "Show only artifacts written by this agent, by the agent_id field of 'krk artifact list --output json'")
	return cmd
}

func artifactGetCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "get <sha>",
		Short: "Get artifact content by SHA",
		Long: `Get artifact content by SHA.

The SHA is the SHA-256 of the artifact's content, as printed in the sha
field of 'krk artifact list'. In the pretty format, content that is valid JSON
is reformatted, and on a terminal control characters other than newline and tab
are shown escaped.`,
		Example: `  # The SHA is the one printed by "krk artifact list"
  krk artifact get <sha>`,
		Args: idArgs(1, "artifact SHA", "krk artifact list"),
		RunE: func(c *cobra.Command, args []string) error {
			data, status, err := api.Get("/artifacts/" + args[0])
			if err != nil {
				return err
			}
			if status >= http.StatusBadRequest {
				return fmt.Errorf("get artifact %s: %s", args[0], refusal(data, status))
			}
			return printContent(c, data)
		},
	}
}

func artifactDiffCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "diff <sha-a> <sha-b>",
		Short: "Diff two artifacts",
		Example: `  # Compare two artifacts by the SHAs printed by "krk artifact list"
  krk artifact diff <sha-a> <sha-b>`,
		Args: idArgs(2, "artifact SHA", "krk artifact list"),
		RunE: func(c *cobra.Command, args []string) error {
			data, status, err := api.Get("/artifacts/" + args[0] + "/diff/" + args[1])
			if err != nil {
				return err
			}
			if status >= http.StatusBadRequest {
				return refused(fmt.Sprintf("diff artifacts %s and %s", args[0], args[1]), data, status, "`krk artifact list` shows each artifact's SHA")
			}
			return printDiff(c, data)
		},
	}
}
