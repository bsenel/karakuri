package command

import (
	"fmt"
	"net/http"
	"net/url"

	"github.com/bsenel/karakuri/cli/client"
	"github.com/spf13/cobra"
)

func checkpointCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "checkpoint",
		Short: "Review and resolve checkpoints: the points where a loop stops for a human decision",
		Example: `  krk checkpoint list
  krk checkpoint get cp_123
  krk checkpoint resolve cp_123 --decision approve --note "plan looks right"`,
	}
	cmd.AddCommand(checkpointListCmd(), checkpointGetCmd(), checkpointResolveCmd())
	return cmd
}

func checkpointListCmd() *cobra.Command {
	var twinID string
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List pending checkpoints",
		Long: "List the checkpoints waiting for a human decision; each one holds its\n" +
			"loop until it is resolved. Read one with krk checkpoint get <id>, then\n" +
			"decide it with krk checkpoint resolve <id> --decision approve|reject|modify.",
		Example: `  krk checkpoint list
  krk checkpoint list --twin t_7f2a`,
		RunE: func(c *cobra.Command, _ []string) error {
			if givenBlank(c, "twin") {
				return fmt.Errorf("--twin is empty; give the twin ID, as shown by 'krk twin list', or leave --twin out to list every pending checkpoint")
			}
			path := "/checkpoints"
			if twinID != "" {
				path += "?twin_id=" + url.QueryEscape(twinID)
			}
			data, status, err := api.Get(path)
			if err != nil {
				return err
			}
			if status >= http.StatusBadRequest {
				return fmt.Errorf("list checkpoints: %s", refusal(data, status))
			}
			printFilteredList(c, data, "pending checkpoints", "A running loop opens one when it needs approval; see: krk loop status <loop-id>")
			return nil
		},
	}
	cmd.Flags().StringVar(&twinID, "twin", "", "Filter by twin ID (see: krk twin list)")
	return cmd
}

func checkpointGetCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "get <id>",
		Short:   "Get a checkpoint by ID",
		Long:    "Get a checkpoint by ID. krk checkpoint list shows the ID of each pending\ncheckpoint.",
		Example: `  krk checkpoint get cp_123`,
		Args:    idArgs(1, "checkpoint ID", "krk checkpoint list"),
		RunE: func(_ *cobra.Command, args []string) error {
			data, status, err := api.Get("/checkpoints/" + args[0])
			if err != nil {
				return err
			}
			if status >= http.StatusBadRequest {
				return fmt.Errorf("get checkpoint %s: %s", args[0], refusal(data, status))
			}
			client.PrintOutput(data, output)
			return nil
		},
	}
}

// decisionHelp says what each decision does to the waiting loop; checkpoint
// resolve and loop resume share it so the two cannot drift.
const decisionHelp = `Decisions:
  approve  the loop goes on and runs the drafted plan
  reject   the loop ends without running the plan
  modify   the plan is revised with your changes; if it escalates again,
           anything but approve ends the loop
  already_delivered
           the work is done already: the loop ends as done, without running
           the plan; only where the checkpoint's options list it
A checkpoint for a spent LLM budget offers only approve (one more
iteration) and reject (stop).`

// quotaDecisionHelp says what the decisions do to a quota checkpoint. No loop
// waits there, so loop resume does not share it.
const quotaDecisionHelp = `A quota_tradeoff checkpoint asks which streams get what is left of the
provider's quota; the decision lasts until the window resets. approve keeps
the hold, reject releases the held streams, and modify sets another reserve
priority (--quota-priority) or the streams that run first (--quota-first).`

