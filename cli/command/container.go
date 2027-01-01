package command

import (
	"cmp"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/bsenel/karakuri/cli/client"
	"github.com/spf13/cobra"
)

// The tenancy tree on the command line.
//
// Every command here takes names and prints names, and never lets one reach a
// policy: names are resolved to IDs before anything is sent, because two
// organisations may each have a team called "eng" and a grant that matched on
// the word would cover both. The ID is what a binding stores, so renaming an
// organisation changes nothing about who can see what.

// What to give for a blank --org, where it is required and where it is not.
const (
	orgToGive     = "name the organisation, as shown by 'krk org list'"
	orgOrLeaveOut = orgToGive + ", or leave --org out"
)

func orgCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "org",
		Short: "Manage organisations",
		Example: `  krk org create --name acme
  krk org list
  krk org rename acme --to acme-corp`,
	}
	cmd.AddCommand(
		containerCreateCmd("org", "Create an organisation", false),
		containerListCmd("org", "List organisations"),
		containerRenameCmd("org", "Rename an organisation"),
		containerDeleteCmd("org", "Delete an empty organisation"),
	)
	return cmd
}

func teamCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "team",
		Short: "Manage teams",
		Example: `  krk team create --name eng --org acme
  krk team list --org acme
  krk team move eng --org acme --to-org globex`,
	}
	cmd.AddCommand(
		containerCreateCmd("team", "Create a team inside an organisation", true),
		containerListCmd("team", "List teams"),
		containerRenameCmd("team", "Rename a team"),
		containerDeleteCmd("team", "Delete an empty team"),
		teamMoveCmd(),
	)
	return cmd
}

func projectCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "project",
		Short: "Manage projects — collaboration spaces that can span organisations",
		Example: `  krk project create --name launch
  krk project list
  krk project add-twin --project launch --twin <twin-id>`,
	}
	cmd.AddCommand(
		containerCreateCmd("project", "Create a project", false),
		containerListCmd("project", "List projects"),
		containerRenameCmd("project", "Rename a project"),
		containerDeleteCmd("project", "Delete an empty project"),
		projectAddCmd(),
		projectRemoveCmd(),
	)
	return cmd
}

