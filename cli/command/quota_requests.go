package command

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/bsenel/karakuri/cli/client"
	"github.com/spf13/cobra"
)

// Self-service limits on the command line.
//
// Asking and deciding are separate commands because they are separate
// permissions: almost everybody should be able to ask, and almost nobody to
// decide. Collapsing them into one `krk quota set` would have made the
// permission to request the permission to grant.

func quotaRequestCmd() *cobra.Command {
	var (
		tier      string
		twin      string
		principal string
		cap       int
		window    time.Duration
		until     string
		reason    string
	)
	cmd := &cobra.Command{
		Use:   "request",
		Short: "Ask for a limit to be raised",
		Long: `Records a request for an administrator to decide. Nothing changes until
somebody approves it.

The subject depends on the tier: --tier request is per principal and defaults
to you, and the twin tiers need --twin. A reason is required — a limit raised
for a reason nobody wrote down is one nobody can review later.

Without --until the raise is permanent once approved. With it, the raise lapses
on its own, which is what "we need double for launch week" actually means.`,
		Example: `  krk quota request --tier llm-tokens --twin t_7f2a --cap 5000000 --reason "launch week"
  krk quota request --tier llm-tokens --twin t_7f2a --cap 5000000 --reason "launch" --until 2026-09-01T00:00:00Z
  krk quota request --tier request --cap 600 --reason "bulk import"`,
		RunE: func(c *cobra.Command, _ []string) error {
			if strings.TrimSpace(reason) == "" {
				return fmt.Errorf(`--reason is empty; say why you need the raise, e.g. --reason "launch week"`)
			}
			if cap <= 0 {
				return fmt.Errorf("--cap %d is not a limit; give the new ceiling, above 0, e.g. --cap 5000000", cap)
			}
			if err := refuseNegative("--window", window, "give a length of time, e.g. --window 1m, or leave it out to keep the current window"); err != nil {
				return err
			}
			// Read as left out, a blank --until would ask for a permanent raise.
			if givenBlank(c, "until") {
				return fmt.Errorf("--until is empty; give an RFC3339 time such as 2027-02-01T00:00:00Z, or leave --until out for a permanent raise")
			}
			if givenBlank(c, "principal") {
				return fmt.Errorf("--principal is empty; give the principal the limit applies to, or leave --principal out to ask for yourself")
			}
			if givenBlank(c, "twin") {
				return fmt.Errorf("--twin is empty; give the twin ID, as shown by 'krk twin list', or leave --twin out to ask with --tier request, which needs no twin")
			}
			body := map[string]any{
				"tier": tier, "twin": twin, "principal": principal,
				"cap": cap, "reason": reason,
			}
			if window > 0 {
				body["window"] = window.String()
			}
			if until != "" {
				if _, err := time.Parse(time.RFC3339, until); err != nil {
					subject := ""
					if twin != "" {
						subject = " --twin " + twin
					}
					return fmt.Errorf("--until %q is not an RFC3339 timestamp; give a date, a time and a zone, e.g. `krk quota request --tier %s%s --cap %d --reason %q --until 2026-09-01T00:00:00Z`, or drop --until to make the raise permanent", until, tier, subject, cap, reason)
				}
				body["until"] = until
			}
			data, status, err := api.Post("/quota/requests", body)
			if err != nil {
				return err
			}
			if status >= http.StatusBadRequest {
				return fmt.Errorf("request a %s limit of %d: %s\n`krk quota config` shows the limits in force, and `krk quota requests list --mine` what you have already asked for", tier, cap, refusal(data, status))
			}
			client.PrintOutput(data, output)
			saySucceeded(c, status, "%s limit of %d requested; nothing changes until somebody approves it, check its state with: krk quota requests list --mine", tier, cap)
			return nil
		},
	}
	cmd.Flags().StringVar(&tier, "tier", "", "Which limit: request, capability, llm-tokens or adapter (required)")
	cmd.Flags().StringVar(&twin, "twin", "", "Twin the limit applies to, for the twin tiers, by twin ID from 'krk twin list'")
	cmd.Flags().StringVar(&principal, "principal", "", "Principal the limit applies to, for --tier request (default: you)")
	cmd.Flags().IntVar(&cap, "cap", 0, "The new ceiling (required)")
	cmd.Flags().DurationVar(&window, "window", 0, "New window, e.g. 1m or 24h, for rate tiers only")
	cmd.Flags().StringVar(&until, "until", "", "When the raise should lapse, RFC3339 (default: permanent)")
	cmd.Flags().StringVar(&reason, "reason", "", "Why you need it (required)")
	_ = cmd.MarkFlagRequired("tier")
	_ = cmd.MarkFlagRequired("cap")
	_ = cmd.MarkFlagRequired("reason")
	return cmd
}

func quotaRequestsCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "requests",
		Short: "List, approve and reject quota requests",
		Example: `  krk quota requests list --status pending
  krk quota requests approve qr_9c1e4b2a7d3f6e08 --note "launch week only"
  krk quota requests reject qr_9c1e4b2a7d3f6e08 --note "use the batch tier instead"`,
	}
	cmd.AddCommand(quotaRequestsListCmd(), quotaDecideCmd("approve"), quotaDecideCmd("reject"))
	return cmd
}

func quotaRequestsListCmd() *cobra.Command {
	var (
		status string
		twin   string
		mine   bool
	)
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List quota requests",
		Example: `  krk quota requests list --status pending
  krk quota requests list --mine`,
		RunE: func(c *cobra.Command, _ []string) error {
			if givenBlank(c, "twin") {
				return fmt.Errorf("--twin is empty; give the twin ID, as shown by 'krk twin list', or leave --twin out to list requests about every twin")
			}
			if givenBlank(c, "status") {
				return fmt.Errorf("--status is empty; give pending, approved or rejected, or leave --status out to list every state")
			}
			switch status {
			case "", "pending", "approved", "rejected":
			default:
				return fmt.Errorf("invalid --status %q: use pending, approved or rejected, e.g. `krk quota requests list --status pending`", status)
			}
			q := url.Values{}
			if status != "" {
				q.Set("status", status)
			}
			if twin != "" {
				q.Set("twin", twin)
			}
			if mine {
				q.Set("mine", "true")
			}
			path := "/quota/requests"
			if len(q) > 0 {
				path += "?" + q.Encode()
			}
			data, code, err := api.Get(path)
			if err != nil {
				return err
			}
			if code >= http.StatusBadRequest {
				return fmt.Errorf("list quota requests: %s", refusal(data, code))
			}
			printFilteredList(c, data, "quota requests", createWith("krk quota request"))
			return nil
		},
	}
	cmd.Flags().StringVar(&status, "status", "", "Show only requests in this state: pending, approved or rejected (default: all)")
	cmd.Flags().StringVar(&twin, "twin", "", "Show only requests about this twin, by twin ID from 'krk twin list'")
	cmd.Flags().BoolVar(&mine, "mine", false, "Show only requests you made")
	return cmd
}

// quotaDecideCmd builds `approve` and `reject`, which differ by one boolean and
// by nothing else worth duplicating.
func quotaDecideCmd(verb string) *cobra.Command {
	var note string
	long := `Approving writes the override, which takes effect within the resolver's
cache window — under a minute — and immediately in the process that approved it.

You can only approve a raise for a subject you already hold. Without that rule
the permission to approve would be the permission to raise anybody's limit,
including your own in a tenant you have no claim on.`
	hint := "Free text recorded with the decision, e.g. \"launch week only\" (default: none)"
	example := `  krk quota requests approve qr_9c1e4b2a7d3f6e08 --note "launch week only"`
	if verb == "reject" {
		long = `Rejecting records the decision and writes no override, so the current
limit stays as it is.`
		hint = `Why not, recorded with the decision; "no" without a reason is the least useful answer (default: none)`
		example = `  krk quota requests reject qr_9c1e4b2a7d3f6e08 --note "use the batch tier instead"`
	}
	cmd := &cobra.Command{
		Use:   verb + " <request-id>",
		Short: strings.ToUpper(verb[:1]) + verb[1:] + " a quota request",
		Long: long + `

<request-id> is a qr_... ID from "krk quota requests list --status pending".`,
		Example: example,
		Args:    idArgs(1, "request ID", "krk quota requests list --status pending"),
		RunE: func(c *cobra.Command, args []string) error {
			data, status, err := api.Post("/quota/requests/"+args[0]+"/decide", map[string]any{
				"approve": verb == "approve",
				"note":    note,
			})
			if err != nil {
				return err
			}
			if status >= http.StatusBadRequest {
				return fmt.Errorf("%s quota request %s: %s\n`krk quota requests list` shows each request and its state", verb, args[0], refusal(data, status))
			}
			client.PrintOutput(data, output)
			if output == "pretty" {
				fmt.Fprintf(c.ErrOrStderr(), "quota request %s: %sed\n", args[0], strings.TrimSuffix(verb, "e"))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&note, "note", "", hint)
	return cmd
}
