package command

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/bsenel/karakuri/cli/client"
	"github.com/spf13/cobra"
)

// printContent prints an artifact's bytes. Pretty-printing text that is not
// JSON came out as "null", so in the pretty format it is written as stored.
func printContent(c *cobra.Command, data []byte) error {
	if output == "json" || output == "quiet" || json.Valid(data) {
		client.PrintOutput(data, output)
		return nil
	}
	_, err := c.OutOrStdout().Write(data)
	return err
}

// printDiff prints the text of a diff response, which pretty-printed as JSON is
// one line of escaped newlines. Scripts asking for json get the body as it came.
func printDiff(c *cobra.Command, data []byte) error {
	var body struct {
		Diff *string `json:"diff"`
	}
	if output == "json" || output == "quiet" || json.Unmarshal(data, &body) != nil || body.Diff == nil {
		client.PrintOutput(data, output)
		return nil
	}
	diff := *body.Diff
	if diff == "" {
		fmt.Fprintln(c.ErrOrStderr(), "The two artifacts do not differ.")
		return nil
	}
	if !strings.HasSuffix(diff, "\n") {
		diff += "\n"
	}
	_, err := io.WriteString(c.OutOrStdout(), diff)
	return err
}
