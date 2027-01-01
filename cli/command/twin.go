package command

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/bsenel/karakuri/cli/client"
	"github.com/spf13/cobra"
)

func twinCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "twin",
		Short: "Manage digital twins",
		Long: "Manage digital twins: the person, team or organization that objectives,\n" +
			"checkpoints and reports belong to. Start here: create a twin, then pass\n" +
			"its ID to krk objective create --twin.",
		Example: `  krk twin create --name "Platform team"
  krk twin list
  krk twin get t_7f2a
  krk twin bindings t_7f2a`,
	}
	cmd.AddCommand(twinCreateCmd(), twinGetCmd(), twinListCmd(), twinBindingsCmd())
	return cmd
}

// twinBindingsCmd: krk twin bindings <id> --set slot=instance --set …
// Replaces the twin's adapter bindings outright with the supplied set.
// Bare invocation with no --set flags prints the current bindings.
func twinBindingsCmd() *cobra.Command {
	var set []string
	cmd := &cobra.Command{
		Use:   "bindings <twin-id>",
		Short: "Get or set a twin's adapter bindings (slot=instance pairs)",
		Long: `Get or set a twin's adapter bindings (slot=instance pairs).

Without --set, prints the twin with its current bindings. With --set, the
given slot=instance pairs replace every binding the twin has: a slot left out
loses its binding, so list all the slots to keep. <twin-id> is an ID shown by
'krk twin list'.`,
		Example: `  krk twin bindings t_7f2a
  krk twin bindings t_7f2a --set versioncontrol=acme_github --set email=acme_outlook`,
		Args: idArgs(1, "twin ID", "krk twin list"),
		RunE: func(c *cobra.Command, args []string) error {
			if len(set) == 0 {
				data, status, err := api.Get("/twins/" + args[0])
				if err != nil {
					return err
				}
				if status >= http.StatusBadRequest {
					return fmt.Errorf("get bindings of twin %s: %s", args[0], refusal(data, status))
				}
				client.PrintOutput(data, output)
				return nil
			}
			bindings := map[string]string{}
			for _, pair := range set {
				k, v, ok := strings.Cut(pair, "=")
				if !ok || k == "" || strings.TrimSpace(v) == "" {
					return fmt.Errorf("invalid --set %q: expected slot=instance, e.g. --set versioncontrol=acme_github\nRun 'krk twin bindings %s' without --set to see the current bindings", pair, args[0])
				}
				if _, twice := bindings[k]; twice {
					return fmt.Errorf("invalid --set: slot %q is given twice; give it once, with the instance to keep", k)
				}
				bindings[k] = v
			}
			data, status, err := api.Put("/twins/"+args[0]+"/bindings",
				map[string]any{"adapter_bindings": bindings})
			if err != nil {
				return err
			}
			if err := refused("set bindings on twin "+args[0], data, status, "`krk twin bindings "+args[0]+"` shows the slots the twin has now"); err != nil {
				return err
			}
			client.PrintOutput(data, output)
			saySucceeded(c, status, "bindings of twin %s replaced with the pairs given", args[0])
			return nil
		},
	}
	cmd.Flags().StringSliceVar(&set, "set", nil, "Bindings that replace all the twin has (list every slot to keep), e.g. --set versioncontrol=acme_github --set email=acme_outlook")
	return cmd
}

func twinCreateCmd() *cobra.Command {
	var name, kind, domain string
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create a digital twin",
		Long: "Create a digital twin and print it with its ID. Pass that ID to\n" +
			"krk objective create --twin to give the twin something to achieve.",
		Example: `  krk twin create --name "Platform team"
  krk twin create --name "Ada" --kind person`,
		RunE: func(c *cobra.Command, _ []string) error {
			if strings.TrimSpace(name) == "" {
				return fmt.Errorf(`--name is empty; give the twin a name, e.g. --name "Platform team"`)
			}
			switch kind {
			case "person", "team", "organization":
			default:
				return fmt.Errorf("invalid --kind %q: use person, team or organization, e.g. `krk twin create --name \"Ada\" --kind person`", kind)
			}
			data, status, err := api.Post("/twins", map[string]string{
				"name": name, "kind": kind, "domain": domain,
			})
			if err != nil {
				return err
			}
			if err := refused("create twin", data, status, "`krk domain list` shows the domains a twin can work in"); err != nil {
				return err
			}
			client.PrintOutput(data, output)
			if r := created(data); r.ID != "" {
				// objective create defaults to software, so name any other domain.
				inDomain := ""
				if r.Domain != "" && r.Domain != "software" {
					inDomain = " --domain " + r.Domain
				}
				saySucceeded(c, status, "twin %s created; give it an objective with: krk objective create --twin %s%s --title \"<what to achieve>\"", r.ID, r.ID, inDomain)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "Twin name shown in lists and reports, e.g. \"Platform team\" (required)")
	cmd.Flags().StringVar(&kind, "kind", "team", "Twin kind: person|team|organization")
	cmd.Flags().StringVar(&domain, "domain", "software", "Domain pack the twin works in (see: krk domain list)")
	_ = cmd.MarkFlagRequired("name")
	return cmd
}

func twinGetCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "get <id>",
		Short:   "Get a twin by ID",
		Long:    "Get a twin by ID. krk twin list shows each twin's ID, and krk twin create\nprints the ID of the one it creates.",
		Example: `  krk twin get t_7f2a`,
		Args:    idArgs(1, "twin ID", "krk twin list"),
		RunE: func(_ *cobra.Command, args []string) error {
			data, status, err := api.Get("/twins/" + args[0])
			if err != nil {
				return err
			}
			if status >= http.StatusBadRequest {
				return fmt.Errorf("get twin %s: %s", args[0], refusal(data, status))
			}
			client.PrintOutput(data, output)
			return nil
		},
	}
}

func twinListCmd() *cobra.Command {
	var kind, domain string
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List digital twins",
		Example: `  krk twin list
  krk twin list --kind person
  krk twin list --domain software`,
		RunE: func(c *cobra.Command, _ []string) error {
			if err := refuseBlank(c, "domain", "give a domain ID, as shown by 'krk domain list', or leave --domain out to list every twin"); err != nil {
				return err
			}
			switch kind {
			case "", "person", "team", "organization":
			default:
				return fmt.Errorf("invalid --kind %q: use person, team or organization, or drop --kind to see every twin", kind)
			}
			path := "/twins"
			sep := "?"
			if kind != "" {
				path += sep + "kind=" + url.QueryEscape(kind)
				sep = "&"
			}
			if domain != "" {
				path += sep + "domain=" + url.QueryEscape(domain)
			}
			data, status, err := api.Get(path)
			if err != nil {
				return err
			}
			if status >= http.StatusBadRequest {
				return fmt.Errorf("list twins: %s", refusal(data, status))
			}
			printFilteredList(c, data, "twins", createWith("krk twin create"))
			return nil
		},
	}
	cmd.Flags().StringVar(&kind, "kind", "", "Show only twins of this kind: person|team|organization (default: every kind)")
	cmd.Flags().StringVar(&domain, "domain", "", "Show only twins working in this domain pack (see: krk domain list) (default: every domain)")
	return cmd
}
