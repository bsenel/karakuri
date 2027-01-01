package integration_test

import (
	"context"
	"net/http"
	"reflect"
	"testing"

	coreagent "github.com/bsenel/karakuri/internal/core/agent"
	"github.com/bsenel/karakuri/internal/platform/llm"
)

// cannedProvider answers as "claude" without reaching a model. It embeds the
// interface for the methods a report preview never calls.
type cannedProvider struct{ llm.ProviderAdapter }

func (cannedProvider) Name() string                   { return "claude" }
func (cannedProvider) Available(context.Context) bool { return true }

func (cannedProvider) Complete(context.Context, llm.CompletionRequest) (llm.CompletionResponse, error) {
	input := 7
	return llm.CompletionResponse{Content: "All quiet.", Usage: llm.Usage{InputTokens: &input}}, nil
}

// A model call the built server makes is recorded: a digest preview writes its
// prose with one, and the sums show it.
func TestModelCallRecorderIsWiredIntoTheServer(t *testing.T) {
	onTestProviders = func(r *llm.Registry) { r.Register(cannedProvider{}) }
	t.Cleanup(func() { onTestProviders = nil })
	baseURL, adminToken, cleanup := startServer(t)
	defer cleanup()

	twin := createTwin(t, baseURL, adminToken, "reporting twin")
	resp := doJSON(t, adminToken, http.MethodGet, baseURL+"/api/v1/reports/preview?twin_id="+twin, nil)
	resp.Body.Close()
	assertStatus(t, resp, http.StatusOK)

	got := inputByKind(modelCalls(t, baseURL, adminToken, nil))
	if want := map[string]int64{coreagent.CallReport: 7}; !reflect.DeepEqual(got, want) {
		t.Errorf("input by kind = %v, want %v", got, want)
	}
}
