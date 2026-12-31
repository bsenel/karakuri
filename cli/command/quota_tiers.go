package command

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/bsenel/karakuri/cli/client"
	"github.com/spf13/cobra"
)

// Editing the limits themselves, as opposed to asking for an exception to one.
//
// `krk quota request` asks for more for one subject and somebody approves it.
// This changes the limit for everybody, which is why it needs quota:admin and
// why it is a different verb: raising a team's ceiling and raising the whole
// deployment's are not the same decision wearing different flags.

func quotaSetCmd() *cobra.Command {
	var (
		tier      string
		cap       int
		perMinute int
		burst     int
		reason    string
	)
	cmd := &cobra.Command{
		Use:   "set",
		Short: "Change a limit for everybody",
		Long: `Stores a limit in the database, where it takes precedence over the value in
the configuration file.

The file still matters: it seeds a fresh database, and ` + "`krk quota unset`" + ` returns a
tier to it. What it stops being is the answer — so ` + "`krk quota config`" + ` reports
what is configured beside what is in force, and the server logs the difference
at startup.

A reason is required. This changes the limit for everybody, and one changed for
a reason nobody wrote down is one nobody can review later.

The request tier is a rate: give it --per-minute, and --burst if a page load
should be allowed to arrive at once. The others are daily caps: give them --cap.`,
		Example: `  krk quota set --tier llm-tokens --cap 5000000 --reason "team grew to twelve"
  krk quota set --tier request --per-minute 120 --burst 40 --reason "the SPA polls"
  krk quota set --tier capability --cap 2000 --reason "the nightly sweep needs headroom"`,
		RunE: func(c *cobra.Command, _ []string) error {
			if strings.TrimSpace(reason) == "" {
				return fmt.Errorf(`--reason is empty; say why you are changing the limit, e.g. --reason "team grew to twelve"`)
			}
			body := map[string]any{"reason": reason}
			switch tier {
			case "request":
				if perMinute <= 0 {
					return fmt.Errorf("--tier request is a rate; give it --per-minute, e.g. `krk quota set --tier request --per-minute 120 --burst 40 --reason %q`", reason)
				}
				if c.Flags().Changed("cap") {
					return fmt.Errorf("--cap belongs to the daily tiers; for --tier request, --burst says how many may arrive at once, e.g. `krk quota set --tier request --per-minute %d --burst 40 --reason %q`", perMinute, reason)
				}
				if err := refuseNegative("--burst", burst, "give how many may arrive at once, e.g. --burst 40, or leave it out to use --per-minute"); err != nil {
					return err
				}
				// Cap is the bucket's capacity and rate is the sustained
				// refill, which is what "sixty a minute tolerating twenty at
				// once" means. Without --burst the two coincide.
				ceiling := burst
				if ceiling <= 0 {
					ceiling = perMinute
				}
				body["cap"] = ceiling
				body["window"] = time.Minute.String()
				body["rate"] = float64(perMinute) / 60.0
			case "capability", "llm-tokens", "adapter":
				if cap <= 0 {
					return fmt.Errorf("--tier %s is a daily cap; give it --cap, e.g. `krk quota set --tier %s --cap 2000 --reason %q`", tier, tier, reason)
				}
				if perMinute > 0 || burst > 0 {
					return fmt.Errorf("--per-minute and --burst apply to --tier request only; --tier %s is a daily cap, so drop them, e.g. `krk quota set --tier %s --cap %d --reason %q`", tier, tier, cap, reason)
				}
				body["cap"] = cap
			default:
				return fmt.Errorf("unknown tier %q; one of adapter, capability, llm-tokens, request\nRun `krk quota config` to see each tier and its current limit", tier)
			}

			data, status, err := api.Put("/quota/tiers/"+tier, body)
			if err != nil {
				return err
			}
			if status >= http.StatusBadRequest {
				return fmt.Errorf("set limit for tier %s: %s\n`krk quota tiers` shows the limits stored now", tier, refusal(data, status))
			}
			client.PrintOutput(data, output)
			saySucceeded(c, status, "limit for tier %s stored; see what is in force with: krk quota config", tier)
			return nil
		},
	}
	cmd.Flags().StringVar(&tier, "tier", "", "Which limit: request, capability, llm-tokens or adapter (required)")
	cmd.Flags().IntVar(&cap, "cap", 0, "The new daily ceiling, for the quota tiers")
	cmd.Flags().IntVar(&perMinute, "per-minute", 0, "Sustained requests per minute, for --tier request")
	cmd.Flags().IntVar(&burst, "burst", 0, "How many may arrive at once, for --tier request (default: --per-minute)")
	cmd.Flags().StringVar(&reason, "reason", "", "Why you are changing the limit (required)")
	_ = cmd.MarkFlagRequired("tier")
	_ = cmd.MarkFlagRequired("reason")
	return cmd
}

func quotaUnsetCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "unset <tier>",
		Short: "Return a limit to what configuration says",
		Long: `Drops the stored limit for a tier. The configured value applies again from
the next resolution — under a minute, and immediately on the server that handled
this command.`,
		Example: `  krk quota unset llm-tokens`,
		Args:    idArgs(1, "tier", "krk quota tiers"),
		RunE: func(c *cobra.Command, args []string) error {
			tier := strings.TrimSpace(args[0])
			data, status, err := api.Delete("/quota/tiers/" + tier)
			if err != nil {
				return err
			}
			if status >= http.StatusBadRequest {
				return fmt.Errorf("unset limit for tier %s: %s\n`krk quota tiers` shows the limits stored now", tier, refusal(data, status))
			}
			saySucceeded(c, status, "limit for tier %s is back to what configuration says", tier)
			return nil
		},
	}
	return cmd
}

func quotaTiersCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "tiers",
		Short: "Show the limits an operator has stored",
		Long: `Lists what has been set with ` + "`krk quota set`" + `, with who set it and why.

An empty list means every tier comes from configuration, which is the state a
fresh deployment is in.`,
		Example: `  krk quota tiers`,
		RunE: func(c *cobra.Command, _ []string) error {
			data, status, err := api.Get("/quota/tiers")
			if err != nil {
				return err
			}
			if status >= http.StatusBadRequest {
				return fmt.Errorf("list quota tiers: %s", refusal(data, status))
			}
			printList(c, data, "stored tier limits", createWith("krk quota set"))
			return nil
		},
	}
}
