package agent

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/tmc/langchaingo/llms"
	"github.com/tmc/langchaingo/llms/googleai"

	"github.com/bsenel/karakuri/internal/platform/llm"
)

// Phase 43 step 1: a recorded provider response per provider, served by a local
// httptest server, parsed by the langchaingo model Karakuri builds. No network
// and no real key; the key is a fake string. The fixtures are the shapes the
// providers document today; when a provider changes the shape, or langchaingo
// drops a field of it, one of these fails.
//
// Request versions found in langchaingo v0.1.15 (module cache):
//   - Anthropic: header "anthropic-version: 2023-06-01"
//     (llms/anthropic/internal/anthropicclient/anthropicclient.go:191), POST
//     {base}/messages with the default base "https://api.anthropic.com/v1" (same
//     file, line 16).
//   - Google: github.com/google/generative-ai-go v0.15.1 over the REST client of
//     cloud.google.com/go/ai v0.7.0 apiv1beta, POST {endpoint}/v1beta/{model}:generateContent
//     (generative_client.go:578). Neither the protobuf nor genai has a thought
//     signature field.

const anthropicToolUseFixture = `{
  "id": "msg_01FixtureAAAA",
  "type": "message",
  "role": "assistant",
  "model": "claude-sonnet-4-6",
  "content": [
    {"type": "text", "text": "I will look that up."},
    {"type": "tool_use", "id": "toolu_01FixtureBBBB", "name": "get_weather", "input": {"city": "Paris", "unit": "celsius"}}
  ],
  "stop_reason": "tool_use",
  "stop_sequence": null,
  "usage": {"input_tokens": 21, "output_tokens": 37}
}`

const geminiSignature = "c2lnbmF0dXJlLWZpeHR1cmU="

const geminiFunctionCallFixture = `{
  "candidates": [{
    "content": {
      "role": "model",
      "parts": [{
        "functionCall": {"name": "get_weather", "args": {"city": "Paris", "unit": "celsius"}},
        "thoughtSignature": "` + geminiSignature + `"
      }]
    },
    "finishReason": "STOP",
    "index": 0
  }],
  "usageMetadata": {"promptTokenCount": 21, "candidatesTokenCount": 9, "totalTokenCount": 30}
}`

var weatherTool = llms.Tool{
	Type: "function",
	Function: &llms.FunctionDefinition{
		Name:        "get_weather",
		Description: "Current weather for a city",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"city": map[string]any{"type": "string"},
				"unit": map[string]any{"type": "string"},
			},
			"required": []string{"city"},
		},
	},
}

// fixtureServer replies with the next canned body to every request and keeps
// what it received.
type fixtureServer struct {
	*httptest.Server
	mu       sync.Mutex
	requests []receivedRequest
	replies  []string
}

type receivedRequest struct {
	path   string
	header http.Header
	body   map[string]any
}

func newFixtureServer(t *testing.T, replies ...string) *fixtureServer {
	t.Helper()
	fs := &fixtureServer{replies: replies}
	fs.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		fs.mu.Lock()
		n := len(fs.requests)
		fs.requests = append(fs.requests, receivedRequest{path: r.URL.Path, header: r.Header.Clone(), body: body})
		reply := fs.replies[min(n, len(fs.replies)-1)]
		fs.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, reply)
	}))
	t.Cleanup(fs.Close)
	return fs
}

func (fs *fixtureServer) received(t *testing.T, i int) receivedRequest {
	t.Helper()
	fs.mu.Lock()
	defer fs.mu.Unlock()
	if i >= len(fs.requests) {
		t.Fatalf("server saw %d requests, want request %d", len(fs.requests), i)
	}
	return fs.requests[i]
}

// toolNames lists the tool names a request declares, in the Anthropic shape
// (tools[].name) or the Gemini shape (tools[].functionDeclarations[].name).
func toolNames(body map[string]any) []string {
	tools, _ := body["tools"].([]any)
	var names []string
	for _, tool := range tools {
		m, _ := tool.(map[string]any)
		if nested, ok := m["functionDeclarations"].([]any); ok {
			for _, d := range nested {
				dm, _ := d.(map[string]any)
				if name, ok := dm["name"].(string); ok {
					names = append(names, name)
				}
			}
			continue
		}
		if name, ok := m["name"].(string); ok {
			names = append(names, name)
		}
	}
	return names
}

