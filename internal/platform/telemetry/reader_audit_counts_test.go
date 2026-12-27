package telemetry

import (
	"context"
	"fmt"
	"maps"
	"testing"
	"time"

	corecheckpoint "github.com/bsenel/karakuri/internal/core/checkpoint"
	coretelemetry "github.com/bsenel/karakuri/internal/core/telemetry"
	"github.com/bsenel/karakuri/internal/platform/storage"
)

// seedAudit fixes the reader's clock and saves two twins' audit rows around
// the default window, plus one row no objective owns.
func seedAudit(t *testing.T, r *Reader, store storage.StorageAdapter) {
	t.Helper()
	now := time.Date(2026, 4, 8, 12, 0, 0, 123456000, time.UTC)
	since := now.Add(-7 * 24 * time.Hour)
	inside := now.Add(-time.Hour)
	r.now = func() time.Time { return now }

	seedTenant(t, store, "twin-a", "obj-a", 0)
	seedTenant(t, store, "twin-b", "obj-b", 0)

	n := 0
	save := func(count int, e storage.ToolEvent) {
		t.Helper()
		for i := 0; i < count; i++ {
			n++
			e.ID = fmt.Sprintf("row-%03d", n)
			if err := store.SaveToolEvent(context.Background(), e); err != nil {
				t.Fatalf("seed tool event: %v", err)
			}
		}
	}
	row := func(objID, kind string, at time.Time) storage.ToolEvent {
		return storage.ToolEvent{ObjectiveID: objID, Kind: kind, CreatedAt: at, Success: true}
	}
	execute := func(objID, capability string, success bool, at time.Time) storage.ToolEvent {
		return storage.ToolEvent{ObjectiveID: objID, Kind: storage.ToolEventExecute, Capability: capability, Success: success, CreatedAt: at}
	}

	for _, kind := range []string{storage.ToolEventEscalation, storage.ToolEventApproval, storage.ToolEventRejection} {
		save(1, row("obj-a", kind, since))
		save(1, row("obj-a", kind, now))
		save(1, row("obj-a", kind, since.Add(-time.Microsecond)))
		save(1, row("obj-a", kind, now.Add(time.Microsecond)))
		save(2, row("obj-b", kind, inside))
	}
	// A reason keeps a row out of the rejections and out of nothing else.
	escalatedReason := row("obj-a", storage.ToolEventEscalation, inside)
	escalatedReason.EscalationReason = "low_confidence"
	save(1, escalatedReason)
	terminal := row("obj-a", storage.ToolEventRejection, inside)
	terminal.EscalationReason = "rejected_at_checkpoint"
	save(3, terminal)
	// A quota question that expired is nobody's rejection.
	expired := row("obj-a", storage.ToolEventRejection, inside)
	expired.EscalationReason = corecheckpoint.ReasonQuotaUnanswered
	save(1, expired)

	// Three failures make a bottleneck; the third is stamped at the
	// snapshot's own time.
	save(2, execute("obj-a", "git.push", false, inside))
	save(1, execute("obj-a", "git.push", false, now))
	save(1, execute("obj-a", "git.push", true, inside))
	// Two inside the window and one on each side of it is not three.
	save(2, execute("obj-a", "test.run", false, inside))
	save(1, execute("obj-a", "test.run", false, since.Add(-time.Microsecond)))
	save(1, execute("obj-a", "test.run", false, now.Add(time.Microsecond)))
	save(5, execute("obj-a", "test.run", true, inside))
	// Failures with no capability named are actions and no bottleneck.
	save(3, execute("obj-a", "", false, inside))
	// One twin's two failures and the other's two add up only unscoped.
	save(2, execute("obj-a", "pr.open", false, inside))
	save(2, execute("obj-b", "pr.open", false, inside))
	save(4, execute("obj-b", "deploy.run", false, since))
	save(1, execute("obj-gone", "git.push", false, inside))
}

type auditNumbers struct {
	escalations, approvals, rejections, actions int
}

func checkAudit(t *testing.T, snap coretelemetry.Snapshot, want auditNumbers, wantFailing map[string]int) {
	t.Helper()
	got := auditNumbers{
		escalations: snap.Escalation.Escalations,
		approvals:   snap.Escalation.Approvals,
		rejections:  snap.Escalation.Rejections,
		actions:     snap.Work.Actions,
	}
	if got != want {
		t.Errorf("audit numbers = %+v, want %+v", got, want)
	}
	failing := map[string]int{}
	for _, b := range snap.Bottlenecks {
		if b.Kind == coretelemetry.BottleneckFailingCapability {
			failing[b.Detail] = b.Count
		}
	}
	if !maps.Equal(failing, wantFailing) {
		t.Errorf("failing capabilities = %v, want %v", failing, wantFailing)
	}
}

func TestSnapshotAuditCounts(t *testing.T) {
	cases := []struct {
		name    string
		twinID  string
		want    auditNumbers
		failing map[string]int
	}{
		{
			name: "scoped to a twin", twinID: "twin-a",
			want:    auditNumbers{escalations: 3, approvals: 2, rejections: 2, actions: 16},
			failing: map[string]int{"git.push": 3},
		},
		{
			name:    "unscoped",
			want:    auditNumbers{escalations: 5, approvals: 4, rejections: 4, actions: 23},
			failing: map[string]int{"git.push": 4, "pr.open": 4, "deploy.run": 4},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r, store := newReader(t)
			seedAudit(t, r, store)

			snap, err := r.Snapshot(context.Background(), coretelemetry.Query{TwinID: tc.twinID})
			if err != nil {
				t.Fatalf("snapshot: %v", err)
			}
			checkAudit(t, snap, tc.want, tc.failing)
		})
	}
}

// listRecorder counts the reads that load whole audit rows.
type listRecorder struct {
	storage.StorageAdapter
	lists int
}

func (l *listRecorder) ListToolEvents(ctx context.Context, f storage.ToolEventFilter) ([]storage.ToolEvent, error) {
	l.lists++
	return l.StorageAdapter.ListToolEvents(ctx, f)
}

// A snapshot needs numbers from the audit log, so it must not load its rows,
// payloads included, to count them.
func TestSnapshotDoesNotListToolEvents(t *testing.T) {
	r, store := newReader(t)
	seedAudit(t, r, store)
	recorder := &listRecorder{StorageAdapter: store}
	r.store = recorder

	if _, err := r.Snapshot(context.Background(), coretelemetry.Query{TwinID: "twin-a"}); err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	if recorder.lists != 0 {
		t.Errorf("snapshot called ListToolEvents %d times, want 0", recorder.lists)
	}
}
