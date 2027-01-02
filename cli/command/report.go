package command

import (
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/bsenel/karakuri/cli/client"
	"github.com/spf13/cobra"
)

// windowFormat is how a --window value is written. The server parses a Go
// duration, which has no day unit.
const windowFormat = "in hours, minutes or seconds, e.g. 24h; there is no day unit, a week is 168h"

// blankTwin says what to give for a blank --twin.
const blankTwin = "give a twin ID, as shown by 'krk twin list'"

// checkDigestWindow refuses a --window the server could only turn down, before the
// request is sent.
func checkDigestWindow(window string) error {
	const give = "give hours, minutes or seconds, e.g. 24h; a week is --window 168h"
	d, err := time.ParseDuration(window)
	if err != nil {
		return fmt.Errorf("--window %q is not a duration; %s", window, give)
	}
	if d <= 0 {
		return fmt.Errorf("--window %q is not above zero; %s", window, give)
	}
	return nil
}

// refusedRead is the error for a report read the server turned down.
func refusedRead(what string, data []byte, status int) error {
	// The server answers 400 for two things, a missing twin_id and a window it
	// cannot use; any other status is its own failure to assemble the digest.
	hint := "The server could not build the digest; its log says why"
	switch {
	case status == http.StatusBadRequest && strings.Contains(string(data), "twin_id"):
		hint = "Give --twin a twin ID; `krk twin list` shows them"
	case status == http.StatusBadRequest:
		hint = "The window is given in hours, minutes or seconds; there is no day unit, so a week is --window 168h"
	}
	return refused(what, data, status, hint)
}

// reportCmd groups the digest commands: what a twin's standing objectives did,
// and what they need somebody to decide.
func reportCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "report",
		Short: "Periodic digests of what standing objectives did",
		Long: `Digests report on a twin, not on an objective.

A twin holding nine standing objectives should produce one message a day, not
nine — so a schedule names the twin, the cadence, and where to send it.

Every digest ends with the decisions it needs from you: the checkpoints still
pending, oldest first, because the one that has been waiting three days is the
one blocking work.`,
		Example: `  krk report create --twin twin_1 --daily-at 08:00 --timezone Europe/Istanbul \
      --channel messaging --target '#eng-standup'
  krk report preview --twin twin_1
  krk report list`,
	}
	cmd.AddCommand(reportCreateCmd(), reportListCmd(), reportPreviewCmd(), reportOversightCmd(), reportSendCmd(), reportDeleteCmd())
	return cmd
}

