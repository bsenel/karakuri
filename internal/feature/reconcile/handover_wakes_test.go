package reconcile

// Phase 40 step 14d, rule 2, "Handed over at once": a pass that adds a
// handover, or adds evidence to one, makes every other standing objective of
// the same twin whose template takes handovers due now, for a reconcile and not
// only a look, once the handing stream's own state is stored. A paused one
// stays paused, one leased by another holder is left alone, and a pass that
// hands nothing over moves nobody.
//
// In these tests "obj-1" is the stream that hands over and every other
// objective runs daily, so one that a Tick runs was woken.

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bsenel/karakuri/internal/core/domain"
	"github.com/bsenel/karakuri/internal/core/objective"
	"github.com/bsenel/karakuri/internal/core/reconcile"
	"github.com/bsenel/karakuri/internal/platform/storage"
)

const (
	handingTemplate = "test.objective.hands_over"
	filingTemplate  = "test.objective.files"
	quietTemplate   = "test.objective.does_not_file"
)

// wakeStreams declares the handing stream "obj-1", whose blockers get two
// attempts, over a pack that also has a filing template and one that is not.
func wakeStreams(t *testing.T) (*fixture, objective.Objective) {
	t.Helper()
	f := newFixture(t, Config{BreakerFailures: 50, StallReconciles: 50, MaxConcurrent: 10})
	reg := domain.NewRegistry()
	pack := &limitsPack{templates: []objective.Template{
		{ID: handingTemplate, Domain: "test", BlockerAttempts: twoAttempts},
		{ID: filingTemplate, Domain: "test", BlockerAttempts: twoAttempts, TakesHandovers: true},
		{ID: quietTemplate, Domain: "test"},
	}}
	if err := reg.Register(context.Background(), pack, domain.Config{}); err != nil {
		t.Fatalf("register pack: %v", err)
	}
	f.svc.domReg = reg
	f.use(t, map[string]string{"git": "aaa"})
	return f, declareStream(t, f, "obj-1", "twin-1", handingTemplate, "1h")
}

func declareStream(t *testing.T, f *fixture, id, twin, template, every string) objective.Objective {
	t.Helper()
	return f.declare(t, objective.Objective{
		ID:         objective.ObjectiveID(id),
		TwinID:     twin,
		TemplateID: template,
		Cadence:    &objective.Cadence{Every: every},
		Autonomy:   &objective.Autonomy{Level: objective.AutonomyAct, Ceiling: objective.AutonomyAct},
	})
}

// bystander declares a daily stream and runs its first pass, so that nothing
// but a wake makes it due again during the test.
func bystander(t *testing.T, f *fixture, id, twin, template string) objective.Objective {
	t.Helper()
	obj := declareStream(t, f, id, twin, template, "24h")
	f.pass(t, obj.ID, reconcile.TriggerManual)
	st := f.state(t, obj.ID)
	if st.NextReconcileAt == nil || !st.NextReconcileAt.After(f.clock.Add(12*time.Hour)) {
		t.Fatalf("%s is next reconciled at %v, want about a day from now", id, st.NextReconcileAt)
	}
	return obj
}

func filer(t *testing.T, f *fixture) objective.Objective {
	t.Helper()
	return bystander(t, f, "filer", "twin-1", filingTemplate)
}

// wantWoken ticks and asserts that exactly the given streams ran.
func wantWoken(t *testing.T, f *fixture, ids ...objective.ObjectiveID) {
	t.Helper()
	want := sorted(ids)
	if ran := sorted(tickAndSettle(t, f)); !slices.Equal(ran, want) {
		t.Fatalf("the tick after the pass ran %v, want %v", ran, want)
	}
}

// fixVerify is a fix that never clears the criteria named.
func (f *fixture) fixVerify(ids ...string) {
	f.failVerify(ids...)
	f.loops.remedy = verifyRemedy
	f.loops.diagnosis = neverClearsDiagnosis
}

func wantHandover(t *testing.T, f *fixture, obj objective.Objective, reason reconcile.HandoverReason) reconcile.Handover {
	t.Helper()
	hs := handoversOf(t, f, obj)
	if len(hs) != 1 || hs[0].Reason != reason {
		t.Fatalf("handovers = %+v, want one, %s", hs, reason)
	}
	return hs[0]
}

// clearTwice raises and clears one criterion twice; the last pass hands it
// over as recurring.
func clearTwice(t *testing.T, f *fixture, obj objective.Objective) {
	t.Helper()
	for range 2 {
		f.fixVerify(spentSubject)
		f.again(t, obj.ID)
		f.verifyGreen(spentSubject)
		f.again(t, obj.ID)
	}
	wantHandover(t, f, obj, reconcile.HandoverRecurring)
}

