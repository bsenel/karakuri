package agent

import (
	"context"
	"testing"

	"github.com/bsenel/karakuri/internal/platform/llm"
)

// Output carries both ids: the one asked for and the one that answered, the
// second left empty when the response named none.
func TestRun_OutputCarriesTheRequestedAndAnsweredModel(t *testing.T) {
	for name, answered := range map[string]string{
		"another model answered": "fake-model-answered",
		"no model named":         "",
	} {
		t.Run(name, func(t *testing.T) {
			p := newModeled(llm.CompletionResponse{Content: "ok", AnsweredModel: answered}, nil)

			out, err := runOnce(t, context.Background(), p, nil)
			if err != nil {
				t.Fatalf("Run: %v", err)
			}

			if out.Model != testModel || out.AnsweredModel != answered {
				t.Errorf("Model/AnsweredModel = %q/%q, want %q/%q", out.Model, out.AnsweredModel, testModel, answered)
			}
		})
	}
}
