package llm

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tmc/langchaingo/llms"
)

// The model a request names is the one the operator configured; nothing in
// claude.go picks it. A fake key and a local server stand in for the provider.
func TestNewClaudeProvider_SendsTheConfiguredModel(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &got)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"msg_1","type":"message","role":"assistant","model":"x","content":[{"type":"text","text":"ok"}],"stop_reason":"end_turn","usage":{"input_tokens":1,"output_tokens":1}}`))
	}))
	t.Cleanup(srv.Close)
	t.Setenv("ANTHROPIC_API_KEY", "fixture-not-a-key")
	t.Setenv("ANTHROPIC_BASE_URL", srv.URL+"/v1")

	p, err := NewClaudeProvider(WithClaudeModel("claude-model-from-config"))
	if err != nil {
		t.Fatalf("NewClaudeProvider: %v", err)
	}
	if _, err := p.AsLLM().GenerateContent(context.Background(),
		[]llms.MessageContent{llms.TextParts(llms.ChatMessageTypeHuman, "hi")}); err != nil {
		t.Fatalf("GenerateContent: %v", err)
	}
	if got["model"] != "claude-model-from-config" {
		t.Errorf("request model = %v, want claude-model-from-config", got["model"])
	}
}

func TestNewClaudeProvider_RefusesAnEmptyModelWithAKey(t *testing.T) {
	t.Setenv("ANTHROPIC_API_KEY", "fixture-not-a-key")
	cases := map[string][]ClaudeOption{
		"no option":    nil,
		"empty option": {WithClaudeModel("")},
	}
	for name, opts := range cases {
		t.Run(name, func(t *testing.T) {
			p, err := NewClaudeProvider(opts...)
			if err == nil {
				t.Fatalf("NewClaudeProvider = %v, nil error; want a refusal", p)
			}
			if !strings.Contains(err.Error(), "providers.claude_model") {
				t.Errorf("error %q should name providers.claude_model", err)
			}
			// config.Load reads only the file it is given, so the error must
			// not send an operator to a file their server may not load.
			if !strings.Contains(err.Error(), "KARAKURI_PROVIDERS_CLAUDE_MODEL") {
				t.Errorf("error %q should name KARAKURI_PROVIDERS_CLAUDE_MODEL", err)
			}
			if strings.Contains(err.Error(), "config/default.yaml") {
				t.Errorf("error %q should not point at config/default.yaml", err)
			}
		})
	}
}
