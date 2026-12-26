package command

import (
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
		Example: `  krk research "rate limiting strategies for public APIs"

  # Attach the findings to an objective (see: krk objective list)
  krk research "OAuth 2.1 changes" --objective obj_123 --twin t_7f2a --depth deep`,
		Args: cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			if strings.TrimSpace(args[0]) == "" {
				return fmt.Errorf(`the topic is empty; say what to research, e.g. krk research "rate limiting strategies for public APIs"`)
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
