package command

import (
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

// idArgs takes exactly n ID arguments and refuses one that is empty or only
// spaces, as a script passes when its variable is unset: the request would go
// to another path. what names the ID and listCmd is the command that shows the
// IDs there are.
func idArgs(n int, what, listCmd string) cobra.PositionalArgs {
	return func(c *cobra.Command, args []string) error {
		if err := cobra.ExactArgs(n)(c, args); err != nil {
			return err
		}
		for _, arg := range args {
			if strings.TrimSpace(arg) == "" {
				return fmt.Errorf("the %s is empty; give the %s, as shown by '%s'", what, what, listCmd)
			}
		}
		return nil
	}
}

// refuseNegative refuses a negative flag value that would otherwise be left
// out of the request, so the command does not succeed without it. accepted
// says what to give instead.
func refuseNegative[T int | float64 | time.Duration](flag string, value T, accepted string) error {
	if value < 0 {
		return fmt.Errorf("%s %v is negative; %s", flag, value, accepted)
	}
	return nil
}
