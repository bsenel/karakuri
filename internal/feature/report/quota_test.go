package report

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/bsenel/karakuri/internal/core/digest"
	"github.com/bsenel/karakuri/internal/core/providerquota"
	"github.com/bsenel/karakuri/internal/core/reconcile"
	karakuriquota "github.com/bsenel/karakuri/internal/quota"
)

// fakeQuota is a providerquota.Reader that returns what it was given.
type fakeQuota struct {
	windows []providerquota.Window
	err     error
	calls   int
}

func (f *fakeQuota) Windows(context.Context) ([]providerquota.Window, error) {
	f.calls++
	return f.windows, f.err
}

// assembleWithQuota assembles a day for a twin with two standing objectives,
// reading the quota from r (nil for no reader).
func assembleWithQuota(t *testing.T, r providerquota.Reader) digest.Digest {
	t.Helper()
	_, store, clock := newService(t)
	var opts []Option
	if r != nil {
		opts = append(opts, WithQuotaReader(r))
	}
	svc := NewService(store, nil, nil, karakuriquota.Deps{}, Config{}, opts...)
	svc.now = func() time.Time { return *clock }
	seedTwin(t, store, "twin-1", "CTO twin")
	seedStanding(t, store, "twin-1", "obj-a", "stream a")
	seedStanding(t, store, "twin-1", "obj-b", "stream b")
	return assembleDay(t, svc, *clock)
}

// quotaSection is the "Provider quota" section of a plain digest, without the
// other sections: the objectives lines print percentages too.
func quotaSection(t *testing.T, plain string) string {
	t.Helper()
	_, after, ok := strings.Cut(plain, "\nProvider quota\n")
	if !ok {
		t.Fatalf("plain digest has no Provider quota section:\n%s", plain)
	}
	section, _, _ := strings.Cut(after, "\n\n")
	return section
}

// windowLine is the one line of the section that names the window.
func windowLine(t *testing.T, section, name string) string {
	t.Helper()
	var found []string
	for _, line := range strings.Split(section, "\n") {
		if strings.Contains(line, name) {
			found = append(found, line)
		}
	}
	if len(found) != 1 {
		t.Fatalf("want one line for window %s, got %d:\n%s", name, len(found), section)
	}
	return found[0]
}

// Phase 53 step 2: the share and reset of every quota window are in the digest.
func TestDigestShowsEveryQuotaWindow(t *testing.T) {
	observed := time.Date(2026, 3, 4, 11, 0, 0, 0, time.UTC)
	reset := time.Date(2026, 3, 4, 15, 30, 0, 0, time.UTC)
	used, none := 0.83, 0.0
	reader := &fakeQuota{windows: []providerquota.Window{
		{Name: "five_hour", UsedShare: &used, ResetsAt: &reset, ObservedAt: observed},
		{Name: "seven_day", UsedShare: &none, ObservedAt: observed},
	}}

	d := assembleWithQuota(t, reader)
	if d.Quota.State != providerquota.StateKnown || len(d.Quota.Windows) != 2 {
		t.Fatalf("quota = %+v, want known with both windows", d.Quota)
	}
	if reader.calls != 1 {
		t.Errorf("the quota was read %d times, want once per digest", reader.calls)
	}

	section := quotaSection(t, Plain(d))
	five := windowLine(t, section, "five_hour")
	if !strings.Contains(five, "83%") {
		t.Errorf("five_hour line = %q, want 83%%", five)
	}
	if !strings.Contains(five, reset.Format(time.RFC1123)) && !strings.Contains(five, reset.Format(time.RFC3339)) {
		t.Errorf("five_hour line = %q, want the reset time %s", five, reset.Format(time.RFC1123))
	}
	seven := windowLine(t, section, "seven_day")
	if !strings.Contains(seven, "0%") || !strings.Contains(seven, "not reported") {
		t.Errorf("seven_day line = %q, want 0%% and a reset that was not reported", seven)
	}
}

