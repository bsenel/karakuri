package command

import (
	"strings"

	"github.com/spf13/cobra"
)

// givenBlank reports whether the flag was given with nothing in it, which is
// what a script passes when its variable is unset. Reading that as "left out"
// does something wider than was asked.
func givenBlank(c *cobra.Command, flag string) bool {
	f := c.Flags().Lookup(flag)
	return f != nil && f.Changed && strings.TrimSpace(f.Value.String()) == ""
}
