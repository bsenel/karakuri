package cliagent

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bsenel/karakuri/internal/core/providerquota"
)

// The shape of the rate_limit_event line below is taken from the documentation
// (the Phase 53 step 1 finding in docs/roadmap.md): resetsAt and utilization
// from the TypeScript SDK reference, rate_limit_type from the Python one. No
// real line has been seen on this deployment, so the key that names the window
// is not known, and both rateLimitType and rate_limit_type are accepted.

// rateLimitLine is one stream line holding info as its rate_limit_info.
func rateLimitLine(info string) string {
	return `{"type":"rate_limit_event","rate_limit_info":{` + info + `}}`
}

// windowLine reports a window with both a used share and a reset.
func windowLine(name string, share float64, reset time.Time) string {
	return rateLimitLine(fmt.Sprintf(`"status":"allowed","resetsAt":%d,"utilization":%v,"rateLimitType":%q`,
		reset.Unix(), share, name))
}

// quotaClock is the adapter's clock, moved by the test between calls.
type quotaClock struct{ at time.Time }

func (q *quotaClock) now() time.Time { return q.at }

func clockedClaude() (*ClaudeCode, *quotaClock) {
	clock := &quotaClock{at: atRecordedRefusal()}
	c := NewClaudeCode("claude")
	c.now = clock.now
	return c, clock
}

// runLines runs the adapter against a CLI that prints lines and succeeds.
func runLines(t *testing.T, c *ClaudeCode, lines ...string) DelegateOutput {
	t.Helper()
	c.bin = newPrintingStubCLI(t, strings.Join(lines, "\n"), 0)
	out, err := c.Delegate(context.Background(), DelegateInput{Prompt: "p", WorktreePath: t.TempDir()})
	if err != nil {
		t.Fatalf("delegate: %v", err)
	}
	return out
}

func windowsOf(t *testing.T, c *ClaudeCode) []providerquota.Window {
	t.Helper()
	got, err := c.Windows(context.Background())
	if err != nil {
		t.Fatalf("Windows: %v", err)
	}
	return got
}

func onlyWindow(t *testing.T, c *ClaudeCode) providerquota.Window {
	t.Helper()
	got := windowsOf(t, c)
	if len(got) != 1 {
		t.Fatalf("windows = %s, want one", describeWindows(got))
	}
	return got[0]
}

func wantNoWindows(t *testing.T, c *ClaudeCode) {
	t.Helper()
	got, err := c.Windows(context.Background())
	if !errors.Is(err, providerquota.ErrUnsupported) {
		t.Errorf("Windows error = %v, want ErrUnsupported", err)
	}
	if len(got) != 0 {
		t.Errorf("windows = %s, want none", describeWindows(got))
	}
}

func describeWindows(windows []providerquota.Window) string {
	parts := make([]string, 0, len(windows))
	for _, w := range windows {
		share, reset := "unsaid", "unsaid"
		if w.UsedShare != nil {
			share = fmt.Sprint(*w.UsedShare)
		}
		if w.ResetsAt != nil {
			reset = w.ResetsAt.UTC().Format(time.RFC3339)
		}
		parts = append(parts, fmt.Sprintf("{%s share %s reset %s}", w.Name, share, reset))
	}
	return "[" + strings.Join(parts, " ") + "]"
}

func wantShare(t *testing.T, w providerquota.Window, want float64) {
	t.Helper()
	if w.UsedShare == nil {
		t.Errorf("%s: UsedShare is nil, want %v", w.Name, want)
	} else if *w.UsedShare != want {
		t.Errorf("%s: UsedShare = %v, want %v", w.Name, *w.UsedShare, want)
	}
}

func wantReset(t *testing.T, w providerquota.Window, want time.Time) {
	t.Helper()
	if w.ResetsAt == nil {
		t.Errorf("%s: ResetsAt is nil, want %v", w.Name, want)
	} else if !w.ResetsAt.Equal(want) {
		t.Errorf("%s: ResetsAt = %v, want %v", w.Name, w.ResetsAt, want)
	}
}

// A reader that has seen nothing says so; it never answers with 0%.
func TestClaudeCode_WindowsAreUnsupportedUntilAnEventIsSeen(t *testing.T) {
	c, _ := clockedClaude()
	wantNoWindows(t, c)

	runLines(t, c,
		`{"type":"assistant","message":{"content":[{"type":"text","text":"done"}]}}`,
		`{"type":"result","subtype":"success","result":"done"}`)

	wantNoWindows(t, c)
}

