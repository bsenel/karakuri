package command

import (
	"bytes"
	"cmp"
	"fmt"

	"github.com/bsenel/karakuri/cli/client"
	"github.com/spf13/cobra"
)

func memoryCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "memory",
		Short: "Read agent memory",
		Long: `Read agent memory.

Memory is what an agent stored from its loop runs to use in later runs. Each
entry belongs to one agent and sits in one tier: working, episodic, semantic
or procedural. The CLI can only read it: recall returns one agent's entries
in one tier (episodic unless --tier says otherwise). The server does not yet
filter them by the --query text.

The procedural tier is looked up by capability, which recall does not send, so
it normally returns nothing.`,
		Example: `  krk memory recall --agent agent_42`,
	}
	cmd.AddCommand(memoryRecallCmd())
	return cmd
}

func memoryRecallCmd() *cobra.Command {
	var agentID, query, tier string
	var topK int
	cmd := &cobra.Command{
		Use:   "recall",
		Short: "List an agent's memory entries, newest first",
		Example: `  krk memory recall --agent agent_42
  krk memory recall --agent agent_42 --tier semantic --top-k 10`,
		RunE: func(c *cobra.Command, _ []string) error {
			if givenBlank(c, "agent") {
				return fmt.Errorf("--agent is empty; give an agent_id, as shown by 'krk audit --output json', or leave --agent out to read every agent's entries")
			}
			if givenBlank(c, "tier") {
				return fmt.Errorf("--tier is empty; give working, episodic, semantic or procedural, or leave --tier out for episodic")
			}
			tiers := []string{"episodic"}
			if tier != "" {
				switch tier {
				case "working", "episodic", "semantic", "procedural":
				default:
					return fmt.Errorf("invalid --tier %q: use working, episodic, semantic or procedural, e.g. `krk memory recall --agent %s --query %q --tier semantic`", tier, cmp.Or(agentID, "agent_42"), cmp.Or(query, "deploy steps"))
				}
				tiers = []string{tier}
			}
			// The server reads 0 as its own default and a negative value as no
			// limit, so neither is what the operator asked for.
			if c.Flags().Changed("top-k") && topK < 1 {
				return fmt.Errorf("invalid --top-k %d: give 1 or more, e.g. --top-k 10, or leave it out for 5", topK)
			}
			data, status, err := api.Post("/memory/recall", map[string]any{
				"agent_id": agentID,
				"query":    query,
				"tiers":    tiers,
				"top_k":    topK,
			})
			if err != nil {
				return err
			}
			if err := refused("recall memory", data, status, "`krk audit --output json` shows the agent_id values that exist"); err != nil {
				return err
			}
			client.PrintOutput(data, output)
			// A recall that matched nothing is not a list waiting for a create
			// command, so it says what to change instead, as the web UI does.
			if output == "pretty" {
				if body := string(bytes.TrimSpace(data)); body == "null" || body == "[]" {
					next := "Try another --tier."
					if agentID != "" {
						next = "Try another --tier, or leave out --agent to read every agent's entries."
					}
					fmt.Fprintln(c.ErrOrStderr(), "No memories matched. "+next)
				}
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&agentID, "agent", "", "agent_id of the agent whose memory is searched, as shown by 'krk audit --output json' or 'krk artifact list --output json'; leave it out to read every agent's entries")
	cmd.Flags().StringVar(&query, "query", "", "Text sent with the request; the server does not filter by it yet, so leaving it out returns the same entries")
	cmd.Flags().StringVar(&tier, "tier", "", "Memory tier: working|episodic|semantic|procedural (default \"episodic\")")
	cmd.Flags().IntVar(&topK, "top-k", 5, "Maximum number of memory entries returned")
	return cmd
}
