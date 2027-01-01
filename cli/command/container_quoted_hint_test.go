package command

import (
	"net/http"
	"strings"
	"testing"
)

// A command printed in a hint can be pasted when the name has a space.
func TestContainerHintsQuoteNames(t *testing.T) {
	apiURL := startContainerServer(t, http.StatusConflict, `{"error":"no"}`)
	for hint, args := range map[string][]string{
		"krk team list --org 'Acme Corp'":              {"org", "delete", "Acme Corp"},
		"krk team list --org 'Globex Inc'":             {"team", "move", "eng", "--to-org", "Globex Inc"},
		"krk team create --name 'Platform Team' --org": {"team", "create", "--name", "Platform Team"},
	} {
		assertContainerRefused(t, apiURL, args, hint)
	}
	for hint, scope := range map[string][3]string{
		"--project 'Big Launch'":            {"acme", "", "Big Launch"},
		"--team 'Platform Team' --org acme": {"", "Platform Team", ""},
	} {
		if _, err := containerScope(scope[0], scope[1], scope[2]); err == nil || !strings.Contains(err.Error(), hint) {
			t.Errorf("containerScope(%q): err = %v, want %q", scope, err, hint)
		}
	}
}
