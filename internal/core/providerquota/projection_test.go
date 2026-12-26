package providerquota

import (
	"math"
	"testing"
	"time"
)

func TestProjectedShare(t *testing.T) {
	start := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	at := func(d time.Duration) *time.Time { v := start.Add(d); return &v }
	share := func(v float64) *float64 { return &v }
	const total = 100 * time.Hour
	window := func(used *float64, from, reset *time.Time, observed time.Duration) Window {
		return Window{Name: "w", UsedShare: used, StartsAt: from, ResetsAt: reset, ObservedAt: start.Add(observed)}
	}

	cases := []struct {
		name string
		w    Window
		want float64
		ok   bool
	}{
		{"burn continues", window(share(0.5), at(0), at(total), 40*time.Hour), 1.25, true},
		{"burn that lasts the window", window(share(0.2), at(0), at(total), 40*time.Hour), 0.5, true},
		{"observed at the reset", window(share(0.6), at(0), at(total), total), 0.6, true},
		{"exactly a tenth passed", window(share(0.05), at(0), at(total), 10*time.Hour), 0.5, true},
		{"less than a tenth passed", window(share(0.5), at(0), at(total), 10*time.Hour-time.Second), 0, false},
		{"nothing used", window(share(0), at(0), at(total), 50*time.Hour), 0, true},
		{"nothing used, too early", window(share(0), at(0), at(total), time.Hour), 0, false},
		{"no share", window(nil, at(0), at(total), 50*time.Hour), 0, false},
		{"no start", window(share(0.5), nil, at(total), 50*time.Hour), 0, false},
		{"no reset", window(share(0.5), at(0), nil, 50*time.Hour), 0, false},
		{"full but no start", window(share(1), nil, at(total), 50*time.Hour), 0, false},
		{"observed before the start", window(share(0.5), at(0), at(total), -time.Hour), 0, false},
		{"observed after the reset", window(share(0.5), at(0), at(total), total+time.Hour), 0, false},
		{"reset before the start", window(share(0.5), at(total), at(0), 50*time.Hour), 0, false},
		{"reset at the start", window(share(0.5), at(0), at(0), 0), 0, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := ProjectedShare(tc.w)
			if ok != tc.ok {
				t.Fatalf("ProjectedShare = %v, %v; want ok %v", got, ok, tc.ok)
			}
			if ok && math.Abs(got-tc.want) > 1e-9 {
				t.Errorf("ProjectedShare = %v, want %v", got, tc.want)
			}
		})
	}
}

// A full window projects exhaustion however early it filled. The number stays
// finite, so that it can be written to the audit log as JSON.
func TestProjectedShare_AFullWindowAlwaysProjectsExhaustion(t *testing.T) {
	start := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	reset := start.Add(100 * time.Hour)
	full := 1.0
	for _, observed := range []time.Duration{time.Second, time.Hour, 50 * time.Hour, 100 * time.Hour} {
		got, ok := ProjectedShare(Window{UsedShare: &full, StartsAt: &start, ResetsAt: &reset, ObservedAt: start.Add(observed)})
		if !ok || got < 1 || math.IsInf(got, 0) {
			t.Errorf("observed +%v: ProjectedShare = %v, %v; want a finite share of at least 1", observed, got, ok)
		}
	}
}