func containerCreateCmd(kind, short string, needsOrg bool) *cobra.Command {
	var name, org string
	cmd := &cobra.Command{
		Use:     "create",
		Short:   short,
		Example: containerExample(kind, "create --name %s"),
		RunE: func(c *cobra.Command, _ []string) error {
			if strings.TrimSpace(name) == "" {
				return fmt.Errorf("--name is empty; give the %s a name, e.g. `%s`", kind, strings.TrimSpace(containerExample(kind, "create --name %s")))
			}
			instead := orgOrLeaveOut
			if needsOrg {
				instead = orgToGive
			}
			if err := refuseBlank(c, "org", instead); err != nil {
				return err
			}
			body := map[string]any{"kind": kind, "name": name}
			if needsOrg {
				if org == "" {
					return fmt.Errorf("--org is required: two organisations may each have a %s of the same name; name the organisation, e.g. `krk %s create --name %s --org acme`\nRun 'krk org list' to see the organisations that exist", kind, kind, shellWord(cmp.Or(name, "eng")))
				}
				parent, err := resolveContainer("org", org, "")
				if err != nil {
					return err
				}
				body["parent_id"] = parent
			} else if org != "" {
				parent, err := resolveContainer("org", org, "")
				if err != nil {
					return err
				}
				body["parent_id"] = parent
			}
			data, status, err := api.Post("/containers", body)
			if err != nil {
				return err
			}
			if status >= http.StatusBadRequest {
				return fmt.Errorf("create %s: %s\nRun 'krk %s list' to see the names already taken, or 'krk %s create --help' for the flags", kind, refusal(data, status), kind, kind)
			}
			client.PrintOutput(data, output)
			saySucceeded(c, status, "%s", createdLine(kind, name, data))
			return nil
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "Display name")
	_ = cmd.MarkFlagRequired("name")
	switch {
	case needsOrg:
		cmd.Flags().StringVar(&org, "org", "", "Name of the organisation the team belongs to, from krk org list (required)")
	case kind == "org":
		cmd.Flags().StringVar(&org, "org", "", "Name of the parent organisation, from krk org list; set it only for a subsidiary")
	}
	return cmd
}

func containerListCmd(kind, short string) *cobra.Command {
	var org string
	cmd := &cobra.Command{
		Use:     "list",
		Short:   short,
		Example: containerExample(kind, "list"),
		RunE: func(c *cobra.Command, _ []string) error {
			if err := refuseBlank(c, "org", orgOrLeaveOut); err != nil {
				return err
			}
			q := url.Values{"kind": {kind}}
			if org != "" {
				parent, err := resolveContainer("org", org, "")
				if err != nil {
					return err
				}
				q.Set("parent_id", parent)
			}
			data, status, err := api.Get("/containers?" + q.Encode())
			if err != nil {
				return err
			}
			if status >= http.StatusBadRequest {
				return fmt.Errorf("list %ss: %s\nCheck the server's log, then run 'krk %s list' again", containerNoun(kind), refusal(data, status), kind)
			}
			plural := kind + "s"
			if kind == "org" {
				plural = "organisations" // the word the help and the web UI use
			}
			printList(c, data, plural, createWith("krk "+kind+" create"))
			return nil
		},
	}
	if kind == "team" {
		cmd.Flags().StringVar(&org, "org", "", "Name of an organisation, from krk org list; shows only teams directly inside it")
	}
	return cmd
}

func containerRenameCmd(kind, short string) *cobra.Command {
	var org, name string
	cmd := &cobra.Command{
		Use:     "rename <name>",
		Short:   short,
		Example: containerExample(kind, "rename %s --to new-name"),
		Args:    cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			if strings.TrimSpace(name) == "" {
				return fmt.Errorf("--to is empty; give the %s its new name, e.g. `%s`", kind, strings.TrimSpace(containerExample(kind, "rename %s --to new-name")))
			}
			if err := refuseBlank(c, "org", orgOrLeaveOut); err != nil {
				return err
			}
			id, err := resolveIn(kind, args[0], org)
			if err != nil {
				return err
			}
			data, status, err := api.Post("/containers/"+id+"/name", map[string]any{"name": name})
			if err != nil {
				return err
			}
			if status >= http.StatusBadRequest {
				return fmt.Errorf("rename %s %s: %s\nRun 'krk %s list' to see the names already taken, or 'krk %s rename --help' for the flags", containerNoun(kind), args[0], refusal(data, status), kind, kind)
			}
			client.PrintOutput(data, output)
			saySucceeded(c, status, "%s %s renamed to %s", containerNoun(kind), args[0], name)
			return nil
		},
	}
	cmd.Flags().StringVar(&name, "to", "", "New display name")
	_ = cmd.MarkFlagRequired("to")
	if kind == "team" {
		cmd.Flags().StringVar(&org, "org", "", "Name of the organisation the team is in, from krk org list")
	}
	return cmd
}

func containerDeleteCmd(kind, short string) *cobra.Command {
	var org string
	cmd := &cobra.Command{
		Use:     "delete <name>",
		Short:   short,
		Example: containerExample(kind, "delete %s"),
		Args:    cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			if err := refuseBlank(c, "org", orgOrLeaveOut); err != nil {
				return err
			}
			id, err := resolveIn(kind, args[0], org)
			if err != nil {
				return err
			}
			// A container with children is refused by the server rather than
			// cascaded — deleting a tree would revoke access to everything
			// under it in one call.
			data, status, err := api.Delete("/containers/" + id)
			if err != nil {
				return err
			}
			if status >= http.StatusBadRequest {
				return fmt.Errorf("delete %s %s: %s\n%s", containerNoun(kind), args[0], refusal(data, status), deleteNextStep(kind, args[0], status))
			}
			client.PrintOutput([]byte(fmt.Sprintf("{%q:%q}", "deleted", id)), output)
			// The id alone does not say what went; in the pretty format a line
			// on stderr names it the way report delete does. Stdout is the same
			// in every format, so a pipe sees what it saw before.
			if output == "pretty" {
				fmt.Fprintf(c.ErrOrStderr(), "%s %s deleted\n", containerNoun(kind), args[0])
			}
			return nil
		},
	}
	if kind == "team" {
		cmd.Flags().StringVar(&org, "org", "", "Name of the organisation the team is in, from krk org list")
	}
	return cmd
}

