package llm

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

type modelNamer interface{ Model() string }

func TestClaudeProviderModel(t *testing.T) {
	t.Run("API path names the configured model", func(t *testing.T) {
		t.Setenv("ANTHROPIC_API_KEY", "fixture-not-a-key")
		t.Setenv("ANTHROPIC_BASE_URL", "")
		p, err := NewClaudeProvider(WithClaudeModel("claude-model-from-config"))
		if err != nil {
			t.Fatalf("NewClaudeProvider: %v", err)
		}
		if got := modelNamer(p).Model(); got != "claude-model-from-config" {
			t.Errorf("Model() = %q, want claude-model-from-config", got)
		}
	})

	// The CLI is not told which model to use, so the configured one must not
	// be named: it may not be the one that answered.
	t.Run("CLI fallback names none", func(t *testing.T) {
		_, dir := writeStubBinary(t, "claude", `exit 99`)
		t.Setenv("ANTHROPIC_API_KEY", "")
		t.Setenv("PATH", dir)
		p, err := NewClaudeProvider(WithClaudeModel("claude-model-from-config"))
		if err != nil {
			t.Fatalf("NewClaudeProvider: %v", err)
		}
		if !p.UsingCLIFallback() {
			t.Fatal("expected the CLI fallback")
		}
		if got := p.Model(); got != "" {
			t.Errorf("Model() = %q, want empty on the CLI fallback", got)
		}
	})
}

func TestGeminiProviderModel(t *testing.T) {
	t.Run("API path names the model it is built with", func(t *testing.T) {
		t.Setenv("GOOGLE_API_KEY", "fixture-not-a-key")
		p := NewGeminiProvider()
		if p.AsLLM() == nil {
			t.Fatal("NewGeminiProvider built no model with a key set")
		}
		if got := modelNamer(p).Model(); got != "gemini-1.5-pro" {
			t.Errorf("Model() = %q, want gemini-1.5-pro", got)
		}
	})

	t.Run("CLI fallback names none", func(t *testing.T) {
		_, dir := writeStubBinary(t, "gemini", `exit 99`)
		t.Setenv("GOOGLE_API_KEY", "")
		t.Setenv("GOOGLE_AI_API_KEY", "")
		t.Setenv("PATH", dir)
		p := NewGeminiProvider()
		if !p.UsingCLIFallback() {
			t.Fatal("expected the CLI fallback")
		}
		if got := p.Model(); got != "" {
			t.Errorf("Model() = %q, want empty on the CLI fallback", got)
		}
	})
}

// claudeAnswering builds a Claude provider on its API path against a local
// server that replies with body.
func claudeAnswering(t *testing.T, body string) *ClaudeProvider {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)
	t.Setenv("ANTHROPIC_API_KEY", "fixture-not-a-key")
	t.Setenv("ANTHROPIC_BASE_URL", srv.URL+"/v1")
	p, err := NewClaudeProvider(WithClaudeModel("claude-requested"))
	if err != nil {
		t.Fatalf("NewClaudeProvider: %v", err)
	}
	return p
}

func completeHi(t *testing.T, p ProviderAdapter) CompletionResponse {
	t.Helper()
	resp, err := p.Complete(context.Background(), CompletionRequest{
		Messages:  []Message{{Role: "user", Content: "hi"}},
		MaxTokens: 16,
	})
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}
	if resp.Content != "ok" {
		t.Fatalf("content = %q, want ok", resp.Content)
	}
	return resp
}

func TestClaudeCompleteReportsTheAnsweredModel(t *testing.T) {
	cases := map[string]struct{ modelField, want string }{
		"another model answered": {`"model":"claude-answered",`, "claude-answered"},
		// Unknown is not the same as equal: no fill from the requested id.
		"no model named": {"", ""},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			p := claudeAnswering(t, `{"id":"msg_1","type":"message","role":"assistant",`+tc.modelField+
				`"content":[{"type":"text","text":"ok"}],"stop_reason":"end_turn","usage":{"input_tokens":1,"output_tokens":1}}`)
			if got := completeHi(t, p).AnsweredModel; got != tc.want {
				t.Errorf("AnsweredModel = %q, want %q", got, tc.want)
			}
		})
	}
}

// Neither langchaingo v0.1.18 nor its genai client surfaces modelVersion, but
// the response body holds it.
func TestGeminiCompleteReportsTheAnsweredModel(t *testing.T) {
	cases := map[string]struct{ versionField, want string }{
		"another model answered": {`,"modelVersion":"gemini-answered"`, "gemini-answered"},
		"no model named":         {"", ""},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = io.Copy(io.Discard, r.Body)
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, `{"candidates":[{"content":{"role":"model","parts":[{"text":"ok"}]},"finishReason":"STOP","index":0}]`+
					tc.versionField+`}`)
			}))
			t.Cleanup(srv.Close)
			target, err := url.Parse(srv.URL)
			if err != nil {
				t.Fatal(err)
			}
			prev := geminiBaseTransport
			geminiBaseTransport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
				c := r.Clone(r.Context())
				c.URL.Scheme, c.URL.Host, c.Host = target.Scheme, target.Host, target.Host
				return http.DefaultTransport.RoundTrip(c)
			})
			t.Cleanup(func() { geminiBaseTransport = prev })
			t.Setenv("GOOGLE_API_KEY", "fixture-not-a-key")

			if got := completeHi(t, NewGeminiProvider()).AnsweredModel; got != tc.want {
				t.Errorf("AnsweredModel = %q, want %q", got, tc.want)
			}
		})
	}
}
