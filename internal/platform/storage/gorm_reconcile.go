package storage

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"gorm.io/gorm"

	"github.com/bsenel/karakuri/internal/core/digest"
	coreerrors "github.com/bsenel/karakuri/internal/core/errors"
	"github.com/bsenel/karakuri/internal/core/objective"
	"github.com/bsenel/karakuri/internal/core/reconcile"
	"github.com/bsenel/karakuri/internal/platform/db/schema"
)

// ── Reconcile state (Phase 20) ────────────────────────────────────────────

func (s *GORMStorage) SaveReconcileState(ctx context.Context, st reconcile.State) error {
	convJ, _ := json.Marshal(st.Converged)
	return s.db.WithContext(ctx).Save(&schema.ReconcileStateModel{
		ObjectiveID:  string(st.ObjectiveID),
		TwinID:       st.TwinID,
		Phase:        string(st.Phase),
		Paused:       st.Paused,
		PausedReason: st.PausedReason,
		PausedBy:     st.PausedBy,
		PausedAt:     st.PausedAt,

		NextDueAt:       st.NextDueAt,
		NextSenseAt:     st.NextSenseAt,
		NextReconcileAt: st.NextReconcileAt,

		ConvergedJSON:   string(convJ),
		LastConvergedAt: st.LastConvergedAt,

		LastRunAt:        st.LastRunAt,
		LastReconciledAt: st.LastReconciledAt,
		LastTrigger:      string(st.LastTrigger),
		LastOutcomeID:    st.LastOutcomeID,
		LastError:        st.LastError,
		ActiveLoopID:     st.ActiveLoopID,

		CriteriaMet:         st.CriteriaMet,
		ScoreStreak:         st.ScoreStreak,
		ConsecutiveFailures: st.ConsecutiveFailures,
		SustainJSON:         jsonArray(st.Sustain),
		BlockersJSON:        jsonArray(st.Blockers),
		HandoversJSON:       jsonArray(st.Handovers),
		ClearsJSON:          jsonArray(st.Clears),
		BranchSHA:           st.TipSHA,
		StalledPasses:       st.StalledPasses,

		Autonomy:  string(st.Autonomy),
		CleanRuns: st.CleanRuns,

		Holder:     st.Holder,
		LeaseUntil: st.LeaseUntil,
	}).Error
}

func (s *GORMStorage) GetReconcileState(ctx context.Context, objectiveID objective.ObjectiveID) (reconcile.State, error) {
	var m schema.ReconcileStateModel
	if err := s.db.WithContext(ctx).First(&m, "objective_id = ?", string(objectiveID)).Error; err != nil {
		// "No such row" and "the database is unreachable" are opposite
		// answers, and callers decide whether to create a fresh state from
		// this error. Translating only the first keeps a transient outage
		// from reading as an objective that has never been seen before.
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return reconcile.State{}, coreerrors.ErrNotFound
		}
		return reconcile.State{}, err
	}
	return reconcileStateFromModel(m), nil
}

func (s *GORMStorage) DeleteReconcileState(ctx context.Context, objectiveID objective.ObjectiveID) error {
	return s.db.WithContext(ctx).
		Delete(&schema.ReconcileStateModel{}, "objective_id = ?", string(objectiveID)).Error
}

func (s *GORMStorage) ListReconcileStateIDs(ctx context.Context) ([]objective.ObjectiveID, error) {
	var ids []string
	if err := s.db.WithContext(ctx).
		Model(&schema.ReconcileStateModel{}).
		Pluck("objective_id", &ids).Error; err != nil {
		return nil, err
	}
	out := make([]objective.ObjectiveID, 0, len(ids))
	for _, id := range ids {
		out = append(out, objective.ObjectiveID(id))
	}
	return out, nil
}