func reportCreateCmd() *cobra.Command {
	var (
		twinID, channel, instance, target string
		every, cronExpr, dailyAt, tz      string
		window                            string
		quiet                             []string
		sendWhenEmpty                     bool
	)
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Declare a digest schedule for a twin",
		Long: `Declare a digest schedule for a twin.

Exactly one of --every, --cron and --daily-at is required: it says when the
digest is sent.`,
		Example: `  # A weekday morning brief to Slack.
  krk report create --twin twin_1 --daily-at 08:00 --timezone Europe/Istanbul \
      --channel messaging --target '#eng-standup'

  # A weekly mail, covering the whole week whenever it goes out.
  krk report create --twin twin_1 --cron "0 17 * * 5" \
      --channel email --target lead@example.com --window 168h`,
		RunE: func(c *cobra.Command, _ []string) error {
			if err := cmp.Or(
				refuseBlank(c, "twin", blankTwin),
				refuseBlank(c, "target", "give a channel or an address, e.g. --target '#eng-standup'"),
				refuseBlank(c, "every", "give an interval such as --every 24h, or leave --every out"),
				refuseBlank(c, "cron", `give five fields such as --cron "0 17 * * 5", or leave --cron out`),
				refuseBlank(c, "daily-at", "give a time such as --daily-at 08:00, or leave --daily-at out"),
			); err != nil {
				return err
			}
			switch channel {
			case "messaging", "email", "projectmgmt", "versioncontrol":
			default:
				return fmt.Errorf("invalid --channel %q: use messaging or email, e.g. --channel email (projectmgmt and versioncontrol are accepted but do not deliver yet)", channel)
			}
			schedules := 0
			for _, given := range []string{every, cronExpr, dailyAt} {
				if given != "" {
					schedules++
				}
			}
			if schedules != 1 {
				return fmt.Errorf("give exactly one of --every, --cron and --daily-at, e.g. --daily-at 08:00")
			}
			// An empty window means since the last digest was sent.
			if window != "" {
				if err := checkDigestWindow(window); err != nil {
					return err
				}
			}
			cadence := map[string]any{}
			for k, v := range map[string]string{
				"every": every, "cron": cronExpr, "daily_at": dailyAt, "timezone": tz,
			} {
				if v != "" {
					cadence[k] = v
				}
			}
			if len(quiet) > 0 {
				cadence["quiet"] = quiet
			}
			data, status, err := api.Post("/reports", map[string]any{
				"twin_id":         twinID,
				"cadence":         cadence,
				"channel":         channel,
				"instance":        instance,
				"target":          target,
				"window":          window,
				"send_when_empty": sendWhenEmpty,
			})
			if err != nil {
				return err
			}
			if status >= http.StatusBadRequest {
				return fmt.Errorf("create report: %s\nRun 'krk report create --help' for the flags and examples", refusal(data, status))
			}
			client.PrintOutput(data, output)
			if r := created(data); r.ID != "" && r.TwinID != "" {
				saySucceeded(c, status, "digest schedule %s created; see what it will say with: krk report preview --twin %s", r.ID, r.TwinID)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&twinID, "twin", "", "Twin to report on, by twin ID from 'krk twin list' (required)")
	cmd.Flags().StringVar(&channel, "channel", "messaging", "Adapter slot: messaging|email|projectmgmt|versioncontrol; projectmgmt and versioncontrol do not deliver yet")
	cmd.Flags().StringVar(&instance, "instance", "", "Named adapter instance; empty uses the twin's binding")
	cmd.Flags().StringVar(&target, "target", "", "Where to send it — a channel, an address (required)")
	cmd.Flags().StringVar(&every, "every", "", "Send on this interval, e.g. 24h (one of three)")
	cmd.Flags().StringVar(&cronExpr, "cron", "", "Five-field cron, in --timezone (one of three)")
	cmd.Flags().StringVar(&dailyAt, "daily-at", "", "Send daily at HH:MM in --timezone (one of three)")
	cmd.Flags().StringVar(&tz, "timezone", "", "IANA timezone for --cron and --daily-at (default UTC)")
	cmd.Flags().StringSliceVar(&quiet, "quiet", nil, "Blackout windows as HH:MM-HH:MM; a digest due inside one waits for the opening")
	cmd.Flags().StringVar(&window, "window", "", "How far back to look, "+windowFormat+". Empty means since the last one was sent, so a missed run catches up")
	cmd.Flags().BoolVar(&sendWhenEmpty, "send-when-empty", false, "Send even when nothing happened (off: a mail that says nothing happened is one people stop reading)")
	_ = cmd.MarkFlagRequired("twin")
	_ = cmd.MarkFlagRequired("target")
	return cmd
}

func reportListCmd() *cobra.Command {
	var twinID string
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List digest schedules",
		Example: `  # Every schedule you may see, with the IDs that send and delete take.
  krk report list

  # Only the schedules of one twin.
  krk report list --twin twin_1`,
		RunE: func(c *cobra.Command, _ []string) error {
			if err := refuseBlank(c, "twin", "give a twin ID, as shown by 'krk twin list', or leave --twin out to list every digest schedule"); err != nil {
				return err
			}
			path := "/reports"
			if twinID != "" {
				path += "?twin_id=" + url.QueryEscape(twinID)
			}
			data, status, err := api.Get(path)
			if err != nil {
				return err
			}
			if status >= http.StatusBadRequest {
				return fmt.Errorf("list reports: %s", refusal(data, status))
			}
			printFilteredList(c, data, "digest schedules", createWith("krk report create"))
			return nil
		},
	}
	cmd.Flags().StringVar(&twinID, "twin", "", "Show only this twin's schedules, by twin ID from 'krk twin list' (default: all twins)")
	return cmd
}

