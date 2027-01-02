package software

// The blockers the streams handed over (Phase 40 step 14c): one a stream could
// not remove after its declared attempts, or one that came back on the same
// subject (any subject for pushed_refs_violation) inside the declared window, or a
// draft that waits for a person (waiting_draft, EB-027). The engineering_backlog
// stream observes them and files one Engineering Backlog entry per kind with the
// evidence.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/bsenel/karakuri/internal/core/environment"
	coreerrors "github.com/bsenel/karakuri/internal/core/errors"
	"github.com/bsenel/karakuri/internal/core/objective"
	"github.com/bsenel/karakuri/internal/core/reconcile"
	"github.com/bsenel/karakuri/internal/platform/storage"
	"github.com/bsenel/karakuri/internal/platform/tools/versioncontrol"
)

// EnvHandedBlockers is the environment the engineering_backlog stream reads
// the handed-over blockers from.
const EnvHandedBlockers environment.EnvironmentID = "software.env.handed_blockers"

// HandedBlocker is one kind of blocker handed to the backlog, across every
// stream that handed it, with its evidence.
type HandedBlocker struct {
	Kind string `json:"kind"`
	// Streams are the objectives that handed it over, sorted.
	Streams []string `json:"streams"`
	// Subjects are what it was about, sorted.
	Subjects  []string `json:"subjects"`
	Diagnosis string   `json:"diagnosis,omitempty"`
	// Attempts are every failed attempt, with its audit rows, oldest first.
	Attempts []reconcile.Attempt `json:"attempts,omitempty"`
	// Occurrences is how many times a blocker of the kind was cleared and came
	// back, summed over the streams.
	Occurrences int `json:"occurrences"`
	// EvidenceAt is the newest evidence across the streams: the latest of
	// each handover's time, its attempts' and its clears', to the second.
	EvidenceAt time.Time `json:"evidence_at"`
	// FiledThrough is the evidence time the newest Engineering Backlog entry
	// filed for the kind covers, nil while none is. The kind is the owner's
	// turn, and gives the stream no work, while it is not before EvidenceAt.
	FiledThrough *time.Time `json:"filed_through,omitempty"`
	// Evidence are the newest audit rows behind the blocker, newest first
	// (EB-020).
	Evidence []HandedEvidence `json:"evidence,omitempty"`
}

// HandedEvidence is one audit row behind a handed-over blocker.
type HandedEvidence struct {
	ID         string    `json:"id"`
	At         time.Time `json:"at"`
	Kind       string    `json:"kind"`
	Capability string    `json:"capability,omitempty"`
	Reason     string    `json:"reason"`
}

const (
	// handedEvidenceRows is how many rows a blocker carries at most.
	handedEvidenceRows = 5
	// handedEvidenceReasonBytes is how much of a row's reason is kept, the
	// cut mark not counted.
	handedEvidenceReasonBytes = 300
	// handedEvidenceCut ends a reason that was cut.
	handedEvidenceCut = "…[cut]"
)

// filed reports whether an entry filed for the kind covers all its evidence.
func (h HandedBlocker) filed() bool {
	return h.FiledThrough != nil && !h.FiledThrough.Before(h.EvidenceAt)
}

// backlogEntryMarker starts the one line a backlog pull request's description
// carries per kind it files: "Karakuri-Backlog-Entry: kind=<kind>
// evidence=<RFC 3339 time>", and optionally " entry=EB-NNN", the ID of the
// entry it files. The observation hands the pass the line.
const backlogEntryMarker = "Karakuri-Backlog-Entry:"

func backlogEntryLine(kind string, evidence time.Time) string {
	return fmt.Sprintf("%s kind=%s evidence=%s", backlogEntryMarker, kind, evidence.UTC().Format(time.RFC3339))
}

// NewHandedBlockersEnvironment observes the handovers on the reconcile states
// read returns, and reads from vc which of them the backlog stream already
// filed. builtFrom is the commit the running server was built from, "" when
// unknown.
func NewHandedBlockersEnvironment(id environment.EnvironmentID, read func(context.Context) ([]reconcile.State, error), vc versioncontrol.VersionControlAdapter, builtFrom string) environment.Environment {
	return &handedBlockersEnv{id: id, read: read, vc: vc, builtFrom: builtFrom}
}

