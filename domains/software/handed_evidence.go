package software

// The audit rows behind a handed-over blocker (EB-020). The backlog stream's
// agent has no krk session, on purpose, so the server reads the audit log and
// hands it the newest rows.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/bsenel/karakuri/internal/core/environment"
	coreerrors "github.com/bsenel/karakuri/internal/core/errors"
	"github.com/bsenel/karakuri/internal/core/reconcile"
	"github.com/bsenel/karakuri/internal/platform/storage"
)

// handedEvidenceWindow is how many rows one query reads before the ones that
// explain nothing (a pass that ended well, another kind of refusal) are dropped;
// a row of that query older than the window is not found. It is also how many
// rows the attempts name are read by ID.
const handedEvidenceWindow = 100

// handedEvidence reads the rows behind h from the objectives that handed it
// over, keeping those of the blocker's own kind before any other so that newer
// rows do not push out the one that says why. It returns them newest first and
// reports whether any of them may carry text somebody outside the deployment
// wrote. secrets are taken out of a reason before it is cut: the pack's
// redactor cannot match half a secret.
func handedEvidence(ctx context.Context, listEvents func(context.Context, storage.ToolEventFilter) ([]storage.ToolEvent, error), getEvent func(context.Context, string) (storage.ToolEvent, error), secrets *redactor, h HandedBlocker) ([]HandedEvidence, bool, error) {
	var found []storage.ToolEvent
	// The rows of the kind that states this blocker's reason, when one does.
	var kind string
	var explains func(storage.ToolEvent) bool
	switch reconcile.BlockerKind(h.Kind) {
	case reconcile.BlockerPlanRefused:
		kind, explains = storage.ToolEventRefusal, func(e storage.ToolEvent) bool { return e.Capability == "" }
	case reconcile.BlockerPushedRefsViolation:
		kind, explains = storage.ToolEventRefusal, func(e storage.ToolEvent) bool { return e.Capability != "" }
	case reconcile.BlockerPlanError:
		kind, explains = storage.ToolEventRunEnd, func(e storage.ToolEvent) bool { return !e.Success }
	}
	if kind != "" {
		rows, err := listEvents(ctx, storage.ToolEventFilter{ObjectiveIDs: h.Streams, Kind: kind, Limit: handedEvidenceWindow})
		if err != nil {
			return nil, false, err
		}
		for _, row := range rows {
			if explains(row) {
				found = append(found, row)
			}
		}
	}
	// The rows the attempts name, newest attempt first and last row first. A
	// row that is gone, or is of an objective that did not hand the blocker
	// over, is left out.
	read := map[string]bool{}
	for i := len(h.Attempts) - 1; i >= 0; i-- {
		ids := h.Attempts[i].AuditRows
		for j := len(ids) - 1; j >= 0 && len(read) < handedEvidenceWindow; j-- {
			if read[ids[j]] {
				continue
			}
			read[ids[j]] = true
			row, err := getEvent(ctx, ids[j])
			if errors.Is(err, coreerrors.ErrNotFound) {
				continue
			}
			if err != nil {
				return nil, false, err
			}
			if slices.Contains(h.Streams, row.ObjectiveID) {
				found = append(found, row)
			}
		}
	}
	newer := func(at time.Time, id string, thanAt time.Time, thanID string) bool {
		if !at.Equal(thanAt) {
			return at.After(thanAt)
		}
		return id > thanID
	}
	own := func(row storage.ToolEvent) bool { return explains != nil && row.Kind == kind && explains(row) }
	sort.Slice(found, func(i, j int) bool {
		if own(found[i]) != own(found[j]) {
			return own(found[i])
		}
		return newer(found[i].CreatedAt, found[i].ID, found[j].CreatedAt, found[j].ID)
	})

	var out []HandedEvidence
	thirdParty := false
	seen := map[string]bool{}
	for _, row := range found {
		reason := auditReason(row)
		if reason == "" || seen[row.ID] {
			continue
		}
		seen[row.ID] = true
		out = append(out, HandedEvidence{
			ID: row.ID, At: row.CreatedAt.UTC(), Kind: row.Kind, Capability: row.Capability,
			Reason: cutReason(secrets.text(reason)),
		})
		thirdParty = thirdParty || !ownText(row)
		if len(out) == handedEvidenceRows {
			break
		}
	}
	sort.Slice(out, func(i, j int) bool { return newer(out[i].At, out[i].ID, out[j].At, out[j].ID) })
	return out, thirdParty, nil
}

// auditReason is why a row says something failed: its escalation reason, else
// the error of its payload (a run's end) or of its action's result.
func auditReason(row storage.ToolEvent) string {
	if row.EscalationReason != "" {
		return row.EscalationReason
	}
	var payload struct {
		Error  string                   `json:"error"`
		Result environment.ActionResult `json:"result"`
	}
	// A payload that does not parse states no reason.
	if err := json.Unmarshal([]byte(row.PayloadJSON), &payload); err != nil {
		return ""
	}
	if payload.Error != "" {
		return payload.Error
	}
	return payload.Result.Error
}

// ownText reports that a row says its text is the deployment's own: its
// payload lists the third-party sources read, and lists none. A row that does
// not say is not taken to be, and null does not say: rows were stored with null
// both by runs that read nothing outside and by restored ones that had.
func ownText(row storage.ToolEvent) bool {
	var payload map[string]json.RawMessage
	if err := json.Unmarshal([]byte(row.PayloadJSON), &payload); err != nil {
		return false
	}
	raw, ok := payload["third_party_sources"]
	if !ok {
		return false
	}
	var sources []string
	// A null leaves the slice nil; [] makes it empty and not nil.
	return json.Unmarshal(raw, &sources) == nil && sources != nil && len(sources) == 0
}

// cutReason keeps at most handedEvidenceReasonBytes of a reason, whole runes.
func cutReason(reason string) string {
	if len(reason) <= handedEvidenceReasonBytes {
		return reason
	}
	end := handedEvidenceReasonBytes
	for end > 0 && !utf8.RuneStart(reason[end]) {
		end--
	}
	return reason[:end] + handedEvidenceCut
}

// evidenceSentence is what a blocker's line says of its audit rows. A reason's
// line breaks are flattened, so no row can start a line of its own.
func evidenceSentence(rows []HandedEvidence) string {
	const noSession = "do not run krk: you have no session."
	if len(rows) == 0 {
		return " In the audit log no audit row was found for it; " + noSession
	}
	flat := strings.NewReplacer("\r", " ", "\n", " ")
	var b strings.Builder
	b.WriteString(" Audit rows behind it, newest first:")
	for _, r := range rows {
		capability := ""
		if r.Capability != "" {
			capability = ", " + r.Capability
		}
		fmt.Fprintf(&b, " [%s, %s, %s%s: %s]", r.ID, r.At.Format(time.RFC3339), r.Kind, capability, flat.Replace(r.Reason))
	}
	b.WriteString(" Cite each row's ID with a short summary of its reason, not the whole error text, as your evidence: " +
		"the entry is published in docs/roadmap.md; " + noSession)
	return b.String()
}