// A share the provider did not say is not a share of nothing.
func TestDigestShowsAnUnsaidShareAsNotReported(t *testing.T) {
	reset := time.Date(2026, 3, 4, 15, 30, 0, 0, time.UTC)
	d := assembleWithQuota(t, &fakeQuota{windows: []providerquota.Window{
		{Name: "five_hour", ResetsAt: &reset, ObservedAt: reset.Add(-time.Hour)},
	}})

	line := windowLine(t, quotaSection(t, Plain(d)), "five_hour")
	if !strings.Contains(line, "not reported") || strings.Contains(line, "%") {
		t.Errorf("five_hour line = %q, want the share not reported and no percentage", line)
	}
}

// Blind, not quiet (AGENTS.md rule 10): a quota that cannot be read is unknown,
// with why, and the digest is still assembled.
func TestDigestSaysWhenTheQuotaIsUnknown(t *testing.T) {
	cases := []struct {
		name      string
		reader    providerquota.Reader
		reasonHas string
	}{
		{name: "unsupported", reader: &fakeQuota{err: providerquota.ErrUnsupported}},
		{name: "failing", reader: &fakeQuota{err: errors.New("disk on fire")}, reasonHas: "disk on fire"},
		{name: "no reader"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := assembleWithQuota(t, tc.reader)
			if d.Quota.State != providerquota.StateUnknown || d.Quota.Reason == "" {
				t.Fatalf("quota = %+v, want unknown with a reason", d.Quota)
			}
			if !strings.Contains(d.Quota.Reason, tc.reasonHas) {
				t.Errorf("reason = %q, want it to hold %q", d.Quota.Reason, tc.reasonHas)
			}
			section := quotaSection(t, Plain(d))
			if !strings.Contains(section, "unknown") || !strings.Contains(section, d.Quota.Reason) {
				t.Errorf("section = %q, want unknown and the reason %q", section, d.Quota.Reason)
			}
			if strings.Contains(section, "%") {
				t.Errorf("section = %q, want no percentage", section)
			}
		})
	}
}

// A digest nobody filled the quota of has not seen it either.
func TestPlainShowsAZeroQuotaAsUnknown(t *testing.T) {
	section := quotaSection(t, Plain(digest.Digest{}))
	if !strings.Contains(section, "unknown") || strings.Contains(section, "%") {
		t.Errorf("section = %q, want unknown and no percentage", section)
	}
}

// Phase 53 step 4: a pass the quota held reads as waiting for quota, with why
// and until when, and never as a failure.
func TestDigestShowsAHeldPassAsWaitingForQuota(t *testing.T) {
	for _, reason := range []string{reconcile.DeferredQuotaReserved, reconcile.DeferredQuotaWindowFull} {
		t.Run(reason, func(t *testing.T) {
			svc, store, clock := newService(t)
			seedTwin(t, store, "twin-1", "CTO twin")
			seedStanding(t, store, "twin-1", "obj-a", "stream a")
			until := clock.Add(time.Hour)
			if err := store.SaveReconcileOutcome(context.Background(), reconcile.Outcome{
				ID: "held", ObjectiveID: "obj-a", TwinID: "twin-1",
				Deferred: reason, DeferredUntil: until,
				StartedAt: clock.Add(-time.Hour), EndedAt: clock.Add(-time.Hour),
			}); err != nil {
				t.Fatalf("save outcome: %v", err)
			}

			got := assembleDay(t, svc, *clock).Objectives[0]
			if got.Failures != 0 || len(got.Endings) != 0 {
				t.Errorf("failures %d, endings %v; want neither", got.Failures, got.Endings)
			}
			if len(got.Blocks) != 1 || got.Blocks[0].Kind != digest.BlockQuota ||
				got.Blocks[0].Reason != reason || !got.Blocks[0].Until.Equal(until) {
				t.Errorf("blocks = %+v, want one waiting for quota, %s until %v", got.Blocks, reason, until)
			}
		})
	}
}

// The quota is context: on its own it is no reason to send a digest.
func TestAKnownQuotaAloneLeavesTheDigestEmpty(t *testing.T) {
	used := 0.99
	d := digest.Digest{Quota: providerquota.Status{
		State:   providerquota.StateKnown,
		Windows: []providerquota.Window{{Name: "five_hour", UsedShare: &used}},
	}}
	if !d.Empty() {
		t.Error("Empty() = false for a digest holding only a quota")
	}
}
