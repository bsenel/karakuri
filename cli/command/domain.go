package command

import (
	"fmt"
	"net/http"
	"net/url"

	"github.com/bsenel/karakuri/cli/client"
	"github.com/spf13/cobra"
)

func domainCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "domain",
		Short: "Inspect registered domain packs",
		Long: `Inspect registered domain packs.

A domain pack is a plugin that teaches Karakuri one field of work, such as
software. It brings the capabilities (tools) agents may call, the environments
they act in, its agent definitions and objective templates.

  list          shows the packs this server has registered, with their IDs
  capabilities  shows the capabilities the packs provide
  test          runs the conformance suite against one pack`,
		Example: `  krk domain list
  krk domain capabilities
  krk domain test software`,
	}
	cmd.AddCommand(domainListCmd(), domainCapabilitiesCmd(), domainTestCmd())
	return cmd
}

func domainListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List registered domain packs",
		Example: `  krk domain list
  krk domain list --output json`,
		RunE: func(c *cobra.Command, _ []string) error {
			data, status, err := api.Get("/domains")
			if err != nil {
				return err
			}
			if status >= http.StatusBadRequest {
				return fmt.Errorf("list domain packs: %s", refusal(data, status))
			}
			printList(c, data, "domain packs", "")
			return nil
		},
	}
}

func domainTestCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "test <domain-id>",
		Short: "Run conformance suite against a registered domain pack",
		Long: `Run the conformance suite against a registered domain pack.

Prints one result per check (check name, passed, message): a valid pack ID,
capability schemas, environment factories, and agent and objective template
references. For a pack served through the gateway, checks of its server follow:
lifecycle signals, snapshot, timeout, secrets and isolation. A check with passed
false is a defect in the pack; a warning still passes. A result with
declared true was not tested, although its passed is true.`,
		Example: `  krk domain list            # find the domain ID
  krk domain test software`,
		Args: idArgs(1, "domain ID", "krk domain list"),
		RunE: func(_ *cobra.Command, args []string) error {
			data, status, err := api.Get("/domains/" + args[0] + "/conformance")
			if err != nil {
				return err
			}
			if status >= http.StatusBadRequest {
				return refused("test domain pack "+args[0], data, status, unknownDomainHint)
			}
			client.PrintOutput(data, output)
			return nil
		},
	}
}

// unknownDomainHint is the next step when --domain matches nothing, which is
// usually a mistyped domain ID.
const unknownDomainHint = "Check the domain ID: krk domain list shows the ones that exist"

func domainCapabilitiesCmd() *cobra.Command {
	var domain string
	cmd := &cobra.Command{
		Use:   "capabilities",
		Short: "List the capabilities domain packs provide",
		Example: `  krk domain capabilities
  krk domain capabilities --domain software`,
		RunE: func(c *cobra.Command, _ []string) error {
			if err := refuseBlank(c, "domain", "give a domain ID, as shown by 'krk domain list', or leave --domain out to list every capability"); err != nil {
				return err
			}
			path := "/domains/capabilities"
			if domain != "" {
				path += "?domain=" + url.QueryEscape(domain)
			}
			data, status, err := api.Get(path)
			if err != nil {
				return err
			}
			if status >= http.StatusBadRequest {
				return fmt.Errorf("list capabilities: %s", refusal(data, status))
			}
			if domain != "" {
				printList(c, data, fmt.Sprintf("capabilities in domain %q", domain), unknownDomainHint)
				return nil
			}
			printList(c, data, "capabilities", "")
			return nil
		},
	}
	cmd.Flags().StringVar(&domain, "domain", "", "Only show capabilities of this domain ID (see: krk domain list); default: all domains")
	return cmd
}
