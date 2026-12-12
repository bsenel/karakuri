package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/tmc/langchaingo/llms"
)

const sigWeather = "c2lnbmF0dXJlLXdlYXRoZXI="
const sigTime = "c2lnbmF0dXJlLXRpbWU="

const weatherResponse = `{"candidates":[{"content":{"role":"model","parts":[{` +
	`"functionCall":{"name":"get_weather","args":{"city":"Paris","unit":"celsius"}},` +
	`"thoughtSignature":"` + sigWeather + `"}]},"finishReason":"STOP","index":0}]}`

const timeResponse = `{"candidates":[{"content":{"role":"model","parts":[{` +
	`"functionCall":{"name":"get_time","args":{"zone":"CET"}},` +
	`"thoughtSignature":"` + sigTime + `"}]},"finishReason":"STOP","index":0}]}`

// historyRequest replays a call with its args in another key order than the
// response had, as a client that re-serialises them would.
func historyRequest(calls ...string) string {
	return `{"contents":[{"role":"user","parts":[{"text":"hi"}]},` +
		`{"role":"model","parts":[` + strings.Join(calls, ",") + `]},` +
		`{"role":"user","parts":[{"functionResponse":{"name":"x","response":{"ok":true}}}]}]}`
}

const weatherCall = `{"functionCall":{"name":"get_weather","args":{"unit":"celsius","city":"Paris"}}}`
const timeCall = `{"functionCall":{"name":"get_time","args":{"zone":"CET"}}}`

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type trackedBody struct {
	io.Reader
	closed bool
}

func (b *trackedBody) Close() error { b.closed = true; return nil }

// harness answers each request with the next canned reply and keeps what the
// base transport received, which is what would go on the wire.
type harness struct {
	tr      *thoughtSignatureTransport
	status  int
	reply   string
	got     []byte
	length  int64
	respBdy *trackedBody
}

func newHarness() *harness {
	h := &harness{status: 200}
	h.tr = newThoughtSignatureTransport(roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.Body != nil {
			h.got, _ = io.ReadAll(r.Body)
		}
		h.length = r.ContentLength
		h.respBdy = &trackedBody{Reader: strings.NewReader(h.reply)}
		return &http.Response{StatusCode: h.status, Body: h.respBdy, Header: http.Header{}, Request: r}, nil
	}))
	return h
}

func (h *harness) do(t *testing.T, path, body, reply string, status int) string {
	t.Helper()
	h.reply, h.status = reply, status
	req, _ := http.NewRequest(http.MethodPost, "https://generativelanguage.googleapis.com"+path, strings.NewReader(body))
	resp, err := h.tr.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	out, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	return string(out)
}

const genPath = "/v1beta/models/gemini-1.5-pro:generateContent"
const streamPath = "/v1beta/models/gemini-1.5-pro:streamGenerateContent"

func TestSignatureTransportRestoresSignatureFromObjectBody(t *testing.T) {
	h := newHarness()
	if out := h.do(t, genPath, `{"contents":[{"role":"user","parts":[{"text":"hi"}]}]}`, weatherResponse, 200); out != weatherResponse {
		t.Errorf("response changed: %s", out)
	}
	h.do(t, genPath, historyRequest(weatherCall), "{}", 200)
	if !strings.Contains(string(h.got), `"thoughtSignature":"`+sigWeather+`"`) {
		t.Fatalf("signature not restored: %s", h.got)
	}
	if h.length != int64(len(h.got)) {
		t.Errorf("Content-Length %d, body %d bytes", h.length, len(h.got))
	}
	if !h.respBdy.closed {
		t.Error("response body was not closed")
	}
}

func TestSignatureTransportReadsArrayBody(t *testing.T) {
	h := newHarness()
	pretty := "[\n" + weatherResponse + "\n,\n" + timeResponse + "\n]"
	if out := h.do(t, streamPath, `{"contents":[{"role":"user","parts":[{"text":"hi"}]}]}`, pretty, 200); out != pretty {
		t.Errorf("stream body changed: %s", out)
	}
	h.do(t, streamPath, historyRequest(weatherCall, timeCall), "[]", 200)
	for _, sig := range []string{sigWeather, sigTime} {
		if !strings.Contains(string(h.got), `"thoughtSignature":"`+sig+`"`) {
			t.Errorf("signature %s not restored: %s", sig, h.got)
		}
	}
}