func TestSpentAttemptsMakeTheFilingStreamsDue(t *testing.T) {
	f, obj := wakeStreams(t)
	first := filer(t, f)
	second := bystander(t, f, "filer-2", "twin-1", filingTemplate)
	f.fixNeverClears()
	spendAttempts(t, f, obj)
	wantHandover(t, f, obj, reconcile.HandoverAttemptsSpent)

	st := f.state(t, first.ID)
	if st.NextDueAt == nil || st.NextDueAt.After(f.clock) {
		t.Errorf("next_due_at = %v, want it due by %s", st.NextDueAt, f.clock)
	}
	if st.NextReconcileAt == nil || st.NextReconcileAt.After(f.clock) {
		t.Errorf("next_reconcile_at = %v, want a reconcile due by %s, not only a look", st.NextReconcileAt, f.clock)
	}
	wantWoken(t, f, first.ID, second.ID)
}

func TestARecurringBlockerMakesTheFilingStreamDue(t *testing.T) {
	f, obj := wakeStreams(t)
	files := filer(t, f)
	clearTwice(t, f, obj)

	wantWoken(t, f, files.ID)
}

func TestEvidenceAddedToARecurringHandoverMakesTheFilingStreamDue(t *testing.T) {
	f, obj := wakeStreams(t)
	files := filer(t, f)
	clearTwice(t, f, obj)
	wantWoken(t, f, files.ID)
	before := len(wantHandover(t, f, obj, reconcile.HandoverRecurring).Cleared)

	f.fixVerify(spentSubject)
	f.again(t, obj.ID)
	f.verifyGreen(spentSubject)
	f.again(t, obj.ID)
	if got := len(wantHandover(t, f, obj, reconcile.HandoverRecurring).Cleared); got != before+1 {
		t.Fatalf("the handover holds %d clears, want %d", got, before+1)
	}

	wantWoken(t, f, files.ID)
}

func TestAttemptsAddedToASpentHandoverMakeTheFilingStreamDue(t *testing.T) {
	f, obj := wakeStreams(t)
	files := filer(t, f)
	f.fixNeverClears()
	spendAttempts(t, f, obj)
	// The filing stream's own pass succeeds, so it waits out no backoff.
	f.verifyGreen(spentSubject)
	wantWoken(t, f, files.ID)

	// With no work environment the spent blocker paused the stream, so the
	// second subject is spent after a resume.
	f.verifyGreen(spentSubject)
	if err := f.svc.Resume(context.Background(), obj.ID, "owner"); err != nil {
		t.Fatalf("resume: %v", err)
	}
	f.again(t, obj.ID)
	f.fixVerify("lint")
	spendAttempts(t, f, obj)
	if h := wantHandover(t, f, obj, reconcile.HandoverAttemptsSpent); len(h.Attempts) != 2*twoAttempts {
		t.Fatalf("the handover holds %d attempts, want %d", len(h.Attempts), 2*twoAttempts)
	}

	wantWoken(t, f, files.ID)
}

// A loop a person approved is settled by a later pass, which can read the
// second clear. That pass only reads the loop's row and runs no loop itself.
func TestAHandoverFromASettledLoopMakesTheFilingStreamDue(t *testing.T) {
	f, obj := wakeStreams(t)
	files := filer(t, f)
	f.fixVerify(spentSubject)
	f.again(t, obj.ID)
	f.verifyGreen(spentSubject)
	f.again(t, obj.ID)
	f.fixVerify(spentSubject)
	f.again(t, obj.ID)

	f.loops.paused, f.loops.checkpoint = true, "cp-1"
	f.again(t, obj.ID)
	held := f.state(t, obj.ID).ActiveLoopID
	if held == "" {
		t.Fatal("the escalated pass left no active loop")
	}
	ls, err := f.store.GetLoopState(context.Background(), held)
	if err != nil {
		t.Fatalf("get loop: %v", err)
	}
	ls.Paused, ls.Completed, ls.Status = false, true, objective.StatusCompleted
	ls.Criteria = []objective.Criterion{{ID: spentSubject, State: objective.CriterionMet}}
	if err := f.store.SaveLoopState(context.Background(), ls); err != nil {
		t.Fatalf("save loop: %v", err)
	}
	if got := handoversOf(t, f, obj); len(got) != 0 {
		t.Fatalf("handed over before the loop was settled: %+v", got)
	}
	runs := f.loops.count()
	f.clock = f.clock.Add(10 * time.Minute)
	f.pass(t, obj.ID, "")
	if got := f.loops.count(); got != runs {
		t.Fatalf("the settling pass ran %d loops, want none", got-runs)
	}
	wantHandover(t, f, obj, reconcile.HandoverRecurring)

	wantWoken(t, f, files.ID)
}

