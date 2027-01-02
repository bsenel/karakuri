package version

import (
	"runtime/debug"
	"testing"
)

// Phase 40 step 14d, rule 3: a set-aside subject is taken up again once the
// running server was built from a commit that holds the fix, so the build says
// which commit that is, or nothing when it cannot.
func TestRevisionOfReadsTheStampedCommit(t *testing.T) {
	for _, tc := range []struct {
		name     string
		settings []debug.BuildSetting
		want     string
	}{
		{
			name: "present among the other settings",
			settings: []debug.BuildSetting{
				{Key: "vcs", Value: "git"},
				{Key: "vcs.revision", Value: "8b0c24cbf3f69640b1044c9b87f81ec767fd9962"},
				{Key: "vcs.modified", Value: "false"},
			},
			want: "8b0c24cbf3f69640b1044c9b87f81ec767fd9962",
		},
		{name: "absent", settings: []debug.BuildSetting{{Key: "GOOS", Value: "linux"}}},
		{name: "no settings"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := revisionOf(&debug.BuildInfo{Settings: tc.settings}); got != tc.want {
				t.Errorf("revisionOf = %q, want %q", got, tc.want)
			}
		})
	}
}