// ListDueReconcileStates is the supervisor's tick query.
//
// The lease predicate is part of the WHERE rather than a filter applied after
// reading, so a replica does not spend its tick budget pulling back rows it
// cannot have. Rows this replica already holds are included: a claim it took
// and did not finish is exactly the work it should pick up again.
//
// Ordered by due time so that when the limit bites, the most overdue objectives
// are the ones that run. Without the ordering a backlog would be worked in
// primary-key order, and one objective could sit unattended indefinitely while
// alphabetically earlier neighbours were serviced every tick.
func (s *GORMStorage) ListDueReconcileStates(ctx context.Context, holder string, now time.Time, limit int) ([]reconcile.State, error) {
	if limit <= 0 {
		limit = 100
	}
	var models []schema.ReconcileStateModel
	err := s.db.WithContext(ctx).
		Where("paused = ?", false).
		Where("next_due_at IS NOT NULL AND next_due_at <= ?", now.UTC()).
		Where("lease_until IS NULL OR lease_until <= ? OR holder = ?", now.UTC(), holder).
		Order("next_due_at ASC").
		Limit(limit).
		Find(&models).Error
	if err != nil {
		return nil, err
	}
	out := make([]reconcile.State, len(models))
	for i, m := range models {
		out[i] = reconcileStateFromModel(m)
	}
	return out, nil
}

// PostponeReconcileState is a conditional UPDATE of the schedule columns, not a
// Save: a caller holding a row read earlier must not write it back over a pause.
func (s *GORMStorage) PostponeReconcileState(ctx context.Context, objectiveID objective.ObjectiveID, holder string, now, until time.Time, reconcileAt *time.Time) (bool, error) {
	columns := map[string]any{"next_due_at": until.UTC(), "updated_at": now.UTC()}
	if reconcileAt != nil {
		columns["next_reconcile_at"] = reconcileAt.UTC()
	}
	res := s.db.WithContext(ctx).
		Model(&schema.ReconcileStateModel{}).
		Where("objective_id = ? AND paused = ?", string(objectiveID), false).
		Where("lease_until IS NULL OR lease_until <= ? OR holder = ?", now.UTC(), holder).
		Updates(columns)
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected == 1, nil
}

// SetReconcileStateHeld is a conditional UPDATE for the reason
// PostponeReconcileState is one. A live lease of any holder is a running pass,
// this replica's own included.
func (s *GORMStorage) SetReconcileStateHeld(ctx context.Context, objectiveID objective.ObjectiveID, now time.Time, blockers []reconcile.Blocker) (bool, error) {
	res := s.db.WithContext(ctx).
		Model(&schema.ReconcileStateModel{}).
		Where("objective_id = ? AND paused = ? AND active_loop_id = ?", string(objectiveID), false, "").
		Where("lease_until IS NULL OR lease_until <= ?", now.UTC()).
		Updates(map[string]any{
			"phase":         string(reconcile.PhaseIdle),
			"blockers_json": jsonArray(blockers),
			"updated_at":    now.UTC(),
		})
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected == 1, nil
}

// UpdateStoppedReconcileState is a conditional UPDATE. The blockers are
// compared as stored: every pause drops the stopped mark from them, one that
// names nobody included.
func (s *GORMStorage) UpdateStoppedReconcileState(ctx context.Context, read []reconcile.Blocker, next reconcile.State, holder string, now time.Time) (bool, error) {
	res := s.db.WithContext(ctx).
		Model(&schema.ReconcileStateModel{}).
		Where("objective_id = ? AND paused = ? AND paused_by = ?", string(next.ObjectiveID), true, "").
		Where("blockers_json = ?", jsonArray(read)).
		Where("lease_until IS NULL OR lease_until <= ? OR holder = ?", now.UTC(), holder).
		Updates(map[string]any{
			"paused":            next.Paused,
			"paused_reason":     next.PausedReason,
			"paused_at":         next.PausedAt,
			"phase":             string(next.Phase),
			"next_due_at":       next.NextDueAt,
			"next_reconcile_at": next.NextReconcileAt,
			"blockers_json":     jsonArray(next.Blockers),
			"handovers_json":    jsonArray(next.Handovers),
			"clears_json":       jsonArray(next.Clears),
			"last_run_at":       next.LastRunAt,
			"updated_at":        now.UTC(),
		})
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected == 1, nil
}

// ClaimReconcileState is the whole of Karakuri's distributed coordination.
//
// One conditional UPDATE, one RowsAffected check. The database already
// serializes writes to a row, so whichever replica's statement lands first
// moves lease_until into the future and every other replica's WHERE clause
// stops matching. There is no lock to release and nothing to clean up after a
// crash: an expired lease is indistinguishable from an absent one.
//
// Re-claiming a lease this holder already has succeeds and extends it, which
// is what makes the resume-after-restart path work without a special case.
func (s *GORMStorage) ClaimReconcileState(ctx context.Context, objectiveID objective.ObjectiveID, holder string, now, until time.Time) (bool, error) {
	res := s.db.WithContext(ctx).
		Model(&schema.ReconcileStateModel{}).
		Where("objective_id = ?", string(objectiveID)).
		Where("lease_until IS NULL OR lease_until <= ? OR holder = ?", now.UTC(), holder).
		Updates(map[string]any{
			"holder":      holder,
			"lease_until": until.UTC(),
			"updated_at":  now.UTC(),
		})
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected == 1, nil
}