// wakeStore watches, and can fail, the writes that move one stream and the
// listing of objectives.
type wakeStore struct {
	storage.StorageAdapter
	handing, filing objective.ObjectiveID
	listErr         error
	moveErr         error
	readErr         error // reading the filing stream's state
	// stored is how many handovers the handing stream's stored state held at
	// each write to the filing stream.
	stored []int
}

func (s *wakeStore) moved(ctx context.Context, id objective.ObjectiveID) error {
	if id != s.filing {
		return nil
	}
	st, err := s.GetReconcileState(ctx, s.handing)
	if err != nil {
		return err
	}
	s.stored = append(s.stored, len(st.Handovers))
	return s.moveErr
}

func (s *wakeStore) GetReconcileState(ctx context.Context, id objective.ObjectiveID) (reconcile.State, error) {
	if s.readErr != nil && id == s.filing {
		return reconcile.State{}, s.readErr
	}
	return s.StorageAdapter.GetReconcileState(ctx, id)
}

func (s *wakeStore) ListObjectives(ctx context.Context, filter storage.ObjectiveFilter) ([]objective.Objective, error) {
	if s.listErr != nil {
		return nil, s.listErr
	}
	return s.StorageAdapter.ListObjectives(ctx, filter)
}

func (s *wakeStore) PostponeReconcileState(ctx context.Context, id objective.ObjectiveID, holder string, now, until time.Time, reconcileAt *time.Time) (bool, error) {
	if err := s.moved(ctx, id); err != nil {
		return false, err
	}
	return s.StorageAdapter.PostponeReconcileState(ctx, id, holder, now, until, reconcileAt)
}

func (s *wakeStore) SaveReconcileState(ctx context.Context, st reconcile.State) error {
	if err := s.moved(ctx, st.ObjectiveID); err != nil {
		return err
	}
	return s.StorageAdapter.SaveReconcileState(ctx, st)
}

// The filing stream reads the stored states, so it is moved only once the
// handover is in one.
func TestTheFilingStreamIsMovedAfterTheHandoverIsStored(t *testing.T) {
	f, obj := wakeStreams(t)
	files := filer(t, f)
	store := &wakeStore{StorageAdapter: f.store, handing: obj.ID, filing: files.ID}
	f.svc.store = store
	f.fixNeverClears()
	spendAttempts(t, f, obj)

	if len(store.stored) == 0 {
		t.Fatal("the filing stream was never moved")
	}
	if slices.Contains(store.stored, 0) {
		t.Errorf("handovers stored at each move of the filing stream = %v, want one every time", store.stored)
	}
}

func TestAHandoverMovesOnlyTheFilingStreamsThatMayMove(t *testing.T) {
	f, obj := wakeStreams(t)
	files := filer(t, f)
	left := []objective.Objective{
		bystander(t, f, "other-twin", "twin-2", filingTemplate),
		bystander(t, f, "not-filing", "twin-1", quietTemplate),
		bystander(t, f, "no-template", "twin-1", ""),
		bystander(t, f, "paused", "twin-1", filingTemplate),
		bystander(t, f, "leased", "twin-1", filingTemplate),
	}
	ctx := context.Background()
	if err := f.svc.Pause(ctx, "paused", "owner", "looking"); err != nil {
		t.Fatalf("pause: %v", err)
	}
	f.fixNeverClears()
	f.again(t, obj.ID)
	f.again(t, obj.ID)
	// Held across the pass that hands over.
	claimed, err := f.store.ClaimReconcileState(ctx, "leased", "another-replica", f.clock, f.clock.Add(24*time.Hour))
	if err != nil || !claimed {
		t.Fatalf("claim = %t, %v", claimed, err)
	}
	before := map[objective.ObjectiveID]reconcile.State{}
	for _, o := range left {
		before[o.ID] = f.state(t, o.ID)
	}
	f.again(t, obj.ID)
	wantHandover(t, f, obj, reconcile.HandoverAttemptsSpent)

	for _, o := range left {
		was, is := before[o.ID], f.state(t, o.ID)
		if !sameTime(was.NextDueAt, is.NextDueAt) || !sameTime(was.NextReconcileAt, is.NextReconcileAt) {
			t.Errorf("%s moved: due %v to %v, reconcile %v to %v",
				o.ID, was.NextDueAt, is.NextDueAt, was.NextReconcileAt, is.NextReconcileAt)
		}
		if was.Paused != is.Paused {
			t.Errorf("%s: paused = %t, want %t", o.ID, is.Paused, was.Paused)
		}
	}
	wantWoken(t, f, files.ID)
}

func sameTime(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Equal(*b)
}

func TestAPassThatHandsNothingOverMovesNobody(t *testing.T) {
	f, obj := wakeStreams(t)
	filer(t, f)
	// Raised, attempted once short of the limit, then cleared once.
	f.fixNeverClears()
	f.again(t, obj.ID)
	wantWoken(t, f)
	f.again(t, obj.ID)
	wantWoken(t, f)
	f.verifyGreen(spentSubject)
	f.again(t, obj.ID)
	wantWoken(t, f)
}