// filedEntry is one marker line that names the backlog entry it filed.
type filedEntry struct {
	kind, entry string
	at          time.Time
}

// backlogFilings reads, from the description of each of the engineering
// backlog stream's own pull requests, the newest evidence time its marker
// line covers per kind, and every line that names an entry. A pull request
// counts when its branch is the stream's and an own author opened it, whether
// open, merged, or closed unmerged by the
// owner (an answer too, until new evidence comes): a stranger's pull request,
// whatever its branch, never retires a handover. A list the forge cannot read
// is an error, never "nothing filed".
func backlogFilings(ctx context.Context, vc versioncontrol.VersionControlAdapter) (map[string]time.Time, []filedEntry, error) {
	if vc == nil || !vc.Active() {
		return nil, nil, errors.New("no version control adapter is bound to read the backlog pull requests from")
	}
	// The whole history: an entry's first filing may be old.
	var pulls []versioncontrol.PRSummary
	for _, pattern := range backlogBranches {
		from, err := vc.ListPRsFrom(ctx, "", strings.TrimSuffix(pattern, "*"))
		if err != nil {
			return nil, nil, fmt.Errorf("pull requests: %w", err)
		}
		pulls = append(pulls, from...)
	}
	filings := map[string]time.Time{}
	var entries []filedEntry
	for _, pr := range pulls {
		if !pr.OwnAuthor || branchStream(pr.HeadBranch) != engineeringBacklogTemplateID {
			continue
		}
		for _, line := range strings.Split(pr.Body, "\n") {
			kind, at, entry, ok := parseBacklogEntryLine(strings.TrimSpace(line))
			if !ok {
				continue
			}
			if at.After(filings[kind]) {
				filings[kind] = at
			}
			if entry != "" {
				entries = append(entries, filedEntry{kind: kind, entry: entry, at: at})
			}
		}
	}
	return filings, entries, nil
}

// parseBacklogEntryLine reads one marker line; any other line is not one. The
// entry is "" when the line names none, or names no backlog ID.
func parseBacklogEntryLine(line string) (kind string, at time.Time, entry string, ok bool) {
	rest, ok := strings.CutPrefix(line, backlogEntryMarker+" kind=")
	if !ok {
		return "", time.Time{}, "", false
	}
	kind, evidence, ok := strings.Cut(rest, " evidence=")
	if !ok || kind == "" {
		return "", time.Time{}, "", false
	}
	evidence, entry, _ = strings.Cut(evidence, " entry=")
	at, err := time.Parse(time.RFC3339, evidence)
	if err != nil {
		return "", time.Time{}, "", false
	}
	if !backlogID.MatchString(entry) {
		entry = ""
	}
	return kind, at.UTC(), entry, true
}

// resolvedHandovers is, per handed-over kind, the evidence time covered by the
// newest of its backlog entries that are Completed both on main and in the
// roadmap of the commit the running server was built from. An entry covers only
// what it was first filed with, the earliest of its marker lines: evidence added
// to it later, when the blocker came back, is no new fix. So evidence added
// while the entry was still Planned takes a new filing or a person to resolve.
// The roadmaps are read only when
// a handed-over kind has a filing that names an entry. An unknown commit or a
// roadmap that cannot be read resolves nothing and is an error, with its cause:
// which of the three readings failed.
func (e *handedBlockersEnv) resolvedHandovers(ctx context.Context, handed []HandedBlocker, entries []filedEntry) (map[string]time.Time, resolveCause, error) {
	isHanded := map[string]bool{}
	for _, h := range handed {
		isHanded[h.Kind] = true
	}
	entries = slices.DeleteFunc(entries, func(f filedEntry) bool { return !isHanded[f.kind] })
	resolved := map[string]time.Time{}
	if len(entries) == 0 {
		return resolved, "", nil
	}
	if e.builtFrom == "" {
		return resolved, causeUnknownCommit, errors.New("the commit the running server was built from is unknown")
	}
	onMain, err := readMainRoadmap(e.vc)(ctx)
	if err != nil {
		return resolved, causeMainRoadmap, fmt.Errorf("main's roadmap could not be read: %w", err)
	}
	inBuild, err := e.vc.FileAt(ctx, "", e.builtFrom, "docs/roadmap.md")
	if err != nil {
		return resolved, causeBuildRoadmap, fmt.Errorf("the roadmap at the running commit %s could not be read: %w", e.builtFrom, err)
	}
	done, built := completedEntries(onMain), completedEntries(inBuild)
	type filing struct{ kind, entry string }
	first := map[filing]time.Time{}
	for _, f := range entries {
		key := filing{f.kind, f.entry}
		if at, ok := first[key]; !ok || f.at.Before(at) {
			first[key] = f.at
		}
	}
	for key, at := range first {
		if done[key.entry] && built[key.entry] && at.After(resolved[key.kind]) {
			resolved[key.kind] = at
		}
	}
	return resolved, "", nil
}

