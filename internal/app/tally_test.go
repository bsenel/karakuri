package app

import (
	"context"
	"reflect"
	"testing"

	"github.com/bsenel/karakuri/domains/tally"
	"github.com/bsenel/karakuri/internal/core/domain"
	"github.com/bsenel/karakuri/internal/feature/gateway"
	karakuriquota "github.com/bsenel/karakuri/internal/quota"
)

// Phase 39 step 8: the tally pack joins through its domains: entry alone. An
// enabled entry registers its tools and serves them through the gateway; a
// disabled one does neither.
func TestTheTallyEntryDecidesWhetherThePackIsRegisteredAndServed(t *testing.T) {
	for _, tc := range []struct {
		name, yaml string
		enabled    bool
		tools      []string
	}{
		{
			name:    "enabled",
			yaml:    "domains:\n  - id: tally\n    enabled: true\n",
			enabled: true,
			tools:   []string{"tally.read", "tally.set", "tally.snapshot", "tally.verify.at_least"},
		},
		{name: "disabled", yaml: "domains:\n  - id: tally\n    enabled: false\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pack := tally.New()
			manifests, active := registerConfiguredPacks(context.Background(), loadDomains(t, tc.yaml), []domain.Pack{pack}, domain.NewRegistry())
			gw := gateway.New(&rowStore{}, karakuriquota.Deps{}, &karakuriquota.Recorder{})
			if err := serveTallyPack(context.Background(), gw, active, pack); err != nil {
				t.Fatalf("serve the tally pack: %v", err)
			}

			if got := registeredIDs(manifests); !reflect.DeepEqual(got, tc.tools) {
				t.Errorf("registered tools = %v, want %v", got, tc.tools)
			}
			if got := gw.Serves(pack.ID()); got != tc.enabled {
				t.Errorf("served = %t, want %t", got, tc.enabled)
			}
		})
	}
}