// A handover already listed is not news on a pass that adds nothing to it.
func TestAnUnchangedHandoverMovesNobody(t *testing.T) {
	f, obj := wakeStreams(t)
	files := filer(t, f)
	clearTwice(t, f, obj)
	// Takes up whatever the handover made due.
	tickAndSettle(t, f)
	st := f.state(t, files.ID)

	f.again(t, obj.ID)

	if is := f.state(t, files.ID); !sameTime(st.NextDueAt, is.NextDueAt) {
		t.Errorf("next_due_at moved from %v to %v on a pass that handed nothing over", st.NextDueAt, is.NextDueAt)
	}
	wantWoken(t, f)
}

func TestAFilingStreamDoesNotWakeItselfOnSpentAttempts(t *testing.T) {
	f, _ := wakeStreams(t)
	idle(t, f, "obj-1")
	own := declareStream(t, f, "own", "twin-1", filingTemplate, "24h")
	other := filer(t, f)
	f.fixNeverClears()
	spendAttempts(t, f, own)
	wantHandover(t, f, own, reconcile.HandoverAttemptsSpent)

	wantWoken(t, f, other.ID)
}

// A wake would cut a failure backoff short, so a stream that waits one out
// keeps its own schedule.
func TestAFilingStreamInAFailureBackoffKeepsItsSchedule(t *testing.T) {
	f, obj := wakeStreams(t)
	waiting := filer(t, f)
	other := bystander(t, f, "filer-2", "twin-1", filingTemplate)
	st := f.state(t, waiting.ID)
	st.ConsecutiveFailures = 1
	if err := f.store.SaveReconcileState(context.Background(), st); err != nil {
		t.Fatalf("save state: %v", err)
	}
	before := f.state(t, waiting.ID)
	f.fixNeverClears()
	spendAttempts(t, f, obj)

	is := f.state(t, waiting.ID)
	if !sameTime(before.NextDueAt, is.NextDueAt) || !sameTime(before.NextReconcileAt, is.NextReconcileAt) {
		t.Errorf("moved: due %v to %v, reconcile %v to %v",
			before.NextDueAt, is.NextDueAt, before.NextReconcileAt, is.NextReconcileAt)
	}
	wantWoken(t, f, other.ID)
}

// A filing stream that keeps running after its handover is not made due by it.
func TestARunningFilingStreamDoesNotWakeItselfOnRecurrence(t *testing.T) {
	f, _ := wakeStreams(t)
	idle(t, f, "obj-1")
	own := declareStream(t, f, "own", "twin-1", filingTemplate, "24h")
	other := filer(t, f)
	clearTwice(t, f, own)

	wantWoken(t, f, other.ID)
}

// idle takes a stream a test does not use out of the ticks.
func idle(t *testing.T, f *fixture, id objective.ObjectiveID) {
	t.Helper()
	if err := f.svc.Pause(context.Background(), id, "owner", "not in this test"); err != nil {
		t.Fatalf("pause: %v", err)
	}
}

// captureLog collects the default logger's records for the test.
func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	buf := &bytes.Buffer{}
	was := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(buf, nil)))
	t.Cleanup(func() { slog.SetDefault(was) })
	return buf
}

func TestAFailedWakeIsLoggedAndCostsThePassNothing(t *testing.T) {
	for _, tc := range []struct {
		name string
		fail func(*wakeStore, error)
	}{
		{"the objectives cannot be listed", func(s *wakeStore, err error) { s.listErr = err }},
		{"the wake cannot be stored", func(s *wakeStore, err error) { s.moveErr = err }},
		{"the state cannot be read", func(s *wakeStore, err error) { s.readErr = err }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, obj := wakeStreams(t)
			files := filer(t, f)
			store := &wakeStore{StorageAdapter: f.store, handing: obj.ID, filing: files.ID}
			f.svc.store = store
			f.fixNeverClears()
			f.again(t, obj.ID)
			f.again(t, obj.ID)

			log := captureLog(t)
			tc.fail(store, errors.New("injected wake failure"))
			f.again(t, obj.ID) // fails the test if the pass errors

			if store.readErr != nil && len(store.stored) != 0 {
				t.Error("a stream whose state cannot be read was moved")
			}
			wantHandover(t, f, obj, reconcile.HandoverAttemptsSpent)
			wantPaused(t, f, obj)
			if !slices.ContainsFunc(strings.Split(log.String(), "\n"), func(line string) bool {
				return strings.Contains(line, "level=WARN") && strings.Contains(line, "injected wake failure")
			}) {
				t.Errorf("no warning names the failure; log:\n%s", log.String())
			}
		})
	}
}
