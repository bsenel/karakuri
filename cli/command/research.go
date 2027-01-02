package command

import (
	"cmp"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/bsenel/karakuri/cli/client"
	"github.com/spf13/cobra"
)

func researchCmd() *cobra.Command {
	var twinID, objectiveID, agentID, sources, depth string
	cmd := &cobra.Command{
		Use:   "research <topic>",
		Short: "Research a topic and save the findings as an artifact",
		Long: `Research a topic and save the findings as an artifact.

The server saves the findings as one plain-text artifact with the capability
software.reason.research. --objective and --agent are recorded on it; --twin
is not.

The one source adapter the server ships is a placeholder that fetches nothing:
the findings are a single sentence naming the topic, the depth and the number
of sources. --depth changes only the depth named there, and --sources only the
number: the names do not select anything.

The answer's ArtifactSHA is the artifact's SHA. Read it with
'krk artifact get <sha>'; 'krk artifact list --objective <objective-id>' lists
an objective's artifacts.`,
		Example: `  krk research "rate limiting strategies for public APIs"

  # Attach the findings to an objective (see: krk objective list)
  krk research "OAuth 2.1 changes" --objective obj_123 --twin t_7f2a --depth deep`,
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			if strings.TrimSpace(args[0]) == "" {
				return fmt.Errorf(`the topic is empty; say what to research, e.g. krk research "rate limiting strategies for public APIs"`)
			}
			if err := cmp.Or(
				refuseBlank(c, "twin", "give a twin ID, as shown by 'krk twin list', or leave --twin out"),
				refuseBlank(c, "objective", "give an objective ID, as shown by 'krk objective list', or leave --objective out"),
			); err != nil {
				return err
			}
			switch depth {
			case "", "quick", "standard", "deep":
			default:
				return fmt.Errorf("invalid --depth %q: use quick, standard or deep, e.g. `krk research \"OAuth 2.1 changes\" --depth deep`", depth)
			}
			var srcs []string
			for _, src := range strings.Split(sources, ",") {
				if src = strings.TrimSpace(src); src != "" {
					srcs = append(srcs, src)
				}
			}
			data, status, err := api.Post("/research", map[string]any{
				"twin_id":      twinID,
				"objective_id": objectiveID,
				"agent_id":     agentID,
				"topic":        args[0],
				"sources":      srcs,
				"depth":        depth,
			})
			if err != nil {
				return err
			}
			if err := refused("research "+args[0], data, status, "`krk twin list` and `krk objective list` show the IDs for --twin and --objective"); err != nil {
				return err
			}
			client.PrintOutput(data, output)
			var saved struct{ ArtifactSHA string }
			if err := json.Unmarshal(data, &saved); err == nil && saved.ArtifactSHA != "" {
				saySucceeded(c, status, "Read the findings with: krk artifact get %s", saved.ArtifactSHA)
			} else {
				saySucceeded(c, status, "Find the saved findings with: krk artifact list")
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&twinID, "twin", "", "Twin ID (see: krk twin list)")
	cmd.Flags().StringVar(&objectiveID, "objective", "", "Objective the findings artifact is attached to (see: krk objective list)")
	cmd.Flags().StringVar(&agentID, "agent", "", "Agent ID recorded on the findings artifact")
	cmd.Flags().StringVar(&sources, "sources", "", "Comma-separated source adapters; the server uses http-scraper when empty")
	cmd.Flags().StringVar(&depth, "depth", "standard", "Research depth: quick|standard|deep")
	return cmd
}
