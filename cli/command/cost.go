package command

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

func costCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "cost",
		Short: "Report what was spent",
		Long: `Spend is recorded per model call and per tool call, priced from the rate table
in configuration, and attributed to the containers a resource sat in when the
call happened.

A report shows only what you may see. The filter comes from the same bindings
that decide which twins you can list, so a report is not a way around tenancy.

Nothing is priced by default: without a rate table the units are still counted
and the money reads zero, which is the honest answer rather than an invented
one.`,
		Example: `  # What the last day cost, by provider
  krk cost report --since 24h --group-by provider

  # What the last day's model calls were for
  krk cost calls --since 24h`,
	}
	cmd.AddCommand(costReportCmd(), costCallsCmd())
	return cmd
}

// explainSince adds the next step to a --since the duration parser refused.
// "30d" is the value people reach for first, and Go durations have no day
// unit, so the parser's own message names the problem but not the fix.
func explainSince(c *cobra.Command, err error) error {
	if !strings.Contains(err.Error(), `"--since"`) {
		return err
	}
	return fmt.Errorf("%w\nGive --since in hours, minutes or seconds; there is no day unit, so 30 days is --since 720h and a week is --since 168h, e.g. `%s --since 720h`", err, c.CommandPath())
}

func costReportCmd() *cobra.Command {
	var (
		since    time.Duration
		twin     string
		org      string
		team     string
		project  string
		provider string
		groupBy  string
		limit    int
	)
	cmd := &cobra.Command{
		Use:   "report",
		Short: "Total what was spent, bucketed however you ask",
		Long: `Total what was spent, bucketed however you ask. Each row is one bucket,
largest cost first: key (one value per --group-by dimension, empty for an
ungrouped total), units, cost, and events (how many records it adds up).

A cost of zero with units counted means no rate table in the server's
configuration priced those calls.`,
		Example: `  krk cost report --since 24h --group-by provider
  krk cost report --twin t_7f2a --since 720h --group-by day
  krk cost report --org acme --team eng --since 720h --group-by model`,
		RunE: func(c *cobra.Command, _ []string) error {
			for _, f := range []struct{ flag, give string }{
				{"twin", "the twin ID, as shown by 'krk twin list'"},
				{"provider", "a provider name, as listed by 'krk cost report --group-by provider'"},
				{"org", "an organisation name, as shown by 'krk org list'"},
				{"team", "a team name, as shown by 'krk team list'"},
				{"project", "a project name, as shown by 'krk project list'"},
				{"group-by", "one or more of day, subject, resource, provider, model, label"},
			} {
				if givenBlank(c, f.flag) {
					return fmt.Errorf("--%s is empty; give %s, or leave --%s out", f.flag, f.give, f.flag)
				}
			}
			q := url.Values{}
			if since > 0 {
				q.Set("since", time.Now().UTC().Add(-since).Format(time.RFC3339))
			}
			if twin != "" {
				q.Set("twin", twin)
			}
			if provider != "" {
				q.Set("provider", provider)
			}
			if groupBy != "" {
				q.Set("group_by", groupBy)
			}
			if limit > 0 {
				q.Set("limit", strconv.Itoa(limit))
			}

			// A container narrows the report to one team or org. The name is
			// resolved to its ID here, as everywhere else — two organisations
			// may each have a team called "eng", and a report matching on the
			// word would total both.
			if org != "" || team != "" || project != "" {
				scope, err := containerScope(org, team, project)
				if err != nil {
					return err
				}
				q.Set("label", scope)
			}

			path := "/cost"
			if len(q) > 0 {
				path += "?" + q.Encode()
			}
			data, status, err := api.Get(path)
			if err != nil {
				return err
			}
			if status >= http.StatusBadRequest {
				return fmt.Errorf("get cost report: %s", refusal(data, status))
			}
			printList(c, data, "spend in this window", "Widen --since or drop a filter; a running loop records what it spends")
			return nil
		},
	}
	cmd.Flags().DurationVar(&since, "since", 30*24*time.Hour,
		"how far back to total, in hours, minutes or seconds: 24h, 90m; there is no day unit, 30 days is 720h")
	cmd.Flags().StringVar(&twin, "twin", "", "only this twin's spend (see: krk twin list)")
	cmd.Flags().StringVar(&org, "org", "", "only this organisation's spend, by name (see: krk org list)")
	cmd.Flags().StringVar(&team, "team", "", "only this team's spend, by name (see: krk team list); needs --org")
	cmd.Flags().StringVar(&project, "project", "", "only this project's spend, by name (see: krk project list); cannot be combined with --org or --team")
	cmd.Flags().StringVar(&provider, "provider", "", "only this provider's spend, by name; krk cost report --group-by provider lists the names")
	cmd.Flags().StringVar(&groupBy, "group-by", "",
		"bucket by: day, subject, resource, provider, model, label (comma-separated)")
	cmd.Flags().IntVar(&limit, "limit", 0, "keep only the largest N buckets; 0 asks for no cut")
	cmd.SetFlagErrorFunc(explainSince)
	return cmd
}
