// Package tally is a second, trivial domain pack: one integer held in memory,
// with no workspace, no secret and no git (ADR 028, Phase 39 step 8). It
// exists to show that a pack can join without a change to the orchestrator.
package tally

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"strconv"
	"sync"
	"time"

	"github.com/bsenel/karakuri/internal/core/agent"
	"github.com/bsenel/karakuri/internal/core/capability"
	"github.com/bsenel/karakuri/internal/core/domain"
	"github.com/bsenel/karakuri/internal/core/environment"
	"github.com/bsenel/karakuri/internal/core/objective"
)

const (
	packID = "tally"

	toolRead     capability.CapabilityID = "tally.read"
	toolSet      capability.CapabilityID = "tally.set"
	toolSnapshot capability.CapabilityID = "tally.snapshot"
	toolAtLeast  capability.CapabilityID = "tally.verify.at_least"

	envCounter environment.EnvironmentID = "tally.env.counter"
)

// errBlind is what every look at a value the pack cannot see answers.
var errBlind = errors.New("tally: the value cannot be seen")

// Pack is the tally pack. Its one value lives as long as the process.
type Pack struct {
	blind bool

	mu    sync.Mutex
	value int
}

var (
	_ domain.Pack          = (*Pack)(nil)
	_ domain.SnapshotNamer = (*Pack)(nil)
)

// New builds a pack holding the value zero.
func New() *Pack { return &Pack{} }

// NewBlind builds the variant that cannot see its value: its snapshot is an
// error, never an empty value (AGENTS.md rule 10).
func NewBlind() *Pack { return &Pack{blind: true} }

func (p *Pack) ID() string          { return packID }
func (p *Pack) Name() string        { return "Tally" }
func (p *Pack) Version() string     { return "1.0.0" }
func (p *Pack) Description() string { return "One integer held in memory" }

func (p *Pack) Capabilities() []capability.Capability {
	object := capability.Schema{Type: "object"}
	number := func(name, description string) capability.Schema {
		return capability.Schema{
			Type:       "object",
			Properties: map[string]capability.SchemaProperty{name: {Type: "integer", Description: description}},
			Required:   []string{name},
		}
	}
	tool := func(id capability.CapabilityID, name, description string, in capability.Schema) capability.Capability {
		return capability.Capability{ID: id, Name: name, Domain: packID, Description: description, InputSchema: in, OutputSchema: object}
	}
	set := tool(toolSet, "Set the tally", "Set the tally to a whole number", number("value", "the new value"))
	set.Writes = true
	atLeast := tool(toolAtLeast, "Tally is at least", "Check that the tally is at or above a target", number("target", "the lowest value that passes"))
	atLeast.Verifiable = true
	return []capability.Capability{
		tool(toolRead, "Read the tally", "Read the current value", object),
		set,
		tool(toolSnapshot, "Snapshot the tally", "The value, for drift detection", object),
		atLeast,
	}
}

// SnapshotProbe names the snapshot tool. A call that names no twin is where the
// server cannot look (MCPServer.CallTool).
func (p *Pack) SnapshotProbe() (capability.CapabilityID, *domain.CallContract) {
	return toolSnapshot, &domain.CallContract{}
}

func (p *Pack) EnvironmentFactories() []environment.Factory {
	return []environment.Factory{{
		EnvID:       envCounter,
		Domain:      packID,
		Description: "One integer held in memory",
		Build: func(environment.BuildContext) (environment.Environment, error) {
			return counter{pack: p}, nil
		},
		Serves: []capability.CapabilityID{toolRead, toolSet, toolSnapshot, toolAtLeast},
	}}
}

func (p *Pack) ObjectiveTemplates() []objective.Template {
	return []objective.Template{{
		ID:          "tally.reach",
		Title:       "Reach a tally",
		Description: "Bring the tally to at least 1 and keep it there",
		Domain:      packID,
		Risk:        objective.RiskRoutine,
		SuccessCriteria: []objective.Criterion{{
			ID:          "at-least-one",
			Description: "The tally is at least 1 (verify with target 1)",
			Verifier:    toolAtLeast,
			Weight:      1,
		}},
	}}
}

