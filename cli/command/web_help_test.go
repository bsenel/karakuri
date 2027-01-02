package command

import (
	"strings"
	"testing"
)

// The web help fits an 80-column terminal.
func TestWebHelpFitsATerminal(t *testing.T) {
	for _, line := range strings.Split(webCmd().Long, "\n") {
		if len([]rune(line)) > 80 {
			t.Errorf("help line is over 80 columns: %q", line)
		}
	}
}