func TestSignatureTransportKeepsTwoCallsApart(t *testing.T) {
	h := newHarness()
	h.do(t, genPath, "{}", weatherResponse, 200)
	h.do(t, genPath, "{}", timeResponse, 200)
	h.do(t, genPath, historyRequest(timeCall, weatherCall), "{}", 200)

	var body struct {
		Contents []struct {
			Parts []struct {
				FunctionCall struct{ Name string } `json:"functionCall"`
				Sig          string                `json:"thoughtSignature"`
			}
		}
	}
	if err := json.Unmarshal(h.got, &body); err != nil {
		t.Fatalf("rewritten body is not JSON: %v", err)
	}
	parts := body.Contents[1].Parts
	if len(parts) != 2 || parts[0].FunctionCall.Name != "get_time" || parts[0].Sig != sigTime ||
		parts[1].FunctionCall.Name != "get_weather" || parts[1].Sig != sigWeather {
		t.Errorf("signatures crossed: %+v", parts)
	}
}

func TestSignatureTransportLeavesUnmatchedCallUntouched(t *testing.T) {
	h := newHarness()
	h.do(t, genPath, "{}", weatherResponse, 200)
	req := historyRequest(`{"functionCall":{"name":"get_weather","args":{"city":"Rome"}}}`)
	h.do(t, genPath, req, "{}", 200)
	if string(h.got) != req {
		t.Errorf("unmatched request changed:\n got %s\nwant %s", h.got, req)
	}
}

func TestSignatureTransportLeavesRequestWithoutHistoryUntouched(t *testing.T) {
	h := newHarness()
	h.do(t, genPath, "{}", weatherResponse, 200)
	req := `{"contents":[{"role":"user","parts":[{"text":"Weather in Paris?"}]}],"tools":[{"x":1e2}]}`
	h.do(t, genPath, req, "{}", 200)
	if string(h.got) != req {
		t.Errorf("request without history changed: %s", h.got)
	}
}

func TestSignatureTransportKeepsAnExistingSignature(t *testing.T) {
	h := newHarness()
	h.do(t, genPath, "{}", weatherResponse, 200)
	req := historyRequest(`{"functionCall":{"name":"get_weather","args":{"city":"Paris","unit":"celsius"}},"thoughtSignature":"b3duZWQ="}`)
	h.do(t, genPath, req, "{}", 200)
	if string(h.got) != req {
		t.Errorf("a signature already on the part was replaced: %s", h.got)
	}
}

func TestSignatureTransportPassesErrorsThroughUntouched(t *testing.T) {
	h := newHarness()
	errBody := `{"error":{"code":400,"message":"bad","status":"INVALID_ARGUMENT"}}`
	if out := h.do(t, genPath, "{}", errBody, 400); out != errBody {
		t.Errorf("error body changed: %s", out)
	}
	// A non-2xx reply holding a functionCall must not be recorded either.
	h.do(t, genPath, "{}", weatherResponse, 500)
	req := historyRequest(weatherCall)
	h.do(t, genPath, req, "{}", 200)
	if string(h.got) != req {
		t.Errorf("signature taken from an error response: %s", h.got)
	}
}

func TestSignatureTransportIgnoresOtherHosts(t *testing.T) {
	h := newHarness()
	h.reply = weatherResponse
	req, _ := http.NewRequest(http.MethodPost, "https://example.com/other", strings.NewReader("{}"))
	resp, err := h.tr.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	h.do(t, genPath, historyRequest(weatherCall), "{}", 200)
	if strings.Contains(string(h.got), "thoughtSignature") {
		t.Error("recorded a response from a path that is not generateContent")
	}
}

