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
		Short: "Search agent memory",
		Long: `Search agent memory.

Memory is what an agent stored from its loop runs to use in later runs. Each
entry belongs to one agent and sits in one tier: working, episodic, semantic
or procedural. The CLI can only read it: recall searches one agent's entries
in one tier (episodic unless --tier says otherwise) for text matching a query.`,
		Example: `  krk memory recall --agent agent_42 --query "login test flakiness"`,
	}
	cmd.AddCommand(memoryRecallCmd())
	return cmd
}

func memoryRecallCmd() *cobra.Command {
	var agentID, query, tier string
	var topK int
	cmd := &cobra.Command{
		Use:   "recall",
		Short: "Search an agent's memory for entries matching a query",
		Example: `  krk memory recall --agent agent_42 --query "login test flakiness"
  krk memory recall --agent agent_42 --query "deploy steps" --tier procedural --top-k 10`,
		RunE: func(c *cobra.Command, _ []string) error {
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
					fmt.Fprintln(c.ErrOrStderr(), "No memories matched. Try a broader --query or another --tier.")
				}
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&agentID, "agent", "", "agent_id of the agent whose memory is searched, as shown by 'krk audit --output json' or 'krk artifact list --output json'")
	cmd.Flags().StringVar(&query, "query", "", "Text to search memory for")
	cmd.Flags().StringVar(&tier, "tier", "", "Memory tier: working|episodic|semantic|procedural (default \"episodic\")")
	cmd.Flags().IntVar(&topK, "top-k", 5, "Maximum number of memory entries returned")
	return cmd
}
