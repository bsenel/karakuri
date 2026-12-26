package command

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/bsenel/karakuri/cli/client"
	"github.com/bsenel/karakuri/internal/version"
	"github.com/spf13/cobra"
)

// versionCmd prints the CLI's own version and, with a session, the server's from
// the details route. Without a session the server line names the login and the
// command still succeeds: the CLI's version is known either way.
func versionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print the CLI's version and, when logged in, the server's",
		Example: `  krk version
  krk version --api-url https://karakuri.example.com/api/v1`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "krk    %s\n", version.Version)
			fmt.Fprintf(out, "server %s\n", serverVersion())
			return nil
		},
	}
}

func serverVersion() string {
	// version skips the check before it runs, so a bad address is named here.
	if err := checkAPIScheme(apiURL); err != nil {
		return fmt.Sprintf("unknown (%v)", err)
	}
	data, status, err := api.Get("/health/details")
	if errors.Is(err, client.ErrNotLoggedIn) {
		return "unknown (not logged in; run `krk auth login`)"
	}
	if err != nil {
		return fmt.Sprintf("unknown (%v)", err)
	}
	if status != 200 {
		return fmt.Sprintf("unknown (the server answered %d to /health/details)", status)
	}
	var body struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(data, &body); err != nil || body.Version == "" {
		return "unknown (the server did not report a version)"
	}
	return body.Version
}