// RenewReconcileLease extends a claim mid-run. It requires the caller to still
// be the holder, and deliberately does not check expiry: a holder whose lease
// lapsed for a moment but whom nobody displaced should keep going rather than
// abandon a reconcile half-done. What it will not do is take a lease back from
// a replica that has already claimed it.
func (s *GORMStorage) RenewReconcileLease(ctx context.Context, objectiveID objective.ObjectiveID, holder string, now, until time.Time) (bool, error) {
	res := s.db.WithContext(ctx).
		Model(&schema.ReconcileStateModel{}).
		Where("objective_id = ? AND holder = ?", string(objectiveID), holder).
		Updates(map[string]any{
			"lease_until": until.UTC(),
			"updated_at":  now.UTC(),
		})
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected == 1, nil
}

// ReleaseReconcileLease drops a claim on the ordinary path. Scoped to the
// holder so a late release from a replica that was already displaced cannot
// unlock work somebody else is now doing.
func (s *GORMStorage) ReleaseReconcileLease(ctx context.Context, objectiveID objective.ObjectiveID, holder string) error {
	return s.db.WithContext(ctx).
		Model(&schema.ReconcileStateModel{}).
		Where("objective_id = ? AND holder = ?", string(objectiveID), holder).
		Updates(map[string]any{"holder": "", "lease_until": nil}).Error
}

func (s *GORMStorage) SaveReconcileOutcome(ctx context.Context, o reconcile.Outcome) error {
	driftJ, _ := json.Marshal(o.Drift)
	return s.db.WithContext(ctx).Save(&schema.ReconcileOutcomeModel{
		ID:             o.ID,
		ObjectiveID:    string(o.ObjectiveID),
		TwinID:         o.TwinID,
		Trigger:        string(o.Trigger),
		LoopID:         o.LoopID,
		DriftJSON:      string(driftJ),
		Autonomy:       string(o.Autonomy),
		CriteriaMet:    o.CriteriaMet,
		Converged:      o.Converged,
		Escalated:      o.Escalated,
		CheckpointID:   o.CheckpointID,
		Decision:       o.Decision,
		EscalatedAt:    o.EscalatedAt,
		Error:          o.Error,
		Inconclusive:   o.Inconclusive,
		ReadThirdParty: o.ReadThirdParty,
		Ending:         o.Ending,
		CriteriaJSON:   jsonArray(o.Criteria),
		Deferred:       o.Deferred,
		DeferredUntil: func() *time.Time {
			if o.DeferredUntil.IsZero() {
				return nil
			}
			t := o.DeferredUntil
			return &t
		}(),
		StartedAt: o.StartedAt,
		EndedAt:   o.EndedAt,
	}).Error
}

func (s *GORMStorage) ListReconcileOutcomes(ctx context.Context, objectiveID objective.ObjectiveID, limit int) ([]reconcile.Outcome, error) {
	if limit <= 0 {
		limit = 50
	}
	var models []schema.ReconcileOutcomeModel
	err := s.db.WithContext(ctx).
		Where("objective_id = ?", string(objectiveID)).
		Order("started_at DESC").
		Limit(limit).
		Find(&models).Error
	if err != nil {
		return nil, err
	}
	out := make([]reconcile.Outcome, len(models))
	for i, m := range models {
		var drift reconcile.Drift
		_ = json.Unmarshal([]byte(m.DriftJSON), &drift)
		var criteria []objective.CriterionPass
		if m.CriteriaJSON != "" {
			_ = json.Unmarshal([]byte(m.CriteriaJSON), &criteria)
		}
		out[i] = reconcile.Outcome{
			ID:             m.ID,
			ObjectiveID:    objective.ObjectiveID(m.ObjectiveID),
			TwinID:         m.TwinID,
			Trigger:        reconcile.Trigger(m.Trigger),
			LoopID:         m.LoopID,
			Drift:          drift,
			Autonomy:       objective.AutonomyLevel(m.Autonomy),
			CriteriaMet:    m.CriteriaMet,
			Converged:      m.Converged,
			Escalated:      m.Escalated,
			CheckpointID:   m.CheckpointID,
			Decision:       m.Decision,
			EscalatedAt:    m.EscalatedAt,
			Error:          m.Error,
			Inconclusive:   m.Inconclusive,
			ReadThirdParty: m.ReadThirdParty,
			Ending:         m.Ending,
			Criteria:       criteria,
			Deferred:       m.Deferred,
			DeferredUntil: func() time.Time {
				if m.DeferredUntil == nil {
					return time.Time{}
				}
				return *m.DeferredUntil
			}(),
			StartedAt: m.StartedAt,
			EndedAt:   m.EndedAt,
		}
	}
	return out, nil
}

