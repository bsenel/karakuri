package llm

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"github.com/tmc/langchaingo/llms"
	"github.com/tmc/langchaingo/llms/anthropic"

	coreerrors "github.com/bsenel/karakuri/internal/core/errors"
	"github.com/bsenel/karakuri/internal/platform/claudelimit"
)

// ClaudeProvider wraps Anthropic's Claude models via LangChain Go's anthropic
// client. Auth: ANTHROPIC_API_KEY env var. When unset, the provider falls
// back to invoking the `claude` CLI as a subprocess if it's on PATH —
// inherits whatever auth the CLI is configured with (OAuth via /login,
// env-var API key, apiKeyHelper). When neither path is wired, Available()
// returns false and Complete() returns a clear error.
type ClaudeProvider struct {
	model   llms.Model
	modelID string     // the id the API path requests
	cli     *claudeCLI // non-nil when the CLI fallback is wired
}

// ClaudeOption configures NewClaudeProvider.
type ClaudeOption func(*claudeOptions)

type claudeOptions struct {
	cliAllowedTools []string
	model           string
}

// WithClaudeModel names the model the API path sends. It comes from
// providers.claude_model in config/default.yaml, so a deprecation is a config
// change; the CLI fallback picks its own model and ignores it.
func WithClaudeModel(model string) ClaudeOption {
	return func(o *claudeOptions) { o.model = model }
}

// WithCLIAllowedTools lets the `claude` CLI fallback use these tools during a
// call without asking, e.g. read-only `Bash(gh pr view:*)` so a planner can
// read the pull requests it plans for. The API path has no tools and ignores it.
func WithCLIAllowedTools(tools []string) ClaudeOption {
	return func(o *claudeOptions) { o.cliAllowedTools = tools }
}

func NewClaudeProvider(opts ...ClaudeOption) (*ClaudeProvider, error) {
	var o claudeOptions
	for _, opt := range opts {
		opt(&o)
	}
	apiKey := os.Getenv("ANTHROPIC_API_KEY")
	if apiKey != "" {
		if strings.TrimSpace(o.model) == "" {
			return nil, fmt.Errorf("claude: no model configured; providers.claude_model is missing from the server's config file (or set the KARAKURI_PROVIDERS_CLAUDE_MODEL environment variable)")
		}
		opts := []anthropic.Option{
			anthropic.WithModel(o.model),
			anthropic.WithToken(apiKey),
		}
		// ANTHROPIC_BASE_URL is the same variable Claude Code itself honours,
		// so pointing both at one gateway takes a single setting. The client
		// stamps the customer header per call, which is how the gateway
		// attributes spend to a twin without anything being provisioned.
		client := &http.Client{}
		if base := os.Getenv("ANTHROPIC_BASE_URL"); base != "" {
			opts = append(opts, anthropic.WithBaseURL(base))
			client = WithCustomerAttribution(client, customerPrefix)
		}
		client.Transport = newAnsweredModelTransport(client.Transport, "model")
		opts = append(opts, anthropic.WithHTTPClient(client))
		model, err := anthropic.New(opts...)
		if err != nil {
			return nil, err
		}
		return &ClaudeProvider{model: model, modelID: o.model}, nil
	}
	// No API key — try the CLI fallback.
	if path, err := exec.LookPath("claude"); err == nil {
		return &ClaudeProvider{cli: newClaudeCLI(path, o.cliAllowedTools)}, nil
	}
	// Neither path wired; Available() will report false.
	return &ClaudeProvider{}, nil
}

func (c *ClaudeProvider) Name() string { return "claude" }

// Model is the model id a call requests. It is empty on the CLI fallback,
// which is not told which model to use.
func (c *ClaudeProvider) Model() string { return c.modelID }

func (c *ClaudeProvider) Available(_ context.Context) bool {
	return c.model != nil || c.cli != nil
}

// UsingCLIFallback reports whether the provider is routing through the
// `claude` CLI subprocess instead of the API. Bootstrap reads this to log
// the active mode at startup so operators understand the path their loop
// is taking.
func (c *ClaudeProvider) UsingCLIFallback() bool {
	return c.model == nil && c.cli != nil
}