// readTwinHandovers reads the reconcile states of the twin's standing
// objectives from the store: another twin's handovers are not this backlog's
// to file. An objective declared but not yet reconciled has no state and adds
// nothing; any other read error is returned, so the environment is blind.
func readTwinHandovers(store storage.StorageAdapter, twinID string) func(context.Context) ([]reconcile.State, error) {
	return func(ctx context.Context) ([]reconcile.State, error) {
		objs, err := store.ListObjectives(ctx, storage.ObjectiveFilter{TwinID: twinID, Mode: string(objective.ModeStanding)})
		if err != nil {
			return nil, err
		}
		var states []reconcile.State
		for _, o := range objs {
			st, err := store.GetReconcileState(ctx, o.ID)
			if errors.Is(err, coreerrors.ErrNotFound) {
				continue
			}
			if err != nil {
				return nil, err
			}
			states = append(states, st)
		}
		return states, nil
	}
}

// resolveCause is which reading kept a handover from being read as resolved.
type resolveCause string

const (
	causeUnknownCommit resolveCause = "unknown commit"
	causeMainRoadmap   resolveCause = "main's roadmap"
	causeBuildRoadmap  resolveCause = "the running commit's roadmap"
)

// loggedResolveErrors holds the causes already logged: an environment is built
// and sensed over and over, and each cause is worth one line. Keyed on the
// cause and not the error, whose text may differ on every read.
var loggedResolveErrors sync.Map

type handedBlockersEnv struct {
	id   environment.EnvironmentID
	read func(context.Context) ([]reconcile.State, error)
	vc   versioncontrol.VersionControlAdapter
	// builtFrom is the commit the running server was built from, "" when
	// unknown.
	builtFrom string
	// listEvents and getEvent read the audit rows the evidence is taken from,
	// both nil for an environment that is handed none: it says nothing about
	// audit rows. They are those two reads and not the store: the store can
	// save an objective, and no environment the loop executes through may reach
	// a criterion writer. redact takes the configured secrets out of a row's
	// reason.
	listEvents func(context.Context, storage.ToolEventFilter) ([]storage.ToolEvent, error)
	getEvent   func(context.Context, string) (storage.ToolEvent, error)
	redact     *redactor
}

func (e *handedBlockersEnv) ID() environment.EnvironmentID { return e.id }
func (e *handedBlockersEnv) Domain() string                { return "software" }