func TestClaudeCode_WindowsComeFromTheRateLimitEvent(t *testing.T) {
	c, clock := clockedClaude()
	shortReset := clock.at.Add(3 * time.Hour)
	longReset := clock.at.Add(72 * time.Hour)

	runLines(t, c, windowLine("five_hour", 0.83, shortReset))

	w := onlyWindow(t, c)
	if w.Name != "five_hour" {
		t.Errorf("Name = %q, want five_hour", w.Name)
	}
	wantShare(t, w, 0.83)
	wantReset(t, w, shortReset)
	if !w.ObservedAt.Equal(clock.at) {
		t.Errorf("ObservedAt = %v, want %v", w.ObservedAt, clock.at)
	}

	runLines(t, c, windowLine("seven_day", 0.59, longReset))

	got := windowsOf(t, c)
	if len(got) != 2 || got[0].Name != "five_hour" || got[1].Name != "seven_day" {
		t.Fatalf("windows = %s, want five_hour then seven_day", describeWindows(got))
	}
	wantShare(t, got[1], 0.59)
	wantReset(t, got[1], longReset)
}

// The order is by name, not the order the events arrived in. It is asked for
// repeatedly, so that an order taken from a map does not pass by luck.
func TestClaudeCode_WindowsAreOrderedByName(t *testing.T) {
	c, clock := clockedClaude()
	reset := clock.at.Add(time.Hour)

	runLines(t, c,
		windowLine("seven_day_sonnet", 0.3, reset),
		windowLine("seven_day", 0.2, reset),
		windowLine("five_hour", 0.1, reset))

	for range 20 {
		var names []string
		for _, w := range windowsOf(t, c) {
			names = append(names, w.Name)
		}
		if got, want := strings.Join(names, " "), "five_hour seven_day seven_day_sonnet"; got != want {
			t.Fatalf("names = %q, want %q", got, want)
		}
	}
}

func TestClaudeCode_WindowTypeKeyIsAcceptedInBothSpellings(t *testing.T) {
	for _, key := range []string{"rateLimitType", "rate_limit_type"} {
		t.Run(key, func(t *testing.T) {
			c, clock := clockedClaude()

			runLines(t, c, rateLimitLine(fmt.Sprintf(`"status":"allowed","resetsAt":%d,"utilization":0.5,%q:"seven_day"`,
				clock.at.Add(time.Hour).Unix(), key)))

			if w := onlyWindow(t, c); w.Name != "seven_day" {
				t.Errorf("Name = %q, want seven_day", w.Name)
			}
		})
	}
}

// What an event leaves out, or says outside 0 to 1, stays unsaid; an explicit 0
// is a real 0.
func TestClaudeCode_WindowShareAndResetAreOnlyWhatTheEventSaid(t *testing.T) {
	share := func(v float64) *float64 { return &v }
	cases := []struct {
		name      string
		share     string // the utilization member, or empty
		wantShare *float64
		saysReset bool
	}{
		{"no utilization", ``, nil, true},
		{"no reset", `,"utilization":0.4`, share(0.4), false},
		{"utilization 0", `,"utilization":0`, share(0), true},
		{"utilization 1", `,"utilization":1`, share(1), true},
		{"utilization below 0", `,"utilization":-0.1`, nil, true},
		{"utilization above 1", `,"utilization":83`, nil, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, clock := clockedClaude()
			reset := clock.at.Add(time.Hour)
			info := `"status":"allowed","rateLimitType":"five_hour"` + tc.share
			if tc.saysReset {
				info += fmt.Sprintf(`,"resetsAt":%d`, reset.Unix())
			}

			runLines(t, c, rateLimitLine(info))

			w := onlyWindow(t, c)
			switch {
			case tc.wantShare != nil:
				wantShare(t, w, *tc.wantShare)
			case w.UsedShare != nil:
				t.Errorf("UsedShare = %v, want nil", *w.UsedShare)
			}
			switch {
			case tc.saysReset:
				wantReset(t, w, reset)
			case w.ResetsAt != nil:
				t.Errorf("ResetsAt = %v, want nil", w.ResetsAt)
			}
		})
	}
}

func TestClaudeCode_EventThatSaysNothingUsableRecordsNothing(t *testing.T) {
	cases := []struct{ name, info string }{
		{"neither share nor reset", `"status":"allowed","rateLimitType":"five_hour"`},
		{"only an impossible share", `"status":"allowed","rateLimitType":"five_hour","utilization":2`},
		{"no window type", `"status":"allowed","resetsAt":4102444800,"utilization":0.5`},
		{"an empty window type", `"status":"allowed","resetsAt":4102444800,"utilization":0.5,"rateLimitType":""`},
		{"no fields", ``},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := clockedClaude()

			runLines(t, c, rateLimitLine(tc.info))

			wantNoWindows(t, c)
		})
	}
}