func checkpointResolveCmd() *cobra.Command {
	var decision, note, approver string
	var removeActions, constraints []string
	var revisedConfidence float64
	var quotaPriority int
	var quotaFirst []string
	cmd := &cobra.Command{
		Use:   "resolve <id>",
		Short: "Resolve a checkpoint with a decision",
		Long: `Resolve a checkpoint with a decision. <id> is a checkpoint ID shown by
'krk checkpoint list'.

` + decisionHelp + "\n\n" + quotaDecisionHelp,
		Example: `  # Let the plan go ahead as drafted
  krk checkpoint resolve cp_123 --decision approve --note "plan looks right"

  # Stop it
  krk checkpoint resolve cp_123 --decision reject --note "wrong repository"

  # Send it back for revision with an added constraint
  krk checkpoint resolve cp_123 --decision modify --constraint "open a draft PR only"

  # Quota checkpoint: reserve for priority 20 and up, and run obj_a first
  krk checkpoint resolve cp_123 --decision modify --quota-priority 20 --quota-first obj_a`,
		Args: idArgs(1, "checkpoint ID", "krk checkpoint list"),
		RunE: func(c *cobra.Command, args []string) error {
			if err := checkDecision(c, decision, args[0]); err != nil {
				return err
			}
			if err := checkQuotaFlags(c, decision, quotaPriority); err != nil {
				return err
			}
			if err := checkModifyFlags(c, decision, revisedConfidence); err != nil {
				return err
			}
			body := buildResolveBody(c, decision, note, approver, removeActions, constraints, revisedConfidence)
			addQuotaDecision(c, body, quotaPriority, quotaFirst)
			data, status, err := api.Post("/checkpoints/"+args[0]+"/resolve", body)
			if err != nil {
				return err
			}
			// The server refuses in plain text, e.g. a checkpoint resolved
			// twice; printed as output that came out as "null" and exit 0.
			if status >= http.StatusBadRequest {
				return fmt.Errorf("resolve checkpoint %s: %s\n`krk checkpoint list` shows the checkpoints still waiting for a decision", args[0], refusal(data, status))
			}
			client.PrintOutput(data, output)
			// As loop stop does: the body is the server's record, and a line
			// on stderr says what happened. Stdout is unchanged.
			if output == "pretty" {
				fmt.Fprintf(c.ErrOrStderr(), "checkpoint %s resolved: %s\n", args[0], decision)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&decision, "decision", "", "Decision: approve|reject|modify|already_delivered (required)")
	cmd.Flags().StringVar(&note, "note", "", "Free-form rationale stored on the audit row")
	cmd.Flags().StringVar(&approver, "approver", "", "Identifier of the operator approving/rejecting (audit attribution)")
	cmd.Flags().StringSliceVar(&removeActions, "remove-action", nil, "Capability ID to drop from the draft (repeatable; only valid with --decision modify)")
	cmd.Flags().StringArrayVar(&constraints, "constraint", nil, "Constraint to feed into the revise pass (repeatable; only valid with --decision modify)")
	cmd.Flags().Float64Var(&revisedConfidence, "revised-confidence", -1, "Floor for the revised plan's confidence, from 0 to 1, e.g. 0.6 (only valid with --decision modify; the default -1 sends no floor)")
	cmd.Flags().IntVar(&quotaPriority, "quota-priority", 0, "Reserve the quota for streams at or above this priority, 1 or more (quota checkpoint; only valid with --decision modify)")
	cmd.Flags().StringArrayVar(&quotaFirst, "quota-first", nil, "Standing objective ID that runs first and is not held by the reserve (repeatable, in order; quota checkpoint; only valid with --decision modify)")
	_ = cmd.MarkFlagRequired("decision")
	return cmd
}

// checkQuotaFlags refuses, before anything is sent, a quota flag without
// --decision modify and a priority below 1.
func checkQuotaFlags(c *cobra.Command, decision string, priority int) error {
	for _, name := range []string{"quota-priority", "quota-first"} {
		if c.Flags().Changed(name) && decision != "modify" {
			return fmt.Errorf("--%s needs --decision modify", name)
		}
	}
	if c.Flags().Changed("quota-priority") && priority < 1 {
		return fmt.Errorf("invalid --quota-priority %d: use 1 or more", priority)
	}
	return nil
}

// checkModifyFlags refuses, before anything is sent, a flag that changes the
// plan without --decision modify, and a confidence outside 0 to 1; checkpoint
// resolve and loop resume share it.
func checkModifyFlags(c *cobra.Command, decision string, confidence float64) error {
	for _, name := range []string{"constraint", "remove-action", "revised-confidence"} {
		if c.Flags().Changed(name) && decision != "modify" {
			return fmt.Errorf("--%s needs --decision modify", name)
		}
	}
	// Written as a negation so that NaN is refused too.
	if c.Flags().Changed("revised-confidence") && !(confidence >= 0 && confidence <= 1) {
		return fmt.Errorf("invalid --revised-confidence %v: use a value from 0 to 1", confidence)
	}
	return nil
}

// addQuotaDecision puts the owner's quota decision into a resolve body's
// modifications; with neither flag the body is left as it is.
func addQuotaDecision(c *cobra.Command, body map[string]any, priority int, first []string) {
	mods, _ := body["modifications"].(map[string]any)
	if mods == nil {
		mods = map[string]any{}
	}
	if c.Flags().Changed("quota-priority") {
		mods["quota_reserve_priority"] = priority
	}
	if len(first) > 0 {
		mods["quota_order"] = first
	}
	if len(mods) > 0 {
		body["modifications"] = mods
	}
}

// checkDecision refuses a --decision no loop checkpoint offers before
// anything is sent; a typo such as "deny" would otherwise reach the server,
// which treats any choice it does not recognise as an approval.
func checkDecision(c *cobra.Command, decision, id string) error {
	switch decision {
	case "approve", "reject", "modify", "already_delivered":
		return nil
	}
	return fmt.Errorf("invalid --decision %q: use approve, reject or modify (or already_delivered where the checkpoint offers it), e.g. `%s %s --decision approve --note \"plan looks right\"`", decision, c.CommandPath(), id)
}

// buildResolveBody composes the resolve/resume request body. Modifications
// is only attached when at least one --remove-action / --constraint /
// --revised-confidence flag is set (Phase 13.5).
func buildResolveBody(c *cobra.Command, decision, note, approver string, removeActions, constraints []string, revisedConfidence float64) map[string]any {
	body := map[string]any{
		"decision": decision,
		"note":     note,
		"approver": approver,
	}
	mods := map[string]any{}
	if len(removeActions) > 0 {
		mods["removed_actions"] = removeActions
	}
	if len(constraints) > 0 {
		mods["added_constraints"] = constraints
	}
	if c.Flags().Changed("revised-confidence") {
		mods["revised_confidence"] = revisedConfidence
	}
	if len(mods) > 0 {
		body["modifications"] = mods
	}
	return body
}
