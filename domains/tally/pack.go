// Package tally is a second, trivial domain pack: one integer held in memory,
// with no workspace, no secret and no git (ADR 028, Phase 39 step 8). It
// exists to show that a pack can join without a change to the orchestrator.
//
// Only the types and constructors are here; the pack is not built yet.
package tally

import (
	"context"

	"github.com/bsenel/karakuri/internal/core/agent"
	"github.com/bsenel/karakuri/internal/core/capability"
	"github.com/bsenel/karakuri/internal/core/domain"
	"github.com/bsenel/karakuri/internal/core/environment"
	"github.com/bsenel/karakuri/internal/core/objective"
)

// Pack is the tally pack.
type Pack struct{}

var _ domain.Pack = (*Pack)(nil)

// New builds a pack holding the value zero.
func New() *Pack { return &Pack{} }

// NewBlind builds the variant that cannot see its value: its snapshot is an
// error, never an empty value (AGENTS.md rule 10).
func NewBlind() *Pack { return &Pack{} }

func (p *Pack) ID() string          { return "tally" }
func (p *Pack) Name() string        { return "Tally" }
func (p *Pack) Version() string     { return "1.0.0" }
func (p *Pack) Description() string { return "One integer held in memory" }

func (p *Pack) Capabilities() []capability.Capability       { return nil }
func (p *Pack) EnvironmentFactories() []environment.Factory { return nil }
func (p *Pack) AgentDefinitions() []agent.Definition        { return nil }
func (p *Pack) ObjectiveTemplates() []objective.Template    { return nil }
func (p *Pack) PlannerHints() []domain.PlannerHint          { return nil }

func (p *Pack) Init(context.Context, domain.Config) error { return nil }
func (p *Pack) Teardown(context.Context) error            { return nil }