// AsLLM returns the underlying LangChain Go model when available. The CLI
// fallback path returns nil — callers that strictly need a langchaingo
// model (the agent factory) should check Available() first and surface a
// clear error if no API path is wired.
func (c *ClaudeProvider) AsLLM() llms.Model { return c.model }

func (c *ClaudeProvider) Complete(ctx context.Context, req CompletionRequest) (CompletionResponse, error) {
	if c.model != nil {
		prompt := req.SystemPrompt + "\n\n" + lastUserMessage(req.Messages)
		ctx, answered := captureAnsweredModel(ctx)
		resp, err := llms.GenerateFromSinglePrompt(ctx, c.model, prompt,
			llms.WithTemperature(req.Temperature),
			llms.WithMaxTokens(req.MaxTokens),
		)
		if err != nil {
			return CompletionResponse{}, classifyClaudeError(err)
		}
		return CompletionResponse{Content: resp, TokensUsed: len(resp) / 4, AnsweredModel: *answered}, nil
	}
	if c.cli != nil {
		return c.cli.complete(ctx, req)
	}
	return CompletionResponse{}, fmt.Errorf("claude provider: no API key (ANTHROPIC_API_KEY) and `claude` CLI not on PATH")
}

func (c *ClaudeProvider) Stream(ctx context.Context, req CompletionRequest) (<-chan CompletionChunk, error) {
	ch := make(chan CompletionChunk, 1)
	go func() {
		defer close(ch)
		resp, err := c.Complete(ctx, req)
		if err != nil {
			ch <- CompletionChunk{Err: err}
			return
		}
		ch <- CompletionChunk{Content: resp.Content, Done: true}
	}()
	return ch, nil
}

// classifyClaudeError names a Claude rate limit as the domain's
// ErrProviderRateLimited (Phase 36); see classifyRateLimit.
func classifyClaudeError(err error) error {
	return classifyRateLimit("claude", err)
}

// rateLimitMarkers are the lowercase fragments a provider's refusal text holds
// when it is a rate limit: the API's own wording, and the CLIs' plan and quota
// messages ("You've hit your session limit · resets 9pm" is the Claude CLI's).
var rateLimitMarkers = []string{"rate limit", "rate_limit", "quota exceeded", "usage limit", "session limit", "weekly limit"}

// rateLimitStatus matches the 429 status code as a number of its own. As a
// substring it also matched a timeout of 4290ms or an ID like 14290, and a real
// failure was then filed as a deferral the breaker never counts.
var rateLimitStatus = regexp.MustCompile(`\b429\b`)

// rateLimitClock is the time a refusal is read at, which the reset it names is
// measured from; a variable so a test can fix it.
var rateLimitClock = time.Now

// classifyRateLimit names a rate limit from provider as the domain's
// ErrProviderRateLimited (Phase 36) and returns any other error unchanged, the
// same value. langchaingo v0.1.14 reports a non-200 as text holding the status
// code, which the provider's MapError may turn into an *llms.Error, and the
// CLI fallbacks only have what the subprocess printed. None keeps a
// Retry-After value: RetryAfter is set only from the reset the Claude CLI's
// plan-limit refusal names, and stays zero when there is none to read.
func classifyRateLimit(provider string, err error) error {
	text := strings.ToLower(err.Error())
	if provider == "claude" && claudelimit.Refusal.MatchString(text) {
		// The original text: a time zone's name is case-sensitive.
		retry, _ := claudelimit.UntilReset(err.Error(), rateLimitClock())
		return &coreerrors.ProviderRateLimitError{Provider: provider, RetryAfter: retry, Cause: err}
	}
	if llms.IsRateLimitError(err) {
		return &coreerrors.ProviderRateLimitError{Provider: provider, Cause: err}
	}
	if rateLimitStatus.MatchString(text) || claudelimit.Refusal.MatchString(text) {
		return &coreerrors.ProviderRateLimitError{Provider: provider, Cause: err}
	}
	for _, m := range rateLimitMarkers {
		if strings.Contains(text, m) {
			return &coreerrors.ProviderRateLimitError{Provider: provider, Cause: err}
		}
	}
	return err
}

func lastUserMessage(msgs []Message) string {
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].Role == "user" {
			return msgs[i].Content
		}
	}
	return ""
}