// deleteNextStep says what to do about a refused delete. The server answers
// 409 only for a container that still has children: an organisation holds teams
// and subsidiaries, a team holds teams.
func deleteNextStep(kind, name string, status int) string {
	switch {
	case status == http.StatusConflict && kind == "org":
		return fmt.Sprintf("Delete or move what it holds first: `krk team list --org %s` shows its teams, and `krk org list` shows subsidiaries by their parent_id", shellWord(name))
	case status == http.StatusConflict && kind == "team":
		return "Delete or move the teams inside it first; `krk team list` shows them by their parent_id"
	}
	return fmt.Sprintf("Run 'krk %s list' to see what still exists", kind)
}

// containerNoun is the word a line for a person uses for kind: "org" is
// spelt out, the word the help and the web UI use.
func containerNoun(kind string) string {
	if kind == "org" {
		return "organisation"
	}
	return kind
}

// createdLine says what create made, with the id the server gave it, and the
// command that usually comes next.
func createdLine(kind, name string, data []byte) string {
	line := containerNoun(kind) + " " + name + " created"
	var created struct {
		ID string `json:"id"`
	}
	if json.Unmarshal(data, &created) == nil && created.ID != "" {
		line += " with id " + created.ID
	}
	switch kind {
	case "org":
		line += "; add a team with: krk team create --name <team> --org " + shellWord(name)
	case "project":
		line += "; share a twin into it with: krk project add-twin --project " + shellWord(name) + " --twin <twin-id>"
	}
	return line
}

