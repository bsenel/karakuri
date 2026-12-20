package providerquota_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/bsenel/karakuri/internal/core/providerquota"
)

// A window's unsaid share and reset are absent from its JSON, and a used share
// of 0 is present: the two must never read the same.
func TestWindowJSON(t *testing.T) {
	observed := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	zero := 0.0
	reset := observed.Add(time.Hour)
	cases := []struct {
		name   string
		window providerquota.Window
		want   string
	}{
		{"nothing said", providerquota.Window{Name: "w", ObservedAt: observed},
			`{"name":"w","observed_at":"2026-12-20T10:00:00Z"}`},
		{"all said", providerquota.Window{Name: "w", UsedShare: &zero, ResetsAt: &reset, ObservedAt: observed},
			`{"name":"w","used_share":0,"resets_at":"2026-12-20T11:00:00Z","observed_at":"2026-12-20T10:00:00Z"}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := json.Marshal(tc.window)
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}
			if string(got) != tc.want {
				t.Errorf("JSON = %s, want %s", got, tc.want)
			}
		})
	}
}