func (p *Pack) AgentDefinitions() []agent.Definition { return nil }
func (p *Pack) PlannerHints() []domain.PlannerHint   { return nil }

func (p *Pack) Init(context.Context, domain.Config) error { return nil }
func (p *Pack) Teardown(context.Context) error            { return nil }

// see returns the value, or an error when the pack cannot look.
func (p *Pack) see() (int, error) {
	if p.blind {
		return 0, errBlind
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.value, nil
}

// set replaces the value.
func (p *Pack) set(v int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.value = v
}

// run runs one of the pack's tools, for the server and the environment alike.
// Every result holds only numbers the pack computed or the plan wrote, so it
// states the operator's trust, which survives the gateway (AGENTS.md rule 9).
func (p *Pack) run(tool capability.CapabilityID, params map[string]any) (environment.ActionResult, error) {
	var none environment.ActionResult
	res := environment.ActionResult{Success: true, Trust: environment.TrustOperatorStated}
	switch tool {
	case toolSet:
		v, err := integer(params, "value")
		if err != nil {
			return none, err
		}
		p.set(v)
		res.StateDelta = map[string]any{"value": v}
	case toolRead, toolSnapshot, toolAtLeast:
		v, err := p.see()
		if err != nil {
			return none, err
		}
		res.StateDelta = map[string]any{"value": v}
		if tool == toolSnapshot {
			res.StateDelta["value"] = strconv.Itoa(v)
		}
		if tool == toolAtLeast {
			target, err := integer(params, "target")
			if err != nil {
				return none, err
			}
			if v < target {
				res.Success = false
				res.Error = fmt.Sprintf("the tally is %d, below the target %d", v, target)
			}
		}
	default:
		return none, fmt.Errorf("tally: %s is not a tool of the pack", tool)
	}
	return res, nil
}

// integer reads a whole number: an int written in Go, or the float64 a number
// decoded from JSON arrives as.
func integer(params map[string]any, name string) (int, error) {
	switch v := params[name].(type) {
	case int:
		return v, nil
	case float64:
		if v == math.Trunc(v) && math.Abs(v) <= 1<<53 {
			return int(v), nil
		}
	}
	return 0, fmt.Errorf("tally: %q must be a whole number", name)
}

// counter is the pack's environment over its one value.
type counter struct{ pack *Pack }

func (c counter) ID() environment.EnvironmentID { return envCounter }
func (c counter) Domain() string                { return packID }

func (c counter) Observe(context.Context, environment.ObservationQuery) (environment.Observation, error) {
	v, err := c.pack.see()
	if err != nil {
		return environment.Observation{}, err
	}
	return environment.Observation{
		EnvID:     envCounter,
		State:     map[string]any{"value": v},
		Version:   digest(v),
		Timestamp: time.Now(),
		Trust:     environment.TrustOperatorStated,
	}, nil
}

func (c counter) Act(_ context.Context, a environment.Action) (environment.ActionResult, error) {
	return c.pack.run(a.CapabilityID, a.Params)
}

// Subscribe has no events to send: the value changes only through a call.
func (c counter) Subscribe(context.Context, environment.EventFilter) (<-chan environment.EnvironmentEvent, error) {
	events := make(chan environment.EnvironmentEvent)
	close(events)
	return events, nil
}

func (c counter) Snapshot(context.Context) (environment.EnvironmentSnapshot, error) {
	v, err := c.pack.see()
	if err != nil {
		return environment.EnvironmentSnapshot{}, err
	}
	return environment.EnvironmentSnapshot{
		SHA:       digest(v),
		EnvID:     envCounter,
		State:     map[string]any{"value": v},
		Timestamp: time.Now(),
	}, nil
}

func digest(v int) string {
	sum := sha256.Sum256([]byte(strconv.Itoa(v)))
	return hex.EncodeToString(sum[:])
}
