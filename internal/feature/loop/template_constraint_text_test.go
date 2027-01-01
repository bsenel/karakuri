package loop

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	coreagent "github.com/bsenel/karakuri/internal/core/agent"
	"github.com/bsenel/karakuri/internal/core/event"
	"github.com/bsenel/karakuri/internal/core/loop"
	"github.com/bsenel/karakuri/internal/core/objective"
	platformagent "github.com/bsenel/karakuri/internal/platform/agent"
	"github.com/bsenel/karakuri/internal/platform/llm"
)

// EB-026: a stored constraint that creation copied from the template is shown
// with the template's current text. An unmarked one is a person's own.

const oldRuleText = "A pull request with a failed check is reported; make no repair."

// oldTextObjective holds, in this order, a copy of the delivery template's
// unmergeable-prs with an older text, a person's own text under a second
// template ID, a constraint no template declares, and a marked one the
// template has dropped. It returns the template's current unmergeable-prs too.
func oldTextObjective(t *testing.T) (objective.Objective, objective.Constraint) {
	t.Helper()
	tmpl := softwareTemplate(t, deliveryTemplateID)
	current, n := constraintByID(tmpl.Constraints, "unmergeable-prs")
	if n != 1 || current.Description == oldRuleText {
		t.Fatalf("unmergeable-prs is %+v (%d held)", current, n)
	}
	return objective.Objective{
		ID:         "obj-delivery-old-text",
		Title:      "deliver the roadmap",
		Domain:     "software",
		TwinID:     "twin-1",
		TemplateID: deliveryTemplateID,
		Constraints: []objective.Constraint{
			{ID: "unmergeable-prs", Description: oldRuleText, Hard: !current.Hard, Expression: "old == true", FromTemplate: true},
			{ID: "no-merge", Description: "never merge, said differently"},
			{ID: "budget", Description: "stay under budget"},
			{ID: "retired-rule", Description: "a rule the template no longer declares", Hard: true, FromTemplate: true},
		},
	}, current
}

// unmarked drops the mark, which the planner has no use for: these tests are
// about the content it is shown.
func unmarked(c objective.Constraint) objective.Constraint {
	c.FromTemplate = false
	return c
}

func TestAMarkedConstraintIsShownWithTheTemplatesCurrentText(t *testing.T) {
	obj, current := oldTextObjective(t)
	before := append([]objective.Constraint(nil), obj.Constraints...)
	templateBefore := softwareTemplate(t, deliveryTemplateID).Constraints

	agent := &inputRecorder{replies: reflexionReplies()}
	sc, store := constraintContext(t, obj, agent)

	for call, in := range everyAgentInput(t, sc, agent) {
		got, n := constraintByID(in.Constraints, "unmergeable-prs")
		if n != 1 || unmarked(got) != current {
			t.Errorf("%s: unmergeable-prs is %+v (%d held), want the template's current %+v", call, got, n, current)
		}
		if len(in.Constraints) < len(before) {
			t.Fatalf("%s: shown %v", call, constraintIDs(in.Constraints))
		}
		if in.Constraints[0].ID != "unmergeable-prs" {
			t.Errorf("%s: constraints %v, want unmergeable-prs in its stored place", call, constraintIDs(in.Constraints))
		}
		// The own text, the unknown one and the dropped one, as stored.
		for i := 1; i < len(before); i++ {
			if unmarked(in.Constraints[i]) != unmarked(before[i]) {
				t.Errorf("%s: constraint %d is %+v, want it as stored %+v", call, i, in.Constraints[i], before[i])
			}
		}
	}

	if !reflect.DeepEqual(sc.obj.Constraints, before) {
		t.Errorf("the step context's constraints changed: %+v", sc.obj.Constraints)
	}
	stored, err := store.GetObjective(context.Background(), obj.ID)
	if err != nil {
		t.Fatalf("read the objective back: %v", err)
	}
	if !reflect.DeepEqual(stored.Constraints, before) {
		t.Errorf("the stored constraints changed: %+v", stored.Constraints)
	}
	if got := softwareTemplate(t, deliveryTemplateID).Constraints; !reflect.DeepEqual(got, templateBefore) {
		t.Errorf("the template's constraints changed: %+v", got)
	}
}

// promptRecorder is a provider that keeps the prompts it is sent. AsLLM comes
// from the nil embedded interface; the agent never calls it.
type promptRecorder struct {
	llm.ProviderAdapter
	prompts []string
}

func (p *promptRecorder) Name() string                   { return "claude" }
func (p *promptRecorder) Available(context.Context) bool { return true }

func (p *promptRecorder) Complete(_ context.Context, req llm.CompletionRequest) (llm.CompletionResponse, error) {
	var b strings.Builder
	b.WriteString(req.SystemPrompt)
	for _, m := range req.Messages {
		b.WriteString("\n" + m.Content)
	}
	p.prompts = append(p.prompts, b.String())
	return llm.CompletionResponse{Content: recordedPlan}, nil
}

// The whole path: the objective read by the planner, through the real agent,
// to the words the provider is sent.
func TestThePlannersPromptHoldsTheCurrentConstraintText(t *testing.T) {
	obj, current := oldTextObjective(t)

	provider := &promptRecorder{}
	providers := llm.NewRegistry(nil)
	providers.Register(provider)
	agent, err := platformagent.NewFactory(providers, event.NewHub(), nil, nil).
		New(context.Background(), coreagent.Definition{ID: "test-agent"})
	if err != nil {
		t.Fatalf("new agent: %v", err)
	}
	sc, _ := constraintContext(t, obj, agent)

	stepReason(context.Background(), sc, loop.WorldState{})

	if len(provider.prompts) == 0 {
		t.Fatal("the provider was sent no prompt")
	}
	// The prompt holds the objective as JSON, so the text is looked for as
	// JSON spells it.
	quoted, err := jsonText(current.Description)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	for i, prompt := range provider.prompts {
		if !strings.Contains(prompt, quoted) {
			t.Errorf("call %d: the prompt lacks the template's current unmergeable-prs text", i)
		}
		if strings.Contains(prompt, oldRuleText) {
			t.Errorf("call %d: the prompt still holds the old text", i)
		}
		if strings.Contains(prompt, "from_template") {
			t.Errorf("call %d: the prompt holds from_template, which the planner has no use for", i)
		}
	}
}

func jsonText(s string) (string, error) {
	b, err := json.Marshal(s)
	return strings.Trim(string(b), `"`), err
}
