package command

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/bsenel/karakuri/cli/client"
	"github.com/spf13/cobra"
)

func quotaCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "quota",
		Short: "Inspect rate limits and quotas, and reset a twin's counters",
		Long: `Karakuri enforces four limits: a per-principal request rate, a per-capability
daily cap, a per-twin daily model budget, and a per-adapter daily cap.

Reading them needs quota:read, which every role has. Resetting somebody's
counters needs quota:admin, because it is an operator override rather than an
ordinary operation.`,
		Example: `  krk quota config
  krk quota show --twin t_7f2a
  krk quota request --tier llm-tokens --twin t_7f2a --cap 5000000 --reason "launch week"
  krk quota requests list --status pending`,
	}
	cmd.AddCommand(quotaConfigCmd(), quotaShowCmd(), quotaResetCmd(),
		quotaRequestCmd(), quotaRequestsCmd(),
		quotaTiersCmd(), quotaSetCmd(), quotaUnsetCmd())
	return cmd
}

func quotaConfigCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "config",
		Short: "Show the limits this server is enforcing",
		Long: `Reports what the server is actually enforcing, which is not always what the
config file you are looking at says — a stored tier takes precedence over it,
and environment overrides and defaults both apply.

The response carries ` + "`configured`" + ` beside the limits in force, so the two can be
compared without reading the file the server was started with.`,
		Example: `  krk quota config
  krk quota config --output json`,
		RunE: func(_ *cobra.Command, _ []string) error {
			data, status, err := api.Get("/quota")
			if err != nil {
				return err
			}
			if status >= http.StatusBadRequest {
				return fmt.Errorf("get quota config: %s", refusal(data, status))
			}
			client.PrintOutput(data, output)
			return nil
		},
	}
}

func quotaShowCmd() *cobra.Command {
	var twin string
	cmd := &cobra.Command{
		Use:   "show",
		Short: "Show a twin's current usage",
		Long: `Reports how much of each daily tier a twin has consumed, and when it resets.

Reading usage does not consume any of it.`,
		Example: `  krk quota show --twin t_7f2a`,
		RunE: func(_ *cobra.Command, _ []string) error {
			if strings.TrimSpace(twin) == "" {
				return fmt.Errorf("--twin is empty; give the twin ID, as shown by 'krk twin list'")
			}
			data, status, err := api.Get("/quota/usage?twin=" + url.QueryEscape(twin))
			if err != nil {
				return err
			}
			if status >= http.StatusBadRequest {
				return fmt.Errorf("get quota usage of twin %s: %s", twin, refusal(data, status))
			}
			client.PrintOutput(data, output)
			return nil
		},
	}
	cmd.Flags().StringVar(&twin, "twin", "", "Twin ID, from 'krk twin list' (required)")
	_ = cmd.MarkFlagRequired("twin")
	return cmd
}

func quotaResetCmd() *cobra.Command {
	var twin, capability string
	cmd := &cobra.Command{
		Use:   "reset",
		Short: "Clear a twin's counters for the current period (admin)",
		Long: `Clears the current period only. Resetting today cannot hand back yesterday's
budget, and tomorrow starts clean either way.

Without --capability this clears the twin-wide tiers; with one it clears that
capability's daily count.`,
		Example: `  krk quota reset --twin t_7f2a
  krk quota reset --twin t_7f2a --capability <capability-id>`,
		RunE: func(c *cobra.Command, _ []string) error {
			if strings.TrimSpace(twin) == "" {
				return fmt.Errorf("--twin is empty; give the twin ID, as shown by 'krk twin list'")
			}
			if givenBlank(c, "capability") {
				return fmt.Errorf("--capability is empty; give a capability ID, as shown by 'krk domain capabilities', or leave --capability out to reset the twin-wide tiers")
			}
			data, status, err := api.Post("/quota/reset", map[string]string{
				"twin":       twin,
				"capability": capability,
			})
			if err != nil {
				return err
			}
			if status >= http.StatusBadRequest {
				return fmt.Errorf("reset quota for twin %s: %s\n`krk quota show --twin %s` shows what is used now", twin, refusal(data, status), twin)
			}
			client.PrintOutput(data, output)
			if capability != "" {
				saySucceeded(c, status, "daily count of capability %s for twin %s reset", capability, twin)
			} else {
				saySucceeded(c, status, "twin-wide counters of twin %s reset for the current period; check them with: krk quota show --twin %s", twin, twin)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&twin, "twin", "", "Twin ID, from 'krk twin list' (required)")
	cmd.Flags().StringVar(&capability, "capability", "", "Capability ID from 'krk domain capabilities'; resets only its daily count (default: the twin-wide tiers)")
	_ = cmd.MarkFlagRequired("twin")
	return cmd
}
