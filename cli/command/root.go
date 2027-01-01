package command

import (
	"fmt"
	"net/url"
	"os"
	"strings"

	"github.com/bsenel/karakuri/cli/client"
	"github.com/spf13/cobra"
)

var (
	apiURL string
	output string
	api    *client.Client
)

func Execute() {
	if err := NewRoot().Execute(); err != nil {
		os.Exit(1)
	}
}

func NewRoot() *cobra.Command {
	root := &cobra.Command{
		Use:   "krk",
		Short: "Karakuri CLI — autonomous agent platform",
		Example: `  # See what exists, then look inside one objective
  krk twin list
  krk objective list
  krk objective get obj_123

  # Reach a server on another host, and print JSON for a script
  krk twin list --api-url https://karakuri.example.com/api/v1 --output json`,
		// A rejected API call is not a usage mistake. Dumping the flag list
		// after "forbidden: no policy grants twin:bind" buries the one line
		// that explains what happened.
		SilenceUsage: true,
		PersistentPreRunE: func(c *cobra.Command, _ []string) error {
			// An unknown format used to fall through to pretty, so a typo
			// such as "--output jsno" fed indented JSON to a script.
			switch output {
			case "json", "pretty", "quiet":
			default:
				return fmt.Errorf("invalid --output %q: use json, pretty or quiet, e.g. `krk twin list --output json` to feed a script, or drop --output for the readable default", output)
			}
			if err := validateAPIURL(c, apiURL); err != nil {
				return err
			}
			api = client.New(apiURL)
			return nil
		},
	}
	root.PersistentFlags().StringVar(&apiURL, "api-url", "http://localhost:8080/api/v1", "Base URL of the Karakuri server API, ending in /api/v1; change it to reach a server on another host or port")
	root.PersistentFlags().StringVar(&output, "output", "pretty", "Output format: pretty (readable), json (for scripts) or quiet (no hints or confirmation lines)")

	root.AddCommand(
		twinCmd(),
		objectiveCmd(),
		reportCmd(),
		loopCmd(),
		stopAllCmd(),
		checkpointCmd(),
		memoryCmd(),
		artifactCmd(),
		domainCmd(),
		verifierCmd(),
		researchCmd(),
		autoCmd(),
		migrateCmd(),
		webCmd(),
		auditCmd(),
		authCmd(),
		quotaCmd(),
		orgCmd(),
		teamCmd(),
		projectCmd(),
		costCmd(),
		evalCmd(),
		versionCmd(),
	)
	explainArgs(root)
	return root
}

// helpOnlyGroup is the annotation explainArgs puts on a command group that has
// nothing of its own to run.
const helpOnlyGroup = "krk/help-only-group"

// validateAPIURL applies checkAPIScheme before a command runs. Commands that call
// no server are let through. So is version, which does call one: it still prints
// the CLI's own version, and its server line names the bad address.
func validateAPIURL(c *cobra.Command, address string) error {
	top := c
	for top.HasParent() && top.Parent().HasParent() {
		top = top.Parent()
	}
	switch top.Name() {
	case "version", "web", "migrate", "help", "completion", cobra.ShellCompRequestCmd:
		return nil
	}
	// Such a group only prints help or names an unknown subcommand. A group
	// with its own work, such as audit, is checked.
	if c.Annotations[helpOnlyGroup] != "" {
		return nil
	}
	return checkAPIScheme(address)
}

// checkAPIScheme refuses an address that has no http:// or https://. Left to the
// request it read as "not logged in", since no session is cached under such an
// address, or from a login as a server that is not running. An empty one is
// the client's default.
func checkAPIScheme(address string) error {
	if address == "" {
		return nil
	}
	if u, err := url.Parse(address); err == nil && (u.Scheme == "http" || u.Scheme == "https") {
		return nil
	}
	return fmt.Errorf("invalid --api-url %q: it needs http:// or https:// in front, e.g. http://localhost:8080/api/v1", address)
}

// explainArgs makes a wrong argument count say what was expected. Cobra's own
// "accepts 1 arg(s), received 0" names the problem but not the argument, and
// SilenceUsage keeps the usage line from following it.
//
// A missing required flag gets the same two lines. Cobra checks those after the
// arguments and reports only `required flag(s) "reason" not set`, which names
// the flag but not what it takes or where the examples are.
//
// A command group with no Args of its own keeps it nil: cobra runs its
// `unknown command "bogus" for "krk"` check only while Args is nil. That check
// covers the root alone: `krk objective show` used to print the objective help
// and exit 0, so a nested group gets a Run that rejects what it does not know.
func explainArgs(cmd *cobra.Command) {
	for _, sub := range cmd.Commands() {
		explainArgs(sub)
	}
	validate := cmd.Args
	if validate == nil && cmd.HasSubCommands() {
		if cmd.HasParent() && !cmd.Runnable() {
			cmd.RunE = unknownSubcommand
			if cmd.Annotations == nil {
				cmd.Annotations = map[string]string{}
			}
			cmd.Annotations[helpOnlyGroup] = "true"
		}
		return
	}
	// A leaf command with no Args of its own takes none. Cobra accepts and
	// ignores extra ones, so `krk objective list active` listed every
	// objective as if the filter had applied.
	if validate == nil {
		validate = noArguments
	}
	cmd.Args = func(c *cobra.Command, args []string) error {
		if err := validate(c, args); err != nil {
			return fmt.Errorf("%w\nUsage: %s\nRun '%s --help' for details", err, c.UseLine(), c.CommandPath())
		}
		if err := c.ValidateRequiredFlags(); err != nil {
			return fmt.Errorf("%w\nUsage: %s\nRun '%s --help' for the flags and examples", err, c.UseLine(), c.CommandPath())
		}
		return nil
	}
}

// noArguments names the first argument a command has no use for.
func noArguments(c *cobra.Command, args []string) error {
	if len(args) == 0 {
		return nil
	}
	return fmt.Errorf("unexpected argument %q: %s takes no arguments", args[0], c.CommandPath())
}

// unknownSubcommand runs a command group: with no argument it shows the help,
// as before; with one it names the subcommand that does not exist and the ones
// that do.
func unknownSubcommand(c *cobra.Command, args []string) error {
	if len(args) == 0 {
		return c.Help()
	}
	var names []string
	for _, sub := range c.Commands() {
		if sub.IsAvailableCommand() {
			names = append(names, sub.Name())
		}
	}
	msg := fmt.Sprintf("unknown command %q for %q", args[0], c.CommandPath())
	// Cobra sets the distance only on the root it suggests for; 2 is its default.
	if c.SuggestionsMinimumDistance <= 0 {
		c.SuggestionsMinimumDistance = 2
	}
	if suggestions := c.SuggestionsFor(args[0]); len(suggestions) > 0 {
		msg += fmt.Sprintf("\nDid you mean %s?", strings.Join(suggestions, " or "))
	}
	return fmt.Errorf("%s\nAvailable commands: %s\nRun '%s --help' for details", msg, strings.Join(names, ", "), c.CommandPath())
}
