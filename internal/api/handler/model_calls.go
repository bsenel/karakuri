package handler

import (
	"context"
	"net/http"

	"github.com/bsenel/karakuri/auth"
	karakuriauth "github.com/bsenel/karakuri/internal/auth"
	coreagent "github.com/bsenel/karakuri/internal/core/agent"
	"github.com/bsenel/karakuri/internal/platform/storage"
)

// ModelCallHandler serves the sums of the server's model call records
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
	writeJSON(w, modelCallReport(rows))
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
