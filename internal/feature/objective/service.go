package objective

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/bsenel/karakuri/internal/core/capability"
	"github.com/bsenel/karakuri/internal/core/objective"
	"github.com/bsenel/karakuri/internal/platform/storage"
)

// ErrNoRequiredCriterion rejects an objective that could never complete: with
// no required criterion, the verify step fails it after spending every
// iteration it is given.
var ErrNoRequiredCriterion = errors.New("objective has no required success criterion")

// ValidationError is a create request refused for one field, named the way the
// request spells it, for example success_criteria[1].unit, so the caller knows
// what to change.
type ValidationError struct {
	Field string
	Err   error
}

func (e *ValidationError) Error() string { return e.Field + ": " + e.Err.Error() }

func (e *ValidationError) Unwrap() error { return e.Err }

type CreateRequest struct {
	Title             string
	Description       string
	Domain            string
	AdditionalDomains []string
	Priority          int
	MaxIterations     int // 0 = use server default at loop-start time
	TwinID            string
	TemplateID        string // optional; populates criteria/constraints if set
	// SuccessCriteria are added after the template's. One with a template
	// criterion's ID may tighten it, never loosen it. Each is checked against
	// the verifier it names, and a refusal is a *ValidationError.
	SuccessCriteria []objective.Criterion
}

// Verifiers is how create looks up the verifier a criterion names and the
// metrics it declares. The capability registry satisfies it.
type Verifiers interface {
	Get(id capability.CapabilityID) (capability.Capability, bool)
}

// Containers places an objective in the tenancy tree. It is an interface so
// this package depends on the one operation it needs rather than on the whole
// container service.
type Containers interface {
	InheritFrom(ctx context.Context, resourceType, resourceID, fromType, fromID string) error
}

type Service struct {
	store      storage.StorageAdapter
	templates  map[string]objective.Template
	containers Containers
	verifiers  Verifiers
}

func NewService(store storage.StorageAdapter) *Service {
	return &Service{store: store, templates: make(map[string]objective.Template)}
}

// WithContainers makes new objectives inherit their twin's containers, so a
// grant on an organisation reaches the work being done in it and not only the
// twins themselves.
func (s *Service) WithContainers(c Containers) *Service {
	s.containers = c
	return s
}

// WithVerifiers lets create check each criterion against the verifier it
// names: that it exists, is a pack's, and declares the metric, unit and
// parameters the criterion uses.
func (s *Service) WithVerifiers(v Verifiers) *Service {
	s.verifiers = v
	return s
}

func (s *Service) RegisterTemplate(t objective.Template) {
	s.templates[t.ID] = t
}

func (s *Service) Create(ctx context.Context, req CreateRequest) (objective.Objective, error) {
	id, _ := newID()
	o := objective.Objective{
		ID: objective.ObjectiveID(id), Title: req.Title, Description: req.Description,
		Domain: req.Domain, AdditionalDomains: req.AdditionalDomains,
		TwinID: req.TwinID, Priority: req.Priority, MaxIterations: req.MaxIterations,
		Status:    objective.StatusPending,
		CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}
	if req.TemplateID != "" {
		if tmpl, ok := s.templates[req.TemplateID]; ok {
			o.SuccessCriteria = tmpl.SuccessCriteria
			// Copied, so that marking them leaves the registered template
			// alone. The mark is what lets the loop show this objective the
			// template's current text rather than this copy (EB-026).
			o.Constraints = append([]objective.Constraint(nil), tmpl.Constraints...)
			for i := range o.Constraints {
				o.Constraints[i].FromTemplate = true
			}
			o.TemplateID = tmpl.ID
			// The template's place in the order streams share the quota in,
			// unless the owner set their own (Phase 40 step 9).
			if o.Priority == 0 {
				o.Priority = tmpl.Priority
			}
			// The template's first suggested agent, carried onto the
			// objective so selection can honour it. Without this the field
			// was decoration: the objective kept no link back to the
			// template, so nothing could ever read it.
			if len(tmpl.SuggestedAgents) > 0 {
				o.AgentID = string(tmpl.SuggestedAgents[0].ID)
			}
		}
	}
	criteria, err := s.mergeCriteria(o.SuccessCriteria, req.SuccessCriteria)
	if err != nil {
		return objective.Objective{}, err
	}
	o.SuccessCriteria = criteria
	if !hasRequiredCriterion(o.SuccessCriteria) {
		if len(req.SuccessCriteria) > 0 {
			// The request's own list is what the caller can fix.
			return objective.Objective{}, &ValidationError{Field: "success_criteria", Err: ErrNoRequiredCriterion}
		}
		return objective.Objective{}, ErrNoRequiredCriterion
	}
	if err := s.store.SaveObjective(ctx, o); err != nil {
		return objective.Objective{}, fmt.Errorf("save objective: %w", err)
	}
	if s.containers != nil && req.TwinID != "" {
		// An objective belongs where its twin belongs. A failure here would
		// leave it in no container — visible only to unscoped grants — so it is
		// reported rather than swallowed, even though the objective is already
		// saved.
		if err := s.containers.InheritFrom(ctx, "objective", id, "twin", req.TwinID); err != nil {
			return o, fmt.Errorf("place objective in its twin's containers: %w", err)
		}
	}
	return o, nil
}

func (s *Service) Get(ctx context.Context, id objective.ObjectiveID) (objective.Objective, error) {
	return s.store.GetObjective(ctx, id)
}

func (s *Service) List(ctx context.Context, f storage.ObjectiveFilter) ([]objective.Objective, error) {
	return s.store.ListObjectives(ctx, f)
}

func (s *Service) UpdateStatus(ctx context.Context, id objective.ObjectiveID, status objective.ObjectiveStatus) error {
	return s.store.UpdateObjectiveStatus(ctx, id, status)
}

func (s *Service) ListTemplates() []objective.Template {
	out := make([]objective.Template, 0, len(s.templates))
	for _, t := range s.templates {
		out = append(out, t)
	}
	return out
}

func hasRequiredCriterion(criteria []objective.Criterion) bool {
	for _, c := range criteria {
		if c.IsRequired() {
			return true
		}
	}
	return false
}

func newID() (string, error) {
	b := make([]byte, 8)
	_, err := rand.Read(b)
	return hex.EncodeToString(b), err
}
