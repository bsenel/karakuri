package command

import (
	"strings"
	"testing"
)

// The flags bindings add refuses to run without say so, and where to look.
func TestBindingsAddFlagsSayRequired(t *testing.T) {
	cmd, _, err := NewRoot().Find([]string{"auth", "bindings", "add"})
	if err != nil {
		t.Fatal(err)
	}
	for name, list := range map[string]string{"principal": "krk auth users list", "role": "krk auth roles list"} {
		usage := cmd.Flags().Lookup(name).Usage
		if !strings.Contains(usage, "(required)") || !strings.Contains(usage, list) {
			t.Errorf("--%s usage %q does not say it is required and name %q", name, usage, list)
		}
	}
}
