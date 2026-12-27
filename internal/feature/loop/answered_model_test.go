package loop

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	coreagent "github.com/bsenel/karakuri/internal/core/agent"
	corecheckpoint "github.com/bsenel/karakuri/internal/core/checkpoint"
	"github.com/bsenel/karakuri/internal/core/loop"
	"github.com/bsenel/karakuri/internal/core/objective"
	platformagent "github.com/bsenel/karakuri/internal/platform/agent"
	"github.com/bsenel/karakuri/internal/platform/llm"
	"github.com/bsenel/karakuri/internal/platform/storage"
)

// The three places that stamp a plan's provenance each carry the answered id
// from the call whose reply became the plan.
func TestPlanKeepsTheAnsweredModel(t *testing.T) {
	answer := coreagent.Output{Content: goodPlan, Confidence: 0.8, Provider: "anthropic", Model: "asked", AnsweredModel: "answered"}

	check := func(t *testing.T, p plan) {
		t.Helper()
		if p.model != "asked" || p.answeredModel != "answered" {
			t.Errorf("model/answeredModel = %q/%q, want asked/answered", p.model, p.answeredModel)
		}
	}

	t.Run("first plan", func(t *testing.T) {
		agent := &scriptedAgent{scripted: []coreagent.Output{answer}}
		check(t, stepReason(context.Background(), scriptedReasonContext(t, agent), loop.WorldState{}))
	})

	// Neither the reply nor the retry is a plan, so the prose is wrapped; the
	// retry's output is discarded, and the first call's models are kept.
	t.Run("prose fallback", func(t *testing.T) {
		prose := answer
		prose.Content = "I'll start by reading the roadmap."
		agent := &scriptedAgent{scripted: []coreagent.Output{prose, {Content: "Still prose.", Model: "discarded"}}}
		p := stepReason(context.Background(), scriptedReasonContext(t, agent), loop.WorldState{})
		if len(p.Actions) != 1 || p.Actions[0].CapabilityID != "reason.plan" {
			t.Fatalf("actions = %+v, want the prose fallback", p.Actions)
		}
		check(t, p)
	})

	t.Run("reflexion", func(t *testing.T) {
		agent := &scriptedAgent{scripted: []coreagent.Output{{Content: "a step is missing"}, answer}}
		p, _, ok := reflexionPass(context.Background(), newReflexionContext(agent), plan{Actions: []plannedAction{{CapabilityID: "lint"}}})
		if !ok {
			t.Fatal("reflexion was not applied")
		}
		check(t, p)
	})

	t.Run("revision", func(t *testing.T) {
		agent := &scriptedAgent{scripted: []coreagent.Output{answer}}
		p, ok := stepReasonRevise(context.Background(), scriptedReasonContext(t, agent),
			plan{Actions: []plannedAction{{CapabilityID: "lint"}}},
			corecheckpoint.Decision{Choice: "modify", Note: "add the tests"})
		if !ok {
			t.Fatal("revision was not applied")
		}
		check(t, p)
	})
}

// answeringProvider asks for one model (its Model) and is answered by
// another, or by one the response does not name.
type answeringProvider struct {
	provenanceProvider
	answered string
}

func (p *answeringProvider) Complete(ctx context.Context, req llm.CompletionRequest) (llm.CompletionResponse, error) {
	resp, err := p.provenanceProvider.Complete(ctx, req)
	resp.AnsweredModel = p.answered
	return resp, err
}

// answeredRow runs one iteration over p and returns the single row of kind.
func answeredRow(t *testing.T, p llm.ProviderAdapter, kind string, bounds coreagent.AuthorityBounds, pending *corecheckpoint.Decision) storage.ToolEvent {
	t.Helper()
	obj := objective.Objective{ID: "obj-answered", Title: "keep the build green", Domain: "test"}
	svc, rec := provenanceFixture(t, &provenanceProvider{name: "unused"}, obj)
	providers := llm.NewRegistry(nil)
	providers.Register(p)
	svc.factory = platformagent.NewFactory(providers, svc.hub, svc.otel, nil)

	runSync(svc, "loop-answered-"+strconv.Itoa(len(kind)), loop.Request{
		Objective: obj, Agent: provenanceAgent(p.Name(), bounds), MaxIter: 1,
	}, pending)

	rows := rec.ofKind(kind)
	if len(rows) != 1 {
		t.Fatalf("%s rows = %d, want 1", kind, len(rows))
	}
	return rows[0]
}

func TestAuditRowRecordsTheRequestedAndAnsweredModel(t *testing.T) {
	for answeredName, answered := range map[string]string{
		"another model answered": "model-b",
		"no model named":         "",
	} {
		for name, tc := range decisionCases {
			t.Run(answeredName+"/"+name, func(t *testing.T) {
				p := &answeringProvider{
					provenanceProvider: provenanceProvider{name: "anthropic", model: "model-a"},
					answered:           answered,
				}

				row := answeredRow(t, p, tc.kind, tc.bounds, tc.pending)

				if row.Model != "model-a" || row.AnsweredModel != answered {
					t.Errorf("model/answered_model = %q/%q, want model-a/%q", row.Model, row.AnsweredModel, answered)
				}
			})
		}
	}
}

// The real Claude adapter, on its API path, names the configured model on the
// row, and beside it the one the server says answered.
func TestAuditRowFromTheClaudeAPINamesBothModels(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id":"msg_1","type":"message","role":"assistant","model":"claude-answered",`+
			`"content":[{"type":"text","text":`+strconv.Quote(tracePlan)+`}],`+
			`"stop_reason":"end_turn","usage":{"input_tokens":1,"output_tokens":1}}`)
	}))
	t.Cleanup(srv.Close)
	t.Setenv("ANTHROPIC_API_KEY", "fixture-not-a-key")
	t.Setenv("ANTHROPIC_BASE_URL", srv.URL+"/v1")
	p, err := llm.NewClaudeProvider(llm.WithClaudeModel("claude-requested"))
	if err != nil {
		t.Fatalf("NewClaudeProvider: %v", err)
	}

	row := answeredRow(t, p, storage.ToolEventExecute,
		coreagent.AuthorityBounds{MaxAutonomousActions: coreagent.UnlimitedActions}, nil)

	if row.Model != "claude-requested" || row.AnsweredModel != "claude-answered" {
		t.Errorf("model/answered_model = %q/%q, want claude-requested/claude-answered", row.Model, row.AnsweredModel)
	}
}
