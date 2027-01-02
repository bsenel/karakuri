package storage_test

import (
	"context"
	"testing"
	"time"

	"github.com/bsenel/karakuri/internal/core/objective"
	"github.com/bsenel/karakuri/internal/core/reconcile"
)

// EB-031: the held mark is never written over a pause, a held loop or a running
// pass, which any live lease means, this replica's own included.
func TestSetReconcileStateHeldLeavesARunningOrStoppedStream(t *testing.T) {
	s := newReconcileStore(t)
	ctx := context.Background()
	now := time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC)
	live, expired := now.Add(time.Minute), now.Add(-time.Minute)
	blockers := []reconcile.Blocker{{Kind: reconcile.BlockerDeferredQuota, Subject: "obj", Count: 1, FirstSeen: now, LastSeen: now}}

	for _, tc := range []struct {
		name  string
		state reconcile.State
		wrote bool
	}{
		{name: "paused", state: reconcile.State{Paused: true}},
		{name: "holds a loop", state: reconcile.State{ActiveLoopID: "l1"}},
		{name: "own live lease", state: reconcile.State{Holder: "me", LeaseUntil: &live}},
		{name: "another holder's live lease", state: reconcile.State{Holder: "them", LeaseUntil: &live}},
		{name: "expired lease", state: reconcile.State{Holder: "them", LeaseUntil: &expired}, wrote: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := tc.state
			st.ObjectiveID, st.Phase = objective.ObjectiveID(tc.name), reconcile.PhaseReconciling
			if err := s.SaveReconcileState(ctx, st); err != nil {
				t.Fatalf("save: %v", err)
			}
			wrote, err := s.SetReconcileStateHeld(ctx, st.ObjectiveID, now, blockers)
			if err != nil {
				t.Fatalf("set held: %v", err)
			}
			got, err := s.GetReconcileState(ctx, st.ObjectiveID)
			if err != nil {
				t.Fatalf("get: %v", err)
			}
			want, phase := 0, reconcile.PhaseReconciling
			if tc.wrote {
				want, phase = 1, reconcile.PhaseIdle
			}
			if wrote != tc.wrote || len(got.Blockers) != want || got.Phase != phase {
				t.Errorf("wrote %v, blockers %+v, phase %q; want wrote %v, %d blockers, phase %q",
					wrote, got.Blockers, got.Phase, tc.wrote, want, phase)
			}
		})
	}
}