// Observe lists the handed-over blockers, one per kind and sorted by kind, the
// lines that tell the backlog pass what to file, and has_work when there is
// any: a kind with no entry filed, or with evidence newer than its entry. The
// forge is read only when something is handed over. States or pull requests
// or audit rows that cannot be read are an error, never "nothing to file".
//
// handovers_resolved says which kinds' entries are Completed on main and in the
// running build (Phase 40 step 14d); when that cannot be told,
// handovers_resolved_error says why. Neither moves the version.
//
// The diagnoses are the deployment's own agents' reasoning, and of the pull
// requests only a handed kind, a time and an entry ID are kept, so the
// observation is the operator's unless an audit row it carries may hold outside
// text (EB-020). The rows stay out of the version, or the stream's own would
// wake it.
func (e *handedBlockersEnv) Observe(ctx context.Context, _ environment.ObservationQuery) (environment.Observation, error) {
	if e.read == nil {
		return environment.Observation{}, errors.New("no source for the reconcile states is bound")
	}
	states, err := e.read(ctx)
	if err != nil {
		return environment.Observation{}, fmt.Errorf("the handed-over blockers could not be read: %w", err)
	}
	handed := handedBlockers(states)
	var entries []filedEntry
	if len(handed) > 0 {
		var filings map[string]time.Time
		filings, entries, err = backlogFilings(ctx, e.vc)
		if err != nil {
			return environment.Observation{}, fmt.Errorf("the backlog entries filed for the handed-over blockers could not be read: %w", err)
		}
		for i := range handed {
			if at, ok := filings[handed[i].Kind]; ok {
				handed[i].FiledThrough = &at
			}
		}
	}
	raw, err := json.Marshal(handed)
	if err != nil {
		return environment.Observation{}, fmt.Errorf("the handed-over blockers could not be hashed: %w", err)
	}
	var trust environment.Trust
	// evidence holds, per kind still to file, the sentence on its audit rows.
	evidence := map[string]string{}
	for i := range handed {
		if e.listEvents == nil || handed[i].filed() {
			continue
		}
		rows, thirdParty, err := handedEvidence(ctx, e.listEvents, e.getEvent, e.redact, handed[i])
		if err != nil {
			return environment.Observation{}, fmt.Errorf("the audit rows behind the handed-over blockers could not be read: %w", err)
		}
		if thirdParty {
			trust = environment.TrustThirdParty
		}
		handed[i].Evidence = rows
		evidence[handed[i].Kind] = evidenceSentence(rows)
	}
	lines := handedBlockerLines(handed, evidence)
	sum := sha256.Sum256(raw)
	state := map[string]any{
		"handed_blockers":       handed,
		"handed_blockers_lines": lines,
		"has_work":              len(lines) > 0,
	}
	resolved, cause, err := e.resolvedHandovers(ctx, handed, entries)
	if err != nil {
		reason := err.Error()
		state["handovers_resolved_error"] = reason
		if _, logged := loggedResolveErrors.LoadOrStore(cause, true); !logged {
			slog.Warn("no handed-over blocker can be read as resolved", "reason", reason)
		}
	}
	state["handovers_resolved"] = resolved
	return environment.Observation{
		EnvID:     e.id,
		State:     state,
		Trust:     trust,
		Version:   hex.EncodeToString(sum[:])[:16],
		Timestamp: time.Now().UTC(),
	}, nil
}

// handedBlockers groups the states' handovers by kind, sorted by kind.
func handedBlockers(states []reconcile.State) []HandedBlocker {
	byKind := map[string]*HandedBlocker{}
	streams := map[string]map[string]bool{}
	subjects := map[string]map[string]bool{}
	checks := map[string]map[string]bool{}
	for _, st := range states {
		for _, h := range st.Handovers {
			kind := string(h.Kind)
			hb, ok := byKind[kind]
			if !ok {
				hb = &HandedBlocker{Kind: kind}
				byKind[kind] = hb
				streams[kind] = map[string]bool{}
				subjects[kind] = map[string]bool{}
				checks[kind] = map[string]bool{}
			}
			streams[kind][string(st.ObjectiveID)] = true
			if h.Subject != "" {
				subjects[kind][h.Subject] = true
			}
			if hb.Diagnosis == "" {
				hb.Diagnosis = ownDiagnosis(h)
			}
			for _, c := range h.Checks {
				checks[kind][c] = true
			}
			hb.Attempts = append(hb.Attempts, h.Attempts...)
			hb.Occurrences += len(h.Cleared)
			hb.EvidenceAt = latest(hb.EvidenceAt, h.At)
			for _, a := range h.Attempts {
				hb.EvidenceAt = latest(hb.EvidenceAt, a.At)
			}
			for _, c := range h.Cleared {
				hb.EvidenceAt = latest(hb.EvidenceAt, c)
			}
		}
	}
	out := make([]HandedBlocker, 0, len(byKind))
	for kind, hb := range byKind {
		hb.Streams = sortedKeys(streams[kind])
		hb.Subjects = sortedKeys(subjects[kind])
		if len(checks[kind]) > 0 {
			onMain := reconcile.FailsOnMainDiagnosis(sortedKeys(checks[kind]))
			if hb.Diagnosis != "" {
				onMain = hb.Diagnosis + "; " + onMain
			}
			hb.Diagnosis = onMain
		}
		sort.SliceStable(hb.Attempts, func(i, j int) bool { return hb.Attempts[i].At.Before(hb.Attempts[j].At) })
		out = append(out, *hb)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Kind < out[j].Kind })
	return out
}