func reportPreviewCmd() *cobra.Command {
	var twinID, window string
	cmd := &cobra.Command{
		Use:   "preview",
		Short: "See what a digest would say, without sending it",
		Long: `Assemble and render a digest without delivering it.

Worth doing before committing somebody to a daily mail: the digest is built
from records that already exist, so a preview over the last day is exactly what
tomorrow's would have looked like.`,
		Example: `  # What a digest over the last day would say.
  krk report preview --twin twin_1

  # The same over the last week.
  krk report preview --twin twin_1 --window 168h`,
		RunE: func(c *cobra.Command, _ []string) error {
			if err := refuseBlank(c, "twin", blankTwin); err != nil {
				return err
			}
			if err := checkDigestWindow(window); err != nil {
				return err
			}
			path := "/reports/preview?twin_id=" + url.QueryEscape(twinID) + "&window=" + url.QueryEscape(window)
			data, status, err := api.Get(path)
			if err != nil {
				return err
			}
			if status >= http.StatusBadRequest {
				return refusedRead("preview report", data, status)
			}
			client.PrintOutput(data, output)
			return nil
		},
	}
	cmd.Flags().StringVar(&twinID, "twin", "", "Twin to report on, by twin ID from 'krk twin list' (required)")
	cmd.Flags().StringVar(&window, "window", "24h", "How far back to look, "+windowFormat)
	_ = cmd.MarkFlagRequired("twin")
	return cmd
}

// reportOversightCmd is the one oversight listing: per stream, its passes and
// outcomes, pull requests waiting for a merge with the review result, and the
// refusals and blocks the digest carries (Phase 40 step 14).
func reportOversightCmd() *cobra.Command {
	var twinID, window string
	cmd := &cobra.Command{
		Use:   "oversight",
		Short: "List each stream's passes, waiting pull requests, refusals and blocks",
		Long: `List each stream's passes, waiting pull requests, refusals and blocks.

Each stream gets a header line with its status and a count of its reconcile
passes, senses, convergences, escalations and failures in the window. Under it:

  waiting:  an open pull request of the stream waiting for a merge, with its
            latest review: approved, changes_requested, commented or none
  refused:  a plan or action its authority bounds refused, with the capability
            and the reason
  blocked:  what the stream cannot get past at the end of the window, such as
            waiting_for_quota (with when it clears), bounds_violation,
            remote_unreadable or waiting_draft: a draft that is green, has had
            no new commit for 36 hours and is not stacked on another open pull
            request, with what it waits for as the reason`,
		Example: `  # Every stream's last day.
  krk report oversight --twin twin_1

  # The same over the last week.
  krk report oversight --twin twin_1 --window 168h`,
		RunE: func(c *cobra.Command, _ []string) error {
			if err := cmp.Or(refuseBlank(c, "twin", blankTwin), checkDigestWindow(window)); err != nil {
				return err
			}
			data, status, err := api.Get("/reports/preview?twin_id=" + url.QueryEscape(twinID) +
				"&window=" + url.QueryEscape(window))
			if err != nil {
				return err
			}
			if status >= http.StatusBadRequest {
				return refusedRead("read oversight", data, status)
			}
			if output == "json" || output == "quiet" {
				client.PrintOutput(data, output)
				return nil
			}
			var d oversightView
			if err := json.Unmarshal(data, &d); err != nil {
				return fmt.Errorf("read digest: %w", err)
			}
			printOversight(c.OutOrStdout(), d)
			return nil
		},
	}
	cmd.Flags().StringVar(&twinID, "twin", "", "Twin to report on, by twin ID from 'krk twin list' (required)")
	cmd.Flags().StringVar(&window, "window", "24h", "How far back to look, "+windowFormat)
	_ = cmd.MarkFlagRequired("twin")
	return cmd
}

// oversightView is the part of the digest the listing reads. Waiting pull
// requests are listed when the API carries them.
type oversightView struct {
	Objectives []struct {
		Title       string `json:"title"`
		Status      string `json:"status"`
		Senses      int    `json:"senses"`
		Reconciles  int    `json:"reconciles"`
		Converged   int    `json:"converged"`
		Escalations int    `json:"escalations"`
		Failures    int    `json:"failures"`
		Waiting     []struct {
			Number int    `json:"number"`
			Title  string `json:"title"`
			Review string `json:"review"`
		} `json:"waiting_proposals"`
		Refusals []struct {
			Capability string `json:"capability"`
			Reason     string `json:"reason"`
		} `json:"refusals"`
		Blocks []struct {
			Kind    string `json:"kind"`
			Reason  string `json:"reason"`
			Subject string `json:"subject"`
			Count   int    `json:"count"`
			Until   string `json:"until"`
		} `json:"blocks"`
	} `json:"objectives"`
}