func TestAnthropicToolUseFixture(t *testing.T) {
	srv := newFixtureServer(t, anthropicToolUseFixture)
	t.Setenv("ANTHROPIC_API_KEY", "fixture-not-a-key")
	t.Setenv("ANTHROPIC_BASE_URL", srv.URL+"/v1")

	// The factory's model comes from ClaudeProvider.AsLLM; build it the same way.
	p, err := llm.NewClaudeProvider()
	if err != nil {
		t.Fatalf("NewClaudeProvider: %v", err)
	}
	model := p.AsLLM()
	if model == nil {
		t.Fatal("ClaudeProvider.AsLLM is nil with a key set")
	}

	resp, err := model.GenerateContent(context.Background(),
		[]llms.MessageContent{llms.TextParts(llms.ChatMessageTypeHuman, "Weather in Paris?")},
		llms.WithTools([]llms.Tool{weatherTool}))
	if err != nil {
		t.Fatalf("GenerateContent: %v", err)
	}
	// langchaingo v0.1.15 returns one choice per content block (text, then
	// tool_use), so the calls are collected across the choices.
	var calls []llms.ToolCall
	for _, c := range resp.Choices {
		calls = append(calls, c.ToolCalls...)
	}
	if len(calls) != 1 {
		t.Fatalf("tool calls = %d, want 1 (choices: %+v)", len(calls), resp.Choices)
	}
	call := calls[0]
	if call.ID != "toolu_01FixtureBBBB" {
		t.Errorf("tool call ID = %q, want toolu_01FixtureBBBB", call.ID)
	}
	if call.FunctionCall == nil || call.FunctionCall.Name != "get_weather" {
		t.Fatalf("function call = %+v, want get_weather", call.FunctionCall)
	}
	var args map[string]any
	if err := json.Unmarshal([]byte(call.FunctionCall.Arguments), &args); err != nil {
		t.Fatalf("arguments %q are not JSON: %v", call.FunctionCall.Arguments, err)
	}
	if args["city"] != "Paris" || args["unit"] != "celsius" {
		t.Errorf("arguments = %v, want city=Paris unit=celsius", args)
	}

	got := srv.received(t, 0)
	if !strings.HasSuffix(got.path, "/messages") {
		t.Errorf("request path = %q, want it to end in /messages", got.path)
	}
	if v := got.header.Get("anthropic-version"); v != "2023-06-01" {
		t.Errorf("anthropic-version = %q, want 2023-06-01 (the version langchaingo v0.1.15 pins)", v)
	}
	if names := toolNames(got.body); len(names) != 1 || names[0] != "get_weather" {
		t.Errorf("request tools = %v, want [get_weather]", names)
	}
}

// redirectTransport sends every request to target, keeping path and query, so
// a client that hard-codes https://generativelanguage.googleapis.com reaches
// the local server.
type redirectTransport struct{ target *url.URL }

func (r redirectTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	clone.URL.Scheme = r.target.Scheme
	clone.URL.Host = r.target.Host
	clone.Host = r.target.Host
	return http.DefaultTransport.RoundTrip(clone)
}

func newGeminiFixtureModel(t *testing.T, srv *fixtureServer) llms.Model {
	t.Helper()
	target, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	// NewGeminiProvider has no base URL setting, so this repeats its options
	// (API key, default model) and adds the redirecting HTTP client.
	model, err := googleai.New(context.Background(),
		googleai.WithAPIKey("fixture-not-a-key"),
		googleai.WithDefaultModel("gemini-1.5-pro"),
		googleai.WithHTTPClient(&http.Client{Transport: redirectTransport{target: target}}),
	)
	if err != nil {
		t.Fatalf("googleai.New: %v", err)
	}
	t.Cleanup(func() { _ = model.Close() })
	return model
}

