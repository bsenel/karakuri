package command

import (
	"net/http"
	"strings"
	"testing"
)

// --set replaces the whole map on the server, so the help says so and a
// successful write is confirmed on stderr without touching stdout.
func TestTwinBindingsSetSaysItReplacesEveryBinding(t *testing.T) {
	help, _, err := runKrkSplit("twin", "bindings", "--help")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"replace every binding the twin has", "replace all the twin has"} {
		if !strings.Contains(help, want) {
			t.Errorf("help does not say %q:\n%s", want, help)
		}
	}

	_, apiURL := startCreateServer(t, http.StatusOK, `{"id":"t_1"}`)
	for format, want := range map[string]string{
		"pretty": "bindings of twin t_1 replaced with the pairs given\n",
		"json":   "",
		"quiet":  "",
	} {
		_, stderr, err := runKrkSplit("--api-url", apiURL, "--output", format,
			"twin", "bindings", "t_1", "--set", "email=acme_outlook")
		if err != nil {
			t.Fatalf("--output %s: %v", format, err)
		}
		if stderr != want {
			t.Errorf("--output %s: stderr = %q, want %q", format, stderr, want)
		}
	}
}