func countOf(n int, noun string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, noun)
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

func printOversight(w io.Writer, d oversightView) {
	if len(d.Objectives) == 0 {
		// The digest lists every standing objective whatever the window is.
		fmt.Fprintln(w, "This twin has no standing objectives.\nDeclare one with `krk objective standing <id>`.")
		return
	}
	for _, o := range d.Objectives {
		fmt.Fprintf(w, "%s (%s)\n", o.Title, o.Status)
		fmt.Fprintf(w, "  %s, %s", countOf(o.Reconciles, "reconcile"), countOf(o.Senses, "sense"))
		if o.Converged > 0 {
			fmt.Fprintf(w, ", %d converged", o.Converged)
		}
		if o.Escalations > 0 {
			fmt.Fprintf(w, ", %s", countOf(o.Escalations, "escalation"))
		}
		if o.Failures > 0 {
			fmt.Fprintf(w, ", %s", countOf(o.Failures, "failure"))
		}
		fmt.Fprintln(w)
		for _, pr := range o.Waiting {
			fmt.Fprintf(w, "  waiting: #%d %s [%s]\n", pr.Number, pr.Title, pr.Review)
		}
		for _, r := range o.Refusals {
			fmt.Fprintf(w, "  refused: %s: %s\n", r.Capability, r.Reason)
		}
		for _, b := range o.Blocks {
			fmt.Fprintf(w, "  blocked: %s", b.Kind)
			if b.Subject != "" {
				fmt.Fprintf(w, " %s", b.Subject)
			}
			if b.Count > 0 {
				fmt.Fprintf(w, " x%d", b.Count)
			}
			if b.Reason != "" {
				fmt.Fprintf(w, ": %s", b.Reason)
			}
			if b.Until != "" && !strings.HasPrefix(b.Until, "0001-") {
				fmt.Fprintf(w, " (until %s)", b.Until)
			}
			fmt.Fprintln(w)
		}
	}
}

func reportSendCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "send <id>",
		Short: "Send a digest now, outside its cadence",
		Long: `Send the digest of one schedule now, without waiting for its cadence.

<id> is the schedule's ID, as shown by 'krk report list'.`,
		Example: `  # Find the schedule's ID, then send its digest.
  krk report list
  krk report send <id>`,
		Args: idArgs(1, "digest schedule ID", "krk report list"),
		RunE: func(c *cobra.Command, args []string) error {
			data, status, err := api.Post("/reports/"+args[0]+"/send", map[string]any{})
			if err != nil {
				return err
			}
			if status >= http.StatusBadRequest {
				return fmt.Errorf("send report %s: %s\nCheck the ID and the schedule's channel and target with 'krk report list'", args[0], refusal(data, status))
			}
			client.PrintOutput(data, output)
			// "sent" is also the answer when there was nothing to report.
			saySucceeded(c, status, "digest schedule %s run; an empty digest is not delivered unless the schedule was created with --send-when-empty", args[0])
			return nil
		},
	}
}

func reportDeleteCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "delete <id>",
		Short: "Delete a digest schedule",
		Long: `Delete a digest schedule, so that no further digests are sent for it.

<id> is the schedule's ID, as shown by 'krk report list'.`,
		Example: `  # Find the schedule's ID, then delete it.
  krk report list
  krk report delete <id>`,
		Args: idArgs(1, "digest schedule ID", "krk report list"),
		RunE: func(c *cobra.Command, args []string) error {
			data, status, err := api.Delete("/reports/" + args[0])
			if err != nil {
				return err
			}
			if status >= http.StatusBadRequest {
				return fmt.Errorf("delete report %s: %s; check the ID with 'krk report list'", args[0], refusal(data, status))
			}
			saySucceeded(c, status, "digest schedule %s deleted", args[0])
			return nil
		},
	}
}
