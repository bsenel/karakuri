package command

import (
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// printFilteredList is printList for a command whose own flags are all filters.
// An empty filtered list does not mean there is nothing, so the note says that
// nothing matches and how to see the rest, instead of how to make one.
func printFilteredList(c *cobra.Command, data []byte, noun, next string) {
	var given []string
	c.LocalNonPersistentFlags().VisitAll(func(f *pflag.Flag) {
		// An empty string or a false switch filters nothing.
		if v := f.Value.String(); f.Changed && v != "" && v != "false" {
			given = append(given, "--"+f.Name)
		}
	})
	if len(given) > 0 {
		next = "Drop " + strings.Join(given, " and ") + " to see every " + strings.TrimSuffix(noun, "s") + "."
		noun += " match these filters"
	}
	printList(c, data, noun, next)
}