// jsonArray encodes a slice for a JSON column whose default is '[]', so an
// empty slice is stored as the column default rather than as null.
func jsonArray[T any](items []T) string {
	if len(items) == 0 {
		return "[]"
	}
	b, err := json.Marshal(items)
	if err != nil {
		return "[]"
	}
	return string(b)
}

func reconcileStateFromModel(m schema.ReconcileStateModel) reconcile.State {
	var converged reconcile.Fingerprint
	if m.ConvergedJSON != "" {
		_ = json.Unmarshal([]byte(m.ConvergedJSON), &converged)
	}
	var sustain []reconcile.CriterionSustain
	if m.SustainJSON != "" {
		_ = json.Unmarshal([]byte(m.SustainJSON), &sustain)
	}
	var blockers []reconcile.Blocker
	if m.BlockersJSON != "" {
		_ = json.Unmarshal([]byte(m.BlockersJSON), &blockers)
	}
	var handovers []reconcile.Handover
	if m.HandoversJSON != "" {
		_ = json.Unmarshal([]byte(m.HandoversJSON), &handovers)
	}
	var clears []reconcile.Clear
	if m.ClearsJSON != "" {
		_ = json.Unmarshal([]byte(m.ClearsJSON), &clears)
	}
	return reconcile.State{
		ObjectiveID:  objective.ObjectiveID(m.ObjectiveID),
		TwinID:       m.TwinID,
		Phase:        reconcile.Phase(m.Phase),
		Paused:       m.Paused,
		PausedReason: m.PausedReason,
		PausedBy:     m.PausedBy,
		PausedAt:     m.PausedAt,

		NextDueAt:       m.NextDueAt,
		NextSenseAt:     m.NextSenseAt,
		NextReconcileAt: m.NextReconcileAt,

		Converged:       converged,
		LastConvergedAt: m.LastConvergedAt,

		LastRunAt:        m.LastRunAt,
		LastReconciledAt: m.LastReconciledAt,
		LastTrigger:      reconcile.Trigger(m.LastTrigger),
		LastOutcomeID:    m.LastOutcomeID,
		LastError:        m.LastError,
		ActiveLoopID:     m.ActiveLoopID,

		CriteriaMet:         m.CriteriaMet,
		ScoreStreak:         m.ScoreStreak,
		ConsecutiveFailures: m.ConsecutiveFailures,
		Sustain:             sustain,
		Blockers:            blockers,
		Handovers:           handovers,
		Clears:              clears,
		TipSHA:              m.BranchSHA,
		StalledPasses:       m.StalledPasses,

		Autonomy:  objective.AutonomyLevel(m.Autonomy),
		CleanRuns: m.CleanRuns,

		Holder:     m.Holder,
		LeaseUntil: m.LeaseUntil,

		CreatedAt: m.CreatedAt,
		UpdatedAt: m.UpdatedAt,
	}
}

// ── Report schedules (Phase 21) ───────────────────────────────────────────

func (s *GORMStorage) SaveReportSchedule(ctx context.Context, sch digest.Schedule) error {
	cadJ, _ := json.Marshal(sch.Cadence)
	return s.db.WithContext(ctx).Save(&schema.ReportScheduleModel{
		ID:                  sch.ID,
		TwinID:              sch.TwinID,
		CadenceJSON:         string(cadJ),
		Channel:             sch.Channel,
		Instance:            sch.Instance,
		Target:              sch.Target,
		Window:              sch.Window,
		SendWhenEmpty:       sch.SendWhenEmpty,
		Enabled:             sch.Enabled,
		NextDueAt:           sch.NextDueAt,
		LastSentAt:          sch.LastSentAt,
		LastError:           sch.LastError,
		ConsecutiveFailures: sch.ConsecutiveFailures,
		Holder:              sch.Holder,
		LeaseUntil:          sch.LeaseUntil,
	}).Error
}

