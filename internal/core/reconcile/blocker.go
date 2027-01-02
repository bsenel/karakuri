package reconcile

import (
	"strings"
	"time"
)

// BlockerKind is why a stream's pass ended without progress for a reason that
// is not "nothing to do" (Phase 40 step 14a).
type BlockerKind string

const (
	BlockerVerifyFailed        BlockerKind = "verify_failed"
	BlockerPlanRefused         BlockerKind = "plan_refused"
	BlockerPlanError           BlockerKind = "plan_error"
	BlockerUnmergeable         BlockerKind = "unmergeable_pr"
	BlockerDeferredQuota       BlockerKind = "deferred_quota"
	BlockerPushedRefsViolation BlockerKind = "pushed_refs_violation"
	BlockerNoProgress          BlockerKind = "no_progress"
	// BlockerWaitingDraft is a draft pull request that waits for a person
	// (EB-027). It is only reported.
	BlockerWaitingDraft BlockerKind = "waiting_draft"
)

// Blocker is one thing a stream is stuck on. Its identity is (Kind, Subject),
// so the same blocker seen on a later pass is counted, not listed twice.
type Blocker struct {
	Kind BlockerKind `json:"kind"`
	// Subject is the proposal, ref or item the blocker is about.
	Subject string `json:"subject"`
	Count   int    `json:"count"`
	// Attempts is how many diagnose-and-fix passes tried a remedy for this
	// blocker and read its signal still raised (Phase 40 step 14b). A blocker
	// that clears leaves the list, so its next occurrence starts at zero.
	Attempts int `json:"attempts,omitempty"`
	// Tried is each failed attempt, oldest first (Phase 40 step 14c).
	Tried []Attempt `json:"tried,omitempty"`
	// SetAsideAt is when the blocker's subject was set aside: its attempts were
	// spent and handed over, and the stream went on with other work (Phase 40
	// step 14d). Nil when it is not set aside. Only a blocker whose subject names
	// one item (unmergeable_pr, pushed_refs_violation) is ever set aside. The
	// mark goes with the blocker when it clears, when the stream is later stopped
	// on it, when what was filed for its kind is resolved, and when a person
	// resumes the stream.
	SetAsideAt *time.Time `json:"set_aside_at,omitempty"`
	// FailsOnMain names the failing checks of a ref that fails nothing but
	// checks main fails too, so the blocker was handed over with no attempt and
	// set aside, or the stream stopped on it (Phase 40 step 14d). It is dropped
	// once the ref no longer reads that way, when what was filed for its kind is
	// resolved, and when a person resumes the stream.
	FailsOnMain []string `json:"fails_on_main,omitempty"`
	// FailedOnMain is kept once FailsOnMain is dropped: the clear of such a
	// blocker is what main's repair is expected to bring, so it is no
	// evidence that the blocker came back. It is dropped when the ref's own
	// failure spends the declared attempts.
	FailedOnMain bool `json:"failed_on_main,omitempty"`
	// WaitsFor is the one line on what a waiting_draft blocker's draft waits
	// for.
	WaitsFor  string    `json:"waits_for,omitempty"`
	FirstSeen time.Time `json:"first_seen"`
	LastSeen  time.Time `json:"last_seen"`
	// StoppedAt is when the stream was paused on this blocker (Phase 40 step
	// 14d). Nil when the stream was not stopped on it, so the cause of a pause
	// is read from this field and never from PausedReason. A stream stopped
	// this way starts again by itself once an unmergeable_pr blocker's ref is
	// no longer listed, or what was filed for its kind is resolved. The
	// violation stop, the breaker, a person's pause and a person's resume drop
	// the field.
	StoppedAt *time.Time `json:"stopped_at,omitempty"`
}

// Attempt is one diagnose-and-fix pass on a blocker that read its signal
// still raised afterwards (Phase 40 step 14c): what the pass found, what it
// tried, and the audit rows the pass wrote.
type Attempt struct {
	LoopID    string    `json:"loop_id"`
	At        time.Time `json:"at"`
	Diagnosis string    `json:"diagnosis,omitempty"`
	Remedy    string    `json:"remedy,omitempty"`
	AuditRows []string  `json:"audit_rows,omitempty"`
}

// HandoverReason is why a blocker was handed to the engineering backlog.
type HandoverReason string