func TestGeminiFunctionCallFixture(t *testing.T) {
	srv := newFixtureServer(t, geminiFunctionCallFixture)
	model := newGeminiFixtureModel(t, srv)

	history := []llms.MessageContent{llms.TextParts(llms.ChatMessageTypeHuman, "Weather in Paris?")}
	resp, err := model.GenerateContent(context.Background(), history, llms.WithTools([]llms.Tool{weatherTool}))
	if err != nil {
		t.Fatalf("GenerateContent: %v", err)
	}
	if len(resp.Choices) != 1 || len(resp.Choices[0].ToolCalls) != 1 {
		t.Fatalf("want one choice with one tool call, got %+v", resp.Choices)
	}
	call := resp.Choices[0].ToolCalls[0]
	if call.FunctionCall == nil || call.FunctionCall.Name != "get_weather" {
		t.Fatalf("function call = %+v, want get_weather", call.FunctionCall)
	}
	// Gemini's functionCall has no ID in this shape; the name is the key.
	var args map[string]any
	if err := json.Unmarshal([]byte(call.FunctionCall.Arguments), &args); err != nil {
		t.Fatalf("arguments %q are not JSON: %v", call.FunctionCall.Arguments, err)
	}
	if args["city"] != "Paris" || args["unit"] != "celsius" {
		t.Errorf("arguments = %v, want city=Paris unit=celsius", args)
	}

	first := srv.received(t, 0)
	if !strings.Contains(first.path, "/v1beta/") || !strings.HasSuffix(first.path, ":generateContent") {
		t.Errorf("request path = %q, want /v1beta/...:generateContent", first.path)
	}
	if names := toolNames(first.body); len(names) != 1 || names[0] != "get_weather" {
		t.Errorf("request tools = %v, want [get_weather]", names)
	}
}

// TestGeminiThoughtSignatureSurvivesTheRoundTrip pins the n8n #22181 failure:
// Gemini requires the thoughtSignature of a functionCall part to come back with
// the call in the next request, and a client that drops it gets a 400. The
// parsed llms.ToolCall has no field for it, so the proof is the second request.
func TestGeminiThoughtSignatureSurvivesTheRoundTrip(t *testing.T) {
	// A call with history goes through streamGenerateContent, whose body is a
	// JSON array of responses; a single message uses generateContent.
	srv := newFixtureServer(t, geminiFunctionCallFixture, "["+geminiFunctionCallFixture+"]")
	model := newGeminiFixtureModel(t, srv)
	ctx := context.Background()

	history := []llms.MessageContent{llms.TextParts(llms.ChatMessageTypeHuman, "Weather in Paris?")}
	resp, err := model.GenerateContent(ctx, history, llms.WithTools([]llms.Tool{weatherTool}))
	if err != nil {
		t.Fatalf("first call: %v", err)
	}
	if len(resp.Choices) != 1 || len(resp.Choices[0].ToolCalls) != 1 {
		t.Fatalf("want one choice with one tool call, got %+v", resp.Choices)
	}
	call := resp.Choices[0].ToolCalls[0]

	history = append(history,
		llms.MessageContent{Role: llms.ChatMessageTypeAI, Parts: []llms.ContentPart{call}},
		llms.MessageContent{Role: llms.ChatMessageTypeTool, Parts: []llms.ContentPart{llms.ToolCallResponse{
			Name:    "get_weather",
			Content: `{"temp": 18}`,
		}}},
	)
	if _, err := model.GenerateContent(ctx, history, llms.WithTools([]llms.Tool{weatherTool})); err != nil {
		t.Fatalf("second call: %v", err)
	}

	second := srv.received(t, 1)
	raw, _ := json.Marshal(second.body)
	if !strings.Contains(string(raw), `"functionCall"`) {
		t.Fatalf("second request carries no functionCall part: %s", raw)
	}
	if !strings.Contains(string(raw), `"thoughtSignature":"`+geminiSignature+`"`) {
		t.Errorf("langchaingo v0.1.15 dropped the thoughtSignature field of the functionCall part: "+
			"the response carried %q, the next request did not send it back: %s", geminiSignature, raw)
	}
}
