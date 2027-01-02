package storage_test

import (
	"context"
	"maps"
	"slices"
	"testing"

	"github.com/bsenel/karakuri/internal/platform/storage"
)

// EB-029: the read of what earlier passes did is narrowed in the query, to the
// listed capabilities and to successful rows, for listing and counting alike.
func TestToolEventsNarrowByCapabilityAndSuccess(t *testing.T) {
	s, _ := newStoreWithDB(t)
	seedCountRows(t, s)

	succeeded := []string{"after-to", "at-from", "at-to", "before-from", "ok-1"}
	cases := []struct {
		name string
		f    storage.ToolEventFilter
		ids  []string
	}{
		{
			name: "capabilities",
			f:    storage.ToolEventFilter{Capabilities: []string{"git.push"}},
			ids:  []string{"at-from", "before-from", "failed-1", "failed-2", "ok-1"},
		},
		{
			name: "succeeded only",
			f:    storage.ToolEventFilter{SucceededOnly: true},
			ids:  succeeded,
		},
		{
			name: "both",
			f:    storage.ToolEventFilter{Capabilities: []string{"test.run"}, SucceededOnly: true},
			ids:  []string{"after-to", "at-to"},
		},
		{
			name: "no capability listed matches nothing",
			f:    storage.ToolEventFilter{Capabilities: []string{}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			events, err := s.ListToolEvents(context.Background(), tc.f)
			if err != nil {
				t.Fatalf("list: %v", err)
			}
			var ids []string
			want := map[countGroup]int{}
			for _, e := range events {
				ids = append(ids, e.ID)
				want[countGroup{e.Capability, e.Success}]++
			}
			slices.Sort(ids)
			if !slices.Equal(ids, tc.ids) {
				t.Errorf("listed %v, want %v", ids, tc.ids)
			}

			got := countedGroups(t, s, storage.ToolEventCountFilter{ToolEventFilter: tc.f})
			if totalCount(got) != len(tc.ids) {
				t.Errorf("counted %d rows, want %d", totalCount(got), len(tc.ids))
			}
			if !maps.Equal(got, want) {
				t.Errorf("counts = %v, listed = %v", got, want)
			}
		})
	}
}