const (
	// HandoverAttemptsSpent is a blocker the stream tried the declared number
	// of times without clearing its signal; the stream stops trying.
	HandoverAttemptsSpent HandoverReason = "attempts_spent"
	// HandoverFailsOnMain is a blocker whose only failing checks fail on main
	// too, which no attempt on the ref can clear; it is handed over at once.
	HandoverFailsOnMain HandoverReason = "fails_on_main"
	// HandoverRecurring is a blocker cleared for the second time on the same
	// subject inside the declared window (any subject for
	// pushed_refs_violation); the stream keeps running.
	HandoverRecurring HandoverReason = "recurring"
	// HandoverWaiting is a waiting_draft blocker, which only a person can
	// clear; it is handed over at first sight.
	HandoverWaiting HandoverReason = "waits_for_person"
)

// Handover is a blocker the stream cannot remove, one that comes back, or a
// draft that waits for a person, listed for the engineering_backlog stream to
// file as one entry per kind (Phase 40 step 14c). A later clear about its
// subject adds evidence to it, and so does another subject of the kind once that
// one too has cleared twice inside the window (EB-023). pushed_refs_violation
// takes every clear, and waiting_draft none.
type Handover struct {
	Kind      BlockerKind    `json:"kind"`
	Subject   string         `json:"subject"`
	Reason    HandoverReason `json:"reason"`
	Diagnosis string         `json:"diagnosis,omitempty"`
	Attempts  []Attempt      `json:"attempts,omitempty"`
	// Checks are the failing checks of main already handed over, each one once
	// (Phase 40 step 14d).
	Checks []string `json:"checks,omitempty"`
	// Cleared is when each occurrence counted as evidence was cleared.
	Cleared []time.Time `json:"cleared,omitempty"`
	At      time.Time   `json:"at"`
}

// Clear is one blocker a pass read cleared, kept only until it is added to its
// kind's handover as evidence or the declared window has passed it by.
type Clear struct {
	Kind    BlockerKind `json:"kind"`
	Subject string      `json:"subject"`
	At      time.Time   `json:"at"`
}

// FailsOnMainDiagnosis is the diagnosis of a blocker whose only failing checks
// fail on main too (Phase 40 step 14d). It names the checks, not the tests in
// them.
func FailsOnMainDiagnosis(checks []string) string {
	return "failing checks that also fail on main: " + strings.Join(checks, ", ")
}

// Diagnosis is what the blocker is put down to: what its draft waits for, the
// failure of main it was handed over for, else the newest diagnosis among its
// attempts.
func (b Blocker) Diagnosis() string {
	if b.WaitsFor != "" {
		return b.WaitsFor
	}
	if len(b.FailsOnMain) > 0 {
		return FailsOnMainDiagnosis(b.FailsOnMain)
	}
	return LastDiagnosis(b.Tried)
}

// BlockedOn is how a stream that spent its attempts on a blocker reads in the
// oversight view and in its paused reason: "blocked on <diagnosis>, tried
// <what>", each remedy once, in the order it was tried.
func BlockedOn(diagnosis string, tried []Attempt) string {
	return "blocked on " + diagnosisAndTried(diagnosis, tried)
}

// SetAsideOn is how a blocker the stream set aside and went on without reads in
// the oversight view (Phase 40 step 14d): "set aside: <diagnosis>, tried
// <what>".
func SetAsideOn(diagnosis string, tried []Attempt) string {
	return "set aside: " + diagnosisAndTried(diagnosis, tried)
}

func diagnosisAndTried(diagnosis string, tried []Attempt) string {
	seen := map[string]bool{}
	var remedies []string
	for _, a := range tried {
		if a.Remedy == "" || seen[a.Remedy] {
			continue
		}
		seen[a.Remedy] = true
		remedies = append(remedies, a.Remedy)
	}
	if diagnosis == "" {
		diagnosis = "an undiagnosed blocker"
	}
	what := "nothing named"
	if len(remedies) > 0 {
		what = strings.Join(remedies, "; ")
	}
	return diagnosis + ", tried " + what
}

// LastDiagnosis is the newest diagnosis among the attempts, empty when none
// named one.
func LastDiagnosis(tried []Attempt) string {
	for i := len(tried) - 1; i >= 0; i-- {
		if tried[i].Diagnosis != "" {
			return tried[i].Diagnosis
		}
	}
	return ""
}