func TestSignatureTransportIsBounded(t *testing.T) {
	h := newHarness()
	for i := 0; i < signatureCapacity+50; i++ {
		resp := strings.Replace(weatherResponse, `"Paris"`, strconv.Quote("city"+strconv.Itoa(i)), 1)
		h.do(t, genPath, "{}", resp, 200)
	}
	if n := h.tr.store.len(); n > signatureCapacity {
		t.Errorf("store holds %d signatures, capacity %d", n, signatureCapacity)
	}
}

func TestSignatureTransportIsSafeForConcurrentUse(t *testing.T) {
	tr := newThoughtSignatureTransport(roundTripFunc(func(r *http.Request) (*http.Response, error) {
		_, _ = io.ReadAll(r.Body)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(weatherResponse)), Header: http.Header{}}, nil
	}))
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				req, _ := http.NewRequest(http.MethodPost, "https://generativelanguage.googleapis.com"+genPath,
					bytes.NewReader([]byte(historyRequest(weatherCall))))
				resp, err := tr.RoundTrip(req)
				if err != nil {
					t.Error(err)
					return
				}
				_, _ = io.ReadAll(resp.Body)
				_ = resp.Body.Close()
			}
		}()
	}
	wg.Wait()
}

// TestGeminiThoughtSignatureSurvivesTheRoundTrip runs the production path:
// NewGeminiProvider builds the model, with its HTTP client, and only the base
// transport is redirected to a local server. Removing the transport from
// NewGeminiProvider makes this fail.
func TestGeminiThoughtSignatureSurvivesTheRoundTrip(t *testing.T) {
	var mu sync.Mutex
	var bodies []string
	replies := []string{weatherResponse, "[" + weatherResponse + "]"}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		mu.Lock()
		n := len(bodies)
		bodies = append(bodies, string(raw))
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, replies[min(n, len(replies)-1)])
	}))
	defer srv.Close()
	target, _ := url.Parse(srv.URL)

	prev := geminiBaseTransport
	geminiBaseTransport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		c := r.Clone(r.Context())
		c.URL.Scheme, c.URL.Host, c.Host = target.Scheme, target.Host, target.Host
		return http.DefaultTransport.RoundTrip(c)
	})
	t.Cleanup(func() { geminiBaseTransport = prev })
	t.Setenv("GOOGLE_API_KEY", "fixture-not-a-key")

	p := NewGeminiProvider()
	model := p.AsLLM()
	if model == nil {
		t.Fatal("NewGeminiProvider built no model with a key set")
	}
	tool := llms.Tool{Type: "function", Function: &llms.FunctionDefinition{
		Name: "get_weather", Description: "weather",
		Parameters: map[string]any{"type": "object", "properties": map[string]any{
			"city": map[string]any{"type": "string"}, "unit": map[string]any{"type": "string"}}},
	}}
	ctx := context.Background()
	history := []llms.MessageContent{llms.TextParts(llms.ChatMessageTypeHuman, "Weather in Paris?")}
	resp, err := model.GenerateContent(ctx, history, llms.WithTools([]llms.Tool{tool}))
	if err != nil {
		t.Fatalf("first call: %v", err)
	}
	if len(resp.Choices) != 1 || len(resp.Choices[0].ToolCalls) != 1 {
		t.Fatalf("want one tool call, got %+v", resp.Choices)
	}
	history = append(history,
		llms.MessageContent{Role: llms.ChatMessageTypeAI, Parts: []llms.ContentPart{resp.Choices[0].ToolCalls[0]}},
		llms.MessageContent{Role: llms.ChatMessageTypeTool, Parts: []llms.ContentPart{llms.ToolCallResponse{
			Name: "get_weather", Content: `{"temp": 18}`}}},
	)
	if _, err := model.GenerateContent(ctx, history, llms.WithTools([]llms.Tool{tool})); err != nil {
		t.Fatalf("second call: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(bodies) < 2 {
		t.Fatalf("server saw %d requests, want 2", len(bodies))
	}
	if !strings.Contains(bodies[1], `"functionCall"`) {
		t.Fatalf("second request carries no functionCall: %s", bodies[1])
	}
	if !strings.Contains(bodies[1], `"thoughtSignature":"`+sigWeather+`"`) {
		t.Errorf("thoughtSignature %q was not sent back: %s", sigWeather, bodies[1])
	}
}