// shellWord quotes a name that a shell would not take as one word, so that a
// command printed with it can be pasted.
func shellWord(s string) string {
	if !strings.ContainsAny(s, " \t\n'\"$`\\;&|<>()*?[]{}#~!") {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// containerExample fills in the Example shared by org, team and project. A
// team is named inside its organisation, so its example adds --org.
func containerExample(kind, args string) string {
	name := map[string]string{"org": "acme", "team": "eng", "project": "launch"}[kind]
	example := "  krk " + kind + " " + strings.ReplaceAll(args, "%s", name)
	if kind == "team" {
		example += " --org acme"
	}
	return example
}

// teamMoveCmd reparents a team, which the server allows only to somebody
// holding both the old and the new organisation — otherwise moving a team would
// be a way to walk resources out of a tenant you hold into one you do not.
func teamMoveCmd() *cobra.Command {
	var fromOrg, toOrg string
	cmd := &cobra.Command{
		Use:     "move <name>",
		Short:   "Move a team to another organisation",
		Example: "  krk team move eng --org acme --to-org globex",
		Args:    cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			if err := refuseBlank(c, "org", orgOrLeaveOut); err != nil {
				return err
			}
			// Before the team is looked up, so that no request is sent.
			if err := refuseBlank(c, "to-org", orgToGive); err != nil {
				return err
			}
			id, err := resolveIn("team", args[0], fromOrg)
			if err != nil {
				return err
			}
			parent, err := resolveContainer("org", toOrg, "")
			if err != nil {
				return err
			}
			data, status, err := api.Post("/containers/"+id+"/parent", map[string]any{"parent_id": parent})
			if err != nil {
				return err
			}
			if status >= http.StatusBadRequest {
				return fmt.Errorf("move team %s to organisation %s: %s\nRun 'krk team list --org %s' to see the teams already there", args[0], toOrg, refusal(data, status), shellWord(toOrg))
			}
			client.PrintOutput(data, output)
			saySucceeded(c, status, "team %s is now in organisation %s", args[0], toOrg)
			return nil
		},
	}
	cmd.Flags().StringVar(&fromOrg, "org", "", "Name of the organisation the team is in now, from krk org list")
	cmd.Flags().StringVar(&toOrg, "to-org", "", "Name of the organisation to move the team to, from krk org list")
	_ = cmd.MarkFlagRequired("to-org")
	return cmd
}

// projectAddCmd puts a resource in a project, which is how sharing across
// organisations works: the resource keeps its own team and org and gains the
// project as one more label, so both tenants reach it without either losing
// anything.
func projectAddCmd() *cobra.Command {
	var project, twin string
	cmd := &cobra.Command{
		Use:     "add-twin",
		Short:   "Share a twin into a project",
		Example: "  krk project add-twin --project launch --twin <twin-id>",
		RunE: func(c *cobra.Command, _ []string) error {
			return setTwinContainers(c, project, twin, true)
		},
	}
	cmd.Flags().StringVar(&project, "project", "", "Name of the project to share the twin into, from krk project list")
	cmd.Flags().StringVar(&twin, "twin", "", "Twin ID, from krk twin list")
	_ = cmd.MarkFlagRequired("project")
	_ = cmd.MarkFlagRequired("twin")
	return cmd
}

func projectRemoveCmd() *cobra.Command {
	var project, twin string
	cmd := &cobra.Command{
		Use:     "remove-twin",
		Short:   "Stop sharing a twin into a project",
		Example: "  krk project remove-twin --project launch --twin <twin-id>",
		RunE: func(c *cobra.Command, _ []string) error {
			return setTwinContainers(c, project, twin, false)
		},
	}
	cmd.Flags().StringVar(&project, "project", "", "Name of the project to stop sharing the twin into, from krk project list")
	cmd.Flags().StringVar(&twin, "twin", "", "Twin ID, from krk twin list")
	_ = cmd.MarkFlagRequired("project")
	_ = cmd.MarkFlagRequired("twin")
	return cmd
}

// setTwinContainers adds or removes one container from a twin's membership.
//
// The API replaces the whole set rather than patching it, because a closure has
// to be recomputed either way — so the current membership is read first and the
// change applied to it here.
func setTwinContainers(c *cobra.Command, project, twin string, add bool) error {
	// MarkFlagRequired only checks that --twin was given, not that it names one.
	if strings.TrimSpace(twin) == "" {
		return fmt.Errorf("--twin is empty; give the twin ID, as shown by 'krk twin list'")
	}
	projectID, err := resolveContainer("project", project, "")
	if err != nil {
		return err
	}
	current, err := twinContainerIDs(twin)
	if err != nil {
		return err
	}

	next := make([]string, 0, len(current)+1)
	for _, id := range current {
		if id != projectID {
			next = append(next, id)
		}
	}
	if add {
		next = append(next, projectID)
	}

	data, status, err := api.Post("/containers/resources", map[string]any{
		"resource_type": "twin",
		"resource_id":   twin,
		"container_ids": next,
	})
	if err != nil {
		return err
	}
	if status >= http.StatusBadRequest {
		action := "add twin " + twin + " to"
		if !add {
			action = "remove twin " + twin + " from"
		}
		return fmt.Errorf("%s project %s: %s\nRun 'krk project list' to check the project and 'krk twin list' to check the twin ID", action, project, refusal(data, status))
	}
	client.PrintOutput(data, output)
	// The body lists the twin's scopes by ID; in the pretty format a line on
	// stderr says, by the names typed, what changed. Stdout is the same in
	// every format.
	if output == "pretty" {
		// IDs are unique across kinds and a project has no parent, so its ID
		// is in the closure only when the twin was placed in it.
		switch was := slices.Contains(current, projectID); {
		case add && was:
			fmt.Fprintf(c.ErrOrStderr(), "twin %s was already shared into project %s; nothing changed\n", twin, project)
		case add:
			fmt.Fprintf(c.ErrOrStderr(), "twin %s is now shared into project %s\n", twin, project)
		case was:
			fmt.Fprintf(c.ErrOrStderr(), "twin %s is no longer shared into project %s\n", twin, project)
		default:
			fmt.Fprintf(c.ErrOrStderr(), "twin %s was not shared into project %s; nothing changed\n", twin, project)
		}
	}
	return nil
}

// twinContainerIDs reads the containers a twin was placed in.
//
// The API returns the flattened closure, so an inherited org label comes back
// alongside the team that was actually declared. Sending the closure back would
// pin the twin to an organisation it only reached through its team, and it
// would stop following that team on a move — so only labels naming a container
// the caller can address are kept, and the server recomputes the rest.
func twinContainerIDs(twin string) ([]string, error) {
	q := url.Values{"resource_type": {"twin"}, "resource_id": {twin}}
	data, status, err := api.Get("/containers/resources?" + q.Encode())
	if err != nil {
		return nil, err
	}
	if status >= http.StatusBadRequest {
		return nil, fmt.Errorf("read the projects and teams of twin %s: %s\nRun 'krk twin list' to check the twin ID", twin, refusal(data, status))
	}
	var body struct {
		Scopes []string `json:"scopes"`
	}
	if err := json.Unmarshal(data, &body); err != nil {
		return nil, fmt.Errorf("read twin containers: %w", err)
	}
	ids := make([]string, 0, len(body.Scopes))
	for _, label := range body.Scopes {
		if _, id, ok := strings.Cut(label, ":"); ok && id != "" {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

// resolveIn resolves a container by name, optionally inside a named
// organisation.
func resolveIn(kind, name, org string) (string, error) {
	// Before the organisation is looked up, so that no request is sent.
	if err := blankName(kind, name); err != nil {
		return "", err
	}
	parent := ""
	if org != "" {
		id, err := resolveContainer("org", org, "")
		if err != nil {
			return "", err
		}
		parent = id
	}
	return resolveContainer(kind, name, parent)
}

// resolveContainer turns a display name into the ID a policy carries.
//
// An ambiguous name is an error rather than a guess. Names are unique among
// siblings and nowhere else, so "the team called eng" is only a question with
// one answer once you say which organisation — and picking one silently is how
// a grant lands in the wrong tenant.
func resolveContainer(kind, name, parentID string) (string, error) {
	if err := blankName(kind, name); err != nil {
		return "", err
	}
	q := url.Values{"kind": {kind}, "name": {name}}
	if parentID != "" {
		q.Set("parent_id", parentID)
	}
	data, status, err := api.Get("/containers?" + q.Encode())
	if err != nil {
		return "", err
	}
	if status >= http.StatusBadRequest {
		return "", fmt.Errorf("look up %s %q: %s\nCheck the server's log, then run 'krk %s list' to see the names that exist", containerNoun(kind), name, refusal(data, status), kind)
	}
	var found []struct {
		ID       string `json:"id"`
		ParentID string `json:"parent_id"`
	}
	if err := json.Unmarshal(data, &found); err != nil {
		return "", fmt.Errorf("read %s list: %w", kind, err)
	}
	switch len(found) {
	case 0:
		return "", fmt.Errorf("no %s called %q\nRun 'krk %s list' to see the names that exist", containerNoun(kind), name, kind)
	case 1:
		return found[0].ID, nil
	default:
		hint := ""
		if kind == "team" {
			hint = " — name the organisation with --org"
		}
		return "", fmt.Errorf("%d %ss are called %q%s\nRun 'krk %s list' to see them", len(found), containerNoun(kind), name, hint, kind)
	}
}

// blankName refuses a name that is empty or only spaces, as a script passes
// when its variable is unset.
func blankName(kind, name string) error {
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("the %s name is empty; give the name, as shown by 'krk %s list'", containerNoun(kind), kind)
	}
	return nil
}

// containerScope turns the container flags on `krk auth bindings add` into the
// scope a binding stores, or "" when none were given.
//
// A team always needs its organisation. That is not a convenience check: two
// organisations may each have a team called "eng", so "the team called eng" has
// no single answer, and resolving it by guessing is how a grant lands in the
// wrong tenant.
func containerScope(org, team, project string) (string, error) {
	switch {
	case org == "" && team == "" && project == "":
		return "", nil
	case project != "" && (org != "" || team != ""):
		return "", fmt.Errorf("a project spans organisations, so it cannot be qualified by --org or --team; drop them and name the project alone, e.g. --project %s", shellWord(project))
	case team != "" && org == "":
		return "", fmt.Errorf("--team needs --org: two organisations may each have a team called %q; name the organisation, e.g. --team %s --org acme\nRun 'krk org list' to see the organisations that exist", team, shellWord(team))
	}

	if project != "" {
		id, err := resolveContainer("project", project, "")
		return "project:" + id, err
	}
	orgID, err := resolveContainer("org", org, "")
	if err != nil {
		return "", err
	}
	if team == "" {
		return "org:" + orgID, nil
	}
	teamID, err := resolveContainer("team", team, orgID)
	if err != nil {
		return "", err
	}
	return "team:" + teamID, nil
}
