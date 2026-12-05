package command

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/spf13/cobra"
)

// webCmd runs the React dev server in web/ (npm run dev). Convenience wrapper
// so `krk web` is symmetrical with the server-side `make run-server`.
//
// Requires Node 20.19+, 22.12+ or 24+ (web/package.json engines) and the web/ workspace's node_modules to be present
// (`npm install` once before first use). The dev server proxies /api → the
// Karakuri API on :8080 (configured in web/vite.config.ts).
func webCmd() *cobra.Command {
	var install bool
	cmd := &cobra.Command{
		Use:   "web",
		Short: "Launch the React dev server (web/) — proxies to :8080",
		Long: `Runs 'npm run dev' in web/, so it must be started from the Karakuri repo
root and needs Node 20.19+, 22.12+ or 24+. The dev server proxies /api to the Karakuri API on
:8080, so start the server first.

Pass --install the first time, or after web/package.json changes, to run
'npm install' before starting.`,
		Example: `  krk web --install
  krk web`,
		RunE: func(_ *cobra.Command, _ []string) error {
			if install {
				if err := run("npm", "install"); err != nil {
					return err
				}
			}
			return run("npm", "run", "dev")
		},
	}
	cmd.Flags().BoolVar(&install, "install", false, "Run 'npm install' in web/ before starting the dev server")
	return cmd
}

func run(name string, args ...string) error {
	cmd := exec.Command(name, args...) // #nosec G204 -- name and args are the fixed npm commands of krk web
	cmd.Dir = "web"
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = os.Stdin
	if _, err := os.Stat("web/package.json"); err != nil {
		return fmt.Errorf("web/package.json not found in the current directory; krk web runs from the Karakuri repo root, e.g. cd ~/src/karakuri && krk web --install")
	}
	err := cmd.Run()
	if errors.Is(err, exec.ErrNotFound) {
		return fmt.Errorf("%w\nInstall Node 20.19+, 22.12+ or 24+, which provides %s, then run krk web --install", err, name)
	}
	if err != nil {
		return fmt.Errorf("%s %s: %w\nSee the npm output above; if dependencies are missing, run krk web --install", name, strings.Join(args, " "), err)
	}
	return nil
}
