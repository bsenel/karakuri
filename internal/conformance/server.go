package conformance

import (
	"context"
	"time"

	"github.com/bsenel/karakuri/internal/core/capability"
	"github.com/bsenel/karakuri/internal/core/domain"
)

// The checks of the outside-in suite (ADR 028 section c, Phase 39 step 7), one
// Result each, so the report says of every promise whether it was tested.
const (
	CheckLifecycleRepeat = "lifecycle_repeat"
	CheckSnapshotStable  = "snapshot_stable"
	CheckSnapshotBlind   = "snapshot_blind"
	CheckCallTimeout     = "call_timeout"
)

// ServerProbe is the least a client must be told to check a pack it cannot look
// inside. ListTools names the tools but not which one reads the snapshot value,
// under which identifiers the pack cannot look, or which call runs long, and the
// suite cannot arrange any of the three through the call contract. A check
// whose field is left empty is not run and is reported as Declared.
type ServerProbe struct {
	// Call holds the identifiers the suite calls the pack with.
	Call domain.CallContract
	// SnapshotTool is the tool the pack's manifest names for drift.
	SnapshotTool capability.CapabilityID
	// Blind is a contract under which the pack cannot look, for example a twin
	// with nothing bound.
	Blind *domain.CallContract
	// SlowTool and SlowParams make a call that cannot finish within Timeout.
	SlowTool   capability.CapabilityID
	SlowParams map[string]any
	// Timeout is the deadline the slow call is given.
	Timeout time.Duration
}

// RunServer checks a pack's server through ListTools and CallTool alone, as a
// client would. Not implemented yet: it returns no result.
func RunServer(context.Context, domain.PackServer, ServerProbe) []Result {
	return nil
}