// ownDiagnosis is a handover's diagnosis without the checks of main it ends
// with, which handedBlockers names once for all the streams of the kind.
func ownDiagnosis(h reconcile.Handover) string {
	if len(h.Checks) == 0 {
		return h.Diagnosis
	}
	own := strings.TrimSuffix(h.Diagnosis, reconcile.FailsOnMainDiagnosis(h.Checks))
	return strings.TrimSuffix(own, "; ")
}

// latest is the later of a and b, b in UTC to the second, the precision the
// marker line carries.
func latest(a, b time.Time) time.Time {
	b = b.UTC().Truncate(time.Second)
	if b.After(a) {
		return b
	}
	return a
}

func sortedKeys(set map[string]bool) []string {
	keys := make([]string, 0, len(set))
	for k := range set {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// handedBlockerLines are what the planner reads: for each kind, file one
// Engineering Backlog entry, or add to the one already filed while main's
// roadmap does not read it Completed, with all the evidence, propose the change
// to the brief, the template or the code that would stop the blocker, and put
// the marker line in the pull request's description. Only a kind with no entry, or with evidence newer than its
// entry, has a line: a filed kind is the owner's turn.
func handedBlockerLines(handed []HandedBlocker, evidence map[string]string) []string {
	lines := make([]string, 0, len(handed))
	for _, h := range handed {
		if h.filed() {
			continue
		}
		var b strings.Builder
		fmt.Fprintf(&b, "Blocker kind %s, handed over by %s, about %s: file one Engineering Backlog entry for it, "+
			"or add this evidence to the entry already filed for the kind (file a new one when that entry is Completed in docs/roadmap.md on main), and propose the change to the stream brief, the template or the code that removes it.",
			h.Kind, strings.Join(h.Streams, ", "), strings.Join(h.Subjects, ", "))
		if h.Kind == string(reconcile.BlockerWaitingDraft) {
			b.WriteString(" It is a draft pull request that waits for a person, and nothing was tried on it.")
		}
		if h.Diagnosis != "" {
			fmt.Fprintf(&b, " Diagnosis: %s.", h.Diagnosis)
		}
		if h.Occurrences > 0 {
			fmt.Fprintf(&b, " Cleared and came back %d time(s).", h.Occurrences)
		}
		for i, a := range h.Attempts {
			fmt.Fprintf(&b, " Attempt %d (loop %s, %s): tried %q", i+1, a.LoopID, a.At.UTC().Format(time.RFC3339), a.Remedy)
			if len(a.AuditRows) > 0 {
				fmt.Fprintf(&b, ", audit rows %s", strings.Join(a.AuditRows, ", "))
			}
			b.WriteString(".")
		}
		b.WriteString(evidence[h.Kind])
		if h.FiledThrough != nil {
			fmt.Fprintf(&b, " The entry filed for it covers the evidence up to %s: add what came since to that entry, or file a new one when it is Completed in docs/roadmap.md on main.", h.FiledThrough.Format(time.RFC3339))
		}
		fmt.Fprintf(&b, " Put this line in the pull request's description, with EB-NNN replaced by the ID of the entry you file or add to: %s entry=EB-NNN",
			backlogEntryLine(h.Kind, h.EvidenceAt))
		lines = append(lines, b.String())
	}
	return lines
}

func (e *handedBlockersEnv) Act(_ context.Context, a environment.Action) (environment.ActionResult, error) {
	return environment.ActionResult{Success: false, Error: fmt.Sprintf("%s: the handed-blockers environment only observes", a.CapabilityID)}, nil
}

func (e *handedBlockersEnv) Subscribe(context.Context, environment.EventFilter) (<-chan environment.EnvironmentEvent, error) {
	return nil, nil
}

// Snapshot has an empty SHA when Observe could not read (AGENTS.md rule 10).
func (e *handedBlockersEnv) Snapshot(ctx context.Context) (environment.EnvironmentSnapshot, error) {
	obs, err := e.Observe(ctx, environment.ObservationQuery{})
	if err != nil {
		return environment.EnvironmentSnapshot{EnvID: e.id}, nil
	}
	return environment.EnvironmentSnapshot{SHA: obs.Version, EnvID: e.id, State: obs.State, Timestamp: obs.Timestamp}, nil
}
