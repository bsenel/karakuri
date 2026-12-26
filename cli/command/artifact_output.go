package command

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/bsenel/karakuri/cli/client"
	"github.com/spf13/cobra"
)

// printContent prints an artifact's bytes. Pretty-printing text that is not
// JSON came out as "null", so in the pretty format it is written as stored, with
// control characters escaped on a terminal.
func printContent(c *cobra.Command, data []byte) error {
	if output == "json" || output == "quiet" {
		client.PrintOutput(data, output)
		return nil
	}
	if json.Valid(data) {
		return printPretty(c, data)
	}
	return writeText(c.OutOrStdout(), data)
}

// printPretty is the pretty format of a JSON body. The encoder leaves DEL and
// the C1 characters raw, so on a terminal its output is escaped too.
func printPretty(c *cobra.Command, data []byte) error {
	w := c.OutOrStdout()
	if !isTerminal(w) {
		client.PrintOutput(data, output)
		return nil
	}
	var pretty bytes.Buffer
	client.WritePretty(&pretty, data)
	return writeText(w, pretty.Bytes())
}

func writeText(w io.Writer, data []byte) error {
	if isTerminal(w) {
		_, err := io.WriteString(w, escapeControls(data))
		return err
	}
	_, err := w.Write(data)
	return err
}

// printDiff prints the text of a diff response, which pretty-printed as JSON is
// one line of escaped newlines. Scripts asking for json get the body as it came.
func printDiff(c *cobra.Command, data []byte) error {
	var body struct {
		Diff *string `json:"diff"`
	}
	if output == "json" || output == "quiet" {
		client.PrintOutput(data, output)
		return nil
	}
	if json.Unmarshal(data, &body) != nil || body.Diff == nil {
		return printPretty(c, data)
	}
	diff := *body.Diff
	if diff == "" {
		fmt.Fprintln(c.ErrOrStderr(), "The two artifacts do not differ.")
		return nil
	}
	if !strings.HasSuffix(diff, "\n") {
		diff += "\n"
	}
	return writeText(c.OutOrStdout(), []byte(diff))
}