// The newest event of a window is all that is kept of it, what it leaves unsaid
// included; an event that says nothing usable does not erase it.
func TestClaudeCode_NewestEventOfAWindowReplacesTheOlder(t *testing.T) {
	c, clock := clockedClaude()
	first, second := clock.at.Add(time.Hour), clock.at.Add(2*time.Hour)

	runLines(t, c, windowLine("five_hour", 0.2, first), windowLine("five_hour", 0.4, second))

	w := onlyWindow(t, c)
	wantShare(t, w, 0.4)
	wantReset(t, w, second)

	clock.at = clock.at.Add(time.Minute)
	runLines(t, c, rateLimitLine(fmt.Sprintf(`"rateLimitType":"five_hour","resetsAt":%d`, second.Unix())))

	w = onlyWindow(t, c)
	if w.UsedShare != nil {
		t.Errorf("UsedShare = %v, want nil from the newer event", *w.UsedShare)
	}
	if !w.ObservedAt.Equal(clock.at) {
		t.Errorf("ObservedAt = %v, want %v", w.ObservedAt, clock.at)
	}

	runLines(t, c, rateLimitLine(`"status":"allowed","rateLimitType":"five_hour"`))

	wantReset(t, onlyWindow(t, c), second)
}

func TestClaudeCode_WindowIsDroppedOnceItsResetHasPassed(t *testing.T) {
	c, clock := clockedClaude()
	start := clock.at
	runLines(t, c,
		windowLine("five_hour", 0.9, start.Add(time.Hour)),
		windowLine("seven_day", 0.5, start.Add(48*time.Hour)))

	clock.at = start.Add(time.Hour - time.Second)
	if got := windowsOf(t, c); len(got) != 2 {
		t.Fatalf("windows = %s before the reset, want two", describeWindows(got))
	}

	clock.at = start.Add(time.Hour + time.Second)
	if w := onlyWindow(t, c); w.Name != "seven_day" {
		t.Errorf("Name = %q, want the window that has not reset", w.Name)
	}

	clock.at = start.Add(48*time.Hour + time.Second)
	wantNoWindows(t, c)
}

// With no reset said, what was seen is only good for the window's own length.
func TestClaudeCode_WindowWithoutAResetLastsItsOwnLength(t *testing.T) {
	week := 7 * 24 * time.Hour
	for name, length := range map[string]time.Duration{
		"five_hour":        5 * time.Hour,
		"seven_day":        week,
		"seven_day_opus":   week,
		"seven_day_sonnet": week,
	} {
		t.Run(name, func(t *testing.T) {
			c, clock := clockedClaude()
			observed := clock.at
			runLines(t, c, rateLimitLine(fmt.Sprintf(`"utilization":0.7,"rateLimitType":%q`, name)))

			clock.at = observed.Add(length - time.Second)
			wantShare(t, onlyWindow(t, c), 0.7)

			clock.at = observed.Add(length + time.Second)
			wantNoWindows(t, c)
		})
	}
}

// A run that fails still reported what it reported.
func TestClaudeCode_WindowFromAFailedRunIsKept(t *testing.T) {
	c, clock := clockedClaude()
	c.bin = newPrintingStubCLI(t, windowLine("five_hour", 0.99, clock.at.Add(time.Hour)), 1)

	if _, err := c.Delegate(context.Background(), DelegateInput{Prompt: "p", WorktreePath: t.TempDir()}); err == nil {
		t.Fatal("expected an error from a CLI that exits 1")
	}

	wantShare(t, onlyWindow(t, c), 0.99)
}

func TestClaudeCode_RateLimitEventAddsNoTextToTheSummary(t *testing.T) {
	c, clock := clockedClaude()

	out := runLines(t, c,
		windowLine("five_hour", 0.83, clock.at.Add(time.Hour)),
		`{"type":"assistant","message":{"content":[{"type":"text","text":"done"}]}}`)

	if out.Summary != "done" {
		t.Errorf("Summary = %q, want %q", out.Summary, "done")
	}
}

// The windows are read while runs stream. This says nothing without -race.
func TestClaudeCode_WindowsAreReadWhileARunStreams(t *testing.T) {
	c, clock := clockedClaude()
	lines := make([]string, 0, 200)
	for i := range 200 {
		name := []string{"five_hour", "seven_day"}[i%2]
		lines = append(lines, windowLine(name, float64(i%100)/100, clock.at.Add(time.Hour)))
	}
	c.bin = newPrintingStubCLI(t, strings.Join(lines, "\n"), 0)

	done := make(chan struct{})
	var readers sync.WaitGroup
	for range 4 {
		readers.Add(1)
		go func() {
			defer readers.Done()
			for {
				select {
				case <-done:
					return
				default:
				}
				windows, _ := c.Windows(context.Background())
				for _, w := range windows {
					if w.UsedShare != nil {
						_ = *w.UsedShare
					}
				}
				time.Sleep(time.Millisecond)
			}
		}()
	}
	_, err := c.Delegate(context.Background(), DelegateInput{Prompt: "p", WorktreePath: t.TempDir()})
	close(done)
	readers.Wait()

	if err != nil {
		t.Fatalf("delegate: %v", err)
	}
	if got := windowsOf(t, c); len(got) != 2 {
		t.Errorf("windows = %s, want two", describeWindows(got))
	}
}
