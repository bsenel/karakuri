package loop

// Phase 53 step 6, the loop's half of the hand-off: when the request says the
// quota held the stream, the planner's prompt says so. With no hold the prompt
// is the one it has always been.

import (
	"regexp"
	"strings"
	"testing"
	"time"

	coreloop "github.com/bsenel/karakuri/internal/core/loop"
)

var (
	heldSince = time.Date(2026, 3, 1, 8, 15, 0, 0, time.UTC)
	heldUntil = time.Date(2026, 3, 4, 17, 45, 0, 0, time.UTC)
)

// runStamps are the objective's own timestamps in the prompt, which differ
// from one run to the next.
var runStamps = regexp.MustCompile(`"(created_at|updated_at)":"[^"]*"`)

// heldText is what a hold adds to the prompt. Everything else in the prompt
// must be, byte for byte, what a request with no hold is shown.
func heldText(t *testing.T, held coreloop.Held) string {
	t.Helper()
	prompt := func(mutate func(*coreloop.Request)) string {
		return runStamps.ReplaceAllString(firstPrompt(t, mutate), `"$1":""`)
	}
	without := prompt(func(*coreloop.Request) {})
	with := prompt(func(r *coreloop.Request) { r.Held = &held })

	head := 0
	for head < len(without) && head < len(with) && without[head] == with[head] {
		head++
	}
	tail := 0
	for tail < len(without)-head && tail < len(with)-head && without[len(without)-1-tail] == with[len(with)-1-tail] {
		tail++
	}
	if len(with) <= len(without) || head+tail != len(without) {
		t.Fatalf("a hold must add one notice and change nothing else; prompt with it:\n%s", with)
	}
	return with[head : len(with)-tail]
}

func TestThePlannerIsToldWhatTheQuotaHeld(t *testing.T) {
	for _, reason := range []string{"quota_reserved", "quota_window_full"} {
		t.Run(reason, func(t *testing.T) {
			added := heldText(t, coreloop.Held{
				Reason: reason, Trigger: "schedule", Drift: true, Since: heldSince, Until: heldUntil,
			})
			for _, want := range []string{
				reason, heldSince.Format(time.RFC3339), heldUntil.Format(time.RFC3339),
				"schedule", "drift", "did not start", "ref",
			} {
				if !strings.Contains(added, want) {
					t.Errorf("the notice does not say %q:\n%s", want, added)
				}
			}
		})
	}
}

func TestAHoldWithNoDriftSaysNothingOfDrift(t *testing.T) {
	added := heldText(t, coreloop.Held{
		Reason: "quota_reserved", Trigger: "schedule", Since: heldSince, Until: heldUntil,
	})
	if strings.Contains(strings.ToLower(added), "drift") {
		t.Errorf("the notice speaks of drift when there was none:\n%s", added)
	}
}

// A pin: with no hold the prompt carries none of it.
func TestWithNoHoldThePromptSaysNothingOfOne(t *testing.T) {
	prompt := strings.ToLower(firstPrompt(t, func(*coreloop.Request) {}))
	for _, banned := range []string{"quota", "held", "did not start"} {
		if strings.Contains(prompt, banned) {
			t.Errorf("a pass that was not held was shown %q", banned)
		}
	}
}