func (s *GORMStorage) GetReportSchedule(ctx context.Context, id string) (digest.Schedule, error) {
	var m schema.ReportScheduleModel
	if err := s.db.WithContext(ctx).First(&m, "id = ?", id).Error; err != nil {
		return digest.Schedule{}, err
	}
	return reportScheduleFromModel(m), nil
}

// ListReportSchedules returns every schedule, or those for one twin.
func (s *GORMStorage) ListReportSchedules(ctx context.Context, twinID string) ([]digest.Schedule, error) {
	var models []schema.ReportScheduleModel
	q := s.db.WithContext(ctx).Order("created_at DESC")
	if twinID != "" {
		q = q.Where("twin_id = ?", twinID)
	}
	if err := q.Find(&models).Error; err != nil {
		return nil, err
	}
	out := make([]digest.Schedule, len(models))
	for i, m := range models {
		out[i] = reportScheduleFromModel(m)
	}
	return out, nil
}

func (s *GORMStorage) DeleteReportSchedule(ctx context.Context, id string) error {
	return s.db.WithContext(ctx).Delete(&schema.ReportScheduleModel{}, "id = ?", id).Error
}

// ListDueReportSchedules mirrors ListDueReconcileStates, including the lease
// predicate in the WHERE rather than filtering after the read.
func (s *GORMStorage) ListDueReportSchedules(ctx context.Context, holder string, now time.Time, limit int) ([]digest.Schedule, error) {
	if limit <= 0 {
		limit = 50
	}
	var models []schema.ReportScheduleModel
	err := s.db.WithContext(ctx).
		Where("enabled = ?", true).
		Where("next_due_at IS NOT NULL AND next_due_at <= ?", now.UTC()).
		Where("lease_until IS NULL OR lease_until <= ? OR holder = ?", now.UTC(), holder).
		Order("next_due_at ASC").
		Limit(limit).
		Find(&models).Error
	if err != nil {
		return nil, err
	}
	out := make([]digest.Schedule, len(models))
	for i, m := range models {
		out[i] = reportScheduleFromModel(m)
	}
	return out, nil
}

// ClaimReportSchedule is the same conditional UPDATE as ClaimReconcileState,
// and matters more: two replicas reconciling one objective wastes money, while
// two replicas sending one morning report send it to a person twice.
func (s *GORMStorage) ClaimReportSchedule(ctx context.Context, id, holder string, now, until time.Time) (bool, error) {
	res := s.db.WithContext(ctx).
		Model(&schema.ReportScheduleModel{}).
		Where("id = ?", id).
		Where("lease_until IS NULL OR lease_until <= ? OR holder = ?", now.UTC(), holder).
		Updates(map[string]any{
			"holder":      holder,
			"lease_until": until.UTC(),
			"updated_at":  now.UTC(),
		})
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected == 1, nil
}

func (s *GORMStorage) ReleaseReportSchedule(ctx context.Context, id, holder string) error {
	return s.db.WithContext(ctx).
		Model(&schema.ReportScheduleModel{}).
		Where("id = ? AND holder = ?", id, holder).
		Updates(map[string]any{"holder": "", "lease_until": nil}).Error
}

func reportScheduleFromModel(m schema.ReportScheduleModel) digest.Schedule {
	var cadence objective.Cadence
	if m.CadenceJSON != "" {
		_ = json.Unmarshal([]byte(m.CadenceJSON), &cadence)
	}
	return digest.Schedule{
		ID:                  m.ID,
		TwinID:              m.TwinID,
		Cadence:             cadence,
		Channel:             m.Channel,
		Instance:            m.Instance,
		Target:              m.Target,
		Window:              m.Window,
		SendWhenEmpty:       m.SendWhenEmpty,
		Enabled:             m.Enabled,
		NextDueAt:           m.NextDueAt,
		LastSentAt:          m.LastSentAt,
		LastError:           m.LastError,
		ConsecutiveFailures: m.ConsecutiveFailures,
		Holder:              m.Holder,
		LeaseUntil:          m.LeaseUntil,
		CreatedAt:           m.CreatedAt,
		UpdatedAt:           m.UpdatedAt,
	}
}
