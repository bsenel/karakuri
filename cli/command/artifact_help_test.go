package command

import (
	"strings"
	"testing"
)

// "Manage artifacts" did not say what an artifact is or where its SHA comes
// from, and --agent did not say where an agent_id is seen.
func TestArtifactHelpSaysWhatAnArtifactIsAndWhereItsIDsComeFrom(t *testing.T) {
	cmd := artifactCmd()
	for _, want := range []string{"An artifact is", "SHA-256", "agent"} {
		if !strings.Contains(cmd.Long, want) {
			t.Errorf("artifact Long does not contain %q", want)
		}
	}
	if !strings.Contains(artifactGetCmd().Long, "krk artifact list") {
		t.Errorf("artifact get Long does not say where the SHA is printed")
	}
	usage := artifactListCmd().Flags().Lookup("agent").Usage
	if !strings.Contains(usage, "krk artifact list") {
		t.Errorf("--agent usage %q does not say where an agent_id is seen", usage)
	}
}
