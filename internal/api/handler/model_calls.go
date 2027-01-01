package handler

import (
	"context"
	"net/http"
	"time"

	"github.com/bsenel/karakuri/auth"
	karakuriauth "github.com/bsenel/karakuri/internal/auth"
	coreagent "github.com/bsenel/karakuri/internal/core/agent"
	"github.com/bsenel/karakuri/internal/platform/storage"
)

// ModelCallHandler serves the sums of the model call records
// (Phase 54 step 1a).
type ModelCallHandler struct {
	Store  storage.StorageAdapter
	Scopes karakuriauth.ScopeAuthorizer
}

// Sums answers what the model calls were for, by kind and in total, counting
// only what the caller may see.
//
// GET /api/v1/cost/calls?since=…&until=…&objective=…
func (h *ModelCallHandler) Sums(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	filter := coreagent.ModelCallFilter{ObjectiveID: query.Get("objective")}
	var err error
	if filter.Since, err = parseOptionalTime(query.Get("since")); err != nil {
		authError(w, http.StatusBadRequest, "bad_request", "since: "+err.Error())
		return
	}
	if filter.Until, err = parseOptionalTime(query.Get("until")); err != nil {
		authError(w, http.StatusBadRequest, "bad_request", "until: "+err.Error())
		return
	}
	// The two sums are separate reads: one fixed end keeps a call recorded
	// between them out of both.
	if filter.Until.IsZero() {
		filter.Until = time.Now()
	}
	principal, _ := auth.PrincipalFromContext(r.Context())
	if filter.ObjectiveIDs, err = h.visibleObjectives(r.Context(), principal.ID); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	rows, err := h.Store.SumModelCalls(r.Context(), filter)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	idle, err := h.Store.SumIdleModelCalls(r.Context(), filter)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	report := modelCallReport(rows)
	report.IdleShare = idleShare(report, idle)
	writeJSON(w, report)
}

// visibleObjectives is the objectives of the twins the principal may read,
// explicit denies left out. GET /cost differs: it ignores denies and filters on
// spend labels and subjects, not on objectives. Nil means the read is not
// narrowed to some twins; an empty set means no calls may be seen.
func (h *ModelCallHandler) visibleObjectives(ctx context.Context, principalID string) ([]string, error) {
	visible, hidden, err := karakuriauth.ListFor(ctx, h.Scopes, principalID, karakuriauth.ActionTwinRead, "twin")
	if err != nil {
		return nil, err
	}
	if visible == nil && len(hidden.IDs) == 0 && len(hidden.Labels) == 0 && len(hidden.LabelPrefixes) == 0 {
		return nil, nil
	}
	twins, err := h.Store.ListTwins(ctx, storage.TwinFilter{Visible: visible, Hidden: hidden})
	if err != nil {
		return nil, err
	}
	ids := []string{}
	for _, t := range twins {
		objectives, err := h.Store.ListObjectives(ctx, storage.ObjectiveFilter{TwinID: string(t.ID)})
		if err != nil {
			return nil, err
		}
		for _, o := range objectives {
			ids = append(ids, string(o.ID))
		}
	}
	return ids, nil
}

// modelCallReport puts the total beside the rows.
func modelCallReport(rows []coreagent.ModelCallSum) coreagent.ModelCallReport {
	report := coreagent.ModelCallReport{Kinds: []coreagent.ModelCallSum{}}
	total := &report.Total
	for _, row := range rows {
		report.Kinds = append(report.Kinds, row)
		total.Calls += row.Calls
		total.Failed += row.Failed
		total.SystemBytes += row.SystemBytes
		total.UserBytes += row.UserBytes
		addTokens(&total.InputTokens, row.InputTokens)
		addTokens(&total.CacheReadTokens, row.CacheReadTokens)
		addTokens(&total.CacheWriteTokens, row.CacheWriteTokens)
		addTokens(&total.OutputTokens, row.OutputTokens)
	}
	return report
}

// idleShare is the idle calls' part of the report's total, per token type.
func idleShare(report coreagent.ModelCallReport, idle coreagent.ModelCallTotals) coreagent.ModelCallIdleShare {
	var runs coreagent.ModelCallTotals // the coding agent runs, zero when none
	for _, row := range report.Kinds {
		if row.Kind == coreagent.CallCodingAgent {
			runs = row.ModelCallTotals
		}
	}
	share := func(all, idleSum, agent coreagent.ModelCallTokenSum) coreagent.ModelCallTokenShare {
		out := coreagent.ModelCallTokenShare{
			IdleTokens: idleSum.Sum, UnknownCalls: all.UnknownCalls, UnknownCodingAgentRuns: agent.UnknownCalls,
		}
		switch {
		// A share of the server calls alone must never be offered.
		case runs.Calls > 0 && agent.Sum == nil:
			out.Reason = "coding agent usage is unknown"
		case all.Sum == nil:
			out.Reason = "no recorded call reported it"
		case *all.Sum == 0:
			out.Reason = "the calls reported 0 tokens in total"
		case idle.Calls > 0 && idleSum.Sum == nil:
			out.Reason = "no idle call reported it"
		default:
			var tokens int64 // 0 when there is no idle call
			if idleSum.Sum != nil {
				tokens = *idleSum.Sum
			}
			part := float64(tokens) / float64(*all.Sum)
			out.IdleTokens, out.Share = &tokens, &part
		}
		return out
	}
	total := report.Total
	return coreagent.ModelCallIdleShare{
		InputTokens:      share(total.InputTokens, idle.InputTokens, runs.InputTokens),
		CacheReadTokens:  share(total.CacheReadTokens, idle.CacheReadTokens, runs.CacheReadTokens),
		CacheWriteTokens: share(total.CacheWriteTokens, idle.CacheWriteTokens, runs.CacheWriteTokens),
		OutputTokens:     share(total.OutputTokens, idle.OutputTokens, runs.OutputTokens),
	}
}

// addTokens keeps the sum nil until some call reported a count.
func addTokens(total *coreagent.ModelCallTokenSum, row coreagent.ModelCallTokenSum) {
	total.UnknownCalls += row.UnknownCalls
	if row.Sum == nil {
		return
	}
	sum := *row.Sum
	if total.Sum != nil {
		sum += *total.Sum
	}
	total.Sum = &sum
}
